# Plan: cron schedules and run times for heartbeats

Status: **approved** (2026-12-05) with the suggested decisions. **Step 1 built** (2026-12-05) on branch `feat/heartbeat-schedules`:
`internal/cronschedule`, migration `000066` (all of the plan's columns), deadlines from the schedule in pings, the sweeper, edits and resuming
(now computed in Go), heartbeats exempt from the plan's minimum, the API fields and the preview endpoint. **Step 2 built:** the form (*Every so often* or *On a schedule*, presets, a time zone picker
defaulting to the browser's, the next runs from the preview endpoint), the schedule and next expected run on the monitor page and list, and the
copy the plan-minimum exemption changed (the pricing cards' "cron jobs every minute", the cron FAQ, the Cronitor free-plan line, `llms.txt`).
**Step 3 built:** `/ping/<token>/start`, run times in results and the ping log (`heartbeat_pings.run_ms`, added to migration `000066`
before release), `run_too_long` from the sweeper, the maximum run time in the API, and the alert wording in email and chat. **Step 4 built:** the *Average run time* chart and a *Run time*
column in the history for heartbeats that ping `/start`, starts and run times in the ping log, *running since … must finish by …* on the monitor
page, the *Too long* result and incident label, the maximum run time in the form's *Advanced* section, and a *Measure run time* snippet.
**Step 5 built:** MCP (`create_monitor` takes `schedule`, `timezone` and `max_run_minutes`; monitor details return them), the three plugins'
skill (cron expressions passed as found, `/start` for longer jobs; version 0.4.0), the public cron docs, the cron landing page and main landing
card and FAQ, the Cronitor comparison (cron schedules and run times are no longer listed as Cronitor's advantages), `llms.txt`, README and
`docs/architecture.md`. hawk_eye 0.2.0 (`HawkEye.start/2`, `track(..., start: true)`, Oban `report_start: true`, off by default because each
retry starts again) was released on Hex on 2026-12-06 (tag `v0.2.0`); the Elixir page, the cron docs and `llms.txt` describe it. About 2½ build weeks. It builds on heartbeat monitors (migration `000030`, `internal/heartbeats`,
`docs/api.md` *Heartbeat monitors*).

## Why

A heartbeat today expects a ping every *period*, plus a grace time. That fits "every 15 minutes" and "once a day", but not the schedules people
actually write:

- **"Weekdays at 9:00" can't be described.** With a 1-day period it alerts every Saturday and Sunday morning. With a 3-day period a Tuesday that
  never ran goes unnoticed until Friday.
- **Time zones and daylight saving.** "Every day at 9:00 New York time" moves an hour against UTC twice a year. A period can't follow it.
- **No run times.** HawkEye hears when a job finishes, not when it started, so it can't say how long a run took, and a job that starts and hangs
  looks the same as one that never started: nothing happens until the next run is late.

Healthchecks.io and Cronitor both do these. Our Cronitor comparison page lists both as reasons to pick Cronitor (`CRONITOR_WINS` in
`web/src/pages/compare/CompareCronitorPage.tsx`). For a customer who mostly monitors cron jobs, they are the first things they look for.

## Goals

- **A heartbeat can follow a cron schedule** (`0 9 * * 1-5`) in an IANA time zone (`America/New_York`), instead of a period. It is late at the
  scheduled time plus its grace time, and daylight-saving changes are handled the way cron itself handles them.
- **A job can report that it started** (`/ping/<token>/start`). HawkEye then records each run's **run time**, shows it as the heartbeat's chart,
  and alerts when a run **started but didn't finish** within a maximum run time.
- Everything a heartbeat has today keeps working: incidents and alerts, alert delay, quiet hours, maintenance windows, pausing, uptime, reports,
  status pages, badges, the API, MCP and the plugins. A heartbeat that uses neither feature behaves exactly as today.
- On every plan.

## Non-goals (v1)

- **systemd `OnCalendar` syntax.** The plugins turn a timer into a cron expression when it can be written as one, and into a period otherwise.
- **Cron with seconds** (6 fields), and `L`, `W`, `#` and `?`.
- **Run IDs for overlapping runs** (`?rid=`). Each start replaces the previous one, so when runs overlap, the run time is measured from the most
  recent start. Few small teams run overlapping copies of one job.
- **Alerts when a run is slower than usual.** Run times feed the same response-time column as checks, so the response-time baselines
  (`docs/plan-anomaly-baselines.md`) can cover them later.
- **Log-only pings** (`/log`) and **keyword rules** on ping bodies.
- **Creating a heartbeat from its first ping** (Healthchecks' `?create=1`).

## Design

### Schedules

**Data** (migration `000066_heartbeat_schedules`, additions only, so the release before it runs fine against it):

```sql
ALTER TABLE monitors
    ADD COLUMN heartbeat_schedule text CHECK (char_length(heartbeat_schedule) <= 100),   -- a cron expression; NULL: every check_interval_seconds
    ADD COLUMN heartbeat_timezone text CHECK (char_length(heartbeat_timezone) <= 64),    -- an IANA name; NULL with a schedule means UTC
    ADD CONSTRAINT monitors_heartbeat_schedule_kind CHECK (heartbeat_schedule IS NULL OR kind = 'heartbeat');
```

- **Parsing** lives in `internal/heartbeats/schedule.go`, on `github.com/robfig/cron/v3`'s standard parser: five fields, names (`MON`, `JAN`),
  ranges, lists, steps, and `@hourly`, `@daily`, `@weekly`, `@monthly` and `@yearly`. Kubernetes uses the same parser for `CronJob`, so an
  expression copied from a Kubernetes manifest means the same thing here. Time zones load from the embedded database (`time/tzdata`, already
  imported for quiet hours), so they work on the hardened images.
- **Validation:** the expression parses; the time zone loads; the schedule has a run within the next 400 days (so `0 0 30 2 *` is refused); and
  the shortest gap between runs over the next year is at least 60 seconds (heartbeats are exempt from the plan's minimum, *Decisions*, 2). Errors name the field, as
  the other monitor validation does.
- **`check_interval_seconds`** stays filled for scheduled heartbeats, with the shortest gap between runs. Code that reads it (the plan minimum,
  reports, bulk edits) keeps working, and `set_interval` keeps skipping heartbeats.

**When a ping is due.** One function decides it:

```go
// nextDeadline is when a heartbeat that last checked in at `from` is overdue.
func nextDeadline(m Heartbeat, from time.Time) time.Time
```

- **Period** (no schedule): `from + period + grace`, as today.
- **Schedule:** the first scheduled time after `from + earlyPing`, plus grace. `earlyPing` is 30 seconds. A ping a few seconds before its
  scheduled time (the customer's clock runs a little fast) counts for that run, instead of being taken as the run before and causing a false
  missed run.
- The ping, the sweeper (`internal/heartbeats/sweeper.go`), resume and edits all call it. Today each computes `period + grace` itself.
- **After a miss**, the sweeper records the missed run, as today, and the next deadline is the next scheduled time after the missed one, plus
  grace. A weekday job that misses Friday is next due Monday, not Saturday.
- **HawkEye's own downtime** keeps its rule. A heartbeat whose last ping is older than the end of a gap in receiving pings gets its next
  scheduled time after the gap, plus grace, before it can be called missed.
- **Daylight saving:** a fixed-hour run in the hour that happens twice in autumn is expected once, at the first, as cron runs it (the parser
  alone would expect it twice, and raise a false missed run); a run whose hour is `*` is expected in both copies. A run in the hour skipped in
  spring isn't expected that day (cron runs it just after the change): an extra ping never alerts, so this can only miss that one day's missed
  run. Tests cover both, in `America/New_York` and `Europe/London`, with times in the zone and in UTC. Until
  December 2026 the repeated-hour check read the zone of the time passed in, so with UTC times (a server whose clock is UTC, as the sweeper's
  are) it never fired and a fixed-hour job was expected twice on the autumn change.

**Showing it.** The monitor page says when the next run is expected, in the heartbeat's time zone and the viewer's: *Next run expected Mon 9:00
(New York), 3:00 PM your time; late after 9:30.* The monitors list shows the schedule (`0 9 * * 1-5`) where it now shows the period.

**Preview.** `POST /monitors/heartbeat-schedule/preview` `{schedule, timezone}` returns `{next_runs: [5 times], shortest_gap_seconds}` or the
validation error. The form uses it as the person types, so the form and the server never disagree about what an expression means. There is one
parser, in Go.

### Run times

**Data** (the same migration):

```sql
ALTER TABLE monitors
    ADD COLUMN heartbeat_max_run_seconds integer CHECK (heartbeat_max_run_seconds BETWEEN 60 AND 604800),  -- NULL: the grace time
    ADD COLUMN run_started_at timestamptz;                                                                   -- the current run's start
ALTER TABLE heartbeat_pings DROP CONSTRAINT heartbeat_pings_kind_check,
    ADD CONSTRAINT heartbeat_pings_kind_check CHECK (kind IN ('success', 'fail', 'start'));
ALTER TABLE check_results DROP CONSTRAINT check_results_error_category_check, ADD CONSTRAINT check_results_error_category_check
    CHECK (error_category IN (... the existing values ..., 'run_too_long'));
```

The constraints only gain values, so the file carries a `-- worker-safe:` line for `scripts/check_migrations.py`.

**The start signal.** `GET`, `HEAD` or `POST /ping/<token>/start`:

- It is logged like any ping (kind `start`). On a paused heartbeat it is logged and ignored, as today.
- It sets `run_started_at`, and moves the deadline to `start + max run time` (the grace time when none is set). It records no result and
  changes no status: a heartbeat that is down stays down until a run finishes.
- If the start is late, it doesn't stop the late alert: the run did start, so it counts as checking in. The deadline it sets is when the run
  must finish.

**Finishing.** A success, fail or exit-status ping after a start:

- **Records the run time** in the result's `response_time_ms`: the time from `run_started_at` to this ping. The heartbeat's chart, hourly rollups,
  reports and the API then show run times with no new storage. On the monitor page the chart says *Run time* for heartbeats.
- Clears `run_started_at`, and sets the next deadline as above.
- A finish with no start keeps working as today: no run time.
- A start older than 7 days is treated as no start, so a stray start can't produce a run time of weeks.

**Started but didn't finish.** When the deadline set by a start passes, the sweeper finds the heartbeat as it finds any overdue one:

- It records a failure with `error_category: "run_too_long"`, summary *Started at 03:00 UTC and didn't finish within 1 hour*.
- It clears `run_started_at` and sets the next deadline from the scheduled run.
- The run's own finish, when it comes, resolves the incident. It isn't timed: the start was cleared (*Changes while building*).

**Alert wording** (`internal/notifications/render.go`, `internal/email/content.go`): beside "did not check in on time" and "reported a failure",
a third problem: *started at 03:00 and hasn't finished after 1 hour*. Chat, email, webhooks (`incident.cause_category: "run_too_long"`) and
PagerDuty all get it.

**The ping log** shows starts, and each finish shows its run time.

### API and MCP

- **`heartbeat` on monitors** gains `schedule`, `timezone`, `max_run_seconds`, `running_since` and `next_expected_at`. **Create and update** take
  `schedule`, `timezone` and `max_run_seconds`.
- With `schedule` set, `check_interval_seconds` is ignored on input and returned as the shortest gap. Sending both is not an error: the schedule
  wins. Clearing `schedule` (`null`) goes back to the period.
- **MCP:** `create_monitor` takes `schedule`, `timezone` and `max_run_minutes`; `get_monitor` returns them, with `running_since` and the next
  expected run.

### The form

The heartbeat section of the monitor form (`MonitorFormPage.tsx`, *Request* section for heartbeats):

- **"Runs"** offers *Every* (today's period field) or *On a schedule*.
- **On a schedule** shows the cron expression field, a time zone picker (defaulting to the browser's, from `Intl.supportedValuesOf('timeZone')`)
  and the next 5 runs from the preview, in that time zone. An invalid expression shows the server's error under the field.
- A few presets fill the field: *Every hour*, *Every day at…*, *Weekdays at…*, *Every Monday at…*.
- **Grace time** stays.
- **"Alert if a run takes longer than"** (optional, empty means the grace time) sits in *Advanced*. Its hint says it only applies when the job
  pings `/start`.
- **The setup snippet** on the heartbeat's page gains a *Measure run time* tab:

  ```sh
  curl -fsS -m 10 --retry 3 https://hawkeye.observer/ping/<token>/start
  ./backup.sh
  curl -fsS -m 10 --retry 3 https://hawkeye.observer/ping/<token>/$?
  ```

### Plugins and the Elixir package

- **The set-up-monitoring skill** in all three plugins (`plugins/*/skills/set-up-monitoring/SKILL.md`):
  - Passes a cron expression as `schedule`, with the time zone the job runs in (from `CRON_TZ`, the Kubernetes `timeZone`, the platform's
    documented zone, or UTC), instead of working out a period. A systemd timer becomes a cron expression when it can be written as one, and a
    period otherwise.
  - For jobs that take more than a minute or so, it wraps the job with `/start` and the exit status, as in the snippet above.
- **hawk_eye** (the Elixir package, its own repository): pings `/start` on Oban's job start event, so Oban jobs get run times. It is a separate
  release, and older versions keep working.

## Changes while building

- **Daylight saving (step 1):** a fixed-hour run in the repeated autumn hour is expected once; a run in the skipped spring hour isn't expected
  that day (see *When a ping is due*).
- **The early ping (step 1):** the next run is the first after `from + 30 s`, not `from - 30 s` as first written, so a ping a little early counts
  for the run it is early for.
- **A late finish (step 3):** once a run is reported as too long its start is cleared, so its late finish resolves the incident but isn't timed.
  Keeping the start would make the sweeper guess whether a heartbeat is still running or has missed its next run, which gets fragile around
  HawkEye's own downtime.
- **The ping log (step 3):** each finish stores its run time (`heartbeat_pings.run_ms`, in migration `000066`), so the log doesn't pair finishes
  with starts.
- **Edits and resuming (step 3):** an edit during a run keeps the run's deadline; resuming forgets a run left from before the pause.

## Edge cases

- **Changing the schedule, time zone or period** recomputes the deadline from the last ping, as editing the period does today. Changing a
  heartbeat between *Every* and *On a schedule* does the same.
- **Resuming** a paused heartbeat sets the deadline from now: the next scheduled time after now, plus grace.
- **A new heartbeat** still never alerts before its first ping, scheduled or not.
- **Two starts without a finish** (a retry, or overlapping runs): the second replaces the first, and the run time is measured from it.
- **A start after the deadline** set by an earlier start has passed: `run_too_long` was already recorded, and the new start begins a new run.
- **Maintenance windows and quiet hours** apply to `run_too_long` as to any failure.
- **A plan downgrade** changes nothing for heartbeats: they are exempt from the plan's minimum (*Decisions*, 2).
- **The plan minimum and flapping:** run-too-long failures go through the same incident engine, so flap suppression and grouping apply.

## Docs and "Every feature also updates"

- **Pricing cards:** no change (on every plan, not a limit).
- **Landing pages:** `CronMonitoringPage.tsx` gains cron schedules, time zones and run times in its cards and FAQ, and the main landing page's
  cron card mentions schedules.
- **Comparison pages:** remove *Cron schedules* and *Run times* from `CRONITOR_WINS`, add them to HawkEye's side, and update the cron row of
  the all-comparisons table.
- **Public docs:** `/docs/cron-job-monitoring` (schedules, time zones, `/start`, run times, the snippet).
- **Other docs:** `web/public/llms.txt`, `README.md`, `docs/api.md` (*Heartbeat monitors*), `docs/architecture.md` (the sweeper).
- **Alert wording:** `internal/notifications/render.go` and `internal/email/content.go`; the copy sync tests.
- **Legal pages:** nothing new is collected (a start ping holds what any ping holds), so no change.

## Testing

- **Unit** (`schedule_test.go`):
  - parsing and validation: aliases, names, a schedule with no run in 400 days, the shortest gap
  - `nextDeadline` for periods and schedules, with an early ping, after a miss, around the spring and autumn clock changes in two time zones,
    and on the 29th to 31st of months
- **Integration** (`heartbeats_integration_test.go`, the real store and sweeper):
  - a weekday schedule doesn't miss on Saturday and does on Monday
  - start → success records the run time, and the chart's rollup carries it
  - start with no finish → `run_too_long`, and the finish then resolves it
  - start on a paused heartbeat is ignored
  - a start doesn't resolve a down heartbeat
  - the downtime gap postpones a scheduled heartbeat to its next scheduled time
- **API:** create, update and clear a schedule; the preview endpoint; validation errors.
- **Web:** the form switches between *Every* and *On a schedule*, shows the preview and the server's error, and sends the fields; the monitor
  page shows the next run and *Run time*.
- **Migration:** `scripts/check_migrations.py` passes, and the release before this one passes its heartbeat tests against the new schema.

## Build order and effort

| Step | Work | Estimate |
|---|---|---|
| 1 | Schedules in the backend: the migration, `schedule.go`, `nextDeadline` in ping, sweeper, resume and edit, the API fields, the preview endpoint, tests | 3 days |
| 2 | Schedules in the app: the form, presets, the time zone picker and preview, the next run on the monitor page and list | 2 days |
| 3 | Run times in the backend: `/start`, run times in results, `run_too_long` in the sweeper, the alert wording in every channel, tests | 3 days |
| 4 | Run times in the app: the *Run time* chart, starts and run times in the ping log, the maximum run time field, the snippet | 2 days |
| 5 | MCP, the three plugins, the docs and comparison pages, `llms.txt`, README; then hawk_eye's `/start` (its own release) | 2–3 days |

About **2½ build weeks**. Steps 1–2 ship schedules on their own; 3–4 ship run times.

## Decisions (2026-12-05)

1. **The cron dialect:** five fields plus the `@` aliases, Kubernetes' parser (`robfig/cron/v3`). No systemd `OnCalendar` in v1.
2. **The plan minimum:** heartbeats are exempt on every plan, down to the 60-second floor, so Free watches 1-minute jobs. The pricing cards'
   "Checks every …" line says it applies to checks, and that cron jobs can run every minute. A ping costs one small insert, not a check.
3. **The maximum run time default:** the grace time when it isn't set.
4. **Run IDs:** not in v1; each start replaces the previous one.
