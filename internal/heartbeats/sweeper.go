package heartbeats

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/cronschedule"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/results"
)

const (
	// IntakeBeat is how often each API process records that pings can reach HawkEye.
	IntakeBeat = 15 * time.Second
	// IntakeGap is how long without that record counts as HawkEye having been unable to receive pings.
	IntakeGap = 90 * time.Second
)

// MarkIntake records that this process can receive pings. When the previous record is older than IntakeGap, pings may have been lost in between,
// and the end of that gap is recorded too (see Sweeper).
func MarkIntake(ctx context.Context, db interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}) error {
	_, err := db.Exec(ctx, `UPDATE ping_intake SET
		gap_ended_at = CASE WHEN seen_at < now() - make_interval(secs => $1) THEN now() ELSE gap_ended_at END,
		seen_at = GREATEST(seen_at, now())`, IntakeGap.Seconds())
	return err
}

// RunIntake calls MarkIntake every IntakeBeat until ctx is canceled. The API processes, which receive the pings, run it.
func RunIntake(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) {
	// Expected: a missed mark only makes the sweeper hold back, and the next one, a beat later, makes up for it.
	jobs.Loop{Name: "heartbeat intake mark", Interval: IntakeBeat, Log: log, Expected: true}.Every(ctx, func(ctx context.Context) error {
		return MarkIntake(ctx, pool)
	})
}

// SweeperConfig tunes the Sweeper.
type SweeperConfig struct {
	Interval time.Duration // how often to look for overdue heartbeats (default 15 s)
	Batch    int           // at most this many per pass (default 200)
}

// Sweeper records a missed ping for every heartbeat monitor whose deadline has passed, which opens an incident and alerts like a failed website check.
//
// It never blames the customer for HawkEye's own downtime. While the API processes are not marking the intake it decides nothing, and a heartbeat
// whose last ping is older than the end of such a gap gets a full period (and its grace time) after the gap before it can be called missed: its ping
// may have been sent while HawkEye could not receive it.
type Sweeper struct {
	pool  *pgxpool.Pool
	store *results.Store
	cfg   SweeperConfig
	log   *slog.Logger
	rep   errtrack.Reporter
}

func NewSweeper(pool *pgxpool.Pool, store *results.Store, cfg SweeperConfig, log *slog.Logger) *Sweeper {
	if cfg.Interval <= 0 {
		cfg.Interval = 15 * time.Second
	}
	if cfg.Batch <= 0 {
		cfg.Batch = 200
	}
	return &Sweeper{pool: pool, store: store, cfg: cfg, log: log, rep: errtrack.Noop{}}
}

// WithReporter sends unexpected errors to an error tracker.
func (w *Sweeper) WithReporter(r errtrack.Reporter) *Sweeper {
	w.rep = r
	return w
}

// Run sweeps until ctx is canceled. Several sweepers may run at once: each takes the overdue monitors the others have not locked.
func (w *Sweeper) Run(ctx context.Context) {
	jobs.Loop{Name: "heartbeats", Interval: w.cfg.Interval, Log: w.log, Reporter: w.rep}.Every(ctx, func(ctx context.Context) error {
		_, err := w.Tick(ctx)
		return err
	})
}

// SweepStats summarizes one pass.
type SweepStats struct {
	Missed, TooLong, Postponed int
	IntakeDown                 bool // the API has not marked the intake recently, so nothing was decided
}

type overdue struct {
	id, orgID     uuid.UUID
	period, grace int
	schedule, tz  *string
	maxRun        *int
	started       *time.Time // the current run's start (/start); set, the deadline is when it must finish
	lastPing      *time.Time
	deadline      time.Time
}

// Tick handles the overdue heartbeats of one batch in one transaction.
func (w *Sweeper) Tick(ctx context.Context) (SweepStats, error) {
	var st SweepStats
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		var seen, gapEnded, now time.Time
		err := tx.QueryRow(ctx, `SELECT seen_at, gap_ended_at, now() FROM ping_intake`).Scan(&seen, &gapEnded, &now)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("ping_intake has no row")
		}
		if err != nil {
			return err
		}
		if now.Sub(seen) > IntakeGap {
			st.IntakeDown = true
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT id, organization_id, check_interval_seconds, heartbeat_grace_seconds, heartbeat_schedule, heartbeat_timezone,
				heartbeat_max_run_seconds, run_started_at, last_ping_at, ping_deadline FROM monitors
			WHERE kind = 'heartbeat' AND enabled AND deleted_at IS NULL AND ping_deadline <= now()
			ORDER BY ping_deadline FOR NO KEY UPDATE SKIP LOCKED LIMIT $1`, w.cfg.Batch)
		if err != nil {
			return err
		}
		var due []overdue
		for rows.Next() {
			var o overdue
			if err := rows.Scan(&o.id, &o.orgID, &o.period, &o.grace, &o.schedule, &o.tz, &o.maxRun, &o.started, &o.lastPing, &o.deadline); err != nil {
				rows.Close()
				return err
			}
			due = append(due, o)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, o := range due {
			// Heartbeats are exempt from the plan's minimum interval (docs/plan-heartbeat-schedules.md).
			expect, err := cronschedule.For(o.period, o.grace, o.schedule, o.tz)
			if err != nil {
				w.log.Warn("heartbeat schedule unreadable, using its period", "monitor_id", o.id, "error", err)
			}

			if o.started != nil {
				postponed, err := w.runTooLong(ctx, tx, o, expect, gapEnded, now)
				if err != nil {
					return err
				}
				if postponed {
					st.Postponed++
				} else {
					st.TooLong++
				}
				continue
			}

			// HawkEye could not receive pings for a while after the last one: the job may well have pinged during the gap, so its next run after the
			// gap, plus the grace time, is the soonest it can be called missed.
			if o.lastPing == nil || gapEnded.After(*o.lastPing) {
				if later := expect.Deadline(gapEnded); later.After(now) {
					if _, err := tx.Exec(ctx, `UPDATE monitors SET ping_deadline = $2 WHERE id = $1`, o.id, later); err != nil {
						return err
					}
					st.Postponed++
					continue
				}
			}

			summary := "No ping received"
			if o.lastPing != nil {
				summary = "No ping since " + o.lastPing.UTC().Format("2006-01-02 15:04 UTC")
			}
			// The result is dated at the deadline, so an incident starts when the ping became overdue rather than when this pass noticed it.
			r := checks.Result{CheckedAt: o.deadline, FinishedAt: o.deadline, ErrorCategory: CatMissed, ErrorSummary: summary}
			if _, err := w.store.RecordTx(ctx, tx, o.id, r); err != nil {
				return err
			}
			// Each further run without a ping is another missed run (it counts against uptime but opens no second incident). After a long pause of
			// the sweeper itself, it does not catch up run by run.
			next := expect.AfterMiss(o.deadline)
			if !next.After(now) {
				next = expect.AfterMiss(now)
			}
			if _, err := tx.Exec(ctx, `UPDATE monitors SET ping_deadline = $2 WHERE id = $1`, o.id, next); err != nil {
				return err
			}
			st.Missed++
		}
		return nil
	})
	if err != nil {
		return SweepStats{}, err
	}
	if st.Missed > 0 || st.TooLong > 0 || st.Postponed > 0 {
		w.log.Info("heartbeat sweep", "missed", st.Missed, "too_long", st.TooLong, "postponed", st.Postponed)
	}
	return st, nil
}

// runTooLong handles a heartbeat whose run started (/start) and didn't finish by its deadline: a failed result, "run_too_long", dated at the
// deadline. The start is cleared (a late finish resolves the incident but isn't timed) and the next deadline is the run after the one that
// started. If HawkEye couldn't receive pings after the start, the finish may have been lost: the run gets its maximum run time again after the gap.
func (w *Sweeper) runTooLong(ctx context.Context, tx pgx.Tx, o overdue, expect cronschedule.Expect, gapEnded, now time.Time) (postponed bool, err error) {
	maxRun := MaxRun(o.maxRun, o.grace)
	if gapEnded.After(*o.started) {
		if later := gapEnded.Add(maxRun); later.After(now) {
			_, err := tx.Exec(ctx, `UPDATE monitors SET ping_deadline = $2 WHERE id = $1`, o.id, later)
			return true, err
		}
	}
	summary := "Started at " + o.started.UTC().Format("2006-01-02 15:04 UTC") + " and didn't finish within " + plainDuration(maxRun)
	r := checks.Result{CheckedAt: o.deadline, FinishedAt: o.deadline, ErrorCategory: CatRunTooLong, ErrorSummary: summary}
	if _, err := w.store.RecordTx(ctx, tx, o.id, r); err != nil {
		return false, err
	}
	next := expect.Deadline(*o.started)
	if !next.After(now) {
		next = expect.AfterMiss(now)
	}
	_, err = tx.Exec(ctx, `UPDATE monitors SET ping_deadline = $2, run_started_at = NULL WHERE id = $1`, o.id, next)
	return false, err
}

// plainDuration says a maximum run time in words: "1 hour", "90 minutes", "2 hours 30 minutes", "1 day".
func plainDuration(d time.Duration) string {
	unit := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	mins := int(d / time.Minute)
	switch {
	case mins < 120 && mins%60 != 0:
		return unit(mins, "minute")
	case mins%(24*60) == 0:
		return unit(mins/(24*60), "day")
	case mins%60 == 0:
		return unit(mins/60, "hour")
	}
	return unit(mins/60, "hour") + " " + unit(mins%60, "minute")
}
