# Plan: 15-second checks (Enterprise)

Status: **engine built** (2027-01-01, step 1 under *Order of work*), switched off: no plan allows 15 seconds, so nothing changes for customers. The
rest is **proposed** (2026-12-24). Meant for an Enterprise plan that doesn't exist yet: nothing is sold until that plan opens. Enterprise itself
(price, limits, whether it's bought online or through a conversation, its Stripe price) needs its own plan; this one covers only the faster checks it would include.

**Announced early (2026-12-31, the owner's decision).** The pricing page's FAQ (`PRICING_FAQ` in `web/src/seo.ts`) now says an Enterprise plan is
being created, isn't on sale and may change: 1,000 monitors, 15-second checks, 2 years of history, 5,000 AI root cause analyses a month, 15
private locations and 8 or more regions.

Enterprise customers will be able to check a website, API or TCP port every 15 seconds, from HawkEye's regions and from their private
locations. Free (5 minutes), Pro (1 minute) and Agency (30 seconds) stay as they are.

## Why

Faster checks are what shortens the time to an alert. A different kind of check doesn't: a ping or WebSocket check run every 30 seconds
notices an outage no sooner than an HTTP check every 30 seconds. Holding a WebSocket open and alerting when it drops would be faster, but
connections close for ordinary reasons (deploys, load balancers' idle timeouts), so every drop would need a check to confirm it, and long-lived
connections don't fit the check queue, which hands each check to a worker for one short run.

How long an outage takes to be confirmed, with the default thresholds (two failures in a row) and the re-check (`RECHECK_DELAY`, 15 s). An
outage starts at a random moment between two checks. A re-check happens only when the next scheduled check is more than twice the delay away
(`results.wantRecheck`); the delay is cut to a third of the interval for fast monitors, never below 10 s (`results.recheckDelay`).

| Interval | How it's confirmed | Confirmed after | Average |
|---|---|---|---|
| 5 minutes (Free) | first failure, re-check 15 s later | 15 s to 5 min 15 s | 2 min 45 s |
| 1 minute (Pro) | first failure, re-check 15 s later | 15 to 75 s | 45 s |
| 30 seconds (Agency) | first failure, re-check 10 s later | 10 to 40 s | 25 s |
| **15 seconds (this plan)** | two scheduled checks | **15 to 30 s** | **22.5 s** |
| 15 seconds with a 5 s re-check (open question 3) | first failure, re-check 5 s later | 5 to 20 s | 12.5 s |

Add a few seconds for the queue and alert delivery (the scheduler ticks every second, workers look for jobs about every second, the alert
dispatcher every 2 seconds).

Until 2026-12-24, 30-second checks were almost never re-checked (a 15-second delay rarely fit before their next check), so they took 30 to 60 s, no
faster on average than 1-minute checks. They now get a 10-second re-check (`docs/plan-immediate-recheck.md`). That narrows what 15 seconds
adds: without a re-check of its own, a 15-second monitor is confirmed only 2.5 s sooner on average than a 30-second one, and 10 s sooner at
worst. That is why 15-second monitors get a 5-second re-check (open question 3, decided 2027-01-01).

### Measured time to alert

`cmd/loadtest detect` (built for this plan) runs the real scheduler, worker with re-checks, incident engine and alert dispatcher against a fake
site whose pages go down at random moments, and times each outage from the moment its page started failing. 2026-12-25: 50 monitors for each
interval and outage length, beside 2,000 healthy monitors at 60 s (51 checks a second in all), `WORKER_CONCURRENCY` 30, `RECHECK_DELAY` 15 s,
thresholds 2 and 2, against the same 2-CPU database as *Capacity*. Alert grouping was off: it holds only the second and later alerts reaching one
destination within 2 minutes, never a customer's first.

| Interval | Incident opened, avg / p90 / max | Outage alert sent, avg / p90 / max | Recovery alert after the site is back, avg / p90 / max |
|---|---|---|---|
| 15 s | 25.8 / 35.3 / 42.2 s | 27.6 / 37.3 / 44.1 s | 25.6 / 32.3 / 35.5 s |
| 30 s (10 s re-check) | 27.8 / 40.3 / 49.6 s | 29.3 / 41.3 / 49.9 s | 26.5 / 37.2 / 41.3 s |
| 60 s (15 s re-check) | 49.0 / 75.6 / 81.2 s | 50.6 / 76.3 / 83.1 s | 45.9 / 71.2 / 82.7 s |
| **15 s with a 5 s re-check** (open question 3, a separate run) | 13.6 / 20.4 / 21.9 s | 14.9 / 20.8 / 22.9 s | 14.0 / 20.5 / 22.5 s |

Every 3-minute outage alerted, no healthy monitor opened an incident, and no outage opened two. Short outages (blips):

| Interval | 8-second blip caught by a check / alerted | 20-second blip caught / alerted |
|---|---|---|
| 15 s | 56% / 0% | 94% / 24% |
| 30 s (10 s re-check) | 34% / 0% | 52% / 26% |
| 60 s (15 s re-check) | 16% / 0% | 28% / 12% |
| **15 s with a 5 s re-check** (a separate run) | 50% / 12% | 100% / 88% |

The 5-second re-check was a separate run on 2026-12-25, with the same setup and a build of `cmd/loadtest` whose `fastRecheckDelay` was 5 s
(never committed): 15-second monitors got a 5-second re-check, 30-second monitors kept 10 seconds, and those came out as in the first run
(alerts 30.0 s after an outage began on average, 28% of 20-second blips alerted). It also tried 4-second blips: none alerted at either interval.

What it says:

- **The table above holds, plus about 3 seconds.** Averages came out 2 to 4 s over the paper figures: the scheduler's jitter (up to a tenth of
  the interval), the queue and the dispatcher (1.5 to 2 s from incident to alert). Worst cases run longer than on paper too: a 30-second
  monitor's re-check doesn't fit when its check was slow or waited in the queue, and then its next scheduled check confirms it (up to 50 s).
- **15 seconds without a re-check alerts only about 2 seconds sooner than 30 seconds with one** (27.6 against 29.3 s on average, 37 against
  41 s at p90). Sold as it stands, 15-second checks would barely beat Agency. Open question 3 is what would make the difference.
- **The 10-second re-check's cost, measured:** a quarter of 20-second blips on a 30-second monitor now alert. Before it, none could (two checks
  30 seconds apart can't both land in 20 seconds). 8-second blips never alert at any of today's intervals.
- **A 5-second re-check makes 15 seconds twice as fast as Agency:** alerts 14.9 s after an outage began on average and 22.9 s at worst,
  against 29.3 and 49.9 s at 30 seconds; recoveries are announced twice as fast too. The price: 88% of 20-second blips and 12% of 8-second
  ones alert, where at 30 seconds a quarter of 20-second blips and no 8-second ones do.

## Who gets it, and from where

- **A plan setting, as now.** `plans.minimum_check_interval_seconds` already decides how often each plan may check. The Enterprise row gets 15;
  no other row changes. The scheduler already raises a monitor's interval to its plan's minimum (`EffectiveCheckIntervalSeconds`), so a
  downgrade from Enterprise needs no new code: 15-second monitors run every 30 seconds on Agency, and so on.
- **A cap on checks a minute.** A plan limit, `plans.max_checks_per_minute`, null (no such limit) on every current plan: how many checks a
  minute an account's running monitors make together, counting each location a monitor is checked from. It replaces the first idea, a number of
  15-second monitors: the cost is per check, not per interval (see *Capacity*), so one number covers fast checks and many locations alike, and
  customers spend it as they like. A row of `account_limits` raises it for one account (until migration 000092, `subscriptions.max_checks_per_minute`).
  `plans.GuardCheckRate` enforces it when a monitor is added, edited or resumed, in bulk `set_interval` and resume, and through these in
  imports, the API and MCP. A change that adds no checks is never refused, so an account over its limit keeps running and can slow down.
  **Built 2027-01-01** (migration `000090`), off until a plan has a value.
- **From any location: HawkEye's regions and private locations.** Offering 15 s only on private locations looks cheaper, since the customer's
  machine runs the check, but it isn't much cheaper: an agent's results go through the same `results.Store.Record` into the same database, and
  the database, not the check slots, is the limit once `WORKER_CONCURRENCY` is high enough (`docs/plan-high-availability.md`). It would also make
  the allowed interval depend on the location, which the form and API would have to explain.

## Which monitors

- **Websites and APIs** (`http`) and **TCP ports** (`tcp`).
- **Not DNS.** Resolvers cache answers for their TTL, usually minutes, so checking a record every 15 seconds mostly sees the same cached answer,
  and DNS change alerts are confirmed across locations anyway. DNS stays at 30 seconds on Enterprise.
- **Not multi-step API checks** (60 s: a run may take 60 s), **heartbeats** (unchanged; a heartbeat's period is how often the customer's job
  runs), or **requests that change data** (5 minutes, `MinWriteIntervalSeconds`, or 1 minute with `repeat_safe`, whatever the plan).

## What changes

### The checking engine

1. **The floor.** `monitors.MinIntervalSeconds` goes from 30 to 15, and a migration widens `monitors_check_interval_seconds_check` to 15 for
   everything but heartbeats, `NOT VALID` as in `000048` (the rule only widens). DNS gets its own floor of 30 in validation. Old regional workers
   only read the interval, so they run 15-second jobs correctly against the new schema; no `-- worker-safe` line is needed. No plan's minimum
   changes in this migration.
2. **Timeouts.** The timeout stays at most half the interval, so a 15-second check gives up after 7 seconds. The default timeout is 10 seconds,
   so a monitor created at 15 seconds without a timeout gets 7 (the default becomes the smaller of 10 and half the interval). Choosing 15 seconds
   in the form lowers the timeout to 7 and says so; the API refuses a 15-second interval with a longer timeout it was sent, as it does today for
   30 seconds and a timeout over 15.
3. **Confirmation.** A 15-second monitor is re-checked 5 seconds after its first failure: `results.recheckDelay` is a third of the interval,
   never below 5 seconds (it was 10 until 2027-01-01, which doesn't fit before a 15-second monitor's next check; open question 3, decided). When the check timed out, its
   next scheduled check comes about as soon and confirms instead.
4. **TCP's shared results.** A worker reuses a connection result for the same `IP:port` for 10 seconds (`checks.TCPConfig.ShareWindow`). A
   15-second TCP check could get a result 10 seconds old, which would cost most of the speed it was bought for. A check will accept a shared
   result no older than a third of its interval (5 seconds at 15), with the window as the upper limit.
5. **The delay alert.** `HawkEyeChecksDelayed` fires when the oldest queued check has waited over 15 seconds for 5 minutes: for a 15-second
   monitor that is a whole skipped check. Lower it to 10 seconds (*Capacity*) in the release that sells the plan.

### History and storage

Monitors checked more often than once a minute already keep individual results for 30 days and hourly totals for the plan's whole history
(`rollups.RawRetention`, `docs/plan-sub-minute-checks.md`), so uptime, status pages, charts and reports read the same amount of data whatever
the interval. Raw results are what grow: a result takes about 235 bytes with its indexes, so one 15-second monitor from one location writes
5,760 results (1.35 MB) a day, about 41 MB over 30 days. 100 monitors from three locations hold about 12 GB of raw results at any time. See
open question 2.

Reading 30 days of raw results (`cmd/loadtest read -days 30`, 50 monitors with rollups built, 2026-12-25, medians of 5 runs; 8.6 million results
at 15 s against 4.3 million at 30 s):

| Query | at 30 s | at 15 s |
|---|---|---|
| Dashboard uptime, all monitors, 24 h / 30 days | 11 / 17 ms | 43 / 66 ms |
| Response-time chart, one monitor, 30 days | 17 ms | 39 ms |
| History page (50 rows and the total), 30 days | 9 ms | 16 ms |
| Monthly report, one monitor | 23 ms | 41 ms |
| Public status page, 50 monitors, 90 days (uncached) | 125 ms | 158 ms |
| Building the hourly totals for 30 days | 18 s | 43 s |

Twice the results make reads two to four times slower, every median still well under a quarter of a second; the coldest first run was 276 ms (dashboard
uptime, 24 hours). The hourly totals job adds up one hour at a time, so 43 s for 30 days is about 0.06 s an hour. A result still takes 225 bytes
with its indexes (235 with the timing breakdown).

### Private locations

Nothing changes in the agent. A claim returns within a second of a job being queued (`agentapi.pollEvery`), and the agent sends results within
half a second of the first in a batch (`flushAfter`). The offline rule (90 seconds without a claim) doesn't depend on the interval.

Measured 2026-12-25 (`cmd/loadtest agents`, real agents and agent API, 2-CPU database as in *Capacity*): 300 agents at the same 67 checks a
second either way.

| Agents' monitors | Late | Gap p99 | Claim p95 | Results p95 | API pool in use, p95 | DB commits/s | Database CPU avg / p90 |
|---|---|---|---|---|---|---|---|
| 300 × 10 at 60 s, plus 1,000 on our worker | 0% | 67.2 s | 18.8 s (long poll) | 0.24 s | 20 of 20 | 824 | 0.66 / 1.26 |
| 300 × 3 at **15 s**, plus 400 on our worker | 0% | 17.5 s | 13.0 s (long poll) | 0.03 s | 2 of 20 | 873 | 0.41 / 0.53 |

Agents at 15 seconds cost no more than at 60: no late checks, no stale or refused results, no location marked offline, and a busier long poll
returns sooner. Found on the way, and not about this plan: at 60 seconds the agent API's 20 connections were all in use at the 95th percentile
(20,586 waits for one, 8.8 ms on average). The 2026-12-17 test, against an unlimited database, saw 6 of 20. Follow it up in
`docs/plan-private-locations.md` before agents reach the hundreds.

### App, API and MCP

- **Monitor form** (built 2027-01-01): on a plan that allows 15 seconds, the "Check every 30 seconds" switch becomes a list, "Every 30
  seconds" or "Every 15 seconds", beside the minutes, for websites, APIs and TCP ports that don't change data (DNS keeps the switch). It says
  that a check waits up to 7 seconds, and saving lowers a longer timeout to 7; going back to a slower interval restores the usual 10. On a plan
  with a cap the form shows the checks a minute this monitor makes and the account's total against its limit, and warns before saving.
- **Bulk changes** (built 2027-01-01): the bar on the monitors page offers the plan's intervals under a minute. When a selected monitor's
  timeout is over half the interval, the app asks whether to shorten it and sends `lower_timeouts: true` on a yes; the API alone refuses.
- **Usage** (built 2027-01-01): the monitors and billing pages show checks a minute against the limit, on plans that have one.
- **Staff page** (built 2027-01-01): **Account limits** raises one account's limit (`docs/operations.md`, *Staff page*).
- **API and MCP**: `check_interval_seconds` accepts 15 under the same rules; `create_monitor`'s description names the plans that allow it.
  `GET /usage` has `checks_per_minute` and `checks_per_minute_limit` (built), and MCP's `get_account_overview` the same.

## Capacity

`cmd/loadtest live` (method in `docs/plan-sub-minute-checks.md`; it already accepts `-interval 15`) on 2026-12-24 and 25, against PostgreSQL 17.12
limited to 2 CPUs and 2.25 GB with `max_connections=200`, as in the 2026-11-19 test (`docs/plan-high-availability.md`). Unlike that test, the
load tester itself wasn't limited to one CPU. 15-second monitors with a 7-second timeout (30-second ones with 10) plus others at 60 s; 5% of sites slow (3 s), 1% never
answering. "Late" is a gap over 1.5 times the interval. Database CPU is in cores (2.0 is all it had), sampled every 4 seconds.

| Monitors (fast + 60 s) | Checks/s nominal | `WORKER_CONCURRENCY` | Fast checks late | Gap p99 (fast / 60 s) | Oldest queued, max | Scheduler lag, max | DB commits/s | Database CPU avg / p90 |
|---|---|---|---|---|---|---|---|---|
| 2,000 at **30 s** + 800 (comparison) | 80 | 30 (production) | 0% | 34.7 s / 67.2 s | 2.7 s | 2.6 s | 307 | 0.42 / 0.89 |
| 1,000 at **15 s** + 800 | 80 | 30 (production) | 0% | 19.4 s / 67.2 s | 4.7 s | 2.8 s | 304 | 0.51 / 0.96 |
| 1,000 at **15 s** + 800 | 80 | 60 | 0% | 19.2 s / 67.2 s | 4.0 s | 4.0 s | 326 | 0.41 / 0.92 |
| 1,500 at **15 s** + 1,200 | 120 | 60 | 0% | 19.7 s / 67.5 s | 3.6 s | 2.2 s | 465 | 0.62 / 1.47 |
| 2,000 at **30 s** + 800, load tester on 1 CPU | 80 | 30 (production) | 0% | 34.4 s / 67.0 s | 2.8 s | 0.9 s | 305 | 0.34 / 0.38 |
| 1,000 at **15 s** + 800, load tester on 1 CPU | 80 | 30 (production) | 0% | 18.1 s / 66.9 s | 1.9 s | 0.9 s | 302 | 0.34 / 0.40 |

The last two rows ran the load tester in a container limited to 1 CPU and 512 MB, as the worker runs in production and as the 2026-11-19 test
did, beside the database.

What it says:

- **The cost is per check, not per interval.** 1,000 monitors at 15 seconds and 2,000 at 30 are both 80 checks a second, and on the same
  machine they cost about the same: the same commits a second, database CPU within a tenth of a core, no late or skipped checks. Checks every
  15 seconds wait a little longer in the queue (4.7 s at most against 2.7 s), well inside their interval.
- **At 120 checks a second, 15-second checks still ran on time** with 60 check slots: the worst gap between two checks of a 15-second monitor
  was 21.2 s. The database averaged a third of its 2 CPUs but reached three quarters at peaks, so this is near the top of what the server
  can take, as the 2026-11-19 test found (between 80 and 120 checks a second, `docs/plan-high-availability.md`). That test had the scheduler
  falling behind at 120; this one didn't, because the load tester ran with more CPU. Treat 80 checks a second as the safe limit until step 3
  measures production's shape.
- **So the cap is what matters.** Enterprise's 15-second monitors must fit, with everyone else's checks, under about 80 checks a second in
  total, or the managed database (`docs/plan-high-availability.md`, step 3) comes first. 100 monitors at 15 s from three regions is
  20 checks a second.
- **The delay alert can drop to 10 seconds.** The oldest queued check never waited more than 4.7 s in these runs, so `HawkEyeChecksDelayed`
  at 10 s (from 15) still stays quiet when all is well and fires before a 15-second check is skipped.
- **A worker on 1 CPU changes nothing at 80 checks a second**, at either interval: 15 and 30 seconds again cost the same.
- **Not measured yet:** real sites (the fake site answers plain HTTP, so checks skip the DNS lookups and TLS handshakes real ones pay for; a fake
  HTTPS site would need the checker to trust a test certificate), and production's own shape: shared vCPUs, the API, Caddy and Prometheus on
  the same CPUs, regional workers writing over the tunnel (step 3 under *Order of work*). A run at 40 checks a second overlapped with builds on
  the test machine, and its repeat ran while the Mac slept, so neither is reported.

## Sweep (CLAUDE.md "Every feature also updates")

When Enterprise launches, with it: the pricing card and comparison table (`PlanDetails.tsx`, `planCopy.ts`), `plans.go` plus the migration for
`max_checks_per_minute`, the plan's row, `web/src/plans.json` (regenerated), the Terms' plan list in `LegalPages.tsx`, public docs (the interval
line in `docsArticles.tsx` and its re-check section, and the re-check hint in `src/components/AlertTiming.tsx`), `web/public/llms.txt`, `README.md`, `docs/api.md` (`/usage`, the
interval rules), `docs/operations.md` (the delay alert's new threshold) and the copy sync tests. Not affected: the landing page (it lists no
intervals beyond the pricing cards), emails and alert wording, legal pages beyond the plan list (no new data is collected).

## Order of work

0. **The Enterprise plan** (its own plan doc). Nothing below is sold before it.
1. **Engine** (no customer-visible change, since no plan allows 15 seconds): the floor and its migration, DNS's own floor, the timeout rule at
   15, TCP's shared-result age, and tests with the real scheduler and worker at 15 seconds. **Built 2027-01-01** (migration `000089`), with the
   5-second re-check of open question 3, and imports that keep DNS at 30 seconds.
2. **The cap**: `plans.max_checks_per_minute` and one account's own value (**built 2027-01-01**, see *Who gets it*), with the API and MCP.
   The form, bulk changes, usage in the app and the staff page control followed the same day (see *App, API and MCP*).
3. **Measure on production's shape** (see *Capacity*), including agents, and decide whether the managed database
   (`docs/plan-high-availability.md`, step 3) comes first.
4. **Launch with Enterprise**: its row gets 15 and its cap, the delay alert's threshold, and the sweep.

## Open questions

1. ~~How many 15-second monitors does Enterprise include?~~ Decided 2027-01-01: no separate number; they count toward the account's checks a minute.
2. **Raw history for 15-second monitors.** Keep 30 days like 30-second monitors (about 41 MB per monitor and location), or 7 days (about 9.5 MB),
   with hourly totals for the plan's whole history either way. Proposal: 30 days, until disk use says otherwise.
3. ~~A 5-second re-check for 15-second monitors?~~ Decided 2027-01-01: yes. Measured (*Measured time to alert*): without it, 15-second alerts went out 27.6 s after an
   outage began on average, against 29.3 s for Agency's 30-second checks; with it, 14.9 s, and 22.9 s at worst against 49.9. The cost: 88% of
   20-second outages and 12% of 8-second ones alert, against 26% and none at 30 seconds. Built that way: the delay
   follows the interval (a third of it, so 5 s at 15; 30-second monitors keep 10 s), since speed is what a customer buys 15 seconds for.
   The form says that 15-second monitors alert on outages as short as 20 seconds, and customers who want fewer can choose 30 seconds or
   raise the failure threshold.

Decided (2026-12-24): Agency's 30-second checks are re-checked after 10 seconds, confirming an outage after 10 to 40 s instead of 30 to 60
(`results.recheckDelay`, built separately from this plan).
