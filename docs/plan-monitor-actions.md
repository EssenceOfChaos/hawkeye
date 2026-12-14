# Plan: monitor actions (clone, reset stats, maintenance, quick tags)

Status: **built** (2026-12-13, branch `feat/monitor-actions`). Comes before the UptimeRobot import (`docs/plan-uptimerobot-import.md`).

## Why

People moving from UptimeRobot should find HawkEye cheaper *and* better, and never miss something they used every day. UptimeRobot's monitor
menu (⋯ on each monitor) offers Edit, Integrations & team, Maintenance, Add / Remove tags, Add to status page, Clone, Move to Group (paid),
Pause, Reset stats and Delete. HawkEye has most of these somewhere, but not **clone** or **reset stats**; maintenance means scheduling a window on
the Maintenance page, and tagging one monitor means opening its edit form. This plan adds those, in one menu on each monitor, so a switcher feels at home on day one.

## Goals

- **Clone:** copy a monitor with all its settings in one click, including its passwords and tokens, so making the fifth similar check takes
  seconds.
- **Reset stats:** start a monitor's uptime and history fresh from now, for example after fixing a setup mistake that caused false alarms, or
  after pointing a monitor at a new site. Better than UptimeRobot's version: **nothing is deleted**, and the earlier history can be restored.
- **Quick maintenance:** put one monitor in maintenance now, for a chosen time, and end it early, from its menu. Pro and Agency, like
  maintenance windows today (UptimeRobot charges for maintenance too).
- **Quick tags:** add or remove a monitor's tags from the menu. Tags already do what UptimeRobot's paid "Move to Group" does (and more: a
  monitor can have several, they filter the list and drive bulk actions), so no groups are added.
- One **⋯ menu** with these actions on each row of the monitors list and on the monitor's own page.

## Non-goals

- **Groups.** Tags cover them. The import turns UptimeRobot groups into tags (already in the import plan).
- **Bulk clone or bulk reset.** One monitor at a time, like UptimeRobot. The bulk bar keeps its current actions.
- **MCP tools** for clone or reset. Claude's uptime and monitor tools respect a reset (below), but don't perform one.
- **Resetting other learned state:** slow-alert baselines, DNS accepted records and certificate state stay as they are. Reset is about the
  numbers people read, not how checks behave.
- **Excluding a chosen period** (option C in the discussion). A possible later step if people ask.

## Anti-goals

- **Losing history by accident.** Reset never deletes. Restore is one click and is offered on the monitor's page for as long as the plan keeps
  the history.
- **A client-facing page changing without a trace.** Status pages, client links, badges and reports change after a reset, so every reset and
  restore goes in the security log, and the monitor's page always says when its stats start.
- **A clone that alerts before it is ready.** Clones are created paused.

## Approaches considered

**Reset stats.** (Picked: 1.)

1. **A reset date on the monitor.** `monitors.stats_since`; every reader of uptime and history counts from it. Nothing is deleted; restore
   clears the date. Small and reversible; every reader must honor it, which tests enforce.
2. **Delete, with a 30-day undo.** Closest to UptimeRobot, but the history is gone after 30 days, and undo would need the hourly rollups
   rebuilt.
3. **Move the old history to a hidden archived copy of the monitor.** Rewrites millions of rows, and plan limits and retention would need to
   ignore the hidden copy.

**Clone.** (Picked: 1.)

1. **Server-side copy.** One request makes a paused copy with every setting and secret, then the app opens its edit page.
2. **A pre-filled new-monitor form.** Nothing saved until Save, as UptimeRobot does, but passwords and tokens can't be pre-filled (the API never
   returns them), so the person retypes each one.

## Design

### Reset stats

**Data.** Migration `000070_monitor_actions`: `ALTER TABLE monitors ADD COLUMN stats_since timestamptz;` (null: no reset). Adding a column is worker-safe. The monitor's
JSON gains `stats_since` (null or the time).

**API.**

- `POST /api/v1/monitors/{id}/reset-stats`: sets `stats_since = now()` and returns the monitor. Resetting again moves the date to now.
- `DELETE /api/v1/monitors/{id}/reset-stats`: clears it ("restore earlier history") and returns the monitor.
- Who: anyone who can edit the monitor (members can already delete monitors, which is more drastic). Every plan. API keys need read and write.
- Security log: `monitor.stats_reset` and `monitor.stats_restored` in `internal/audit/actions.go`.

**What counts from the reset.** Each of these reads only data at or after `stats_since` for that monitor:

| Reader | Where |
|---|---|
| Uptime, response-time charts, the results list, dashboard summary, monthly reports and their PDF | `internal/reports` (`source`, `scope`, so `ComputeUptime`, `Series`, `Results`, `DashboardSummary`, `BuildMonthly`) |
| Status pages: daily bars, uptime figures, incident history | `internal/statuspage/statuspage.go` |
| Client links | `internal/clientlinks/view.go` |
| Uptime badges | `internal/badges` (through `reports.ComputeUptime`) |
| The monitor's incident list | `GET /monitors/{id}/incidents` |
| Claude's tools: `get_uptime`, `get_monitor` | `internal/mcpserver` (through `internal/reports`) |
| The 99.99% uptime milestone | `internal/milestones/job.go`: a monitor reset in the last 30 days doesn't qualify yet |

Days before the reset show as "no data" on status page bars, as they do for a new monitor.

Readers that keep everything: the account data export, the staff admin pages, retention (old data still expires on the plan's schedule),
slow-alert baselines, and opening an incident directly by its link.

**Rollups.** Readers use hourly rollups up to `rollup_state.through` and raw results after. A reset can fall mid-hour, so the per-monitor lower
bound works like a range's edges already do in `rollups.Span`: rollup buckets that start before the first full hour after `stats_since` are
left out, and that partial hour is read from raw results. Per `internal/CLAUDE.md`, an equivalence test proves the rollup path gives the same
answers as raw results with a reset in the middle of an hour.

**Incidents.** An incident resolved before the reset disappears from the monitor's page, its status pages and client links. One still open at
the reset, or resolved after it, stays. The organization's Incidents page keeps every incident and labels the earlier ones "Before stats
reset" (the incident JSON gains `before_stats_reset`).

**In the app.**

- Menu item **Reset stats** opens a confirmation: "Start this monitor's stats fresh? Uptime, charts, reports, badges, status pages and client
  links will count from now. Nothing is deleted, and you can restore the earlier history from this monitor's page."
- After a reset, the monitor's page shows one line under the title: "Stats since Dec 13, 2026, 5:40 PM. **Restore earlier history**". Restore
  asks once ("Count this monitor's history from before Dec 13 again?") and the line goes away. History older than the plan keeps is already gone;
  the line doesn't promise it.

### Clone

**API.** `POST /api/v1/monitors/{id}/clone` returns `201` and the new monitor.

- Built from the source monitor's stored settings and run through the normal create path, so every rule applies: plan limit, kinds the plan
  allows (a TCP monitor on Free is refused), URL and SSRF checks, the regions the plan allows.
- **Name** "<name> (copy)", shortened to the name limit. **Paused** (`enabled = false`).
- **Copied:** every check setting (URL or host, method, headers, body, timeout, interval, assertions, accepted status codes, keyword case,
  workflow steps), alert settings (destinations, alert delay, quiet hours, slow alerts), regions, and tags.
- **Secrets** (auth secrets, workflow secrets and step secrets) are sealed with the monitor's ID as context (`secrets.Box.Seal`), so the clone
  opens each with the source's ID and seals it again with the new one. They are never returned or logged.
- **Not copied:** history and incidents, status page and client link membership, the badge, maintenance windows, `stats_since`. A heartbeat
  clone gets its own new ping address.
- Security log: `monitor.created` with `cloned_from` in its details. The first-monitor milestone isn't affected (it can't be someone's first).
- Who: anyone who can create monitors. At the plan's monitor limit the menu item is disabled with the same reason as "Add monitor".

**In the app.** **Clone** creates the copy and opens its edit page with a notice: "Copied as paused. Change what you need, then resume it."

### Quick maintenance

Built on the existing maintenance windows (`internal/maintenance`), so a quick window behaves exactly like a scheduled one: checks keep running,
nothing alerts, and the time doesn't count against uptime. It also appears on the Maintenance page.

**API.**

- `POST /api/v1/monitors/{id}/maintenance` with `duration_minutes` (one of 15, 30, 60, 120, 240): creates a one-off window for this monitor
  only, starting now, named "<monitor name> maintenance" (shortened to the name limit). Returns the window. The security log records it as
  `maintenance.scheduled`, as today.
- `DELETE /api/v1/monitors/{id}/maintenance`: ends, now, every active one-off window that covers **only this monitor**. Windows that also cover
  other monitors (all-monitors windows, deploy windows, multi-monitor windows) are left alone: ending them is done on the Maintenance page or
  by the deploy pipeline. It sets the windows' existing `ended_at` (as finishing a deploy does), so they still show as ended on the
  Maintenance page. New security log event `maintenance.ended`. Repeating windows are never touched. When no such window is active it answers
  409 with "This monitor's maintenance also covers other monitors: end it on the Maintenance page".
- Who and which plans: the same as creating a window today (the owner, Pro and Agency; `plans` `maintenance_enabled`).
- The monitor JSON already has `in_maintenance`; it gains `maintenance_until` (when the last active window covering it ends, or null) and
  `maintenance_endable` (an active window covers only this monitor, so `DELETE` would end it).

**In the app.**

- **Maintenance…** in the menu opens a small box: "Start maintenance now for" 15 minutes / 30 minutes / 1 hour / 2 hours / 4 hours, and Start.
- While in maintenance, the monitor shows a "Maintenance until 6:15 PM" badge on its row and its page. The menu item becomes **End
  maintenance** when `maintenance_endable`; otherwise it reads "In maintenance until 6:15 PM" and links to the Maintenance page.
- On Free, the item shows a lock and "Maintenance windows are included in Pro and Agency", linking to the plans. Pause stays available as the
  free alternative. Members on paid plans see it disabled with "Only the owner can start maintenance".

### Quick tags

**Tags…** in the menu opens a small popover: the organization's tags as checkboxes, and a field to create one. Changes save as they are made,
through the existing tag endpoints (no new API).

### The ⋯ menu

On each row of the monitors list (replacing the row's Pause and Delete buttons) and on the monitor's page (next to the Edit button):

```
Edit
Tags…
Maintenance…     (End maintenance while one is active)
Clone
Pause            (Resume when paused)
Reset stats
─────────
Delete           (in red)
```

It's a button labeled "Actions for <monitor name>" that shows or hides a list of buttons: a disclosure like the account menu
(`web/src/components/AccountMenu.tsx`), closing on Escape, a click outside and when focus leaves, so it needs no arrow-key handling. Check it
in a browser on both pages (`web/CLAUDE.md`), at desktop and phone widths.

## Tests

- **Reset, integration, real Postgres:** with results before and after a mid-hour reset, every reader in the table returns only the later data
  (one test per reader); restore brings it back; the rollup and raw paths agree; incidents follow the rule above; the milestone job skips a
  recently reset monitor; the security log has both events.
- **Clone, integration:** the copy has every setting and tag, is paused, opens its secrets correctly (a test check with basic auth and a workflow
  secret), gets a new heartbeat ping address, and is refused at the plan limit and for a TCP monitor on Free.
- **Maintenance, integration:** a quick window silences alerts and is excluded from uptime like a scheduled one; ending it leaves windows
  that cover other monitors running; it is refused on Free and for members; `maintenance_until` and `maintenance_endable` are right with
  overlapping windows; the ended window is listed as ended.
- **Web:** the menu on both pages, each action's request, the confirmations, the "Stats since" line and restore, and the clone's redirect and
  notice.

## Every feature also updates

| Place | Change |
|---|---|
| Pricing cards, plan limits | None: every plan, no new limit |
| Landing page | None (not something customers shop for). The UptimeRobot comparison page gets a row: reset stats that can be undone |
| Public docs (`web/src/pages/docs/`) | *Getting started*: a short section on the ⋯ menu (clone, reset and restore, tags); *Alerts*: starting and ending maintenance from a monitor |
| `docs/api.md` | The five endpoints, `stats_since`, `before_stats_reset`, `maintenance_until` and `maintenance_endable` |
| `web/public/llms.txt`, `README.md` | One line each |
| Internal docs | `docs/architecture.md` (the reset date and its readers); this plan's status; the import plan's gap list (accepted status codes are already built; clone and reset close two more gaps) |
| Legal pages | None: no new personal data |
| Emails and alerts | None |
| Security log page | The three new events have readable labels |

## Order of work

| Step | What | Estimate |
|---|---|---|
| 1 | Migration, `stats_since` in the monitor, reset and restore endpoints, security log events | Half a day |
| 2 | Every reader in the table honors it, with the rollup boundary and its equivalence test | 2 days |
| 3 | Clone endpoint with secret re-sealing | 1 day |
| 4 | Quick maintenance: the two endpoints, `maintenance_until` and `maintenance_endable`, `maintenance.ended` | 1 day |
| 5 | The ⋯ menu, maintenance box, tags popover, confirmations and the "Stats since" line | 1 to 2 days |
| 6 | Docs sweep (above) | Half a day |

About a week and a day.

## Calls made in the design (not discussed)

- Reset is open to anyone who can edit the monitor, on every plan.
- Incidents resolved before a reset leave the monitor's page and public pages but stay on the Incidents page, labeled.
- The uptime milestone waits for 30 days of history after a reset.
- Clone copies tags and alert settings but not status page membership.
- The row's Pause and Delete buttons move into the menu.
- Quick maintenance follows today's maintenance rules (owner only, Pro and Agency); its lengths are 15 minutes to 4 hours.
- "End maintenance" ends only windows covering just that monitor, and shortens them instead of deleting them.
