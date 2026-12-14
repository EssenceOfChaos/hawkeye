package milestones_test

import (
	"context"
	"testing"
	"time"

	"hawkeye/internal/database"
	"hawkeye/internal/milestones"
	"hawkeye/internal/testutil"
	"hawkeye/migrations"
)

// The migration records the milestones organizations had already reached as seen by their members, so nobody gets cards about the past, and
// leaves organizations that hadn't reached them alone.
func TestTheMigrationQuietlyRecordsMilestonesAlreadyReached(t *testing.T) {
	url := testutil.NewDatabase(t)
	// Back to just before 000069_share_milestones, however many migrations came after it.
	for {
		v, _, err := database.Version(url, migrations.FS)
		if err != nil {
			t.Fatal(err)
		}
		if v < 69 {
			break
		}
		if err := database.MigrateDown(url, migrations.FS); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := database.Connect(context.Background(), url, 2, 10*time.Second, database.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx := t.Context()
	old := org(t, pool, "Old")
	ann := member(t, pool, old, "ann@example.com")
	mon := monitor(t, pool, old, 120*24*time.Hour, true)
	pool.Exec(ctx, `INSERT INTO incidents (monitor_id, started_at, resolved_at, status) VALUES ($1, now() - interval '9 days', now() - interval '9 days', 'resolved')`, mon)
	fresh := org(t, pool, "Fresh") // ten days in: only its first monitor so far
	member(t, pool, fresh, "fay@example.com")
	monitor(t, pool, fresh, 10*24*time.Hour, true)
	pool.Close()

	if err := database.MigrateUp(url, migrations.FS); err != nil {
		t.Fatal(err)
	}
	pool, err = database.Connect(context.Background(), url, 2, 10*time.Second, database.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if got := kinds(t, pool, old); len(got) != 4 || got[milestones.KindDays100] == nil || got[milestones.KindFirstIncidentResolved] == nil {
		t.Fatalf("old: %v", got)
	}
	if got := kinds(t, pool, fresh); len(got) != 1 || got[milestones.KindFirstMonitor] == nil {
		t.Fatalf("fresh: %v", got)
	}
	var unseen int
	pool.QueryRow(ctx, `SELECT count(*) FROM milestones ms JOIN organization_members om ON om.organization_id = ms.organization_id
		WHERE NOT EXISTS (SELECT 1 FROM milestone_views v WHERE v.milestone_id = ms.id AND v.user_id = om.user_id)`).Scan(&unseen)
	if unseen != 0 {
		t.Fatalf("%d milestones from before the release would still be shown", unseen)
	}
	svc := milestones.NewService(pool)
	if m, err := svc.Next(ctx, ann, old, time.Now()); err != nil || m != nil {
		t.Fatalf("Ann sees a card about the past: %+v %v", m, err)
	}
}
