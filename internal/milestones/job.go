package milestones

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/plans"
	"hawkeye/internal/reports"
)

const (
	// UptimeWindow is the period the uptime milestone describes.
	UptimeWindow = 30 * 24 * time.Hour
	// UptimeMinChecksFor9999 is the fewest checks for "99.99%" to mean something: below it, a single failed check is already less. With fewer
	// checks only a window with no failed check counts, and the post says 100%.
	UptimeMinChecksFor9999 = 10000
	// UptimeMinChecksFor100 is the fewest checks for "100% for 30 days": one an hour.
	UptimeMinChecksFor100 = 30 * 24
	// uptimeEvery is how often an organization still short of the uptime milestone is measured again, since that query reads 30 days of rollups.
	uptimeEvery = 24 * time.Hour
)

type Job struct {
	pool       *pgxpool.Pool
	interval   time.Duration
	log        *slog.Logger
	rep        errtrack.Reporter
	now        func() time.Time
	lastUptime time.Time
}

func NewJob(pool *pgxpool.Pool, interval time.Duration, log *slog.Logger) *Job {
	if interval <= 0 {
		interval = time.Hour
	}
	return &Job{pool: pool, interval: interval, log: log, rep: errtrack.Noop{}, now: time.Now}
}

// WithReporter sends failed passes to an error tracker.
func (j *Job) WithReporter(r errtrack.Reporter) *Job {
	j.rep = r
	return j
}

// WithClock replaces the clock (tests).
func (j *Job) WithClock(now func() time.Time) *Job {
	j.now = now
	return j
}

// Run does a pass immediately and then every interval until ctx is canceled.
func (j *Job) Run(ctx context.Context) {
	jobs.Loop{Name: "milestones", Interval: j.interval, Log: j.log, Reporter: j.rep}.Every(ctx, func(ctx context.Context) error {
		n, err := j.RunOnce(ctx)
		if n > 0 {
			j.log.Info("milestones reached", "count", n)
		}
		return err
	})
}

// RunOnce records the milestones reached since the last pass and returns how many. Each statement inserts with ON CONFLICT DO NOTHING, so several
// workers can run it at once and nothing is recorded twice.
func (j *Job) RunOnce(ctx context.Context) (int, error) {
	now := j.now().UTC()
	total := 0
	add := func(what string, n int64, err error) error {
		if err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		total += int(n)
		return nil
	}
	// A monitor added another way than monitors.Service.Create, should there ever be one.
	tag, err := j.pool.Exec(ctx, `INSERT INTO milestones (organization_id, kind, reached_at)
		SELECT organization_id, $1, min(created_at) FROM monitors GROUP BY organization_id
		ON CONFLICT DO NOTHING`, KindFirstMonitor)
	if err := add("first monitor", tag.RowsAffected(), err); err != nil {
		return total, err
	}
	// Days of monitoring: the oldest live monitor is old enough, and the organization still has one being checked.
	for _, d := range []struct {
		kind string
		days int
	}{{KindDays30, 30}, {KindDays100, 100}} {
		tag, err := j.pool.Exec(ctx, `INSERT INTO milestones (organization_id, kind, reached_at)
			SELECT m.organization_id, $1, $3 FROM monitors m
			WHERE m.deleted_at IS NULL
			  AND NOT EXISTS (SELECT 1 FROM milestones x WHERE x.organization_id = m.organization_id AND x.kind = $1)
			GROUP BY m.organization_id
			HAVING min(m.created_at) <= $3::timestamptz - $2 * interval '1 day' AND bool_or(m.enabled AND NOT m.plan_paused)
			ON CONFLICT DO NOTHING`, d.kind, d.days, now)
		if err := add(d.kind, tag.RowsAffected(), err); err != nil {
			return total, err
		}
	}
	// The organization's first resolved incident. One closed because the plan stopped covering the monitor wasn't fixed by anyone, so it doesn't
	// count. Only organizations without the milestone are read, and with the backfill those have few incidents.
	tag, err = j.pool.Exec(ctx, `INSERT INTO milestones (organization_id, kind, reached_at, detail)
		SELECT DISTINCT ON (m.organization_id) m.organization_id, $1, i.resolved_at,
			jsonb_build_object('incident_id', i.id, 'seconds', floor(extract(epoch FROM i.resolved_at - i.started_at))::bigint)
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		WHERE i.status = 'resolved' AND i.stopped_reason IS NULL
		  AND NOT EXISTS (SELECT 1 FROM milestones x WHERE x.organization_id = m.organization_id AND x.kind = $1)
		ORDER BY m.organization_id, i.started_at
		ON CONFLICT DO NOTHING`, KindFirstIncidentResolved)
	if err := add("first incident resolved", tag.RowsAffected(), err); err != nil {
		return total, err
	}
	if now.Sub(j.lastUptime) >= uptimeEvery {
		n, err := j.uptime(ctx, now)
		if err := add("uptime", int64(n), err); err != nil {
			return total, err
		}
		j.lastUptime = now
	}
	return total, nil
}

// uptime records the uptime milestone for organizations whose last 30 days qualify. Only organizations monitoring for at least that long, on a
// plan that keeps 30 days of history, are measured: on a shorter plan the figure couldn't be checked against the reports.
func (j *Job) uptime(ctx context.Context, now time.Time) (int, error) {
	rows, err := j.pool.Query(ctx, `SELECT m.organization_id FROM monitors m
		WHERE m.deleted_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM milestones x WHERE x.organization_id = m.organization_id AND x.kind = $1)
		GROUP BY m.organization_id
		HAVING min(m.created_at) <= $2::timestamptz - $3::interval`, KindUptime, now, UptimeWindow)
	if err != nil {
		return 0, err
	}
	var orgs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		orgs = append(orgs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, org := range orgs {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		p, err := plans.EffectivePlan(ctx, j.pool, org)
		if err != nil {
			return n, fmt.Errorf("plan of %s: %w", org, err)
		}
		if time.Duration(p.HistoryRetentionDays)*24*time.Hour < UptimeWindow {
			continue
		}
		from := now.Add(-UptimeWindow)
		// The history has to reach back the whole 30 days: after an upgrade from a plan that kept less, the older days are gone, and a short run
		// without failures must not read as a month.
		// A monitor whose stats were reset within the 30 days counts only from the reset, so the month isn't whole yet either.
		var covered bool
		if err := j.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM check_rollups r JOIN monitors m ON m.id = r.monitor_id
			WHERE m.organization_id = $1 AND r.hour >= $2 AND r.hour < $2::timestamptz + interval '1 day')
			AND NOT EXISTS (SELECT 1 FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL AND stats_since > $2)`, org, from).Scan(&covered); err != nil {
			return n, fmt.Errorf("history of %s: %w", org, err)
		}
		if !covered {
			continue
		}
		u, err := reports.ComputeUptime(ctx, j.pool, org, nil, reports.Range{From: from, To: now, RetentionDays: p.HistoryRetentionDays})
		if err != nil {
			return n, fmt.Errorf("uptime of %s: %w", org, err)
		}
		percent, ok := UptimeQualifies(u.TotalChecks, u.FailedChecks, u.UptimePercent)
		if !ok {
			continue
		}
		tag, err := j.pool.Exec(ctx, `INSERT INTO milestones (organization_id, kind, detail) VALUES ($1, $2, jsonb_build_object('percent', $3::float8, 'checks', $4::int))
			ON CONFLICT DO NOTHING`, org, KindUptime, percent, u.TotalChecks)
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

// UptimeQualifies says whether 30 days with these checks earn the uptime milestone, and the figure the post gives: 100 when no check failed (with
// at least one check an hour), otherwise the measured percentage when it is at least 99.99 over enough checks for that to mean something.
func UptimeQualifies(total, failed int, percent *float64) (float64, bool) {
	switch {
	case failed == 0 && total >= UptimeMinChecksFor100:
		return 100, true
	case percent != nil && *percent >= 99.99 && total >= UptimeMinChecksFor9999:
		return *percent, true
	}
	return 0, false
}
