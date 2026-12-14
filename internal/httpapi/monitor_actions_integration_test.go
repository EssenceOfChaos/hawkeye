package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// monitorOf returns the "monitor" object of a response, failing on another status.
func monitorOf(t *testing.T, r resp, status int) map[string]any {
	t.Helper()
	if r.Status != status {
		t.Fatalf("want %d, got %d %v", status, r.Status, r.Body)
	}
	return r.Body["monitor"].(map[string]any)
}

func TestResetStatsSetsTheDateAndRestoreClearsIt(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	id := newMonitorID(t, c, "Shop front")

	if m := monitorOf(t, c.call("GET", "/api/v1/monitors/"+id, nil), 200); m["stats_since"] != nil {
		t.Fatalf("a new monitor has no reset: %v", m["stats_since"])
	}
	first := monitorOf(t, c.call("POST", "/api/v1/monitors/"+id+"/reset-stats", nil), 200)
	since, err := time.Parse(time.RFC3339Nano, first["stats_since"].(string))
	if err != nil || time.Since(since).Abs() > 5*time.Second {
		t.Fatalf("stats_since should be now: %v (%v)", first["stats_since"], err)
	}
	time.Sleep(10 * time.Millisecond)
	second := monitorOf(t, c.call("POST", "/api/v1/monitors/"+id+"/reset-stats", nil), 200)
	if later, _ := time.Parse(time.RFC3339Nano, second["stats_since"].(string)); !later.After(since) {
		t.Fatalf("a second reset moves the date: %v then %v", since, later)
	}
	if m := monitorOf(t, c.call("DELETE", "/api/v1/monitors/"+id+"/reset-stats", nil), 200); m["stats_since"] != nil {
		t.Fatalf("restore clears the date: %v", m["stats_since"])
	}
}

func TestResetStatsIsScopedAndLogged(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	e.setOrgPlan(t, org, "pro")
	id := newMonitorID(t, owner, "Shop front")
	other, _ := e.register(t, "other@example.com")

	for _, method := range []string{"POST", "DELETE"} {
		if r := other.call(method, "/api/v1/monitors/"+id+"/reset-stats", nil); r.Status != 404 {
			t.Fatalf("%s from another organization: %d %v", method, r.Status, r.Body)
		}
	}
	_, readToken := newKey(t, owner, map[string]any{"name": "Read", "scope": "read"})
	if r := e.keyClient(t, readToken).call("POST", "/api/v1/monitors/"+id+"/reset-stats", nil); r.Status != 403 {
		t.Fatalf("a read-only key can't reset: %d %v", r.Status, r.Body)
	}

	monitorOf(t, owner.call("POST", "/api/v1/monitors/"+id+"/reset-stats", nil), 200)
	monitorOf(t, owner.call("DELETE", "/api/v1/monitors/"+id+"/reset-stats", nil), 200)
	events := logOf(t, owner, "/api/v1/security-log")
	for _, action := range []string{"monitor.stats_reset", "monitor.stats_restored"} {
		if tg := find(t, events, action)["target"].(map[string]any); tg["id"] != id || tg["name"] != "Shop front" {
			t.Fatalf("%s target: %v", action, tg)
		}
	}
	if got := actions(events); got[0] != "monitor.stats_restored" || got[1] != "monitor.stats_reset" {
		t.Fatalf("newest first: %v", got)
	}
}

// incidentsIn returns the "incidents" list of a JSON body.
func incidentsIn(t *testing.T, body map[string]any) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, v := range body["incidents"].([]any) {
		out = append(out, v.(map[string]any))
	}
	return out
}

// After a reset, an incident resolved before it leaves the monitor's page, its status page and its client link; an open one stays. The
// organization's incident list keeps both and labels the earlier one.
func TestResetHidesEarlierIncidentsFromTheMonitorAndPublicPages(t *testing.T) {
	e, owner, _ := teamEnv(t) // Agency: status pages and client links
	tag := owner.call("POST", "/api/v1/tags", map[string]any{"name": "Acme"}).Body["tag"].(map[string]any)["id"].(string)
	mon := newMonitorID(t, owner, "Acme shop")
	owner.call("POST", "/api/v1/monitors/bulk", map[string]any{"monitor_ids": []string{mon}, "action": "add_tags", "tag_ids": []string{tag}})
	seedIncident(t, e, mon, 48*time.Hour, false)
	seedIncident(t, e, mon, time.Hour, true)
	if r := owner.call("POST", "/api/v1/status-pages", map[string]any{"slug": "acme", "title": "Acme", "published": true,
		"monitors": []map[string]any{{"monitor_id": mon}}}); r.Status != 201 {
		t.Fatalf("status page: %d %v", r.Status, r.Body)
	}
	link := owner.call("POST", "/api/v1/client-links", map[string]any{"name": "Acme", "tag_id": tag})
	if link.Status != 201 {
		t.Fatalf("client link: %d %v", link.Status, link.Body)
	}
	token := strings.TrimPrefix(link.Body["url"].(string), "http://app.test/client#")
	anon := e.newClient(t)
	counts := func() [4]int {
		t.Helper()
		ownList := owner.call("GET", "/api/v1/monitors/"+mon+"/incidents", nil)
		code, _, body := e.publicGet(t, "/api/v1/public/client?token="+token)
		var client map[string]any
		if code != 200 || json.Unmarshal([]byte(body), &client) != nil {
			t.Fatalf("client link: %d %s", code, body)
		}
		all := owner.call("GET", "/api/v1/incidents", nil)
		return [4]int{len(incidentsIn(t, ownList.Body)), len(publicIncidents(t, anon, "acme")), len(incidentsIn(t, client["client_link"].(map[string]any))), len(incidentsIn(t, all.Body))}
	}
	if got := counts(); got != [4]int{2, 2, 2, 2} {
		t.Fatalf("before the reset (monitor, status page, client link, all): %v", got)
	}
	monitorOf(t, owner.call("POST", "/api/v1/monitors/"+mon+"/reset-stats", nil), 200)
	if got := counts(); got != [4]int{1, 1, 1, 2} {
		t.Fatalf("after the reset (monitor, status page, client link, all): %v", got)
	}
	for _, inc := range incidentsIn(t, owner.call("GET", "/api/v1/incidents", nil).Body) {
		if want := inc["status"] == "resolved"; inc["before_stats_reset"] != want {
			t.Fatalf("before_stats_reset on the %s incident: %v", inc["status"], inc["before_stats_reset"])
		}
	}
}

func TestRestoreBringsHistoryBack(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "owner@example.com")
	m := newMonitorID(t, c, "Site")
	seedResults(t, e, m, 100, 6*time.Minute, time.Minute, 10, 250)
	seedIncident(t, e, m, 5*time.Hour, false)
	total := func() (float64, int) {
		t.Helper()
		u := c.call("GET", "/api/v1/monitors/"+m+"/uptime?range=24h", nil)
		if u.Status != 200 {
			t.Fatalf("%d %v", u.Status, u.Body)
		}
		return u.Body["uptime"].(map[string]any)["total_checks"].(float64), len(incidentsIn(t, c.call("GET", "/api/v1/monitors/"+m+"/incidents", nil).Body))
	}
	checks, incidents := total()
	if checks != 100 || incidents != 1 {
		t.Fatalf("before: %v checks, %d incidents", checks, incidents)
	}
	monitorOf(t, c.call("POST", "/api/v1/monitors/"+m+"/reset-stats", nil), 200)
	if checks, incidents := total(); checks != 0 || incidents != 0 {
		t.Fatalf("after the reset: %v checks, %d incidents", checks, incidents)
	}
	monitorOf(t, c.call("DELETE", "/api/v1/monitors/"+m+"/reset-stats", nil), 200)
	if checks, incidents := total(); checks != 100 || incidents != 1 {
		t.Fatalf("restored: %v checks, %d incidents", checks, incidents)
	}
}

func TestCloneEndpoint(t *testing.T) {
	e := newEnv(t, 1000)
	owner, _ := e.register(t, "owner@example.com")
	id := newMonitorID(t, owner, "Shop front")
	other, _ := e.register(t, "other@example.com")
	if r := other.call("POST", "/api/v1/monitors/"+id+"/clone", nil); r.Status != 404 {
		t.Fatalf("another organization's monitor: %d %v", r.Status, r.Body)
	}
	clone := monitorOf(t, owner.call("POST", "/api/v1/monitors/"+id+"/clone", nil), 201)
	if clone["name"] != "Shop front (copy)" || clone["enabled"] != false || clone["id"] == id {
		t.Fatalf("clone: %v", clone)
	}
	ev := find(t, logOf(t, owner, "/api/v1/security-log"), "monitor.created")
	if tg := ev["target"].(map[string]any); tg["id"] != clone["id"] || ev["details"].(map[string]any)["cloned_from"] != id {
		t.Fatalf("security log: %v", ev)
	}
}

// A copy faces the checks creating it would: repeating a write request needs a verified address.
func TestCloneOfAWriteRequestNeedsAVerifiedAddress(t *testing.T) {
	e := newEnv(t, 1000)
	owner, _ := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	body := monitorBody("Webhook")
	body["method"], body["check_interval_seconds"] = "POST", 300
	id := monitorOf(t, owner.call("POST", "/api/v1/monitors", body), 201)["id"].(string)
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET email_verified_at = NULL WHERE email = 'owner@example.com'`); err != nil {
		t.Fatal(err)
	}
	if r := owner.call("POST", "/api/v1/monitors/"+id+"/clone", nil); r.Status != 403 || errCode(r) != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("unverified clone of a POST check: %d %v", r.Status, r.Body)
	}
}

func TestQuickMaintenanceEndpoints(t *testing.T) {
	e, owner, org := teamEnv(t) // Agency
	id := newMonitorID(t, owner, "Shop front")
	path := "/api/v1/monitors/" + id + "/maintenance"

	member, _ := e.join(t, "member@example.com", e.invite(t, owner, org, "member@example.com"))
	if r := member.callIn(org, "POST", path, map[string]any{"duration_minutes": 30}); r.Status != 403 {
		t.Fatalf("a member can't start maintenance: %d %v", r.Status, r.Body)
	}
	r := owner.call("POST", path, map[string]any{"duration_minutes": 30})
	if r.Status != 201 || r.Body["maintenance_window"].(map[string]any)["name"] != "Shop front maintenance" {
		t.Fatalf("start: %d %v", r.Status, r.Body)
	}
	m := monitorOf(t, owner.call("GET", "/api/v1/monitors/"+id, nil), 200)
	until, err := time.Parse(time.RFC3339Nano, m["maintenance_until"].(string))
	if err != nil || until.Sub(time.Now().Add(30*time.Minute)).Abs() > 10*time.Second || m["in_maintenance"] != true || m["maintenance_endable"] != true {
		t.Fatalf("monitor in maintenance: %v %v %v (%v)", m["in_maintenance"], m["maintenance_until"], m["maintenance_endable"], err)
	}
	if r := owner.call("POST", path, map[string]any{"duration_minutes": 45}); r.Status != 400 {
		t.Fatalf("45 minutes: %d %v", r.Status, r.Body)
	}

	if r := owner.call("DELETE", path, nil); r.Status != 200 || r.Body["ended"] != float64(1) {
		t.Fatalf("end: %d %v", r.Status, r.Body)
	}
	m = monitorOf(t, owner.call("GET", "/api/v1/monitors/"+id, nil), 200)
	if m["in_maintenance"] != false || m["maintenance_until"] != nil || m["maintenance_endable"] != false {
		t.Fatalf("after ending: %v %v %v", m["in_maintenance"], m["maintenance_until"], m["maintenance_endable"])
	}
	if r := owner.call("DELETE", path, nil); r.Status != 409 || errCode(r) != "NO_MAINTENANCE_TO_END" {
		t.Fatalf("nothing to end: %d %v", r.Status, r.Body)
	}
	events := logOf(t, owner, "/api/v1/security-log")
	if got := actions(events); got[0] != "maintenance.ended" || got[1] != "maintenance.scheduled" {
		t.Fatalf("security log: %v", got)
	}
	if tg := find(t, events, "maintenance.ended")["target"].(map[string]any); tg["name"] != "Shop front maintenance" {
		t.Fatalf("ended target: %v", tg)
	}

	other, otherOrg := e.register(t, "free@example.com")
	_ = otherOrg
	free := newMonitorID(t, other, "Blog")
	if r := other.call("POST", "/api/v1/monitors/"+free+"/maintenance", map[string]any{"duration_minutes": 30}); r.Status != 403 || errCode(r) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("Free: %d %v", r.Status, r.Body)
	}
	if r := other.call("POST", path, map[string]any{"duration_minutes": 30}); r.Status != 404 && r.Status != 403 {
		t.Fatalf("another organization's monitor: %d %v", r.Status, r.Body)
	}
}
