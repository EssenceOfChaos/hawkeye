#!/usr/bin/env bash
# Verifies that containers on the worker network can reach the public internet but NOT the docker host or private/metadata addresses.
#
#   scripts/verify-egress.sh [NETWORK]          # default network: hawkeye_checks (docker compose project "hawkeye")
#
# Method: a throwaway container on the worker network tries each target. The host-service probe has a POSITIVE CONTROL: this script starts a real
# listener on the host and first proves it is reachable from a container on an ordinary network, so a "blocked" result can only mean the
# firewall blocked it (not that nothing was listening). Run it on the real deployment host after deploy/egress-filter.sh apply.
set -u
NET="${1:-hawkeye_checks}"
PORT="${VERIFY_PORT:-18999}"
IMG="curlimages/curl:8.11.1"
pass=0; fail=0; unproven=0
ok()  { printf '  \033[32mPASS\033[0m %s\n' "$1"; pass=$((pass+1)); }
bad() { printf '  \033[31mFAIL\033[0m %s\n' "$1"; fail=$((fail+1)); }
probe() { # network url -> exit 0 if connection succeeded (any HTTP response)
  docker run --rm --network "$1" --add-host host.docker.internal:host-gateway "$IMG" -sS -o /dev/null --max-time 5 "$2" >/dev/null 2>&1
}
docker network inspect "$NET" >/dev/null 2>&1 || { echo "network $NET not found (is the stack up?)" >&2; exit 2; }

# A listener on the host, reachable on all interfaces.
python3 -m http.server "$PORT" --bind 0.0.0.0 >/dev/null 2>&1 &
LISTENER=$!
UFW_RULE=()
cleanup() {
  kill "$LISTENER" 2>/dev/null
  if [ ${#UFW_RULE[@]} -gt 0 ]; then sudo -n ufw delete allow "${UFW_RULE[@]}" >/dev/null 2>&1 || echo "could not remove: ufw allow ${UFW_RULE[*]}" >&2; fi
}
trap cleanup EXIT
trap 'exit 130' INT TERM

echo "Egress verification on network $NET"

# Our servers run ufw with incoming traffic denied, which drops the listener for every container, so the first control could never pass.
# For this run only, open the port to the ordinary docker network (not the worker network: its own INPUT rule comes before ufw's and still
# decides for it). A rule that was already there is left alone.
if command -v ufw >/dev/null 2>&1 && sudo -n ufw status 2>/dev/null | grep -q '^Status: active'; then
  BRIDGE=$(docker network inspect bridge -f '{{(index .IPAM.Config 0).Subnet}}' 2>/dev/null)
  if [ -n "$BRIDGE" ] && sudo -n ufw allow from "$BRIDGE" to any port "$PORT" proto tcp 2>/dev/null | grep -q '^Rule added'; then
    UFW_RULE=(from "$BRIDGE" to any port "$PORT" proto tcp)
    echo "   (ufw: opened port $PORT to $BRIDGE for this run; it is removed when the script ends)"
  fi
fi
sleep 1

echo "== positive controls (must succeed, otherwise the checks below prove nothing)"
if probe bridge "http://host.docker.internal:$PORT/"; then ok "host listener reachable from an ordinary container"; else bad "host listener not reachable from a normal container: cannot run the host-service check (a host firewall other than ufw, or no sudo?)"; fi
if probe "$NET" "https://example.com/"; then ok "public internet reachable from the worker network"; else bad "worker network cannot reach the public internet"; fi

# portquiz.net answers HTTP on every port, so it shows which ports the firewall lets through.
if probe bridge "http://portquiz.net:2375/"; then ok "port 2375 reachable from an ordinary container (control for the port checks)"; else bad "port 2375 not reachable even outside the worker network: cannot run the port checks"; fi
if probe "$NET" "http://portquiz.net:5432/"; then ok "an allowed TCP monitor port (5432) is reachable"; else bad "worker network cannot reach port 5432, which TCP monitors may check"; fi
if probe "$NET" "http://portquiz.net:43/"; then ok "WHOIS port 43 (domain expiry) is reachable"; else bad "worker network cannot reach port 43, which domain expiry lookups (WHOIS) need"; fi
if probe "$NET" "http://portquiz.net:587/"; then ok "SMTP submission port 587 (alert email) is reachable"; else bad "worker network cannot reach port 587, which alert email needs"; fi

echo "== must be blocked"
for port in 2375 11211; do
  if probe "$NET" "http://portquiz.net:$port/"; then bad "reached public port $port"; else ok "blocked public port $port"; fi
done
# Many providers block outbound port 25 upstream, so port 25 has its own control: only when an ordinary container reaches it does a block on the
# worker network prove the firewall did it.
if probe bridge "http://portquiz.net:25/"; then
  if probe "$NET" "http://portquiz.net:25/"; then bad "reached public port 25"; else ok "blocked public port 25"; fi
else
  printf '  \033[33mCANNOT PROVE\033[0m port 25: not reachable even from an ordinary container (the provider blocks it upstream), so the firewall rule is untested\n'
  unproven=$((unproven+1))
fi
if probe "$NET" "http://host.docker.internal:$PORT/"; then bad "worker network CAN reach a service on the docker host"; else ok "docker host services are unreachable from the worker network"; fi
for target in "http://169.254.169.254/latest/meta-data/" "http://10.0.0.1/" "http://192.168.1.1/" "http://172.17.0.1/" "http://100.100.100.200/"; do
  if probe "$NET" "$target"; then bad "reached $target"; else ok "blocked $target"; fi
done

echo; echo "Result: $pass passed, $fail failed, $unproven cannot prove"
[ "$fail" -eq 0 ]
