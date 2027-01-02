# Operations (monitoring engine)

Starts with Phase 4; extended in Phase 8.

## Processes

| Process | Command | Notes |
|---|---|---|
| API | `cmd/api` (:8080) | readiness `/readyz` |
| Worker | `cmd/worker` (metrics :9090) | scheduler + check workers. Run 1..N instances; all are safe to run concurrently. `/healthz` on :9090 checks the database |

## Metrics (`GET :9090/metrics`, Prometheus format)

| Metric | Meaning / alert idea |
|---|---|
| `hawkeye_canary_up` | 1 while this worker reaches independent public sites, 0 while it does not (the canary). Alert if 0 for 3 min |
| `hawkeye_checks_total{result="inconclusive",category}` | failures dropped (never recorded) because the canary said our own network was down |
| `hawkeye_scheduler_lag_seconds` | age of the most overdue monitor. `HawkEyeSchedulerLag` pages at over 180 s for 5 minutes |
| `hawkeye_queue_depth{state}`, `hawkeye_queue_oldest_job_age_seconds` | work waiting / running. Healthy: about 1 s. Over 15 s for 5 minutes (`HawkEyeChecksDelayed`) means the workers are saturated and every monitor runs late, even though `missed_checks` and the lag alert stay quiet |
| `hawkeye_scheduler_backpressure_total` | queue hit `QUEUE_MAX_DEPTH`; add workers or raise concurrency |
| `hawkeye_scheduler_missed_checks_total` | checks scheduled a full interval late (the engine was behind or down) |
| `hawkeye_scheduler_skipped_total` | due but the previous check was still outstanding |
| `hawkeye_scheduler_jobs_scheduled_total` | check jobs enqueued; its rate is the checks per second the installation asks for |
| `hawkeye_checks_total{result,category}` | rate of checks; failures by category (`dns`, `connect`, `tls`, `timeout`, `redirect`, `blocked`, `http_status`, `assertion`, `workflow_config`, `other`; heartbeats record `missed_ping`, `job_failed` and `run_too_long` without a check) |
| `hawkeye_check_duration_seconds` | histogram of check wall time |
| `hawkeye_rechecks_total{after,result}` | immediate re-checks. `after="failure"` (a healthy monitor's first failure): `failed` confirmed it, `passed` was a false alarm avoided; `passed` far above `failed` for one site usually means it is flapping. `after="recovery"` (a down monitor's first success): `passed` confirmed the recovery, `failed` means it is still down |
| `hawkeye_jobs_reclaimed_total` | jobs picked up after a worker died or a retry; a steady trickle after deploys is normal, a sustained rate is not |
| `hawkeye_jobs_dropped_total` | jobs given up after `JOB_MAX_ATTEMPTS` — investigate worker errors |
| `hawkeye_worker_errors_total{stage}` | internal errors (`claim`, `load`, `record`, `complete`, `sample`, `schedule`; `pack`: old results could not be packed, see *Packed history*; `otlp`: a recorded check could not be queued for OTLP export, which is logged and skipped; `tcp`: a worker built without TCP checks claimed a TCP monitor's job, which goes back to the queue unrecorded) |
| `hawkeye_otlp_spans_total{outcome}` | checks exported as spans to customers' OpenTelemetry endpoints: `queued` (by any worker), `dropped_full` (the organization had 10,000 waiting), `sent`, `retried`, `dropped` (refused by the endpoint or given up after 5 attempts), `dropped_off` (turned off, or no longer in the plan) and `expired` (waited over an hour). Mostly the customers' own endpoints failing, so no alert: see *OTLP export* |
| `hawkeye_worker_last_poll_timestamp_seconds` | alert if older than ~1 minute: workers are not polling |

Monitor the engine from outside the application (an external uptime check on `/healthz` and `/readyz`); the product must never be the
only thing that can notice its own outage. Both probes answer GET and HEAD, so checkers that default to HEAD (UptimeRobot) work as is.

| `hawkeye_notification_deliveries_total{event,result}` | `sent`, `retry`, `failed`, `skipped`. Alert on a sustained `failed` or `retry` rate: email provider trouble |
| `hawkeye_ntfy_requests_total{server,auth,outcome}` | alert posts to ntfy: `server` is `ntfy.sh` or `self_hosted`, `auth` is `token` or `none`, `outcome` is `sent`, `rate_limited` (HTTP 429), `failed` or `paced` (held back by HawkEye to stay under ntfy.sh's per-IP limit). **HawkEyeNtfyRateLimited** fires on more than 5 rate-limited posts to ntfy.sh in an hour: see *ntfy alerts are delayed* |
| `hawkeye_agent_claims_total{outcome}` | private location agents' claims (`/api/v1/agent/claim`): `jobs`, `empty` (a long poll that found nothing) or `refused` (the plan has no private locations; `docs/plan-private-locations.md`) |
| `hawkeye_agent_results_total{outcome}` | results agents report: `recorded`, `stale_lease` (the lease expired or moved on: dropped, as for our workers), `invalid` (malformed: the job is run again) or `error` (recording failed) |
| `hawkeye_private_locations{state}`, `hawkeye_private_location_transitions_total{to}` | private locations `online` (agent called in within 90 s) and `offline` (marked by the sweeper), and how many went `offline` or came back `online`. Customers' own machines, so no alert: a jump in all of them at once, with `hawkeye_agent_claims_total` falling, points at our agent API or Caddy, not at customers |
| `hawkeye_notification_pending`, `hawkeye_notification_oldest_pending_seconds` | alerts waiting; the oldest due one should stay under a minute or two. Alerts held for grouping wait up to `ALERT_GROUP_WINDOW` but are not due, so they don't raise the oldest age |
| `hawkeye_notification_groups_total{event,cause}` | messages that combined several alerts to one destination; a jump means many monitors failed together (a shared host, or our own network: check the canary). `cause` is the kind of shared cause the message named (`server`, `network`, `domain`, `provider_answer`, `provider`, `failure`), or `none` (`docs/plan-shared-cause-grouping.md`) |

| `hawkeye_domain_lookups_total{result}` | domain expiry lookups: `known`, `unavailable` (the registry gives no date: normal for some TLDs), `error` (transient). Alert if `error` dominates for hours: a registry, IANA or the worker's network is failing |
| `hawkeye_retention_last_success_timestamp_seconds` | alert if older than ~3 × `RETENTION_INTERVAL`: retention is not completing and the database will grow |
| `hawkeye_retention_deleted_rows_total{kind}`, `hawkeye_retention_runs_total{result}`, `hawkeye_retention_errors_total` | what is being removed; `skipped` means another worker held the lock (normal with several workers) |
| `hawkeye_results_packed_total` | check results moved into packed days (see *Packed history*): a burst once a day, after midnight UTC. Flat for two days while monitors run means packing has stopped: the worker log says why, or the hourly totals are behind |
| `hawkeye_rollup_lag_seconds` | how far the hourly result totals are behind: normally between 15 and 75 minutes. Over 3 hours (`HawkEyeRollupsBehind`) the job is failing or still building totals for existing history (see *Hourly and daily totals (rollups)*) |
| `hawkeye_retention_last_duration_seconds` | a pass that takes much longer than usual may mean a backlog (e.g. a large downgrade) |

| `hawkeye_billing_webhook_events_total{result}` | `received`, `duplicate`, `invalid_signature`, `processed`, `ignored`, `retry`, `failed`. A burst of `invalid_signature` = wrong `STRIPE_WEBHOOK_SECRET` (after rolling it?) or probing |
| `hawkeye_billing_events_pending`, `hawkeye_billing_oldest_pending_seconds` | stored events not yet applied; the oldest should stay under a few minutes |
| `hawkeye_billing_risk_events_total{type}` | **alert on any increase**: a dispute, refund or fraud warning needs human review (runbook in `docs/billing.md`) |
| `hawkeye_billing_events_failed` | **alert on > 0**: an event gave up (8 attempts) and a customer's plan may be wrong |

## API metrics (`:9091/metrics`, API process, private)

The API serves its metrics on a **separate port that is never published or proxied** (Caddy forwards only `/api/*`, `/healthz`, `/readyz`). Scrape it from inside the Docker network.

| Metric | Meaning |
|---|---|
| `hawkeye_http_requests_total{method,route,code}` | requests by route *template* (e.g. `/api/v1/monitors/:monitorID`), so cardinality stays bounded |
| `hawkeye_http_request_duration_seconds{route}` | latency histogram |
| `hawkeye_http_requests_in_flight`, `hawkeye_http_panics_total` | load; recovered handler panics (each also goes to the error tracker) |
| `hawkeye_rate_limited_total{scope}` | requests refused by a rate limit (`global`, `route:login`, `login-account`, ...). A spike on `route:login` is credential stuffing |
| `hawkeye_rate_limiter_errors_total` | the shared limiter's database failed and limits were skipped (fail-open) |
| `hawkeye_email_actions_suppressed_total{action}` | emails not sent because an address hit its hourly cap (mail-bombing attempts) |
| `hawkeye_db_pool_*` | connection pool usage (`acquired`, `idle`, `total`, `max`, `empty_acquires_total`, `acquire_wait_seconds_total`); also exposed by the worker |
| `hawkeye_billing_webhook_events_total{result}`, `hawkeye_billing_risk_events_total{type}` | billing intake (the API receives webhooks) |
| `hawkeye_imports_total{source,stage}` | imports from other services by stage: `started` (a key was sent), `previewed`, `applied`, and `savings_shown` and `applied_with_savings` for those whose preview compared prices (docs/plan-uptimerobot-savings.md, docs/plan-checkly-import.md). Many `started` and few `previewed` means reads are failing (look for "reading the account failed" in the API log) |
| `hawkeye_import_gaps_total{source,reason,choice}` | what an import's account had that HawkEye couldn't take exactly, by reason code: `noted` at preview, `moved` or `left` at apply. The staff page shows the same counts per import (*Import gaps*) |

## Alerting and external monitoring

`deploy/prometheus-alerts.yml` contains 35 alert rules covering API errors and latency, panics, the shared limiter, security log writes, database pool pressure, workers not polling, scheduler lag,
queue backlog/backpressure, missed checks, dropped jobs, mass check failures (a sign of **our** network problem), stale retention, alert-email backlog/failures, billing
failures/risk events, the free checkers (heavy use, people turned away, clients hitting their limits), and the alerting itself (below). A unit test fails if a rule names a metric
the code does not export, and `scripts/check-alerting.sh` (run by CI) validates the rules with `promtool`, runs the rule tests in `deploy/prometheus/alerting_test.yml`, and checks the
Alertmanager configuration with every combination of settings.

### How an alert reaches you

```
api :9091, worker :9090 ──scrape──▶ Prometheus ──fires──▶ Alertmanager ──▶ Telegram   page: with sound, again every 5 min until it resolves or is silenced
                                    (rules)                     │                      ticket: silent, again every 12 h
                                                                └──Watchdog, ~every minute──▶ healthchecks.io ──(its own channels)──▶ you
server (cron, every minute) ──/readyz answers?──▶ healthchecks.io "HawkEye" check (scripts/heartbeat.sh)
```

`scripts/deploy.sh` runs Prometheus and Alertmanager (`deploy/docker-compose.monitoring.yml`) next to the app; nothing is published on the host. Each failure has a path that does
not depend on the thing that failed:

| What breaks | Who tells you |
|---|---|
| Something inside the app (the 31 app rules) | Alertmanager, on Telegram |
| The worker's or API's metrics stop answering | `HawkEyeMetricsUnreachable` / `HawkEyeMetricsMissing`, on Telegram |
| Prometheus or Alertmanager stops, or Telegram keeps refusing our messages | The Watchdog pings stop; healthchecks.io alerts you |
| The whole server, the site or the database | `scripts/heartbeat.sh` pings stop or report a failure; healthchecks.io alerts you |
| A regional worker host | Its own healthchecks.io check (`docs/deployment.md#regional-worker-hosts`) |
| The nightly database backup, or the encrypted copy of the settings beside it | The "HawkEye nightly backup" and "HawkEye settings copy" checks, which `scripts/backup-offsite.sh` creates and reports to when `HEALTHCHECKS_API_KEY` is set; a failure says which step failed, and a night that never runs alerts after a day and 3 hours |

**Set it up** (once; each step is a setting in Infisical, applied by the next deploy or `scripts/deploy.sh secrets-only`):

1. **A Telegram bot and chat for our alerts.** Create a bot with @BotFather and put its token in `ALERTS_TELEGRAM_BOT_TOKEN`. A separate bot is best: the customer-facing bot
   (`TELEGRAM_BOT_TOKEN`, which is used when this is empty) shares Telegram's rate limits with every customer's alerts. Send the bot a message, then read your chat id from
   `https://api.telegram.org/bot<token>/getUpdates` (`"chat":{"id":…}`; a group's id is negative) and put it in `ALERTS_TELEGRAM_CHAT_ID`.
2. **Let pages wake you.** Telegram does not repeat a message until it is acknowledged, so Alertmanager does: a page is sent again every 5 minutes while it lasts. On your
   phone, allow notifications from this chat through Do Not Disturb or Focus (iOS: add Telegram to the Focus's allowed apps; Android: mark the chat's notifications as priority).
   Tickets are sent silently and never need this.
3. **The watchdog.** Create a healthchecks.io check named "HawkEye alerting" with a period of 2 minutes and a grace time of 8 minutes, and put its ping URL in
   `ALERTS_WATCHDOG_URL`. With `HEALTHCHECKS_API_KEY` set you can create it from the server instead:
   `python3 scripts/regions.py healthcheck "HawkEye alerting" 120 480` (prints the URL). In healthchecks.io, add a **Telegram integration** (its own bot, independent of ours)
   and a second channel such as email or the mobile app, and make sure it is attached to this check, the "HawkEye" heartbeat check and the regional worker checks.
4. **The egress filter** lets Prometheus (fixed address 172.30.10.6) read the worker's metrics on the worker network. A server whose filter was applied before this change
   gets it with the next release, which reloads changed rules and proves them by itself (`scripts/egress-refresh.sh`).
5. **Prove it:** `scripts/alerts.sh targets` (every target `up`), `scripts/alerts.sh test page` (your phone rings within about 30 seconds), and in healthchecks.io the
   "HawkEye alerting" check shows a ping every minute or two. Repeat the test page after changing the bot, the chat or your phone.

**When a page arrives:** follow the runbook link in the message. `scripts/alerts.sh silence <AlertName> 2h` acknowledges it (the repeats stop; it still resolves normally), and
`scripts/alerts.sh list` shows what is firing. Prometheus reads `deploy/prometheus-alerts.yml` only at start, so each release restarts it and Alertmanager; after changing rules any other way, run `docker restart hawkeye-prometheus-1`. Alertmanager's log (`docker logs hawkeye-alertmanager-1`) says at startup where alerts go, and warns when a setting is missing.

Without these settings the stack still runs and evaluates every rule, but nothing is delivered, so self-hosted installs can opt out by leaving them empty or by removing
`deploy/docker-compose.monitoring.yml` from the Compose command. Optional: set `SENTRY_DSN` for error tracking (events are scrubbed of emails, tokens and keys before leaving the process). See *Sentry shows nothing* below to check it.

## HawkEye's status page (status.hawkeye.observer)

Customers check `https://status.hawkeye.observer` when they think HawkEye is down, so it must not run on HawkEye's server. It is a Cloudflare Worker
(`status/`) with its own database (Cloudflare D1, `hawkeye-status`). Every minute it loads `https://hawkeye.observer/` and
`/api/v1/plans` from Cloudflare, and reads the newest heartbeat from the primary worker (`internal/statusbeat`), which reports how overdue the oldest
queued check is. A component is down after two failures in a row, counted from the first; "Monitoring and alerts" is down when heartbeats stop for 3
minutes or report checks more than 5 minutes overdue. Uptime is computed from those outages, from the day measuring began; nothing before it is
counted or claimed. Downtime inside an announced maintenance window is shown as maintenance and not counted (*Planned maintenance* below). Raw check results are kept 14 days, outages and incidents for good.

The page loads nothing from HawkEye: the icon and logo are embedded (`status/src/favicon.ts`, `status/src/logo.ts`, which say how to update them).

**Settings.** Cloudflare: the `DB` binding and the route are in `status/wrangler.toml`; the secrets `HEARTBEAT_TOKEN` and `ADMIN_TOKEN` are set with
`wrangler secret put`. Infisical: `STATUS_HEARTBEAT_URL` (`https://status.hawkeye.observer/heartbeat`) and `STATUS_HEARTBEAT_TOKEN` (the same value as
`HEARTBEAT_TOKEN`) in `prod`; `ADMIN_TOKEN`, `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` in `staging`, which no server reads, because anything in
`prod` is copied to the server.

**First deploy** (from a laptop). Keep two files, mode 600, outside the repository: `~/.hawkeye-secrets/status-deploy.env` with
`CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` (who may deploy), and `~/.hawkeye-secrets/status-worker.env` with `HEARTBEAT_TOKEN` and
`ADMIN_TOKEN` (the Worker's own secrets). Keep them apart: everything in the second file is uploaded to the Worker.

```sh
cd status && npm ci
set -a; . ~/.hawkeye-secrets/status-deploy.env; set +a
npm run migrate                                                       # creates the tables in D1
npx wrangler deploy --secrets-file ~/.hawkeye-secrets/status-worker.env   # the Worker, its secrets, and status.hawkeye.observer (DNS and certificate)
```

The secrets go up with the first version, so the page never runs without them (heartbeats would be refused and the history would start with a false
outage). Later deploys can leave out `--secrets-file`: secrets are kept between versions.

Then add the two `STATUS_HEARTBEAT_*` settings to `prod` in Infisical and run `scripts/deploy.sh secrets-only` (or a normal release); the worker starts
sending heartbeats and "Monitoring and alerts" turns green within a minute.

**Later changes deploy themselves.** When a push to `main` changes anything in `status/`, `.github/workflows/deploy-status.yml` type-checks and
tests it, applies any new D1 migrations (`npm run migrate`; already-applied ones are skipped), then deploys (`npm run deploy`). It never touches the
Worker's secrets, which Cloudflare keeps between versions. Runs are in the Actions tab ("Deploy status page"), where it can also be run by hand. To
deploy from a laptop instead: `set -a; . ~/.hawkeye-secrets/status-deploy.env; set +a; npm run migrate && npm run deploy` in `status/`.

One-time setup for the workflow:

1. In Cloudflare (My Profile → API Tokens → Create Token), start from the **Edit Cloudflare Workers** template, add **Account → D1 → Edit**, and limit
   it to HawkEye's account and the `hawkeye.observer` zone. Use a new token for GitHub rather than the laptop's, so either can be revoked alone.
2. In GitHub (Settings → Environments), create an environment named `status` and add two environment secrets: `CLOUDFLARE_API_TOKEN` (the new
   token) and `CLOUDFLARE_ACCOUNT_ID` (on the Workers overview page in Cloudflare). Optionally add required reviewers for an approval click.
3. Keep a copy of the token in Infisical's `staging` environment next to the laptop's, never in `prod` (anything in `prod` is copied to the server).

Until the secrets are set, a run stops at "Check the Cloudflare secrets are set" with a message saying what is missing; nothing is deployed.

**Posting an incident.** Write for customers: what they notice, not what broke inside. Status is `investigating`, `identified`, `monitoring` or
`resolved` (which closes it). The page shows it within a minute.

```sh
S=https://status.hawkeye.observer; T="Authorization: Bearer $ADMIN_TOKEN"
curl -s -X POST $S/api/incidents -H "$T" -H 'Content-Type: application/json' \
  -d '{"title":"Alerts are delayed","status":"investigating","message":"Some alert emails are arriving late. Checks are running normally."}'
# → {"id":4}
curl -s -X POST $S/api/incidents/4/updates -H "$T" -H 'Content-Type: application/json' \
  -d '{"status":"resolved","message":"Delivery is back to normal. Delayed alerts were all sent."}'
```

Outages themselves are recorded automatically; an incident note is for explaining one. If a check was wrong (Cloudflare could not reach us but
customers could), say so in a note rather than deleting the outage: the numbers stay honest. To look at raw results:
`npx wrangler d1 execute hawkeye-status --remote --command "SELECT * FROM checks ORDER BY at DESC LIMIT 20"`.

**Planned maintenance.** Announce work that takes HawkEye down (a server reboot) before it starts. The page shows the window, with when it was
announced, from the moment it is created; downtime inside it is shown as maintenance and left out of the uptime (from the downtime and from the
time measured), and anything outside it, including an outage that runs past its end, counts as usual. Outages are still recorded as they happened.
A window must start now or later (it can never be backdated over downtime that already happened) and last at most 4 hours. Deploys don't need
one: `deploy.sh` swaps containers in seconds, and an outage needs two failed checks a minute apart.

```sh
S=https://status.hawkeye.observer; T="Authorization: Bearer $ADMIN_TOKEN"
curl -s -X POST $S/api/maintenance -H "$T" -H 'Content-Type: application/json' \
  -d '{"title":"Server reboot for a kernel update","message":"HawkEye may be unavailable for about 2 minutes.","starts_at":"2026-11-16T03:00:00Z","duration_minutes":15}'
# → {"id":1,"starts_at":...,"ends_at":...}     (starts_at: ISO 8601 with a time zone, or Unix seconds; or ends_at instead of duration_minutes)
curl -s -X POST $S/api/maintenance/1/end -H "$T"   # done early: ends it now. Before it starts: cancels it ({"canceled":true}).
```

**Rebooting the server.** (1) `cat /var/run/reboot-required.pkgs` and `sudo needrestart -r l`: if only services need restarting, restart those
instead. (2) Announce a window of about 15 minutes, ideally a day ahead and at a quiet time. (3) In the window: `sudo reboot`, then
`docker ps` once it is back (every container restarts by itself) and `scripts/smoke.sh https://hawkeye.observer`. (4) End the window early with
`/end` once all is well.

## Runbooks

Each section is linked from an alert in `deploy/prometheus-alerts.yml`.

### API errors

1. `docker compose logs --tail 200 api` (JSON; every request has a `request_id`, which is also in the `X-Request-Id` response header and in error-tracker events).
2. 5xx on one route only → look at that route's handler/logs. 5xx everywhere → check `/readyz` (database) and `hawkeye_db_pool_*` (pool exhausted? raise `DB_MAX_CONNS`, check for slow queries with `SELECT * FROM pg_stat_activity WHERE state <> 'idle' ORDER BY query_start`).
3. Latency up with CPU low → database. Latency up with CPU high on the API container → scale `api` replicas (they are stateless; sessions and rate limits are in PostgreSQL).
4. A burst of 429s: see `hawkeye_rate_limited_total` by scope; legitimate NAT'd offices can hit the per-IP limits (raise `AUTH_RATE_LIMIT_PER_MIN` / `GLOBAL_RATE_LIMIT_PER_MIN`).

### Database timeouts

HawkEye's own connections (API, scheduler, worker, regional workers) run with two limits (`internal/database`, `docs/plan-database-timeouts.md`):

- `DB_IDLE_TX_TIMEOUT` (default 60s) closes a transaction left open with nothing running, so a forgotten transaction can't hold back vacuum
  (the busy tables bloat while it is open) or keep its locks. Postgres ends that connection, and the pool replaces it.
- `DB_STATEMENT_TIMEOUT` (default 30s) cancels a statement that runs longer. The caller gets SQLSTATE 57014 (`canceling statement due to
  statement timeout`), which is logged and reported to Sentry like any other error. A job that legitimately needs longer raises the limit for its
  own transaction (`database.AllowLongStatement`).
- **Migrations** wait at most 10 s for a lock (`lock_timeout`), and have no statement timeout, because an index build can take minutes. A
  migration that needs a table busy with the site's queries would otherwise wait for them, with every later query queued behind it. One that
  times out (`canceling statement due to lock timeout`) is tried twice more, 15 s and then 30 s later. If it still can't get its lock, the
  migrate step puts the schema's version back to the one before (a timed-out file changed nothing: it runs as one transaction), so the deploy
  fails cleanly, rolls back, and the next deploy tries again. Nobody has to fix `schema_migrations` by hand.

  If one keeps failing, it needs a strong lock on a table that is rarely free: split it into smaller steps. Don't use
  `CREATE INDEX CONCURRENTLY` in a migration: it waits for every running transaction, including the 5-minute ones the long jobs are allowed, so
  under the 10 s limit it fails at random and leaves an invalid index behind. A plain `CREATE INDEX` on a large table blocks writes to it while
  it builds, so plan one on `check_results` for a quiet time.

`0` turns either one off. Backups (`pg_dump`) and migrations use their own connections and are not limited this way. Migrations give up waiting
for a lock after 10 s instead (`database.MigrationLockTimeout`).

**A statement timeout in Sentry** means a query that has grown slow, not a broken limit: find it (the error names the statement), look at its
plan, and fix the query or its index. Raise the limit for that one transaction only if the work is legitimately long and bounded.

### Free tools abuse

Symptoms: `HawkEyeFreeCheckersHeavyUse`, `HawkEyeFreeCheckersTurningPeopleAway` or `HawkEyeFreeCheckersClientsThrottled`. The SSL, website and security headers checkers (`POST /api/v1/tools/ssl-check`, `/tools/site-check` and `/tools/header-check`) are public and connect to hosts visitors name. The DNS lookup (`/tools/dns-lookup`) and the email check (`/tools/email-check`) are public too, but ask only Cloudflare's and Google's public resolvers; abuse of them costs their queries and our check slots, not a third party's server. The domain expiry checker (`/tools/domain-check`) asks domain registries, which the worker's daily expiry job also uses from the same address: a burst of `REGISTRY_BUSY` outcomes means the per-registry budget (20 a minute) is protecting that job.

1. Look at the API log: one `ssl check`, `site check`, `dns lookup`, `domain check` or `email check` line per request with the outcome (`up/ok`, `HOST_RATE_LIMITED`, `BUSY`, ...) and duration. Hosts are logged only at debug level (`LOG_LEVEL=debug`), which also shows which hosts are being asked about; client addresses are in the request log.
2. A spike of ordinary outcomes from many addresses is probably a link going around (or a crawler): nothing to do. Mostly `BUSY` or `RATE_LIMITED` from a few addresses is a script. The per-IP limits (10/minute, 40/hour) and per-host limit (5 fresh checks per 10 minutes) already contain it; a determined distributed abuser can still keep the 8 check slots busy, which affects only these tools (each has its own 8 slots). The website audit page (`/tools/website-audit`) sends one request to each tool at once, so audits show as matching rises on all five; a security report (`/tools/security-report`) sends one each to the SSL, headers, domain and email checks.
3. To stop it at once: set `DISABLE_FREE_TOOLS=true` and restart the API; all six endpoints then answer 503 and the pages say the tool is unavailable. Monitoring is unaffected.
4. To block an address, do it at the host firewall (`ufw deny from <ip>`) or in Caddy. If it keeps recurring, add a bot challenge to the two forms (for example Cloudflare Turnstile; the CSP in `deploy/Caddyfile` needs the script and frame origin) and verify the token in `handlers_tools.go` before calling the checker (`docs/security-review.md`, item 12).
5. A site owner who complains about requests from us: the requests are `GET /` with `User-Agent: HawkEye-StatusChecker/1.0 (+https://hawkeye.observer/tools/is-website-down)`, at most 5 per host per 10 minutes. Tell them they can block that user agent.

### TCP monitor abuse

TCP port monitors connect to `host:port` on 32 allowed ports (`docs/security.md#tcp-port-monitors`). A complaint about connections from our
addresses, or a burst of TCP monitors aimed at one network, is handled here.

1. Find the monitors behind a destination: `SELECT m.id, m.organization_id, m.url, m.tcp_port, m.created_at FROM monitors m WHERE m.kind = 'tcp'
   AND m.deleted_at IS NULL AND m.url = '<host or IP>' ORDER BY m.created_at;` For a sweep, group by organization:
   `SELECT organization_id, count(*), count(DISTINCT url) FROM monitors WHERE kind = 'tcp' AND deleted_at IS NULL GROUP BY 1 ORDER BY 3 DESC;`
2. To stop one organization's TCP checks at once: `UPDATE monitors SET enabled = false WHERE organization_id = '<org>' AND kind = 'tcp';`
   (the customer can resume them; if the account is abusive, suspend the account as for any other abuse).
3. A site owner who complains: each check only opens a TCP connection and closes it, and sends nothing: about once per 10 seconds per address
   from each worker, plus a re-check after a failure or a recovery (which always dials again). Tell them which of their addresses and ports are checked, and that the customer must be authorized to monitor them
   (Terms, acceptable use).
4. HawkEye's own servers are refused through `CHECK_DENY_OWN`, which every release works out (production's address and every linked
   regional worker's), plus any extra addresses in `CHECK_DENY_ADDRESSES`. A worker started with both empty logs the warning
   `CHECK_DENY_OWN and CHECK_DENY_ADDRESSES are empty: TCP port monitors may check HawkEye's own servers`.
5. **"HawkEye egress firewall CODE" is down** (healthchecks.io): after a release, that host's worker firewall did not pass `scripts/verify-egress.sh`
   (the message lists the lines marked FAIL), or could not be reloaded. The release itself is live, and the worker still refuses the same traffic in
   the application, so this is the second layer missing, not an open door. The deploy log (Actions, Deploy) shows the full output. The next release
   reloads and proves the rules again; to retry sooner, run the Deploy workflow from the Actions tab.
6. Rolling back migration 000060 refuses while any TCP monitor exists (it never deletes customers' monitors) and leaves `schema_migrations`
   marked dirty at version 59. After deciding what to do with those monitors, reset it with
   `UPDATE schema_migrations SET version = 60, dirty = false;` and run the rollback again.

### API key abuse

API keys (`Authorization: Bearer hk_…`) let scripts use the API as a person in one organization (`docs/api.md#api-keys`).

1. `hawkeye_rate_limited_total{scope="token"}` and `{scope="token-write"}` count requests refused by the per-key limits (120 a minute, 30 writes
   a minute). The request log shows the route and status; a key is never logged, but its owner can see its prefix and when it was last used on
   the API keys page.
2. To stop one key: the person (or the organization's owner) revokes it on the API keys page. To do it for them, in SQL:
   `UPDATE api_tokens SET revoked_at = now() WHERE prefix = 'hk_…' AND revoked_at IS NULL;` (the prefix is the first 10 characters).
3. To stop all keys at once: set `DISABLE_API_KEYS=true` and restart the API. Every request made with a key answers 503 `API_KEYS_DISABLED`;
   browser sessions and the app are unaffected, and the API keys page says keys are turned off. Keys work again when it is unset.
4. Expiry emails: the worker emails people 7 days before a key expires and when it does (`apitokens.ExpiryJob`, every 15 minutes, on the primary
   worker only). A missing email is in the worker log as `send API key expiry email failed`.
5. Private location agent keys never expire unless the owner sets a date; then the organization's owner is emailed 7 days before and on
   expiry (`privatelocations.KeyExpiryJob`, every 15 minutes, primary worker only). A missing email is in the worker log as `send agent key
   expiry email failed`.

### OAuth clients (connecting Claude)

Clients that may connect to the MCP server by signing in are registered by hand. The production database is reachable only inside the server's
Docker network, so run the command on the server, from the API image (it is built in next to `migrate`), in the deploy folder:

```sh
cd ~/hawkeye
docker compose --env-file .env.production -f deploy/docker-compose.prod.yml -f deploy/docker-compose.local-db.yml \
  run --rm --entrypoint /usr/local/bin/oauthclient migrate create -name Claude -redirect https://claude.ai/api/mcp/auth_callback
# … the same with `list`, or `disable <client-id>` (stops it and revokes every connection it holds)
```

Use the same Compose files as `scripts/deploy.sh`: production runs its database from `docker-compose.local-db.yml` (leave it out with a managed
database).

**Throttling.** Every Claude user's token requests reach `/oauth/token` from Anthropic's servers (`160.79.104.0/21`), so the per-IP limit there
(`OAUTH_TOKEN_RATE_LIMIT_PER_MIN`, default 1,200) is in effect a ceiling on all of Claude's token traffic. Access tokens last an hour, so it
covers tens of thousands of connected people. If `HawkEyeOAuthTokenThrottled` fires (`hawkeye_rate_limited_total{scope="oauth-token"}`), raise it
and redeploy; codes and refresh tokens are 256-bit random values, so the limit only guards against floods.

Locally, against a development database: `DATABASE_URL=... go run ./cmd/oauthclient create …`.

`create` prints the client ID and secret once; enter both in Anthropic's directory portal (Authentication step), which holds them for Claude.
Claude's web, desktop and mobile apps all use that one redirect URI (claude.com/docs/connectors/building/authentication, checked
2026-11-08). Claude Code doesn't use this client: it identifies itself with a Client ID Metadata Document on a loopback redirect, which HawkEye
doesn't support yet, so Claude Code users connect with an API key instead (`/docs/claude`). The worker deletes used and expired codes and
refresh tokens hourly, and connections revoked over 30 days ago. `DISABLE_API_KEYS` also stops OAuth (its tokens are API tokens).

### MCP server

`/mcp` serves Claude Code and other MCP clients with the same API keys (`docs/api.md#mcp-server`). `hawkeye_mcp_tool_calls_total{tool, outcome}`
counts tool calls (`ok`, `refused` for permission, plan, input and budget refusals, `error` for failures on our side) and
`hawkeye_mcp_tool_duration_seconds{tool}` their latency; an `error` outcome is also logged as `MCP tool failed` with the tool and organization.
The per-key limits and `DISABLE_API_KEYS` (see above) apply to it too.

### Security log

Owners read their organization's log under **Security log** in the account menu, and everyone reads their own sign-ins on the Account page
(`docs/security.md#security-log`). For support and investigations, read it on the server:

```
docker exec hawkeye-db-1 psql -U hawkeye -d monitoring -c "
  SELECT occurred_at, action, actor_type, actor_email, credential_name, target_type, target_name, details, host(ip)
  FROM audit_events WHERE organization_id = '<org id>' ORDER BY id DESC LIMIT 50"
```

Use `account_id = '<user id>'` for a person's own log, `credential_id = '<api key id>'` for everything one key (or, for a connected app, one grant) did,
and `request_id` to match an event with the API's request log line. Rows can't be changed (`audit_events is append-only`); they are removed after a year.

### Where sign-ups come from

Each new account records how its browser first found HawkEye (`signup_attributions`, `docs/security.md`): the `utm_*` tags or `?ref=` of the link, the
kind of ad click, the site that linked to us and the landing page. On the server:

```
scripts/signups.sh        # last 30 days: sign-ups by source (with how many verified and paid), then the 20 most recent
scripts/signups.sh 7      # last 7 days
```

"(not recorded)" means the visitor had analytics off (or Global Privacy Control on), or signed up before this was recorded (2026-11-12); "(direct)"
means no tag and no linking site. To count a campaign properly, give its links tags: `?utm_source=reddit&utm_medium=social&utm_campaign=launch`, or
`?ref=name` for directories. Google Ads links carry `gclid` (auto-tagging), which shows as source `google`, medium `cpc`, ad click `google_ads`.

### Multi-step API checks

A workflow's failure summary names the failing step. `error_category = 'workflow_config'` means the check is broken, not the customer's API (a value
no earlier step saved, or a path to save that isn't in the response): point the customer at the step. The worker logs `cannot load workflow` (and counts
`hawkeye_worker_errors_total{stage="secrets"}`) when a workflow's secrets can't be opened, which is the same `SECRETS_ENCRYPTION_KEY` problem as
*Stored credentials cannot be opened*. To see what a workflow did recently:

```
docker exec hawkeye-db-1 psql -U hawkeye -d monitoring -c "
  SELECT checked_at, success, error_category, error_summary, steps FROM check_results WHERE monitor_id = '<id>' ORDER BY checked_at DESC LIMIT 10"
```

### Security log writes failing

`HawkEyeSecurityLogWritesFailing`: changes are succeeding but some are missing from the log. The API logs `could not write to the security log`
with the action and the error. The usual causes are the database refusing writes (disk full, connections exhausted: see *Database growing* and
`HawkEyeDbPoolSaturated`), or a release that records an action the database's `action` check or the `audit` package doesn't know (a bug: the error
names the action). Nothing needs replaying; once writes succeed again new events are recorded. Note the window in case someone asks what happened in it.

### Locked out: lost authenticator app and recovery codes

Two-factor sign-in has no email recovery, on purpose. If someone has lost both their phone and their recovery codes, confirm who they are first
(they can reset their password through email, which proves the mailbox; also ask for something only the account holder knows, such as their plan,
recent invoices or monitor names). Then turn it off for them:

```sql
BEGIN;
UPDATE users SET totp_secret = NULL, totp_pending_secret = NULL, totp_enabled_at = NULL, totp_last_step = NULL WHERE email = '<address>';
DELETE FROM recovery_codes WHERE user_id = (SELECT id FROM users WHERE email = '<address>');
COMMIT;
```

If they own an organization that requires two-factor sign-in, they set it up again the next time they open it. Ask them to turn it back on.

### Settings were not refreshed (secret manager)

Symptoms: the deploy log says `the secret manager is unreachable`, `rejected our credentials`, or `the secrets are not acceptable`; or a change made in Infisical did not reach the server.
Run `scripts/sync-secrets.sh --check` on the VM: it fetches and validates without writing anything and says which. `unreachable` → Infisical or the network is down; releases carry on with the
settings already on the server, so nothing is urgent. `rejected our credentials` → the machine identity's client secret was revoked or rotated (or its role no longer reads `prod`): put a valid
one in `~/.hawkeye-secrets/.hawkeye-infisical.env` and run `scripts/rebuild.sh credentials --host <ip>`. `not acceptable` → it names the settings (never the values): fix them in Infisical.
To apply a change now: `ssh deploy@<ip> 'cd hawkeye && scripts/deploy.sh secrets-only'` (or the Deploy workflow with "Only apply changed settings"). Details: `docs/secrets.md`.

### Email delivery failing

Symptoms: `HawkEyeAlertEmailBacklog`/`HawkEyeAlertEmailFailing`. Delivery errors are in `notification_deliveries.last_error` (sanitized) and the worker log.
`smtp auth` errors → wrong `SMTP_USERNAME/PASSWORD` (rotated key?); `starttls`/certificate errors → wrong `SMTP_TLS` mode/port or a private CA (`SMTP_CA_FILE`); `451/452` → provider throttling (retried automatically with backoff);
`550/553` → bad recipient (marked failed, no retry). Deliveries retry for hours, so fixing the credential lets queued alerts go out; to push them now:
`UPDATE notification_deliveries SET next_attempt_at = now() WHERE status = 'pending';`. Account emails (verification, reset) are sent by the API process; their failures are logged as `send ... email failed`.

### Onboarding (lifecycle) emails

New accounts that verify their address but never add a monitor get up to three emails, 1, 3 and 7 days after verifying (`internal/lifecycle`). They are decided from the data at send time (no stage column, nothing scheduled), so someone who adds a monitor simply stops matching. Anyone who unsubscribed, has a disabled account, or verified more than 10 days ago is never mailed, so switching this on does not message old accounts.

**Turning it on.** It is off until `LIFECYCLE_FROM_ADDRESS` is set on the worker (for example `HawkEye <customer_support@hawkeye.observer>`). Before that: verify the sender's domain with the email provider (Resend: add the domain, create its DNS records, wait for _Verified_), and make sure `LIFECYCLE_REPLY_TO` (default: the From address) is a mailbox someone reads, because the 7-day email asks people to reply. To keep alert deliverability separate from engagement-driven mail, use a different domain or subdomain than `EMAIL_FROM_ADDRESS`. `LIFECYCLE_POSTAL_ADDRESS` adds a postal address to the footer if you decide you need one. Turn it off again with `DISABLE_LIFECYCLE_EMAILS=true` or by emptying `LIFECYCLE_FROM_ADDRESS`; nothing already sent is affected.

**Sending behavior.** Passes run every `LIFECYCLE_INTERVAL` (10m), at most 20 people per email per pass, one send per second (so a batch cannot use the provider's rate limit that alerts need), and never two of these emails within 48 hours to the same person. A temporary send failure ends the pass and is retried next pass; a permanent refusal (bad address) is recorded and not retried. Metric: `hawkeye_lifecycle_emails_total{kind,result}` (`sent|refused|failed`). Every email carries `List-Unsubscribe` / `List-Unsubscribe-Post` headers (one-click, `POST /api/v1/lifecycle/unsubscribe?token=...`, no session or CSRF token) and a footer link to `/unsubscribe`. Unsubscribing sets `users.lifecycle_opt_out_at` and affects only these emails.

**Measuring it.** Judge by what people do, not opens. Share of each signup week that added a first monitor within 7 days of verifying:

```sql
SELECT date_trunc('week', u.email_verified_at) AS week,
       count(*) AS verified,
       count(*) FILTER (WHERE EXISTS (SELECT 1 FROM organization_members om JOIN monitors m ON m.organization_id = om.organization_id
                                      WHERE om.user_id = u.id AND m.created_at < u.email_verified_at + interval '7 days')) AS activated
FROM users u WHERE u.email_verified_at IS NOT NULL GROUP BY 1 ORDER BY 1 DESC;
```

And who added a monitor after each email: join `lifecycle_emails` (`user_id`, `kind`, `sent_at`) to the first `monitors.created_at` of the user's organizations. Links in the emails carry `utm_campaign=<kind>`, so the analytics landing report shows the same split.

### Weekly summary email

Every Monday each verified member of an organization that has monitors gets a summary of the previous week (Monday to Monday, UTC): overall and per-site uptime (least available first, ten listed), incidents and downtime, the slowest sites, and certificates and domains expiring within 30 days (`internal/weeklysummary`). **On by default**; each person turns it off under Account → Email preferences or with the email's link (`/unsubscribe?token=…&list=weekly_summary`, which stops only this email). Someone in two organizations with monitors gets one email for each.

**Sending behavior.** Passes run every `WEEKLY_SUMMARY_INTERVAL` (15m) but send only from Monday 07:00 UTC until Wednesday 24:00 UTC: a worker that was down on Monday catches up, and nobody gets last week's summary at the end of the week. At most 200 per pass, one per second. A row in `weekly_summaries` (person, organization, week) is claimed before each send, so with several workers each email goes at most once; a temporary failure releases the claim and ends the pass, a permanent refusal is not retried. Sent from `LIFECYCLE_FROM_ADDRESS` (replies to `LIFECYCLE_REPLY_TO`) when set, so this bulk mail never affects the alert sender's reputation; otherwise from `EMAIL_FROM_ADDRESS`. `DISABLE_WEEKLY_SUMMARY=true` turns it off on a worker. Metric: `hawkeye_lifecycle_emails_total{kind="weekly_summary"}`.

**Who turned it off:**

```sql
SELECT count(*) FILTER (WHERE weekly_summary_opt_out_at IS NULL) AS receiving, count(*) FILTER (WHERE weekly_summary_opt_out_at IS NOT NULL) AS opted_out
FROM users WHERE email_verified_at IS NOT NULL;
```

Links in the email carry `utm_campaign=weekly_summary`.

### Milestone share cards

The app offers each member a one-time card to share a milestone on X or Telegram (docs/plan-share-milestones.md): the organization's first
monitor (recorded when it is created), 30 and 100 days of monitoring, high uptime over 30 days (Pro and Agency only, since Free keeps a week of
history) and the first incident resolved. A worker job (`internal/milestones`) finds all but the first every `MILESTONES_INTERVAL` (1h);
the uptime check reads 30 days of rollups per organization, so it runs at most once a day per worker. `DISABLE_MILESTONES=true` turns the job off
on a worker; a failing pass is logged and reported like other jobs. People turn the cards off under Account → Sharing.

**How the cards do:**

```sql
SELECT ms.kind, count(*) AS shown, count(*) FILTER (WHERE v.action LIKE 'shared_%') AS shared, count(*) FILTER (WHERE v.action = 'dismissed') AS dismissed
FROM milestone_views v JOIN milestones ms ON ms.id = v.milestone_id WHERE v.shown_at > now() - interval '30 days' GROUP BY ms.kind;
```

Shared links carry `utm_source=x` or `telegram`, `utm_medium=social` and `utm_campaign=milestone_<kind>`.

### Status pages on customers' own domains

Agency status pages can be served on a customer's subdomain (`docs/plan-status-page-domains.md`; customer guide at `/docs/status-page-domains`).
The primary worker re-checks claimed domains (`DISABLE_STATUS_PAGE_DOMAIN_CHECKS` turns that off) and emails the organization's owner when one goes
live, needs attention, works again or stops after 7 days of wrong records. Metric: `hawkeye_status_page_domain_checks_total{result}`
(`ok|problem|no_answer|error`); a run of `no_answer` across many domains points at our resolver, not at customers.

```
docker exec hawkeye-db-1 psql -U hawkeye -d monitoring -c "
  SELECT d.hostname, d.state, d.last_error, d.last_checked_at, d.next_check_at, p.slug, p.published
  FROM status_page_domains d JOIN status_pages p ON p.id = d.page_id ORDER BY d.updated_at DESC LIMIT 20"
```

`next_check_at` empty on a `pending` row means verification gave up after 3 days; the owner presses **Check now** (or you set `next_check_at = now()`).
Certificates are obtained by Caddy on a name's first visit: `docker compose logs web | grep -i 'obtain'` shows issuance and its errors. Names that
are not verified never get one (the TLS handshake fails), which is expected for scanners and typos.

### Private location agents

Symptoms: `HawkEyeAgentResultsRefused`, or customers whose private locations all went offline at once. Agents run on customers' machines and
call `/api/v1/agent` (`docs/plan-private-locations.md`).

1. `hawkeye_agent_results_total{outcome}`: `invalid` is a malformed result (the job runs again), `error` a failure to record it (the API
   log has the error, as for the worker's own results). Many `invalid` right after an agent release points at that release: compare the
   agent versions on the Private locations page of affected organizations and fix the agent or the server's checks in a release.
2. All locations offline together (`hawkeye_private_locations{state="offline"}` jumps while `hawkeye_agent_claims_total` falls): the
   agent API or Caddy is down for agents, not the customers. Check API errors and Caddy first.
3. One customer's agent: their key may be revoked or expired (the agent logs "HawkEye refused the agent key"; the security log shows
   `agent_key.expired`), or their network blocks it. The public troubleshooting page is `/docs/private-locations`.
4. **A vulnerability in the agent.** The Terms ("Agent software") promise to address it, publish an update and notify affected customers
   of material ones. Fix it, push an `agent-v*` tag (the release workflow publishes the signed binaries and image), and check the release.
   Then on the staff page, **Agent security notices**: write the title, the details (what was wrong, who could exploit it, any sign it
   was used) and the fixed version, preview, and send. It emails the owner of every organization with an agent older than that version,
   or one that hasn't reported a version yet, naming that organization's outdated agents, one email a second from the worker
   (`privatelocations.AdvisoryJob`). The staff page shows progress; one notice is sent at a time. Owners can't turn these emails off,
   so use it only for security fixes. If the fix also needs the server to refuse old agents, raise `agentversion.Min` in a release after the
   fixed agent is published (step 5).
5. **Raising the oldest supported agent** (`internal/agentversion`, `Min`). Release the agent first, then change `Min` in a server release.
   Agents below it are refused (426 `AGENT_TOO_OLD`), their locations go offline once with an alert that says to update, the page and
   monitors show "update needed", and each owner gets one email after 10 minutes (`privatelocations.UpdateNoticeJob`, primary worker).
   Expect `hawkeye_private_locations{state="offline"}` to rise by the number of outdated agents and fall as customers update; the staff
   page's outdated-agent list (Agent security notices) shows who is behind.

### Feature waitlists

"Get notified" sign-ups for coming-soon features (`internal/waitlist`, [API](api.md#feature-waitlists-get-notified)). Only confirmed sign-ups count; unconfirmed ones are dropped by the hourly clean-up once their 48-hour link expires.

```sql
SELECT feature, count(*) FILTER (WHERE confirmed_at IS NOT NULL) AS confirmed, count(*) FILTER (WHERE confirmed_at IS NULL) AS pending,
       count(*) FILTER (WHERE user_id IS NOT NULL) AS customers
FROM waitlist_entries GROUP BY feature ORDER BY confirmed DESC;
```

The same counts are on the staff page (below).

**Announcing a launch** is a button on the staff page, once the feature is live in production: **Announce launch** shows how many confirmed people
will get the email and the email itself, and **Send to N people** confirms it. The worker then sends each confirmed address one fixed email
(`waitlist.AnnounceJob`, one a second) and deletes the address after it is sent; a failing send is retried 5 times with a growing pause, then the
address is deleted and counted as failed. Unconfirmed sign-ups are deleted without an email. The feature then refuses new sign-ups
(`FEATURE_LAUNCHED`) and can't be announced twice. Each feature's link in the email is `waitlist.Links`.

**Adding or removing a feature** takes a migration (the table's `CHECK`), `waitlist.Features` and `waitlist.Links`, and `web/src/comingSoon.ts` (the landing page's cards, or only the `WaitlistFeature` type for one offered elsewhere). Remove a feature's card when it launches.

### Staff page

`/admin` shows feedback on AI analyses (helpful or not, by category and confidence, with the latest misses and the facts each was given), a few
numbers about the service (organizations, paying ones by plan, monitors by kind, incidents this week, analyses this month), the feature
waitlist, with **Announce launch** (above), **Agent security notices** ("Private location agents" below), **Account limits** (next paragraph), and **Import gaps**: imports previewed and applied in the last 30 and 90 days, and per reason code
in how many imports it came up, for how many items, and how many moved anyway or were left (the order to close gaps in), split by service, with how often a month the checks that couldn't move ran where the service says (browser checks: `docs/plan-browser-checks.md`). It is linked from nowhere and answers like a missing page to anyone else: the server returns exactly
the 404 of an unknown path (same body, no CSRF cookie, because the staff check runs before CSRF), and Caddy serves `/admin` with HTTP 404 (it
isn't in the `@app` list), so only staff see it render.

**Account limits** raises a limit for one account above what its plan includes: monitors, checks a minute, team members, status pages and how many
of them are on their own domain, client links, tracked domains, multi-step API checks, private locations and AI analyses a month
(`plans.OwnLimits`; the values are rows of `account_limits`). Find the account by its owner's email address or its organization ID, both of which
the customer can tell you, and set the number. It applies at once; **Use the plan's** undoes it. A limit can only be raised, and only one the plan
has. It belongs to the plan it was set on: an account that moves to another plan, or stops paying, gets that plan's limits, and has the raised one
again if it comes back. Undoing it below what an account uses removes nothing: the account only can't add more. The change is in your own security
log (`account.limit_changed`, with the start of the organization's ID) and in the organization's as a change by HawkEye, without your name or
address (`organization.limit_changed`).

**Granting access:** add the person's email address to `ADMINS` (comma separated) in the secret manager and run a settings-only deploy (Actions,
Deploy, secrets only). The account needs a verified email address and two-factor sign-in turned on, and the session must be one signed in since two-factor was turned
on (sign out and back in after turning it on); without these, the page stays a 404. Each
opening is recorded in that person's own security log (`account.staff_page_viewed`), each announcement as
`account.waitlist_launch_announced`, and each agent security notice as `account.agent_advisory_sent`.

### OTLP export

Pro and Agency organizations can have HawkEye send each check of a monitor with trace context to their own OpenTelemetry endpoint (API keys page,
`internal/otlpexport`, `docs/plan-tracing.md`). Workers, regional ones too, add each recorded check to `otlp_span_queue` (at most 10,000 per
organization); the primary's `otlp_export` job sends them, up to 100 checks of one organization per request, and is the only process that opens the
endpoints' encrypted headers. Nothing to set: it runs whenever the primary does.

- **A customer says nothing arrives.** Their setting (`otlp_exports`) shows `last_success_at` and `last_error` in the app, where they can also send a
  test span; most problems are theirs to fix (a wrong path, a refused key, an endpoint on a private network or on port 4318, which HawkEye can't
  reach). Check the monitor has trace context on: only those are exported.
- **The queue grows.** `SELECT organization_id, count(*), min(created_at) FROM otlp_span_queue GROUP BY 1`. One organization's slow or failing
  endpoint waits in backoff without holding up the others; spans over an hour old are dropped. Rows with a `locked_until` long past mean the job
  stopped mid-batch: they are claimed again on their own.
- **`dropped_full` rises.** An organization's endpoint has been failing for a while and its queue is full; its new checks are not exported until it
  drains. Nothing to do on our side.

### Monthly PDF reports

Pro and Agency can download a PDF uptime report for any website (Reports page, or the monitor's page): uptime, confirmed downtime, a day-by-day chart and the incident list for a calendar month in UTC. The PDF is drawn in Go (`internal/reportpdf`, the `go-pdf/fpdf` library), so there is no browser or other program to run, and a report is generated when asked for and never stored. A month is refused if it is older than the plan's history (its results would be partly deleted and the report wrong), and the month in progress is a "so far" report. Agency can add a name and a logo (`organization_branding`); the logo is validated and re-encoded on upload (PNG or JPEG only, 512 KB, 2000 x 2000 pixels, never SVG), and is printed only while the plan includes branding: after a downgrade it is kept but the reports go back to the HawkEye look.

**Monthly email.** An organization that turns it on (Reports page) gets, on the first pass after the month ends (an hour after midnight UTC, then hourly until sent), one email per owner with one PDF per website that had checks that month, 20 PDFs per email (larger accounts get "part 1 of 3" and so on). It is sent by the worker through the normal sender (`EMAIL_FROM_ADDRESS`) and only to verified owners; the owner forwards each PDF to the client. Nothing is ever sent to the agency's clients. Switch off with `DISABLE_MONTHLY_REPORTS=true`; `MONTHLY_REPORT_INTERVAL` (default 1h) is how often a pass runs. Metric: `hawkeye_monthly_report_emails_total{result}` (`sent|refused|failed`).

**Safe to repeat.** `monthly_report_emails` records each owner's email before it is sent (so nobody gets one twice, even with several workers or after a crash), and `monthly_report_runs` marks a month finished. A temporary mail failure releases the record and the next pass retries; a refused address is recorded and not retried. An organization whose plan no longer includes reports is skipped without being marked, so upgrading later in the month still sends that month's reports.

**Known limits.** Text is printed in the Western European character set of the standard PDF fonts: a site named in Cyrillic or Chinese prints with replacement marks (its PDF still works). Reports use UTC months, not the client's time zone. Re-sending a month already sent means deleting its `monthly_report_runs` and `monthly_report_emails` rows.

## Troubleshooting

More specific runbooks:

### Certificate warnings are not arriving

Warnings use the same queue as outage alerts, so first follow *Alerts are not arriving*. Then check what the monitor knows: `SELECT ssl_expires_at, ssl_checked_at, ssl_notified_bucket, ssl_notified_for FROM monitors WHERE id = '…';`.
`ssl_expires_at` null means no check has read a certificate (an `http://` URL, a failing TLS handshake that is not an expiry, or no check has run yet). `ssl_notified_bucket` is the smallest warning bucket already queued for that certificate;
the delivery rows are `SELECT * FROM notification_deliveries WHERE event_type = 'ssl_expiry' AND monitor_id = '…';`. A bucket is handled even if nobody could be notified at the time (no verified, enabled recipient), and is never re-sent: to repeat a warning,
`UPDATE monitors SET ssl_notified_bucket = NULL, ssl_notified_for = NULL WHERE id = '…';` and the next check queues it again for the current bucket.

### A customer's status page domain doesn't work

1. Its state (query above). `pending` with "TXT record wasn't found": the record is missing, misnamed (a provider that adds the domain itself turns
   `_hawkeye.status.client.com` into `_hawkeye.status.client.com.client.com`), or not yet visible; `dig TXT _hawkeye.<name>` shows what the world sees.
2. "points somewhere other than HawkEye": `dig <name>` must end at `domains.hawkeye.observer` or at our address. A proxied record (Cloudflare's
   orange cloud) resolves to the proxy instead: it must be DNS only.
3. Active but the browser shows a certificate error: check Caddy's log for that name (Let's Encrypt limits are 50 certificates per registered
   domain a week, and port 80 must be reachable for the HTTP challenge). `curl -sv https://<name>/ -o /dev/null` from outside shows the handshake.
4. Active and published but 404: the plan may no longer include custom domains (the claim is kept, nothing is served).

### Domain expiry is missing or wrong

Warnings use the same queue as outage alerts, so first follow *Alerts are not arriving*. Then ask what HawkEye knows: `SELECT name, status, expires_at, source, unavailable_reason, checked_at, failure_count, last_error, next_check_at, notified_bucket FROM domains WHERE organization_id = '…';`.
`status = 'pending'` with `next_check_at` in the future means it has not been looked up yet (workers run the job every `DOMAIN_CHECK_INTERVAL`, default 10 m; check `DISABLE_DOMAIN_CHECKS` and that a worker is up). A domain beyond the plan's `max_domains` (the oldest are tracked) is listed but never looked up.
`status = 'unavailable'` is the registry's answer, not a fault: see `unavailable_reason`. To see what the registry says, `curl -s https://rdap.org/domain/example.com | jq '.events'` (RDAP) or `whois example.com | grep -i expir` (WHOIS, which the worker reads on port 43, so that must be reachable from the worker network). WHOIS output differs by registry; if a registry writes the date in a form `ParseWHOISExpiry` does not know, add the key or layout in `internal/domains/whois.go`.
`failure_count > 0` with `last_error` means the lookups are failing (it keeps showing the last good date): a timeout or rate limit from the registry, or a blocked address (`destination not permitted`, which would mean the registry resolved to a private address). A bucket is handled even if nobody could be notified at the time and is never re-sent; to repeat a warning,
`UPDATE domains SET notified_bucket = NULL, notified_for = NULL WHERE id = '…';` and the next lookup queues it again for the current bucket. To look a domain up now, `UPDATE domains SET next_check_at = now() WHERE id = '…';`.

### Sentry shows nothing

Sentry receives only unexpected *errors* (uncaught API errors and panics, failures and panics of every background job, permanently failed alert deliveries, billing webhook failures). Background jobs run through `internal/jobs`, so they all report the same way: tagged `component=<job>` (such as `rollups`, `notifications`, `scheduler`), plus `panic=true` for a panic. A job that panics is not stopped: the worker or API logs `<job> panicked` with the stack and the job carries on after its usual wait. A check that panics goes back to the queue with a backoff and counts in `hawkeye_worker_errors_total{stage="panic"}`. A few jobs whose failures are routine (the status page heartbeat, the heartbeat intake mark, ad conversions) only log a warning, but their panics are still reported. It gets no logs, no performance data and nothing from the browser, and an ordinary customer-site outage, a 4xx or a failed login is not an error, so an empty Issues list on a healthy system is normal.
The one thing sent on purpose, errors or not, is a **start notice**, and it goes to Sentry's **logs**, not to Issues, so it raises no alert and does not use the error quota. Each time the API and the worker start, each logs `Hawkeye version <APP_VERSION> is being deployed at <UTC time>` at the info level, with the attributes `event=start`, `component=api|worker` and `version` (the commit `scripts/deploy.sh` deployed). Find it under **Explore > Logs** in Sentry; search `event:start`, or filter on `component` or `version`. It is how a deploy, a rollback or a restart shows up, and it proves that both processes can reach Sentry. Logs are not grouped by version (that is what Issues do), so read them as a timeline. Like errors they are scrubbed, and the machine's host name is removed. Because it is sent on every start it also appears for restarts that are not releases (a server reboot, `deploy.sh secrets-only`, a crash loop). If a deploy leaves no start notice in Logs, error tracking is off or unreachable (follow the steps below), or Logs is not enabled for the Sentry project or plan.
To check the setup, with the compose command used by `scripts/deploy.sh`:

1. `... logs api worker | grep "error tracking"`: `error tracking enabled sentry_host=… sentry_project=…` shows where events go (the project number must be the one you are looking at in sentry.io); `error tracking disabled` means `SENTRY_DSN` is empty in `.env.production`; `does not look like a DSN` means it is mangled. The key part of the DSN is never logged.
2. `... exec api /usr/local/bin/api sentry-test` sends one labeled test event and says whether Sentry accepted it. It exits 0 only when it was delivered, and prints the SDK's complaint otherwise (a wrong key or a deleted project gives a refusal, a blocked network a timeout). The event appears under Issues, tagged `component=sentry-test`, within a minute.
3. If the test is delivered but real errors never appear, that is usually good news. Also check the environment filter in Sentry (events are tagged with `APP_ENV`, normally `production`).

### Stored credentials cannot be opened

Alert `HawkEyeCredentialsUnreadable` (`hawkeye_worker_errors_total{stage="secrets"}`), worker log line `cannot open monitor credentials`. Monitors that use authentication are **not being checked**: the
worker retries them and records no result, deliberately, so customers get no false outage alerts. Cause: the worker's `SECRETS_ENCRYPTION_KEY` is missing, differs from the API's, or was changed after
credentials were saved (the error says "wrong key or value moved"). Fix: restore the original key in `.env.production` for **both** `api` and `worker` and restart them; checks resume on their own.
If the key is truly lost, the stored credentials cannot be recovered: clear them (`UPDATE monitors SET auth_type='none', auth_secret=NULL, auth_username=NULL, auth_header_name=NULL WHERE auth_secret IS NOT NULL;`),
generate a new key (`openssl rand -base64 32`) and tell affected customers to enter their credentials again. Rotating the key on purpose has the same effect, so there is no routine rotation: do it only after a suspected leak.

### Billing is out of sync with Stripe

(1) Look at their organization's row and recent events:
`SELECT s.status, p.code, s.provider_subscription_id, s.last_synced_at FROM subscriptions s JOIN plans p ON p.id = s.plan_id WHERE s.organization_id = '…';` and
`SELECT provider_event_id, event_type, status, attempt_count, last_error, received_at FROM billing_webhook_events ORDER BY received_at DESC LIMIT 20;`
(2) No events at all → the webhook is not reaching us: check the endpoint URL/secret in Stripe (Workbench → Webhooks → Event deliveries), TLS, and `invalid_signature` counts.
(3) Events `received` with `last_error` → processing is failing (Stripe API unreachable, unknown price → check `STRIPE_PRICE_*` on **both** api and worker, conflicting subscription).
(4) Events `failed` → fix the cause, then `UPDATE billing_webhook_events SET status='received', attempt_count=0, next_attempt_at=now() WHERE status='failed' AND id='…';`
(5) Fastest repair for one organization: the owner (or you, via the API as them) calls `POST /api/v1/billing/sync`, which re-reads the subscription from Stripe.

### OpenAI Ads conversions

The browser pixel and the server both report sign-ups (`registration_completed`), checkouts (`checkout_started`) and first paid periods
(`subscription_created`) to OpenAI Ads, with the same event id, so OpenAI counts each once (`internal/adconversions`, `docs/security.md`).
The server side is off until `OPENAI_ADS_API_KEY` is set (Ads Manager → Conversions → the pixel's data source → Conversions API key; add it in
Infisical and apply with `secrets-only`). The API then records events in `ad_conversion_events` (only for visitors who have analytics on) and the
primary worker sends them every 30 seconds. The worker logs "OpenAI Ads server-side conversions off" while the key is missing.

- **Check it works:** `SELECT event_type, status, attempt_count, last_error, occurred_at FROM ad_conversion_events ORDER BY created_at DESC LIMIT 20;`
  and `hawkeye_ad_conversions_total`. Ads Manager's "No recent server-to-server events" warning clears within a day of the first `sent` row.
- **`failed` with `HTTP 400`:** OpenAI refused that event's contents (the other events in its batch were still sent). Read `last_error`, fix the
  payload in `internal/adconversions`; those events are not resent.
- **Pending with `HTTP 401`/`403`:** the key is wrong or was revoked. Replace it in Infisical; events keep retrying for up to 10 attempts (about 6
  hours apart at most) and those older than 7 days are marked `expired`, because OpenAI refuses them.
- **A purchase was not reported:** it is only reported when that organization's checkout was recorded in the 7 days before Stripe confirmed it
  (the buyer had analytics on, and the key was set). This is deliberate: a webhook has no browser, so the checkout is the record of the buyer's choice.
- Rows are deleted 30 days after they were recorded, and with the account or organization.

### Database growing

Check `hawkeye_retention_last_success_timestamp_seconds`, the worker log lines "retention pass complete / failed", and that
`DISABLE_RETENTION` is not set on every worker. Table sizes: `SELECT pg_size_pretty(pg_total_relation_size('check_results'));` (and `check_results_packed`, `check_rollups`, `check_rollup_days`; the totals are about 1.5% of what the results would take as rows at 60-second checks and under 1% at 30-second ones). A first pass after a long gap deletes in
batches of `RETENTION_BATCH` (default 5000) with 50 ms pauses, so it can take a while but does not block checks or the API. Run a pass by restarting a worker, or lower `RETENTION_INTERVAL` temporarily.

### Packed history

Check results stay as rows in `check_results` for 3 days and are then packed into `check_results_packed`, one row per monitor, location and UTC day
(`docs/plan-packed-history.md`). Customers see the same history either way. The job runs hourly on workers that run retention, starting 30 minutes after
the worker does, and only packs days whose hourly totals are built, so it waits when the rollup job is behind.

- **Look up old results by hand:** `check_results` only has the last 3 days. For a count by day:
  `SELECT day, region, n FROM check_results_packed WHERE monitor_id = '<id>' ORDER BY day DESC;` For one day's results:
  `SELECT p.day + x.at_ms * interval '1 ms' AS utc, x.code, x.ms, x.summary FROM check_results_packed p, unnest(p.at_ms, p.codes, p.ms, p.summaries) AS x (at_ms, code, ms, summary) WHERE p.monitor_id = '<id>' AND p.day = '2026-12-01';`
- **Errors:** worker log "packing a monitor's day failed" (with the monitor and day) and `hawkeye_worker_errors_total{stage="pack"}`. That monitor's
  results stay as rows, still readable, and are tried again every hour.
- **Going back to a release before packing** hides results older than 3 days until the newer release runs again (`docs/deployment.md`, *Rollback*).

### Hourly and daily totals (rollups)

Uptime, status pages, the response-time chart (buckets of an hour or more), monthly reports and weekly summaries add up `check_rollups`, one row per
monitor and UTC hour, instead of every result (`internal/rollups`). A job beside the scheduler adds up each hour 15 minutes after it ends and moves
`rollup_state.through`; readers use totals before it and raw results after it, so a stopped job makes pages slower, never wrong.

- **First deploy:** the job builds totals for all existing history from the oldest result, 6 hours per transaction with short pauses, so
  `hawkeye_rollup_lag_seconds` starts high and falls. Pages get faster as it goes.
- **Response-time histograms (`ms_hist`, migration `000062`):** each hour's totals include a 40-bucket histogram of its response times, for
  "slower than usual" alerts (`docs/plan-anomaly-baselines.md`). Hours added up before the migration have none. After the first deploy with it,
  the job rebuilds the last 14 days of those, 500 monitor-hours per step, once it is caught up. Check that it finished:
  `SELECT count(*) FROM check_rollups WHERE ms_hist IS NULL AND hour >= now() - interval '14 days';` stays near 0 (hours whose results are
  already gone keep NULL).
- **Rebuild everything** (after restoring results from a backup, or if totals are ever in doubt): `UPDATE rollup_state SET through = NULL, seen_id = NULL;`
  The job starts over from the oldest result, packed or not, and replaces each hour that still has results; readers read raw results until it is done. Hours
  whose results are gone (monitors checked more often than once a minute keep results for 30 days, totals for the plan's history) keep their totals.
- **Daily totals** (`check_rollup_days`, migration `000093`): each UTC day of hourly totals added up again, a little after 01:15 UTC the next day,
  for long ranges. `rollup_state.days_through` says up to when; readers use hours after it. The first deploy builds them from the hourly totals, 7 days
  per transaction. Rebuilding everything (above) rebuilds them too. Only the days, without touching the hours:
  `UPDATE rollup_state SET days_through = NULL, days_seen_id = NULL;` They also rebuild by themselves after running an older release that doesn't know them.
- **Late results** (a heartbeat's missed deadlines recorded when the worker comes back) are found by id (`rollup_state.seen_id`) and their hour is
  added up again on the next step.
- Errors: worker log "rollups failed", `hawkeye_worker_errors_total{stage="rollup"}`.

### Response-time baselines

What each website, API, TCP and multi-step monitor usually takes at each UTC hour of the day, for "slower than usual" alerts
(`docs/plan-anomaly-baselines.md`). A job beside the rollup job (`internal/baselines`, on workers running the scheduler) learns them from the last
14 days of hourly histograms (7 on Free) into `monitor_baselines`, every 6 hours per monitor, and at once when a monitor's request changes.

- **Status:** `hawkeye_baselines{status="learning|ready|frozen"}`. A new monitor stays `learning` (no alerts) until it has 3 days and 500
  successful checks. `frozen` means a "slower than usual" slowdown is open, so the job leaves it alone.
- **One monitor:** `SELECT status, computed_at, learn_from, window_from, checks, p90_ms, limit_ms FROM monitor_baselines WHERE monitor_id = '…';`
  (index 0 of each array is 00:00 to 01:00 UTC).
- **Learn one again from scratch** (after fixing bad data): `DELETE FROM monitor_baselines WHERE monitor_id = '…';` The next step (at most 10
  minutes) computes it from its window.
- Errors: worker log "baselines failed", `hawkeye_worker_errors_total{stage="baseline"}`.

### Slowdown shadow mode

Before "slower than usual" alerts are released, `internal/slowshadow` replays each new check result against its monitor's baseline exactly as the
alerts will, and records the slowdowns that would have opened in `slowdown_shadows`. **Nobody is alerted.** It does freeze, unfreeze and relearn
baselines as the alerts will. The staff page (`/admin`, "Slower than usual (shadow mode)") compares the result with the release bar: 95% of monitors
would get fewer than 2 alerts a month.

- **Started:** `SELECT started_at, last_id FROM slowdown_shadow_state;` It starts at the newest result when first deployed and never replays
  history. Each step reads up to 20,000 result ids (about 35 ms at 1,000 monitors).
- **Events:** `hawkeye_usual_slowdowns_shadow_total{event="opened|recovered|new_normal|stopped"}`.
- **Turn it off:** `DISABLE_SHADOW_SLOWDOWNS=true` on the workers running the scheduler. Turning it on again later carries on from where it
  stopped, so it catches up on the results in between.
- **Start over** (after tuning the limit): `TRUNCATE slowdown_shadows, slowdown_shadow_speed; UPDATE slowdown_shadow_state SET last_id = NULL,
  started_at = NULL; UPDATE monitor_baselines SET status = 'ready', computed_at = 'epoch' WHERE status = 'frozen';`
- Ended shadow slowdowns are deleted after 30 days. Errors: worker log "slowdown shadow failed", `hawkeye_worker_errors_total{stage="shadow"}`.

### History is missing

Their plan's window applies (`plans.history_retention_days`): 7 / 90 / 365 days. After a downgrade older data is deleted on the next pass and cannot be restored (restore from a backup if absolutely necessary).

### Uptime shows not enough data

Fewer than 5 completed checks exist in the window (new monitor, paused monitor, or a window beyond the retained history).

### Alerts are not arriving

(1) Is the monitor's incident open? `SELECT * FROM incidents WHERE monitor_id = '…' ORDER BY started_at DESC LIMIT 3;`
(2) Were deliveries created? `SELECT d.event_type, d.status, d.attempt_count, d.last_error, s.destination FROM notification_deliveries d JOIN notification_settings s ON s.id = d.notification_setting_id WHERE d.incident_id = '…';`
No rows means no enabled, verified recipient existed when the incident opened (check `notification_settings.verified_at`/`enabled`), or the
monitor was flapping (`incidents.alerts_paused`; its `flapping` alert is on the `flap_episodes` row: `WHERE d.flap_episode_id = …`). A
`pending` row with `group_held` is waiting, at most `ALERT_GROUP_WINDOW`, to be sent with others.
`pending` with a future `next_attempt_at` is a retry waiting for backoff; `failed` has the sanitized reason in `last_error`.
(3) Is a worker running (the dispatcher lives in `cmd/worker`)? In development the email provider is `console`, so mail appears in the worker log, not a mailbox.
To retry a failed delivery now: `UPDATE notification_deliveries SET status='pending', attempt_count=0, next_attempt_at=now() WHERE id='…';`

These are customers' alerts. For our own alerts not reaching Telegram, see *Metrics unreachable* below and `docker logs hawkeye-alertmanager-1`.

### ntfy alerts are delayed

Anonymous posts to ntfy.sh (no access token) all come from HawkEye's server address, and ntfy.sh limits each address (a burst of 60, then one
every 5 to 10 seconds). So the dispatcher paces them itself, `internal/notifications/ntfy.go`: a burst of 40, then one every 12 seconds, outages
before recoveries. A paced delivery isn't an attempt: it stays `pending` with a later `next_attempt_at` and no `last_error`.
`hawkeye_ntfy_requests_total{outcome="paced"}` counts them. A few during a wide outage are expected; a steady rate means ntfy.sh customers have
outgrown the shared allowance. **HawkEyeNtfyRateLimited** means ntfy.sh refused posts anyway (another sender on our address, or ntfy.sh lowered its limit):
the deliveries retry after ntfy's `Retry-After` or the usual backoff, whichever is longer. Lower the pacing in `newNtfyPacer` if it persists,
and recommend an access token from a paid ntfy.sh plan to the customers affected (a paid ntfy account is limited by its own allowance; a free
account still shares the address's). Self-hosted ntfy servers and posts with a token are never paced. Find the destinations:
`SELECT organization_id, label FROM notification_settings WHERE channel = 'ntfy' AND label LIKE 'ntfy.sh%' AND label NOT LIKE '%with a token';`

### What did HawkEye see? (failure snapshots)

An incident's snapshot: `SELECT checked_at, region, facts, step_name, changes, locations, body_excerpt IS NOT NULL AS has_excerpt, body_cleared_at
FROM incident_snapshots WHERE incident_id = '…';` (no row for heartbeat and DNS incidents, or a check that connected nowhere). Each location's last good
response it was compared with: `SELECT region, facts, fingerprint, updated_at FROM monitor_last_good WHERE monitor_id = '…';` (none until a good
check after creation, or after its request or locations were edited). Never decrypt or read a customer's `body_excerpt` while supporting them: it is response text the customer chose to keep for their
own team, and the app shows it to them. Retention clears excerpts 30 days after the incident resolves (`hawkeye_retention_deleted_total{table="snapshot_excerpts"}`).

### AI incident analysis

Runs in the worker (primary only) when `ANTHROPIC_API_KEY` is set and `AI_ANALYSIS_ENABLED` isn't `false`; the API offers the switch on the same
conditions. `hawkeye_ai_analyses_total{status}` counts runs (`done`, `declined`, `failed`, `retry`, `over_limit`, `off`) and
`hawkeye_ai_analysis_tokens_total{direction}` the tokens they used (about 1,500 in and a few hundred out each).
`hawkeye_ai_analysis_model_seconds{result}` is how long the model took to answer, and `hawkeye_ai_analysis_latency_seconds` the time from the
outage being confirmed (or "Analyze again") to the analysis being stored, for runs done on the first attempt: queue wait plus the model. They decide
phase 2 of `docs/plan-ai-incident-analysis.md` (holding the outage alert for its analysis). p95 over a week:
`histogram_quantile(0.95, sum by (le) (rate(hawkeye_ai_analysis_model_seconds_bucket{result="done"}[7d])))`, and the same for
`hawkeye_ai_analysis_latency_seconds_bucket`. The database has the end-to-end figure too: `SELECT percentile_cont(0.95) WITHIN GROUP (ORDER BY
extract(epoch FROM finished_at - requested_at)) FROM incident_analyses WHERE status = 'done' AND attempts = 1 AND finished_at > now() - interval '7 days';`. **HawkEyeAIAnalysisFailing**
fires when more runs fail or are retried than succeed over 15 minutes: check Anthropic's status page and that the key is valid (the worker logs
`incident analysis unavailable` with the error). To stop spending during a provider incident, set `AI_ANALYSIS_ENABLED=false` and redeploy:
queued runs wait, and run when it's back on. A stuck run: `SELECT status, attempts, run_at, locked_until FROM incident_analyses WHERE incident_id = '…';`
(a `running` row past `locked_until` is taken over by the next poll). An organization's usage this month: `SELECT count(*) FROM ai_analysis_usage
WHERE organization_id = '…' AND created_at >= date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';`. Prompts and answers are never logged.

### Metrics unreachable

`HawkEyeMetricsUnreachable`, `HawkEyeMetricsMissing` or `HawkEyeAlertRulesFailing`: some alert rules can no longer fire, so treat this as a blind spot, not noise.

1. `scripts/alerts.sh targets` shows each target and the last scrape error.
2. `worker` times out or is refused: the egress filter is probably blocking Prometheus. `sudo deploy/egress-filter.sh status` must show a rule with `-s 172.30.10.6/32` and
   `--dport 9090`; if not, `sudo systemctl restart hawkeye-egress`. Also check that `docker inspect hawkeye-prometheus-1` shows 172.30.10.6 on the `hawkeye_checks` network.
3. `HawkEyeMetricsMissing` for `api` or `worker`: that container is not running (`docker compose ps`), or it is not on the network Prometheus looks on (`backend` for the API,
   `checks` for the worker).
4. `HawkEyeAlertRulesFailing`: `docker logs hawkeye-prometheus-1 | grep -i "rule"` names the rule; fix it in `deploy/prometheus-alerts.yml` and run `scripts/check-alerting.sh`.
5. healthchecks.io says "HawkEye alerting" is down: Prometheus or Alertmanager is not running (`docker compose ps`), or Telegram keeps refusing our messages (a revoked bot
   token, or the bot was removed from the chat). `docker logs hawkeye-alertmanager-1 | grep -i telegram` shows Telegram's answer. Fix the setting, deploy `secrets-only`, then
   `scripts/alerts.sh test page`.

### Checks are not running

(1) Is a worker up? `hawkeye_worker_last_poll_timestamp_seconds`, `/healthz`. (2) Is a scheduler running
(`DISABLE_SCHEDULER` unset on at least one instance)? (3) Look at lag and queue metrics:
```sql
SELECT count(*) FILTER (WHERE status='queued') queued, count(*) FILTER (WHERE status='running') running,
       count(*) FILTER (WHERE status='running' AND locked_until < now()) expired_leases FROM check_jobs;
SELECT count(*) AS overdue, min(next_check_at) FROM monitors
 WHERE enabled AND deleted_at IS NULL AND next_check_at <= now();
```
### Jobs stuck running

Expected briefly. If `expired_leases > 0` and nothing reclaims them, no worker is polling. Expired leases are
reclaimed automatically; no manual action is needed. To force a retry: `UPDATE check_jobs SET locked_until = now() - interval '1 second' WHERE status='running';`

### Queue full (backpressure)

Raise `WORKER_CONCURRENCY` (default 30; the worker's pool follows it), add worker instances, or raise `QUEUE_MAX_DEPTH`. To see what a change costs before
making it, run `cmd/loadtest` against a throwaway database sized like production (`docs/plan-sub-minute-checks.md` has the method and results). Each check holds one
goroutine and one database connection only while claiming/recording, not while waiting on the website.

### A DNS monitor fails but the record looks right

DNS monitors ask the worker's resolver, so a recent change shows up only once the old record's TTL expires there: compare with `dig <name> <type> @<resolver>`, using the resolver the worker uses. Other common causes are a TXT value in different case (TXT comparison is case-sensitive) and a `blocked` result, which means the name resolves to a non-public address. The answers are deliberately not stored, so the check history cannot show what was returned. Rising `dns` failures across many DNS monitors point at the resolver, not at customers: see *Many dns or timeout failures across unrelated sites*.

### Many blocked failures for one monitor

The target resolves to a private/reserved address or redirects to one; this is the SSRF guard working. Tell the customer.

### Many dns or timeout failures across unrelated sites

Suspect worker-side DNS or egress networking, not the customers' sites. The canary (below) already stops these from becoming false outages.

### Canary: our own network is down

HawkEye checks customers' sites from one server. If that server's network or DNS breaks, every check fails, so the worker double-checks: when a check fails in a way our own network could cause
(`dns`, `connect`, `timeout`, `other`; never an HTTP error status, a failed assertion or a certificate error), it probes three independent public endpoints (Cloudflare, Google, Apple; the same
SSRF-safe client and DNS path customers' checks use). If most of them are unreachable too, the result is **dropped, not recorded**: no failed row in the history, no streak, no incident, no alert,
and the job is completed so the monitor's next scheduled check counts normally. The verdict is reused for 15 s, so a burst of failures causes one round of probes. A background probe every `CANARY_INTERVAL`
(default 60 s) keeps `hawkeye_canary_up` current.

- **Seeing it:** `hawkeye_canary_up == 0` (alert `HawkEyeCanaryImpaired`), `hawkeye_checks_total{result="inconclusive"}`, and the worker log lines `canary: this server cannot reach ...` / `the network is back`.
- **What to do:** it is a problem on the server, not on customers' sites. Check DNS from the worker network (`docker run --rm --network hawkeye_checks curlimages/curl -sI https://www.cloudflare.com`), the egress filter
  (`scripts/verify-egress.sh`; the resolver IPs in `ALLOW_DNS` must be the server's real ones) and the provider's status page. Monitors are not being checked meanwhile; they catch up when it recovers.
- **Settings:** `CANARY_URLS` (comma-separated https URLs; empty = the three built-in ones; `off` disables the canary and logs a warning at startup) and `CANARY_INTERVAL` (at least 10 s). A strict majority of the
  endpoints must answer for the network to count as healthy. Using endpoints you do not control means they can change: if one is retired, replace it here.
- **Limits:** a monitored site that is truly down at the same moment our network fails is noticed on its next check once the canary recovers. A canary outage never hides a real failure it cannot rule out: an
  inconclusive canary (canceled, or no endpoints configured) counts as healthy.

### Wipe a poisoned queue

(safe: the scheduler re-enqueues due monitors): `DELETE FROM check_jobs;`

## Tuning

Deploys (`internal/deploys`): the check after a deploy runs inside the API request (at most 10 monitors, about 20 s), so it needs `REQUEST_TIMEOUT`
of at least 30 s (the default). Limits are in code: 30 deploy starts an hour and 120 finishes or checks an hour per organization. A burst of
`deploy-check:org` rate-limit refusals usually means a pipeline retrying in a tight loop; the security log (`deploy.*`) shows which key.

`JOB_LEASE` must exceed the longest check: 30 s max timeout plus connection setup. Raising `FAILURE_THRESHOLD` reduces false alarms and delays detection by one interval per step
(the immediate re-check covers only the second failure; any further ones wait for their intervals).

`ALERT_GROUP_WINDOW` (default 2 min; 30 s to 15 min, or 0 to turn grouping off for the installation) is how long, after an alert reaches a
destination, further alerts of the same kind wait to be sent there together (`docs/plan-alert-grouping.md`). The first alert is never held. The flap
job (`incidents.FlapJob`, every 30 s on workers that run the dispatcher) ends flap episodes; its errors are logged as `flap failed`.
To see why a flapping monitor's outage sent no alert: `SELECT started_at, alerts_paused, flap_episode_id FROM incidents WHERE monitor_id = '…'
ORDER BY started_at DESC LIMIT 5;` and `SELECT * FROM flap_episodes WHERE monitor_id = '…' ORDER BY started_at DESC LIMIT 3;`.

`RECHECK_DELAY` (default 15 s; 5 s to 5 min, or 0 to turn re-checks off for the installation) is how long after a healthy monitor's first failure the
same location checks it again (`docs/plan-immediate-recheck.md`), and likewise after a down monitor's first success, to confirm the recovery.
Shorter alerts sooner but is more likely to land in the same blip. A monitor checked every 30 seconds or faster uses a third of its interval instead
(10 s at 30 seconds, 5 s at 15, which no plan allows yet), never below 5 s (`results.recheckDelay`); a 15 s `RECHECK_DELAY`
would never fit before its next check. A re-check reuses the job's queue row, so it adds no queue depth; at most one runs
per failure streak or recovery streak.

`CHECK_DENY_OWN` lists HawkEye's own public addresses: the production host and every linked regional host. `scripts/deploy.sh` writes it on every
release (`scripts/regions.py apply-deny`), and `scripts/regional-sync.sh` gives every worker the same list. `CHECK_DENY_ADDRESSES` (comma-separated
IP addresses or CIDR ranges; empty by default) is for any extra addresses, set in the secret manager. TCP port monitors refuse both lists exactly
like private addresses, so a customer can't point one at HawkEye's own services. An entry that is neither an address nor a range stops the process
at startup. Only the worker runs TCP checks.
