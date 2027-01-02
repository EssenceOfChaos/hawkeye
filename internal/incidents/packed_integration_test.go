package incidents_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"hawkeye/internal/incidents"
	"hawkeye/internal/metrics"
	"hawkeye/internal/packed"
)

// pack packs every result of the past days that is due (internal/packed).
func (e *env) pack(t *testing.T) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), `UPDATE rollup_state SET through = date_trunc('hour', now()), seen_id = (SELECT max(id) FROM check_results)`); err != nil {
		t.Fatal(err)
	}
	n, err := packed.NewJob(e.pool, packed.Config{Pause: time.Nanosecond}, metrics.New(), slog.New(slog.NewTextHandler(io.Discard, nil))).RunOnce(t.Context())
	if err != nil || n == 0 {
		t.Fatalf("%d packed, %v", n, err)
	}
}

// A monitor paused between its first failure and the next one has that first failure in a packed day. The outage still starts there, and a
// recovery that began before a pause still ends it there.
func TestAStreakThatBeganInAPackedDayStartsTheOutageThere(t *testing.T) {
	e := newEnv(t, 5)
	recent := e.clock
	e.clock = recent.Add(-6 * 24 * time.Hour)
	e.result(t, e.monitor, true)
	e.result(t, e.monitor, false)
	first := e.clock
	e.pack(t)
	e.clock = recent
	e.result(t, e.monitor, false)
	var started time.Time
	if err := e.pool.QueryRow(t.Context(), `SELECT started_at FROM incidents WHERE monitor_id = $1`, e.monitor).Scan(&started); err != nil {
		t.Fatal(err)
	}
	if !started.Equal(first) {
		t.Fatalf("the outage started at %s, want its first failure %s", started, first)
	}
}

// What an old outage's checks saw is still found once they are packed, up to and including the very last one.
func TestFailuresOfAnOldOutage(t *testing.T) {
	e := newEnv(t, 5)
	e.clock = e.clock.Add(-6 * 24 * time.Hour)
	e.result(t, e.monitor, true)
	e.result(t, e.monitor, false)
	e.result(t, e.monitor, false)
	// The outage is exactly as long as its last failure: both ends are included.
	var id [16]byte
	if err := e.pool.QueryRow(t.Context(), `UPDATE incidents SET status = 'resolved', started_at = $2, resolved_at = $2 WHERE monitor_id = $1 RETURNING id`,
		e.monitor, e.clock).Scan(&id); err != nil {
		t.Fatal(err)
	}
	_, codes, regions, err := incidents.Failures(t.Context(), e.pool, e.org, id)
	if err != nil || len(codes) != 1 || codes[0] != 503 || len(regions) != 1 {
		t.Fatalf("before packing: %v %v %v", codes, regions, err)
	}
	e.pack(t)
	_, codes, regions, err = incidents.Failures(t.Context(), e.pool, e.org, id)
	if err != nil || len(codes) != 1 || codes[0] != 503 || len(regions) != 1 {
		t.Fatalf("once packed: %v %v %v", codes, regions, err)
	}
}
