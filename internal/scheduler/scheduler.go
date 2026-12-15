// Package scheduler decides which monitors are due and enqueues durable check jobs for them.
// It never performs checks itself and is independent of the HTTP API.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/errtrack"
	"hawkeye/internal/incidents"
	"hawkeye/internal/jobs"
	"hawkeye/internal/metrics"
	"hawkeye/internal/plans"
	"hawkeye/internal/regions"
)

type Config struct {
	Interval      time.Duration // how often to look for due monitors
	Batch         int           // max monitors scheduled per tick
	MaxQueueDepth int           // stop scheduling while this many jobs are outstanding
	JitterFrac    float64       // next check is spread over up to this fraction of the interval...
	MaxJitter     time.Duration // ...capped at this duration
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = time.Second
	}
	if c.Batch <= 0 {
		c.Batch = 200
	}
	if c.MaxQueueDepth <= 0 {
		c.MaxQueueDepth = 1000
	}
	if c.JitterFrac <= 0 {
		c.JitterFrac = 0.1
	}
	if c.MaxJitter <= 0 {
		c.MaxJitter = 30 * time.Second
	}
	return c
}

type Scheduler struct {
	pool *pgxpool.Pool
	cfg  Config
	m    *metrics.Metrics
	log  *slog.Logger
	rnd  func() float64 // [0,1); replaceable in tests
	rep  errtrack.Reporter
	regs regions.Set
}

func New(pool *pgxpool.Pool, cfg Config, m *metrics.Metrics, log *slog.Logger) *Scheduler {
	return &Scheduler{pool: pool, cfg: cfg.withDefaults(), m: m, log: log, rnd: rand.Float64, rep: errtrack.Noop{}, regs: regions.Default()}
}

// WithRegions sets the installation's regions (the default is a single "primary" region). A monitor gets one job per region it runs in.
func (s *Scheduler) WithRegions(r regions.Set) *Scheduler {
	s.regs = r
	return s
}

// WithReporter sends unexpected scheduler errors to an error tracker.
func (s *Scheduler) WithReporter(r errtrack.Reporter) *Scheduler {
	s.rep = r
	return s
}

// Stats summarizes one tick.
type Stats struct {
	Scheduled, Skipped, Missed int
	Backpressure               bool
}

// Run ticks until ctx is canceled. Any number of schedulers may run concurrently.
func (s *Scheduler) Run(ctx context.Context) {
	jobs.Loop{Name: "scheduler", Interval: s.cfg.Interval, Log: s.log, Reporter: s.rep}.Every(ctx, func(ctx context.Context) error {
		_, err := s.Tick(ctx)
		if err != nil && ctx.Err() == nil {
			s.m.WorkerErrors.WithLabelValues("schedule").Inc()
		}
		return err
	})
}

type dueMonitor struct {
	id       uuid.UUID
	orgID    uuid.UUID
	interval int
	dueAt    time.Time
	chosen   []string
}

// Tick enqueues jobs for due monitors in one transaction. Monitors are locked with SKIP LOCKED, so
// concurrent schedulers take disjoint sets, and the UNIQUE(monitor_id, region) constraint on jobs guarantees
// a monitor never has two outstanding jobs for one region.
func (s *Scheduler) Tick(ctx context.Context) (Stats, error) {
	// A failure here must not stop every other monitor from being checked: the TCP monitors it should have paused are still refused by runcheck.
	if err := s.syncPlanPauses(ctx); err != nil && ctx.Err() == nil {
		s.log.Error("plan pauses", "err", err)
		s.rep.Capture(ctx, fmt.Errorf("plan pauses: %w", err), map[string]string{"job": "scheduler"})
	}
	var st Stats
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
			return err
		}
		// Backpressure is per region, so a region whose workers are down (its queue only grows) cannot stop the others from being checked.
		depth := map[string]int{}
		drows, err := tx.Query(ctx, `SELECT region, count(*) FROM check_jobs GROUP BY region`)
		if err != nil {
			return err
		}
		for drows.Next() {
			var region string
			var n int
			if err := drows.Scan(&region, &n); err != nil {
				drows.Close()
				return err
			}
			depth[region] = n
		}
		drows.Close()
		if err := drows.Err(); err != nil {
			return err
		}
		capacity := s.cfg.MaxQueueDepth * len(s.regs.List())
		for _, r := range s.regs.List() {
			capacity -= depth[r.Code]
		}
		if capacity <= 0 {
			st.Backpressure = true
			return nil
		}

		// Heartbeat monitors are never checked: their jobs ping them (internal/heartbeats).
		rows, err := tx.Query(ctx, `SELECT id, organization_id, check_interval_seconds, next_check_at, regions FROM monitors
			WHERE enabled AND NOT plan_paused AND deleted_at IS NULL AND next_check_at <= now() AND kind <> 'heartbeat'
			ORDER BY next_check_at
			FOR UPDATE SKIP LOCKED
			LIMIT $1`, min(s.cfg.Batch, capacity))
		if err != nil {
			return err
		}
		var due []dueMonitor
		for rows.Next() {
			var d dueMonitor
			if err := rows.Scan(&d.id, &d.orgID, &d.interval, &d.dueAt, &d.chosen); err != nil {
				rows.Close()
				return err
			}
			due = append(due, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		if len(due) == 0 {
			return nil
		}
		// The whole batch is written with a fixed number of statements, however many monitors and regions it holds: one round trip per job
		// made a full batch hundreds of statements long, all while holding the monitors' locks.
		ids := make([]uuid.UUID, len(due))
		orgs := make([]uuid.UUID, 0, len(due))
		seenOrg := map[uuid.UUID]bool{}
		for i, d := range due {
			ids[i] = d.id
			if !seenOrg[d.orgID] {
				seenOrg[d.orgID] = true
				orgs = append(orgs, d.orgID)
			}
		}
		planFor, err := plans.EffectivePlans(ctx, tx, orgs)
		if err != nil {
			return fmt.Errorf("plans: %w", err)
		}
		// A monitor has at most one outstanding job per region: its previous check may still be queued or running. Only a scheduler adds
		// jobs, and no other scheduler can take these monitors while this transaction holds them, so none can appear before the insert below.
		outstanding, err := outstandingJobs(ctx, tx, ids)
		if err != nil {
			return err
		}

		var jobMonitors []uuid.UUID
		var jobRegions []string
		nextAt := make([]time.Time, len(due))
		for i, d := range due {
			p := planFor[d.orgID]
			// The plan, not the stored value, has the last word on how often a monitor may run.
			eff := time.Duration(max(d.interval, p.MinimumCheckIntervalSeconds)) * time.Second
			if now.Sub(d.dueAt) > eff {
				st.Missed++
			}
			// Jitter spreads monitors that were created or restarted together.
			jitter := time.Duration(s.rnd() * float64(min(time.Duration(float64(eff)*s.cfg.JitterFrac), s.cfg.MaxJitter)))
			for _, region := range s.regs.Effective(d.chosen, p.MaxRegions) {
				switch {
				case outstanding[jobKey{d.id, region}]:
					st.Skipped++ // previous check still queued or running
				case depth[region] >= s.cfg.MaxQueueDepth:
					st.Skipped++ // that region is backed up; try again next interval
				default:
					jobMonitors, jobRegions = append(jobMonitors, d.id), append(jobRegions, region)
					depth[region]++
				}
			}
			// Next run is measured from now, not from the old due time: after an outage of the scheduler
			// there is no backlog of catch-up checks.
			nextAt[i] = now.Add(eff + jitter)
		}

		if len(jobMonitors) > 0 {
			tag, err := tx.Exec(ctx, `INSERT INTO check_jobs (monitor_id, region) SELECT * FROM unnest($1::uuid[], $2::text[])
				ON CONFLICT (monitor_id, region) DO NOTHING`, jobMonitors, jobRegions)
			if err != nil {
				return err
			}
			// Every job was checked above, so all are new; a conflict is counted as skipped all the same rather than assumed impossible.
			st.Scheduled += int(tag.RowsAffected())
			st.Skipped += len(jobMonitors) - int(tag.RowsAffected())
		}
		_, err = tx.Exec(ctx, `UPDATE monitors m SET next_check_at = v.next_check_at FROM unnest($1::uuid[], $2::timestamptz[]) AS v(id, next_check_at)
			WHERE m.id = v.id`, ids, nextAt)
		return err
	})
	if err != nil {
		return Stats{}, err
	}
	s.m.Scheduled.Add(float64(st.Scheduled))
	s.m.Skipped.Add(float64(st.Skipped))
	s.m.Missed.Add(float64(st.Missed))
	if st.Backpressure {
		s.m.Backpressure.Inc()
	}
	return st, nil
}

type jobKey struct {
	monitor uuid.UUID
	region  string
}

// outstandingJobs is the set of jobs already queued or running for the given monitors.
func outstandingJobs(ctx context.Context, tx pgx.Tx, monitors []uuid.UUID) (map[jobKey]bool, error) {
	rows, err := tx.Query(ctx, `SELECT monitor_id, region FROM check_jobs WHERE monitor_id = ANY($1)`, monitors)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[jobKey]bool{}
	for rows.Next() {
		var k jobKey
		if err := rows.Scan(&k.monitor, &k.region); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

// syncPlanPauses pauses the TCP monitors of organizations whose effective plan no longer includes TCP monitors, and resumes them once it does
// again (plan_paused; enabled, the customer's own pause, is never touched). The effective plan is plans.TCPEnabledSQL, as in runcheck.Run.
// A monitor it pauses starts afresh: its status goes back to unknown and its streaks (overall and per region, slow-response ones too) are
// cleared, so after an upgrade a target that is still down opens a new incident and is alerted. Its open slowdown ends quietly and its open
// incident is resolved in the same transaction (incidents.Engine.StoppedForPlan). At most three statements whatever the number of monitors. Monitors another transaction holds (a check
// being recorded, another scheduler) are left for the next tick.
func (s *Scheduler) syncPlanPauses(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The flag is out of date when it equals the plan's tcp_enabled: paused on a plan with TCP, or running on one without.
		rows, err := tx.Query(ctx, `WITH stale AS (
				SELECT m.id FROM monitors m
				WHERE m.kind = 'tcp' AND m.deleted_at IS NULL AND m.plan_paused = `+plans.TCPEnabledSQL("m.organization_id", "$1", "$2")+`
				FOR NO KEY UPDATE OF m SKIP LOCKED),
			flipped AS (
				UPDATE monitors m SET plan_paused = NOT m.plan_paused,
					current_status = CASE WHEN m.plan_paused THEN m.current_status ELSE 'unknown' END,
					consecutive_failures = CASE WHEN m.plan_paused THEN m.consecutive_failures ELSE 0 END,
					consecutive_successes = CASE WHEN m.plan_paused THEN m.consecutive_successes ELSE 0 END,
					slow_streak = CASE WHEN m.plan_paused THEN m.slow_streak ELSE 0 END,
					normal_streak = CASE WHEN m.plan_paused THEN m.normal_streak ELSE 0 END
				FROM stale WHERE m.id = stale.id
				RETURNING m.id, m.plan_paused),
			cleared AS (DELETE FROM monitor_region_state WHERE monitor_id IN (SELECT id FROM flipped WHERE plan_paused)),
			-- An open slowdown ends quietly, as when the customer pauses the monitor (monitors.resetSpeed): no alert is sent.
			ended AS (UPDATE slowdowns SET status = 'resolved', resolved_at = GREATEST(started_at, now())
				WHERE status = 'open' AND monitor_id IN (SELECT id FROM flipped WHERE plan_paused)),
			-- and a baseline a "slower than usual" slowdown froze learns again (baselines.Unfreeze).
			unfrozen AS (UPDATE monitor_baselines SET status = 'ready', computed_at = 'epoch'
				WHERE status = 'frozen' AND monitor_id IN (SELECT id FROM flipped WHERE plan_paused))
			SELECT id FROM flipped WHERE plan_paused`, plans.PaidAccessStatuses(), plans.FreeCode)
		if err != nil {
			return err
		}
		paused, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		return incidents.Engine{}.StoppedForPlan(ctx, tx, paused)
	})
}

// Lag returns how overdue the most overdue monitor that is being checked is (0 when none is overdue).
func Lag(ctx context.Context, db plans.DB) (time.Duration, error) {
	var secs float64
	err := db.QueryRow(ctx, `SELECT COALESCE(EXTRACT(EPOCH FROM now() - min(next_check_at)), 0)::float8
		FROM monitors WHERE enabled AND NOT plan_paused AND deleted_at IS NULL AND next_check_at <= now() AND kind <> 'heartbeat'`).Scan(&secs)
	return time.Duration(secs * float64(time.Second)), err
}
