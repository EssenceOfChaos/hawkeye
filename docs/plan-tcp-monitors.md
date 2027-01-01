# Plan: TCP port monitors

Status: **shipped** (2026-12-01, PR #118). Design agreed 2026-11-30. Roadmap 2, item 12. Builds to the security policy in `docs/security.md` ("TCP port monitors (policy decided, not
built)"), confirmed 2026-11-05. This document widens that policy's starting port list, which was confirmed again on 2026-11-30.

## Why

HawkEye checks websites, APIs, cron jobs and DNS records. Many of the services our customers depend on aren't websites: mail servers, databases,
SSH, message queues, control panels and game servers. When one of those stops accepting connections, an HTTP monitor can't see it. A TCP port
monitor answers the question "is this service accepting connections?" For solo developers, small teams and agencies, it's the most common
monitoring request HawkEye can't answer yet. It was picked over ping (ICMP) monitors because ICMP is often blocked by firewalls and cloud
defaults, which causes false alerts, and because a host can answer ping while the service on it is down.

## Goals

- A fourth monitor type, `tcp`, that checks whether `host:port` accepts a TCP connection, on paid plans.
- It works with everything a monitor already has: incidents, alerts and their routing, alert delay, quiet hours, maintenance windows,
  re-checks, multiple locations, flap suppression, slow alerts, tags, status pages, badges, reports, the API and the MCP tools.
- A port allowlist that lives in one place in code and is enforced in three layers: monitor validation, the dialer at check time, and the
  worker firewall.

## Non-goals (v1)

- **TLS on connect** (checking a certificate on 993, 8443 and so on). The policy is connect-only, and a handshake sends data. It's a separate
  decision for later.
- **Send-and-expect checks** (for example Redis `PING` → `+PONG`), and reading banners.
- **UDP**, and ping (ICMP).
- **Free-form ports.** A port not on the list is a reviewed code change.
- **Suggesting TCP monitors** from "set up from a domain" (`internal/discovery`). Can follow later.

## Anti-goals: failures even if the feature works

- HawkEye becomes a port scanner aimed at third parties, or its addresses end up on abuse or spam lists.
- A TCP monitor reaches HawkEye's own infrastructure or any private address.
- Website checks quietly gain the wider port list. They keep 80 and 443 only.
- False "down" alerts that make customers distrust the product.

## Decisions

From the 2026-11-05 policy, unchanged:

- **Paid plans only** (Pro and Agency), through a new plan flag in `internal/plans`, **plus a verified email address**.
- **Curated allowlist.** No free-form port.
- **Port 25 stays blocked.**
- **Connect only.** Open the connection and close it. Send no bytes, and read or store nothing.
- Dial through `safehttp.NewDialer` with a TCP-only `AllowPort`, a rate limit per destination across all organizations, a matching egress
  firewall rule, and updated Terms and operations docs. (The policy's cap on distinct destinations per organization was dropped on
  2026-11-30; see Abuse controls.)

Decided 2026-11-30:

**The allowlist (32 ports):**

| Port | Label | Group |
|---|---|---|
| 21 | FTP | File transfer |
| 990 | FTPS | File transfer |
| 22 | SSH | Remote access |
| 3389 | Remote Desktop (RDP), **shows a warning** | Remote access |
| 110 | POP3 | Mail |
| 143 | IMAP | Mail |
| 465 | SMTP (TLS) | Mail |
| 587 | SMTP submission | Mail |
| 993 | IMAPS | Mail |
| 995 | POP3S | Mail |
| 1433 | SQL Server | Databases |
| 3306 | MySQL / MariaDB | Databases |
| 5432 | PostgreSQL | Databases |
| 6379 | Redis | Databases |
| 27017 | MongoDB | Databases |
| 9200 | Elasticsearch | Databases |
| 5672 | RabbitMQ (AMQP) | Messaging |
| 1883 | MQTT | Messaging |
| 8883 | MQTT (TLS) | Messaging |
| 2083 | cPanel | Hosting panels |
| 2087 | WHM | Hosting panels |
| 2096 | cPanel webmail | Hosting panels |
| 3000 | App server (Node and others) | Web and apps |
| 4200 | Angular app | Web and apps |
| 5000 | App server (Flask and others) | Web and apps |
| 8000 | App server (Django and others) | Web and apps |
| 8080 | Alternate web | Web and apps |
| 8081 | Alternate web | Web and apps |
| 8443 | Alternate web (TLS) | Web and apps |
| 6443 | Kubernetes API | Infrastructure |
| 25565 | Minecraft | Game servers |
| 27015 | Steam / Source | Game servers |

**Never allowed**, even on request: 25 (spam listing), 23 (Telnet), 139 and 445 (Windows file sharing), 2375 (unprotected Docker), 11211
(Memcached, a known attack amplifier). A test asserts these never appear in the list.

**3389 warning** (form and API docs): "Remote Desktop open to the internet is a common way in for attackers. Consider putting it behind a VPN.
HawkEye only checks that the port accepts connections."

## Approaches considered

1. **A new `tcp` monitor type, built like DNS monitors (chosen).** Same path as commit `406e4f6`: a migration, a check function, dispatch in
   `runcheck`, validation in `monitors`, and the shared pipeline for results, incidents and alerts. Each monitor type keeps its own fields, so
   nothing that only applies to HTTP leaks in.
2. **`tcp://host:port` URLs on HTTP monitors.** Less new code in the form, but it carries over headers, auth, body, assertions and keywords,
   which mean nothing here, and it puts the wider port list right next to the 80/443 rule it must never widen. Rejected.
3. **A general "network check" type that also covers ping.** Designs for ICMP before anyone needs it. Rejected.

## Design

### The allowlist in code

- One source of truth in `internal/checks` (for example `tcp_ports.go`): an ordered list of `{Port, Label, Group, Warning}` and an
  `IsTCPPort(int) bool` for the dialer.
- `safehttp.IsAllowedPort` (80/443) is not changed. Website and workflow checks keep using it. A test asserts a website check to `:5432` is
  still refused.
- The web app needs the list for the form. Builder's choice: a small read-only endpoint, or a copy in `web/src` kept honest by a sync test
  (the pattern `PlanCardsInSync.test.tsx` uses). The egress script's port list must be checked against the Go list the same way.

### Data model (migration `000060_tcp_monitors`)

- `monitors.kind` check constraint gains `'tcp'` (see `000038_workflows.up.sql` for the pattern).
- `monitors.tcp_port integer NULL`, with a constraint: set exactly when `kind = 'tcp'`. The allowlist itself is enforced in Go, not in SQL, so
  changing the list needs no migration.
- The host is stored in `monitors.url`, as DNS monitors do.
- `plans.tcp_enabled boolean NOT NULL DEFAULT false`, set true for `pro` and `agency`, read through `planCols` like the other flags.

### The host

- A host name or a public IPv4 literal (game servers and databases are often addressed by IP; HTTP monitors already accept public IPs).
- No scheme, path, credentials or port inside the host. The form and API accept a pasted `host:port` and split it. A pasted URL is reduced
  to its host, as DNS monitors do. IPv6 literals are refused in v1 (see Abuse controls).
- Same public-host rules as website monitors (`localhost`, `.local`, `.internal`, single labels and private IP literals refused). The real
  control is at dial time.

### API

- `POST /monitors` with `{type: "tcp", name, url: "<host>", tcp_port, check_interval_seconds?, timeout_seconds?, regions?, tag_ids?,
  alert_delay_minutes?, quiet_hours?, slow_threshold_ms?, slow_checks?, recheck?, flap_suppression?}`. PATCH accepts the same. `kind` and the
  monitor type can't change after creation (as today). The port can change.
- Rejected with a field error for `tcp`: `method`, `expected_status_code`, `headers`, `body`, `auth`, `assertions`, `trace_context`,
  `capture_failure_body`, `dns_*`, `grace_seconds`.
- Port not on the list: `tcp_port: "must be one of the supported ports"` (the docs list them). Port 25 gets its own message saying why.
- Plan without `tcp_enabled`: a `plans.LimitError` (new `LimitTCP` reason) with the usual upgrade message. Unverified email: the same error
  the state-changing-method rule returns today.
- Responses carry `type: "tcp"` and `tcp: {port}` (shaped like the existing `dns` object).
- Duplicate detection (`targets.go` `Covers`): a TCP target matches on type, host and port.

### The check

- `checks.CheckTCP(ctx, TCPTarget{Host, Port, Timeout}) (Result, error)`, with the same contract as `Check` and `CheckDNS`: a failed check is a
  `Result` with `Success=false`, and the error is non-nil only when `ctx` was canceled.
- Dial with `safehttp.NewDialer(safehttp.Config{AllowPort: checks.IsTCPPort})`, so name resolution, the public-address check and dialing the
  validated address all stay in one place. Use `safehttp.Phases` to record DNS and connect time.
- **Success:** the connection is established. Close it at once. Send nothing, and read nothing.
- `ResponseTimeMs`: DNS time plus connect time (the same meaning as "time until the service answered"), with the split shown in the timing
  breakdown. Slow alerts compare against this number.
- **Failures and categories:**
  - Name doesn't resolve: `dns`
  - Connection refused or reset: `connect`, with summary "Connection refused on port 5432"
  - No answer within the timeout: `timeout`, with summary "No answer on port 5432 within 10 seconds"
  - Private, reserved or HawkEye-owned address, or a port off the list: `blocked`
- `runcheck.Run` dispatches `kind == tcp` before the HTTP default.
- **HawkEye's own servers:** the 32 ports include 22 and 5432, so TCP checks must refuse HawkEye's own public addresses (production and every
  regional host) as `blocked`. The source of those addresses is the builder's call (for example `infra/regions.json` plus an environment
  variable), but it must cover new regions without a code change.

### Abuse controls

- **No separate destination cap.** TCP monitors count toward the plan's ordinary monitor limit (Pro 50, Agency 200), like every other type,
  so there's no new plan column, pricing line or downgrade rule. This amends the 2026-11-05 policy, which asked for a cap on distinct
  destinations. Decided 2026-11-30: paid plans with a verified email, a fixed list of 32 ports, connect-only checks, result sharing per
  destination and the firewall rule already make HawkEye a poor scanner (at most 200 connections per interval for the largest plan). A second
  cap would add complexity without meaningful protection. `docs/security.md` is updated to match.
- **Rate limit per destination, across all organizations: share results, never defer.** At most one TCP connection to any resolved
  `IP:port` every 10 seconds per worker. A check that arrives inside that window reuses the most recent connection result for that `IP:port`
  instead of dialing, and records it as its own check, with the original time and timings. Nothing is deferred or requeued, so the queue's
  `attempts` counter and `maxAttempts` never come into it, and every monitor gets a result on every interval. This matters because
  Cloudflare-proxied ports (2083, 2087, 2096, 8080, 8443), shared cPanel servers and managed-database load balancers put many customers on
  one `IP:port`. A per-worker, in-memory cache is enough, since each region runs its own worker. Re-checks after a failure bypass the
  cache, so a confirming check is always a fresh connection. *(Claude's call after review.)*
- **Downgrades.** TCP monitors stop being checked as soon as the plan no longer has `tcp_enabled`, and resume on upgrade. They stay visible
  and can be deleted. This keeps the "free accounts can't run port checks" rule true after a downgrade. *(Claude's call after review:)*
  - The pause is **worked out from the plan**, not stored. `enabled` is not touched, so an upgrade resumes exactly the monitors the customer
    had running, and a monitor the customer paused stays paused.
  - The scheduler doesn't queue them, and `runcheck` refuses a `tcp` check for an organization without `tcp_enabled`, as a second guard.
  - An incident open when the downgrade lands is resolved with the note "Monitoring stopped: TCP monitors need a paid plan", so no
    incident stays open forever with nothing to close it.
  - Everywhere else (status pages, badges, uptime and reports), a plan-paused monitor is treated exactly like a monitor the customer paused,
    and the app labels it "Paused: TCP monitors need a paid plan".
- **Only the worker opens TCP connections.** `runcheck.Run` is also called from the API process (deploy checks, `cmd/api/main.go`), which
  is outside the worker firewall and the per-worker cache. `runcheck` returns a new `ErrWorkerOnly` for `tcp` unless the caller is the
  worker. Deploy checks leave TCP monitors out in v1 and list them as "checked on schedule only". There's no "test connection" button in v1.
  *(Claude's call after review.)*
- **IPv4 only in v1.** The worker network doesn't route IPv6 (`deploy/egress-filter.sh`), so IPv6 targets would always fail. IPv6 literals
  are refused when the monitor is saved ("IPv6 addresses aren't supported yet"), and host names are dialed over IPv4 only. A host with no
  IPv4 address fails with category `dns` and the summary "db.example.com has no IPv4 address". IPv6 waits for IPv6 egress with a matching
  `ip6tables` rule. *(Claude's call after review.)*
- **Egress firewall.** `deploy/egress-filter.sh` gains a rule: TCP to public addresses is allowed only on 80, 443 and the TCP allowlist. The
  existing `ALLOW_TCP` and DNS accepts stay ahead of it. Applied on production and every regional host, and verified with
  `scripts/verify-egress.sh` (extend it to try a blocked port, such as 25 and 2375). The builder must confirm nothing else the worker sends
  (alert webhooks, SMTP relay, Stripe, the ads API) uses another public port.
- **Terms and operations.** Add TCP checks to acceptable use in the Terms (only monitor services you run or are authorized to check), update
  `docs/legal-placeholders.md`, and add an abuse runbook to `docs/operations.md` (how to find and stop an organization's TCP monitors quickly).
- **Audit log.** Creating, changing or deleting a TCP monitor is recorded like any other monitor change.

### Web app

Monitor type picker gains "TCP port". Free plans see it with an upgrade note instead of the form.

```
Type      ( ) Website  ( ) DNS  ( ) Heartbeat  (•) TCP port

Host      [ db.example.com                 ]   ← pasting db.example.com:5432 fills both fields
Port      [ 5432 · PostgreSQL           ▾ ]   ← grouped list: Mail, Databases, Hosting panels, …
          ⚠ (3389 only) Remote Desktop open to the internet is a common way in for attackers…
Interval  [ 1 minute ▾ ]   Timeout [ 10 s ]   Locations …   Alerts …
```

- The monitors list shows `db.example.com:5432`. The detail page shows host:port, DNS and connect timings, and no SSL card.
- Status badges (`StatusBadge.tsx`) and labels gain a TCP variant.

### Alerts, incidents and reports

- Alert wording (`notifications/render.go`): "db.example.com:5432 is not accepting connections (Connection refused)" and the matching recovery
  message. Add a `MonitorType == "tcp"` case alongside `IsDNS`.
- The incident draft and AI analysis category maps already cover `dns`, `connect` and `timeout`. Check that the wording fits a port, not a
  website.
- The monthly PDF report and the uptime and timing charts work as they do for other types. `reportpdf` labels already cover these categories.

### MCP tools

- `create_monitor` accepts `type: "tcp"` with `host` and `port`, and returns the same plan and allowlist errors as the API.
  `get_monitor` and `list_monitors` show the port. The tool descriptions list the supported ports.

### Feature sync (from the project checklist)

Update `docs/api.md` (a "TCP port monitors" section with the port table), `docs/architecture.md`, `docs/security.md` (move the section from
"policy decided, not built" to built, with the new list and tests), `docs/operations.md`, the README, the in-app docs pages
(`DocsPages.tsx`), the landing and monitoring landing pages, the pricing cards (`PlanDetails.tsx`, `PlanCardsInSync.test.tsx`),
`web/public/llms.txt`, `seo.ts` and the roadmap status. Card copy stays one or two short sentences. American spelling throughout.

### Tests (minimum)

- Allowlist: exactly the 32 ports, none of the never-allowed ports, 3389 flagged with a warning, and the web and egress-script copies in sync.
- `CheckTCP` against a local listener (success), a closed port (`connect`), a black-holed address (`timeout`), a private address and a
  HawkEye-owned address (`blocked`), and a port off the list (`blocked`, even if the database somehow holds one).
- A website check to `:5432` is still refused (the 80/443 rule didn't widen).
- Validation: each rejected field, host:port splitting, IPv6 literals refused, port 25's message.
- Result sharing: a second check to the same `IP:port` within 10 seconds reuses the result without dialing (5 seconds for a monitor checked
  every 15 seconds, `TCPTarget.MaxSharedAge`); a re-check always dials.
- Worker only: `runcheck` refuses `tcp` from the API process; deploy checks list TCP monitors as "checked on schedule only".
- Downgrade: an open incident is resolved with the plan note; status pages and badges show the monitor as paused.
- Entitlements: Free refused, Pro and Agency allowed, unverified email refused, TCP monitors count toward the monitor limit, downgrade
  pauses and upgrade resumes.
- Integration: create through the API and MCP, check runs through the worker, incident opens and alert renders, tenant scoping.

## Left to the builder

- File layout, names and the order of work.
- How the web app gets the port list (endpoint or synced copy).
- Where HawkEye's own addresses come from, as long as new regions are covered automatically.
- The rate limiter's implementation and retry timing, within the rule above.
- Default timeout (reuse the existing default unless a reason appears).
- Exact copy for summaries and alerts, within the patterns above.
