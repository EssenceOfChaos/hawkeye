# Plan: ntfy alerts

Status: **planned** (2026-12-17). Not built yet. Decided with the owner on 2026-12-17: on **every plan**, and the priority mapping below.

## Why

HawkEye sends alerts to email, Slack, Discord, Microsoft Teams, Telegram, PagerDuty and webhooks. [ntfy](https://ntfy.sh) is an open-source
push notification service: a person subscribes to a topic in the ntfy phone or desktop app, and anything posted to that topic shows up as a
notification. It's popular with developers and people who run their own servers, which is the audience the tracing work reached. It gives
them phone alerts that can break through "do not disturb", without a PagerDuty subscription and without a chat workspace. Other uptime tools
offer it, so not having it is a reason to choose them instead.

It's a small addition: one more HTTPS channel next to Telegram and PagerDuty, using the queue, retries, grouping, routing and test message
we already have.

## Goals

- A new alert channel, `ntfy`, on every plan, that posts each alert to a topic on ntfy.sh or on the customer's own ntfy server.
- An optional access token for protected topics and for ntfy.sh accounts.
- Alert priority follows the event, so an outage can sound on a phone and a recovery doesn't.
- Everything a channel already has works unchanged: routing by tag, alert delays, quiet hours, maintenance windows, grouping and flap
  suppression, the test message when it's added, the security log, the API, and the delivery history.

## Non-goals (v1)

- **ntfy servers on private networks** (a home server reachable only on a LAN or over Tailscale). The alert sender reaches public addresses
  on port 443 only (`safehttp`), the same rule as webhooks. The docs say so. A private location or a relay can come later, if people ask.
- **Username and password sign-in.** Access tokens only: a token can be scoped and revoked, and ntfy recommends them.
- **Attachments, icons, scheduled delivery, email or phone-call forwarding** through ntfy.
- **Action buttons beyond "Open in HawkEye"** (for example "Pause monitor"). That would need signed links in every message. Revisit together
  with voting from alerts (`docs/plan-admin-and-ai-feedback.md`).
- **Importing ntfy contacts from UptimeRobot.** The import already skips alert contacts it can't map, so check whether UptimeRobot exports an
  ntfy type before adding one.

## Anti-goals: failures even if the feature works

- One customer's alerts, or HawkEye's alerts as a whole, use up a shared ntfy.sh limit, so other customers' outage alerts arrive late or not
  at all (see "ntfy.sh's limits" below). This is the main risk.
- A topic name or token shows up in a log, an error message, the security log, the app or an email. On a public server, **the topic name is a
  password**: anyone who knows it can read the alerts.
- A customer adds a topic, the test message arrives, and real alerts later disappear quietly. A destination that keeps failing has to show
  it, as the others do.

## Decisions

- **Every plan.** It costs HawkEye nothing per message: ntfy.sh is free to publish to, and a customer's own server is theirs. Like the other
  channels, it isn't a plan limit, so there's no new `plans` column or migration for it, and pricing cards list it with the other channels.
- **Priority by event** (ntfy's scale: 5 urgent, 4 high, 3 default, 2 low). The owner agreed to the first three rows; the rest follow from
  them:

  | Event | Priority |
  |---|---|
  | `outage` (down), and a grouped outage message | 5 urgent |
  | `slow` (slower than usual, or over a threshold) | 3 default |
  | `recovery`, `slow_recovery`, `flapping_ended`, `dns_change_closed` | 2 low |
  | `flapping` (one alert instead of repeated outages) | 5 urgent, since the monitor keeps going down |
  | `dns_change` | 4 high |
  | `ssl_expiry`, `domain_expiry` (warnings before expiry) | 3 default; 4 high once expired |
  | `test` | 3 default |

  One fixed mapping in code for v1, no per-destination setting. A setting can come later if customers want quieter outages, for example on
  a shared topic.
- **The token is optional.** Public ntfy.sh topics work without one. The form recommends a token for ntfy.sh, because of the limits below.

## ntfy.sh's limits (the main design risk)

From ntfy's documentation (read 2026-12-17):

- ntfy.sh limits each **visitor**, and an anonymous visitor is its **IP address**. The documented default is a burst of 60 requests, then one
  every 5 to 10 seconds (the config reference and the FAQ disagree). Over the limit it answers **HTTP 429**, with `Retry-After` when it knows
  the wait. Abuse protections "will ban your IP pretty quickly".
- Paid ntfy accounts get daily message allowances (Supporter 2,500, Pro 20,000, Business 50,000), tied to the account.
- Messages can be at most **4,096 bytes**.

HawkEye sends every alert from the same few server addresses. Without tokens, every HawkEye customer on ntfy.sh shares **one anonymous
visitor's limit**. A wide outage (one host behind 50 customers' sites) could use up the burst in seconds and delay everyone else's alerts.
That's exactly when alerts matter most.

How the design handles it:

1. **Find out first** (step 1 below): does publishing with an access token count against the token's account instead of our IP? ntfy's docs
   say tier limits replace the defaults once a user has a tier, but not plainly whether an authenticated publisher stops sharing the IP's
   bucket. Check ntfy's source (`server/visitor.go`) and send a short burst to ntfy.sh with and without a token from a test machine, within its
   limits. The answer decides whether the form only *recommends* a token for ntfy.sh or *warns strongly*.
2. **Pace anonymous ntfy.sh sends ourselves.** The dispatcher keeps a small budget for anonymous posts to `ntfy.sh`, below ntfy's refill rate,
   and holds the rest for a few seconds instead of sending into a 429. Alerts that wait are sent in order of priority: outages before
   recoveries. Grouping already turns a wide outage into one message per destination after the first, so in practice this stays small.
   Self-hosted servers and posts with a token aren't paced by us.
3. **Honor `Retry-After`.** The dispatcher already retries 429 with its own backoff (`statusError` in `channels.go`). For ntfy, use ntfy's
   `Retry-After` when given (capped, like `internal/otlpexport`'s `later`).
4. **Measure it.** Count ntfy sends by outcome and host type (`ntfy.sh` anonymous, `ntfy.sh` token, self-hosted). Alert when 429s from
   ntfy.sh go beyond a handful an hour, so we know before customers do.
5. **If it's still a problem, ask ntfy.** Ask its maintainer whether a service sending its customers' alerts should register an account or use
   another arrangement. Don't do this unless step 4 shows it's needed. Never spread sends across addresses to get around their limit.

## Design

### Storage

No new table. A destination is a `notification_settings` row with `channel = 'ntfy'`, like the others:

- `destination` holds the sealed URL of the topic, `https://<server>/<topic>`. When there's a token, it goes in the sealed URL's query and the
  sender moves it into the `Authorization: Bearer …` header, the way PagerDuty's key moves into its request body.
- The label shown afterwards is the server and the topic's last four characters ("ntfy.sh, topic ending a91f"), plus "with a token" when
  there is one. Never the whole topic.
- A migration adds `ntfy` to the `channel` check constraint (as `000043_pagerduty_alerts` did for `pagerduty`). It's worker-safe: the old
  release never reads an `ntfy` row, because only the new API can create one. The dispatcher runs on the primary, which is deployed with the
  migration.

### Input and validation (`internal/notifications/ntfy.go`)

The form has three fields: **server** (defaults to `https://ntfy.sh`), **topic**, and **access token** (optional). Also accept a pasted topic
URL (`https://ntfy.sh/my-topic`) in the topic field and split it.

- Server: `https`, port 443, a host name rather than an IP address, no user info, no path, at most 2,048 characters. These are the same
  rules as `ParseURL`.
- Topic: `[-_A-Za-z0-9]`, 1 to 64 characters, ntfy's rule. Topics starting with `up` are ntfy's UnifiedPush topics, which are limited by
  subscriber and fail with 507 when there's none: refuse them with a short explanation.
- Token: `tk_` followed by 29 characters (32 in all), ntfy's format.
- On ntfy.sh without a token, the form says that public topics can be read by anyone who knows the name, and suggests a long random topic.
  The form offers one, generated in the browser.

### The message

A JSON POST to the server's root, the form ntfy recommends for clients:

- `topic`, and `title`: the chat title in plain text.
- `message`: the chat lines in plain text, without markdown (most ntfy clients show plain text), truncated to fit ntfy's 4,096 bytes with
  "…and N more" for grouped messages.
- `priority`: from the table above.
- `tags`: one emoji tag per tone (`rotating_light` down, `white_check_mark` recovered, `warning` slow and expiring, `mag` DNS change). ntfy
  shows the emoji before the title.
- `click` and one `view` action, "Open in HawkEye", both pointing to the incident or monitor.

It's built from the same `chatContent` as the other chat channels, so grouped alerts, failure snapshots, AI analysis lines and trace links
come with it unchanged.

### Delivery

- Through `buildRequest` and `post` in `channels.go`, with the alert sender's `safehttp` client. Treat 401 and 403 as permanent ("ntfy refused
  the token" or "this topic is reserved by someone else"), 429 and 5xx as retryable, plus the pacing and `Retry-After` handling above.
- Errors never include the topic, token or URL. This is already true for `post`, but check it for the new paths in a test.
- The test message is sent when the destination is added, as for chat channels. A destination that keeps failing shows its last error in
  the app, as the others do.

## Build steps

1. **Check the limits question** (the decision in "ntfy.sh's limits", step 1). Write the answer into this doc.
2. **Backend:** `ntfy.go` (parsing, label, message, priority), wiring in `ParseDestination`, `IsURLChannel` and `buildRequest`, the migration,
   `handlers_notifications.go` (the channel list in its error message and the `server` and `token` fields), the pacing and `Retry-After` handling
   in the dispatcher, and the metric.
3. **Web:** the ntfy option on the alerts page (`NotificationsPage.tsx`, `api.ts`), with the three fields, the random topic button and the
   ntfy.sh note.
4. **Docs and copy**: the sweep below.
5. **Check by hand:** with the `run-hawkeye` skill, add an ntfy.sh topic, receive the test on a phone, take a monitor down and confirm the
   urgent alert, its recovery at low priority and the grouped message. Then do the same against a local `binwiederhier/ntfy` container with a
   token. The container is on localhost, which the safe client refuses, so that check needs a test-only client, as the OTLP Jaeger check
   used.

## Tests

- Unit: parsing (server, topic, pasted URL, token, `up` topics, ports, IP addresses), the label never contains the full topic, the priority
  for every event, truncation under 4,096 bytes, the token sent as a header and never in the URL or body.
- Integration (real Postgres and a test server): add a destination, the test message, an outage and its recovery, a grouped outage, routing
  by tag, 401 failing for good, 429 with `Retry-After` retrying after that wait, and the pacing holding back anonymous ntfy.sh sends but not
  self-hosted ones.
- The copy sync tests (`web/CLAUDE.md`) after the sweep.

## Sweep ("Every feature also updates")

- **Pricing cards:** the channel list in `PlanComparison.tsx`. `PlanDetails.tsx` and `planCopy.ts` only if they name channels. No change to
  `internal/plans` (not a plan limit).
- **Landing page:** the value strip channel list and both FAQ answers that list channels (`LandingPage.tsx`). Also
  `MonitoringLandingPage.tsx` and `CronMonitoringPage.tsx` if they list channels.
- **Comparison pages:** the "Alert channels" row on `CompareBetterStackPage.tsx`, and any other page listing our channels.
- **Public docs:** an ntfy section in the alerts article (`/docs/alerts`, `docsArticles.tsx`): setting up a topic, tokens, the ntfy.sh limits
  in one plain sentence, and why a server on a private network isn't reachable. Update the alerts entry in `seo.ts` if the description
  names channels.
- **`web/public/llms.txt`**, **`README.md`**, **`docs/api.md`** (the channel values and the new fields), **`docs/security.md`** (the topic and
  token as credentials), **`docs/operations.md`** (the metric, the alert and a short runbook).
- **Legal pages** (`LegalPages.tsx`): the alert destinations we store (an ntfy server, topic and optional token, encrypted), the list of
  third parties alert content goes to, the channel lists in the service description and plans sections, and the credentials paragraph.
  This isn't new personal data, but each list names the channels. Update "Last updated" if the privacy policy changes.
- **Emails and alert wording:** the alert content comes from `render.go` unchanged. Check `internal/email/content.go` for channel lists.
- **MCP and the UptimeRobot import:** no change expected. Check that nothing there lists channels.

## Open questions

- Does an access token move a publisher off ntfy.sh's per-IP limit? Build step 1 answers it before any code.
