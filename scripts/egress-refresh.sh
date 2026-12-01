#!/usr/bin/env bash
# Makes the worker network's egress firewall match this release, then proves it. It runs by itself on every release: from scripts/deploy.sh on the
# production server and from scripts/regional-receive.sh on each regional worker. Nobody runs it by hand.
#
#   scripts/egress-refresh.sh [--report CODE]
#
# The hawkeye-egress service loads the rules (deploy/egress-filter.sh apply) and records a fingerprint of the script it loaded. When this release's
# script is different, the service is restarted so this release's rules are the ones in force (they are reloaded in about a second). Then
# scripts/verify-egress.sh proves them, on every release, which also catches rules lost some other way.
#
# --report CODE (the production server) also tells healthchecks.io, through the check "HawkEye egress firewall CODE", so a failure alerts you. The
# regional workers have no healthchecks.io key: scripts/regional-sync.sh reports for them from the exit status of scripts/regional-receive.sh.
#
# Exit status: 0 the rules are this release's and passed; 1 they could not be loaded or did not pass (the output says which). A failure never stops
# or rolls back a release: the checks refuse what the firewall would on their own, so the firewall is the second layer, and the alert says to look.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
STATE="${EGRESS_STATE:-/run/hawkeye-egress.sha256}"
HOST_ENV="${HAWKEYE_HOST_ENV:-$HOME/.hawkeye-host.env}"
REPORT=""
[ "${1:-}" != "--report" ] || REPORT="${2:-}"

report() { # ok|fail [why]
  [ -n "$REPORT" ] || return 0
  # shellcheck disable=SC1090
  [ -f "$HOST_ENV" ] && { set -a; . "$HOST_ENV"; set +a; }
  local url
  # Only a release pings it, so it must never time out by itself (the same as "HawkEye regional deploys").
  url="$(python3 scripts/regions.py healthcheck "HawkEye egress firewall $REPORT" 31536000 60 2>/dev/null)" || return 0
  [ -n "$url" ] || return 0
  if [ "$1" = ok ]; then curl -fsS -m 10 --retry 2 -o /dev/null "$url" || true
  else curl -fsS -m 10 --retry 2 -o /dev/null "$url/fail" --data-raw "${2:-the worker firewall did not pass its checks}" || true; fi
}

want="$(sha256sum deploy/egress-filter.sh | cut -d' ' -f1)"
if [ "$(cat "$STATE" 2>/dev/null)" != "$want" ]; then
  echo "== egress: loading this release's worker firewall rules"
  if ! sudo -n systemctl restart hawkeye-egress; then
    echo "!! egress: the worker firewall could not be reloaded (systemctl restart hawkeye-egress)" >&2
    report fail "the worker firewall could not be reloaded on $(hostname)"
    exit 1
  fi
fi

echo "== egress: proving the worker firewall"
rc=0
out="$(scripts/verify-egress.sh 2>&1)" || rc=$?
printf '%s\n' "$out" | sed 's/^/   /'
if [ "$rc" -ne 0 ]; then
  echo "!! egress: the worker firewall did not pass its checks (the lines marked FAIL above)" >&2
  report fail "$(printf '%s\n' "$out" | grep -E 'FAIL|Result' | sed 's/\x1b\[[0-9;]*m//g' | head -20)"
  exit 1
fi
report ok
