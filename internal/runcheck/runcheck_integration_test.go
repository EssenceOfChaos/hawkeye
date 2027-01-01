package runcheck_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/runcheck"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/testutil"
)

// tcpMonitor adds a TCP monitor for 127.0.0.1:5432 to a new organization on plan (status active), or with no subscription when plan is "".
func tcpMonitor(t *testing.T, pool *pgxpool.Pool, plan string) (org, id uuid.UUID) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if plan != "" {
		if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`, org, plan); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, kind, tcp_port, check_interval_seconds, timeout_seconds)
		VALUES ($1, 'db', '127.0.0.1', 'tcp', 5432, 60, 2) RETURNING id`, org).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return org, id
}

// tcpChecker is a worker's checker whose connections all go to a local listener, whatever port the monitor names.
func tcpChecker(t *testing.T) *checks.Checker {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	return checks.NewChecker(safehttp.Config{
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp4", ln.Addr().String())
		},
		AllowIP:   func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") },
		AllowPort: func(int) bool { return true },
	}).WithTCP(checks.TCPConfig{})
}

// The API process (deploy checks) has no TCP support: it refuses TCP monitors instead of failing them.
func TestRunTCPNeedsWorkerChecker(t *testing.T) {
	pool := testutil.NewPool(t)
	_, id := tcpMonitor(t, pool, "pro")
	_, err := runcheck.Run(t.Context(), pool, checks.NewChecker(safehttp.Config{}), testutil.SecretBox(), id, 0)
	if !errors.Is(err, runcheck.ErrWorkerOnly) {
		t.Fatalf("got %v, want ErrWorkerOnly", err)
	}

	res, err := runcheck.Run(t.Context(), pool, tcpChecker(t), testutil.SecretBox(), id, 0)
	if err != nil || !res.Success || res.Timings == nil || res.ResponseTimeMs == nil {
		t.Fatalf("worker checker: %v %+v", err, res)
	}
}

// A TCP monitor whose organization's plan no longer includes TCP monitors is not checked, whether or not the scheduler has paused it yet.
func TestRunTCPPlanPausedIsInactive(t *testing.T) {
	pool := testutil.NewPool(t)
	checker := tcpChecker(t)
	run := func(id uuid.UUID) error {
		_, err := runcheck.Run(t.Context(), pool, checker, testutil.SecretBox(), id, 0)
		return err
	}

	org, id := tcpMonitor(t, pool, "pro")
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'free') WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	if err := run(id); !errors.Is(err, runcheck.ErrInactive) {
		t.Fatalf("downgraded to Free: %v", err)
	}

	org, id = tcpMonitor(t, pool, "agency")
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET status = 'canceled' WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	if err := run(id); !errors.Is(err, runcheck.ErrInactive) {
		t.Fatalf("canceled subscription: %v", err)
	}

	if _, id = tcpMonitor(t, pool, ""); !errors.Is(run(id), runcheck.ErrInactive) {
		t.Fatal("no subscription: want ErrInactive")
	}

	_, id = tcpMonitor(t, pool, "pro")
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET plan_paused = true WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := run(id); !errors.Is(err, runcheck.ErrInactive) {
		t.Fatalf("plan_paused: %v", err)
	}

	org, id = tcpMonitor(t, pool, "pro")
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET status = 'past_due' WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	if err := run(id); err != nil {
		t.Fatalf("past due keeps the plan during the grace period: %v", err)
	}
}

// The monitor's own timeout applies, capped by the caller's.
func TestRunTCPUsesTheMonitorTimeout(t *testing.T) {
	pool := testutil.NewPool(t)
	_, id := tcpMonitor(t, pool, "pro")
	checker := checks.NewChecker(safehttp.Config{
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
		AllowIP:   func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") },
		AllowPort: func(int) bool { return true },
	}).WithTCP(checks.TCPConfig{})
	start := time.Now()
	res, err := runcheck.Run(t.Context(), pool, checker, testutil.SecretBox(), id, time.Second)
	if err != nil || res.Success || res.ErrorCategory != checks.CatTimeout {
		t.Fatalf("%v %+v", err, res)
	}
	if took := time.Since(start); took > 1900*time.Millisecond {
		t.Fatalf("took %v: the 1s cap should apply over the monitor's 2s", took)
	}
}

// A TCP check accepts a shared result no older than a third of the monitor's interval.
func TestLoadTCPSetsTheSharedResultsAge(t *testing.T) {
	pool := testutil.NewPool(t)
	_, id := tcpMonitor(t, pool, "pro")
	for interval, want := range map[int]time.Duration{15: 5 * time.Second, 60: 20 * time.Second} {
		if _, err := pool.Exec(t.Context(), `UPDATE monitors SET check_interval_seconds = $2 WHERE id = $1`, id, interval); err != nil {
			t.Fatal(err)
		}
		spec, err := runcheck.Load(t.Context(), pool, testutil.SecretBox(), id, 0)
		if err != nil || spec.TCP.MaxSharedAge != want {
			t.Errorf("every %d s: %+v, %v", interval, spec.TCP, err)
		}
	}
}

// A web monitor passes on any status in its list, including a class, and fails on the others.
func TestRunExpectedStatusCodes(t *testing.T) {
	pool := testutil.NewPool(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	t.Cleanup(srv.Close)
	checker := checks.NewChecker(safehttp.Config{
		AllowIP:   func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") },
		AllowPort: func(int) bool { return true },
	})
	var org uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = 'pro'`, org); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		single *int
		codes  []string
		pass   bool
	}{
		{nil, []string{"2xx", "401"}, true},
		{nil, []string{"200", "204"}, false},
		{nil, nil, false},        // no list: below 400 passes, 401 fails
		{ptrInt(401), nil, true}, // a row saved before lists existed
	} {
		var id uuid.UUID
		if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, timeout_seconds, expected_status_code, expected_status_codes)
			VALUES ($1, 'api', $2, 60, 5, $3, $4) RETURNING id`, org, srv.URL, c.single, c.codes).Scan(&id); err != nil {
			t.Fatal(err)
		}
		res, err := runcheck.Run(t.Context(), pool, checker, testutil.SecretBox(), id, 0)
		if err != nil || res.Success != c.pass {
			t.Errorf("%v %v: success=%v err=%v %s", c.single, c.codes, res.Success, err, res.ErrorSummary)
		}
	}
}

func ptrInt(v int) *int { return &v }
