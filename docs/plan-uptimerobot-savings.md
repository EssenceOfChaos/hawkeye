# Plan: show what moving from UptimeRobot saves

Status: **proposed** (2026-12-26). Builds on the UptimeRobot import (`docs/plan-uptimerobot-import.md`), which is built.

When someone imports from UptimeRobot, the preview could say what HawkEye would cost for the same monitoring, next to what UptimeRobot
lists for their plan:

> UptimeRobot Solo with 50 monitors is listed at $28 a month. Your 34 monitors fit HawkEye Pro at $19 a month, $9 less.
> *UptimeRobot's monthly list price on Nov 29, 2026. If you pay yearly or are on an older plan, you may pay less.*

It appears only when HawkEye is cheaper, and only when we know their plan's price.

## Why

The import page is where someone decides whether to switch, and by then we have read their whole UptimeRobot account. Our comparison page
(`/compare/uptimerobot`) makes the price case in general; this makes it for their account, just before they press Import. Claude says the same
when it reads the preview.

## What UptimeRobot tells us

The import already calls `GET /user/me` (`internal/imports/uptimerobot/fetch.go`) and keeps only `monitorLimit` and `monitorsCount`. The
response also has:

| Field | Use |
|---|---|
| `activeSubscription.plan` | The plan's name: Free, Solo, Team or Scale on 2026-12-26. UptimeRobot's spec says it is a display label that can change (Enterprise became Scale), so we never rely on it alone |
| `activeSubscription.monitorLimit` | Tells the tiers of one plan apart: Solo is sold with 10 or 50 monitors |
| `activeSubscription.status`, `expirationDate` | Undocumented (no values listed in the spec). `status` is read only to skip accounts that aren't plainly active (below) |
| `smsCredits` | A balance of SMS credits; HawkEye has no SMS |

No endpoint returns a price, a currency, monthly or yearly billing, discounts or add-ons. So we compare **list prices**, never "what you pay".

## Decisions for you

| Decision | Recommendation |
|---|---|
| When HawkEye costs the same or more | **Say nothing about price.** No "you'd pay $6 more" line; the preview is unchanged |
| Which UptimeRobot price | **The monthly list price for the plan name and monitor limit together**, from our own table. A pair not in the table (a renamed plan, an older plan, Scale, a tier we haven't listed) shows nothing |
| Monthly or yearly | **Compare monthly with monthly**, and the footnote says yearly billing may cost less. `expirationDate` can't tell us which they pay, so we don't guess |
| Which HawkEye plan | **The cheapest active plan that fits the UptimeRobot account as they use it** (*Fitting a plan*), not as many monitors as their plan allows |
| Before signing up | **Not part of this.** The import needs a signed-in account, so the banner appears after signup. A calculator on the comparison page, with numbers typed in by hand, is a separate idea |
| Where UptimeRobot's prices live | **One table, in Go**, which a test copies to the web app for the comparison page, the same way `web/src/plans.json` is made (*UptimeRobot's prices*) |
| When the prices are old | **The banner hides itself** when the prices were checked more than 90 days ago. The comparison page keeps showing them with its "checked on" date, as today |
| Accounts with SMS or voice alerts | **No banner.** They pay for something HawkEye doesn't offer, so the comparison isn't like for like. The preview already lists those contacts as can't move |

## Fitting a plan

The plan must hold everything the import would create, with the settings the person has in UptimeRobot now. The rules use the preview's
items and the account, before any question is answered:

- **Monitors**: the number of monitors the import would create (a DNS monitor can become several, and paused monitors count, as they do toward
  the limit) is at most `max_monitors`.
- **Check interval**: the fastest interval among them is at least `minimum_check_interval_seconds`. A 30-second check needs Agency. A
  15-second check (UptimeRobot Scale) fits no plan today, so no banner. With Enterprise (`docs/plan-fifteen-second-checks.md`) it would.
- **Port checks**: any port monitor that moves needs `tcp_enabled`.
- **Maintenance windows**: any that move need `maintenance_enabled`.
- **Status pages**: their number is at most `max_status_pages`; one on a custom domain needs `max_status_page_domains` of at least that many.
- Items that can't move on any plan (UDP, visual comparison, the third-party ones) don't count either way.

Team members aren't counted: UptimeRobot's API doesn't say how many people use the account.

The fit uses the UptimeRobot account alone, not the monitors the organization already has in HawkEye: the claim is about recreating *that*
monitoring. If their current plan is too small for both, the preview's existing over-limit question still asks them to choose.

If the fitted plan is Free, there is nothing to compare, because their UptimeRobot plan is paid. Recommend: show "Your 4 monitors fit
HawkEye Free" with UptimeRobot's price, and nothing about savings, since "save $13" from a free plan reads as too good to be true. (*Open
questions*, 1.)

## UptimeRobot's prices

Today the prices are in `web/src/seo.ts` (`UPTIMEROBOT`, checked 2026-11-29: Solo $13 for 10 monitors or $28 for 50, Team $39 for 100,
monthly). The server needs them too, for the preview and Claude, so:

- A Go table in `internal/imports/uptimerobot/prices.go`: plan name, monitor limit, monthly price in cents, and one `CheckedOn` date for the table.
- `UPDATE_PRICES_JSON=1 go test ./internal/imports/uptimerobot -run TestWebsitePricesMatch` writes `web/src/uptimerobotPrices.json`;
  without the variable the test fails if the file differs. `seo.ts` reads its prices from that file, so the comparison page and the banner can't
  disagree.
- The "check them again whenever the page is edited" rule in `seo.ts` moves to the Go table's comment.

## What changes

### Backend

- `uptimerobot.User` also reads `activeSubscription` (`plan`, `monitorLimit`, `status`) and `smsCredits`.
- `uptimerobot.Map` gets the active plans (`plans.List`) in its `Target`, and sets a new optional `Preview.Savings` when the banner should show:

```json
"savings": {
  "uptimerobot_plan": "Solo",
  "uptimerobot_monitor_limit": 50,
  "uptimerobot_monthly_cents": 2800,
  "hawkeye_plan": "pro",
  "hawkeye_monthly_cents": 1900,
  "monitors": 34,
  "prices_checked_on": "2026-11-29"
}
```

  It is computed once, when the preview is made, and stored with it, so a reload shows the same numbers. The 90-day rule is checked then too.
- No banner when `status` is present and isn't `active` (case ignored). We don't know the other values, so the check stays narrow.
- The metric `hawkeye_imports_total` gets `savings_shown` (previews with the banner), so applied imports with and without it can be compared.
  No new data is kept: the plan name lives only in the preview, which is deleted after 24 hours.

### App, API and Claude

- The import page shows the banner above the preview's lists: the sentence and the footnote, nothing else.
- `POST /imports/uptimerobot` and `GET /imports/:id` return `savings` inside `preview` when set (`docs/api.md`, *Imports from UptimeRobot*).
- The MCP tool `get_import_preview` returns it, and its description tells Claude to pass on the sentence with the footnote's caveat, and never
  to call it what the person pays.

### Wording rules

- Name both sides by plan and price: "UptimeRobot Solo with 50 monitors is listed at $28 a month." Never "you pay" or "you'll save $X" on its
  own.
- Always show the footnote, with the date the prices were checked.
- The monitor count is the one the fit used, so "Your 34 monitors" matches the preview's lists.
- Whole dollars, as on the comparison page.

## Tests

- Unit: plan detection from (name, limit) pairs, including unknown names, Scale and the wrong limit for a name; each fitting rule; no banner
  for SMS or voice contacts, for a status other than active, for prices more than 90 days old, and when HawkEye costs the same or more. The
  recorded Free account (`testdata/user_me.json`) gives no banner; a Solo response is made from it by changing the two fields.
- Integration: a stored preview keeps `savings` and the API returns it.
- Web: the banner renders the sentence and footnote, and is absent when `savings` is missing.
- The prices file sync test above.

## Sweep (CLAUDE.md "Every feature also updates")

- **Pricing cards, landing page:** no change. This isn't something customers shop for.
- **Comparison page:** once built, its "Switch in a few minutes" section can say the import shows the price difference for your account.
- **Public docs:** the Move from UptimeRobot guide (`/docs/move-from-uptimerobot`) says what the banner compares and that it uses list prices.
- **`web/public/llms.txt`:** one clause on the import line.
- **Internal docs:** `docs/api.md` (the field), `docs/plan-uptimerobot-import.md` (a link here).
- **Legal:** the Privacy Policy's import paragraph says we also read the plan name on the account, to compare prices.
- **Emails, alerts:** none.

## Order of work

1. The prices table, the JSON copy and its sync test; `seo.ts` reads from it (no visible change).
2. Reading the plan fields, fitting a plan, and `Preview.Savings`, with the unit tests.
3. The API field, the MCP tool and its description, and the metric.
4. The banner on the import page.
5. The sweep.
6. Check it against a real paid UptimeRobot account, as the import's own hand check needs, before mentioning it on the comparison page.

## Open questions

1. **Accounts that would fit HawkEye Free.** Recommend showing the fit and UptimeRobot's price, but no savings figure.
2. **The 90-day limit.** Recommend 90 days: prices change rarely, and the comparison page is checked whenever it's edited. Shorter means
   re-checking UptimeRobot's pricing page more often to keep the banner showing.
3. **A paid account to test with.** Step 6 needs one. A month of Solo ($13) is the cheapest way to see a real `activeSubscription` that isn't
   Free.
