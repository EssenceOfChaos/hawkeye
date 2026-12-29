# Plan: client view-only links

Status: **approved** (2026-12-06) with the suggested decisions. **Step 1 built** (2026-12-06) on branch `feat/client-links`: migration
`000067`, `internal/clientlinks`, the management API, the plan limit (`plans.json` too) and the security log actions. **Step 2 built:** the public view
(`clientlinks.View`, cached by token hash and cleared on any change), the public endpoints with their headers, report downloads and the logo.
**Step 3 built:** the public page at `/client#<token>`
(`web/src/pages/ClientLinkPage.tsx`), its route, `seo.ts` entry (noindex), `robots.txt` and the Caddy path. **Step 4 built:** the *Client links* section on the Status pages page
(`web/src/components/ClientLinks.tsx`: the list, the form, the address shown once, *Make a new link* and *Revoke* behind confirmations), *Share
with a client* in the tag manager, and the tag-deletion warning (tags now report `client_links`). **Step 5 built:** the pricing card line ("Private pages for 3 clients, no login needed") and the
comparison table row, the agency audience card and an FAQ on the landing page, the public *Client links* article (`/docs/client-links`),
`llms.txt`, README, `docs/security.md`, `docs/architecture.md`, and the Privacy Policy's list of what is shared publicly (`docs/legal-placeholders.md`
asks the owner to confirm it). Roadmap 2, feature #9 (Q3, about 3 build weeks). It builds on tags (migration `000027`), public
status pages (`internal/statuspage`, their privacy rules), uptime and reports (`internal/reports`, `internal/reportpdf`) and incident updates
(migration `000032`).

## Why

An agency looks after many clients' sites, and each client wants to see how their own sites are doing without asking. Today the agency's choices
are both poor:

- **A public status page** is built for the client's customers, not for the client. It is listed at a public address, shows only what the agency
  publishes there, and has no reports.
- **A HawkEye login for the client** would show them every other client's monitors, and costs a team seat (5 on Agency).

A client link is a private address the agency sends to one client: it shows that client's monitors, their uptime, their incidents and their
monthly reports, with no login. The agency can revoke it at any time. It is the "client workspace" agencies ask for, without accounts.

## Goals

- **One link per client, by tag.** A link shows the monitors that carry one tag ("Acme"), as the tag stands when the page is opened: tag a new
  monitor and it appears; remove the tag and it disappears.
- **Private by default.** Not listed anywhere, never indexed, the address unguessable, and "anyone with the link can see this" said plainly
  where it is made.
- **Revocable at once.** Revoking or replacing a link makes the old address stop working on the next request.
- **Useful to the client:** current state, uptime over the periods the plan keeps, daily bars, incidents with their times and the agency's
  incident updates, and (on plans with reports) each monitor's monthly PDF report.
- **Nothing the status page wouldn't show about the internals:** no addresses, error text, headers, failure snapshots or AI analyses.

## Non-goals (v1)

- **Accounts for clients**, sign-in, or a client editing anything.
- **Email.** The link is copied and sent by the agency. Sending reports to clients is roadmap #7, which needs the consent decision.
- **Several tags per link**, or picking monitors one by one. One tag per link; a client with several groups gets several links (or one more
  tag).
- **A per-link custom domain.** Status pages on custom domains already cover public branding.
- **Visitor analytics** beyond when the link was last opened.

## Anti-goals: failures even if the feature works

- A link that shows another client's monitor (a monitor with two tags appears on both clients' links, which is intended; any other leak is a
  bug).
- A revoked link that still works from a cache.
- The address leaking through the `Referer` header when the client clicks a link on the page.
- A client link that search engines index or that appears in the sitemap.

## Design

### Data (migration `000067_client_links`)

```sql
CREATE TABLE client_links (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    tag_id          uuid NOT NULL REFERENCES tags (id) ON DELETE CASCADE,  -- deleting the tag ends the link
    name            text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100), -- the client's name, shown as the page title
    token_hash      bytea NOT NULL UNIQUE,                                  -- SHA-256 of the secret part of the address
    token_hint      text NOT NULL,                                          -- the first 6 characters, so the agency can tell links apart
    show_causes     boolean NOT NULL DEFAULT false,                         -- see "What the page shows"
    show_reports    boolean NOT NULL DEFAULT true,
    expires_at      timestamptz,                                            -- NULL: until revoked
    created_by      uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_viewed_at  timestamptz                                             -- updated at most once an hour
);
CREATE INDEX client_links_org_idx ON client_links (organization_id);
ALTER TABLE plans ADD COLUMN max_client_links integer NOT NULL DEFAULT 0 CHECK (max_client_links >= 0);
```

Additions only, so the release before it runs fine against it.

### The address

- `https://hawkeye.observer/client#<token>` (the token in the fragment; *Changes while building*): 22 random URL-safe characters (128 bits), as ping tokens. Only a SHA-256 hash is stored (as API
  keys are), so a database leak exposes no working links.
- **Shown once, when made**, with a copy button. A lost link is replaced with **Make a new link**, which ends the old address, the same pattern as
  API keys.
- Revoking deletes the row. Replacing keeps the row, its settings and its history, with a new hash.

### What the page shows

For each monitor with the tag, ordered by name:

- **Name** (as the agency named it), **kind** (website, API, cron job, DNS record, TCP port), and **current state** (up, down, paused, in
  maintenance), the same wording as status pages.
- **Uptime** for 24 hours, 7 days and 30 days, and 90 days where the plan keeps it, from `internal/reports` (rollups and raw results, as every
  uptime figure). Daily bars for the last 90 days (or the plan's history), as on status pages.
- **Average response time** for 30 days (website, API and TCP monitors), from the same rollups. Run time for heartbeats that time their runs.
- **Incidents** in the last 90 days: when each started and ended, how long it lasted, which monitor, and the agency's incident updates (the
  same notes status pages show).
- **With `show_causes`** (off by default), each incident also says what kind of failure it was in fixed words ("Timed out", "Server error
  (503)", "Missed run"), from `cause_category` and the status code. Never the summary text, addresses, headers or snapshots.
- **With `show_reports`** (on by default, on plans with monthly reports): each monitor's monthly PDF for the last 3 months, branded on Agency as
  in the app (`internal/reportpdf`, `reports.BuildMonthly`).

Never shown: monitor addresses, request settings, error summaries, response text, failure snapshots, AI analyses, related outages, tags other
than the link's, team members, or anything about other monitors.

### The public endpoints

- `GET /api/v1/public/client?token=…` → the page's JSON. `GET /api/v1/public/client/reports/:monitorID/:month?token=…` → a report, only for
  a monitor that still has the tag and a month the plan keeps.
- Unknown, revoked and expired tokens answer the same **404**, with nothing that says which.
- **No shared caching:** `Cache-Control: private, no-store`, and the server's own cache (30 s, as status pages) is keyed by the token hash and
  cleared when the link is revoked, replaced or edited, so revocation takes effect on the next request.
- **`Referrer-Policy: no-referrer`** on the page and the API, and `X-Robots-Tag: noindex, nofollow`.
- The same per-IP rate limit as public status pages; a wrong token costs the same as a right one.
- `last_viewed_at` is updated at most once an hour (no write on every view). No visitor IP or cookie is stored.

### The page (`/client#<token>`)

A new public route (`web/src/App.tsx`, `deploy/Caddyfile` `@app`, a `seo.ts` entry with `index: false`, not in the sitemap). Its look:

- **Title:** the link's name ("Acme Corp") and "Monitoring by <organization name>".
- **Branding:** on plans with branded reports (Agency), the organization's report branding (`internal/branding`: its display name and logo, the
  same as on its PDF reports), and no "Powered by HawkEye". Otherwise the standard HawkEye look with the organization's name. One brand for
  everything an agency sends a client, set once in the app.
- One line at the top names what is down, then *Happening now* shows the open incidents with the agency's updates. A row per monitor follows, the ones
  that are down first (state, kind, uptime numbers, daily bars), then past incidents, and reports at the end. A phone-width layout.
- No links to places on the page (`#incidents`): the fragment is the token, and such a link would replace it.
- A short line at the bottom: "This page is private. Anyone with its address can see it; ask <organization name> if it should be replaced."

### Managing links

- **Where:** a **Client links** section on the Status pages page (it's where agencies already go to share things with clients), and
  **Share with a client** in the tag menu on the Monitors page, which opens the form with that tag chosen.
- **The form:** the client's name, the tag, the two switches (show the kind of failure; show monthly reports), and an optional expiry date. Under the address: "Anyone with this link can see these monitors, their uptime and incidents. It isn't listed or
  searchable. You can replace or revoke it at any time."
- **The list:** name, tag, how many monitors it shows now, the token hint, created by and when, last opened, and Edit, Make a new link and
  Revoke.
- **Who:** the owner, like status pages and badges. Members can see the list, not the addresses.
- **The security log** records `client_link.created`, `.updated`, `.replaced` and `.revoked`.

### Limits

`plans.max_client_links`: Pro 3, Agency 50, Free 0 (*Decisions*, 1). Over the limit after a downgrade, existing links keep working (as status pages do)
and new ones are refused with `PLAN_LIMIT_REACHED`.

### API and MCP

- `GET /client-links`, `POST /client-links` (owner; returns the address once), `PATCH /client-links/:id`, `POST /client-links/:id/replace`
  (owner; returns the new address once), `DELETE /client-links/:id` (owner).
- Open to API keys like status pages: reading on every plan, changes with a read and write key on plans with API writes. The address is
  returned only by create and replace.
- MCP: not in v1. A client link is something a person sends to a client; an assistant can still list monitors by tag.

## Changes while building

- **Step 2, maintenance:** a monitor shows as in maintenance only during a scheduled window, as on status pages; a deploy's quiet period isn't
  shown to clients.
- **Step 3, the address:** `https://hawkeye.observer/client#<token>`, not `/client/<token>`. In the path, the token would have reached Google
  Analytics and the access log. In the fragment, browsers never send it anywhere: not in requests, the `Referer` header, server logs or
  analytics (which only sends the path, and the OpenAI pixel doesn't load on an address with a fragment). The page passes it to the API as
  `?token=`, which the access log already redacts; the API routes are `/api/v1/public/client?token=…`, `…/logo` and
  `…/reports/:monitorID/:month`.
- **Step 2, monitor IDs:** the page includes each monitor's ID, to ask for its reports. IDs aren't secret, and a report needs the link's token
  too.

## Edge cases

- **A monitor gains or loses the tag:** shown or hidden from the next request (after the 30 s cache).
- **The tag is deleted:** the link is deleted with it (`ON DELETE CASCADE`), and the list says so before the tag is deleted ("1 client link
  uses this tag and will stop working").
- **A monitor is deleted:** it disappears; its incidents disappear with it, as everywhere.
- **No monitors have the tag:** the page says so ("Nothing is being monitored here yet"), not a 404, so the client doesn't think the link broke.
- **Paused by the plan** (`plan_paused`): shown as paused, like a paused monitor.
- **History beyond the plan:** uptime periods and reports the plan doesn't keep are left out, not shown as empty.
- **The organization is deleted:** links go with it.

## Docs and "Every feature also updates"

- **Pricing cards:** "N client links" on the plans that have them (it is something agencies shop for); the plan limit in `internal/plans` and
  the migration; `PlanCardsInSync` follows.
- **Landing page:** the agency audience card and an FAQ ("Can my clients see their own monitoring?"). The value strip only if it has room.
- **Public docs:** a *Client links* article (`web/src/pages/docs/`), `seo.ts`, a route in `App.tsx` and the `@app` regex.
- `web/public/llms.txt`, `README.md`, `docs/api.md` (the endpoints), `docs/security.md` (tokens, hashing, revocation, referrer, noindex),
  `docs/architecture.md`.
- **Legal pages:** nothing is collected from visitors (no cookies, no IPs stored; `last_viewed_at` only). The Privacy Policy's list of what a
  customer's choices make public gains client links, beside status pages and badges; `docs/legal-placeholders.md` asks the owner to confirm it.
- **Emails and alert wording:** none (the link isn't emailed by HawkEye).

## Testing

- **Unit:** token generation and hashing; the view builder leaves out addresses, summaries and other tags' monitors; cause words from
  categories.
- **Integration** (real database):
  - the page shows exactly the tag's monitors, follows tag changes, and never another organization's
  - revoked, replaced and expired tokens all answer the same 404, immediately (the cache is cleared)
  - reports only for tagged monitors and kept months
  - plan limits and the downgrade rule
  - owner-only changes, API key scopes, the security log entries
  - `last_viewed_at` written at most once an hour
- **HTTP:** `Cache-Control`, `Referrer-Policy` and `X-Robots-Tag` on every response; a JSON body that never contains a URL from the monitors
  (scanned like the AI facts tests).
- **Web:** the form (once-shown address, the warning), the list, the public page at desktop and phone width, the empty state, branding on
  Agency and none on Pro.
- **SEO:** the route has a `seo.ts` entry with `index: false` and isn't in the sitemap.

## Build order and effort

| Step | Work | Estimate |
|---|---|---|
| 1 | Backend: the migration, `internal/clientlinks` (create, list, edit, replace, revoke, plan limits, the security log), the management API | 3 days |
| 2 | The public view: the view builder on `internal/reports`, the public endpoints with their headers, cache and rate limit, report downloads | 3 days |
| 3 | The public page: layout, branding, incidents, reports, empty state, phone width, noindex | 3 days |
| 4 | Managing links in the app: the Client links section, Share with a client from the tag menu, the once-shown address | 2–3 days |
| 5 | Pricing cards, landing page, public docs, `llms.txt`, README, `docs/` and the legal check | 2 days |

About **2½ to 3 build weeks**.

## Decisions (2026-12-06)

1. **Plans:** Pro 3 client links, Agency 50, the same as status pages (`plans.max_client_links`; Free 0).
2. **The kind of failure** ("Timed out", "Server error (503)"): off by default, switched on per link.
3. **Monthly reports on the page:** on by default where the plan has reports.
4. **The address is shown once**, like an API key; *Make a new link* replaces it.
5. **Expiry:** none by default, with an optional date.
