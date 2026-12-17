package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *env) auditActions(t *testing.T, org string) map[string]int {
	t.Helper()
	rows, err := e.pool.Query(t.Context(), `SELECT action, count(*) FROM audit_events WHERE organization_id = $1 GROUP BY action`, org)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var a string
		var n int
		if err := rows.Scan(&a, &n); err != nil {
			t.Fatal(err)
		}
		out[a] = n
	}
	return out
}

func TestOwnersManagePrivateLocationsAndTheirKeys(t *testing.T) {
	e, owner, org := teamEnv(t)

	r := owner.call("POST", "/api/v1/private-locations", map[string]string{"name": "  Office  "})
	if r.Status != 201 {
		t.Fatalf("create: %d %v", r.Status, r.Body)
	}
	loc := r.Body["location"].(map[string]any)
	id := loc["id"].(string)
	first, _ := r.Body["key"].(string)
	if loc["name"] != "Office" || len(first) < 20 {
		t.Fatalf("create: %v", r.Body)
	}

	// The key is shown once: the list and the keys list carry only its prefix.
	r = owner.call("GET", "/api/v1/private-locations", nil)
	if r.Status != 200 || r.Body["max_locations"].(float64) != 5 || r.Body["max_per_monitor"].(float64) != 5 {
		t.Fatalf("list: %d %v", r.Status, r.Body)
	}
	if locs := r.Body["locations"].([]any); len(locs) != 1 || locs[0].(map[string]any)["online"] != false {
		t.Fatalf("list: %v", r.Body)
	}
	keys := owner.call("GET", "/api/v1/private-locations/"+id+"/keys", nil)
	if keys.Status != 200 || len(keys.Body["keys"].([]any)) != 1 {
		t.Fatalf("keys: %d %v", keys.Status, keys.Body)
	}
	for _, body := range []map[string]any{r.Body, keys.Body} {
		if strings.Contains(toJSON(t, body), first) {
			t.Fatal("a list shows the whole agent key")
		}
	}

	// A second key, which expires; a third is refused until one is revoked.
	soon := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	r = owner.call("POST", "/api/v1/private-locations/"+id+"/keys", map[string]any{"expires_at": soon})
	if r.Status != 201 || r.Body["token"] == "" {
		t.Fatalf("second key: %d %v", r.Status, r.Body)
	}
	second := r.Body["key"].(map[string]any)["id"].(string)
	if r = owner.call("POST", "/api/v1/private-locations/"+id+"/keys", nil); r.Status != 409 || errCode(r) != "TOO_MANY_KEYS" {
		t.Fatalf("third key: %d %v", r.Status, r.Body)
	}
	r = owner.call("PATCH", "/api/v1/private-locations/"+id+"/keys/"+second, map[string]any{"expires_at": nil})
	if r.Status != 200 || r.Body["key"].(map[string]any)["expires_at"] != nil {
		t.Fatalf("no expiry: %d %v", r.Status, r.Body)
	}
	if r = owner.call("DELETE", "/api/v1/private-locations/"+id+"/keys/"+second, nil); r.Status != 204 {
		t.Fatalf("revoke: %d %v", r.Status, r.Body)
	}

	if r = owner.call("PATCH", "/api/v1/private-locations/"+id, map[string]string{"name": "Head office"}); r.Status != 200 || r.Body["name"] != "Head office" {
		t.Fatalf("rename: %d %v", r.Status, r.Body)
	}

	// A monitor that runs from it keeps it from being deleted, and the refusal names the monitor.
	m := owner.call("POST", "/api/v1/monitors", map[string]any{"name": "Intranet", "type": "http", "url": "http://intranet/health",
		"private_location_ids": []string{id}})
	if m.Status != 201 {
		t.Fatalf("monitor: %d %v", m.Status, m.Body)
	}
	r = owner.call("DELETE", "/api/v1/private-locations/"+id, nil)
	if r.Status != 409 || errCode(r) != "LOCATION_IN_USE" || !strings.Contains(toJSON(t, r.Body), "Intranet") {
		t.Fatalf("delete in use: %d %v", r.Status, r.Body)
	}
	if r = owner.call("DELETE", "/api/v1/monitors/"+m.Body["monitor"].(map[string]any)["id"].(string), nil); r.Status != 204 {
		t.Fatalf("delete monitor: %d %v", r.Status, r.Body)
	}
	if r = owner.call("DELETE", "/api/v1/private-locations/"+id, nil); r.Status != 204 {
		t.Fatalf("delete: %d %v", r.Status, r.Body)
	}
	if r = owner.call("DELETE", "/api/v1/private-locations/"+id, nil); r.Status != 404 {
		t.Fatalf("delete again: %d %v", r.Status, r.Body)
	}

	got := e.auditActions(t, org)
	for _, a := range []string{"private_location.created", "private_location.renamed", "private_location.deleted", "agent_key.created",
		"agent_key.expiry_changed", "agent_key.revoked"} {
		if got[a] != 1 {
			t.Errorf("security log %s: %d (all %v)", a, got[a], got)
		}
	}
}

func TestMembersAndAPIKeysOnlyListPrivateLocations(t *testing.T) {
	e, owner, org := teamEnv(t)
	r := owner.call("POST", "/api/v1/private-locations", map[string]string{"name": "Office"})
	if r.Status != 201 {
		t.Fatalf("create: %d %v", r.Status, r.Body)
	}
	id := r.Body["location"].(map[string]any)["id"].(string)

	member, _ := e.join(t, "member@example.com", e.invite(t, owner, org, "member@example.com"))
	if r := member.callIn(org, "GET", "/api/v1/private-locations", nil); r.Status != 200 || len(r.Body["locations"].([]any)) != 1 {
		t.Fatalf("member list: %d %v", r.Status, r.Body)
	}
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/v1/private-locations"}, {"PATCH", "/api/v1/private-locations/" + id}, {"DELETE", "/api/v1/private-locations/" + id},
		{"GET", "/api/v1/private-locations/" + id + "/keys"}, {"POST", "/api/v1/private-locations/" + id + "/keys"},
	} {
		if r := member.callIn(org, c.method, c.path, map[string]string{"name": "Mine"}); r.Status != 403 {
			t.Errorf("member %s %s: %d %v", c.method, c.path, r.Status, r.Body)
		}
	}

	_, token := newKey(t, owner, map[string]any{"name": "Script", "scope": "write"})
	k := e.keyClient(t, token)
	if r := k.call("GET", "/api/v1/private-locations", nil); r.Status != 200 {
		t.Fatalf("key list: %d %v", r.Status, r.Body)
	}
	// Creating a location or a key shows an agent key, so it needs a session.
	if r := k.call("POST", "/api/v1/private-locations", map[string]string{"name": "Scripted"}); r.Status == 201 {
		t.Fatalf("an API key created a location: %v", r.Body)
	}
	if r := k.call("POST", "/api/v1/private-locations/"+id+"/keys", nil); r.Status == 201 {
		t.Fatalf("an API key created an agent key: %v", r.Body)
	}
}

func TestPlansWithoutPrivateLocationsCannotAddOne(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "owner@example.com")
	e.verify(t, owner, "owner@example.com")
	e.setOrgPlan(t, org, "free")
	r := owner.call("POST", "/api/v1/private-locations", map[string]string{"name": "Office"})
	if r.Status == 201 {
		t.Fatalf("the free plan created a location: %v", r.Body)
	}
	if r := owner.call("GET", "/api/v1/private-locations", nil); r.Status != 200 || r.Body["max_locations"].(float64) != 0 {
		t.Fatalf("list: %d %v", r.Status, r.Body)
	}
}
