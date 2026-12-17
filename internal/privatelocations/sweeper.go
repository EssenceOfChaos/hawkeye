package privatelocations

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/metrics"
	"hawkeye/internal/notifications"
	"hawkeye/internal/results"
)

// onlineSQL is when a location counts as online, as the result store counts it.
const onlineSQL = results.LocationOnlineSQL

// Sweeper notices private locations whose agent has gone silent and those whose agent is back (docs/plan-private-locations.md, "Offline
// handling"). For each it opens or closes an outage (private_location_outages, mirrored in private_locations.offline_since), alerts the
// organization, and keeps monitors.locations_offline, the "location offline" state the app shows for monitors none of whose locations is
// online. Several sweepers can run at once: each takes rows with SKIP LOCKED, and the outages and alerts are idempotent.
type Sweeper struct {
	pool     *pgxpool.Pool
	m        *metrics.Metrics
	log      *slog.Logger
	rep      errtrack.Reporter
	interval time.Duration
	batch    int
}

func NewSweeper(pool *pgxpool.Pool, m *metrics.Metrics, log *slog.Logger) *Sweeper {
	return &Sweeper{pool: pool, m: m, log: log, rep: errtrack.Noop{}, interval: 15 * time.Second, batch: 200}
}

// WithReporter sends unexpected errors to an error tracker.
func (s *Sweeper) WithReporter(r errtrack.Reporter) *Sweeper {
	s.rep = r
	return s
}

func (s *Sweeper) Run(ctx context.Context) {
	jobs.Loop{Name: "private locations", Interval: s.interval, Log: s.log, Reporter: s.rep}.Every(ctx, func(ctx context.Context) error {
		_, err := s.Sweep(ctx)
		return err
	})
}

// SweepStats summarizes one pass.
type SweepStats struct {
	WentOffline, CameBack int
}

// Sweep runs one pass.
func (s *Sweeper) Sweep(ctx context.Context) (SweepStats, error) {
	var st SweepStats
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if st.WentOffline, err = s.wentOffline(ctx, tx); err != nil {
			return fmt.Errorf("offline: %w", err)
		}
		if st.CameBack, err = s.cameBack(ctx, tx); err != nil {
			return fmt.Errorf("back online: %w", err)
		}
		// Monitors whose locations are all offline (or not yet connected, or beyond the plan) show "location offline"; the others don't. A
		// monitor moved off private locations clears the flag too.
		_, err = tx.Exec(ctx, `UPDATE monitors m SET locations_offline = v.off FROM (
				SELECT m.id, cardinality(m.private_location_ids) > 0 AND NOT EXISTS (SELECT 1 FROM private_locations l
					WHERE l.id = ANY(m.private_location_ids) AND l.deleted_at IS NULL AND NOT l.over_plan AND `+onlineSQL+`) AS off
				FROM monitors m WHERE (cardinality(m.private_location_ids) > 0 AND m.deleted_at IS NULL) OR m.locations_offline) v
			WHERE m.id = v.id AND m.locations_offline <> v.off`)
		return err
	})
	if err != nil {
		return st, err
	}
	if s.m != nil {
		var online, offline int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE `+onlineSQL+`), count(*) FILTER (WHERE l.offline_since IS NOT NULL)
			FROM private_locations l WHERE l.deleted_at IS NULL`).Scan(&online, &offline); err == nil {
			s.m.PrivateLocations.WithLabelValues("online").Set(float64(online))
			s.m.PrivateLocations.WithLabelValues("offline").Set(float64(offline))
		}
		s.m.PrivateLocationTransitions.WithLabelValues("offline").Add(float64(st.WentOffline))
		s.m.PrivateLocationTransitions.WithLabelValues("online").Add(float64(st.CameBack))
	}
	return st, nil
}

// wentOffline opens an outage for each location whose agent has been silent too long. A location that never connected isn't offline: it is
// waiting for its agent. The alert goes out only while monitors would be checked from the location (the plan covers it, and an active monitor
// runs from it), so a spare location or one over the plan stays quiet.
func (s *Sweeper) wentOffline(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, `WITH gone AS (
			SELECT l.id, l.last_seen_at FROM private_locations l
			WHERE l.deleted_at IS NULL AND l.offline_since IS NULL AND l.last_seen_at IS NOT NULL AND NOT (`+onlineSQL+`)
			ORDER BY l.last_seen_at LIMIT $1 FOR UPDATE SKIP LOCKED),
		marked AS (UPDATE private_locations l SET offline_since = g.last_seen_at FROM gone g WHERE l.id = g.id)
		INSERT INTO private_location_outages (location_id, started_at) SELECT id, last_seen_at FROM gone
		ON CONFLICT (location_id) WHERE ended_at IS NULL DO NOTHING
		RETURNING id, location_id`, s.batch)
	if err != nil {
		return 0, err
	}
	type outage struct{ id, location uuid.UUID }
	opened, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (outage, error) {
		var o outage
		return o, r.Scan(&o.id, &o.location)
	})
	if err != nil {
		return 0, err
	}
	for _, o := range opened {
		var org uuid.UUID
		var alert bool
		if err := tx.QueryRow(ctx, `SELECT l.organization_id, NOT l.over_plan AND EXISTS (SELECT 1 FROM monitors m WHERE m.organization_id = l.organization_id
				AND m.deleted_at IS NULL AND m.enabled AND NOT m.plan_paused AND l.id = ANY(m.private_location_ids))
			FROM private_locations l WHERE l.id = $1`, o.location).Scan(&org, &alert); err != nil {
			return 0, err
		}
		s.log.Info("private location offline", "location_id", o.location, "organization_id", org, "alert", alert)
		if alert {
			if _, err := notifications.EnqueueLocation(ctx, tx, org, o.location, o.id, notifications.EventLocationOffline); err != nil {
				return 0, err
			}
		}
	}
	return len(opened), nil
}

// cameBack closes the outage of each location whose agent is calling in again, and tells the destinations that were told it went offline.
func (s *Sweeper) cameBack(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, `WITH back AS (
			SELECT l.id, l.organization_id, l.last_seen_at FROM private_locations l
			WHERE l.deleted_at IS NULL AND l.offline_since IS NOT NULL AND `+onlineSQL+`
			LIMIT $1 FOR UPDATE SKIP LOCKED),
		cleared AS (UPDATE private_locations l SET offline_since = NULL FROM back b WHERE l.id = b.id)
		UPDATE private_location_outages o SET ended_at = GREATEST(o.started_at, b.last_seen_at)
		FROM back b WHERE o.location_id = b.id AND o.ended_at IS NULL
		RETURNING o.id, o.location_id, b.organization_id`, s.batch)
	if err != nil {
		return 0, err
	}
	type outage struct{ id, location, org uuid.UUID }
	closed, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (outage, error) {
		var o outage
		return o, r.Scan(&o.id, &o.location, &o.org)
	})
	if err != nil {
		return 0, err
	}
	for _, o := range closed {
		s.log.Info("private location back online", "location_id", o.location, "organization_id", o.org)
		if _, err := notifications.EnqueueLocation(ctx, tx, o.org, o.location, o.id, notifications.EventLocationOnline); err != nil {
			return 0, err
		}
	}
	return len(closed), nil
}
