# Plan: import from Checkly

Status: **built** (2026-12-26), not released: still to do is the check by hand on the owner's account and on a paid one (*Tests*, last line). Build plans: `docs/superpowers/plans/2026-12-26-pro-seats.md`, then `2026-12-26-checkly-import.md`. Builds on the UptimeRobot import
(`docs/plan-uptimerobot-import.md`) and its price comparison (`docs/plan-uptimerobot-savings.md`), which must be merged first.

A Checkly customer pastes an API key on a HawkEye page. HawkEye reads the account, shows what will move, asks about what doesn't move exactly, and
creates it all when they press Import. When HawkEye covers the whole account for less, the preview says so:

> **It looks like you could save $92 a month by switching!**
> The listed price for Checkly Starter with your checks is about $111 a month. Your 10 monitors fit HawkEye Pro at $19 a month for an estimated
> savings of $92 a month.
> *Checkly's monthly list prices on [date], with extra check runs at its prepaid rate. If you pay yearly or have a discount, you may pay less.*

## Why

- **Price is our strongest argument against Checkly, and it can be large.** Checkly counts API check runs; HawkEye doesn't.
- **We can price the real account.** Checkly's API returns the plan and add-ons (UptimeRobot's gives only a plan name and limit).
- **Most of the import exists.** The preview, questions, apply step, page parts and Claude tools were written for more than one source.

It is for Checkly customers who mostly run API and uptime checks. Those who depend on browser checks can't fully switch yet, and the import says so.

**Goals:** a Checkly API and uptime setup moves in a few minutes; the savings figure is never overstated; we learn how many Checkly accounts
depend on browser checks.

**Not goals:** browser checks, running or converting Playwright scripts, importing history, or changing anything in Checkly.

**It has failed if** a check silently tests less than it did, a credential shows up in a preview, or someone switches for a price they don't get.

## Approaches

| Approach | Trade-off |
|---|---|
| **A second reader on the shared import (chosen)** | Reuses the preview, questions, apply, page and Claude tools. Needs the places that say "UptimeRobot" made general first |
| Reading a Checkly CLI project from a repository | Fits monitoring-as-code users and needs no key, but means running or parsing their TypeScript, and misses checks made in Checkly's app |
| Build browser checks first, then import | Ours are planned as steps, Checkly's are Playwright scripts, so they still wouldn't import. A much larger project with unproven demand |

## Decisions for you

| Decision | Recommendation |
|---|---|
| Accounts with browser checks | **Import the rest, with no savings claim** (discussed 2026-12-26). They would still need Checkly |
| Which key | **Ask for a Read Only service key, but accept any key.** Checkly offers service keys only on paid plans; a Hobby user has only a personal key, which can do whatever its owner can. We only send read requests, never store the key, and tell the person to delete it afterward. (UptimeRobot keys that can write are refused, because everyone there can make a read-only one.) |
| Which price for extra runs | **The prepaid rate ($2.00 per 10,000, billed monthly), not overage ($2.60).** It is the cheapest way to buy them, so the savings can't be overstated that way |
| How runs are counted | **From the checks' own schedules, for a 30-day month.** Checkly's usage figure covers only the billing period so far, so it reads low early in the month. Retries aren't counted, which again keeps the figure low |
| Accounts using SMS or phone alerts | **No savings claim**, as for UptimeRobot: HawkEye has neither |
| Pro seats | Pro has 1 seat and Checkly Starter has 3. **Raise Pro to 3 before this ships** (*Pro seats* below) |

## Step 0: check with a real key

Checkly's docs were read on 2026-12-26, partly through summaries. A read-only script, run with the owner's key from an environment variable (never
in the chat, a file in the repository, or a log), confirms these before mapping code is written. Its recorded responses, with names, addresses and
secrets replaced, become the test data.

1. `GET /v1/accounts/me` returns `plan` and `addons`, and which permissions a Read Only service key needs for each endpoint used.
2. Whether `x-checkly-account` is needed, and what to do when a key can see several accounts.
3. The request and assertion fields of each check type, and the units of `frequency` and the response-time limits.
4. Whether `applyGroupSettings=true` returns each check with its group's settings already merged.
5. How variables are written in requests, and that secret values come back as `null`. Whether `basicAuth.password` is returned.
6. The paths and shapes for alert channels, maintenance windows and status pages.

If the account doesn't contain a check type, make one of each in it by hand first. A changed answer updates this document.

### Step 0 findings (2026-12-26)

Read from a Hobby account, with switched-off test items made for it and then deleted. The responses are in `internal/imports/checkly/testdata`.

1. **Plan and add-ons:** `GET /v1/accounts/me` returns `plan` (`hobby`; Checkly's format also names `team`) and `addons` (`{}` on Hobby; otherwise
   `communicate` and `resolve`, each with a `tier` of `hobby`, `starter` or `team`). **Not seen yet:** a paid account's values, and what a Read Only
   service key is refused, because Hobby has no service keys.
2. **Accounts:** `GET /v1/accounts` lists the key's accounts and works without `x-checkly-account`. Other requests need that header: without it,
   `/v1/accounts/me` answers 404. So the import lists accounts first, uses the only one, and asks when there are several.
3. **Fields:** `frequency` is minutes (0 means seconds, in `frequencyOffset`); response-time limits are milliseconds. Heartbeats have no `frequency`:
   they have `period` and `periodUnit`, or `expression` and `timezone`, with `grace` and `graceUnit`.
4. **Groups:** `applyGroupSettings=true` merges a group's locations, parallel setting, tags, base address, headers, query parameters, basic auth
   and variables into each check, and adds its assertions to the check's own. **It does not merge the group's setup and teardown scripts**, so these are
   looked up on the group, or a check that depends on one would look movable. Whether a switched-off group shows on its checks wasn't tested, so
   that is read from the group too. A group's alert channels name the group, not its checks.
5. **Variables** are written `{{NAME}}`. A secret's value is `null`, on the account and on a group. **Locked variables and basic auth passwords come
   back in plain text**, so both are treated as credentials. A check's merged `environmentVariables` already hold its group's.
6. **Alert channels** match the design. **Maintenance windows** have a start, an end, a repeat unit and a time zone, and apply to checks by tag
   or to all of them. **Status pages list services, which have no link to checks**, so there is nothing to put on a HawkEye page: they are listed as
   can't move in the first version.
7. **Assertions are all required.** HawkEye's accepted status codes are alternatives, so two status assertions must not become a list that
   accepts either.
8. **Paging and limits:** 100 a page, `Content-Range: 0-1/2` gives the total, and a page past the end is `[]`. No rate-limit headers were seen, so a
   429 without `Retry-After` waits 10 seconds.
9. **Checks that don't run in parallel** use one location at a time in turn, so they count one run per interval.

## What maps to what

"Ask" is a question in the preview. "Can't move" is always listed with its reason.

### Checks

| Checkly | HawkEye | Notes |
|---|---|---|
| `API` | `http` monitor | Method, URL with query parameters, headers, body and basic auth. GraphQL bodies move as GraphQL |
| `URL` | `http` monitor | GET with its status code rules |
| `HEARTBEAT` | `heartbeat` monitor | Period or cron expression, and grace. **The ping address changes**: created paused, and the summary lists each new address |
| `TCP` | `tcp` monitor | Needs Pro, and one of HawkEye's 32 ports. Otherwise the same questions as UptimeRobot |
| `DNS` | `dns` monitor | A, AAAA, MX, NS and TXT; other record types (CNAME, SOA, HTTPS) can't move |
| `SSL` | `http` monitor | Ask: a website check of the host, which includes HawkEye's certificate warnings at 30, 14, 7 and 1 days. Port 443 only |
| `ICMP` | none | Ask: a website check of the host, or leave out (as for UptimeRobot's ping) |
| `MULTI_STEP`, `BROWSER`, `PLAYWRIGHT`, `AGENTIC` | none | Can't move: they are scripts. Multi-step checks point to HawkEye's own multi-step API checks, to rebuild by hand |
| `TRACEROUTE`, `GRPC`, and any type we don't know | none | Can't move |

### Settings

| Checkly | HawkEye | Notes |
|---|---|---|
| Interval | `check_interval_seconds` | Faster than the plan allows: ask, as today. POST, PUT, PATCH and DELETE (except GraphQL reads) faster than every 5 minutes: **ask whether they are safe to repeat that often**. Yes keeps their speed, up to every minute (`repeat_safe`); no moves them at 5 minutes, and is picked in advance, since only the person can say yes; or leave them out. On Free, whose fastest is 5 minutes, only the plan question is asked (changed 2026-12-26; they used to be slowed to 5 minutes on every plan) |
| Status code assertions | `expected_status_codes` | Equals and simple ranges that match a class such as `2xx`; others are listed as not moved. Several status assertions must all hold, so they move only as the codes that meet every one |
| JSON body assertions | `json_path` | Only paths and comparisons HawkEye has |
| Text body assertions | `body_contains`, `body_not_contains` | No regular expressions |
| Header and response time assertions | none | Listed on the monitor as not moved |
| Degraded response time | `slow_threshold_ms` | When below the timeout; otherwise dropped with a note |
| Maximum response time | `timeout_seconds` | Rounded up to a second and capped at HawkEye's limit (30 seconds and half the interval), with a note |
| `shouldFail` | `expected_status_codes` | On API and URL checks it lets 4xx and 5xx answers pass while assertions still apply (Checkly's docs, corrected 2026-12-26), so it moves as the accepted statuses. Without it a status of 400 or above fails, whatever the assertions say. On other checks: can't move |
| Setup and teardown scripts, on the check or its group (read from the group: they aren't merged) | none | Can't move: without them the request is usually not signed in |
| `followRedirects: false`, `skipSSL: true`, IPv6 only | none | Moves with a note, as for UptimeRobot |
| Locations | HawkEye's regions | The nearest of New York, Amsterdam and Los Angeles, up to the plan's number. A note names locations with nothing nearby, such as Singapore and Sydney |
| Private locations | none | Can't move: the address is usually reachable only from inside. The note links to HawkEye's private locations |
| Retries | HawkEye's re-check | Dropped with one note for the import |
| Tags, group name | tags | Plus a `checkly` tag on every imported monitor |
| Deactivated | paused | Muted checks move active with a note, since HawkEye has no mute |

**Every assertion that doesn't move is listed on its monitor**, and a monitor whose assertions were all dropped becomes a question, because it would
otherwise only check that the address answers.

### Variables and secrets

- An ordinary variable is replaced by its value. Group variables win over account ones.
- A secret's value isn't in Checkly's API. The monitor is **created paused** with the reference left out, and the summary says which value to enter
  and where. The person turns it on.
- `Authorization` headers and basic auth become HawkEye credentials: encrypted, and never in the preview.
- **Other headers that hold a credential** (an API key header, or any header using a variable marked locked) are never shown in the preview. HawkEye
  doesn't encrypt ordinary headers, so these move only as the monitor's custom-header credential when it has one slot free; otherwise the monitor is
  created paused with the header left out.
- A built-in variable or a helper function inside a request can't be replaced: that check can't move.

### Everything else

- **Alert channels:** email, Slack and webhook move under the existing rules (webhooks with the note that HawkEye's payload differs). SMS and phone
  can't. Other types move only if step 0 shows the value HawkEye needs. Channels keep their link to each check.
- **Maintenance windows:** the UptimeRobot rules, on the checks whose tags the window names.
- **Status pages:** listed as can't move in the first version, because Checkly's list services with no link to checks. They still count toward the HawkEye
  plan that fits, so the savings figure stays honest.

## Browser checks: what the person sees, and what we learn

> **3 browser checks can't move yet.** HawkEye doesn't have browser checks today. Keep these in Checkly for now. **[Tell me when they launch]**

- The button signs them up to the existing `browser_checks` waitlist. A signed-in person with a verified address is added at once.
- `imports.gaps` counts them under new reasons, `monitor_type_browser` and `monitor_type_multistep`. `Gap` gains an optional `runs`: the runs a month
  their schedules add up to. That is what sizes an allowance (`docs/plan-browser-checks.md`).
- Counts only. Scripts are dropped while reading: never stored, logged or put in the preview.
- The staff overview already lists gap reasons; it gains the runs figure and a filter by source.

If many Checkly imports have browser checks, browser checks are the next project, and "steps, not code" is worth deciding again.

## The savings figure

Shown only when **all** of these hold:

1. The plan is Starter or Team, and its price and every add-on's price are in our table.
2. Every active check can move (one that asks counts as moving, as today). No SMS or phone channel is in use.
3. The prices were checked in the last 90 days.
4. The cheapest HawkEye plan that fits costs less. Fitting uses the UptimeRobot rules (monitors, interval, ports, maintenance windows, status pages).

**Checkly's price** is the sum of:

- the plan's monthly price, and the status page and AI add-ons the account has;
- extra uptime monitors past the plan's number, at $10 per 25;
- extra API runs past the plan's number, at $2.00 per 10,000, part blocks rounded up. A check that runs from its locations in parallel counts one
  run per location; otherwise one run per interval.

Only locations HawkEye would check from are counted for a parallel check, and an active POST, PUT, PATCH or DELETE check that runs faster than
every minute means no savings, because HawkEye would slow it on any plan: neither is the same checks for less (added while building, 2026-12-26).
One that runs every minute to every 5 counts at its own speed, and the footnote says the figure assumes that, because the answer picked in advance is 5 minutes.

Paused checks don't count toward Checkly's price, but do count toward HawkEye's monitor limit. Both choices keep the savings low. Checkly's total and
the savings are each rounded down to whole dollars.

| Example, one location | Checkly | HawkEye | Savings |
|---|---|---|---|
| 30 uptime monitors, Starter | $29 | Pro $19 | $10 |
| The same with status pages and AI | $60 | Pro $19 | $41 |
| 10 API checks every minute, Starter | $111 (432,000 runs; 41 blocks) | Pro $19 | $92 |

**Checkly's monthly prices**, read in a browser on 2026-12-26 with the pricing page's switch on Monthly: Starter $29 and Team $80; status pages $12 and
$34; AI $19 and $49. The page loads on Annually, whose rates are lower for extra runs ($1.80) and monitors ($8 per 25) too: don't mix them.

**Team size.** We don't know how many people use the account, so the footnote adds "HawkEye Pro includes 3 people" (whatever the fitted plan has).

## Pro seats

Recommended: **raise Pro from 1 seat to 3**, in its own pull request before this one.

- Checkly Starter includes 3 people. With 1 seat on Pro, a team of three needs Agency at $59, which costs more than Starter's $29.
- A seat costs us almost nothing to run. Agency keeps its own reasons to buy: 200 monitors, 30-second checks, client branding and domains, 5 seats.
- The risk is Agency customers who bought it only for seats and move down. Check how many Agency accounts have 2 or 3 people and no more than 50
  monitors before deciding. Seats are also hard to take back later.

It touches: a migration for `plans.max_team_members`, `web/src/plans.json`, the pricing cards (their list shows seats only on the first plan with more
than one, so Agency's 5 would disappear from its card and needs a rule), the Terms' plan list, `docs/api.md`, the StatusCake comparison and its tests.

## What changes

- **Shared code first**, with no visible change: the wording, page address and audit source in `internal/httpapi/handlers_imports.go`,
  `internal/mcpserver/imports.go` and `internal/imports/apply.go` come from the import's source instead of always saying UptimeRobot. Plan fitting
  moves out of `internal/imports/uptimerobot` so both sources use it.
- **`internal/imports/checkly`**: client (read requests only, 100 per page, waits when rate limited), account types, mapping, prices and savings.
- **API:** `POST /api/v1/imports/checkly`, session only, sharing the 10-an-hour limit. A key that sees several accounts gets the list back to choose from.
  `CHECKLY_API_URL` points at a recorded account in development and is refused in production.
- **Web:** `/monitors/import/checkly`, sharing the UptimeRobot page's parts, and a link in Quick Setup on the Monitors page.
- **Claude:** `start_import` accepts `checkly`. The other two tools need only their wording changed.
- **Database:** nothing new. `imports.source` is free text and `gaps` is JSON.

## Tests

- **Mapping:** every row above, unknown check types, a check with every assertion dropped, secret and locked variables. No credential or script text
  appears in a preview, a log line or an error.
- **Savings:** the three examples, parallel locations, a part block of runs, each reason for showing nothing, and a Hobby account.
- **Client:** paging, rate limits, a rejected key, several accounts, an unreadable check left out with a note.
- **Integration:** read, preview and apply against a stand-in Checkly; applying twice makes nothing twice; the UptimeRobot tests still pass unchanged.
- **Web:** the page, the browser check note and its button, and the savings banner.
- **By hand:** the owner's Checkly account, then a paid one, before the comparison page mentions the import.

## Sweep (CLAUDE.md "Every feature also updates")

- **Comparison page:** say the import exists. **Separately and now:** its example priced extra runs only at overage
  (about $136); bought ahead they make it about $111, so the page shows both.
- **Landing page FAQ, public docs** (a Move from Checkly guide, `seo.ts`, the route, the Caddyfile), **`llms.txt`, `README.md`**, plugin READMEs.
- **Internal docs:** `api.md`, `architecture.md`, `operations.md`, `security.md`, `plan-uptimerobot-import.md`.
- **Privacy Policy:** name Checkly, the plan and add-ons we read, that the key may not be read-only, and the run counts we keep.
- **Pricing cards, emails:** no change from the import itself.

## Order of work

1. Pro seats, if approved (its own pull request), and the comparison page's price fix.
2. Step 0, with the owner's key.
3. The shared code made general.
4. The reader and mapping, then the page, API and Claude.
5. Browser check counts and the waitlist button.
6. Prices and savings.
7. The sweep, then the check by hand.

## Left to the builder

File layout inside the package, the exact wording of notes and questions (following the UptimeRobot ones), and which HawkEye region is nearest to each
Checkly location.
