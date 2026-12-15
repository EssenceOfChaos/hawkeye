package httpapi_test

import "testing"

func TestMCPGetMonitorShowsWhatIsUsual(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	e.setOrgPlan(t, org, "pro")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)
	id := newMonitorID(t, owner, "Shop")
	if r := owner.call("PATCH", "/api/v1/monitors/"+id, map[string]any{"slow_usual": true}); r.Status != 200 {
		t.Fatalf("turn it on: %d %v", r.Status, r.Body)
	}
	got := mustOK(t, callTool(t, s, "get_monitor", map[string]any{"monitor_id": id}), "get")
	u, _ := got["usual_response"].(map[string]any)
	if got["slow_usual"] != true || u == nil || u["status"] != "learning" || u["learning_days_left"] != float64(3) {
		t.Fatalf("get_monitor: %v", got)
	}
	if _, ok := u["p50_by_hour"]; ok {
		t.Fatalf("the hourly values stay out of MCP: %v", u)
	}
}

func TestMCPCreateMonitorSlowerThanUsual(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	e.setOrgPlan(t, org, "pro")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)
	m := mustOK(t, callTool(t, s, "create_monitor", map[string]any{"type": "website", "name": "Shop", "url": "https://example.com", "slow_usual": true}), "create")
	r := owner.call("GET", "/api/v1/monitors/"+m["id"].(string), nil)
	stored, _ := r.Body["monitor"].(map[string]any)
	if m["slow_usual"] != true || stored["slow_usual"] != true || stored["slow_checks"] != float64(5) {
		t.Fatalf("created %v, stored %v", m, stored)
	}
}
