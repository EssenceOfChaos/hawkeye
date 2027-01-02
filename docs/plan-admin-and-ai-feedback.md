# Staff page and AI analysis feedback

Status: **shipped** (2026-12-02, PR #123); the staff page got its facelift in PR #125.

## Why

The AI incident analysis (`docs/plan-ai-incident-analysis.md`) shipped on 2026-11-27, and there is no way to tell whether it helps. The owner wants
to start with the simplest signal, customers saying whether an analysis was helpful, and decide on adjustments (prompt changes, a grading set,
evidence checks) once there is data. The owner also wants a staff-only place to read that data, which can grow into the home for other numbers:
how much HawkEye is monitoring, and who is waiting for which coming-soon feature.

The owner never runs commands on production, and nobody can reach production's database or Prometheus from outside. So everything the owner reads
about the service has to be in the app.

## Goals

- Every analysis on the incident page asks "Was this helpful?", and members can answer in one click.
- A "not helpful" answer can say why, so the data says what to adjust, not only that something missed.
- A staff page at `/admin` shows:
  - the feedback, with the latest misses and the facts each was given;
  - a few numbers about the service;
  - the feature waitlist.
- Only listed staff with two-factor sign-in can open the staff page. Everyone else can't tell it exists.

## Non-goals (for now)

- Voting from alert emails and chat messages. It would need a signed link in every message; revisit if votes in the app are scarce.
- Any change to the analysis itself: prompts, a grading set, evidence checks. That comes after the data.
- Acting on customers from the staff page. Its only action is announcing a feature launch to that feature's waitlist (below).
- Feedback over the API or MCP.
- A general admin console: no editing customers, impersonation, or billing changes.

## Anti-goals

- A staff page anyone can find or open by guessing. Not linking it is hygiene. The protection is the server's check on every request.
- Feedback that nags. The question sits quietly under the analysis, is asked once per person, and never pops up.
- Customer data on the staff page that it doesn't need. It shows what judging the analysis requires: the facts exactly as the model was given
  them. It never shows monitor names, addresses or organization names.

## Constraints

- The analysis row is one per incident, and asking again overwrites it (`incident_analyses`, keyed by `incident_id`). A vote must keep its own
  copy of what it judged.
- The facts sent to the model already leave out monitor addresses, monitor names, credentials and the body (`incidentanalysis.FactsFrom`). The
  staff page shows those facts exactly as sent (the owner's decision), and nothing beyond them. They can still contain text customers or
  monitored sites wrote: a multi-step check's step names, the failure summary, and the allowed response headers.
- The server is small (2 vCPU, 4 GB, shared by everything). The staff page's queries run only when staff open it, and must stay cheap on a large `check_results`.
- American spelling. HawkEye's feature checklist applies (docs, legal pages, `docs/api.md` is not affected because the endpoints are internal).

## Approaches

1. **Inside the existing app and API (chosen).** A new `/api/v1/admin/...` group behind a staff check, an `/admin` page whose code loads
   separately, and a feedback table.
2. **A separate admin service on a private port, or behind Caddy's password prompt.** Rejected: the owner can't reach private ports, and
   it would be a second set of logins without two-factor.
3. **An off-the-shelf database browser** (Metabase, pgAdmin). Rejected: too heavy for the server, it has its own logins, and it would expose
   every table rather than summaries.

## Design

### Who is staff

- **Setting:** `ADMINS`, a comma-separated list of email addresses, set in the secret manager.
- **Who passes:** a request passes the staff check only if all of these hold:
  - it has a signed-in session (not an API key or OAuth token);
  - the account's email is verified and is in `ADMINS` (compared case-insensitively);
  - the account has two-factor sign-in turned on.
- **What everyone else gets:** the same 404 as any unknown API path, including a staff member who hasn't turned two-factor on. The page then tells a signed-in person nothing.
- **An empty or unset `ADMINS`** means nobody is staff.
- **The security log:** every opening of the staff page is recorded in the staff member's own account log, as `admin.viewed`.

### The vote

- **Where:** under a finished analysis on the incident page: "Was this helpful? Yes / No".
- **Who:** any member of the organization, once per person per analysis run. Changing your mind replaces your vote.
- **"No" reason:** answering No shows an optional reason, without a pop-up. The choices are "Wrong cause", "Too vague", "Didn't tell me anything new" and
  "Other", plus an optional note of up to 280 characters.
- **After voting:** the question is replaced by a short thank-you, with a way to change the answer.
- **A new analysis run on the same incident** (someone asked again) starts with no votes.
- **Keeping the facts** (builder's call, accepted): the facts are rebuilt from the snapshot and the monitor's current settings each time an
  analysis runs, so a later edit to the monitor could change them. Each run therefore saves the exact facts it sent with the analysis, and a
  "not helpful" vote copies them from there.
- **What is stored:** a new table, one row per person per run, holding:
  - the incident, organization and voter, and the run's `requested_at`;
  - helpful or not, the reason and the note, and when;
  - a copy of what was judged: category, confidence, likely cause, evidence, next step and model;
  - for a "not helpful" vote, the facts the analysis was given, exactly as sent.
- **Deletion:** a vote goes with its organization, and with the voter's account if the account is deleted. It outlives its incident, so the counts
  keep their history; retention removes votes after 365 days, as it does for the security log.

### The staff page (`/admin`)

It is a single page with three sections, and it is not in the navigation, the sitemap, `llms.txt` or `robots.txt`. It is in the Caddy app routes,
because that's what makes a path load the app.

1. **AI analysis feedback.**
   - **Totals** for the last 30 days and all time: helpful, not helpful, and the helpful share.
   - **A breakdown** of the same by category and by confidence.
   - **The latest 25 "not helpful" votes:** when, category, confidence, likely cause, evidence, next step, the reason and note, and the facts it
     was given (shown as they were sent). No organization or monitor name; the organization appears only as a short anonymous ID, so repeat misses from one customer are visible.
2. **At a glance.**
   - Organizations: total, and paying by plan.
   - Monitors by kind (website and API, multi-step, heartbeat, DNS, TCP), counting active ones and paused ones separately.
   - Incidents opened in the last 7 days.
   - AI analyses run in the last 30 days.
3. **Feature waitlist.** For each feature: confirmed sign-ups, pending ones, and how many are existing customers. This is the same as the query in
   `docs/operations.md#feature-waitlists`. It shows counts only, never the email addresses.

Sections added since are described in `docs/operations.md`, *Staff page*. **Account limits** is the only one that changes a customer's account.

### Announcing a launch

This replaces the manual procedure in `docs/operations.md#feature-waitlists`: email each confirmed address once, then delete that feature's rows.

- **Where:** each feature in the waitlist section has an **Announce launch** button. It is for after the feature is live in production.
- **Confirming:** pressing it shows how many confirmed people will get the email and a preview of the email. Sending needs a second, explicit
  confirmation that names the feature and the count, for example "Send to 37 people".
- **The email** is fixed text, with no free-form message from staff. It says the feature is now available, with one link to where to find it,
  and that this was the one email they signed up for. Each feature therefore needs a name, which `waitlist.Features` already has, and a link,
  a new per-feature path such as its docs page.
- **Who gets it:** only confirmed sign-ups. Pending ones are deleted without an email, because the address was never confirmed.
- **Sending** is a background job, so the request returns at once and a crash part-way through loses nothing:
  - pressing the button records that the feature was announced, when and by whom;
  - the job sends each confirmed address its email and deletes that row only after the send succeeds;
  - a failed send is retried with a pause, then given up after a few attempts, and the row is deleted then too, so the address isn't kept.
- **Progress:** the section shows "sending, 12 of 37" and then "announced on <date>, 37 sent, 0 failed".
- **After announcing,** the feature no longer accepts sign-ups. Joining answers that it has launched, so nobody signs up for a feature that's
  already live. The later code change that removes the feature's key (as with `api_workflows`) still happens, but no longer needs to delete
  rows by hand.
- **Security log:** the announcement is recorded in the staff member's account log as `admin.waitlist_announced`, with the feature and the
  count.
- **It can't be repeated.** Once a feature is announced, its button is gone. The server refuses a second announcement of the same feature, so a
  double click or two staff at once still send one email per address.
- **Requests** use the app's existing session protections for state-changing requests, the same as every other button that makes a change.

### Legal and docs

- The Privacy Policy says that feedback on AI analyses is kept for up to a year and read by HawkEye staff to improve the feature. Staff see it
  with the analysis and the facts behind it, which can include step names the customer chose and text from the monitored site.
- `web/src/pages/LegalPages.tsx` needs its "last updated" date changed, and counsel should review the change.
- `docs/operations.md` covers how to grant staff access (add the address to `ADMINS`, turn on two-factor) and what the page shows.
- `docs/security.md` covers the staff check.
- `docs/plan-ai-incident-analysis.md` notes the feedback under its open questions.

## Left to the builder

- Table and column names, and the exact indexes. The staff page's queries must stay cheap on a large `check_results`, so it uses counts on
  `monitors`, `incidents` and `organizations` only.
- How the separately loaded page is split (lazy route) and how its 404 looks. It should match the app's own not-found page.
- How the vote control looks within the existing analysis panel (`web/src/components/AIAnalysis.tsx`).
- Tests:
  - the staff check: each of its four conditions failing gives a 404;
  - one vote per person per run, and a new run starting fresh;
  - the copy surviving a re-run;
  - the facts kept only for "not helpful", and identical to what was sent;
  - deletion with the organization and with the account;
  - the staff page never carrying monitor names, monitor addresses or organization names;
  - announcing: one email per confirmed address, rows deleted only after a successful send, pending rows dropped, no second announcement, sign-ups refused afterwards, and a crash part-way through resuming without sending twice.
