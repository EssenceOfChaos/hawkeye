package incidents_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/database"
	"hawkeye/internal/testutil"
	"hawkeye/migrations"
)

// The migration takes "(confirmed by an immediate re-check)" off the causes of incidents recorded before the worker stopped adding it, and
// leaves every other cause alone.
func TestTheMigrationDropsTheRecheckNoteFromOldCauses(t *testing.T) {
	url := testutil.NewDatabase(t)
	// Back to just before 000072_incident_summary_recheck, however many migrations came after it.
	for {
		v, _, err := database.Version(url, migrations.FS)
		if err != nil {
			t.Fatal(err)
		}
		if v < 72 {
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
	ctx := t.Context()
	var orgID, mon uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Acme') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'Shop', 'https://shop.example.com', 60)
		RETURNING id`, orgID).Scan(&mon); err != nil {
		t.Fatal(err)
	}
	causes := map[string]string{
		"Received HTTP 404 (confirmed by an immediate re-check)":                                     "Received HTTP 404",
		"Timed out (offline from 2 of 3 locations) (confirmed by an immediate re-check)":             "Timed out (offline from 2 of 3 locations)",
		"Received HTTP 500 (offline from 2 of 3 locations)":                                          "Received HTTP 500 (offline from 2 of 3 locations)",
		"The page said \"we confirmed by an immediate re-check\" without parentheses at the end too": "The page said \"we confirmed by an immediate re-check\" without parentheses at the end too",
	}
	ids := map[string]uuid.UUID{}
	for old := range causes {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO incidents (monitor_id, started_at, resolved_at, status, summary) VALUES ($1, now(), now(), 'resolved', $2) RETURNING id`,
			mon, old).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[old] = id
	}
	pool.Close()

	if err := database.MigrateUp(url, migrations.FS); err != nil {
		t.Fatal(err)
	}
	pool, err = database.Connect(context.Background(), url, 2, 10*time.Second, database.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for old, want := range causes {
		var got string
		if err := pool.QueryRow(ctx, `SELECT summary FROM incidents WHERE id = $1`, ids[old]).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%q became %q, want %q", old, got, want)
		}
	}
}
