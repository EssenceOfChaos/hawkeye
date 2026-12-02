package database_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/database"
	"hawkeye/internal/testutil"
	"hawkeye/migrations"
)

func TestMigrateUpDownAndConnect(t *testing.T) {
	url := testutil.NewDatabase(t)
	if err := database.MigrateDown(url, migrations.FS); err != nil {
		t.Fatalf("down from latest: %v", err)
	}

	if err := database.MigrateUp(url, migrations.FS); err != nil {
		t.Fatalf("up: %v", err)
	}
	if err := database.MigrateUp(url, migrations.FS); err != nil {
		t.Fatalf("second up should be a no-op: %v", err)
	}
	v, dirty, err := database.Version(url, migrations.FS)
	if err != nil || dirty || v == 0 {
		t.Fatalf("version = %d dirty=%v err=%v", v, dirty, err)
	}

	pool, err := database.Connect(context.Background(), url, 2, 5*time.Second, database.DefaultLimits)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	var exists bool
	if err := pool.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'set_updated_at')`).Scan(&exists); err != nil || !exists {
		t.Fatalf("set_updated_at missing: exists=%v err=%v", exists, err)
	}

	if err := database.MigrateDown(url, migrations.FS); err != nil {
		t.Fatalf("down: %v", err)
	}
	if err := database.MigrateUp(url, migrations.FS); err != nil {
		t.Fatalf("re-up: %v", err)
	}
}

func TestConnectFailsFast(t *testing.T) {
	_, err := database.Connect(context.Background(), "postgres://u:p@127.0.0.1:1/none?sslmode=disable", 1, time.Second, database.Limits{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func connect(t *testing.T, limits database.Limits) *pgxpool.Pool {
	t.Helper()
	pool, err := database.Connect(context.Background(), testutil.NewDatabase(t), 4, 5*time.Second, limits)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func assertSetting(t *testing.T, pool *pgxpool.Pool, name, want string) {
	t.Helper()
	var got string
	if err := pool.QueryRow(context.Background(), "SHOW "+name).Scan(&got); err != nil {
		t.Fatalf("SHOW %s: %v", name, err)
	}
	if got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

func TestConnectSetsTheLimits(t *testing.T) {
	pool := connect(t, database.Limits{IdleInTransaction: 60 * time.Second, Statement: 30 * time.Second})
	assertSetting(t, pool, "idle_in_transaction_session_timeout", "1min")
	assertSetting(t, pool, "statement_timeout", "30s")
}

func TestDefaultLimitsAreOneMinuteIdleAndThirtySecondsPerStatement(t *testing.T) {
	if database.DefaultLimits != (database.Limits{IdleInTransaction: time.Minute, Statement: 30 * time.Second}) {
		t.Fatalf("DefaultLimits = %+v", database.DefaultLimits)
	}
}

func TestZeroTurnsALimitOff(t *testing.T) {
	pool := connect(t, database.Limits{})
	assertSetting(t, pool, "idle_in_transaction_session_timeout", "0")
	assertSetting(t, pool, "statement_timeout", "0")
}

func TestALongStatementIsCanceled(t *testing.T) {
	pool := connect(t, database.Limits{Statement: 200 * time.Millisecond})
	_, err := pool.Exec(context.Background(), `SELECT pg_sleep(2)`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "57014" {
		t.Fatalf("want query_canceled (57014), got %v", err)
	}
}

func TestAnIdleTransactionIsClosedAndThePoolRecovers(t *testing.T) {
	ctx := context.Background()
	pool := connect(t, database.Limits{IdleInTransaction: 200 * time.Millisecond})
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if _, err := tx.Exec(ctx, `SELECT 1`); err == nil {
		t.Fatal("the idle transaction should have been closed")
	}
	_ = tx.Rollback(ctx)
	for range 4 { // every connection the pool hands out must work, not only a fresh one
		var n int
		if err := pool.QueryRow(ctx, `SELECT 1`).Scan(&n); err != nil {
			t.Fatalf("the pool should still serve queries: %v", err)
		}
	}
}

func TestAConnectionIdleOutsideATransactionIsKept(t *testing.T) {
	ctx := context.Background()
	pool := connect(t, database.Limits{IdleInTransaction: 200 * time.Millisecond})
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_try_advisory_lock(42)`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock(42)`); err != nil {
		t.Fatalf("a session lock's connection was closed: %v", err)
	}
}

func TestMigrationsWaitForALockAtMost10sAndHaveNoStatementLimit(t *testing.T) {
	url := emptyDatabase(t)
	files := fstest.MapFS{
		"1_limits.up.sql": {Data: []byte(`DO $$ BEGIN
			IF current_setting('lock_timeout') <> '10s' OR current_setting('statement_timeout') <> '0' THEN
				RAISE EXCEPTION 'lock_timeout=% statement_timeout=%', current_setting('lock_timeout'), current_setting('statement_timeout');
			END IF; END $$;`)},
		"1_limits.down.sql": {Data: []byte(`SELECT 1;`)},
	}
	if err := database.MigrateUp(url, files); err != nil {
		t.Fatal(err)
	}
}

func TestAMigrationBlockedByALockFails(t *testing.T) {
	defer database.SetMigrateRetry(1, 0)() // one attempt: the retries have their own test
	ctx := context.Background()
	url := testutil.NewDatabase(t) // already migrated
	holder, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close(ctx)
	tx, err := holder.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Another session holds schema_migrations: the migrator must give up after about 10 s instead of waiting for it.
	if _, err := tx.Exec(ctx, `LOCK TABLE schema_migrations IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = database.MigrateUp(url, migrations.FS)
	if err == nil || !strings.Contains(err.Error(), "lock timeout") {
		t.Fatalf("want a lock timeout, got %v", err)
	}
	// About 10 s for the migration, plus up to 10 s more here: the clean-up after a lock timeout reads schema_migrations, which this test holds.
	if d := time.Since(start); d < 9*time.Second || d > 40*time.Second {
		t.Fatalf("gave up after %v", d)
	}
}

func TestAllowLongStatementLastsOneTransaction(t *testing.T) {
	ctx := context.Background()
	pool := connect(t, database.Limits{Statement: 200 * time.Millisecond})
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.AllowLongStatement(ctx, tx, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_sleep(0.5)`); err != nil {
		t.Fatalf("the raised limit should allow it: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `SELECT pg_sleep(0.5)`); err == nil {
		t.Fatal("the default limit should be back after the transaction")
	}
}

// emptyDatabase is a test database with every HawkEye migration reverted, so a test can run its own migration files from version 1.
func emptyDatabase(t *testing.T) string {
	t.Helper()
	url := testutil.NewDatabase(t)
	for range 200 {
		if _, _, err := database.Version(url, migrations.FS); err != nil {
			return url
		}
		if err := database.MigrateDown(url, migrations.FS); err != nil {
			return url
		}
	}
	t.Fatal("could not migrate down")
	return ""
}

var twoMigrations = fstest.MapFS{
	"1_table.up.sql":    {Data: []byte(`CREATE TABLE busy (id int);`)},
	"1_table.down.sql":  {Data: []byte(`DROP TABLE busy;`)},
	"2_column.up.sql":   {Data: []byte(`ALTER TABLE busy ADD COLUMN x int;`)},
	"2_column.down.sql": {Data: []byte(`ALTER TABLE busy DROP COLUMN x;`)},
}

// holdBusy reads the table in an open transaction, which blocks the second migration's ALTER until release is called.
func holdBusy(t *testing.T, url string) (release func()) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT * FROM busy`); err != nil {
		t.Fatal(err)
	}
	return func() { _ = tx.Rollback(ctx); _ = conn.Close(ctx) }
}

func TestAMigrationThatTimesOutOnALockLeavesTheSchemaCleanForTheNextDeploy(t *testing.T) {
	defer database.SetMigrateRetry(1, 0)()
	url := emptyDatabase(t)
	one := fstest.MapFS{"1_table.up.sql": twoMigrations["1_table.up.sql"], "1_table.down.sql": twoMigrations["1_table.down.sql"]}
	if err := database.MigrateUp(url, one); err != nil {
		t.Fatal(err)
	}
	release := holdBusy(t, url)
	if err := database.MigrateUp(url, twoMigrations); err == nil || !strings.Contains(err.Error(), "lock timeout") {
		release()
		t.Fatalf("want a lock timeout, got %v", err)
	}
	release()
	v, dirty, err := database.Version(url, twoMigrations)
	if err != nil || dirty || v != 1 {
		t.Fatalf("after the lock timeout: version %d dirty=%v err=%v, want 1 and clean", v, dirty, err)
	}
	if err := database.MigrateUp(url, twoMigrations); err != nil {
		t.Fatalf("the next deploy should apply it: %v", err)
	}
	if v, dirty, _ := database.Version(url, twoMigrations); v != 2 || dirty {
		t.Fatalf("version %d dirty=%v, want 2", v, dirty)
	}
}

func TestAMigrationRetriesALockTimeoutBeforeGivingUp(t *testing.T) {
	defer database.SetMigrateRetry(2, time.Second)()
	url := emptyDatabase(t)
	one := fstest.MapFS{"1_table.up.sql": twoMigrations["1_table.up.sql"], "1_table.down.sql": twoMigrations["1_table.down.sql"]}
	if err := database.MigrateUp(url, one); err != nil {
		t.Fatal(err)
	}
	release := holdBusy(t, url)
	time.AfterFunc(12*time.Second, release) // let go after the first attempt has timed out
	if err := database.MigrateUp(url, twoMigrations); err != nil {
		t.Fatalf("the second attempt should succeed: %v", err)
	}
	if v, dirty, _ := database.Version(url, twoMigrations); v != 2 || dirty {
		t.Fatalf("version %d dirty=%v, want 2", v, dirty)
	}
}
