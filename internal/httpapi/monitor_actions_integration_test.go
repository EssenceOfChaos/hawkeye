package httpapi_test

import (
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
