// Package slowshadow is shadow mode for "slower than usual" alerts (docs/plan-anomaly-baselines.md, step 3). It replays each new check result
// against the monitor's response-time baseline exactly as the alerts will: checks.ApplySpeed with the hour's limit and baselines.SlowChecks,
// per location, with the same majority of locations. It records the slowdowns that would have opened in slowdown_shadows, and freezes, unfreezes
// and relearns baselines as the alerts will. Nobody is alerted. The staff page reads the results to decide whether the alerts are quiet enough to
// release.
//
// It replays results after they are recorded, instead of in results.Store, so trying it never adds work to recording a check. The whole package is
// removed when shadow mode ends.
package slowshadow

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/baselines"
	"hawkeye/internal/checks"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/metrics"
	"hawkeye/internal/plans"
	"hawkeye/internal/regions"
)

const (
	// NewNormalAfter is how long a slowdown stays open before responses are taken as the new normal, as for the alerts.
	NewNormalAfter = baselines.NewNormalAfter
	// Keep is how long ended shadow slowdowns are kept.
	Keep = 30 * 24 * time.Hour
)

// Config tunes the job. Zero values take the defaults.
type Config struct {
	Interval time.Duration // how often to look for new results (default 1 minute)
	Batch    int64         // the most result ids one step reads (default 20,000)
	Pause    time.Duration // between full batches while catching up (default 200 ms)
	Regions  regions.Set   // the installation's regions (default: one primary region)
	Now      func() time.Time
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = time.Minute
	}
	if c.Batch <= 0 {
		c.Batch = 20000
	}
	if c.Pause <= 0 {
		c.Pause = 200 * time.Millisecond
	}
	if len(c.Regions.List()) == 0 {
		c.Regions = regions.Default()
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return c
}

// Job replays results. Any number may run: each step locks slowdown_shadow_state, so they take turns.
type Job struct {
	pool *pgxpool.Pool
	cfg  Config
	m    *metrics.Metrics
	log  *slog.Logger
	rep  errtrack.Reporter
}

func New(pool *pgxpool.Pool, cfg Config, m *metrics.Metrics, log *slog.Logger) *Job {
	return &Job{pool: pool, cfg: cfg.withDefaults(), m: m, log: log, rep: errtrack.Noop{}}
}

// WithReporter sends unexpected errors to an error tracker.
func (j *Job) WithReporter(r errtrack.Reporter) *Job {
	j.rep = r
	return j
}

// Run steps until ctx is canceled.
func (j *Job) Run(ctx context.Context) {
	jobs.Loop{Name: "slowdown shadow", Interval: j.cfg.Interval, Busy: j.cfg.Pause, Log: j.log, Reporter: j.rep}.Run(ctx, func(ctx context.Context) (bool, error) {
		more, err := j.Step(ctx)
		if err != nil && ctx.Err() == nil {
			j.m.WorkerErrors.WithLabelValues("shadow").Inc()
		}
		return more, err
	})
}

type key struct {
	monitor uuid.UUID
	region  string
}

type shadow struct {
	id      uuid.UUID
	started time.Time
	peak    int
	moved   bool // peak changed
}

// monitor is what replaying a monitor's results needs.
type monitor struct {
	effective       []string
	limit, p50, p90 []int
	open            *shadow
	relearned       bool
}

// result is one successful check outside maintenance.
type result struct {
	monitor uuid.UUID
	region  string
	at      time.Time
	ms      int
}

// Step replays up to Batch result ids in one transaction and reports whether more are waiting. The first step only notes where to start.
func (j *Job) Step(ctx context.Context) (more bool, err error) {
	events := map[string]int{}
	err = pgx.BeginFunc(ctx, j.pool, func(tx pgx.Tx) error {
		var last *int64
		if err := tx.QueryRow(ctx, `SELECT last_id FROM slowdown_shadow_state FOR UPDATE`).Scan(&last); err != nil {
			return err
		}
		var maxID int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM check_results`).Scan(&maxID); err != nil {
			return err
		}
		now := j.cfg.Now().UTC()
		if last == nil {
			_, err := tx.Exec(ctx, `UPDATE slowdown_shadow_state SET last_id = $1, started_at = $2`, maxID, now)
			return err
		}
		if err := j.sweep(ctx, tx, now, events); err != nil {
			return err
		}
		hi := min(*last+j.cfg.Batch, maxID)
		if hi <= *last {
			return nil
		}
		if err := j.replay(ctx, tx, *last, hi, events); err != nil {
			return err
		}
		more = hi < maxID
		_, err := tx.Exec(ctx, `UPDATE slowdown_shadow_state SET last_id = $1`, hi)
		return err
	})
	if err != nil {
		return false, err
	}
	for e, n := range events {
		j.m.ShadowSlowdowns.WithLabelValues(e).Add(float64(n))
	}
	return more, nil
}

// sweep ends the open shadow slowdowns of monitors that were deleted, whose baseline is learning again (their request changed) or that now have
// "slower than usual" alerts on (the alerts own their baseline from then: shadow mode leaves it alone), forgets their streaks, and deletes shadow slowdowns that ended more than Keep ago, in a bounded batch.
func (j *Job) sweep(ctx context.Context, tx pgx.Tx, now time.Time, events map[string]int) error {
	rows, err := tx.Query(ctx, `UPDATE slowdown_shadows s SET status = 'resolved', resolved_at = GREATEST(s.started_at, $1), ended_reason = 'stopped'
		WHERE s.status = 'open' AND NOT EXISTS (SELECT 1 FROM monitors m JOIN monitor_baselines b ON b.monitor_id = m.id
			WHERE m.id = s.monitor_id AND m.deleted_at IS NULL AND NOT m.slow_usual AND b.status IN ('ready', 'frozen'))
		RETURNING s.monitor_id`, now)
	if err != nil {
		return err
	}
	stopped, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	if len(stopped) > 0 {
		events["stopped"] += len(stopped)
		// A baseline shadow mode froze is unfrozen when its monitor now has the alerts on and no alert slowdown of theirs is open: the baseline
		// job never computes a frozen baseline, so it would otherwise go stale for good.
		if _, err := tx.Exec(ctx, `UPDATE monitor_baselines b SET status = 'ready', computed_at = 'epoch'
			WHERE b.monitor_id = ANY($1) AND b.status = 'frozen'
				AND EXISTS (SELECT 1 FROM monitors m WHERE m.id = b.monitor_id AND m.slow_usual)
				AND NOT EXISTS (SELECT 1 FROM slowdowns sd WHERE sd.monitor_id = b.monitor_id AND sd.status = 'open')`, stopped); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM slowdown_shadow_speed WHERE monitor_id = ANY($1)`, stopped); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `DELETE FROM slowdown_shadows WHERE id IN (SELECT id FROM slowdown_shadows WHERE status = 'resolved' AND resolved_at < $1 LIMIT 1000)`,
		now.Add(-Keep))
	return err
}

// replay applies the results with ids in (lo, hi].
func (j *Job) replay(ctx context.Context, tx pgx.Tx, lo, hi int64, events map[string]int) error {
	// The same results the alerts will use: successful, with a response time, not a re-check (an extra sample, not one more interval), and not
	// during maintenance.
	rows, err := tx.Query(ctx, `SELECT monitor_id, region, finished_at, response_time_ms FROM check_results
		WHERE id > $1 AND id <= $2 AND success AND NOT recheck AND NOT in_maintenance AND response_time_ms IS NOT NULL ORDER BY id`, lo, hi)
	if err != nil {
		return err
	}
	var results []result
	var r result
	if _, err := pgx.ForEachRow(rows, []any{&r.monitor, &r.region, &r.at, &r.ms}, func() error {
		results = append(results, r)
		return nil
	}); err != nil || len(results) == 0 {
		return err
	}
	ids := make([]uuid.UUID, 0, len(results))
	for _, r := range results {
		ids = append(ids, r.monitor)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	ids = slices.Compact(ids)

	mons, states, err := j.load(ctx, tx, ids)
	if err != nil {
		return err
	}
	dirty := map[key]bool{}
	var reset []uuid.UUID
	for _, r := range results {
		m := mons[r.monitor]
		if m == nil || m.relearned || !slices.Contains(m.effective, r.region) {
			continue // no usable baseline, or a location the monitor no longer uses
		}
		if m.open != nil && r.at.Sub(m.open.started) >= NewNormalAfter && r.ms > m.limit[r.at.UTC().Hour()] {
			// Still slower after a week (a quicker response is a recovery under way): that is the new normal. The baseline learns the last few days, and the streaks start over.
			if err := end(ctx, tx, m.open, r.at, "new_normal"); err != nil {
				return err
			}
			if err := baselines.Relearn(ctx, tx, r.monitor, r.at); err != nil {
				return err
			}
			events["new_normal"]++
			m.open, m.relearned = nil, true
			reset = append(reset, r.monitor)
			for _, reg := range m.effective {
				delete(states, key{r.monitor, reg})
				delete(dirty, key{r.monitor, reg})
			}
			continue
		}
		limit := m.limit[r.at.UTC().Hour()]
		k := key{r.monitor, r.region}
		states[k], _ = checks.ApplySpeed(states[k], r.ms, limit, baselines.SlowChecks)
		dirty[k] = true
		if m.open != nil && r.ms > limit && r.ms > m.open.peak {
			m.open.peak, m.open.moved = r.ms, true
		}
		slow := 0
		for _, reg := range m.effective {
			if states[key{r.monitor, reg}].Slow {
				slow++
			}
		}
		switch slowNow := slow >= regions.Quorum(len(m.effective)); {
		case slowNow && m.open == nil:
			h := r.at.UTC().Hour()
			s := &shadow{started: r.at, peak: r.ms}
			if err := tx.QueryRow(ctx, `INSERT INTO slowdown_shadows (monitor_id, started_at, limit_ms, usual_p50_ms, usual_p90_ms, peak_ms)
				VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, r.monitor, r.at, limit, m.p50[h], m.p90[h], r.ms).Scan(&s.id); err != nil {
				return err
			}
			if _, err := baselines.Freeze(ctx, tx, r.monitor); err != nil {
				return err
			}
			events["opened"]++
			m.open = s
		case !slowNow && m.open != nil:
			if err := end(ctx, tx, m.open, r.at, "recovered"); err != nil {
				return err
			}
			if err := baselines.Unfreeze(ctx, tx, r.monitor); err != nil {
				return err
			}
			events["recovered"]++
			m.open = nil
		}
	}

	for _, m := range mons {
		if m.open != nil && m.open.moved {
			if _, err := tx.Exec(ctx, `UPDATE slowdown_shadows SET peak_ms = $2 WHERE id = $1`, m.open.id, m.open.peak); err != nil {
				return err
			}
		}
	}
	if len(reset) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM slowdown_shadow_speed WHERE monitor_id = ANY($1)`, reset); err != nil {
			return err
		}
	}
	return save(ctx, tx, states, dirty)
}

// load reads the monitors with a usable baseline and without "slower than usual" alerts on, their effective locations, open shadow slowdowns and streaks.
func (j *Job) load(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]*monitor, map[key]checks.SlowState, error) {
	rows, err := tx.Query(ctx, `SELECT m.id, m.organization_id, m.regions, b.limit_ms, b.p50_ms, b.p90_ms
		FROM monitors m JOIN monitor_baselines b ON b.monitor_id = m.id
		WHERE m.id = ANY($1) AND m.deleted_at IS NULL AND NOT m.slow_usual AND b.status IN ('ready', 'frozen')`, ids)
	if err != nil {
		return nil, nil, err
	}
	mons := map[uuid.UUID]*monitor{}
	chosen := map[uuid.UUID][]string{}
	org := map[uuid.UUID]uuid.UUID{}
	var orgs []uuid.UUID
	var id, o uuid.UUID
	var regs []string
	var limit, p50, p90 []int
	if _, err := pgx.ForEachRow(rows, []any{&id, &o, &regs, &limit, &p50, &p90}, func() error {
		mons[id] = &monitor{limit: limit, p50: p50, p90: p90}
		chosen[id], org[id], orgs = regs, o, append(orgs, o)
		return nil
	}); err != nil {
		return nil, nil, err
	}
	ps, err := plans.EffectivePlans(ctx, tx, orgs)
	if err != nil {
		return nil, nil, err
	}
	for id, m := range mons {
		m.effective = j.cfg.Regions.Effective(chosen[id], max(1, ps[org[id]].MaxRegions))
	}

	rows, err = tx.Query(ctx, `SELECT id, monitor_id, started_at, peak_ms FROM slowdown_shadows WHERE status = 'open' AND monitor_id = ANY($1)`, ids)
	if err != nil {
		return nil, nil, err
	}
	var s shadow
	if _, err := pgx.ForEachRow(rows, []any{&s.id, &id, &s.started, &s.peak}, func() error {
		if m := mons[id]; m != nil {
			open := s
			m.open = &open
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}

	states := map[key]checks.SlowState{}
	rows, err = tx.Query(ctx, `SELECT monitor_id, region, slow, slow_streak, normal_streak FROM slowdown_shadow_speed WHERE monitor_id = ANY($1)`, ids)
	if err != nil {
		return nil, nil, err
	}
	var reg string
	var st checks.SlowState
	_, err = pgx.ForEachRow(rows, []any{&id, &reg, &st.Slow, &st.SlowStreak, &st.NormalStreak}, func() error {
		states[key{id, reg}] = st
		return nil
	})
	return mons, states, err
}

// end closes a shadow slowdown.
func end(ctx context.Context, tx pgx.Tx, s *shadow, at time.Time, reason string) error {
	_, err := tx.Exec(ctx, `UPDATE slowdown_shadows SET status = 'resolved', resolved_at = GREATEST(started_at, $2), ended_reason = $3, peak_ms = $4
		WHERE id = $1`, s.id, at, reason, s.peak)
	return err
}

// save writes the streaks that changed.
func save(ctx context.Context, tx pgx.Tx, states map[key]checks.SlowState, dirty map[key]bool) error {
	if len(dirty) == 0 {
		return nil
	}
	var ids []uuid.UUID
	var regs []string
	var slow []bool
	var slowStreak, normalStreak []int
	for k := range dirty {
		st := states[k]
		ids, regs, slow = append(ids, k.monitor), append(regs, k.region), append(slow, st.Slow)
		slowStreak, normalStreak = append(slowStreak, st.SlowStreak), append(normalStreak, st.NormalStreak)
	}
	_, err := tx.Exec(ctx, `INSERT INTO slowdown_shadow_speed (monitor_id, region, slow, slow_streak, normal_streak)
		SELECT * FROM unnest($1::uuid[], $2::text[], $3::boolean[], $4::integer[], $5::integer[])
		ON CONFLICT (monitor_id, region) DO UPDATE SET slow = EXCLUDED.slow, slow_streak = EXCLUDED.slow_streak, normal_streak = EXCLUDED.normal_streak`,
		ids, regs, slow, slowStreak, normalStreak)
	return err
}
