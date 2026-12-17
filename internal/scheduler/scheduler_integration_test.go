package scheduler_test

import (
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/incidents"
	"hawkeye/internal/metrics"
	"hawkeye/internal/results"
	"hawkeye/internal/scheduler"
	"hawkeye/internal/testutil"
)

func newScheduler(pool *pgxpool.Pool, cfg scheduler.Config) *scheduler.Scheduler {
	return scheduler.New(pool, cfg, metrics.New(), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func newOrg(t *testing.T, pool *pgxpool.Pool, plan, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status)
		SELECT $1, id, $3 FROM plans WHERE code = $2`, id, plan, status); err != nil {
		t.Fatal(err)
	}
	return id
}

func newMonitor(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, interval int) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds)
		VALUES ($1, 'm', 'https://example.com', $2) RETURNING id`, org, interval).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func jobCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	_ = pool.QueryRow(t.Context(), `SELECT count(*) FROM check_jobs`).Scan(&n)
	return n
}

// secondsUntilNext returns next_check_at - now() in seconds.
func secondsUntilNext(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) float64 {
	t.Helper()
	var s float64
	if err := pool.QueryRow(t.Context(), `SELECT EXTRACT(EPOCH FROM next_check_at - now())::float8 FROM monitors WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDueMonitorGetsOneJobAndIsRescheduled(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	id := newMonitor(t, pool, org, 120)
	s := newScheduler(pool, scheduler.Config{})

	st, err := s.Tick(t.Context())
	if err != nil || st.Scheduled != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	if n := secondsUntilNext(t, pool, id); n < 115 || n > 120*1.1+2 {
		t.Fatalf("next check in %.1fs, want ~120s plus up to 10%% jitter", n)
	}
	if st, _ := s.Tick(t.Context()); st.Scheduled != 0 || jobCount(t, pool) != 1 {
		t.Fatalf("not due again yet: %+v", st)
	}
}

func TestOnlyEnabledLiveDueMonitorsAreScheduled(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	due := newMonitor(t, pool, org, 60)
	paused := newMonitor(t, pool, org, 60)
	deleted := newMonitor(t, pool, org, 60)
	future := newMonitor(t, pool, org, 60)
	pool.Exec(t.Context(), `UPDATE monitors SET enabled = false WHERE id = $1`, paused)
	pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() WHERE id = $1`, deleted)
	pool.Exec(t.Context(), `UPDATE monitors SET next_check_at = now() + interval '1 hour' WHERE id = $1`, future)

	newScheduler(pool, scheduler.Config{}).Tick(t.Context())
	var scheduled []uuid.UUID
	rows, _ := pool.Query(t.Context(), `SELECT monitor_id FROM check_jobs`)
	for rows.Next() {
		var id uuid.UUID
		rows.Scan(&id)
		scheduled = append(scheduled, id)
	}
	rows.Close()
	if len(scheduled) != 1 || scheduled[0] != due {
		t.Fatalf("scheduled %v, want only %v", scheduled, due)
	}
}

// The user-stored interval can never beat the plan: the effective interval is derived from the entitlement.
func TestDNSMonitorsAreScheduledAndHeartbeatsAreNot(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	if _, err := pool.Exec(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, kind, dns_record_type)
		VALUES ($1, 'd', 'example.com', 60, 'dns', 'A')`, org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, kind, heartbeat_grace_seconds, ping_token)
		VALUES ($1, 'h', '', 60, 'heartbeat', 60, 'aaaaaaaaaaaaaaaaaaaaaa')`, org); err != nil {
		t.Fatal(err)
	}
	if _, err := newScheduler(pool, scheduler.Config{}).Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := jobCount(t, pool); n != 1 {
		t.Fatalf("jobs = %d", n)
	}
}

func TestScheduleHonorsPlanMinimumInterval(t *testing.T) {
	pool := testutil.NewPool(t)
	cases := []struct {
		plan, status string
		want         float64
	}{
		{"free", "active", 300}, {"pro", "active", 60}, {"pro", "canceled", 300}, {"agency", "incomplete", 300},
	}
	s := newScheduler(pool, scheduler.Config{JitterFrac: 0.0001})
	for _, c := range cases {
		id := newMonitor(t, pool, newOrg(t, pool, c.plan, c.status), 60) // every monitor asks for 60s
		s.Tick(t.Context())
		if n := secondsUntilNext(t, pool, id); n < c.want-5 || n > c.want+5 {
			t.Errorf("%s/%s: next check in %.1fs, want ~%.0fs", c.plan, c.status, n, c.want)
		}
	}
}

func TestJitterBounds(t *testing.T) {
	for _, rnd := range []float64{0, 0.999999} {
		pool := testutil.NewPool(t)
		id := newMonitor(t, pool, newOrg(t, pool, "free", "active"), 300)
		s := newScheduler(pool, scheduler.Config{JitterFrac: 0.1, MaxJitter: 20 * time.Second})
		scheduler.SetRand(s, func() float64 { return rnd })
		s.Tick(t.Context())
		n := secondsUntilNext(t, pool, id)
		lo, hi := 299.0, 301.0
		if rnd > 0.5 {
			lo, hi = 318, 321 // jitter is capped at MaxJitter (20s), not 10% of 300s
		}
		if n < lo || n > hi {
			t.Errorf("rnd=%v: next in %.1fs, want %v..%v", rnd, n, lo, hi)
		}
	}
}

func TestOutstandingJobIsSkippedNotDuplicated(t *testing.T) {
	pool := testutil.NewPool(t)
	id := newMonitor(t, pool, newOrg(t, pool, "free", "active"), 300)
	pool.Exec(t.Context(), `INSERT INTO check_jobs (monitor_id, status, locked_until) VALUES ($1, 'running', now() + interval '1 minute')`, id)

	st, err := newScheduler(pool, scheduler.Config{}).Tick(t.Context())
	if err != nil || st.Scheduled != 0 || st.Skipped != 1 || jobCount(t, pool) != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	if n := secondsUntilNext(t, pool, id); n < 290 {
		t.Fatalf("schedule must still advance so the monitor is not re-examined every tick: %.0f", n)
	}
}

func TestMissedChecksAreCountedAndNoCatchUpBacklog(t *testing.T) {
	pool := testutil.NewPool(t)
	id := newMonitor(t, pool, newOrg(t, pool, "free", "active"), 300)
	pool.Exec(t.Context(), `UPDATE monitors SET next_check_at = now() - interval '3 hours'`)
	st, _ := newScheduler(pool, scheduler.Config{}).Tick(t.Context())
	if st.Missed != 1 || st.Scheduled != 1 {
		t.Fatalf("%+v", st)
	}
	if n := secondsUntilNext(t, pool, id); n < 295 {
		t.Fatalf("after downtime the next check is one interval from now, got %.0fs", n)
	}
}

func TestConcurrentSchedulersNeverDuplicateJobs(t *testing.T) {
	pool := testutil.NewPoolSize(t, 30)
	org := newOrg(t, pool, "pro", "active")
	const n = 60
	for range n {
		newMonitor(t, pool, org, 60)
	}
	var mu sync.Mutex
	total := 0
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := newScheduler(pool, scheduler.Config{Batch: 20})
			<-start
			for range 5 {
				st, err := s.Tick(t.Context())
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				total += st.Scheduled
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()
	if total != n || jobCount(t, pool) != n {
		t.Fatalf("scheduled=%d jobs=%d, want %d each", total, jobCount(t, pool), n)
	}
}

func TestQueueDepthCapAppliesBackpressure(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	for range 10 {
		newMonitor(t, pool, org, 60)
	}
	s := newScheduler(pool, scheduler.Config{MaxQueueDepth: 4})
	st, _ := s.Tick(t.Context())
	if st.Scheduled != 4 || jobCount(t, pool) != 4 {
		t.Fatalf("%+v jobs=%d", st, jobCount(t, pool))
	}
	st, _ = s.Tick(t.Context())
	if !st.Backpressure || st.Scheduled != 0 || jobCount(t, pool) != 4 {
		t.Fatalf("a full queue must not grow: %+v jobs=%d", st, jobCount(t, pool))
	}
	lag, err := scheduler.Lag(t.Context(), pool)
	if err != nil || lag < 0 {
		t.Fatalf("lag %v %v", lag, err)
	}
}

func TestBatchLimit(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	for range 7 {
		newMonitor(t, pool, org, 60)
	}
	st, _ := newScheduler(pool, scheduler.Config{Batch: 3}).Tick(t.Context())
	if st.Scheduled != 3 {
		t.Fatalf("%+v", st)
	}
}

func newTCPMonitor(t *testing.T, pool *pgxpool.Pool, org uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, kind, tcp_port)
		VALUES ($1, 't', 'db.example.com', 60, 'tcp', 5432) RETURNING id`, org).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// changePlan moves the organization's subscription to another plan, as an upgrade or downgrade does.
func changePlan(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, plan string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = $2) WHERE organization_id = $1`, org, plan); err != nil {
		t.Fatal(err)
	}
}

func monitorFlags(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) (enabled, planPaused bool) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `SELECT enabled, plan_paused FROM monitors WHERE id = $1`, id).Scan(&enabled, &planPaused); err != nil {
		t.Fatal(err)
	}
	return enabled, planPaused
}

func jobsFor(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM check_jobs WHERE monitor_id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPlanPauseStopsScheduling(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	id := newTCPMonitor(t, pool, org)
	var incident uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO incidents (monitor_id, started_at, cause_category, summary)
		VALUES ($1, now() - interval '10 minutes', 'connect', 'Connection refused') RETURNING id`, id).Scan(&incident); err != nil {
		t.Fatal(err)
	}
	changePlan(t, pool, org, "free")

	s := newScheduler(pool, scheduler.Config{})
	if _, err := s.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := jobsFor(t, pool, id); n != 0 {
		t.Fatalf("a TCP monitor on Free must not be queued, have %d jobs", n)
	}
	if enabled, paused := monitorFlags(t, pool, id); !enabled || !paused {
		t.Fatalf("enabled=%v plan_paused=%v, want the plan pause set and the customer's switch untouched", enabled, paused)
	}
	var status string
	if err := pool.QueryRow(t.Context(), `SELECT status FROM incidents WHERE id = $1`, incident).Scan(&status); err != nil || status != "resolved" {
		t.Fatalf("the open incident is resolved when monitoring stops: %q %v", status, err)
	}
	if lag, err := scheduler.Lag(t.Context(), pool); err != nil || lag != 0 {
		t.Fatalf("a plan-paused monitor is not overdue: %v %v", lag, err)
	}
	// Later ticks change nothing.
	if _, err := s.Tick(t.Context()); err != nil || jobsFor(t, pool, id) != 0 {
		t.Fatalf("still paused: %v", err)
	}
}

func TestPlanPauseResumesOnUpgrade(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	running := newTCPMonitor(t, pool, org)
	customerPaused := newTCPMonitor(t, pool, org)
	pool.Exec(t.Context(), `UPDATE monitors SET enabled = false WHERE id = $1`, customerPaused)
	s := newScheduler(pool, scheduler.Config{})

	changePlan(t, pool, org, "free")
	if _, err := s.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, paused := monitorFlags(t, pool, customerPaused); !paused {
		t.Fatal("a TCP monitor the customer paused is plan-paused too")
	}

	changePlan(t, pool, org, "pro")
	if _, err := s.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if enabled, paused := monitorFlags(t, pool, running); !enabled || paused || jobsFor(t, pool, running) != 1 {
		t.Fatalf("enabled=%v plan_paused=%v jobs=%d, want it queued again", enabled, paused, jobsFor(t, pool, running))
	}
	if enabled, paused := monitorFlags(t, pool, customerPaused); enabled || paused || jobsFor(t, pool, customerPaused) != 0 {
		t.Fatalf("enabled=%v plan_paused=%v, want the customer's pause kept", enabled, paused)
	}
}

func TestPlanPauseLeavesOtherTypesAlone(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	web := newMonitor(t, pool, org, 300)
	var dns uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, kind, dns_record_type)
		VALUES ($1, 'd', 'example.com', 300, 'dns', 'A') RETURNING id`, org).Scan(&dns); err != nil {
		t.Fatal(err)
	}
	changePlan(t, pool, org, "free")
	if _, err := newScheduler(pool, scheduler.Config{}).Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{web, dns} {
		if enabled, paused := monitorFlags(t, pool, id); !enabled || paused || jobsFor(t, pool, id) != 1 {
			t.Fatalf("%v: enabled=%v plan_paused=%v jobs=%d", id, enabled, paused, jobsFor(t, pool, id))
		}
	}
}

// A TCP monitor that was down when the plan paused it starts afresh on upgrade: if it is still down, a new incident opens and is alerted.
func TestPlanPauseResetsHealthSoAStillDownMonitorIsAlertedAfterUpgrade(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	id := newTCPMonitor(t, pool, org)
	if _, err := pool.Exec(t.Context(), `INSERT INTO notification_settings (organization_id, channel, destination, enabled, verified_at)
		VALUES ($1, 'email', 'a@example.com', true, now())`, org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET current_status = 'down', consecutive_failures = 5, consecutive_successes = 0 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO monitor_region_state (monitor_id, region, status, consecutive_failures, consecutive_successes)
		VALUES ($1, 'primary', 'down', 5, 0)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO incidents (monitor_id, started_at) VALUES ($1, now() - interval '1 hour')`, id); err != nil {
		t.Fatal(err)
	}
	s := newScheduler(pool, scheduler.Config{})
	changePlan(t, pool, org, "free")
	if _, err := s.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	var status string
	var failures, successes, regionRows int
	if err := pool.QueryRow(t.Context(), `SELECT current_status, consecutive_failures, consecutive_successes,
		(SELECT count(*) FROM monitor_region_state WHERE monitor_id = $1) FROM monitors WHERE id = $1`, id).Scan(&status, &failures, &successes, &regionRows); err != nil {
		t.Fatal(err)
	}
	if status != "unknown" || failures != 0 || successes != 0 || regionRows != 0 {
		t.Fatalf("health is reset on a plan pause: status=%s failures=%d successes=%d region rows=%d", status, failures, successes, regionRows)
	}

	changePlan(t, pool, org, "pro")
	if _, err := s.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	store := results.NewStore(pool, checks.Thresholds{Failure: 2, Recovery: 2}, incidents.Engine{})
	at := time.Now()
	for i := range 2 {
		r := checks.Result{CheckedAt: at.Add(time.Duration(i) * time.Second), FinishedAt: at.Add(time.Duration(i) * time.Second),
			ErrorCategory: checks.CatConnect, ErrorSummary: "Connection refused"}
		if _, err := store.Record(t.Context(), id, r); err != nil {
			t.Fatal(err)
		}
	}
	var open, outages int
	if err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM incidents WHERE monitor_id = $1 AND status = 'open'),
		(SELECT count(*) FROM notification_deliveries WHERE event_type = 'outage')`, id).Scan(&open, &outages); err != nil {
		t.Fatal(err)
	}
	if open != 1 || outages != 1 {
		t.Fatalf("still down after the upgrade: open incidents %d, outage alerts %d, want 1 and 1", open, outages)
	}
}

// A plan pause quietly ends an open slowdown and clears the slow streaks, the way pausing a monitor by hand does: no slowdown alert is sent.
func TestPlanPauseClosesAnOpenSlowdownQuietly(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	id := newTCPMonitor(t, pool, org)
	other := newTCPMonitor(t, pool, newOrg(t, pool, "pro", "active"))
	if _, err := pool.Exec(t.Context(), `INSERT INTO notification_settings (organization_id, channel, destination, enabled, verified_at)
		VALUES ($1, 'email', 'a@example.com', true, now())`, org); err != nil {
		t.Fatal(err)
	}
	for _, m := range []uuid.UUID{id, other} {
		if _, err := pool.Exec(t.Context(), `UPDATE monitors SET slow_streak = 3, normal_streak = 1 WHERE id = $1`, m); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO slowdowns (monitor_id, started_at, threshold_ms, peak_ms)
			VALUES ($1, now() - interval '5 minutes', 1000, 2500)`, m); err != nil {
			t.Fatal(err)
		}
	}
	changePlan(t, pool, org, "free")
	if _, err := newScheduler(pool, scheduler.Config{}).Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	slowState := func(m uuid.UUID) (open, slow, normal int) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM slowdowns WHERE monitor_id = $1 AND status = 'open'), slow_streak, normal_streak
			FROM monitors WHERE id = $1`, m).Scan(&open, &slow, &normal); err != nil {
			t.Fatal(err)
		}
		return open, slow, normal
	}
	if open, slow, normal := slowState(id); open != 0 || slow != 0 || normal != 0 {
		t.Fatalf("plan-paused monitor: open slowdowns %d, slow_streak %d, normal_streak %d, want all 0", open, slow, normal)
	}
	if open, slow, normal := slowState(other); open != 1 || slow != 3 || normal != 1 {
		t.Fatalf("a monitor still on its plan is untouched: open slowdowns %d, slow_streak %d, normal_streak %d", open, slow, normal)
	}
	var resolvedOK bool
	if err := pool.QueryRow(t.Context(), `SELECT resolved_at IS NOT NULL AND resolved_at >= started_at FROM slowdowns WHERE monitor_id = $1`, id).Scan(&resolvedOK); err != nil || !resolvedOK {
		t.Fatalf("slowdown resolved_at: %v %v", resolvedOK, err)
	}
	var deliveries int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM notification_deliveries`).Scan(&deliveries); err != nil || deliveries != 0 {
		t.Fatalf("no alert is sent for a slowdown closed by a plan pause: %d deliveries, %v", deliveries, err)
	}
}

// A plan pause that quietly closes a "slower than usual" slowdown also unfreezes its baseline.
func TestPlanPauseUnfreezesTheBaseline(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")
	id := newTCPMonitor(t, pool, org)
	if _, err := pool.Exec(t.Context(), `INSERT INTO monitor_baselines (monitor_id, status, computed_at, fingerprint, checks, p50_ms, p90_ms, limit_ms)
		VALUES ($1, 'frozen', now(), 'x', 1000, array_fill(180, ARRAY[24]), array_fill(420, ARRAY[24]), array_fill(630, ARRAY[24]))`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO slowdowns (monitor_id, started_at, threshold_ms, peak_ms, kind)
		VALUES ($1, now() - interval '5 minutes', 630, 2500, 'usual')`, id); err != nil {
		t.Fatal(err)
	}
	changePlan(t, pool, org, "free")
	if _, err := newScheduler(pool, scheduler.Config{}).Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	var status string
	var due bool
	if err := pool.QueryRow(t.Context(), `SELECT status, computed_at = 'epoch' FROM monitor_baselines WHERE monitor_id = $1`, id).Scan(&status, &due); err != nil {
		t.Fatal(err)
	}
	if status != "ready" || !due {
		t.Fatalf("baseline %s (due %v) after its slowdown closed quietly", status, due)
	}
}
