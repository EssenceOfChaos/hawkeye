# Plan: "slower than usual" alerts (response-time baselines)

Status: **steps 1 to 3 built** (the histograms, the baselines and shadow mode, migrations `000062` to `000064`) and
shipped (2026-12-05, PR #125). **Step 4 built** (2026-12-15, migration `000073`): detection and the alerts. **Step 5 built** (2026-12-15, no
migration): customers turn it on in the API, MCP and the website form, and see the usual band on the chart (see *As built (step 5)* under section 5).
The release bar was met before step 5 (95% of 20 monitors). **Next:** step 6, rereading the bar once more monitors have baselines. About 4 build weeks in all. It builds on slow-response alerts (migration `000021`), hourly rollups
(`internal/rollups`, migration `000047`) and the timing breakdown (`docs/plan-timing-breakdown.md`), and it adds the per-hour histogram that the
roadmap's "percentiles" stretch item needs.

HawkEye learns how fast each monitor usually responds at each hour of the day, and alerts when responses stay well above that. A customer no longer
has to pick a threshold. For example:

> **Shop API is slower than usual.** Responses have taken about 2.4 s for the last 5 checks. At this time of day they usually take 180 to 420 ms.
> Most of the extra time is the server's wait for a first byte: 2.1 s, against 150 ms usually.

## Why

- **Fixed thresholds are hard to set.** Today a customer must choose `slow_threshold_ms` themselves. If they set it too low, they get false
  alarms. If they set it too high, a site that went from 150 ms to 900 ms never alerts. Most monitors have no threshold at all, so they never get
  a slowdown alert.
- **It fits the promise.** "Effortless" means the customer doesn't have to tune anything. Datadog and New Relic sell anomaly detection as an
  enterprise feature. HawkEye can offer it with no setup.
- **Most of it exists already.** Slowdowns, their alerts, quiet hours, multi-location quorum and the "what got slower" sentence
  (`incidents.SlowCause`) already work. What's missing is a threshold that HawkEye works out itself.

## How it works today

- A monitor may set `slow_threshold_ms` (100 to 60,000) and `slow_checks` (2 to 10, default 3). `checks.ApplySpeed` counts successful checks above
  or below the threshold. After `slow_checks` in a row above it, a `slowdowns` row opens and `slow` alerts go out. The same number in a row at or
  below it closes the row with `slow_recovery`. With several locations, each location keeps its own streaks, and the monitor counts as slow while a
  majority of its locations are (`checks.Store.recordSpeed`).
- A slowdown is never an incident. It doesn't count against uptime and never appears on a status page.
- When a slowdown opens, `incidents.usualTimings` averages the past week's timing breakdown to explain which phase got slower.
- `check_rollups` keeps, for each monitor and hour, the sum, count and maximum of successful response times. **It has no percentiles**, so it
  can't say what's "usual".
- Retention deletes rollups with their raw results at the plan's history window: **7 days on Free**, 90 on Pro and 365 on Agency.
- DNS monitors and heartbeats don't support slow-response alerts. HTTP, API, TCP and multi-step monitors do.

## The design

### 1. A response-time histogram on each hourly rollup

```sql
ALTER TABLE check_rollups ADD COLUMN ms_hist integer[]  -- NULL for hours added up before this migration
    CHECK (ms_hist IS NULL OR (array_ndims(ms_hist) = 1 AND cardinality(ms_hist) = 40));
```

The histogram has 40 buckets on a log scale, each 1.25 times wider than the last. Bucket 0 holds responses under 10 ms, and bucket 39 holds
responses of 48,148 ms and over (no single request can take that long: the timeout is 30 s). Buckets are filled from the same successful, non-re-check results as `ms_sum`. Percentiles read from it are within
about ±12%. That's precise enough for alerting and for a "usual range" band on a chart. An array of 40 integers is 160 bytes per rollup row, and
there is one rollup row per monitor-hour, so it's tiny next to `check_results`.

- **As built:** the bucket edges are a fixed list of whole milliseconds, `rollups.BucketEdges` (10 ms × 1.25^i, rounded), because stored
  histograms depend on them. `rollups.insertTotals` buckets each result once with PostgreSQL's `width_bucket(response_time_ms, edges)` in a
  subquery that PostgreSQL folds into the outer query (the step still uses the `checked_at` index), then counts each bucket with
  `count(*) FILTER`. `rollups.Bucket(ms)` does the same in Go. An integration test checks that the stored histogram of every hour matches one
  added up in Go from the raw results, including values exactly on and just below every edge.
- **Cost (measured):** adding up 6 hours of 200 monitors (72,000 results) took about 130 ms with the histogram and 26 to 42 ms without, on
  Postgres.app. That's about 100 ms more for each hour of a fleet that size, which is negligible once an hour. A full rebuild of all history
  (`UPDATE rollup_state SET through = NULL`) takes about three times as long as before.
- **Backfill (as built, in the rollup job rather than the baseline job):** once caught up, each rollup step rebuilds up to 500 monitor-hours from
  the last 14 days (`rollups.BackfillWindow`) that have no `ms_hist`, newest first so a batch reads only a few hours of results. Hours whose results
  are already gone (a monitor checked more often than once a minute keeps its totals longer) are left alone. When a step finds none left, the job
  stops looking until the process restarts. Older hours stay NULL, and readers skip them.
- **Side benefit:** p50, p90 and p99 on the monitor page later need only a reader, and no new storage (the roadmap's "percentiles" stretch item).
  That work is out of scope here.

### 2. Baselines

A new package, `internal/baselines`, and a table:

```sql
CREATE TABLE monitor_baselines (
    monitor_id   uuid PRIMARY KEY REFERENCES monitors (id) ON DELETE CASCADE,
    computed_at  timestamptz NOT NULL,
    window_from  timestamptz NOT NULL,              -- the oldest hour that was used
    checks       integer NOT NULL,                  -- successful checks the baseline was learned from
    status       text NOT NULL CHECK (status IN ('learning', 'ready', 'frozen')),
    p50_ms       integer[] NOT NULL,                -- 24 values, one for each UTC hour of the day
    p90_ms       integer[] NOT NULL,
    limit_ms     integer[] NOT NULL                 -- the alert limit for each hour (see below)
);
```

- **Window:** the last **14 days**, or the plan's history window if that's shorter, which means 7 days on Free. Hours during maintenance are left
  out (`in_maintenance`), so a planned migration doesn't teach HawkEye that slow is normal.
- **Hour-of-day profile:** for each UTC hour *h*, the job adds up the histograms for hours *h-1*, *h* and *h+1* over every day in the window.
  Neighboring hours smooth out the profile. It then reads p50 and p90 from the total. If an hour has fewer than 50 checks, the profile for that
  hour falls back to the whole window's p50 and p90. Even Free's 5-minute checks give 7 × 3 × 12 = 252 checks per hour slot, so this only matters
  for new monitors.
- **The limit:** `limit = clamp(max(1.5 × p90, p90 + 150 ms), 100, 60000)`. The 150 ms floor keeps a 40 ms API from alerting just because it
  took 90 ms. The 1.5 multiplier means the new limit is clearly worse than the usual slow tail, not just the tail itself.
- **Learning:** a monitor stays `learning`, and can't alert, until it has 3 days of data and 500 successful checks. Its page shows "Learning what's
  usual: about N days left".
- **Weekday and weekend profiles are left out of phase 1.** With a 14-day window, each hour of the week would have two samples. They can come
  later for Pro and Agency, whose retention allows a 4-week window.
- **The job:** `baselines.Job`, built on `jobs.Loop` like the rollup job, runs every 6 hours after the rollups are complete
  (`rollups.Through`). It reads at most 14 × 24 rollup rows per monitor, so it costs little, and it skips monitors whose baseline was
  computed within the last 6 hours.
- **As built (step 2):** the table also has `fingerprint` and `learn_from`. `window_from` and the three arrays are NULL while there is nothing to
  learn from, and a `learning` baseline still stores values when it has some, so the monitor page can show them early. The job wakes every 10
  minutes and computes up to 200 baselines per step: those never computed, those whose monitor's request changed, and those older than 6 hours that
  aren't frozen. **Measured:** 1,000 monitors with 14 days of hourly totals took 5 steps of about 150 ms each, and a step with nothing due about
  3 ms (on Postgres.app). Paused monitors are computed like any other: with no new totals, their window empties and they go back to `learning`.
  `hawkeye_baselines{status}` counts baselines by status. Pure computation (`Learn`, `Limit`, `Ready`, `Hist.Quantile`) is separate from the job and
  unit-tested.

### 3. Freezing while slow, and the "new normal"

If the baseline kept learning during a slowdown, it would slowly absorb the slow responses and then report "back to normal" without anything
improving. So:

- While a slowdown that the baseline opened is open, the job doesn't recompute that monitor (`status = 'frozen'`).
- If the slowdown is still open after **7 days**, HawkEye closes it with a different message, "Shop API has been slower for a week, so HawkEye
  now treats 1.8 to 2.6 s as usual", then rebuilds the baseline from the last 4 days and starts learning again.
- **As built (step 2):** `baselines.Freeze`, `Unfreeze` and `Relearn` take a transaction, for step 4 to call when a slowdown opens, ends, or
  becomes the new normal. `Unfreeze` keeps the values and makes the baseline due at once. `Relearn` sets `learn_from` to 4 days back, not 3, so the
  rebuilt baseline meets the 3-day minimum at its next computation even with the hourly totals an hour or so behind. Until then (at most 10
  minutes) it is `learning` and can't alert. That gives one clear message
  instead of a misleading "back to normal", or an alert that stays open forever.

### 4. Detection: reuse the slowdown machinery

A monitor's slow-response alerts get a mode:

```sql
ALTER TABLE monitors ADD COLUMN slow_usual boolean NOT NULL DEFAULT false;
ALTER TABLE monitors ADD CONSTRAINT monitors_slow_one_mode CHECK (NOT (slow_usual AND slow_threshold_ms IS NOT NULL));
ALTER TABLE slowdowns ADD COLUMN kind text NOT NULL DEFAULT 'threshold' CHECK (kind IN ('threshold', 'usual')),
                      ADD COLUMN usual_p50_ms integer, ADD COLUMN usual_p90_ms integer,
                      ADD COLUMN ended_reason text CHECK (ended_reason IN ('recovered', 'new_normal'));
```

- **One mode per monitor:** off, "slower than X ms" (today's fixed threshold) or "slower than usual". Using one mode at a time keeps "one open
  slowdown per monitor" true, and every alert has a single clear meaning.
- In `checks.Store`, the query that reads `speedSettings` also reads `limit_ms[hour]` and `status` from `monitor_baselines`. When `slow_usual` is
  on and the baseline is `ready` or `frozen`, that limit becomes the threshold passed to the unchanged `ApplySpeed` and `recordSpeed`. Streaks,
  quorum across locations, peak tracking and recovery all work as they do today. While the baseline is `learning`, the monitor is treated as if
  slow-response alerts were off.
- **Default `slow_checks` for this mode is 5**, not 3. A baseline is less certain than a limit the customer chose. When customers set their own
  value, the existing 2 to 10 range applies.
- `SlowStarted` stores `kind = 'usual'`, the limit that applied as `threshold_ms`, and that hour's p50 and p90. `SlowCause` is reused as is.
- **Re-checks and failed checks** are left out, as they are today. A down site is an incident, not a slowdown.

**As built (step 4):**

- `checks.Store.Record` reads `slow_usual`, the open slowdown's kind and start, and the baseline's status and its limit, p50 and p90 for the
  result's UTC hour. With the setting on and the baseline `ready` or `frozen`, that limit goes to the unchanged `ApplySpeed` and `recordSpeed`;
  while it is `learning` (or missing) the alerts are off, and an open slowdown is left as it is. Each check is compared with its own hour's limit.
- The slowdown hook takes a `checks.SlowStart` (kind, limit, the hour's usual range) and `SlowEnded(…, reason)`. Opening a usual slowdown freezes
  the baseline; recovering unfreezes it. At the first counted success after `baselines.NewNormalAfter` (7 days), the store ends it as
  `new_normal`: the streaks start over, `slowdowns.new_p50_ms`/`new_p90_ms` get the range of the last `RelearnWindow` (4 days) from the hourly
  histograms (NULL without any), and `baselines.Relearn` runs. Shadow mode uses the same constant.
- No new event types: the new normal is sent as `slow_recovery` (PagerDuty resolves; quiet hours and routing unchanged), and the copy follows
  `kind` and `ended_reason`. Webhooks add `kind`, `usual_p50_ms`, `usual_p90_ms` and `ended_reason` to `slowdown`.
- Quiet closes (`monitors.resetSpeed`, the plan pause) unfreeze the baseline, or nothing would.
- Shadow mode skips monitors with `slow_usual` on, and ends an open shadow slowdown as `stopped` when the alert is turned on: the alerts own
  that baseline from then.
- `slow_checks` is used as stored. Step 5 sets it to `baselines.SlowChecks` (5) when the API turns `slow_usual` on without a value.
- **For step 5:** a change of `slow_usual` must be part of `speedReset` in `monitors.Update`, so switching modes closes the open slowdown quietly
  and unfreezes the baseline (`resetSpeed`).
- The new normal needs a response still over the limit after the week: a quicker first success (after an outage or a pause) counts as usual
  and the slowdown recovers. Shadow mode does the same.

### 5. Where it's shown

- **Monitor form:** "Alert on slow responses: Off / When slower than usual / When slower than [ ] ms". "Slower than usual" comes first and is
  described as needing no setup.
- **Monitor page:** a shaded **usual range** band (p50 to p90 for each hour) behind the response-time chart, from `monitor_baselines`. It's shown
  for every monitor with a ready baseline, whether or not the alert is on. That shows what the feature does before anyone turns it on, and it explains
  every alert. Hovering the band shows "Usually 180 to 420 ms at 14:00 UTC".
- **Alerts** (`notifications.renderSlow`): "is slower than usual" with the usual range for that hour, instead of "slower than 500 ms". The
  "new normal" close has its own copy. Slack, Discord, Teams, Telegram, PagerDuty and webhooks all receive the same facts. Webhooks get `kind`,
  `usual_p50_ms` and `usual_p90_ms`.
- **API and MCP:** `slow_usual` on create and update. Validation rejects it together with `slow_threshold_ms` ("choose one"), and on DNS and
  heartbeat monitors. `GET /monitors/{id}` and MCP `get_monitor` add `usual_response: {status, p50_ms, p90_ms, limit_ms}` for the current hour.
  `docs/api.md` and the public API guide are updated.
- **AI incident analysis** (later, not in phase 1): add the usual range to the snapshot it reads, so "took 2.4 s" also says how unusual that is.

**As built (step 5):**

- `monitors`: `slow_usual` on `Monitor`, `CreateInput` and `UpdateInput`, read and written with the other slow columns. Turning it on without
  `slow_checks` sets 5 (`baselines.SlowChecks`). Validation: with a threshold, `slow_usual` says "choose one"; DNS and heartbeats refuse it. A change
  of `slow_usual` is part of `speedReset`, so switching modes closes an open slowdown quietly and unfreezes the baseline. It's refused on a
  monitor checked too rarely to reach `MinChecks` within its learning window (`baselines.MaxIntervalSeconds`: the window, or the plan's history
  when shorter, times its locations, over 500), which would otherwise stay learning for good. A clone keeps the mode, and
  the account export includes it.
- `baselines.UsualFor(b, found, now, interval)` makes `usual_response`: `frozen` reads as `ready`; a monitor with no row yet reads as learning;
  `learning_days_left` is the longer of the span still missing (of `MinSpan`) and the checks still missing (of `MinChecks`) at the monitor's
  interval, rounded up to days, at least 1. `Get` sets it for website, TCP and multi-step monitors; the list doesn't.
- MCP: `get_monitor` gives `slow_usual` and `usual_response` without the hourly arrays; `create_monitor` takes `slow_usual`.
- Web: the website form's "Alert on slow responses" is a choice of Off, "When slower than usual" and "When slower than [ ] ms"; choosing a mode
  sets the checks in a row to 5 or 3. The TCP and multi-step forms have no slow-response settings (threshold included), so there it's API and MCP
  only. The monitor page says "slow-response alert when slower than usual", shows "Learning what's usual: about N days left." while learning and
  on, and its own slowdown banner. The band (`usualBand` in `web/src/chartData.ts`) is drawn for buckets of an hour or less, per point by its UTC
  hour, with the "Usually … at HH:00 UTC" tooltip line.
- **Changed after release (2026-12-15):** the band is drawn only once the baseline is `ready`, for every monitor whether or not the alert is on,
  not while it is still learning: a band from a few hours of data misled more than it showed. Switching back to a threshold through the API
  sets 3 checks in a row again (5 for slower than usual), and the learning countdown counts each location's checks.

### 6. Rollout: shadow mode first

Whether this alerts too often is the whole question, so it runs silently before anyone can turn it on:

1. **Shadow (1 to 2 weeks in production):** baselines are computed for every monitor that has response times. A shadow evaluator works like
   `recordSpeed` but only increments `hawkeye_usual_slowdowns_shadow_total{type}` and writes rows to a `slowdown_shadow` table, which retention
   cleans up after 30 days. It sends nothing.
2. **Check:** the admin page shows how many shadow slowdowns each monitor would have had, and how many were real (a slow phase in the timing
   breakdown, or a later outage) compared with noise. **Bar for release: 95% of monitors would get fewer than 2 slowdown alerts a month.** If not,
   tune the multiplier, floor and `slow_checks` before launch, not after.

**As built (step 3):**

- **A job, not part of recording a check.** `internal/slowshadow` follows `check_results` by id (`slowdown_shadow_state.last_id`, starting at the
  newest result when first deployed) and replays each successful, non-re-check result outside maintenance through the real `checks.ApplySpeed`,
  with the baseline's limit for the result's UTC hour and `baselines.SlowChecks` (5). It keeps each location's streaks in `slowdown_shadow_speed`,
  and applies the same majority of locations (`regions.Quorum`, over the plan's effective locations) as `recordSpeed`. Replaying keeps shadow
  mode off the busiest code path and lets the whole package be deleted at the end. The cost is a small difference from step 4: the replay sees
  results up to a minute later, and decides from results in id order. **Measured:** 20,000 results across 1,000 monitors in one step took
  about 35 ms.
- **It behaves as the alerts will:** opening a shadow slowdown freezes the baseline, recovering unfreezes it, and a week still slower closes it
  as `new_normal` and calls `baselines.Relearn`. A shadow slowdown whose monitor is deleted, or whose baseline starts learning again (its request
  changed), ends as `stopped`.
- **Rows:** `slowdown_shadows` (when, the hour's limit, p50 and p90, the slowest response above the limit, how it ended), deleted 30 days after
  ending. `hawkeye_usual_slowdowns_shadow_total{event}` counts opened, recovered, new_normal and stopped. `DISABLE_SHADOW_SLOWDOWNS=true` turns
  it off.
- **Staff page:** "Slower than usual (shadow mode)" shows the release bar: the share of monitors with a ready or frozen baseline whose shadow
  slowdowns over the last 30 days (or since it started) come to under 2 a month. It also shows how many lasted 30 minutes or more, how many
  overlapped an outage of the same monitor (started while open or within an hour after), how many became the new normal, and the 10 monitors
  with the most, by organization prefix and kind only. A monitor whose baseline became ready partway through is counted over the whole period,
  which flatters the bar slightly. The "slow phase in the timing breakdown" signal from the draft is left for step 4, where `SlowCause` runs anyway.
3. **Release as opt-in**, including for existing monitors (no alerts change on their own).
4. **Later decision:** make "slower than usual" the default for *new* monitors without a threshold, based on the shadow numbers and on
   customers turning it off.

## Edge cases

- **Several locations:** rollups and baselines are kept per monitor, not per location, so a monitor checked from Europe and the US gets one
  profile that mixes both. Each location still keeps its own streak against the shared limit, and the quorum rule applies. A distant location sits
  near the mixed p90 and may hold a slow streak more often. Shadow mode will show whether that matters. If it does, add `region` to the rollup key
  and baselines (larger: it changes every rollup reader). See *Decisions*.
- **Monitor edited:** if a monitor's URL, method, body, type or locations change, its old baseline describes a different request. The job resets
  it to `learning`. As built, it compares an md5 `fingerprint` of the kind, method, URL, body, headers, TCP port, locations and workflow steps
  (secrets are left out: entering one again changes its ciphertext, not the request), and learns only from whole hours after the change
  (`learn_from`). A frozen baseline is reset too. Changing the name, tags or alert settings doesn't.
- **Interval changed:** no reset. Percentiles don't depend on how often the monitor is checked.
- **Downgrade to Free:** the window shrinks to 7 days at the next run. Nothing is deleted early.
- **Sub-minute checks:** histograms come from rollups, which keep the whole plan window even though raw results last 30 days, so nothing changes.
- **Paused monitors:** the job computes them like any other (it costs little). After 14 days paused, the window has no data and the baseline goes
  back to `learning`.
- **Workflows:** the profile uses the whole workflow's response time, as threshold alerts do. Baselines for each step are left for later.

## Plans

**Every plan**, Free included. Computing baselines costs almost nothing (rollups only), Free's 7-day window is enough, and it's one of the clearest
ways to show what HawkEye does compared with ping tools. If a difference between plans is wanted later, weekday and weekend profiles (which need 4
weeks of history) can be Pro and Agency only.

## Testing

- **Unit:** bucket edges (SQL and Go agree), percentile from a histogram, the limit formula and its clamps, hour-of-day smoothing and fallback,
  `learning` to `ready`, reset on edit, the 7-day "new normal" decision.
- **Integration (Postgres):** rollups with `ms_hist` match the histogram computed from raw results (the existing rollups-equal-raw test,
  extended). The backfill. The baseline job (maintenance hours left out, re-checks left out, frozen while a usual slowdown is open, window
  limited by plan). Detection opens and closes a `kind = 'usual'` slowdown, and reaches quorum across locations. The constraint rejects both modes
  at once. Retention deletes shadow rows.
- **Web:** form modes and validation, the band on the chart, "learning" state.
- **Alert copy:** golden tests for every channel, for `usual` and `new_normal`.

## Build order and effort

| Step | Work | Estimate |
|---|---|---|
| 1 | `ms_hist` migration, `insertTotals`, `rollups.Bucket`, backfill, tests | 4 days |
| 2 | `internal/baselines`: table, job, profile, limit, learning, freeze and new normal, metrics | 4 days |
| 3 | Shadow evaluator, `slowdown_shadow`, admin page numbers. **Deploy here and let shadow mode run.** | 2 days |
| 4 | Detection: `slow_usual`, `slowdowns.kind`, wiring into `recordSpeed`, alert copy for all channels | 4 days |
| 5 | API, MCP, docs (`docs/api.md`, public guide); web form, chart band, learning state | 4 days |
| 6 | Tune from shadow data, then release as opt-in | 2 days |

About **4 build weeks**, plus 1 to 2 weeks of shadow mode running in production between steps 3 and 4. Shadow mode can overlap with steps 4 and 5.

## Decisions (2026-12-04)

1. **Plans:** every plan, Free included.
2. **Default:** opt-in at launch. Whether to turn it on by default for new monitors is decided later, from the shadow data.
3. **Several locations:** one shared profile per monitor in phase 1. Add `region` to rollups and baselines only if shadow mode shows distant
   locations holding slow streaks too often.
4. **Name:** "slower than usual", not "anomaly alerts", which sounds like the enterprise tools this audience is leaving.
