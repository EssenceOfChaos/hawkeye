# Plan: 15-second checks (Enterprise)

Status: **proposed** (2026-12-24). Meant for an Enterprise plan that doesn't exist yet: no current plan changes, and nothing is advertised until
that plan is sold. Enterprise itself (price, limits, whether it's bought online or through a conversation, its Stripe price) needs its own plan;
this one covers only the faster checks it would include.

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
worst. Open question 3 decides whether 15-second monitors get a 5-second re-check.

## Who gets it, and from where

- **A plan setting, as now.** `plans.minimum_check_interval_seconds` already decides how often each plan may check. The Enterprise row gets 15;
  no other row changes. The scheduler already raises a monitor's interval to its plan's minimum (`EffectiveCheckIntervalSeconds`), so a
  downgrade from Enterprise needs no new code: 15-second monitors run every 30 seconds on Agency, and so on.
- **A cap on how many.** A new plan limit, `plans.max_fast_monitors` (monitors checked every 15 seconds), 0 on every current plan. Each
  15-second monitor costs four checks a minute **per location** and writes every result to the one database, so an Enterprise account with all
  its monitors at 15 s from three regions could take most of the server on its own (see *Capacity*). The cap is checked when a monitor is
  saved, by bulk `set_interval`, and by imports; past it the API says how many 15-second monitors the plan includes.
- **From any location: HawkEye's regions and private locations.** Offering 15 s only on private locations looks cheaper, since the customer's
  machine runs the check, but it isn't much cheaper: an agent's results go through the same `results.Store.Record` into the same database, and
  the database, not the check slots, is the limit once `WORKER_CONCURRENCY` is high enough (`docs/plan-high-availability.md`). It would also make
  the allowed interval depend on the location, which the form and API would have to explain.

## Which monitors

- **Websites and APIs** (`http`) and **TCP ports** (`tcp`).
- **Not DNS.** Resolvers cache answers for their TTL, usually minutes, so checking a record every 15 seconds mostly sees the same cached answer,
  and DNS change alerts are confirmed across locations anyway. DNS stays at 30 seconds on Enterprise.
- **Not multi-step API checks** (60 s: a run may take 60 s), **heartbeats** (unchanged; a heartbeat's period is how often the customer's job
  runs), or **requests that change data** (5 minutes, `MinWriteIntervalSeconds`, whatever the plan).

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
3. **Confirmation.** As built, two checks 15 seconds apart are the confirmation: `results.recheckDelay` never goes below 10 seconds, which
   doesn't fit before the next check. Customers who want an alert on the first failure set the failure threshold to 1, as today. Open question
   3 is whether to lower that floor to 5 seconds for 15-second monitors.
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

### Private locations

Nothing changes in the agent. A claim returns within a second of a job being queued (`agentapi.pollEvery`), and the agent sends results within
half a second of the first in a batch (`flushAfter`). The offline rule (90 seconds without a claim) doesn't depend on the interval. Before
launch, load-test agents at 15 seconds too (`cmd/loadtest agents -interval 15`).

### App, API and MCP

- **Monitor form**: the "Check every 30 seconds" switch becomes a choice of "Every 15 seconds" or "Every 30 seconds" beside the minutes, shown
  only for the plan's intervals and only for websites, APIs and TCP ports that don't change data. When the cap is reached, 15 seconds is shown
  disabled, with how many the plan includes.
- **API and MCP**: `check_interval_seconds` accepts 15 under the same rules; `create_monitor`'s description names the plans that allow it.
  `GET /usage` adds `max_fast_monitors` and the count in use.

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
  total, or the managed database (`docs/plan-high-availability.md`, step 3) comes first. Open question 1's 100 monitors from three regions is
  20 checks a second.
- **The delay alert can drop to 10 seconds.** The oldest queued check never waited more than 4.7 s in these runs, so `HawkEyeChecksDelayed`
  at 10 s (from 15) still stays quiet when all is well and fires before a 15-second check is skipped.
- **Not measured yet:** agents at 15 seconds (`cmd/loadtest agents -interval 15`), and production's own shape (step 3 under *Order of work*).
  A run at 40 checks a second overlapped with builds on the test machine, and its repeat ran while the Mac slept, so neither is reported.

## Sweep (CLAUDE.md "Every feature also updates")

When Enterprise launches, with it: the pricing card and comparison table (`PlanDetails.tsx`, `planCopy.ts`), `plans.go` plus the migration for
`max_fast_monitors`, the plan's row, `web/src/plans.json` (regenerated), the Terms' plan list in `LegalPages.tsx`, public docs (the interval
line in `docsArticles.tsx` and its re-check section, and the re-check hint in `src/components/AlertTiming.tsx`), `web/public/llms.txt`, `README.md`, `docs/api.md` (`/usage`, the
interval rules), `docs/operations.md` (the delay alert's new threshold) and the copy sync tests. Not affected: the landing page (it lists no
intervals beyond the pricing cards), emails and alert wording, legal pages beyond the plan list (no new data is collected).

## Order of work

0. **The Enterprise plan** (its own plan doc). Nothing below is sold before it.
1. **Engine** (no customer-visible change, since no plan allows 15 seconds): the floor and its migration, DNS's own floor, the timeout rule at
   15, TCP's shared-result age, and tests with the real scheduler and worker at 15 seconds.
2. **The cap**: `plans.max_fast_monitors` (migration, `internal/plans`, `plans.json`), enforced in save, bulk `set_interval` and imports; the
   form, API and MCP.
3. **Measure on production's shape** (see *Capacity*), including agents, and decide whether the managed database
   (`docs/plan-high-availability.md`, step 3) comes first.
4. **Launch with Enterprise**: its row gets 15 and its cap, the delay alert's threshold, and the sweep.

## Open questions

1. **How many 15-second monitors does Enterprise include?** Proposal: 100, which from three regions is 20 checks a second.
2. **Raw history for 15-second monitors.** Keep 30 days like 30-second monitors (about 41 MB per monitor and location), or 7 days (about 9.5 MB),
   with hourly totals for the plan's whole history either way. Proposal: 30 days, until disk use says otherwise.
3. **A 5-second re-check for 15-second monitors.** Without it, 15 seconds confirms an outage after 15 to 30 s, little better than Agency's
   10 to 40 s. With it, 5 to 20 s (12.5 on average), which is what makes 15 seconds clearly faster. The cost: a blip of 5 seconds or more alerts.
   Proposal: yes, by letting `results.recheckDelay`'s floor follow the interval (a third of it, so 5 s at 15), and say on the form that 15-second
   monitors alert on shorter outages.

Decided (2026-12-24): Agency's 30-second checks are re-checked after 10 seconds, confirming an outage after 10 to 40 s instead of 30 to 60
(`results.recheckDelay`, built separately from this plan).
