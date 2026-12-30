package milestones_test

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/metrics"
	"hawkeye/internal/milestones"
	"hawkeye/internal/rollups"
	"hawkeye/internal/testutil"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func org(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func member(t *testing.T, pool *pgxpool.Pool, orgID uuid.UUID, addr string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash, email_verified_at) VALUES ($1, 'x', now()) RETURNING id`, addr).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'member')`, orgID, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// monitor adds a monitor created age ago.
func monitor(t *testing.T, pool *pgxpool.Pool, orgID uuid.UUID, age time.Duration, enabled bool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, created_at, enabled)
		VALUES ($1, 'Shop', 'https://shop.example.com', 60, now() - $2::interval, $3) RETURNING id`, orgID, age, enabled).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func kinds(t *testing.T, pool *pgxpool.Pool, orgID uuid.UUID) map[string]map[string]any {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT kind, detail FROM milestones WHERE organization_id = $1`, orgID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]map[string]any{}
	for rows.Next() {
		var k string
		var d map[string]any
		if err := rows.Scan(&k, &d); err != nil {
			t.Fatal(err)
		}
		out[k] = d
	}
	return out
}

func TestEachMemberIsShownEachMilestoneOnceWithinTheRules(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := t.Context()
	svc := milestones.NewService(pool)
	acme := org(t, pool, "Acme")
	ann := member(t, pool, acme, "ann@example.com")
	bob := member(t, pool, acme, "bob@example.com")
	other := org(t, pool, "Other")
	now := time.Now()

	if m, err := svc.Next(ctx, ann, acme, now); err != nil || m != nil {
		t.Fatalf("nothing reached yet: %v %v", m, err)
	}
	if err := milestones.RecordFirstMonitor(ctx, pool, acme); err != nil {
		t.Fatal(err)
	}
	if err := milestones.RecordFirstMonitor(ctx, pool, acme); err != nil {
		t.Fatalf("recording it again is a no-op: %v", err)
	}
	m, err := svc.Next(ctx, ann, acme, now)
	if err != nil || m == nil || m.Kind != milestones.KindFirstMonitor {
		t.Fatalf("first monitor: %+v %v", m, err)
	}
	if m2, _ := svc.Next(ctx, ann, other, now); m2 != nil {
		t.Fatalf("another organization's milestone: %+v", m2)
	}

	// Once shown, it isn't shown again to that person; the other member still gets it.
	if err := svc.View(ctx, ann, acme, m.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.View(ctx, ann, acme, m.ID, milestones.ActionSharedX); err != nil {
		t.Fatal(err)
	}
	if err := svc.View(ctx, ann, acme, m.ID, ""); err != nil {
		t.Fatal(err)
	}
	var action string
	pool.QueryRow(ctx, `SELECT action FROM milestone_views WHERE milestone_id = $1 AND user_id = $2`, m.ID, ann).Scan(&action)
	if action != milestones.ActionSharedX {
		t.Fatalf("showing it again must not erase the share: %q", action)
	}
	if m2, _ := svc.Next(ctx, ann, acme, now); m2 != nil {
		t.Fatalf("shown twice: %+v", m2)
	}
	if m2, _ := svc.Next(ctx, bob, acme, now); m2 == nil || m2.ID != m.ID {
		t.Fatalf("Bob hasn't seen it: %+v", m2)
	}

	// Errors: another organization's milestone, an unknown action.
	if err := svc.View(ctx, ann, other, m.ID, ""); !errors.Is(err, milestones.ErrNotFound) {
		t.Fatalf("other organization: %v", err)
	}
	if err := svc.View(ctx, ann, acme, m.ID, "posted"); !errors.Is(err, milestones.ErrInvalidAction) {
		t.Fatalf("bad action: %v", err)
	}

	// A week between cards: the 30-day milestone waits until Ann's last card is a week old.
	pool.Exec(ctx, `INSERT INTO milestones (organization_id, kind) VALUES ($1, 'days_30')`, acme)
	if m2, _ := svc.Next(ctx, ann, acme, now); m2 != nil {
		t.Fatalf("within a week of the last card: %+v", m2)
	}
	later := now.Add(milestones.Gap + time.Hour)
	if m2, _ := svc.Next(ctx, ann, acme, later); m2 == nil || m2.Kind != milestones.KindDays30 {
		t.Fatalf("a week later: %+v", m2)
	}
	// 100 days replaces 30 when both are waiting.
	pool.Exec(ctx, `INSERT INTO milestones (organization_id, kind) VALUES ($1, 'days_100')`, acme)
	if m2, _ := svc.Next(ctx, ann, acme, later); m2 == nil || m2.Kind != milestones.KindDays100 {
		t.Fatalf("100 days wins: %+v", m2)
	}
	// Never during an open incident.
	mon := monitor(t, pool, acme, time.Hour, true)
	pool.Exec(ctx, `INSERT INTO incidents (monitor_id, started_at, status) VALUES ($1, now(), 'open')`, mon)
	if m2, _ := svc.Next(ctx, ann, acme, later); m2 != nil {
		t.Fatalf("during an open incident: %+v", m2)
	}
	pool.Exec(ctx, `UPDATE incidents SET status = 'resolved', resolved_at = now()`)
	// Too old: news, not history.
	if m2, _ := svc.Next(ctx, ann, acme, now.Add(milestones.ShowFor+time.Hour)); m2 != nil {
		t.Fatalf("more than two weeks old: %+v", m2)
	}
	// Turned off.
	if err := svc.SetEnabled(ctx, ann, false); err != nil {
		t.Fatal(err)
	}
	if on, _ := svc.Enabled(ctx, ann); on {
		t.Fatal("still on")
	}
	if m2, _ := svc.Next(ctx, ann, acme, later); m2 != nil {
		t.Fatalf("turned off: %+v", m2)
	}
	svc.SetEnabled(ctx, ann, true)
	if m2, _ := svc.Next(ctx, ann, acme, later); m2 == nil {
		t.Fatal("turned back on")
	}
}

func TestTheJobFindsDaysOfMonitoringAndTheFirstResolvedIncident(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := t.Context()
	job := milestones.NewJob(pool, time.Hour, quiet)

	veteran := org(t, pool, "Veteran")
	monitor(t, pool, veteran, 101*24*time.Hour, true)
	month := org(t, pool, "Month")
	monitor(t, pool, month, 31*24*time.Hour, true)
	monitor(t, pool, month, 2*24*time.Hour, true)
	paused := org(t, pool, "Paused") // old enough, but nothing is being checked
	monitor(t, pool, paused, 40*24*time.Hour, false)
	young := org(t, pool, "Young")
	youngMon := monitor(t, pool, young, 5*24*time.Hour, true)
	// Young's first incident lasted 14 minutes; an earlier one closed by a plan change doesn't count, and neither does a later one.
	pool.Exec(ctx, `INSERT INTO incidents (monitor_id, started_at, resolved_at, status, stopped_reason)
		VALUES ($1, now() - interval '3 days', now() - interval '3 days' + interval '5 minutes', 'resolved', 'plan')`, youngMon)
	var first uuid.UUID
	pool.QueryRow(ctx, `INSERT INTO incidents (monitor_id, started_at, resolved_at, status)
		VALUES ($1, now() - interval '2 days', now() - interval '2 days' + interval '14 minutes', 'resolved') RETURNING id`, youngMon).Scan(&first)
	pool.Exec(ctx, `INSERT INTO incidents (monitor_id, started_at, resolved_at, status)
		VALUES ($1, now() - interval '1 day', now() - interval '1 day' + interval '1 hour', 'resolved')`, youngMon)

	if _, err := job.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	got := kinds(t, pool, veteran)
	if _, ok := got[milestones.KindDays100]; !ok || len(got) != 3 { // first monitor, 30 and 100 days
		t.Fatalf("veteran: %v", got)
	}
	if got := kinds(t, pool, month); len(got) != 2 || got[milestones.KindDays30] == nil {
		t.Fatalf("month: %v", got)
	}
	if got := kinds(t, pool, paused); len(got) != 1 {
		t.Fatalf("paused only has its first monitor: %v", got)
	}
	inc := kinds(t, pool, young)[milestones.KindFirstIncidentResolved]
	if inc == nil || inc["incident_id"] != first.String() || inc["seconds"] != float64(14*60) {
		t.Fatalf("first incident: %v", inc)
	}
	// A second pass records nothing new.
	if n, err := job.RunOnce(ctx); err != nil || n != 0 {
		t.Fatalf("second pass: %d %v", n, err)
	}
}

// Thirty days of hourly checks for a monitor, failing at the given hours, added up by the real rollup job.
func history(t *testing.T, pool *pgxpool.Pool, mon uuid.UUID, now time.Time, days int, failAt ...int) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `INSERT INTO check_results (monitor_id, checked_at, finished_at, success, response_time_ms)
		SELECT $1, $2::timestamptz - g * interval '1 hour', $2::timestamptz - g * interval '1 hour', NOT coalesce(g = ANY($4::int[]), false), 200
		FROM generate_series(1, $3 * 24) g`, mon, now, days, failAt); err != nil {
		t.Fatal(err)
	}
}

func rollUp(t *testing.T, pool *pgxpool.Pool, now time.Time) {
	t.Helper()
	r := rollups.NewJob(pool, rollups.JobConfig{Chunk: 40 * 24 * time.Hour, Now: func() time.Time { return now }}, metrics.New(), quiet)
	for {
		more, err := r.Step(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
}

func TestUptimeIsOnlyClaimedOverAFullMonthOfHistoryOnAPlanThatKeepsIt(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Hour)
	setPlan := func(orgID uuid.UUID, code string) {
		if _, err := pool.Exec(ctx, `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`, orgID, code); err != nil {
			t.Fatal(err)
		}
	}
	perfect := org(t, pool, "Perfect") // Pro, 31 days without a failure
	setPlan(perfect, "pro")
	history(t, pool, monitor(t, pool, perfect, 40*24*time.Hour, true), now, 31)
	flaky := org(t, pool, "Flaky") // Pro, one failure in 744 checks: 99.86%
	setPlan(flaky, "pro")
	history(t, pool, monitor(t, pool, flaky, 40*24*time.Hour, true), now, 31, 100)
	free := org(t, pool, "Free") // perfect, but the Free plan keeps a week of history
	history(t, pool, monitor(t, pool, free, 40*24*time.Hour, true), now, 31)
	upgraded := org(t, pool, "Upgraded") // Pro now, but only 10 days of history left from its Free days
	setPlan(upgraded, "pro")
	history(t, pool, monitor(t, pool, upgraded, 40*24*time.Hour, true), now, 10)
	// Pro and perfect, but one of its two monitors had its stats reset 10 days ago: its uptime counts only from then, so not a full month yet.
	reset := org(t, pool, "Reset")
	setPlan(reset, "pro")
	history(t, pool, monitor(t, pool, reset, 40*24*time.Hour, true), now, 31)
	fresh := monitor(t, pool, reset, 40*24*time.Hour, true)
	history(t, pool, fresh, now, 31)
	if _, err := pool.Exec(ctx, `UPDATE monitors SET stats_since = $2 WHERE id = $1`, fresh, now.Add(-10*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	rollUp(t, pool, now.Add(30*time.Minute))

	job := milestones.NewJob(pool, time.Hour, quiet).WithClock(func() time.Time { return now })
	if _, err := job.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	up := kinds(t, pool, perfect)[milestones.KindUptime]
	if up == nil || up["percent"] != float64(100) || up["checks"].(float64) < milestones.UptimeMinChecksFor100 {
		t.Fatalf("perfect: %v", up)
	}
	for name, id := range map[string]uuid.UUID{"flaky": flaky, "free": free, "upgraded": upgraded, "reset": reset} {
		if _, ok := kinds(t, pool, id)[milestones.KindUptime]; ok {
			t.Errorf("%s got the uptime milestone", name)
		}
	}
}

func TestUptimeQualifies(t *testing.T) {
	p := func(v float64) *float64 { return &v }
	for _, c := range []struct {
		total, failed int
		percent       *float64
		want          float64
		ok            bool
	}{
		{720, 0, p(100), 100, true},                                    // one check an hour, none failed
		{719, 0, p(100), 0, false},                                     // too few checks
		{8640, 1, p(99.988), 0, false},                                 // 5-minute checks: one failure is already below 99.99
		{43200, 4, p(99.990), 99.990, true},                            // 1-minute checks: four failures is still 99.99
		{43200, 5, p(99.988), 0, false},                                // five is not
		{9999, 0, p(100), 100, true},                                   // no failures counts at any volume above the minimum
		{milestones.UptimeMinChecksFor9999, 1, p(99.99), 99.99, true},  // the 99.99 rule at its threshold
		{milestones.UptimeMinChecksFor9999 - 1, 0, p(100), 100, true},  // and 100 below it
		{milestones.UptimeMinChecksFor9999 - 1, 1, p(99.99), 0, false}, // but a failure below it is not 99.99
	} {
		got, ok := milestones.UptimeQualifies(c.total, c.failed, c.percent)
		if got != c.want || ok != c.ok {
			t.Errorf("%d checks, %d failed: got %v %v, want %v %v", c.total, c.failed, got, ok, c.want, c.ok)
		}
	}
}

// Until someone verifies their address they get no alerts, so asking them to recommend HawkEye can wait.
func TestNoCardBeforeTheAddressIsVerified(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := milestones.NewService(pool)
	o := org(t, pool, "o")
	u := member(t, pool, o, "new@example.com")
	if err := milestones.RecordFirstMonitor(t.Context(), pool, o); err != nil {
		t.Fatal(err)
	}
	for _, verified := range []bool{false, true} {
		if _, err := pool.Exec(t.Context(), `UPDATE users SET email_verified_at = CASE WHEN $2 THEN now() END WHERE id = $1`, u, verified); err != nil {
			t.Fatal(err)
		}
		m, err := svc.Next(t.Context(), u, o, time.Now())
		if err != nil || (m != nil) != verified {
			t.Fatalf("verified %v: milestone %v, error %v", verified, m, err)
		}
	}
}
