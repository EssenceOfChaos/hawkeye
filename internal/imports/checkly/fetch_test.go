package checkly

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	testKey     = "cu_test_key_do_not_log_1234"
	testAccount = "a0000000-0000-4000-8000-000000000001"
)

// fixture returns a Step 0 response from testdata.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fakeCheckly answers like Checkly with the recorded account; answers replaces the answer to a path.
type fakeCheckly struct {
	*httptest.Server
	requests []*http.Request
}

type answer struct {
	status int
	body   string
}

func newFake(t *testing.T, answers map[string]answer) *fakeCheckly {
	t.Helper()
	recorded := map[string]string{"/v1/accounts": "accounts.json", "/v1/accounts/me": "account_me.json", "/v1/checks": "checks.json",
		"/v1/check-groups": "check_groups.json", "/v1/variables": "variables.json", "/v1/alert-channels": "alert_channels.json",
		"/v1/maintenance-windows": "maintenance_windows.json", "/v1/status-pages": "status_pages.json"}
	f := &fakeCheckly{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests = append(f.requests, r)
		if a, ok := answers[r.URL.Path]; ok {
			respond(w, a.status, a.body)
			return
		}
		name, ok := recorded[r.URL.Path]
		if !ok {
			respond(w, 404, `{"statusCode":404}`)
			return
		}
		respond(w, 200, fixture(t, name))
	}))
	t.Cleanup(f.Close)
	return f
}

func respond(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// testClient points a client at srv and records its sleeps instead of waiting.
func testClient(t *testing.T, srv *httptest.Server) (*Client, *[]time.Duration) {
	t.Helper()
	c := NewAt(srv.URL, testKey, srv.Client())
	var slept []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}
	return c, &slept
}

func fetch(t *testing.T, answers map[string]answer) (*Account, *fakeCheckly) {
	t.Helper()
	f := newFake(t, answers)
	c, _ := testClient(t, f.Server)
	a, err := c.Fetch(t.Context(), testAccount)
	if err != nil {
		t.Fatal(err)
	}
	return a, f
}

func checkNamed(t *testing.T, a *Account, name string) Check {
	t.Helper()
	for _, c := range a.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no check named %q", name)
	return Check{}
}

func TestFetchReadsEveryList(t *testing.T) {
	a, _ := fetch(t, map[string]answer{"/v1/maintenance-windows": {200, fixture(t, "spec/maintenance_windows.json")},
		"/v1/status-pages": {200, fixture(t, "spec/status_pages.json")}})
	if a.Plan != "hobby" || len(a.Addons) != 0 || len(a.Checks) != 16 || len(a.Groups) != 1 || len(a.Variables) != 3 || len(a.Channels) != 2 ||
		len(a.Maintenance) != 3 || len(a.StatusPages) != 1 || len(a.Unreadable) != 0 || len(a.Refused) != 0 {
		t.Fatalf("read %+v", a)
	}
	get := checkNamed(t, a, "api get")
	if get.Type != "API" || *get.Frequency != 10 || get.FrequencyOffset != 34 || get.Request.Method != "GET" || len(get.Request.Assertions) != 7 ||
		!get.Request.Headers[0].Locked || get.Activated || get.MaxResponseTime != 20000 || get.HasScript() {
		t.Errorf("api get: %+v", get)
	}
	if ba := checkNamed(t, a, "api post").Request.BasicAuth; ba == nil || ba.Username != "fake-user" || ba.Password != "fake-password" {
		t.Errorf("basic auth: %+v", ba)
	}
	if !checkNamed(t, a, "api setup").HasScript() {
		t.Error("a check's setup script wasn't noticed")
	}
	hb := checkNamed(t, a, "heartbeat cron").Heartbeat
	if hb == nil || hb.Expression != "0 3 * * *" || hb.Timezone != "America/New_York" || hb.Grace != 30 || hb.GraceUnit != "minutes" {
		t.Errorf("heartbeat: %+v", hb)
	}
	if ssl := checkNamed(t, a, "ssl").Request.SSLConfig; ssl == nil || ssl.Hostname != "example.com" || ssl.Port != 443 {
		t.Errorf("ssl: %+v", ssl)
	}
	in := checkNamed(t, a, "in group inherits")
	if in.GroupID == nil || *in.GroupID != a.Groups[0].ID || in.Request.URL != "https://example.com/base/me" || len(in.Variables) != 2 || in.Variables[1].Value != nil {
		t.Errorf("in group: %+v", in)
	}
	if g := a.Groups[0]; g.Name != "group" || g.Activated || !g.HasScript() {
		t.Errorf("group: %+v", g)
	}
	if v := a.Variables[2]; !v.Secret || v.Value != nil {
		t.Errorf("a secret variable: %+v", v)
	}
	if ch := a.Channels[1]; ch.Type != "SLACK" || ch.Config.URL == "" || len(ch.Subscriptions) != 1 || *ch.Subscriptions[0].GroupID != 7001 {
		t.Errorf("channel: %+v", ch)
	}
	if p := a.StatusPages[0]; p.Name != "Example status" || p.CustomDomain != "status.example.com" {
		t.Errorf("status page: %+v", p)
	}
}

func TestAddonsAreRead(t *testing.T) {
	a, _ := fetch(t, map[string]answer{"/v1/accounts/me": {200, `{"plan":"starter","addons":{"communicate":{"tier":"starter"},"resolve":{"tier":"team"}}}`}})
	if a.Plan != "starter" || len(a.Addons) != 2 || a.Addons["communicate"] != "starter" || a.Addons["resolve"] != "team" {
		t.Errorf("plan %q, add-ons %v", a.Plan, a.Addons)
	}
	// A shape we don't know must not read as "no add-ons": the plan can't be priced, so it counts as not read.
	b, _ := fetch(t, map[string]answer{"/v1/accounts/me": {200, `{"plan":"starter","addons":["communicate"]}`}})
	if b.Plan != "" || len(b.Refused) != 1 || b.Refused[0] != ListPlan {
		t.Errorf("plan %q, refused %v", b.Plan, b.Refused)
	}
}

func TestChecksArePagedByAHundred(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/checks" {
			respond(w, 200, map[bool]string{true: `{"entries":[]}`, false: `[]`}[r.URL.Path == "/v1/status-pages"])
			return
		}
		calls++
		q := r.URL.Query()
		if q.Get("limit") != "100" || q.Get("applyGroupSettings") != "true" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		page, _ := strconv.Atoi(q.Get("page"))
		var out []string
		for i := (page - 1) * 100; i < min(page*100, 250); i++ {
			out = append(out, fmt.Sprintf(`{"id":"c%d","name":"n%d","checkType":"URL","frequency":5}`, i, i))
		}
		respond(w, 200, "["+strings.Join(out, ",")+"]")
	}))
	defer srv.Close()
	c, _ := testClient(t, srv)
	a, err := c.Fetch(t.Context(), testAccount)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, ch := range a.Checks {
		seen[ch.ID] = true
	}
	if calls != 3 || len(a.Checks) != 250 || len(seen) != 250 {
		t.Errorf("%d requests, %d checks, %d of them different", calls, len(a.Checks), len(seen))
	}
}

func TestEndlessPagesStop(t *testing.T) {
	one := `{"id":"c","name":"n","checkType":"URL","frequency":5}`
	f := newFake(t, map[string]answer{"/v1/checks": {200, "[" + strings.Repeat(one+",", 99) + one + "]"}})
	c, _ := testClient(t, f.Server)
	if _, err := c.Fetch(t.Context(), testAccount); !errors.Is(err, errTooManyPages) {
		t.Errorf("got %v", err)
	}
}

func TestStatusPagesFollowTheirCursor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path != "/v1/status-pages":
			respond(w, 200, `[]`)
		case r.URL.Query().Get("nextId") == "":
			respond(w, 200, `{"length":1,"entries":[{"id":"p1","name":"One"}],"nextId":"n/2"}`)
		case r.URL.Query().Get("nextId") == "n/2":
			respond(w, 200, `{"length":1,"entries":[{"id":"p2","name":"Two"}],"nextId":null}`)
		default:
			t.Errorf("query %s", r.URL.RawQuery)
			respond(w, 400, `{}`)
		}
	}))
	defer srv.Close()
	c, _ := testClient(t, srv)
	a, err := c.Fetch(t.Context(), testAccount)
	if err != nil || len(a.StatusPages) != 2 {
		t.Fatalf("%v, %+v", err, a)
	}
}

func TestEveryRequestIsAGetWithTheAccountHeader(t *testing.T) {
	_, f := fetch(t, nil)
	if len(f.requests) < 7 {
		t.Fatalf("%d requests", len(f.requests))
	}
	for _, r := range f.requests {
		if r.Method != http.MethodGet || r.Header.Get("X-Checkly-Account") != testAccount || r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("%s %s, account %q", r.Method, r.URL.Path, r.Header.Get("X-Checkly-Account"))
		}
	}
}

func TestAccountsNeedNoAccount(t *testing.T) {
	f := newFake(t, map[string]answer{"/v1/accounts": {200, `[{"id":"a1","name":"One"},{"id":"a2","name":"Two"}]`}})
	c, _ := testClient(t, f.Server)
	got, err := c.Accounts(t.Context())
	if err != nil || len(got) != 2 || got[1] != (AccountRef{ID: "a2", Name: "Two"}) {
		t.Fatalf("%v, %v", got, err)
	}
	if _, sent := f.requests[0].Header["X-Checkly-Account"]; sent {
		t.Error("an account was sent before one was chosen")
	}
}

func TestARefusedListIsNamedNotFatal(t *testing.T) {
	refused := answer{403, `{"statusCode":403,"error":"Forbidden"}`}
	for path, name := range map[string]string{"/v1/accounts/me": ListPlan, "/v1/check-groups": ListGroups, "/v1/variables": ListVariables,
		"/v1/alert-channels": ListChannels, "/v1/maintenance-windows": ListMaintenance, "/v1/status-pages": ListStatusPages} {
		a, _ := fetch(t, map[string]answer{path: refused})
		if len(a.Refused) != 1 || a.Refused[0] != name || len(a.Checks) != 16 {
			t.Errorf("%s: refused %v, %d checks", path, a.Refused, len(a.Checks))
		}
	}
	f := newFake(t, map[string]answer{"/v1/checks": refused})
	c, _ := testClient(t, f.Server)
	var apiErr *APIError
	if _, err := c.Fetch(t.Context(), testAccount); !errors.As(err, &apiErr) || apiErr.Status != 403 {
		t.Errorf("checks refused: %v", err)
	}
	// Checkly being broken isn't the key being refused: trying again may work.
	f = newFake(t, map[string]answer{"/v1/alert-channels": {500, `{}`}})
	c, _ = testClient(t, f.Server)
	if _, err := c.Fetch(t.Context(), testAccount); !errors.As(err, &apiErr) || apiErr.Status != 500 {
		t.Errorf("a broken list: %v", err)
	}
}

func TestAnUnreadableCheckIsLeftOut(t *testing.T) {
	var checks []map[string]any
	if err := json.Unmarshal([]byte(fixture(t, "checks.json")), &checks); err != nil {
		t.Fatal(err)
	}
	checks[0]["name"], checks[0]["frequency"] = "Odd one", map[string]any{"every": 5}
	raw, _ := json.Marshal(checks)
	a, _ := fetch(t, map[string]answer{"/v1/checks": {200, string(raw)}, "/v1/alert-channels": {200, `[{"id":1,"type":"WEBHOOK","config":{"name":"Hook","url":7}}]`}})
	if len(a.Checks) != 15 || len(a.Unreadable) != 2 || a.Unreadable[0] != "Odd one" {
		t.Errorf("%d checks, unreadable %q", len(a.Checks), a.Unreadable)
	}
}

func TestScriptsAreNeverKept(t *testing.T) {
	const marker = "sentinel-2b7e151628aed2a6"
	var checks []map[string]any
	if err := json.Unmarshal([]byte(fixture(t, "checks.json")), &checks); err != nil {
		t.Fatal(err)
	}
	for _, c := range checks {
		c["script"], c["localSetupScript"], c["localTearDownScript"] = marker, marker, marker
	}
	raw, _ := json.Marshal(checks)
	groups := strings.ReplaceAll(fixture(t, "check_groups.json"), "// fake group setup", marker)
	a, _ := fetch(t, map[string]answer{"/v1/checks": {200, string(raw)}, "/v1/check-groups": {200, groups}})
	if s, _ := json.Marshal(a); strings.Contains(string(s), marker) || strings.Contains(fmt.Sprintf("%#v", a), marker) {
		t.Error("a script was kept")
	}
	if !a.Checks[0].HasScript() || !a.Groups[0].HasScript() {
		t.Error("the scripts weren't noticed")
	}
}
