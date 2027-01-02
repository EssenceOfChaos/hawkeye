package clientlinks

import (
	"context"
	"encoding/hex"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/plans"
	"hawkeye/internal/reports"
	"hawkeye/internal/rollups"
)

// What a client link's public page shows (docs/plan-client-links.md, "What the page shows"). Like a status page it never includes monitor
// addresses, request settings, error text, failure snapshots or AI analyses; unlike one it is private, per client, and may offer reports.

const (
	// MaxHistoryDays is the most history the page shows (daily bars, uptime periods, incidents), further limited by the plan's retention.
	MaxHistoryDays = 90
	// ReportMonths is how many past months of reports the page offers, as far as the plan keeps them.
	ReportMonths = 3
	maxMonitors  = 1000
	maxIncidents = 100
	viewCacheTTL = 30 * time.Second
	maxCached    = 2000
	// viewedEvery is how often last_viewed_at is written: at most once an hour per link.
	viewedEvery = time.Hour
)

// ErrNoLink: the token matches no live link (unknown, revoked, replaced or expired). The public endpoints answer all of these the same way.
var ErrNoLink = errors.New("no such client link")

// Resolved is a live link as the public endpoints need it.
type Resolved struct {
	ID          uuid.UUID
	OrgID       uuid.UUID
	TagID       uuid.UUID
	Name        string
	ShowCauses  bool
	ShowReports bool
	ExpiresAt   *time.Time
}

// View is the public page's content.
type View struct {
	Name         string        `json:"name"`         // the client's name, the page's title
	Organization string        `json:"organization"` // who monitors it: the report branding's name on branded plans, else the organization's
	LogoURL      string        `json:"logo_url,omitempty"`
	PoweredBy    bool          `json:"powered_by"` // show "Powered by HawkEye"
	Overall      string        `json:"overall"`    // operational, partial_outage, major_outage, maintenance
	Monitors     []MonitorView `json:"monitors"`
	Incidents    []Incident    `json:"incidents"`
	HistoryDays  int           `json:"history_days"`
	Reports      []string      `json:"reports"` // months ("2026-11") with a report for each monitor; empty when reports aren't offered
	GeneratedAt  time.Time     `json:"generated_at"`
}

// MonitorView is one monitor on the page.
type MonitorView struct {
	ID     uuid.UUID           `json:"id"` // to ask for its reports; not secret
	Name   string              `json:"name"`
	Kind   string              `json:"kind"`   // website, heartbeat, dns, tcp, workflow
	State  string              `json:"state"`  // up, down, maintenance, paused, unknown
	Uptime map[string]*float64 `json:"uptime"` // "24h", "7d", "30d", "90d" (only periods the plan keeps); null with too few checks
	AvgMs  *int                `json:"avg_ms"` // 30 days: response, lookup or run time by kind; null without any
	Days   []Day               `json:"days"`
}

// Day is one daily bar.
type Day struct {
	Date          string   `json:"date"` // YYYY-MM-DD, UTC
	UptimePercent *float64 `json:"uptime_percent"`
	Status        string   `json:"status"` // ok, degraded, down, or none
}

// Incident is one outage on the page: when, how long, which monitor, the agency's updates and, when the link allows it, the kind of failure in
// fixed words.
type Incident struct {
	MonitorID  uuid.UUID        `json:"monitor_id"`
	Monitor    string           `json:"monitor"`
	StartedAt  time.Time        `json:"started_at"`
	ResolvedAt *time.Time       `json:"resolved_at"`
	Cause      string           `json:"cause,omitempty"`
	Updates    []IncidentUpdate `json:"updates"` // newest first
}

// IncidentUpdate is a note the agency posted on an incident, as status pages show it: never who wrote it.
type IncidentUpdate struct {
	Status   string    `json:"status"`
	Message  string    `json:"message"`
	PostedAt time.Time `json:"posted_at"`
}

type cachedView struct {
	link    Resolved
	view    View
	expires time.Time
}

// Resolve finds the live link a public token belongs to, and notes that it was opened (at most once an hour). Anything else is ErrNoLink.
func (s *Service) Resolve(ctx context.Context, token string) (Resolved, error) {
	if !ValidToken(token) {
		return Resolved{}, ErrNoLink
	}
	var r Resolved
	var viewed *time.Time
	err := s.pool.QueryRow(ctx, `SELECT id, organization_id, tag_id, name, show_causes, show_reports, expires_at, last_viewed_at
		FROM client_links WHERE token_hash = $1`, Hash(token)).Scan(&r.ID, &r.OrgID, &r.TagID, &r.Name, &r.ShowCauses, &r.ShowReports, &r.ExpiresAt, &viewed)
	if errors.Is(err, pgx.ErrNoRows) {
		return Resolved{}, ErrNoLink
	}
	if err != nil {
		return Resolved{}, err
	}
	now := s.now()
	if r.ExpiresAt != nil && !now.Before(*r.ExpiresAt) {
		return Resolved{}, ErrNoLink
	}
	if viewed == nil || now.Sub(*viewed) >= viewedEvery {
		if _, err := s.pool.Exec(ctx, `UPDATE client_links SET last_viewed_at = $2 WHERE id = $1`, r.ID, now); err != nil {
			return Resolved{}, err
		}
	}
	return r, nil
}

// View builds the page for a token. Results are kept for 30 seconds, keyed by the token's hash; any change to a link clears them (Forget), so
// a revoked or replaced address stops working on the next request.
func (s *Service) View(ctx context.Context, token string) (View, error) {
	if !ValidToken(token) {
		return View{}, ErrNoLink
	}
	key := hex.EncodeToString(Hash(token))
	now := s.now()
	s.mu.Lock()
	if c, ok := s.cache[key]; ok && now.Before(c.expires) && (c.link.ExpiresAt == nil || now.Before(*c.link.ExpiresAt)) {
		s.mu.Unlock()
		return c.view, nil
	}
	s.mu.Unlock()

	link, err := s.Resolve(ctx, token)
	if err != nil {
		return View{}, err
	}
	v, err := s.build(ctx, link, now)
	if err != nil {
		return View{}, err
	}
	s.mu.Lock()
	if len(s.cache) >= maxCached {
		clear(s.cache)
	}
	s.cache[key] = cachedView{link: link, view: v, expires: now.Add(viewCacheTTL)}
	s.mu.Unlock()
	return v, nil
}

// Forget drops every cached page. Changing, replacing or revoking any link calls it.
func (s *Service) Forget() {
	s.mu.Lock()
	clear(s.cache)
	s.mu.Unlock()
}

func (s *Service) build(ctx context.Context, link Resolved, now time.Time) (View, error) {
	plan, err := plans.EffectivePlan(ctx, s.pool, link.OrgID)
	if err != nil {
		return View{}, err
	}
	v := View{Name: link.Name, PoweredBy: !plan.BrandedReportsEnabled, Monitors: []MonitorView{}, Incidents: []Incident{}, Reports: []string{},
		HistoryDays: min(MaxHistoryDays, plan.HistoryRetentionDays), GeneratedAt: now.UTC().Truncate(time.Second)}

	// Who monitors it: on branded plans the name and logo the agency put on its reports.
	var brandName *string
	var logoAt *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT o.name, b.display_name, CASE WHEN b.logo IS NOT NULL THEN b.updated_at END
		FROM organizations o LEFT JOIN organization_branding b ON b.organization_id = o.id WHERE o.id = $1`, link.OrgID).
		Scan(&v.Organization, &brandName, &logoAt); err != nil {
		return View{}, err
	}
	if plan.BrandedReportsEnabled {
		if brandName != nil && *brandName != "" {
			v.Organization = *brandName
		}
		if logoAt != nil {
			v.LogoURL = "/api/v1/public/client/logo?v=" + logoAt.UTC().Format("20060102150405") // the page adds &token=
		}
	}

	rows, err := s.pool.Query(ctx, `SELECT m.id, m.name, m.kind, m.enabled AND NOT m.plan_paused, m.current_status, in_announced_maintenance(m.organization_id, m.id, $3)
		FROM monitor_tags mt JOIN monitors m ON m.id = mt.monitor_id
		WHERE mt.tag_id = $1 AND m.organization_id = $2 AND m.deleted_at IS NULL ORDER BY lower(m.name), m.id LIMIT $4`, link.TagID, link.OrgID, now, maxMonitors)
	if err != nil {
		return View{}, err
	}
	var ids []uuid.UUID
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var mv MonitorView
		var enabled, maint bool
		var status string
		if err := rows.Scan(&mv.ID, &mv.Name, &mv.Kind, &enabled, &status, &maint); err != nil {
			rows.Close()
			return View{}, err
		}
		mv.Kind = publicKind(mv.Kind)
		mv.State = state(enabled, maint, status)
		mv.Uptime, mv.Days = map[string]*float64{}, []Day{}
		index[mv.ID] = len(v.Monitors)
		ids = append(ids, mv.ID)
		v.Monitors = append(v.Monitors, mv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return View{}, err
	}
	states := make([]string, len(v.Monitors))
	for i, m := range v.Monitors {
		states[i] = m.State
	}
	v.Overall = overall(states)
	if len(ids) == 0 {
		return v, nil
	}

	if err := s.uptime(ctx, &v, ids, index, now); err != nil {
		return View{}, err
	}
	if err := s.incidents(ctx, &v, link, ids, now); err != nil {
		return View{}, err
	}
	if link.ShowReports && plan.ReportsEnabled {
		v.Reports = ReportMonthsFor(now, plan.HistoryRetentionDays)
	}
	return v, nil
}

// ReportMonthsFor is the months ("2026-11", newest first) whose reports a page offers: the last ReportMonths complete months the plan still keeps.
func ReportMonthsFor(now time.Time, retentionDays int) []string {
	out := []string{}
	cutoff := reports.Cutoff(now, retentionDays)
	for i := 1; i <= ReportMonths; i++ {
		month := reports.MonthStart(now).AddDate(0, -i, 0)
		if month.Before(cutoff) {
			break
		}
		out = append(out, month.Format("2006-01"))
	}
	return out
}

// uptime fills each monitor's daily bars, uptime per period and 30-day average time, from the daily and hourly totals and the raw results after them.
func (s *Service) uptime(ctx context.Context, v *View, ids []uuid.UUID, index map[uuid.UUID]int, now time.Time) error {
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	from := today.AddDate(0, 0, -(v.HistoryDays - 1))
	until := now.Add(time.Hour)
	parts, err := rollups.SpanFor(ctx, s.pool, from, until, until)
	if err != nil {
		return err
	}
	type tally struct{ total, ok int }
	byDay := map[uuid.UUID]map[string]tally{}
	rows, err := s.pool.Query(ctx, `SELECT monitor_id, to_char(t AT TIME ZONE 'UTC', 'YYYY-MM-DD'), sum(checks), sum(successes)
		FROM (`+rollups.Source(`SELECT unnest($1::uuid[])`, "$2", "$3", 4)+`) u WHERE NOT in_maintenance GROUP BY 1, 2`, append([]any{ids, from, until}, parts.Args()...)...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id uuid.UUID
		var day string
		var t tally
		if err := rows.Scan(&id, &day, &t.total, &t.ok); err != nil {
			rows.Close()
			return err
		}
		if byDay[id] == nil {
			byDay[id] = map[string]tally{}
		}
		byDay[id][day] = t
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for id, i := range index {
		mv := &v.Monitors[i]
		for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
			key := d.Format("2006-01-02")
			t := byDay[id][key]
			pct, _ := reports.Percent(t.ok, t.total)
			mv.Days = append(mv.Days, Day{Date: key, UptimePercent: pct, Status: dayStatus(pct)})
		}
	}

	// Uptime over each period the plan keeps, and the 30-day average time of successful checks, in one pass.
	periods := []struct {
		key  string
		days int
	}{{"24h", 1}, {"7d", 7}, {"30d", 30}, {"90d", 90}}
	// The shorter periods start in the middle of a day, so only days before the longest of them may be read whole.
	start := now.Add(-time.Duration(v.HistoryDays) * 24 * time.Hour)
	parts, err = rollups.SpanFor(ctx, s.pool, start, until, now.Add(-30*24*time.Hour))
	if err != nil {
		return err
	}
	pr, err := s.pool.Query(ctx, `SELECT monitor_id,
			sum(checks) FILTER (WHERE t >= $8::timestamptz - interval '1 day'), sum(successes) FILTER (WHERE t >= $8::timestamptz - interval '1 day'),
			sum(checks) FILTER (WHERE t >= $8::timestamptz - interval '7 days'), sum(successes) FILTER (WHERE t >= $8::timestamptz - interval '7 days'),
			sum(checks) FILTER (WHERE t >= $8::timestamptz - interval '30 days'), sum(successes) FILTER (WHERE t >= $8::timestamptz - interval '30 days'),
			sum(checks), sum(successes),
			sum(ms_sum) FILTER (WHERE t >= $8::timestamptz - interval '30 days'), sum(ms_count) FILTER (WHERE t >= $8::timestamptz - interval '30 days')
		FROM (`+rollups.Source(`SELECT unnest($1::uuid[])`, "$2", "$3", 4)+`) u WHERE NOT in_maintenance GROUP BY 1`,
		append(append([]any{ids, start, until}, parts.Args()...), now)...)
	if err != nil {
		return err
	}
	defer pr.Close()
	for pr.Next() {
		var id uuid.UUID
		var c [8]*int64
		var msSum, msCount *int64
		if err := pr.Scan(&id, &c[0], &c[1], &c[2], &c[3], &c[4], &c[5], &c[6], &c[7], &msSum, &msCount); err != nil {
			return err
		}
		mv := &v.Monitors[index[id]]
		for i, p := range periods {
			if p.days > v.HistoryDays {
				break
			}
			pct, _ := reports.Percent(int(deref(c[2*i+1])), int(deref(c[2*i])))
			mv.Uptime[p.key] = pct
		}
		if n := deref(msCount); n > 0 {
			avg := int(deref(msSum) / n)
			mv.AvgMs = &avg
		}
	}
	// Periods with no results at all still appear, as null (too few checks).
	for i := range v.Monitors {
		for _, p := range periods {
			if _, ok := v.Monitors[i].Uptime[p.key]; !ok && p.days <= v.HistoryDays {
				v.Monitors[i].Uptime[p.key] = nil
			}
		}
	}
	return pr.Err()
}

// incidents fills the incidents of the history shown, newest first, with the agency's updates and, when allowed, the kind of failure.
func (s *Service) incidents(ctx context.Context, v *View, link Resolved, ids []uuid.UUID, now time.Time) error {
	names := map[uuid.UUID]string{}
	for _, m := range v.Monitors {
		names[m.ID] = m.Name
	}
	// Incidents resolved before a monitor's stats reset are left out, as on its status pages.
	rows, err := s.pool.Query(ctx, `SELECT i.id, i.monitor_id, i.started_at, i.resolved_at, COALESCE(i.cause_category, ''), COALESCE(i.summary, '')
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		WHERE i.monitor_id = ANY($1) AND (i.resolved_at IS NULL OR i.resolved_at >= $2)
			AND (m.stats_since IS NULL OR i.resolved_at IS NULL OR i.resolved_at >= m.stats_since)
		ORDER BY i.started_at DESC LIMIT $3`,
		ids, now.AddDate(0, 0, -v.HistoryDays), maxIncidents)
	if err != nil {
		return err
	}
	var incidentIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var category, summary string
		in := Incident{Updates: []IncidentUpdate{}}
		if err := rows.Scan(&id, &in.MonitorID, &in.StartedAt, &in.ResolvedAt, &category, &summary); err != nil {
			rows.Close()
			return err
		}
		in.Monitor = names[in.MonitorID]
		if link.ShowCauses {
			in.Cause = CauseWords(category, summary)
		}
		incidentIDs = append(incidentIDs, id)
		v.Incidents = append(v.Incidents, in)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(incidentIDs) == 0 {
		return err
	}
	at := make(map[uuid.UUID]int, len(incidentIDs))
	for i, id := range incidentIDs {
		at[id] = i
	}
	ur, err := s.pool.Query(ctx, `SELECT incident_id, status, message, created_at FROM incident_updates
		WHERE incident_id = ANY($1) ORDER BY created_at DESC, id`, incidentIDs)
	if err != nil {
		return err
	}
	defer ur.Close()
	for ur.Next() {
		var id uuid.UUID
		var u IncidentUpdate
		if err := ur.Scan(&id, &u.Status, &u.Message, &u.PostedAt); err != nil {
			return err
		}
		v.Incidents[at[id]].Updates = append(v.Incidents[at[id]].Updates, u)
	}
	return ur.Err()
}

// HasMonitor reports whether a monitor is one the link shows now (it carries the link's tag), for report downloads.
func (s *Service) HasMonitor(ctx context.Context, link Resolved, monitorID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM monitor_tags mt JOIN monitors m ON m.id = mt.monitor_id
		WHERE mt.tag_id = $1 AND mt.monitor_id = $2 AND m.organization_id = $3 AND m.deleted_at IS NULL)`, link.TagID, monitorID, link.OrgID).Scan(&ok)
	return ok, err
}

var statusCodeRE = regexp.MustCompile(`\bHTTP (\d{3})\b`)

// CauseWords says what kind of failure an incident was, in fixed words, from its category (and, for an unexpected status, the code in the
// summary HawkEye wrote). Never the summary itself, which can name addresses.
func CauseWords(category, summary string) string {
	if category == "http_status" {
		if m := statusCodeRE.FindStringSubmatch(summary); m != nil {
			switch m[1][0] {
			case '5':
				return "Server error (" + m[1] + ")"
			case '4':
				return "Client error (" + m[1] + ")"
			}
			return "Unexpected status (" + m[1] + ")"
		}
		return "Unexpected status"
	}
	words := map[string]string{
		"dns": "Domain name lookup failed", "connect": "Connection refused or dropped", "tls": "Secure connection (TLS) failed",
		"timeout": "Timed out", "redirect": "Too many redirects", "blocked": "Address not permitted", "assertion": "Response check failed",
		"workflow_config": "Check couldn’t run as set up", "missed_ping": "Missed run", "job_failed": "Job reported a failure",
		"run_too_long": "Run didn’t finish in time", "other": "Request failed",
	}
	if w, ok := words[category]; ok {
		return w
	}
	return ""
}

func publicKind(kind string) string {
	if kind == "http" {
		return "website"
	}
	return kind
}

func state(enabled, maint bool, status string) string {
	switch {
	case !enabled:
		return "paused"
	case maint: // scheduled maintenance only, as status pages: a deploy's quiet period isn't announced
		return "maintenance"
	case status == "up" || status == "down":
		return status
	}
	return "unknown"
}

// overall summarizes the monitors, as status pages do: maintenance only when every monitor known is in maintenance.
func overall(states []string) string {
	down, maint, known := 0, 0, 0
	for _, st := range states {
		switch st {
		case "down":
			down++
			known++
		case "maintenance":
			maint++
		case "up":
			known++
		}
	}
	switch {
	case down > 0 && down == known && maint == 0:
		return "major_outage"
	case down > 0:
		return "partial_outage"
	case maint > 0 && known == 0:
		return "maintenance"
	}
	return "operational"
}

func dayStatus(pct *float64) string {
	switch {
	case pct == nil:
		return "none"
	case *pct >= 99.5:
		return "ok"
	case *pct >= 95:
		return "degraded"
	}
	return "down"
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
