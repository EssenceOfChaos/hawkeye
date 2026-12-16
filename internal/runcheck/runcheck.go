// Package runcheck runs one saved monitor's check: it loads the monitor's request (opening its stored credentials), and performs the website,
// DNS, TCP or multi-step check. The worker uses it for scheduled checks and internal/deploys for the checks a pipeline asks for after a deploy, so
// both check a monitor in exactly the same way. TCP checks are the exception: only the worker runs them (its Checker has WithTCP, behind the
// egress firewall), and deploy checks leave TCP monitors to their schedule.
package runcheck

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/secrets"
)

var (
	// ErrInactive means the monitor was deleted or paused: there is nothing to check.
	ErrInactive = errors.New("monitor deleted or paused")
	// ErrSetup means the monitor's stored credentials or workflow can't be opened: an operator problem, never a failing website.
	ErrSetup = errors.New("monitor can't be prepared for checking")
	// ErrHeartbeat means the monitor is a heartbeat: HawkEye waits for its pings instead of checking it.
	ErrHeartbeat = errors.New("heartbeat monitors are not checked")
	// ErrWorkerOnly means the monitor is a TCP monitor and the checker has no TCP support: only the worker opens TCP connections.
	ErrWorkerOnly = errors.New("TCP monitors are checked by the worker only")
)

// Run checks the monitor now. As with checks.Checker, a failing website is a Result with Success false; the error is for a monitor that can't
// be checked (ErrInactive, ErrHeartbeat, ErrWorkerOnly, ErrSetup), a database error, or ctx ending first. timeout, when above zero, caps the monitor's own
// timeout (a deploy check has less time than a scheduled one).
func Run(ctx context.Context, pool *pgxpool.Pool, checker *checks.Checker, box *secrets.Box, monitorID uuid.UUID, timeout time.Duration) (checks.Result, error) {
	var t checks.Target
	var enabled bool
	var timeoutSecs, tcpPort int
	var dnsType, dnsExpected, kind string // dnsType is set for DNS monitors, whose url is the host name to look up
	var planPaused, planHasTCP bool
	// planHasTCP is the organization's effective plan's tcp_enabled (plans.EffectivePlan: the subscribed plan while the subscription grants paid
	// access, otherwise Free), worked out here so a check stays one round trip.
	var expected *int
	var expectedCodes []string
	err := pool.QueryRow(ctx, `SELECT m.url, m.method, m.expected_status_code, m.expected_status_codes, m.timeout_seconds, m.enabled,
		m.request_headers, COALESCE(m.request_body, ''), m.auth_type, COALESCE(m.auth_username, ''), COALESCE(m.auth_header_name, ''),
		COALESCE(m.auth_secret, ''), m.assertions, COALESCE(m.dns_record_type, ''), COALESCE(m.dns_expected, ''), m.kind, m.trace_context,
		m.capture_failure_body, COALESCE(m.tcp_port, 0), m.plan_paused,
		`+plans.TCPEnabledSQL("m.organization_id", "$2", "$3")+`
		FROM monitors m WHERE m.id = $1 AND m.deleted_at IS NULL`, monitorID, plans.PaidAccessStatuses(), plans.FreeCode).
		Scan(&t.URL, &t.Method, &expected, &expectedCodes, &timeoutSecs, &enabled, &t.Headers, &t.Body, &t.Auth.Type,
			&t.Auth.Username, &t.Auth.HeaderName, &t.Auth.Secret, &t.Assertions, &dnsType, &dnsExpected, &kind, &t.TraceContext, &t.CaptureBody,
			&tcpPort, &planPaused, &planHasTCP)
	t.ExpectedStatus = checks.StatusCodesFrom(expected, expectedCodes)
	switch {
	case errors.Is(err, pgx.ErrNoRows) || err == nil && !enabled:
		return checks.Result{}, ErrInactive
	case err != nil:
		return checks.Result{}, err
	case kind == monitors.TypeHeartbeat:
		return checks.Result{}, ErrHeartbeat
	case kind == monitors.TypeTCP && !checker.TCPEnabled():
		return checks.Result{}, ErrWorkerOnly
	case kind == monitors.TypeTCP && (planPaused || !planHasTCP):
		// The scheduler pauses such monitors; this covers a job queued before it did, so a downgraded plan stops TCP checks at once.
		return checks.Result{}, ErrInactive
	}
	if t.Auth.Secret != "" {
		plain, err := box.Open(t.Auth.Secret, monitorID.String())
		if err != nil {
			return checks.Result{}, fmt.Errorf("%w: open credentials: %w", ErrSetup, err)
		}
		t.Auth.Secret = plain
	}
	t.Timeout = time.Duration(timeoutSecs) * time.Second
	if timeout > 0 {
		t.Timeout = min(t.Timeout, timeout)
	}
	switch {
	case kind == monitors.TypeTCP:
		return checker.CheckTCP(ctx, checks.TCPTarget{Host: t.URL, Port: tcpPort, Timeout: t.Timeout})
	case kind == monitors.TypeWorkflow:
		wf, err := monitors.Runnable(ctx, pool, box, monitorID)
		if err != nil {
			return checks.Result{}, fmt.Errorf("%w: load workflow: %w", ErrSetup, err)
		}
		wf.CaptureBody, wf.TraceContext = t.CaptureBody, t.TraceContext
		return checker.RunWorkflow(ctx, wf)
	case dnsType != "":
		return checker.CheckDNS(ctx, checks.DNSTarget{Host: t.URL, RecordType: dnsType, Expected: dnsExpected, Timeout: t.Timeout})
	default:
		return checker.Check(ctx, t)
	}
}
