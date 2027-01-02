package httpapi_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// limited puts the organization on a plan with limit checks a minute. No plan has such a limit yet, so this test database's Agency plan is given one.
func (e *env) limited(t *testing.T, org string, limit int) {
	t.Helper()
	e.setOrgPlan(t, org, "agency")
	if _, err := e.pool.Exec(t.Context(), `UPDATE plans SET max_checks_per_minute = $1 WHERE code = 'agency'`, limit); err != nil {
		t.Fatal(err)
	}
}

func lookup(t *testing.T, boss *client, account string) []any {
	t.Helper()
	r := boss.call("POST", "/api/v1/admin/account-limits/lookup", map[string]any{"account": account})
	if r.Status != 200 {
		t.Fatalf("look up %q: %d %v", account, r.Status, r.Body)
	}
	return r.Body["accounts"].([]any)
}

// limitOf is one limit of an account as the staff page reads it.
func limitOf(t *testing.T, account any, name string) map[string]any {
	t.Helper()
	for _, l := range account.(map[string]any)["limits"].([]any) {
		if l := l.(map[string]any); l["name"] == name {
			return l
		}
	}
	t.Fatalf("no limit %s in %v", name, account)
	return nil
}

func TestStaffRaiseOneAccountsLimits(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	boss := staff(t, e, "boss@example.com")
	owner, org := e.register(t, "owner@example.com")
	e.limited(t, org, 100)
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'Secret shop', 'https://secret.example.com', 30)`, org); err != nil {
		t.Fatal(err)
	}

	for _, account := range []string{" Owner@Example.com ", org} {
		got := lookup(t, boss, account)
		if len(got) != 1 {
			t.Fatalf("look up %q: %v", account, got)
		}
		a := got[0].(map[string]any)
		if a["id"] != org || a["org"] != org[:8] || a["plan"] != "Agency" || a["checks_per_minute"] != float64(2) || a["monitors"] != float64(1) || len(a["limits"].([]any)) != 10 {
			t.Errorf("look up %q: %v", account, a)
		}
		if l := limitOf(t, a, "max_checks_per_minute"); l["plan"] != float64(100) || l["own"] != nil {
			t.Errorf("checks a minute: %v", l)
		}
		if l := limitOf(t, a, "max_team_members"); l["plan"] != float64(5) || l["own"] != nil {
			t.Errorf("team members: %v", l)
		}
		if len(a) != 6 {
			t.Errorf("the staff page shows no names or addresses: %v", a)
		}
	}

	set := func(limit string, value any) resp {
		return boss.call("POST", "/api/v1/admin/account-limits", map[string]any{"organization_id": org, "limit": limit, "value": value})
	}
	if r := set("max_checks_per_minute", 500); r.Status != 200 || limitOf(t, r.Body, "max_checks_per_minute")["own"] != float64(500) {
		t.Fatalf("set: %d %v", r.Status, r.Body)
	}
	if r := set("max_team_members", 20); r.Status != 200 || limitOf(t, r.Body, "max_team_members")["own"] != float64(20) {
		t.Fatalf("set: %d %v", r.Status, r.Body)
	}
	if r := set("max_team_members", 25); r.Status != 200 || limitOf(t, r.Body, "max_team_members")["own"] != float64(25) {
		t.Fatalf("set again: %d %v", r.Status, r.Body)
	}
	if r := set("max_team_members", 25); r.Status != 200 { // the same value: no change, so no new log entry (counted below)
		t.Fatalf("set the same value: %d %v", r.Status, r.Body)
	}
	u := owner.call("GET", "/api/v1/usage", nil).Body["usage"].(map[string]any)
	if got := u["checks_per_minute_limit"]; got != float64(500) {
		t.Errorf("the owner's checks a minute: %v", got)
	}
	if got := u["plan"].(map[string]any)["max_team_members"]; got != float64(25) {
		t.Errorf("the owner's team members: %v", got)
	}
	o := boss.call("GET", "/api/v1/admin/overview", nil)
	if l := o.Body["account_limits"].([]any); len(l) != 1 || l[0].(map[string]any)["org"] != org[:8] {
		t.Errorf("accounts with limits of their own: %v", l)
	}
	if r := set("max_team_members", nil); r.Status != 200 || limitOf(t, r.Body, "max_team_members")["own"] != nil || limitOf(t, r.Body, "max_checks_per_minute")["own"] != float64(500) {
		t.Fatalf("back to the plan's: %d %v", r.Status, r.Body)
	}

	// The staff member's log says who did it. The organization's says what changed, without naming staff or where they were.
	ev := find(t, logOf(t, boss, "/api/v1/account/security-log"), "account.limit_changed")
	d := ev["details"].(map[string]any)
	if d["organization"] != org[:8] || d["limit"] != "max_team_members" || d["from"] != float64(25) || d["to"] != nil {
		t.Errorf("staff log: %v", d)
	}
	if n := e.countRows(t, `SELECT count(*) FROM audit_events WHERE organization_id = $1 AND action = 'organization.limit_changed'
		AND actor_type = 'system' AND actor_email IS NULL AND actor_user_id IS NULL AND ip IS NULL AND user_agent IS NULL`, org); n != 4 {
		t.Errorf("organization log: %d events that name nobody, want 4", n)
	}
}

func TestLimitsStaffCannotSet(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	boss := staff(t, e, "boss@example.com")
	_, org := e.register(t, "owner@example.com")
	set := func(org, limit string, value any) resp {
		return boss.call("POST", "/api/v1/admin/account-limits", map[string]any{"organization_id": org, "limit": limit, "value": value})
	}
	if r := set(org, "max_checks_per_minute", 500); r.Status != 409 || errCode(r) != "NO_SUCH_LIMIT" {
		t.Errorf("a plan without a limit: %d %v", r.Status, r.Body)
	}
	e.limited(t, org, 100)
	for name, bad := range map[string][]int{"max_checks_per_minute": {0, -5, 100, 1_000_001}, "max_monitors": {200, 10_001}, "max_private_locations": {5, 101}} {
		for _, v := range bad {
			if r := set(org, name, v); r.Status != 400 {
				t.Errorf("%s %d: %d %v", name, v, r.Status, r.Body)
			}
		}
	}
	for _, name := range []string{"", "max_regions", "name; DROP TABLE plans"} {
		if r := set(org, name, 500); r.Status != 400 {
			t.Errorf("limit %q: %d %v", name, r.Status, r.Body)
		}
	}
	if r := set(uuid.NewString(), "max_monitors", 500); r.Status != 404 {
		t.Errorf("no such organization: %d %v", r.Status, r.Body)
	}
	if r := boss.call("POST", "/api/v1/admin/account-limits", map[string]any{"organization_id": org, "limit": "max_monitors"}); r.Status != 400 {
		t.Errorf("a value left out isn't the plan's limit: %d %v", r.Status, r.Body)
	}
	// A subscription that ended has put the account back on Free: a limit on the plan it left would do nothing.
	if _, err := e.pool.Exec(t.Context(), `UPDATE subscriptions SET status = 'canceled' WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	if r := set(org, "max_monitors", 500); r.Status != 409 || errCode(r) != "SUBSCRIPTION_ENDED" {
		t.Errorf("after canceling: %d %v", r.Status, r.Body)
	}
	if got := lookup(t, boss, "nobody@example.com"); len(got) != 0 {
		t.Errorf("nobody: %v", got)
	}
	// A member who isn't the owner doesn't match, so a limit can't land on somebody else's organization by mistake.
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO organization_members (organization_id, user_id, role) SELECT $1, id, 'member' FROM users WHERE email = 'boss@example.com'`, org); err != nil {
		t.Fatal(err)
	}
	for _, a := range lookup(t, boss, "boss@example.com") {
		if strings.EqualFold(a.(map[string]any)["id"].(string), org) {
			t.Error("a member's address found an organization they don't own")
		}
	}
}
