package httpapi_test

import (
	"strings"
	"testing"
)

func monitorBody(name string) map[string]any {
	return map[string]any{"name": name, "url": "https://example.com"}
}

func TestMonitorCRUDOverHTTP(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "m@example.com")

	r := c.call("POST", "/api/v1/monitors", monitorBody("Home"))
	if r.Status != 201 {
		t.Fatalf("create: %d %v", r.Status, r.Body)
	}
	m := r.Body["monitor"].(map[string]any)
	id := m["id"].(string)
	if m["check_interval_seconds"].(float64) != 300 || m["current_status"] != "unknown" {
		t.Fatalf("defaults: %v", m)
	}

	if r := c.call("GET", "/api/v1/monitors", nil); r.Status != 200 || r.Body["total"].(float64) != 1 {
		t.Fatalf("list: %d %v", r.Status, r.Body)
	}
	r = c.call("PATCH", "/api/v1/monitors/"+id, map[string]any{"name": "Renamed", "expected_status_code": 200})
	if r.Status != 200 || r.Body["monitor"].(map[string]any)["name"] != "Renamed" {
		t.Fatalf("patch: %d %v", r.Status, r.Body)
	}
	if r := c.call("POST", "/api/v1/monitors/"+id+"/pause", nil); r.Status != 200 || r.Body["monitor"].(map[string]any)["enabled"] != false {
		t.Fatalf("pause: %d %v", r.Status, r.Body)
	}
	if r := c.call("POST", "/api/v1/monitors/"+id+"/resume", nil); r.Status != 200 || r.Body["monitor"].(map[string]any)["enabled"] != true {
		t.Fatalf("resume: %d %v", r.Status, r.Body)
	}
	if r := c.call("DELETE", "/api/v1/monitors/"+id, nil); r.Status != 204 {
		t.Fatalf("delete: %d", r.Status)
	}
	if r := c.call("GET", "/api/v1/monitors/"+id, nil); r.Status != 404 || errCode(r) != "NOT_FOUND" {
		t.Fatalf("get deleted: %d %v", r.Status, r.Body)
	}
}

func TestClientCannotSetInternalState(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "s@example.com")
	body := monitorBody("Home")
	body["current_status"] = "up"
	body["consecutive_failures"] = 99
	body["last_checked_at"] = "2020-01-01T00:00:00Z"
	body["organization_id"] = "00000000-0000-0000-0000-000000000001"
	body["enabled"] = false
	m := c.call("POST", "/api/v1/monitors", body).Body["monitor"].(map[string]any)
	if m["current_status"] != "unknown" || m["consecutive_failures"].(float64) != 0 || m["last_checked_at"] != nil || m["enabled"] != true {
		t.Fatalf("internal state was client-controlled: %v", m)
	}
	patched := c.call("PATCH", "/api/v1/monitors/"+m["id"].(string), map[string]any{"current_status": "down", "consecutive_failures": 5}).Body["monitor"].(map[string]any)
	if patched["current_status"] != "unknown" || patched["consecutive_failures"].(float64) != 0 {
		t.Fatalf("patch changed internal state: %v", patched)
	}
}

// Phase 3 acceptance criterion.
func TestFreeUserLimitedToFiveMonitors(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "f@example.com")
	for i := 1; i <= 5; i++ {
		if r := c.call("POST", "/api/v1/monitors", monitorBody("m")); r.Status != 201 {
			t.Fatalf("monitor %d: %d %v", i, r.Status, r.Body)
		}
	}
	r := c.call("POST", "/api/v1/monitors", monitorBody("sixth"))
	if r.Status != 403 || errCode(r) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("sixth: %d %v", r.Status, r.Body)
	}
	d := r.Body["error"].(map[string]any)["details"].(map[string]any)
	next := d["next_plan"].(map[string]any)
	if d["limit"].(float64) != 5 || d["used"].(float64) != 5 || d["limit_type"] != "monitors" || d["plan"] != "free" ||
		d["upgrade_url"] != "http://app.test/billing" || next["code"] != "pro" || next["max_monitors"].(float64) != 50 {
		t.Fatalf("details: %v", d)
	}

	u := c.call("GET", "/api/v1/usage", nil).Body["usage"].(map[string]any)
	if u["monitors_used"].(float64) != 5 || u["monitor_limit"].(float64) != 5 || u["over_limit"] != false {
		t.Fatalf("usage: %v", u)
	}

	// Intervals below the plan minimum are rejected server-side too.
	body := monitorBody("fast")
	body["check_interval_seconds"] = 60
	e.pool.Exec(t.Context(), `UPDATE monitors SET deleted_at = now() WHERE id = (SELECT id FROM monitors LIMIT 1)`)
	if r := c.call("POST", "/api/v1/monitors", body); r.Status != 403 || errCode(r) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("fast interval: %d %v", r.Status, r.Body)
	}
}

func TestMonitorTenantIsolationOverHTTP(t *testing.T) {
	e := newEnv(t, 1000)
	alice, aliceOrg := e.register(t, "alice@example.com")
	bob, _ := e.register(t, "bob@example.com")
	id := alice.call("POST", "/api/v1/monitors", monitorBody("secret")).Body["monitor"].(map[string]any)["id"].(string)

	for name, r := range map[string]resp{
		"get":    bob.call("GET", "/api/v1/monitors/"+id, nil),
		"patch":  bob.call("PATCH", "/api/v1/monitors/"+id, map[string]any{"name": "pwned"}),
		"pause":  bob.call("POST", "/api/v1/monitors/"+id+"/pause", nil),
		"delete": bob.call("DELETE", "/api/v1/monitors/"+id, nil),
	} {
		if r.Status != 404 {
			t.Errorf("%s: want 404, got %d %v", name, r.Status, r.Body)
		}
	}
	if l := bob.call("GET", "/api/v1/monitors", nil); l.Body["total"].(float64) != 0 {
		t.Fatalf("bob sees alice's monitors: %v", l.Body)
	}

	// Naming someone else's organization in the header must not grant access.
	req := func(method, path string, hdr string) int {
		return bob.doWithHeader(method, path, hdr)
	}
	if st := req("GET", "/api/v1/monitors", aliceOrg); st != 404 {
		t.Fatalf("foreign X-Organization-ID: %d", st)
	}
	if st := req("GET", "/api/v1/monitors", "garbage"); st != 404 {
		t.Fatalf("malformed X-Organization-ID: %d", st)
	}
	if got := alice.call("GET", "/api/v1/monitors/"+id, nil).Body["monitor"].(map[string]any); got["name"] != "secret" || got["enabled"] != true {
		t.Fatalf("alice's monitor was changed: %v", got)
	}
}

// The Monitors page lists what needs attention first; everyone else keeps the documented order, newest first.
func TestMonitorsWithProblemsFirst(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "sort@example.com")
	ids := map[string]string{}
	for i, name := range []string{"slow", "down", "paused while down", "fine"} {
		ids[name] = c.call("POST", "/api/v1/monitors", monitorBody(name)).Body["monitor"].(map[string]any)["id"].(string)
		if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET created_at = now() - make_interval(hours => $2) WHERE id = $1`, ids[name], 10-i); err != nil {
			t.Fatal(err)
		}
	}
	for q, id := range map[string]string{
		`UPDATE monitors SET current_status = 'down' WHERE id = $1`:                  ids["down"],
		`UPDATE monitors SET current_status = 'down', enabled = false WHERE id = $1`: ids["paused while down"],
	} {
		if _, err := e.pool.Exec(t.Context(), q, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO slowdowns (monitor_id, started_at, threshold_ms, peak_ms) VALUES ($1, now(), 1000, 2500)`, ids["slow"]); err != nil {
		t.Fatal(err)
	}
	names := func(query string) string {
		r := c.call("GET", "/api/v1/monitors"+query, nil)
		if r.Status != 200 {
			t.Fatalf("list %q: %d %v", query, r.Status, r.Body)
		}
		var out []string
		for _, m := range r.Body["monitors"].([]any) {
			out = append(out, m.(map[string]any)["name"].(string))
		}
		return strings.Join(out, ", ")
	}
	if got, want := names(""), "fine, paused while down, down, slow"; got != want {
		t.Errorf("by default: %s, want %s", got, want)
	}
	if got, want := names("?sort=problems"), "down, slow, fine, paused while down"; got != want {
		t.Errorf("problems first: %s, want %s", got, want)
	}
	// The order holds across pages.
	if got, want := names("?sort=problems&limit=2&offset=1"), "slow, fine"; got != want {
		t.Errorf("second page: %s, want %s", got, want)
	}
	if r := c.call("GET", "/api/v1/monitors?sort=name", nil); r.Status != 400 {
		t.Errorf("unknown sort: %d, want 400", r.Status)
	}
}

func TestMonitorValidationAndAuthOverHTTP(t *testing.T) {
	e := newEnv(t, 1000)
	anon := e.newClient(t)
	if r := anon.call("POST", "/api/v1/monitors", monitorBody("x")); r.Status != 401 {
		t.Fatalf("anon create: %d", r.Status)
	}
	c, _ := e.register(t, "v@example.com")
	r := c.call("POST", "/api/v1/monitors", map[string]any{"name": "x", "url": "http://169.254.169.254/"})
	if r.Status != 400 || errCode(r) != "VALIDATION_ERROR" {
		t.Fatalf("metadata url: %d %v", r.Status, r.Body)
	}
	if r := c.call("GET", "/api/v1/monitors?limit=500&status=bogus", nil); r.Status != 400 {
		t.Fatalf("bad query: %d", r.Status)
	}
	if r := c.call("GET", "/api/v1/monitors/not-a-uuid", nil); r.Status != 404 {
		t.Fatalf("bad id: %d", r.Status)
	}
}

func TestPlansEndpointAndOverLimitAfterDowngrade(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "p@example.com")
	r := c.call("GET", "/api/v1/plans", nil)
	pl := r.Body["plans"].([]any)
	if r.Status != 200 || len(pl) != 3 || pl[0].(map[string]any)["code"] != "free" || pl[2].(map[string]any)["monthly_price_cents"].(float64) != 5900 {
		t.Fatalf("plans: %d %v", r.Status, r.Body)
	}

	// Simulate a paid org that lapsed with more monitors than the free plan allows.
	e.pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code='pro')`)
	for range 7 {
		if r := c.call("POST", "/api/v1/monitors", monitorBody("m")); r.Status != 201 {
			t.Fatalf("pro create: %d %v", r.Status, r.Body)
		}
	}
	e.pool.Exec(t.Context(), `UPDATE subscriptions SET status = 'canceled'`)

	if l := c.call("GET", "/api/v1/monitors", nil); l.Body["total"].(float64) != 7 {
		t.Fatalf("monitors must survive: %v", l.Body)
	}
	r = c.call("POST", "/api/v1/monitors", monitorBody("eighth"))
	if r.Status != 403 || errCode(r) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("create over limit: %d %v", r.Status, r.Body)
	}
	msg := r.Body["error"].(map[string]any)["message"].(string)
	if want := "delete 2"; !contains(msg, want) {
		t.Fatalf("message should say how to recover (%q): %s", want, msg)
	}
	u := c.call("GET", "/api/v1/usage", nil).Body["usage"].(map[string]any)
	if u["over_limit"] != true {
		t.Fatalf("usage: %v", u)
	}
	// Existing monitors can still be paused or removed.
	list := c.call("GET", "/api/v1/monitors", nil).Body["monitors"].([]any)
	id := list[0].(map[string]any)["id"].(string)
	if r := c.call("POST", "/api/v1/monitors/"+id+"/pause", nil); r.Status != 200 {
		t.Fatalf("pause over limit: %d", r.Status)
	}
}

func TestAPIMonitorOverHTTP(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "api@example.com")
	e.verify(t, c, "api@example.com") // write methods need a verified address
	body := monitorBody("API")
	body["method"] = "post"
	body["check_interval_seconds"] = 600
	body["headers"] = []map[string]string{{"name": "X-Env", "value": "prod"}}
	body["body"] = `{"ping":true}`
	body["auth"] = map[string]string{"type": "basic", "username": "svc", "secret": "hunter2"}
	body["assertions"] = []map[string]string{{"type": "json_path", "path": "data.ok", "operator": "equals", "value": "true"}}
	r := c.call("POST", "/api/v1/monitors", body)
	if r.Status != 201 {
		t.Fatalf("create: %d %v", r.Status, r.Body)
	}
	m := r.Body["monitor"].(map[string]any)
	auth := m["auth"].(map[string]any)
	if m["method"] != "POST" || m["body"] != `{"ping":true}` || len(m["headers"].([]any)) != 1 || len(m["assertions"].([]any)) != 1 ||
		auth["type"] != "basic" || auth["username"] != "svc" || auth["secret_set"] != true || auth["secret"] != nil {
		t.Fatalf("monitor: %v", m)
	}
	got := c.call("GET", "/api/v1/monitors/"+m["id"].(string), nil)
	if _, ok := got.Body["monitor"].(map[string]any)["auth"].(map[string]any)["secret"]; ok {
		t.Fatalf("secret returned: %v", got.Body)
	}

	body["headers"] = []map[string]string{{"name": "Authorization", "value": "x"}}
	body["assertions"] = []map[string]string{{"type": "json_path", "path": "a[", "operator": "equals"}}
	r = c.call("POST", "/api/v1/monitors", body)
	fields, _ := r.Body["error"].(map[string]any)["details"].(map[string]any)["fields"].(map[string]any)
	if r.Status != 400 || fields["headers[0].name"] == nil || fields["assertions[0].path"] == nil {
		t.Fatalf("validation: %d %v", r.Status, r.Body)
	}
}

func TestStateChangingMethodsRequireAVerifiedEmail(t *testing.T) {
	e := newEnv(t, 1000)
	c, _ := e.register(t, "newbie@example.com")

	// Read-only requests, even with credentials and assertions, are open to every account.
	read := monitorBody("Reader")
	read["method"] = "OPTIONS"
	if r := c.call("POST", "/api/v1/monitors", read); r.Status != 201 {
		t.Fatalf("OPTIONS monitor: %d %v", r.Status, r.Body)
	}
	id := ""
	for _, m := range []string{"POST", "put", "PATCH", "Delete"} {
		w := monitorBody("Writer")
		w["method"] = m
		w["check_interval_seconds"] = 600
		r := c.call("POST", "/api/v1/monitors", w)
		if r.Status != 403 || r.Body["error"].(map[string]any)["code"] != "EMAIL_NOT_VERIFIED" {
			t.Fatalf("%s monitor created by an unverified account: %d %v", m, r.Status, r.Body)
		}
	}
	// A GraphQL query is a POST that only reads, so it is open too; a mutation isn't.
	q := monitorBody("GraphQL query")
	q["graphql"] = map[string]any{"query": "query { status }"}
	qr := c.call("POST", "/api/v1/monitors", q)
	if qr.Status != 201 {
		t.Fatalf("GraphQL query by an unverified account: %d %v", qr.Status, qr.Body)
	}
	// A plain body sent to it makes its POST a text request, which may change data.
	qid := qr.Body["monitor"].(map[string]any)["id"].(string)
	if r := c.call("PATCH", "/api/v1/monitors/"+qid, map[string]any{"body": `{"action":"delete"}`, "check_interval_seconds": 600}); r.Status != 403 || errCode(r) != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("a body sent to a GraphQL query monitor by an unverified account: %d %v", r.Status, r.Body)
	}
	if r := c.call("PATCH", "/api/v1/monitors/"+qid, map[string]any{"name": "Renamed"}); r.Status != 200 {
		t.Fatalf("rename: %d %v", r.Status, r.Body)
	}
	// A mutation step needs it too, with or without a method (a GraphQL step is a POST either way).
	wf := map[string]any{"type": "workflow", "name": "Wipe", "check_interval_seconds": 600, "steps": []any{
		map[string]any{"name": "Wipe", "url": "https://api.example.com/graphql", "graphql": map[string]any{"query": "mutation { wipe }"}}}}
	if r := c.call("POST", "/api/v1/monitors", wf); r.Status != 403 || errCode(r) != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("a mutation step by an unverified account: %d %v", r.Status, r.Body)
	}
	mut := monitorBody("GraphQL mutation")
	mut["graphql"] = map[string]any{"query": "mutation { restart }"}
	mut["check_interval_seconds"] = 600
	if r := c.call("POST", "/api/v1/monitors", mut); r.Status != 403 || errCode(r) != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("GraphQL mutation by an unverified account: %d %v", r.Status, r.Body)
	}
	// Switching an existing monitor to a write method is blocked the same way.
	g := c.call("POST", "/api/v1/monitors", monitorBody("Plain"))
	id = g.Body["monitor"].(map[string]any)["id"].(string)
	if r := c.call("PATCH", "/api/v1/monitors/"+id, map[string]any{"method": "DELETE", "check_interval_seconds": 600}); r.Status != 403 {
		t.Fatalf("patch to DELETE by an unverified account: %d", r.Status)
	}
	if r := c.call("PATCH", "/api/v1/monitors/"+id, map[string]any{"graphql": map[string]any{"query": "mutation { restart }"}, "check_interval_seconds": 600}); r.Status != 403 {
		t.Fatalf("patch to a GraphQL mutation by an unverified account: %d", r.Status)
	}
	// A GraphQL query sent to a GET monitor makes it a POST that only reads: open, as on create.
	if r := c.call("PATCH", "/api/v1/monitors/"+id, map[string]any{"graphql": map[string]any{"query": "{ status }"}}); r.Status != 200 ||
		r.Body["monitor"].(map[string]any)["method"] != "POST" {
		t.Fatalf("patch to a GraphQL query by an unverified account: %d %v", r.Status, r.Body)
	}

	e.verify(t, c, "newbie@example.com")
	w := monitorBody("Writer")
	w["method"] = "POST"
	w["check_interval_seconds"] = 600
	if r := c.call("POST", "/api/v1/monitors", w); r.Status != 201 {
		t.Fatalf("verified account: %d %v", r.Status, r.Body)
	}
	// And the repeat-rate floor applies on top of the plan's.
	w["check_interval_seconds"] = 60
	r := c.call("POST", "/api/v1/monitors", w)
	fields, _ := r.Body["error"].(map[string]any)["details"].(map[string]any)["fields"].(map[string]any)
	if r.Status != 400 || fields["check_interval_seconds"] == nil {
		t.Fatalf("fast write monitor: %d %v", r.Status, r.Body)
	}
}
