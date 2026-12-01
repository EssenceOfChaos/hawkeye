#!/usr/bin/env bash
# Egress firewall for the check workers (Linux hosts running Docker). DEFENSE IN DEPTH for SSRF: the application already refuses private
# destinations (internal/safehttp), this makes the network refuse them too, so a bug in one layer is not a breach.
#
# What it enforces for containers on the worker network (default 172.30.10.0/24, see `checks` in docker-compose.prod.yml):
#   * traffic to private, loopback, link-local (cloud metadata!), CGNAT, multicast and reserved ranges is DROPPED,
#   * except the few internal endpoints the worker legitimately needs, which you list explicitly (database, DNS resolvers),
#   * traffic to the DOCKER HOST ITSELF is dropped (INPUT chain), so a worker cannot reach services bound on the host,
#   * TCP to the public internet is allowed only on TCP_PORTS: the web ports and the ports TCP port monitors may check
#     (internal/checks/tcp_ports.go; TestEgressScriptPortsMatchAllowlist keeps the two lists equal), and on INFRA_TCP_PORTS: the ports
#     HawkEye itself needs (WHOIS, SMTP submission). Port 25 and the rest are dropped,
#   * everything else (UDP and other protocols to the public internet) is allowed.
#
#   sudo ALLOW_TCP="10.0.0.5:5432,172.30.10.5:5432" ALLOW_DNS="10.0.0.2,1.1.1.1" deploy/egress-filter.sh apply
#   sudo deploy/egress-filter.sh status | remove
#
# ALLOW_TCP : comma list of private ip:port the worker must reach (PostgreSQL, a relay on a private network). Use IPs, not names. A public
#             SMTP relay needs no entry: its submission port is in INFRA_TCP_PORTS.
# ALLOW_DNS : comma list of DNS resolver IPs (port 53 udp+tcp).
# ALLOW_SCRAPE: comma list of ip:port. The container at ip (on the worker network) may open connections to that port of any container on the
#             worker network, and to nothing else there. Default 172.30.10.6:9090: Prometheus (deploy/docker-compose.monitoring.yml) reading the
#             worker's metrics. Set it to an empty value to turn this off.
# WORKER_SUBNET: the worker network's subnet (default 172.30.10.0/24).
# Rules live in the chains HAWKEYE-WORKER-EGRESS / HAWKEYE-WORKER-INPUT, are removed by `remove`, and are NOT persistent across reboots
# (re-run at boot, e.g. from a systemd unit ordered after docker.service). IPv6 is not routed to the worker network by default; keep it that way.
# `apply` records a fingerprint of this script in EGRESS_STATE (default /run/hawkeye-egress.sha256, gone at reboot like the rules), so each release
# can tell whether the rules loaded are this copy's: scripts/egress-refresh.sh reloads them when they are not, then proves them with
# scripts/verify-egress.sh. Nobody runs this by hand.
set -euo pipefail
ACTION="${1:-}"; SUBNET="${WORKER_SUBNET:-172.30.10.0/24}"; SCRAPE="${ALLOW_SCRAPE-172.30.10.6:9090}"
STATE="${EGRESS_STATE:-/run/hawkeye-egress.sha256}"
EGRESS=HAWKEYE-WORKER-EGRESS; INPUTC=HAWKEYE-WORKER-INPUT
# 80 and 443 for website checks and alert webhooks, then the TCP port monitor allowlist. Never add 23, 25, 139, 445, 2375 or 11211.
TCP_PORTS="80 443 21 22 110 143 465 587 990 993 995 1433 1883 2083 2087 2096 3000 3306 3389 4200 5000 5432 5672 6379 6443 8000 8080 8081 8443 8883 9200 25565 27015 27017"
# Ports HawkEye itself dials on the public internet: 43 for WHOIS (domain expiry, internal/domains), and the SMTP submission ports for alert
# and account email to the relay at SMTP_HOST:SMTP_PORT (465 and 587 are standard, 2465, 2525 and 2587 are common alternates). Never add 25.
INFRA_TCP_PORTS="43 465 587 2465 2525 2587"
PRIVATE_RANGES="0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 127.0.0.0/8 169.254.0.0/16 172.16.0.0/12 192.0.0.0/24 192.0.2.0/24 192.168.0.0/16 198.18.0.0/15 198.51.100.0/24 203.0.113.0/24 224.0.0.0/4 240.0.0.0/4"

need_root() { [ "$(id -u)" = 0 ] || { echo "run as root (sudo)" >&2; exit 1; }; }
ipt() { iptables -w "$@"; }

remove() {
  ipt -D DOCKER-USER -s "$SUBNET" -j "$EGRESS" 2>/dev/null || true
  ipt -D INPUT -s "$SUBNET" -j "$INPUTC" 2>/dev/null || true
  for c in "$EGRESS" "$INPUTC"; do ipt -F "$c" 2>/dev/null || true; ipt -X "$c" 2>/dev/null || true; done
}

case "$ACTION" in
  apply)
    need_root; command -v iptables >/dev/null || { echo "iptables not found" >&2; exit 1; }
    ipt -nL DOCKER-USER >/dev/null 2>&1 || { echo "DOCKER-USER chain missing: is Docker running (and using iptables)?" >&2; exit 1; }
    : "${ALLOW_DNS:?set ALLOW_DNS to your resolver IP(s)}"
    remove
    ipt -N "$EGRESS"; ipt -N "$INPUTC"
    # --- forwarded traffic (container -> anywhere off-host or to other containers)
    ipt -A "$EGRESS" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
    IFS=, read -ra TCP <<< "${ALLOW_TCP:-}"
    for e in "${TCP[@]:-}"; do [ -n "$e" ] && ipt -A "$EGRESS" -p tcp -d "${e%:*}" --dport "${e##*:}" -j ACCEPT; done
    IFS=, read -ra DNS <<< "$ALLOW_DNS"
    for d in "${DNS[@]}"; do ipt -A "$EGRESS" -p udp -d "$d" --dport 53 -j ACCEPT; ipt -A "$EGRESS" -p tcp -d "$d" --dport 53 -j ACCEPT; done
    IFS=, read -ra SCR <<< "$SCRAPE"
    for e in "${SCR[@]:-}"; do [ -n "$e" ] && ipt -A "$EGRESS" -p tcp -s "${e%:*}" -d "$SUBNET" --dport "${e##*:}" -j ACCEPT; done
    for r in $PRIVATE_RANGES; do ipt -A "$EGRESS" -d "$r" -j DROP; done
    # multiport takes at most 15 ports per rule.
    for list in "$TCP_PORTS" "$INFRA_TCP_PORTS"; do
      read -ra PORTS <<< "$list"
      for ((i = 0; i < ${#PORTS[@]}; i += 15)); do
        chunk="${PORTS[*]:i:15}"; ipt -A "$EGRESS" -p tcp -m multiport --dports "${chunk// /,}" -j ACCEPT
      done
    done
    ipt -A "$EGRESS" -p tcp -j DROP
    ipt -A "$EGRESS" -j ACCEPT
    ipt -I DOCKER-USER 1 -s "$SUBNET" -j "$EGRESS"
    # --- traffic addressed to the host itself
    ipt -A "$INPUTC" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
    for d in "${DNS[@]}"; do ipt -A "$INPUTC" -p udp -d "$d" --dport 53 -j ACCEPT; done
    ipt -A "$INPUTC" -j DROP
    ipt -I INPUT 1 -s "$SUBNET" -j "$INPUTC"
    { sha256sum "$0" | cut -d' ' -f1 > "$STATE"; } 2>/dev/null || echo "could not record the applied rules in $STATE: the next release reloads them" >&2
    echo "egress filter applied for $SUBNET"; ;;
  remove) need_root; remove; rm -f "$STATE"; echo "egress filter removed" ;;
  status) ipt -S "$EGRESS" 2>/dev/null || echo "not applied"; ipt -S "$INPUTC" 2>/dev/null || true ;;
  *) echo "usage: $0 apply|remove|status" >&2; exit 2 ;;
esac
