package scheduler_test

import (
	"testing"

	"github.com/google/uuid"

	"hawkeye/internal/regions"
	"hawkeye/internal/scheduler"
	"hawkeye/internal/testutil"
)

// BenchmarkTick schedules a full default batch: 200 due monitors in 20 organizations, each checked from 3 regions (600 jobs).
func BenchmarkTick(b *testing.B) {
	pool := testutil.NewPool(b)
	ctx := b.Context()
	set, _ := regions.Parse("us,eu,ap")
	s := newScheduler(pool, scheduler.Config{}).WithRegions(set)
	for range 20 {
		var org uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
			b.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = 'pro'`, org); err != nil {
			b.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, regions)
			SELECT $1, 'm', 'https://example.com', 60, '{us,eu,ap}' FROM generate_series(1, 10)`, org); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		b.StopTimer()
		if _, err := pool.Exec(ctx, `DELETE FROM check_jobs`); err != nil {
			b.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE monitors SET next_check_at = now() - interval '1 second'`); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		st, err := s.Tick(ctx)
		if err != nil || st.Scheduled != 600 {
			b.Fatalf("%+v %v", st, err)
		}
	}
}
