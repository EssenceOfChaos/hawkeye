package uptimerobot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"hawkeye/internal/imports"
)

// accountServer serves the Step 0 account: each path answers with its fixture, and maintenance windows with the Free plan's 403. Responses
// can be overridden per path; "{{host}}" in a body becomes the server's own address.
func accountServer(t *testing.T, override map[string]func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	files := map[string]string{
		"/user/me": "user_me.json", "/monitors": "monitors.json", "/alert-contacts": "alert_contacts.json", "/integrations": "integrations.json",
		"/psps": "psps.json", "/monitor-groups": "monitor_groups.json", "/tags": "tags.json",
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = strings.TrimSuffix(r.URL.Path, "/") // UptimeRobot's own next links end in "/monitors/"
		if f, ok := override[r.URL.Path]; ok {
			f(w, r)
			return
		}
		if r.URL.Path == "/maintenance-windows" {
			respond(w, 403, fixture(t, "maintenance_windows_free_plan_403.json"))
			return
		}
		name, ok := files[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s", r.URL)
			respond(w, 404, `{}`)
			return
		}
		respond(w, 200, fixture(t, name))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchReadsEveryList(t *testing.T) {
	srv := accountServer(t, nil)
	c, _ := testClient(t, srv)
	a, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Monitors) != 7 || len(a.Contacts) != 3 || len(a.StatusPages) != 1 || len(a.Maintenance) != 0 || a.User.MonitorLimit != 50 {
		t.Fatalf("monitors %d, contacts %d, pages %d, windows %d, user %+v", len(a.Monitors), len(a.Contacts), len(a.StatusPages), len(a.Maintenance), a.User)
	}
	if m := a.Monitors[0]; m.FriendlyName == "" || m.Type != "HTTP" || m.Interval == 0 {
		t.Errorf("first monitor: %+v", m)
	}
	if p := a.StatusPages[0]; p.FriendlyName != "Example 10" || len(p.MonitorIDs) != 1 || p.MonitorIDs[0] != 0 {
		t.Errorf("status page: %+v", p)
	}
}

func TestMonitorsFollowNextLink(t *testing.T) {
	var srv *httptest.Server
	srv = accountServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/monitors": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("cursor") == "" {
				if r.URL.Query().Get("limit") != "200" {
					t.Errorf("first page asks for %q", r.URL.RawQuery)
				}
				respond(w, 200, strings.Replace(fixture(t, "monitors_page1.json"), "https://api.uptimerobot.com/v3", srv.URL, 1))
				return
			}
			respond(w, 200, fixture(t, "monitors_keyword.json"))
		},
	})
	c, _ := testClient(t, srv)
	a, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Monitors) != 3 || a.Monitors[2].Type != "KEYWORD" {
		t.Fatalf("monitors: %d", len(a.Monitors))
	}
}

func TestForeignNextLinkIsRefused(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { elsewhere.Add(1) }))
	defer other.Close()
	for name, link := range map[string]func(self string) string{
		"another host":     func(string) string { return other.URL + "/v3/monitors?cursor=x" },
		"plain http":       func(self string) string { return self + "/monitors?cursor=x" },
		"a lookalike host": func(self string) string { return "https://api.uptimerobot.com.evil.example/v3/monitors?cursor=x" },
	} {
		t.Run(name, func(t *testing.T) {
			var srv *httptest.Server
			srv = accountServer(t, map[string]func(http.ResponseWriter, *http.Request){
				"/monitors": func(w http.ResponseWriter, r *http.Request) {
					respond(w, 200, `{"data":[],"nextLink":"`+link(srv.URL)+`"}`)
				},
			})
			c, _ := testClient(t, srv)
			// The test server is plain http, so pretend the base is https on its host: a plain-http link is then refused like any other.
			c.base = strings.Replace(c.base, "http://", "https://", 1)
			c.http = srv.Client()
			c.http.Transport = rewriteToHTTP{srv.Client().Transport}
			if _, err := c.Fetch(context.Background()); !errors.Is(err, ErrForeignLink) {
				t.Fatalf("got %v", err)
			}
		})
	}
	if n := elsewhere.Load(); n != 0 {
		t.Fatalf("%d requests reached another host", n)
	}
}

// rewriteToHTTP lets a client whose base says https talk to a plain-http test server on the same host.
type rewriteToHTTP struct{ next http.RoundTripper }

func (t rewriteToHTTP) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme = "http"
	return t.next.RoundTrip(r)
}

func TestUnknownFieldsAreLoggedWithoutValues(t *testing.T) {
	srv := accountServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/monitors": func(w http.ResponseWriter, r *http.Request) {
			respond(w, 200, strings.Replace(fixture(t, "monitors_keyword.json"), `"apiKey"`, `"newThing": "secret-value", "apiKey"`, 1))
		},
	})
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	c, _ := testClient(t, srv)
	if _, err := c.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "newThing") || strings.Contains(out, "secret-value") {
		t.Fatalf("log: %s", out)
	}
	if strings.Count(out, "unknown monitor fields") != 1 {
		t.Fatalf("logged more than once: %s", out)
	}
}

// The paid-plan objects, from fixtures built from UptimeRobot's published spec (testdata/spec/README.md).
func TestSpecFixturesDecode(t *testing.T) {
	read := func(name string, out any) {
		t.Helper()
		var page struct{ Data json.RawMessage }
		if err := json.Unmarshal([]byte(fixture(t, "spec/"+name)), &page); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(page.Data, out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var hb, dns, api, digest []Monitor
	read("monitors_heartbeat.json", &hb)
	read("monitors_dns.json", &dns)
	read("monitors_api.json", &api)
	read("monitors_digest.json", &digest)
	if m := hb[0]; m.Type != "HEARTBEAT" || m.Interval == 0 || m.GracePeriod == 0 || m.HeartbeatURL == nil {
		t.Errorf("heartbeat: %+v", m)
	}
	cfg, err := dns[0].config()
	if err != nil || len(cfg.DNSRecords["A"]) == 0 || len(cfg.DNSRecords["MX"]) == 0 || len(cfg.DNSRecords["CNAME"]) == 0 {
		t.Errorf("dns records: %+v %v", cfg, err)
	}
	cfg, err = api[0].config()
	if err != nil || cfg.APIAssertions == nil || len(cfg.APIAssertions.Checks) == 0 || len(cfg.SSLExpirationPeriodDays) == 0 {
		t.Errorf("api config: %+v %v", cfg, err)
	}
	if digest[0].AuthType != "DIGEST" || digest[0].HTTPPassword == "" {
		t.Errorf("digest: %+v", digest[0])
	}

	var ints []Integration
	read("integrations.json", &ints)
	types := map[string]bool{}
	for _, i := range ints {
		types[i.Type] = true
		if i.Value == "" {
			t.Errorf("%s has no value", i.Type)
		}
	}
	for _, want := range []string{"Slack", "MSTeams", "Discord", "Pagerduty", "Webhook", "Telegram", "Mattermost", "Zapier", "GoogleChat", "Splunk", "PushBullet", "Pushover"} {
		if !types[want] {
			t.Errorf("no %s integration in the fixture", want)
		}
	}

	var windows []MaintenanceWindow
	read("maintenance_windows.json", &windows)
	kinds := map[string]bool{}
	for _, w := range windows {
		kinds[w.Interval] = true
		if w.Time == "" || w.Duration == 0 {
			t.Errorf("window %d: %+v", w.ID, w)
		}
	}
	if len(kinds) != 4 {
		t.Errorf("window kinds: %v", kinds)
	}
}

// A monitor whose fields have unexpected types is left out and named in a note, instead of failing the whole import.
func TestAnUnreadableMonitorIsLeftOut(t *testing.T) {
	var page struct{ Data []map[string]any }
	if err := json.Unmarshal([]byte(fixture(t, "monitors.json")), &page); err != nil {
		t.Fatal(err)
	}
	page.Data[1]["interval"] = "every five minutes"
	bad := page.Data[1]["friendlyName"].(string)
	body, _ := json.Marshal(map[string]any{"data": page.Data, "nextLink": nil})
	srv := accountServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/monitors": func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, string(body)) },
	})
	c, _ := testClient(t, srv)
	a, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Monitors) != len(page.Data)-1 || !slices.Equal(a.Unreadable, []string{bad}) {
		t.Fatalf("monitors %d, unreadable %v", len(a.Monitors), a.Unreadable)
	}
	p, _ := Map(a, Target{Plan: freePlan})
	if !slices.ContainsFunc(p.Notes, func(n imports.Note) bool { return strings.Contains(n.Text, bad) }) {
		t.Errorf("notes: %+v", p.Notes)
	}
}
