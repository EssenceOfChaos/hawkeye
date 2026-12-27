package admin_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/admin"
	"hawkeye/internal/testutil"
	"hawkeye/internal/waitlist"
)

type fixture struct {
	pool *pgxpool.Pool
	org  uuid.UUID
	user uuid.UUID
}

func setup(t *testing.T) fixture {
	t.Helper()
	pool := testutil.NewPool(t)
	f := fixture{pool: pool}
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('Acme Corp') RETURNING id`).Scan(&f.org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = 'pro'`, f.org); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash) VALUES ('voter@example.com', 'x') RETURNING id`).Scan(&f.user); err != nil {
		t.Fatal(err)
	}
	return f
}

// vote records a vote on a new incident of a monitor named "Acme Billing" at a secret address.
func (f fixture) vote(t *testing.T, helpful bool, category, confidence string) {
	t.Helper()
	var mon, inc uuid.UUID
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'Acme Billing', 'https://secret.example.com', 60)
		RETURNING id`, f.org).Scan(&mon); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO incidents (monitor_id, started_at) VALUES ($1, now()) RETURNING id`, mon).Scan(&inc); err != nil {
		t.Fatal(err)
	}
	var facts any
	reason := any(nil)
	if !helpful {
		facts, reason = `{"monitor_kind":"multi-step API check","failing_step":{"name":"Log in to billing"}}`, "wrong_cause"
	}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO ai_analysis_feedback (incident_id, organization_id, user_id, requested_at, helpful, reason, category, confidence,
			likely_cause, evidence, next_step, model, facts)
		VALUES ($1, $2, $3, now(), $4, $5, $6, $7, 'cause', '["e"]', 'next', 'm', $8::jsonb)`, inc, f.org, f.user, helpful, reason, category, confidence, facts); err != nil {
		t.Fatal(err)
	}
}

func TestOverviewCountsVotesByCategoryAndConfidence(t *testing.T) {
	f := setup(t)
	for range 3 {
		f.vote(t, true, "dns", "high")
	}
	f.vote(t, false, "dns", "low")
	f.vote(t, false, "network", "low")
	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	if o.Feedback.AllTime != (admin.Tally{Helpful: 3, NotHelpful: 2}) || o.Feedback.Last30 != (admin.Tally{Helpful: 3, NotHelpful: 2}) {
		t.Fatalf("totals %+v %+v", o.Feedback.AllTime, o.Feedback.Last30)
	}
	if o.Feedback.ByCategory["dns"] != (admin.Tally{Helpful: 3, NotHelpful: 1}) || o.Feedback.ByCategory["network"] != (admin.Tally{NotHelpful: 1}) {
		t.Fatalf("by category %+v", o.Feedback.ByCategory)
	}
	if o.Feedback.ByConfidence["high"] != (admin.Tally{Helpful: 3}) || o.Feedback.ByConfidence["low"] != (admin.Tally{NotHelpful: 2}) {
		t.Fatalf("by confidence %+v", o.Feedback.ByConfidence)
	}
}

func TestOverviewMissesAreNewestFirstWithFactsAsSent(t *testing.T) {
	f := setup(t)
	f.vote(t, false, "dns", "low")
	f.vote(t, false, "network", "medium")
	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Feedback.Misses) != 2 || o.Feedback.Misses[0].Category != "network" || o.Feedback.Misses[0].Reason != "wrong_cause" {
		t.Fatalf("misses %+v", o.Feedback.Misses)
	}
	if !strings.Contains(string(o.Feedback.Misses[0].Facts), `"Log in to billing"`) || o.Feedback.Misses[0].Org != f.org.String()[:8] {
		t.Fatalf("miss %+v facts %s", o.Feedback.Misses[0], o.Feedback.Misses[0].Facts)
	}
}

func TestOverviewNeverCarriesNamesOrAddresses(t *testing.T) {
	f := setup(t)
	f.vote(t, false, "dns", "low")
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO waitlist_entries (feature, email, confirmed_at) VALUES ('browser_checks', 'w@example.com', now())`); err != nil {
		t.Fatal(err)
	}
	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(o)
	for _, secret := range []string{"Acme Billing", "secret.example.com", "Acme Corp", "w@example.com", "voter@example.com", f.org.String()} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the overview carries %q", secret)
		}
	}
	if !strings.Contains(string(raw), "Log in to billing") {
		t.Error("the facts must be shown exactly as sent, step names included")
	}
}

func TestGlanceCountsMonitorsByKindAndPaused(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, enabled) VALUES
		($1, 'a', 'https://a.example.com', 60, true), ($1, 'b', 'https://b.example.com', 60, false), ($1, 'c', 'https://c.example.com', 60, true)`, f.org); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() WHERE name = 'c'`); err != nil {
		t.Fatal(err)
	}
	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	if o.Glance.Monitors["http"] != (admin.MonitorCount{Active: 1, Paused: 1}) {
		t.Fatalf("monitors %+v", o.Glance.Monitors)
	}
	if o.Glance.Organizations != 1 || o.Glance.PayingByPlan["pro"] != 1 {
		t.Fatalf("organizations %d paying %+v", o.Glance.Organizations, o.Glance.PayingByPlan)
	}
}

func TestWaitlistCountsConfirmedPendingAndCustomers(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO waitlist_entries (feature, email, user_id, confirmed_at) VALUES
		('browser_checks', 'a@example.com', $1, now()), ('browser_checks', 'b@example.com', NULL, now()), ('browser_checks', 'c@example.com', NULL, NULL)`, f.user); err != nil {
		t.Fatal(err)
	}
	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, w := range o.Waitlist {
		if w.Key == "browser_checks" {
			found = true
			if w.Confirmed != 2 || w.Pending != 1 || w.Customers != 1 || w.Name == "" || w.Announcement != nil {
				t.Fatalf("%+v", w)
			}
		}
	}
	if !found || len(o.Waitlist) != len(waitlist.Features) {
		t.Fatalf("every waitlist feature is listed, with or without sign-ups: %+v", o.Waitlist)
	}
}

func TestOverviewImportCounts(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO imports (organization_id, source, expires_at, applied_at, created_at, gaps) VALUES
		($1, 'uptimerobot', now(), now(), now() - interval '1 day', '{"ping": {"items": 3, "moved": 1, "left": 2}, "keyword_case": {"items": 1}}'),
		($1, 'uptimerobot', now(), now(), now() - interval '2 days', '{"ping": {"items": 1, "left": 1}}'),
		($1, 'uptimerobot', now(), NULL, now() - interval '3 days', '{}'),
		($1, 'uptimerobot', now(), now(), now() - interval '60 days', '{"sms": {"items": 2}}'),
		($1, 'uptimerobot', now(), now(), now() - interval '120 days', '{"sms": {"items": 9}}')`, f.org); err != nil {
		t.Fatal(err)
	}
	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	l := o.Imports.Last30
	if l.Previewed != 3 || l.Applied != 2 {
		t.Fatalf("last 30 days: previewed %d applied %d", l.Previewed, l.Applied)
	}
	want := []admin.ReasonCount{{Source: "uptimerobot", Reason: "ping", Imports: 2, Items: 4, Moved: 1, Left: 3},
		{Source: "uptimerobot", Reason: "keyword_case", Imports: 1, Items: 1}}
	if len(l.Reasons) != 2 || l.Reasons[0] != want[0] || l.Reasons[1] != want[1] {
		t.Fatalf("last 30 days reasons %+v", l.Reasons)
	}
	n := o.Imports.Last90
	if n.Previewed != 4 || n.Applied != 3 || len(n.Reasons) != 3 || n.Reasons[2] != (admin.ReasonCount{Source: "uptimerobot", Reason: "sms", Imports: 1, Items: 2}) {
		t.Fatalf("last 90 days %+v", n)
	}
	raw, _ := json.Marshal(o)
	if !strings.Contains(string(raw), `"imports":{"last_30_days":{"previewed":3`) {
		t.Fatalf("JSON shape: %s", raw)
	}
}

// The same reason from two services is counted apart, and the runs of what couldn't move are added up.
func TestOverviewImportGapsBySource(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO imports (organization_id, source, expires_at, created_at, gaps) VALUES
		($1, 'uptimerobot', now(), now(), '{"ping": {"items": 1}}'),
		($1, 'checkly', now(), now(), '{"ping": {"items": 2}, "monitor_type_browser": {"items": 2, "runs": 5040}}'),
		($1, 'checkly', now(), now(), '{"monitor_type_browser": {"items": 1, "runs": 3000000000}}')`, f.org); err != nil {
		t.Fatal(err)
	}
	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	want := []admin.ReasonCount{{Source: "checkly", Reason: "monitor_type_browser", Imports: 2, Items: 3, Runs: 3000005040},
		{Source: "checkly", Reason: "ping", Imports: 1, Items: 2}, {Source: "uptimerobot", Reason: "ping", Imports: 1, Items: 1}}
	if !slices.Equal(o.Imports.Last30.Reasons, want) {
		t.Errorf("reasons %+v, want %+v", o.Imports.Last30.Reasons, want)
	}
}
