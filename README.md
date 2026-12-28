[![CI](https://github.com/EssenceOfChaos/hawkeye/actions/workflows/ci.yml/badge.svg)](https://github.com/EssenceOfChaos/hawkeye/actions/workflows/ci.yml)
[![hawkeye.observer](https://badge.uptimerobot.com/psp/c075af28d2d8303a2b5165d7611d020a.svg?style=logo&theme=dark)](https://stats.uptimerobot.com/Z1yTVHS1iU?utm_source=status_badge&utm_medium=referral)

# Hawkeye

Multi-tenant website, API, cron job, DNS and TCP port monitoring SaaS: add websites, APIs, scheduled jobs, DNS records and TCP ports, detect problems, get alerts, review uptime.
Go + Echo REST API, PostgreSQL, React + TypeScript frontend.

**Status:** all initial phases complete: auth and tenancy, monitors with plan limits, the monitoring engine (durable scheduler/queue, SSRF-safe checks), incidents and email alerts, dashboard/uptime/charts/retention, Stripe billing, and production readiness (hardened images, HTTPS, backups, monitoring, security review). It also checks APIs (custom methods, headers, body, authentication, response assertions including number comparisons, written by hand or by clicking a field of a test request's response, `POST /monitors/test-request`, which is never stored; credentials encrypted at rest; a POST body can be a **GraphQL** request, whose query HawkEye reads so a query counts as read-only and a mutation as a write, with a default check for an `errors` list, `docs/plan-graphql.md`, guide at `/docs/graphql-monitoring`; the form can be filled in from a pasted cURL command, read in the browser by `web/src/curl.ts`, and **Import from OpenAPI or Postman** at `/monitors/import` creates checks from an OpenAPI 3.x or Swagger 2.0 file or a Postman v2.x collection, read in the browser by `web/src/openapi.ts` and `web/src/postman.ts`, and **Import from UptimeRobot** at `/monitors/import/uptimerobot` reads a whole UptimeRobot account with a read-only key and moves its monitors, alert contacts, maintenance windows and status pages after the person reviews a preview, `docs/plan-uptimerobot-import.md`, guide at `/docs/move-from-uptimerobot`; **Import from Checkly** at `/monitors/import/checkly` does the same for a Checkly account's API and uptime checks, alert channels and maintenance windows, `docs/plan-checkly-import.md`, guide at `/docs/move-from-checkly`) and warns before HTTPS certificates expire (30, 14, 7 and 1 days before, and when expired) and before domain registrations do (RDAP with a WHOIS fallback, from monitor URLs or added by hand; limits per plan). Alerts go to email, Slack, Discord, Microsoft Teams (Workflows) and Telegram, to ntfy topics as push notifications with a priority per event (ntfy.sh or a customer's own server; anonymous ntfy.sh posts are paced under its per-IP limit, `docs/plan-ntfy.md`), to PagerDuty (incidents that resolve on recovery), and to signed webhooks (guide at `/docs/webhooks`, with n8n at `/docs/n8n` and importable n8n workflows in `web/public/n8n/`); monitors can also alert when responses stay slower than usual for the hour (a baseline HawkEye learns from each monitor's own response times over about 3 days, shown as a band on its chart, `docs/plan-anomaly-baselines.md`) or slower than a chosen threshold (a slowdown, which never counts as downtime); alerts that arrive together reach each destination as one message after the first, and a monitor that keeps going down and coming back gets one "flapping" alert until it settles or stays down (both on by default, `docs/plan-alert-grouping.md`); grouped alerts name what the monitors share (the same server, network, domain, or CDN or host and its answer), a single alert lists other monitors already offline on the same server, and each incident lists **related outages** in the app, the API (`GET /incidents/:id/related`) and MCP, all worked out from the failure snapshots (`docs/plan-shared-cause-grouping.md`); outage alerts and incidents carry a **failure snapshot** of what the confirming check saw and what changed since the last good check, and a monitor can opt in to keep the first 4 KB of a failed response, encrypted, shown only in the app and cleared 30 days after the incident (`docs/plan-failure-snapshots.md`), and organizations can opt in to **AI incident analysis**, where the worker has Claude Haiku 5.5 write the likely cause of each outage from its snapshot (no addresses, credentials or response content; 25, 250 or 1,000 a month by plan; `docs/plan-ai-incident-analysis.md`); any monitor can have a public uptime badge (`/badge/<token>.svg`, opt-in, large or README size) to embed on a website or in a README; Pro and Agency can schedule maintenance windows that suppress incidents and alerts; each monitor's ⋯ menu clones it (a paused copy, secrets included), changes its tags, starts or ends maintenance for it and resets its stats to start from now, which can be undone (`docs/plan-monitor-actions.md`); every organization can publish public status pages at `/status/<slug>`, where owners can post updates on an incident while they fix it (one on Free, 3 on Pro, 50 on Agency, so an agency can give each client its own), each with its own logo, accent color and link back to the client's website on Pro and Agency, and without "Powered by HawkEye" on Agency, where each page can also be served on the client's own domain (a verified CNAME and TXT record; Caddy gets the certificate on the first visit, `docs/plan-status-page-domains.md`); paid plans can check a monitor from several locations (`CHECK_REGIONS`, see `docs/deployment.md`), raising an incident only when most locations agree. **Private locations** (Pro 1, Agency 5; `docs/plan-private-locations.md`, `docs/api.md#private-locations`, guide at `/docs/private-locations`) run a monitor from the customer's own network instead: the agent (`cmd/agent`, a Docker image and signed binaries from `.github/workflows/agent-release.yml`) long-polls `/api/v1/agent` over HTTPS with a per-location key, runs the same checks (`internal/checks`) against private addresses, internal names and any port within its own allow and deny lists, and reports back; a location silent for 90 seconds is reported offline and its monitors show "location offline" rather than down. **Client links** (Pro 3, Agency 50; `docs/plan-client-links.md`, `docs/api.md#client-links`) give each client a private page for one tag, at `/client#<token>` with no login: the tag's monitors, uptime, incidents with the agency's updates and monthly reports, never addresses or error text; only a hash of the token is stored, and the address is shown once and can be replaced or revoked. **Cron job (heartbeat) monitors** expect a ping on the job's cron schedule in its time zone (five fields or `@daily`-style aliases, daylight saving followed) or every so often, as often as every minute on every plan; a job that also pings `/start` gets its run times recorded and an alert when a run doesn't finish within its limit (`docs/plan-heartbeat-schedules.md`, `docs/api.md#heartbeat-monitors`). **Multi-step API checks** (`type: "workflow"`) run up to 10 requests in order, passing values such as a sign-in token from one step to the next, with encrypted secrets, a test run before saving and alerts that name the failing step (Free 1 of 3 steps, Pro 5 and Agency 50 of 10; `docs/api.md#multi-step-api-checks`, guide at `/docs/api-workflows`). **Sign in with Google, GitHub and X** next to email and password (PKCE; matched by provider account ID; a verified provider address connects to or creates an account; two-factor still applies; `docs/security.md#sign-in-with-google-github-and-x`). **Two-factor sign-in** with an authenticator app (optional; recovery codes; owners can require it for their organization, with a 7-day grace period) protects accounts (`docs/security.md#two-factor-sign-in`). A **security log** on every plan records who changed what, when, from where and with which API key or connected app (owners see their organization's; everyone sees their own sign-ins, including failed ones; kept a year, append-only; `docs/security.md#security-log`). **API keys** (`Authorization: Bearer hk_…`) let scripts use the API as a person in one organization: read-only on every plan, read and write on Pro and Agency, 90-day expiry by default with reminder emails, and a kill switch (`DISABLE_API_KEYS`); account, billing and team routes stay session-only (`docs/api.md#api-keys`, public guide at `/docs/api`). The same keys work with the **MCP server** at `/mcp`, so Claude Code, Codex and other MCP clients can read monitoring and, with a write key, pause and add monitors, set up and test multi-step API checks (secret names only; a person enters the values), post incident updates and schedule maintenance, and start and preview an import from UptimeRobot or Checkly (any key) and apply it (a write key), with the other service's key pasted only on HawkEye's page (`docs/api.md#mcp-server`, guides at `/docs/claude` and `/docs/codex`). HawkEye's **agent plugins** for Claude Code, Codex and Cursor (`plugins/`; Cursor's awaits marketplace review) set up monitoring from a repository, heartbeats included. The open-source **hawk_eye** Elixir package (`github.com/EssenceOfChaos/hawk_eye`, page at `/elixir`) reports Oban jobs to heartbeat monitors through Oban's telemetry. MCP clients can also connect by signing in with **OAuth** (PKCE, rotating refresh tokens, clients registered with `cmd/oauthclient`; `docs/api.md#oauth-connecting-apps-to-the-mcp-server`). **Free tools** at `/tools` bring in search traffic and point visitors to sign-up: a website security report, an SSL certificate checker, an "is my website down?" checker, DNS, CNAME and TXT record lookups, a cron expression generator and explainer, and uptime SLA and downtime cost calculators. The checkers connect out to hosts visitors name, so they have their own abuse limits (`docs/security.md`) and a kill switch (`DISABLE_FREE_TOOLS`). Every public page has its own title, description, link-preview image and sitemap entry, written at build time (`docs/architecture.md`). HawkEye's own **status page** at `status.hawkeye.observer` is a Cloudflare Worker (`status/`), measured from outside HawkEye's server (`docs/operations.md#hawkeyes-status-page-statushawkeyeobserver`). **Settings and secrets** live in Infisical and are fetched onto each server at deploy time (`docs/secrets.md`); a new server needs one small credentials file and nothing is copied by hand. **Before real customers:** set `SECRETS_ENCRYPTION_KEY`, and read the residual risks in `docs/security-review.md`. Counsel approved the Privacy Policy and Terms on 2026-11-08 (`docs/legal-placeholders.md`).
See `docs/architecture.md` for the design and `docs/deployment.md` to deploy.

## Prerequisites

Go (see `go.mod`; newer toolchains are downloaded automatically), Node 22+, and either Docker or a local PostgreSQL 15+.

## Quick start (Docker)

```sh
make up        # PostgreSQL, migrations, API on :8080, worker (metrics :9090), web on :3000
```

## Quick start (local processes)

```sh
cp .env.example .env
make db-up                 # PostgreSQL in Docker (or point DATABASE_URL at your own server)
make migrate               # apply migrations
make run-api               # http://localhost:8080
make run-worker            # scheduler + check workers (metrics on :9090)
make web-install && make web-dev   # http://localhost:3000 (proxies API calls to :8080)
```

Register from the command line (dev emails are printed in the API log):
`curl -c jar -b jar localhost:8080/api/v1/auth/me` then POST with `-H "X-CSRF-Token: <csrf_token cookie>"`.

Check it: `curl localhost:9090/metrics` (worker) and `curl localhost:8080/healthz` (liveness) and `curl localhost:8080/readyz` (readiness; verifies PostgreSQL).

## Tests and quality gates

```sh
createdb monitoring_test   # server where test databases get created
export TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/monitoring_test?sslmode=disable'
make check                 # gofmt, go vet, go test -race, web lint/test/build
```

Without `TEST_DATABASE_URL`, the PostgreSQL integration tests are **skipped** (the test log says so). CI always sets it.
Each integration test creates and drops its own temporary database on that server, so the role needs CREATEDB.
API reference: `docs/api.md`. Security notes: `docs/security.md`. Running the engine: `docs/operations.md`. Brand assets: `docs/branding.md`. Billing/Stripe: `docs/billing.md`. Deployment: `docs/deployment.md`. Settings and secrets: `docs/secrets.md`. Backups: `docs/backup-restore.md`. Security review: `docs/security-review.md`.

## Commands

| Command                                  | Purpose                                                                                     |
| ---------------------------------------- | ------------------------------------------------------------------------------------------- |
| `make migrate` / `migrate-down`          | Apply / revert one migration (`cmd/migrate`)                                                |
| `make run-api`                           | Run the API                                                                                 |
| `make run-worker`                        | Run the monitoring engine (scheduler + workers + `/metrics`)                                |
| `make test`, `make test-race`            | Go tests                                                                                    |
| `make lint`                              | gofmt, vet, web lint                                                                        |
| `make build`                             | Build binaries into `bin/` and the web bundle                                               |
| `make smoke-up` / `smoke` / `smoke-down` | Build and run the production images locally (HTTPS, mail catcher), run the smoke tests (`scripts/smoke.sh`, and `scripts/smoke-domains.sh` for a status page on a customer's domain), tear down |
| `make vuln`                              | `govulncheck` (through `scripts/vulncheck.py`) and `npm audit`                              |

## Configuration

All settings come from environment variables; see `.env.example`. Startup fails with a list of every
problem if configuration is invalid. In production (`APP_ENV=production`) a strong unique `SESSION_SECRET`
(32+ chars) and an `https://` `APP_BASE_URL` are required; there is no development fallback.

## Migrations

SQL files live in `migrations/` (`NNNNNN_name.up.sql` / `.down.sql`), embedded into the binaries and applied with
golang-migrate. Never edit an applied migration; add a new one.

## Troubleshooting

- macOS: `go test -race` or cgo fails to link with a newer SDK → `export SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.sdk` (or whichever older SDK is installed under that folder).
- `invalid configuration: DATABASE_URL: required` — copy `.env.example` to `.env` (Make loads it) or export the variable.
- `/readyz` returns 503 — PostgreSQL is unreachable; check the API log for the underlying error (it is deliberately not in the response).
- Migration says `dirty` — a migration failed midway; fix the database state manually, then `migrate force <version>` (golang-migrate CLI).
- Port 5432 already in use — stop the local PostgreSQL or change the port mapping in `deploy/docker-compose.yml`.

## License

Copyright HawkEye Observer, a limited liability company. All rights reserved: see [LICENSE](LICENSE). The repository is published for
transparency, not as open source. Customers may run the private location agent (`cmd/agent`) as the HawkEye Terms allow; the third-party code
built into it is listed in [cmd/agent/THIRD_PARTY_NOTICES.txt](cmd/agent/THIRD_PARTY_NOTICES.txt).
