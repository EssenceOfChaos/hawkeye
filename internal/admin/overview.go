// Package admin gathers what HawkEye's staff page shows (docs/plan-admin-and-ai-feedback.md): feedback on AI analyses, a few numbers about the
// service, and the feature waitlist. It never carries monitor names or addresses, organization names or email addresses: organizations appear only as
// the first 8 characters of their ID, and an analysis's facts exactly as they were sent to the model.
package admin

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"hawkeye/internal/plans"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/waitlist"
)

// DB is satisfied by *pgxpool.Pool.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Overview is the whole staff page.
type Overview struct {
	Feedback Feedback          `json:"feedback"`
	Glance   Glance            `json:"glance"`
	Shadow   Shadow            `json:"shadow"`
	Waitlist []WaitlistFeature `json:"waitlist"`
	Imports  ImportCounts      `json:"imports"`
	// AgentAdvisories are the security notices about the private location agent sent from the staff page, newest first.
	AgentAdvisories []privatelocations.Advisory `json:"agent_advisories"`
	// AccountLimits are the accounts with a limit raised above their plan's.
	AccountLimits []AccountLimits `json:"account_limits"`
}

// ImportCounts is how often people previewed and applied imports from other services, and what those services had that HawkEye couldn't
// take: reason codes and numbers only (docs/plan-uptimerobot-import.md).
type ImportCounts struct {
	Last30 ImportPeriod `json:"last_30_days"`
	Last90 ImportPeriod `json:"last_90_days"`
}

type ImportPeriod struct {
	Previewed int           `json:"previewed"`
	Applied   int           `json:"applied"`
	Reasons   []ReasonCount `json:"reasons"` // most imports first, then by reason
}

// ReasonCount is one gap in imports from one service: in how many it came up, for how many items, how many of those moved anyway or were left
// behind, and how often they ran in a month, for the reasons that count it (browser checks).
type ReasonCount struct {
	Source  string `json:"source"`
	Reason  string `json:"reason"`
	Imports int    `json:"imports"`
	Items   int    `json:"items"`
	Moved   int    `json:"moved"`
	Left    int    `json:"left"`
	Runs    int    `json:"runs"`
}

// Feedback is what members said about AI analyses.
type Feedback struct {
	Last30       Tally            `json:"last_30_days"`
	AllTime      Tally            `json:"all_time"`
	ByCategory   map[string]Tally `json:"by_category"`
	ByConfidence map[string]Tally `json:"by_confidence"`
	Misses       []Miss           `json:"misses"` // the latest MaxMisses "not helpful" votes, newest first
}

// Tally counts votes.
type Tally struct {
	Helpful    int `json:"helpful"`
	NotHelpful int `json:"not_helpful"`
}

// Miss is one "not helpful" vote with the analysis it judged.
type Miss struct {
	At          time.Time       `json:"at"`
	Org         string          `json:"org"` // the first 8 characters of the organization's ID, so repeat misses from one customer show
	Category    string          `json:"category"`
	Confidence  string          `json:"confidence"`
	LikelyCause string          `json:"likely_cause"`
	Evidence    []string        `json:"evidence"`
	NextStep    string          `json:"next_step"`
	Model       string          `json:"model"`
	Reason      string          `json:"reason"`
	Note        string          `json:"note"`
	Facts       json.RawMessage `json:"facts"` // exactly as sent to the model
}

// MaxMisses is how many "not helpful" votes the page lists.
const MaxMisses = 25

// Glance is a few numbers about the service.
type Glance struct {
	Organizations      int                     `json:"organizations"`
	PayingByPlan       map[string]int          `json:"paying_by_plan"`
	Monitors           map[string]MonitorCount `json:"monitors"` // by kind
	IncidentsLast7Days int                     `json:"incidents_last_7_days"`
	AnalysesLast30Days int                     `json:"analyses_last_30_days"`
}

// MonitorCount splits a kind's monitors into checking and paused (by the customer, or by their plan).
type MonitorCount struct {
	Active int `json:"active"`
	Paused int `json:"paused"`
}

// WaitlistFeature is one coming-soon feature's sign-ups, as counts only.
type WaitlistFeature struct {
	Key          string                 `json:"key"`
	Name         string                 `json:"name"`
	Confirmed    int                    `json:"confirmed"`
	Pending      int                    `json:"pending"`
	Customers    int                    `json:"customers"` // confirmed sign-ups made while signed in
	Announcement *waitlist.Announcement `json:"announcement"`
}

// Load reads everything the staff page shows. It runs only when staff open the page, and reads monitors, incidents, organizations, analyses,
// votes and the waitlist: never check_results, the largest table.
func Load(ctx context.Context, db DB) (Overview, error) {
	o := Overview{Feedback: Feedback{ByCategory: map[string]Tally{}, ByConfidence: map[string]Tally{}, Misses: []Miss{}},
		Glance: Glance{PayingByPlan: map[string]int{}, Monitors: map[string]MonitorCount{}},
		Shadow: Shadow{Baselines: map[string]int{}, Top: []ShadowMonitor{}}}
	if err := loadFeedback(ctx, db, &o.Feedback); err != nil {
		return o, err
	}
	if err := loadGlance(ctx, db, &o.Glance); err != nil {
		return o, err
	}
	if err := loadShadow(ctx, db, &o.Shadow); err != nil {
		return o, err
	}
	for _, p := range []struct {
		days int
		out  *ImportPeriod
	}{{30, &o.Imports.Last30}, {90, &o.Imports.Last90}} {
		if err := loadImports(ctx, db, p.days, p.out); err != nil {
			return o, err
		}
	}
	w, err := loadWaitlist(ctx, db)
	o.Waitlist = w
	if err != nil {
		return o, err
	}
	if o.AgentAdvisories, err = privatelocations.ListAdvisories(ctx, db); err != nil {
		return o, err
	}
	o.AccountLimits, err = raisedLimits(ctx, db)
	return o, err
}

func loadImports(ctx context.Context, db DB, days int, p *ImportPeriod) error {
	since := time.Now().AddDate(0, 0, -days)
	if err := db.QueryRow(ctx, `SELECT count(*), count(applied_at) FROM imports WHERE created_at >= $1`, since).Scan(&p.Previewed, &p.Applied); err != nil {
		return err
	}
	rows, err := db.Query(ctx, `
		SELECT i.source, g.key, count(*), sum(coalesce((g.value->>'items')::int, 0)), sum(coalesce((g.value->>'moved')::int, 0)),
		       sum(coalesce((g.value->>'left')::int, 0)), sum(coalesce((g.value->>'runs')::bigint, 0))::bigint
		FROM imports i, jsonb_each(i.gaps) g
		WHERE i.created_at >= $1
		GROUP BY i.source, g.key
		ORDER BY count(*) DESC, g.key, i.source`, since)
	if err != nil {
		return err
	}
	p.Reasons, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReasonCount, error) {
		var c ReasonCount
		return c, r.Scan(&c.Source, &c.Reason, &c.Imports, &c.Items, &c.Moved, &c.Left, &c.Runs)
	})
	if p.Reasons == nil {
		p.Reasons = []ReasonCount{} // the page reads a list, never null
	}
	return err
}

func loadFeedback(ctx context.Context, db DB, f *Feedback) error {
	rows, err := db.Query(ctx, `SELECT helpful, COALESCE(category, ''), COALESCE(confidence, ''), created_at > now() - interval '30 days', count(*)
		FROM ai_analysis_feedback GROUP BY 1, 2, 3, 4`)
	if err != nil {
		return err
	}
	defer rows.Close()
	add := func(t *Tally, helpful bool, n int) {
		if helpful {
			t.Helpful += n
		} else {
			t.NotHelpful += n
		}
	}
	for rows.Next() {
		var helpful, recent bool
		var category, confidence string
		var n int
		if err := rows.Scan(&helpful, &category, &confidence, &recent, &n); err != nil {
			return err
		}
		add(&f.AllTime, helpful, n)
		if recent {
			add(&f.Last30, helpful, n)
		}
		c, k := f.ByCategory[category], f.ByConfidence[confidence]
		add(&c, helpful, n)
		add(&k, helpful, n)
		f.ByCategory[category], f.ByConfidence[confidence] = c, k
	}
	if err := rows.Err(); err != nil {
		return err
	}
	misses, err := db.Query(ctx, `SELECT created_at, left(organization_id::text, 8), COALESCE(category, ''), COALESCE(confidence, ''),
			COALESCE(likely_cause, ''), COALESCE(evidence, '[]'), COALESCE(next_step, ''), COALESCE(model, ''), COALESCE(reason, ''), COALESCE(note, ''),
			COALESCE(facts, 'null')
		FROM ai_analysis_feedback WHERE NOT helpful ORDER BY created_at DESC, id DESC LIMIT $1`, MaxMisses)
	if err != nil {
		return err
	}
	defer misses.Close()
	for misses.Next() {
		var m Miss
		var facts []byte
		if err := misses.Scan(&m.At, &m.Org, &m.Category, &m.Confidence, &m.LikelyCause, &m.Evidence, &m.NextStep, &m.Model, &m.Reason, &m.Note, &facts); err != nil {
			return err
		}
		m.Facts = json.RawMessage(facts)
		f.Misses = append(f.Misses, m)
	}
	return misses.Err()
}

func loadGlance(ctx context.Context, db DB, g *Glance) error {
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM organizations),
			(SELECT count(*) FROM incidents WHERE started_at > now() - interval '7 days'),
			(SELECT count(*) FROM incident_analyses WHERE status = 'done' AND finished_at > now() - interval '30 days')`).
		Scan(&g.Organizations, &g.IncidentsLast7Days, &g.AnalysesLast30Days); err != nil {
		return err
	}
	rows, err := db.Query(ctx, `SELECT p.code, count(*) FROM subscriptions s JOIN plans p ON p.id = s.plan_id
		WHERE s.status = ANY($1) AND p.code <> $2 GROUP BY 1`, plans.PaidAccessStatuses(), plans.FreeCode)
	if err != nil {
		return err
	}
	for rows.Next() {
		var code string
		var n int
		if err := rows.Scan(&code, &n); err != nil {
			rows.Close()
			return err
		}
		g.PayingByPlan[code] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	mrows, err := db.Query(ctx, `SELECT kind, count(*) FILTER (WHERE enabled AND NOT plan_paused), count(*) FILTER (WHERE NOT enabled OR plan_paused)
		FROM monitors WHERE deleted_at IS NULL GROUP BY kind`)
	if err != nil {
		return err
	}
	defer mrows.Close()
	for mrows.Next() {
		var kind string
		var c MonitorCount
		if err := mrows.Scan(&kind, &c.Active, &c.Paused); err != nil {
			return err
		}
		g.Monitors[kind] = c
	}
	return mrows.Err()
}

func loadWaitlist(ctx context.Context, db DB) ([]WaitlistFeature, error) {
	byKey := map[string]*WaitlistFeature{}
	for key, name := range waitlist.Features {
		byKey[key] = &WaitlistFeature{Key: key, Name: name}
	}
	rows, err := db.Query(ctx, `SELECT feature, count(*) FILTER (WHERE confirmed_at IS NOT NULL), count(*) FILTER (WHERE confirmed_at IS NULL),
			count(*) FILTER (WHERE confirmed_at IS NOT NULL AND user_id IS NOT NULL)
		FROM waitlist_entries GROUP BY feature`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key string
		var c, p, cust int
		if err := rows.Scan(&key, &c, &p, &cust); err != nil {
			rows.Close()
			return nil, err
		}
		if w := byKey[key]; w != nil {
			w.Confirmed, w.Pending, w.Customers = c, p, cust
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	arows, err := db.Query(ctx, `SELECT feature, announced_at, recipients, sent, failed, finished_at FROM waitlist_announcements`)
	if err != nil {
		return nil, err
	}
	defer arows.Close()
	for arows.Next() {
		var key string
		var a waitlist.Announcement
		if err := arows.Scan(&key, &a.AnnouncedAt, &a.Recipients, &a.Sent, &a.Failed, &a.FinishedAt); err != nil {
			return nil, err
		}
		if w := byKey[key]; w != nil {
			w.Announcement = &a
		}
	}
	if err := arows.Err(); err != nil {
		return nil, err
	}
	out := make([]WaitlistFeature, 0, len(byKey))
	for _, w := range byKey {
		out = append(out, *w)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Confirmed > out[j].Confirmed || (out[i].Confirmed == out[j].Confirmed && out[i].Key < out[j].Key)
	})
	return out, nil
}
