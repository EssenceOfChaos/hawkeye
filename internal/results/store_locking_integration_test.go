package results_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/checks"
	"hawkeye/internal/incidents"
	"hawkeye/internal/results"
	"hawkeye/internal/testutil"
)

// Recording a check used to update the monitor row more than once (status, then the certificate, then speed). PostgreSQL re-checks a row's foreign
// keys when the same transaction updates it a second time, so the second update took a KEY SHARE lock on the monitor's organization. Saving a status
// page (and creating a maintenance window) does the opposite: it locks the organization, then inserts rows whose foreign key needs a KEY SHARE lock
// on the monitor. When recording held the monitor with FOR UPDATE, which blocks KEY SHARE, the two waited for each other and PostgreSQL killed one
// ("record certificate: deadlock detected", seen in production). Recording now holds FOR NO KEY UPDATE, which lets other transactions' foreign key
// checks through, and writes the monitor row once, so it never needs the organization's lock at all: it must not even wait for the save.
func TestRecordingACheckDoesNotWaitForAStatusPageSave(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := t.Context()
	var orgID, monitorID, pageID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Acme') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	// A slow-response threshold too, so recording writes every column it can: status, certificate and speed.
	if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, slow_threshold_ms)
		VALUES ($1, 'Shop', 'https://shop.example.com', 60, 1000) RETURNING id`, orgID).Scan(&monitorID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO status_pages (organization_id, slug, title, published) VALUES ($1, 'acme', 'Acme', true) RETURNING id`, orgID).Scan(&pageID); err != nil {
		t.Fatal(err)
	}

	// A status page save in progress: it holds the organization lock, as statuspage.Service.Update does, and has added the monitor to the page,
	// which holds KEY SHARE on the monitor.
	page, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Rollback(context.Background())
	if _, err := page.Exec(ctx, `SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := page.Exec(ctx, `INSERT INTO status_page_monitors (page_id, monitor_id, position) VALUES ($1, $2, 0)`, pageID, monitorID); err != nil {
		t.Fatal(err)
	}

	// The worker records an HTTPS result meanwhile. It must finish while the save is still open.
	store := results.NewStore(pool, checks.Thresholds{Failure: 2, Recovery: 2}, incidents.Engine{})
	now := time.Now()
	expires := now.Add(90 * 24 * time.Hour)
	ms := 1500
	recorded := make(chan error, 1)
	go func() {
		_, err := store.Record(context.Background(), monitorID, checks.Result{CheckedAt: now, FinishedAt: now, Success: true, StatusCode: ptr(200),
			ResponseTimeMs: &ms, CertExpiresAt: &expires})
		recorded <- err
	}()
	select {
	case err := <-recorded:
		if err != nil {
			t.Fatalf("recording the check: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("recording the check waited for the status page save")
	}
	if err := page.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	var stored *time.Time
	var slowStreak int
	if err := pool.QueryRow(ctx, `SELECT ssl_expires_at, slow_streak FROM monitors WHERE id = $1`, monitorID).Scan(&stored, &slowStreak); err != nil {
		t.Fatal(err)
	}
	if stored == nil || !stored.Equal(expires.Truncate(time.Second)) || slowStreak != 1 {
		t.Fatalf("certificate expiry %v and slow streak %d recorded; want %v and 1", stored, slowStreak, expires.Truncate(time.Second))
	}
}

func ptr[T any](v T) *T { return &v }
