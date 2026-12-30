package httpapi_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (e *env) verify(t *testing.T, c *client, addr string) {
	t.Helper()
	tok := e.lastToken(t, addr, "Verify")
	if r := c.call("POST", "/api/v1/auth/verify-email", map[string]string{"token": tok}); r.Status != 204 {
		t.Fatalf("verify %s: %d", addr, r.Status)
	}
}

func settings(t *testing.T, c *client) []map[string]any {
	t.Helper()
	r := c.call("GET", "/api/v1/notification-settings", nil)
	if r.Status != 200 {
		t.Fatalf("list settings: %d %v", r.Status, r.Body)
	}
	var out []map[string]any
	for _, s := range r.Body["notification_settings"].([]any) {
		out = append(out, s.(map[string]any))
	}
	return out
}

func TestOwnerAddressIsTheDefaultRecipientAndActivatesOnVerification(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")

	s := settings(t, c)
	if len(s) != 1 || s[0]["destination"] != "owner@example.com" || s[0]["verified"] != false || s[0]["enabled"] != true {
		t.Fatalf("default setting: %v", s)
	}
	e.verify(t, c, "owner@example.com")
	if s := settings(t, c); s[0]["verified"] != true {
		t.Fatalf("verifying the account email must activate the default recipient: %v", s)
	}
}

// A site that goes down before its owner verifies their address alerts nobody, so verifying it (or confirming an added address) says what is down.
func TestVerifyingAnAddressAnnouncesOpenOutages(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	r := c.call("POST", "/api/v1/monitors", map[string]string{"name": "Shop", "url": "https://shop.example.com"})
	if r.Status != 201 {
		t.Fatalf("create: %d %v", r.Status, r.Body)
	}
	seedIncident(t, e, r.Body["monitor"].(map[string]any)["id"].(string), 5*time.Minute, true)
	told := func(addr string) int {
		return e.countRows(t, `SELECT count(*) FROM notification_deliveries d JOIN notification_settings s ON s.id = d.notification_setting_id
			WHERE d.event_type = 'outage' AND s.destination = '`+addr+`'`)
	}
	e.verify(t, c, "owner@example.com")
	if n := told("owner@example.com"); n != 1 {
		t.Fatalf("verified owner has %d outage alerts, want 1", n)
	}
	if r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "client@example.com"}); r.Status != 201 {
		t.Fatalf("add recipient: %d", r.Status)
	}
	if r := e.newClient(t).call("POST", "/api/v1/notification-settings/confirm", map[string]string{"token": e.lastToken(t, "client@example.com", "Confirm")}); r.Status != 204 {
		t.Fatalf("confirm: %d", r.Status)
	}
	if n := told("client@example.com"); n != 1 {
		t.Fatalf("confirmed recipient has %d outage alerts, want 1", n)
	}
}

func TestAddingRecipientRequiresVerifiedEmail(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "client@example.com"})
	if r.Status != 403 || errCode(r) != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	if len(e.mail.Messages()) != 1 { // only the registration verification email
		t.Fatalf("no mail may be sent to third parties before the account is verified: %d messages", len(e.mail.Messages()))
	}
}

func TestExternalRecipientMustConfirmBeforeReceivingAlerts(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	e.verify(t, c, "owner@example.com")

	r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": " Client@Example.com "})
	if r.Status != 201 {
		t.Fatalf("create: %d %v", r.Status, r.Body)
	}
	s := r.Body["notification_setting"].(map[string]any)
	if s["destination"] != "client@example.com" || s["verified"] != false || s["user_id"] != nil {
		t.Fatalf("%v", s)
	}
	tok := e.lastToken(t, "client@example.com", "Confirm")

	// The recipient clicks the link without being logged in.
	anon := e.newClient(t)
	if r := anon.call("POST", "/api/v1/notification-settings/confirm", map[string]string{"token": "garbage"}); r.Status != 400 || errCode(r) != "INVALID_TOKEN" {
		t.Fatalf("bad token: %d %v", r.Status, r.Body)
	}
	if r := anon.call("POST", "/api/v1/notification-settings/confirm", map[string]string{"token": tok}); r.Status != 204 {
		t.Fatalf("confirm: %d", r.Status)
	}
	if r := anon.call("POST", "/api/v1/notification-settings/confirm", map[string]string{"token": tok}); r.Status != 400 {
		t.Fatalf("reuse: %d", r.Status)
	}
	var verified bool
	for _, x := range settings(t, c) {
		if x["destination"] == "client@example.com" {
			verified = x["verified"].(bool)
		}
	}
	if !verified {
		t.Fatal("confirmed address should be verified")
	}
}

func TestOwnAddressIsVerifiedImmediately(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	e.verify(t, c, "owner@example.com")
	c.call("DELETE", "/api/v1/notification-settings/"+settings(t, c)[0]["id"].(string), nil)

	before := len(e.mail.Messages())
	r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "owner@example.com"})
	if r.Status != 201 || r.Body["notification_setting"].(map[string]any)["verified"] != true || len(e.mail.Messages()) != before {
		t.Fatalf("%d %v mails=%d", r.Status, r.Body, len(e.mail.Messages())-before)
	}
}

func TestResendConfirmationInvalidatesOldLink(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	e.verify(t, c, "owner@example.com")
	id := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "client@example.com"}).Body["notification_setting"].(map[string]any)["id"].(string)
	old := e.lastToken(t, "client@example.com", "Confirm")

	if r := c.call("POST", "/api/v1/notification-settings/"+id+"/resend-confirmation", nil); r.Status != 202 {
		t.Fatalf("resend: %d", r.Status)
	}
	if r := e.newClient(t).call("POST", "/api/v1/notification-settings/confirm", map[string]string{"token": old}); r.Status != 400 {
		t.Fatalf("old link: %d", r.Status)
	}
	if r := e.newClient(t).call("POST", "/api/v1/notification-settings/confirm", map[string]string{"token": e.lastToken(t, "client@example.com", "Confirm")}); r.Status != 204 {
		t.Fatalf("new link: %d", r.Status)
	}
}

func TestSettingsCRUDValidationAndLimits(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	e.verify(t, c, "owner@example.com")

	if r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "not-an-email"}); r.Status != 400 || errCode(r) != "VALIDATION_ERROR" {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	if r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "a@example.com", "channel": "sms"}); r.Status != 400 {
		t.Fatalf("sms: %d", r.Status)
	}
	id := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "a@example.com"}).Body["notification_setting"].(map[string]any)["id"].(string)
	if r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "A@example.com"}); r.Status != 409 || errCode(r) != "DESTINATION_EXISTS" {
		t.Fatalf("duplicate: %d %v", r.Status, r.Body)
	}

	r := c.call("PATCH", "/api/v1/notification-settings/"+id, map[string]any{"enabled": false})
	if r.Status != 200 || r.Body["notification_setting"].(map[string]any)["enabled"] != false {
		t.Fatalf("patch: %d %v", r.Status, r.Body)
	}
	if r := c.call("PATCH", "/api/v1/notification-settings/"+id, map[string]any{"destination": "x@example.com"}); r.Status != 400 {
		t.Fatalf("destination must not be editable: %d", r.Status)
	}

	// Fill up to the cap (the default recipient and "a@" already exist).
	for i := 0; i < 8; i++ {
		if r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": fmt.Sprintf("u%d@example.com", i)}); r.Status != 201 {
			t.Fatalf("create %d: %d %v", i, r.Status, r.Body)
		}
	}
	if r := c.call("POST", "/api/v1/notification-settings", map[string]string{"destination": "overflow@example.com"}); r.Status != 403 || errCode(r) != "NOTIFICATION_SETTINGS_LIMIT" {
		t.Fatalf("cap: %d %v", r.Status, r.Body)
	}

	if r := c.call("DELETE", "/api/v1/notification-settings/"+id, nil); r.Status != 204 {
		t.Fatalf("delete: %d", r.Status)
	}
	if r := c.call("DELETE", "/api/v1/notification-settings/"+id, nil); r.Status != 404 {
		t.Fatalf("delete twice: %d", r.Status)
	}
}

func TestSettingsTenantIsolationAndRoles(t *testing.T) {
	e := newEnv(t, 1000)
	alice, aliceOrg := e.register(t, "alice@example.com")
	bob, _ := e.register(t, "bob@example.com")
	e.verify(t, alice, "alice@example.com")
	e.verify(t, bob, "bob@example.com")
	aliceSetting := settings(t, alice)[0]["id"].(string)

	if r := bob.call("PATCH", "/api/v1/notification-settings/"+aliceSetting, map[string]any{"enabled": false}); r.Status != 404 {
		t.Fatalf("cross-tenant patch: %d", r.Status)
	}
	if r := bob.call("DELETE", "/api/v1/notification-settings/"+aliceSetting, nil); r.Status != 404 {
		t.Fatalf("cross-tenant delete: %d", r.Status)
	}
	for _, s := range settings(t, bob) {
		if s["id"] == aliceSetting {
			t.Fatal("bob can see alice's settings")
		}
	}
	if st := bob.doWithHeader("GET", "/api/v1/notification-settings", aliceOrg); st != 404 {
		t.Fatalf("foreign org header: %d", st)
	}
	if s := settings(t, alice); s[0]["enabled"] != true {
		t.Fatal("alice's setting was changed")
	}

	// A plain member of Alice's organization can view recipients, and change only their own address (added when they joined), not anyone else's.
	e.pool.Exec(t.Context(), `INSERT INTO organization_members (organization_id, user_id, role)
		SELECT $1, id, 'member' FROM users WHERE email='bob@example.com'`, aliceOrg)
	var bobSetting string
	e.pool.QueryRow(t.Context(), `INSERT INTO notification_settings (organization_id, user_id, channel, destination, verified_at)
		SELECT $1, id, 'email', email, now() FROM users WHERE email='bob@example.com' RETURNING id`, aliceOrg).Scan(&bobSetting)
	hdr := func(method, path string, body string) int { return bob.doWithHeaderBody(method, path, aliceOrg, body) }
	if hdr("GET", "/api/v1/notification-settings", "") != 200 {
		t.Fatal("members may view recipients")
	}
	if st := hdr("POST", "/api/v1/notification-settings", `{"destination":"evil@example.com"}`); st != 403 {
		t.Errorf("member create: want 403, got %d", st)
	}
	for name, st := range map[string]int{
		"patch":  hdr("PATCH", "/api/v1/notification-settings/"+aliceSetting, `{"enabled":false}`),
		"delete": hdr("DELETE", "/api/v1/notification-settings/"+aliceSetting, ""),
	} {
		if st != 404 {
			t.Errorf("member %s of the owner's address: want 404, got %d", name, st)
		}
	}
	if s := settings(t, alice); s[0]["enabled"] != true {
		t.Fatal("the owner's address was changed by a member")
	}
	if st := hdr("PATCH", "/api/v1/notification-settings/"+bobSetting, `{"enabled":false}`); st != 200 {
		t.Errorf("a member turns off their own alerts: %d", st)
	}
	if st := hdr("DELETE", "/api/v1/notification-settings/"+bobSetting, ""); st != 204 {
		t.Errorf("a member removes their own address: %d", st)
	}
}

func seedIncident(t *testing.T, e *env, monitorID string, startedAgo time.Duration, open bool) {
	t.Helper()
	q := `INSERT INTO incidents (monitor_id, started_at, resolved_at, status, cause_category, summary)
		VALUES ($1, now() - $2::interval, CASE WHEN $3 THEN NULL ELSE now() - $2::interval + interval '10 minutes' END,
			CASE WHEN $3 THEN 'open' ELSE 'resolved' END, 'timeout', 'Request timed out')`
	if _, err := e.pool.Exec(t.Context(), q, monitorID, startedAgo, open); err != nil {
		t.Fatal(err)
	}
}

func TestIncidentEndpoints(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	m1 := c.call("POST", "/api/v1/monitors", monitorBody("One")).Body["monitor"].(map[string]any)["id"].(string)
	m2 := c.call("POST", "/api/v1/monitors", monitorBody("Two")).Body["monitor"].(map[string]any)["id"].(string)
	seedIncident(t, e, m1, 48*time.Hour, false)
	seedIncident(t, e, m1, time.Hour, true)
	seedIncident(t, e, m2, 24*time.Hour, false)

	r := c.call("GET", "/api/v1/incidents", nil)
	list := r.Body["incidents"].([]any)
	if r.Status != 200 || len(list) != 3 || r.Body["total"].(float64) != 3 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	first := list[0].(map[string]any)
	if first["status"] != "open" || first["monitor_name"] != "One" || first["resolved_at"] != nil || first["duration_seconds"].(float64) < 3500 {
		t.Fatalf("newest incident: %v", first)
	}

	if r := c.call("GET", "/api/v1/incidents?status=resolved", nil); len(r.Body["incidents"].([]any)) != 2 {
		t.Fatalf("status filter: %v", r.Body)
	}
	if r := c.call("GET", "/api/v1/monitors/"+m1+"/incidents", nil); r.Status != 200 || len(r.Body["incidents"].([]any)) != 2 {
		t.Fatalf("monitor incidents: %d %v", r.Status, r.Body)
	}
	from := time.Now().Add(-30 * time.Hour).UTC().Format(time.RFC3339)
	to := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	if r := c.call("GET", "/api/v1/incidents?from="+from+"&to="+to, nil); len(r.Body["incidents"].([]any)) != 1 {
		t.Fatalf("time range: %v", r.Body)
	}
	if r := c.call("GET", "/api/v1/incidents?limit=1&offset=1", nil); len(r.Body["incidents"].([]any)) != 1 || r.Body["total"].(float64) != 3 {
		t.Fatalf("pagination: %v", r.Body)
	}
	for _, q := range []string{"status=bogus", "from=yesterday", "limit=0", "offset=-1"} {
		if r := c.call("GET", "/api/v1/incidents?"+q, nil); r.Status != 400 || errCode(r) != "VALIDATION_ERROR" {
			t.Errorf("%s: %d %v", q, r.Status, r.Body)
		}
	}
}

func TestIncidentTenantIsolation(t *testing.T) {
	e := newEnv(t, 1000)
	alice, _ := e.register(t, "alice@example.com")
	bob, _ := e.register(t, "bob@example.com")
	m := alice.call("POST", "/api/v1/monitors", monitorBody("Secret")).Body["monitor"].(map[string]any)["id"].(string)
	seedIncident(t, e, m, time.Hour, true)

	if r := bob.call("GET", "/api/v1/monitors/"+m+"/incidents", nil); r.Status != 404 {
		t.Fatalf("bob reading alice's monitor incidents: %d", r.Status)
	}
	if r := bob.call("GET", "/api/v1/incidents", nil); r.Body["total"].(float64) != 0 {
		t.Fatalf("incident list leaks: %v", r.Body)
	}
	if r := alice.call("GET", "/api/v1/incidents", nil); r.Body["total"].(float64) != 1 {
		t.Fatalf("alice: %v", r.Body)
	}
}

func TestWebhookAndSlackDestinationsAreValidatedBeforeAnythingIsSent(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	e.verify(t, c, "owner@example.com")

	for name, body := range map[string]map[string]string{
		"plain http":        {"channel": "webhook", "destination": "http://example.com/hook"},
		"private address":   {"channel": "webhook", "destination": "https://127.0.0.1/hook"},
		"not slack":         {"channel": "slack", "destination": "https://example.com/services/T/B/X"},
		"not discord":       {"channel": "discord", "destination": "https://example.com/api/webhooks/1/x"},
		"not teams":         {"channel": "teams", "destination": "https://example.com/workflows/abc"},
		"telegram no token": {"channel": "telegram", "destination": "-1001234567890"},
		"telegram bad chat": {"channel": "telegram", "destination": "not a chat", "bot_token": "123:test-token-not-a-real-secret"},
		"ntfy ip address":   {"channel": "ntfy", "destination": "https://127.0.0.1/hawkeye-alerts"},
		"ntfy bad topic":    {"channel": "ntfy", "destination": "my alerts"},
		"ntfy bad token":    {"channel": "ntfy", "destination": "hawkeye-alerts", "token": "not-a-token"},
		"missing":           {"channel": "webhook", "destination": ""},
		"unsupported kind":  {"channel": "sms", "destination": "+15555550100"},
		"email not allowed": {"channel": "webhook", "destination": "a@example.com"},
	} {
		if r := c.call("POST", "/api/v1/notification-settings", body); r.Status != 400 || errCode(r) != "VALIDATION_ERROR" {
			t.Errorf("%s: %d %v", name, r.Status, r.Body)
		}
	}

	list := c.call("GET", "/api/v1/notification-settings", nil).Body["notification_settings"].([]any)
	id := list[0].(map[string]any)["id"].(string)
	// The owner's own (confirmed) email address can be sent a test alert.
	before := len(e.mail.Messages())
	if r := c.call("POST", "/api/v1/notification-settings/"+id+"/test", nil); r.Status != 204 {
		t.Fatalf("a test alert to a confirmed email recipient: %d %v", r.Status, r.Body)
	}
	if msgs := e.mail.Messages(); len(msgs) != before+1 || msgs[len(msgs)-1].To != "owner@example.com" || msgs[len(msgs)-1].Subject != "HawkEye test alert" {
		t.Fatalf("expected one test alert email to the owner, got %+v", e.mail.Messages())
	}
}

func TestTestAlertsNeverReachAnUnconfirmedAddressAndAreRateLimited(t *testing.T) {
	e := newEnvOpts(t, 1000, envOpts{shared: true, emailPerH: 2}) // the real, database-backed per-address limiter: 2 emails per address per hour
	c, _ := e.register(t, "owner@example.com")
	e.verify(t, c, "owner@example.com")

	// Adding another address emails it a confirmation link; until it confirms, a test must not be possible.
	created := c.call("POST", "/api/v1/notification-settings", map[string]string{"channel": "email", "destination": "stranger@example.com"})
	if created.Status != 201 {
		t.Fatalf("%d %v", created.Status, created.Body)
	}
	strangerID := created.Body["notification_setting"].(map[string]any)["id"].(string)
	sent := len(e.mail.Messages())
	if r := c.call("POST", "/api/v1/notification-settings/"+strangerID+"/test", nil); r.Status != 409 || errCode(r) != "NOT_VERIFIED" {
		t.Fatalf("a test to an unconfirmed address: %d %v", r.Status, r.Body)
	}
	if len(e.mail.Messages()) != sent {
		t.Fatal("an unconfirmed address was emailed")
	}

	// The owner's own address: a few tests are fine, then the per-address limit stops it.
	list := c.call("GET", "/api/v1/notification-settings", nil).Body["notification_settings"].([]any)
	var ownID string
	for _, it := range list {
		if m := it.(map[string]any); m["destination"] == "owner@example.com" {
			ownID = m["id"].(string)
		}
	}
	limited := false
	for range 6 {
		if r := c.call("POST", "/api/v1/notification-settings/"+ownID+"/test", nil); r.Status == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("repeated test alerts to one address were never rate limited")
	}
	tests := 0
	for _, m := range e.mail.Messages() {
		if m.Subject == "HawkEye test alert" {
			tests++
		}
	}
	if tests != 2 {
		t.Fatalf("%d test alerts were sent; the per-address limit is 2 an hour", tests)
	}
}

func TestMaintenanceWindowsArePaidAndOwnerOnly(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	if r := c.call("GET", "/api/v1/maintenance-windows", nil); r.Status != 200 || len(r.Body["maintenance_windows"].([]any)) != 0 {
		t.Fatalf("list: %d %v", r.Status, r.Body)
	}
	body := map[string]any{"name": "Deploy", "starts_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339), "duration_minutes": 30, "all_monitors": true}
	if r := c.call("POST", "/api/v1/maintenance-windows", body); r.Status != 403 || errCode(r) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("free plan: %d %v", r.Status, r.Body)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'pro')`); err != nil {
		t.Fatal(err)
	}
	r := c.call("POST", "/api/v1/maintenance-windows", body)
	if r.Status != 201 {
		t.Fatalf("pro plan: %d %v", r.Status, r.Body)
	}
	w := r.Body["maintenance_window"].(map[string]any)
	if w["status"] != "upcoming" || w["name"] != "Deploy" {
		t.Fatalf("%v", w)
	}
	if r := c.call("POST", "/api/v1/maintenance-windows", map[string]any{"name": "", "duration_minutes": 0}); r.Status != 400 || errCode(r) != "VALIDATION_ERROR" {
		t.Fatalf("validation: %d %v", r.Status, r.Body)
	}
	if r := c.call("DELETE", "/api/v1/maintenance-windows/"+w["id"].(string), nil); r.Status != 204 {
		t.Fatalf("delete: %d", r.Status)
	}
	if r := c.call("DELETE", "/api/v1/maintenance-windows/not-a-uuid", nil); r.Status != 404 {
		t.Fatalf("bad id: %d", r.Status)
	}
}

func TestStatusPageIsPublicOnlyOnceTheOwnerPublishesIt(t *testing.T) {
	e := newEnv(t, 1000)
	owner, _ := e.register(t, "owner@example.com")
	other, _ := e.register(t, "other@example.com")
	mon := owner.call("POST", "/api/v1/monitors", monitorBody("Website"))
	if mon.Status != 201 {
		t.Fatalf("%d %v", mon.Status, mon.Body)
	}
	id := mon.Body["monitor"].(map[string]any)["id"].(string)

	anon := e.newClient(t)
	if r := anon.do("GET", "/api/v1/public/status/acme", nil, false); r.Status != 404 {
		t.Fatalf("no page yet: %d", r.Status)
	}
	if r := anon.do("POST", "/api/v1/status-pages", map[string]any{}, true); r.Status == 201 {
		t.Fatal("anonymous callers cannot create pages")
	}
	if g := owner.call("GET", "/api/v1/status-pages", nil); g.Status != 200 || len(g.Body["status_pages"].([]any)) != 0 || g.Body["max"] != float64(1) {
		t.Fatalf("Free starts with no pages and room for one: %d %v", g.Status, g.Body)
	}

	cfg := map[string]any{"slug": "acme", "title": "Acme status", "published": false, "monitors": []map[string]any{{"monitor_id": id, "display_name": "Website"}}}
	created := owner.call("POST", "/api/v1/status-pages", cfg)
	if created.Status != 201 {
		t.Fatalf("%d %v", created.Status, created.Body)
	}
	page := "/api/v1/status-pages/" + created.Body["status_page"].(map[string]any)["id"].(string)
	if r := anon.do("GET", "/api/v1/public/status/acme", nil, false); r.Status != 404 {
		t.Fatalf("a draft is not public: %d", r.Status)
	}
	cfg["published"] = true
	if r := owner.call("PUT", page, cfg); r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	r := anon.do("GET", "/api/v1/public/status/acme", nil, false)
	if r.Status != 200 || r.Body["title"] != "Acme status" || r.Body["overall"] != "operational" || len(r.Body["monitors"].([]any)) != 1 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	// Free includes one page: a second is refused with the plan's limit.
	second := owner.call("POST", "/api/v1/status-pages", map[string]any{"slug": "acme-two", "title": "Two", "monitors": []map[string]any{}})
	if d, _ := second.Body["error"].(map[string]any)["details"].(map[string]any); second.Status != 403 || errCode(second) != "PLAN_LIMIT_REACHED" || d["limit_type"] != "status_pages" {
		t.Fatalf("%d %v", second.Status, second.Body)
	}

	// Another organization cannot take the address, use this organization's monitor, or touch its page.
	cfg2 := map[string]any{"slug": "ACME", "title": "Copycat", "monitors": []map[string]any{}}
	if r := other.call("POST", "/api/v1/status-pages", cfg2); r.Status != 409 || errCode(r) != "SLUG_TAKEN" {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	cfg2["slug"] = "copycat"
	cfg2["monitors"] = []map[string]any{{"monitor_id": id}}
	if r := other.call("POST", "/api/v1/status-pages", cfg2); r.Status != 400 || errCode(r) != "VALIDATION_ERROR" {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	for _, m := range []string{"GET", "DELETE"} {
		if r := other.call(m, page, nil); r.Status != 404 {
			t.Fatalf("%s another organization's page: %d", m, r.Status)
		}
	}
	if r := owner.call("GET", "/api/v1/status-pages/not-a-uuid", nil); r.Status != 404 {
		t.Fatalf("%d", r.Status)
	}

	if r := owner.call("DELETE", page, nil); r.Status != 204 {
		t.Fatalf("%d", r.Status)
	}
	if r := anon.do("GET", "/api/v1/public/status/acme", nil, false); r.Status != 404 {
		t.Fatalf("deleted: %d", r.Status)
	}
}

func TestRegionsEndpointAndMonitorRegionValidation(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	r := c.call("GET", "/api/v1/regions", nil)
	list, _ := r.Body["regions"].([]any)
	if r.Status != 200 || r.Body["primary"] != "primary" || len(list) != 1 || r.Body["max_regions"] != float64(1) {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	body := monitorBody("Site")
	body["regions"] = []string{"nope"}
	if r := c.call("POST", "/api/v1/monitors", body); r.Status != 400 || errCode(r) != "VALIDATION_ERROR" {
		t.Fatalf("unknown region: %d %v", r.Status, r.Body)
	}
	body["regions"] = []string{"primary"}
	created := c.call("POST", "/api/v1/monitors", body)
	if created.Status != 201 {
		t.Fatalf("%d %v", created.Status, created.Body)
	}
	id := created.Body["monitor"].(map[string]any)["id"].(string)
	got := c.call("GET", "/api/v1/monitors/"+id+"/regions", nil)
	states, _ := got.Body["regions"].([]any)
	if got.Status != 200 || len(states) != 1 || states[0].(map[string]any)["status"] != "unknown" {
		t.Fatalf("%d %v", got.Status, got.Body)
	}
	if r := c.call("GET", "/api/v1/monitors/"+uuid.NewString()+"/regions", nil); r.Status != 404 {
		t.Fatalf("%d", r.Status)
	}
}

func TestStatusPageBrandingOverHTTP(t *testing.T) {
	e := newEnv(t, 1000)
	owner, _ := e.register(t, "owner@example.com")
	id := owner.call("POST", "/api/v1/monitors", monitorBody("Website")).Body["monitor"].(map[string]any)["id"].(string)
	cfg := map[string]any{"slug": "client-a", "title": "Client A", "published": true, "monitors": []map[string]any{{"monitor_id": id}}}
	page := "/api/v1/status-pages/" + owner.call("POST", "/api/v1/status-pages", cfg).Body["status_page"].(map[string]any)["id"].(string)

	// Free: no logo, no color.
	if status, _, _ := owner.raw("PUT", page+"/logo", logoPNG(t, 60, 20), map[string]string{"Content-Type": "image/png"}); status != 403 {
		t.Fatalf("Free uploads no page logo: %d", status)
	}
	cfg["accent_color"] = "#1a73e8"
	if r := owner.call("PUT", page, cfg); r.Status != 403 || errCode(r) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("%d %v", r.Status, r.Body)
	}

	if _, err := e.pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'pro')`); err != nil {
		t.Fatal(err)
	}
	if r := owner.call("PUT", page, cfg); r.Status != 200 {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
	status, _, body := owner.raw("PUT", page+"/logo", logoPNG(t, 60, 20), map[string]string{"Content-Type": "image/png"})
	if status != 200 || !strings.Contains(string(body), `"has_logo":true`) {
		t.Fatalf("%d %s", status, body)
	}

	anon := e.newClient(t)
	pub := anon.do("GET", "/api/v1/public/status/client-a", nil, false)
	b, _ := pub.Body["branding"].(map[string]any)
	logoURL, _ := b["logo_url"].(string)
	if pub.Status != 200 || b["accent_color"] != "#1a73e8" || b["powered_by"] != true || !strings.HasPrefix(logoURL, "/api/v1/public/status/client-a/logo?v=") {
		t.Fatalf("%d %v", pub.Status, pub.Body)
	}
	res, err := http.Get(e.srv.URL + logoURL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(res.Header.Get("Cache-Control"), "public") {
		t.Fatalf("%d %v", res.StatusCode, res.Header)
	}
	if res, _ := http.Get(e.srv.URL + "/api/v1/public/status/nope/logo"); res.StatusCode != 404 {
		t.Fatalf("an unknown page has no logo: %d", res.StatusCode)
	}
	if r := owner.call("DELETE", page+"/logo", nil); r.Status != 200 || r.Body["status_page"].(map[string]any)["has_logo"] != false {
		t.Fatalf("%d %v", r.Status, r.Body)
	}
}
