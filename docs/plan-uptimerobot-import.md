# Plan: import from UptimeRobot (in the app, and by asking Claude)

Later: a second source, Checkly, uses the same preview, questions, apply step, page and Claude tools (`docs/plan-checkly-import.md`, 2026-12-26).

Later: the preview compares UptimeRobot's list price for the person's plan with the cheapest HawkEye plan that holds the import, when HawkEye costs
less (`docs/plan-uptimerobot-savings.md`, 2026-12-26).

Status: **Step 5 done** (2026-12-14): every surface in *Every feature also updates* checked against what was built; nothing was missing, so
this step only brought the plan in line. The landing page's FAQ entry was moved to the comparison page at the owner's request (the landing page's
Claude answer mentions moving from UptimeRobot instead). Still to do before calling the import released: the hand check against a real account
(*Testing*, last line), and reading the gap counts after the first 50 applied imports or 6 weeks (*Gaps to close, and the order*).
**Step 4 done** (2026-12-14): the MCP tools `start_import` (read-only: it returns the page), `get_import_preview` (the newest open
preview, or one by ID; at most 200 items, every question) and `apply_import` (destructive, so Claude asks first; a write key on any plan and a
verified address; missing answers refused; webhook signing secrets never returned, the result says how to get a new one), and the Claude lines
in the docs, the plugins and the Connectors Directory notes.
**Step 3 done** (2026-12-14): the page `/monitors/import/uptimerobot` (key, preview, questions, apply, summary; the import's ID in
the address so a reload resumes it, and a lost apply response read back instead of reported as failed), the "Move from UptimeRobot" guide
(`/docs/move-from-uptimerobot`), the comparison page’s FAQ answer (it had said there was no importer) and its "Switch in a few minutes" section, the Privacy Policy, `llms.txt` and the
README. `UPTIMEROBOT_API_URL` (development only) reads a recorded account.
**Step 2 done** (2026-12-14): the `imports` table (migration `000071`), preview storage with credentials sealed until applied (at most about two days), applying
once (by `import_source_id`), retention, the gap counts (metrics and the staff page's *Import gaps*) and the three session-only endpoints
(`docs/api.md`, *Imports from UptimeRobot*). See *Step 2 decisions*.
**Step 1 done** (2026-12-13): `internal/imports` (the preview and reason codes) and `internal/imports/uptimerobot` (the client,
reading a whole account, and the mapping below) are built and tested. See *Step 1 decisions* for where the mapping settled something this
plan left open.
**Step 0 done** (2026-12-13): checked against a real UptimeRobot Free account with a read-only key; see *Step 0 findings*.
That account has HTTP monitors (with basic auth, bearer auth and none), a keyword, a port and a ping monitor, and email contacts.
Heartbeat, DNS and API monitors, integrations and maintenance windows need a paid UptimeRobot plan: they are mapped from the spec.
Sanitized responses are in `internal/imports/uptimerobot/testdata/`. The field names in the tables below come from
UptimeRobot's published v3 OpenAPI spec (`https://cdn.uptimerobot.com/api/openapi.yaml`, read on 2026-12-09), corrected where the real API
differs. Two small gaps are worth closing first, and the import then counts what didn't move so the larger gaps are built in order of real
demand: see *Gaps to close, and the order*.

Someone moving from UptimeRobot today has to recreate every monitor, contact, status page and maintenance window by hand. This plan lets them
connect their UptimeRobot account once and get everything recreated in HawkEye, with a question for anything that doesn't move over exactly. It
works in two places from the same backend:

- **In the app**: a page under *Monitors* where the person pastes a read-only UptimeRobot key, reviews what will move, answers the questions and
  presses Import.
- **In Claude** (or any MCP client): "Switch my monitors from UptimeRobot to HawkEye." Claude sends them to that page for the key, reads the
  preview, asks the questions in the chat, and applies the answers.

## Should we build it?

Yes. It's about two weeks of work, and it turns our UptimeRobot comparison page into an action.

- **Switching cost is what keeps people on UptimeRobot.** Our `/compare/uptimerobot` page argues the case for switching; this removes the work
  of switching. "Ask Claude to move you over" is a short, concrete line no competitor offers.
- **Most of it exists already.** Monitors are created through the normal `monitors.Create` path, so every rule (URL and SSRF checks, plan
  limits, the 5-minute rule for writes, encrypted credentials) applies unchanged. The MCP server already follows "propose, then create"
  (`suggest_monitors`, then `create_monitor`), and the OpenAPI and Postman import (`docs/plan-api-import.md`) already does "read a foreign
  format, show what will be made, the person picks".
- **It extends.** Pingdom, Better Stack and StatusCake would each need a new reader; the preview, the questions, applying, the page and the
  MCP tools are shared.

## Decisions for you

| Decision | Recommendation |
|---|---|
| Where the UptimeRobot key is entered | **Only on a HawkEye page, never in the chat.** A key typed into Claude is in the conversation's history. The MCP tool returns a link to the page instead |
| Which key | **A read-only key** (UptimeRobot offers one: all `get*` endpoints, nothing else). The page says so and refuses a key that can write (a test write that can change nothing tells them apart: see *Step 0 findings*) |
| Storing the key | **Never.** It is used for the read requests while the page waits, then dropped. It is never written to the database or the logs |
| Credentials found in monitors | UptimeRobot returns check passwords (`httpPassword`). **Move them, encrypted like any check credential**, and never show them to Claude: the preview says "uses a password (moved, encrypted)" |
| Which plans | **Every plan.** It creates ordinary monitors, so plan limits decide how many and which kinds. Over the limit, the person chooses which to bring |
| UptimeRobot afterwards | **Leave it untouched**, and tell the person to run both for a week before turning UptimeRobot off. With a read-only key we couldn't change it anyway |
| Paused UptimeRobot monitors | **Imported paused**, so they don't count as surprises. Listed so the person can leave them out |
| Monitors HawkEye can't recreate | **Listed with the closest alternative as a question**, never silently dropped. The final summary repeats what didn't move |
| Running it again | **Safe.** Each object remembers the UptimeRobot ID it came from; a second run skips what is already there and reports it |
| Tag imported monitors | **Yes, `uptimerobot` by default**, so they can be filtered, paused or deleted together. UptimeRobot tags and groups become HawkEye tags as well |

## How it works

### The flow

1. **Read.** The page sends the key to `POST /api/v1/imports/uptimerobot`. HawkEye reads monitors, alert contacts and integrations,
   maintenance windows and status pages from `https://api.uptimerobot.com/v3` (a fixed host, so no new SSRF surface), maps them (below) and
   stores an **import preview**. The key is then discarded.
2. **Review.** The preview has three lists: *moves as is*, *moves with a change* (each change named) and *can't move* (each with a reason).
   Every decision the person has to make is a **question** with fixed options and a recommended answer.
3. **Answer and apply.** `POST /api/v1/imports/{id}/apply` takes the answers and creates everything in one go, in order: tags, destinations,
   monitors, maintenance windows, status pages. Items that fail (a plan limit reached partway, a URL now refused) are reported, not retried
   silently; the rest still go in.
4. **Summary.** What was created, what was skipped and why, and what the person must do themselves (heartbeat ping addresses, custom domain
   DNS, destinations to confirm).

### The questions

A question is data, so the page renders it as a form control and Claude asks it in plain words. For example:

```json
{
  "id": "q3",
  "about": ["ur:monitor:7781", "ur:monitor:7790"],
  "text": "2 monitors check every 30 seconds. Your plan checks at most every 60 seconds.",
  "options": [
    { "value": "plan_fastest", "label": "Check them every 60 seconds", "recommended": true },
    { "value": "skip", "label": "Leave them out" }
  ]
}
```

Similar questions are grouped ("4 ping monitors", not four questions). Questions never mention a password or token value.

### In Claude

Three new MCP tools, written for any source so Pingdom can follow:

- `start_import` (write tool): takes `source: "uptimerobot"` and returns the link to the import page, with a sentence for Claude to pass on
  ("Open this page and paste a read-only API key from UptimeRobot's Integrations & API page"). It changes nothing.
- `get_import_preview` (read tool): the organization's newest open preview, or one by ID. Never includes credentials.
- `apply_import` (write tool, needs a read and write key): the preview ID and the answers. Claude must have asked the person each question; the
  tool description says so, and an answer missing for a question is refused, not defaulted.

The conversation then reads like this: the person asks to switch; Claude calls `start_import` and shares the link; the person pastes the key
and says "done"; Claude calls `get_import_preview`, summarizes it ("38 monitors move as is, 6 need a decision, 2 can't move") and asks the
questions; it calls `apply_import` and reports the summary, including the heartbeat ping addresses to change.

## What maps to what

Field names are UptimeRobot v3's. "Ask" means a question in the preview.

### Monitors

| UptimeRobot | HawkEye | Notes |
|---|---|---|
| `HTTP` | `http` monitor | Method, headers (`customHttpHeaders`), body and timeout carry over |
| `KEYWORD` | `http` monitor with a content check | **The names are opposite:** `ALERT_EXISTS` (alert when the text is there) becomes `body_not_contains`; `ALERT_NOT_EXISTS` becomes `body_contains`. `keywordCaseType: 1` (not case sensitive) sets the assertion's `ignore_case`; `0` matches exactly |
| `PING` | nothing (HawkEye doesn't send ICMP) | Ask: a website check of `https://` the host (443 isn't on the TCP list), or leave out. On Free a down host is reported as `No Response`, cause `444444` |
| `PORT` | `tcp` monitor | Pro and Agency only, and only HawkEye's 32 supported ports. Otherwise ask. Ports 80 and 443 aren't on the TCP list (they are web ports): ask (a website check of `http://` or `https://` the host, or leave out). UptimeRobot offers port monitors on Free, so a Free HawkEye plan asks the same question. `portAlertCondition: OPEN` (alert when the port *is* open) can't move |
| `HEARTBEAT` | `heartbeat` monitor | `interval` and `gracePeriod` carry over. **The ping address changes**: the summary lists each job's new address. The person updates their jobs; until then the new monitor alerts, so it is created paused with a note |
| `DNS` | one `dns` monitor per record type | A, AAAA, MX, NS and TXT; values in `dnsRecords` become the expected value. One UptimeRobot DNS monitor may become several HawkEye monitors, each counting toward the plan limit (ask when over). Other record types (CNAME, SRV, SOA and the rest) can't move |
| `API` | `http` monitor with JSON path assertions | The request moves; `config.apiAssertions` checks become `json_path` assertions when all of them map (*Step 2 decisions*), otherwise they are listed as "check by hand" (`api_assertions`) |
| `UDP`, `VISUAL_COMPARISON`, `THIRD_PARTY_SERVICE` | nothing | Listed as can't move. Visual comparison mentions browser checks on the roadmap only if it has shipped by then |

| Setting | HawkEye | Notes |
|---|---|---|
| `interval` | `check_interval_seconds` | Faster than the plan allows: ask (the plan's fastest, or leave out) |
| `timeout` | `timeout_seconds` | Capped at 30 s, with a note |
| `httpMethodType` | `method` | `null` (UptimeRobot's default) becomes GET, with one line in the summary; an explicit `HEAD` stays HEAD. See *Step 0 findings*. `QUERY` isn't supported: ask (GET, or leave out) |
| `postValueType` / `postValueData` | `body` and `Content-Type` | `RAW_JSON` becomes a JSON body; `KEY_VALUE` becomes a form-encoded body |
| `authType` `HTTP_BASIC` / `BEARER` | `auth` basic / bearer | Encrypted; never in the preview Claude reads. A bearer token comes back in `httpPassword`, with `httpUsername` empty |
| `authType` `DIGEST` | nothing | Ask: move without the password (the check will likely fail), or leave out |
| `successHttpResponseCodes` | `expected_status_codes` | The default (`2xx`, `3xx`) is HawkEye's default (below 400 is up). Other lists move as is (up to 10 codes and classes such as `2xx`); a longer list is a `status_code_list` gap: ask, offering the closest |
| `followRedirections: false` | none | HawkEye always follows redirects: moves with a note |
| `checkSSLErrors: false` | none | HawkEye always verifies certificates: moves with a note that an invalid certificate will now fail the check |
| `sslExpirationReminder`, `domainExpirationReminder` | automatic | HawkEye warns 30, 14, 7 and 1 days before for HTTPS monitors (domains up to the plan's limit). Custom `sslExpirationPeriodDays` don't carry over: noted |
| `responseTimeThresholdMode: manual` | `slow_threshold_ms` | With HawkEye's default number of slow checks. `auto` moves as no limit, with a note |
| `tags`, `groupId` | tags | A group becomes a tag named after it |
| `assignedAlertContacts` | the monitor's destinations | `threshold` (minutes before alerting) becomes `alert_delay_minutes`. `recurrence` (repeat reminders) is dropped with a note: HawkEye sends one alert per outage and one on recovery |
| `customFields`, `regionalData` | nothing | Dropped with a note. Regions default to what the plan offers |
| `status: PAUSED` | paused | See *Decisions* |

A URL HawkEye refuses (a private address, a port other than 80 and 443 on an HTTP check) is listed as can't move, with the form's own message.

### Alert contacts and integrations

UptimeRobot keeps personal contacts (email, SMS, voice, its app) apart from integrations (Slack and the rest).

| UptimeRobot | HawkEye | Notes |
|---|---|---|
| `Email` | email destination | An address already set up in HawkEye is reused, not duplicated |
| `Slack`, `MSTeams`, `Discord` | slack, teams, discord destination | The webhook URL in `value` carries over. HawkEye sends its test message when each is added, as usual |
| `Pagerduty` | pagerduty destination | Step 0: confirm `value` is the routing key HawkEye needs |
| `Webhook` | webhook destination | Moves, with a warning: HawkEye sends its own signed JSON, not UptimeRobot's payload, so whatever receives it must be updated. Custom headers carry over where allowed |
| `Telegram` | nothing automatic | HawkEye connects Telegram through its own bot with a one-time link (`internal/notifications/telegram.go`). Listed with "connect Telegram in HawkEye" |
| `Mattermost` | slack destination, if the person agrees | Mattermost accepts Slack-style webhooks. Ask |
| `ProSms`, `Voice`, mobile app | nothing | HawkEye has no SMS, calls or app yet: listed with the email address on the account as the suggested replacement |
| `Zapier`, `GoogleChat`, `Splunk`, `PushBullet`, `Pushover` | nothing | Listed as can't move (`contact_integration`): their `value` isn't a URL HawkEye can post to |

### Maintenance windows

`once`, `daily` and `weekly` (`days`) move as HawkEye maintenance windows, with their monitors. `monthly` can't: ask (leave out, or weekly on
the same weekday). Maintenance windows need Pro or Agency; on Free they are listed as can't move, with the plan that includes them.

### Status pages

Each UptimeRobot status page becomes a HawkEye status page with the same monitors (those that moved) and name, **saved unpublished** so the
person can check it first. Over the plan's page limit: ask which. `customDomain` moves on Agency, and the summary gives the DNS record to change.
`isPasswordSet`: HawkEye status pages have no password; the page is saved unpublished anyway, so this is a change on the item, not a question. The logo and the address
(`urlKey`) don't move automatically in the first version: noted. A page with `subscription` turned on has subscribers HawkEye can't take
over until status page subscriptions exist (on the landing page's Coming soon list): noted, and counted (below).

## Data

Migration `0000NN_imports` (adds only, so it is worker-safe):

- `imports`: `id`, `organization_id`, `created_by`, `source` (`uptimerobot`), `preview` (JSONB: items, changes, questions; no credentials),
  `secrets` (encrypted with the existing credential key: the check passwords to move, keyed by UptimeRobot monitor ID), `created_at`,
  `expires_at` (24 hours), `applied_at`, `result` (JSONB summary shown to the person), `gaps` (JSONB: a count per gap reason, nothing else; see
  *Counting what doesn't move*).
- `import_source` and `import_source_id` (nullable text) on `monitors`, `notification_settings` (destinations), `maintenance_windows` and `status_pages`,
  with a unique index per organization, so applying twice can't duplicate anything.
- `secrets` is cleared as soon as an import is applied. `internal/retention` clears `preview`, `secrets` and `result` 24 hours after
  `expires_at`, and keeps the row with `source`, the dates and `gaps` for 13 months, so the counts outlive the details.

## Counting what doesn't move

Every import records why things didn't move 1:1, so the gaps worth closing are chosen from real imports, not guesses.

- **Fixed reason codes**, one for each "ask" or "note" in the mapping tables: `ping`, `port_not_supported`, `port_needs_plan`,
  `port_alert_when_open`, `dns_record_type`, `monitor_type_udp`, `monitor_type_visual`, `monitor_type_third_party`, `api_assertions`,
  `digest_auth`, `method_query`, `status_code_list`, `keyword_case`, `interval_below_plan`, `timeout_capped`, `redirects_off`,
  `ssl_errors_ignored`, `ssl_reminder_days`, `alert_recurrence`, `contact_sms_voice_app`, `contact_telegram`, `contact_integration`
  (Zapier, Google Chat, Splunk, Pushbullet, Pushover), `webhook_payload`, `maintenance_monthly`, `maintenance_needs_plan`,
  `status_page_password`, `status_page_subscribers`, `status_page_logo`, `over_monitor_limit`, `over_status_page_limit`, `url_refused`,
  `over_destination_limit` (HawkEye takes 10 alert destinations; added in Step 2). A new reason is added in code with a test, never as free text.
- **Two numbers per reason:** how many items hit it, and how many imports hit it at least once. The second matters more: one account with 40
  ping monitors is one customer asking for ping.
- **What the person chose:** for a question, whether they took the suggested alternative, left the item out, or (where offered) upgraded.
  "Took the alternative" means the gap didn't cost us the switch; "left it out" means it might have.
- **Nothing identifying:** `imports.gaps` holds reason codes and counts only, never a URL, name, address or monitor ID, so it can be kept
  after the details are deleted.
- **Where to read it:** a Prometheus counter, `hawkeye_import_gaps_total{source, reason, choice}`, listed in `docs/operations.md`, and a
  staff-only table in the admin overview (`internal/admin`): reasons for the last 30 and 90 days, sorted by imports affected, with the number
  of imports started, previewed and applied alongside (an import that is previewed but never applied may have been stopped by a gap).

## Gaps to close, and the order

**Before the import:** two small, cheap gaps that would otherwise affect common UptimeRobot setups. Both are **built**, and the monitor menu
(`docs/plan-monitor-actions.md`: clone, reset stats that can be undone, quick maintenance and quick tags) closes more of what switchers use every day.

| Gap | Why | Built as |
|---|---|---|
| Case-insensitive content checks | Every UptimeRobot keyword monitor carries a case setting | `ignore_case` on `body_contains` and `body_not_contains`, off by default |
| Several accepted status codes | UptimeRobot takes a list (for example 200 and 401) | `expected_status_codes`: up to 10 exact codes and classes such as `2xx` |

With both built, `keyword_case` and most `status_code_list` cases become "moves as is" in the mapping tables.

**After the import, in order of what the counts show.** The candidates, with what we know now:

| Gap | Reason codes | Notes |
|---|---|---|
| Status page email subscriptions | `status_page_subscribers` | Already on the Coming soon list with a waitlist. The likely first, as switchers would otherwise lose their subscribers |
| Ping (ICMP) monitors | `ping` | A new monitor kind: migration, worker, regions, the form, plan rules and docs, about a week. Sending ICMP needs a permission on every worker, set by `scripts/deploy.sh` (never by hand). For website hosts an HTTP or TCP 443 check is the better check, and the import suggests it; ping is irreplaceable only for devices with no open ports. Build it if `ping` imports are frequent *and* the alternative is often refused |
| Monthly maintenance windows | `maintenance_monthly` | A few days in `internal/maintenance` |
| SMS and voice alerts | `contact_sms_voice_app` | A pricing and provider decision (cost per message, compliance), not only a build. Decide with the counts in hand |
| Status page passwords | `status_page_password` | Moderate; the client links (`docs/plan-client-links.md`) cover some of the same need |

**Not closed for the import**, whatever the counts say, unless decided separately: ignoring certificate errors (`ssl_errors_ignored`: it
works against HawkEye always reporting an invalid certificate), turning off redirects (`redirects_off`: rarely used), and ports beyond
HawkEye's 32 (`port_not_supported`: that list is a deliberate safety choice).

**When to look:** after the first 50 applied imports or 6 weeks, whichever comes first, read the admin table and pick the next gap.

## Security

- **The key:** sent once over HTTPS to our API, used for the reads, never stored or logged. Check that nothing logs request bodies on this route,
  and add a test that the key never reaches a log line. Requests go only to `api.uptimerobot.com`.
- **Passwords from monitors:** kept encrypted in `imports.secrets` for at most 24 hours, written straight into the monitor's encrypted
  credentials on apply, and never part of a preview, an API response or an MCP result, matching "Claude never sees the passwords a check uses".
- **Rate limits:** previews are limited per organization (for example 10 an hour), so the endpoint can't be used to hammer UptimeRobot with
  someone else's key. We respect UptimeRobot's `Retry-After` (their Free plan allows 10 requests a minute; a large account takes a few pages
  at up to 200 items each).
- **Permissions:** whoever can create monitors can import; status pages and maintenance windows follow their existing role rules, and items
  the person can't create are reported, not silently skipped.

## Edge cases

- An empty UptimeRobot account, or a key that's wrong or expired: a clear message on the page, no preview.
- A preview applied after it expired: refused, with "read the account again".
- The plan limit reached during apply (another member added monitors meanwhile): the rest are reported as not created, and nothing is half-made.
- Two people importing the same account into one organization: the unique index makes the second apply skip what exists.
- A monitor that is in two UptimeRobot status pages: it is shown on both HawkEye pages.
- The same UptimeRobot account imported into two organizations: allowed; the IDs are unique per organization.

## Step 0 findings

Checked on 2026-12-13 against a real Free account (9 HTTP monitors, one with basic auth and one with a bearer token, a keyword, a port and a ping monitor, an email contact, SMS and voice contacts not activated, one status page)
with a read-only key. Responses, sanitized, are in `internal/imports/uptimerobot/testdata/`.

**Confirmed:**

- **Auth:** `Authorization: Bearer <key>` on `https://api.uptimerobot.com/v3`. Lists come back as `{"data": [...]}`.
- **A read-only key can be recognized.** A write is refused with HTTP 401 and code `003-001` ("You do not have write rights for this action").
  So the import sends `PATCH /monitors/1` with an empty body: a monitor id that can't exist, so nothing can change. `003-001` means
  read-only; a 404 means the key can write, and the page refuses it and asks for the read-only key.
- **Paging:** `?limit=` takes 1 to 200 (more is 400, code `000-012`). `nextLink` is a full URL on `api.uptimerobot.com` with `cursor` and
  `limit`; follow it only after checking the host. Other lists page differently: `/tags` returns `nextCursorId`, `/monitor-groups`
  `nextLink`.
- **Rate limit:** 10 requests a minute on Free (`x-ratelimit-limit`, `-remaining`, `-reset` in seconds). An import makes about six
  requests plus one per 200 monitors, so it fits in a minute on any account; on a 429, wait for `x-ratelimit-reset`.
- **Endpoints:** `/monitors`, `/alert-contacts` (email, `ProSms`, `Voice`, each with `status` `Active` or `NotActivated`), `/integrations`
  (Slack and the rest, separately), `/psps` (status pages), `/monitor-groups`, `/tags`, `/user/me` (plan and monitor limit).
- **Maintenance windows on a Free account:** `/maintenance-windows` answers 403, code `003-008` ("User does not have an active
  subscription"). The import treats that as "no maintenance windows", not an error.
- **Monitor fields:** tags are `tags` (not `tagNames`); `customHttpHeaders` is present and empty when unused; `keywordCaseType` is an
  integer (`0` here), not a string; `successHttpResponseCodes` defaults to `["2xx", "3xx"]`; `responseTimeThresholdMode` is lowercase
  (`"off"`); `regionalData` names UptimeRobot's own regions and is dropped.
- **`checkSSLErrors` is false on every monitor**, as UptimeRobot's default. A note on each imported monitor would be noise: the summary says
  once that HawkEye always verifies certificates.
- **Status pages:** `monitorIds: [0]` with `monitorsCount: 7` appears to mean "all monitors"; the import reads it that way.
- **Alert contacts not activated** (`NotActivated`) are skipped, not listed as can't move.
- **`PORT` monitors:** `port` (80 here) and `portAlertCondition` (`"CLOSED"`: alert when the port stops accepting connections, HawkEye's
  only behavior). `url` holds a bare host name, not a URL; the HTTP fields are `null` or defaults. Fixture: `monitors_port.json`.
- **`PING` monitors:** `url` holds a bare host name; `port` is `null` and the HTTP fields are defaults. Nothing else is ping-specific, so the
  question in the mapping table needs only the host. Fixture: `monitors_ping.json`.
- **Passwords come back in plain text.** A monitor with basic auth returns its real `httpUsername` and `httpPassword`, so *Credentials found
  in monitors* stands: they move, encrypted, and never appear in the preview. Fixture: `monitors_basic_auth.json` (placeholders).
- **Bearer tokens** come back the same way, in `httpPassword`, with `authType: "BEARER"` and an empty `httpUsername`. Fixture:
  `monitors_bearer_auth.json`.
- **`KEYWORD` monitors:** `keywordType` (`ALERT_EXISTS` or `ALERT_NOT_EXISTS`), `keywordValue`, and `keywordCaseType`: `1` means
  *not* case sensitive (the box left unticked, as on this one), `0` case sensitive. They use GET even on Free, where plain HTTP monitors are limited to HEAD. Fixture: `monitors_keyword.json`.
- **`authType: HTTP_BASIC` with an empty `httpUsername` and `httpPassword` means no authentication.** It is UptimeRobot's default value,
  set even on port and ping monitors, and the account owner confirmed only one monitor uses a password. Saving a monitor in UptimeRobot's
  app rewrites it as `authType: "NONE"`, so both forms occur. The import treats empty credentials as no auth, whatever `authType` says.
- **HTTP method.** On Free, UptimeRobot's form allows only HEAD (GET asks to upgrade), yet its incident pages show the failed request as
  `GET <url>`. Monitors never saved since they were made have `httpMethodType: null`; saving one in the app wrote `HEAD`, so `null`
  means HEAD on Free. The import still makes `null` a GET: GET is HawkEye's default,
  some servers answer HEAD with 405 or a different status, and content checks need a body. An explicit `HEAD` stays HEAD. The summary
  says once which monitors changed to GET, so a person who chose HEAD on purpose can switch back.

**Open:**

- **Paid UptimeRobot plans only, so not on this account:** `HEARTBEAT`, `DNS`, the `API` type's `config`, maintenance windows, and
  integrations (Slack, PagerDuty, Telegram and the rest, so the PagerDuty `value` is unseen). Digest auth is also unseen. Step 1 maps them
  from the published spec, tests them with fixtures built from it, and logs (without values) any field it doesn't recognize, so the first
  paid account to import shows where the spec was wrong.

## Step 1 decisions

Made while building the mapping (2026-12-13), where this plan left a choice open:

- **Ports:** a port in HawkEye's list moves as a TCP monitor on plans with TCP; on plans without it, it can't move (`port_needs_plan`),
  since creating it would be refused. Ports 80 and 443 ask, offering a website check over `http://` or `https://`.
- **DNS:** one HawkEye monitor per record type (refs `ur:monitor:<id>:a`, `…:mx`). MX answers keep only the host (UptimeRobot writes the
  priority first). A type with several expected answers, or one HawkEye refuses, moves without an expected answer: change alerts still apply.
- **API monitors** move as website checks; their response checks were a change (`api_assertions`) until Step 2 (see *Step 2 decisions*).
- **Maintenance windows:** times are read as UTC (the API gives no time zone) and each window says so. A weekly or monthly window on several
  days becomes one weekly HawkEye window per day (refs `ur:maintenance:<id>:<day>`, days 1 Monday to 7 Sunday).
- **Mattermost** asks under `contact_integration`, which has no reason of its own.
- **Alert delay:** the smallest non-zero `threshold` among a monitor's contacts, for every destination, with a change saying so.

## Step 2 decisions

Made while building storage and apply (2026-12-14):

- **Routing:** HawkEye routes a destination to all monitors or to monitors with chosen tags; there are no per-monitor links. A destination
  every moving monitor used gets all monitors. Otherwise it gets a tag `alerts: <its name>` (cut to 40 characters), added to the monitors
  that used it, and routes by that tag. A destination no moving monitor used still gets its tag, on no monitor, so it alerts nobody until
  someone adds the tag.
- **Who applies what:** any member may apply; tags and monitors are made for anyone, while destinations, maintenance windows and status pages
  (owner-only elsewhere) are made only for the owner and listed as failed for a member, saying so.
- **Status pages** are made unpublished, with the monitors this import made or found (UptimeRobot's "all monitors" means those); a slug that
  is taken gets `-2` to `-20`. A custom domain is claimed and its CNAME added to the to-do list.
- **Maintenance windows** with no monitor that moved are skipped.
- **Plan limits:** the preview notes items over the plan's monitor, status page and destination limits (`over_monitor_limit`,
  `over_status_page_limit`, `over_destination_limit`); apply reports the ones refused as failed.
- **API monitors' response checks** move as JSON path assertions (`is_not_null` becomes `exists`, `is_null` `not_exists`, the other
  comparisons keep their names) when every check maps and all must pass (AND, or one check). Otherwise none move and the `api_assertions`
  change names what kept them back (OR logic, a comparison such as `is_array`, or a path HawkEye can't read).

## Order of work

| Step | What | Estimate |
|---|---|---|
| 0 | Confirm the API against a real free account (ours, made for this): auth header, where a bearer token and a digest password come back, the `API` type's config, `keywordCaseType` values (the spec conflicts), how to recognize a read-only key, the Pagerduty `value`. Save a sanitized response set as test fixtures | 1 day |
| 1 | `internal/imports/uptimerobot`: client, paging, rate-limit handling, and the mapping into items, changes and questions. Pure functions tested from the fixtures | 3 to 4 days |
| 2 | Migration, preview storage, apply (through `monitors.Create` and the existing destination, maintenance and status page services), idempotency, retention, and the gap counts (`imports.gaps`, the metric, the admin table) | 3 to 4 days |
| 3 | The page (`/monitors/import/uptimerobot`, next to the OpenAPI import): key, preview, questions, apply, summary | 2 to 3 days |
| 4 | MCP tools `start_import`, `get_import_preview`, `apply_import`, with descriptions that tell the model to ask every question | 1 to 2 days |
| 5 | Docs and the "Every feature also updates" sweep (below) | 1 day |

About two weeks, after the 2 to 3 days of gap work before it (*Gaps to close, and the order*). Steps 1 and 3 can overlap once the preview's
JSON shape is fixed.

## Every feature also updates

- **Pricing cards:** no change (it's on every plan and is not something people shop for).
- **Landing page:** no new card or FAQ entry (the owner moved it to the comparison page); the Claude answer mentions moving from UptimeRobot.
- **`/compare/uptimerobot`:** the FAQ entry "Can I move my monitors from UptimeRobot?", a "Switch in a few minutes" call to action and a line
  about asking Claude.
- **Public docs:** a "Move from UptimeRobot" article (a route in `web/src/App.tsx`, `web/src/seo.ts`, the `@app` regex in `deploy/Caddyfile`),
  and the three tools in `/docs/claude` and `/docs/codex`.
- **`web/public/llms.txt` and `README.md`:** one line each.
- **Internal docs:** `docs/api.md` (the endpoints and tools), `docs/security.md` (third-party keys and imported credentials),
  `docs/architecture.md` (the new package), `docs/operations.md` (`hawkeye_import_gaps_total`).
- **Legal:** the Privacy Policy says we read a third-party account at the customer's request with a key we don't keep, and hold imported
  credentials encrypted for up to 24 hours before they become ordinary check credentials.
- **Emails and alert wording:** no change.
- **Also changed** (found while building): `docs/directory-submission.md` (the tool count and a test prompt), the three plugin READMEs, and
  the staff page's *Import gaps* (`docs/operations.md`).

## Testing

- Mapping: table tests from the Step 0 fixtures, one per row of the tables above, including the inverted keyword rule.
- Apply: integration tests (with `TEST_DATABASE_URL`) for creating each kind of object, a second apply creating nothing, a plan limit reached
  halfway, and secrets cleared after apply.
- The key and passwords never appear in logs, previews, API responses or MCP results.
- Gap counts: each mapping row that asks or notes records its reason code; a choice is recorded once per item; `imports.gaps` holds no URL,
  name or ID (a test checks a fixture account's values never appear in it); retention keeps `gaps` and clears the rest.
- MCP: `apply_import` refuses unanswered questions; `get_import_preview` contains no credentials.
- Web: the page renders each question type and the summary; `npm test` and a run in a browser against a recorded account.
- Before release: import a real UptimeRobot account with every monitor type we can create there, and compare the results by hand.

## Not in this plan

- Pingdom, Better Stack and StatusCake (each a new reader on the same preview and apply).
- Turning UptimeRobot monitors off after the switch (it would need a key that can write).
- Moving history: UptimeRobot's response times and uptime logs don't come across, so uptime percentages start fresh. Say so on the page.
- Status page logos and keeping the same `urlKey` address.
