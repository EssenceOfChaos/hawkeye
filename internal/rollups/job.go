package rollups

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/database"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/metrics"
	"hawkeye/internal/packed"
)

// JobConfig tunes the rollup job. Zero values take the defaults.
type JobConfig struct {
	Interval time.Duration // how often to look for newly closed hours and late results (default 1 minute)
	// Settle is how long after an hour ends before it is added up, so results still being recorded for it are included (default 15 minutes).
	Settle time.Duration
	// Chunk is the most hours one transaction adds up. Building totals for existing history takes many chunks, with Pause between them, so it
	// never holds the database for long (default 6 hours).
	Chunk time.Duration
	// DaysChunk is the most days of hourly totals one transaction adds up into daily ones (default 7).
	DaysChunk int
	Pause     time.Duration // between chunks while catching up (default 200 ms)
	// BackfillBatch is the most monitor-hours one step gives a response-time histogram after the migration that added them (default 500).
	BackfillBatch int
	Now           func() time.Time
}

// BackfillWindow is how far back hours added up before check_rollups.ms_hist existed get one: as far as response-time baselines look
// (docs/plan-anomaly-baselines.md). Older hours keep ms_hist NULL.
const BackfillWindow = 14 * 24 * time.Hour

func (c JobConfig) withDefaults() JobConfig {
	if c.Interval <= 0 {
		c.Interval = time.Minute
	}
	if c.Settle <= 0 {
		c.Settle = 15 * time.Minute
	}
	if c.Chunk < time.Hour {
		c.Chunk = 6 * time.Hour
	}
	if c.DaysChunk <= 0 {
		c.DaysChunk = 7
	}
	if c.Pause <= 0 {
		c.Pause = 200 * time.Millisecond
	}
	if c.BackfillBatch <= 0 {
		c.BackfillBatch = 500
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return c
}

// Job adds up closed hours of check results into check_rollups, and complete days of those into check_rollup_days, and moves rollup_state.through
// and days_through forward. Any number may run: each step locks
// rollup_state, so they take turns.
type Job struct {
	pool *pgxpool.Pool
	cfg  JobConfig
	m    *metrics.Metrics
	log  *slog.Logger
	rep  errtrack.Reporter
	// backfilled is set once a step finds no recent hour left without a histogram. Hours added up since the migration always have one, so it
	// stays true; a restart looks once more.
	backfilled atomic.Bool
}

func NewJob(pool *pgxpool.Pool, cfg JobConfig, m *metrics.Metrics, log *slog.Logger) *Job {
	return &Job{pool: pool, cfg: cfg.withDefaults(), m: m, log: log, rep: errtrack.Noop{}}
}

// WithReporter sends unexpected errors to an error tracker.
func (j *Job) WithReporter(r errtrack.Reporter) *Job {
	j.rep = r
	return j
}

// Run steps until caught up, waits Interval, and repeats until ctx is canceled.
func (j *Job) Run(ctx context.Context) {
	jobs.Loop{Name: "rollups", Interval: j.cfg.Interval, Busy: j.cfg.Pause, Log: j.log, Reporter: j.rep}.Run(ctx, func(ctx context.Context) (bool, error) {
		more, err := j.Step(ctx)
		if err != nil && ctx.Err() == nil {
			j.m.WorkerErrors.WithLabelValues("rollup").Inc()
		}
		return more, err
	})
}

// insertTotals adds up results into check_rollups: those checked in [$1, $2) that recent selects from check_results r, and those in the packed days
// (internal/packed) that older selects from check_results_packed p. The hours must have been deleted first. Packed days are only read to rebuild
// totals or for a late result: a day is packed after its hours are added up.
// Immediate re-checks are left out: uptime and response times count one result per interval.
func insertTotals(recent, older string) string {
	return `INSERT INTO check_rollups (monitor_id, hour, in_maintenance, checks, successes, ms_sum, ms_count, ms_max,
		dns_ms_sum, connect_ms_sum, tls_ms_sum, wait_ms_sum, phase_count, ms_hist)
	SELECT r.monitor_id, date_trunc('hour', r.checked_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC', r.in_maintenance, count(*), count(*) FILTER (WHERE r.success),
		COALESCE(sum(r.response_time_ms) FILTER (WHERE r.success), 0), count(r.response_time_ms) FILTER (WHERE r.success),
		max(r.response_time_ms) FILTER (WHERE r.success),
		COALESCE(sum(r.dns_ms) FILTER (WHERE r.success), 0), COALESCE(sum(r.connect_ms) FILTER (WHERE r.success), 0),
		COALESCE(sum(r.tls_ms) FILTER (WHERE r.success), 0), COALESCE(sum(r.wait_ms) FILTER (WHERE r.success), 0),
		count(*) FILTER (WHERE r.success AND r.wait_ms IS NOT NULL), ` + histSQL + `
	FROM ` + histSource(recent, older) + ` r WHERE NOT r.recheck GROUP BY 1, 2, 3`
}

// hasResults is an SQL condition: the results of the hour of totals c still exist, as rows or packed.
var hasResults = `(EXISTS (SELECT 1 FROM check_results r WHERE r.monitor_id = c.monitor_id AND r.checked_at >= c.hour AND r.checked_at < c.hour + interval '1 hour')
	OR ` + packed.HasHour("c.monitor_id", "c.hour") + `)`

// Step does one transaction's work and reports whether more is waiting:
//
//  1. Results recorded since the last step for hours already added up (a heartbeat's missed deadline, recorded once the worker is back) have
//     their monitor's hour added up again.
//  2. The next closed hours, up to Chunk, are added up, starting with the hour before through again, which catches results recorded up to an
//     hour after Settle without the lookup in step 1.
//  3. Once the hours are caught up, the next complete days, up to DaysChunk, are added up from them.
//  4. Once the days are too, up to BackfillBatch monitor-hours within BackfillWindow that were added up before ms_hist existed are added up again.
//
// Hours are replaced whole (delete, then insert from the results), so repeating a step changes nothing.
func (j *Job) Step(ctx context.Context) (more bool, err error) {
	target := j.cfg.Now().UTC().Add(-j.cfg.Settle).Truncate(time.Hour)
	var through time.Time
	var backfilling bool // a full batch of histograms was backfilled: there may be more
	err = pgx.BeginFunc(ctx, j.pool, func(tx pgx.Tx) error {
		// One step adds up Chunk hours of every monitor's results, and catching up after downtime takes the largest chunks: the cost grows with
		// the whole fleet, so 5 minutes rather than the 30 s default (docs/plan-database-timeouts.md).
		if err := database.AllowLongStatement(ctx, tx, 5*time.Minute); err != nil {
			return err
		}
		var cur *time.Time
		var seen *int64
		var daysSeen *int64
		if err := tx.QueryRow(ctx, `SELECT through, seen_id, days_seen_id FROM rollup_state FOR UPDATE`).Scan(&cur, &seen, &daysSeen); err != nil {
			return err
		}
		// Hours changed without their days (by a release that has no daily totals), or every total is to be rebuilt: start the days over. Readers
		// use hours until the days are back.
		if cur == nil || seen == nil || daysSeen == nil || *seen != *daysSeen {
			if _, err := tx.Exec(ctx, `UPDATE rollup_state SET days_through = NULL`); err != nil {
				return err
			}
		}
		// Every result with an id up to maxID is in an hour handled by this step or an earlier one. (An id is taken when a result is inserted, and
		// recording takes milliseconds, so one still uncommitted here, with an id below maxID, and recorded for a past hour, is not a practical case.)
		var maxID int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM check_results`).Scan(&maxID); err != nil {
			return err
		}

		if cur != nil {
			through = cur.UTC()
			if seen != nil && maxID > *seen {
				if err := redoLate(ctx, tx, *seen, maxID, through); err != nil {
					return err
				}
			}
		}

		var from, start time.Time
		if cur == nil {
			// First run: start at the oldest result (or at target, when there are none yet).
			var oldest *time.Time
			if err := tx.QueryRow(ctx, `SELECT least((SELECT min(checked_at) FROM check_results),
				(SELECT min(day)::timestamp AT TIME ZONE 'UTC' FROM check_results_packed))`).Scan(&oldest); err != nil {
				return err
			}
			from = target
			if oldest != nil && oldest.Before(target) {
				from = oldest.UTC().Truncate(time.Hour)
			}
			start = from
		} else {
			from, start = through.Add(-time.Hour), through
		}

		to := start
		if start.Before(target) {
			to = start.Add(j.cfg.Chunk)
			if to.After(target) {
				to = target
			}
			// Only hours that still have results are replaced: a monitor checked more often than once a minute keeps its results for RawRetention
			// but its totals for the plan's whole history, so its older totals have nothing to be rebuilt from and must stay.
			if _, err := tx.Exec(ctx, `DELETE FROM check_rollups c WHERE c.hour >= $1 AND c.hour < $2 AND `+hasResults, from, to); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, insertTotals("true", "true"), from, to); err != nil {
				return err
			}
			more = to.Before(target)
		}
		through = to
		if _, err := tx.Exec(ctx, `UPDATE rollup_state SET through = $1, seen_id = $2, days_seen_id = $2`, to, maxID); err != nil {
			return err
		}
		if more {
			return nil
		}
		var err error
		if more, err = j.addDays(ctx, tx, to); err != nil || more || j.backfilled.Load() {
			return err
		}
		backfilling, err = j.backfill(ctx, tx)
		return err
	})
	if err != nil {
		return false, err
	}
	if !more && !backfilling {
		j.backfilled.Store(true)
	}
	more = more || backfilling
	j.m.RollupLag.Set(max(0, j.cfg.Now().Sub(through).Seconds()))
	return more, nil
}

// addDays adds up the next complete days, up to DaysChunk, and reports whether more are waiting. The hour before through is added up once more on
// the next step, so a day is complete once through is an hour past its end.
func (j *Job) addDays(ctx context.Context, tx pgx.Tx, through time.Time) (more bool, err error) {
	target := through.Add(-time.Hour).Truncate(24 * time.Hour)
	var from *time.Time
	if err := tx.QueryRow(ctx, `SELECT COALESCE(days_through, (SELECT (min(hour) AT TIME ZONE 'UTC')::date FROM check_rollups)) FROM rollup_state`).
		Scan(&from); err != nil {
		return false, err
	}
	to := target
	if from != nil && from.Before(target) {
		if t := from.AddDate(0, 0, j.cfg.DaysChunk); t.Before(target) {
			to = t
		}
		if _, err := tx.Exec(ctx, `DELETE FROM check_rollup_days WHERE day >= $1::date AND day < $2::date`, *from, to); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, insertDays(`c.hour >= $1 AND c.hour < $2`), *from, to); err != nil {
			return false, err
		}
	}
	// Only forward: with the clock set back, the days there are stay complete.
	_, err = tx.Exec(ctx, `UPDATE rollup_state SET days_through = greatest(days_through, $1::date)`, to)
	return to.Before(target), err
}

// insertDays adds up the hours c that where selects into check_rollup_days. The days must have been deleted first, and where must select all of their
// hours.
func insertDays(where string) string {
	return `INSERT INTO check_rollup_days (monitor_id, day, in_maintenance, checks, successes, ms_sum, ms_count, ms_max,
		dns_ms_sum, connect_ms_sum, tls_ms_sum, wait_ms_sum, phase_count)
	SELECT c.monitor_id, (c.hour AT TIME ZONE 'UTC')::date, c.in_maintenance, sum(c.checks), sum(c.successes), sum(c.ms_sum), sum(c.ms_count), max(c.ms_max),
		sum(c.dns_ms_sum), sum(c.connect_ms_sum), sum(c.tls_ms_sum), sum(c.wait_ms_sum), sum(c.phase_count)
	FROM check_rollups c WHERE ` + where + ` GROUP BY 1, 2, 3`
}

// redoLate adds up again each monitor's hour, before done, that gained results with ids in (seen, maxID].
func redoLate(ctx context.Context, tx pgx.Tx, seen, maxID int64, done time.Time) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT monitor_id, date_trunc('hour', checked_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
		FROM check_results WHERE id > $1 AND id <= $2 AND checked_at < $3`, seen, maxID, done)
	if err != nil {
		return err
	}
	var monitors []uuid.UUID
	var hours []time.Time
	for rows.Next() {
		var m uuid.UUID
		var h time.Time
		if err := rows.Scan(&m, &h); err != nil {
			rows.Close()
			return err
		}
		monitors, hours = append(monitors, m), append(hours, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	return rebuild(ctx, tx, monitors, hours)
}

// backfill adds up again the most recent monitor-hours, up to BackfillBatch, within BackfillWindow that have no ms_hist, and reports whether it
// found a full batch. Hours whose results are gone (a monitor checked more often than once a minute keeps its totals longer) are left as they
// are: rebuilding them would lose their totals. Newest first, so each batch reads results from a few hours only.
func (j *Job) backfill(ctx context.Context, tx pgx.Tx) (full bool, err error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT c.monitor_id, c.hour FROM check_rollups c
		WHERE c.ms_hist IS NULL AND c.hour >= $1 AND `+hasResults+`
		ORDER BY c.hour DESC LIMIT $2`, j.cfg.Now().UTC().Add(-BackfillWindow).Truncate(time.Hour), j.cfg.BackfillBatch)
	if err != nil {
		return false, err
	}
	var monitors []uuid.UUID
	var hours []time.Time
	var m uuid.UUID
	var h time.Time
	if _, err := pgx.ForEachRow(rows, []any{&m, &h}, func() error {
		monitors, hours = append(monitors, m), append(hours, h)
		return nil
	}); err != nil {
		return false, err
	}
	return len(monitors) == j.cfg.BackfillBatch, rebuild(ctx, tx, monitors, hours)
}

// rebuild replaces each given monitor's hour of totals with a fresh one added up from its results, and the totals of the complete days they are in.
func rebuild(ctx context.Context, tx pgx.Tx, monitors []uuid.UUID, hours []time.Time) error {
	if len(monitors) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM check_rollups c USING unnest($1::uuid[], $2::timestamptz[]) AS x (monitor_id, hour)
		WHERE c.monitor_id = x.monitor_id AND c.hour = x.hour`, monitors, hours); err != nil {
		return err
	}
	from, to := hours[0], hours[0]
	for _, h := range hours {
		if h.Before(from) {
			from = h
		}
		if h.After(to) {
			to = h
		}
	}
	_, err := tx.Exec(ctx, `WITH wanted AS MATERIALIZED (SELECT * FROM unnest($3::uuid[], $4::timestamptz[]) AS x (monitor_id, hour)) `+insertTotals(
		`(r.monitor_id, date_trunc('hour', r.checked_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC') IN (SELECT * FROM wanted)`,
		// Whole days first, then the hours in them.
		`(p.monitor_id, p.day) IN (SELECT monitor_id, (hour AT TIME ZONE 'UTC')::date FROM wanted)
			AND (p.monitor_id, date_trunc('hour', t.checked_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC') IN (SELECT * FROM wanted)`),
		from, to.Add(time.Hour), monitors, hours)
	if err != nil {
		return err
	}
	// The complete days of those hours. A later day is added up when it is complete.
	const days = `SELECT DISTINCT x.monitor_id, (x.hour AT TIME ZONE 'UTC')::date AS day FROM unnest($1::uuid[], $2::timestamptz[]) AS x (monitor_id, hour)
		WHERE (x.hour AT TIME ZONE 'UTC')::date < (SELECT days_through FROM rollup_state)`
	if _, err := tx.Exec(ctx, `DELETE FROM check_rollup_days d USING (`+days+`) x WHERE d.monitor_id = x.monitor_id AND d.day = x.day`, monitors, hours); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH days AS MATERIALIZED (`+days+`) `+insertDays(`(c.monitor_id, c.hour) IN (
		SELECT monitor_id, (day + h * interval '1 hour') AT TIME ZONE 'UTC' FROM days, generate_series(0, 23) h)`), monitors, hours)
	return err
}
