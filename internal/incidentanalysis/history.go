package incidentanalysis

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// historyDays is how far back the monitor's own outages are counted (docs/plan-richer-ai-analysis.md, step 3).
const historyDays = 30

// maxLastCategories is how many earlier analyses' categories are sent.
const maxLastCategories = 3

// History is the monitor's own outages before this one, as counts and categories from the fixed list, never the text of an earlier analysis.
type History struct {
	Last7Days      int      `json:"outages_last_7_days"`
	Last30Days     int      `json:"outages_last_30_days"`
	LastHoursAgo   *int     `json:"last_outage_hours_ago,omitempty"` // from the start of the last one to this one's, rounded down; none in 30 days: left out
	LastCategories []string `json:"last_categories,omitempty"`       // of the last finished analyses, newest first
}

// PastOutage is one of the monitor's earlier outages, for HistoryFrom.
type PastOutage struct {
	StartedAt time.Time
	Category  string // the category of its finished analysis, or "" when it has none
}

// HistoryFrom counts the outages that started in the 30 days before started, in any order, and lists the categories of the last
// few finished analyses among them.
func HistoryFrom(past []PastOutage, started time.Time) History {
	h := History{}
	var last time.Time
	var analyzed []PastOutage
	for _, p := range past {
		age := started.Sub(p.StartedAt)
		if age <= 0 || age > historyDays*24*time.Hour {
			continue
		}
		h.Last30Days++
		if age <= 7*24*time.Hour {
			h.Last7Days++
		}
		if p.StartedAt.After(last) {
			last = p.StartedAt
		}
		if p.Category != "" {
			analyzed = append(analyzed, p)
		}
	}
	if !last.IsZero() {
		hours := int(started.Sub(last) / time.Hour)
		h.LastHoursAgo = &hours
	}
	slices.SortFunc(analyzed, func(a, b PastOutage) int { return b.StartedAt.Compare(a.StartedAt) }) // newest first
	for _, p := range analyzed[:min(len(analyzed), maxLastCategories)] {
		h.LastCategories = append(h.LastCategories, p.Category)
	}
	return h
}

// loadHistory reads the monitor's outages in the 30 days before started, other than incidentID, with their finished analyses' categories.
func loadHistory(ctx context.Context, pool *pgxpool.Pool, monitorID, incidentID uuid.UUID, started time.Time) ([]PastOutage, error) {
	rows, err := pool.Query(ctx, `SELECT i.started_at, COALESCE(a.category, '')
		FROM incidents i LEFT JOIN incident_analyses a ON a.incident_id = i.id AND a.status = 'done'
		WHERE i.monitor_id = $1 AND i.id <> $2 AND i.started_at < $3 AND i.started_at >= $3 - make_interval(days => $4)
		ORDER BY i.started_at DESC LIMIT 1000`, monitorID, incidentID, started, historyDays)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PastOutage
	for rows.Next() {
		var p PastOutage
		if err := rows.Scan(&p.StartedAt, &p.Category); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
