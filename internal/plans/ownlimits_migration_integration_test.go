package plans_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/database"
	"hawkeye/internal/plans"
	"hawkeye/internal/testutil"
	"hawkeye/migrations"
)

// A check-rate limit set for one account before account_limits existed moves into it, and an account without one gets no row.
func TestTheMigrationKeepsAnAccountsOwnCheckLimit(t *testing.T) {
	url := testutil.NewDatabase(t)
	// Back to just before 000092_enterprise_plan, however many migrations came after it.
	for {
		v, _, err := database.Version(url, migrations.FS)
		if err != nil {
			t.Fatal(err)
		}
		if v < 92 {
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
	with, without := newOrg(t, pool, "agency", "active"), newOrg(t, pool, "agency", "active")
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET max_checks_per_minute = 9000 WHERE organization_id = $1`, with); err != nil {
		t.Fatal(err)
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
	for org, want := range map[uuid.UUID]int{with: 9000, without: 0} {
		var rows, value int
		if err := pool.QueryRow(t.Context(), `SELECT count(*), coalesce(max(l.value), 0) FROM account_limits l
			JOIN subscriptions s ON s.organization_id = l.organization_id AND s.plan_id = l.plan_id
			WHERE l.organization_id = $1 AND l.name = 'max_checks_per_minute'`, org).Scan(&rows, &value); err != nil {
			t.Fatal(err)
		}
		if value != want || (rows == 1) != (want > 0) {
			t.Errorf("the account has %d rows with the value %d, want the value %d", rows, value, want)
		}
	}
	if _, err := plans.EffectivePlan(t.Context(), pool, with); err != nil {
		t.Error(err)
	}
}
