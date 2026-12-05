package admin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Shadow is how "slower than usual" alerts would have behaved in shadow mode (internal/slowshadow, docs/plan-anomaly-baselines.md, step 3): the
// numbers that decide whether they are quiet enough to release. They cover the last 30 days, or since shadow mode started if that is shorter.
type Shadow struct {
	Since          *time.Time      `json:"since"`             // when shadow mode started (nil: not yet)
	Days           float64         `json:"days"`              // how many days the numbers cover
	Baselines      map[string]int  `json:"baselines"`         // monitors' baselines by status
	Monitors       int             `json:"monitors"`          // monitors that can alert: a ready or frozen baseline
	Opened         int             `json:"opened"`            // shadow slowdowns that opened
	Open           int             `json:"open"`              // of those, still open
	LastedHalfHour int             `json:"lasted_half_hour"`  // lasted 30 minutes or more (or still open that long)
	WithOutage     int             `json:"with_outage"`       // an outage of the monitor started while open, or within an hour after
	NewNormal      int             `json:"new_normal"`        // ended as the new normal after a week
	UnderTwoAMonth *float64        `json:"under_two_a_month"` // the release bar: the share of Monitors at a rate under 2 a month (nil before a day)
	Top            []ShadowMonitor `json:"top"`               // the monitors with the most, at most 10
}

// ShadowMonitor is one monitor's count, without its name or address.
type ShadowMonitor struct {
	Org   string `json:"org"` // the first 8 characters of the organization's ID
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// ReleaseBar is the share of monitors that must be under 2 shadow slowdowns a month before the alerts are released.
const ReleaseBar = 0.95

// The rates are per 30 days.
const monthDays = 30

func loadShadow(ctx context.Context, db DB, s *Shadow) error {
	if err := counts(ctx, db, `SELECT b.status, count(*) FROM monitor_baselines b JOIN monitors m ON m.id = b.monitor_id
		WHERE m.deleted_at IS NULL GROUP BY 1`, s.Baselines); err != nil {
		return err
	}
	var from time.Time
	if err := db.QueryRow(ctx, `SELECT started_at, GREATEST(started_at, now() - interval '30 days'),
			EXTRACT(EPOCH FROM now() - GREATEST(started_at, now() - interval '30 days')) / 86400
		FROM slowdown_shadow_state WHERE started_at IS NOT NULL`).Scan(&s.Since, &from, &s.Days); errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if err := db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE status = 'open'),
			count(*) FILTER (WHERE COALESCE(resolved_at, now()) - started_at >= interval '30 minutes'),
			count(*) FILTER (WHERE EXISTS (SELECT 1 FROM incidents i WHERE i.monitor_id = s.monitor_id
				AND i.started_at >= s.started_at AND i.started_at <= COALESCE(s.resolved_at, now()) + interval '1 hour')),
			count(*) FILTER (WHERE ended_reason = 'new_normal')
		FROM slowdown_shadows s WHERE started_at >= $1`, from).Scan(&s.Opened, &s.Open, &s.LastedHalfHour, &s.WithOutage, &s.NewNormal); err != nil {
		return err
	}
	var under int
	if err := db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE n * $2 / GREATEST($3, 0.001) < 2) FROM (
			SELECT (SELECT count(*) FROM slowdown_shadows s WHERE s.monitor_id = b.monitor_id AND s.started_at >= $1) AS n
			FROM monitor_baselines b JOIN monitors m ON m.id = b.monitor_id
			WHERE m.deleted_at IS NULL AND b.status IN ('ready', 'frozen')) x`, from, float64(monthDays), s.Days).Scan(&s.Monitors, &under); err != nil {
		return err
	}
	if s.Days >= 1 && s.Monitors > 0 {
		share := float64(under) / float64(s.Monitors)
		s.UnderTwoAMonth = &share
	}
	rows, err := db.Query(ctx, `SELECT left(m.organization_id::text, 8), m.kind, count(*) FROM slowdown_shadows s JOIN monitors m ON m.id = s.monitor_id
		WHERE s.started_at >= $1 GROUP BY m.id ORDER BY 3 DESC, m.id LIMIT 10`, from)
	if err != nil {
		return err
	}
	var t ShadowMonitor
	_, err = pgx.ForEachRow(rows, []any{&t.Org, &t.Kind, &t.Count}, func() error {
		s.Top = append(s.Top, t)
		return nil
	})
	return err
}

// counts reads (name, count) rows into m.
func counts(ctx context.Context, db DB, sql string, m map[string]int) error {
	rows, err := db.Query(ctx, sql)
	if err != nil {
		return err
	}
	var k string
	var n int
	_, err = pgx.ForEachRow(rows, []any{&k, &n}, func() error {
		m[k] = n
		return nil
	})
	return err
}
