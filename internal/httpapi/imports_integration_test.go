package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"hawkeye/internal/imports/uptimerobot"
)

// The keys the stand-in UptimeRobot knows. None of them is real.
const (
	readOnlyKey = "ur-read-only-0123456789abcdef"
	soloKey     = "ur-solo-read-only-0123456789abcdef" // reads the same account, on UptimeRobot Solo with 50 monitors
	writeKey    = "ur-can-write-0123456789abcdef"
	brokenKey   = "ur-broken-read-0123456789abcdef"
	fixturePass = "example-password" // the basic auth password in monitors_basic_auth.json
)

// uptimeRobotStandIn serves Step 1's fixtures the way UptimeRobot does for each key: the read-only key reads everything (soloKey too, on a
// paid plan), the key that can write is told so by the read-only check, a broken key fails on its first read, and any other key is refused.
func uptimeRobotStandIn(t *testing.T) *httptest.Server {
	t.Helper()
	fixture := func(name string) []byte {
		b, err := os.ReadFile("../imports/uptimerobot/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var monitors []json.RawMessage
	for _, f := range []string{"monitors.json", "monitors_basic_auth.json", "monitors_ping.json"} {
		var page struct{ Data []json.RawMessage }
		if err := json.Unmarshal(fixture(f), &page); err != nil {
			t.Fatal(err)
		}
		monitors = append(monitors, page.Data...)
	}
	monitorsBody, _ := json.Marshal(map[string]any{"data": monitors})
	soloUser := bytes.Replace(fixture("user_me.json"), []byte(`"plan": "FREE"`), []byte(`"plan": "Solo"`), 1)
	if bytes.Equal(soloUser, fixture("user_me.json")) {
		t.Fatal("user_me.json no longer names the plan as this stand-in expects")
	}
	files := map[string]string{
		"/user/me": "user_me.json", "/alert-contacts": "alert_contacts.json", "/integrations": "integrations.json",
		"/psps": "psps.json", "/monitor-groups": "monitor_groups.json", "/tags": "tags.json",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		path := strings.TrimSuffix(r.URL.Path, "/")
		if r.Method == http.MethodPatch && path == "/monitors/1" {
			switch key {
			case readOnlyKey, soloKey, brokenKey:
				w.WriteHeader(401)
				_, _ = w.Write(fixture("write_with_read_only_key_401.json"))
			case writeKey:
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{}`))
			default:
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"code":"001-001","message":"Invalid API key."}`))
			}
			return
		}
		switch {
		case key == brokenKey:
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{}`))
		case key != readOnlyKey && key != soloKey:
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{}`))
		case path == "/user/me" && key == soloKey:
			_, _ = w.Write(soloUser)
		case path == "/monitors":
			_, _ = w.Write(monitorsBody)
		case path == "/maintenance-windows":
			w.WriteHeader(403)
			_, _ = w.Write(fixture("maintenance_windows_free_plan_403.json"))
		case files[path] != "":
			_, _ = w.Write(fixture(files[path]))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// syncBuffer is a log destination safe to write from the server's goroutines while the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newImportEnv(t *testing.T, logw *syncBuffer) *env {
	t.Helper()
	o := envOpts{uptimeURL: uptimeRobotStandIn(t).URL}
	if logw != nil {
		o.logw = logw
	}
	return newEnvOpts(t, 100000, o)
}

// owner registers a verified owner on the Agency plan, so every fixture monitor fits.
func (e *env) importOwner(t *testing.T, addr string) (*client, string) {
	t.Helper()
	c, org := e.register(t, addr)
	e.markVerified(t, addr)
	e.setOrgPlan(t, org, "agency")
	return c, org
}

// moveAnswers answers every question with "move" where it is offered, and with the first option otherwise.
func moveAnswers(t *testing.T, stored map[string]any) map[string]string {
	t.Helper()
	out := map[string]string{}
	qs, _ := stored["preview"].(map[string]any)["questions"].([]any)
	for _, q := range qs {
		q := q.(map[string]any)
		opts := q["options"].([]any)
		pick := opts[0].(map[string]any)["value"].(string)
		for _, o := range opts {
			if v := o.(map[string]any)["value"].(string); v == "move" {
				pick = v
			}
		}
		out[q["id"].(string)] = pick
	}
	return out
}

func fieldMessage(r resp, field string) string {
	e, _ := r.Body["error"].(map[string]any)
	d, _ := e["details"].(map[string]any)
	f, _ := d["fields"].(map[string]any)
	s, _ := f[field].(string)
	return s
}

func TestImportPreviewAndApply(t *testing.T) {
	e := newImportEnv(t, nil)
	owner, org := e.importOwner(t, "owner@example.com")

	r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	raw, _ := json.Marshal(r.Body)
	if bytes.Contains(raw, []byte(fixturePass)) {
		t.Fatal("the preview shows a monitor's password")
	}
	items, _ := r.Body["preview"].(map[string]any)["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("preview has no items: %v", r.Body)
	}
	id := r.Body["id"].(string)

	if g := owner.call("GET", "/api/v1/imports/"+id, nil); g.Status != 200 || g.Body["id"] != id {
		t.Fatalf("get: %d %v", g.Status, g.Body)
	}

	a := owner.call("POST", "/api/v1/imports/"+id+"/apply", map[string]any{"answers": moveAnswers(t, r.Body)})
	if a.Status != 200 {
		t.Fatalf("apply: %d %v", a.Status, a.Body)
	}
	created, _ := a.Body["created"].([]any)
	if len(created) == 0 {
		t.Fatalf("apply created nothing: %v", a.Body)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM monitors WHERE organization_id = $1 AND import_source = 'uptimerobot' AND deleted_at IS NULL`, org).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 9 { // 8 fixture monitors, and the ping monitor moved as a website check (the answer "move")
		t.Fatalf("%d imported monitors, want the fixtures' 9", n)
	}
	var audits int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE organization_id = $1 AND action = 'import.applied'`, org).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("%d import.applied events, want 1", audits)
	}

	if again := owner.call("POST", "/api/v1/imports/"+id+"/apply", map[string]any{"answers": moveAnswers(t, r.Body)}); again.Status != 409 {
		t.Fatalf("second apply: %d %v", again.Status, again.Body)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET expires_at = now() - interval '1 minute', applied_at = NULL WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if late := owner.call("POST", "/api/v1/imports/"+id+"/apply", map[string]any{"answers": moveAnswers(t, r.Body)}); late.Status != 410 {
		t.Fatalf("expired apply: %d %v", late.Status, late.Body)
	}

	other, _ := e.importOwner(t, "other@example.com")
	if g := other.call("GET", "/api/v1/imports/"+id, nil); g.Status != 404 {
		t.Fatalf("another organization reads the import: %d", g.Status)
	}
}

func TestImportKeyErrors(t *testing.T) {
	e := newImportEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	for _, c := range []struct{ key, want string }{
		{writeKey, "This key can make changes. Use the read-only API key from UptimeRobot's Integrations & API page."},
		{"ur-unknown-0123456789abcdef", "UptimeRobot didn't accept this key."},
		{"", "is required"},
	} {
		r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": c.key})
		if r.Status != 400 || fieldMessage(r, "key") != c.want {
			t.Errorf("key %q: %d %v", c.key, r.Status, r.Body)
		}
	}
	if r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": brokenKey}); r.Status != 502 {
		t.Errorf("a failing read: %d %v", r.Status, r.Body)
	}
}

func TestImportKeyNeverLogged(t *testing.T) {
	logs := &syncBuffer{}
	e := newImportEnv(t, logs)
	owner, _ := e.importOwner(t, "owner@example.com")

	var bodies []byte
	for _, key := range []string{brokenKey, writeKey, readOnlyKey} {
		r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": key})
		b, _ := json.Marshal(r.Body)
		bodies = append(bodies, b...)
		if key == readOnlyKey {
			a := owner.call("POST", "/api/v1/imports/"+r.Body["id"].(string)+"/apply", map[string]any{"answers": moveAnswers(t, r.Body)})
			if a.Status != 200 {
				t.Fatalf("apply: %d %v", a.Status, a.Body)
			}
			b, _ := json.Marshal(a.Body)
			bodies = append(bodies, b...)
		}
	}
	if !strings.Contains(logs.String(), "reading the account failed") {
		t.Fatal("the failing read was not logged, so this test proves nothing about the log")
	}
	for _, secret := range []string{brokenKey, writeKey, readOnlyKey, fixturePass} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log contains %q", secret)
		}
		if bytes.Contains(bodies, []byte(secret)) {
			t.Errorf("a response contains %q", secret)
		}
	}
}

func TestImportPreviewRateLimit(t *testing.T) {
	e := newImportEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	for i := range 10 {
		if r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey}); r.Status != 201 {
			t.Fatalf("preview %d: %d %v", i+1, r.Status, r.Body)
		}
	}
	if r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey}); r.Status != 429 {
		t.Fatalf("the 11th preview in an hour: %d %v", r.Status, r.Body)
	}
	other, _ := e.importOwner(t, "other@example.com")
	if r := other.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey}); r.Status != 201 {
		t.Fatalf("another organization: %d %v", r.Status, r.Body)
	}
}

func TestImportNotForAPIKeys(t *testing.T) {
	e := newImportEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	id := r.Body["id"].(string)
	_, token := newKey(t, owner, map[string]any{"name": "Everything", "scope": "write"})
	k := e.keyClient(t, token)
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/v1/imports/uptimerobot"},
		{"GET", "/api/v1/imports/" + id},
		{"POST", "/api/v1/imports/" + id + "/apply"},
	} {
		if got := k.call(c.method, c.path, map[string]any{"key": readOnlyKey, "answers": map[string]string{}}); got.Status != 401 && got.Status != 403 {
			t.Errorf("%s %s with an API key: %d %v", c.method, c.path, got.Status, got.Body)
		}
	}
}

func TestImportWithUnreadableCredentialsSaysReadAgain(t *testing.T) {
	e := newImportEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	id := r.Body["id"].(string)
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET secrets = 'not-a-sealed-value' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	a := owner.call("POST", "/api/v1/imports/"+id+"/apply", map[string]any{"answers": moveAnswers(t, r.Body)})
	if a.Status != 409 || errCode(a) != "READ_AGAIN" {
		t.Fatalf("apply: %d %v", a.Status, a.Body)
	}
}

// A paid UptimeRobot account whose monitors fit a cheaper HawkEye plan gets the price comparison, kept with the preview; a Free one doesn't.
func TestImportPreviewComparesPrices(t *testing.T) {
	// The comparison stops 90 days after the prices were checked; this test is about storing it, not the date.
	checked := uptimerobot.Prices.CheckedOn
	uptimerobot.Prices.CheckedOn = time.Now().UTC().Format(time.DateOnly)
	t.Cleanup(func() { uptimerobot.Prices.CheckedOn = checked })

	e := newImportEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")

	r := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": soloKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	sv, _ := r.Body["preview"].(map[string]any)["savings"].(map[string]any)
	// The fixtures' 9 monitors (the ping check moving as a website check) check every 5 minutes: too many for Free, so Pro.
	if sv["hawkeye_plan"] != "pro" || sv["monitors"] != float64(9) || sv["their_monthly_cents"] != float64(2800) ||
		sv["title"] != "It looks like you could save $9 a month by switching!" ||
		!strings.Contains(sv["text"].(string), "Your 9 monitors fit HawkEye Pro at $19 a month for an estimated savings of $9 a month.") || sv["footnote"] == "" {
		t.Fatalf("savings: %v", sv)
	}
	g := owner.call("GET", "/api/v1/imports/"+r.Body["id"].(string), nil)
	if got, _ := g.Body["preview"].(map[string]any)["savings"].(map[string]any); got["text"] != sv["text"] {
		t.Fatalf("the stored preview lost the comparison: %v", g.Body)
	}

	free := owner.call("POST", "/api/v1/imports/uptimerobot", map[string]string{"key": readOnlyKey})
	if _, ok := free.Body["preview"].(map[string]any)["savings"]; free.Status != 201 || ok {
		t.Fatalf("UptimeRobot Free got a comparison: %d %v", free.Status, free.Body)
	}
}
