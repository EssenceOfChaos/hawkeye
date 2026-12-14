package reports_test

import (
	"testing"
	"time"

	"hawkeye/internal/reports"
)

// The check history list starts at a stats reset, like every other reader (the uptime and chart readers are proven in
// internal/rollups/rollups_integration_test.go, with and without rollups).
func TestResultsListStartsAtTheReset(t *testing.T) {
	e := newEnv(t)
	m := e.monitor(t, e.org, "a")
	e.seed(t, m, 30, time.Minute, time.Minute, 0, 150) // one a minute, the newest a minute ago
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET stats_since = now() - interval '10 minutes 30 seconds' WHERE id = $1`, m); err != nil {
		t.Fatal(err)
	}
	list, total, err := reports.Results(t.Context(), e.pool, e.org, m, rng(t, "24h"), 100, 0)
	if err != nil || total != 10 || len(list) != 10 {
		t.Fatalf("only the 10 results after the reset: %d listed, total %d, %v", len(list), total, err)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET stats_since = NULL WHERE id = $1`, m); err != nil {
		t.Fatal(err)
	}
	if _, total, err := reports.Results(t.Context(), e.pool, e.org, m, rng(t, "24h"), 100, 0); err != nil || total != 30 {
		t.Fatalf("restored: total %d, %v", total, err)
	}
}
