# Security notes

Living document; extended each phase.

## Authentication (Phase 2)

- **Passwords:** Argon2id (64 MiB, t=3, p=2), PHC-encoded so parameters can be raised later. Max 128 chars bounds per-request cost.
- **Login timing:** unknown accounts verify against a dummy hash; unknown, disabled and wrong-password cases return the same error.
- **Tokens** (sessions, reset, verification): 256-bit random, stored only as SHA-256 hashes, single-use where applicable, with expiry. Reset/verification consumption is one atomic `UPDATE … RETURNING`, so concurrent redemption cannot succeed twice.
- **Reset:** newest link only, always ends all sessions, and revokes API keys and connected apps (including a connection approved but not yet finished) unless the person chooses on the reset page to keep them (`keep_api_access`, recorded in the security log), response never reveals whether an account exists.
- **Cookies/CSRF:** HTTP-only, SameSite=Lax, Secure in production, plus double-submit CSRF token on unsafe methods.
- **Rate limiting:** per-IP on register/login/forgot/reset/verify/resend. `X-Forwarded-For` is ignored unless `TRUST_FORWARDED_FOR=true` (set only behind a trusted proxy), otherwise clients could spoof their IP.
- **No per-account lockout** yet (it would enable lockout abuse); IP limits only.

## Tenant isolation

Every organization query joins `organization_members` on the caller's user ID, so a non-member gets 404 identical to a missing
organization. Malformed IDs also return 404. `TestOrganizationIsolation` covers read, members, update and listing across tenants.
Monitors are always queried by `(id, organization_id)`, with the organization resolved from verified membership (`X-Organization-ID` is checked, never trusted). `TestMonitorTenantIsolationOverHTTP` and `TestTenantScoping` cover cross-tenant get/patch/pause/delete/list. Client-supplied state fields (`current_status`, counters, `organization_id`) are ignored (`TestClientCannotSetInternalState`).

## Plan limits

Limits are enforced in the service layer inside the same transaction as the write, under an organization row lock; the UI only mirrors them.

## Billing (Phase 7)

- **Entitlements change only from the payment provider's state**, read from Stripe after a *signed* webhook (or an explicit owner-triggered sync). A Checkout redirect, a created session
  or a client-supplied value never grants a plan; prices and the organization are chosen server-side (`TestCheckoutSessionUsesServerSidePrices`, `TestUpgradeAndDowngradeFlow`).
- **Webhook endpoint:** HMAC-SHA256 signature over the raw body, 5-minute replay window (Stripe's library), constant-time comparison (library), nothing stored before verification, 1 MB body limit,
  idempotent by event ID. Defense in depth (documented, infrastructure): allowlist Stripe's IPs. It is intentionally outside CSRF/session protection because it is signature-authenticated.
- **Authorization:** only owners with a verified email can start checkout, open the portal, cancel or re-sync; every call is scoped to the caller's verified organization (tested across tenants).
- **Secrets:** (prefer a restricted `rk_` key; see `docs/billing.md` → Keys) `STRIPE_SECRET_KEY` and `STRIPE_WEBHOOK_SECRET` come from the environment only, are validated at startup (shape, all-or-nothing, live keys refused outside production) and never logged. Provider error text is not returned to users.
- **No card data** is handled or stored; Checkout and the portal are Stripe-hosted. Stored webhook payloads (customer IDs/emails) are retained 90 days (180 for failed).
- **Residual risks:** a compromised webhook secret lets an attacker trigger *re-reads* but not choose the applied state (Stripe's API decides it), which limits the blast radius; the conflicting-second-subscription case requires manual resolution;
  dispute/refund/fraud-warning events are surfaced (log + alert metric) but deliberately not acted on automatically: define the policy before live launch (`docs/billing.md`).

## Data retention and privacy (Phase 6)

- Stored per check: status, timings and a fixed sanitized error summary — never page content. Retention windows per plan: Free 7 days, Pro 90, Agency 365,
  applied by an hourly batched job (see `docs/architecture.md`). Monitors you delete are purged after 30 days; expired sessions and one-time tokens are removed.
- Report endpoints are bounded (≤ 366-day windows, ≤ 150 chart points, ≤ 200 history rows per page) and tenant-scoped (`TestReportEndpointsAreTenantScoped`).
- **Not yet implemented:** self-service account deletion/export (needed for GDPR-style requests) and a published privacy policy; both are Phase 8 items.

## Alerts and email abuse (Phase 5)

- An alert address other than the owner's own must be confirmed by an emailed single-use link (48 h, hashed in the database) before it receives
  anything, and adding one requires a verified account email and is rate-limited — so the product cannot be used to spam third parties.
- Maximum 10 recipients per organization; only owners change recipients (members can view).
- Email subjects/bodies are plain text built from monitor names and URLs with control characters stripped, so a malicious monitor name cannot inject headers or extra lines (`TestRenderCannotInjectHeadersOrLines`).
- Stored delivery errors are truncated and sanitized; check results never contain response bodies. Failure snapshots in alerts carry allowlisted
  headers and facts only, never the opt-in body excerpt (see [Failure snapshots](#failure-snapshots)).
- **ntfy destinations** (`internal/notifications/ntfy.go`): on a public ntfy server the topic name is a password (anyone who knows it can subscribe), so
  the topic and the optional access token are sealed with the other destination URLs, the label shows only the server and the topic's last four
  characters, the token travels only in the `Authorization` header (never the URL or body), and errors never contain the topic. The duplicate check's
  fingerprint is an HMAC keyed from `SECRETS_ENCRYPTION_KEY` over the server and topic (`secrets.Box.Fingerprint`), not a plain hash, so a short topic
  can't be guessed from a database copy. The server must be a
  public host name on port 443 and is reached through the same `safehttp` client as webhooks. Anonymous posts to ntfy.sh are paced below its per-IP
  limit, since every customer shares HawkEye's address there (`docs/operations.md#ntfy-alerts-are-delayed`).
- **Emailed links that ask first:** confirming an alert address, unsubscribing, and joining or leaving the waitlist all wait for a click on the page. Some mail systems open every link to scan it, and that alone must not act for the recipient.
- **Not yet implemented:** one-click unsubscribe links in alert emails (recipients can only be removed by an owner), and bounce/complaint handling (needs a real email provider).

## SSRF controls (Phase 4)

Users submit URLs that our servers fetch, so the check engine is an SSRF risk. The control is a dedicated client,
`internal/safehttp`, used for every check; URL parsing alone is never relied on.

| Threat | Control | Test |
|---|---|---|
| Private/loopback/link-local/metadata/reserved targets (IPv4 and IPv6) | `IsPublicIP` allow-list logic plus explicit blocked prefixes: RFC 1918, 127/8, `::1`, 169.254/16 (cloud metadata), 100.64/10 (incl. Alibaba metadata), `fc00::/7` (incl. AWS IPv6 metadata), multicast, reserved/broadcast, documentation and benchmarking ranges | `TestIsPublicIP` |
| IPv4 hidden in IPv6 | IPv4-mapped addresses are unmapped and judged as IPv4; NAT64 (`64:ff9b::/96`), 6to4 (`2002::/16`), Teredo, and IPv4-compatible (`::/96`) are blocked outright | `TestIsPublicIP` |
| Hostnames that resolve internally | We resolve the name ourselves; **every** answer must be public (one private answer blocks the host, so mixed records cannot be used) | `TestHostnameResolving…`, `TestMixedAnswersAreBlocked` |
| DNS rebinding | Resolution happens once per connection and we dial the **validated IP literal**, never the hostname, so a later different DNS answer cannot be used. Connections are not reused (`DisableKeepAlives`) | `TestDNSRebindingCannotChangeTheDialedAddress` |
| Defense in depth at connect time | The default dialer's `Control` hook re-validates the actual remote address of every connection | `TestDefaultDialerControl…` |
| Redirects to internal targets | Every redirect hop dials through the same validator; redirect scheme must be http/https, no credentials, max 5 hops | `TestRedirectToInternalTargetIsBlocked`, `TestRedirectLimitAndSchemes` |
| Alternate IP spellings (`2130706433`, `0x7f.1`, `127.1`, octal) | They are treated as host names, resolved, and the resulting address is validated; also rejected earlier by monitor URL validation | `TestAlternateIPSpellingsNeverConnect` (asserts a local listener sees zero connections) |
| Port abuse (SSH, databases, internal services) | Only ports 80 and 443, checked at monitor creation, at dial time and on redirects | `TestPortsOtherThan80And443AreBlocked` |
| Proxy bypass | The transport ignores `HTTP(S)_PROXY`; a proxy would dial for us | `TestEnvironmentProxyIsIgnored` |
| Data exfiltration through responses | Check results never store or interpret bodies (at most 64 KiB is drained); only status, timing and a fixed error summary are persisted. A failure snapshot adds allowlisted headers and the server address (always one the policy allowed), and, only for monitors that opted in, the first 4 KB of a failed body, sealed and shown only to the organization's members in the app. Raw network errors (which can contain internal IPs) are never stored | `TestProhibitedDestinationsUnderProductionPolicy`, `TestHeaderAllowlistHasNoSecrets` |
| Resource exhaustion | Hard per-check timeout (1–30 s, covers DNS, connect, TLS, headers and redirects), 64 KiB response header limit, bounded worker concurrency | `TestTimeout` |

Mutation checks performed while developing: removing the pre-dial validation fails six tests; honoring proxy
environment variables fails `TestEnvironmentProxyIsIgnored`.

**Infrastructure layer (required in production, not enforceable from application code):** run workers in a network
that cannot reach internal services. Block egress from the worker hosts/containers to RFC 1918 ranges, link-local
`169.254.0.0/16` and `fd00::/8`, the database and other internal services except what the worker itself needs
(PostgreSQL on its port), and enforce IMDSv2 / disable instance metadata on worker hosts. Details in `docs/deployment.md` (Phase 8).

**DNS change alerts** keep a DNS monitor's answers (`dns_baselines`, `dns_seen`, `dns_changes`): public records of the customer's own domain, capped at
20 answers of 1,000 characters, and never a private address (A and AAAA answers that aren't public are refused before anything is stored, as today).
They never reach `check_results` or an outage summary; they are deleted when change alerts are turned off or the monitor is deleted, and closed changes
go with the plan's history. To keep CDNs from raising false alerts, an A or AAAA record learns its addresses during its first day and while new ones
keep appearing (`docs/plan-dns-rotation.md`); an attacker's address seen then is learned too. NS, MX and TXT records are always compared exactly, and
"Alert on any address change" turns learning off.

**Residual risks:** DNS answers are validated at dial time, so a hostname's content can still change between checks
(that is inherent to monitoring a third-party site, not an SSRF); the checker trusts the system resolver and its
TLS roots; a malicious site can make us send a GET/HEAD with our fixed `User-Agent` to any *public* address, which is the product's purpose.

## Production hardening (Phase 8)

- **Rate limits:** a shared fixed-window limiter in PostgreSQL (`rate_limits`, keys are hashed, rows purged after 24 h) so limits hold across API replicas. Per-IP on auth routes, a per-account login ceiling (30/h: bounds
  password guessing across many IPs; the trade-off is that an attacker who knows an email can lock that account's *logins* for up to an hour, accepted because sessions already signed in keep working and reset still works),
  per-address hourly budgets on emails we send (verification, reset, alert confirmation; stops mail-bombing a victim), and an in-memory global per-IP ceiling. If the limiter's database fails it **fails open** and counts `hawkeye_rate_limiter_errors_total` (availability over strictness; alerted).
- **Headers:** CSP `default-src 'self'; script-src 'self' https://*.googletagmanager.com https://bzrcdn.openai.com` (no inline scripts; besides the OpenAI Ads pixel's hosts below, the only third-party origins are the ones Google documents for Google Analytics and Google Ads conversion measurement in `script-src`, `connect-src` and `img-src`: `*.googletagmanager.com`, `*.google-analytics.com`, `analytics.google.com` and `*.analytics.google.com`, `*.googleadservices.com`, `*.g.doubleclick.net`, `ad.doubleclick.net`, `pagead2.googlesyndication.com`, `*.google.com`, `*.google.co.uk`, `*.google.ca`; Google sends some requests to the visitor's country domain, and a CSP cannot wildcard the TLD, so each country is listed: add another, e.g. `*.google.com.au`, to both `img-src` and `connect-src` in `deploy/Caddyfile` when a console error names it). A CSP wildcard such as `*.analytics.google.com` does **not** match the bare `analytics.google.com`, nor `*.doubleclick.net` the bare host, so those are listed by name; `scripts/smoke.sh` checks for them. A browser console error "violates the following Content Security Policy directive" naming a Google host means one is missing: add that exact host, never `unsafe-inline`, HSTS (production), `Referrer-Policy: no-referrer`, `X-Content-Type-Options`, frame denial, on both Caddy and the API.
- **Google Analytics (opt-out):** on by default, a deliberate choice for a US-targeted launch (decided 2026-10-20: US privacy law is opt-out for analytics, and the owner does not want to lose data in the early months). Nothing from Google is in the HTML; `web/src/analytics.ts` adds the script from our own bundle, so the CSP needs no `unsafe-inline` or hash. A visitor can opt out from the "Cookie settings" footer link (stored in the first-party `hawkeye_analytics=on|off` cookie, 1 year; opting out deletes the `_ga*` cookies and stops sending), and a browser sending Global Privacy Control counts as opted out unless the visitor chooses otherwise. Automatic page views and Google signals/ad personalization are off; the app sends its own `page_view` per route change containing only the origin and path plus a fixed allow-list of campaign parameters (`utm_*`, `gclid`, `msclkid`, `fbclid`; `CAMPAIGN_PARAMS` in `web/src/analytics.ts`), never the rest of the query string or the fragment, because one-time tokens (`?token=`) arrive in page addresses: never add a parameter to the allow-list that can carry a secret or personal data. A `sign_up` event (method only, no email) is sent when registration succeeds, for conversion tracking.
  **OpenAI Ads measurement pixel** (conversions from ads in ChatGPT): `web/src/analytics.ts` runs OpenAI's setup snippet from code (pixel `BQzFQqkTH5HXxdU4vT171u`; the CSP allows `https://bzrcdn.openai.com` in `script-src` and `connect-src`, and `https://bzr.openai.com` in `connect-src` and `img-src`, the hosts OpenAI documents). It follows the same opt-out as Google: not loaded while analytics is off or Global Privacy Control is on, and turning analytics off calls `oaiq("consent", false)` and deletes its `__oppref` (30 days) and `__obref` (1 year) cookies. Unlike gtag, its SDK reads `location` itself, so `addressIsShareable()` keeps it from loading or measuring on any address with a fragment or a query parameter outside the campaign tags, `oppref`, `checkout`, `interval` and `plan`: one-time tokens in reset, verification, invitation and unsubscribe links never reach it. Events: `page_viewed` on each route change (`contents` with one entry, the page path as both `id` and `name` and `content_type: "page"`; the pixel drops a `contents` event without that list, and the title is never used because a public status page's title is the customer's text), `registration_completed` after sign-up, `checkout_started` when an owner leaves for Stripe Checkout (`contents`, the plan as one item like `pro_year`, its price in cents), and `subscription_created` (`plan_enrollment`, amount in cents, USD, `plan_id` like `pro_year`) when a paid subscription is first seen as confirmed. Each conversion carries an `event_id` issued by the server (`conversion_event_id` in the sign-up and checkout responses, `purchase_event_id` in the billing view): opaque hashes or random values, never an account, organization or Stripe id. No name, email or Stripe id is sent. Set `localStorage.hawkeye_oaiq_debug = "1"` in your own browser to turn on the SDK's console logging when checking events. Changing the pixel means updating the CSP, `scripts/smoke.sh` and the Privacy Policy.
  **OpenAI Ads Conversions API (server-side)**: the same three conversions are also sent by our server (`internal/adconversions`), with the same `event_id`s, so OpenAI keeps one copy; this catches conversions the pixel misses (ad blockers, a tab closed before the purchase is confirmed, the redirect to Stripe). Off unless `OPENAI_ADS_API_KEY` is set (a secret, worker and API only, never in the web bundle). The same opt-out applies, decided from the request: the API records an event only when the `hawkeye_analytics` cookie is not `off` and the browser sends no `Sec-GPC: 1` unless that cookie is `on` (the rule `analyticsEnabled()` uses). A purchase comes from Stripe's webhook, which has no browser, so it is reported only if that organization's checkout was recorded (with consent) in the 7 days before, and reuses the checkout's context. Each event sends: type, time, `source_url` (app base URL + `/register` or `/billing`), `action_source: web`, the plan and price for a checkout or purchase, the `__oppref` and `__obref` cookie values unchanged (OpenAI's own first-party cookies, read only when they are plain tokens of at most 512 characters), and `external_ids_sha256` = SHA-256 of the account id. **No email, name, phone, IP address or user agent is sent**: adding any of those is a Privacy Policy change and a counsel question first (`docs/legal-placeholders.md`). Events are stored in `ad_conversion_events` until sent (the worker sends batches of up to 100 every 30 seconds to `https://bzr.openai.com/v1/events`, retries outages, sets aside events OpenAI refuses, expires those older than 7 days) and deleted 30 days after they were recorded or with the account or organization; the data export lists them. Server-to-server traffic needs no CSP change. Runbook: `docs/operations.md#openai-ads-conversions`.
  **Google Ads conversion measurement:** the same gtag also configures the Ads account `AW-18527685454` (ad personalization off; no remarketing). `trackPurchase()` in `web/src/analytics.ts` sends the Ads "Purchase" conversion (`send_to` `AW-18527685454/A0aqCPXL2aMdEM6W2IJF`). `web/src/purchaseConversion.ts` decides when: returning from Checkout (`/billing?checkout=success`) only marks the purchase pending (`hawkeye_purchase_pending` in `localStorage`, dropped after 7 days); the conversion is sent the first time the subscription is seen as paid (`paid_access`, i.e. confirmed by the provider's webhook), on the billing page or, if the buyer already left, on the next page they open (`Layout` asks for the subscription only while a purchase is pending). It is sent once per paid period (a `hawkeye_conversion_<period end>` key), and renewals or existing customers never trigger it because nothing is pending. The event carries the price paid in USD (the plan's monthly price, or its yearly price for a yearly subscription) and the period-end timestamp as `transaction_id`, never a name, email or Stripe id. It obeys the same opt-out as Analytics (the `hawkeye_analytics` cookie and Global Privacy Control), and it adds the `_gcl_au` / `_gcl_aw` cookies (up to 90 days), listed in the Privacy Policy's cookie table. Google's own snippet is an inline `<script>`, which the CSP forbids, so do not paste it into the HTML. Local hosts are excluded. In the GA4 property, turn off Enhanced measurement's "Page changes based on browser history events" so Google does not record addresses itself. Changing the measurement ID or Ads account, or adding Google products, means updating the CSP in `deploy/Caddyfile`, `scripts/smoke.sh` and the Privacy Policy.
  **Sign-up attribution:** `web/src/attribution.ts` remembers in `localStorage` (`hawkeye_first_touch`, 90 days) how the browser first arrived: the campaign tags (`utm_source`, `utm_medium`, `utm_campaign`, or `?ref=`), the *kind* of ad click (`google_ads` for `gclid` and so on, never the click ID), the referring host (never the page) and the landing path (never the query string). The first visit with a campaign or ad click wins, otherwise the first visit. It is sent with `POST /auth/register` and forgotten after; `internal/attribution` drops any field that is not a short plain label (no `@`, `=`, `?`, `#`, at most 100 characters), so an email address or token cannot be stored, and a bad value never fails a sign-up. It follows the same opt-out as Analytics: nothing is remembered or sent while analytics is off or Global Privacy Control is on, and turning analytics off deletes it. Stored in `signup_attributions` (one row per user, deleted with the account) and included in the data export. `?ref=` is also passed to Google as `utm_source`/`utm_medium=referral` (Google reads only `utm_*`) and is allowed past `addressIsShareable()` while it is a plain label.
  **Revisit when EU/UK customers appear:** the EU/UK require opt-in *before* any analytics cookie or request. The policy still says the Service is offered to the EU/UK, so this is accepted risk until then. The switch back is small: make `analyticsEnabled()` return false unless `readChoice() === 'on'`, and show a first-visit banner (the cookie settings panel in `web/src/components/CookieBanner.tsx` can be reused for it). Also update the Privacy Policy and the cookie table.
- **Tokens never in logs/referrers:** Caddy redacts `?token=` and drops `Referer/Cookie/Authorization/X-Csrf-Token/Set-Cookie` from its access log; the SPA strips tokens from the address bar after reading them; verified against a running stack.
- **Error tracking:** optional Sentry; events pass through a scrubber removing emails, bearer/API tokens, secrets and sensitive headers; request bodies and cookies are never attached.
- **Account lifecycle:** change password requires the current one, signs out other sessions and emails a notice; export returns the user's own data only; deletion needs password and typed email, cancels the Stripe subscription (customer deleted) *before* removing data, and refuses while the user owns an organization with other members.
- **Email transport:** SMTP never downgrades from TLS, verifies certificates, strips CR/LF from headers, distinguishes permanent from retryable errors.
- **Startup guards:** production refuses weak secrets, http URLs, console email, plaintext SMTP/DB. Unknown `/api/v1` paths return 404 (not 401, so route existence is not probed through auth).
- **Network:** workers sit on a dedicated network; `deploy/egress-filter.sh` drops private/metadata/host traffic at the firewall as a second layer behind `safehttp` (every release reloads changed rules and proves them with `scripts/verify-egress.sh`, alerting on failure). Its one inbound-style exception, `ALLOW_SCRAPE` (default `172.30.10.6:9090`), lets only the Prometheus container open connections, and only to port 9090 on the worker network, so it can read the worker's metrics. The worker itself still cannot reach Prometheus, Alertmanager or any other private address.
- **Incident updates are public text:** an owner's update appears on every published status page that lists the monitor. It is stored and served as plain text (control and text-direction characters refused, at most 1,000 characters and 50 per incident), and the page renders it as text through React, never as HTML, so it cannot inject markup, scripts or links. Only owners can post, and the public view never says who posted.
- **Regional workers:** a regional host runs `WORKER_CHECKS_ONLY=true` and holds only `DATABASE_URL` and `SECRETS_ENCRYPTION_KEY`, never SMTP, Stripe, session or secret manager credentials. It reaches PostgreSQL through WireGuard, where the production server forwards port 5432 alone and drops everything else from the tunnel, including traffic between workers. Those two secrets still allow reading the whole database, so a regional host is as sensitive as the production server; a probe API would remove that (`docs/deployment.md`).
- **Supply chain:** `govulncheck` (through `scripts/vulncheck.py`, which holds the few accepted findings) and `npm audit` run in CI; images pinned by version, distroless runtime.

- **Contact form:** public, so it is limited per IP (burst and 5/hour, shared across API processes), has a hidden spam-trap field, strict length limits, and rejects anything but a bare email address (no header injection through name/subject/email, all text escaped in HTML). The acknowledgment email goes to an address the visitor typed, so it has its own per-address hourly budget and support still receives every accepted message. Account context in the support email comes only from the server's own session lookup, never from the request body.

See `docs/security-review.md` for the review and residual risks.

## Monitor credentials and request material (API checks)

- **Encrypted at rest:** passwords, bearer tokens and API-key values are sealed with AES-256-GCM before they are stored (`internal/secrets`), using `SECRETS_ENCRYPTION_KEY`. Every value gets a random nonce and is bound to its monitor's ID, so a value copied to another row, tampered with, or opened with the wrong key fails to decrypt. A database dump or backup alone does not reveal credentials. Production refuses to start without the key; saving a credential with no key fails rather than storing plain text.
- **Write-only:** the API never returns a credential (only `secret_set`), exports exclude it, and the worker decrypts it only in memory for the check. It is dropped from any request redirected to another host. Deleting a monitor erases its credentials, custom headers and request body at once.
- **Unreadable credential = operator error, not an outage:** if the worker cannot decrypt, it records no result and retries, so customers never get false alerts (alert `HawkEyeCredentialsUnreadable`).
- **Not encrypted:** custom headers and the request body (visible to every member of the organization and included in exports). The UI and Terms tell users to keep secrets in Authentication only.
- **State-changing methods** (POST, PUT, PATCH, DELETE) repeat on every check, so they need a verified email address and an interval of at least 5 minutes, or 1 minute (never less, on any plan) once the customer says the request is safe to repeat (`repeat_safe`, off by default, and dropped when the method, address, body, GraphQL request or a step that writes changes, unless it is sent again). This limits abuse of the monitor as a request cannon, but does not make it impossible: the Terms put responsibility for the requests on the customer, and the SSRF protections (public hosts, ports 80/443, no redirects to private addresses) still apply. They are never re-checked after a failure unless the customer chooses `recheck: always`, so the immediate re-check doesn't add requests to a
  third-party endpoint unasked; when it does run, it is at most one extra request per failure streak.
- **Pasted cURL commands** are read in the browser and never sent to HawkEye; the text box is cleared once read. A credential in the command (`Authorization`, `-u`, credentials in the address, or the first header named like a key or token) is moved into the encrypted credentials field, or in a workflow step into a new secret, so pasting is safer by default than typing a token into a header. Further key-like headers stay plain, with a note saying so. Analytics record counts and the auth type only (`import_curl`), never addresses, headers or bodies.
- **Imported OpenAPI files and Postman collections** are read in the browser and never uploaded; a token a collection holds is filled in for the person to keep or change, and saved like one typed in; only the checks the person adds are sent, through `POST /monitors` with its usual validation. The reader refuses files over 5 MB, caps YAML aliases at 100 (so an alias bomb is refused instead of expanded), follows only references inside the file (never a URL), survives reference loops, and runs in a Web Worker that is stopped after 20 seconds. Credentials typed for the import are stored encrypted on each check like any other. Writes are never preselected. Analytics record counts and the spec format (`import_openapi_read`, `import_openapi`), never paths, addresses or file content.
- **Test requests** (`POST /monitors/test-request`, the form's *Send test request*) are the one place HawkEye shows a response body, so checks can be
  picked from it. The request goes through the same SSRF-safe client and URL validation as a scheduled check; the body (first 256 KB, text only) goes
  back in that one response to the person who asked, marked `Cache-Control: no-store`, and is never stored, logged or sent to analytics. In the browser
  it lives only in the form's state. A stored credential is used only for the organization's own monitor named by `monitor_id`, and is never returned.
  It is session-only, needs a verified address, shares the per-IP and 60-an-hour-per-organization limits of workflow test runs, and stops after 25
  seconds. Failure summaries of JSON checks (number comparisons included) name the rule, never the value found, since they are stored and emailed.
- **Key handling:** one key, no rotation tooling. Rotating or losing it makes stored credentials unreadable and users must re-enter them (`docs/operations.md`).

## Multi-step API checks (workflows)

`internal/checks/workflow.go`, `internal/monitors/workflows.go`. A workflow sends up to 10 requests a run, carrying values from one response into later
requests.

- **SSRF.** Every step goes through `safehttp`, after substitution and on every redirect, exactly like a website check. On top of that, the API refuses a
  step whose scheme or host contains a placeholder, so where a step goes is written down, never taken from a response; values are URL-encoded where
  they are inserted, so they can't add a host either (`TestAValueCantSendAStepSomewhereItMustNotGo`).
- **Injection.** Substitution is plain text, with no expressions. Values are URL-encoded in addresses and JSON-escaped in JSON bodies; a value with a
  line break is refused in headers and credentials. Step names, saved-value names and secret names are validated.
- **Secrets.** Secrets (`monitor_secrets`) and step credentials (`monitor_steps.auth_secret`) are sealed with `SECRETS_ENCRYPTION_KEY`, bound to the
  monitor (and the secret's name), write-only through the API, and opened only in the worker or for a test run. A value that can't be opened is an
  operator problem: the job is retried and reported, and no failure is recorded.
- **Redaction.** Before a run's summary is stored, alerted on or returned, every secret and every saved value (and their URL- and JSON-escaped forms) of
  4 characters or more is replaced with `[hidden]`, including in step names and the final address (`TestSecretsAndExtractedValuesNeverReachTheResult`;
  checked to fail with redaction switched off). Only step names, status codes, times and failure reasons are stored, never response content.
- **Responses in test runs.** The app's Run test (`POST /monitors/test-workflow`) returns each step's response (first 64 KB), so checks and saved
  values can be picked from it. The same redactor runs over every body once the run ends, when every saved value is known, so a token is hidden in
  the response that issued it; JSON bodies are redacted value by value (`checks.redactor.cleanJSON`) so a hidden value can't break the document.
  Returned once with `Cache-Control: no-store`, never stored or logged, and kept only in the editor's state. A value a step returns before any step
  saves it is shown as it came, to the person who sent the request. Assistants never see bodies: MCP's `test_workflow` returns outcomes only.
- **Abuse.** Up to 10 steps and 60 seconds a run; steps that write need a verified address and run at most every 5 minutes (1 with `repeat_safe`). `POST
  /monitors/test-workflow` (requests on demand) is session-only, needs a verified address, and has a per-IP limit and 60 runs an hour per
  organization, and stops after 25 seconds.
- **Deletion.** Deleting the monitor deletes its steps and secrets at once, not when the row is purged 30 days later.
- **Over MCP** (`create_workflow`, `test_workflow`; `internal/mcpserver/workflows.go`). An assistant never handles a secret value: it names the secrets,
  they are stored as not entered, and the workflow stays paused (resuming is refused) until a person enters them in the app. A step's credentials must be
  a placeholder, never a literal. `create_workflow` is destructive (Claude asks first), and `test_workflow` refuses drafts that write or use secrets, so
  text an assistant reads can't make HawkEye send changing requests on demand; it shares the app's hourly test budget. Residual: an assistant can still
  put a literal key in a header value or body; the tool descriptions say not to, and the security log records who created the workflow and how.

## Sign in with Google, GitHub and X

An addition to email and password (`internal/socialauth`, `internal/auth/social.go`; `docs/api.md#sign-in-with-google-github-and-x`).

- **Flow:** authorization code with PKCE (S256). The state is 256 random bits, stored hashed, single use, 10 minutes, and must match the
  `hawkeye_social_state` cookie (HttpOnly, SameSite=Lax), so a callback link sent to someone else can't sign them in to the sender's account (login
  CSRF). Google's nonce is checked in the ID token, which is read straight from Google's token endpoint over TLS (issuer, audience, expiry checked).
  `next` must be a relative path inside the app (no open redirect). Provider errors are never shown or logged as-is.
- **Least data:** scopes `openid email`, `user:email`, and X's `users.read tweet.read users.email` (X requires `tweet.read` to read the
  signed-in account; HawkEye never reads posts). Kept: provider, account ID, the address it gave, dates. Provider tokens are dropped after
  sign-in. The two-factor challenge rides in the URL fragment, which isn't sent to servers or in a Referer.
- **Matching:** by provider and account ID, never by email (GitHub's numeric ID, not the renamable login; X's ID, not the @username). Email is used only to connect a new
  identity, and only an address the provider vouches for (Google's `email_verified`; GitHub's primary, verified address; X's `confirmed_email`).
- **Account pre-hijacking:** connecting to an account whose address was never verified first removes its password, two-factor, sessions, recovery
  codes, API keys and connected apps (`wipeUnverified`), and the log records it. Someone who registers a victim's address in advance therefore loses
  access the moment the real owner signs in with a provider.
- **Two-factor is never skipped:** after a provider, an account with it on gets the same challenge as after a password, and an organization's
  requirement applies as before.
- **Sensitive actions without a password** (two-factor setup or removal, account deletion, a first password) need a confirmation through a
  connected provider in the same session within 10 minutes (`sessions.confirmed_at`). The last way to sign in can't be removed.
- **Notice:** connecting or disconnecting a provider emails the account's address and is in the security log.
- **Kill switch:** `DISABLE_SOCIAL_SIGN_IN=true`. Accounts with only a provider then get in with "Forgot password" (it also verifies the address).

## Two-factor sign-in

- **Optional for each person; an owner may require it for their organization** (off by default). TOTP (RFC 6238: SHA-1, 30 s, 6 digits, one step
  of clock skew either way), tested against the RFC's vectors.
- **Secrets** are sealed with `SECRETS_ENCRYPTION_KEY`, bound to the user. Setting it up asks for the password again, and the new secret is kept
  aside until a correct code proves the app works.
- **Codes work once** (`users.totp_last_step`), so an intercepted code can't be replayed, even within its 30 seconds.
- **The step after the password** holds no session: only a random challenge (hashed in the database) that lasts 10 minutes and allows 5 wrong codes,
  on top of per-IP limits on both steps and the per-account login ceiling. A wrong password still gives the same answer as before.
- **Recovery codes:** 10, 80 random bits each, stored as SHA-256, single use. Using one, making new ones, and turning two-factor sign-in on or off
  all email the person.
- **Turning it off** needs the password and a current code; the owner of an organization that requires it can't.
- **Requirement:** each member without it gets 7 days (from the later of the requirement and their joining); after that the organization refuses
  their session and their API keys (`apitokens.Authenticate`, so the MCP server too) until they set it up. Ownership can't be transferred to a
  member who would be shut out.
- **Password reset doesn't bypass it:** a reset ends sessions (and, by default, keys and connected apps), and the next sign-in still asks for a code.

## API keys

- **Tokens:** `hk_` plus 256 random bits; only a SHA-256 hash is stored, with a 10-character prefix for display. Shown once. Owners are emailed
  when a key is created.
- **Authority:** a key acts as one person in one organization, with that person's role read on every request; the row is deleted with the
  membership (foreign key), so leaving or removal ends a person's keys at once. `read` keys can't use unsafe methods; `write` keys also need a plan
  with API writes, checked on every write, not only at creation. `deploy` keys (owner-created, meant to sit in a customer's CI) can only start and
  finish deploys and run the check after one (`deployRoutes`): no reads, no other writes, no MCP. A leaked deploy key can quiet alerts for at most
  2 hours at a time (rate-limited, in the security log) and trigger checks, which share a per-organization hourly budget; it can't reveal data.
- **Reach:** keys work only on routes registered through `tokenGroup`. Account, password, billing changes, team and invitations, ownership
  transfer, alert recipients and key management are session-only, so a leaked key can't be turned into account takeover or silence alerts.
  `TestEveryRouteIsClassifiedForAPIKeys` fails when a route is added without being classified.
- **No cookie fallback, CSRF:** a request carrying an `Authorization` header authenticates with the key alone; session-only routes refuse it
  (`SESSION_REQUIRED`) instead of falling back to any cookie that came along. That is why requests with a key can skip the CSRF check on routes
  open to keys: a browser never attaches that header across sites, and there is no CORS policy that would let a page set it.
- **Lifetime:** 90 days by default, at most a year ahead, or no expiry when the person explicitly chooses it. A password reset revokes all of the
  person's keys and connected apps unless they choose to keep them; a password change while signed in does not.
- **Abuse:** 25 live keys per organization; 120 requests and 30 writes a minute per key (shared limiter), on top of per-IP limits; `DISABLE_API_KEYS`
  turns all keys off without affecting sessions (`docs/operations.md#api-key-abuse`).

## OAuth

- **Narrow by design:** one resource (the MCP server), the authorization code grant with **PKCE S256 required**, rotating refresh tokens,
  revocation. No implicit grant, no passwords at the token endpoint, no dynamic client registration: clients are registered by an operator.
- **Redirects:** exact match against the client's registered URIs; an unknown client or unregistered redirect is shown as an error and never
  followed. Responses carry `iss` (RFC 9207), and the request's `state` is passed back untouched.
- **Consent** is a signed-in page in the app (CSRF-protected API), asks for a fresh two-factor code from people who use it, and emails the person.
  The consent page can't be framed (`frame-ancestors 'none'`).
- **Codes** are hashed, single-use and a minute long, bound to the client, redirect URI, PKCE challenge and resource; reuse revokes what the code
  issued. **Refresh tokens** are hashed and rotate; reuse revokes the connection. Client secrets are hashed.
- **Access tokens** are API tokens (hashed, an hour long) that only `/mcp` accepts, with the same per-person, per-organization authority,
  two-factor requirement and budgets as API keys, so an assistant's token can't be replayed against the wider REST API. Revoking a connection,
  resetting a forgotten password (unless the person keeps them), removing the member, or `DISABLE_API_KEYS` ends them at once.

## MCP server

- **Same authentication as the API:** `/mcp` takes API keys only (a session cookie is not accepted), through the same code as the REST API
  (`keyPrincipal`): expired, revoked and unknown keys are refused, the per-key budgets apply, and `DISABLE_API_KEYS` turns it off.
- **Same authority as the API:** every tool acts as the key's person in the key's organization, with their current role. Writes need a write key,
  a plan with API writes (except creating monitors, open to write keys on every plan within the plan's limits, as on REST), and the owner role where
  the REST route needs it; `TestToolsRefuseWhatTheAPIRefuses` compares every write tool with
  its REST route for each kind of key. Tool writes share the key's write budget with REST writes. No tool reaches account, billing, team, alert
  destination or key settings.
- **Origins:** a request with an `Origin` header is refused unless it comes from Claude's web apps (DNS-rebinding and cross-site guard); the key is
  still required.
- **Output:** small structured results; never monitor credentials, headers, request bodies or response bodies. Names, incident summaries and
  update messages are returned as data fields, and the server's instructions tell clients they are data, not instructions (prompt injection from
  a monitored site or a team member's text). Tool descriptions say what a tool does and never tell the model how to behave otherwise.
- **Confirmation:** posting and deleting incident updates and deleting maintenance windows are marked destructive, so Claude asks before running
  them. That is a request to the client: other clients may not ask, which is why the description of `post_incident_update` says it is public.
- **No conversation data:** the server stores nothing about the conversation; logs and metrics record the tool, outcome and duration only.
- **Imports through an assistant:** no MCP tool takes another service's key; `start_import` returns HawkEye's import page, where the key is
  pasted (the import endpoints are session-only). `get_import_preview` and `apply_import` never return check credentials, webhook or chat
  addresses, or webhook signing secrets (tests check the fixture password and the result shape), and a missing answer is refused rather than
  defaulted. `apply_import` needs a write key and a verified address; owner-only items are refused per item as on the page.

## Failure snapshots

When an outage is confirmed, the incident keeps what the confirming check saw (`incident_snapshots`, `docs/plan-failure-snapshots.md`), and the
monitor keeps each location's last good response to compare with (`monitor_last_good`). Both are `checks.ResponseFacts`:

- **Headers: an allowlist, never a denylist** (`checks.snapshotHeaders`): `Server`, cache and CDN headers, `Content-Type`, `Location` (reduced to
  scheme, host and path), `WWW-Authenticate` (scheme only), rate-limit headers and a few request IDs. Values are cut to 200 characters, at most 20
  headers. `TestHeaderAllowlistHasNoSecrets` fails if a cookie, auth, token, key, session or CSRF header is ever added.
- **Addresses:** the final URL without credentials, query or fragment, and the server IP the client connected to (it already passed the address
  policy). Multi-step checks pass every fact through the run's redactor, so saved values and secrets are `[hidden]`.
- **The body excerpt is opt-in** (`monitors.capture_failure_body`, off by default; turning it on or off is in the security log through the
  monitor's changed fields). Only a failed check that got a response keeps one: at most 4 KB of UTF-8 text (binary bodies are dropped), with the
  monitor's credentials (the basic authentication password also base64-encoded with the user name, as sent), custom header values, request body
  and each string in a JSON body replaced by `[hidden]` (and a workflow's secrets and saved values), hidden before the 4 KB cut so one crossing it is
  caught, with a leftover start of a secret dropped, sealed with the secrets box
  bound to the incident (`incidents.ExcerptContext`), cleared by retention 30 days after the incident resolves. Successful checks read no more of
  the body than before.
- **Where the excerpt can go:** only `GET /incidents/:id/snapshot/body`, which is session-only (API keys and connected apps get `SESSION_REQUIRED`)
  and `Cache-Control: no-store`, rendered by the app as text. It is never selected by the dispatcher (alerts, webhooks, PagerDuty), MCP
  (`get_incident` returns the snapshot without it), reports, status pages or AI drafts. Tests: `TestOutageAlertsCarryTheSnapshotButNeverTheExcerpt`,
  `TestSnapshotsAreTheOrganizationsAndTheBodyIsForPeopleInTheApp`, `TestMCPGetIncidentHasTheSnapshotButNotTheBody`,
  `TestTheBodyExcerptIsOptInSealedAndHidesTheKey`, `TestSnapshotExcerptsAreClearedAfterThirtyDays`.
- **Text from the monitored site** (header values, the excerpt) is shown as plain text: quoted and escaped in emails, cut to 240 characters a line
  in chat, React text in the app (`TestSnapshotHeaderValuesAreEscapedInTheEmail`, `FailureSnapshot.test.tsx`).

## Feature waitlists (public sign-up form)

- **Anyone can type any address**, so an address entered while signed out only counts once its owner confirms it from an emailed single-use link (48 h, only a SHA-256 hash stored). Signed-in people with a verified address are added at once; typing a different address still needs confirming.
- **No mail-bombing or enumeration.** Confirmation emails share the per-address email budget used by other auth emails; over it, nothing is sent. The answer is always `check_email`, whether the address was new, pending, already confirmed or over budget, and a filled-in spam trap (`company`) is answered the same and dropped. Per-IP limit: the shared limit plus 20 an hour.
- **Links ask first.** The confirm and leave pages act only on a button press, so mail scanners that open links can't sign anyone up or off.
- **Minimal data, limited use.** Feature, address, optional user id, timestamps. Used only to announce that feature; every email carries a removal link (`remove_token`, a random UUID); account deletion and export cover it; unconfirmed rows are deleted by the hourly clean-up.

## Staff page (`/admin`)

Staff means a signed-in session (never an API key or OAuth token), a verified email address listed in `ADMINS`, and two-factor sign-in turned on
with this session signed in since then (`auth.SignedInWithTwoFactor`: a password-only session from before keeps working elsewhere, not here),
checked again on every request (`requireStaff`). Anyone else, including a listed person without two-factor, gets exactly the 404 of an unknown
path, byte for byte: the staff routes are registered outside the `/api/v1` group with the staff check before CSRF, so no CSRF cookie, `Vary`
header or CSRF error gives them away, and Caddy serves `/admin` with HTTP 404, so neither the API nor the page tells a stranger it exists. The page shows feedback on AI analyses with the facts each analysis was given (which can include step names customers chose and text
from monitored sites), service counts and waitlist counts. It never shows monitor names, monitor addresses, organization names (only the first 8
characters of an ID), waitlist email addresses, or anything from an import but its reason codes and counts. Its one action, announcing a feature's launch, needs the recipient count from the preview, can
run once per feature, and is recorded in the staff member's security log.

## Imports from other services

- **An UptimeRobot key** (`POST /imports/uptimerobot`) must be read-only: before reading, HawkEye asks UptimeRobot to change a monitor that
  can't exist, and refuses a key that isn't told "no write rights". The key is used for the reads in that one request and dropped; it is never
  stored, logged, sent to analytics or returned (a test sends keys and checks the log and every response). The endpoints are session-only, so a
  key is only typed on a HawkEye page, and previews are limited to 10 an hour per organization across both services, so the endpoints can't hammer either.
- **A Checkly key** (`POST /imports/checkly`) may be able to make changes, because Checkly offers read-only keys only on paid plans. HawkEye sends only
  GET requests with it, handles it like the UptimeRobot key (used in the one request and dropped), and tells the person to delete it afterward.
- **Requests go only to the service's own API** (`https://api.uptimerobot.com/v3`, `https://api.checklyhq.com`). UptimeRobot's
  next-page links pointing anywhere else are refused; Checkly's pages are asked for by number, so no address from it is followed.
- **Checkly scripts are dropped while reading**: never stored, logged or shown. Locked variables and basic auth passwords arrive in plain text from its
  API, so they are treated as credentials (next line).
- **Credentials an import moves** (monitor passwords and tokens, webhook and chat URLs) are never in the preview. They are sealed with
  `SECRETS_ENCRYPTION_KEY`, bound to the import's ID, and cleared when the import is applied or, if it never is, by retention a day after the 24-hour preview
  expires (so at most about two days); once applied they are
  stored like any typed in. Retention clears a preview's details a day after it expires and keeps only the counts (reason codes and numbers)
  for 13 months.

## Security log

`internal/audit`, table `audit_events` (migration `000037`). Two logs: an **organization's** (changes to monitors, status pages, maintenance windows,
incident updates, alert destinations, API keys, connected apps, the team, the two-factor requirement, the subscription) read by its owner at
`GET /api/v1/security-log`, and an **account's** (sign-up, sign-ins and failed sign-ins, sign-out, password change and reset, email verification,
two-factor on and off, new recovery codes, data export) read by that person at `GET /api/v1/account/security-log` and included in their data export.
Every plan; 365 days (`audit.Retention`, purged by the retention job).

- **Who, with what, from where.** Each event names the actor (a signed-in person, an API key for its person, a connected app for its person, someone
  not signed in, or HawkEye itself), copies the actor's email and the key's or app's name, and records the IP address (as `c.RealIP()`, so it follows
  `TRUST_FORWARDED_FOR`), user agent and request id. Changes made through the MCP server are recorded by the tools themselves, marked `via: mcp`.
- **No secrets.** Details hold a few facts (scope, expiry, the names of the settings an update sent, an incident update's first 200 characters), never
  values of settings, credentials, tokens or request bodies. Alert destinations are named by their masked label, never their URL.
- **Not a user-enumeration oracle.** A failed sign-in is recorded only for an account that exists, in that account's own log; the typed address of a
  failed sign-in for nobody is not stored. Failed attempts are bounded by the per-account sign-in limit, so they can't flood someone's log.
- **Append-only.** A trigger refuses `UPDATE` on the table; rows go only by retention or with their organization or account. This guards against bugs
  and app-level tampering, not against someone with database superuser access. The actor is copied, not a foreign key, so a former member's actions
  stay attributable.
- **Read access.** The organization's log is owner-only and **session-only**: an API key can't read it, so a leaked key can't learn what was noticed.
- **Best effort, watched.** Events are written after the change succeeds, outside its transaction, with a context that survives the request ending. A
  failed write is logged and counted (`hawkeye_audit_writes_total{outcome="error"}`, alert `HawkEyeSecurityLogWritesFailing`) and never fails the
  request. A crash between the change and the write can lose that one event.
- **Not recorded:** reads; tag changes; report branding; a connected app revoking its own token at `/oauth/revoke` (the disconnect from HawkEye's
  page is recorded); and events with no person or organization behind them (scheduled jobs such as API key expiry).

## Private locations (agents in customers' networks)

A private location is an agent the customer runs inside their own network (`cmd/agent`, `docs/plan-private-locations.md`). It connects out to
HawkEye over HTTPS, claims its location's check jobs and reports the results. HawkEye never connects in.

- **An agent key does one thing.** Keys (`hka_…`, `internal/privatelocations`) are stored only as SHA-256 hashes, at most two are live per
  location (for rotation), and they expire only on a date the owner sets. A key works only on `/api/v1/agent` (claim, results, config), outside
  the session, CSRF and API-key middleware, and only for its own location: it can't list monitors, read results or reach another location.
  Revoking it, or deleting the location, stops the agent at its next request. Each location's requests are rate limited in memory, and bodies are
  capped at 1 MiB. An expired key is recorded in the security log (`agent_key.expired`), as is a change in the address an agent connects from.
- **Where the network rules live.** Checks from our servers keep the `safehttp` rules ([SSRF controls](#ssrf-controls-phase-4)). A monitor that
  runs only from private locations may name private addresses, internal names and any port, because the agent, not our servers, makes the
  connection. A monitor never mixes regions and private locations, and moving one back to HawkEye's regions validates it again
  (`internal/monitors/private.go`). On the agent, `agent.Rules` decides: cloud metadata addresses are always refused, loopback only when listed,
  and `HAWKEYE_AGENT_ALLOW` / `HAWKEYE_AGENT_DENY` narrow the rest. The rules run on the customer's machine, out of HawkEye's reach, so a
  compromised HawkEye cannot widen them. The agent warns at start when no allowlist is set, and the docs recommend one.
- **Which secrets travel.** A claimed job carries the loaded check (`checkspec.Spec`), including the monitor's decrypted credentials, over
  HTTPS to an agent of a location the monitor runs from, and to no other. The agent refuses a plain `http://` server address unless
  `HAWKEYE_AGENT_ALLOW_HTTP=1` (for local testing).
- **Results are untrusted input.** A result is accepted only while the location still holds the job's lease, every field is bounded, and it is
  recorded through the same code as our own workers' (`worker.Finish`). A customer can at most fake results for their own monitors.
- **No shared caches across customers.** The agent runs its own check engine, so results it shares (TCP per `IP:port`) stay on that machine;
  the worker's shared TCP results never include an agent's.
- **Release.** The image and binaries are built by CI on `agent-v*` tags and signed with cosign (keyless, GitHub's identity), and the docs show
  how to verify them. The agent never updates itself. The Terms ("Agent software") promise to address its security vulnerabilities, publish
  updates and notify affected customers of material ones: staff send a notice from the staff page to the owners of organizations with an
  outdated agent (`docs/operations.md`, "Private location agents").

## Known gaps

- Console email provider (development) logs verification/reset links; it is refused in production.
- `SESSION_SECRET` is validated but not used for signing (sessions are random DB-backed tokens); reserved.
- Refunds/disputes are surfaced as alerts only; handled manually.

## Free SSL checker (public, outbound)

`POST /api/v1/tools/ssl-check` connects to a host an anonymous visitor names, so it is built as a poor tool for abuse (`internal/sslcheck`): host names only (IP addresses, ports other than 443, private-network suffixes and credentials are refused before any network access); the connection goes through `safehttp.NewDialer`, the same destination policy as monitor checks (the name is resolved by us, every answer must be public, the validated address is dialed, so DNS rebinding and mixed records do not help); the TLS handshake is read and the connection closed, with no HTTP request and nothing returned from the host except facts about its certificate; an 8 s deadline; 8 concurrent checks; each host can be checked 5 times per 10 minutes (so the tool cannot be pointed repeatedly at one server) with a 60 s result cache; per-IP limits of 10/minute and 40/hour shared across API processes. A POST, so a page or crawler cannot trigger it, and it needs the CSRF token. The handshake verifies the certificate as a browser would (system trust store, the name asked about) and negotiates TLS 1.2 or newer; verification is never turned off. A certificate that does not verify (expired, self-signed, wrong name, unknown authority) fails the handshake, the chain the server presented comes back with that error, and the checker explains it (a test fails if `InsecureSkipVerify` or a TLS version below 1.2 appears in `internal/sslcheck/sslcheck.go`). The consequences: no protocol or cipher is shown for a certificate that does not verify, and a server that only supports TLS 1.1 or older is reported as unable to complete a secure connection. Tests: `internal/sslcheck`, `internal/httpapi/tools_integration_test.go`, and `SSLCHECK_LIVE=1` against badssl.com (run it on Linux). See `docs/security-review.md` item 12 for what is not covered.

### Website status checker ("is it down?")

`POST /api/v1/tools/site-check` (`internal/sitecheck`) has the same protections plus the ones an HTTP request needs. It reuses the monitoring engine's `checks.Checker`, so every connection and every redirect hop goes through `safehttp` (public addresses only, ports 80 and 443, at most 5 redirects, no credentials in redirects). The visitor's input is reduced to a host (`internal/publichost`, shared with the SSL checker); the request is always `GET /` with no custom headers or body, so a pasted link containing a token is never sent and the tool cannot trigger an action on a site; the response body is read only to drain it, never returned or stored; the report holds the status code, timing, the final address without its query, and a verdict. A bare domain is tried over https, then over http only if https could not connect or negotiate TLS. The User-Agent is `HawkEye-StatusChecker/1.0 (+https://hawkeye.observer/tools/is-website-down)` so site owners can identify and block it. The shared limits live in `internal/toolguard` (concurrency 8, 5 fresh checks per host per 10 minutes, 30 s cache) and each tool has its own per-IP budget (10/minute, 40/hour). Tests: `internal/sitecheck`, `internal/toolguard`, `internal/httpapi/tools_integration_test.go`, `SITECHECK_LIVE=1` (on Linux).

### DNS lookup (public, outbound to public resolvers)

`POST /api/v1/tools/dns-lookup` (`internal/dnslookup`) shows an anonymous visitor the records of a name. Unlike a DNS monitor, it shows the answers, so
the rule that protects monitors (never show what this server's resolver says, because it could answer from a view of our own network) is kept by
never asking that resolver: every query goes to Cloudflare's public resolver over DNS-over-HTTPS (RFC 8484, a fixed URL), then to Google Public DNS
when Cloudflare does not answer. Those resolvers see only what anyone on the internet sees, so a private address in an answer is public information:
it is shown, marked "private address", and nothing connects to it or to any other address in the answers. Names pass `publichost.ParseDNSName` (no IP
addresses, single labels or private-network suffixes) and are queried fully qualified. The limits are the other tools' (`internal/toolguard`:
8 lookups at once, 5 fresh lookups per name per 10 minutes, a 30 s cache, an 8 s deadline; per IP 10/minute and 40/hour), each lookup is 8 small
queries, and responses are capped (64 KiB, 50 records per type, 1,024 characters per value, control characters replaced). The resolvers receive the
name and our server's address, nothing about the visitor; the privacy policy says so. Tests: `internal/dnslookup`, `internal/httpapi/tools_integration_test.go`,
`DNSLOOKUP_LIVE=1`.

### Email check (public, outbound to public resolvers)

`POST /api/v1/tools/email-check` (`internal/emailcheck`) reads a domain's SPF and DMARC records for the website security report. It makes two TXT
queries, for the registered domain and for `_dmarc.` under it, through the DNS lookup's client, so it connects only to those two fixed public
resolvers and never to the domain asked about. Records are read in full (up to the 64 KiB response cap) to judge them, and one shortened to 400
characters is returned. Nothing is stored; the domain is logged only at debug level. Limits as for the DNS lookup (`internal/toolguard`: 8 at once,
5 fresh checks per domain per 10 minutes, a 30 s cache, an 8 s deadline; per IP 10/minute and 40/hour). Tests: `internal/emailcheck`,
`internal/httpapi/tools_integration_test.go`.

### Domain expiry checker (public, outbound to registries)

`POST /api/v1/tools/domain-check` (`internal/domaincheck`) reads a registration from the domain's registry with the clients the worker's expiry
job uses (`internal/domains`): RDAP through a `safehttp` client (registry addresses come from IANA's bootstrap file and redirects, so every
address must be public), and WHOIS on port 43 to public addresses only, for the expiry date where RDAP has none. The visitor names only the
domain: input passes `publichost.Parse`, is reduced to the registrable domain, and names under a non-ICANN suffix (`github.io`) are refused.

- **No contact details.** Only the registrar's name, the dates, status codes, name servers and DNSSEC are read from a record
  (`domains.Registration`); registrant, admin and technical contacts are never kept, even where a registry publishes them. A test fails if one is.
- **Customers share the registries.** The API and the worker run on one server, so a registry that rate-limits this tool's address would delay
  customers' expiry warnings. Besides the shared limits (4 lookups at once, 5 fresh lookups per domain per 10 minutes, a 10-minute cache, a 25 s
  deadline; per IP 10/minute and 40/hour), each top-level domain gets 20 fresh lookups per minute from the tool, whoever asks (`REGISTRY_BUSY`).
- Registries receive the domain name and our server's address, as for the expiry job; the privacy policy says so.

Tests: `internal/domaincheck`, `internal/domains/lookup_test.go`, `internal/httpapi/tools_integration_test.go`, `DOMAINCHECK_LIVE=1`.

### Security headers checker (public, outbound)

`POST /api/v1/tools/header-check` (`internal/headercheck`) has the website checker's protections: input reduced to a host (`internal/publichost`),
every connection and redirect hop through a `safehttp` client (public addresses only, ports 80 and 443, at most 5 redirects, no credentials in
redirects), always `GET /` with no custom headers or body, so a pasted link with a token is never sent. It makes at most three requests: https (the
redirects followed), plain http if https could not connect or negotiate TLS, and `http://host/` without following redirects, to see whether it
redirects to https. The body is never read (the response is closed unread); the report holds the status, the final address without its query, and
the response headers, with every `Set-Cookie` value replaced by `name=(value hidden)` and cookies reduced to their names and flags, so a session
cookie a site sets is never returned or kept. Values are cut at 400 characters, at most 60 headers and 20 cookies. The User-Agent is
`HawkEye-SecurityHeaders/1.0 (+https://hawkeye.observer/tools/security-headers-checker)`. Limits as for the website checker (`internal/toolguard`:
8 at once, 5 fresh checks per host per 10 minutes, a 30 s cache, an 18 s deadline; per IP 10/minute and 40/hour). Tests: `internal/headercheck`,
`internal/httpapi/tools_integration_test.go`, `HEADERCHECK_LIVE=1`.

### Website audit (public, no endpoint of its own)

`/tools/website-audit` runs in the browser: it calls the five free tool endpoints above (`site-check`, `ssl-check`, `domain-check`,
`dns-lookup`, `header-check`) at once with the same input, and sums up each answer in a line (`web/src/tools/audit.ts`). It adds no server code,
so each request goes through that tool's parsing, `safehttp` client, per-IP and per-host limits and cache, and an audit costs one request of each
tool's budget. The checker pages accept `?host=` only to fill in their field; a link never starts a check by itself. The home page's "Check my site"
runs the same audit, only when the visitor presses it, with the same limits; the site isn't stored or sent to analytics. The signed-in
`/monitors/setup?domain=…` does look its domain up when opened: it needs a session, has the limits of `POST /api/v1/monitors/suggestions`, and adds
nothing without a click.

### Website security report (public, in the browser)

`/tools/security-report` calls `ssl-check`, `header-check`, `domain-check` and `email-check` at once with the same input and orders what they found
(`web/src/tools/securityReport.ts`), so each request has that tool's protections and limits, and a report costs one of each. It only requests the
home page and reads public records; it never probes for files, ports or weaknesses, which would need proof that the visitor owns the site. The
site isn't stored, isn't sent to analytics and isn't attached to a waitlist sign-up made from the page.

### Set up from a domain (signed in, outbound)

`POST /api/v1/monitors/suggestions` (`internal/discovery`, also MCP `suggest_monitors`) needs a signed-in session or API key, and sends up to about a dozen requests to the named site and its `api.` subdomain, so it has the website checker's protections and more: like that checker it sends every request through the monitoring engine's `checks.Checker`, so through `safehttp` (public addresses only, ports 80 and 443, every redirect revalidated); only `GET` to fixed paths (`/`, a random path that detects sites answering every path, `/readyz`, `/healthz`, `/health`, `/api/health`), whatever the input contained; no custom headers or body; response bodies are drained by the checker (at most 64 KB) and never read, returned or stored, and an endpoint is judged by its status and content type alone; one MX lookup through the system resolver. The User-Agent is `HawkEye-Setup/1.0 (+https://hawkeye.observer/docs/getting-started)`. Limits: `internal/toolguard` (4 concurrent, 5 fresh lookups per host per 10 minutes, 60 s cache, 15 s deadline), 10/minute per IP and 30/hour per organization (shared with MCP). The cached report is shared across organizations, so the per-organization `already_monitored` flags are added to a copy. Nothing is created: the person picks, and each monitor is created through `POST /monitors` with its usual validation and plan limits. The domain is not stored. Tests: `internal/discovery`, `internal/httpapi/setup_integration_test.go`.

## AI incident analysis (outbound to Anthropic)

`internal/incidentanalysis` (migration `000059`) sends a confirmed outage's failure snapshot to Anthropic's API (`claude-haiku-5-5`) from the worker
and stores the answer. Gates: a server key (`ANTHROPIC_API_KEY`) and `AI_ANALYSIS_ENABLED` not `false`; the owner's opt-in
(`organizations.ai_analysis_enabled`, off by default, changes recorded in the security log); the plan's monthly allowance
(`plans.max_ai_analyses`, counted in `ai_analysis_usage` under a per-organization advisory lock when each run starts, so a downgrade or a used-up
month stops it at once); and at most 30 runs an hour per organization. Runs are queued in the incident's transaction (not for a flapping monitor's
suppressed outages) or asked for in the app (session only, any member: API keys and MCP can read analyses but never spend them). What is sent is
assembled in one place (`FactsFrom`) and excludes the monitor's name and address, the final URL and server address (a change of either is sent
only as "moved"), Location header values, request headers and body, credentials, workflow secrets and saved values, assertion values (only their
kinds) and the body excerpt. Since 2026-12-05 it also sends **related outages** (`RelatedFrom`): for each group of the organization's other
monitors that failed within 30 minutes and share something with this one, what they share in fixed words ("the same server address (hidden)",
"Cloudflare, their CDN or host, which answered 502 for each of them"), how many there are, how many are still offline, and how far apart they
started. Never their names, addresses, domains or networks: the server, network and domain are only said to be shared. A CDN or host is named, as
a public company (`TestRelatedOutagesAreDescribedWithoutAddressesOrNames`, `TestTheAnalysisIsToldAboutRelatedOutages`). Since 2026-12-05 it also
sends a **recent change** (`RecentChangeFrom`): when a deploy or maintenance window covering the monitor ended in the hour before the outage, its
kind (`deploy` or `maintenance`), how many minutes before it ended, and how (`finished`, `timed_out` or `as_scheduled`). Never its name or note,
which can hold a commit SHA, version or pipeline URL (`TestTheRecentChangeIsSentWithoutItsNameOrNote`,
`TestTheAnalysisIsToldAboutADeployJustBeforeTheOutage`). And a **DNS change** (`DNSChangeFrom`): when one of the organization's DNS monitors saw a
record of the outage's registrable domain change in the 24 hours before (or the change was still open), its record type, how many minutes before it
was detected, and its status then (`open`, `accepted` or `reverted`). Never the host name or the before and after values, which are addresses or
host names (`TestTheDNSChangeIsSentWithoutItsHostOrValues`, `TestTheAnalysisIsToldAboutADNSChangeOfTheSameDomain`). And the monitor's own **history** (`HistoryFrom`): how many outages it had in the 7 and 30
days before this one, how many hours ago the last started, and the categories of up to 3 earlier analyses, values from the fixed list. Never the
text of an earlier analysis (`TestTheAnalysisIsToldAboutTheMonitorsOwnHistory`). Header values, summaries and step names come from the monitored site or the customer, so they are sent as JSON inside a
`<failure>` block that the system prompt says is data; the answer is a structured output (fixed fields, a category from a fixed list), cleaned and
length-capped, and only ever rendered as text. The worst a prompt injection can do is a wrong analysis, which is labeled "AI analysis · may be
wrong" everywhere it appears. Prompts and answers are never logged (only the incident ID, status and token counts). Tests:
`internal/incidentanalysis`, `internal/httpapi/ai_analysis_integration_test.go`.

## AI-drafted incident updates (outbound to Anthropic)

`POST /api/v1/incidents/:id/updates/draft` (`internal/incidentdraft`) sends incident details to Anthropic's API (`claude-haiku-5-5`) and returns a draft.
Gates, each checked on every draft: a server key (`ANTHROPIC_API_KEY`; without it the feature is off), the plan (`plans.ai_drafts_enabled`, Pro and
Agency), the owner's opt-in (`organizations.ai_drafts_enabled`, off by default, changes recorded in the security log), the owner role, and a session
(API keys and MCP are refused, so a leaked key can't spend model calls). Budgets: per IP, and 60 drafts an hour per organization. What is sent is
assembled in one place (`draftFacts` in `internal/httpapi/handlers_ai_drafts.go`) and excludes the monitored address, request headers, bodies,
credentials and response content; of an AI incident analysis it takes only the category, as a fixed phrase (`incidentdraft.CauseKind`), never the
analysis's own text, which a model wrote from data the monitored site controls. Monitor names, earlier updates and failure summaries are untrusted text, so they are sent as JSON inside an
`<incident>` block that the system prompt says is data, not instructions; the worst a prompt injection can do is a bad draft, which the owner
reads before posting (nothing is posted automatically). Drafts are cleaned and capped at 700 characters. The key is a secret like
`SECRETS_ENCRYPTION_KEY` (`deploy/env.manifest`, optional). Tests: `internal/incidentdraft`, `internal/httpapi/ai_drafts_integration_test.go`.

## DNS monitors (outbound lookups)

A DNS monitor (`internal/checks/dns.go`) sends no traffic to the customer's host: it asks the worker's own resolver for one record. The risk is learning what exists on HawkEye's network, so:

- Host names pass `publichost.ParseDNSName`: no IP addresses, single labels or private-network suffixes, and the last label may not contain an underscore, which keeps out container network names. This is input hygiene; the next two rules are the control.
- Lookups use the fully qualified name (a trailing dot), so the resolver's search domains can never turn a customer's name into an internal one.
- An `A` or `AAAA` answer that is not public fails the check as `blocked`, the same result a website gets, and an expected value must itself be a public address. A private answer therefore cannot be confirmed by guessing it.
- Answers are never stored, logged or shown: summaries name only the customer's own expected value, so a monitor cannot be used to read records out of a zone.

`MX`, `NS` and `TXT` answers are not filtered, because nothing connects to them. Tests: `internal/checks/dns_test.go`, `internal/publichost/publichost_test.go`, `internal/monitors/dns_integration_test.go`.

## TCP port monitors

A TCP port monitor checks that `host:port` accepts a connection (`internal/checks/tcp.go`). Website checks reach ports 80 and 443 only
(`safehttp.IsAllowedPort`), and TCP monitors do not widen that rule: they use their own allowlist. Without care, a TCP monitor would turn
HawkEye into a port scanner aimed at third parties, so these controls apply:

- **Paid plans only** (`plans.tcp_enabled`, Pro and Agency) **and a verified email address**, through the API and the MCP tools alike. Free
  accounts are the cheapest to create in bulk. TCP monitors count toward the ordinary monitor limit.
- **A fixed allowlist of 32 ports** in one place (`checks.TCPPorts`): 21, 22, 110, 143, 465, 587, 990, 993, 995, 1433, 1883, 2083, 2087, 2096,
  3000, 3306, 3389, 4200, 5000, 5432, 5672, 6379, 6443, 8000, 8080, 8081, 8443, 8883, 9200, 25565, 27015, 27017. Adding one is a reviewed
  change. 23, 25 (spam listing), 139, 445, 2375 and 11211 are never allowed (`TestTCPPortsNeverIncludesBlocked`). Choosing 3389 shows a warning.
- **Connect only.** The check opens a connection and closes it: no bytes are sent and nothing is read or stored (`TestTCPConnects`).
- **The same destination rules as websites.** The host is resolved once (IPv4 only in v1; IPv6 literals are refused at save), every answer
  must be public, and the validated address is dialed through `safehttp.NewDialer` with the TCP allowlist as its port rule, so the socket-level
  check applies too (`TestTCPMixedPublicPrivateAnswersBlocked`, `TestTCPPortOffListBlocked`).
- **HawkEye's own servers are refused** (`CHECK_DENY_OWN`, set by every release, plus any extra `CHECK_DENY_ADDRESSES`; `TestTCPDeniedOwnAddressBlocked`).
- **One connection per destination.** Within 10 seconds (5 for monitors checked every 15 seconds, which no plan allows yet), every check of the same `IP:port` on a worker shares one connection's result, so many
  monitors on one address (Cloudflare, shared hosting) never multiply into a flood. A re-check (after a failure or a recovery) always dials again.
- **Only the worker opens TCP connections.** The API process (deploy checks) never does: `runcheck` returns `ErrWorkerOnly`, and deploy
  checks list TCP monitors as "checked on schedule only".
- **The worker firewall enforces the list too**: `deploy/egress-filter.sh` allows TCP to the public internet only on 80, 443 and the allowlist
  (`TestEgressScriptPortsMatchAllowlist`), plus WHOIS (43) and SMTP submission for HawkEye's own use, never 25. `scripts/verify-egress.sh`
  proves 2375 and 11211 are dropped, and 25 too unless the provider already blocks it upstream, on every release (`scripts/egress-refresh.sh`).
- **Downgrades stop the checks at once.** The scheduler sets `plan_paused` on TCP monitors whose plan no longer includes them, closes any open
  incident without a recovery alert and resets their health; `runcheck` refuses them as a second guard. The reason
  (`incidents.stopped_reason`) is shown in the app only, never on status pages (`TestPlanStoppedReasonIsForTheTeamOnly`).

The 2026-11-05 policy also asked for a cap on distinct destinations per organization. It was dropped on 2026-11-30: the controls above
already make HawkEye a poor scanner (at most 200 connections per interval on the largest plan), and a second cap added complexity without
meaningful protection. Abuse handling: `docs/operations.md#tcp-monitor-abuse`.

## OTLP export (outbound to a customer's endpoint)

`internal/otlpexport` (migration `000077`, `docs/plan-tracing.md` step 3) sends each check of a monitor with trace context to an OpenTelemetry
endpoint the organization's owner chose. The destination is customer-supplied, so it gets the same treatment as a monitored address:

- **Where it can go.** The endpoint must be https on port 443, with no user name, password, query or fragment (`NormalizeEndpoint`). Requests go
  through `safehttp` (public addresses only, checked when connecting, so DNS rebinding can't reach a private address) and never follow redirects
  (`NewClient`), so an endpoint can't bounce the request, or its headers, somewhere else. The primary's network rules (`deploy/egress-filter.sh`)
  apply as to checks. A 10-second timeout, and at most 4 KB of the answer is read.
- **Credentials.** Up to 5 headers (an API key, usually) sealed with the secrets box under the organization's own context (`otlp_export:<id>`); the
  values are never returned, logged or put in the security log, and only the primary (`otlp_export` job, `POST /otlp-export/test`) opens them. A saved
  value is never reused for another host: changing the endpoint's host means entering it again. HawkEye's own headers (`Content-Type`, `Host`,
  `User-Agent` and the like) can't be overridden.
- **What is sent.** Built in one place (`spans.go`): the monitor's ID and name, the location, the result, the error category and summary, and per
  request the method, host, path (query string removed: the monitor's address is cut at `?` and `#` when queued, workflow steps keep only the path)
  and timings. Never headers, bodies, credentials, saved values or the query string (`TestEnqueueFollowsPlanSettingAndMonitor`,
  `TestCheckWithTraceContextIsQueuedForOTLPExport`).
- **Who controls it.** Only the owner can set, change, test or remove it (every change in the security log, with the endpoint's host); members see the
  endpoint. Pro and Agency only, checked when saving, testing, queueing and sending, so a downgrade stops it at once. Test sends are limited to 30 an
  hour per organization.
- **Abuse.** It can't be pointed at a private address or a non-https port, and the rate is bounded by the organization's own checks (at most 100
  checks per request, one request at a time per organization, 10,000 waiting). An endpoint's answer is shown to the owner only as a short, cleaned
  message (printable characters, at most 200).

## Heartbeat pings (public, inbound)

`/ping/<token>[/fail|/<exit status>]` (`internal/heartbeats`, `internal/httpapi/handlers_heartbeats.go`) is the only endpoint that records data
without a session. It is called by customers' scheduled jobs, so it sits outside `/api`, its CSRF check and its global limit, like the badges.
What protects it:

- **The token is the only authority, and all it can do is record a ping** for that one monitor. Tokens are 128 random bits (22 URL-safe
  characters, unique index), never derived from the monitor id; anything that is not 22 such characters is refused before the database is
  touched. Deleting the monitor clears the token, and "Get a new ping address" (`POST /monitors/:id/ping-token`) replaces it at once.
- **Inbound only.** A ping makes HawkEye contact nothing, so there is no SSRF surface; it cannot change settings, read data or create monitors.
- **Bounded cost.** In-memory limits per API process: about one ping a second per token (burst 30) and 20/s per IP (burst 600, as many jobs may share
  one server). Only the first 4 KiB of a POST body is read and 1,000 characters kept; user agent 200. Each ping is one short transaction, and the log keeps
  the last 100 pings per monitor.
- **Stored data.** The ping log holds the time, method, source IP, user agent and the start of the body: the customer's own data about their own
  servers, shown only to their organization, deleted with the monitor. It is never included in alerts (incident summaries are fixed sentences such as
  "The job exited with status 3"), status pages or badges.
- **No false alarms from our own outages.** The sweeper decides nothing while no API process has marked `ping_intake` recently, and gives every
  heartbeat a full period after such a gap (see `docs/api.md`, *Heartbeat monitors*).

Tests: `internal/heartbeats/heartbeats_integration_test.go`, `internal/httpapi/heartbeats_integration_test.go`.

## Status pages on customers' own domains (public, inbound)

An Agency status page can be served at a subdomain the customer owns (`internal/statuspagedomains`, `internal/httpapi/handlers_domainserving.go`,
the second site block in `deploy/Caddyfile`; design in `docs/plan-status-page-domains.md`). It is the only place HawkEye serves content, and gets
certificates, for names it does not own. What protects it:

- **Proof of control, per claim.** A name is served only after its zone holds a TXT record `_hawkeye.<name>` with that claim's random token
  (160 bits) *and* the name routes to us (a CNAME to `domains.hawkeye.observer`, or addresses that are all ours). Every claim gets a new token, so a
  record left behind from an earlier claim never verifies a new claimant. The token is not secret: it is published in the customer's DNS.
- **No squatting, no takeover.** A name may be claimed by any number of organizations while pending; only one claim can be verified at a time (a
  partial unique index on served states) and only a served name blocks others. So claiming a client's name first blocks nobody, and a customer who
  deletes a page but leaves their CNAME pointing at us cannot have the name taken over: a new claimant can't write the TXT record. Verified domains
  are re-checked daily; a record that stays wrong for 7 days stops the name being served.
- **Certificates only for verified names.** Caddy's on-demand TLS asks `GET /internal/tls/allow?domain=` before every issuance. It answers 200 only
  for a verified domain of a published page on a plan that includes custom domains; anything else gets no certificate, and the TLS handshake fails.
  Answers (including "no") are cached in memory for 30 seconds, so floods of handshakes for random names can't load the database or use up our
  Let's Encrypt limits. The path is not proxied by Caddy (not in `@backend`), lives outside `/api`, and refuses any request carrying
  `X-Forwarded-For`, so it can't be reached from the internet even if the routing changed.
- **Nothing but the status page on those names.** The customer-domain site serves `status.html` (a separate build entry with no router, sign-in,
  analytics or cookies), the two host-based reads `/api/v1/public/domain-status[/logo]` and `/assets/*`; every other path is a plain 404. So a
  customer's domain can never show HawkEye's sign-in form (no phishing look-alike), the app, the API, MCP, or another customer's page: the page is
  found from the `Host` header, never from the address. CSP allows only our own origin; HSTS is sent without `includeSubDomains` so we never set
  policy for the customer's other names; `X-Frame-Options: DENY`.
- **Downgrades and removal.** Removing a domain stops it at once (the API clears its cache); after a downgrade the claim is kept but nothing is
  served or certified until the plan includes custom domains again.
- **Lookups.** Verification is two to four DNS lookups (TXT, CNAME, addresses) with a 5-second timeout each, on the same resolver as DNS
  monitors; a lookup that gets no answer never changes an active domain. "Check now" is rate-limited per IP.

Tests: `internal/statuspagedomains/*_test.go`, `internal/httpapi/statuspagedomain_integration_test.go` (the certificate check, serving by host,
downgrades), and `scripts/smoke-domains.sh`, which CI runs on the smoke stack: a verified domain visited through Caddy gets its certificate
on first visit and serves nothing but the status page, an unverified name gets no certificate, and http redirects.

## Client view-only links (public, inbound)

`internal/clientlinks`, migration `000067`, `docs/plan-client-links.md`. A client link shows one tag's monitors to whoever holds its address, with
no login, so the token is the only thing between a client's data and the public.

- **The token:** 128 random bits (22 URL-safe characters). Only its SHA-256 hash is stored (`client_links.token_hash`), as for API keys, so a
  database leak holds no working links; the first 6 characters are kept as a hint. The address is returned once, by create and replace, with
  `Cache-Control: no-store`, and never again (`TestClientLinksOverHTTP` checks no row and no list contains it).
- **Where the token travels:** the address is `/client#<token>`. The fragment never leaves the browser: not in requests, `Referer`, access logs or
  analytics (Google Analytics gets only the path; the OpenAI pixel doesn't load on an address with a fragment, `addressIsShareable`). The page sends
  it to the API as `?token=`, which the access log already redacts (`deploy/Caddyfile`, `access_log`); the app's own logs record route patterns,
  not paths. It was first planned in the path and moved for these reasons.
- **What is shown:** names, kinds, states, uptime, daily bars, average times, incident times, the agency's incident updates, and (per link) the
  kind of failure in fixed words built from the category and status code (`CauseWords`), never the stored summary. Never addresses, request
  settings, error text, snapshots, AI analyses or other tags' monitors (`TestClientLinkPublicPage` scans the response).
- **Answers:** `Cache-Control: private, no-store`, `Referrer-Policy: no-referrer` and `X-Robots-Tag: noindex, nofollow` on every public answer;
  the page has `noindex` and `robots.txt` disallows `/client`. Unknown, malformed, replaced, revoked and expired tokens get the same 404 body.
- **Revocation:** revoke deletes the row and replace swaps the hash; the 30-second page cache (keyed by token hash) is cleared on every change, so
  an old address stops working on the next request. Deleting the tag deletes its links.
- **Abuse:** the public status pages' per-IP limit; report downloads also have the report limit. Malformed tokens are refused before any query.
- **Visitors:** nothing is stored about them but `last_viewed_at` (at most hourly): no IP, no cookie.
- **Who:** only the owner makes, changes, replaces or revokes links (members can list them, without addresses); each change is in the security
  log (`client_link.*`). API keys follow the status pages' rules.

## Settings and secrets handling

Production settings are fetched from Infisical at deploy time by `scripts/fetch-secrets.py` (standard library only; HTTPS; no value is ever printed or logged: output goes to mode-600 files, or for the nightly copy straight into age, and only counts and manifest names are printed) and written by `scripts/sync-secrets.sh` to `.env.production` and `~/.hawkeye-host.env` (mode 600, atomic replace, validated against `deploy/env.manifest` first: required values present, no placeholders, nothing that a `.env` file cannot hold). Values are written unquoted or single-quoted so that docker compose and bash read them identically (tested against both). Host-only values (backup bucket keys, the heartbeat URL) go to the host file and never to the containers' environment. The credentials file refuses to be used unless it is mode 600 and its API address is https (plain http only for localhost, for the tests). See `docs/secrets.md`.
