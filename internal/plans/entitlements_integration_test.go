package plans_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/plans"
	"hawkeye/internal/testutil"
)

func newOrg(t *testing.T, pool *pgxpool.Pool, planCode, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status)
		SELECT $1, id, $3 FROM plans WHERE code = $2`, id, planCode, status); err != nil {
		t.Fatal(err)
	}
	return id
}

func addMonitors(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, n int) {
	t.Helper()
	for range n {
		if _, err := pool.Exec(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds)
			VALUES ($1, 'm', 'https://example.com', 300)`, org); err != nil {
			t.Fatal(err)
		}
	}
}

func addMembers(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, n int) {
	t.Helper()
	for range n {
		if _, err := pool.Exec(t.Context(), `WITH u AS (INSERT INTO users (email, password_hash) VALUES ($2, 'x') RETURNING id)
			INSERT INTO organization_members (organization_id, user_id, role) SELECT $1, id, 'member' FROM u`, org, uuid.NewString()+"@example.com"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEntitlementsByPlanAndStatus(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("http://app.test")
	ctx := t.Context()

	cases := []struct {
		plan, status string
		monitors     int
		interval     int
		retention    int
		export       bool
	}{
		{"free", "active", 5, 300, 7, false},
		{"pro", "active", 50, 60, 90, true},
		{"pro", "trialing", 50, 60, 90, true},
		{"pro", "past_due", 50, 60, 90, true},
		{"agency", "active", 200, 30, 365, true},
		{"pro", "canceled", 5, 300, 7, false},      // falls back to free
		{"agency", "incomplete", 5, 300, 7, false}, // checkout without payment grants nothing
	}
	for _, c := range cases {
		org := newOrg(t, pool, c.plan, c.status)
		if n, _ := svc.GetMonitorLimit(ctx, pool, org); n != c.monitors {
			t.Errorf("%s/%s monitors=%d want %d", c.plan, c.status, n, c.monitors)
		}
		if n, _ := svc.GetMinimumCheckInterval(ctx, pool, org); n != c.interval {
			t.Errorf("%s/%s interval=%d want %d", c.plan, c.status, n, c.interval)
		}
		if n, _ := svc.GetHistoryRetention(ctx, pool, org); n != c.retention {
			t.Errorf("%s/%s retention=%d want %d", c.plan, c.status, n, c.retention)
		}
		if ok, _ := svc.CanExportReports(ctx, pool, org); ok != c.export {
			t.Errorf("%s/%s export=%v want %v", c.plan, c.status, ok, c.export)
		}
	}
}

func TestOrganizationWithoutSubscriptionIsFree(t *testing.T) {
	pool := testutil.NewPool(t)
	var org uuid.UUID
	_ = pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org)
	n, err := plans.NewService("").GetMonitorLimit(t.Context(), pool, org)
	if err != nil || n != 5 {
		t.Fatalf("got %d %v", n, err)
	}
}

func TestCanCreateMonitorLimitAndUpgradeHint(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("http://app.test")
	org := newOrg(t, pool, "free", "active")

	addMonitors(t, pool, org, 4)
	if err := svc.CanCreateMonitor(t.Context(), pool, org); err != nil {
		t.Fatalf("4/5 should be allowed: %v", err)
	}
	addMonitors(t, pool, org, 1)
	err := svc.CanCreateMonitor(t.Context(), pool, org)
	var le *plans.LimitError
	if !errors.As(err, &le) || le.Limit != 5 || le.Used != 5 || le.Next == nil || le.Next.Code != "pro" ||
		le.UpgradeURL != "http://app.test/billing" {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func TestDeletedMonitorsDoNotCount(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("")
	org := newOrg(t, pool, "free", "active")
	addMonitors(t, pool, org, 5)
	_, _ = pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() WHERE id = (SELECT id FROM monitors LIMIT 1)`)
	if err := svc.CanCreateMonitor(t.Context(), pool, org); err != nil {
		t.Fatalf("soft-deleted monitor should free a slot: %v", err)
	}
}

func TestDowngradeKeepsMonitorsButBlocksCreation(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("http://app.test")
	org := newOrg(t, pool, "pro", "active")
	addMonitors(t, pool, org, 8)

	_, _ = pool.Exec(t.Context(), `UPDATE subscriptions SET status = 'canceled' WHERE organization_id = $1`, org)

	var n int
	_ = pool.QueryRow(t.Context(), `SELECT count(*) FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL`, org).Scan(&n)
	if n != 8 {
		t.Fatalf("downgrade must not delete monitors, have %d", n)
	}
	err := svc.CanCreateMonitor(t.Context(), pool, org)
	var le *plans.LimitError
	if !errors.As(err, &le) || le.Used != 8 || le.Limit != 5 {
		t.Fatalf("expected over-limit error, got %#v", err)
	}
	u, err := svc.Usage(t.Context(), pool, org)
	if err != nil || !u.OverLimit || u.MonitorsUsed != 8 || u.MonitorLimit != 5 {
		t.Fatalf("usage: %+v %v", u, err)
	}
}

func TestCheckIntervalAndTeamLimits(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("")
	free := newOrg(t, pool, "free", "active")
	var le *plans.LimitError
	if err := svc.CheckInterval(t.Context(), pool, free, 60); !errors.As(err, &le) || le.Kind != plans.LimitCheckInterval || le.Limit != 300 {
		t.Fatalf("free should reject 60s: %v", err)
	}
	if err := svc.CheckInterval(t.Context(), pool, free, 300); err != nil {
		t.Fatal(err)
	}
	var uid uuid.UUID
	_ = pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash) VALUES ('a@b.co','x') RETURNING id`).Scan(&uid)
	_, _ = pool.Exec(t.Context(), `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1,$2,'owner')`, free, uid)
	if err := svc.CanAddTeamMember(t.Context(), pool, free); !errors.As(err, &le) || le.Kind != plans.LimitTeamMembers {
		t.Fatalf("free allows 1 member: %v", err)
	}
	pro := newOrg(t, pool, "pro", "active")
	for used := range 3 {
		if err := svc.CanAddTeamMember(t.Context(), pool, pro); err != nil {
			t.Fatalf("pro with %d members: %v", used, err)
		}
		addMembers(t, pool, pro, 1)
	}
	if err := svc.CanAddTeamMember(t.Context(), pool, pro); !errors.As(err, &le) || le.Kind != plans.LimitTeamMembers || le.Limit != 3 {
		t.Fatalf("pro allows 3 members: %v", err)
	}
	agency := newOrg(t, pool, "agency", "active")
	if err := svc.CanAddTeamMember(t.Context(), pool, agency); err != nil {
		t.Fatal(err)
	}
}

// A smaller plan never removes anyone: the people stay, and nobody new can be invited.
func TestMembersStayWhenThePlanShrinks(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("")
	for _, c := range []struct {
		from, to       string
		members, limit int
	}{{"agency", "pro", 4, 3}, {"pro", "free", 3, 1}} {
		org := newOrg(t, pool, c.from, "active")
		addMembers(t, pool, org, c.members)
		if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = $2) WHERE organization_id = $1`, org, c.to); err != nil {
			t.Fatal(err)
		}
		var le *plans.LimitError
		if err := svc.CanInviteTeamMember(t.Context(), pool, org); !errors.As(err, &le) || le.Kind != plans.LimitTeamMembers || le.Limit != c.limit {
			t.Errorf("%s to %s: inviting should be refused at %d: %v", c.from, c.to, c.limit, err)
		}
		var n int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM organization_members WHERE organization_id = $1`, org).Scan(&n); err != nil || n != c.members {
			t.Errorf("%s to %s: %d members, want %d (%v)", c.from, c.to, n, c.members, err)
		}
	}
}

func TestEffectivePlansAgreesWithEffectivePlanForEachOrganization(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := t.Context()
	orgs := []uuid.UUID{
		newOrg(t, pool, "pro", "active"),
		newOrg(t, pool, "agency", "trialing"),
		newOrg(t, pool, "pro", "past_due"),
		newOrg(t, pool, "pro", "canceled"),   // falls back to Free
		newOrg(t, pool, "pro", "incomplete"), // falls back to Free
	}
	var bare uuid.UUID // no subscription at all: Free
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&bare); err != nil {
		t.Fatal(err)
	}
	orgs = append(orgs, bare, orgs[0]) // a repeated id is harmless

	got, err := plans.EffectivePlans(ctx, pool, orgs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(orgs)-1 {
		t.Fatalf("got plans for %d organizations, want %d", len(got), len(orgs)-1)
	}
	for _, org := range orgs {
		want, err := plans.EffectivePlan(ctx, pool, org)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got[org], want) {
			t.Errorf("org %s: EffectivePlans gave %q, EffectivePlan gives %q", org, got[org].Code, want.Code)
		}
	}
	if empty, err := plans.EffectivePlans(ctx, pool, nil); err != nil || len(empty) != 0 {
		t.Errorf("no organizations: %v, %v", empty, err)
	}
}

func TestCanUseTCP(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("http://app.test")

	cases := []struct {
		plan, status string
		allowed      bool
	}{
		{"free", "active", false},
		{"pro", "active", true},
		{"agency", "active", true},
		{"pro", "trialing", true},
		{"pro", "canceled", false},      // a lapsed paid subscription falls back to Free
		{"agency", "incomplete", false}, // checkout without payment grants nothing
	}
	for _, c := range cases {
		org := newOrg(t, pool, c.plan, c.status)
		err := svc.CanUseTCP(t.Context(), pool, org)
		if c.allowed {
			if err != nil {
				t.Errorf("%s/%s: want nil, got %v", c.plan, c.status, err)
			}
			continue
		}
		var le *plans.LimitError
		if !errors.As(err, &le) || le.Kind != plans.LimitTCP {
			t.Errorf("%s/%s: want a %q *LimitError, got %#v", c.plan, c.status, plans.LimitTCP, err)
		}
	}
}

func TestMonitorsTCPPortConstraint(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "pro", "active")

	insert := func(kind string, port any) error {
		_, err := pool.Exec(t.Context(), `INSERT INTO monitors (organization_id, name, url, kind, tcp_port, check_interval_seconds)
			VALUES ($1, 'm', 'example.com', $2, $3, 300)`, org, kind, port)
		return err
	}
	if err := insert("tcp", nil); err == nil {
		t.Error("a tcp monitor without a port was accepted")
	}
	if err := insert("http", 5432); err == nil {
		t.Error("an http monitor with a port was accepted")
	}
	if err := insert("tcp", 5432); err != nil {
		t.Errorf("a tcp monitor with a port was refused: %v", err)
	}
	if err := insert("http", nil); err != nil {
		t.Errorf("an http monitor without a port was refused: %v", err)
	}

	var planPaused bool
	if err := pool.QueryRow(t.Context(), `SELECT plan_paused FROM monitors WHERE kind = 'tcp'`).Scan(&planPaused); err != nil || planPaused {
		t.Errorf("plan_paused should default to false: %v, %v", planPaused, err)
	}
	var free, pro, agency bool
	if err := pool.QueryRow(t.Context(), `SELECT
		(SELECT tcp_enabled FROM plans WHERE code = 'free'), (SELECT tcp_enabled FROM plans WHERE code = 'pro'),
		(SELECT tcp_enabled FROM plans WHERE code = 'agency')`).Scan(&free, &pro, &agency); err != nil || free || !pro || !agency {
		t.Errorf("tcp_enabled free=%v pro=%v agency=%v (%v)", free, pro, agency, err)
	}
}

// TCPEnabledSQL, which the scheduler and runcheck use, agrees with EffectivePlan for every kind of subscription.
func TestTCPEnabledSQLAgreesWithEffectivePlan(t *testing.T) {
	pool := testutil.NewPool(t)
	orgs := []uuid.UUID{
		newOrg(t, pool, "pro", plans.StatusActive), newOrg(t, pool, "agency", plans.StatusTrialing), newOrg(t, pool, "pro", plans.StatusPastDue),
		newOrg(t, pool, "pro", plans.StatusCanceled), newOrg(t, pool, "pro", plans.StatusIncomplete), newOrg(t, pool, "free", plans.StatusActive),
	}
	var bare uuid.UUID // no subscription at all
	if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&bare); err != nil {
		t.Fatal(err)
	}
	orgs = append(orgs, bare)
	for i, org := range orgs {
		p, err := plans.EffectivePlan(t.Context(), pool, org)
		if err != nil {
			t.Fatal(err)
		}
		var got bool
		if err := pool.QueryRow(t.Context(), `SELECT `+plans.TCPEnabledSQL("o.id", "$2", "$3")+` FROM organizations o WHERE o.id = $1`,
			org, plans.PaidAccessStatuses(), plans.FreeCode).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != p.TCPEnabled {
			t.Errorf("org %d: SQL says %v, EffectivePlan (%s) says %v", i, got, p.Code, p.TCPEnabled)
		}
	}
}

// A check counts once from each place it runs: its regions (the plan's maximum at most, one when none is chosen) or its private locations.
// Paused, deleted and plan-paused monitors and heartbeats aren't checked, and a plan's minimum interval slows what was saved faster.
func TestChecksPerMinute(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("http://app.test")
	for _, c := range []struct {
		name, plan, set string
		want            int
	}{
		{"one place by default", "agency", `check_interval_seconds = 60`, 1},
		{"three regions every 30 seconds", "agency", `check_interval_seconds = 30, regions = '{us,eu,ap}'`, 6},
		{"more regions than the plan allows", "free", `check_interval_seconds = 300, regions = '{us,eu,ap}'`, 1},
		{"two private locations", "agency", `check_interval_seconds = 30, private_location_ids = ARRAY[gen_random_uuid(), gen_random_uuid()]`, 4},
		{"faster than the plan allows", "pro", `check_interval_seconds = 30`, 1},
		{"part of a check rounds up", "agency", `check_interval_seconds = 45`, 2},
		{"paused", "agency", `check_interval_seconds = 60, enabled = false`, 0},
		{"paused by the plan", "agency", `check_interval_seconds = 60, plan_paused = true`, 0},
		{"deleted", "agency", `check_interval_seconds = 60, deleted_at = now()`, 0},
		{"a heartbeat", "agency", `check_interval_seconds = 60, kind = 'heartbeat', ping_token = repeat('a', 22), heartbeat_grace_seconds = 60`, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			org := newOrg(t, pool, c.plan, "active")
			addMonitors(t, pool, org, 1)
			if _, err := pool.Exec(t.Context(), `UPDATE monitors SET `+c.set+` WHERE organization_id = $1`, org); err != nil {
				t.Fatal(err)
			}
			u, err := svc.Usage(t.Context(), pool, org)
			if err != nil || u.ChecksPerMinute != c.want || u.ChecksPerMinuteLimit != nil {
				t.Fatalf("%d checks a minute, want %d (limit %v, %v)", u.ChecksPerMinute, c.want, u.ChecksPerMinuteLimit, err)
			}
		})
	}
}

// One account's own limit replaces its plan's, and only where the plan has one: after moving to a plan without a limit, or losing paid
// access, it means nothing.
func TestAnAccountsOwnCheckRate(t *testing.T) {
	pool := testutil.NewPool(t)
	if _, err := pool.Exec(t.Context(), `UPDATE plans SET max_checks_per_minute = 100 WHERE code = 'agency'`); err != nil {
		t.Fatal(err)
	}
	limit := func(plan, status string, own any) *int {
		t.Helper()
		org := newOrg(t, pool, plan, status)
		if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET max_checks_per_minute = $2 WHERE organization_id = $1`, org, own); err != nil {
			t.Fatal(err)
		}
		one, err := plans.EffectivePlan(t.Context(), pool, org)
		if err != nil {
			t.Fatal(err)
		}
		many, err := plans.EffectivePlans(t.Context(), pool, []uuid.UUID{org})
		if err != nil || !reflect.DeepEqual(many[org], one) {
			t.Fatalf("EffectivePlans disagrees: %+v, %+v, %v", many[org], one, err)
		}
		return one.MaxChecksPerMinute
	}
	if got := limit("agency", "active", nil); got == nil || *got != 100 {
		t.Errorf("the plan's own: %v", got)
	}
	if got := limit("agency", "active", 250); got == nil || *got != 250 {
		t.Errorf("raised for one account: %v", got)
	}
	if got := limit("pro", "active", 250); got != nil {
		t.Errorf("on a plan without a limit: %v", *got)
	}
	if got := limit("agency", "canceled", 250); got != nil {
		t.Errorf("after canceling: %v", *got)
	}
}

func TestCheckRateMessage(t *testing.T) {
	e := &plans.LimitError{Kind: plans.LimitCheckRate, Limit: 12000, Used: 12500, Plan: plans.Plan{Name: "Big"}}
	want := "This would make 12,500 checks a minute, and your Big plan includes 12,000. Each location a monitor is checked from counts. " +
		"Check some monitors less often or from fewer locations, or contact us to raise the limit."
	if got := e.Message(); got != want {
		t.Fatalf("%q", got)
	}
}
