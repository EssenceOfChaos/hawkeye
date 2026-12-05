package baselines_test

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/baselines"
	"hawkeye/internal/metrics"
	"hawkeye/internal/rollups"
	"hawkeye/internal/testutil"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func newOrg(t *testing.T, pool *pgxpool.Pool, plan string) uuid.UUID {
	t.Helper()
	var org uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`, org, plan); err != nil {
		t.Fatal(err)
	}
	return org
}

func newMonitor(t *testing.T, pool *pgxpool.Pool, org uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'site', 'https://example.com', 300)
		RETURNING id`, org).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// results adds one result every 5 minutes from `from` to `to` days ago. Successful responses take about 100 ms, except from 09:00 to 17:00 UTC
// when they take about 600 ms; slowFrom days ago and earlier they take about 3 s instead. About 10% fail, and about 5% are during maintenance
// and take 20 s.
func results(t *testing.T, pool *pgxpool.Pool, monitor uuid.UUID, from, to, slowFrom float64) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, http_status_code, response_time_ms,
			error_category, in_maintenance)
		SELECT $1, t, t, ok, CASE WHEN ok THEN 200 ELSE 503 END,
			CASE WHEN maint THEN 20000
				WHEN t <= now() - make_interval(secs => $4::float8 * 86400) THEN 3000
				WHEN extract(hour FROM t AT TIME ZONE 'UTC') BETWEEN 9 AND 16 THEN 600
				ELSE 100 END * (0.95 + random() * 0.1),
			CASE WHEN ok THEN NULL ELSE 'http_status' END, maint
		FROM (SELECT now() - make_interval(secs => $2::float8 * 86400) + make_interval(secs => g * 300) AS t, random() > 0.1 AS ok, random() < 0.05 AS maint
			FROM generate_series(0, (($2::float8 - $3::float8) * 86400 / 300)::int) g) s
		WHERE t < now() - make_interval(secs => $3::float8 * 86400)`, monitor, from, to, slowFrom); err != nil {
		t.Fatal(err)
	}
}

func addUp(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	job := rollups.NewJob(pool, rollups.JobConfig{}, metrics.New(), quiet)
	for range 1000 {
		more, err := job.Step(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			through, err := rollups.Through(t.Context(), pool)
			if err != nil {
				t.Fatal(err)
			}
			return through
		}
	}
	t.Fatal("the rollups never caught up")
	return time.Time{}
}

// clock is a baseline job whose time can be moved.
type clock struct {
	now time.Time
	job *baselines.Job
}

func newJob(pool *pgxpool.Pool, cfg baselines.JobConfig) *clock {
	c := &clock{now: time.Now().UTC()}
	cfg.Now = func() time.Time { return c.now }
	c.job = baselines.NewJob(pool, cfg, metrics.New(), quiet)
	return c
}

func (c *clock) run(t *testing.T) {
	t.Helper()
	for range 100 {
		more, err := c.job.Step(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
	t.Fatal("the baseline job never finished")
}

func get(t *testing.T, pool *pgxpool.Pool, monitor uuid.UUID) baselines.Baseline {
	t.Helper()
	b, err := baselines.Get(t.Context(), pool, monitor)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBaselinesLearnEachHourOfTheDay(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "agency")
	id := newMonitor(t, pool, org)
	results(t, pool, id, 5, 0, 99)
	// DNS monitors and heartbeats have no response times to learn.
	var dns, beat uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, kind, dns_record_type)
		VALUES ($1, 'dns', 'example.com', 300, 'dns', 'A') RETURNING id`, org).Scan(&dns); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, kind, heartbeat_grace_seconds, ping_token)
		VALUES ($1, 'job', '', 300, 'heartbeat', 60, 'abcdefghijklmnopqrstuv') RETURNING id`, org).Scan(&beat); err != nil {
		t.Fatal(err)
	}
	through := addUp(t, pool)
	newJob(pool, baselines.JobConfig{}).run(t)

	b := get(t, pool, id)
	if b.Status != "ready" {
		t.Fatalf("status %s after 5 days of results", b.Status)
	}
	// Learned from successful checks outside maintenance only: the 20 s responses during maintenance and the failures are left out.
	var want int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM check_results WHERE monitor_id = $1 AND success AND NOT in_maintenance
		AND response_time_ms IS NOT NULL AND checked_at < $2`, id, through).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if b.Checks != want {
		t.Fatalf("learned from %d checks, want %d", b.Checks, want)
	}
	if b.P90[3] < 93 || b.P90[3] > 116 || b.P90[13] < 555 || b.P90[13] > 694 {
		t.Fatalf("p90 at 03:00 is %d ms and at 13:00 %d ms, want about 100 and 600", b.P90[3], b.P90[13])
	}
	if b.Limit[3] != baselines.Limit(b.P90[3]) || b.Limit[13] != baselines.Limit(b.P90[13]) {
		t.Fatalf("limits %d and %d", b.Limit[3], b.Limit[13])
	}
	for _, m := range []uuid.UUID{dns, beat} {
		if _, err := baselines.Get(t.Context(), pool, m); !errors.Is(err, baselines.ErrNone) {
			t.Fatalf("a %s monitor got a baseline (err %v)", m, err)
		}
	}
}

func TestNewMonitorsAreLearning(t *testing.T) {
	pool := testutil.NewPool(t)
	id := newMonitor(t, pool, newOrg(t, pool, "agency"))
	results(t, pool, id, 2, 0, 99)
	addUp(t, pool)
	newJob(pool, baselines.JobConfig{}).run(t)
	if b := get(t, pool, id); b.Status != "learning" || b.Checks < 400 || b.Limit == nil {
		t.Fatalf("after 2 days: status %s, %d checks, limits %v; want learning, with values to show", b.Status, b.Checks, b.Limit)
	}
}

func TestTheWindowFollowsThePlan(t *testing.T) {
	pool := testutil.NewPool(t)
	free, agency := newMonitor(t, pool, newOrg(t, pool, "free")), newMonitor(t, pool, newOrg(t, pool, "agency"))
	for _, id := range []uuid.UUID{free, agency} {
		results(t, pool, id, 12, 0, 7.5) // slow until 7.5 days ago
	}
	addUp(t, pool)
	newJob(pool, baselines.JobConfig{}).run(t)
	// Free keeps 7 days: it never sees the slow days. Agency learns from 12 days, almost half of them slow.
	if b := get(t, pool, free); b.P90[3] > 116 {
		t.Fatalf("Free learned a p90 of %d ms at 03:00 from days older than its history", b.P90[3])
	}
	if b := get(t, pool, agency); b.P90[3] < 2647 {
		t.Fatalf("Agency learned a p90 of %d ms at 03:00, want about 3 s", b.P90[3])
	}
}

func TestEditingTheRequestStartsLearningAgain(t *testing.T) {
	pool := testutil.NewPool(t)
	id := newMonitor(t, pool, newOrg(t, pool, "agency"))
	results(t, pool, id, 5, 0, 99)
	addUp(t, pool)
	c := newJob(pool, baselines.JobConfig{})
	c.run(t)

	// A new name or interval is the same request: nothing changes until the baseline is due again.
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET name = 'renamed', check_interval_seconds = 600 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	before := get(t, pool, id)
	c.now = c.now.Add(time.Hour)
	c.run(t)
	if b := get(t, pool, id); !b.ComputedAt.Equal(before.ComputedAt) || b.Status != "ready" {
		t.Fatalf("renaming the monitor recomputed its baseline (%s, %s)", b.Status, b.ComputedAt)
	}

	// A new URL is a different request: the old hours no longer say what's usual.
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET url = 'https://example.com/health' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	c.run(t)
	b := get(t, pool, id)
	if b.Status != "learning" || b.Checks != 0 || b.LearnFrom == nil || !b.LearnFrom.Equal(c.now.Truncate(time.Microsecond)) {
		t.Fatalf("after the URL changed: status %s, %d checks, learning from %v (now %s)", b.Status, b.Checks, b.LearnFrom, c.now)
	}
}

func TestFrozenBaselinesAreLeftAlone(t *testing.T) {
	pool := testutil.NewPool(t)
	id := newMonitor(t, pool, newOrg(t, pool, "agency"))
	results(t, pool, id, 6, 0, 99)
	addUp(t, pool)
	c := newJob(pool, baselines.JobConfig{})
	c.run(t)

	if ok, err := baselines.Freeze(t.Context(), pool, id); err != nil || !ok {
		t.Fatalf("freeze: %v, %v", ok, err)
	}
	frozen := get(t, pool, id)
	c.now = c.now.Add(7 * time.Hour) // due again, but frozen
	c.run(t)
	if b := get(t, pool, id); b.Status != "frozen" || !b.ComputedAt.Equal(frozen.ComputedAt) {
		t.Fatalf("a frozen baseline was recomputed: %s at %s", b.Status, b.ComputedAt)
	}
	if ok, err := baselines.Freeze(t.Context(), pool, id); err != nil || ok {
		t.Fatalf("freezing twice: %v, %v", ok, err)
	}

	if err := baselines.Unfreeze(t.Context(), pool, id); err != nil {
		t.Fatal(err)
	}
	if b := get(t, pool, id); b.Status != "ready" || b.Limit == nil {
		t.Fatalf("unfrozen: %s, %v", b.Status, b.Limit)
	}
	c.run(t)
	if b := get(t, pool, id); !b.ComputedAt.Equal(c.now.Truncate(time.Microsecond)) {
		t.Fatalf("an unfrozen baseline waited to be recomputed (computed %s)", b.ComputedAt)
	}

	// The "new normal": learn again from the last 4 days only, and be ready at once.
	if err := baselines.Relearn(t.Context(), pool, id, c.now); err != nil {
		t.Fatal(err)
	}
	if b := get(t, pool, id); b.Status != "learning" {
		t.Fatalf("relearning: %s", b.Status)
	}
	c.run(t)
	b := get(t, pool, id)
	if b.Status != "ready" || b.WindowFrom == nil || b.WindowFrom.Before(c.now.Add(-baselines.RelearnWindow)) {
		t.Fatalf("relearned: %s, from %v", b.Status, b.WindowFrom)
	}
}

func TestBaselinesAreComputedInBatchesAndOnlyWhenDue(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "agency")
	a, b := newMonitor(t, pool, org), newMonitor(t, pool, org)
	for _, id := range []uuid.UUID{a, b} {
		results(t, pool, id, 1, 0, 99)
	}
	addUp(t, pool)
	c := newJob(pool, baselines.JobConfig{Batch: 1})
	if more, err := c.job.Step(t.Context()); err != nil || !more {
		t.Fatalf("a full batch of 1 must report more: %v, %v", more, err)
	}
	if more, err := c.job.Step(t.Context()); err != nil || !more {
		t.Fatalf("second: %v, %v", more, err)
	}
	if more, err := c.job.Step(t.Context()); err != nil || more {
		t.Fatalf("nothing is due any more: %v, %v", more, err)
	}
	first := get(t, pool, a).ComputedAt
	c.now = c.now.Add(5 * time.Hour)
	c.run(t)
	if !get(t, pool, a).ComputedAt.Equal(first) {
		t.Fatal("recomputed before 6 hours had passed")
	}
	c.now = c.now.Add(2 * time.Hour)
	c.run(t)
	if get(t, pool, a).ComputedAt.Equal(first) {
		t.Fatal("not recomputed after 7 hours")
	}
}

func TestNothingIsLearnedBeforeTheTotalsExist(t *testing.T) {
	pool := testutil.NewPool(t)
	id := newMonitor(t, pool, newOrg(t, pool, "agency"))
	results(t, pool, id, 5, 0, 99)
	newJob(pool, baselines.JobConfig{}).run(t)
	if _, err := baselines.Get(t.Context(), pool, id); !errors.Is(err, baselines.ErrNone) {
		t.Fatalf("a baseline was stored with no hourly totals: %v", err)
	}
}
