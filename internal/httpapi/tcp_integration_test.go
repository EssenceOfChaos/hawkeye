package httpapi_test

import (
	"testing"
)

func tcpBody(name string) map[string]any {
	return map[string]any{"type": "tcp", "name": name, "url": "db.example.com", "tcp_port": 5432}
}

func TestCreateTCPRequiresVerifiedEmail(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "ports@example.com")
	setPlan(t, e, "pro")

	r := c.call("POST", "/api/v1/monitors", tcpBody("Database"))
	if r.Status != 403 || errCode(r) != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("TCP monitor created by an unverified account: %d %v", r.Status, r.Body)
	}
	if msg := r.Body["error"].(map[string]any)["message"]; msg != "Verify your email address to create TCP port monitors." {
		t.Fatalf("message: %v", msg)
	}

	e.verify(t, c, "ports@example.com")
	r = c.call("POST", "/api/v1/monitors", tcpBody("Database"))
	if r.Status != 201 {
		t.Fatalf("verified account: %d %v", r.Status, r.Body)
	}
	m := r.Body["monitor"].(map[string]any)
	tcp, _ := m["tcp"].(map[string]any)
	if m["type"] != "tcp" || m["url"] != "db.example.com" || tcp["port"] != float64(5432) || tcp["label"] != "PostgreSQL" || tcp["paused_for_plan"] != false {
		t.Fatalf("response: %v", m)
	}
	id := m["id"].(string)

	// A PATCH can't change the type, and changes the port.
	r = c.call("PATCH", "/api/v1/monitors/"+id, map[string]any{"type": "http", "tcp_port": 3306})
	if r.Status != 200 || r.Body["monitor"].(map[string]any)["type"] != "tcp" ||
		r.Body["monitor"].(map[string]any)["tcp"].(map[string]any)["port"] != float64(3306) {
		t.Fatalf("patch: %d %v", r.Status, r.Body)
	}

	// Editing a TCP monitor needs a verified address too: an address change leaves the account unverified.
	if _, err := e.pool.Exec(t.Context(), `UPDATE users SET email_verified_at = NULL WHERE email = 'ports@example.com'`); err != nil {
		t.Fatal(err)
	}
	r = c.call("PATCH", "/api/v1/monitors/"+id, map[string]any{"name": "Renamed"})
	if r.Status != 403 || errCode(r) != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("edit by an unverified account: %d %v", r.Status, r.Body)
	}
	// Other monitors stay editable.
	w := c.call("POST", "/api/v1/monitors", monitorBody("Site"))
	if w.Status != 201 {
		t.Fatalf("website monitor: %d %v", w.Status, w.Body)
	}
	if r := c.call("PATCH", "/api/v1/monitors/"+w.Body["monitor"].(map[string]any)["id"].(string), map[string]any{"name": "Site 2"}); r.Status != 200 {
		t.Fatalf("website edit: %d %v", r.Status, r.Body)
	}
}

func TestTCPPortsEndpoint(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "list@example.com") // a Free, unverified account can read the list

	r := c.call("GET", "/api/v1/tcp-ports", nil)
	if r.Status != 200 {
		t.Fatalf("status %d %v", r.Status, r.Body)
	}
	ports, _ := r.Body["ports"].([]any)
	if len(ports) != 32 {
		t.Fatalf("got %d ports", len(ports))
	}
	found := false
	for _, p := range ports {
		p := p.(map[string]any)
		if p["port"] == float64(3389) {
			found = true
			if w, _ := p["warning"].(string); w == "" || p["label"] == "" || p["group"] == "" {
				t.Fatalf("3389: %v", p)
			}
		} else if _, has := p["warning"]; has {
			t.Fatalf("port %v carries a warning", p["port"])
		}
	}
	if !found {
		t.Fatal("3389 missing")
	}

	if r := e.newClient(t).call("GET", "/api/v1/tcp-ports", nil); r.Status != 401 {
		t.Fatalf("signed out: %d", r.Status)
	}
}
