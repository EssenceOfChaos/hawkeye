package httpapi_test

import (
	"testing"
)

// staff signs addr up, verifies it and turns two-factor on: everything the staff check asks for, when addr is in ADMINS.
func staff(t *testing.T, e *env, addr string) *client {
	t.Helper()
	c, _ := e.register(t, addr)
	e.markVerified(t, addr)
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET totp_secret = 'sealed', totp_enabled_at = now() WHERE email = $1`, addr); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestStaffWithTwoFactorCanOpenAdmin(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	boss := staff(t, e, "boss@example.com")
	if r := boss.call("GET", "/api/v1/admin/overview", nil); r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events a JOIN users u ON u.id = a.account_id
		WHERE u.email = 'boss@example.com' AND a.action = 'account.staff_page_viewed'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("staff page events: %d %v", n, err)
	}
}

func TestAdminIs404ForEveryoneElse(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com", "unverified@example.com", "nofactor@example.com"}})
	missing := e.newClient(t).call("GET", "/api/v1/no-such-path", nil)
	if missing.Status != 404 {
		t.Fatalf("an unknown path: %d", missing.Status)
	}
	is404 := func(name string, c interface {
		call(method, path string, body any) resp
	}) {
		t.Helper()
		r := c.call("GET", "/api/v1/admin/overview", nil)
		if r.Status != 404 || errCode(r) != errCode(missing) {
			t.Errorf("%s: %d %v, want the same 404 as an unknown path (%v)", name, r.Status, r.Body, missing.Body)
		}
	}
	is404("not signed in", e.newClient(t))
	stranger := staff(t, e, "stranger@example.com")
	is404("signed in but not listed", stranger)
	u, _ := e.register(t, "unverified@example.com")
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET totp_secret = 'sealed', totp_enabled_at = now() WHERE email = 'unverified@example.com'`); err != nil {
		t.Fatal(err)
	}
	is404("listed but email not verified", u)
	nf, _ := e.register(t, "nofactor@example.com")
	e.markVerified(t, "nofactor@example.com")
	is404("listed and verified but two-factor off", nf)
	boss := staff(t, e, "boss@example.com")
	_, token := newKey(t, boss, map[string]any{"name": "Script", "scope": "write"})
	is404("an API key of a listed user", e.keyClient(t, token))

	nobody := newEnvOpts(t, 1000, envOpts{})
	is404("ADMINS empty", staff(t, nobody, "boss@example.com"))
}

func TestTurningTwoFactorOffClosesAdminOnTheNextRequest(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	boss := staff(t, e, "boss@example.com")
	if r := boss.call("GET", "/api/v1/admin/overview", nil); r.Status != 200 {
		t.Fatalf("%d", r.Status)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET totp_secret = NULL, totp_enabled_at = NULL WHERE email = 'boss@example.com'`); err != nil {
		t.Fatal(err)
	}
	if r := boss.call("GET", "/api/v1/admin/overview", nil); r.Status != 404 {
		t.Fatalf("after two-factor off: %d", r.Status)
	}
}

func TestAdminOverviewReturnsTheOverview(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	boss := staff(t, e, "boss@example.com")
	r := boss.call("GET", "/api/v1/admin/overview", nil)
	if r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	for _, key := range []string{"feedback", "glance", "waitlist"} {
		if r.Body[key] == nil {
			t.Errorf("no %s in %v", key, r.Body)
		}
	}
	if n := r.Body["glance"].(map[string]any)["organizations"]; n.(float64) < 1 {
		t.Errorf("organizations: %v", n)
	}
}
