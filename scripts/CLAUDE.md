# Host scripts and deploys (`scripts/`, `deploy/`)

Read with the root `CLAUDE.md` ("Production changes": nothing by hand on servers).

## Scripts that replace themselves

- `scripts/deploy.sh` checks out the release it deploys, which can replace the script while it runs. It is parsed whole before it runs, and
  when a release changes it, the new copy runs once more for the same commit (the `SELF_SUM` check). Keep that mechanism working.
- `scripts/regional-receive.sh` on a worker is the copy that worker already had, so a change to it takes effect one release later. To make a
  change act at once, `scripts/regional-sync.sh` sends the same release again when a worker's answer lacks the new behavior (the `== egress:`
  line check). Use the same pattern for the next such change.

## Things that load once

- The worker egress firewall (`deploy/egress-filter.sh`) loads at boot from the `hawkeye-egress` service. Every release reloads it when it
  changed and proves it with `scripts/verify-egress.sh` (`scripts/egress-refresh.sh`), alerting on failure. A change to the rules ships
  through that, never a manual restart.
- Prometheus and Alertmanager read their rules at start; the deploy restarts them.

## Calling outside services

- A script that calls an outside service sends its own `User-Agent` (`hawkeye-<script>/1`). Cloudflare in front of Infisical began refusing
  Python's default `Python-urllib/3.x` (error 1010), and `fetch-secrets.py` reported it as rejected credentials, which stopped a deploy. Read the
  answer before blaming the credentials: a Cloudflare refusal is not the service's.

## Tests

- `python3 -m unittest discover -s scripts -p 'test_*.py'`. The deploy tests need `flock` and are skipped on macOS, so run the suite in a
  Linux container before pushing (Docker must be running):
  `docker run --rm -v "$PWD":/src:ro -w /src python:3.12 bash -c 'apt-get -qq update && apt-get -qq install -y jq >/dev/null; python3 -m unittest discover -s scripts -p "test_*.py"'`
- Stub commands (`docker`, `ssh`, `sudo`, `curl`) with scripts on `PATH`; never call real servers.
- A script with an `EXIT` trap checks required settings with an explicit `exit 1`, not `${VAR:?}`: after a `:?` failure the trap's own status
  became the script's, and `backup-offsite.sh` exited 0 on a missing setting.

## Build speed

- Copy only what an expensive step needs (`go.mod`, `package-lock.json`) before it, and the rest after; `COPY . .` first throws the cache
  away. The Dockerfiles use cache mounts for Go modules and builds; keep them.
- A change to Go modules or `web/package-lock.json` makes the next deploy slower (minutes: the server builds while it serves). Group dependency updates.
- Know what a cleanup deletes: the deploy trims the build cache to 5 GB; never `docker builder prune -a`.
- The deploy's time limit is an alarm: a deploy that creeps toward it is a problem to fix, not a limit to raise.
