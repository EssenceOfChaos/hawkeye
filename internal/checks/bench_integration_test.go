package checks_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/checks"
	"hawkeye/internal/incidents"
	"hawkeye/internal/results"
	"hawkeye/internal/testutil"
)

// BenchmarkRecord records a healthy HTTPS check of a monitor with a slow-response threshold: the case that touches the most columns of the
// monitor row (status, certificate and speed).
func BenchmarkRecord(b *testing.B) {
	pool := testutil.NewPool(b)
	ctx := b.Context()
	var orgID, monitorID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Acme') RETURNING id`).Scan(&orgID); err != nil {
		b.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, slow_threshold_ms)
		VALUES ($1, 'Shop', 'https://shop.example.com', 60, 1000) RETURNING id`, orgID).Scan(&monitorID); err != nil {
		b.Fatal(err)
	}
	store := results.NewStore(pool, checks.Thresholds{Failure: 2, Recovery: 2}, incidents.Engine{})
	expires := time.Now().Add(90 * 24 * time.Hour)
	ms := 120
	for b.Loop() {
		now := time.Now()
		if _, err := store.Record(ctx, monitorID, checks.Result{CheckedAt: now, FinishedAt: now, Success: true, StatusCode: ptr(200),
			ResponseTimeMs: &ms, CertExpiresAt: &expires}); err != nil {
			b.Fatal(err)
		}
	}
}

func ptr[T any](v T) *T { return &v }
