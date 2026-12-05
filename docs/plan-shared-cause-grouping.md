# Plan: grouping outages by shared cause

Status: **built** on branch `feat/shared-cause` (2026-12-05), not yet released: cause keys (migration `000065`), grouped messages that name the
shared cause, the first alert's "also offline" line, related outages in the API, MCP and the incidents page, and related outages as evidence for
AI incident analysis. Step 6 updated the README, `llms.txt`, the landing page FAQ, the public docs (*Fewer alerts at once*), `docs/api.md`,
`docs/architecture.md`, `docs/security.md` and `docs/operations.md`. Not changed: pricing cards (on every plan, not something customers shop for),
legal pages (nothing new is collected; the AI analysis question is in `docs/legal-placeholders.md` for counsel). About 2½ build weeks in all. It builds on alert grouping (`docs/plan-alert-grouping.md`, migration `000057`)
and failure snapshots (`docs/plan-failure-snapshots.md`, migration `000058`).

When several of an organization's monitors go down together, HawkEye already sends one message instead of one each. Today that message guesses:
"When several monitors fail together, they often share a server, a hosting provider or a DNS provider." This plan replaces the guess with what
HawkEye actually saw. For example:

> **20 monitors may be offline, all on the server at 203.0.113.7.** Every one of them stopped answering from that address within 4 minutes.
> Check that server first.

> **6 monitors may be offline, all behind Cloudflare.** Cloudflare answered 502 for each of them, so Cloudflare is up but can't reach their origin
> servers.

It also tells people who get the first, single alert, and people looking at an incident in the app, which other outages share its cause.

## Why

- **Agencies are the audience.** One server or one hosting account often hosts 20 client sites, and the roadmap names that case. Today they get a
  list of 20 names and have to work out for themselves that the sites share a server.
- **It's what AIOps tools sell as "event correlation"**, usually across logs and metrics HawkEye doesn't have. For outages seen from outside, the
  snapshot already holds the evidence: which address answered, which CDN or host the headers name, and how each check failed.
- **It's cheap.** No new checks, no new data from customers' sites, and no third-party services. Everything comes from facts already stored with
  each incident.

## What HawkEye already knows about each outage

- **The incident snapshot** (`incident_snapshots.facts`, `checks.ResponseFacts`): the server address the check connected to (`ServerAddr`, the last
  one tried when it failed), allowlisted response headers, the status code, the certificate issuer, and the timing breakdown.
- **The error category** (`incidents.cause_category`): `dns`, `connect`, `tls`, `timeout`, `redirect`, `blocked`, `http_status`, `assertion` or
  `other`.
- **The last good response from each location** (`monitor_last_good.facts`). When a check fails before connecting (a DNS failure), this is where
  the server address and the headers come from.
- **The monitor's URL**, and so its domain.

## The design

### 1. Cause keys for each outage

When an outage is confirmed (`incidents.Engine.Opened`, inside the transaction that records the result), HawkEye works out a short list of
**cause keys** from the facts above and stores them:

```sql
CREATE TABLE incident_cause_keys (
    incident_id     uuid NOT NULL REFERENCES incidents (id) ON DELETE CASCADE,
    organization_id uuid NOT NULL,          -- so lookups never cross organizations, and use one index
    started_at      timestamptz NOT NULL,   -- the incident's, copied for the index
    key             text NOT NULL,          -- such as 'ip:203.0.113.7'
    PRIMARY KEY (incident_id, key)
);
CREATE INDEX incident_cause_keys_lookup ON incident_cause_keys (organization_id, key, started_at);
```

| Kind | Key | Taken from | Notes |
|---|---|---|---|
| Server | `ip:203.0.113.7` | `ServerAddr`, or the last good one | Not for CDN-fronted monitors: unrelated sites share a CDN's addresses. |
| Network | `net:203.0.113.0/24` (IPv4), `/48` (IPv6) | the same | Weaker than a server match. Also not for CDN-fronted monitors. |
| Domain | `domain:example.com` | the monitor's URL, registrable domain (`golang.org/x/net/publicsuffix`, already a dependency) | `www.`, `api.` and `shop.` of one site match. |
| Provider | `provider:cloudflare` | the headers of the failing response, or the last good one | A fixed table, below. |
| Provider and answer | `provider:cloudflare:502` or `provider:cloudflare:no-answer` | the provider plus the status code, or `no-answer` when the provider didn't answer | Says whether the CDN or what's behind it is failing. |
| How it failed | `fail:dns`, `fail:connect`, `fail:tls`, `fail:timeout` | the error category | Only the failures that point at shared infrastructure. `http_status` and `assertion` are left out, since each app returns its own errors. |

A pure Go function, `incidents.CauseKeys(facts, lastGood, url, category)`, builds the list and is unit-tested case by case. Heartbeats get no
keys: a missed ping says nothing about a server. DNS monitors get only `domain:` and `fail:` keys.

**The provider table** reads only the headers the snapshot already keeps:

| Provider | Recognized by |
|---|---|
| Cloudflare | `Server: cloudflare`, or `Cf-Ray` |
| Amazon CloudFront | `X-Amz-Cf-Pop`, or `Via` containing `CloudFront` |
| Fastly | `X-Served-By` starting `cache-` |
| Vercel | `X-Vercel-Id`, or `Server: Vercel` |
| Netlify | `Server: Netlify` |
| Fly.io | `Fly-Request-Id`, or `Server: Fly/…` |
| Heroku | `Via` containing `vegur` |
| GitHub Pages | `Server: GitHub.com` |
| Akamai | `Server: AkamaiGHost` |
| Render | `Rndr-Id` |

Two small allowlist additions recognize more hosts: Netlify's `X-Nf-Request-Id` and Render's `Rndr-Id`. Both are volatile request IDs with nothing
secret in them, and both are checked by the existing allowlist test (`TestHeaderAllowlistHasNoSecrets`).

**As built (step 1):**

- **Every recognized provider skips the server and network keys**, not only the five CDNs as first drafted. Heroku's router, GitHub Pages and Render
  share their addresses among their customers too, so two of one organization's sites on one of those addresses share only the provider, which
  the provider key already says.
- `incidents.CauseKeys` is pure and sorted. `saveCauseKeys` runs in `Engine.Opened` right after the snapshot, in the same transaction, so a
  flapping monitor's outages get keys too. It takes a workflow's address from its failing step (`monitor_steps.url`), and the last good response
  from `monitor_last_good` for the confirming location, through `checks.LastGoodFor`.
- An outage without a snapshot (a DNS monitor, or a check refused by the address rules) still gets its `domain:` and `fail:` keys.
- The provider's answer key is `provider:<name>:<status>` when the failing response carries the provider's headers, and
  `provider:<name>:no-answer` when no response came. A failing response from someone else, with the provider known only from the last good one,
  gets just `provider:<name>`.

### 2. The shared cause of a set of outages

`incidents.SharedCause(members)` takes the outages a message covers and picks the one key that best explains them:

1. **Coverage first.** A key qualifies when it covers every outage, or at least 3 outages and at least 80% of them.
2. **Then strength,** in this order: provider and answer, server, domain, network, provider, how it failed. A server shared by all 20 beats
   "all behind Cloudflare". Cloudflare answering 502 for all 6 beats either, because it also says where the fault is.
3. **Nothing qualifies:** the message says nothing about a cause. It doesn't fall back to the current guess, which suggests a shared server
   without any evidence.

The result is a `SharedCause{Kind, Value, Covered, Of}` that every channel renders the same way. The wording names what is shared and stops short of a
diagnosis. "Probably" is used only where the evidence supports it:

| Kind | Headline | Sentence |
|---|---|---|
| Server | all on the server at 203.0.113.7 | Every one stopped answering from that address. Check that server first. |
| Network | all on servers in 203.0.113.0/24 | They are on neighboring addresses, often one hosting provider's network. |
| Domain | all on example.com | Check the example.com site, its DNS records and its certificate. |
| Provider and answer (an error status) | all behind Cloudflare | Cloudflare answered 502 for each, so Cloudflare is up but can't reach their origin servers. |
| Provider and answer (no answer) | all behind Cloudflare | Cloudflare didn't answer for any of them. Check Cloudflare's status page. |
| Provider | all hosted on Vercel | Check Vercel's status page. |
| How it failed | all failing their DNS lookups | Often one DNS provider. |

When the key covers some but not all ("18 of 20"), the headline says so, and the message lists the others separately.

**As built (step 2):**

- **In `notifications`, not `incidents`** (`internal/notifications/cause.go`): `incidents` imports `notifications`, so the shared cause and its
  wording live where messages are rendered. `notifications.ProviderName` has each provider's name for people, and a test in `incidents` checks
  that every provider in its table has one.
- **One verb for providers:** "all served by Cloudflare" for CDNs and hosts alike. "Behind" fits a CDN but not Heroku or GitHub Pages, and
  telling them apart would need another table column for one word. The server sentence is "They are all served from that address, so check that
  server first." The drafted "stopped answering" would be wrong for a server that answered 503.
- **A provider's error answer:** only a 5xx says "is up but isn't getting an answer from the servers behind it". Any other code (GitHub Pages
  answering 404) is just stated.
- **Partly shared:** the monitors that share the cause are listed first, and each one that doesn't is marked ("on another server", "not served
  by Cloudflare", "Cloudflare answered differently", "failed differently") in both email and chat.
- **The guess is gone:** a grouped outage message with no shared cause no longer says monitors "often share a server, a hosting provider or a DNS
  provider".
- **Which messages:** grouped outages, recoveries and flapping name the cause in their title. Only outages add the sentence (email: before the
  list; chat: the first line). "Stopped flapping" messages don't name one.
- **Where the keys come from:** the dispatcher's load query reads each alert's keys from its incident, or for a flapping alert from the
  episode's latest outage. `hawkeye_notification_groups_total` now has `event` and `cause` labels.

### 3. Where it shows

- **Grouped messages** (`notifications.Group`, every channel that groups): outages, recoveries ("all 20 on 203.0.113.7 are back online") and
  flapping. In chat, the headline and one sentence come before the list. The per-app size limits and their tests stay as they are.
- **The first, single alert.** It goes out at once, before any group exists. When other open incidents of the organization already share a key
  with it, it adds one line: "Also offline on the same server: Shop API, Blog and 3 more." This is one indexed lookup when the alert is rendered.
- **Incident page and API:** `GET /incidents/{id}` gains `related`: the organization's other incidents that started within 30 minutes and share a
  key, with that key. The page shows them as "Related outages", and MCP `get_incident` includes them.
- **AI incident analysis:** related outages become one more fact it reads ("11 other monitors on this server failed within 3 minutes"). It's the
  strongest evidence the analysis can get. The analysis job runs shortly after the incident opens, so it sees the related outages known by then.
  That's step 5, and it can be cut without affecting the rest.
- **Not changed:** status pages, and webhook and PagerDuty payloads (they stay one event per alert). Adding `related` to the webhook payload can come
  later if customers ask for it.

**As built (step 3):**

- **Routing decides who is named.** The line names only monitors the same destination would get alerts for: every monitor for a destination
  scoped to all of them, the tagged ones for a destination scoped by tags, and every monitor for a team member's own address (which can see them
  all in the app, and is where routing falls back to). An agency's client channel never learns the name of another client's monitor, even when
  both are on one server (`TestASingleOutageNamesOtherOutagesOnItsServerThatItsDestinationGets`).
- **Open outages only**, whose keys were stored within the last 7 days, and the strongest key any of them shares, in the same order as grouped
  messages. It names up to 5 monitors, oldest outage first, and counts the rest ("A, B, C, D, E and 3 more").
- **Every single outage alert has it:** websites and APIs, DNS and TCP monitors in email, and the chat channels. Recoveries and grouped messages
  don't. The dispatcher looks it up once per outage alert with keys, in the transaction that claims it.
- **Wording by kind:** "Also offline on the same server (203.0.113.7): Blog and Shop.", "Also offline on example.com: …", "Cloudflare is also
  answering 502 for …", "Fastly is also not answering for …", "Also offline and served by Vercel: …", "Also failing their DNS lookups: …".

**As built (step 4):**

- **Its own endpoint, `GET /incidents/:id/related`,** not a field on `GET /incidents/{id}`: there is no single-incident endpoint, and an incident's
  details already come from their own (`/updates`, `/snapshot`, `/analysis`). Open to API keys, like the snapshot. Documented in `docs/api.md`,
  *Related outages*.
- **Open or resolved**, started within 30 minutes either side (`incidents.RelatedWindow`), so the page still explains an outage after it ends. The
  incident list's `related_count` and `Related` come from the same SQL (`relatedFrom`), so a row's "3 related" always matches what opens below it.
- **Grouped by what they share:** each outage appears once, under the strongest key it shares, with `notifications.DescribeShared` as the heading.
  Strongest group first, at most 50 outages (`incidents.MaxRelated`).
- **The incidents page** shows "N related" in the cause column, and a *Related outages* section at the top of the opened row. It only looks them
  up when the count is above zero.
- **MCP:** `get_incident` returns `related_outages`, and `list_incidents` each incident's `related_count`.
- **Not done yet:** the rest of the "Every feature also updates" sweep (README, `llms.txt`, public docs, landing page) waits for step 6, once
  the feature is complete.

**As built (step 5):**

- **No addresses or names reach the model,** as for the rest of the analysis. `incidentanalysis.RelatedFrom` turns each related group into a fixed
  phrase, a count, how many are still offline and how far apart they started: "the same server address (hidden)", "neighboring server addresses
  on the same network (hidden)", "the same domain (hidden)", "Cloudflare, their CDN or host, which answered 502 for each of them", "the same kind
  of failure: timeouts". Providers are named: they are public companies, not the customer's data. Tests check that addresses, domains and monitor
  names never appear in what is sent.
- **The system prompt** gains one paragraph: several monitors failing together on one server, network or provider point to that shared thing, and
  the analysis should say so and cite it.
- **What the job knows when it runs:** the analysis runs soon after the outage opens, so outages that start after it are not included.
- **The facts are stored with the analysis** as before, so the staff page's "not helpful" entries show the related outages exactly as sent.
- **For counsel:** the Privacy Policy's Anthropic entry may want a few words for this (`docs/legal-placeholders.md`). Raise it together with
  "slower than usual" alerts.

### 4. What doesn't change

- **Timing.** The 2-minute grouping window, the rule that the first alert is never held, and flap suppression all stay exactly as they are. Cause
  keys change what a message says, never when or whether it is sent.
- **Organizations stay separate.** Every lookup is by `organization_id`, and routing still decides which destinations get which monitors. A
  client's channel never hears about another client's monitors, even when they share a server.

## Edge cases

- **A shared IP behind a load balancer or proxy.** A customer's own proxy in front of several apps shows up as one server. That's correct: it's
  the shared point of failure.
- **Several locations.** Keys come from the confirming check's snapshot, as the incident's cause category does. A monitor whose locations reach
  different addresses (geo DNS) has keys from one of them only.
- **IPv6 and IPv4 sites on one host** don't share an `ip:` key. They may still share `domain:` or `provider:` keys.
- **Old incidents** have no keys, so nothing is backfilled. "Related outages" and the shared cause start with incidents opened after the deploy.

## Not in this plan (phase 2 candidates)

- **The hosting provider behind an IP address** ("all on DigitalOcean"). This needs an IP-to-ASN dataset in the binary, such as iptoasn.com's
  public-domain data, updated monthly. It's useful, but it adds a data file to maintain. Worth it if `net:` matches turn out to be common.
- **DNS providers.** "All failing their DNS lookups" is as far as stored facts go. Naming the DNS provider means looking up NS records, a network
  call that doesn't belong in the transaction that records a result.
- **Outages across customers.** HawkEye could notice Cloudflare failing for many organizations at once, and say so on the staff page or even in
  alerts, without naming anyone. That is a privacy and legal question first (counsel), then a design question. It's left out of phase 1 on
  purpose.
- **A longer window for related alerts.** Holding back further outages that share a cause for longer than 2 minutes would send fewer messages, but it
  changes the "never late" rule. Keep it out until there's evidence messages are still too many.

## Metrics

`hawkeye_notification_groups_total` gains a `cause` label (`server`, `network`, `domain`, `provider_answer`, `provider`, `failure`, `none`). The
share of grouped messages that name a cause is the measure of whether this is working. If `none` dominates, the keys are too strict, or the provider
table is missing the providers customers actually use.

## Testing

- **Unit:**
  - `CauseKeys` for each provider in the table, for CDN-fronted monitors (no server key), for DNS failures (keys from the last good response), and
    for heartbeats (none).
  - `SharedCause`: coverage thresholds, the strength order, "18 of 20", and nothing shared.
  - Message wording and size limits for each channel.
- **Integration (Postgres):**
  - Keys are stored when an outage opens, through the real `checks.Store` and incident engine.
  - A grouped message names the shared server.
  - The first alert lists other open outages on the same server.
  - `related` never includes another organization's incidents, even with the same IP address.
  - Routing still keeps a client's channel to that client's monitors.
- **The allowlist test** covers the two new headers.

## Build order and effort

| Step | Work | Estimate |
|---|---|---|
| 1 | `incident_cause_keys` migration, `CauseKeys`, provider table, stored in `Opened`, allowlist additions, tests | 3 days |
| 2 | `SharedCause`, wording, grouped messages for every channel, the `cause` metric label | 3 days |
| 3 | The first alert's "also offline" line | 1 day |
| 4 | `related` in the incident API, the incident page and MCP `get_incident` | 3 days |
| 5 | Related outages as a fact for AI incident analysis | 1–2 days |
| 6 | Docs (`docs/api.md`, `docs/architecture.md`, the alert grouping plan) | 1 day |

About **2½ build weeks**. Step 5 can be dropped or moved to the "richer AI analysis" work without affecting the rest.

## Decisions (2026-12-05)

1. **The coverage rule:** a key names the cause when it covers every outage, or at least 3 outages and 80% of them.
2. **The first alert's "also offline" line:** in.
3. **Step 5, AI analysis:** in this plan.
4. **Outages across customers:** out of phase 1. It needs counsel before any design.
