package monitors_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/database"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/testutil"
	"hawkeye/migrations"
)

// setupFast is setup on a plan that allows checks every 15 seconds. No plan does yet (docs/plan-fifteen-second-checks.md), so this test
// database's Agency plan is changed to.
func setupFast(t *testing.T) (*monitors.Service, *pgxpool.Pool, uuid.UUID) {
	t.Helper()
	svc, pool, org := setup(t, "agency", "active")
	if _, err := pool.Exec(t.Context(), `UPDATE plans SET minimum_check_interval_seconds = 15 WHERE code = 'agency'`); err != nil {
		t.Fatal(err)
	}
	return svc, pool, org
}

func TestNoPlanOnSaleAllowsFifteenSecondsYet(t *testing.T) {
	svc, pool, org := setup(t, "agency", "active")
	in := newIn("Fast")
	in.CheckIntervalSeconds = ptr(15)
	_, err := svc.Create(t.Context(), org, in)
	var le *plans.LimitError
	if !errors.As(err, &le) || le.Kind != plans.LimitCheckInterval || le.Limit != 30 {
		t.Fatalf("Agency at 15 seconds: %v", err)
	}
	var faster int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM plans WHERE active AND minimum_check_interval_seconds < 30`).Scan(&faster); err != nil || faster != 0 {
		t.Fatalf("%d plans on sale allow less than 30 seconds (%v)", faster, err)
	}
}

// Websites and TCP ports may be checked every 15 seconds. Without a timeout they get half the interval, 7 seconds, rather than the usual 10.
func TestFifteenSecondWebsitesAndPorts(t *testing.T) {
	svc, _, org := setupFast(t)
	site := newIn("Site")
	port := monitors.CreateInput{Type: monitors.TypeTCP, Name: "Port", URL: "db.example.com", TCPPort: ptr(5432)}
	for _, in := range []monitors.CreateInput{site, port} {
		in.CheckIntervalSeconds = ptr(15)
		m, err := svc.Create(t.Context(), org, in)
		if err != nil {
			t.Fatalf("%s: %v", in.Name, err)
		}
		if m.CheckIntervalSeconds != 15 || m.EffectiveCheckIntervalSeconds != 15 || m.TimeoutSeconds != 7 {
			t.Errorf("%s: every %d s (effective %d), timeout %d s", in.Name, m.CheckIntervalSeconds, m.EffectiveCheckIntervalSeconds, m.TimeoutSeconds)
		}
		in.CheckIntervalSeconds = ptr(14)
		_, err = svc.Create(t.Context(), org, in)
		if msg := fieldErr(t, err, "check_interval_seconds"); msg != "must be between 15 and 86400" {
			t.Errorf("%s at 14 seconds: %q", in.Name, msg)
		}
	}

	// Fifteen seconds is something a person picks: the default stays a minute, with the usual timeout.
	m, err := svc.Create(t.Context(), org, site)
	if err != nil || m.CheckIntervalSeconds != 60 || m.TimeoutSeconds != 10 {
		t.Fatalf("default: every %d s, timeout %d s, %v", m.CheckIntervalSeconds, m.TimeoutSeconds, err)
	}
}

// A timeout someone chose is never lowered for them.
func TestFifteenSecondsRefusesALongerTimeout(t *testing.T) {
	svc, _, org := setupFast(t)
	in := newIn("Site")
	in.CheckIntervalSeconds, in.TimeoutSeconds = ptr(15), ptr(8)
	_, err := svc.Create(t.Context(), org, in)
	if msg := fieldErr(t, err, "timeout_seconds"); msg != "must be at most 7 seconds (half the check interval)" {
		t.Fatalf("message = %q", msg)
	}

	m, err := svc.Create(t.Context(), org, newIn("Minute"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{CheckIntervalSeconds: ptr(15)})
	fieldErr(t, err, "timeout_seconds")
	m, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{CheckIntervalSeconds: ptr(15), TimeoutSeconds: ptr(7)})
	if err != nil || m.CheckIntervalSeconds != 15 || m.TimeoutSeconds != 7 {
		t.Fatalf("every %d s, timeout %d s, %v", m.CheckIntervalSeconds, m.TimeoutSeconds, err)
	}
}

// Resolvers cache answers for minutes, so DNS stays at 30 seconds; multi-step checks, heartbeats and requests that change data keep their own
// floors. All of this whatever the plan allows.
func TestWhatFifteenSecondsIsNotFor(t *testing.T) {
	svc, _, org := setupFast(t)
	dns := monitors.CreateInput{Type: monitors.TypeDNS, Name: "DNS", URL: "example.com", CheckIntervalSeconds: ptr(29)}
	_, err := svc.Create(t.Context(), org, dns)
	if msg := fieldErr(t, err, "check_interval_seconds"); msg != "must be between 30 and 86400 for a DNS monitor" {
		t.Errorf("DNS at 29 seconds: %q", msg)
	}
	dns.CheckIntervalSeconds = ptr(30)
	d, err := svc.Create(t.Context(), org, dns)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(t.Context(), org, d.ID, monitors.UpdateInput{CheckIntervalSeconds: ptr(15), TimeoutSeconds: ptr(5)})
	fieldErr(t, err, "check_interval_seconds")

	post := newIn("Post")
	post.Method, post.RepeatSafe = ptr("POST"), ptr(true)
	for _, in := range []monitors.CreateInput{
		post,
		{Type: monitors.TypeHeartbeat, Name: "Job"},
		{Type: monitors.TypeWorkflow, Name: "Flow", Steps: []monitors.StepInput{{Name: "Home", Method: "GET", URL: "https://api.example.com/"}}},
	} {
		in.CheckIntervalSeconds = ptr(15)
		_, err := svc.Create(t.Context(), org, in)
		fieldErr(t, err, "check_interval_seconds")
	}
}

func TestBulkFifteenSeconds(t *testing.T) {
	svc, _, org := setupFast(t)
	in := newIn("Site")
	in.TimeoutSeconds = ptr(7)
	site, err := svc.Create(t.Context(), org, in)
	if err != nil {
		t.Fatal(err)
	}
	dns, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeDNS, Name: "DNS", URL: "example.com", TimeoutSeconds: ptr(5)})
	if err != nil {
		t.Fatal(err)
	}
	set := func(seconds int, ids ...uuid.UUID) error {
		_, err := svc.Bulk(t.Context(), org, monitors.BulkInput{Action: monitors.BulkSetInterval, MonitorIDs: ids, CheckIntervalSeconds: &seconds})
		return err
	}
	if msg := fieldErr(t, set(15, site.ID, dns.ID), "check_interval_seconds"); msg != "must be at least 30 seconds: 1 of the selected monitors are DNS monitors" {
		t.Errorf("message = %q", msg)
	}
	if err := set(15, site.ID); err != nil {
		t.Fatal(err)
	}
	if err := set(30, site.ID, dns.ID); err != nil {
		t.Fatal(err)
	}
	fieldErr(t, set(14, site.ID), "check_interval_seconds")
}

// The migration only widens the rule, and going back down first slows the monitors the old rule wouldn't accept.
// An interval too short for how long a selected monitor waits is refused, and says how to have those waits shortened with it.
func TestBulkLowersTimeoutsOnlyWhenAsked(t *testing.T) {
	svc, pool, org := setupFast(t)
	create := func(name string, timeout int) uuid.UUID {
		in := newIn(name)
		in.TimeoutSeconds = &timeout
		m, err := svc.Create(t.Context(), org, in)
		if err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	slow, quick := create("Slow", 10), create("Quick", 3)
	job, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeHeartbeat, Name: "Job"})
	if err != nil {
		t.Fatal(err)
	}
	timeout := func(id uuid.UUID) (n int) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), `SELECT timeout_seconds FROM monitors WHERE id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	jobTimeout := timeout(job.ID)
	in := monitors.BulkInput{Action: monitors.BulkSetInterval, MonitorIDs: []uuid.UUID{slow, quick, job.ID}, CheckIntervalSeconds: ptr(15)}
	_, err = svc.Bulk(t.Context(), org, in)
	fieldErr(t, err, "check_interval_seconds")
	if msg := fieldErr(t, err, "lower_timeouts"); msg != "send true to lower the longer timeouts to 7 seconds" {
		t.Errorf("message = %q", msg)
	}
	if timeout(slow) != 10 {
		t.Error("a refused change lowered a timeout")
	}
	in.LowerTimeouts = true
	if _, err := svc.Bulk(t.Context(), org, in); err != nil {
		t.Fatal(err)
	}
	if timeout(slow) != 7 || timeout(quick) != 3 || timeout(job.ID) != jobTimeout {
		t.Errorf("timeouts: slow %d, quick %d, job %d (was %d)", timeout(slow), timeout(quick), timeout(job.ID), jobTimeout)
	}
}

func TestTheFifteenSecondMigrationGoesBackDown(t *testing.T) {
	url := testutil.NewDatabase(t)
	connect := func() *pgxpool.Pool {
		pool, err := database.Connect(context.Background(), url, 2, 10*time.Second, database.DefaultLimits)
		if err != nil {
			t.Fatal(err)
		}
		return pool
	}
	pool := connect()
	var org, site, job uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, timeout_seconds)
		VALUES ($1, 'site', 'https://example.com', 15, 7) RETURNING id`, org).Scan(&site); err != nil {
		t.Fatalf("the database refused 15 seconds: %v", err)
	}
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, kind, check_interval_seconds, ping_token, heartbeat_grace_seconds)
		VALUES ($1, 'job', '', 'heartbeat', 60, repeat('a', 22), 60) RETURNING id`, org).Scan(&job); err != nil {
		t.Fatal(err)
	}
	for id, seconds := range map[uuid.UUID]int{site: 14, job: 59} {
		if _, err := pool.Exec(t.Context(), `UPDATE monitors SET check_interval_seconds = $2 WHERE id = $1`, id, seconds); err == nil {
			t.Errorf("the database accepted %d seconds", seconds)
		}
	}
	pool.Close()

	for v := uint(89); v >= 89; {
		if err := database.MigrateDown(url, migrations.FS); err != nil {
			t.Fatal(err)
		}
		var err error
		if v, _, err = database.Version(url, migrations.FS); err != nil {
			t.Fatal(err)
		}
	}
	pool = connect()
	defer pool.Close()
	var seconds int
	if err := pool.QueryRow(t.Context(), `SELECT check_interval_seconds FROM monitors WHERE id = $1`, site).Scan(&seconds); err != nil || seconds != 30 {
		t.Fatalf("after going down: every %d s, %v", seconds, err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET check_interval_seconds = 15 WHERE id = $1`, site); err == nil {
		t.Fatal("the old rule accepted 15 seconds")
	}
}
