package httpapi_test

import (
	"testing"
)

// staff signs addr up, verifies it and turns two-factor on: everything the staff check asks for, when addr is in ADMINS.
func staff(t *testing.T, e *env, addr string) *client {
	t.Helper()
	c, _ := e.register(t, addr)
	e.markVerified(t, addr)
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET totp_secret = 'sealed', totp_enabled_at = now() - interval '1 day' WHERE email = $1`, addr); err != nil {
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
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET totp_secret = 'sealed', totp_enabled_at = now() - interval '1 day' WHERE email = 'unverified@example.com'`); err != nil {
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

func TestAnnounceIsStaffOnly(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	member, _ := e.register(t, "member@example.com")
	e.markVerified(t, "member@example.com")
	if r := member.call("GET", "/api/v1/admin/waitlist/browser_checks/announcement", nil); r.Status != 404 {
		t.Fatalf("preview: %d", r.Status)
	}
	if r := member.call("POST", "/api/v1/admin/waitlist/browser_checks/announcement", map[string]any{"recipients": 0}); r.Status != 404 {
		t.Fatalf("announce: %d", r.Status)
	}
}

func TestAnnounceRecordsTheSecurityEventAndClosesSignUps(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	boss := staff(t, e, "boss@example.com")
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO waitlist_entries (feature, email, confirmed_at) VALUES ('browser_checks', 'w@example.com', now())`); err != nil {
		t.Fatal(err)
	}
	p := boss.call("GET", "/api/v1/admin/waitlist/browser_checks/announcement", nil)
	if p.Status != 200 || p.Body["recipients"] != float64(1) || p.Body["subject"] == "" || p.Body["text"] == "" {
		t.Fatalf("preview: %d %v", p.Status, p.Body)
	}
	if r := boss.call("POST", "/api/v1/admin/waitlist/browser_checks/announcement", map[string]any{"recipients": 2}); r.Status != 409 || errCode(r) != "RECIPIENTS_CHANGED" {
		t.Fatalf("a stale preview: %d %v", r.Status, r.Body)
	}
	if r := boss.call("POST", "/api/v1/admin/waitlist/browser_checks/announcement", map[string]any{"recipients": 1}); r.Status != 202 || r.Body["recipients"] != float64(1) {
		t.Fatalf("announce: %d %v", r.Status, r.Body)
	}
	if r := boss.call("POST", "/api/v1/admin/waitlist/browser_checks/announcement", map[string]any{"recipients": 1}); r.Status != 409 || errCode(r) != "ALREADY_ANNOUNCED" {
		t.Fatalf("twice: %d %v", r.Status, r.Body)
	}
	if r := boss.call("POST", "/api/v1/admin/waitlist/no_such_feature/announcement", map[string]any{"recipients": 0}); r.Status != 404 {
		t.Fatalf("unknown feature: %d %v", r.Status, r.Body)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE action = 'account.waitlist_launch_announced'
		AND details->>'feature' = 'browser_checks' AND (details->>'recipients')::int = 1`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("security log: %d %v", n, err)
	}
	if r := e.newClient(t).call("POST", "/api/v1/waitlist", map[string]any{"feature": "browser_checks", "email": "late@example.com"}); r.Status != 409 || errCode(r) != "FEATURE_LAUNCHED" {
		t.Fatalf("a sign-up after launch: %d %v", r.Status, r.Body)
	}
}

func TestStaffSendAnAgentSecurityNotice(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	member, _ := e.register(t, "member@example.com")
	e.markVerified(t, "member@example.com")
	draft := map[string]any{"title": "Redirect bypass", "details": "Fixed in 1.0.3.", "fixed_version": "1.0.3"}
	if r := member.call("POST", "/api/v1/admin/agent-advisories/preview", draft); r.Status != 404 {
		t.Fatalf("a customer's preview: %d", r.Status)
	}
	if r := member.call("POST", "/api/v1/admin/agent-advisories", map[string]any{"title": "x", "details": "x", "fixed_version": "1.0.3", "recipients": 0}); r.Status != 404 {
		t.Fatalf("a customer's send: %d", r.Status)
	}
	// The member's organization runs an agent that never connected, so its owner (the member) is the one recipient.
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO private_locations (organization_id, name)
		SELECT organization_id, 'Office' FROM organization_members m JOIN users u ON u.id = m.user_id WHERE u.email = 'member@example.com'`); err != nil {
		t.Fatal(err)
	}
	boss := staff(t, e, "boss@example.com")
	if r := boss.call("POST", "/api/v1/admin/agent-advisories/preview", map[string]any{"title": "x", "details": "x", "fixed_version": "soon"}); r.Status != 400 {
		t.Fatalf("a bad version: %d %v", r.Status, r.Body)
	}
	p := boss.call("POST", "/api/v1/admin/agent-advisories/preview", draft)
	if p.Status != 200 || p.Body["recipients"] != float64(1) || p.Body["organizations"] != float64(1) || p.Body["subject"] == "" || p.Body["text"] == "" {
		t.Fatalf("preview: %d %v", p.Status, p.Body)
	}
	draft["recipients"] = 1
	if r := boss.call("POST", "/api/v1/admin/agent-advisories", draft); r.Status != 202 || r.Body["recipients"] != float64(1) {
		t.Fatalf("send: %d %v", r.Status, r.Body)
	}
	if r := boss.call("POST", "/api/v1/admin/agent-advisories", draft); r.Status != 409 || errCode(r) != "ADVISORY_SENDING" {
		t.Fatalf("twice: %d %v", r.Status, r.Body)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE action = 'account.agent_advisory_sent'
		AND details->>'fixed_version' = '1.0.3' AND (details->>'recipients')::int = 1`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("security log: %d %v", n, err)
	}
	if r := boss.call("GET", "/api/v1/admin/overview", nil); len(r.Body["agent_advisories"].([]any)) != 1 {
		t.Fatalf("overview: %v", r.Body["agent_advisories"])
	}
}

func TestStaffWritesLookLikeAnUnknownPathWithoutACSRFToken(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	r := e.newClient(t).do("POST", "/api/v1/admin/waitlist/browser_checks/announcement", map[string]any{"recipients": 0}, false)
	u := e.newClient(t).do("POST", "/api/v1/no-such-path", map[string]any{}, false)
	if r.Status != u.Status || errCode(r) != errCode(u) {
		t.Fatalf("staff write %d %v, unknown path %d %v", r.Status, r.Body, u.Status, u.Body)
	}
}

// raw sends a request without CSRF and returns its status, body and the headers that could tell routes apart.
func raw(t *testing.T, e *env, c *client, method, path string) (int, string, string, string) {
	t.Helper()
	status, h, body := c.raw(method, path, nil, nil)
	return status, string(body), h.Get("Set-Cookie"), h.Get("Vary")
}

func TestStaffRoutesAnswerExactlyLikeAnUnknownPath(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	member, _ := e.register(t, "member@example.com")
	e.markVerified(t, "member@example.com")
	for _, who := range []struct {
		name string
		c    *client
	}{{"signed out", e.newClient(t)}, {"a member", member}} {
		for _, method := range []string{"GET", "POST"} {
			ws, wb, wc, wv := raw(t, e, who.c, method, "/api/v1/no-such-path")
			for _, path := range []string{"/api/v1/admin/overview", "/api/v1/admin", "/api/v1/admin/waitlist/browser_checks/announcement", "/api/v1/admin/agent-advisories",
				"/api/v1/admin/agent-advisories/preview", "/api/v1/admin/account-limits", "/api/v1/admin/account-limits/lookup", "/api/v1/admin/x/y"} {
				gs, gb, gc, gv := raw(t, e, who.c, method, path)
				if gs != ws || gb != wb || (gc == "") != (wc == "") || gv != wv {
					t.Errorf("%s %s %s: %d %q cookie=%q vary=%q, unknown path: %d %q cookie=%q vary=%q", who.name, method, path, gs, gb, gc, gv, ws, wb, wc, wv)
				}
			}
		}
	}
}

func TestASessionFromBeforeTwoFactorDoesNotOpenAdmin(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{admins: []string{"boss@example.com"}})
	boss, _ := e.register(t, "boss@example.com")
	e.markVerified(t, "boss@example.com")
	// The session above was signed in with a password only; two-factor is turned on afterwards (from another device, say).
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET totp_secret = 'sealed', totp_enabled_at = now() + interval '1 second' WHERE email = 'boss@example.com'`); err != nil {
		t.Fatal(err)
	}
	if r := boss.call("GET", "/api/v1/admin/overview", nil); r.Status != 404 {
		t.Fatalf("a password-only session opened the staff page: %d", r.Status)
	}
}
