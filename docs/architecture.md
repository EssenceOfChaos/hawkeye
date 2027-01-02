# Architecture

## Approach

A modular monolith: one Go module, one PostgreSQL database, and separately runnable processes that share
`internal/` packages. No microservices, no Kubernetes.

## Current state (Phases 1–8)

```
cmd/api        REST API process (Echo)
cmd/migrate    applies embedded SQL migrations
cmd/oauthclient registers OAuth clients for the MCP server (Claude's connector)
cmd/loadtest   measures what the engine and history queries cost at a given check interval (docs/plan-sub-minute-checks.md), what private location agents' long polls cost (`agents`, docs/plan-private-locations.md), and how long an outage takes to reach an alert (`detect`, docs/plan-fifteen-second-checks.md), on a scratch database
internal/auth          register/login/sessions/password reset/email verification (Argon2id, hashed tokens); social.go: sign-in with Google, GitHub and X (linking, confirming, sign-in methods)
internal/socialauth    the Google, GitHub and X OAuth clients (PKCE): the address to send the browser to, and the code turned into an identity
internal/organizations tenant access; every query scoped by membership; removing members and leaving
internal/invitations   team invitations: an emailed, single-address link that adds a member (seats are held by pending invitations)
internal/oauth         OAuth 2.1 for the MCP server: registered clients (cmd/oauthclient), consent, codes with PKCE, rotating refresh tokens, revocation; access tokens are API tokens of their own kind
internal/mcpserver     the MCP server (POST /mcp, mounted in internal/httpapi/mcp.go): 18 tools over the same services as the REST handlers, acting as the API key's person with the same checks
internal/twofactor     two-factor sign-in: TOTP (RFC 6238, codes used once), sealed secrets, hashed recovery codes, and an owner's requirement for their organization (7-day grace per member)
internal/adconversions sign-ups, checkouts and purchases reported to OpenAI Ads' Conversions API from the server (with consent), next to the browser pixel; sent by the worker
internal/attribution   how a new account found HawkEye (campaign tags, ?ref=, kind of ad click, linking site, landing page), cleaned and stored at sign-up
internal/audit         the security log: append-only events (who, with which key or app, from where), an owner's organization log and each person's account log, 365 days
internal/apitokens     API keys: create (shown once, hashed), list, revoke, authenticate as a person in one organization with their current role; emails before and when keys expire (worker)
internal/plans         plan catalog + the entitlement service (all limit decisions live here)
internal/monitors      monitor CRUD, validation, soft delete, per-organization scoping
internal/imports       importing from another monitoring service: the preview (items, questions, notes) and the reason codes that count gaps (docs/plan-uptimerobot-import.md)
internal/imports/uptimerobot  UptimeRobot's v3 API: a read-only client (rate limits, its own next links only), reading a whole account, mapping it to a preview (pure), and comparing its plan's list price with HawkEye's (docs/plan-uptimerobot-savings.md)
internal/imports/checkly  Checkly's API: a client that only sends read requests, reading a whole account (scripts are dropped while reading), mapping it to a preview (pure), and its price comparison (docs/plan-checkly-import.md)
cmd/worker             monitoring engine process: scheduler + check workers + metrics endpoint (:9090)
internal/safehttp      SSRF-safe HTTP client (see docs/security.md)
internal/checks        runs one check (`Check` for websites, `CheckDNS` for DNS records, `CheckTCP` for TCP ports (worker only, connect-only, results shared per `IP:port` for 10 s), `RunWorkflow` for multi-step API checks, in workflow.go: values passed between steps, redaction), classifies errors, and the pure state rule (`Apply`); no database code, so the private location agent carries none
internal/checkspec     a loaded check ready to run (`Spec`, which also travels to private location agents as JSON) and `Execute`
internal/results       records results: `Store.Record` applies them to monitor and location state in one transaction with incidents, slowdowns, DNS changes and re-check decisions
internal/queue         durable PostgreSQL job queue (claim / lease / complete / release)
internal/scheduler     finds due monitors, enqueues jobs, jitter, backpressure
internal/worker        bounded-concurrency polling loops, metrics sampler
internal/privatelocations  private locations (docs/plan-private-locations.md): locations within `plans.max_private_locations`, agent keys (`hka_`, SHA-256 hashes only, two live per location); a location's jobs and results use region `pl:<id>`; the scheduler marks locations beyond the plan `over_plan` (oldest kept) and pauses monitors left with none; a sweeper in the worker (`Sweeper`, migration `000080`) opens and closes `private_location_outages` when an agent is silent for 90 s, sends `location_offline`/`location_online` alerts and keeps `monitors.locations_offline`; `results.Store` counts only online locations toward the quorum; `KeyExpiryJob` (primary worker) emails the owner before an agent key's expiry date and logs its expiry; an agent below `agentversion.Min` is refused and its calls don't count as contact, `update_needed_since` marks the location and `UpdateNoticeJob` emails the owner once. The app's page is `/private-locations`, the owner's API `/api/v1/private-locations`, and `internal/monitors/private.go` validates monitors that run only from private locations (private targets allowed) and names each location's state on the monitor page
internal/agentapi      the API agents use, `/api/v1/agent/*` (agent keys only): claim (a long poll over `queue.ClaimRegion`), results (accepted only while the location still holds the lease, every field bounded, recorded through `worker.Finish`) and config; `internal/agentproto` is its wire format
internal/agentversion  the oldest agent HawkEye serves (`Min`) and `TooOld`; imports nothing of HawkEye, so the agent API, the private locations store and the alerts share it
cmd/agent              the private location agent customers run (`internal/agent`): claims and runs checks with `internal/checks` under the customer's own allow and deny lists (`agent.Rules`, enforced on the agent; cloud metadata always refused, loopback only when listed, any port), reports results in batches; released by `.github/workflows/agent-release.yml` on `agent-v*` tags
internal/metrics       Prometheus metrics
internal/incidents     incident engine (opened/resolved inside the result transaction), incident queries, and incident updates (notes posted on an incident, shown on status pages; migration `000032`)
internal/heartbeats    heartbeat (cron job) monitors: records pings from /ping/<token> as check results (`results.Store.RecordTx`), and a sweeper in the worker records missed deadlines and runs that started (/start) but didn't finish; never schedules a check
internal/clientlinks   client view-only links (docs/plan-client-links.md): one per tag, only a SHA-256 hash of the token stored; the public view (`View`, built from rollups like status pages, cached 30 s by token hash and cleared on any change) behind /api/v1/public/client?token=
internal/cronschedule  heartbeat cron schedules (Kubernetes' parser, IANA time zones) and when a heartbeat is next due: `Expect.Deadline` after a ping, `AfterMiss` after a missed run; used by pings, the sweeper, edits and resuming
internal/statuspage public status pages (`/status/<slug>`; migration `000014`, several per organization up to `plans.max_status_pages` since `000022`; 30 s cache; exposes only owner-chosen monitor names, states, daily uptime and incident times), internal/maintenance windows (rule in SQL: `in_maintenance`, migration `000013`; `results.Store.Record` skips state changes and incidents while one applies), internal/notifications recipients + confirmation, enqueue (idempotent), email rendering, webhook/Slack channels (`channels.go`: sealed URLs, signing, SSRF-safe delivery; migration `000012`), retrying dispatcher
internal/reports       range resolution (plan-clamped), check-based uptime, bucketed series, check history, dashboard summary, monthly report data
internal/reportpdf     draws a monthly uptime report as a PDF (plain Go, standard fonts, its own charts)
internal/branding      an organization's report branding (name and logo on PDF reports) and the monthly report email setting
internal/monthlyreport emails owners last month's PDF reports on the 1st, when they asked for it (worker)
internal/weeklysummary the Monday summary email (uptime, incidents, slowest sites, expiring certificates and domains) (worker)
internal/lifecycle     onboarding emails that nudge new accounts toward their first monitor (worker)
internal/milestones    milestones worth sharing (first monitor, 30 and 100 days, uptime, first incident resolved) and which card each person sees (worker job, API)
internal/badges        public uptime badges (SVG, opt-in per monitor, addressed by a random token)
internal/incidentdraft AI-drafted incident updates with Claude, opt-in per organization on paid plans; never posts anything itself
internal/incidentanalysis AI incident analysis: the likely cause of an outage from its failure snapshot, written by Claude in the worker; opt-in, monthly allowance per plan
internal/waitlist      "Get notified" sign-ups for coming-soon features
internal/imports       imports from other services (docs/plan-uptimerobot-import.md): the preview, its questions and gap counts, storage in `imports` (migration `000071`, credentials sealed for 24 hours) and applying through the monitor, destination, maintenance and status page services, once; `import_source`/`import_source_id` on those tables stop anything being made twice. `internal/imports/uptimerobot` and `internal/imports/checkly` each read an account with a key they don't keep and map it
internal/retention     batched per-plan data retention + credential housekeeping (runs inside cmd/worker)
internal/packed        check results older than 3 days packed by monitor, location and UTC day (check_results_packed, docs/plan-packed-history.md): the job that packs them, and packed.Rows, which readers use to read them as rows
internal/rollups       hourly totals of check results (check_rollups, with a response-time histogram) and daily totals of those (check_rollup_days), built by a job beside the scheduler, and rollups.Source, which readers use to combine them with raw results
internal/baselines     what each monitor's response times usually are at each UTC hour (monitor_baselines), learned from the rollups' histograms by a job, for "slower than usual" alerts: with `monitors.slow_usual` on, `results.Store` uses the hour's limit as the slow-response threshold
internal/slowshadow    shadow mode for those alerts until they are released: replays new results against the baselines and records the slowdowns that would have opened (slowdown_shadows), without alerting
internal/billing       Stripe: provider interface (+ SDK implementation and fake), checkout/portal/cancel/resync, signed webhook intake, event processing
internal/email         Sender interface (console, in-memory and SMTP senders)
internal/account       data export, account deletion, change password
internal/contact       the public contact form (triage topics, support email, acknowledgment)
internal/domains       domain registration expiry: RDAP + WHOIS lookup, warnings, per-plan limits (see Domain expiry below)
internal/regions       the configured check locations (CHECK_REGIONS)
internal/statusbeat    the primary worker's heartbeat to HawkEye's own status page (status/, a Cloudflare Worker that checks HawkEye from outside)
internal/ratelimit     shared PostgreSQL fixed-window rate limiter
internal/canary        tells our own network trouble apart from a customer's site being down
internal/errtrack      optional Sentry error tracking (scrubbed)
internal/healthcheck   container health probes
internal/secrets       AES-256-GCM sealing of stored credentials and webhook URLs
internal/publichost    reads a typed host name into a public one (no IPs, credentials or odd ports), for the free tools and DNS monitors
internal/toolguard     abuse limits shared by the free checkers: result cache, concurrency cap, per-host budget, deadline
internal/sslcheck      the SSL certificate checker: reads and verifies the certificate a host presents on port 443
internal/sitecheck     the website status checker: one GET / of a public host, with status, timing and verdict
internal/domaincheck   the free domain expiry checker: a domain's registration (no contact details) from internal/domains' RDAP and WHOIS clients, with a budget per registry
internal/headercheck   the free security headers checker: one GET / through safehttp, the response's security headers graded (no body, no cookie values)
internal/dnslookup     the free DNS lookup: a public name's records, asked of public resolvers over DNS-over-HTTPS (never this server's resolver)
internal/emailcheck    the security report's email check: a domain's SPF and DMARC records read through internal/dnslookup, each judged (nothing connects to the domain)
internal/discovery     "set up from your domain": proposes monitors (home page, health endpoint, api subdomain, MX) from outside
internal/validation    field-level validation error
internal/testutil      per-test isolated, migrated PostgreSQL databases
internal/e2e           one acceptance test of the whole system (API, engine, incidents, alerts, billing webhooks, account deletion)
internal/config    env loading + validation (fails fast, no production fallbacks)
internal/logging   slog (JSON in production, text otherwise)
internal/database  pgx pool + golang-migrate
internal/httpapi   Echo wiring: request ID, logging, recover, body limit, timeout, error envelope, /healthz, /readyz
migrations/    versioned SQL, embedded via go:embed
web/           React + TypeScript (Vite, Vitest): the public site (landing, /monitoring campaign page, free tools, legal pages, status pages), sign-in, and the app (dashboard, monitors, incidents, alerts, domains, maintenance, billing, account)
```

- `/healthz` is liveness only. `/readyz` pings PostgreSQL (2s timeout) and returns 503 without internal details on failure.
- All errors use `{"error": {"code", "message", "details"}}`; unhandled errors are logged server-side and returned as `INTERNAL_ERROR`.

## Monitoring engine (Phase 4)

Readers of history (uptime, status pages, charts, monthly and weekly reports) don't add up `check_results` directly: `internal/rollups` keeps hourly
totals per monitor, and `rollups.Source` combines them with raw results for the partial hours at either end of a range and anything newer than
`rollup_state.through`, so answers are the same as adding up raw results (an equivalence test checks every reader). Only the check history list and
incidents read raw results. Why: `docs/plan-sub-minute-checks.md`.

The same job adds up each complete UTC day of hourly totals in `check_rollup_days`. `rollups.SpanFor` splits a range into whole days, the hours around
them and raw results; its `daily` argument says up to when the reader can use whole days (a chart with points of less than a day can't). Why and
how: `docs/plan-daily-totals.md`.

Raw results are in two tables. `check_results` has a row each for the last 3 days; older ones are packed in `check_results_packed`, a row per monitor,
location and UTC day, in about a tenth of the space and with nothing left out. A query that may look back further than 3 days must read both
(`packed.Rows`, `UNION ALL`). Why and how: `docs/plan-packed-history.md`.

A monitor's stats can be reset (`monitors.stats_since`): `rollups.Source`, `reports.Results` and the incident queries of the monitor's page, status
pages and client links count from that instant, the rollup part from the first whole hour after it and raw results for the hour before. Nothing
is deleted, so clearing the date restores the history. Why: `docs/plan-monitor-actions.md`.

```
monitors.next_check_at ──► scheduler.Tick ──► check_jobs ──► worker.ProcessOne ──► check_results
   (due, enabled,           (SKIP LOCKED,      (UNIQUE per     (Claim w/ lease,     + monitors.current_status,
    not deleted)             jitter, cap)       monitor)        safehttp check)      counters, last_*_at
```

- **Scheduling:** `Tick` locks due monitors with `FOR UPDATE SKIP LOCKED`, so any number of schedulers cooperate. The effective
  interval is `max(stored, plan minimum)`, evaluated by `plans.EffectivePlans` (the batch form of `plans.EffectivePlan`) at scheduling time. The next run is
  `now + interval + jitter` (jitter up to 10 % of the interval, at most 30 s); after downtime there is no catch-up burst. A tick writes its whole
  batch with a fixed number of statements (one `INSERT … unnest` for the jobs, one `UPDATE … unnest` for the next runs), however many monitors
  and regions it holds.
- **Queue durability:** jobs live in PostgreSQL. A claim sets a lease (`JOB_LEASE`, default 2 m, validated ≥ 1 m so it exceeds the longest
  possible check). If a worker dies, the lease expires and another worker reclaims the job. Jobs that exhaust `JOB_MAX_ATTEMPTS`
  are dropped (the scheduler re-enqueues the monitor on its next interval, so nothing is permanently lost).
- **Bounded queue:** one outstanding job per monitor and region (`UNIQUE(monitor_id, region)`), plus `QUEUE_MAX_DEPTH`. At the cap the scheduler stops
  enqueuing (backpressure metric) and monitors simply become overdue (scheduler-lag metric) rather than the queue growing.
- **Worker:** `WORKER_CONCURRENCY` loops; shutdown stops claiming but lets in-flight checks finish and be recorded.
  Results for monitors deleted or paused mid-flight are discarded.
- **Transactionality:** `Store.Record` locks the monitor row, inserts the `check_results` row and updates status and counters in one transaction.
- **What counts as down (documented, explicit):** transport failures (DNS, connect, TLS, timeout, blocked, too many redirects) always
  fail a check. For HTTP responses, with `expected_status_codes` set the final status must be one of them (an exact code, or a class
  such as `2xx`; `checks.StatusCodes`); otherwise any final status below 400 is success (`500` is an HTTP failure, `404` is a failure unless expected). Redirects are followed and the final status counts.
  `response_time_ms` is the time until response headers arrive. When the status passes, every assertion must hold on the response
  body (the first failure is recorded as `assertion`). The body is read only when there are assertions, at most 1 MiB, and never stored.
  Credentials (`auth_secret`) are only sent to the monitored host: they are dropped on a redirect to any other host.
- **Status transitions:** configurable `FAILURE_THRESHOLD` (default 2) consecutive failures confirm an outage; `RECOVERY_THRESHOLD`
  (default 2) consecutive successes confirm recovery; `unknown → up` on the first success. `Store.Record` returns the `Transition`
  (`WentDown` / `Recovered`) that Phase 5 will turn into incidents and notifications inside the same transaction.
- **Immediate re-check (migration `000051`, `docs/plan-immediate-recheck.md`):** a first failure of a healthy location on a healthy monitor sets
  `Outcome.Recheck` (`results.wantRecheck`): the worker then calls `queue.Recheck`, which puts the *same* job row back with `run_at = now() +
  Outcome.RecheckAfter` (`RECHECK_DELAY`, default 15 s, or a third of the interval for a faster monitor, 10 s at 30 seconds and 5 s at 15: `results.recheckDelay`), `attempts = 0` and `recheck = true`, instead of deleting it. Reusing the row keeps `UNIQUE (monitor_id, region)`,
  adds nothing to queue depth, and the scheduler skips the region meanwhile; if the worker dies first, the lease expiry runs it as an ordinary check.
  The re-check's result counts toward the streaks as usual (so it confirms or clears the failure), but is stored with `check_results.recheck` and left
  out of uptime, response times, rollups and slow-response streaks. Per monitor, `monitors.recheck` is `auto` (only when every request is GET, HEAD
  or OPTIONS, including a workflow's steps; DNS lookups qualify), `always` or `off`; heartbeats never re-check. No re-check while the monitor or the
  location is down, from a re-check, during maintenance, or when the next scheduled check is within twice the delay (30-second checks).
  The other way too: a first success of a down location on a down monitor is re-checked (when `RECOVERY_THRESHOLD` is above 1), so the
  recovery streak completes in seconds instead of an interval later and an hourly monitor's incident doesn't stay open an extra hour.
- **Timing breakdown (migration `000052`, `docs/plan-timing-breakdown.md`):** `safehttp` resolves host names and dials checked addresses
  itself, so `httptrace` never sees DNS or connect: `safehttp.WithPhases` puts a `Phases` accumulator on the request context, `dialContext` adds
  the DNS lookup and connect time (including failed attempts on other addresses), and `checks.run` adds the TLS handshake and the server's wait
  (`WroteRequest` to `GotFirstResponseByte`) from `httptrace`. Every phase is summed over all hops of a redirect chain; a phase still in progress
  when the request fails counts up to the failure. Stored as `smallint` columns on `check_results` (NULL without a breakdown) and as sums plus
  `phase_count` in `check_rollups`, so `rollups.Source` gives averages from raw results and totals alike. `incidents.SlowStarted` compares the
  confirming check with the monitor's week before its slow streak (`usualTimings`) and stores the explanation in `slowdowns.cause`.
- **Failure snapshots (migration `000058`, `docs/plan-failure-snapshots.md`):** `checks.run` builds `ResponseFacts` for every request that
  opened a connection (allowlisted headers, size, the server address `dialContext` connected to, certificate issuer, timings); workflow steps pass
  theirs through the run's redactor. Nothing new is stored with the check result. A successful, counting check writes the facts to
  that location's `monitor_last_good` row only when `Fingerprint()` changes (status, final URL, media type, stable headers, server network, certificate, size in
  25% steps). Per location, because CDNs and geo-DNS answer each location from other servers; a failure is compared with the same location's. On `WentDown` the store passes an `Outage` (the confirming `Result`, its region,
  each location's state) to `incidents.Engine.Opened`, which writes `incident_snapshots` in the same transaction: the facts, `checks.Compare`
  against the last good response and the week's average timings, and, when `capture_failure_body` is on, the excerpt sealed with the incident ID
  as context (the worker's engine has the secrets box; the API's heartbeat store doesn't need it). The dispatcher joins the snapshot for outage
  deliveries only and never selects the excerpt. Editing a monitor's request or its locations deletes its `monitor_last_good` rows; retention clears excerpts 30 days after resolution.
- **Trace links (migration `000076`, `docs/plan-tracing.md`):** with `trace_context` on, `checks.run` sends `traceparent` (a workflow run shares one
  trace ID across its steps, `Target.traceID`). The snapshot keeps the confirming check's `trace_id`; readers (check history, `incidents.LoadSnapshot`,
  the dispatcher) fill the monitor's `trace_url` template with `checks.TraceLink` when they read, so editing the link updates old results too.
- **OTLP export (migration `000077`, `internal/otlpexport`, `docs/plan-tracing.md`):** `Result.SpanID` and each `StepOutcome`'s request fields
  (never stored) carry what `traceparent` sent. After `Store.Record`, `worker.exportSpans` calls `otlpexport.Enqueue`: one statement that checks the
  monitor's `trace_context`, the organization's enabled `otlp_exports` row and the plan, and adds the check to `otlp_span_queue` unless 10,000 wait.
  The primary's `otlpexport.Job` claims up to 100 rows of one organization (`FOR UPDATE SKIP LOCKED` plus a lease), opens the headers with the
  secrets box, builds OTLP/HTTP JSON (`build`: a root span, a client span per request with the `traceparent` span ID, phase spans under it) and
  POSTs it outside any transaction; then it deletes the rows, or backs them off (429/5xx, up to 5 attempts), and records `last_success_at` or
  `last_error` on the setting.
- **Cause keys (migration `000065`, `docs/plan-shared-cause-grouping.md`):** `incidents.Engine.Opened` also stores `incident_cause_keys`: short keys
  for what the outage might share with the organization's other outages (`ip:`, `net:`, `domain:`, `provider:` and its answer, `fail:`), worked out by
  the pure `incidents.CauseKeys` from the snapshot's facts, the location's last good response and the monitored address. Monitors behind a
  recognized CDN or host get no `ip:` or `net:` keys, since providers share addresses among customers. Each row carries the organization and the
  incident's start, indexed together, so looking up related outages never leaves the organization. The dispatcher's load query reads each alert's keys (a flapping alert's
  from the episode's latest outage); `notifications.sharedCause` picks the strongest key covering every alert, or at least 3 and four fifths of
  them, for grouped outage, recovery and flapping messages; and `notifications.loadRelated` finds, for a single outage alert, the other open
  outages sharing a key among the monitors the destination is routed to (its tags, or all), for the "also offline" line. `incidents.Related`
  serves `GET /incidents/:id/related`, MCP `get_incident` and the list's `related_count` from one SQL fragment (`relatedFrom`, 30 minutes either
  side), and `incidentanalysis.RelatedFrom` turns the same groups into address-free phrases and counts for the AI analysis.
- **AI incident analysis (migration `000059`, `docs/plan-ai-incident-analysis.md`):** `incidents.Engine.Opened` inserts a `pending`
  `incident_analyses` row in the incident's transaction when the organization turned analysis on and a snapshot was saved (after the flapping
  check, so suppressed outages aren't analyzed). The row is the job: `incidentanalysis.Job` (in `cmd/worker`, primary only) claims it with
  `FOR UPDATE SKIP LOCKED` and a 2-minute lease, then admits it under a per-organization advisory lock (setting, plan, monthly allowance and hourly
  limit) by inserting its `ai_analysis_usage` row keyed by `(incident_id, requested_at)`, so a run taken over after a crash isn't counted twice. It
  calls the model with a 1-minute deadline and stores the result; a declined or failed run deletes its usage row. `Request` (the app's "Analyze
  again") resets the row to `pending` with a new `requested_at`. The dispatcher joins a `done` analysis into recovery deliveries.
- **Incidents and alerts (Phase 5):** `Store.Record` calls `incidents.Engine` inside its transaction. `WentDown` opens an incident (partial unique
  index: one open per monitor) and enqueues one `notification_deliveries` row per enabled, verified recipient; any move into `up` closes an
  open incident and enqueues recovery deliveries. Status, incident and deliveries therefore commit atomically
  (`TestIncidentAndNotificationsCommitAtomicallyWithTheResult`). The dispatcher (in `cmd/worker`) sends them; see `docs/api.md` for retry rules.
- **Grouping and flapping** (migration `000057`, `docs/plan-alert-grouping.md`): the dispatcher claims a delivery in a transaction and, for a groupable
  kind and channel, locks the destination's `notification_settings` row (`FOR NO KEY UPDATE`), so two dispatchers can't both think an alert is the
  first. An alert due within `ALERT_GROUP_WINDOW` of the last one of its kind sent there is held once (`group_held`), and when due it is sent with
  every other due alert of that kind to that destination as one message (`notifications.Group`). `incidents.Engine.Opened` counts the monitor's
  incidents in the last hour: the third opens a `flap_episodes` row and queues `flapping` deliveries; later incidents join it with
  `alerts_paused`. `incidents.FlapJob` (every 30 s, beside the dispatcher) closes episodes under the monitor's row lock, the same lock recording a
  result takes.
- **Reporting (Phase 6):** reports add up hourly totals (`check_rollups`, `internal/rollups`) for whole hours and `check_results` (index
  `(monitor_id, checked_at)`) for the rest; series are aggregated in SQL into at most 150 buckets so dashboards never load raw history. Adding up
  raw results alone took seconds for 90 days of 50 monitors (a 1-minute plan with 200 monitors writes ≈ 288k rows/day), which the totals brought
  to milliseconds (`docs/plan-sub-minute-checks.md`).
- **Retention policy** (`internal/retention`, hourly, `DISABLE_RETENTION` to turn off per instance; one pass at a time via a PostgreSQL advisory lock):
  check results and *resolved* incidents older than the plan's history window (individual results sooner on a plan with
  `individual_results_days`, and after 30 days for monitors checked more often than once a minute; hourly totals stay) are deleted in batches of `RETENTION_BATCH` with a short pause between
  statements; live monitors and open incidents are never deleted (a downgrade only shrinks the history window); monitors the user deleted are purged
  after 30 days; expired sessions and spent/expired one-time tokens are removed; an import's preview, credentials and result are cleared a day after
  it expires and the row (gap counts only) is deleted after 13 months. Deletion is irreversible — upgrading later does not bring history back.
  The window is resolved through `plans.EffectivePlan`, the same function that governs every other entitlement.
- **Code splitting** (`web/src/App.tsx`): the public site loads only what it shows (≈ 214 kB of JavaScript gzipped on the home page, of which the
  main chunk is ≈ 122 kB). The signed-in pages share one lazy chunk (`web/src/pages/signedIn.ts`), which `RequireAuth` starts fetching while the
  session is checked, so it is not fetched again page by page; `Layout` keeps the header in place while it arrives. A customer's status page
  (`/status/:slug`) and the long public pages (About, comparisons, cron job monitoring, Elixir) are lazy too. Other public pages with a fixed
  address stay in the main chunk: they are prerendered, and a lazy one would swap its content for a loading ring as the app starts.
- **Charts:** Recharts, lazy-loaded with the dashboard/monitor pages. Design rules applied: single-series line (2px) with a
  10 % area wash, hairline solid horizontal grid, no legend for one series, hover/keyboard readout, a table view of every value, held-frame dimming on
  refetch, honest gaps, and status shown by icon + text rather than color alone.
- **Billing (Phase 7):** `internal/billing`. Webhooks are verified on the raw body, stored in `billing_webhook_events` (UNIQUE provider+event id), acknowledged, and processed
  inline once and then by the worker with retry/backoff. A subscription event only identifies *which* subscription changed; the applied state is **re-read from Stripe**
  (Stripe does not guarantee order and says not to use `created` for ordering). `apply` locks the organization's subscription row, maps the status (`docs/billing.md`),
  resolves the plan from the configured price IDs and never lets a second subscription overwrite the first. Entitlements still come from `plans.EffectivePlan`: no code path
  grants a plan except a successfully applied provider state.
- **Docs search** (`web/src/pages/docs/searchDocs.ts`, `DocsSearch.tsx`): runs in the browser over the articles the docs page has already loaded. It
  walks each article's elements into sections (one per heading with an id) the first time someone searches, so there is no index to build and none to
  go stale. What people type is not sent anywhere or counted.
- **Brand assets:** `web/src/assets/brand/` holds the finished artwork (logo, icons, background art)
  (see `docs/branding.md`).
- **DNS change alerts (migration `000054`, `docs/plan-dns-change-alerts.md`):** `checks.CheckDNS` returns the normalized answers on
  `Result.DNSAnswers` (never stored with the result). `Store.RecordTx` folds them, in the result's transaction, into the location's
  `dns_baselines` row and `dns_seen` pool (`checks.FoldDNS`, pure and unit-tested: baseline, 2-check confirmation, the A/AAAA 7-day pool) and,
  once a quorum of the monitor's locations has a confirmed change, calls `Incidents.DNSChanged`; `DNSChangeReverted` when none has. `incidents`
  stores the change (`dns_changes`, one open per monitor) and queues `dns_change` / `dns_change_closed` like slowdowns; accepting
  (`incidents.AcceptDNSChange`) resets every location's baseline under the monitor's row lock. A and AAAA locations (not strict) learn their
  addresses for their first day and, after 3 new address sets in 7 days, are `rotating`: new addresses join the pool instead of alerting
  (`learn_until`, `new_sets`, `rotating`; migration `000075`, `docs/plan-dns-rotation.md`).
- **Deploys (`internal/deploys`, migration `000053`, `docs/plan-deploy-maintenance.md`):** a deploy is a `maintenance_windows` row of
  `kind = 'deploy'` starting now; `ended_at` ends it early (`maintenance_window_active` honors it), so alerts and uptime treat it exactly like
  maintenance, while `in_announced_maintenance` keeps it off public status pages. The check after a deploy runs in the API process through
  `internal/runcheck` (shared with the worker, so a monitor is checked the same way) and the same SSRF-safe checker, within the request's time limit,
  and isn't recorded. Deploy keys (`api_tokens.scope = 'deploy'`) are limited to `deployRoutes` in `internal/httpapi/tokens.go`.
- **Multi-region checks (`internal/regions`, migration `000015`):** a monitor lists the locations it runs in (`monitors.regions`, empty = primary only), capped by `plans.max_regions`. The scheduler queues one job per monitor *and* region (`UNIQUE (monitor_id, region)`; backpressure per region); a worker started with `WORKER_REGION` claims only its region's jobs and labels results (`check_results.region`). `Store.Record` keeps one streak per region (`monitor_region_state`) and decides the monitor's state in the same transaction: down while a majority of its effective regions are down (`regions.Quorum`), recovered when that majority is lost. A monitor with a single effective region takes the original code path unchanged. Results from a region the monitor no longer uses, and from maintenance windows, are recorded but change nothing. Remote workers need private access to PostgreSQL, and run with `WORKER_CHECKS_ONLY=true`, which leaves the scheduler, alert delivery, billing and scheduled emails to the primary (see "Regional worker hosts" in `docs/deployment.md`).

## Decisions and assumptions

- **Module name `hawkeye`**, matching the repository directory.
- **Versions:** Go 1.26.12, Echo v5, pgx v5, golang-migrate v4, React 19, Vite 8 (exact versions in `go.mod` and `web/package.json`). Echo moved from v4 to v5
  because the Go vulnerability database listed `GO-2026-6872` and `GO-2026-6875` against every v4 release; v5 refuses a cross-site request marked
  `Sec-Fetch-Site: same-site` even with a valid CSRF token (`docs/security-review.md`).
- **Data access:** pgx with explicit SQL in the service packages. `sqlc` was considered for Phase 2 and dropped: the queries are few and the extra code generator added more machinery than it saved. Revisit if query volume grows.
- **Migrations tool:** golang-migrate as a library, wrapped by `cmd/migrate`, so containers need no extra tooling.
- **Process layout:** the scheduler runs inside `cmd/worker` (separate package, `DISABLE_SCHEDULER=true` turns it off per instance); there is no `cmd/scheduler` binary.
- **Job queue:** PostgreSQL-backed (`FOR UPDATE SKIP LOCKED`), durable across restarts; no Redis.
- **Go toolchain:** Go 1.26.12 in `go.mod`, which the build images (`deploy/Dockerfile.api`, `deploy/Dockerfile.worker`) and CI follow. The earlier pins of
  `prometheus/client_golang` and `golang.org/x/*` that waited for Go 1.26 no longer apply.
- **Auth:** server-side sessions in HTTP-only same-site cookies plus double-submit CSRF (see `docs/api.md`, `docs/security.md`).
- **Entitlements** (`internal/plans`): handlers never compare limits; they call the service. Methods take a `DB` so checks run
  inside the caller's transaction. The effective plan comes from the organization's subscription:

  | Subscription status | Entitlements |
  |---|---|
  | `active`, `trialing` | subscribed plan |
  | `past_due` | subscribed plan (grace while the provider retries payment) |
  | `canceled`, `incomplete`, unknown, or no subscription row | Free plan (fail closed) |

  A Checkout redirect or session creation never changes a subscription; only verified webhooks will (Phase 7).
- **Concurrency:** monitor creation locks the organization row (`SELECT … FOR UPDATE`) inside its transaction, so parallel requests
  cannot pass the limit check together. `TestConcurrentCreatesNeverExceedLimit` fails (6–10 created instead of 5) if the lock is removed.
- **Downgrades:** nothing is deleted. The stored check interval is kept; the scheduler uses `max(stored, plan minimum)`.
- **Soft delete:** deleted monitors stop counting toward limits; their rows remain until retention (Phase 6) removes them.
- **Organization selection:** monitor endpoints use `X-Organization-ID` (verified) or the oldest membership. Personal organizations are the only kind today.
- **Go version:** Go 1.26.12 everywhere (go.mod, Docker, CI); earlier pins were raised whenever govulncheck flagged a stdlib issue (1.26.11 for GO-2026-6859, 1.26.12 for GO-2026-7037, 7039, 7049, 7051 and 7052).
- **Migrations:** 000001 installs `set_updated_at()`; 000002 adds users, organizations, members, plans (seeded), sessions and the two token tables; 000007 adds `billing_webhook_events` and `subscriptions.last_synced_at`; 000006 adds indexes for retention; 000005 adds `incidents`, `notification_settings` (+ confirmation tokens) and `notification_deliveries`; 000004 adds `check_results`, `check_jobs` and `monitors.next_check_at`; 000003 adds subscriptions (every organization starts `active` on Free, created at registration) and monitors.
- **Tests:** integration tests create a throwaway database per test (`testutil.NewDatabase`), so packages run in parallel safely.

## Planned phases

2 Auth & tenancy · 3 Monitors & plans · 4 Scheduler/workers & SSRF-safe checks · 5 Incidents & notifications ·
6 Dashboard & retention · 7 Stripe billing · 8 Production readiness (all complete).

## API checks

Monitors can send any of GET/HEAD/POST/PUT/PATCH/DELETE/OPTIONS with custom headers, a body, Basic/Bearer/API-key auth and response assertions (`internal/checks/request.go`). Credentials are encrypted at rest (`internal/secrets`, `docs/security.md`); state-changing methods need a verified email and a 5-minute minimum interval. JSON checks compare values (`equals`, `contains`, ...) or numbers (`greater_than`, `less_or_equal`, ...). **Send test request** in the form (`components/TestRequest.tsx`, `POST /monitors/test-request`, `checks.Checker.TryRequest`) runs the unsaved request once and returns the first 256 KB of the body with every check's outcome (`checks.EvaluateEach`); the form shows a JSON body as a list of fields (`web/src/jsonRules.ts`), and clicking one offers checks for it. The body is never stored. Multi-step checks' Run test does the same per step (`checks.Checker.TryWorkflow`, `components/StepResponses.tsx`), with secrets and saved values hidden in each body, and a clicked field can also become a saved value for later steps. Intervals run from 30 s (Agency only; heartbeats and multi-step checks 60 s; new monitors default to 60 s) to a day, and a timeout is at most half the interval (`monitors.validateTiming`).

**Paste a cURL command** fills in the API check form, or a workflow step, from a cURL command (`web/src/curl.ts`, `components/CurlImport.tsx`). It is browser-only: no endpoint reads commands, and the result is saved through the normal monitor endpoints, so the server's validation is the only rule that counts. The parser leaves out the headers the server reserves; `web/src/reservedHeaders.ts` mirrors `reservedHeaders` in `internal/monitors/monitors.go`, and `TestReservedHeadersMatchTheWebApp` fails if the two differ. **Import from OpenAPI or Postman** (`/monitors/import`, `pages/OpenApiImportPage.tsx`) reads an OpenAPI 3.x or Swagger 2.0 file with `web/src/openapi.ts`, or a Postman v2.x collection with `web/src/postman.ts` (variables filled in, auth inherited from folders and the collection, saved examples setting the expected status), in a Web Worker (`openapi.worker.ts`, stopped after 20 s) so a large file can't freeze the tab. It follows `$ref`s inside the file only, and turns each operation into a `POST /monitors` body; the chosen ones are created one by one like *Set up from a domain*. The page is lazy-loaded because it brings the `yaml` parser. Design and decisions: `docs/plan-api-import.md`.

## SSL certificate expiry

The checker watches the TLS handshake with the monitored host (`httptrace`, `internal/checks/checker.go`) and returns the leaf certificate's `NotAfter` in `Result.CertExpiresAt`; an expired certificate is also captured from the verification error. `Store.Record` saves it on the monitor and, inside the same transaction, asks `incidents.Engine.CertificateExpiring` to queue warnings when the certificate enters a new bucket (30/14/7/1 days, 0 = expired; `checks.SSLBuckets`). Deliveries reuse the alert queue (`notification_deliveries`, migration `000011`), de-duplicated per monitor, recipient, certificate and bucket. The monitor page shows a countdown, with the warning-email timeline folded under a line naming the next warning (`web/src/components/Certificate.tsx`).

## Domain expiry

`internal/domains`. A domain is a registrable name (`Registrable`, public suffix list) tracked per organization (`domains` table, migration `000016`). `SyncTx` keeps the table in step with the organization's monitors: `monitors.Service` calls it (through `WithDomainSync`) inside the transaction of every create, URL change and delete, under the organization row lock, and the worker's job reconciles every organization once a day (which also backfills monitors that predate the feature). Domains added by hand (`manual`) are never dropped by it.

The worker runs `Job` (advisory-locked, so one pass at a time across workers): every `DOMAIN_CHECK_INTERVAL` it finds domains whose `next_check_at` has come, **within the plan's `max_domains`** (the oldest by `created_at`; the rank is computed, not stored, so a plan change takes effect at once), and looks each up with `Lookup`: RDAP first (`rdap.go`: IANA bootstrap cached for a day, `domain/<name>` query, `expiration` event), then WHOIS (`whois.go`) where RDAP has no service or no expiry date. Outcomes: *known* (expiry stored; bucket logic as for certificates, in the same transaction as the queued warnings), *unavailable* (registry gives no date; reason stored; rechecked daily) or a *transient failure* (state untouched, `failure_count` and `last_error` recorded, exponential retry up to a day). `UnavailableError.Final` (the registry says the name does not exist) stops the fallback so a missing name is not asked about twice.

Warnings reuse `notification_deliveries` (`event_type = 'domain_expiry'`, `domain_id`, `domain_expires_at`, `domain_bucket`; the `notification_deliveries_shape` constraint says exactly which columns each event type carries) and the dispatcher, with email, webhook and chat renderers in `internal/notifications` (`chatContent` builds one channel-neutral message that Slack, Discord, Teams, Telegram and ntfy each render and escape for their own markup; migration `000020` widens the channel list, and `000078` adds `ntfy`, whose anonymous posts to ntfy.sh the dispatcher paces in-process, `ntfy.go`). Slow-response alerts (migration `000021`) run in the same result transaction: `checks.ApplySpeed` keeps slow/normal streaks (on the monitor, or per location in `monitor_region_state` with the same majority rule as outages), and `Incidents.SlowStarted`/`SlowEnded` open and resolve a row in `slowdowns` and queue `slow`/`slow_recovery` deliveries keyed by `slowdown_id`. Slowdowns are deliberately separate from incidents, so slowness never counts as downtime. UI: `web/src/pages/DomainsPage.tsx`, `web/src/components/Domains.tsx`.

## Status pages on customers' own domains

`internal/statuspagedomains` (migrations `000044`, `000045`; design and decisions in `docs/plan-status-page-domains.md`). A status page (Agency,
`plans.max_status_page_domains`) may claim one subdomain: `status_page_domains` holds the host name, the claim's TXT token, its state (`pending`,
`active`, `failing`, `disabled`) and the schedule. `Verifier` looks up `_hawkeye.<name>` TXT and where the name routes; `Next` (state.go, pure) turns
a result into the next state and check time. The primary worker runs `Job` (advisory-locked) every minute for due claims and emails the owner on a
change; the API runs the same check for "Check now".

Serving: Caddy's catch-all site (`STATUS_DOMAINS_ADDRESS`, `https://` in production) asks `GET /internal/tls/allow` before getting a certificate
(on-demand TLS), then serves `web/status.html` (entry `web/src/status-main.tsx`, which renders `StatusView` without the app) and proxies only
`/api/v1/public/domain-status[/logo]`, where `Service.Serving` maps the `Host` header to a page's slug (cached 30 s, and only while the plan includes
custom domains). `statuspage.Public` carries `custom_domain_url` and `redirect_to_domain`, so `/status/<slug>` can name the domain as canonical and
send visitors there.

## Phase 8 additions

Production Dockerfiles and Compose (`deploy/`, `docs/deployment.md`); SMTP sender; shared PostgreSQL rate limiter; API metrics on a private port (`:9091`) and alert rules; optional Sentry error tracking; account export/deletion/change-password; legal placeholder pages; backup/restore scripts (`docs/backup-restore.md`); egress firewall; smoke test (`scripts/smoke.sh`); security review (`docs/security-review.md`).

## Page titles, prerendering and the sitemap

`web/src/seo.ts` is the page map: every route's title, description and whether search engines may index it. Three things read it:

- **In the browser**, `usePageMeta` (called once in `GuardedRoutes`) sets the title, description and canonical link, or a robots `noindex`, on every navigation. Status pages and the 404 page are not in the map; they set their own title.
- **At build time**, `web/build/prerender-plugin.ts` writes one copy of the built `index.html` per page with a fixed address to `dist/pages/<name>.html` (home is `pages/home.html`), with that page's tags in the HTML, so crawlers and link previews that do not run JavaScript see them. It also writes `dist/sitemap.xml` from the pages marked `index: true`. Each of those indexable pages also carries the page itself in `<div id="root">`: the plugin builds `web/src/prerender-entry.tsx` for Node with the same Vite config (so asset addresses match the app's build), renders each page with React as a signed-out visitor first sees it (`prerenderToNodeStream`, which waits for the lazy pages), and drops the image preload hints React adds (`pageContent` in `web/build/render.ts`). Readers that don't run JavaScript, such as AI assistants' crawlers and Google's OAuth branding review, get the full text of the page instead of an empty `<div>`. Effects don't run at build time, so sections that load from the API (the pricing cards, the contact form's topics) show their loading state there. The build fails if a rendered page has no `<h1>`, refers to an `/assets/` file the build didn't write, or (home) has no Privacy Policy or Terms link. The app's `createRoot` replaces the content as it starts. It stays invisible for 1.5 s (`.prerendered` in `index.css`) and fades in only if the app hasn't started by then, so visitors never see it switch to the real page. Signed-in and `noindex` pages stay empty, so they never flash that text. The home page's structured data also describes HawkEye as a `SoftwareApplication` with each plan's monthly price (`PLAN_PRICES`, which `web/src/seo.test.ts` checks against `web/src/plans.json`) and links the organization to its own profiles (`SOCIAL_PROFILES`, checked against the site footer). Pages rendered at build time can't load plans from the API, so the ones that quote plan limits (the comparison pages) read `web/src/plans.json`, a copy of what `GET /api/v1/plans` serves; `internal/plans` (`TestWebsitePlansMatchTheDatabase`) fails when the migrations change a plan and that file is left behind, and `UPDATE_PLANS_JSON=1` rewrites it.
- **The web server** (`deploy/Caddyfile`) serves `/pages<path>.html` when it exists and the plain `index.html` otherwise (monitor pages with an id, status pages, 404s). `index.html` stays neutral (no canonical or robots tag) because it is that fallback.

To add a page: add the route in `App.tsx`, the path to the `@app` pattern in the Caddyfile, and an entry in `seo.ts`. `seo.test.ts` and `routes.test.ts` fail if one is missing. To make it appear in search results and the sitemap, set `index: true` (and make sure `robots.txt` does not block it). The tags are written at build time, so the page body is still rendered in the browser.

**Link-preview images** (`web/public/share/*.jpg`, 1200x630) come from `scripts/prepare_share_images.py` (text typeset in headless Chrome with the site's fonts, over a text-free background that is kept in git history, not in the repository: see `docs/branding.md`). A page names its image in `seo.ts` (`image`); pages without one use `/share/home.jpg`. `seo.test.ts` fails if a named image is missing.

## Free tools (`/tools`)

Public pages that rank in search and lead to sign-up; each ends with a call to action (`ToolShell`) and records `tool_use`, `tool_result` (the outcome only, never the domain) and `tool_cta_click`.

| Page | What it does | Where the work happens |
|---|---|---|
| `/tools/uptime-sla-calculator` | allowed downtime for an uptime percentage; uptime delivered for a downtime | browser (`web/src/tools/sla.ts`) |
| `/tools/downtime-cost-calculator` | revenue at risk from an outage | browser (`web/src/tools/downtimeCost.ts`) |
| `/tools/ssl-certificate-checker` | certificate expiry, issuer, trust, problems | `POST /api/v1/tools/ssl-check`, `internal/sslcheck` |
| `/tools/is-website-down` | does a site answer: verdict, status code, response time, final address | `POST /api/v1/tools/site-check`, `internal/sitecheck` |
| `/tools/dns-lookup` | a domain's A, AAAA, CNAME, MX, NS, TXT, SOA and CAA records, TTLs, DNSSEC | `POST /api/v1/tools/dns-lookup`, `internal/dnslookup` |
| `/tools/cname-lookup` | where a CNAME record points and whether the alias leads to an address (`web/src/tools/cnameReport.ts`) | the DNS lookup's endpoint |
| `/tools/txt-record-lookup` | a name's TXT records and what each is for (`web/src/tools/txtRecords.ts`), and its DMARC record on request | the DNS lookup's endpoint |
| `/tools/domain-expiry-checker` | a domain's expiry date, registrar, dates, registry status, name servers, DNSSEC | `POST /api/v1/tools/domain-check`, `internal/domaincheck` |
| `/tools/security-headers-checker` | a site's security headers graded A+ to F, whether http redirects to https, cookie flags | `POST /api/v1/tools/header-check`, `internal/headercheck` |
| `/tools/cron-expression-explainer` | builds an expression from a schedule (`web/src/tools/cronBuilder.ts`); a cron expression in words, each field's values, the next five runs in a chosen time zone | browser only (`web/src/tools/cron.ts`); `internal/cronschedule/testdata/agreement.json` holds the Go package's answers and both test suites check them |
| `/tools/website-audit` | one line each for uptime, certificate, domain expiry, DNS and the headers grade, linking to each tool | browser: calls the five endpoints above at once (`web/src/tools/audit.ts`); no endpoint of its own |
| `/tools/security-report` | what a live site exposes, ordered by what to fix first, with how to fix each: certificate and HTTPS, headers, cookies, email spoofing, domain expiry; its offer is the `security_monitoring` waitlist | browser: calls `ssl-check`, `header-check`, `domain-check` and `email-check` at once (`web/src/tools/securityReport.ts`); `POST /api/v1/tools/email-check`, `internal/emailcheck` is its own |

The SSL, website and security headers checkers are the only public endpoints that connect to a host a visitor names. They share the destination policy of the monitoring engine (`internal/safehttp`), input parsing (`internal/publichost`) and abuse limits (`internal/toolguard`); the endpoints sit behind per-IP limits and CSRF like every POST. The API container makes these connections (see `docs/security-review.md`, item 12, for what that does and does not protect). The DNS lookup connects to no host a visitor names: it asks Cloudflare's and Google's public resolvers over HTTPS, with the same input parsing and limits. The email check reads SPF and DMARC records through it. The domain expiry checker asks registries (RDAP over `safehttp`, WHOIS to public addresses only) with the worker's expiry-job clients. The website audit adds no endpoint: each of its five requests counts against that tool's own limits and cache, and with `DISABLE_FREE_TOOLS` every line says the check is unavailable. The five checker pages take `?host=` to fill in the field (the audit's "Full report" links); it never starts a check by itself. The tools index (`/tools`) runs it at the top of the page too (`web/src/components/AuditTool.tsx`, recorded as `tools_index`), and each of its cards shows an example answer worked out by that tool's own code (`web/src/tools/toolExamples.ts`). The home page's hero runs the same audit on the visitor's own site (`web/src/components/LandingHero.tsx`; all share `web/src/tools/useSiteAudit.ts`), recorded in analytics as the tool `home`, then offers to keep watching it. `DISABLE_FREE_TOOLS=true` switches every endpoint off (503); `docs/operations.md#free-tools-abuse` is the runbook. Live checks against real hosts: `SSLCHECK_LIVE=1` and `SITECHECK_LIVE=1` (run on Linux), `DNSLOOKUP_LIVE=1`, `DOMAINCHECK_LIVE=1` and `HEADERCHECK_LIVE=1`.

Setting up from a domain (`/monitors/setup`, `POST /api/v1/monitors/suggestions`, MCP `suggest_monitors`; `internal/discovery`) is the signed-in
counterpart: it uses the same client, parsing and limits to propose monitors, and the app creates the chosen ones through `POST /monitors`. It is not
a free tool, so `DISABLE_FREE_TOOLS` leaves it on. Opened as `/monitors/setup?domain=…`, the page looks that domain up once by itself and preselects
monitors within the plan's limit; nothing is added until the customer confirms. That is where the home page's "Keep watching this site" leads, through
sign-up (the domain travels in the router's state, not in the address of `/register`).

## Settings and secrets (`docs/secrets.md`)

Every setting a server needs is in one Infisical environment (`prod`). A server holds only `~/.hawkeye-infisical.env` (a read-only machine identity). `scripts/sync-secrets.sh` runs `scripts/fetch-secrets.py`, which logs in (`POST /api/v1/auth/universal-auth/login`), lists the secrets (`GET /api/v4/secrets`), validates them against `deploy/env.manifest` and writes `.env.production` (the containers' environment) and `~/.hawkeye-host.env` (backups and heartbeat only). `scripts/deploy.sh` does this on every release, keeps `.env.production.previous` so a rollback restores the settings together with the code, and has a `secrets-only` mode; `scripts/rebuild.sh` gives new servers the credentials file and the server fetches the rest. Without a credentials file everything falls back to the existing `.env.production`, so the secret manager can be adopted step by step. The fetch and validation run against a fake Infisical in `scripts/test_*.py` (CI job `scripts`).
