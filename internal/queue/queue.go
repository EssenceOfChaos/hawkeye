// Package queue is a durable, PostgreSQL-backed work queue for monitor checks.
//
// Claiming uses FOR UPDATE SKIP LOCKED so concurrent workers never receive the same job. A claimed job
// holds a lease; if the worker dies the lease expires and the job becomes claimable again. Jobs that keep
// failing are dropped after MaxAttempts (the scheduler enqueues the monitor again on its next interval).
package queue

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Job struct {
	ID        int64
	MonitorID uuid.UUID
	Attempts  int
	Reclaimed bool // the previous holder's lease expired
	Recheck   bool // an immediate re-check after a failure (see Recheck)
}

// DefaultRegion is the region of jobs queued without one.
const DefaultRegion = "primary"

// Claim leases the oldest runnable job of the default region. See ClaimRegion.
func Claim(ctx context.Context, db DB, lease time.Duration, maxAttempts int) (job *Job, dropped int, err error) {
	return ClaimRegion(ctx, db, DefaultRegion, lease, maxAttempts)
}

// ClaimRegion leases the oldest runnable job queued for region, or returns nil when there is none. dropped counts jobs
// of the region discarded because they exhausted their attempts.
//
// It is one statement, so one round trip: every idle worker polls about once a second. Dropping exhausted jobs and claiming the next one can share
// it because they never touch the same row: the claim skips jobs that have used up their attempts, and only those are dropped.
func ClaimRegion(ctx context.Context, db DB, region string, lease time.Duration, maxAttempts int) (job *Job, dropped int, err error) {
	var id *int64
	var j Job
	err = db.QueryRow(ctx, `WITH dropped AS (
			DELETE FROM check_jobs
			WHERE region = $2 AND attempts >= $1 AND (status = 'queued' OR locked_until < now())
			RETURNING 1
		), claimed AS (
			UPDATE check_jobs j SET status = 'running', locked_until = now() + $3::interval, attempts = j.attempts + 1
			WHERE j.id = (
				SELECT id FROM check_jobs
				WHERE region = $2 AND attempts < $1
					AND ((status = 'queued' AND run_at <= now()) OR (status = 'running' AND locked_until < now()))
				ORDER BY run_at
				FOR UPDATE SKIP LOCKED
				LIMIT 1)
			RETURNING j.id, j.monitor_id, j.attempts, j.recheck
		)
		SELECT (SELECT count(*) FROM dropped)::int, c.id, c.monitor_id, COALESCE(c.attempts, 0), COALESCE(c.recheck, false)
		FROM (VALUES (1)) AS one (x) LEFT JOIN claimed c ON true`, maxAttempts, region, lease).
		Scan(&dropped, &id, &j.MonitorID, &j.Attempts, &j.Recheck)
	if err != nil {
		return nil, 0, err
	}
	if id == nil {
		return nil, dropped, nil
	}
	j.ID, j.Reclaimed = *id, j.Attempts > 1
	return &j, dropped, nil
}

// Complete removes a finished job.
func Complete(ctx context.Context, db DB, id int64) error {
	_, err := db.Exec(ctx, `DELETE FROM check_jobs WHERE id = $1`, id)
	return err
}

// Recheck puts a finished job back to run again after delay as an immediate re-check, instead of removing it. Reusing the row keeps the
// one-job-per-monitor-and-region rule (the scheduler skips the region meanwhile) and adds nothing to the queue's depth. If the worker dies before
// calling it, the lease expires and the job runs again as an ordinary check, so nothing is lost.
func Recheck(ctx context.Context, db DB, id int64, delay time.Duration) error {
	_, err := db.Exec(ctx, `UPDATE check_jobs SET status = 'queued', locked_until = NULL, run_at = now() + $2::interval, attempts = 0, recheck = true
		WHERE id = $1`, id, delay)
	return err
}

// Release returns a job to the queue to run again after delay (transient failure, or shutdown mid-job).
func Release(ctx context.Context, db DB, id int64, delay time.Duration) error {
	_, err := db.Exec(ctx, `UPDATE check_jobs SET status = 'queued', locked_until = NULL, run_at = now() + $2::interval
		WHERE id = $1`, id, delay)
	return err
}

// Stats is a snapshot for metrics and backpressure.
type Stats struct {
	Queued, Running int
	OldestRunnable  time.Duration // age of the oldest job that is waiting to run
}

func Snapshot(ctx context.Context, db DB) (Stats, error) {
	var s Stats
	var oldest float64
	err := db.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE status = 'queued'),
			count(*) FILTER (WHERE status = 'running'),
			COALESCE(EXTRACT(EPOCH FROM now() - min(run_at) FILTER (WHERE status = 'queued' AND run_at <= now())), 0)::float8
		FROM check_jobs`).Scan(&s.Queued, &s.Running, &oldest)
	s.OldestRunnable = time.Duration(oldest * float64(time.Second))
	return s, err
}
