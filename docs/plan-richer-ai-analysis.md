# Plan: richer AI incident analysis

Status: **steps 1 to 3 built** (recent deploys and maintenance; DNS changes on the same domain; the monitor's own history; 2026-12-05) on branch
`feat/richer-ai-analysis`; step 4 (measure phase 2's latency) waits until there are enough analyses in production to measure (decided
2026-12-05: too few customers yet). About 2 build weeks in all. Where the build differs from the design below, *Changes while building* says so. It builds on AI incident analysis (`docs/plan-ai-incident-analysis.md`,
`internal/incidentanalysis`) and follows step 5 of grouping by shared cause (`docs/plan-shared-cause-grouping.md`), which already gives the model
related outages.

Today the model reads one outage's failure snapshot: the response, its headers and timings, what changed since the last good check, and each
location's result, plus (since step 5) how many other monitors failed alongside it and what they share. It still can't see three things HawkEye
already knows:

1. **A deploy finished just before the outage.** For application errors this is usually the cause, and the customer's CI already tells HawkEye
   about deploys (`docs/plan-deploy-maintenance.md`).
2. **A DNS record of the same domain changed shortly before.** A DNS monitor's change alert (`docs/plan-dns-change-alerts.md`) may already have
   seen it.
3. **This monitor's own recent history.** "The third outage this week, the last two analyzed as origin server" calls for a different next step
   than a first outage.

Then, if the measured latency allows it, the analysis moves into the **outage alert** itself (phase 2 of the original plan). Response times
compared with the monitor's usual range wait for the response-time baselines (`docs/plan-anomaly-baselines.md`).

## The rule that doesn't change

What the model is sent is still built in one place (`FactsFrom`, plus the job's extra facts), and still never includes the monitor's name or
address, addresses of any kind, credentials, or anything the customer typed as free text that could carry them. Each new fact below is sent as
counts, times and fixed phrases, in the same way as related outages. Tests check that no address, record value, deploy note or monitor name
reaches the model.

## The design

### 1. Recent deploys and maintenance

From `maintenance_windows` that cover this monitor (`all_monitors`, or listed in `maintenance_window_monitors`) and ended in the 60 minutes
before the outage started:

```json
"recent_change": { "kind": "deploy", "ended_minutes_before_outage": 4, "how_it_ended": "finished" }
```

- `kind`: `deploy` (from CI) or `maintenance` (a scheduled window).
- `how_it_ended`: `finished` (the pipeline said so), or `timed_out` (it ended by itself after its minutes). A deploy that timed out is a stronger
  hint that something went wrong.
- **The deploy's note is not sent.** It holds a commit SHA, a version or a pipeline URL. The model doesn't need it to say "check the deploy that
  finished 4 minutes earlier", and the incident page can show the note itself.
- An outage can't start *during* a window (alerts and incidents are suppressed then), so only windows that already ended count. If several ended in
  the hour, the most recent is sent.
- **The prompt gains one line:** an outage within minutes of a deploy points to the deploy, typically `application_error` or `origin_server`, and
  the next step is to check or roll back that deploy.

### 2. DNS record changes on the same domain

From `dns_changes` of the organization's DNS monitors whose host has the same registrable domain as this monitor (the `domain:` cause key's value,
from `incidents.CauseKeys`), detected in the 24 hours before the outage started, or still open:

```json
"dns_change": { "record_type": "A", "detected_minutes_before_outage": 38, "status": "open" }
```

- **Only the record type, timing and status are sent.** The before and after values are addresses or host names, so they are never sent, as with
  the snapshot's `server_addr` change.
- `status`: `open` (not yet accepted), `accepted` (someone confirmed it was intended) or `reverted`. An accepted change is a weaker hint than an
  open one.
- This only works when the customer has a DNS monitor for the domain. That's fine: when there isn't one, nothing is sent.
- **The prompt gains one line:** a changed A, AAAA or CNAME record of the same domain shortly before points to `dns`. A changed MX or TXT record
  rarely explains a website outage.

### 3. The monitor's own recent history

From the monitor's incidents and their analyses:

```json
"history": { "outages_last_7_days": 2, "outages_last_30_days": 5, "last_outage_hours_ago": 30, "last_categories": ["origin_server", "origin_server"] }
```

- Counts exclude this outage. `last_categories` are the categories of the last 3 finished analyses, newest first. They are values from the fixed
  category list, never the text of an analysis.
- **The prompt gains one line:** repeated outages of the same category suggest a recurring problem. Say so, and make the next step about why it
  keeps happening, not only about this occurrence.

### 4. Phase 2: the analysis in the outage alert

From `docs/plan-ai-incident-analysis.md`, phase 2, **only if the latency allows it**:

- **Measure first.** `hawkeye_ai_analysis_latency_seconds` (from the incident opening to the analysis being stored) has run in production since
  analysis launched. If its p95 is under about 3 s, this is worth building. If not, stop here and say so in this plan.
- **The job is woken, not polled.** The incident's transaction sends a `NOTIFY` that the analysis job listens for, instead of the job finding the
  work on its next 2–3 s poll. That's most of the latency budget saved.
- **The dispatcher waits up to 3 s, and only for single outage alerts** of organizations with analysis on. Then it sends with the analysis, or
  without it if it isn't ready. Grouped messages don't wait: they list many monitors, and each incident page has its own analysis.
- **Never late by more than the wait.** The first alert is still never held for grouping, and the 3 s is the most an alert can wait for the
  analysis. A failed or declined analysis sends at once.
- **Where it shows:** the outage email gains the same two facts the recovery alert has ("Likely cause (AI, may be wrong)" and "Suggested next
  step"), chat gains one line, and webhooks gain `incident.ai_analysis`. PagerDuty doesn't, as for recoveries.

### 5. Later: compared with the usual range

Once "slower than usual" alerts ship and baselines are `ready`, the facts gain the monitor's usual p50 and p90 for that hour, so a timeout or a
slow phase can be described as "2.4 s against a usual 180 to 420 ms". It's a small addition then, and needs nothing now.

### Changes while building

- **Step 1, `how_it_ended`:** a scheduled maintenance window always ends on its schedule, so it is sent as `as_scheduled` rather than
  `timed_out`, which would suggest something went wrong. Deploys keep `finished` and `timed_out`; a deploy finished after its minutes had already
  run out counts as `timed_out`.
- **Step 1, the clock:** a window that ended up to a minute after the outage's recorded start still counts (`ended_minutes_before_outage: 0`).
  Alerts are quiet during a window, so the outage is confirmed after it ends, but the two times come from different clocks.
- **Step 1, repeating windows:** for a daily or weekly window, the end of its most recent occurrence is what counts.
- **Step 1, the window:** 60 minutes (`RecentChangeWindow`), as suggested in *Decisions that are yours*.
- **Step 2, which change:** one change is sent. An A, AAAA or CNAME change wins over other record types, and then the most recently detected,
  so a fresh TXT change can't hide the address change that likely matters. Another record type is still sent when it's the only one.
- **Step 2, the status:** as of the outage's start, not now. A change accepted after the outage began is sent as `open`, which is what it was.
- **Step 2, the domain:** from the incident's `domain:` cause key (a workflow's failing step), or the monitor's address for an incident older than
  cause keys. DNS monitors match on their host's registrable domain (`incidents.RegistrableDomain`, shared with the cause keys). Deleted DNS
  monitors don't count.
- **Step 3, always sent:** `history` is in every analysis's facts, with zeros for a first outage, so the model can say "the first outage in 30
  days" as well as "the third this week". `last_outage_hours_ago` is left out when there was none in 30 days.
- **Step 3, the categories:** from earlier analyses in the same 30 days only, and only the category (decision 3 as suggested: never the earlier
  text). Outages a flapping monitor's alert covered count, since they were outages.

## Edge cases

- **Clock and order.** All three facts are gathered when the job runs, and only look backward from the outage's start, so a deploy or DNS change
  after the outage never counts.
- **Flapping monitors** aren't analyzed (unchanged), so their history doesn't fill the allowance.
- **Workflows** use their failing step's domain for the DNS match, as the cause keys do.
- **Facts stored with each analysis** keep the new fields, so the staff page's "not helpful" entries show them exactly as sent.

## Measuring whether it helped

The staff page's AI feedback tallies by category (`docs/plan-admin-and-ai-feedback.md`) are the measure. Note the helpful share by category before
the release. After a few weeks, `application_error` (deploys), `dns` (DNS changes) and repeat outages should improve. If one addition doesn't move
anything, it isn't worth its prompt length, so take it out.

## Testing

- **Unit:**
  - Each fact's builder: windows that cover the monitor or not, ended inside or outside the hour, finished or timed out.
  - DNS changes on the same registrable domain or another, by status.
  - History counts and the last categories.
  - A test per fact that its JSON never contains an address, a record value, a deploy note or a monitor name.
- **Integration:** through the real job with the fake analyzer (`job_integration_test.go`): a deploy, a DNS change and earlier outages all reach
  the facts, and another organization's never do.
- **Phase 2:** the dispatcher sends within the wait with the analysis when it's ready, and without it when it isn't, and grouped alerts never wait.

## Docs

`docs/security.md` (*AI incident analysis*) lists what is sent, so each fact is added there. `docs/api.md` notes that analyses may cite deploys,
DNS changes and history. The Privacy Policy: the decision of 2026-12-05 (the existing policy covers the customer's own monitoring data sent for the
same purpose, `docs/legal-placeholders.md`) applies here too. Record it the same way in `docs/legal-placeholders.md`.

## Build order and effort

| Step | Work | Estimate |
|---|---|---|
| 1 | Recent deploys and maintenance: the fact, the prompt line, tests | 2 days |
| 2 | DNS changes on the same domain: the fact, the prompt line, tests | 2 days |
| 3 | The monitor's own history: the fact, the prompt line, tests | 1–2 days |
| 4 | Measure phase 2's latency. If p95 is under about 3 s: `NOTIFY`, the dispatcher's wait, the outage alert in every channel, tests | 1 week, or stop |
| 5 | Docs (`docs/security.md`, `docs/api.md`, `docs/legal-placeholders.md`) | 1 day |

About **1 week** for the three facts, plus a week for phase 2 if the latency allows. Step 5 of the design (the usual range) comes after the
baselines.

## Decisions that are yours

1. **The deploy window:** deploys that ended within 60 minutes of the outage (my suggestion), or longer? A long window gives the model a deploy as
   evidence when it may not be related.
2. **Phase 2's wait:** 3 s (my suggestion, from the original plan), or none (keep the analysis to recovery alerts)?
3. **Repeat outages:** the last 3 categories (my suggestion), or also the last analysis's one-sentence cause? The text is the model's own earlier
   words about this customer's site. It reads better, but repeats any mistake it made.
