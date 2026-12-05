# Plan: a simpler monitor form

Status: **planned** (2026-12-05), not started. About 1 build week. Web only: no API, database or default changes.

The form for a new website monitor shows 13 sections before **Add monitor**: the type, name and URL, tags, method, headers and authentication,
page content (two lists and eight common-problem buttons), response checks, the test request, slow-response alerts, tracing, failure details, alert
timing, locations and the interval. A first-time user who only wants to watch a home page has to read past all of it. Every default is already
sensible, so most people should never need to open any of it.

**The change:** keep every default exactly as it is, show only what's needed to start, and put the rest in four collapsed sections, each with a
one-line summary of its current settings. Nothing is removed, and everything stays one click away.

## The layout

Website or API (the most common):

```
Add a website or API to monitor
  What do you want to monitor?  ( Website or API | Cron job | DNS record | TCP port | Multi-step API )
                                HawkEye requests the address on a schedule and alerts you when it fails.
  Name        [                    ]
  URL         [https://            ]   Paste a cURL command · Import from OpenAPI or Postman
  Check every [5 minutes ▾]            Check from  [✓ New York] [  Amsterdam]
  Tags        [                    ]

  ▸ Request            GET, no authentication
  ▸ What counts as up  Any response below 400 · Also check the page shows the right content
  ▸ Alerts             Re-checked before alerting, alerts at once, no slow-response alert
  ▸ Advanced           Tracing off · Failure details not kept

  [Add monitor]  Cancel
```

What goes in each section:

| Section | Contents (unchanged, only moved) |
|---|---|
| **Request** | Request method, headers, authentication |
| **What counts as up** | Common problems to watch for (first), the page must contain, must not contain, expected status code, JSON checks, test request |
| **Alerts** | Slow-response alert, then alert timing: re-check, alert delay, flapping, quiet hours |
| **Advanced** | Tracing, failure details |

The other monitor types keep their essentials visible and use the same sections where they apply:

| Type | Always visible | Sections |
|---|---|---|
| Cron job (heartbeat) | name, expected every, grace time, tags | Alerts |
| DNS record | name, host, record type, expected value, interval, locations, tags | Alerts (change alerts first, then alert timing) |
| TCP port | name, host, port, interval, locations, tags | Alerts |
| Multi-step API | name, the steps editor (it's the point of the type), interval, locations, tags | Alerts, Advanced (failure details) |

## Details

### Summaries

Each closed section says what its settings are now, worked out from the form's state, so someone can check the defaults without opening anything:

- **Request:** "GET, no authentication", "POST, 2 headers, bearer token".
- **What counts as up:** "Any response below 400" plus the checks there are: "Status 200 · 2 page checks · 1 JSON check". With no content
  checks, it adds the invitation "Also check the page shows the right content" (see below).
- **Alerts:** "Re-checked before alerting, alerts at once" or "after 10 minutes", plus "slow above 800 ms", "quiet 22:00–07:00" and "flapping alerts
  off" when they apply.
- **Advanced:** "Tracing off · Failure details not kept", or what is on.

The summaries are plain text in the `<summary>`. Screen readers read the section name and its summary together, which is the point.

### When a section opens by itself

A section is closed for a new monitor, and opens without being clicked when:

1. **Editing a monitor that uses it:** any setting inside isn't the default (a header, a content check, quiet hours, tracing on).
2. **A field inside has an error** after saving, or after a test request: the server's field errors are mapped to their section.
3. **The browser blocks submitting** because a required field inside a closed section is invalid (such as the slow-response threshold). Browsers
   can't show a field inside a closed `<details>`, so without this the submit would appear to do nothing. The form listens for `invalid` events
   (captured) and opens the section, so the browser's own message then shows.
4. **Something fills it in:** pasting a cURL command (method, headers, authentication, body) or choosing common problems from an import.

Once opened, a section stays open until the person closes it. The form never closes a section on its own.

### The content-check invitation

Page content checks are what makes HawkEye more than a ping tool ("not only the server answered 200"), so the collapsed form still points to them
twice, without making them required or changing any default:

- **In the form:** the "What counts as up" summary ends with "Also check the page shows the right content" while there are none. Opening the
  section shows the **common-problem buttons first** (WordPress database error, "Account Suspended", the default nginx page, a parked domain, and so
  on), since they're one click and need no thought. The free-text lists come after them.
- **On the monitor page:** a website monitor with no content checks and no JSON checks shows one short hint: "This only checks that the server
  answers. Add a page check to catch a broken page." The link opens the form with "What counts as up" open (`/monitors/:id/edit#checks`). Members can
  dismiss it per monitor. The dismissal is kept in the browser (`localStorage`), a per-viewer convenience that's fine to lose.

### The type choice

The five radio buttons with a paragraph each become a compact row of choices (radio inputs styled as a segmented control, so the keyboard and screen
readers work as now). Only the selected type's one-sentence description shows below it. When editing, the type can't change, so it shows as text, as
today.

### Built with

- **Native `<details>` and `<summary>`,** as the app already uses in ten places (workflow steps, the cURL import, the failure snapshot): keyboard
  and screen reader support with no extra code. One small component, `FormSection`, takes the title, the summary and an `open` value the form
  controls (`onToggle` keeps it in sync when the person clicks).
- **The fieldsets inside stay as they are**, including the spacing fixed on 2026-12-05 (`fieldset.group` padding). Only their order and placement
  change.
- **Phone width:** sections stack as today. The summary line wraps under the title.

## Every feature also updates

- **Docs that name a form section** must use the new names. Today the public docs say things like "under Alert timing on the form"
  (`web/src/pages/docs/docsArticles.tsx`), and the landing FAQ and `llms.txt` may too. Search for "Alert timing", "Page content", "Response checks",
  "Tracing" and "Failure details" and update each to "the Alerts section" or "What counts as up".
- **Not affected:** pricing cards, the API, MCP, `docs/api.md`, legal pages and alert wording.

## Testing

- **Component:** each section's summary for its default and changed settings, for every monitor type.
- **Opening by itself:** editing a monitor with quiet hours opens Alerts; a server error on `slow_threshold_ms` opens Alerts; a browser `invalid`
  event inside Advanced opens it; pasting a cURL command with a bearer token opens Request.
- **The existing form tests** keep their assertions but act like a person: open a section by its summary before filling a field inside it. A test
  helper does that.
- **The monitor page hint:** shown for a website monitor without checks, not shown with one, not shown after dismissing.
- **In a browser:** screenshots of each monitor type, closed and open, at desktop and phone width, and checking that submitting with an invalid
  field inside a closed section opens it and shows the browser's message.

## Build order and effort

| Step | Work | Estimate |
|---|---|---|
| 1 | `FormSection`, the four sections for website monitors, summaries, the type choice | 2 days |
| 2 | Opening by itself (editing, server errors, `invalid` events, cURL and import) | 1 day |
| 3 | The other monitor types | 1 day |
| 4 | The monitor page hint, the docs sweep, tests and browser checks | 1–2 days |

About **1 week**.

## Decisions (2026-12-05)

1. **Check every and Check from stay visible:** they're what people most often change, and locations show what paid plans add.
2. **Tags stay visible:** agencies route alerts to clients by tag, so a monitor without its client's tag alerts the wrong people.
3. **The monitor page hint is dismissible per monitor.**
