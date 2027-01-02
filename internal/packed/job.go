package packed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/metrics"
)

// advisoryLockKey makes sure only one process packs at a time (arbitrary constant).
const advisoryLockKey int64 = 1213681740

// Config tunes the job. Zero values take the defaults.
type Config struct {
	Interval time.Duration // between passes (default 1 hour)
	// Keep is how long results stay as rows: a day is packed once it ended this long ago (default 3 days). What runs on every check, and the
	// shorter charts, then never unpack anything.
	Keep time.Duration
	// Delay is how long after the worker starts the first pass runs (default 30 minutes). Packed results can't be read by the release before this
	// package existed: the delay leaves time for a deploy to update everything, or to go back, before any result moves.
	Delay time.Duration
	Pause time.Duration // between monitors, so the database can breathe (default 20 ms)
	Now   func() time.Time
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = time.Hour
	}
	if c.Keep <= 0 {
		c.Keep = 3 * 24 * time.Hour
	}
	if c.Delay <= 0 {
		c.Delay = 30 * time.Minute
	}
	if c.Pause <= 0 {
		c.Pause = 20 * time.Millisecond
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return c
}

// Job packs results whose day is past.
type Job struct {
	pool *pgxpool.Pool
	cfg  Config
	m    *metrics.Metrics
	log  *slog.Logger
	rep  errtrack.Reporter
}

func NewJob(pool *pgxpool.Pool, cfg Config, m *metrics.Metrics, log *slog.Logger) *Job {
	return &Job{pool: pool, cfg: cfg.withDefaults(), m: m, log: log, rep: errtrack.Noop{}}
}

// WithReporter sends unexpected errors to an error tracker.
func (j *Job) WithReporter(r errtrack.Reporter) *Job {
	j.rep = r
	return j
}

// Run packs after Delay and then every Interval until ctx is canceled.
func (j *Job) Run(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(j.cfg.Delay):
	}
	jobs.Loop{Name: "packing", Interval: j.cfg.Interval, Log: j.log, Reporter: j.rep}.Every(ctx, func(ctx context.Context) error {
		start := time.Now()
		n, err := j.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			j.m.WorkerErrors.WithLabelValues("pack").Inc()
		}
		if n > 0 {
			j.log.Info("check results packed", "results", n, "seconds", time.Since(start).Seconds())
		}
		return err
	})
}

// RunOnce packs every result that is due, one monitor and day at a time, oldest day first, and returns how many it moved. A monitor that fails
// does not stop the others: its results stay as they are, readable as before, and the first error is returned at the end.
func (j *Job) RunOnce(ctx context.Context) (moved int, err error) {
	conn, err := j.pool.Acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, advisoryLockKey).Scan(&locked); err != nil || !locked {
		return 0, err
	}
	defer func() { _, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, advisoryLockKey) }()

	// Only days the hourly totals cover, and only results the rollup job has looked at: it finds late ones by their id in check_results. It adds
	// up the last hour before `through` again on its next step, so a day is done once through is an hour past its end.
	var through *time.Time
	var seen *int64
	if err := conn.QueryRow(ctx, `SELECT through, seen_id FROM rollup_state`).Scan(&through, &seen); err != nil {
		return 0, err
	}
	if through == nil || seen == nil {
		return 0, nil
	}
	until := j.cfg.Now().Add(-j.cfg.Keep)
	if t := through.Add(-time.Hour); t.Before(until) {
		until = t
	}
	until = until.UTC().Truncate(24 * time.Hour)

	var failed error
	for from := time.Unix(0, 0).UTC(); from.Before(until); {
		var oldest time.Time
		err := conn.QueryRow(ctx, `SELECT checked_at FROM check_results WHERE checked_at >= $1 AND checked_at < $2 AND id <= $3 ORDER BY checked_at LIMIT 1`,
			from, until, *seen).Scan(&oldest)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return moved, err
		}
		day := oldest.UTC().Truncate(24 * time.Hour)
		from = day.Add(24 * time.Hour)
		rows, err := conn.Query(ctx, `SELECT m.id FROM monitors m WHERE EXISTS (SELECT 1 FROM check_results r
			WHERE r.monitor_id = m.id AND r.checked_at >= $1 AND r.checked_at < $2 AND r.id <= $3)`, day, from, *seen)
		if err != nil {
			return moved, err
		}
		monitors, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return moved, err
		}
		for _, m := range monitors {
			n, err := j.pack(ctx, m, day, *seen)
			if ctx.Err() != nil {
				return moved, ctx.Err()
			}
			if err != nil {
				err = fmt.Errorf("pack monitor %s on %s: %w", m, day.Format(time.DateOnly), err)
				j.log.Error("packing a monitor's day failed", "monitor_id", m, "day", day.Format(time.DateOnly), "error", err)
				if failed == nil {
					failed = err
				}
				continue
			}
			moved += n
			j.m.ResultsPacked.Add(float64(n))
			select {
			case <-ctx.Done():
				return moved, ctx.Err()
			case <-time.After(j.cfg.Pause):
			}
		}
	}
	return moved, failed
}

// packSQL moves one monitor's results of one day ($1, $2 to $3, with ids up to $4) and returns how many it deleted, how many were packed
// already in the rows it replaces (a result recorded days late joins its day), and how many the rows it wrote hold.
var packSQL = func() string {
	cols := []Column{ID, Success, HTTPStatusCode, ResponseTimeMs, ErrorCategory, ErrorSummary, InMaintenance, Recheck, Steps, TraceID,
		DNSMs, ConnectMs, TLSMs, WaitMs, Redirects}
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = string(c)
	}
	list := "monitor_id, region, checked_at, " + strings.Join(names, ", ")
	// array collects a value over the day; some does too, or gives NULL when no result has the value.
	array := func(v string) string { return fmt.Sprintf("array_agg(%s ORDER BY checked_at, id)", v) }
	some := func(v, has string) string { return fmt.Sprintf("CASE WHEN bool_or(%s) THEN %s END", has, array(v)) }
	given := func(v string) string { return some(v, v+" IS NOT NULL") }
	flags := fmt.Sprintf("((NOT success)::int * %d + in_maintenance::int * %d + recheck::int * %d)::smallint", flagFailed, flagMaintenance, flagRecheck)
	hours := make([]string, 25)
	for h := range hours {
		hours[h] = fmt.Sprintf("count(*) FILTER (WHERE us < %d)", int64(h)*int64(time.Hour/time.Microsecond))
	}
	return `WITH gone AS (
			DELETE FROM check_results WHERE monitor_id = $1 AND checked_at >= $2 AND checked_at < $3 AND id <= $4 RETURNING ` + list + `
		), old AS (
			` + Rows("check_results_packed p", "p.monitor_id = $1 AND p.region IN (SELECT region FROM gone)", "$2", "$3", cols...) + `
		), every AS (
			SELECT *, (extract(epoch FROM checked_at - $2) * 1000000)::bigint AS us FROM (SELECT ` + list + ` FROM gone UNION ALL SELECT ` + list + ` FROM old) a
		), written AS (
			INSERT INTO check_results_packed (monitor_id, day, region, n, hours, ids, at_ms, at_us, flags, codes, ms, categories, summaries, steps, trace_ids,
				dns_ms, connect_ms, tls_ms, wait_ms, redirects)
			SELECT monitor_id, ($2::timestamptz AT TIME ZONE 'UTC')::date, region, count(*), ARRAY[` + strings.Join(hours, ", ") + `]::integer[],
				` + strings.Join([]string{array("id"), array("(us / 1000)::integer"), array("(us % 1000)::smallint"),
		some(flags, "NOT success OR in_maintenance OR recheck"), given("http_status_code"), given("response_time_ms"), given("error_category"),
		given("error_summary"), given("steps"), given("trace_id::uuid"), given("dns_ms"), given("connect_ms"), given("tls_ms"), given("wait_ms"),
		given("redirects")}, ",\n\t\t\t\t") + `
			FROM every GROUP BY monitor_id, region
			ON CONFLICT (monitor_id, day, region) DO UPDATE SET n = excluded.n, hours = excluded.hours, ids = excluded.ids, at_ms = excluded.at_ms,
				at_us = excluded.at_us, flags = excluded.flags, codes = excluded.codes, ms = excluded.ms, categories = excluded.categories,
				summaries = excluded.summaries, steps = excluded.steps, trace_ids = excluded.trace_ids, dns_ms = excluded.dns_ms,
				connect_ms = excluded.connect_ms, tls_ms = excluded.tls_ms, wait_ms = excluded.wait_ms, redirects = excluded.redirects
			RETURNING n
		)
		SELECT (SELECT count(*) FROM gone), (SELECT count(*) FROM old), (SELECT COALESCE(sum(n), 0) FROM written)`
}()

// pack moves one monitor's results of one day, in one statement. It undoes itself if the numbers don't add up.
func (j *Job) pack(ctx context.Context, monitor uuid.UUID, day time.Time, seen int64) (int, error) {
	var gone, old, written int
	err := pgx.BeginFunc(ctx, j.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, packSQL, monitor, day, day.Add(24*time.Hour), seen).Scan(&gone, &old, &written); err != nil {
			return err
		}
		if written != gone+old {
			return fmt.Errorf("%d results packed, expected %d new and %d already packed", written, gone, old)
		}
		return nil
	})
	return gone, err
}
