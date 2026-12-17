package scheduler_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/regions"
	"hawkeye/internal/scheduler"
	"hawkeye/internal/testutil"
)

func newLocation(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, name string, age time.Duration) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO private_locations (organization_id, name, created_at, last_seen_at)
		VALUES ($1, $2, now() - make_interval(secs => $3), now()) RETURNING id`, org, name, age.Seconds()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func privateMonitor(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, locs ...uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, private_location_ids)
		VALUES ($1, 'Intranet', 'http://intranet.local', 60, $2) RETURNING id`, org, locs).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func overPlan(t *testing.T, pool *pgxpool.Pool, locs ...uuid.UUID) []bool {
	t.Helper()
	out := make([]bool, len(locs))
	for i, l := range locs {
		if err := pool.QueryRow(t.Context(), `SELECT over_plan FROM private_locations WHERE id = $1`, l).Scan(&out[i]); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func planPaused(t *testing.T, pool *pgxpool.Pool, monitor uuid.UUID) bool {
	t.Helper()
	var p bool
	if err := pool.QueryRow(t.Context(), `SELECT plan_paused FROM monitors WHERE id = $1`, monitor).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func setPlan(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, plan string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = $2) WHERE organization_id = $1`, org, plan); err != nil {
		t.Fatal(err)
	}
}

func TestPrivateMonitorsRunOnlyFromTheirLocations(t *testing.T) {
	pool := testutil.NewPool(t)
	set, _ := regions.Parse("us,eu")
	s := newScheduler(pool, scheduler.Config{}).WithRegions(set)
	org := newOrg(t, pool, "agency", "active")
	a := newLocation(t, pool, org, "A", time.Hour)
	b := newLocation(t, pool, org, "B", time.Minute)
	gone := newLocation(t, pool, org, "Gone", time.Minute)
	if _, err := pool.Exec(t.Context(), `UPDATE private_locations SET deleted_at = now() WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	// Chosen public regions are ignored: a monitor runs from private locations or public regions, never both.
	m := privateMonitor(t, pool, org, a, b, gone)
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET regions = '{eu}' WHERE id = $1`, m); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := jobRegions(t, pool, m)
	if len(got) != 2 || !got["pl:"+a.String()] || !got["pl:"+b.String()] {
		t.Fatalf("jobs %v, want one for each live location", got)
	}
}

func TestLocationsBeyondThePlan(t *testing.T) {
	pool := testutil.NewPool(t)
	s := newScheduler(pool, scheduler.Config{})
	ctx := t.Context()
	org := newOrg(t, pool, "agency", "active")
	oldest := newLocation(t, pool, org, "Oldest", 3*time.Hour)
	middle := newLocation(t, pool, org, "Middle", 2*time.Hour)
	newest := newLocation(t, pool, org, "Newest", time.Hour)
	onOldest := privateMonitor(t, pool, org, oldest)
	onNewest := privateMonitor(t, pool, org, newest)
	onBoth := privateMonitor(t, pool, org, middle, newest)

	tick := func() {
		t.Helper()
		if _, err := s.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	if got := overPlan(t, pool, oldest, middle, newest); got[0] || got[1] || got[2] {
		t.Fatalf("agency: over plan %v, want none", got)
	}

	// Pro includes one location: the oldest stays, the others go over plan and their monitors pause unless another location still serves them.
	setPlan(t, pool, org, "pro")
	tick()
	if got := overPlan(t, pool, oldest, middle, newest); got[0] || !got[1] || !got[2] {
		t.Fatalf("pro: over plan %v, want the two newer", got)
	}
	if planPaused(t, pool, onOldest) || !planPaused(t, pool, onNewest) || !planPaused(t, pool, onBoth) {
		t.Fatal("pro: want only the monitors with no usable location paused")
	}
	// The next round queues only the monitor that still has a usable location, and only there.
	if _, err := pool.Exec(ctx, `DELETE FROM check_jobs`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE monitors SET next_check_at = now() WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	tick()
	if got := jobRegions(t, pool, onNewest); len(got) != 0 {
		t.Fatalf("a paused monitor was queued: %v", got)
	}
	if got := jobRegions(t, pool, onOldest); len(got) != 1 || !got["pl:"+oldest.String()] {
		t.Fatalf("monitor on the included location: jobs %v", got)
	}

	// Free includes none.
	setPlan(t, pool, org, "free")
	tick()
	if got := overPlan(t, pool, oldest, middle, newest); !got[0] || !got[1] || !got[2] {
		t.Fatalf("free: over plan %v, want all", got)
	}
	if !planPaused(t, pool, onOldest) {
		t.Fatal("free: monitor still running")
	}

	// Deleting a location frees its place for the next oldest; upgrading again resumes everything.
	setPlan(t, pool, org, "pro")
	if _, err := pool.Exec(ctx, `UPDATE private_locations SET deleted_at = now() WHERE id = $1`, oldest); err != nil {
		t.Fatal(err)
	}
	tick()
	if got := overPlan(t, pool, middle, newest); got[0] || !got[1] {
		t.Fatalf("pro after delete: over plan %v, want the middle one back", got)
	}
	if planPaused(t, pool, onBoth) || !planPaused(t, pool, onNewest) {
		t.Fatal("pro after delete: want the monitor on the middle location running again")
	}
	setPlan(t, pool, org, "agency")
	tick()
	if got := overPlan(t, pool, middle, newest); got[0] || got[1] {
		t.Fatalf("agency again: over plan %v", got)
	}
	if planPaused(t, pool, onNewest) || planPaused(t, pool, onBoth) {
		t.Fatal("agency again: monitors still paused")
	}
}
