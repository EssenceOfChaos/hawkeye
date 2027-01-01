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
	r := boss.call("POST", "/api/v1/admin/check-limits/lookup", map[string]any{"account": account})
	if r.Status != 200 {
		t.Fatalf("look up %q: %d %v", account, r.Status, r.Body)
	}
	return r.Body["accounts"].([]any)
}

func TestStaffSetOneAccountsCheckLimit(t *testing.T) {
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
		if a["id"] != org || a["org"] != org[:8] || a["plan"] != "Agency" || a["checks_per_minute"] != float64(2) || a["plan_limit"] != float64(100) || a["own_limit"] != nil {
			t.Errorf("look up %q: %v", account, a)
		}
		if len(a) != 6 {
			t.Errorf("the staff page shows no names or addresses: %v", a)
		}
	}

	set := func(limit any) resp {
		return boss.call("POST", "/api/v1/admin/check-limits", map[string]any{"organization_id": org, "max_checks_per_minute": limit})
	}
	if r := set(500); r.Status != 200 || r.Body["own_limit"] != float64(500) {
		t.Fatalf("set: %d %v", r.Status, r.Body)
	}
	u := owner.call("GET", "/api/v1/usage", nil)
	if got := u.Body["usage"].(map[string]any)["checks_per_minute_limit"]; got != float64(500) {
		t.Errorf("the owner's limit: %v", got)
	}
	o := boss.call("GET", "/api/v1/admin/overview", nil)
	if l := o.Body["check_limits"].([]any); len(l) != 1 || l[0].(map[string]any)["org"] != org[:8] {
		t.Errorf("accounts with their own limit: %v", l)
	}
	if r := set(nil); r.Status != 200 || r.Body["own_limit"] != nil {
		t.Fatalf("back to the plan's: %d %v", r.Status, r.Body)
	}

	// The staff member's log says who did it. The organization's says what changed, without naming staff or where they were.
	ev := find(t, logOf(t, boss, "/api/v1/account/security-log"), "account.check_limit_changed")
	d := ev["details"].(map[string]any)
	if d["organization"] != org[:8] || d["from"] != float64(500) || d["to"] != nil {
		t.Errorf("staff log: %v", d)
	}
	if n := e.countRows(t, `SELECT count(*) FROM audit_events WHERE organization_id = $1 AND action = 'organization.check_limit_changed'
		AND actor_type = 'system' AND actor_email IS NULL AND actor_user_id IS NULL AND ip IS NULL AND user_agent IS NULL`, org); n != 2 {
		t.Errorf("organization log: %d events that name nobody, want 2", n)
	}
}

func TestCheckLimitsStaffCannotSet(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	boss := staff(t, e, "boss@example.com")
	_, org := e.register(t, "owner@example.com")
	set := func(org string, limit any) resp {
		return boss.call("POST", "/api/v1/admin/check-limits", map[string]any{"organization_id": org, "max_checks_per_minute": limit})
	}
	if r := set(org, 500); r.Status != 409 || errCode(r) != "NO_CHECK_LIMIT" {
		t.Errorf("a plan without a limit: %d %v", r.Status, r.Body)
	}
	e.limited(t, org, 100)
	for _, bad := range []int{0, -5, 1_000_001} {
		if r := set(org, bad); r.Status != 400 {
			t.Errorf("%d: %d %v", bad, r.Status, r.Body)
		}
	}
	if r := set(uuid.NewString(), 500); r.Status != 404 {
		t.Errorf("no such organization: %d %v", r.Status, r.Body)
	}
	if r := boss.call("POST", "/api/v1/admin/check-limits", map[string]any{"organization_id": org}); r.Status != 400 {
		t.Errorf("a limit left out isn't the plan's limit: %d %v", r.Status, r.Body)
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
