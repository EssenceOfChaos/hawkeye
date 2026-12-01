package deploys

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/plans"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/testutil"
	"hawkeye/internal/validation"
)

func setup(t *testing.T, plan string) (*Service, *pgxpool.Pool, uuid.UUID) {
	t.Helper()
	pool := testutil.NewPool(t)
	var org uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`, org, plan); err != nil {
		t.Fatal(err)
	}
	return NewService(pool, plans.NewService("http://app.test"), checks.NewChecker(safehttp.Config{}), testutil.SecretBox()), pool, org
}

func monitor(t *testing.T, pool *pgxpool.Pool, org uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'm', 'https://example.com', 60) RETURNING id`, org).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func quiet(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) bool {
	t.Helper()
	var q bool
	if err := pool.QueryRow(t.Context(), `SELECT in_maintenance(organization_id, id, now()) FROM monitors WHERE id = $1`, id).Scan(&q); err != nil {
		t.Fatal(err)
	}
	return q
}

// A pipeline that never calls finish doesn't leave alerts off: the deploy ends by itself after its minutes.
func TestADeployEndsByItself(t *testing.T) {
	s, pool, org := setup(t, "pro")
	id := monitor(t, pool, org)
	s.now = func() time.Time { return time.Now().Add(-3 * time.Minute) } // started 3 minutes ago, for 2
	d, _, err := s.Start(t.Context(), org, nil, StartInput{Minutes: 2})
	if err != nil {
		t.Fatal(err)
	}
	if quiet(t, pool, id) {
		t.Fatal("still quiet after its minutes")
	}
	s.now = time.Now
	list, err := s.List(t.Context(), org, 5)
	if err != nil || len(list) != 1 || list[0].ID != d.ID || list[0].Active || list[0].FinishedAt != nil {
		t.Fatalf("%v %+v", err, list)
	}
	// A new deploy for the same monitors opens a new window, rather than extending the one that ended.
	d2, extended, err := s.Start(t.Context(), org, nil, StartInput{})
	if err != nil || extended || d2.ID == d.ID || !quiet(t, pool, id) {
		t.Fatalf("%v extended=%v", err, extended)
	}
}

func TestDeployLimits(t *testing.T) {
	s, pool, org := setup(t, "agency")
	for range 11 {
		monitor(t, pool, org)
	}
	// Up to PerHour starts an hour (extending counts as a start only once: it opens no window).
	for i := range PerHour {
		note := "n"
		if _, err := pool.Exec(t.Context(), `INSERT INTO maintenance_windows (organization_id, kind, name, starts_at, duration_minutes, note)
			VALUES ($1, 'deploy', 'Deploy', now() - interval '50 minutes', 1, $2)`, org, note); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if _, _, err := s.Start(t.Context(), org, nil, StartInput{}); !errors.Is(err, ErrTooMany) {
		t.Fatalf("over the hourly limit: %v", err)
	}
	// A check covers at most MaxChecked monitors.
	var ve *validation.Error
	if _, err := s.CheckNow(t.Context(), org, Target{}); !errors.As(err, &ve) {
		t.Fatalf("11 monitors: %v", err)
	}
}

func tcpMonitor(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, kind, tcp_port, check_interval_seconds)
		VALUES ($1, $2, 'db.example.com', 'tcp', 5432, 60) RETURNING id`, org, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// The API process can't open TCP connections, so a check after a deploy leaves TCP monitors to their schedule and says so. They never fail it,
// and they don't count toward the monitors one check may cover.
func TestDeployCheckListsTCPAsScheduledOnly(t *testing.T) {
	s, pool, org := setup(t, "pro")
	s.checker = checks.NewChecker(safehttp.Config{ // reaches the local test site; TCP checks stay off, as in the API
		AllowIP:   func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") },
		AllowPort: func(int) bool { return true },
	})
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	var web uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, timeout_seconds)
		VALUES ($1, 'Website', $2, 60, 2) RETURNING id`, org, srv.URL).Scan(&web); err != nil {
		t.Fatal(err)
	}
	db := tcpMonitor(t, pool, org, "Database")
	paused := tcpMonitor(t, pool, org, "Paused")
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET enabled = false WHERE id = $1`, paused); err != nil {
		t.Fatal(err)
	}
	planPaused := tcpMonitor(t, pool, org, "Plan paused") // the plan no longer includes TCP monitors: not checked on schedule either
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET plan_paused = true WHERE id = $1`, planPaused); err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.Start(t.Context(), org, nil, StartInput{Target: Target{MonitorIDs: []uuid.UUID{web, db, planPaused}}}); err != nil {
		t.Fatal(err)
	}
	_, out, err := s.Finish(t.Context(), org, nil, "latest", true)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Passed || len(out.Checks) != 1 || out.Checks[0].MonitorID != web || !out.Checks[0].Passed {
		t.Fatalf("only the website is checked: %+v", out)
	}
	if len(out.ScheduledOnly) != 1 || out.ScheduledOnly[0] != (ScheduledOnly{MonitorID: db, Name: "Database"}) {
		t.Fatalf("scheduled only %+v", out.ScheduledOnly)
	}

	status = http.StatusServiceUnavailable
	out, err = s.CheckNow(t.Context(), org, Target{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Passed || len(out.Checks) != 1 || len(out.ScheduledOnly) != 1 || out.ScheduledOnly[0].MonitorID != db {
		t.Fatalf("a failing website fails the check: %+v", out)
	}

	// Only checked monitors count toward MaxChecked.
	for range MaxChecked {
		tcpMonitor(t, pool, org, "More")
	}
	status = http.StatusOK
	if out, err = s.CheckNow(t.Context(), org, Target{}); err != nil || !out.Passed || len(out.ScheduledOnly) != MaxChecked+1 {
		t.Fatalf("%v %+v", err, out)
	}

	// With no TCP monitor, the list is empty, not missing.
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() WHERE kind = 'tcp'`); err != nil {
		t.Fatal(err)
	}
	if out, err = s.CheckNow(t.Context(), org, Target{}); err != nil || out.ScheduledOnly == nil || len(out.ScheduledOnly) != 0 {
		t.Fatalf("%v %#v", err, out.ScheduledOnly)
	}
}
