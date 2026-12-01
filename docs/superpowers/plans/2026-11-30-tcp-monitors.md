# TCP Port Monitors Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to
> implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a `tcp` monitor type for Pro and Agency that checks whether `host:port` accepts a TCP connection, on a fixed list of 32 ports.

**Architecture:** Built like DNS monitors (commit `406e4f6`): a migration, `checks.CheckTCP` dialing through `safehttp.NewDialer` with its
own port rule, dispatch in `runcheck`, validation in `monitors`, and the shared result, incident and alert pipeline. Only the worker's
`Checker` is given TCP support, so the API process (deploy checks) can never open a TCP connection. The allowlist lives in
`internal/checks/tcp_ports.go` and is enforced at validation, at dial time and in the worker firewall.

**Tech Stack:** Go (pgx, echo), PostgreSQL migrations, React + TypeScript (vitest), bash/iptables.

**Spec:** `docs/plan-tcp-monitors.md` (approved 2026-11-30). Read it before starting any task.

## Global Constraints

- American English everywhere: copy, comments, identifiers, test names, commit messages (`CLAUDE.md`).
- Website and workflow checks keep `safehttp.IsAllowedPort` (80 and 443 only). Nothing in this plan may widen it.
- Connect only: a TCP check sends no bytes and reads nothing.
- Allowlist, exactly: 21, 22, 110, 143, 465, 587, 990, 993, 995, 1433, 1883, 2083, 2087, 2096, 3000, 3306, 3389, 4200, 5000, 5432, 5672,
  6379, 6443, 8000, 8080, 8081, 8443, 8883, 9200, 25565, 27015, 27017. Never allowed: 23, 25, 139, 445, 2375, 11211.
- 3389 warning copy, verbatim: "Remote Desktop open to the internet is a common way in for attackers. Consider putting it behind a VPN.
  HawkEye only checks that the port accepts connections."
- Paid plans only (`pro`, `agency`) plus a verified email. TCP monitors count toward the ordinary monitor limit; there is no separate cap.
- IPv4 only in v1: IPv6 literals refused at save; host names dialed over IPv4.
- Production infrastructure changes go through CI-applied OpenTofu only; never run `tofu apply` by hand.
- Go tests: `go test -count=1 ./internal/<pkg>/...` (PostgreSQL tests need `TEST_DATABASE_URL`). Use `CGO_ENABLED=0` locally. Web tests:
  `cd web && npm test`. Full backend gate: `make check`.
- Card and pricing copy: one or two short sentences.

## Review Focus

1. **Many monitors on one shared `IP:port`** (Cloudflare, shared cPanel): every monitor must get a result every interval, and only one
   connection per 10 s goes out. Test in Task 3 (`TestTCPSharesResultWithinWindow`).
2. **A re-check after a failure must dial fresh**, even inside the sharing window, or a confirming check repeats a stale failure. Test in
   Task 3 (`TestTCPFreshContextBypassesCache`).
3. **A host whose A records include one private address** must be `blocked`, not connected via the public one. Test in Task 3
   (`TestTCPMixedPublicPrivateAnswersBlocked`).
4. **A pasted `db.example.com:5432` or `tcp://db.example.com:5432`** must save as host plus port, and `db.example.com:25` must be refused
   with the port 25 message. Test in Task 5 (`TestTCPHostPortSplitting`).
5. **Downgrade while an incident is open**: the incident must close with the plan note and no "recovered" alert may be sent. Test in Task 7
   (`TestPlanPauseResolvesOpenIncidentWithoutRecoveryAlert`).

---

### Task 1: The port allowlist

**Files:**
- Create: `internal/checks/tcp_ports.go`
- Test: `internal/checks/tcp_ports_test.go`

**Interfaces:**
- Produces:
  - `type TCPPort struct { Port int; Label, Group string; Warning string }` (`json:"port"`, `"label"`, `"group"`, `"warning,omitempty"`)
  - `var TCPPorts []TCPPort` in the order of the spec's table (groups: File transfer, Remote access, Mail, Databases, Messaging, Hosting
    panels, Web and apps, Infrastructure, Game servers)
  - `func IsTCPPort(port int) bool`
  - `var NeverTCPPorts = []int{23, 25, 139, 445, 2375, 11211}`
  - `const RDPWarning = "<the verbatim 3389 copy>"`

- [ ] **Step 1: Write the failing tests**
  - `TestTCPPortsExactList`: the sorted ports of `TCPPorts` equal the 32 ports in Global Constraints; no duplicates.
  - `TestTCPPortsNeverIncludesBlocked`: for each of `NeverTCPPorts`, `IsTCPPort` is false.
  - `TestTCPPortsOnlyRDPWarns`: only 3389 has a non-empty `Warning`, and it equals `RDPWarning`.
  - `TestWebPortsStayWebOnly`: `safehttp.IsAllowedPort(5432)` is false and `safehttp.IsAllowedPort(443)` is true.
- [ ] **Step 2: Run** `go test -count=1 ./internal/checks/ -run 'TCPPorts|WebPortsStay'`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** the list, `IsTCPPort` (a map built once), and the labels from the spec's table.
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `checks: the TCP port allowlist`.

### Task 2: IPv4-only dialing in safehttp

**Files:**
- Modify: `internal/safehttp/client.go` (`dialContext`)
- Test: `internal/safehttp/safehttp_test.go`

**Interfaces:**
- Produces: when `network == "tcp4"`, `dialContext` resolves with `LookupNetIP(ctx, "ip4", host)` and refuses an IPv6 literal with
  `ErrBlocked`. Every other network behaves exactly as today.

- [ ] **Step 1: Write the failing tests**
  - `TestTCP4LooksUpIPv4Only`: a fake `Resolver` records the network it was asked for; dialing `"tcp4"` asks for `"ip4"`.
  - `TestTCP4RefusesIPv6Literal`: dialing `"tcp4"` to `[2001:db8::1]:22` returns an error wrapping `ErrBlocked` without calling `Dial`.
  - `TestTCPStillLooksUpBothFamilies`: dialing `"tcp"` still asks for `"ip"` (website checks unchanged).
- [ ] **Step 2: Run** `go test -count=1 ./internal/safehttp/ -run 'TCP4|StillLooksUp'`. Expected: FAIL.
- [ ] **Step 3: Implement** the network switch in `dialContext`.
- [ ] **Step 4: Run** `go test -count=1 ./internal/safehttp/`. Expected: PASS (all existing tests too).
- [ ] **Step 5: Commit** `safehttp: dial IPv4 only when asked for tcp4`.

### Task 3: `CheckTCP`, result sharing and HawkEye's own addresses

**Files:**
- Create: `internal/checks/tcp.go`
- Modify: `internal/checks/checker.go` (`Checker` gains a `tcp *tcpSupport` field)
- Test: `internal/checks/tcp_test.go`

**Interfaces:**
- Consumes: `IsTCPPort` (Task 1), `tcp4` behavior (Task 2), `safehttp.NewDialer`, `safehttp.WithPhases`, `timingsFrom`.
- Produces:
  - `type TCPTarget struct { Host string; Port int; Timeout time.Duration }`
  - `type TCPConfig struct { Deny []netip.Prefix; ShareWindow time.Duration }` (`ShareWindow` 0 means 10 s)
  - `func (c *Checker) WithTCP(cfg TCPConfig) *Checker` — only `cmd/worker` calls it.
  - `func (c *Checker) TCPEnabled() bool`
  - `func (c *Checker) CheckTCP(ctx context.Context, t TCPTarget) (Result, error)` — same contract as `Check`. Calling it on a `Checker`
    without `WithTCP` returns a `blocked` result (never dials).
  - `func WithFresh(ctx context.Context) context.Context` — the check must dial, bypassing the shared result.

Behavior to pin (values from the spec):
- Dial `"tcp4"` through `safehttp.NewDialer(Config{AllowPort: IsTCPPort, AllowIP: func(a) bool { return safehttp.IsPublicIP(a) && !denied(a) }})`
  (keep the checker's own `cfg.Resolver`/`Dial` hooks so tests can fake them). Close the connection immediately on success.
- `ResponseTimeMs` = DNS + connect. `Timings` from `timingsFrom` (TLS and wait are 0).
- Categories and summaries: unresolvable → `CatDNS`; host with no IPv4 address → `CatDNS`, "`<host>` has no IPv4 address"; refused or reset →
  `CatConnect`, "Connection refused on port `<port>`"; timeout → `CatTimeout`, "No answer on port `<port>` within `<n>` seconds";
  `safehttp.ErrBlocked` → `CatBlocked`.
- Result sharing: an in-memory map keyed by the dialed `IP:port` (the address from `Phases`) holding the last `Result` and when it was made.
  Within `ShareWindow`, a check whose host resolves to a cached `IP:port` returns a copy of that result (original `CheckedAt` and timings)
  without dialing. Unless the context came from `WithFresh`. Entries older than the window are dropped; the map is bounded (evict oldest past
  10,000 entries). Safe for concurrent use. *Implementer's choice how to resolve before the cache lookup without a second DNS round trip;
  caching by `host:port` with the resolved address checked inside the window is acceptable.*

- [ ] **Step 1: Write the failing tests** (local listener on 127.0.0.1 with `AllowIP` overridden to permit loopback, as existing checker
  tests do):
  - `TestTCPConnects`: success, `Timings.ConnectMs >= 0`, `ErrorCategory == ""`, and the listener read 0 bytes before close.
  - `TestTCPRefused`: closed port → `CatConnect`, summary "Connection refused on port N".
  - `TestTCPTimeout`: a `Dial` hook that blocks until ctx ends → `CatTimeout`, summary names the port and seconds.
  - `TestTCPPortOffListBlocked`: port 25 → `CatBlocked`, `Dial` never called.
  - `TestTCPPrivateAddressBlocked` and `TestTCPMixedPublicPrivateAnswersBlocked` → `CatBlocked`.
  - `TestTCPDeniedOwnAddressBlocked`: an address inside `TCPConfig.Deny` → `CatBlocked`.
  - `TestTCPNoIPv4Address`: resolver returns only IPv6 → `CatDNS`, "<host> has no IPv4 address".
  - `TestTCPSharesResultWithinWindow`: two checks 1 s apart (fake clock) → one `Dial`; second result equals the first.
  - `TestTCPFreshContextBypassesCache`: second check with `WithFresh(ctx)` → two `Dial`s.
  - `TestTCPCacheExpires`: second check after 11 s → two `Dial`s.
  - `TestTCPWithoutWithTCPNeverDials`: plain `NewChecker` → `CatBlocked`, no `Dial`.
- [ ] **Step 2: Run** `go test -count=1 ./internal/checks/ -run TestTCP`. Expected: FAIL.
- [ ] **Step 3: Implement** `tcp.go` per the interfaces above.
- [ ] **Step 4: Run** `go test -race -count=1 ./internal/checks/`. Expected: PASS.
- [ ] **Step 5: Commit** `checks: connect-only TCP checks with shared results`.

### Task 4: Migration and the plan flag

**Files:**
- Create: `migrations/000060_tcp_monitors.up.sql`, `migrations/000060_tcp_monitors.down.sql`
- Modify: `internal/plans/plans.go` (`Plan.TCPEnabled`, `planCols`, scan list), `internal/plans/entitlements.go`
- Test: `internal/plans/entitlements_integration_test.go`, `internal/plans/plans_test.go`

**Interfaces:**
- Produces:
  - Columns: `monitors.tcp_port integer NULL`; `monitors.plan_paused boolean NOT NULL DEFAULT false`; `plans.tcp_enabled boolean NOT NULL
    DEFAULT false` (true for `pro` and `agency`).
  - Constraints: `monitors_kind_check` gains `'tcp'` (pattern: `000038_workflows.up.sql`); `CHECK ((kind = 'tcp') = (tcp_port IS NOT NULL))`.
  - `Plan.TCPEnabled bool` (`json:"tcp_enabled"`).
  - `const LimitTCP = "tcp_monitors"`, with `Message()` text: "TCP port monitors are included in the Pro and Agency plans."
  - `func (s *Service) CanUseTCP(ctx context.Context, db DB, orgID uuid.UUID) error` (pattern: `CanUseMaintenance`).
- Note: `plan_paused` is a stored flag kept in sync by the scheduler (Task 7), separate from `enabled`, so the customer's own pause is never
  touched. This is how "worked out from the plan" is made cheap to query.

- [ ] **Step 1: Write the failing tests**
  - `TestCanUseTCP`: Free → `*LimitError` with `Kind == LimitTCP`; Pro and Agency → nil; a lapsed paid subscription (falls back to Free) →
    `*LimitError`.
  - `TestMonitorsTCPPortConstraint` (integration): inserting `kind='tcp'` without `tcp_port`, or `kind='http'` with one, fails.
- [ ] **Step 2: Run** `go test -count=1 ./internal/plans/ -run 'TCP'`. Expected: FAIL.
- [ ] **Step 3: Write** the migration and the plans changes. The down migration drops the new columns and restores the old kind
  constraint, but first refuses with a clear error (`RAISE EXCEPTION`) if any `tcp` monitor exists. It must never delete customers' monitors.
- [ ] **Step 4: Run** `make migrate` against a scratch DB, then `go test -count=1 ./internal/plans/` and `python3 scripts/check_migrations.py`.
  Expected: PASS.
- [ ] **Step 5: Commit** `plans: TCP monitors on Pro and Agency`.

### Task 5: Creating, editing and reading TCP monitors

**Files:**
- Modify: `internal/monitors/monitors.go` (`TypeTCP`, `CreateInput.TCPPort`, `UpdateInput.TCPPort`, `fields.tcpPort`, `validateTCP`,
  create/update/scan paths, `Monitor.TCP`), `internal/monitors/targets.go`, `internal/httpapi/handlers_monitors.go`
- Create: `internal/monitors/tcp.go` (host parsing and `validateTCP`), `internal/monitors/tcp_integration_test.go`
- Test: `internal/monitors/tcp_test.go`

**Interfaces:**
- Consumes: `checks.IsTCPPort`, `checks.TCPPorts`; `plans.CanUseTCP` (Task 4).
- Produces:
  - `const TypeTCP = "tcp"`
  - `CreateInput.TCPPort *int` / `UpdateInput.TCPPort *int` (`json:"tcp_port"`); the host goes in `url`.
  - `type TCPCheck struct { Port int `json:"port"`; Label string `json:"label"`; PausedForPlan bool `json:"paused_for_plan"` }`;
    `Monitor.TCP *TCPCheck` (`json:"tcp"`), set for TCP monitors only.
  - `func ParseTCPHost(raw string) (host string, port int, err string)` — accepts `host`, `host:port`, `tcp://host:port`, `http(s)://host`,
    a public IPv4 literal; refuses IPv6 literals ("IPv6 addresses aren't supported yet"), credentials, paths, private and reserved literals,
    and the host rules `NormalizeURL` applies (`localhost`, `.local`, `.internal`, single labels). `port` is 0 when none was given.
  - Duplicate key in `targets.go`: TCP targets match on type, lower-cased host and port (`Target` gains `Port int`).
  - `GET /api/v1/tcp-ports` returning `{ports: checks.TCPPorts}` (public to signed-in users; read-only) — the web form's source.

Validation rules (field errors): `tcp_port` required and must satisfy `IsTCPPort` → "must be one of the supported ports"; port 25 →
"port 25 is blocked: checking mail servers from HawkEye's addresses risks them being listed as spam sources"; a port in the host and in
`tcp_port` that disagree → `tcp_port: "doesn't match the port in the host"`. Rejected for `tcp`: `method`, `expected_status_code`, `headers`,
`body`, `auth`, `assertions`, `trace_context`, `capture_failure_body`, `dns_record_type`, `dns_expected`, `dns_change_alerts`,
`dns_change_strict`, `grace_seconds`, `steps`, `secrets`, `cookies`. Creating a `tcp` monitor calls `CanCreateMonitor` then `CanUseTCP`.
The handler returns the existing `EMAIL_NOT_VERIFIED` error, with message "Verify your email address to create TCP port monitors.", for an
unverified user creating or editing a `tcp` monitor. The audit log records the type as today.

- [ ] **Step 1: Write the failing tests**
  - `TestTCPHostPortSplitting` (unit): `db.example.com:5432` → (`db.example.com`, 5432); `tcp://DB.example.com:5432/` → lower-cased;
    `https://db.example.com` → port 0; `[2001:db8::1]:22` and `2001:db8::1` → IPv6 error; `10.0.0.5` → private error; `user@host` → error.
  - `TestCreateTCPMonitor` (integration, Pro org): returns `type: "tcp"`, `url: "db.example.com"`, `tcp: {port: 5432, label: "PostgreSQL"}`.
  - `TestCreateTCPRefusedOnFree`: `*plans.LimitError{Kind: LimitTCP}`.
  - `TestCreateTCPRefusesPort25AndOffList`: 25 → the port 25 message; 2375 and 8082 → "must be one of the supported ports".
  - `TestCreateTCPRejectsHTTPFields`: each rejected field gives a field error.
  - `TestTCPCountsTowardMonitorLimit`: an org at its monitor limit can't add a TCP monitor.
  - `TestTCPDuplicateDetection`: `Covers` matches same host and port, not same host with another port.
  - `TestUpdateTCPPort`: PATCH changes the port; PATCH `type` is refused as today.
  - `TestCreateTCPRequiresVerifiedEmail` (httpapi integration): 403 `EMAIL_NOT_VERIFIED`.
  - `TestTCPPortsEndpoint`: returns 32 entries, 3389 with the warning.
- [ ] **Step 2: Run** `go test -count=1 ./internal/monitors/ ./internal/httpapi/ -run TCP`. Expected: FAIL.
- [ ] **Step 3: Implement** following the DNS paths in `monitors.go` (`case TypeDNS` at create, validate, scan and update).
- [ ] **Step 4: Run** `go test -count=1 ./internal/monitors/ ./internal/httpapi/`. Expected: PASS.
- [ ] **Step 5: Commit** `monitors: create and edit TCP port monitors`.

### Task 6: Running TCP checks (worker only) and deploy checks

**Files:**
- Modify: `internal/runcheck/runcheck.go`, `internal/worker/worker.go`, `cmd/worker/main.go`, `internal/config/` (new setting),
  `internal/deploys/deploys.go`
- Test: `internal/runcheck/runcheck_integration_test.go` (create if absent), `internal/worker/worker_integration_test.go`,
  `internal/deploys/deploys_integration_test.go`

**Interfaces:**
- Consumes: `Checker.CheckTCP`, `Checker.TCPEnabled`, `checks.WithFresh` (Task 3); `monitors.TypeTCP` (Task 5).
- Produces:
  - `runcheck.ErrWorkerOnly = errors.New("TCP monitors are checked by the worker only")`.
  - `runcheck.Run`: for `kind == tcp`, returns `ErrWorkerOnly` when `!checker.TCPEnabled()`; returns `ErrInactive` when the monitor is
    `plan_paused` or its organization's effective plan lacks `tcp_enabled`; otherwise `checker.CheckTCP(ctx, TCPTarget{Host: url, Port:
    tcp_port, Timeout})`.
  - Worker: wraps ctx with `checks.WithFresh` when `job.Recheck`; treats `ErrWorkerOnly` like `ErrSetup` (log and report; never recorded).
  - Config: `CHECK_DENY_ADDRESSES` (comma list of IPs or CIDRs; HawkEye's own public addresses), parsed into `[]netip.Prefix`; invalid entries
    fail worker startup. `cmd/worker/main.go` builds `checks.NewChecker(safehttp.Config{}).WithTCP(checks.TCPConfig{Deny: cfg.CheckDeny})`.
  - Deploys: the monitor query excludes `kind = 'tcp'`; a second query lists them. The finish/check response gains `scheduled_only:
    [{monitor_id, name}]` (empty array when none), documented as "TCP monitors: checked on schedule only". They never affect `passed`.

- [ ] **Step 1: Write the failing tests**
  - `TestRunTCPNeedsWorkerChecker`: `Run` with a plain checker → `ErrWorkerOnly`.
  - `TestRunTCPPlanPausedIsInactive`: org downgraded to Free → `ErrInactive`.
  - `TestWorkerRecordsTCPCheck`: a due TCP monitor against a local listener is checked and recorded with timings.
  - `TestWorkerRecheckDialsFresh`: a re-check job inside the share window dials again.
  - `TestDeployCheckListsTCPAsScheduledOnly`: a deploy covering one HTTP and one TCP monitor checks only the HTTP one; response
    `scheduled_only` has the TCP monitor; `passed` reflects the HTTP check only.
  - `TestConfigCheckDenyAddresses`: parses `203.0.113.7,198.51.100.0/24`; rejects `nonsense`.
- [ ] **Step 2: Run** `go test -count=1 ./internal/runcheck/ ./internal/worker/ ./internal/deploys/ ./internal/config/ -run 'TCP|Deny|ScheduledOnly'`.
  Expected: FAIL.
- [ ] **Step 3: Implement.** Update the `runcheck` package comment (it now says only the worker runs TCP checks).
- [ ] **Step 4: Run** the four packages in full. Expected: PASS.
- [ ] **Step 5: Commit** `worker: run TCP checks; deploy checks leave them to the schedule`.

### Task 7: Pausing TCP monitors after a downgrade

**Files:**
- Modify: `internal/scheduler/scheduler.go`, `internal/incidents/incidents.go`, `internal/badges/badges.go`,
  `internal/statuspage/statuspage.go`, `internal/reports/reports.go`, `internal/monitors/monitors.go` (scan `plan_paused` into
  `TCP.PausedForPlan`), and every other query that treats `enabled` as "is being checked" (find them with
  `grep -rn "enabled" internal --include='*.go' | grep -v _test`).
- Test: `internal/scheduler/scheduler_integration_test.go`, `internal/incidents/incidents_integration_test.go`,
  `internal/badges/badges_test.go`, `internal/statuspage/` tests

**Interfaces:**
- Produces:
  - `func (s *Scheduler) syncPlanPauses(ctx context.Context) error`, run once per tick before selecting due monitors: one statement sets
    `plan_paused = true` on `tcp` monitors whose organization's effective plan lacks `tcp_enabled`, and `false` where it has it; for monitors
    that just became paused, it calls `incidents.Engine.StoppedForPlan` in the same transaction.
  - `func (Engine) StoppedForPlan(ctx context.Context, tx pgx.Tx, monitorID uuid.UUID) error`: resolves the open incident (if any) with the
    note "Monitoring stopped: TCP monitors need a paid plan" and sends **no** recovery alert.
  - Every "being checked" query uses `enabled AND NOT plan_paused` (scheduler due query and `Lag`, deploys, reports counts); badges and
    status pages show a plan-paused monitor exactly as a paused one.

- [ ] **Step 1: Write the failing tests**
  - `TestPlanPauseStopsScheduling`: Pro org with a TCP monitor downgrades to Free → after a tick, no job queued, `plan_paused` true,
    `enabled` still true.
  - `TestPlanPauseResumesOnUpgrade`: upgrade back → next tick queues it; a TCP monitor the customer paused (`enabled=false`) stays paused.
  - `TestPlanPauseResolvesOpenIncidentWithoutRecoveryAlert`: open incident → resolved with the note; no recovery notification queued.
  - `TestBadgeShowsPlanPausedAsPaused` and `TestStatusPageShowsPlanPausedAsPaused`.
  - `TestPlanPauseLeavesOtherTypesAlone`: HTTP and DNS monitors of the downgraded org are unaffected.
- [ ] **Step 2: Run** `go test -count=1 ./internal/scheduler/ ./internal/incidents/ ./internal/badges/ ./internal/statuspage/ -run PlanPause`.
  Expected: FAIL.
- [ ] **Step 3: Implement.** Keep `syncPlanPauses` to a fixed number of statements per tick (the scheduler batches its writes; see
  commit `f9e5eec`).
- [ ] **Step 4: Run** those packages plus `./internal/reports/` in full. Expected: PASS.
- [ ] **Step 5: Commit** `scheduler: pause TCP monitors when the plan no longer includes them`.

### Task 8: Alerts, incident drafts and reports

**Files:**
- Modify: `internal/notifications/render.go` (and its templates), `internal/notifications/channels.go`, `internal/incidentdraft/incidentdraft.go`,
  `internal/reportpdf/reportpdf.go`, `internal/reports/monthly.go`, `internal/monitors/tags.go` (if it switches on type)
- Test: `internal/notifications/notifications_test.go`, `internal/incidentdraft/` tests

**Interfaces:**
- Consumes: `Alert.MonitorType == "tcp"`; the alert needs the port, so the alert's target text is `host:port` (add `Alert.Port int` filled
  where alerts are built from monitors, or build the target string there; implementer's choice).
- Produces: `func (a Alert) IsTCP() bool`; `monitorType()` returns `"tcp"`.
- Copy: outage "`db.example.com:5432` is not accepting connections (`<summary>`)"; recovery "`db.example.com:5432` is accepting connections
  again". Every channel (email, Slack, Discord, Teams, Telegram, PagerDuty, webhooks) names `host:port`, never a URL.

- [ ] **Step 1: Write the failing tests**
  - `TestTCPOutageAlertNamesHostPort` across each channel renderer.
  - `TestTCPRecoveryAlert`.
  - `TestIncidentDraftTCPWording`: a draft for a TCP outage talks about the service on port N, not a website.
- [ ] **Step 2: Run** `go test -count=1 ./internal/notifications/ ./internal/incidentdraft/ -run TCP`. Expected: FAIL.
- [ ] **Step 3: Implement.** Check `reportpdf` and monthly report labels show `host:port` for TCP monitors.
- [ ] **Step 4: Run** `go test -count=1 ./internal/notifications/ ./internal/incidentdraft/ ./internal/reportpdf/ ./internal/reports/`.
  Expected: PASS.
- [ ] **Step 5: Commit** `notifications: TCP port monitor alerts`.

### Task 9: MCP tools

**Files:**
- Modify: `internal/mcpserver/tools.go`, `internal/mcpserver/setup.go` (if it switches on type)
- Test: `internal/httpapi/mcp_integration_test.go`

**Interfaces:**
- Consumes: `CreateInput{Type: "tcp", URL: host, TCPPort: &port}`.
- Produces: `CreateMonitorInput.Port int` (`json:"port,omitempty"`, schema text "tcp only: one of the supported ports, such as 5432");
  `host` schema text becomes "dns and tcp: the host name (tcp also accepts a public IPv4 address)"; `type` accepts `tcp`; the tool
  description lists the supported ports grouped as in `TCPPorts`; `MonitorDetail` gains `Port int` (`omitempty`). Refusal for a `tcp`
  call with `url`, `record_type`, `expected` or `grace_minutes`: "A TCP monitor takes host and port; url, record_type, expected and
  grace_minutes are for other types." Unknown type message: "type must be website, heartbeat, dns or tcp."

- [ ] **Step 1: Write the failing tests**
  - `TestMCPCreateTCPMonitor` (Pro): succeeds; `get_monitor` and `list_monitors` show `port`.
  - `TestMCPCreateTCPOnFreeRefused`: the plan message.
  - `TestMCPCreateTCPRefusesURL`: the refusal above.
- [ ] **Step 2: Run** `go test -count=1 ./internal/httpapi/ -run MCP.*TCP`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -count=1 ./internal/httpapi/ -run MCP`. Expected: PASS.
- [ ] **Step 5: Commit** `mcp: create and read TCP port monitors`.

### Task 10: Web app

**Files:**
- Modify: `web/src/api.ts`, `web/src/pages/MonitorFormPage.tsx`, `web/src/pages/MonitorsPage.tsx`, `web/src/pages/MonitorDetailPage.tsx`,
  `web/src/components/StatusBadge.tsx`
- Test: `web/src/pages/MonitorFormPage.test.tsx`, `web/src/pages/MonitorsPage.test.tsx`, `web/src/components/StatusBadge.test.tsx`

**Interfaces:**
- Consumes: `GET /api/v1/tcp-ports`, `Monitor.tcp`, `Plan.tcp_enabled` (Tasks 4–5).
- Produces: `MonitorType` gains `'tcp'`; `type TcpPort = {port: number; label: string; group: string; warning?: string}`;
  `Monitor.tcp: {port: number; label: string; paused_for_plan: boolean} | null`.

UI (from the spec's sketch): a "TCP port" radio; Host input and a Port `<select>` grouped with `<optgroup>` by `group`, options
`"5432 · PostgreSQL"`; pasting `host:port` into Host fills both; the 3389 warning shows under the select when 3389 is chosen. On a plan
without `tcp_enabled`, the radio stays visible and choosing it shows "TCP port monitors are included in the Pro and Agency plans." with
a link to `/billing` instead of the form. Monitors list shows `host:port` and no certificate badge. Detail page shows host:port, DNS and
connect timings, no SSL card, and "Paused: TCP monitors need a paid plan" when `paused_for_plan`. Page title: "Monitor a TCP port".

- [ ] **Step 1: Write the failing tests**
  - `creates a TCP monitor`: fills host and port 5432, submits `{type: 'tcp', url: 'db.example.com', tcp_port: 5432, ...}`.
  - `splits a pasted host:port`.
  - `shows the RDP warning only for 3389`.
  - `shows the upgrade note on Free`.
  - `lists TCP monitors as host:port without a certificate badge`.
  - `shows paused for plan on the detail page`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/pages/MonitorFormPage.test.tsx src/pages/MonitorsPage.test.tsx`. Expected: FAIL.
- [ ] **Step 3: Implement**, following the DNS branches in each file.
- [ ] **Step 4: Run** `cd web && npm test && npm run build`. Expected: PASS.
- [ ] **Step 5: Commit** `web: TCP port monitors in the form, list and detail pages`.

### Task 11: Worker firewall and HawkEye's own addresses in production

**Files:**
- Modify: `deploy/egress-filter.sh`, `scripts/verify-egress.sh` (create if absent), `deploy/docker-compose.worker.yml`,
  `deploy/docker-compose.prod.yml`, the deploy/regional scripts that write the worker's environment (`scripts/deploy.sh`,
  `scripts/regional-sync.sh`), `docs/deployment.md`
- Test: `scripts/test_host_scripts.py`, `internal/checks/tcp_ports_sync_test.go`

**Interfaces:**
- Consumes: `checks.TCPPorts` (Task 1); `CHECK_DENY_ADDRESSES` (Task 6).
- Produces:
  - `egress-filter.sh`: a `TCP_PORTS` variable listing 80, 443 and the 32 ports; after the private-range drops, `-p tcp -m multiport
    --dports <list> -j ACCEPT` (split into chunks of 15, the multiport limit), then `-p tcp -j DROP`, then the existing final ACCEPT (for
    non-TCP such as the resolver path already accepted above). `ALLOW_TCP` and DNS accepts stay first.
  - `verify-egress.sh`: from inside the worker network, connecting to a public host on 443 succeeds and on 25 and 2375 is dropped.
  - `CHECK_DENY_ADDRESSES` filled on every worker (primary and regional) with the public IPs of all HawkEye hosts, taken from OpenTofu
    outputs by the existing deploy/regional sync scripts, so a new region is covered on its next deploy. Do not change instance
    `user_data` in a way that replaces existing hosts; confirm with the CI `tofu plan` output.

- [ ] **Step 1: Write the failing tests**
  - `TestEgressScriptPortsMatchAllowlist` (Go): parses `TCP_PORTS` from `deploy/egress-filter.sh`; equals {80, 443} ∪ `TCPPorts`.
  - In `scripts/test_host_scripts.py`: the generated iptables commands (dry-run mode or by stubbing `iptables`) contain the multiport
    accepts before `-p tcp -j DROP`, and `ALLOW_TCP` entries come first.
  - In `scripts/test_host_scripts.py`: the sync script writes `CHECK_DENY_ADDRESSES` containing every host IP from a fake tofu output.
- [ ] **Step 2: Run** `go test -count=1 ./internal/checks/ -run EgressScript` and `python3 -m pytest scripts/test_host_scripts.py`.
  Expected: FAIL.
- [ ] **Step 3: Implement.** Also confirm, and note in `docs/deployment.md`, that nothing else the worker sends (alert webhooks via
  `safehttp` on 80/443, the SMTP relay in `ALLOW_TCP`, Stripe and the ads API on 443) needs another public port.
- [ ] **Step 4: Run** both commands. Expected: PASS. After the CI deploy, run `scripts/verify-egress.sh` on production and each region;
  expected: 443 open, 25 and 2375 dropped.
- [ ] **Step 5: Commit** `deploy: worker firewall allows only web and TCP monitor ports`.

### Task 12: Docs, legal, website and pricing

**Files:**
- Modify: `docs/api.md` (new "TCP port monitors" section with the port table, `POST /monitors` row, `GET /tcp-ports`, deploy
  `scheduled_only`), `docs/architecture.md`, `docs/security.md` (replace "TCP port monitors (policy decided, not built)" with the built
  controls, the 32-port list, the dropped destination cap and its reason, and test names), `docs/operations.md` (abuse runbook: find an
  organization's TCP monitors and stop them; read `CHECK_DENY_ADDRESSES`), `docs/legal-placeholders.md`, `README.md`,
  `web/src/pages/LegalPages.tsx` (acceptable use: only check services you run or are authorized to check),
  `web/src/pages/docs/DocsPages.tsx`, `web/src/pages/LandingPage.tsx`, `web/src/pages/MonitoringLandingPage.tsx`,
  `web/src/components/PlanDetails.tsx`, `web/public/llms.txt`, `web/src/seo.ts`, `HawkEye-Product-Roadmap-2.md` (item 12 shipped)
- Test: `web/src/pages/PlanCardsInSync.test.tsx`, `web/src/pages/docs/DocsPages.test.tsx`, `web/src/pages/LandingPage.test.tsx`,
  `web/src/seo.test.ts`

**Interfaces:**
- Pricing cards: Pro and Agency gain the line "TCP port monitors"; Free does not.

- [ ] **Step 1: Update the tests** for the pricing cards, docs pages, landing page and SEO to expect TCP port monitors.
- [ ] **Step 2: Run** `cd web && npm test`. Expected: FAIL on those tests.
- [ ] **Step 3: Write** the copy and docs. Legal pages say "HawkEye Observer"; everything else says "HawkEye".
- [ ] **Step 4: Run** `cd web && npm test && npm run build`, then `make check`. Expected: PASS. Grep the diff for British spellings
  (`colour|behaviour|organis|analys(e|ing)|centre|cancelled|labelled|catalogue|grey|towards`); expected: none.
- [ ] **Step 5: Commit** `docs: TCP port monitors`.
