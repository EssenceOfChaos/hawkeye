package plans_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/plans"
	"hawkeye/internal/testutil"
)

// own gives an account a limit of its own on the plan it is on now.
func own(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, name string, value int) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `INSERT INTO account_limits (organization_id, plan_id, name, value)
		SELECT organization_id, plan_id, $2, $3 FROM subscriptions WHERE organization_id = $1`, org, name, value); err != nil {
		t.Fatal(err)
	}
}

func effective(t *testing.T, pool *pgxpool.Pool, org uuid.UUID) plans.Plan {
	t.Helper()
	one, err := plans.EffectivePlan(t.Context(), pool, org)
	if err != nil {
		t.Fatal(err)
	}
	many, err := plans.EffectivePlans(t.Context(), pool, []uuid.UUID{org})
	if err != nil || !reflect.DeepEqual(many[org], one) {
		t.Fatalf("EffectivePlans disagrees: %+v, %+v, %v", many[org], one, err)
	}
	return one
}

// The Enterprise plan is in the database before it is on sale: nobody is offered it, and it is never the next plan up.
func TestTheEnterprisePlanIsHidden(t *testing.T) {
	pool := testutil.NewPool(t)
	list, err := plans.List(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.Code == "enterprise" {
			t.Error("the Enterprise plan is on the price list")
		}
	}
	svc := plans.NewService("http://app.test")
	u, err := svc.Usage(t.Context(), pool, newOrg(t, pool, "agency", "active"))
	if err != nil || u.NextPlan != nil {
		t.Errorf("Agency is offered %+v (%v)", u.NextPlan, err)
	}

	org := newOrg(t, pool, "enterprise", "active")
	u, err = svc.Usage(t.Context(), pool, org)
	if err != nil {
		t.Fatal(err)
	}
	if u.NextPlan != nil {
		t.Errorf("Enterprise is told to move to %s", u.NextPlan.Name)
	}
	p, agency := u.Plan, effective(t, pool, newOrg(t, pool, "agency", "active"))
	if p.MaxMonitors != 1000 || p.MinimumCheckIntervalSeconds != 15 || p.HistoryRetentionDays != 730 || p.MaxAIAnalyses != 5000 ||
		p.MaxPrivateLocations != 15 || p.MaxRegions != 8 || p.IndividualResultsDays == nil || *p.IndividualResultsDays != 30 {
		t.Errorf("not as announced: %+v", p)
	}
	// Everything else is at least what Agency has.
	pv, av := reflect.ValueOf(p), reflect.ValueOf(agency)
	for i := range pv.NumField() {
		name := pv.Type().Field(i).Name
		switch pv.Field(i).Kind() {
		case reflect.Bool:
			if name != "Active" && av.Field(i).Bool() && !pv.Field(i).Bool() {
				t.Errorf("Enterprise lacks %s, which Agency has", name)
			}
		case reflect.Int:
			if strings.HasPrefix(name, "Max") && pv.Field(i).Int() < av.Field(i).Int() {
				t.Errorf("%s: %d on Enterprise, %d on Agency", name, pv.Field(i).Int(), av.Field(i).Int())
			}
		}
	}
}

// A plan that is sold with 15-second checks has to limit checks a minute: without it one account could take the whole system.
func TestAPlanOnSaleWithFastChecksLimitsThem(t *testing.T) {
	pool := testutil.NewPool(t)
	list, err := plans.List(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.MinimumCheckIntervalSeconds < 30 && p.MaxChecksPerMinute == nil {
			t.Errorf("%s is on sale with %d-second checks and no limit on checks a minute", p.Name, p.MinimumCheckIntervalSeconds)
		}
	}
}

// Every limit that can be raised for one account is raised by its row, for that account only, and the other limits stay the plan's.
func TestAnAccountsOwnLimits(t *testing.T) {
	pool := testutil.NewPool(t)
	if _, err := pool.Exec(t.Context(), `UPDATE plans SET max_checks_per_minute = 100 WHERE code = 'agency'`); err != nil {
		t.Fatal(err)
	}
	base := effective(t, pool, newOrg(t, pool, "agency", "active"))
	if len(plans.OwnLimits) != 10 {
		t.Fatalf("%d limits can be raised, want 10", len(plans.OwnLimits))
	}
	for _, l := range plans.OwnLimits {
		t.Run(l.Name, func(t *testing.T) {
			org := newOrg(t, pool, "agency", "active")
			before := l.Of(base)
			if before == nil {
				t.Fatal("the plan has no such limit")
			}
			own(t, pool, org, l.Name, *before+7)
			p := effective(t, pool, org)
			for _, other := range plans.OwnLimits {
				want := *other.Of(base)
				if other.Name == l.Name {
					want += 7
				}
				if got := other.Of(p); got == nil || *got != want {
					t.Errorf("%s is %v, want %d", other.Name, got, want)
				}
			}
			// A plan that later grows past the account's own limit wins.
			if _, err := pool.Exec(t.Context(), `UPDATE account_limits SET value = 1 WHERE organization_id = $1`, org); err != nil {
				t.Fatal(err)
			}
			if got := l.Of(effective(t, pool, org)); got == nil || *got != *before {
				t.Errorf("an own limit below the plan's lowered it to %v", got)
			}
		})
	}
}

// A raised limit belongs to the plan it was given on: an account that moves to a cheaper plan, or stops paying, doesn't keep it.
func TestOwnLimitsStayWithTheirPlan(t *testing.T) {
	pool := testutil.NewPool(t)
	org := newOrg(t, pool, "agency", "active")
	own(t, pool, org, "max_monitors", 900)
	set := func(q string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET `+q+` WHERE organization_id = $1`, org); err != nil {
			t.Fatal(err)
		}
	}
	set(`plan_id = (SELECT id FROM plans WHERE code = 'pro')`)
	if got := effective(t, pool, org).MaxMonitors; got != 50 {
		t.Errorf("on Pro: %d monitors", got)
	}
	set(`plan_id = (SELECT id FROM plans WHERE code = 'agency')`)
	if got := effective(t, pool, org).MaxMonitors; got != 900 {
		t.Errorf("back on Agency: %d monitors", got)
	}
	set(`status = 'canceled'`)
	if got := effective(t, pool, org).MaxMonitors; got != 5 {
		t.Errorf("after canceling: %d monitors", got)
	}
}

// MaxPrivateLocationsSQL, which the scheduler uses, agrees with EffectivePlan, an account's own limit included.
func TestMaxPrivateLocationsSQLAgreesWithEffectivePlan(t *testing.T) {
	pool := testutil.NewPool(t)
	raised, canceled, moved := newOrg(t, pool, "agency", "active"), newOrg(t, pool, "agency", "active"), newOrg(t, pool, "agency", "active")
	for _, org := range []uuid.UUID{raised, canceled, moved} {
		own(t, pool, org, "max_private_locations", 9)
		own(t, pool, org, "max_monitors", 900)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET status = 'canceled' WHERE organization_id = $1`, canceled); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'pro') WHERE organization_id = $1`, moved); err != nil {
		t.Fatal(err)
	}
	for org, want := range map[uuid.UUID]int{raised: 9, canceled: 0, moved: 1, newOrg(t, pool, "agency", "active"): 5, newOrg(t, pool, "enterprise", "active"): 15} {
		var got int
		if err := pool.QueryRow(t.Context(), `SELECT `+plans.MaxPrivateLocationsSQL("o.id", "$2", "$3")+` FROM organizations o WHERE o.id = $1`,
			org, plans.PaidAccessStatuses(), plans.FreeCode).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if p := effective(t, pool, org); got != want || p.MaxPrivateLocations != want {
			t.Errorf("%s: SQL says %d, EffectivePlan %d, want %d", p.Code, got, p.MaxPrivateLocations, want)
		}
	}
}

// The message about a raised limit speaks of the account, since the number isn't the plan's, and nobody is told to upgrade where there is no
// plan above.
func TestMessagesForAnAccountsOwnLimit(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := plans.NewService("http://app.test")
	org := newOrg(t, pool, "free", "active")
	own(t, pool, org, "max_monitors", 6)
	addMonitors(t, pool, org, 6)
	le, ok := svc.CanCreateMonitor(t.Context(), pool, org).(*plans.LimitError)
	if !ok || le.Message() != "Your account includes up to 6 monitors and all of them are in use." {
		t.Errorf("own limit: %v", le)
	}
	big := newOrg(t, pool, "enterprise", "active")
	if _, err := pool.Exec(t.Context(), `INSERT INTO status_pages (organization_id, slug, title) SELECT $1, 'page-' || g, 'P' FROM generate_series(1, 51) g`, big); err != nil {
		t.Fatal(err)
	}
	le, ok = svc.CanCreateStatusPage(t.Context(), pool, big).(*plans.LimitError)
	if !ok || strings.Contains(strings.ToLower(le.Message()), "upgrade") || !strings.Contains(le.Message(), "contact us") {
		t.Errorf("no plan above: %v", le.Message())
	}
}
