package slowshadow_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/baselines"
	"hawkeye/internal/metrics"
	"hawkeye/internal/regions"
	"hawkeye/internal/slowshadow"
	"hawkeye/internal/testutil"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

const limit = 500 // every hour's limit in these tests

type fixture struct {
	pool *pgxpool.Pool
	mon  uuid.UUID
	job  *slowshadow.Job
	at   time.Time // the next result's time
}

// setup is an Agency monitor checked from the given locations, with a ready baseline whose limit is 500 ms at every hour, and a shadow job
// that has taken its first step (so it replays only what comes after).
func setup(t *testing.T, locations ...string) *fixture {
	t.Helper()
	pool := testutil.NewPool(t)
	ctx := t.Context()
	var org uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = 'agency'`, org); err != nil {
		t.Fatal(err)
	}
	f := &fixture{pool: pool, at: time.Now().UTC().Add(-3 * time.Hour)}
	if locations == nil {
		locations = []string{} // the primary location
	}
	if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, regions) VALUES ($1, 'site', 'https://example.com', 60, $2)
		RETURNING id`, org, locations).Scan(&f.mon); err != nil {
		t.Fatal(err)
	}
	f.baseline(t, f.mon)
	set, err := regions.Parse("primary:Primary,eu:Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	f.job = slowshadow.New(pool, slowshadow.Config{Regions: set}, metrics.New(), quiet)
	f.step(t)
	return f
}

func (f *fixture) baseline(t *testing.T, mon uuid.UUID) {
	t.Helper()
	day := func(v int) []int {
		a := make([]int, 24)
		for i := range a {
			a[i] = v
		}
		return a
	}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO monitor_baselines (monitor_id, status, computed_at, fingerprint, checks, p50_ms, p90_ms, limit_ms)
		VALUES ($1, 'ready', now(), 'fp', 5000, $2, $3, $4)`, mon, day(100), day(300), day(limit)); err != nil {
		t.Fatal(err)
	}
}

type opt struct {
	region               string
	failed, recheck, mnt bool
}

// result records one check a minute after the last.
func (f *fixture) result(t *testing.T, ms int, o opt) {
	t.Helper()
	if o.region == "" {
		o.region = "primary"
	}
	f.at = f.at.Add(time.Minute)
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, http_status_code, response_time_ms, error_category,
			region, recheck, in_maintenance)
		VALUES ($1, $2, $2, $3, 200, $4, CASE WHEN $3 THEN NULL ELSE 'http_status' END, $5, $6, $7)`,
		f.mon, f.at, !o.failed, ms, o.region, o.recheck, o.mnt); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) results(t *testing.T, n, ms int, o opt) {
	t.Helper()
	for range n {
		f.result(t, ms, o)
	}
}

func (f *fixture) step(t *testing.T) {
	t.Helper()
	for range 100 {
		more, err := f.job.Step(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
	t.Fatal("the shadow job never caught up")
}

type row struct {
	status, reason string
	peak           int
	started        time.Time
}

func (f *fixture) shadows(t *testing.T) []row {
	t.Helper()
	rows, err := f.pool.Query(t.Context(), `SELECT status, COALESCE(ended_reason, ''), peak_ms, started_at FROM slowdown_shadows WHERE monitor_id = $1 ORDER BY started_at`, f.mon)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.status, &r.reason, &r.peak, &r.started); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func (f *fixture) status(t *testing.T) string {
	t.Helper()
	b, err := baselines.Get(t.Context(), f.pool, f.mon)
	if err != nil {
		t.Fatal(err)
	}
	return b.Status
}

func TestShadowSlowdownsOpenAndRecoverAsTheAlertsWill(t *testing.T) {
	f := setup(t)
	f.results(t, 4, 900, opt{})
	// None of these may count: a failure, an immediate re-check and a check during maintenance.
	f.result(t, 0, opt{failed: true})
	f.result(t, 2000, opt{recheck: true})
	f.result(t, 2000, opt{mnt: true})
	f.step(t)
	if s := f.shadows(t); len(s) != 0 {
		t.Fatalf("4 slow checks opened a shadow slowdown: %+v", s)
	}
	f.result(t, 1200, opt{})
	f.result(t, 800, opt{})
	f.step(t)
	s := f.shadows(t)
	if len(s) != 1 || s[0].status != "open" || s[0].peak != 1200 {
		t.Fatalf("after the 5th slow check: %+v", s)
	}
	if got := f.status(t); got != "frozen" {
		t.Fatalf("the baseline is %s while slower than usual, want frozen", got)
	}

	f.results(t, 4, 200, opt{})
	f.results(t, 3, 100, opt{mnt: true})
	f.step(t)
	if s := f.shadows(t); s[0].status != "open" {
		t.Fatal("4 normal checks ended the shadow slowdown")
	}
	f.result(t, 200, opt{})
	f.step(t)
	if s := f.shadows(t); s[0].status != "resolved" || s[0].reason != "recovered" {
		t.Fatalf("after 5 normal checks: %+v", s)
	}
	if got := f.status(t); got != "ready" {
		t.Fatalf("the baseline is %s after recovering, want ready", got)
	}
}

func TestOneSlowLocationIsNotEnough(t *testing.T) {
	f := setup(t, "primary", "eu")
	f.results(t, 6, 900, opt{region: "eu"})
	f.results(t, 6, 100, opt{region: "primary"})
	f.step(t)
	if s := f.shadows(t); len(s) != 0 {
		t.Fatalf("one slow location of two opened a shadow slowdown: %+v", s)
	}
	f.results(t, 5, 900, opt{region: "primary"})
	f.step(t)
	if s := f.shadows(t); len(s) != 1 || s[0].status != "open" {
		t.Fatalf("both locations slow: %+v", s)
	}
	// With two locations both must agree, so one recovering ends it while the other is still slow.
	f.results(t, 5, 100, opt{region: "eu"})
	f.result(t, 900, opt{region: "primary"})
	f.step(t)
	if s := f.shadows(t); s[0].status != "resolved" || s[0].reason != "recovered" {
		t.Fatalf("one location of two back to normal: %+v", s)
	}
}

func TestHistoryBeforeShadowModeIsNotReplayed(t *testing.T) {
	pool := testutil.NewPool(t)
	f := &fixture{pool: pool}
	var org uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 's', 'https://example.com', 300) RETURNING id`,
		org).Scan(&f.mon); err != nil {
		t.Fatal(err)
	}
	f.baseline(t, f.mon)
	f.at = time.Now().UTC().Add(-time.Hour)
	f.results(t, 10, 900, opt{})
	f.job = slowshadow.New(pool, slowshadow.Config{}, metrics.New(), quiet)
	f.step(t) // starts here
	f.step(t)
	if s := f.shadows(t); len(s) != 0 {
		t.Fatalf("results from before shadow mode were replayed: %+v", s)
	}
}

func TestAWeekSlowerIsTheNewNormal(t *testing.T) {
	f := setup(t)
	f.at = time.Now().UTC().Add(-8 * 24 * time.Hour)
	f.results(t, 5, 900, opt{})
	f.step(t)
	if s := f.shadows(t); len(s) != 1 || s[0].status != "open" {
		t.Fatalf("%+v", s)
	}
	f.at = f.at.Add(slowshadow.NewNormalAfter)
	f.results(t, 3, 900, opt{})
	f.step(t)
	s := f.shadows(t)
	if len(s) != 1 || s[0].status != "resolved" || s[0].reason != "new_normal" {
		t.Fatalf("after a week: %+v", s)
	}
	b, err := baselines.Get(t.Context(), f.pool, f.mon)
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != "learning" || b.LearnFrom == nil {
		t.Fatalf("the baseline is %s, learning from %v; want learning again", b.Status, b.LearnFrom)
	}
	var streaks int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM slowdown_shadow_speed WHERE monitor_id = $1`, f.mon).Scan(&streaks); err != nil {
		t.Fatal(err)
	}
	if streaks != 0 {
		t.Fatalf("%d streaks kept after the new normal", streaks)
	}
}

func TestAShadowSlowdownStopsWhenTheBaselineLearnsAgain(t *testing.T) {
	f := setup(t)
	f.results(t, 5, 900, opt{})
	f.step(t)
	// The monitor's URL changed: the baseline job starts learning again, even though it was frozen.
	if _, err := f.pool.Exec(t.Context(), `UPDATE monitor_baselines SET status = 'learning' WHERE monitor_id = $1`, f.mon); err != nil {
		t.Fatal(err)
	}
	f.results(t, 5, 900, opt{})
	f.step(t)
	if s := f.shadows(t); len(s) != 1 || s[0].reason != "stopped" {
		t.Fatalf("%+v", s)
	}
}

func TestMonitorsWithoutAReadyBaselineAreLeftAlone(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(t.Context(), `UPDATE monitor_baselines SET status = 'learning' WHERE monitor_id = $1`, f.mon); err != nil {
		t.Fatal(err)
	}
	f.results(t, 10, 5000, opt{})
	f.step(t)
	if s := f.shadows(t); len(s) != 0 {
		t.Fatalf("a learning baseline was replayed against: %+v", s)
	}
}

func TestStepsReadBatchesAndDeleteOldShadows(t *testing.T) {
	f := setup(t)
	f.job = slowshadow.New(f.pool, slowshadow.Config{Batch: 3}, metrics.New(), quiet)
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO slowdown_shadows (monitor_id, started_at, resolved_at, status, ended_reason, limit_ms, usual_p50_ms, usual_p90_ms, peak_ms)
		VALUES ($1, now() - interval '40 days', now() - interval '31 days', 'resolved', 'recovered', 500, 100, 300, 900),
			($1, now() - interval '20 days', now() - interval '19 days', 'resolved', 'recovered', 500, 100, 300, 900)`, f.mon); err != nil {
		t.Fatal(err)
	}
	f.results(t, 7, 900, opt{})
	if more, err := f.job.Step(t.Context()); err != nil || !more {
		t.Fatalf("7 results in batches of 3: more %v, err %v", more, err)
	}
	f.step(t)
	s := f.shadows(t)
	if len(s) != 2 || s[1].status != "open" {
		t.Fatalf("want the 19-day-old shadow kept, the 31-day-old one deleted, and a new one open: %+v", s)
	}
}

// A monitor with "slower than usual" alerts on is the alerts' to judge: shadow mode neither opens shadow slowdowns for it nor freezes its baseline,
// and one open when the alerts are turned on ends as stopped, its baseline unfrozen (no alert slowdown is open to keep it frozen).
func TestShadowModeLeavesMonitorsWithTheAlertAlone(t *testing.T) {
	f := setup(t)
	f.pool.Exec(t.Context(), `UPDATE monitors SET slow_usual = true WHERE id = $1`, f.mon)
	f.result(t, 0, opt{}) // the first step only notes where to start
	f.step(t)
	f.results(t, 6, 900, opt{})
	f.step(t)
	if s := f.shadows(t); len(s) != 0 {
		t.Fatalf("shadow slowdowns for a monitor with the alert on: %+v", s)
	}
	if got := f.status(t); got != "ready" {
		t.Fatalf("baseline %s: the alerts own it", got)
	}

	g := setup(t)
	g.result(t, 0, opt{})
	g.step(t)
	g.results(t, 6, 900, opt{})
	g.step(t)
	if s := g.shadows(t); len(s) != 1 || s[0].status != "open" {
		t.Fatalf("%+v", s)
	}
	g.pool.Exec(t.Context(), `UPDATE monitors SET slow_usual = true WHERE id = $1`, g.mon)
	if got := g.status(t); got != "frozen" {
		t.Fatalf("baseline %s: shadow mode froze it", got)
	}
	g.result(t, 200, opt{})
	g.step(t)
	if s := g.shadows(t); s[0].status != "resolved" || s[0].reason != "stopped" {
		t.Fatalf("%+v", s)
	}
	if got := g.status(t); got != "ready" {
		t.Fatalf("baseline %s: the frozen baseline shadow mode left behind learns again (no alert slowdown is open)", got)
	}
}

// A week after a shadow slowdown opened, a quick response is a recovery under way, not the new normal, as for the alerts.
func TestAQuickResponseAfterAWeekIsNotTheNewNormal(t *testing.T) {
	f := setup(t)
	f.at = time.Now().UTC().Add(-8 * 24 * time.Hour)
	f.results(t, 5, 900, opt{})
	f.step(t)
	f.at = f.at.Add(slowshadow.NewNormalAfter)
	f.results(t, 5, 150, opt{})
	f.step(t)
	if s := f.shadows(t); len(s) != 1 || s[0].status != "resolved" || s[0].reason != "recovered" {
		t.Fatalf("%+v", s)
	}
}
