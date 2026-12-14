package uptimerobot

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"hawkeye/internal/checks"
	"hawkeye/internal/imports"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
)

var (
	freePlan   = plans.Plan{Code: "free", MaxMonitors: 10, MinimumCheckIntervalSeconds: 300}
	proPlan    = plans.Plan{Code: "pro", MaxMonitors: 50, MinimumCheckIntervalSeconds: 60, TCPEnabled: true, MaintenanceEnabled: true, MaxStatusPages: 3}
	agencyPlan = plans.Plan{Code: "agency", MaxMonitors: 250, MinimumCheckIntervalSeconds: 30, TCPEnabled: true, MaintenanceEnabled: true, MaxStatusPages: 50, MaxStatusPageDomains: 50}
)

// baseMonitor is the first Step 0 monitor (HTTP, HEAD, no auth, every 5 minutes) with the changes applied.
func baseMonitor(t *testing.T, change func(m *Monitor)) Monitor {
	t.Helper()
	var page struct{ Data []Monitor }
	if err := json.Unmarshal([]byte(fixture(t, "monitors.json")), &page); err != nil {
		t.Fatal(err)
	}
	for _, m := range page.Data {
		if m.HTTPMethodType != nil && *m.HTTPMethodType == "HEAD" && m.AuthType == "NONE" {
			if change != nil {
				change(&m)
			}
			return m
		}
	}
	t.Fatal("no plain HEAD monitor in monitors.json")
	return Monitor{}
}

func ptr[T any](v T) *T { return &v }

// mapMonitors maps an account holding only these monitors.
func mapMonitors(plan plans.Plan, ms ...Monitor) (imports.Preview, imports.Secrets) {
	return Map(&Account{Monitors: ms}, Target{Plan: plan})
}

func reasons(it imports.Item) []imports.Reason {
	var out []imports.Reason
	for _, c := range it.Changes {
		if c.Reason != "" {
			out = append(out, c.Reason)
		}
	}
	return out
}

func asked(p imports.Preview, ref string) []imports.Reason {
	var out []imports.Reason
	for _, q := range p.Questions {
		if slices.Contains(q.About, ref) {
			out = append(out, q.Reason)
		}
	}
	return out
}

func TestMapHTTPMonitor(t *testing.T) {
	cases := []struct {
		name    string
		plan    plans.Plan
		change  func(m *Monitor)
		outcome string
		changes []imports.Reason // the item's counted changes
		asks    []imports.Reason
		check   func(t *testing.T, in monitors.CreateInput, d *imports.MonitorDraft, s imports.Secrets, ref string)
	}{
		{name: "a plain HEAD check moves as is", plan: freePlan, outcome: imports.OutcomeAsIs,
			check: func(t *testing.T, in monitors.CreateInput, d *imports.MonitorDraft, s imports.Secrets, ref string) {
				if *in.Method != "HEAD" || in.Auth != nil || in.ExpectedStatusCodes != nil || in.Assertions != nil || *in.CheckIntervalSeconds != 300 {
					t.Errorf("input: %+v", in)
				}
				if !slices.Equal(d.Tags, []string{"uptimerobot"}) || d.HasSecret || len(s) != 0 {
					t.Errorf("draft %+v, secrets %d", d, len(s))
				}
			}},
		{name: "QUERY asks, with GET prepared", plan: freePlan, change: func(m *Monitor) { m.HTTPMethodType = ptr("QUERY") },
			outcome: imports.OutcomeAsk, asks: []imports.Reason{imports.ReasonMethodQuery},
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if *in.Method != "GET" {
					t.Errorf("method %s", *in.Method)
				}
			}},
		{name: "basic auth moves, the password kept apart", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) {
				m.AuthType, m.HTTPUsername, m.HTTPPassword = "HTTP_BASIC", "admin", "example-password"
			},
			check: func(t *testing.T, in monitors.CreateInput, d *imports.MonitorDraft, s imports.Secrets, ref string) {
				if in.Auth == nil || in.Auth.Type != "basic" || in.Auth.Username != "admin" || in.Auth.Secret != nil || !d.HasSecret || s[ref] != "example-password" {
					t.Errorf("auth %+v, secret %q", in.Auth, s[ref])
				}
			}},
		{name: "HTTP_BASIC with nothing filled in is no auth", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) { m.AuthType = "HTTP_BASIC" },
			check: func(t *testing.T, in monitors.CreateInput, d *imports.MonitorDraft, s imports.Secrets, _ string) {
				if in.Auth != nil || d.HasSecret || len(s) != 0 {
					t.Errorf("auth %+v", in.Auth)
				}
			}},
		{name: "a bearer token moves, kept apart", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) { m.AuthType, m.HTTPPassword = "BEARER", "example-token" },
			check: func(t *testing.T, in monitors.CreateInput, d *imports.MonitorDraft, s imports.Secrets, ref string) {
				if in.Auth == nil || in.Auth.Type != "bearer" || !d.HasSecret || s[ref] != "example-token" {
					t.Errorf("auth %+v, secret %q", in.Auth, s[ref])
				}
			}},
		{name: "digest auth asks, with no password moved", plan: freePlan, outcome: imports.OutcomeAsk, asks: []imports.Reason{imports.ReasonDigestAuth},
			change: func(m *Monitor) { m.AuthType, m.HTTPUsername, m.HTTPPassword = "DIGEST", "admin", "example-password" },
			check: func(t *testing.T, in monitors.CreateInput, d *imports.MonitorDraft, s imports.Secrets, _ string) {
				if in.Auth != nil || d.HasSecret || len(s) != 0 {
					t.Errorf("auth %+v, secrets %v", in.Auth, s)
				}
			}},
		{name: "ALERT_EXISTS is the opposite: body_not_contains", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) {
				m.Type, m.HTTPMethodType, m.KeywordType, m.KeywordValue, m.KeywordCaseType = "KEYWORD", ptr("GET"), ptr("ALERT_EXISTS"), "Maintenance", 0
			},
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				want := []checks.Assertion{{Type: "body_not_contains", Value: "Maintenance"}}
				if !reflect.DeepEqual(in.Assertions, want) {
					t.Errorf("assertions %+v", in.Assertions)
				}
			}},
		{name: "ALERT_NOT_EXISTS is body_contains, case ignored when unticked", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) {
				m.Type, m.HTTPMethodType, m.KeywordType, m.KeywordValue, m.KeywordCaseType = "KEYWORD", ptr("GET"), ptr("ALERT_NOT_EXISTS"), "Welcome", 1
			},
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				want := []checks.Assertion{{Type: "body_contains", Value: "Welcome", IgnoreCase: true}}
				if !reflect.DeepEqual(in.Assertions, want) {
					t.Errorf("assertions %+v", in.Assertions)
				}
			}},
		{name: "a list of status codes moves as is", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) { m.SuccessHTTPResponseCodes = []string{"200", "401"} },
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if !slices.Equal(in.ExpectedStatusCodes, []string{"200", "401"}) {
					t.Errorf("codes %v", in.ExpectedStatusCodes)
				}
			}},
		{name: "more than 10 status codes asks, with the first 10", plan: freePlan, outcome: imports.OutcomeAsk, asks: []imports.Reason{imports.ReasonStatusCodeList},
			change: func(m *Monitor) {
				m.SuccessHTTPResponseCodes = []string{"200", "201", "202", "203", "204", "205", "206", "301", "302", "303", "401"}
			},
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if len(in.ExpectedStatusCodes) != 10 || in.ExpectedStatusCodes[9] != "303" {
					t.Errorf("codes %v", in.ExpectedStatusCodes)
				}
			}},
		{name: "checking faster than the plan asks, at the plan's fastest", plan: proPlan, outcome: imports.OutcomeAsk, asks: []imports.Reason{imports.ReasonIntervalBelowPlan},
			change: func(m *Monitor) { m.Interval = 30 },
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if *in.CheckIntervalSeconds != 60 || *in.TimeoutSeconds > 30 {
					t.Errorf("interval %d, timeout %d", *in.CheckIntervalSeconds, *in.TimeoutSeconds)
				}
			}},
		{name: "a 45 second timeout is capped at 30", plan: freePlan, outcome: imports.OutcomeChanged, changes: []imports.Reason{imports.ReasonTimeoutCapped},
			change: func(m *Monitor) { m.Timeout = 45 },
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if *in.TimeoutSeconds != 30 {
					t.Errorf("timeout %d", *in.TimeoutSeconds)
				}
			}},
		{name: "a timeout over half the interval is cut to half", plan: agencyPlan, outcome: imports.OutcomeChanged, changes: []imports.Reason{imports.ReasonTimeoutCapped},
			change: func(m *Monitor) { m.Interval, m.Timeout = 30, 20 },
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if *in.TimeoutSeconds != 15 {
					t.Errorf("timeout %d", *in.TimeoutSeconds)
				}
			}},
		{name: "redirects off is a change", plan: freePlan, outcome: imports.OutcomeChanged, changes: []imports.Reason{imports.ReasonRedirectsOff},
			change: func(m *Monitor) { m.FollowRedirections = false }},
		{name: "a manual slow threshold moves", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) { m.ResponseTimeThresholdMode, m.ResponseTimeThreshold = "manual", 2000 },
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if in.SlowThresholdMs == nil || *in.SlowThresholdMs != 2000 {
					t.Errorf("slow %v", in.SlowThresholdMs)
				}
			}},
		{name: "an automatic slow threshold is a change with no gap", plan: freePlan, outcome: imports.OutcomeChanged,
			change: func(m *Monitor) { m.ResponseTimeThresholdMode = "auto" },
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if in.SlowThresholdMs != nil {
					t.Errorf("slow %v", *in.SlowThresholdMs)
				}
			}},
		{name: "custom certificate reminder days are a change", plan: freePlan, outcome: imports.OutcomeChanged, changes: []imports.Reason{imports.ReasonSSLReminderDays},
			change: func(m *Monitor) {
				m.SSLExpirationReminder, m.Config = true, json.RawMessage(`{"sslExpirationPeriodDays":[3,10]}`)
			}},
		{name: "a JSON body with its content type", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) {
				m.HTTPMethodType, m.PostValueType, m.PostValueData = ptr("POST"), ptr("RAW_JSON"), json.RawMessage(`{"ping":true}`)
			},
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if in.Body == nil || *in.Body != `{"ping":true}` || !slices.Contains(in.Headers, checks.Header{Name: "Content-Type", Value: "application/json"}) {
					t.Errorf("body %v, headers %+v", in.Body, in.Headers)
				}
			}},
		{name: "a form body, form-encoded", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) {
				m.HTTPMethodType, m.PostValueType, m.PostValueData = ptr("POST"), ptr("KEY_VALUE"), json.RawMessage(`{"b":"2 3","a":"1"}`)
			},
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if in.Body == nil || *in.Body != "a=1&b=2+3" || !slices.Contains(in.Headers, checks.Header{Name: "Content-Type", Value: "application/x-www-form-urlencoded"}) {
					t.Errorf("body %v, headers %+v", in.Body, in.Headers)
				}
			}},
		{name: "custom headers, sorted by name", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) { m.CustomHTTPHeaders = map[string]string{"X-B": "2", "X-A": "1"} },
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if !reflect.DeepEqual(in.Headers, []checks.Header{{Name: "X-A", Value: "1"}, {Name: "X-B", Value: "2"}}) {
					t.Errorf("headers %+v", in.Headers)
				}
			}},
		{name: "a paused monitor moves paused", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) { m.Status = "PAUSED" },
			check: func(t *testing.T, in monitors.CreateInput, _ *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if !in.Paused {
					t.Error("not paused")
				}
			}},
		{name: "its tags and group become tags", plan: freePlan, outcome: imports.OutcomeAsIs,
			change: func(m *Monitor) { m.Tags, m.GroupID = []Tag{{ID: 1, Name: "Acme"}}, 7 },
			check: func(t *testing.T, _ monitors.CreateInput, d *imports.MonitorDraft, _ imports.Secrets, _ string) {
				if !slices.Equal(d.Tags, []string{"uptimerobot", "Acme", "Shops"}) {
					t.Errorf("tags %v", d.Tags)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := baseMonitor(t, tc.change)
			p, s := Map(&Account{Monitors: []Monitor{m}, Groups: []Group{{ID: 7, Name: "Shops"}}}, Target{Plan: tc.plan})
			if len(p.Items) != 1 {
				t.Fatalf("items: %+v", p.Items)
			}
			it := p.Items[0]
			if it.Outcome != tc.outcome || !slices.Equal(reasons(it), tc.changes) || !slices.Equal(asked(p, it.Ref), tc.asks) {
				t.Fatalf("outcome %s, changes %+v, asks %v", it.Outcome, it.Changes, asked(p, it.Ref))
			}
			if it.Ref != "ur:monitor:"+jsonInt(m.ID) || it.Kind != imports.KindMonitor || it.Name != m.FriendlyName || it.Monitor == nil {
				t.Fatalf("item %+v", it)
			}
			if tc.check != nil {
				tc.check(t, it.Monitor.Input, it.Monitor, s, it.Ref)
			}
			if b, _ := json.Marshal(p); strings.Contains(string(b), "example-password") || strings.Contains(string(b), "example-token") {
				t.Fatal("a secret is in the preview")
			}
		})
	}
}

func jsonInt(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestMethodAndCertificateNotesAreSaidOnce(t *testing.T) {
	a := baseMonitor(t, func(m *Monitor) { m.ID, m.HTTPMethodType = 1, nil })
	b := baseMonitor(t, func(m *Monitor) { m.ID, m.HTTPMethodType = 2, nil })
	c := baseMonitor(t, func(m *Monitor) { m.ID, m.CheckSSLErrors = 3, true })
	p, _ := mapMonitors(freePlan, a, b, c)
	for _, it := range p.Items {
		if it.Monitor.Input.Method == nil || (it.Ref != "ur:monitor:3" && *it.Monitor.Input.Method != "GET") {
			t.Errorf("%s: method %v", it.Ref, it.Monitor.Input.Method)
		}
		if it.Outcome != imports.OutcomeAsIs {
			t.Errorf("%s: %s %+v", it.Ref, it.Outcome, it.Changes)
		}
	}
	if len(p.Notes) != 2 {
		t.Fatalf("notes: %+v", p.Notes)
	}
	get, ssl := p.Notes[0], p.Notes[1]
	if get.Reason != "" || !slices.Equal(get.About, []string{"ur:monitor:1", "ur:monitor:2"}) {
		t.Errorf("GET note: %+v", get)
	}
	if ssl.Reason != imports.ReasonSSLErrorsIgnored || !slices.Equal(ssl.About, []string{"ur:monitor:1", "ur:monitor:2"}) {
		t.Errorf("certificate note: %+v", ssl)
	}
}
