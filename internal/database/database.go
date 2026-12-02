// Package database owns PostgreSQL connectivity and schema migrations.
package database

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Limits bound HawkEye's own connections (docs/plan-database-timeouts.md). A zero field turns that limit off. Backups and migrations use their own
// connections and are not limited this way.
type Limits struct {
	// IdleInTransaction closes a transaction left open with nothing running (idle_in_transaction_session_timeout), so a forgotten transaction can't
	// hold back vacuum or keep its locks. A connection idle outside a transaction (a session advisory lock's) is not affected.
	IdleInTransaction time.Duration
	// Statement cancels a statement that runs longer (statement_timeout, SQLSTATE 57014). A job that legitimately needs longer raises it for its
	// own transaction with AllowLongStatement.
	Statement time.Duration
}

// DefaultLimits are the production defaults (DB_IDLE_TX_TIMEOUT, DB_STATEMENT_TIMEOUT).
var DefaultLimits = Limits{IdleInTransaction: time.Minute, Statement: 30 * time.Second}

// AllowLongStatement raises statement_timeout to limit for the rest of tx only (SET LOCAL), for a job whose work legitimately grows with the data:
// the connection is back to its default once the transaction ends. Callers say in a comment what worst case the limit allows for.
func AllowLongStatement(ctx context.Context, tx pgx.Tx, limit time.Duration) error {
	_, err := tx.Exec(ctx, `SELECT set_config('statement_timeout', $1, true)`, strconv.FormatInt(limit.Milliseconds(), 10))
	return err
}

// Connect opens a pgx pool whose connections run with limits, and verifies the database is reachable.
func Connect(ctx context.Context, url string, maxConns int32, timeout time.Duration, limits Limits) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = maxConns
	// Set even when off ("0"), so a value from PGOPTIONS or the role can't apply unseen.
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = strconv.FormatInt(limits.IdleInTransaction.Milliseconds(), 10)
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(limits.Statement.Milliseconds(), 10)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func newMigrator(url string, files fs.FS) (*migrate.Migrate, source.Driver, error) {
	src, err := iofs.New(files, ".")
	if err != nil {
		return nil, nil, fmt.Errorf("load migrations: %w", err)
	}
	// golang-migrate selects its driver from the URL scheme.
	m, err := migrate.NewWithSourceInstance("iofs", src, toMigrateURL(url))
	if err != nil {
		return nil, nil, fmt.Errorf("init migrator: %w", err)
	}
	return m, src, nil
}

// MigrateUp applies all pending migrations. It is a no-op when the schema is current.
//
// A migration that can't get its lock within MigrationLockTimeout is tried again (migrateAttempts in all, with a growing pause), and if it still
// can't, MigrateUp fails with the schema as it was, so the deploy fails cleanly and the next one tries again.
func MigrateUp(url string, files fs.FS) error {
	for attempt := 1; ; attempt++ {
		err := migrateUpOnce(url, files)
		if err == nil || !isLockTimeout(err) || attempt >= migrateAttempts {
			return err
		}
		time.Sleep(migrateRetryWait * time.Duration(attempt))
	}
}

func migrateUpOnce(url string, files fs.FS) error {
	m, src, err := newMigrator(url, files)
	if err != nil {
		return err
	}
	defer m.Close()
	err = m.Up()
	if err == nil || errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	if isLockTimeout(err) {
		// golang-migrate marks the version dirty before running a file, and a lock timeout cancels the file before it changed anything: a file is sent
		// as one query, which Postgres runs as one transaction, so it is all or nothing. Mark the schema as it really is, the version before, or the
		// next deploy and the rollback would both refuse to run ("Dirty database version"), needing a fix by hand.
		if v, dirty, verr := m.Version(); verr == nil && dirty {
			prev, perr := src.Prev(v)
			switch {
			case perr == nil:
				err = errors.Join(err, m.Force(int(prev)))
			case errors.Is(perr, os.ErrNotExist): // it was the first migration
				err = errors.Join(err, m.Force(database.NilVersion))
			default:
				err = errors.Join(err, perr)
			}
		}
	}
	return fmt.Errorf("apply migrations: %w", err)
}

// isLockTimeout reports whether err is Postgres's lock_timeout (SQLSTATE 55P03). golang-migrate keeps only the text of the database error.
func isLockTimeout(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "55P03"
	}
	return err != nil && strings.Contains(err.Error(), "SQLSTATE 55P03")
}

// MigrateDown reverts the most recent migration.
func MigrateDown(url string, files fs.FS) error {
	m, _, err := newMigrator(url, files)
	if err != nil {
		return err
	}
	defer m.Close()
	if err := m.Steps(-1); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("revert migration: %w", err)
	}
	return nil
}

// Version reports the current schema version and whether it is dirty.
func Version(url string, files fs.FS) (uint, bool, error) {
	m, _, err := newMigrator(url, files)
	if err != nil {
		return 0, false, err
	}
	defer m.Close()
	v, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	return v, dirty, err
}

// MigrationLockTimeout is how long a migration waits for a lock before it fails. Without it, a migration that needs a table busy with the site's
// queries waits for them, and every query that arrives after it queues behind it, which takes the site down. A failed migration fails the deploy,
// which rolls back and is tried again by the next one. Migrations get no statement timeout: an index build can take minutes.
const MigrationLockTimeout = 10 * time.Second

// A migration that times out on a lock is tried again this many times in all, waiting migrateRetryWait × the attempt number in between.
var (
	migrateAttempts  = 3
	migrateRetryWait = 15 * time.Second
)

func toMigrateURL(url string) string {
	for _, p := range []string{"postgresql://", "postgres://"} {
		if len(url) > len(p) && url[:len(p)] == p {
			return withLockTimeout("pgx5://" + url[len(p):])
		}
	}
	return url
}

// withLockTimeout adds lock_timeout to a migration URL unless it sets one. golang-migrate strips only its own x- parameters, and pgx turns any
// other parameter it does not know into a runtime parameter of the connection.
func withLockTimeout(url string) string {
	if strings.Contains(url, "lock_timeout=") {
		return url
	}
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return url + sep + "lock_timeout=" + strconv.FormatInt(MigrationLockTimeout.Milliseconds(), 10)
}
