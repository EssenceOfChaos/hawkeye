package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hawkeye/internal/checks"
	"hawkeye/internal/packed"
	"hawkeye/internal/plans"
	"hawkeye/internal/rollups"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DB is satisfied by *pgxpool.Pool and pgx.Tx.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// MinChecksForUptime is the least number of completed checks needed before a percentage is shown.
const MinChecksForUptime = 5

// UptimeMethod names the metric so it is never mistaken for continuous measurement.
const UptimeMethod = "check_based"

// Uptime is check-based availability over a window:
//
//	uptime % = successful checks / completed checks x 100
//
// Only completed checks count. Paused periods, checks canceled by a shutdown, and periods when a check was
// late or never ran produce no result, so they are outside the denominator. The percentage is truncated
// (never rounded up) to three decimals so a window with failures cannot display as 100%. Below
// MinChecksForUptime completed checks no percentage is given.
type Uptime struct {
	From             time.Time `json:"from"`
	To               time.Time `json:"to"`
	Clamped          bool      `json:"clamped_to_retention"`
	TotalChecks      int       `json:"total_checks"`
	SuccessfulChecks int       `json:"successful_checks"`
	FailedChecks     int       `json:"failed_checks"`
	UptimePercent    *float64  `json:"uptime_percent"`
	InsufficientData bool      `json:"insufficient_data"`
	MinChecks        int       `json:"min_checks"`
	AvgResponseMs    *int      `json:"avg_response_ms"` // over successful checks
	// AvgTimings is the average timing breakdown over the successful checks that have one (website and API checks); nil when there are none.
	AvgTimings *AvgTimings `json:"avg_timings"`
	Method     string      `json:"method"`
}

// AvgTimings is the average of each phase of a check (checks.Timings), over Checks successful checks.
type AvgTimings struct {
	DNSMs     int `json:"dns_ms"`
	ConnectMs int `json:"connect_ms"`
	TLSMs     int `json:"tls_ms"`
	WaitMs    int `json:"wait_ms"`
	// OtherMs is the rest of the average response time: the client's own work and redirect handling. Set only when every successful check in
	// the range has a breakdown, since the average response time otherwise covers checks these averages don't.
	OtherMs *int `json:"other_ms"`
	Checks  int  `json:"checks"`
}

// Percent returns the truncated uptime percentage, or nil with insufficient=true when there is too little data.
func Percent(successful, total int) (pct *float64, insufficient bool) {
	if total < MinChecksForUptime {
		return nil, true
	}
	p := math.Floor(float64(successful)/float64(total)*100*1000) / 1000
	return &p, false
}

// source is the rollups.Source relation for a monitor, or for every live monitor of the organization, over r, and its arguments ($1 onward).
// detail is the shortest time the reader tells apart: under an hour only raw results are read, and under a day no daily totals.
func source(ctx context.Context, db DB, orgID uuid.UUID, monitorID *uuid.UUID, r Range, detail time.Duration) (string, []any, error) {
	parts := rollups.Parts{A: r.From, DaysFrom: r.From, DaysTo: r.From, B: r.From}
	if detail >= time.Hour {
		daily := rollups.NoDays
		if detail >= 24*time.Hour {
			daily = r.To
		}
		var err error
		if parts, err = rollups.SpanFor(ctx, db, r.From, r.To, daily); err != nil {
			return "", nil, err
		}
	}
	monitors := `SELECT id FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL`
	args := append([]any{orgID, r.From, r.To}, parts.Args()...)
	if monitorID != nil {
		monitors = `SELECT id FROM monitors WHERE organization_id = $1 AND id = $8`
		args = append(args, *monitorID)
	}
	return rollups.Source(monitors, "$2", "$3", 4), args, nil
}

// ComputeUptime aggregates check results in the range for a monitor, or for every live monitor of the organization.
func ComputeUptime(ctx context.Context, db DB, orgID uuid.UUID, monitorID *uuid.UUID, r Range) (Uptime, error) {
	src, args, err := source(ctx, db, orgID, monitorID, r, 24*time.Hour) // one sum, so whole days will do
	if err != nil {
		return Uptime{}, err
	}
	u := Uptime{From: r.From, To: r.To, Clamped: r.Clamped, MinChecks: MinChecksForUptime, Method: UptimeMethod}
	var avg *float64
	var sums [4]int64
	var phased, timed int
	var msSum int64
	err = db.QueryRow(ctx, `SELECT COALESCE(sum(checks), 0), COALESCE(sum(successes), 0), (sum(ms_sum)::numeric / NULLIF(sum(ms_count), 0))::float8,
			COALESCE(sum(dns_ms_sum), 0)::bigint, COALESCE(sum(connect_ms_sum), 0)::bigint, COALESCE(sum(tls_ms_sum), 0)::bigint, COALESCE(sum(wait_ms_sum), 0)::bigint,
			COALESCE(sum(phase_count), 0)::bigint, COALESCE(sum(ms_count), 0)::bigint, COALESCE(sum(ms_sum), 0)::bigint
		FROM (`+src+`) u WHERE NOT in_maintenance`, args...).
		Scan(&u.TotalChecks, &u.SuccessfulChecks, &avg, &sums[0], &sums[1], &sums[2], &sums[3], &phased, &timed, &msSum)
	if err != nil {
		return Uptime{}, err
	}
	u.FailedChecks = u.TotalChecks - u.SuccessfulChecks
	u.UptimePercent, u.InsufficientData = Percent(u.SuccessfulChecks, u.TotalChecks)
	if avg != nil {
		v := int(math.Round(*avg))
		u.AvgResponseMs = &v
	}
	if phased > 0 {
		a := func(sum int64) int { return int(math.Round(float64(sum) / float64(phased))) }
		u.AvgTimings = &AvgTimings{DNSMs: a(sums[0]), ConnectMs: a(sums[1]), TLSMs: a(sums[2]), WaitMs: a(sums[3]), Checks: phased}
		if phased == timed {
			other := max(0, a(msSum)-a(sums[0])-a(sums[1])-a(sums[2])-a(sums[3]))
			u.AvgTimings.OtherMs = &other
		}
	}
	return u, nil
}

// Point is one aggregated bucket of the response-time series.
type Point struct {
	Time   time.Time `json:"t"`
	AvgMs  *int      `json:"avg_ms"` // over successful checks; nil if the bucket had none
	MaxMs  *int      `json:"max_ms"`
	Checks int       `json:"checks"`
	Failed int       `json:"failed"`
}

// Series returns response times aggregated into buckets (at most MaxPoints), oldest first. Buckets without
// checks are omitted so charts show gaps honestly.
func Series(ctx context.Context, db DB, orgID uuid.UUID, monitorID *uuid.UUID, r Range) ([]Point, int, error) {
	bucket := BucketSeconds(r.To.Sub(r.From))
	// Totals fit inside a bucket only when it is whole hours, or whole days (buckets are epoch-aligned, like the hours and UTC days). Every bucket
	// of an hour or more is whole hours, and every one of a day or more whole days.
	src, args, err := source(ctx, db, orgID, monitorID, r, time.Duration(bucket)*time.Second)
	if err != nil {
		return nil, 0, err
	}
	args = append(args, float64(bucket))
	rows, err := db.Query(ctx, fmt.Sprintf(`SELECT to_timestamp(floor(extract(epoch FROM u.t) / $%[1]d) * $%[1]d) AS t,
			round(sum(ms_sum)::numeric / NULLIF(sum(ms_count), 0))::int, max(ms_max), sum(checks), sum(checks) - sum(successes)
		FROM (%[2]s) u
		GROUP BY 1 ORDER BY 1`, len(args), src), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Point{}
	for rows.Next() {
		var p Point
		if err := rows.Scan(&p.Time, &p.AvgMs, &p.MaxMs, &p.Checks, &p.Failed); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, bucket, rows.Err()
}

// Result is one row of check history.
type Result struct {
	ID             int64     `json:"id"`
	CheckedAt      time.Time `json:"checked_at"`
	Success        bool      `json:"success"`
	HTTPStatusCode *int      `json:"http_status_code"`
	ResponseTimeMs *int      `json:"response_time_ms"`
	ErrorCategory  *string   `json:"error_category"`
	ErrorSummary   *string   `json:"error_summary"`
	InMaintenance  bool      `json:"in_maintenance"` // recorded during a maintenance window; not counted in uptime
	Region         string    `json:"region"`         // where the check ran
	Recheck        bool      `json:"recheck"`        // an immediate re-check after a failure; decides the monitor's health, not counted in uptime
	// Timings is where the check's time went (website and API checks); null for other monitors and for results from before it was measured.
	Timings *checks.Timings `json:"timings"`
	// Steps is set for multi-step API checks: what each step that ran did (name, status, time, and why it failed). Null for other monitors.
	Steps json.RawMessage `json:"steps"`
	// TraceID is the trace ID the check sent in its traceparent header, for finding the request in the site's own tracing. Null unless the monitor
	// has trace context on.
	TraceID *string `json:"trace_id"`
	// TraceURL is the link to that trace in the customer's tracing tool: the monitor's trace link with the ID filled in. Null without both.
	TraceURL *string `json:"trace_url"`
}

// resultColumns are the columns of the history list, besides monitor_id, region and checked_at.
var resultColumns = []packed.Column{packed.ID, packed.Success, packed.HTTPStatusCode, packed.ResponseTimeMs, packed.ErrorCategory, packed.ErrorSummary,
	packed.InMaintenance, packed.Steps, packed.TraceID, packed.Recheck, packed.DNSMs, packed.ConnectMs, packed.TLSMs, packed.WaitMs, packed.Redirects}

// Results returns one page of a monitor's check history (newest first) and the total in the range. Results older than a few days are read from
// their packed days (internal/packed), so the page's days are found first and only those are unpacked.
func Results(ctx context.Context, db DB, orgID, monitorID uuid.UUID, r Range, limit, offset int) ([]Result, int, error) {
	out := []Result{}
	// A monitor's stats reset (monitors.stats_since) starts its history, as it does in rollups.Source.
	var traceURL string
	var from time.Time
	err := db.QueryRow(ctx, `SELECT COALESCE(trace_url, ''), greatest($3::timestamptz, stats_since) FROM monitors WHERE id = $1 AND organization_id = $2`,
		monitorID, orgID, r.From).Scan(&traceURL, &from)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	days, err := resultDays(ctx, db, monitorID, from, r.To)
	if err != nil {
		return nil, 0, err
	}
	// The days the page falls on, and how many results of the newest of them come before it.
	var total int
	var first, last *resultDay
	skip := offset
	for i := range days {
		if d := &days[i]; total+d.n > offset && total < offset+limit {
			if first == nil {
				first, skip = d, offset-total
			}
			last = d
		}
		total += days[i].n
	}
	if first == nil {
		return out, total, nil
	}
	lo, hi := last.day, first.day.Add(24*time.Hour)
	if lo.Before(from) {
		lo = from
	}
	if hi.After(r.To) {
		hi = r.To
	}
	names := make([]string, len(resultColumns))
	for i, c := range resultColumns {
		names[i] = string(c)
	}
	cols := "region, checked_at, " + strings.Join(names, ", ")
	const newest = ` ORDER BY checked_at DESC, id DESC LIMIT $4::int + $5::int`
	rows, err := db.Query(ctx, `SELECT `+cols+` FROM (
			(SELECT `+cols+` FROM check_results WHERE monitor_id = $1 AND checked_at >= $2 AND checked_at < $3`+newest+`)
			UNION ALL
			(SELECT `+cols+` FROM (`+packed.Rows("check_results_packed p", "p.monitor_id = $1", "$2", "$3", resultColumns...)+`) older`+newest+`)) u
		ORDER BY checked_at DESC, id DESC LIMIT $4::int OFFSET $5::int`, monitorID, lo, hi, limit, skip)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Result
		var code *int16
		var tm [5]*int
		if err := rows.Scan(&x.Region, &x.CheckedAt, &x.ID, &x.Success, &code, &x.ResponseTimeMs, &x.ErrorCategory, &x.ErrorSummary, &x.InMaintenance, &x.Steps, &x.TraceID, &x.Recheck,
			&tm[0], &tm[1], &tm[2], &tm[3], &tm[4]); err != nil {
			return nil, 0, err
		}
		if x.TraceID != nil {
			if link := checks.TraceLink(traceURL, *x.TraceID); link != "" {
				x.TraceURL = &link
			}
		}
		if tm[3] != nil {
			x.Timings = &checks.Timings{DNSMs: deref(tm[0]), ConnectMs: deref(tm[1]), TLSMs: deref(tm[2]), WaitMs: *tm[3], Redirects: deref(tm[4])}
		}
		if code != nil {
			c := int(*code)
			x.HTTPStatusCode = &c
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}

// resultDay is how many of a monitor's results were checked on a UTC day.
type resultDay struct {
	day time.Time
	n   int
}

// resultDays counts a monitor's results in [from, to) by UTC day, newest first. A packed day inside the range knows its number; only one the range
// starts or ends in is unpacked to count.
func resultDays(ctx context.Context, db DB, monitorID uuid.UUID, from, to time.Time) ([]resultDay, error) {
	const inside = `(p.day::timestamp AT TIME ZONE 'UTC' >= $2::timestamptz AND (p.day + 1)::timestamp AT TIME ZONE 'UTC' <= $3::timestamptz)`
	rows, err := db.Query(ctx, `SELECT day::timestamp AT TIME ZONE 'UTC', sum(n)::int FROM (
			SELECT (checked_at AT TIME ZONE 'UTC')::date AS day, count(*) AS n FROM check_results
				WHERE monitor_id = $1 AND checked_at >= $2 AND checked_at < $3 GROUP BY 1
			UNION ALL SELECT p.day, p.n FROM check_results_packed p WHERE p.monitor_id = $1 AND `+inside+`
			UNION ALL SELECT (checked_at AT TIME ZONE 'UTC')::date, count(*) FROM (`+
		packed.Rows("check_results_packed p", "p.monitor_id = $1 AND NOT "+inside, "$2", "$3")+`) edges GROUP BY 1) days
		GROUP BY 1 ORDER BY 1 DESC`, monitorID, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (d resultDay, err error) {
		err = row.Scan(&d.day, &d.n)
		return d, err
	})
}

// MonitorCounts summarizes current monitor states.
type MonitorCounts struct {
	Total   int `json:"total"`
	Up      int `json:"up"`
	Down    int `json:"down"`
	Pending int `json:"pending"` // enabled, no confirmed state yet
	Paused  int `json:"paused"`
}

// Summary is the dashboard headline data.
type Summary struct {
	Monitors      MonitorCounts `json:"monitors"`
	OpenIncidents int           `json:"open_incidents"`
	Uptime        Uptime        `json:"uptime"`
	// Certificates lists up to five enabled HTTPS monitors whose certificate expires within 30 days (or already has), soonest first.
	Certificates []CertificateAlert `json:"certificates"`
	// CertificatesTracked is how many enabled monitors have a known certificate expiry (so the dashboard can say "all good").
	CertificatesTracked int `json:"certificates_tracked"`
	// Domains lists up to five tracked domains whose registration expires within 30 days (or already has), soonest first.
	Domains []DomainAlert `json:"domains"`
	// DomainsTracked is how many domains have a known expiry date.
	DomainsTracked int       `json:"domains_tracked"`
	GeneratedAt    time.Time `json:"generated_at"`
}

// DomainAlert is one domain registration that needs attention soon.
type DomainAlert struct {
	DomainID      uuid.UUID `json:"domain_id"`
	Name          string    `json:"name"`
	ExpiresAt     time.Time `json:"expires_at"`
	DaysRemaining int       `json:"days_remaining"`
	Status        string    `json:"status"` // expiring or expired
}

// CertificateAlert is one certificate that needs attention soon.
type CertificateAlert struct {
	MonitorID     uuid.UUID `json:"monitor_id"`
	MonitorName   string    `json:"monitor_name"`
	ExpiresAt     time.Time `json:"expires_at"`
	DaysRemaining int       `json:"days_remaining"`
	Status        string    `json:"status"` // expiring or expired
}

func DashboardSummary(ctx context.Context, db DB, orgID uuid.UUID, r Range, now time.Time) (Summary, error) {
	s := Summary{GeneratedAt: now.UTC()}
	err := db.QueryRow(ctx, `SELECT count(*),
			count(*) FILTER (WHERE enabled AND NOT plan_paused AND current_status = 'up'),
			count(*) FILTER (WHERE enabled AND NOT plan_paused AND current_status = 'down'),
			count(*) FILTER (WHERE enabled AND NOT plan_paused AND current_status = 'unknown'),
			count(*) FILTER (WHERE NOT enabled OR plan_paused)
		FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL`, orgID).
		Scan(&s.Monitors.Total, &s.Monitors.Up, &s.Monitors.Down, &s.Monitors.Pending, &s.Monitors.Paused)
	if err != nil {
		return s, err
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		WHERE m.organization_id = $1 AND m.deleted_at IS NULL AND i.status = 'open'`, orgID).Scan(&s.OpenIncidents); err != nil {
		return s, err
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL AND enabled AND ssl_expires_at IS NOT NULL`,
		orgID).Scan(&s.CertificatesTracked); err != nil {
		return s, err
	}
	s.Certificates = []CertificateAlert{}
	rows, err := db.Query(ctx, `SELECT id, name, ssl_expires_at FROM monitors
		WHERE organization_id = $1 AND deleted_at IS NULL AND enabled AND ssl_expires_at IS NOT NULL AND ssl_expires_at <= $2::timestamptz + interval '30 days'
		ORDER BY ssl_expires_at, id LIMIT 5`, orgID, now)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var c CertificateAlert
		if err := rows.Scan(&c.MonitorID, &c.MonitorName, &c.ExpiresAt); err != nil {
			return s, err
		}
		c.DaysRemaining, c.Status = checks.SSLDaysRemaining(c.ExpiresAt, now), checks.SSLStatus(c.ExpiresAt, now)
		s.Certificates = append(s.Certificates, c)
	}
	if err := rows.Err(); err != nil {
		return s, err
	}
	rows.Close()
	if err := summarizeDomains(ctx, db, orgID, now, &s); err != nil {
		return s, err
	}
	s.Uptime, err = ComputeUptime(ctx, db, orgID, nil, r)
	return s, err
}

// summarizeDomains fills in the domain part of the summary. Only domains within the plan's limit count: the rest are not looked up.
func summarizeDomains(ctx context.Context, db DB, orgID uuid.UUID, now time.Time, s *Summary) error {
	s.Domains = []DomainAlert{}
	p, err := plans.EffectivePlan(ctx, db, orgID)
	if err != nil {
		return err
	}
	const tracked = `SELECT id, name, expires_at FROM (SELECT id, name, status, expires_at, row_number() OVER (ORDER BY created_at, id) AS rank
		FROM domains WHERE organization_id = $1) d WHERE rank <= $2 AND status = 'known'`
	if err := db.QueryRow(ctx, `SELECT count(*) FROM (`+tracked+`) t`, orgID, p.MaxDomains).Scan(&s.DomainsTracked); err != nil {
		return err
	}
	rows, err := db.Query(ctx, tracked+` AND expires_at <= $3::timestamptz + interval '30 days' ORDER BY expires_at, id LIMIT 5`, orgID, p.MaxDomains, now)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d DomainAlert
		if err := rows.Scan(&d.DomainID, &d.Name, &d.ExpiresAt); err != nil {
			return err
		}
		d.DaysRemaining, d.Status = checks.SSLDaysRemaining(d.ExpiresAt, now), checks.SSLStatus(d.ExpiresAt, now)
		s.Domains = append(s.Domains, d)
	}
	return rows.Err()
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
