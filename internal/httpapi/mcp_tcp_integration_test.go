package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPCreateTCPMonitor(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	e.setOrgPlan(t, org, "pro")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)

	m := mustOK(t, callTool(t, s, "create_monitor", map[string]any{"type": "tcp", "name": "Database", "host": "db.example.com", "port": 5432}), "create tcp")
	if m["type"] != "tcp" || m["target"] != "db.example.com" || m["port"] != float64(5432) || m["status"] != "unknown" {
		t.Fatalf("created: %v", m)
	}
	id := m["id"].(string)

	got := mustOK(t, callTool(t, s, "get_monitor", map[string]any{"monitor_id": id}), "get tcp")
	if got["type"] != "tcp" || got["target"] != "db.example.com" || got["port"] != float64(5432) {
		t.Fatalf("get_monitor: %v", got)
	}
	list := mustOK(t, callTool(t, s, "list_monitors", nil), "list")
	rows, _ := list["monitors"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["port"] != float64(5432) || rows[0].(map[string]any)["type"] != "tcp" {
		t.Fatalf("list_monitors: %v", list)
	}

	// A port outside the allowlist, and a missing port, are refused with the reason.
	for _, bad := range []map[string]any{
		{"type": "tcp", "name": "Telnet", "host": "db.example.com", "port": 23},
		{"type": "tcp", "name": "No port", "host": "db.example.com"},
	} {
		if r := callTool(t, s, "create_monitor", bad); !r.IsError {
			t.Fatalf("%v should be refused: %+v", bad, r)
		}
	}
}

func TestMCPCreateTCPOnFreeRefused(t *testing.T) {
	e := newEnv(t, 1000)
	owner, _ := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)

	r := callTool(t, s, "create_monitor", map[string]any{"type": "tcp", "name": "Database", "host": "db.example.com", "port": 5432})
	if !r.IsError || !strings.Contains(r.Text, "TCP port monitors are included in the Pro and Agency plans.") {
		t.Fatalf("%+v", r)
	}
}

func TestMCPCreateTCPRefusesURL(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	e.setOrgPlan(t, org, "pro")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)

	const want = "A TCP monitor takes host and port; url, record_type, expected and grace_minutes are for other types."
	for _, extra := range []map[string]any{
		{"url": "https://db.example.com"},
		{"record_type": "A"},
		{"expected": "x"},
		{"grace_minutes": 5},
	} {
		args := map[string]any{"type": "tcp", "name": "Database", "host": "db.example.com", "port": 5432}
		for k, v := range extra {
			args[k] = v
		}
		if r := callTool(t, s, "create_monitor", args); !r.IsError || r.Text != want {
			t.Fatalf("%v: %+v", extra, r)
		}
	}
	if r := callTool(t, s, "create_monitor", map[string]any{"type": "ftp", "name": "x"}); !r.IsError || r.Text != "type must be website, heartbeat, dns or tcp." {
		t.Fatalf("unknown type: %+v", r)
	}
}

func TestMCPCreateTCPRequiresVerifiedEmail(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com") // creating a key needs a verified address
	e.setOrgPlan(t, org, "pro")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)

	// An address change leaves the account unverified while its keys keep working.
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET email_verified_at = NULL WHERE email = 'owner@example.com'`); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"type": "tcp", "name": "Database", "host": "db.example.com", "port": 5432}
	r := callTool(t, s, "create_monitor", args)
	if !r.IsError || r.Text != "Verify your email address to create TCP port monitors." {
		t.Fatalf("unverified: %+v", r)
	}
	// Other monitor types stay open to an unverified account, as on the REST API.
	mustOK(t, callTool(t, s, "create_monitor", map[string]any{"type": "website", "name": "Site", "url": "https://example.com"}), "website")

	e.markVerified(t, "owner@example.com")
	mustOK(t, callTool(t, s, "create_monitor", args), "verified")
}

// port belongs to TCP monitors: the other types refuse it the way they refuse each other's fields.
func TestMCPCreateRefusesPortOnOtherTypes(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	e.setOrgPlan(t, org, "pro")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)

	for _, args := range []map[string]any{
		{"type": "website", "name": "Site", "url": "https://example.com", "port": 5432},
		{"type": "heartbeat", "name": "Backup", "check_interval_minutes": 60, "port": 5432},
		{"type": "dns", "name": "Records", "host": "example.com", "port": 5432},
	} {
		if r := callTool(t, s, "create_monitor", args); !r.IsError || !strings.Contains(r.Text, "port") {
			t.Fatalf("%v should be refused, naming port: %+v", args, r)
		}
	}
	if r := callTool(t, s, "create_monitor", map[string]any{"type": "website", "name": "Site", "url": "https://example.com", "port": 5432}); r.Text !=
		"A website monitor takes url (and optionally check_interval_minutes); host, port, record_type, expected and grace_minutes are for other types." {
		t.Fatalf("website message: %q", r.Text)
	}
}

// The schema says which types take check intervals in seconds and recheck: TCP monitors do.
func TestMCPCreateMonitorSchemaNamesTCP(t *testing.T) {
	e := newEnv(t, 1000)
	owner, _ := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "write"})
	s := e.mcpSession(t, token)

	res, err := s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Name != "create_monitor" {
			continue
		}
		raw, _ := json.Marshal(tool.InputSchema)
		schema := string(raw)
		if strings.Contains(schema, "website and dns only") || strings.Count(schema, "website, dns and tcp only") != 2 {
			t.Fatalf("check_interval_seconds and recheck should say website, dns and tcp only: %s", schema)
		}
		return
	}
	t.Fatal("create_monitor not listed")
}
