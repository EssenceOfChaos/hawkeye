package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/imports/checkly"
)

// The keys the stand-in Checkly knows. None of them is real.
const (
	checklyKey       = "cu_checkly_0123456789abcdef"
	checklyTwoKey    = "cu_checkly_two_accounts_0123456789abcdef"
	checklyBrokenKey = "cu_checkly_broken_0123456789abcdef"
	checklyNoReadKey = "cu_checkly_no_checks_0123456789abcdef"
	checklyPaidKey   = "cu_checkly_starter_0123456789abcdef"
	checklyAccount   = "a0000000-0000-4000-8000-000000000001"
	checklySecond    = "a0000000-0000-4000-8000-000000000002"
)

// checklyStandIn serves the Step 0 fixtures as Checkly does, and fails the test on anything but a GET.
func checklyStandIn(t *testing.T) *httptest.Server {
	t.Helper()
	files := map[string]string{"/v1/accounts": "accounts.json", "/v1/accounts/me": "account_me.json", "/v1/checks": "checks.json",
		"/v1/check-groups": "check_groups.json", "/v1/variables": "variables.json", "/v1/alert-channels": "alert_channels.json",
		"/v1/maintenance-windows": "maintenance_windows.json", "/v1/status-pages": "status_pages.json"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		key, account := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), r.Header.Get("X-Checkly-Account")
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: the import must only read", r.Method, r.URL.Path)
		}
		say := func(status int, body string) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
		switch list := r.URL.Path == "/v1/accounts"; {
		case key != checklyKey && key != checklyTwoKey && key != checklyBrokenKey && key != checklyNoReadKey && key != checklyPaidKey:
			say(401, `{"statusCode":401,"error":"Unauthorized"}`)
		case list && key == checklyTwoKey:
			say(200, `[{"id":"`+checklyAccount+`","name":"Acme"},{"id":"`+checklySecond+`","name":"Acme staging"}]`)
		case !list && account != checklyAccount && account != checklySecond:
			say(404, `{"statusCode":404}`)
		case r.URL.Path == "/v1/checks" && key == checklyBrokenKey:
			say(500, `{}`)
		case r.URL.Path == "/v1/checks" && key == checklyNoReadKey:
			say(403, `{"statusCode":403}`)
		case r.URL.Path == "/v1/accounts/me" && key == checklyPaidKey:
			say(200, `{"plan":"starter","addons":{"communicate":{"tier":"starter"},"resolve":{"tier":"starter"}}}`)
		case files[r.URL.Path] == "":
			t.Errorf("unexpected request %s", r.URL)
			say(404, `{}`)
		default:
			b, err := os.ReadFile("../imports/checkly/testdata/" + files[r.URL.Path])
			if err != nil {
				t.Error(err)
			}
			say(200, string(b))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newChecklyEnv(t *testing.T, logw *syncBuffer) *env {
	t.Helper()
	o := envOpts{checklyURL: checklyStandIn(t).URL, uptimeURL: uptimeRobotStandIn(t).URL}
	if logw != nil {
		o.logw = logw
	}
	return newEnvOpts(t, 100000, o)
}

const checklyPath = "/api/v1/imports/checkly"

func TestChecklyPreviewAndApply(t *testing.T) {
	e := newChecklyEnv(t, nil)
	owner, org := e.importOwner(t, "owner@example.com")
	r := owner.call("POST", checklyPath, map[string]string{"key": checklyKey})
	if r.Status != 201 || r.Body["source"] != "checkly" {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	id := r.Body["id"].(string)
	a := owner.call("POST", "/api/v1/imports/"+id+"/apply", map[string]any{"answers": moveAnswers(t, r.Body)})
	if a.Status != 200 {
		t.Fatalf("apply: %d %v", a.Status, a.Body)
	}
	monitorsIn := func(items any) (n int) {
		list, _ := items.([]any)
		for _, it := range list {
			if it.(map[string]any)["kind"] == "monitor" {
				n++
			}
		}
		return n
	}
	created := monitorsIn(a.Body["created"])
	if created < 8 || monitorsIn(a.Body["failed"]) != 0 {
		t.Fatalf("%d monitors created, failed %v", created, a.Body["failed"])
	}
	count := func(sql string) (n int) {
		t.Helper()
		if err := e.pool.QueryRow(t.Context(), sql, org).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM monitors m JOIN monitor_tags mt ON mt.monitor_id = m.id JOIN tags g ON g.id = mt.tag_id
		WHERE m.organization_id = $1 AND m.import_source = 'checkly' AND g.name = 'checkly'`); n != created {
		t.Errorf("%d of %d monitors are tagged checkly", n, created)
	}
	if n := count(`SELECT count(*) FROM monitors WHERE organization_id = $1 AND kind = 'heartbeat' AND NOT enabled`); n != 2 {
		t.Errorf("%d paused heartbeats, want 2", n)
	}
	todo, _ := json.Marshal(a.Body["to_do"])
	if strings.Count(string(todo), "/ping/") != 2 {
		t.Errorf("each heartbeat's new address should be listed: %s", todo)
	}
	if n := count(`SELECT count(*) FROM audit_events WHERE organization_id = $1 AND action = 'import.applied' AND details->>'source' = 'checkly'`); n != 1 {
		t.Errorf("%d import.applied events from Checkly, want 1", n)
	}

	// Reading and applying the same account again finds everything already here.
	r = owner.call("POST", checklyPath, map[string]string{"key": checklyKey})
	if r.Status != 201 {
		t.Fatalf("second preview: %d %v", r.Status, r.Body)
	}
	b := owner.call("POST", "/api/v1/imports/"+r.Body["id"].(string)+"/apply", map[string]any{"answers": moveAnswers(t, r.Body)})
	if b.Status != 200 || monitorsIn(b.Body["created"]) != 0 || monitorsIn(b.Body["existing"]) != created {
		t.Errorf("second apply: %d, created %v, existing %d of %d", b.Status, b.Body["created"], monitorsIn(b.Body["existing"]), created)
	}
}

// A paid Checkly account whose checks fit a cheaper HawkEye plan gets the price comparison, kept with the preview; a Hobby one doesn't.
func TestChecklyPreviewComparesPrices(t *testing.T) {
	// The comparison stops 90 days after the prices were checked; this test is about storing it, not the date.
	checked := checkly.Prices.CheckedOn
	checkly.Prices.CheckedOn = time.Now().UTC().Format(time.DateOnly)
	t.Cleanup(func() { checkly.Prices.CheckedOn = checked })

	e := newChecklyEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	r := owner.call("POST", checklyPath, map[string]string{"key": checklyPaidKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	sv, _ := r.Body["preview"].(map[string]any)["savings"].(map[string]any)
	// Starter with both add-ons is $60: the fixtures' two active checks are uptime monitors. The ones that are off need Pro, not Free.
	if sv["their_plan"] != "Starter" || sv["their_monitor_limit"] != float64(50) || sv["their_monthly_cents"] != float64(6000) ||
		sv["hawkeye_plan"] != "pro" || sv["title"] != "It looks like you could save $41 a month by switching!" || sv["footnote"] == "" {
		t.Fatalf("savings: %v", sv)
	}
	g := owner.call("GET", "/api/v1/imports/"+r.Body["id"].(string), nil)
	if got, _ := g.Body["preview"].(map[string]any)["savings"].(map[string]any); got["text"] != sv["text"] {
		t.Fatalf("the stored preview lost the comparison: %v", g.Body)
	}
	hobby := owner.call("POST", checklyPath, map[string]string{"key": checklyKey})
	if _, ok := hobby.Body["preview"].(map[string]any)["savings"]; hobby.Status != 201 || ok {
		t.Fatalf("Checkly Hobby got a comparison: %d %v", hobby.Status, hobby.Body)
	}
}

func TestChecklyAsksWhichAccount(t *testing.T) {
	e := newChecklyEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	r := owner.call("POST", checklyPath, map[string]string{"key": checklyTwoKey})
	details, _ := r.Body["error"].(map[string]any)["details"].(map[string]any)
	got, _ := json.Marshal(details["accounts"])
	if want := `[{"id":"` + checklyAccount + `","name":"Acme"},{"id":"` + checklySecond + `","name":"Acme staging"}]`; r.Status != 409 ||
		errCode(r) != "CHOOSE_ACCOUNT" || string(got) != want {
		t.Fatalf("two accounts: %d %v", r.Status, r.Body)
	}
	if r := owner.call("POST", checklyPath, map[string]string{"key": checklyTwoKey, "account_id": checklySecond}); r.Status != 201 {
		t.Errorf("the chosen account: %d %v", r.Status, r.Body)
	}
	for _, key := range []string{checklyTwoKey, checklyKey} {
		r := owner.call("POST", checklyPath, map[string]string{"key": key, "account_id": uuid.NewString()})
		if r.Status != 400 || fieldMessage(r, "account_id") == "" {
			t.Errorf("an account the key can't see: %d %v", r.Status, r.Body)
		}
	}
}

func TestChecklyKeyErrors(t *testing.T) {
	e := newChecklyEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	for key, want := range map[string]string{"cu_unknown": "Checkly didn't accept this key.", "": "is required",
		checklyNoReadKey: "This key isn't allowed to read your checks. Use a service key with the Read Only role, or your own API key."} {
		if r := owner.call("POST", checklyPath, map[string]string{"key": key}); r.Status != 400 || fieldMessage(r, "key") != want {
			t.Errorf("key %q: %d %v", key, r.Status, r.Body)
		}
	}
	r := owner.call("POST", checklyPath, map[string]string{"key": checklyBrokenKey})
	if msg, _ := r.Body["error"].(map[string]any)["message"].(string); r.Status != 502 || msg != "Checkly couldn't be read; try again." {
		t.Errorf("a failing read: %d %v", r.Status, r.Body)
	}
}

func TestChecklyKeyNeverLogged(t *testing.T) {
	logs := &syncBuffer{}
	e := newChecklyEnv(t, logs)
	owner, _ := e.importOwner(t, "owner@example.com")
	var bodies []byte
	for _, key := range []string{checklyBrokenKey, checklyNoReadKey, checklyTwoKey, checklyKey} {
		r := owner.call("POST", checklyPath, map[string]string{"key": key})
		b, _ := json.Marshal(r.Body)
		bodies = append(bodies, b...)
	}
	if !strings.Contains(logs.String(), "checkly: reading the account failed") {
		t.Fatal("the failing read was not logged, so this test proves nothing about the log")
	}
	// The keys, then what Checkly returns in plain text: a basic auth password, a locked variable, a Slack address and script text.
	for _, secret := range []string{checklyBrokenKey, checklyNoReadKey, checklyTwoKey, checklyKey, "fake-password", "fake-own-password",
		"fake-group-password", "fake-locked-value", "hooks.slack.com/services", "fake group setup", "playwright/test"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log contains %q", secret)
		}
		if bytes.Contains(bodies, []byte(secret)) {
			t.Errorf("a response contains %q", secret)
		}
	}
}

func TestImportSourcesShareOneLimit(t *testing.T) {
	e := newChecklyEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	for i := range 10 {
		path, key := checklyPath, checklyKey
		if i%2 == 0 {
			path, key = "/api/v1/imports/uptimerobot", readOnlyKey
		}
		if r := owner.call("POST", path, map[string]string{"key": key}); r.Status != 201 {
			t.Fatalf("preview %d: %d %v", i+1, r.Status, r.Body)
		}
	}
	for path, key := range map[string]string{checklyPath: checklyKey, "/api/v1/imports/uptimerobot": readOnlyKey} {
		if r := owner.call("POST", path, map[string]string{"key": key}); r.Status != 429 {
			t.Errorf("%s, the 11th in an hour: %d %v", path, r.Status, r.Body)
		}
	}
}

func TestChecklyNotForAPIKeys(t *testing.T) {
	e := newChecklyEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	_, token := newKey(t, owner, map[string]any{"name": "Everything", "scope": "write"})
	if r := e.keyClient(t, token).call("POST", checklyPath, map[string]string{"key": checklyKey}); r.Status != 401 && r.Status != 403 {
		t.Errorf("with an API key: %d %v", r.Status, r.Body)
	}
}

func TestMCPChecklyImport(t *testing.T) {
	e := newChecklyEnv(t, nil)
	owner, _ := e.importOwner(t, "owner@example.com")
	_, token := newKey(t, owner, map[string]any{"name": "Claude", "scope": "read"})
	s := e.mcpSession(t, token)
	out := mustOK(t, callTool(t, s, "start_import", map[string]any{"source": "checkly"}), "start_import")
	if url, _ := out["url"].(string); !strings.HasSuffix(url, "/monitors/import/checkly") {
		t.Errorf("url: %v", out["url"])
	}
	if say, _ := out["say"].(string); !strings.Contains(say, "Checkly") || !strings.Contains(say, "Don't paste the key here") || strings.Contains(say, "UptimeRobot") {
		t.Errorf("say: %v", out["say"])
	}
	if r := callTool(t, s, "start_import", map[string]any{"source": "pingdom"}); !r.IsError || !strings.Contains(r.Text, "uptimerobot") || !strings.Contains(r.Text, "checkly") {
		t.Errorf("an unknown source should name both services: %+v", r)
	}
	r := owner.call("POST", checklyPath, map[string]string{"key": checklyKey})
	if r.Status != 201 {
		t.Fatalf("preview: %d %v", r.Status, r.Body)
	}
	id := r.Body["id"].(string)
	got := callTool(t, s, "get_import_preview", nil)
	if p := mustOK(t, got, "get_import_preview"); !strings.HasSuffix(p["page_url"].(string), "/monitors/import/checkly?import="+id) {
		t.Errorf("page_url: %v", p["page_url"])
	}
	if strings.Contains(got.Text, "fake-") {
		t.Error("a credential reached Claude")
	}
}
