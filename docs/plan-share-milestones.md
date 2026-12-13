# Plan: shareable milestones

Status: **built** (2026-12-13) on branch `feat/share-milestones`, with the suggested answer to each decision below: every member sees the cards;
the uptime post says 100% when no check failed and 99.99% (or the measured figure) only with at least 10,000 checks; the incident post gives the
outage length; links carry campaign tags; the first-monitor card moved to the server. Two changes from the plan as written:

- **Uptime is Pro and Agency only.** Free keeps 7 days of history, so a 30-day figure can't be checked against the reports. The job also requires
  history from the start of the 30 days, so an organization that upgraded recently can't earn it on a short run.
- **The first monitor is a milestone too** (`first_monitor`), recorded in the transaction that creates a monitor, so every way of adding one (the
  app, the API, Claude) gets the card.

It builds on the first-monitor share prompt (`web/src/components/SharePrompt.tsx`, `web/src/share.ts`), uptime from rollups
(`internal/reports.ComputeUptime`) and incidents (`internal/incidents`). Code: `internal/milestones`, migration `000069`.

## Why

The first-monitor prompt asks people to share HawkEye at a moment when they're pleased. A few more moments like that come later, when HawkEye has
proved itself: a month of monitoring, a hundred days, a run of very high uptime, and the first outage it caught. A post from a customer at one of
these moments is worth more than any ad, because it carries a real result.

## Goals

- **Four milestones:** 30 days of monitoring, 100 days of monitoring, 99.99% uptime over 30 days, and the first incident detected and resolved.
- **Every claim is true.** A post says only what HawkEye measured for that organization, in the same terms as its reports. Nothing is rounded up.
- **One card at a time,** like the first-monitor card: Share on X, Share on Telegram, Not now. It's never shown during an open incident.
- **Easy to turn off.** A setting on the account page, on by default ("Defaults customers control" in `CLAUDE.md`).
- **Shown once per person,** on any device: whether someone has seen a milestone is stored on the server, not in the browser.
- **Measurable:** posts carry campaign tags so signups from them show up in analytics.

## Non-goals (v1)

- Posting for the customer. The buttons only open the network's own compose screen.
- Networks other than X and Telegram (LinkedIn and Bluesky are easy to add later: they have the same kind of share address).
- Naming the customer's site or monitor in a post. The text stays generic, and the person can add the name in the compose screen.
- Milestones in emails (weekly summary, monthly report). The card comes first; an email line can follow once the card proves it works.
- Rewards or referral credit for sharing.

## Milestone rules

All are per organization, since monitors belong to organizations. Each is reached at most once per organization.

| Kind | Reached when | Measured from |
|---|---|---|
| `days_30` | The organization's oldest live monitor is at least 30 days old, and it had a completed check in the last 24 hours | `monitors.created_at`, check results |
| `days_100` | The same, at 100 days. When both are reached at once, only `days_100` is shown | as above |
| `uptime_9999` | Organization-wide uptime over the last 30 days is at least 99.99%, with enough checks for 99.99% to mean something (see decision 2) | `reports.ComputeUptime`, which leaves out maintenance windows and truncates rather than rounds |
| `first_incident_resolved` | The organization's first incident is resolved, and was not closed because of a plan change (`stopped_reason = 'plan'`) | `incidents` |

**About 99.99%:** uptime is successful checks out of completed checks. At 5-minute checks, 30 days is 8,640 checks, so one failed check is
already 99.988%. On the Free plan, "99.99%" really means "no failed checks in 30 days". Decision 2 is about what the post should say.

**The incident post** may give the length of the outage ("back up in 14 minutes"), from `started_at` to `resolved_at` as the incident page shows
it. It is posted only if the person clicks share; the card says nothing about it until the incident is resolved.

## Design

### Data (one migration, additive)

- `milestones`: `id`, `organization_id`, `kind`, `reached_at`, `detail jsonb` (the uptime figure and check count, or the incident id and its
  length), with `UNIQUE (organization_id, kind)`.
- `milestone_views`: `milestone_id`, `user_id`, `shown_at`, `action` (`shared_x`, `shared_telegram`, `dismissed`, or null if only shown), with
  primary key `(milestone_id, user_id)`.
- `users.share_prompts_off_at timestamptz`: the account setting (null while the cards are on), like `weekly_summary_opt_out_at`.

Regional workers never read these tables, so the migration is worker-safe without any special handling.

### Finding milestones

- **Days and uptime:** a daily scheduler job (next to the weekly summary and monthly report jobs) checks every organization with live monitors
  and inserts any newly reached milestone (`ON CONFLICT DO NOTHING`). One query per milestone kind over all organizations, not one per
  organization.
- **First incident:** recorded where incidents are resolved (`internal/incidents`), in the same transaction, only if the organization has no
  earlier resolved incident.
- **On the first deploy,** organizations that have *already* reached a milestone get it recorded as seen for every member (quietly backfilled),
  so existing customers aren't shown four cards about the past. Only milestones reached after the release prompt anyone.

### API

- `GET /api/v1/milestones/next`: the one milestone this person should see now, or nothing. It returns nothing when the person turned the cards off, there's
  an open incident in the organization, the person saw a share card in the last 7 days, or the milestone is more than 14 days old. When several
  are waiting, the newest wins.
- `POST /api/v1/milestones/{id}/view` with `{ "action": ... }`: records that it was shown and what the person did.
- The setting has its own pair, `GET` and `PUT /api/v1/account/share-prompts`.
- Not offered over the public API or MCP: it's an in-app prompt.

### Web

- `SharePrompt` takes the milestone (heading, sentence, X text, Telegram text) instead of fixed first-monitor copy. The first-monitor card keeps
  working the same way.
- The dashboard and the monitors page ask `/milestones/next` once on load and show the card at the top.
- The first-monitor card moves to the server too (a `first_monitor` kind recorded when the first monitor is created), and the
  `hawkeye_share_prompt_seen` local-storage key is retired. This keeps "once per person" true across devices, and the privacy policy loses a row.
- Account page: a toggle, "Suggest sharing milestones", under the existing preferences.

### Links and attribution

- Share links point at `https://hawkeye.observer/?utm_source=x|telegram&utm_medium=social&utm_campaign=milestone_<kind>`. The analytics code
  already keeps `utm_*` tags (`web/src/analytics.ts`), and attribution records them at signup (`web/src/attribution.ts`).
- Events: `share_prompt_shown` and `share_milestone` with `kind` and `network`, through the existing opt-out analytics.

### Post copy (drafts)

X posts stay under 280 characters, counting the link as 23. Telegram versions are longer; Telegram adds the link itself.

**30 days**

- X: "30 days of uptime monitoring with @HawkEyeOnX. ✅ Every check runs around the clock, so I hear about problems before my users do. What do you use
  to keep an eye on your projects? 🔗 link"
- Telegram: "📅 One month of monitoring with HawkEye! It has checked my website around the clock for 30 days, and I know I'll hear about downtime
  before my users do. If you run websites, APIs or online services, it's worth a look."

**100 days**

- X: "💯 100 days of monitoring with @HawkEyeOnX. Still checking around the clock, still the first to know when something breaks. 🔗 link"
- Telegram: "💯 100 days with HawkEye! It has watched my website around the clock for over three months. One less thing to worry about. If you're
  building websites, APIs or online services, it's worth checking out."

**99.99% uptime** (the figure is the measured one, truncated)

- X: "📈 99.99% uptime over the last 30 days, measured from the outside by @HawkEyeOnX. Proof beats promises. How do you track your uptime? 🔗 link"
- Telegram: "📈 99.99% uptime over the last 30 days! Measured by HawkEye from outside my own servers, so it's what my users actually saw. If you
  want real numbers for your own sites, it's worth a look."

**First incident resolved** (the length is filled in)

- X: "My site went down. @HawkEyeOnX caught it and alerted me, and it was back up in 14 minutes. Glad I found out before my users did. 👀 🔗
  link"
- Telegram: "⚡ My site had its first outage since I started monitoring. HawkEye caught it, alerted me straight away, and it was back up in 14
  minutes. That's why I monitor. If you run anything online, don't wait for customers to tell you it's down."

## Steps

1. **Data and detection:** the migration, the daily job, the incident hook and the quiet backfill, with integration tests for each rule (including
   the plan-change exclusion and an open incident holding a card back).
2. **API:** `next` and `view`, the account flag, the 7-day and 14-day limits, and tests.
3. **Web:** `SharePrompt` driven by a milestone, the dashboard and monitors page wiring, the account toggle, first-monitor moved to the server, and
   tests.
4. **Sweep:** see below. Then a check in a browser for each kind (seed a milestone row by hand in the scratch database).

About a week of build time.

## Every feature also updates

| Place | Change |
|---|---|
| Pricing cards, landing page, FAQ | None: not something customers shop for |
| Public docs, `llms.txt`, `README.md` | None |
| `docs/architecture.md` | The daily milestone job and the two tables |
| `docs/operations.md` | The job's metric and its alert if it stops running |
| Privacy Policy (`LegalPages.tsx`) | Remove the `hawkeye_share_prompt_seen` row once step 3 retires it. No new personal data: milestones come from data HawkEye already keeps |
| Emails and alert wording | None in v1 |

## Decisions for the owner

1. **Who sees a milestone:** every member of the organization (suggested), or only the owner and admins.
2. **What the uptime post says when there are few checks:** "100% uptime for 30 days" when there were no failed checks, and "99.99%" only with
   at least 10,000 checks (suggested), or "99.99%" in both cases.
3. **Whether the incident post includes the outage length:** yes, since it's the point of the post (suggested), or keep it generic.
4. **Campaign tags on the links:** yes (suggested). They make the link longer in a Telegram preview; X shortens links anyway.
5. **Whether to retrofit the first-monitor card** onto the server now (suggested) or leave it in local storage.
