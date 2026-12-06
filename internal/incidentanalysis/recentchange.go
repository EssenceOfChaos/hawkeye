package incidentanalysis

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RecentChangeWindow is how long before an outage a deploy or maintenance window may have ended and still be sent as a recent change
// (docs/plan-richer-ai-analysis.md, step 1). A longer one hands the model deploys that likely have nothing to do with the outage.
const RecentChangeWindow = time.Hour

// changeSlack lets a window that ended a moment after the outage's recorded start still count: alerts are quiet during a window, so an outage
// is confirmed only after it ends, but its start and the window's end come from different clocks.
const changeSlack = time.Minute

// RecentChange is the most recent deploy or maintenance window covering the monitor that ended shortly before the outage. Its name and note
// (a commit SHA, version or pipeline URL) are never sent: the kind and the timing are what the model needs.
type RecentChange struct {
	Kind         string `json:"kind"`                        // deploy (from CI) or maintenance (a scheduled window)
	EndedMinutes int    `json:"ended_minutes_before_outage"` // whole minutes, rounded to the nearest
	HowItEnded   string `json:"how_it_ended"`                // finished, timed_out (deploys) or as_scheduled (maintenance)
}

// Window is a deploy or maintenance window as stored, for RecentChangeFrom.
type Window struct {
	Kind     string // "deploy" or "scheduled", as in maintenance_windows.kind
	StartsAt time.Time
	Duration time.Duration
	Repeat   string     // "none", "daily" or "weekly"
	EndedAt  *time.Time // when a deploy was finished early by its pipeline
}

// lastEnd is when the window's most recent occurrence that started before at ended, and how. ok is false when none had ended by at.
func (w Window) lastEnd(at time.Time) (end time.Time, how string, ok bool) {
	if w.Kind == "deploy" {
		end, how = w.StartsAt.Add(w.Duration), "timed_out"
		if w.EndedAt != nil && w.EndedAt.Before(end) {
			end, how = *w.EndedAt, "finished"
		}
		return end, how, !end.After(at)
	}
	var period time.Duration
	switch w.Repeat {
	case "daily":
		period = 24 * time.Hour
	case "weekly":
		period = 7 * 24 * time.Hour
	default:
		end = w.StartsAt.Add(w.Duration)
		return end, "as_scheduled", !end.After(at)
	}
	since := at.Sub(w.StartsAt.Add(w.Duration)) // from the first occurrence's end
	if since < 0 {
		return time.Time{}, "", false
	}
	return w.StartsAt.Add(w.Duration).Add(since / period * period), "as_scheduled", true
}

// RecentChangeFrom picks the window that ended most recently within RecentChangeWindow before the outage started, or nil when none did.
func RecentChangeFrom(windows []Window, started time.Time) *RecentChange {
	at := started.Add(changeSlack)
	var best *RecentChange
	var bestEnd time.Time
	for _, w := range windows {
		end, how, ok := w.lastEnd(at)
		if !ok || started.Sub(end) > RecentChangeWindow || (best != nil && !end.After(bestEnd)) {
			continue
		}
		kind := "maintenance"
		if w.Kind == "deploy" {
			kind = "deploy"
		}
		mins := int(max(0, started.Sub(end)+30*time.Second) / time.Minute)
		best, bestEnd = &RecentChange{Kind: kind, EndedMinutes: mins, HowItEnded: how}, end
	}
	return best
}

// loadWindows reads the organization's deploys and maintenance windows that cover the monitor and had started by at.
func loadWindows(ctx context.Context, pool *pgxpool.Pool, orgID, monitorID uuid.UUID, at time.Time) ([]Window, error) {
	rows, err := pool.Query(ctx, `SELECT w.kind, w.starts_at, w.duration_minutes, w.repeat, w.ended_at
		FROM maintenance_windows w
		WHERE w.organization_id = $1 AND w.starts_at <= $3
		  AND (w.all_monitors OR EXISTS (SELECT 1 FROM maintenance_window_monitors wm WHERE wm.window_id = w.id AND wm.monitor_id = $2))`,
		orgID, monitorID, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Window
	for rows.Next() {
		var w Window
		var mins int
		if err := rows.Scan(&w.Kind, &w.StartsAt, &mins, &w.Repeat, &w.EndedAt); err != nil {
			return nil, err
		}
		w.Duration = time.Duration(mins) * time.Minute
		out = append(out, w)
	}
	return out, rows.Err()
}
