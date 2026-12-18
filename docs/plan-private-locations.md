# Plan: private locations

Status: **approved** (2026-12-17) with the suggested answer to every open question (see "Decisions" at the end); steps 0 (the waitlist), 1 (data model, keys and
the agent API), 2 (`cmd/agent` and its release workflow), 3 (scheduling and offline handling) and 4 (app, API and MCP) are built, and step 5's
sweep is done. It launches when steps 4 and 5 merge, after the checklist under "Launch" below.

## Why

Every check HawkEye runs starts from our own servers (the primary and the regional workers in `infra/regions.json`), so it can only reach
what is on the public internet. Customers also depend on services that aren't public: intranet apps, internal APIs, databases and queues on
private subnets, staging environments behind a VPN, and internal DNS names. Today HawkEye can't watch any of them, and `safehttp` blocks
private addresses on purpose.

A **private location** is a small agent the customer runs inside their own network. It picks up checks from HawkEye over outbound HTTPS,
runs them from in there, and sends the results back. Those results flow into the same incidents, alerts, status pages and reports as checks
from our regions. Competitors sell this: Checkly includes private locations on its Team plan (our compare page lists that as a gap), and
Monitorion ships an open-source "private worker" (MIT, Docker or Node, polls for jobs with a hashed `wkr_` key). It's also the feature that
brings in internal IT and platform teams, who usually buy bigger plans.

## Goals

- A customer can create a private location on a new Private locations page (`/private-locations`), start the agent with one `docker run` (or a single binary) and a key, and pick that
  location for a monitor, just like picking a region.
- The agent needs **no inbound ports**. It only makes outbound HTTPS requests to HawkEye.
- `http`, `workflow`, `tcp` and `dns` monitors can run from a private location, with everything those kinds already have (assertions,
  re-checks, slow alerts, failure snapshots, incidents, alerts, maintenance windows, status pages, reports, the API and MCP tools).
- An agent that stops reporting raises **one "private location offline" alert**, never a wave of false incidents.
- An agent key can do one thing only: take jobs for its own location and report their results.

## Non-goals (v1)

- Ping (ICMP), UDP, SMTP/IMAP/POP3 and FTP protocol checks, WebSocket checks.
- Browser checks from a private location (`docs/plan-browser-checks.md`).
- Checking one monitor from public regions **and** private locations together (see "One kind of location per monitor").
- Buffering results while the agent can't reach HawkEye, and sending them later.
- Automatic agent updates, a Helm chart and a Windows service installer. The Docker image and the binary come first.
- Heartbeat monitors: they're pushed to us and already work from anywhere.

## Anti-goals: failures even if the feature works

- **HawkEye becomes a way into a customer's network.** If our server (or an attacker who took it over) could make agents probe whatever it
  likes, we would have planted a scanner inside every customer. The agent's local allowlist (below) is the customer's control over that.
- **A dead agent looks like an outage.** If an agent restarts or its host goes to sleep, the monitors it runs show "location offline", not
  "down", and send no outage alerts.
- **A leaked agent key exposes more than one location.** It must not read monitors, incidents, other locations or anything in the API.
- **Private results leak between organizations.** Two customers can both have a `10.0.0.5`, and nothing shared between organizations may
  treat those as the same host. The shared TCP result cache, cross-organization cause keys and the canary must all ignore private results.

## Terms

- **Private location**: what customers see and pick. It's a location like "New York" or "Amsterdam", but the customer runs it.
- **Agent**: the program the customer runs (`hawkeye-agent`). Copy may call it a "self-hosted agent", but the feature is never called
  "self-hosted": that reads as running all of HawkEye yourself. Customer-facing copy avoids "worker", because our regional workers are
  something else (CLAUDE.md, "Regions and workers").
- **Agent key**: the secret an agent authenticates with. It's a separate kind of key from API keys.

## Design

### Data model (migration, additive)

- `private_locations`: `id uuid`, `organization_id`, `name` (customer label, for example "Office LAN"), `created_by`, `created_at`,
  `deleted_at`, plus what the agent reports: `last_seen_at`, `agent_version`, `agent_hostname`, `agent_addr` (the address its requests come
  from), `capabilities text[]` (the monitor kinds it can run), and `offline_since` (set and cleared by the offline sweeper).
- `private_location_keys`: `id`, `location_id`, `key_hash` (SHA-256, as with API keys), `prefix` (shown in the UI to tell keys apart),
  `created_by`, `created_at`, `expires_at` (null = never), `revoked_at`, `last_used_at`. A location can have two live keys at once, so a
  key can be rotated without downtime.
- `monitors.private_location_ids uuid[] NOT NULL DEFAULT '{}'`. It's separate from `monitors.regions`, so `regions.Set` validation,
  `MaxRegions` and the regional workers stay exactly as they are.
- Queue and results reuse the region text column. A private location's region code is `pl:<location uuid>`. `check_jobs.region` and
  `check_results.region` already hold text, the regional workers only claim their own code, and they never see these rows. Add a partial
  index for `region LIKE 'pl:%'` claims if `EXPLAIN` shows it's needed.

All of this is additive. Old regional workers run safely against the new schema, so no `-- worker-safe` line is needed.

### One kind of location per monitor

In v1 a monitor runs either from public regions (today's `regions`) or from one or more private locations. Mixing them is refused at
validation. An internal service is "down" from every public region by design, so a quorum across both kinds would mean nothing.
Private locations use the same quorum as regions (`regions.Quorum`): with two locations, both must agree that the service is down.

### The agent API

A separate route group, `/api/v1/agent/*`, authenticated only by an agent key (`Authorization: Bearer hka_…`). It's rejected on every other
route, and API keys are rejected here. Every request sends `HawkEye-Agent-Version` and the agent's capabilities.

- `POST /api/v1/agent/claim`: a long poll (up to 25 s). It updates `last_seen_at` and the agent's details, then leases up to `max` jobs
  (the agent's free concurrency) from `queue.ClaimRegion(…, "pl:<id>", …)`. It returns each job's lease and the full check spec. The spec
  includes the decrypted secrets the check needs (auth secret, workflow secrets and headers), sent only over TLS, held in memory and never
  logged. A job of a kind or feature the agent doesn't list in its capabilities is never handed out. Instead the monitor shows "update the
  agent to run this check".
- `POST /api/v1/agent/results`: a batch of results. Each result names its job and lease. The server accepts a result only if that lease is
  still held by **this location**, then records it through the normal path (`results.Store.Record`: incidents, notifications, rollups). A
  result whose lease has expired is dropped, as for our own workers. Sizes are capped (excerpt length, header count, batch size), and
  numbers are bounded (no negative or day-long response times).
- `GET /api/v1/agent/config`: the minimum supported agent version and the poll settings. It's read on start and once an hour.

The agent's identity in each request comes from its key, never from the request body. Agent keys are limited by the shared rate limiter
(`internal/ratelimit`) per key and per location.

**Trust boundary.** The agent runs on the customer's machine, so its results are only as honest as that machine. That's acceptable: a
customer can only fake results for their own monitors in their own organization. Results from private locations are kept away from
anything shared between organizations: the canary, the 10-second shared TCP results (`CheckTCP` caches per `IP:port`), and cause keys
that compare across organizations (today those keys compare within one organization, and that has to stay true).

### The agent

`cmd/agent`: a small static Go binary that uses `internal/checks` directly. A check from a private location runs the same code as a check
from Amsterdam (Monitorion needs a separate Node codebase for this). It's built in CI for linux amd64/arm64, darwin and windows, published
as GitHub release assets with checksums and as a multi-arch image on GHCR, and signed (cosign).

Settings (environment variables): `HAWKEYE_AGENT_KEY` (required), `HAWKEYE_URL` (default `https://hawkeye.observer`, so most installs set
only the key), `HAWKEYE_AGENT_CONCURRENCY` (default 10), `HAWKEYE_AGENT_ALLOW` / `HAWKEYE_AGENT_DENY` (CIDRs and host names, see below),
and `HAWKEYE_AGENT_HEALTH_ADDR` (an optional local `/health` endpoint for the customer's own orchestrator). Use an HTTPS URL only; an
`http://` URL is refused unless a development flag is set.

**Network rules on the agent.** The agent uses a dialer built from `safehttp` with the private-address block turned **off** (private
addresses are the point) and the customer's own allow and deny lists turned **on**. These lists are enforced on the agent, where HawkEye
can't change them. Defaults:

- Always denied, regardless of settings: link-local and cloud metadata addresses (`169.254.0.0/16`, `fd00:ec2::254`), so a monitor can't be
  used to read the host's cloud credentials. Loopback is denied unless allowed explicitly (allowing it is how you monitor a service on the
  agent's own host).
- Everything else is allowed unless `HAWKEYE_AGENT_ALLOW` is set. If it is set, only those targets are allowed. Setup and the docs recommend
  setting it.

Each check's DNS uses the agent host's own resolver: resolving internal names is half the reason for running an agent. A DNS monitor that
names a resolver still uses that resolver.

TCP monitors on a private location accept any port from 1 to 65535. The 32-port allowlist in `docs/security.md` protects HawkEye's
addresses from abuse reports. From the customer's own network, that risk is theirs, and limiting ports would make the feature much less
useful. Website checks from a private location also accept any port.

### Offline handling

Built in step 3 (migration `000080`, `privatelocations.Sweeper`):

- The scheduler keeps queuing jobs for `pl:` codes as usual, for locations that aren't deleted or over the plan. `UNIQUE (monitor_id, region)`
  means an offline location holds at most one job per monitor, so there's no backlog to run when it comes back.
- An **offline sweeper** (in `cmd/worker`, wherever the scheduler runs; several share the work with `SKIP LOCKED`) marks a location offline
  when `last_seen_at` is older than 90 s (`results.LocationOfflineAfter`: three missed long polls). It sets `offline_since`, opens a row in
  `private_location_outages`, and enqueues one `location_offline` alert to the destinations of the monitors that run from the location
  (routing by tags as for those monitors; `notification_deliveries.location_outage_id`). When the agent calls in again it closes the outage
  and sends `location_online` to the destinations that got the offline alert. A location that never connected isn't offline (it is waiting
  for its agent), and one with no active monitor, or beyond the plan, goes offline without an alert.
- Alert delay, quiet hours and grouping don't apply to these alerts (changed from the first sketch): the 90 s detection already is the delay,
  and a location alert isn't about one monitor, so a monitor's quiet hours don't fit it.
- While a location is offline, its jobs don't run, so nothing is recorded for it. Monitors none of whose locations is online carry
  `monitors.locations_offline` (kept by the sweeper; the app shows it as **"location offline"** in step 4, not a new `current_status`), and
  their incidents neither open nor resolve. A monitor with several private locations is decided by the ones still online (a quorum of what is
  left: `results` counts only online locations, plus the one reporting). It never falls back to HawkEye's regions.
- Uptime: time while the location is offline counts as "no data", not downtime, with no extra code: uptime is successes over checks made,
  and none are made.
- Deleting a location ends its open outage without a "back online" alert and skips its alerts not yet sent.

### Versions

The agent and server speak a versioned protocol (`/api/v1/agent`). Changes to it are additive, and the server supports at least the last
two minor versions of the agent. Below the minimum version, `/claim` returns a clear error that the agent logs. The Private locations page shows
"update needed", and the owner receives one email. The agent never updates itself.

Built (2026-12-17, migration `000084`): the minimum is `agentversion.Min`, shared by the agent API, the store and the alerts. A too-old
agent's calls don't update `last_seen_at`, so its location goes offline once through the usual sweep instead of coming back on every retry;
`Store.Seen` sets `update_needed_since` instead, and a supported agent clears it with `update_notified_at`. The location shows "Update
needed" (with a page notice), the monitor page "Agent needs an update", the offline alert says to update the agent, and
`UpdateNoticeJob` (primary worker) emails the owner once per episode after a 10-minute grace.

### Plans

- A new plan limit `plans.max_private_locations` (migration, `internal/plans`, `PlanDetails.tsx`, `planCopy.ts`). How many per plan is an
  open question. Free gets 0 in the proposal.
- Monitors on private locations count toward `MaxMonitors` and use the plan's minimum interval, as now.
- On a downgrade below the location count, the scheduler keeps the oldest locations the plan includes and marks the rest
  `private_locations.over_plan` (built in step 3). Monitors left with no usable location get `plan_paused`, as TCP monitors do, and resume
  on an upgrade or once a location is deleted. An over-plan agent's `/claim` returns `NOT_IN_PLAN` saying why, and the agent logs it and
  backs off.

### App

- **Private locations page** (`/private-locations`, owners and admins; the waitlist's launch email already links there): create a location (name), show its key once with a copy-paste `docker run` line and
  a binary download, and list each location's status: online/offline, last seen, version, host name, address, and the monitors using it.
  You can rotate keys (a second key, then revoke the first), set or clear an expiry, and delete a location. Deletion is refused while
  monitors use it, with a list of those monitors.
- **Monitor form**: the locations picker gets a "Your private locations" group under the regions. Choosing one clears the regions, and the
  other way around, with a line explaining why.
- **Monitor page and list**: the location name on results, and the "location offline" state.
- **API and MCP**: `private_location_ids` on monitors, read and write; list locations (read-only). Agent keys are never readable through the
  API.
- **Security log** (`internal/audit`): location created/deleted, key created/revoked/expired, and an agent connecting for the first time
  from a new address.

### Agent key defaults

Agent keys **don't expire by default**. A silently expired key would stop monitoring, which is the opposite of the product's job. The owner
can set an expiry, and gets an email 7 days before it and on the day, through the same path as API keys (`apitokens.ExpiryJob`). This
follows "Defaults customers control": rotation is always possible, and expiry is something the owner turns on.

## Operations

- Metrics: `agent_claims_total`, `agent_results_total{outcome}` (recorded, stale lease, rejected), `private_locations{state}` and
  `private_location_transitions_total{to}` (built), `agent_claim_wait_seconds`, plus
  long-poll connection counts. Alert on a spike in rejected results (built: `HawkEyeAgentResultsRefused`, runbook "Private location
agents") and on agent-API latency (not built: a claim's time is mostly its long poll, so latency needs `agent_claim_wait_seconds` first).
- Long polls hold connections open. Check Caddy and the API server's timeouts and connection limits before launch, and load-test with a few
  hundred simulated agents.
- Nothing is done by hand: the release CI builds and publishes agent artifacts, and the deploy needs no new server steps.

## Security (to add to `docs/security.md`)

A new "Private locations" section covers: what an agent key can and can't do, where the agent's allow/deny list is enforced (on the agent,
out of HawkEye's reach), the always-denied metadata addresses, which secrets travel to agents and how, the trust boundary for results, and
the separation from shared caches. `docs/security-review.md` lists the remaining risk: a compromised HawkEye server could steer agents to
any target the customer's allowlist permits, which is why the docs recommend setting `HAWKEYE_AGENT_ALLOW`.

## Legal and data

We collect new data: each agent's host name, version and source address, and results from inside customers' networks (the same kinds of
data as today's checks, from new places). Update the privacy page in `LegalPages.tsx` and note it in `docs/legal-placeholders.md` if
counsel needs to look. Retention follows the plan's history retention, as for other results.

## Sweep (CLAUDE.md "Every feature also updates")

Pricing cards and `planCopy.ts` (the location limit), `plans.go` plus a migration, the landing page (feature card and an FAQ entry: "Can
HawkEye monitor services behind my firewall?"), public docs (a new page `web/src/pages/docs/` for setup, allowlist and troubleshooting,
`seo.ts`, a route in `App.tsx`, the `@app` regex in `deploy/Caddyfile`), `web/public/llms.txt`, `README.md`, `docs/architecture.md`
(`cmd/agent`, `internal/privatelocations`, the agent API), `docs/api.md`, `docs/operations.md`, `docs/security.md`, the legal pages, the
email and alert wording, the copy sync tests, and the Checkly compare page (which today lists private locations as a gap).

## Steps

0. **Measure demand** (built: migration `000074`, `waitlist.Features` and `Links`, the card in `web/src/comingSoon.ts`; the staff page counts
   sign-ups). This gives a "Get notified" entry, which is allowed under "Never advertise something not yet built". Decide whether to continue from the
   sign-up count after a set period.
1. **Data model, keys and the agent API** (built: migration `000079`, `internal/privatelocations`, `internal/agentproto`,
   `internal/agentapi`; the queue gives no location jobs yet, which is step 3), with integration tests: leases bound to a location, keys limited to that location, stale
   results dropped, no results accepted across organizations, batch and size limits.
2. **`cmd/agent`** and the release pipeline (binaries, image, signing) (built: `internal/agent`, `cmd/agent`, `deploy/Dockerfile.agent`,
   `.github/workflows/agent-release.yml`; `safehttp.Config.Permit` for host-name rules, `checks.TCPConfig.AnyPort`). Test the dialer rules: metadata addresses always denied, loopback
   opt-in, allowlist enforced. End-to-end test: agent ↔ local API ↔ Postgres.
3. **Scheduler and offline handling** (built: migration `000080`, `privatelocations.Sweeper`, `location_offline`/`location_online` alerts
   in `internal/notifications/location.go`): queuing `pl:` jobs, the sweeper, offline and back-online alerts, the "location offline" display
   state (stored; shown in step 4), uptime treating offline time as no data, and plan pause.
4. **App, API and MCP** (built: migration `000081`, `internal/httpapi/handlers_private_locations.go`, `internal/monitors/private.go`,
   `privatelocations.KeyExpiryJob`, `list_private_locations` in `internal/mcpserver`, `web/src/pages/PrivateLocationsPage.tsx`): the Private
   locations page, monitor form, monitor page, API fields. Decided 2026-12-17: no feature gating; the pull request is held open until step 5
   and both merge together at launch.
5. **Sweep and launch** (sweep done 2026-12-17, in the same pull request as step 4): the public docs page `/docs/private-locations`, the
   pricing cards and comparison table, a landing card and FAQ entry (shown while a plan includes locations), the Checkly compare page,
   `llms.txt`, `README.md`, the privacy policy and acceptable use rules, `docs/architecture.md`, `docs/api.md`, `docs/security.md` and
   `docs/security-review.md`; the coming-soon card is removed. Not changed: `planCopy.ts` (the limit comes from the plans), the emails and
   alert wording (built in step 3), `docs/operations.md` (done in steps 3 and 4). Gaps closed with it: an expired agent key is logged
   (`agent_key.expired`), and the monitor page shows a location whose agent has never connected as waiting, not offline.

## Launch

In order; the owner does the first three, nothing on a server.

1. **The agent's license** (done 2026-12-17): decided by the owner and approved by counsel, as were the privacy and acceptable use changes
   (`docs/legal-placeholders.md`); the Terms' "Agent software" part, an export clause, the `LICENSE` exception and `CONTRIBUTING.md` are in
   this pull request.
2. **Publish the agent**: push an `agent-v1.0.0` tag, then check the release has the binaries, `SHA256SUMS` and its bundle, and that
   `ghcr.io/essenceofchaos/hawkeye-agent:latest` is public. The app and docs point there, so this comes before the merge. **Blocker.**
3. **Merge steps 4 and 5** and let the deploy run.
4. **Announce** to the waitlist from the staff page (done 2026-12-18: no one had signed up), then retire the waitlist (done: migration
   `000083`, and `private_locations` left `waitlist.Features` and `Links`).

**Load test (2026-12-17, `cmd/loadtest agents`).** The real agent API with production's server timeouts and API pool (20 connections),
the real scheduler, worker and sweeper, and 300 real agents (`internal/agent`), all on one Mac with Postgres.app. Timeouts hold: a claim
waits at most 25 s, under the API's 30 s request and 35 s write timeouts, and Caddy sets no response timeout.

| run | checks on time | claim p95 | results p95 | open connections | API pool in use p95 / max | DB commits/s |
|---|---|---|---|---|---|---|
| 300 agents x 10 monitors at 60 s, plus 1,000 on our worker | all (0% late, both kinds) | 18 s (long poll) | 0.01 s | 600 | 6 / 20 | 816 |
| 300 idle agents (no monitors) | n/a | 24 s (long poll) | n/a | 300 | 2 / 10 | 377 |

No refusals, no stale or invalid results, no location marked offline, no missed checks. The cost is the database: a waiting claim
looks for jobs every second (`agentapi.pollEvery`), so each connected agent costs about 1.25 transactions a second even when idle, and that
grows with the number of agents, not with the checks. Fine for launch; before agents reach the thousands, poll less often or wake claims
when the scheduler queues their jobs. Rerun on a server sized like production before then
(`go run ./cmd/loadtest -db … agents -agents 300 -per-agent 10 -base 1000`).


## Follow-ups found while building

- **Telling customers about an agent vulnerability** (built 2026-12-17, migration `000082`): the Terms promise to notify affected
  customers of material vulnerabilities. Staff send a notice from the staff page ("Agent security notices"); it emails the owner of every
  organization with an agent older than the fixed version, or one that hasn't reported a version yet, naming its outdated agents
  (`privatelocations.SendAdvisory`, `AdvisoryJob`). Runbook: `docs/operations.md`, "Private location agents".

- **"Update needed"** (built 2026-12-17, migration `000084`): see "Versions". Raising the minimum is now a one-line change to
  `agentversion.Min` in a release, after an agent release that the agents left behind can update to.

- **The agent binary carried database code** (done, 2026-12-17): the result store moved from `internal/checks` to `internal/results`, and
  `Spec`/`Execute` from `runcheck` to `internal/checkspec`. The agent now links only the check engine, `safehttp` and `uuid` (16 MB to 7 MB).
- **The repository is public,** so the agent's source is published whatever is decided about "publishing the source" (decision 2). What is
  left to decide is the license under which customers may run and inspect it.
- **Saving a monitor for a private location** (decided 2026-12-17, built in step 4): a monitor that runs only from private locations accepts
  private and internal targets: private addresses, internal host names (including single-label names such as `intranet`) and any port, for
  websites, workflows, TCP and DNS (where the expected answer may be a private address). Monitors on HawkEye's regions keep today's rules. A
  monitor never mixes the two (see "One kind of location per monitor"), and moving one from private locations to HawkEye's regions validates
  it again, refusing a private target with a message that says why. The agent's own rules still apply on top.

## Decisions (2026-12-17)

The owner chose the proposal for each open question below:

1. **Plans:** Free 0, Pro 1, Agency 5 (`plans.max_private_locations`).
2. **Source:** signed binaries and the image first; decide on publishing the source before launch.
3. **Default allowlist:** everything except cloud metadata and loopback; setup and the docs recommend setting `HAWKEYE_AGENT_ALLOW`.
4. **Kinds in v1:** `http`, `workflow`, `tcp` and `dns`; only `http` and `tcp` if step 2 runs long.
5. **Offline:** 90 s to start (tune it from the metrics), and the "private location offline" alert goes to the same destinations as outages,
   with their routing. Delays, quiet hours and grouping were in the proposal but don't apply (changed while building step 3: see "Offline
   handling").

The decision to go ahead was made from the owner's judgment of demand rather than a fixed sign-up count.

## Open questions as asked

1. **Which plans, and how many locations?** Proposal: Free 0, Pro 1, Agency 5. Monitorion includes private locations on its free plan;
   Checkly includes them only on Team.
2. **Open-source the agent?** Customers can audit code they run inside their network, and that builds trust. But the agent uses
   `internal/checks`, so publishing it means publishing that package (or splitting it into a public module). Proposal: ship signed binaries
   first and decide on the source before launch.
3. **Default allowlist.** The proposal allows everything except metadata and loopback, and recommends setting an allowlist. The stricter
   option is no targets until the customer sets an allowlist: safer, but setup has an extra step.
4. **Which kinds in v1?** Proposal: `http`, `workflow`, `tcp` and `dns`, since they share `internal/checks`. Ship only `http` and `tcp` if
   step 2 runs long.
5. **Offline threshold** (90 s proposed) and whether the "offline" alert goes to the same destinations as outages or only to owners.
