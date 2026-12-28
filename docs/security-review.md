# Security review (Phase 8)

**Scope:** the whole repository as of Phase 8 (API, worker, frontend, deployment files). **Method:** manual review against the plan's §9 checklist, targeted tests for each control, dependency/vulnerability scanning, an audit of every place SQL is built and every log statement, and running the production images with real HTTPS/SMTP/Stripe-sandbox traffic.
This is a self-review by the developer of the system, not an independent penetration test; commission one before taking real customers.

## Findings fixed during the review

| Finding | Fix |
|---|---|
| Go stdlib/x-net vulnerabilities in 1.25.x | moved to Go 1.26.10, then 1.26.11 (GO-2026-6859, 2026-11-11), then 1.26.12 (GO-2026-7037, 7039, 7049, 7051 and 7052, 2026-12-10) with golang.org/x/net 0.64.0; `govulncheck` reports 0 affecting |
| Tokens (password reset/verify) could leak via Caddy logs and Referer | log redaction, `no-referrer`, SPA strips token from URL |
| Sentry scrubber left the token in `Authorization: Bearer ...` | header pattern added + test |
| A panic was reported twice (recover and error handler) | marker error; test asserts exact count |
| Unknown `/api/v1/*` paths answered 401 to anonymous callers | explicit 404 + test |
| No limit on emails sent to one address (mail-bombing) | per-address hourly budget |
| No account deletion/export; Stripe customer would outlive the account | implemented; deletion cancels Stripe first |
| `SMTP_CA_FILE` declared but never read | parsed + test that every SMTP setting is read |
| Rate limits were per-process | shared PostgreSQL limiter |
| API-check credentials stored in plain text (and in every backup) | AES-256-GCM at rest, bound to the monitor, key from `SECRETS_ENCRYPTION_KEY`, fail-closed; legacy values encrypted at API startup |
| API checks could be aimed at third-party APIs with state-changing methods by any new account, at 1-minute intervals | POST/PUT/PATCH/DELETE need a verified email and a 5-minute minimum interval |
| Deleted monitors kept credentials, headers and body for 30 days | wiped immediately on delete |

## Checklist (plan §9)

| Requirement | Where verified |
|---|---|
| Argon2id, constant-ish login behavior, hashed single-use tokens | `internal/auth` tests |
| Cookie flags + CSRF | `internal/httpapi` tests, smoke checks |
| Tenant isolation on every resource | `TestOrganizationIsolation`, `TestMonitorTenantIsolationOverHTTP`, `TestTenantScoping` |
| Plan limits server-side, race-safe | `internal/plans`/monitor concurrency tests |
| SSRF: private IPs, redirects, DNS rebinding, ports, proxies | `internal/safehttp` tests; containerized worker recorded `blocked` for 169.254.169.254 and localhost |
| Webhook authenticity, idempotency, ordering | `internal/billing` tests, real-sandbox replay |
| Rate limiting / abuse | `internal/ratelimit`, `httpapi` tests |
| Input validation, body limits, timeouts | handler tests; `BodyLimit`, `ContextTimeout` |
| Secrets not in git/logs/images | `.gitignore`, Sentry/log scrubbers, image contents reviewed |
| Dependency scanning | CI `vulnerabilities` job |
| End-to-end MVP acceptance | `internal/e2e/mvp_test.go`, `scripts/smoke.sh` |

SQL: all queries are parameterized; the few places that assemble SQL (dynamic `UPDATE` column lists, retention table/batch) use fixed identifiers from code, never request data.

## Residual risks and launch blockers

Status pages on customers' own domains (added 2026-11-15) are reviewed in `docs/security.md#status-pages-on-customers-own-domains-public-inbound`.
Residual: a verified domain stays served for up to 30 seconds after it is removed or the plan changes (the cache), and for up to 7 days after its
records go wrong (by design, so a DNS mistake doesn't take a client's page down at once). The customer controls their zone; if they let someone else
control it, that person could verify the name for their own HawkEye page, as with any domain verification.

Multi-step API checks (added 2026-11-11) are reviewed in `docs/security.md#multi-step-api-checks-workflows`. Residual: a customer can point a workflow
at a third-party API with credentials they hold, as they could with a single API check, and the requests come from our servers; the verified-address and
5-minute rules for writes, the rate limits and the Terms' "authorized to monitor" clause are the controls. Redaction hides values of 4 characters or
more only: a shorter secret could appear in a summary that quotes it.

1. **Privacy policy and Terms**: reviewed and approved by counsel on 2026-11-08, and every later change (including private locations and the
   agent's license) on 2026-12-17 (`docs/legal-placeholders.md`). Resolved; have counsel look again when a feature collects a new kind of personal
   data, and when the first EU or UK customer signs up.
2. **`deploy/egress-filter.sh` is proven on the real hosts by every release.** `scripts/egress-refresh.sh` reloads changed rules and runs `scripts/verify-egress.sh` on production and each regional worker, and a failure alerts through healthchecks.io ("HawkEye egress firewall CODE"). Without the firewall a bug in `safehttp` would be exploitable.
3. **No independent penetration test.** A security log now records sign-ins and changes (`docs/security.md#security-log`); it is append-only in the
   application, but a database superuser can still change it, and it is not shipped anywhere off the database.
4. `govulncheck` lists one vulnerability in an unused `x/crypto/openpgp` package with no upstream fix; not reachable from our code, accepted.
5. Auth emails are sent synchronously by the API; a slow SMTP relay slows those requests (bounded by timeouts).
6. Per-account login ceiling can be used to briefly block someone's logins (see `docs/security.md`).
7. Stripe: refunds/disputes are manual; the webhook delivery hop (Stripe → our endpoint) needs verifying with `stripe listen` or a real endpoint. Rotate the sandbox keys that were pasted into chat, and use restricted keys in production.
8. SMTP was verified only against a fake server and Mailpit, not a real provider; send a test through yours and check SPF/DKIM/DMARC.
9. Single-host deployment is a single point of failure (see `docs/deployment.md`).
10. Credential encryption uses one static key with no rotation tooling; losing it means customers must re-enter credentials. Custom headers and request bodies are not encrypted (documented and warned about in the UI and Terms).
11. A verified email is a modest barrier for state-changing API checks; a determined abuser can still verify an address. Watch for abuse and consider paid-plan gating if it appears.
12. **The free checkers (`POST /api/v1/tools/ssl-check`, `/tools/site-check` and `/tools/header-check`) make outbound connections from the API container**, on behalf of anonymous visitors. (The DNS lookup, `/tools/dns-lookup`, and the email check, `/tools/email-check`, connect only to two fixed public resolvers over HTTPS, never to a host a visitor names, so what follows does not apply to them. The domain expiry checker, `/tools/domain-check`, connects only to registries' RDAP and WHOIS servers, chosen by the domain's ending, with the same address rules.) So does setting up from a domain (`POST /monitors/suggestions`, `internal/discovery`), for signed-in customers only, with the same client and per-host limits plus a per-organization budget; what follows applies to it too. The application-level SSRF boundary (`safehttp`: hostnames only, port 443 only, every resolved address must be public, the validated address is the one dialed) is shared with the monitoring engine and tested, but `deploy/egress-filter.sh` only restricts the *worker* network, so the API container has no network-level backstop and can reach the database network. If you want one, run the checker in the worker network instead, or extend the firewall to the API's outbound traffic with an allow-list for PostgreSQL, SMTP and Stripe. Abuse limits: per IP 10/minute (`AUTH_RATE_LIMIT_PER_MIN`) and 40/hour, shared across API processes; per host 5 fresh checks per 10 minutes, 8 concurrent checks and a short result cache (60 s, 30 s for the website checker), **per API process and per tool** (`internal/toolguard`). The website checker is the heavier of the two, because it sends an HTTP request: it asks only for `GET /` of the host (the path and query a visitor types are discarded), follows at most 5 redirects through the same revalidating client as the monitors, returns only the status, timing and final address (no body, no query), and names itself in its User-Agent. **Decision: launch without a bot challenge.** The worst a distributed abuser can do is use up the checker's 8 slots (the tool then answers "busy"; monitoring is unaffected) or make us complete TLS handshakes with other people's servers at a modest rate. A challenge would cost sign-up conversions, add a third-party script (CSP and privacy-policy changes) and does not remove the SSRF boundary, which is the real control. Three alerts in `deploy/prometheus-alerts.yml` (`HawkEyeFreeCheckers…`, covering both tools) watch volume, refusals and clients hitting the per-IP limits; add a challenge (for example Cloudflare Turnstile) when one of them fires repeatedly. Logs: one `ssl check` or `site check` line per request (outcome and duration; the host only at debug level). The checkers do not persist what was checked (a host is held in memory for the length of the per-host window and cache, and appears in logs only at debug level). The cloud-init user data holds no secrets, so the Vultr metadata address (169.254.169.254, also blocked by `safehttp`) would not expose any.
13. **Production settings live in a third-party secret manager (Infisical)** (`docs/secrets.md`). Compromise of the Infisical account would expose every production setting (Stripe live keys, database password, `SECRETS_ENCRYPTION_KEY`, SMTP password): use a strong password and two-factor authentication on it, and keep the account's members to the people who need them. Each server holds a credentials file for a **read-only machine identity** (`~/.hawkeye-infisical.env`, mode 600, refused by the scripts if group- or world-readable); a stolen copy can read the production environment but cannot change anything, and is revoked by deleting its client secret. The settings are fetched only at deploy time and written to files on the server (mode 600), so the running service does not depend on Infisical, and an Infisical outage never blocks a release. Nothing secret is in git, in the infrastructure code or in cloud-init. A nightly encrypted copy of all settings goes to the backup bucket (age, the key that protects the database dumps), so losing the service is recoverable. The scripts never print values: they write files (mode 600) or hand the nightly copy straight to age, and print only counts and names the manifest knows. Not covered: the client secret travels to a new server over SSH from your laptop (`rebuild.sh create`), so that SSH path and the laptop are the trust anchors; and the real Infisical API has been exercised only by the fake used in the tests until the drill rebuild in `docs/secrets.md` step 8 has passed.
14. **CodeQL `go/request-forgery` (alert 9, `internal/checks/checker.go`) is dismissed as "won't fix", by design.** HawkEye's purpose is to request URLs that customers supply (and, for the free checkers, that visitors type), so a static analyzer will always see user input reaching `client.Do`. The control is not input validation at that line but the client itself: `internal/safehttp` resolves every name, refuses any non-public address, dials the validated address, allows only ports 80 and 443, re-checks each redirect and ignores proxies, with tests for loopback, private, link-local and metadata addresses, DNS rebinding, mixed answers and redirects to internal hosts (`internal/safehttp`, `internal/checks`, `internal/sitecheck`, `internal/discovery`, `internal/httpapi/tools_integration_test.go`). The website checker and setting up from a domain (`internal/discovery`) send their requests through `checks.Checker` rather than a client of their own, so they reach this same reviewed call instead of adding new ones. The URL is also validated on entry (`monitors.NormalizeURL`, `publichost.Parse`). If a new code path makes an outbound request, it must use `safehttp`; a request made with the default `http.Client` would be a real finding.
15. **CodeQL `go/email-injection` (alert 6, `internal/email/smtp.go`) is dismissed as a false positive.** Alert messages do contain text from customers (monitor names, URLs), by design; it is neutralized before the write that CodeQL flags: a line break in the subject or in any address is rejected (`parseOne`, `buildMessage`), the subject is Q-encoded, bodies are quoted-printable, the HTML part is produced by `html/template` (auto-escaped) and `smtp.Client.Data` dot-stuffs the body. Covered by `TestSMTPCannotBeUsedToInjectHeadersOrRecipients` (`smtp_test.go`) and the script and markup tests in `content_test.go`. CodeQL `go/incorrect-integer-conversion` (alert 7, `config.go`) was fixed in code: the narrowing to int32 in `WorkerPoolConns` is now preceded by an explicit upper bound check.
16. **`scripts/vulncheck.py` holds any `govulncheck` findings accepted as not affecting HawkEye; it is empty today.** It was added for `GO-2026-6872` and `GO-2026-6875`, which the Go vulnerability database listed against every Echo v4 version; moving to Echo v5 cleared both. Record the reason here whenever an entry is added.
17. **Echo v5 refuses a state-changing request marked `Sec-Fetch-Site: same-site`, even with a valid CSRF token** (v4 fell back to the token). This is accepted and pinned by a test: the app and API share one origin, so a real session is always `same-origin`. Serving the app and the API from different subdomains would need `CSRFConfig.TrustedOrigins`.
18. **API keys skip CSRF and act without a browser session** (`docs/security.md#api-keys`). The protections are that keys work only on routes
    deliberately opened to them (pinned by a test that walks the whole route table), that a request with an `Authorization` header never falls back to
    a cookie, and that account, billing, team, alert-recipient and key-management routes are session-only. Residual risks: a leaked write key can change
    or delete monitors, status pages and maintenance windows within its owner's role until it is revoked or expires (the security log names the key behind each
    change, so what it did can be traced); a key with no expiry lasts until someone revokes it; and without the shared limiter (single process, tests) the per-key limits do not apply.
19. **The MCP server lets an AI assistant act with a person's API key** (`docs/security.md#mcp-server`). It adds no new authority: the same keys,
    checks and budgets as the REST API, compared tool by tool in a test. Residual risks: an assistant can be talked into calling a write tool by text
    it reads (a monitor name, an incident summary, a web page in the same conversation), so a read and write key given to an assistant can pause or
    create monitors, and, for owners, post public incident updates; Claude asks before public and destructive changes, but other clients may not.
    Give assistants read-only keys unless changes are needed.
20. **Two-factor sign-in has no account recovery by email** (`docs/security.md#two-factor-sign-in`), by design: email alone would undo the
    second factor. Someone who loses both their authenticator app and their recovery codes needs support to turn it off after checking who they are
    (`docs/operations.md`). There is no SMS option. Codes are checked with one 30-second step of tolerance either way, so a code stays valid for
    about 90 seconds unless it is used.
21. **OAuth lets an app keep access for up to 30 days without the person present** (`docs/security.md#oauth`). Refresh tokens rotate and a
    reused one ends the connection, but a stolen refresh token used before the real client uses it works until the person disconnects the app or resets their
    password without choosing to keep connected apps (the API keys page lists connected apps, and every new connection is emailed). Clients are registered by hand: a leaked client secret lets someone
    exchange codes they also intercepted, which PKCE prevents, so the secret alone is not enough. There is no dynamic client registration yet, so
    only clients we register (Claude) can connect.
22. **Sign in with Google, GitHub and X trusts the provider for the address** (`docs/security.md#sign-in-with-google-github-and-x`). A compromised
    Google, GitHub or X account can sign in to the HawkEye account it is connected to (or whose verified address it holds) unless that account has two-factor
    on, the same exposure as a compromised mailbox through password reset. Mitigations: two-factor still applies, connecting emails the person and is
    logged, and accounts whose address was never verified are wiped of earlier credentials when connected.
23. **Private location agents run checks inside customers' networks** (`docs/security.md#private-locations-agents-in-customers-networks`).
    A compromised HawkEye server could send an agent checks of any target its rules permit, so the docs recommend `HAWKEYE_AGENT_ALLOW`; without
    it, that is anything on the network except cloud metadata and loopback. A stolen agent key can claim that location's jobs, receiving the
    decrypted credentials of the monitors that run there and reporting false results for them, until it is revoked or expires; keys have no
    expiry unless the owner sets one.
