package httpapi_test

import (
	"strings"
	"testing"
)

func TestMCPCreateGraphQLMonitor(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com") // API keys need a verified address
	e.setOrgPlan(t, org, "pro")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)

	// A query only reads, so it runs every minute on Pro.
	m := mustOK(t, callTool(t, s, "create_monitor", map[string]any{"type": "website", "name": "API", "url": "https://api.example.com/graphql",
		"graphql_query": "query Status($region: String) { status(region: $region) }", "graphql_variables": map[string]any{"region": "us"}}), "create")
	if m["check_interval_seconds"] != float64(60) {
		t.Fatalf("created: %v", m)
	}
	r := owner.call("GET", "/api/v1/monitors/"+m["id"].(string), nil)
	mon := r.Body["monitor"].(map[string]any)
	g, _ := mon["graphql"].(map[string]any)
	if mon["method"] != "POST" || g == nil || g["operation"] != "query" || g["variables"].(map[string]any)["region"] != "us" || mon["body"] != nil {
		t.Fatalf("stored: %v", mon)
	}
	// It checks that the answer has no errors.
	a := mon["assertions"].([]any)
	if len(a) != 1 || a[0].(map[string]any)["path"] != "errors[0]" || a[0].(map[string]any)["operator"] != "not_exists" {
		t.Fatalf("assertions: %v", a)
	}

	// A mutation is a write: at most every 5 minutes.
	if r := callTool(t, s, "create_monitor", map[string]any{"type": "website", "name": "Restart", "url": "https://api.example.com/graphql",
		"graphql_query": "mutation { restart }", "check_interval_minutes": 1}); !r.IsError || !strings.Contains(r.Text, "GraphQL mutation") {
		t.Fatalf("mutation every minute: %+v", r)
	}
	mustOK(t, callTool(t, s, "create_monitor", map[string]any{"type": "website", "name": "Restart", "url": "https://api.example.com/graphql",
		"graphql_query": "mutation { restart }", "check_interval_minutes": 10}), "mutation every 10 minutes")
	// Unless the person says it is safe to repeat.
	safe := mustOK(t, callTool(t, s, "create_monitor", map[string]any{"type": "website", "name": "Restart", "url": "https://api.example.com/graphql",
		"graphql_query": "mutation { restart }", "check_interval_minutes": 1, "repeat_safe": true}), "safe mutation every minute")
	if safe["repeat_safe"] != true || safe["check_interval_seconds"].(float64) != 60 {
		t.Fatalf("safe mutation: %v", safe)
	}
	// GraphQL fields belong to website monitors.
	if r := callTool(t, s, "create_monitor", map[string]any{"type": "dns", "name": "x", "host": "example.com", "graphql_query": "{ a }"}); !r.IsError {
		t.Fatalf("dns with a query: %+v", r)
	}
}

// A GraphQL step from an assistant is sent as POST and gets the errors check, as the app's editor adds it; a query step keeps the check a read.
func TestMCPCreateWorkflowWithAGraphQLStep(t *testing.T) {
	e, owner, _, token := mcpWorkflowEnv(t)
	s := e.mcpSession(t, token)
	orders := map[string]any{"name": "Orders", "url": "https://api.hawkeye.invalid/graphql",
		"graphql_query": "query Orders($token: String) { orders(token: $token) { id } }", "graphql_variables": map[string]any{"token": "{{token}}"}}
	r := mustOK(t, callTool(t, s, "create_workflow", map[string]any{"name": "Orders", "steps": []any{signInStep(), orders}, "secrets": []string{"password"}}), "create")
	id := r["monitor"].(map[string]any)["id"].(string)
	steps := owner.call("GET", "/api/v1/monitors/"+id, nil).Body["monitor"].(map[string]any)["workflow"].(map[string]any)["steps"].([]any)
	st := steps[1].(map[string]any)
	g, _ := st["graphql"].(map[string]any)
	a, _ := st["assertions"].([]any)
	if st["method"] != "POST" || g == nil || g["operation"] != "query" || len(a) != 1 || a[0].(map[string]any)["path"] != "errors[0]" {
		t.Fatalf("stored step: %v", st)
	}
}
