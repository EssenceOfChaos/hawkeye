# API (Phases 2–8)

Base path `/api/v1`. JSON only. Operational probes `/healthz` and `/readyz` are outside the prefix and answer both GET and HEAD.

## Errors

```json
{"error": {"code": "VALIDATION_ERROR", "message": "…", "details": {"fields": {"email": "…"}}}}
```

| Status | Code | Meaning |
|---|---|---|
| 400 | `VALIDATION_ERROR` / `INVALID_JSON` / `INVALID_TOKEN` | bad input; bad or expired verification/reset token |
| 401 | `UNAUTHENTICATED` / `INVALID_CREDENTIALS` | no/expired session, or a wrong, revoked or malformed API key; wrong email or password |
| 401 | `TOKEN_EXPIRED` | an API key past its expiry date |
| 403 | `CSRF_INVALID` / `FORBIDDEN` / `EMAIL_NOT_VERIFIED` | missing CSRF header; insufficient role; unverified email |
| 403 | `SESSION_REQUIRED` / `TOKEN_SCOPE` / `TOKEN_ORGANIZATION_MISMATCH` | an API key on a route not open to keys; a read-only key on a write; `X-Organization-ID` names another organization than the key's |
| 403 | `API_KEYS_LIMIT` | the organization already has 25 live API keys |
| 503 | `API_KEYS_DISABLED` | API keys are turned off on this server (`DISABLE_API_KEYS`) |
| 403 | `PLAN_LIMIT_REACHED` | a plan limit blocks the operation (see below) |
| 404 | `NOT_FOUND` | unknown resource **or one in another tenant** |
| 409 | `EMAIL_TAKEN` | registration with an existing email |
| 429 | `RATE_LIMITED` | a rate limit was hit (per-IP, per-account login ceiling, or a global per-IP ceiling); sends `Retry-After` seconds |
| 5xx | `INTERNAL_ERROR` | details are logged server-side only |

Unknown paths under `/api/v1/` return 404 `NOT_FOUND` for everyone, signed in or not.

## Authentication model

Browser sessions use an opaque random token in the HTTP-only, `SameSite=Lax` cookie `hawkeye_session`
(`Secure` in production). Only its SHA-256 hash is stored. Default lifetime 14 days (`SESSION_TTL`), fixed (not sliding).
Logout deletes the session; a password reset deletes all of the user's sessions and, unless they choose to keep them, revokes their API keys and connected apps.

**CSRF:** every unsafe request (POST/PATCH/DELETE) must send header `X-CSRF-Token` equal to the `csrf_token` cookie.
The cookie is set on the first `/api/v1` response, so the SPA should call `GET /auth/me` on load.

### Two-factor sign-in

Optional for each person (`internal/twofactor`, migration `000034`). With it on, `POST /auth/login` answers a correct password with
`200 {two_factor_required: true, challenge}` and **no session**; `POST /auth/login/two-factor {challenge, code}` then checks a code from the
authenticator app (or a recovery code) and starts the session (`{user, used_recovery_code}`). A challenge lasts 10 minutes and allows 5 wrong codes
(`401 INVALID_CODE` with `details.tries_left`, then `401 SIGN_IN_EXPIRED`: start again with the password). Each authenticator code works once.

| Method & path | Auth | Notes |
|---|---|---|
| `GET /account/two-factor` | session | `{two_factor: {enabled, enabled_at, recovery_codes_left}}` |
| `POST /account/two-factor/setup` | session | `{password}` → `{setup: {secret, otpauth_uri, qr_code}}` (a PNG data URL). The URI asks for 6-digit codes every 30 s and, on HTTPS, names the logo (`image=`, `/apple-touch-icon.png`) for apps that show one. Starting again replaces the pending secret |
| `POST /account/two-factor/enable` | session | `{code}` from the app → `{recovery_codes: [10]}`, shown once. Emails the person |
| `POST /account/two-factor/recovery-codes` | session | `{code}` (app or recovery code) → 10 new codes; the old ones stop working |
| `POST /account/two-factor/disable` | session | `{password, code}` → 204. `409 TWO_FACTOR_REQUIRED_BY_ORGANIZATION` for the owner of an organization that requires it |
| `GET /organizations/:id/two-factor` | session, owner | `{required, grace_days, members: [{user_id, email, two_factor_enabled, grace_ends_at?, blocked}]}` |
| `PUT /organizations/:id/two-factor` | session, owner, verified email | `{required}`. Off by default. Turning it on needs the owner to use it (`409 OWNER_NEEDS_TWO_FACTOR`) and emails members without it |

**Organization requirement.** When an owner requires it, each member without it has 7 days from the later of that moment and when they joined.
After that, every tenant-scoped request for that organization (session or API key, REST or MCP) answers `403 TWO_FACTOR_REQUIRED` until they set
it up; their account, `/auth/me`, `/account/*`, leaving and their other organizations keep working. `/auth/me` reports `two_factor` and, for each
organization, `require_two_factor`, `two_factor_grace_ends_at` and `two_factor_blocked`. Ownership can't be transferred to a member who would be
shut out (`409 NEW_OWNER_NEEDS_TWO_FACTOR`).

### Sign in with Google, GitHub and X

Next to email and password, which work as before (`internal/socialauth`, `internal/auth/social.go`, migrations `000055` and `000056`,
`docs/plan-social-sign-in.md`). One account can use any mix: a password, Google, GitHub, X. A provider is offered only when its client ID and secret are
set (`GOOGLE_CLIENT_ID`/`GOOGLE_CLIENT_SECRET`, `GITHUB_CLIENT_ID`/`GITHUB_CLIENT_SECRET`, `X_CLIENT_ID`/`X_CLIENT_SECRET`); `DISABLE_SOCIAL_SIGN_IN=true` offers none.

| Method & path | Auth | Notes |
|---|---|---|
| `GET /auth/social/providers` | – | `{providers: ["github", "google", "x"]}`: the ones offered |
| `POST /auth/social/:provider/start` | – (session for connect and confirm) | `{intent: "signin"|"connect"|"confirm", next?, attribution?}` → `{url}` to send the browser to. Sets the `hawkeye_social_state` cookie (10 min, path `/api/v1/auth/social`) |
| `GET /auth/social/:provider/callback` | state cookie | Where the provider returns; always answers `303` into the app (below) |
| `GET /account/sign-in-methods` | session | `{has_password, identities: [{provider, email, connected_at, last_used_at}], providers}` |
| `DELETE /account/sign-in-methods/:provider` | session | 204; `409 LAST_SIGN_IN_METHOD` for the only way to sign in. Emails the person |
| `POST /account/password` | session | `{password}`: a first password for an account without one, after a confirmation (`403 CONFIRMATION_REQUIRED` without, `409 PASSWORD_SET` when one exists) |

**The flow.** `start` stores the state (hashed), a PKCE verifier and (Google) a nonce, single use, for 10 minutes. The callback must carry the state that
is also in the browser's cookie. Google's ID token comes straight from its token endpoint over TLS; its issuer, audience, expiry and nonce are
checked. GitHub's identity is the numeric account ID and the **primary, verified** address from `/user/emails`. X's is the account ID and the `confirmed_email` from `/2/users/me` (the client
authenticates with HTTP Basic, as X requires of a Web app); an X account without a confirmed address can't sign in. Provider tokens are used once and
dropped. An identity is matched by provider and ID, never by email. A new identity needs an address the provider vouches for: it connects to the
account with that address (which is emailed), or creates a verified account **without a password**. Connecting to an account whose address was never
verified first removes that account's password, two-factor, sessions, API keys and connected apps, so whoever registered it first loses access.

**Where the callback sends the browser:** `next` (a path inside the app; anything else becomes `/dashboard`) with `#signed-in=<provider>` (and
`&signed-up=<event id>` for a new account); for an account with two-factor on, `/login#challenge=…&via=<provider>&next=…`, finished with
`POST /auth/login/two-factor` as after a password; for confirm, `next#confirmed=<provider>`; for connect, `/account?connected=<provider>`. Errors go to
`/login?error=<code>` (or `/account?social_error=<code>`): `canceled`, `expired`, `email_not_verified`, `disabled`, `identity_in_use`,
`provider_connected`, `wrong_account`, `failed`.

**Confirming it's you without a password.** The routes that ask for the password (`/account/two-factor/setup`, `/account/two-factor/disable`,
`/account/delete`) accept instead, for an account without one, a session confirmed through a connected provider in the last 10 minutes (intent
`confirm`; Google is asked to show its sign-in screen again). Without it they answer `403 CONFIRMATION_REQUIRED`. `POST /auth/change-password` answers
`409 NO_PASSWORD` for such an account. `POST /auth/login` treats an account without a password like a wrong password.

### API keys

Scripts and tools authenticate with an API key instead: `Authorization: Bearer hk_…` (`internal/apitokens`, migration `000033`). The public guide is
`/docs/api`; the design is in `docs/plan-api-mcp.md`.

- **What a key is.** `hk_` followed by 256 random bits. Only its SHA-256 hash is stored, with the first 10 characters (`prefix`) for display. It is
  returned once, by the request that creates it. A key belongs to **one organization and one person** and has a scope: `read`, `write`, or
  `deploy` (only the deploy routes, see *Deploys*; only an owner may create one).
- **What it acts as.** The person, in the key's organization (`X-Organization-ID` may be left out; one naming another organization is refused), with
  the person's role **now**: owner-only routes still need the owner, and the role is read on every request. The key is deleted with the membership (a
  foreign key), so leaving or being removed takes a person's keys with them.
- **Writes.** A `read` key gets `403 TOKEN_SCOPE` on POST/PUT/PATCH/DELETE. `write` keys can be made on every plan. Creating monitors
  (`POST /monitors`, and `POST /monitors/suggestions` before it; MCP `create_monitor` and `create_workflow`) works with a `write` key on every plan,
  within the plan's monitor and workflow limits, so a coding agent can set up a Free account (`createRoutes` in `internal/httpapi/tokens.go`). Every
  other write needs a plan with `api_write_enabled` (Pro, Agency), checked on each request: without it, `403 PLAN_LIMIT_REACHED`
  (`limit_type: api_write`); the key keeps reading and creating monitors. OAuth consent may grant write access on every plan on the same terms.
- **Where keys work.** Only on routes registered through `tokenGroup` in `registerAPI`: monitors and tags (including bulk actions), results, uptime,
  response times, incidents and incident updates, status pages, maintenance windows, domains, branding and reports, regions, the dashboard,
  `GET /usage`, `GET /billing/subscription` and `GET /notification-settings/coverage`. Everything else answers `403 SESSION_REQUIRED`: `/auth/*`,
  `/account/*`, `/organizations/*` (team, invitations, transfer), billing changes, alert recipients (including listing them) and `/api-keys`.
  `TestEveryRouteIsClassifiedForAPIKeys` lists every route and fails when a new one is not classified.
- **No CSRF, no cookie.** A request with an `Authorization` header authenticates with the key alone and never with a session cookie that came along,
  so it skips the CSRF check on routes open to keys (a browser never attaches that header on its own).
- **Expiry.** 90 days by default; a person may choose a date up to a year ahead, or no expiry. `401 TOKEN_EXPIRED` after it. The worker emails the
  person 7 days before (skipped for keys made to last 8 days or less) and when it expires (`apitokens.ExpiryJob`).
- **Revocation.** On the API keys page or `DELETE /api-keys/:id`; immediate. A password **reset** revokes all of the person's keys and connected apps (someone
  who took over the account may have made them) unless they choose to keep them; changing the password while signed in does not.
- **Limits.** 25 live keys per organization. With the shared limiter, 120 requests and 30 writes a minute per key (`RATE_LIMITED`, `Retry-After`),
  on top of the per-IP limits. `last_used_at` is written at most once a minute.

| Method & path | Auth | Notes |
|---|---|---|
| `GET /api-keys` | session | `{keys: [{id, name, scope, prefix, owner_email, mine, created_at, last_used_at, expires_at, expired}], max_keys}`, newest first, revoked keys left out. The owner sees every key in the organization; a member sees their own |
| `POST /api-keys` | session, verified email | `{name, scope, expires_at?, no_expiry?}` → 201 `{key, token}`. Leave both expiry fields out for 90 days; `expires_at` (RFC 3339) must be 1 hour to 366 days away. A `write` key on a plan without API writes is `403 PLAN_LIMIT_REACHED`. Emails the person that a key was created |
| `DELETE /api-keys/:id` | session | 204. Your own keys; the owner may revoke anyone's in the organization. 404 for an unknown or already revoked key |

## OAuth (connecting apps to the MCP server)

MCP clients such as Claude can connect by signing in instead of with an API key (`internal/oauth`, migration `000035`, consent page `/connect`).
HawkEye is an OAuth 2.1 authorization server for exactly one resource, the MCP server, and supports only what MCP clients need.

| Endpoint | Purpose |
|---|---|
| `GET /.well-known/oauth-protected-resource` (also `…/mcp`) | RFC 9728 metadata: resource `<app>/mcp`, authorization server `<app>` |
| `GET /.well-known/oauth-authorization-server` | RFC 8414 metadata |
| `GET /oauth/authorize` | Checks the request and redirects to `/connect`. Unknown clients and unregistered redirect URIs are a 400 here, never a redirect; other problems are sent back to the client's redirect URI (`error=…`) |
| `POST /oauth/token` | Form-encoded. `authorization_code` (PKCE S256 required, `code_verifier`, the same `redirect_uri`) and `refresh_token`. Client authentication with HTTP Basic or `client_id`/`client_secret` in the form; public clients send `client_id` only |
| `POST /oauth/revoke` | RFC 7009: an access or refresh token ends its whole connection. 200 for unknown tokens |
| `GET /api/v1/oauth/authorize?<request>` | Session. What the consent page shows: the client's name, whether it asked for write access, the person's organizations (with `can_write` and `blocked`), and whether a two-factor code is needed |
| `POST /api/v1/oauth/authorize` | Session + CSRF. `{…request, organization_id, access: read|write, two_factor_code?}` → `{redirect}` (the client's redirect URI with `code`, `state`, `iss`). Emails the person |
| `GET /api/v1/oauth/connected-apps`, `DELETE /api/v1/oauth/connected-apps/:id` | Session. Live connections in the organization (the owner sees everyone's); disconnecting ends their tokens at once |

- **Clients** are registered by an operator with `cmd/oauthclient` (no dynamic registration). Redirect URIs match exactly.
- **Codes** last a minute and work once; a second use revokes what the first issued.
- **Access tokens** are `hk_` tokens of kind `oauth_access`, valid for an hour, accepted **only by `/mcp`** (the REST API answers
  `403 TOKEN_AUDIENCE`), never listed with API keys, and never sent expiry emails. **Refresh tokens** (`hkr_`) last 30 days and rotate;
  presenting a used one revokes the connection.
- **Scope** is `read` or `write`, chosen by the person on the consent page; `write` needs the client to ask for it; on a plan without API writes it only
  creates monitors (see *Writes* under API keys). Connections follow the person's membership and two-factor requirement exactly like API keys.
- **`/mcp` 401s** carry `WWW-Authenticate: Bearer …, resource_metadata="<app>/.well-known/oauth-protected-resource/mcp"`.

## MCP server

`POST /mcp` (outside `/api/v1`) is a Model Context Protocol server for Claude Code and other MCP clients (`internal/mcpserver`, mounted in
`internal/httpapi/mcp.go`; public guide at `/docs/claude`). It takes **API keys only** (`Authorization: Bearer hk_…`), authenticated exactly as
the REST API does: the same errors (`401 UNAUTHENTICATED` / `TOKEN_EXPIRED`, `503 API_KEYS_DISABLED`), the same per-key request budget, and the
same kill switch. Requests with an `Origin` header must come from `https://claude.ai` or `https://claude.com` (`403 ORIGIN_NOT_ALLOWED`); clients
that are not browsers send none. It is stateless (no MCP sessions; `GET` and `DELETE` answer 405) and answers in JSON.

| Tool | Kind | Needs | Mirrors |
|---|---|---|---|
| `get_account_overview` | read | – | `GET /usage`, `GET /dashboard/summary` |
| `list_monitors`, `get_monitor` | read | – | `GET /monitors`, `GET /monitors/:id` (never headers, body or credentials; `get_monitor` gives `slow_usual` and `usual_response` without the hourly values) |
| `get_uptime` | read | – | `GET /monitors/:id/uptime` (or every monitor), presets only |
| `list_incidents`, `get_incident` | read | – | `GET /incidents`, `GET /incidents/:id/updates`, `GET /incidents/:id/snapshot` (never the body), `GET /incidents/:id/analysis` (as `ai_analysis`), `GET /incidents/:id/related` (as `related_outages`) |
| `list_status_pages`, `list_maintenance_windows` | read | – | `GET /status-pages`, `GET /maintenance-windows` |
| `list_private_locations` | read | – | `GET /private-locations` (each location's state as `online`, `offline`, `waiting`, `update_needed` or `over_plan`, and its monitors' IDs; never agent keys) |
| `suggest_monitors` | read, open world | – | `POST /monitors/suggestions`; returns `create_monitor` arguments, creates nothing |
| `pause_monitors`, `resume_monitors` | write | write key, paid plan | `POST /monitors/bulk` (by IDs or by tag name) |
| `create_monitor` | write | write key (any plan) | `POST /monitors` (website with GET, or a GraphQL request with `graphql_query`, `graphql_variables` and `graphql_operation_name`, which adds the `errors[0]` check; heartbeat or DNS only; a heartbeat takes `check_interval_minutes` or `schedule` and `timezone`, and `max_run_minutes`; a website or TCP monitor takes `slow_usual`; a website, DNS or TCP monitor takes `private_location_ids`, and `get_monitor` returns them with `locations_offline`) |
| `post_incident_update`, `delete_incident_update` | write, destructive | write key, paid plan, owner | `POST`/`DELETE /incidents/:id/updates` |
| `schedule_maintenance` | write | write key, Pro or Agency, owner | `POST /maintenance-windows` (one-off) |
| `delete_maintenance_window` | write, destructive | write key, paid plan, owner | `DELETE /maintenance-windows/:id` |
| `create_workflow` | write, destructive, open world | write key (any plan) | `POST /monitors` with `type: "workflow"`, with secret *names* only (see below) |
| `test_workflow` | write, open world | write key, paid plan | `POST /monitors/test-workflow`, or a run of a saved workflow by `monitor_id` |
| `start_import` | read | – | `source` (`uptimerobot` or `checkly`): returns that import page's address (`/monitors/import/uptimerobot` or `/monitors/import/checkly`), where the person pastes the key |
| `get_import_preview` | read | – | `GET /imports/:id`, or the organization's newest open preview without an ID; at most 200 items, every question, and the price comparison's `title`, `text` and `footnote` while it can be applied |
| `apply_import` | write, destructive | write key (any plan), verified email | `POST /imports/:id/apply`; owner-only items as there |

**Imports over MCP.** The other service's key never passes through an assistant: no tool takes one, and `start_import` returns the page where
the person pastes it (the import endpoints stay session-only). `get_import_preview` and `apply_import` work on what that page read. A missing
answer, or a `leave` entry that isn't an item's ref, is refused, never defaulted. An apply outlives a timed-out call: `get_import_preview`
with the ID shows `applying: true` until the result is there. Results never carry credentials or webhook signing secrets: `apply_import` returns the result as `GET` would
(a `to_do` line per webhook says how to get a new secret). Logged as `import.applied` with `via: "mcp"`.

**Multi-step API checks over MCP.** Secret values never pass through an assistant. `create_workflow` takes the names of the secrets its steps use;
they are stored as declared but not entered (`monitor_secrets.value` NULL), the workflow is saved **paused**, and the result lists `secrets_to_enter` and
the `edit_url` where a person enters them. Until then resuming it (REST, MCP, bulk) is refused (`409 SECRETS_NOT_SET`). A step's credentials
(`auth_value`) must be a single placeholder (`{{token}}` or `{{secret.name}}`), never a literal. `create_workflow` is marked destructive, because its steps
call other services on every run, so Claude asks first; steps that write need a verified address. `test_workflow` runs a saved workflow (its stored
secrets) or a draft; a draft may not use secrets or POST, PUT, PATCH and DELETE, so an assistant can't make HawkEye change data elsewhere on demand. It
records no result and shares the app's 60 test runs an hour per organization. `get_monitor` lists a workflow's step names (`workflow_steps`).

Every tool has a title and `readOnlyHint`, or an explicit `destructiveHint`; destructive tools always ask the person first in Claude. A tool that is
refused returns a tool result with `isError` and a message that says how to fix it, never internal detail. Writes spend the key's write budget
(30 a minute), **shared with REST writes**. `TestToolsRefuseWhatTheAPIRefuses` runs every write tool next to its REST route for keys of each scope,
role and plan and fails if the two ever disagree.

## Endpoints

| Method & path | Auth | Notes |
|---|---|---|
| `POST /auth/register` | – | `{email, password, attribution?}` → 201 `{user, conversion_event_id}`; creates a personal organization (owner), sends a verification email, starts a session. Password 10–128 chars. `attribution` is how the browser found HawkEye (`{source, medium, campaign, click_id, referrer_host, landing_path, first_seen_at}`, all optional, sent by the web app while analytics is on); fields that are not short plain labels are dropped, never refused (`internal/attribution`). `conversion_event_id` is the id the web app sends with the OpenAI Ads pixel's `registration_completed`, the same one the server reports the sign-up with (`internal/adconversions`), so OpenAI counts it once. |
| `POST /auth/login` | – | `{email, password}` → `{user}` |
| `POST /auth/logout` | – | 204; idempotent |
| `POST /auth/forgot-password` | – | `{email}` → always 202 (no account enumeration). Newest link only; valid 1h. |
| `POST /auth/reset-password` | – | `{token, password, keep_api_access?}` → 204; ends all sessions; revokes API keys and connected apps unless `keep_api_access` is true; also verifies the email |
| `POST /auth/verify-email` | – | `{token}` → 204; links valid 48h, single use |
| `POST /auth/resend-verification` | session | 202; invalidates older links |
| `POST /auth/change-password` | session | `{current_password, new_password}` → 204; signs out other sessions, emails a notice |
| `GET /account/email-preferences` | session | `{email_preferences: {weekly_summary, onboarding}}`: the optional emails the person receives (both on by default). Alerts, account and security email are not optional |
| `PUT /account/email-preferences` | session | `{weekly_summary?, onboarding?}` → the same; an omitted field is unchanged |
| `GET /account/share-prompts` | session | `{share_prompts}`: whether the person is offered milestone share cards (on by default) |
| `PUT /account/share-prompts` | session | `{share_prompts}` → the same |
| `GET /milestones/next` | session | `{milestone}`: the milestone the person should be invited to share in this organization (`{id, kind, reached_at, detail}`), or null. `kind` is `first_monitor`, `days_30`, `days_100`, `uptime` (`detail`: `percent`, `checks`) or `first_incident_resolved` (`detail`: `incident_id`, `seconds`). Null when the person turned the cards off, during an open incident, within a week of their last card, or for a milestone more than 14 days old. In the app only: not offered to API keys |
| `POST /milestones/{id}/view` | session | `{action?}` → 204: records that the card was shown and, with `action` (`shared_x`, `shared_telegram`, `dismissed`), what the person did. 404 for another organization's milestone |
| `POST /lifecycle/unsubscribe?token=…&list=…` | – (no login, no CSRF) | The unsubscribe link in optional emails (and mail clients' one-click `List-Unsubscribe` POST). `list` is `onboarding` (the default) or `weekly_summary`; it stops only that list → 204, idempotent. 400 `INVALID_TOKEN` for an unknown token or list |
| `GET /account/export` | session | the caller's own data as a JSON download, including the milestone share cards they were shown and what they did with each. For a team they belong to as a member, only its name and their role are included: its data is its owner's |
| `POST /account/delete` | session | `{password, confirm_email}` (typed email must match) → 204; cancels the Stripe subscription, deletes sole-member organizations; 409 `OWNS_SHARED_ORGANIZATION`; wrong password 403 `WRONG_PASSWORD` while the user owns an organization with other members |
| `GET /auth/me` | session | `{user, organizations[]}` |
| `GET /organizations` | session | organizations the caller belongs to, with their `role` |
| `GET /organizations/:id` | session | 404 if not a member |
| `PATCH /organizations/:id` | session, owner | `{name}` (1–100 chars); members get 403 |
| `GET /organizations/:id/members` | session | any member may list |
| `DELETE /organizations/:id/members/:userID` | session, owner | 204. Removes a member; they lose access on their next request and keep their own account. 409 `OWNER_PROTECTED` for the owner, 404 for someone who is not a member. See **Team** below |
| `POST /organizations/:id/leave` | session, member | 204. The caller leaves a team they were invited to. 409 `OWNER_PROTECTED` for an owner |

## Tenant-scoped endpoints

These act on one organization: the one named by header `X-Organization-ID` (membership is verified; a foreign or
malformed ID gives 404) or, if absent, the organization the caller **owns** (their own), else their oldest. Someone invited to a team therefore still opens their own organization by default, and sends `X-Organization-ID` to act for the team. Any member may manage monitors.

| Method & path | Notes |
|---|---|
| `GET /plans` | public price list (active plans, cheapest first) |
| `GET /usage` | `{usage: {plan, monitors_used, monitor_limit, over_limit, next_plan, checks_per_minute, checks_per_minute_limit}}`. `checks_per_minute` is what the running monitors make together, counting each location a monitor is checked from (paused monitors and heartbeats make none), rounded up. `checks_per_minute_limit` is null when the plan has no such limit, as every plan today |
| `GET /monitors` | filters `status` (unknown/up/down), `enabled`, `q` (name/URL substring), `tag` (a tag id); pagination `limit` (1–100, default 25) and `offset`; returns `{monitors, total, limit, offset}`, newest first; `sort=problems` puts offline monitors first, then slow, flapping or changed ones (what the Monitors page uses). `enabled=false` also returns TCP monitors paused by the plan (`tcp.paused_for_plan`), whose own `enabled` stays true |
| `GET /tcp-ports` | the ports a TCP port monitor may check: `{ports: [{port, label, group, warning?}]}`, on every plan |
| `POST /monitors` | `{name, url, method?, expected_status_codes?, check_interval_seconds?, timeout_seconds?, headers?, body? or graphql?, auth?, assertions?, slow_threshold_ms?, slow_usual?, slow_checks?, tag_ids?}` → 201. For a heartbeat (cron job) monitor: `{type: "heartbeat", name, check_interval_seconds?, schedule?, timezone?, grace_seconds?, tag_ids?, alert_delay_minutes?, quiet_hours?}`; see *Heartbeat monitors*. For a DNS monitor: `{type: "dns", name, url, dns_record_type?, dns_expected?, check_interval_seconds?, timeout_seconds?, regions?, tag_ids?, alert_delay_minutes?, quiet_hours?}`; see *DNS monitors*. For a TCP port monitor: `{type: "tcp", name, url, tcp_port, check_interval_seconds?, timeout_seconds?, regions?, tag_ids?, alert_delay_minutes?, quiet_hours?, recheck?, flap_suppression?, slow_threshold_ms?, slow_usual?, slow_checks?}`; see *TCP port monitors* |
| `GET/PATCH/DELETE /monitors/:id` | PATCH is partial; `expected_status_codes: null`, `body: null` and `slow_threshold_ms: null` clear them, `headers`, `assertions` and `tag_ids` replace the whole list. DELETE is a soft delete (204) and frees a plan slot |
| `POST /monitors/:id/pause`, `/resume` | toggles `enabled`; allowed even when over the plan limit |
| `POST /monitors/:id/clone` | → 201 `{monitor}`: a paused copy named "<name> (copy)" with every check setting, its secrets (sealed again for the copy), tags and alert settings; not its history, incidents, badge, status pages, client links or maintenance windows. Counts toward the plan limit (403 `PLAN_LIMIT_REACHED`) and faces the same checks as creating it (a verified address for write methods and TCP monitors). Logged as `monitor.created` with `cloned_from` |
| `POST /monitors/:id/reset-stats` | → `{monitor}` with `stats_since` set to now: uptime, charts, reports, badges, status pages and client links count from then, and incidents resolved before it leave the monitor's page and public pages. Nothing is deleted. `DELETE` the same path to count the earlier history again (`stats_since: null`). Logged as `monitor.stats_reset` / `monitor.stats_restored` |
| `POST /monitors/:id/maintenance`, `DELETE` | owner only: start maintenance for this monitor now, or end its own maintenance early. See *Maintenance windows* |
| `POST /monitors/suggestions` | `{domain}` → `{domain, suggestions: [{kind, reason, recommended, already_monitored, monitor: {type, name, url, dns_record_type?}}]}`. Creates nothing; see *Set up from a domain* |
| `POST /monitors/bulk` | `{monitor_ids, action, check_interval_seconds?, lower_timeouts?, tag_ids?}` → `{updated}`. See *Tags and bulk actions* |
| `GET /monitors/:id/pings` | heartbeats only: the latest pings, newest first (`?limit=` 1–100, default 50) → `{pings: [{id, received_at, kind, exit_status, method, source_ip, user_agent, body, ignored, run_ms}]}` (`kind`: `start`, `success` or `fail`); 404 for a website monitor |
| `POST /monitors/:id/ping-token` | heartbeats only: a new ping address → `{monitor}`; the old one stops working at once |
| `GET /tags` | `{tags: [{id, name, color, monitor_count}]}`, sorted by name |
| `POST /tags` | `{name, color?}` → 201 `{tag}` |
| `PATCH /tags/:id` | `{name?, color?}`; `color: null` clears it |
| `DELETE /tags/:id` | 204; the tag's monitors are kept |

**Monitor fields.** `type` is `http` (a website or API, the default), `heartbeat` or `dns`, set on create and fixed after that. Editable: `name` (1–100), `url`, `method` (`GET` default, `HEAD`, `POST`, `PUT`, `PATCH`, `DELETE`, `OPTIONS`), `expected_status_codes`
(up to 10 exact codes from 100 to 599 and classes such as `"2xx"`, or null; null means any response below 400 is up. Codes are normalized: lower-cased,
classes first, then codes in order, dropping a code its class already covers. Responses always carry the list, `[]` for none. The older
`expected_status_code` (one code or null) still works on create and PATCH and is returned when the list is exactly one code, null otherwise; send
one or the other, or both when they agree, as a monitor read back and sent again does), `check_interval_seconds` (30–86400, at least the plan minimum: 300 on Free, 60 on Pro, 30 on Agency; default 60, or the plan minimum
when that is longer, so 30 s is only ever chosen), `timeout_seconds` (1–30 and **at most half the interval**, so 15 at 30 s; default 10), `slow_threshold_ms` (100–60000 and below the timeout, or null = off; see *Slow-response alerts*), `slow_usual` (boolean, default false: alert when
slower than usual instead of over a threshold; never together with `slow_threshold_ms`, a 400 on `slow_usual` saying "choose one"; not for DNS monitors or
heartbeats; and refused when the monitor is checked too rarely to learn, see *Slower than usual*) and `slow_checks` (2–10, default 3; switching modes without sending it sets the new mode's default, 5 for `slow_usual` and 3 for a threshold), `trace_context` (boolean, default false; see *Trace context*), `trace_url` (a trace link with `{trace_id}`, or null; see *Trace context*), `capture_failure_body` (boolean, default false; website, API and multi-step monitors only, a 400 otherwise; see *Failure snapshots*), `recheck` (`auto` default, `always` or `off`; see *Re-check before alerting*), `repeat_safe` (boolean, default false: a request that changes data, by POST, PUT, PATCH, DELETE or a GraphQL mutation, is safe to repeat every minute, so `check_interval_seconds` may be as low as 60 instead of 300 where the plan allows; the default interval stays 300. It covers only the request it was sent for: an update that changes the method, URL, body, GraphQL request or a step that writes, to another request that writes, drops it unless `repeat_safe` is sent again, and a monitor that only reads always has false), `tag_ids`, `alert_delay_minutes` (0–1440, default 0), `quiet_hours` (`{start, end, timezone}` or null; see *Alert routing, alert delay and quiet hours*) and `flap_suppression` (boolean, default true; see *Grouped alerts and flapping*). Read-only and ignored if sent: `flapping_since`, `slow_since`, `current_status`, `consecutive_*`, `last_*`,
`enabled` (use pause/resume), `organization_id`, `stats_since` (use reset-stats; null when the stats were never reset), `maintenance_until` (when the
maintenance covering it ends; null when none does) and `maintenance_endable` (a window covering only this monitor is active, so
`DELETE /monitors/:id/maintenance` would end it). `effective_check_interval_seconds` is what the scheduler will use: the stored
interval raised to the plan minimum, so a downgrade takes effect without rewriting data.

**API check fields.**

- `headers`: up to 20 `{name, value}` pairs (values up to 1024 characters, no line breaks). Names the checker controls are refused:
  `Host`, `Content-Length`, `Transfer-Encoding`, `Connection`, `User-Agent`, `Accept-Encoding` and similar. `Authorization` is refused
  too, because header values are returned by the API; use `auth`.
- `body`: up to 64 KB of text, only with `POST`, `PUT`, `PATCH` or `DELETE`. Sent as `application/json` when it is valid JSON,
  otherwise as `text/plain`, unless a `Content-Type` header is set.
- `graphql`: a GraphQL request in place of `body`, `{query, variables?, operation_name?}` (`docs/plan-graphql.md`). `query` is required;
  `variables` must be a JSON object; `operation_name` chooses the operation when `query` holds several (a 400 on `graphql.operation_name` when it
  is needed or names none of them). It is sent with `POST` (the default when `graphql` is given; another method is a 400 on `graphql`) as the JSON
  body `{"query", "operationName"?, "variables"?}`, within the 64 KB body limit, and can't be sent with a non-null `body` (400). HawkEye reads the
  query: a **query** is read-only (the plan's interval, no verified email, re-checked by `auto`), a **mutation** is a state-changing request (below),
  and a subscription, a schema or a document that isn't GraphQL is a 400 on `graphql.query`. Responses carry `body_format` (`text` or `graphql`)
  and, for a GraphQL request, `body: null` and `graphql: {query, variables, operation_name, operation}`, where `operation` (`query` or `mutation`) is
  read-only; other monitors have `graphql: null`. On PATCH, `graphql` replaces the request and sending `body` makes it a text request again.
  Most GraphQL servers answer errors with status 200, so add the check `{type: "json_path", path: "errors[0]", operator: "not_exists"}` (the app
  and MCP add it): it fails when `errors` lists anything, and passes when it is missing, `null` or empty.
- `auth`: `{type: "none"}`, `{type: "basic", username, secret}`, `{type: "bearer", secret}` or `{type: "header", header_name, secret}`.
  The secret is write-only: responses carry `{type, username?, header_name?, secret_set}`. On PATCH, omitting `secret` keeps the stored
  one as long as `type` is unchanged; `type: "none"` deletes it. Data exports never include it. It is stored encrypted (AES-256-GCM, bound to the monitor, key from
  `SECRETS_ENCRYPTION_KEY`); deleting a monitor erases its credentials, headers and body immediately.
- `assertions`: up to 10, all of which must pass after the status check. `{type: "body_contains" | "body_not_contains", value, ignore_case?}`
  searches the first 1 MiB of the body, exactly (capital letters included) unless `ignore_case` is `true`; `ignore_case` is dropped from
  `json_path` checks. `{type: "json_path", path, operator, value?}` parses the body as JSON (failing above 1 MiB);
  `path` looks like `data.items[0].status` (a leading `$.` is optional); `operator` is `equals`, `not_equals`, `contains` (substring
  of a string, or an element of an array), `exists`, `not_exists`, or a number comparison: `greater_than`, `greater_or_equal`, `less_than`
  or `less_or_equal` (`{path: "queue_size", operator: "less_or_equal", value: "500"}`). Strings compare as text, numbers numerically, and other values
  by their JSON form (`true`, `null`). A number comparison's `value` must be a number (`500`, `0.25`, `-3`, `1e6`; a 400 on `assertions[i].value`
  otherwise); the value at the path must be a JSON number or a string holding one (`"512"`), and anything else fails as "is not a number". Not allowed
  with `HEAD`. A failed assertion is recorded with `error_category: "assertion"`; its summary names the rule, never the value found.

**State-changing methods.** `POST`, `PUT`, `PATCH` and `DELETE` (except a GraphQL query) repeat a request that changes things on the target, so they need a **verified email address**
(otherwise 403 `EMAIL_NOT_VERIFIED`, when creating a monitor or switching an existing one to such a method) and a **check interval of at least 5 minutes**
(`check_interval_seconds` below 300 is a 400 on that field; the default for such a monitor is raised to 300 s). Read-only methods (`GET`, `HEAD`, `OPTIONS`) keep the plan's speed.

Validation errors for list items name the item, for example `headers[0].name` or `assertions[2].path`.

**Test request.** `POST /monitors/test-request` sends an unsaved website or API monitor's request once and returns the response, so checks can be
written from it (the monitor form's *Send test request*, where clicking a field of a JSON response adds a check). The body is the request part of a
monitor: `{url, method?, expected_status_codes?, timeout_seconds?, headers?, body?, auth?, assertions?, monitor_id?}`, validated as on create, with the
same field names. `monitor_id` (one of the organization's website or API monitors) lets an omitted `auth.secret` use that monitor's stored credential,
as saving the form would; nothing else is read from it. The answer is
`{"result": {success, status_code, response_time_ms, error_category, error_summary, content_type, final_url, timings}, "response": {body, truncated,
binary} | null, "checks": [{passed, message}]}`: `response` is null when no response arrived; `body` is the first 256 KB of the response as text (empty
and `binary: true` when it isn't UTF-8); `checks` has one entry per assertion, in order, all evaluated (a scheduled check stops at the first failure),
and is filled even when the status check failed. Nothing is stored or logged, and the answer is `Cache-Control: no-store`. It is session-only, needs a
verified address, shares the test runs' limits (per IP, and 60 an hour per organization) and stops after 25 seconds.

**URL rules.** `http`/`https` only, no credentials, ports 80/443 only, no `localhost`/`.local`/`.internal`/single-label hosts,
no literal private/loopback/link-local/metadata IPs. This is early feedback only; the real SSRF defense (DNS resolution and
dial-time validation) is in the checker (`internal/safehttp`). Editing the URL, method, headers, body or authentication resets health state to `unknown`.

### Re-check before alerting

When a healthy monitor fails a check, the same location checks it again `RECHECK_DELAY` later (15 s by default; 10 s for a monitor checked every
30 seconds, so the re-check comes before its next check) instead of waiting for the next scheduled check. A second failure confirms the outage at once; a success
clears the failure. The same goes the other way: when a down monitor's check first succeeds again, the same location checks it again
`RECHECK_DELAY` later, so the recovery is confirmed (and the incident closed) in seconds rather than at the next check, which for an hourly
monitor is an hour away. `recheck` chooses when this happens:

- `auto` (the default, for existing monitors too): only when every request is read-only, meaning `GET`, `HEAD`, `OPTIONS` or a GraphQL query for
  the monitor and for every step of a multi-step check. DNS monitors always qualify. A monitor that sends `POST`, `PUT`, `PATCH` or `DELETE` is not re-checked,
  so a request that may change data is never repeated unasked. This is decided at each failure from the current methods, so editing a `GET`
  monitor into a `POST` stops its re-checks.
- `always`: whatever the methods, for a request that is safe to repeat (a search, a persisted GraphQL query sent as a text body).
- `off`: never.

Heartbeat monitors are never re-checked; `recheck` other than `auto` is a 400 on them. There is at most one re-check per streak: a failure is
re-checked only while the monitor and that location are up, a success only while both are down (and only when `RECOVERY_THRESHOLD` is above 1).
None during maintenance, and none when the next scheduled check is due within twice the delay (30-second checks). Each location re-checks its own
failure or recovery, and most locations must still agree. Re-checks are listed in the check history with
`"recheck": true` but are left out of uptime, response times and slow-response streaks.

### Trace context

With `trace_context: true` (website, API and multi-step monitors only; a 400 on `trace_context` for other types, or alongside a `traceparent` header
of the customer's own, on the monitor or on any step), every check sends a W3C Trace Context header, `traceparent: 00-<trace id>-<span id>-01`: a new
random 128-bit trace ID and 64-bit span ID per check, marked sampled, so the request appears in the site's own tracing (OpenTelemetry, Jaeger, Datadog,
Honeycomb, Grafana and others) as the root of its trace. A multi-step check is one trace per run: every step sends the run's trace ID with its own span
ID. Test runs (`POST /monitors/test-workflow`, "Send test request") don't send it. The trace ID is kept with the result (`check_results.trace_id`) and
returned as `trace_id` in the check history, and the confirming check's is kept with the incident's failure snapshot. Off by default: for sites without
tracing it changes nothing, and for sites with it, each check becomes a trace they may pay to keep. The header follows redirects like any other request
header.

`trace_url` is a link to a trace in the customer's tracing tool, with `{trace_id}` where the ID goes, such as
`https://jaeger.example.com/trace/{trace_id}` (http or https, with a host, no user name or password, at most 500 characters; a 400 on `trace_url`
otherwise, and for monitors other than website, API and multi-step ones). HawkEye never fetches it: it fills in the ID to give `trace_url` on each check
history result and failure snapshot that has a trace ID, and a link in outage alerts. It can be saved while `trace_context` is off; `null` or `""`
removes it, and copying a monitor keeps it (`docs/plan-tracing.md`).

### OTLP export (HawkEye's spans in your tracing)

`internal/otlpexport`, migration `000077`, `docs/plan-tracing.md` step 3. Pro and Agency (`plans.otlp_export_enabled`). One endpoint per organization,
set by the owner: each check of a monitor with `trace_context` on is sent there as spans over OTLP/HTTP JSON (`POST <endpoint>`, service name
`hawkeye`), in the trace its `traceparent` started. Per check: a root span `HawkEye check: <monitor name>` (or `HawkEye multi-step check`) with
`hawkeye.monitor.id`, `hawkeye.monitor.name`, `hawkeye.location`, `hawkeye.check.result` and, on failure, `error.type` and the error summary as its status
message; a client span per request whose span ID is the one in its `traceparent` (so the site's server span is its child), named `METHOD host/path`
with `http.request.method`, `server.address`, `url.path`, `http.response.status_code` and a step's `hawkeye.step.name`; and the DNS lookup, connect,
TLS handshake and server wait under it, laid end to end. Never query strings, headers, bodies, saved values or credentials.

| Endpoint | Who | Notes |
|---|---|---|
| `GET /otlp-export` | any member, session | `{included, setting}`: whether the plan includes it, and `setting` `{endpoint, headers: [{name, set}], enabled, last_success_at, last_error, last_error_at}` or `null`. Header values are never returned |
| `PUT /otlp-export` | owner, session | `{endpoint, headers: [{name, value}], enabled}` → as `GET`. `endpoint`: https, a host, port 443, no user name, password, query or fragment, at most 500 characters; `/v1/traces` is added unless it ends with it. Up to 5 `headers` (a token name, not one HawkEye sets such as `Content-Type`, `Host` or `User-Agent`; a value of at most 1,024 characters, without line breaks), stored encrypted; a header without `value` keeps its saved value, unless the endpoint's host changed. `enabled` defaults to true, and turning on needs the plan (403 `PLAN_LIMIT_REACHED`, `limit_type: otlp_export`). Turning it off or changing the endpoint drops spans waiting to be sent, and a new endpoint forgets the last success and error. 400 with `endpoint`, `headers`, `headers[i].name` or `headers[i].value`. Recorded in the security log (the endpoint's host, never header values) |
| `DELETE /otlp-export` | owner, session | 204: removes the setting and the spans waiting. Recorded in the security log |
| `POST /otlp-export/test` | owner, session | `{ok, status, message}`: sends one span named `HawkEye test span` now and says what the endpoint answered (`status` 0 when it didn't answer); also kept as the last success or error. 409 `OTLP_EXPORT_NOT_SET`; 403 `PLAN_LIMIT_REACHED`; at most 30 an hour per organization |

Delivery: workers queue each check when it's recorded (at most 10,000 waiting per organization; more are dropped). The primary sends up to 100 checks of
one organization per request, through the same address rules as checks (public addresses only), without following redirects, with a 10-second
timeout. Any 2xx is success. 429, 502, 503, 504 and no answer are tried again after 10 s, 20 s, 40 s and 80 s (or the endpoint's `Retry-After`, at most
10 minutes), 5 attempts in all; other answers drop the batch. Spans waiting more than an hour are dropped. A plan that no longer includes the export
stops it: nothing more is queued or sent, and the setting is kept for when it's included again. Only hosted endpoints can be reached for now (no
private networks).

### Set up from a domain

`POST /monitors/suggestions` (`internal/discovery`) looks at a public site from HawkEye's servers and proposes monitors; the app shows them as a checklist
and creates the chosen ones with `POST /monitors`, so plan limits and validation are those of adding a monitor by hand. It is a POST so a link or
prefetch can't make HawkEye contact a site; with an API key it therefore needs a write key on a paid plan, like every POST. Over MCP,
`suggest_monitors` is a read tool and any key may use it. `kind` is, in this order:

- `website`: the home page, over https (or plain http when only that answers). `recommended` is false when it answered 4xx, which a monitor counts as
  down; a site that is down (5xx or no answer) is still recommended.
- `health`: the first of `/readyz`, `/healthz`, `/health`, `/api/health` that answers 2xx with a content type other than HTML. A site that answers a
  made-up path with 2xx (a single-page app, a catch-all route) is never credited with a health endpoint.
- `api`: `api.<registered domain>`, by the same health paths, or its root when that answers below 400. Left out when it does not exist or answer.
- `mail`: a DNS monitor on the registered domain's MX records, when it has any (a null MX is left out).

`already_monitored` is true when one of the organization's monitors checks the same URL (ignoring case and a trailing slash), or, for DNS, the same host
and record type. Only GET requests to those fixed paths are sent (User-Agent `HawkEye-Setup/1.0`), whatever path the input had, through the checker's
SSRF-safe client; no response body is kept or returned, and the domain is not stored. Limits: 10 a minute per IP and 30 an hour per organization (shared
with MCP), plus the free tools' per-host budget (5 fresh lookups per 10 minutes) and a 60 s cache. Errors are the free tools' (400 `INVALID_HOST`, 422
`HOST_NOT_FOUND` / `HOST_NOT_ALLOWED`, 429 `RATE_LIMITED` / `HOST_RATE_LIMITED`, 503 `BUSY`, 504 `HOST_TIMEOUT`).

### Tags and bulk actions

Tags group an organization's monitors, for example by client or project. Any member may manage them, on every plan. A tag `name` is 1–40
characters and unique in the organization regardless of case (409 `TAG_EXISTS`); `color` is `#rrggbb` or null. At most 100 tags per organization
(403 `TAGS_LIMIT`) and 10 per monitor. Monitors carry `tags: [{id, name, color}]`, sorted by name. `tag_ids` on create or PATCH must be the
organization's own tags (otherwise 400 on `tag_ids`). Deleting a monitor removes its tags; deleting a tag keeps its monitors. Data exports list
each monitor's tag names.

`POST /monitors/bulk` applies one `action` to up to 10,000 `monitor_ids`: `pause`, `resume`, `delete`, `set_interval` (with
`check_interval_seconds`), `add_tags` or `remove_tags` (with `tag_ids`), or `set_alert_timing` (with `alert_delay_minutes`, `quiet_hours`, or both: whichever is left out stays as it is on each monitor, and `quiet_hours: null` turns quiet hours off; validated like the single-monitor fields). It is **all or nothing**: if any listed monitor is missing, deleted or in
another organization the result is 404 and nothing changes, and if the action is not allowed for any of them (an interval below the plan's minimum,
403 `PLAN_LIMIT_REACHED`; below 5 minutes for a monitor using a state-changing method (1 minute when it has `repeat_safe`), or a monitor left with more than 10 tags, 400) nothing
changes either; nor below 60 s with a multi-step API check selected, or below twice the longest selected timeout (400 on `check_interval_seconds` and `lower_timeouts`; send `lower_timeouts: true` to have those
timeouts lowered to half the interval in the same change, multi-step checks aside).
`set_interval` changes website and DNS monitors only: a heartbeat's period follows its job's schedule, so heartbeats in the selection keep theirs. Repeated ids count once; `updated` is how many monitors were changed. The same rules as the single-monitor endpoints apply
(resume makes a monitor due at once; delete erases credentials, closes open incidents without alerts and frees plan slots).

## Team

An owner can invite colleagues to the organization, up to the plan's seats (`max_team_members`: Free 1, Pro 3, Agency 5). An invitation is an emailed link, valid for 7 days, bound to one address. Whoever follows it signs in (or creates an account) with **that** address, which must be **verified**, and joins as a `member`. A member can see and manage monitors and incidents like any member; owner-only actions (billing, alert recipients, status page, maintenance, domains, branding, and the team itself) stay with the owner. An organization has exactly one owner, who cannot be removed and cannot leave.

A pending invitation holds a seat, so an owner cannot send more invitations than there are seats. Accepting, canceling or letting one expire frees or uses the seat. If the plan shrinks (a downgrade) after an invitation was sent, nobody new can join until there is room; existing members are never removed automatically.

| Method & path | Who | Notes |
|---|---|---|
| `GET /organizations/:id/invitations` | owner | `{invitations: [{id, email, created_at, expires_at}]}`, pending only (expired ones are not listed) |
| `POST /organizations/:id/invitations` | owner, verified email | `{email}` → 201 `{invitation}`. Emails the link to that address. Sending to an address that is already invited replaces the link (the old one stops working) and needs no extra seat. 400 `VALIDATION_ERROR`, 409 `ALREADY_MEMBER`, 403 `PLAN_LIMIT_REACHED` (`limit_type: "team_members"`), 429 (per IP, and per target address per hour), 503 `INVITE_UNAVAILABLE` when the email could not be sent (nothing is saved) |
| `POST /organizations/:id/invitations/:invitationID/resend` | owner, verified email | 200 `{invitation}` with a new link and a fresh 7 days; the old link stops working |
| `DELETE /organizations/:id/invitations/:invitationID` | owner | 204. The link stops working at once and the seat is freed |
| `POST /invitations/preview` | – (no login) | `{token}` → `{invitation: {organization_name, email}}`, so the page can say what the link is for and which address to use. Changes nothing. 400 `INVALID_TOKEN` for an unknown, used, revoked or expired link |
| `POST /invitations/accept` | session | `{token, alerts?}` → `{organization, alerts?}` with the caller's role. With `alerts: true` the member's own (verified) address is added to the organization's alert recipients, linked to their membership; `alerts` in the reply is `added`, `already` (the owner had added that address: it is now confirmed and linked) or `full` (no room: they still join, and the owner is told). The owner is emailed whenever someone joins. 400 `INVALID_TOKEN`; 403 `INVITATION_EMAIL_MISMATCH` (signed in with a different address; the link is **not** used up); 403 `EMAIL_NOT_VERIFIED` (the account has not confirmed the address); 403 `PLAN_LIMIT_REACHED` (no seat left after a downgrade) |
| `POST /organizations/:id/transfer` | owner, verified email | `{user_id, confirm_name}` → 204. Makes a current member the owner and the caller a member. `confirm_name` must be the organization's name (case and surrounding spaces ignored), else 400 `VALIDATION_ERROR`; 404 for someone who is not a member; 409 `NEW_OWNER_NOT_VERIFIED` when the member has not confirmed their email address. Both people are emailed (the old owner with a "if this was not you" notice). The payment provider's customer email is changed to the new owner's, so receipts and invoices follow; if the provider cannot be reached the transfer still stands and the address can be changed in the billing portal. Rate-limited |

**Roles.** Every organization has exactly **one owner** (a unique index enforces it); ownership changes only by transfer. Members see everything and may add or change monitors; billing, alert recipients, status pages, domains, maintenance windows and the team are the owner's. A member may turn off or remove **their own** alert address (`PATCH`/`DELETE /notification-settings/:id` on the entry linked to their account; any other entry is a 404 for them). When a member is removed or leaves, their linked alert address is deleted with the membership, so they stop receiving the organization's alerts.

Only a SHA-256 hash of each link's token is stored. The link is the only thing that authorizes a preview; accepting needs the token, a session, the matching address, and a verified address, so a leaked link is useless to anyone who does not own the mailbox.

## Incidents

An incident opens when a monitor's outage is confirmed (consecutive failures, `FAILURE_THRESHOLD`) and resolves when it has recovered
(`RECOVERY_THRESHOLD` consecutive successes; the second usually comes from the immediate re-check, see *Re-check before alerting*). Only checks
close an incident: posting an update with `status: "resolved"` announces it on status pages but leaves the incident open until the checks
confirm the recovery. `started_at` is the time of the first failed check of the confirming streak and `resolved_at` the time of the first
successful check of the recovery streak. At most one incident is open per monitor (enforced by a
database index). Deleting a monitor closes its open incident silently.

| Method & path | Notes |
|---|---|
| `GET /incidents` | organization-wide, newest first. Query: `status` (`open`/`resolved`), `from`, `to` (RFC 3339, on `started_at`), `limit` (1–100, default 25), `offset` |
| `GET /monitors/:id/incidents` | same filters for one monitor; 404 if it belongs to another organization |
| `GET /incidents/:id/snapshot` | the incident's failure snapshot (below); 404 when it has none or belongs to another organization. Open to API keys |
| `GET /incidents/:id/related` | the organization's other outages that share a cause with this one, grouped by what they share (below); 404 when it belongs to another organization. Open to API keys |
| `GET /incidents/:id/snapshot/body` | the opt-in body excerpt, `{body: {text, truncated}}`, `Cache-Control: no-store`; 404 when none was kept or it was cleared. **Session only** (`SESSION_REQUIRED` for API keys and connected apps) |

Incident: `{id, monitor_id, monitor_name, started_at, resolved_at, status, cause_category, summary, duration_seconds, update_count, flapping, alerts_paused, has_snapshot, has_analysis, related_count, before_stats_reset}`
(`duration_seconds` is the elapsed time so far while open; `update_count` is how many updates have been posted on it; `flapping`: the monitor was
flapping when it began; `alerts_paused`: so no outage or recovery alert was sent for it, see *Grouped alerts and flapping*; `has_snapshot`: see
*Failure snapshots*; `has_analysis`: see *AI incident analysis*; `related_count`: see *Related outages*; `before_stats_reset`: it was resolved before its
monitor's stats were reset, so `GET /monitors/:id/incidents`, status pages and client links leave it out).

### Related outages

When an outage is confirmed, HawkEye notes what it might share with the organization's other outages: its server address and network, its
domain, the CDN or host its response headers name and how that provider answered, and how the check failed (`docs/plan-shared-cause-grouping.md`).
`GET /incidents/:id/related` returns the outages that share one of those and started within 30 minutes of it, open or resolved:
`{related: [{key, kind, shared, incidents: [{id, monitor_id, monitor_name, started_at, resolved_at, status}]}]}`. Groups come strongest first
(`kind`: `provider_answer`, `server`, `domain`, `network`, `provider`, `failure`), each outage appears once (under the strongest thing it shares),
oldest first, and there are at most 50 outages in all. `key` is the shared thing in a short form (`ip:203.0.113.7`, `net:203.0.113.0/24`,
`domain:example.com`, `provider:cloudflare:502`, `provider:vercel`, `fail:dns`), and `shared` says it for people ("On the same server (203.0.113.7)").
Monitors behind a recognized CDN or host never share a server: those providers' addresses are shared by their customers. Incidents from before
2026-12-05 have none. `get_incident` in MCP returns the same as `related_outages`.

### Failure snapshots

When an outage of a website, API or multi-step monitor is confirmed, the incident keeps what the confirming check saw (heartbeat and DNS incidents
have none, nor do incidents from before 2026-11-27). Snapshot:

```json
{"checked_at": "…", "region": "primary", "step_index": null, "step_name": null,
 "facts": {"status_code": 502, "final_url": "https://example.com/health", "content_type": "text/html", "size_bytes": 1200,
           "headers": [{"name": "Server", "value": "cloudflare"}], "server_addr": "198.51.100.9",
           "cert_expires_at": "…", "cert_issuer": "R11", "timings": {"dns_ms": 12, "connect_ms": 31, "tls_ms": 48, "wait_ms": 2410, "redirects": 0}},
 "changes": [{"field": "status", "before": "200", "after": "502"}, {"field": "timing", "name": "wait", "before": "180 ms", "after": "2.4 s"}],
 "locations": [{"region": "eu-central", "name": "Amsterdam", "status": "down", "error": "Received HTTP 502", "checked_at": "…"}],
 "has_body_excerpt": false, "body_excerpt_cleared_at": null, "body_requested": false, "body_binary": false,
 "trace_id": "0af7651916cd43dd8448eb211c80319c", "trace_url": "https://jaeger.example.com/trace/0af7651916cd43dd8448eb211c80319c"}
```

- `facts.status_code` is 0 (left out) when no response arrived; the rest says how far the check got. `size_bytes` is -1 when unknown, with
  `size_at_least` when reading stopped at a limit. Headers come from a fixed allowlist (`docs/security.md#failure-snapshots`), never cookies or
  credentials. For a multi-step check, `facts` are the failing step's, named by `step_index` (0-based) and `step_name`.
- `changes` compares with the last good response **of the same location** (forgotten when the request or the locations are edited): `status`, `server_addr` (only a move to another /24
  or /48: load balancers rotate within one), `final_url`, `content_type`, `certificate`, `header` (with `name`; volatile ones such as `Age` and request
  IDs never count), `size` (more than halved, or grown by half) and `timing` (the phase that grew most, when over twice its 7-day average and at least
  100 ms longer). At most 6, most telling first; empty for a monitor with no good check yet.
- `locations`: each location's latest result, for monitors checked from several.
- `trace_id`: the trace ID the confirming check sent (monitors with `trace_context` on; null otherwise, and for incidents from before 2026-12-16), and
  `trace_url` the monitor's current trace link with it filled in (null without one).
- With `capture_failure_body` on, a failed check that got a text response also keeps its first 4 KB, with the monitor's credentials (basic authentication also in its encoded form), header values and request body (and each string in it)
  (and a workflow's secrets and saved values) replaced by `[hidden]`, encrypted, and cleared 30 days after the incident resolves. It is returned only by
  the session-only `/snapshot/body`, never in alerts, webhooks, MCP or reports.

### Incident updates

Notes the team posts on an incident ("Investigating", "Fixed"). They appear under the incident on every **published** status page that lists its monitor,
newest first, with their status, text and time, never who posted them. They are plain text: neither the API nor the page turns them into markup or links
(migration `000032`). Every plan includes them.

| Method & path | Who | Notes |
|---|---|---|
| `GET /incidents/:id/updates` | any member | `{updates: [{id, incident_id, status, message, author_email, created_at}], status_pages: [{title, slug}]}`, newest first. `status_pages` are the published pages that show these updates (empty: only the team sees them). `author_email` is null once that account is gone |
| `POST /incidents/:id/updates` | owner | `{status, message}` → 201 `{update}`. `status`: `investigating`, `identified`, `monitoring` or `resolved` (a label only: the incident still opens and resolves from the checks). `message`: 1–1,000 characters after trimming; `\r\n` becomes `\n`; control and text-direction characters are refused (400 `VALIDATION_ERROR` on `message`). At most 50 per incident. Works on open and resolved incidents. Rate-limited per IP |
| `DELETE /incidents/:id/updates/:updateID` | owner | 204 |
| `POST /incidents/:id/updates/draft` | owner, session | `{status}` → `{message}`: a first draft for that status, written by AI, **not** posted (see *AI-drafted updates*) |
| `GET /ai-drafts` | any member, session | `{available, included, enabled, model}`: the server has a model configured, the plan includes drafts, and the owner turned them on |
| `PUT /ai-drafts` | owner, session | `{enabled}` → as `GET`. Turning on needs the plan (403 `PLAN_LIMIT_REACHED`, `limit_type: ai_drafts`) and a configured model (503 `AI_DRAFTS_UNAVAILABLE`). Recorded in the security log |

Another organization's incident, or a malformed id, is a 404. Posting or deleting clears the server's cache of public pages, so the next request shows the
change; a browser that already loaded a page may keep its copy for up to 30 seconds (`Cache-Control: max-age=30`). Updates go when their incident does
(retention, or deleting the monitor or the account), are in the account export, and stay without an author when that person's account is deleted.

**AI-drafted updates** (`internal/incidentdraft`, migration `000042`). On Pro and Agency (`plans.ai_drafts_enabled`), once the owner turns them on
(`organizations.ai_drafts_enabled`, off by default), `POST …/updates/draft` asks **Claude Haiku 5.5** (`claude-haiku-5-5`, effort `low`) for a draft of
the chosen status and returns it; the owner edits it and posts it with `POST …/updates` as usual. Drafts are never stored or posted by HawkEye. Sent to the
model: the monitor's name and kind, the incident's start, end and duration, HawkEye's failure category and summary, the distinct HTTP status codes and
check locations of its failed checks, the updates already posted, and, when an AI analysis of the incident is `done` with `medium` or `high`
confidence, its category in a customer's words (`incidentdraft.CauseKind`, as `likely_cause_kind`; never the analysis's text). Never the monitor's
address, request settings, credentials or response content. The prompt treats all of it as data (names and earlier updates are typed by people; summaries may come from the monitored site). Errors:
409 `AI_DRAFTS_OFF` (not turned on), 403 `PLAN_LIMIT_REACHED` (`ai_drafts`, checked on every draft, so a downgrade stops it at once), 422
`DRAFT_DECLINED` (the model declined; there is no fallback model for Haiku), 503 `AI_DRAFTS_UNAVAILABLE` (no `ANTHROPIC_API_KEY`, or the model
could not be reached). Limits: per IP, and 60 drafts an hour per organization. Session only: API keys and MCP get `SESSION_REQUIRED`.

### AI incident analysis

`internal/incidentanalysis`, migration `000059`, `docs/plan-ai-incident-analysis.md`. Once the owner turns it on (`organizations.ai_analysis_enabled`, off
by default), the worker asks **Claude Haiku 5.5** (`claude-haiku-5-5`, effort `low`, structured output) for the likely cause of each confirmed outage
that has a failure snapshot, and stores it with the incident. Not for outages a flapping monitor's "flapping" alert covered.

| Endpoint | Who | Notes |
|---|---|---|
| `GET /ai-analysis` | any member, session | `{available, included, enabled, limit, used, model}`: the server can run analyses, the plan includes some, the owner turned it on, and this calendar month's (UTC) allowance and usage |
| `PUT /ai-analysis` | owner, session | `{enabled}` → as `GET`. Turning on needs a configured model (503 `AI_ANALYSIS_UNAVAILABLE`) and a plan with analyses (403 `PLAN_LIMIT_REACHED`, `limit_type: ai_analyses`). Recorded in the security log |
| `GET /incidents/:id/analysis` | open to API keys | `{analysis: {status, category, likely_cause, evidence, next_step, confidence, model, requested_at, finished_at, my_vote}}`; `my_vote` is the caller's `{helpful, reason, note, at}` on this run, or null. 404 when it has none |
| `POST /incidents/:id/analysis` | any member, session | 202 `{analysis}` with `status: pending`: asks for one (the first, or a new one replacing the last), run in the background. 409 `AI_ANALYSIS_OFF`, `NO_SNAPSHOT`, `ANALYSIS_IN_PROGRESS`; 403 `PLAN_LIMIT_REACHED` when the month's analyses are used up; 503 `AI_ANALYSIS_UNAVAILABLE` |
| `PUT /incidents/:id/analysis/vote` | any member, session | `{requested_at, helpful, reason, note}` → 204: whether this run helped. `reason` (`wrong_cause`, `too_vague`, `nothing_new`, `other`) and `note` (at most 280 characters) are optional and only for `helpful: false`. One vote per person per run; voting again replaces it. 409 `ANALYSIS_CHANGED` when `requested_at` isn't the current run (it was asked for again), `ANALYSIS_NOT_DONE` when it isn't finished. Read on the staff page |

`status` is `pending` or `running` (poll until it isn't), `done` (the fields are set), `declined` (the model declined), `failed` (the model couldn't be
reached after 3 attempts), `over_limit` (the month's allowance was used up when the run started) or `off` (turned off, or no longer in the plan, before
it ran). `category` is one of `origin_server`, `cdn_or_proxy`, `dns`, `tls_certificate`, `network`, `slow_response`, `application_error`,
`content_changed`, `authentication`, `rate_limited`, `unknown`; `likely_cause` and `next_step` are at most 200 characters, `evidence` at most 3 items of
160; `confidence` is `low`, `medium` or `high`. Every run, automatic or asked for, counts against `plans.max_ai_analyses` (Free 25, Pro 250, Agency
1,000 a calendar month, UTC) when it starts; declined and failed runs are given back. At most 30 runs an hour per organization (more wait). Sent to the
model: the snapshot's facts without addresses, related outages, a deploy or maintenance window that ended in the hour before the outage (its
kind and timing, never its name or note), and a DNS record change of the same domain seen by a DNS monitor in the 24 hours before (its record type,
timing and status, never its values), and the monitor's own outages in the 30 days before (counts and earlier analyses' categories), so an
analysis may cite them (see `docs/security.md#ai-incident-analysis-outbound-to-anthropic`). Recovery alerts carry the
analysis when one is done (email facts, a chat line, webhook `incident.ai_analysis: {category, likely_cause, next_step, confidence}`).

## Reports, history and the dashboard

All report endpoints are tenant-scoped (a monitor from another organization is a 404) and **bounded**: no endpoint returns unbounded history.

**Time range.** Either `range=24h|7d|30d|90d|365d|730d` (default `24h`) or an explicit `from` and `to` (RFC 3339, together, not combined with `range`).
`to` is capped at now, a window may not exceed 731 days, and history older than the plan's retention does not exist, so `from` is clamped to
the retention cutoff. Every response echoes the effective window: `range: {from, to, preset, clamped_to_retention, retention_days}`; when
`clamped_to_retention` is true the UI tells the user their plan keeps less history than they asked for.

| Method & path | Notes |
|---|---|
| `GET /monitors/:id/uptime` | `{range, uptime}` (see below) |
| `GET /monitors/:id/response-times` | `{range, bucket_seconds, points: [{t, avg_ms, max_ms, checks, failed}]}`. At most 150 points: the bucket width (1 min up to 5 days) is chosen from the window. Buckets with no checks are **omitted**, so charts show gaps rather than zeros. `avg_ms`/`max_ms` cover successful checks only and are null for a bucket that only had failures |
| `GET /monitors/:id/results` | check history, newest first: `{range, results: [{id, checked_at, success, http_status_code, response_time_ms, error_category, error_summary, region, recheck, timings, steps, trace_id, trace_url}], total, limit, offset}`; `limit` 1–200 (default 50). A monitor checked more often than once a minute keeps individual results for 30 days (`rollups.RawRetention`), and so does every monitor on a plan with `individual_results_days`; its uptime, charts and reports still cover the plan's history |
| `GET /dashboard/summary` | `{range, summary: {monitors: {total, up, down, pending, paused}, open_incidents, uptime, certificates, certificates_tracked, domains, domains_tracked, generated_at}}`. `certificates` lists up to five enabled HTTPS monitors whose certificate expires within 30 days or already has (`{monitor_id, monitor_name, expires_at, days_remaining, status: expiring|expired}`, soonest first); `certificates_tracked` counts monitors with a known expiry. `domains` is the same for tracked domains (`{domain_id, name, expires_at, days_remaining, status}`); `domains_tracked` counts those within the plan's limit that have a known expiry. Counts and open incidents are *current*; `uptime` follows the range. Paused wins over status in the counts; deleted monitors are excluded |
| `GET /dashboard/recent-incidents` | `limit` 1–20 (default 5) |
| `GET /dashboard/response-times` | same shape as the per-monitor series, averaged across all live monitors |

**Uptime** — `{from, to, clamped_to_retention, total_checks, successful_checks, failed_checks, uptime_percent, insufficient_data, min_checks, avg_response_ms, avg_timings, method: "check_based"}`

**Timing breakdown.** A website or API check's `timings` is `{dns_ms, connect_ms, tls_ms, wait_ms, redirects}`: looking up the host name (0 for
an address), opening the connection, the TLS handshake (0 for `http://`) and the server's wait from sending the request to the first byte of the
response, each summed over every connection the check made (one per redirect), plus the number of redirects. The four add up to almost all of
`response_time_ms`. A failed check keeps the phases it got through, the one it was stuck in counting up to the failure. `null` for DNS monitors,
heartbeats and results from before it was measured; a multi-step check has none of its own, and each entry of its `steps` carries its own
`timings`. `avg_timings` is `{dns_ms, connect_ms, tls_ms, wait_ms, other_ms, checks}`: the averages over the `checks` successful checks that have a
breakdown (re-checks left out), or `null` when there are none; `other_ms` is the rest of `avg_response_ms`, set only when every successful check in
the range has a breakdown. A slowdown's alert (and the monitor's `slow_cause` while it lasts) names the phase that accounts for at least half of the
extra time compared with the monitor's week before the slowdown, given at least 10 measured checks.

> uptime % = successful checks ÷ completed checks × 100, over the window

- It is *check-based*, not continuous: only completed checks are counted. Periods when a monitor was paused, or when a check was late, never ran or was
  canceled by a shutdown, produce no result and are therefore outside the denominator.
- The percentage is **truncated** to three decimals, never rounded up, so it reads 100 only when every completed check succeeded.
- With fewer than 5 completed checks (`min_checks`), `uptime_percent` is `null` and `insufficient_data` is true.
- Organization-wide figures use only live (non-deleted) monitors. A failed check of any kind counts as a failure, including `blocked` and `timeout`.

## Plans and billing

`GET /plans` (public) → `{plans, billing_enabled, annual_billing_enabled}`. Each plan has `monthly_price_cents` and `annual_price_cents` (the price of a year paid at once,
or null when the plan is not sold yearly); `annual_billing_enabled` says whether yearly checkout is available on this server. `max_regions` is the
plan's own limit, even above the locations running today (a single-location installation returns 1); `GET /regions` gives what a monitor can use now. Billing details and the Stripe setup are in `docs/billing.md`.

| Method & path | Who | Notes |
|---|---|---|
| `GET /billing/subscription` | any member | `{subscription: {billing_enabled, annual_billing_enabled, plan, status, paid_access, billing_interval, cancel_at_period_end, current_period_end, can_manage, has_subscription, purchase_event_id}, usage}`. `billing_interval` is `month` or `year` while the plan is paid for, else null. `purchase_event_id` (while paid, else null) is the id the web app sends with the OpenAI Ads pixel's `subscription_created`, shared with the server's report of the purchase. `plan` is the plan whose limits apply now; `status` is `active`, `trialing`, `past_due`, `canceled` or `incomplete` |
| `POST /billing/checkout-session` | owner, verified email | `{plan: "pro"\|"agency", interval?: "month"\|"year"}` → `{url, conversion_event_id}` (Stripe-hosted Checkout; `conversion_event_id` is sent with the pixel's `checkout_started`, the same id the server reports the checkout with). Only the plan name and interval (default `month`) are read; price and organization come from the server. Grants nothing. 409 `ALREADY_SUBSCRIBED`, 400 validation (including `interval: "year"` while yearly billing is not configured), 503 `PLAN_UNAVAILABLE` while that price disagrees with the plans table, 503 `BILLING_NOT_CONFIGURED` |
| `POST /billing/portal-session` | owner, verified email | → `{url}` (customer portal). 409 `NO_BILLING_ACCOUNT` before a first checkout |
| `POST /billing/cancel-subscription` | owner, verified email | schedules cancellation at period end; access continues until then. 409 `NO_ACTIVE_SUBSCRIPTION` |
| `POST /billing/sync` | owner | re-reads the subscription from the provider (repair after missed webhooks) |
| `POST /webhooks/stripe` | Stripe | raw JSON body + `Stripe-Signature`. 200 `{received, duplicate}`; 400 `INVALID_SIGNATURE`; 503 when webhooks are not configured. No session/CSRF |

Provider failures return 502 `BILLING_PROVIDER_ERROR` with a generic message.

## Alert recipients (notification settings)

Each owner's own address is a recipient from registration; it starts receiving alerts when the account email is verified.
Alerts go only to destinations that are **enabled and verified**, and only for the monitors a destination is routed to (see *Alert routing* below).

When an email address becomes verified (the owner's own, with the account; anyone else's, from its confirmation link) the outages still open at that
moment are alerted to it, as if they had just been confirmed: routing, alert delays and quiet hours apply, and nothing is sent for a monitor that is
flapping, paused or in maintenance. A recovery goes only to the destinations that were alerted about the outage, so a destination added during an
outage doesn't hear about its end; the same goes for slow responses, DNS changes and flapping.

| Method & path | Who | Notes |
|---|---|---|
| `GET /notification-settings` | any member | `{notification_settings: [{id, user_id, channel, destination, enabled, verified, monitor_scope, tag_ids, created_at}], max, telegram_bot, alert_grouping}`; `telegram_bot` is the @name (without @) of HawkEye's bot when chats can be connected through it, else `""`; `alert_grouping` is whether alerts that arrive together are grouped (default true) |
| `PUT /notification-settings/grouping` | owner | `{enabled}` → `{alert_grouping}`; recorded in the security log (`organization.alert_grouping_changed`) |
| `POST /notification-settings` | owner, verified email | `{channel?, destination, bot_token?, region?, token?}`; `channel` is `email` (default), `slack`, `discord`, `teams`, `telegram`, `pagerduty`, `ntfy` or `webhook`. **ntfy:** `destination` is a topic name on ntfy.sh (`[-_A-Za-z0-9]`, up to 64 characters, not starting with `up`, which ntfy keeps for UnifiedPush) or a topic URL `https://<server>/<topic>` (port 443, a host name, no query); `token` is an optional ntfy access token (`tk_…`, 32 characters), sent as `Authorization: Bearer`. The label shown is the server and the topic's last four characters ("ntfy.sh topic ending a91f", plus ", with a token"). A test message is posted first; a refused token (401) or a topic reserved by another account (403) is a 400 that says so. **Email:** your own address is verified at once; any other address is emailed a confirmation link and gets no alerts until confirmed. **Slack / Discord / Teams / webhook:** `destination` is an `https://` URL (no IP addresses, port 443 only). Slack: `https://hooks.slack.com/services/…`; Discord: `https://discord.com/api/webhooks/<id>/<token>` (also `discordapp.com`, `ptb.`/`canary.discord.com`, `/api/v<n>/…`; a `?thread_id=` query is kept); Teams: a Workflows webhook (`https://….logic.azure.com/workflows/…` or `https://….powerplatform.com/…/workflows/…`; retired Office 365 connector URLs are refused). **Telegram (own bot):** `bot_token` is the token from @BotFather and `destination` the chat ID (a number such as `-1001234567890`, or `@channelname`); errors name `bot_token` or `destination`. To use HawkEye's bot instead, see `telegram-link` below. **PagerDuty:** `destination` is the 32-character integration key of an Events API v2 integration and `region` is `us` (default) or `eu`; it is stored as the sealed enqueue URL (`https://events[.eu].pagerduty.com/v2/enqueue`, key moved into the body when sending) and listed as `US service, key ending abcd`. The test triggers an `info` incident and resolves it at once; a 400 from PagerDuty is explained as a wrong key or region. See *PagerDuty alerts*. A test message is delivered first and nothing is saved unless the receiver accepts it (400 `VALIDATION_ERROR` naming the reason; for Telegram with a hint such as "check the chat ID"). The URL (for Telegram, the Bot API URL holding the token) is stored encrypted and listings show only its host (`hooks.slack.com/…`), or `chat <id>` for Telegram. A webhook also returns `signing_secret` **once**. Rate-limited. 409 `DESTINATION_EXISTS`, 403 `NOTIFICATION_SETTINGS_LIMIT` (max 10) |
| `POST /notification-settings/telegram-link` | owner, verified email | 201 `{telegram_link: {bot, code, chat_url, group_url, channel_url, expires_at}}`: a one-time code (15 minutes; a new link cancels the previous one) that connects a Telegram chat through HawkEye's bot. `chat_url` (`t.me/<bot>?start=<code>`) connects a private chat, `group_url` (`?startgroup=`) a group; for a channel, add the bot as an admin (`channel_url`) and post `/connect <code>` there. The chat appears in the list as a verified `telegram` destination named after the chat, once someone taps Start. 503 `TELEGRAM_UNAVAILABLE` when the bot is not configured or not reached yet; 403 `NOTIFICATION_SETTINGS_LIMIT` when the list is full |
| `POST /notification-settings/:id/test` | owner, verified email | Sends a test to one **confirmed** recipient → 204. **Email:** the "HawkEye test alert" email (gold, says nothing is wrong, names who asked); at most `EMAIL_ACTION_LIMIT_PER_HOUR` per address per hour, then 429 `RATE_LIMITED` with `Retry-After`. **Webhook / chat:** a test message (signed for webhooks); 400 if it is not delivered. An address that has not confirmed → 409 `NOT_VERIFIED` (nothing is sent). Works on a recipient that is turned off (it tests delivery, not the switch); another organization's id is a 404. |
| `PATCH /notification-settings/:id` | owner; a member for their own address | `{enabled}` only; to change an address, delete and re-add |
| `PUT /notification-settings/:id/routing` | owner | `{monitor_scope: "all"\|"tags", tag_ids}` → `{notification_setting}`. `all` (the default) is every monitor plus account-wide alerts; `tags` needs at least one of the organization's own tags (400 otherwise) |
| `GET /notification-settings/coverage` | any member | `{uncovered_monitors: [{id, name}], fallback_available}`: monitors no destination is routed to, and whether the fallback can reach anyone |
| `DELETE /notification-settings/:id` | owner; a member for their own address | 204 |
| `POST /notification-settings/:id/resend-confirmation` | owner, verified email | 202; older links stop working |
| `POST /notification-settings/confirm` | public | `{token}` from the confirmation email → 204; single use, valid 48 h |

### Alert routing, alert delay and quiet hours

**Routing.** A destination gets alerts for every monitor (`monitor_scope: "all"`, the default) or only for monitors carrying one of its tags (`"tags"`), so an
agency can send each client only that client's alerts. Account-wide alerts that belong to no monitor (domain expiry) go to the `all` destinations. When
routing would leave an alert with no destination, it goes instead to the **team's own email addresses** (email destinations that belong to a current
member), never to every destination: those can include other clients. With no such address the alert reaches nobody, which
`GET /notification-settings/coverage` (and a warning on the Notifications page) reports beforehand. Deleting a tag removes it from destinations; a
destination left with no tags receives nothing until it is changed.

**Alert delay** (`alert_delay_minutes` on a monitor, 0–1440, default 0): an outage alert is sent only once the outage has lasted that long, counted from its
first failed check. **Quiet hours** (`quiet_hours: {start: "HH:MM", end: "HH:MM", timezone}` or null; `end` before `start` crosses midnight; an IANA time
zone; start and end must differ): every day in that window the monitor's outage, recovery, slow-response and certificate alerts are held and sent when it
ends. Slow-response and certificate alerts ignore the delay. If the problem ends while its alert is still held, the alert is canceled
(`status: skipped`, `suppressed: ended_while_held`) and that destination gets no "recovered" or "back to normal" either. An alert that was never held but is
simply late (a stopped dispatcher) is never canceled. Held alerts keep the schedule they were given; changing the settings affects later alerts only.

### Grouped alerts and flapping

**Grouping** (on by default; the owner turns it off with `PUT /notification-settings/grouping`). Alerts are grouped per destination and per kind
(`outage`, `recovery`, `flapping`, `flapping_ended`). The first alert of a kind to a destination is sent as soon as it is due, as always. One that falls
due within `ALERT_GROUP_WINDOW` (2 minutes) of the last one sent there is held until that window has passed, then sent with every other alert of that
kind due for that destination, as **one message** listing them (the email names up to 25 monitors, chat messages 10, and counts the rest). Alerts due at
the same moment, such as several held by quiet hours, are sent together too. An alert is held at most once, and a held alert is always sent even if its
monitor recovers first. Routing decides first, so a client's destination only lists that client's monitors. **Webhooks and PagerDuty are never grouped**:
they get one event per alert. Slow-response, certificate, domain and DNS change alerts aren't grouped.

**Flapping** (`flap_suppression` on a monitor, default true). A monitor's third outage within an hour opens a **flap episode** (`flapping_since` on
the monitor) and sends one `flapping` alert instead of its outage alert, outside quiet hours and without the alert delay. While it lasts, each outage
is still an incident (`flapping: true`, `alerts_paused: true`) and counts in uptime, but sends no outage or recovery alert. The episode ends:

- **settled**: no open incident, and the last one ended 30 minutes ago: one `flapping_ended` alert.
- **stayed down**: an outage of the episode has lasted 15 minutes, or four check intervals if longer. Its ordinary `outage` alert is sent (saying the
  monitor had been flapping), `alerts_paused` turns false, and its recovery is alerted as usual.
- **ended**: `flap_suppression` was turned off (an outage still open is alerted at once, as for *stayed down*) or the monitor paused (one
  `flapping_ended` alert).

Nothing is decided during a maintenance window. PagerDuty uses one dedup key per episode (`hawkeye:flapping:<episode>`): `flapping` and the outage of
an episode that stayed down trigger it, `flapping_ended` and that outage's recovery resolve it.

## Check locations

| Method & path | Who | Notes |
|---|---|---|
| `GET /regions` | any member | `{regions: [{code, name, country?}], primary, max_regions}`: the installation's locations and how many one monitor may use on the caller's plan (never more than exist). A single-location installation returns one region |
| `GET /monitors/:id/regions` | any member | `{regions: [{region, name, country?, status, last_checked_at, last_error}]}`: the locations the monitor runs in now (in the order chosen), each with its own status (`unknown`, `up`, `down`). `country` (both endpoints) is the location's two-letter country code, for its flag, when configured |

Monitors have `regions` (create and PATCH accept it; `[]` means the primary location only). An unknown or repeated code is a 400 `VALIDATION_ERROR`; more than the plan allows is 403 `PLAN_LIMIT_REACHED` with `limit_type: "regions"`. A monitor is down while a **majority** of its locations are down. Check results carry `region`.

### Private locations

Agents the organization runs in its own network (`internal/privatelocations`, `docs/plan-private-locations.md`). Listing is
open to members and API keys; everything else is the owner's and session-only, because creating a location or a key shows an agent key, which
is never readable again (only its `prefix`).

| Method & path | Who | Notes |
|---|---|---|
| `GET /private-locations` | any member, API keys | `{locations: [{id, name, created_at, last_seen_at, agent_version, agent_hostname, agent_address, capabilities, offline_since, online, over_plan, update_needed_since, min_agent_version?, monitors: [{id, name}]}], max_locations, max_per_monitor}`. `online`: the agent called in within 90 s; `last_seen_at` null: it never has. `over_plan`: beyond the plan's count after a downgrade, so nothing runs from it. `update_needed_since`: set while its agent is older than HawkEye supports (refused with 426 `AGENT_TOO_OLD`, so its calls don't count as contact and the location goes offline); `min_agent_version` is then the version to install. The owner is emailed once per episode after 10 minutes |
| `POST /private-locations` | owner, verified email, session | `{name}` → 201 `{location, key}`; the key (`hka_…`) is shown this once. 403 `PLAN_LIMIT_REACHED` beyond the plan's locations (Free 0, Pro 1, Agency 5) |
| `PATCH /private-locations/:id` | owner, session | `{name}` → `{id, name}` |
| `DELETE /private-locations/:id` | owner, session | 204, revoking its keys. 409 `LOCATION_IN_USE` with `details.monitors` (names) while monitors run from it |
| `GET /private-locations/:id/keys` | owner, session | `{keys: [{id, prefix, created_at, expires_at, last_used_at, expired}], max_keys}` (2 live keys, for replacing one without a gap) |
| `POST /private-locations/:id/keys` | owner, verified email, session | `{expires_at?}` (null or left out: never expires, the default) → 201 `{key, token}`. 409 `TOO_MANY_KEYS` |
| `PATCH /private-locations/:id/keys/:keyID` | owner, session | `{expires_at}` sets or (null) clears the expiry; an expired key can't be revived (400). The owner is emailed 7 days before and on expiry |
| `DELETE /private-locations/:id/keys/:keyID` | owner, session | 204; the agent using it stops at once |

Monitors have `private_location_ids` (create and PATCH; the organization's own, at most as many as its plan includes) and `locations_offline` (every
location it runs from is offline). A monitor runs from regions or from private locations, never both: sending one with the other non-empty is a
400, and a PATCH that sends only one clears the other. A monitor that runs from private locations accepts private addresses, internal host names
(`intranet`) and any TCP port for websites, multi-step checks, TCP and DNS; moving it back to regions checks its target again. Heartbeats
take none. `GET /monitors/:id/regions` lists its locations with `private: true`, their names, `offline` while the agent has stopped calling in,
`waiting` while it never has, and `update_needed` while its agent is too old for HawkEye.
Changes are in the security log (`private_location.*`, `agent_key.*`, `private_location.agent_new_address` when an agent calls in from a
new address, and `agent_key.expired`, recorded by HawkEye, when a key reaches its expiry date).

## Status pages

Public pages at `/status/<slug>`. An organization may have as many as its plan includes (`plans.max_status_pages`: Free 1, Pro 3, Agency 50), so an agency can give each client its own; a monitor may appear on several pages. After a downgrade every existing page keeps working and can still be edited; only creating another is refused. Slugs are unique across the whole installation. Only the monitors the owner adds appear, under the name the owner chooses. **Monitor URLs, error messages and causes are never exposed.** Nothing is public until `published` is true; a draft and a page that does not exist both answer 404.

| Method & path | Who | Notes |
|---|---|---|
| `GET /public/status/:slug` | **no login** | `{branding, title, description, overall, monitors: [{name, state, uptime_percent, days: [{date, uptime_percent, status}]}], incidents: [{monitor, started_at, resolved_at, updates: [{status, message, posted_at}]}], history_days, generated_at}`. `overall` is `operational`, `partial_outage`, `major_outage` or `maintenance`; `state` is `up`, `down`, `maintenance` or `unknown` (paused / no check yet); day `status` is `ok` (≥ 99.5 %), `degraded` (≥ 95 %), `down` or `none` (fewer than 5 checks). Uptime leaves out checks made during maintenance windows. `history_days` is 90, or the plan's retention if shorter (Free: 7). Incidents are those from the last 14 days. Cached for 30 s (`Cache-Control: public, max-age=30`); 120 requests/min/IP |
| `GET /status-pages` | any member | `{status_pages: [{id, slug, title, description, published, monitors: [{monitor_id, display_name}], accent_color, website_url, hide_powered_by, has_logo, logo_version, custom_domain, custom_domain_state, redirect_to_domain}], max}`, oldest first; `max` is the plan's limit |
| `POST /status-pages` | owner | `{slug, title, description?, published, monitors, accent_color?, website_url?, hide_powered_by?}` → 201 `{status_page}`. `slug`: 3–40 lowercase letters, digits, hyphens. `display_name` empty = the monitor's own name. Publishing needs at least one monitor. 409 `SLUG_TAKEN`, 400 `VALIDATION_ERROR` (for example a monitor from another organization), 403 `PLAN_LIMIT_REACHED` with `limit_type: "status_pages"` |
| `GET /status-pages/:id` | any member | `{status_page}`; another organization's page (or a malformed id) is a 404 |
| `PUT /status-pages/:id` | owner | Replaces the page (same body as POST) → 200. Allowed above the plan's limit |
| `DELETE /status-pages/:id` | owner | 204; the address becomes available again |
| `PUT /status-pages/:id/logo` | owner | The image itself as the body (PNG or JPEG, ≤ 512 KB, ≤ 2000 × 2000; never SVG); validated and re-encoded like report logos → 200 `{status_page}`. 400 `VALIDATION_ERROR` on `logo`; 403 `PLAN_LIMIT_REACHED` (`status_page_branding`) |
| `GET /status-pages/:id/logo` | any member | The stored logo for the editor's preview, whatever the plan; 404 when there is none |
| `DELETE /status-pages/:id/logo` | owner | → 200 `{status_page}`; allowed on every plan |
| `GET /public/status/:slug/logo` | **no login** | A published page's logo, only while its plan includes branding (else 404, so drafts and logos kept after a downgrade reveal nothing). `Cache-Control: public, max-age=3600` (the public page links to it with `?v=<version>`), `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'` |
| `GET /status-pages/:id/domain` | any member | `{domain, target, max}`: the page's custom domain or `null`, the name CNAME records point at (`domains.hawkeye.observer`), and the plan's limit (0: not included) |
| `PUT /status-pages/:id/domain` | owner | `{hostname}` → 200 `{domain, target, max}`. Sets the page's custom domain, replacing any other (which stops being served at once). The same name again changes nothing. 400 `VALIDATION_ERROR` on `hostname`; 403 `PLAN_LIMIT_REACHED` (`status_page_domains`); 409 `DOMAIN_IN_USE` (another page serves it) or `DOMAIN_ON_OTHER_PAGE` (one of yours has it). Rate-limited |
| `POST /status-pages/:id/domain/check` | owner | Looks the DNS records up now ("Check now") → 200 `{domain, target, max}`; a claim that stopped being checked automatically starts a new 3-day attempt. 404 when the page has no domain. Rate-limited |
| `DELETE /status-pages/:id/domain` | owner | 204; it stops being served at once and the name is free for anyone to claim. 404 when there is none |
| `GET /public/domain-status` | **no login** | The status page for the requested host name (the `Host` header; only on a customer's own domain, where Caddy serves this and nothing else of the API): the same body as `GET /public/status/:slug`, plus `home_url` (HawkEye's address) and with `logo_url` pointing at the next row. 404 for a name that is not verified, a draft, or a plan that no longer includes custom domains. `Vary: Host`; cached 30 s |
| `GET /public/domain-status/logo` | **no login** | That page's logo, on the same terms as `GET /public/status/:slug/logo` |

**Branding.** `accent_color` is `#rrggbb` (stored lower-case) or `""`; the public header uses it as its background with black or white text, whichever reads better (always at least 4.5:1). `website_url` is an `https://` address (no credentials) or `""`, shown as "← Back to example.com". `hide_powered_by` removes "Powered by HawkEye". A logo, color and link need `plans.status_page_branding` (Pro, Agency); hiding "Powered by" needs `plans.status_page_white_label` (Agency); otherwise 403 `PLAN_LIMIT_REACHED` with `limit_type` `status_page_branding` or `status_page_white_label`. Only a *change* is checked: clearing is always allowed, and values stored before a downgrade may be saved again unchanged (they are kept but not shown). The public view carries `branding: {logo_url?, accent_color?, website_url?, powered_by}` with only what the plan currently allows.

**Custom domains** (Agency, one per page: `plans.max_status_page_domains`, Agency 50; `internal/statuspagedomains`, migration `000044`,
`docs/plan-status-page-domains.md`). A page can be served at a subdomain the customer owns, such as `status.clientbrand.com`; a domain's own name
(`clientbrand.com`) is refused, since it can't have a CNAME. `domain` is `{id, page_id, hostname, state, records: [{type, name, value}], last_error,
last_checked_at, next_check_at, verified_at, failing_since, created_at}`. The two `records` are what the owner adds: `CNAME <hostname> →
domains.hawkeye.observer` (routes visitors) and `TXT _hawkeye.<hostname> → hawkeye-verify=<token>` (proves control; each claim has its own token, so
a record left from an earlier claim never verifies a new one). A provider that flattens the CNAME into addresses is accepted when every address is
HawkEye's. `state`: `pending` (not served; checked every minute for an hour, then every 15 minutes for 3 days, then only on "Check now"), `active`
(served; checked daily), `failing` (a record went wrong; still served, checked hourly, for 7 days from `failing_since`), `disabled` (not served
until it verifies again). A lookup that gets no answer never changes an active domain. `last_error` says, in plain words, what is wrong. A name may
be claimed by several organizations while pending, so claiming a client's name first blocks nobody; only the claim whose token is in the zone
verifies, and a served name can't be claimed by anyone else. The organization's owner gets an email when a domain goes live, needs attention,
works again or stops being served, and each change is in the security log (`status_page.domain_*`). The status page carries read-only
`custom_domain` and `custom_domain_state`, and `redirect_to_domain` (default `false`): while the domain is served, `/status/<slug>` sends visitors
there. A `PUT /status-pages/:id` that leaves `redirect_to_domain` out keeps its value. The MCP tool `list_status_pages` shows `custom_domain`,
`custom_domain_state` and, while served, `custom_domain_url`.

## Client links

`internal/clientlinks`, migration `000067`, `docs/plan-client-links.md`. A private address per client, for one tag, that shows that tag's monitors,
uptime, incidents and monthly reports with no login. Only a SHA-256 hash of the address's
token is stored: the address (`url`) is returned once, when a link is made or replaced. Plans include `max_client_links` (Free 0, Pro 3, Agency
50); links kept after a downgrade keep working and can be edited, and only adding another is refused (403 `PLAN_LIMIT_REACHED`,
`limit_type: client_links`). Open to API keys like status pages: reading on every plan, changes with a read and write key on plans with API writes.

| Endpoint | Who | Notes |
|---|---|---|
| `GET /client-links` | any member | `{client_links: [link], limit}` |
| `POST /client-links` | owner | `{name, tag_id, show_causes?, show_reports?, expires_at?}` → 201 `{client_link, url}` (`url` is `https://hawkeye.observer/client#<token>`). `name` 1–100 characters (the page's title); `tag_id` one of the organization's tags; `show_causes` (default false) adds the kind of failure to incidents; `show_reports` (default true) offers monthly reports on plans with reports; `expires_at` must be in the future (null: until revoked) |
| `GET /client-links/:id` | any member | `{client_link}`; another organization's link is 404 |
| `PATCH /client-links/:id` | owner | any of the create fields; `expires_at: null` removes the expiry. The address stays the same |
| `POST /client-links/:id/replace` | owner | `{client_link, url}`: a new address; the old one stops working at once |
| `DELETE /client-links/:id` | owner | 204: revoked, the address stops working at once |

`GET /tags` gives each tag's `client_links` (how many links use it), so deleting a tag can warn first. A link is `{id, name, tag_id, tag_name, monitors, token_hint, show_causes, show_reports, expires_at, created_by, created_at, replaced_at,
last_viewed_at}`: `monitors` is how many monitors carry the tag now, `token_hint` the address token's first 6 characters, `created_by` the
creator's email while they have an account. Deleting the tag deletes its links. The security log records `client_link.created`, `.changed`,
`.replaced` and `.revoked`.

**The public side** (no login; per-IP limits as public status pages). The address a client opens is `/client#<token>`: the token is in the
fragment, which browsers never send to any server (requests, `Referer`, access logs, analytics). The page sends it to the API as `?token=`, which
the web server's access log redacts (`deploy/Caddyfile`), never in a path. Every answer has `Cache-Control: private, no-store`,
`Referrer-Policy: no-referrer` and `X-Robots-Tag: noindex, nofollow`. Unknown, malformed, replaced, revoked and expired tokens all get the same
404. The page is cached for 30 seconds by token hash, and any change to a link clears it, so a replaced or revoked address stops working on the
next request. Opening it sets `last_viewed_at` (at most once an hour); no visitor address or cookie is stored.

| Endpoint | Notes |
|---|---|
| `GET /public/client?token=…` | `{client_link: {name, organization, logo_url?, powered_by, overall, monitors, incidents, history_days, reports, generated_at}}`. `organization` is the report branding's name on branded plans (Agency), else the organization's; `logo_url` (`/api/v1/public/client/logo?v=…`, the page adds `&token=`) and no "Powered by HawkEye" on branded plans. `monitors`: the tag's monitors now, by name: `{id, name, kind, state, uptime: {"24h", "7d", "30d", "90d"}, avg_ms, days}`, where `kind` is `website`, `heartbeat`, `dns`, `tcp` or `workflow`, `state` `up`, `down`, `maintenance` (scheduled windows only), `paused` or `unknown`, `uptime` covers only periods the plan keeps (null with too few checks), `avg_ms` is the 30-day average time of successful checks, and `days` the daily bars (90 days or the plan's history). `incidents`: the history shown, newest first, `{monitor_id, monitor, started_at, resolved_at, cause?, updates}`; `cause` only with `show_causes`, in fixed words ("Server error (503)", "Timed out", "Missed run"), never the summary. `reports`: the months ("2026-11") offered, the last 3 complete months the plan keeps, only with `show_reports` on plans with reports. Never monitor addresses, request settings, error text, failure snapshots or AI analyses |
| `GET /public/client/logo?token=…` | The report logo, on branded plans; 404 otherwise |
| `GET /public/client/reports/:monitorID/:month?token=…` | The monthly PDF (`month` as `2026-11`), as in the app and branded the same way; 404 unless the monitor carries the tag now, the month is one the page offers, and the link offers reports |

## Maintenance windows

Planned periods during which a monitor's checks keep running and are recorded (`in_maintenance: true` on the result), but its status, streaks and incidents do not change, no alert is sent, and the checks are left out of uptime. Health resumes from where it was when the window ends. An incident that is already open stays open; certificate-expiry warnings are still sent. Monitors carry `in_maintenance` (true while a window covers them). **Paid plans only** (`plans.maintenance_enabled`: Pro and Agency); a Free organization gets 403 `PLAN_LIMIT_REACHED` on create, and can still list and delete.

| Method & path | Who | Notes |
|---|---|---|
| `GET /maintenance-windows` | any member | `{maintenance_windows: [{id, name, starts_at, duration_minutes, repeat, all_monitors, monitor_ids, status, next_start, ended_at, created_at}], max}`. `status` is `active`, `upcoming` or `ended` (a finished one-off); `next_start` is the next occurrence, `null` once a one-off is over; `ended_at` is when a one-off was ended early, `null` otherwise |
| `POST /maintenance-windows` | owner | `{name, starts_at, duration_minutes, repeat?, all_monitors?, monitor_ids?}` → 201. `starts_at` is an RFC 3339 instant (a start in the past begins now, but a one-off that has already ended is refused). `duration_minutes` 1–10080; for `repeat` `daily`/`weekly` it must be shorter than the period. Repeats are exact multiples of 24 h / 7 d after `starts_at` (UTC; they do not follow daylight saving). Either `all_monitors: true` (includes monitors added later) or a non-empty `monitor_ids` of your own monitors. 403 `MAINTENANCE_WINDOWS_LIMIT` (max 50) |
| `DELETE /maintenance-windows/:id` | owner | 204 |

To change a window, delete it and create a new one. Deploys (below) are windows too, but are listed and limited separately.

**One monitor, from now** (the ⋯ menu in the app). `POST /monitors/:id/maintenance` `{duration_minutes}` (15, 30, 60, 120 or 240; a 400 otherwise),
owner only, paid plans, → 201 `{maintenance_window}`: a one-off window named "<monitor name> maintenance" covering only that monitor, starting now; it
counts toward the 50 like any window until it ends. `DELETE /monitors/:id/maintenance` ends now every active one-off window that covers only this
monitor → `{ended}`; 409 `NO_MAINTENANCE_TO_END` when the maintenance covering it is shared with other monitors (end that on the Maintenance page).
Logged as `maintenance.scheduled` and `maintenance.ended`.

## Deploys

A customer's CI pipeline quiets alerts while it deploys, then asks for a check (`internal/deploys`, `docs/plan-deploy-maintenance.md`, public guide
`/docs/deploys`). Open to **deploy keys** (scope `deploy`: these four routes only, refused everywhere else including MCP with `403 TOKEN_SCOPE`), to
the owner's own `write` keys and to the owner's session. Members can't use them, and only the owner can create a deploy key. Bodies may be JSON or
form-encoded (`curl -d tag=production`).

| Method & path | Notes |
|---|---|
| `POST /deploys` | `{tag?, monitor_ids?, minutes?, note?}` → 201 `{deploy, extended: false}`, or 200 with `extended: true` when an open deploy for exactly the same monitors (the same tag, the same list, or every monitor) was extended to end `minutes` from now. No `tag` or `monitor_ids`: every monitor (including ones added later). `minutes` 1–120, default 15: the window ends by itself then. `note` up to 200 characters on one line. **Paid plans** (`maintenance_enabled`): 403 `PLAN_LIMIT_REACHED` otherwise. 30 starts an hour per organization (429 `RATE_LIMITED`). A tag that doesn't exist or has no monitors is a 400 on `tag` |
| `POST /deploys/:id/finish` | `:id` or `latest` (the newest deploy started with this key, or by anyone for a session, in the last day). Ends the window now if it's still open, then (unless `?verify=false`) checks its monitors: 200 when all pass, **422** when one fails, both with `{message, passed, checks: [{monitor_id, name, passed, status_code, response_time_ms, error, attempts}], scheduled_only: [{monitor_id, name}], deploy}`. `scheduled_only` lists the TCP port monitors the deploy covers: only the worker opens TCP connections, so they are checked on their schedule and never affect `passed` (always an array). May be called again (a pipeline retrying) |
| `POST /deploys/check` | `{tag?, monitor_ids?}`: the same check without a deploy window, on **every plan** |
| `GET /deploys` | session only: the last 20 deploys `{deploys: [{id, tag, all_monitors, monitors, note, started_at, ends_at, active, verified, started_by_key, finished_at}]}` |

The check runs each monitor once (heartbeats and paused monitors skipped, at most 10 monitors, otherwise 400), with a 12-second cap per monitor and
about 20 seconds in all, and tries a failing one once more after 4 seconds. Its results are **not recorded**: two failures during a warm-up would
otherwise confirm an outage and page someone; once the window has ended, the scheduled checks alert as usual. Callers wait longer by retrying (the
guide's `curl --retry`, the GitHub Action's `wait-seconds`). Finishes and checks share 120 an hour per organization. A deploy window counts as
maintenance for alerts and uptime, but public status pages don't show it as maintenance (`in_announced_maintenance`, migration `000053`). Finished
deploys are removed after 30 days (retention); the security log records `deploy.started`, `deploy.finished` and `deploy.checked`.

### HawkEye's Telegram bot

With `TELEGRAM_BOT_TOKEN` and `TELEGRAM_WEBHOOK_SECRET` set, the API learns the bot's name (`getMe`) and, when `API_BASE_URL` is `https://`, registers `POST /api/v1/webhooks/telegram` with Telegram (`setWebhook` with the secret, updates `message`, `channel_post`, `my_chat_member`) and the bot's commands; it retries every minute until Telegram answers. The webhook takes no session or CSRF token: a request without the secret in `X-Telegram-Bot-Api-Secret-Token` gets 401. It acts on:

- `/start <code>` (also `/start@Bot <code>` in groups) or `/connect <code>` (channels): consumes the code and adds the chat as a verified destination of the code's organization (`hawkeye_bot = true`; `destination` is the chat ID, the label is the chat's name). The confirmation goes back to the chat as the webhook's response (`{"method":"sendMessage",…}`), so it costs no extra request. An expired or used code, a full list and an already-connected chat each get a plain explanation.
- `/stop`: removes this chat from every organization it alerts. The bot being removed or blocked (`my_chat_member` → `left`/`kicked`) does the same.
- A group upgraded to a supergroup (`migrate_to_chat_id`): the stored chat ID follows it.
- Anything else in a private chat gets a short help text; other group messages are ignored, and so are commands addressed to another bot.

Alerts to these chats are sent by the worker with the token from configuration, so rotating the token (`/revoke` in @BotFather) never touches stored destinations. A customer's own bot (`POST /notification-settings` with `bot_token`) is unaffected and always available.

### Heartbeat monitors

A heartbeat (`type: "heartbeat"`) monitors a cron job or scheduled task: HawkEye checks nothing, and the job requests its ping address each time it
runs. Available on every plan; a heartbeat counts toward the monitor limit like any monitor. `check_interval_seconds` is the **period**, the expected
time between pings (default 86400; 60 to 2592000, 30 days, on every plan: heartbeats are exempt from the plan's minimum interval, since a ping costs
one insert rather than a check), and `grace_seconds` how late a ping may be before it counts as missed (60–604800, default 3600).

**Cron schedules** (`docs/plan-heartbeat-schedules.md`). Instead of a period, `schedule` is a cron expression as Kubernetes CronJobs read it: five
fields (minute, hour, day of month, month, day of week) with names, ranges, lists and steps, or `@hourly`, `@daily`, `@weekly`, `@monthly`,
`@yearly` (at most 100 characters; not `@every`, seconds or `CRON_TZ=`). `timezone` is an IANA name read with it (default UTC; only with a
schedule). A ping is then due at the next scheduled run plus the grace time: a ping up to 30 seconds early counts for the run it is early for, and
after a missed run the next deadline is the following scheduled run (a weekday job that misses Friday is next due Monday). When clocks go back, a
job at a fixed hour is expected once and a job whose hour is `*` in both copies of the hour; when they go forward, a run in the skipped hour isn't
expected that day. A schedule must run within 400 days and never more than once a minute. `check_interval_seconds` is ignored on input when
`schedule` is set, and returned as the shortest gap between runs (at most 30 days). On update, `schedule: null` goes back to the period and drops
the time zone. Invalid values are 400 `VALIDATION_ERROR` on `schedule` or `timezone`; a schedule on another monitor type is 400. `url` is `""`, and the website-only fields (`url`, `regions`, `slow_threshold_ms`, `headers`, `body`,
`auth`, `assertions`, `expected_status_codes`) must be left out (400 otherwise); `grace_seconds` on a website monitor is a 400 too. Heartbeats carry
`heartbeat: {ping_token, grace_seconds, last_ping_at, due_by, schedule, timezone, next_expected_at, max_run_seconds, running_since}` (null for
website monitors; `next_expected_at` is the run the next ping is expected for, `due_by` without the grace time, null until the first ping and while a
run is in progress). Create and update take `max_run_seconds` (heartbeats only; null on update goes back to the grace time).

`POST /monitors/heartbeat-schedule/preview` `{schedule, timezone}` → `{next_runs, shortest_gap_seconds, timezone}`: the next 5 runs (RFC 3339 in
the schedule's time zone) and the shortest gap, checked exactly as saving does (400 `VALIDATION_ERROR` otherwise). Changes nothing; open to API
keys like creating a monitor.

| Method & path | Who | Notes |
|---|---|---|
| `GET`, `HEAD` or `POST /ping/<token>` | **no login** (outside `/api`, no CSRF) | The job ran successfully. Plain-text `200 OK` |
| `… /ping/<token>/start` | no login | The job started a run: HawkEye times it until the next ping, and expects it to finish within `max_run_seconds` |
| `… /ping/<token>/fail` | no login | The job failed |
| `… /ping/<token>/<0–255>` | no login | The job's exit status: 0 is success, anything else a failure. Other suffixes are 404 |

**Run times.** A start counts as checking in (`last_ping_at`), records no result and changes no status (a heartbeat that is down stays down until a
run finishes), sets `running_since`, and makes `due_by` the start plus `max_run_seconds` (60–604800; null means the grace time). The next success,
fail or exit-status ping ends the run: its result's `response_time_ms` is the run time (so charts, hourly totals and reports show run times), and the
ping log's entry has `run_ms`. A start older than 7 days isn't measured. When `due_by` passes with the run unfinished, the sweeper records a failure
(`error_category: "run_too_long"`, "Started at … and didn't finish within …"), which alerts as "started but didn't finish in time"; the start is
cleared, so the late finish resolves the incident without a run time. An edit during a run keeps the run's deadline; resuming forgets the run.

The first 1,000 characters of a `POST` body (for example the end of the job's output) are kept with the ping, with the time, method, source IP and
user agent; the last 100 pings per monitor are kept (`GET /monitors/:id/pings`). An unknown, malformed, rotated or deleted token is a plain-text 404.
Limits are in memory per API process: about one ping a second per address (burst 30) and a generous per-IP budget; over them, 429 with `Retry-After`.

**Timing.** A new heartbeat is `unknown` (waiting) with `due_by: null` until its first ping, and never alerts before then. Each ping sets
`last_ping_at` and `due_by` = ping + period (raised to the plan minimum, as for checks) + grace. When `due_by` passes, the sweeper
(`internal/heartbeats`, in the scheduler's worker) records a failed result (`error_category: "missed_ping"`, dated at the deadline) and the next
deadline a period later. A failure ping records one with `error_category: "job_failed"`. Heartbeats confirm on the first result (no streak): a miss
or a failure opens an incident at once (subject to the alert delay, quiet hours and maintenance windows, as for any monitor) and the next successful
ping resolves it. Uptime is therefore the share of expected runs that pinged successfully. A paused heartbeat logs pings (`ignored: true`) but changes
nothing; resuming it, or changing the period or grace time, restarts the deadline from now (resume) or from the last ping (edit).

**HawkEye's own downtime is never the customer's missed run.** Every API process marks `ping_intake` every 15 s. While no process has marked it for
90 s the sweeper decides nothing; when marking resumes after such a gap, the gap's end is recorded, and a heartbeat whose last ping is older than it
gets a full period plus grace after the gap before it can be called missed, because its ping may have been sent while HawkEye could not receive it.

Alerts for heartbeats say the job "did not check in on time" or "reported a failure" and "is checking in again"; webhook payloads carry
`monitor.type` (`http`, `heartbeat` or `dns`) and an empty `monitor.url` for heartbeats.

### DNS monitors

A DNS monitor (`type: "dns"`) looks up one record of a host name on a schedule. Available on every plan; it counts toward the monitor limit like any
monitor, and the plan's minimum interval and locations apply. `url` is the host name: it follows the free tools' public-host rules (no IP addresses, single
labels or private-network names), except that underscores are allowed so `_dmarc.example.com` works. A pasted URL is reduced to its host name. `dns_record_type`
is `A` (the default), `AAAA`, `MX`, `NS` or `TXT`. `dns_expected` (at most 255 characters, null or empty for any answer) is what an answer must match: an exact
address for `A` and `AAAA` (which must be public), an exact host name ignoring case and the final dot for `MX` and `NS`, and text contained in a record,
case-sensitive, for `TXT`. CNAME is not offered, because the resolver reports only where a chain of CNAMEs ends.

PATCH accepts the same fields. Changing `dns_record_type` without sending `dns_expected` clears the expected value, which was written for another kind of
record; either change resets the monitor's state, as a changed website target does. Both fields are a 400 on other monitor types. The website fields
(`slow_threshold_ms`, `headers`, `body`, `auth`, `assertions`, `expected_status_codes`) must be left out (400 otherwise). DNS monitors carry
`dns: {record_type, expected, change_alerts, change_strict, changed_since}` (null for other monitors).

**Change alerts** (`docs/plan-dns-change-alerts.md`). `dns_change_alerts` (default true) and `dns_change_strict` (default false; A and AAAA only, a 400
on `dns_change_strict` for other record types) are accepted on create and PATCH, and are a 400 on other monitor types. With change alerts on, each check
location keeps the record's answers as a baseline (the first lookup sets it silently); a different set seen in 2 checks in a row at a location is a
change there, and once most of the monitor's locations have one, a **DNS change** opens with one `dns_change` alert. For A and AAAA (not strict), an
address seen at that location in the last 7 days isn't a change (CDN rotation). A change is not an outage: the monitor's status and uptime are
unaffected, and `changed_since` is set while it's open. It closes as `reverted` when every location sees its old answers again, or as `accepted` when
someone accepts it; either queues `dns_change_closed`. Changing the host or record type, the strict setting, or turning change alerts off drops the
baselines and closes an open change without an alert. Lookups during maintenance don't count.

| Method & path | Notes |
|---|---|
| `GET /monitors/:id/dns-changes` | any member or key: `{dns_changes: [{id, record_type, before, after, summary, detected_at, status, closed_at, accepted_by}], current}`, newest first (at most 50); `current` is the latest answers, null before the first lookup; `rotating` is true when an A or AAAA record's addresses keep changing (new ones are learned instead of alerting, `docs/plan-dns-rotation.md`); `learning_until` is when a new location stops learning its addresses, null once none is |
| `POST /monitors/:id/dns-changes/:changeID/accept` | any member, or a write key: every location's latest answers become its baseline and the change closes as accepted (security log `monitor.dns_change_accepted`). 404 when it isn't open |

**Results.** A missing record or a failed lookup is `error_category: "dns"`, a wrong answer is `assertion`, and an answer that is not a public address is
`blocked`. `http_status_code` is null and `response_time_ms` is the lookup time. Summaries name the expected value and never the answers. Streaks, locations,
incidents, routing, alert delay, quiet hours, maintenance, status pages and badges work as for websites, and the host name's registered domain is tracked
for expiry. Alerts say "DNS check failing for" and "is resolving correctly again"; webhook payloads carry `monitor.type: "dns"` and the host name in
`monitor.url`.

### TCP port monitors

A TCP port monitor (`type: "tcp"`) checks that a service accepts connections: it opens a TCP connection to `url:tcp_port` and closes it, sending
nothing. Pro and Agency only (`plan.tcp_enabled`; a 403 `PLAN_LIMIT_REACHED` with `limit_type: "tcp_monitors"` otherwise), and creating or editing one needs a verified
email address (403 `EMAIL_NOT_VERIFIED`). It counts toward the monitor limit, and the plan's minimum interval and locations apply.

- `url` is a public host name or IPv4 address (IPv6 isn't supported yet). A pasted `host:port` or `tcp://host:port` is split; a port in `url` that
  disagrees with `tcp_port` is a 400.
- `tcp_port` must be one of the ports `GET /tcp-ports` lists: 21, 22, 110, 143, 465, 587, 990, 993, 995, 1433, 1883, 2083, 2087, 2096, 3000, 3306,
  3389, 4200, 5000, 5432, 5672, 6379, 6443, 8000, 8080, 8081, 8443, 8883, 9200, 25565, 27015, 27017. Port 25 is refused with its own message.
- The website and DNS fields (`method`, `expected_status_codes`, `headers`, `body`, `auth`, `assertions`, `trace_context`, `trace_url`, `capture_failure_body`,
  `dns_*`, `grace_seconds`, `steps`, `secrets`, `cookies`) must be left out, even empty (400 otherwise).
- TCP monitors carry `tcp: {port, label, paused_for_plan}` (null for other monitors). `response_time_ms` is DNS plus connect time, so slow alerts
  work as for websites. Failures are `dns`, `connect` ("Connection refused on port 5432"), `timeout` or `blocked`.
- After a downgrade to a plan without TCP monitors they stop being checked (`paused_for_plan: true`; `enabled` is untouched, so an upgrade resumes
  exactly the ones that were running). An open incident is closed with `stopped_reason: "plan"` and no recovery alert; the reason appears only in
  the signed-in API and the app, never on status pages. Host and port changes and resuming are refused until the plan includes TCP monitors again.
  A PagerDuty alert already triggered for that incident is not resolved when it is closed for the plan, the same as when a monitor is deleted:
  resolve it in PagerDuty.

### Multi-step API checks

A multi-step API check (`type: "workflow"`) runs a list of requests in order on each check and fails at the first step that fails
(`internal/checks/workflow.go`; plan in `docs/plan-synthetic-api.md`). Each counts as a monitor, and the plan also limits how many there are and how many
steps each may have (`plans.max_workflows`, `max_workflow_steps`: Free 1 of up to 3 steps, Pro 5 of 10, Agency 50 of 10; `PLAN_LIMIT_REACHED`
otherwise). The monitor's own website fields (`url`, `headers`, `body`, `auth`, `assertions`, `expected_status_codes`) must be left out: the monitor's
`url` becomes the first step's address.

- `steps` (1 to 10): each has `name` (1 to 100 characters), `method`, `url`, `headers`, `body` or `graphql`, `auth`, `expected_status_codes`, `assertions` and
  `timeout_seconds` (1 to 30, default 10), validated as for a website monitor, plus `extractions`: up to 10 values to save from the response for later steps,
  each `{name, from, path}` where `from` is `json_path` (a path such as `data.token`), `header` (a header name) or `cookie` (a cookie name), and `name`
  is a letter or `_` followed by up to 39 letters, digits or `_`.
- Later steps use a saved value as `{{name}}`, and a secret as `{{secret.name}}`, in their `url` path or query, header values, `body` and `auth` username
  and secret. Every value a step uses must be saved by an earlier step, and every secret must exist (400, on the field). Values can't appear in a
  step's scheme or host. In an address they are URL-encoded; in a body that starts with `{` or `[` they are JSON-escaped (write `"{{token}}"` in quotes);
  a value containing a line break is refused in a header or credentials.
- `secrets`: an object of name to value (1 to 2048 characters; up to 20). Values are write-only: responses list `secrets: [{name, set: true}]`. On PATCH a
  value replaces that secret, `null` removes it, and names left out are kept.
- `cookies` (default false): carry cookies from step to step during a run.
- `trace_context` and `trace_url`: as for a website monitor (see *Trace context*); one trace per run, a span per step.
- A step's `auth.secret` is write-only too. On PATCH, `steps` replaces all the steps; a step sent without `auth.secret` keeps the secret stored for the
  step at the same position, if its `auth.type` is unchanged.
- A step using POST, PUT, PATCH or DELETE needs a verified address, and the check runs at most every 5 minutes (the default interval is raised to it), or every minute with `repeat_safe`. A
  GraphQL query step is read-only; a mutation step counts as a write. In a step's `graphql.variables`, write values in quotes (`"{{token}}"`):
  they are JSON-escaped like any JSON body. Field errors name the step, as in `steps[1].graphql.query`.

Workflow monitors carry `workflow: {steps, secrets, cookies}` (null for other monitors). A run has 60 seconds in all. Its result is the failing step's,
with the step named: `"Step 2 (Get account): Received HTTP 401, expected 200"`; `response_time_ms` is the total of the steps, which slow-response alerts
use. A workflow that can't run as written (a value no step saved, or a path to save that isn't in the response) is `error_category: "workflow_config"`.
Each result's `steps` (in `GET /monitors/{id}/results`) lists the steps that ran: `{name, success, status_code, response_time_ms, error_category,
error_summary}`. Secrets and saved values are replaced with `[hidden]` in everything stored or alerted on; response content is never stored.

`POST /monitors/test-workflow` runs an unsaved workflow once and returns `{"result": {success, status_code, response_time_ms, error_category,
error_summary, steps}, "responses": [...]}`, storing nothing. `responses` has one entry per step that ran: null when the step got no response,
otherwise `{body, truncated, binary, checks: [{passed, message}]}` with the first 64 KB of the body and every check of the step evaluated. Every
secret and saved value (with the values known at the end of the run, so a token a step returns and saves is hidden in that step's own body) is
replaced with `[hidden]`; a JSON body is redacted value by value, so it stays valid JSON with its keys in order, and a number equal to a hidden
value becomes the string `"[hidden]"`. The answer is `Cache-Control: no-store`; the app shows it once to build checks and saved values by clicking
fields. MCP's `test_workflow` returns outcomes only, never response bodies. The body is `{steps, secrets, cookies}`, validated as above against the plan's step limit; secrets must be sent
in full (stored ones are never read). It is session-only, needs a verified address, and is limited per IP and to 60 runs an hour per
organization (shared with *Test request* above). A run longer than 25 seconds is stopped (`422 TEST_TOO_SLOW`). API keys can create, read, change and delete workflows like other monitors;
MCP's `get_monitor` lists their step names (`workflow_steps`), and `create_workflow` and `test_workflow` create and try them with secret names only
(see *MCP server*).

### PagerDuty alerts

`internal/notifications/pagerduty.go`, migration `000043`. Each delivery is one Events API v2 event (`202` is success; `429` and `5xx` are retried
like any channel, other `4xx` fail permanently). `dedup_key` ties events together: `hawkeye:incident:<monitor>:<incident start unix>` for an
outage (`trigger`, severity `critical`) and its recovery (`resolve`), `hawkeye:slowdown:<monitor>:<start>` for slow (`warning`) and slow recovery
(`resolve`), `hawkeye:ssl:<monitor>:<expiry unix>` and `hawkeye:domain:<name>:<expiry unix>` for expiry warnings (`warning`, `error` once
expired; later warnings for the same date update the same PagerDuty alert, and nothing resolves them, since the fix happens outside HawkEye).
A trigger carries `summary` (the alert's title without its emoji), `source` (the monitored host, else the monitor or domain name), `component`,
`class` (the event), `timestamp` (when the problem started), `custom_details` (the address and detail lines), and a link back to HawkEye. A
resolve carries only the key and `dedup_key`. Alert routing by tag, delays and quiet hours apply as for every destination.

### Webhook and chat alerts

The public guide for customers is `/docs/webhooks` (`web/src/pages/docs/docsArticles.tsx`): keep it in step with what is written here. `/docs/n8n`
shows the same check with n8n's own nodes (Extract from File, Crypto, If), tested against n8n 3.8.

Every enabled, verified destination receives outage, recovery, certificate-expiry and domain-expiry alerts through the same durable queue as email (retries with backoff, at-least-once). A 2xx is success; 408, 429, 5xx and network errors are retried; any other 4xx (for example 404/410 for a revoked URL) fails the delivery permanently. Requests go through the SSRF-safe client, so private addresses are refused.

Webhook requests are `POST` with `Content-Type: application/json` and these headers: `X-HawkEye-Event` (`outage`, `recovery`, `ssl_expiry`, `domain_expiry`, `slow`, `slow_recovery`, `dns_change`, `dns_change_closed`, `flapping`, `flapping_ended`, `location_offline`, `location_online`, `test`), `X-HawkEye-Delivery` (stable across retries; use it to drop duplicates), `X-HawkEye-Timestamp` (Unix seconds) and `X-HawkEye-Signature` = `sha256=` + hex HMAC-SHA256 of `"<timestamp>.<raw body>"` keyed with the signing secret. Reject requests whose signature does not match or whose timestamp is old. Body:

```json
{"event": "outage", "sent_at": "2026-10-12T15:00:00Z", "url": "https://app.example.com/incidents",
 "monitor": {"id": "…", "name": "Site", "type": "http", "url": "https://example.com"},
 "incident": {"started_at": "…", "resolved_at": null, "cause": "Received HTTP 503"}}
```

`ssl_expiry` carries `certificate: {expires_at, warning_days}` instead of `incident` (`warning_days` 30, 14, 7, 1, or 0 once expired); `domain_expiry` carries `domain: {name, expires_at, warning_days}` and no `monitor` (its `url` points at `/domains`); `slow` and `slow_recovery` carry `slowdown: {started_at, resolved_at, threshold_ms, peak_ms, cause?, kind, usual_p50_ms?, usual_p90_ms?, ended_reason?}` (`resolved_at` only on `slow_recovery`; `kind` `threshold` or `usual`, see *Slower than usual*) instead of `incident`, and their `url` points at the monitor; `dns_change` and `dns_change_closed` carry
`dns_change: {record_type, before, after, status, detected_at, closed_at, accepted_by}` (PagerDuty gets a warning that the close resolves); `flapping`
and `flapping_ended` carry `flapping: {started_at, ended_at, outages, status}` (`status` `open`, `settled`, `stayed_down` or `ended`) instead of
`incident`, and an `outage` or `recovery` of an episode that stayed down carries it next to `incident`; `location_offline` and
`location_online` (a private location's agent stopped calling in for 90 s, or is back; `docs/plan-private-locations.md`)
carry `location: {id, name, agent_host?, monitors, offline_at, online_at, update_needed?, agent_version?}` and no `monitor` (`update_needed: true` and the agent's version on a `location_offline` whose agent HawkEye refuses as too old; its email and chat text then say to update the agent) (`online_at` is null until it is back; PagerDuty
gets an error that `location_online` resolves; ntfy priority 4 and 2); `test` carries none of them. For a TCP port monitor `monitor.type` is `tcp`, `monitor.url` is the host name and `monitor.port` the port; email and chat alerts name it `host:port`, never as a URL. An `outage`
of a website, API or multi-step monitor also carries `incident.snapshot: {response, failed_step, changes, locations, trace_id, trace_url}` (as in *Failure snapshots*,
never the body; the trace fields are left out without trace context). A `recovery` also carries `incident.ai_analysis: {category, likely_cause, next_step, confidence}` when an AI analysis was written
(see *AI incident analysis*; it may be wrong). Chat apps and PagerDuty get at most three short lines of the snapshot: the timings, the top two changes and the locations, with the trace link (or the trace ID, when there's no link or it is too long for a line) always as the last of the three. Emails list it as "Trace". Webhooks are never
grouped: each alert is its own request. Chat destinations receive an equivalent, unsigned message in the app's own format: Slack incoming-webhook blocks; a Discord embed colored by severity, with mentions switched off (`allowed_mentions: {parse: []}`) so names such as `@everyone` never ping; a Teams Adaptive Card with an "Open in HawkEye" button; a Telegram `sendMessage` in HTML mode with link previews off; and an ntfy JSON message posted to the server's root (`topic`, `title`, a plain-text `message` under 4,096 bytes, a `click` link and an "Open in HawkEye" `view` action) with a `priority` by event: 5 (urgent) for `outage` and `flapping`, 4 for `dns_change` and an expired certificate or domain, 3 for `slow`, expiry warnings and `test`, 2 (low) for `recovery`, `slow_recovery`, `flapping_ended` and `dns_change_closed`. Anonymous posts to ntfy.sh are paced to stay under its per-address limit (see `docs/operations.md`), so a burst of them can arrive seconds apart, outages first. Text from monitors (names, addresses, causes) is escaped for each app's markup so it cannot add links or formatting.

## Slow-response alerts

A monitor with `slow_threshold_ms` set is **slow** once its successful checks have taken longer than the threshold for `slow_checks` checks in a row, and
**back to normal** once they have taken at most the threshold for as many checks in a row; one slow (or one quick) response never changes anything. A
response exactly at the threshold is normal. Failed checks are left out: they are outages, reported as such, and neither extend nor end slowness. With
several check locations each location keeps its own streak and verdict, and the monitor is slow while a **majority** of its locations are, so one distant
location alone never raises an alert. Results recorded during a maintenance window are ignored, like everything else about health. Available on every plan; off by default.

Becoming slow opens a **slowdown** (at most one open per monitor; `slowdowns`: `started_at` = when it was confirmed, `threshold_ms`, `peak_ms` = the slowest
response while it lasted) and queues a `slow` alert to every enabled, verified recipient; returning to normal resolves it and queues `slow_recovery`. Both use
the delivery queue (retries, one per slowdown, recipient and event). A slowdown is **not an incident**: the site is online, so it does not count against
uptime, does not appear on the status page and does not open an incident. Monitors carry `slow_since` (the open slowdown's start, else null); the app shows
the monitor as "Slow".

Changing `slow_threshold_ms` or `slow_checks`, or anything that resets the monitor's health (its request or locations), starts the streaks again and closes
an open slowdown **without** a `slow_recovery` alert, because nothing got faster. Resolved slowdowns are deleted with the plan's history window, like incidents.

### Slower than usual

The other mode, set with `slow_usual: true` instead of a threshold (website, API, TCP and multi-step monitors; never both, and switching between the modes
starts over like a threshold change). HawkEye learns each monitor's usual response times for each UTC hour of the day from its last 14 days of successful
checks (`docs/plan-anomaly-baselines.md`). It needs at least 3 days of them and 500 checks before it can alert; until then the monitor is **learning** and
nothing is raised. The 500 checks must fit in the window it learns from (14 days, or the plan's history when shorter: 7 days on Free), each
location's checks counting, so `slow_usual` is refused (400 on `slow_usual`) on a monitor checked less often than that allows: about every 40
minutes from one location, every 20 on Free. The check runs when the mode turns on or the interval or locations change. Once ready, the monitor is slow when its responses stay above that hour's limit (well above the usual 90th percentile) for `slow_checks`
checks in a row (default 5 in this mode). The slowdown has `kind: "usual"`, its `threshold_ms` is the hour's limit, and it carries the usual range
(`usual_p50_ms`, `usual_p90_ms`) from when it started. While it is open the learned values are frozen, so the slowdown never becomes "usual". It ends with a
`slow_recovery` alert either when responses are back to their usual speed (`ended_reason: "recovered"`) or, when they are still slower a week later, as
the new normal (`ended_reason: "new_normal"`): HawkEye then learns again from the last 4 days.

`GET /monitors/:id` carries `usual_response` for website, TCP and multi-step monitors (not in the list): `status` (`learning` or `ready`), the current
UTC hour's `p50_ms`, `p90_ms` and `limit_ms` (null while there are no values), `learning_days_left` while learning (about how many days, at least 1, counting each location's checks), and
`p50_by_hour` and `p90_by_hour` (24 values each, index = UTC hour) when there are values; once the status is `ready`, the app draws them as a band on the response-time chart.

## Uptime badges

An embeddable SVG showing a monitor's uptime, **off by default** and turned on per monitor by the owner. Available on every plan. A badge is addressed by a random 22-character token, never by the monitor's id; turning it off clears the token (the address stops working at once, within a minute on other API processes), and turning it on again issues a new one.

| Method & path | Who | Notes |
|---|---|---|
| `POST /monitors/:id/badge` | owner | → 200 `{badge_token}`. Keeps an existing token, so embedded badges keep working |
| `DELETE /monitors/:id/badge` | owner | 204 |
| `GET /badge/<token>.svg` | **no login** (outside `/api`) | The large badge (400 × 84); `?style=small` gives the README size (200 × 28). `image/svg+xml`, `Cache-Control: public, max-age=300`, `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'`. 404 for an unknown, revoked or malformed token and for a deleted monitor. Served from a one-minute in-memory cache with a generous in-memory per-IP limit (requests come largely from image proxies such as GitHub's camo) |

Monitors carry `badge_token` (null while off). A badge shows only the uptime percentage (truncated to two decimals, as everywhere: never rounded up to 100%), the period and the state, never the monitor's name or address. The period is 30 days, or 7 on a plan that keeps less history (Free). The state is **up** or **down** from the monitor's current status, and **unknown** while it is paused or in a maintenance window (the percentage is still shown); with fewer than 5 checks in the period the badge says "Not enough data yet" instead of a number. The templates are `internal/badges/templates/*.svg` (the design's own SVG with only those values filled in, all escaped).

## SSL certificate expiry

Every monitor object carries `ssl`: `null` until a check has seen the certificate (and always for `http://` monitors), otherwise
`{expires_at, checked_at, days_remaining, status}` with `status` `valid` (more than 30 days left), `expiring` (30 or fewer) or `expired`;
`days_remaining` is whole days and negative once expired. It is read on **every check** from the TLS handshake with the monitored host itself (never from a host the
request is redirected to), and it is also recorded when the handshake failed *because the site's certificate had expired*. Changing a monitor's URL clears it. Available on every plan.

**Warning emails** go to the organization's enabled, verified alert recipients when the certificate first falls inside a bucket: **30, 14, 7 and 1 day(s)** before expiry, and once more
when it has **expired** (bucket 0). They use the same delivery queue as outage alerts (`event_type = 'ssl_expiry'`, retries, idempotency). Each (monitor, recipient, certificate expiry date, bucket) is sent at most once;
a renewed certificate (new expiry date) restarts the schedule. A recipient added after a bucket was handled does not receive a backlog. Paused and deleted monitors send nothing.

## Domain expiry

HawkEye watches when the *registration* of each domain expires, so a lapsed domain does not take a website and its email down unnoticed. A tracked domain is a **registrable domain** (`example.com`, `example.co.uk`), reduced from a host with the public suffix list. Names under suffixes that are not run by a registry (`*.vercel.app`, `*.github.io`) and IP addresses have no registration of the customer's to track and are ignored.

Domains come from two places. **Derived:** every live monitor's host brings its domain; the domain goes when no monitor uses it any more. **Added by hand:** an owner can add one (for a domain they own but do not monitor); it stays until removed. Both appear in one list.

| Method & path | Who | Notes |
|---|---|---|
| `GET /domains` | any member | `{domains: [Domain], limit}` by name. `limit` is the plan's `max_domains` |
| `POST /domains` | owner | `{name}` → 201 `{domain}`. `name` may be a host or a URL (`https://www.example.com/shop` tracks `example.com`). Adding a domain that is already tracked only pins it, needing no free place. 400 `VALIDATION_ERROR` (not a registrable domain), 403 `PLAN_LIMIT_REACHED` (`limit_type: "domains"`) |
| `DELETE /domains/:id` | owner | 204. Only domains added by hand can be removed; one that monitors also use stays in the list as derived. 409 `DOMAIN_IN_USE` for a purely derived domain |

Domain: `{id, name, manual, monitor_count, tracked, status, expires_at, days_remaining, source, unavailable_reason, checked_at, lookup_error, created_at}`.
`status` is `pending` (not looked up yet), `unavailable`, or for a known date `valid` (more than 30 days left), `expiring` (30 or fewer) or `expired`.
`tracked` is false for domains beyond the plan's limit (the oldest `max_domains` are tracked): they are listed but never looked up and raise no warnings; upgrading brings them in. Only manual adds are refused at the limit, so a monitor is never blocked by it.

**Where dates come from.** A daily job in the worker (`internal/domains`) asks the top-level domain's RDAP server (found through IANA's bootstrap file), and falls back to WHOIS on port 43 for registries without RDAP or whose RDAP record has no expiry date. Registries differ: some redact or never publish the date. Then `status` is `unavailable` and `unavailable_reason` says why (the UI shows "Expiry unavailable", and tells the customer that is not a statement the domain is safe). A lookup that merely *fails* (timeout, rate limit, registry outage) changes nothing the customer sees apart from `lookup_error`, and is retried after 1 h, 2 h, 4 h … up to a day. `source` is `rdap` or `whois`. Lookups use the SSRF-safe client; WHOIS server names (learned from IANA) are resolved and must be public addresses. Each name is looked up once per pass, however many organizations track it.

**Warning emails** use the schedule and the delivery queue of certificate warnings (`event_type = 'domain_expiry'`): to the enabled, verified recipients when the registration first falls inside a bucket of **30, 14, 7 and 1 day(s)**, and once more when it has **expired**. Each (domain, recipient, expiry date, bucket) is sent at most once; a renewal (new expiry date) restarts the schedule; a recipient added after a bucket was handled gets no backlog. Available on every plan, within the plan's domain limit.

## Notification delivery

One logical notification exists per (incident, recipient, event) — or, for certificate warnings, per (monitor, recipient, certificate expiry, bucket), for domain warnings per (domain, recipient, expiry, bucket), and for slow-response alerts per (slowdown, recipient, event) — a unique constraint — created in the same transaction as the incident,
so it cannot be lost or duplicated. The worker's dispatcher claims due deliveries with a visibility timeout and sends them; transient
failures retry with backoff 1 m, 5 m, 15 m, 1 h, 3 h up to `NOTIFY_MAX_ATTEMPTS` (default 6), then the delivery is marked `failed`.
Permanent errors (`email.ErrPermanent`) fail immediately. Delivery is at-least-once: a crash between sending and recording can cause one duplicate email.
Settings disabled or removed after queuing are skipped. A delivery held by an alert delay or quiet hours is queued with a later `next_attempt_at` and is
left alone until then (see *Alert routing, alert delay and quiet hours*).

## Contact form

| Method & path | Auth | Notes |
|---|---|---|
| `GET /contact/categories` | – | the triage topics: `{categories: [{code, label, hint, priority}]}` |
| `POST /contact` | – (session optional) | `{category, name, email, subject, message, url?}` → 202 `{reference}`. Emails the support inbox with Reply-To = `email`; a signed-in sender's account id and plan are added by the server. 400 `VALIDATION_ERROR` with `details.fields`; 429 when rate-limited; 503 `CONTACT_UNAVAILABLE` if delivery failed. A non-empty `company` field (spam trap) is answered 202 and silently dropped. |

## Feature waitlists ("Get notified")

Sign-ups for coming-soon features from the landing page's "Coming soon" section and the website security report (`internal/waitlist`). Features: `status_page_subscribers` (email updates for status page visitors), `browser_checks` (a real browser going through a site like a customer; `docs/plan-browser-checks.md`) and `security_monitoring` (offered only on the security report; `docs/plan-security-report.md`). Launched features leave the list (`status_page_domains`, `api_workflows`, `private_locations`): a sign-up for one is a 400 like any unknown feature.

| Method & path | Auth | Notes |
|---|---|---|
| `POST /waitlist` | – (session optional) | `{feature, email?, company?}`. Signed in with a verified address and no other `email` → 200 `{status: "added" \| "already"}`, on the list at once. Otherwise → 202 `{status: "check_email"}` and a confirmation email (link valid 48 h); the answer is the same whether or not the address was already on the list, over its email budget, or the `company` spam trap was filled in, so it never reveals who signed up. 400 `VALIDATION_ERROR` for an unknown feature or bad address; 429 when rate-limited (per IP: the shared limit plus 20 an hour). |
| `POST /waitlist/confirm` | – | `{token}` from the email → 200 `{feature}` (its name). 400 `INVALID_TOKEN` if used, expired or unknown. |
| `POST /waitlist/leave` | – | `{token}` from any waitlist email → 204, removing that sign-up. Unknown tokens also get 204. |

The pages at `/waitlist/confirm` and `/waitlist/leave` ask before calling these, because mail scanners open links. The account export lists an address's sign-ups (`waitlists`), and deleting the account removes every sign-up with its address.

## Free tools

| Method & path | Auth | Notes |
|---|---|---|
| `POST /tools/ssl-check` | – | `{host}` (a domain name; a pasted URL is reduced to its host) → 200 with the certificate report: `{host, checked_at, status (valid, expiring, expired, invalid), days_remaining, trusted, hostname_match, tls_version, cipher_suite, problems: [{code, severity, message}], certificate: {subject_name, issuer_name, not_before, not_after, dns_names, key_algorithm, key_bits, signature_algorithm, sha256_fingerprint, serial_number, …}, chain: [...]}`. Needs the CSRF header like every POST. Errors: 400 `INVALID_HOST` (IP address, other port, private-network name, credentials, malformed); 422 `HOST_NOT_FOUND`, `HOST_NOT_ALLOWED` (resolves to a non-public address), `CONNECT_FAILED`, `NO_TLS`; 504 `HOST_TIMEOUT`; 429 `RATE_LIMITED` (per IP) or `HOST_RATE_LIMITED` (that host was checked 5 times in 10 minutes by anyone); 503 `BUSY` (8 checks already running) or `TOOL_UNAVAILABLE`. 429/503 carry `Retry-After`. Results are cached for 60 s per host. Only port 443 is ever contacted and nothing is sent after the handshake. |
| `POST /tools/site-check` | – | `{host}` (a domain; any path or query is ignored, the request is always `GET /`) → 200 `{host, url, checked_at, verdict (up, error_response, down), reason (ok, http_4xx, http_5xx, dns, connect, tls, timeout, redirect, other), status_code?, response_time_ms?, speed? (fast ≤ 800 ms, moderate, slow > 1800 ms), final_url?, https_error?}`. A site that does not answer is a 200 with `verdict: down`; errors are as for `/tools/ssl-check` (400 `INVALID_HOST`, 422 `HOST_NOT_ALLOWED`, 429 `RATE_LIMITED`/`HOST_RATE_LIMITED`, 503 `BUSY`/`TOOL_UNAVAILABLE`, 504 `HOST_TIMEOUT`). Results are cached for 30 s per host. |
| `POST /tools/dns-lookup` | – | `{host}` (a domain or subdomain, underscored labels such as `_dmarc.` allowed; a pasted URL is reduced to its host) → 200 `{host, checked_at, resolvers: [name], dnssec, sections: [{type, records: [{value, ttl, private?}], more?, failed?}]}`, one section per type in the order A, AAAA, CNAME, MX, NS, TXT, SOA, CAA. Values are text (MX `10 mail.example.com`, SOA as `dig` prints it, CAA `0 issue "letsencrypt.org"`); `private` marks an A or AAAA address that isn't public; at most 50 records per type (`more` counts the rest) and 1,024 characters per value. A query for an alias returns the records it leads to. Asked of Cloudflare's public resolver over DNS-over-HTTPS, then Google Public DNS when Cloudflare does not answer; never this server's resolver. 422 `HOST_NOT_FOUND` when the name does not exist (NXDOMAIN); 503 `RESOLVERS_UNAVAILABLE` when neither resolver answered; 400 `INVALID_HOST`, 429 `HOST_RATE_LIMITED`/`RATE_LIMITED`, 503 `BUSY` or `TOOL_UNAVAILABLE` as for the other tools. Answers are reused for 30 s. |
| `POST /tools/domain-check` | – | `{host}` (a domain; a subdomain or URL is reduced to the registered domain, `www.example.co.uk` → `example.co.uk`) → 200 `{domain, host? (what was asked, when it was a name under the domain), checked_at, source (rdap, whois), status (valid, expiring ≤ 30 days, expired, unknown: no expiry date published), expires_at?, days_remaining?, created_at?, updated_at?, registrar?, registry_status: [RDAP status codes such as "client transfer prohibited"], nameservers: [], dnssec?}`. Never contact details. From the registry over RDAP (found through IANA's bootstrap file), with WHOIS for the expiry date where RDAP has none. 400 `INVALID_HOST` (including names under a provider's domain such as `github.io`); 422 `DOMAIN_NOT_REGISTERED`, or `EXPIRY_UNAVAILABLE` with the registry's reason (for example .de publishes no expiry dates); 503 `REGISTRY_UNREACHABLE`, or `REGISTRY_BUSY` when that top-level domain's registry has had 20 fresh lookups from this tool in the last minute (`Retry-After: 60`); 429 and 503 `BUSY`/`TOOL_UNAVAILABLE` as for the other tools. Answers are reused for 10 minutes. |
| `POST /tools/header-check` | – | `{host}` (a domain; only the host is used, the request is always `GET /`) → 200 `{host, url, final_url?, status_code, https, https_error? (connect, tls: the answer came over plain http instead), checked_at, grade (A+, A, B, C, D, F), findings: [{id, header, result (pass, warn, fail, info), value?, detail, graded}], cookies?: [{name, secure, http_only, same_site?}], headers: [{name, value}]}`. Graded (a pass 1, a warning ½; A+ needs all six and http redirecting to https; no HTTPS is F): `hsts`, `csp`, `content_type_options`, `frame` (X-Frame-Options or CSP frame-ancestors), `referrer_policy`, `permissions_policy`; also `https_redirect`, `coop`, and when present `server_info` (version numbers), `xss_protection`, `cookies`. Cookie values are never returned (`headers` shows `name=(value hidden)`); values are cut at 400 characters, at most 60 headers and 20 cookies; the body is never read. 422 `SITE_UNREACHABLE` (could not connect, TLS failed, too many redirects), `HOST_NOT_FOUND` or `HOST_NOT_ALLOWED`; 504 `HOST_TIMEOUT`; 400, 429 and 503 as for the other tools. Answers are reused for 30 s. |
| `POST /tools/email-check` | – | `{host}` (a domain; a subdomain or URL is reduced to the registered domain) → 200 `{domain, host? (what was asked, when it was a name under the domain), checked_at, findings: [{id, result (pass, warn, fail, unknown), code, value?}]}`, always two findings: `dmarc` (codes `ok`, `missing`, `invalid`: several records, or no usable version or policy, `monitor_only`: `p=none`, `no_reports`: `p=none` without `rua`, `partial`: `p=quarantine` with `pct` below 100, `subdomains_open`: `sp=none`) then `spf` (`ok`, `missing`, `multiple`, `allow_all`: `+all`, `neutral`: `?all`, `no_all`). `unknown` with code `unavailable` means that record could not be looked up, not that it is missing. `value` is the record, at most 400 characters. From the same public resolvers as `/tools/dns-lookup`; `include:` and `redirect=` are not followed. 400 `INVALID_HOST` (including names under a provider's domain, such as `name.github.io`), 422 `HOST_NOT_FOUND`, 429, 503 `RESOLVERS_UNAVAILABLE`/`BUSY`/`TOOL_UNAVAILABLE`, 504 as for the other tools. Cached for 30 s per domain. |

## Imports from UptimeRobot and Checkly

Moves an UptimeRobot or Checkly account's monitors, alert contacts, maintenance windows and (UptimeRobot only) status pages into the organization
(`docs/plan-uptimerobot-import.md`, `docs/plan-checkly-import.md`). **Session only**: an API key or OAuth token gets 403 `SESSION_REQUIRED` on all of
them, so another service's key is only ever typed on a HawkEye page.

| Method & path | Who | Notes |
|---|---|---|
| `POST /imports/uptimerobot` | any member | `{key}`: UptimeRobot's *read-only* API key → 201 `{id, source, preview: {source, items, questions, notes, savings?}, created_at, expires_at, applied_at, result}`. `savings` is set only when the account is on a paid UptimeRobot plan whose monthly list price we know and the cheapest HawkEye plan that holds the import costs less: `{their_plan, their_monitor_limit, their_monthly_cents, hawkeye_plan, hawkeye_plan_name, hawkeye_monthly_cents, monitors, prices_checked_on, title, text, footnote}`, with the words to show in `title`, `text` and `footnote` (docs/plan-uptimerobot-savings.md). The key is used for the reads and dropped: never stored, logged or returned. 400 `VALIDATION_ERROR` on `key` when UptimeRobot refuses it or it can make changes; 422 `NOTHING_TO_IMPORT`; 503 `UNAVAILABLE` when UptimeRobot rate-limits or is too slow; 502 `UPSTREAM_ERROR` for any other failed read. 10 an hour per organization (429 `RATE_LIMITED`). The preview carries no credentials and expires after 24 hours |
| `POST /imports/checkly` | any member | `{key, account_id?}`: a Checkly API key, read-only or not (Checkly has read-only keys only on paid plans; HawkEye only sends read requests) → 201, the same shape with `source` `checkly`. 409 `CHOOSE_ACCOUNT` with `details.accounts` (`[{id, name}]`) when the key can see several accounts: send the key again with the chosen `account_id`. `savings` also needs every active check to be able to move and no SMS or phone channel (docs/plan-checkly-import.md). The other errors are as above, and both sources share the 10 an hour |
| `GET /imports/:id` | any member | 200, the same shape; once applied, `result` is set. 404 for another organization's import |
| `POST /imports/:id/apply` | any member, verified email | `{answers: {<question id>: <option value>}, leave?: [<item ref>]}` → 200 `{created, existing, skipped, failed, to_do, webhook_secrets?}`; each list holds `{ref, kind, name, id?, reason?, text?}`. Every question must be answered with one of its options (400 `VALIDATION_ERROR`, fields `answers.<id>`), and `leave` may hold only item refs from the preview (fields `leave.<ref>`), so a mistyped one can't create the item. Applies once: 409 `ALREADY_APPLIED`, 410 `EXPIRED`. An apply runs to the end even if the request is gone (a closed tab, or past the request timeout); `GET` then shows its result. One that stopped partway (a restart) and has no result after 10 minutes can be applied again, and what it already made is listed under `existing`. 409 `READ_AGAIN` when the credentials stored with the preview can't be opened: nothing is made, and the person reads the account again. Destinations, maintenance windows and status pages are made only for the owner; a member's apply lists them under `failed`, saying only the owner can add them. Something already imported (by its ID in the other service) is listed under `existing`, not made twice. Status pages are made unpublished. A webhook's signing secret is in `webhook_secrets`, by ref, this once; the stored result (what `GET` returns) has no secrets and instead a `to_do` line per webhook saying how to get a new one. Logged as `import.applied` with counts only |

## Plan limits

`403 PLAN_LIMIT_REACHED` with details:

```json
{"error": {"code": "PLAN_LIMIT_REACHED",
  "message": "Your Free plan includes up to 5 monitors and all of them are in use.",
  "details": {"limit_type": "monitors", "limit": 5, "used": 5, "plan": "free",
              "upgrade_url": "https://app.example.com/billing",
              "next_plan": {"code": "pro", "name": "Pro", "max_monitors": 50, "monthly_price_cents": 1900}}}}
```

`limit_type` is `monitors`, `check_interval` (limit = minimum seconds), `team_members`, `regions`, `domains`, `status_pages`, `status_page_branding`, `status_page_white_label`, `status_page_domains`, `maintenance_windows`, `reports`, `branded_reports`, `workflows`, `workflow_steps`, `api_write`, `ai_drafts`, `tcp_monitors`, `otlp_export` or `checks_per_minute` (`used` is what the change would have made; a change that adds no checks is never refused). If an organization is *above* its limit
after a downgrade, existing monitors (and status pages) are untouched, creation is refused, the message says how many to delete, and `usage.over_limit` is true.

## Known trade-offs

- `EMAIL_TAKEN` reveals that an address is registered (better UX than a silent no-op). Registration is rate-limited; revisit if enumeration matters.
- Per-IP rate limits live in PostgreSQL and hold across API replicas (`internal/ratelimit`). The free checkers' per-host limit, concurrency cap and result cache (`internal/toolguard`) are per API process.
