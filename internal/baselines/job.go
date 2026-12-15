package baselines

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/metrics"
	"hawkeye/internal/plans"
	"hawkeye/internal/rollups"
)

// RelearnWindow is what a baseline learns from after Relearn: the last 4 days, so it is ready again (MinSpan, 3 days) at its next computation
// even with the hourly totals running an hour or so behind.
const RelearnWindow = 4 * 24 * time.Hour

// JobConfig tunes the baseline job. Zero values take the defaults.
type JobConfig struct {
	Interval time.Duration // how often to look for baselines to compute (default 10 minutes)
	Every    time.Duration // how often each baseline is computed again (default 6 hours)
	Batch    int           // the most monitors one step computes (default 200)
	Pause    time.Duration // between full batches (default 200 ms)
	Now      func() time.Time
}

func (c JobConfig) withDefaults() JobConfig {
	if c.Interval <= 0 {
		c.Interval = 10 * time.Minute
	}
	if c.Every <= 0 {
		c.Every = 6 * time.Hour
	}
	if c.Batch <= 0 {
		c.Batch = 200
	}
	if c.Pause <= 0 {
		c.Pause = 200 * time.Millisecond
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return c
}

// Job keeps monitor_baselines up to date for every website, API, TCP and multi-step monitor. A baseline is computed again Every, at once when the
// monitor's request changes, and never while frozen. Any number may run: computing a baseline twice gives the same row.
type Job struct {
	pool *pgxpool.Pool
	cfg  JobConfig
	m    *metrics.Metrics
	log  *slog.Logger
	rep  errtrack.Reporter
}

func NewJob(pool *pgxpool.Pool, cfg JobConfig, m *metrics.Metrics, log *slog.Logger) *Job {
	return &Job{pool: pool, cfg: cfg.withDefaults(), m: m, log: log, rep: errtrack.Noop{}}
}

// WithReporter sends unexpected errors to an error tracker.
func (j *Job) WithReporter(r errtrack.Reporter) *Job {
	j.rep = r
	return j
}

// Run steps until ctx is canceled.
func (j *Job) Run(ctx context.Context) {
	jobs.Loop{Name: "baselines", Interval: j.cfg.Interval, Jitter: 0.2, Busy: j.cfg.Pause, Log: j.log, Reporter: j.rep}.Run(ctx, func(ctx context.Context) (bool, error) {
		more, err := j.Step(ctx)
		if err != nil && ctx.Err() == nil {
			j.m.WorkerErrors.WithLabelValues("baseline").Inc()
		}
		return more, err
	})
}

// fingerprintSQL is what monitor m requests, hashed: its kind, method, URL, body, headers, port, locations and workflow steps. Secrets are left
// out: entering one again changes its ciphertext, not the request.
const fingerprintSQL = `md5(concat_ws(chr(31), m.kind, m.method, m.url, m.request_body, m.request_headers::text, m.tcp_port::text,
	array_to_string(ARRAY(SELECT unnest(m.regions) ORDER BY 1), ','),
	(SELECT string_agg(concat_ws(chr(30), s.method, s.url, s.body, s.headers::text), chr(29) ORDER BY s.position) FROM monitor_steps s WHERE s.monitor_id = m.id)))`

type due struct {
	monitor, org uuid.UUID
	fingerprint  string
	changed      bool       // it had a baseline for a different request
	learnFrom    *time.Time // the baseline's learn_from (now, when changed)
	from         time.Time  // the first hour to learn from
}

// Step computes up to Batch baselines that are due, and reports whether a full batch was found.
func (j *Job) Step(ctx context.Context) (more bool, err error) {
	through, err := rollups.Through(ctx, j.pool)
	if err != nil || through.IsZero() {
		return false, err // no hourly totals yet: nothing to learn from
	}
	now := j.cfg.Now().UTC()
	rows, err := j.pool.Query(ctx, `SELECT m.id, m.organization_id, m.fp, b.fingerprint, b.learn_from
		FROM (SELECT m.id, m.organization_id, `+fingerprintSQL+` AS fp FROM monitors m
			WHERE m.deleted_at IS NULL AND m.kind IN ('http', 'tcp', 'workflow')) m
		LEFT JOIN monitor_baselines b ON b.monitor_id = m.id
		WHERE b.monitor_id IS NULL OR b.fingerprint <> m.fp OR (b.status <> 'frozen' AND b.computed_at <= $1)
		ORDER BY b.computed_at NULLS FIRST LIMIT $2`, now.Add(-j.cfg.Every), j.cfg.Batch)
	if err != nil {
		return false, err
	}
	var list []due
	var orgs []uuid.UUID
	for rows.Next() {
		var d due
		var old *string
		if err := rows.Scan(&d.monitor, &d.org, &d.fingerprint, &old, &d.learnFrom); err != nil {
			rows.Close()
			return false, err
		}
		if old != nil && *old != d.fingerprint {
			d.changed, d.learnFrom = true, &now
		}
		list, orgs = append(list, d), append(orgs, d.org)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(list) == 0 {
		return false, err
	}

	ps, err := plans.EffectivePlans(ctx, j.pool, orgs)
	if err != nil {
		return false, err
	}
	ids := make([]uuid.UUID, len(list))
	earliest := through
	for i := range list {
		d := &list[i]
		ids[i] = d.monitor
		d.from = through.Add(-min(Window, time.Duration(ps[d.org].HistoryRetentionDays)*24*time.Hour))
		if d.learnFrom != nil {
			// Whole hours from learn_from on: an hour it falls inside mixes the old request with the new.
			lf := d.learnFrom.UTC()
			if t := lf.Truncate(time.Hour); !t.Equal(lf) {
				lf = t.Add(time.Hour)
			}
			if lf.After(d.from) {
				d.from = lf
			}
		}
		if d.from.Before(earliest) {
			earliest = d.from
		}
	}

	hours := map[uuid.UUID][]Hour{}
	rows, err = j.pool.Query(ctx, `SELECT monitor_id, hour, ms_hist FROM check_rollups
		WHERE monitor_id = ANY($1) AND hour >= $2 AND hour < $3 AND NOT in_maintenance AND ms_hist IS NOT NULL`, ids, earliest, through)
	if err != nil {
		return false, err
	}
	var id uuid.UUID
	var h Hour
	if _, err := pgx.ForEachRow(rows, []any{&id, &h.At, &h.Hist}, func() error {
		hours[id] = append(hours[id], h)
		return nil
	}); err != nil {
		return false, err
	}

	for _, d := range list {
		var use []Hour
		for _, h := range hours[d.monitor] {
			if !h.At.Before(d.from) {
				use = append(use, h)
			}
		}
		if err := j.store(ctx, d, Learn(use), through, now); err != nil {
			return false, err
		}
	}
	if err := j.count(ctx); err != nil {
		return false, err
	}
	return len(list) == j.cfg.Batch, nil
}

// store writes a computed baseline. A baseline frozen since it was picked stays as it is, unless the monitor's request changed.
func (j *Job) store(ctx context.Context, d due, p Profile, through, now time.Time) error {
	status := "learning"
	if Ready(p, through) {
		status = "ready"
	}
	var p50, p90, limit []int
	var first *time.Time
	if p.Checks > 0 {
		p50, p90, limit, first = p.P50[:], p.P90[:], p.Limit[:], &p.First
	}
	_, err := j.pool.Exec(ctx, `INSERT INTO monitor_baselines AS b (monitor_id, status, computed_at, fingerprint, learn_from, window_from, checks, p50_ms, p90_ms, limit_ms)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (monitor_id) DO UPDATE SET status = EXCLUDED.status, computed_at = EXCLUDED.computed_at, fingerprint = EXCLUDED.fingerprint,
			learn_from = EXCLUDED.learn_from, window_from = EXCLUDED.window_from, checks = EXCLUDED.checks,
			p50_ms = EXCLUDED.p50_ms, p90_ms = EXCLUDED.p90_ms, limit_ms = EXCLUDED.limit_ms
		WHERE b.status <> 'frozen' OR b.fingerprint <> EXCLUDED.fingerprint`,
		d.monitor, status, now, d.fingerprint, d.learnFrom, first, p.Checks, p50, p90, limit)
	if err != nil {
		return err
	}
	if d.changed {
		j.log.Info("monitor request changed: baseline learning again", "monitor_id", d.monitor)
	}
	return nil
}

// count updates the baselines gauge.
func (j *Job) count(ctx context.Context) error {
	rows, err := j.pool.Query(ctx, `SELECT s, count(b.monitor_id) FROM unnest(ARRAY['learning', 'ready', 'frozen']) s
		LEFT JOIN monitor_baselines b ON b.status = s GROUP BY s`)
	if err != nil {
		return err
	}
	var s string
	var n int
	_, err = pgx.ForEachRow(rows, []any{&s, &n}, func() error {
		j.m.Baselines.WithLabelValues(s).Set(float64(n))
		return nil
	})
	return err
}

// Execer is satisfied by *pgxpool.Pool and pgx.Tx.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Freeze stops a ready baseline from learning, while a "slower than usual" slowdown is open: learning the slow responses would make them usual. It
// reports whether the baseline was ready.
func Freeze(ctx context.Context, db Execer, monitorID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE monitor_baselines SET status = 'frozen' WHERE monitor_id = $1 AND status = 'ready'`, monitorID)
	return tag.RowsAffected() == 1, err
}

// Unfreeze lets a frozen baseline learn again, when its slowdown ends with responses back to normal. It keeps its values and is computed again at
// the job's next step.
func Unfreeze(ctx context.Context, db Execer, monitorID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE monitor_baselines SET status = 'ready', computed_at = 'epoch' WHERE monitor_id = $1 AND status = 'frozen'`, monitorID)
	return err
}

// Relearn starts a baseline again from the last RelearnWindow before at, when responses have stayed slower than usual so long that they are the
// new normal. It is learning (cannot alert) until the job's next step computes it.
func Relearn(ctx context.Context, db Execer, monitorID uuid.UUID, at time.Time) error {
	_, err := db.Exec(ctx, `UPDATE monitor_baselines SET status = 'learning', learn_from = $2, computed_at = 'epoch' WHERE monitor_id = $1`,
		monitorID, at.Add(-RelearnWindow))
	return err
}

// Querier is satisfied by *pgxpool.Pool and pgx.Tx.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// NewNormalAfter is how long a "slower than usual" slowdown stays open before its responses are taken as the new normal: it closes and the
// baseline learns again (Relearn).
const NewNormalAfter = 7 * 24 * time.Hour

// Recent is the usual range (p50 and p90) of the monitor's successful response times in the hours from from to to, outside maintenance, read
// from the hourly histograms: what a slowdown that became the new normal now treats as usual. ok is false when those hours have none.
func Recent(ctx context.Context, db Querier, monitorID uuid.UUID, from, to time.Time) (p50, p90 int, ok bool, err error) {
	rows, err := db.Query(ctx, `SELECT ms_hist FROM check_rollups
		WHERE monitor_id = $1 AND hour >= $2 AND hour < $3 AND NOT in_maintenance AND ms_hist IS NOT NULL`, monitorID, from, to)
	if err != nil {
		return 0, 0, false, err
	}
	var h Hist
	var counts []int32
	if _, err := pgx.ForEachRow(rows, []any{&counts}, func() error {
		h.Add(counts)
		return nil
	}); err != nil {
		return 0, 0, false, err
	}
	if h.Total() == 0 {
		return 0, 0, false, nil
	}
	return h.Quantile(0.5), h.Quantile(0.9), true, nil
}

// Baseline is a monitor's stored baseline.
type Baseline struct {
	Status          string // learning, ready or frozen
	ComputedAt      time.Time
	LearnFrom       *time.Time
	WindowFrom      *time.Time
	Checks          int
	P50, P90, Limit []int // 24 values each (index: UTC hour of the day), nil while there is nothing to learn from
}

// ErrNone is returned by Get for a monitor without a baseline (a DNS monitor or heartbeat, or one the job hasn't reached yet).
var ErrNone = errors.New("no baseline")

// DB is satisfied by *pgxpool.Pool and pgx.Tx.
type DB interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Get returns a monitor's baseline.
func Get(ctx context.Context, db DB, monitorID uuid.UUID) (Baseline, error) {
	var b Baseline
	err := db.QueryRow(ctx, `SELECT status, computed_at, learn_from, window_from, checks, p50_ms, p90_ms, limit_ms FROM monitor_baselines WHERE monitor_id = $1`,
		monitorID).Scan(&b.Status, &b.ComputedAt, &b.LearnFrom, &b.WindowFrom, &b.Checks, &b.P50, &b.P90, &b.Limit)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ErrNone
	}
	return b, err
}
