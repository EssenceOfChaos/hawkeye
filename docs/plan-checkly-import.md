# Plan: import from Checkly

Status: **approved** (2026-12-26), not built. Build plans: `docs/superpowers/plans/2026-12-26-pro-seats.md`, then `2026-12-26-checkly-import.md`. Builds on the UptimeRobot import
(`docs/plan-uptimerobot-import.md`) and its price comparison (`docs/plan-uptimerobot-savings.md`), which must be merged first.

A Checkly customer pastes an API key on a HawkEye page. HawkEye reads the account, shows what will move, asks about what doesn't move exactly, and
creates it all when they press Import. When HawkEye covers the whole account for less, the preview says so:

> **It looks like you could save $83 a month by switching!**
> The listed price for Checkly Starter with your checks is about $102 a month. Your 10 monitors fit HawkEye Pro at $19 a month for an estimated
> savings of $83 a month.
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
| Which price for extra runs | **The prepaid rate ($1.80 per 10,000), not overage ($2.60).** It is the cheapest way to buy them, so the savings can't be overstated that way |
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
| Interval | `check_interval_seconds` | Faster than the plan allows: ask, as today. **POST, PUT, PATCH and DELETE run at most every 5 minutes in HawkEye** (except GraphQL reads): ask, with its own reason |
| Status code assertions | `expected_status_codes` | Equals and simple ranges that match a class such as `2xx`; others are listed as not moved |
| JSON body assertions | `json_path` | Only paths and comparisons HawkEye has |
| Text body assertions | `body_contains`, `body_not_contains` | No regular expressions |
| Header and response time assertions | none | Listed on the monitor as not moved |
| Degraded response time | `slow_threshold_ms` | When below the timeout; otherwise dropped with a note |
| Maximum response time | `timeout_seconds` | Rounded up to a second and capped at HawkEye's limit (30 seconds and half the interval), with a note |
| `shouldFail` (the check passes when the request fails) | none | Can't move |
| Setup and teardown scripts, on the check or its group | none | Can't move: without them the request is usually not signed in |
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
- **Maintenance windows and status pages:** the UptimeRobot rules, with status pages saved unpublished. If step 0 shows a shape we can't map, they are
  listed as can't move in the first version.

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
- extra uptime monitors past the plan's number, at $8 per 25;
- extra API runs past the plan's number, at $1.80 per 10,000, part blocks rounded up. A check that runs from its locations in parallel counts one
  run per location; otherwise one run per interval.

Paused checks don't count toward Checkly's price, but do count toward HawkEye's monitor limit. Both choices keep the savings low. Checkly's total and
the savings are each rounded down to whole dollars.

| Example, one location | Checkly | HawkEye | Savings |
|---|---|---|---|
| 30 uptime monitors, Starter | $29 | Pro $19 | $10 |
| The same with status pages and AI | $60 | Pro $19 | $41 |
| 10 API checks every minute, Starter | $102 (432,000 runs; 41 blocks) | Pro $19 | $83 |

**Prices to check when building:** Starter is $29 a month, with add-ons at $12 and $19 (our check on 2026-11-28). On 2026-12-26 the page we read showed
only yearly prices (Starter $24, Team $64), so read the monthly ones, including Team's, in a browser with the switch on Monthly.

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
- **Web:** `/monitors/import/checkly`, sharing the UptimeRobot page's parts, and a link on the Monitors page.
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

- **Comparison page:** say the import exists. **Separately and now:** its example prices extra runs only at overage (about $136). Checkly also sells them
  prepaid, which makes the same example about $103, so the page should show the lower figure or both.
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
