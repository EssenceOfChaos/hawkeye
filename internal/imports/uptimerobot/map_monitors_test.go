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

// specMonitor is the first monitor of a spec fixture (testdata/spec).
func specMonitor(t *testing.T, name string) Monitor {
	t.Helper()
	var page struct{ Data []Monitor }
	if err := json.Unmarshal([]byte(fixture(t, "spec/"+name)), &page); err != nil {
		t.Fatal(err)
	}
	return page.Data[0]
}

// stepZeroMonitor is the first monitor of a Step 0 fixture.
func stepZeroMonitor(t *testing.T, name string, change func(m *Monitor)) Monitor {
	t.Helper()
	var page struct{ Data []Monitor }
	if err := json.Unmarshal([]byte(fixture(t, name)), &page); err != nil {
		t.Fatal(err)
	}
	m := page.Data[0]
	if change != nil {
		change(&m)
	}
	return m
}

func TestMapOtherMonitorKinds(t *testing.T) {
	type want struct {
		ref, outcome, kind, url string
		port                    int
		reasons, asks           []imports.Reason
	}
	cases := []struct {
		name string
		plan plans.Plan
		mon  func(t *testing.T) Monitor
		want []want
	}{
		{"a ping asks, with a website check of the host", freePlan,
			func(t *testing.T) Monitor { return stepZeroMonitor(t, "monitors_ping.json", nil) },
			[]want{{outcome: imports.OutcomeAsk, kind: "http", url: "https://example.com", asks: []imports.Reason{imports.ReasonPing}}}},
		{"port 80 asks, with a website check over http", freePlan,
			func(t *testing.T) Monitor { return stepZeroMonitor(t, "monitors_port.json", nil) },
			[]want{{outcome: imports.OutcomeAsk, kind: "http", url: "http://example.com", asks: []imports.Reason{imports.ReasonPortNotSupported}}}},
		{"port 443 asks, with a website check over https", proPlan,
			func(t *testing.T) Monitor {
				return stepZeroMonitor(t, "monitors_port.json", func(m *Monitor) { m.Port = ptr(443) })
			},
			[]want{{outcome: imports.OutcomeAsk, kind: "http", url: "https://example.com", asks: []imports.Reason{imports.ReasonPortNotSupported}}}},
		{"a supported port moves on a plan with TCP", proPlan,
			func(t *testing.T) Monitor {
				return stepZeroMonitor(t, "monitors_port.json", func(m *Monitor) { m.Port = ptr(5432) })
			},
			[]want{{outcome: imports.OutcomeAsIs, kind: "tcp", url: "example.com", port: 5432}}},
		{"a supported port can't move on a plan without TCP", freePlan,
			func(t *testing.T) Monitor {
				return stepZeroMonitor(t, "monitors_port.json", func(m *Monitor) { m.Port = ptr(5432) })
			},
			[]want{{outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonPortNeedsPlan}}}},
		{"a port HawkEye doesn't check can't move", proPlan,
			func(t *testing.T) Monitor {
				return stepZeroMonitor(t, "monitors_port.json", func(m *Monitor) { m.Port = ptr(25) })
			},
			[]want{{outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonPortNotSupported}}}},
		{"alerting when a port is open can't move", proPlan,
			func(t *testing.T) Monitor {
				return stepZeroMonitor(t, "monitors_port.json", func(m *Monitor) { m.Port, m.PortAlertCondition = ptr(5432), ptr("OPEN") })
			},
			[]want{{outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonPortAlertWhenOpen}}}},
		{"a heartbeat moves paused, with its new address", freePlan,
			func(t *testing.T) Monitor { return specMonitor(t, "monitors_heartbeat.json") },
			[]want{{outcome: imports.OutcomeChanged, kind: "heartbeat"}}},
		{"a DNS monitor becomes one per record type", proPlan,
			func(t *testing.T) Monitor { return specMonitor(t, "monitors_dns.json") },
			[]want{
				{ref: "ur:monitor:2002:a", outcome: imports.OutcomeAsIs, kind: "dns", url: "example.com"},
				{ref: "ur:monitor:2002:mx", outcome: imports.OutcomeAsIs, kind: "dns", url: "example.com"},
				{ref: "ur:monitor:2002:cname", outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonDNSRecordType}},
			}},
		{"an API monitor moves its request and its response checks", proPlan,
			func(t *testing.T) Monitor { return specMonitor(t, "monitors_api.json") },
			[]want{{outcome: imports.OutcomeAsIs, kind: "http", url: "https://api.example.com/health"}}},
		{"UDP can't move", proPlan, func(t *testing.T) Monitor { return baseMonitor(t, func(m *Monitor) { m.Type = "UDP" }) },
			[]want{{outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonMonitorTypeUDP}}}},
		{"visual comparison can't move", proPlan, func(t *testing.T) Monitor { return baseMonitor(t, func(m *Monitor) { m.Type = "VISUAL_COMPARISON" }) },
			[]want{{outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonMonitorTypeVisual}}}},
		{"third-party service status can't move", proPlan, func(t *testing.T) Monitor { return baseMonitor(t, func(m *Monitor) { m.Type = "THIRD_PARTY_SERVICE" }) },
			[]want{{outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonMonitorTypeThirdPty}}}},
		{"an unknown type can't move, and nothing breaks", proPlan, func(t *testing.T) Monitor { return baseMonitor(t, func(m *Monitor) { m.Type = "SOMETHING_NEW" }) },
			[]want{{outcome: imports.OutcomeCantMove}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mon := tc.mon(t)
			p, _ := mapMonitors(tc.plan, mon)
			if len(p.Items) != len(tc.want) {
				t.Fatalf("items: %+v", p.Items)
			}
			for i, w := range tc.want {
				it := p.Items[i]
				if w.ref == "" {
					w.ref = "ur:monitor:" + jsonInt(mon.ID)
				}
				if it.Ref != w.ref || it.Outcome != w.outcome || !slices.Equal(reasons(it), w.reasons) || !slices.Equal(asked(p, it.Ref), w.asks) {
					t.Errorf("item %d: ref %s, outcome %s, changes %+v, asks %v", i, it.Ref, it.Outcome, it.Changes, asked(p, it.Ref))
				}
				if w.outcome == imports.OutcomeCantMove {
					if it.Monitor != nil || len(it.Changes) == 0 {
						t.Errorf("item %d: a can't-move item has no draft and says why: %+v", i, it)
					}
					continue
				}
				in := it.Monitor.Input
				kind := in.Type
				if kind == "" {
					kind = "http"
				}
				if kind != w.kind || (w.url != "" && in.URL != w.url) || (w.port != 0 && (in.TCPPort == nil || *in.TCPPort != w.port)) {
					t.Errorf("item %d: %s %s %v", i, kind, in.URL, in.TCPPort)
				}
			}
		})
	}
}

func TestHeartbeatDetails(t *testing.T) {
	p, _ := mapMonitors(agencyPlan, specMonitor(t, "monitors_heartbeat.json"))
	it := p.Items[0]
	in := it.Monitor.Input
	if !it.Paused || !in.Paused || *in.CheckIntervalSeconds != 86400 || in.GraceSeconds == nil || *in.GraceSeconds != 3600 || in.URL != "" {
		t.Fatalf("heartbeat: %+v", in)
	}
	if len(it.Changes) != 1 || !strings.Contains(it.Changes[0].Text, "ping address") {
		t.Errorf("changes: %+v", it.Changes)
	}
}

func TestDNSDetails(t *testing.T) {
	p, _ := mapMonitors(proPlan, specMonitor(t, "monitors_dns.json"))
	a, mx := p.Items[0].Monitor.Input, p.Items[1].Monitor.Input
	if *a.DNSRecordType != "A" || *a.DNSExpected != "93.184.215.14" || *mx.DNSRecordType != "MX" || *mx.DNSExpected != "mail.example.com" {
		t.Fatalf("a %+v, mx %+v", a, mx)
	}
	if !strings.HasSuffix(p.Items[0].Name, "(A)") || !strings.HasSuffix(a.Name, "(A)") {
		t.Errorf("names: %q %q", p.Items[0].Name, a.Name)
	}
}

// Heartbeats keep their period: they are exempt from the plan's minimum and may expect a ping up to every 30 days.
func TestHeartbeatPeriodAndGrace(t *testing.T) {
	cases := []struct {
		interval, grace, wantInterval, wantGrace int
	}{
		{604800, 3600, 604800, 3600}, // weekly stays weekly, not daily
		{60, 3600, 60, 3600},         // a minute on Free: no plan minimum, no question
		{30, 10, 60, 60},             // HawkEye's shortest period and grace
		{40 * 86400, 8 * 86400, 30 * 86400, 7 * 86400},
	}
	for _, c := range cases {
		mon := specMonitor(t, "monitors_heartbeat.json")
		mon.Interval, mon.GracePeriod = c.interval, c.grace
		p, _ := mapMonitors(freePlan, mon)
		it := p.Items[0]
		in := it.Monitor.Input
		if *in.CheckIntervalSeconds != c.wantInterval || *in.GraceSeconds != c.wantGrace || len(p.Questions) != 0 {
			t.Errorf("%d/%d: interval %d grace %d questions %+v", c.interval, c.grace, *in.CheckIntervalSeconds, *in.GraceSeconds, p.Questions)
		}
		if changed := c.interval != c.wantInterval || c.grace != c.wantGrace; changed != (len(it.Changes) > 1) {
			t.Errorf("%d/%d: changes %+v", c.interval, c.grace, it.Changes)
		}
	}
}

func TestSecondsSaysDays(t *testing.T) {
	for s, want := range map[int]string{30 * 86400: "30 days", 86400: "1 day", 7200: "2 hours", 300: "5 minutes", 45: "45 seconds"} {
		if got := seconds(s); got != want {
			t.Errorf("seconds(%d) = %q, want %q", s, got, want)
		}
	}
}

func TestAPIAssertions(t *testing.T) {
	withChecks := func(cfg string) Monitor {
		m := specMonitor(t, "monitors_api.json")
		m.Config = json.RawMessage(`{"apiAssertions": ` + cfg + `}`)
		return m
	}
	hasReason := func(it imports.Item) (string, bool) {
		for _, c := range it.Changes {
			if c.Reason == imports.ReasonAPIAssertions {
				return c.Text, true
			}
		}
		return "", false
	}
	for _, c := range []struct {
		name     string
		mon      Monitor
		want     []checks.Assertion
		mentions string // in the api_assertions change; empty: no such change
	}{
		{"the spec's check moves", specMonitor(t, "monitors_api.json"),
			[]checks.Assertion{{Type: checks.AssertJSONPath, Path: "$.status", Operator: checks.OpEquals, Value: "ok"}}, ""},
		{"is_not_null becomes exists", withChecks(`{"logic": "AND", "checks": [{"property": "$.data.id", "comparison": "is_not_null", "target": null}]}`),
			[]checks.Assertion{{Type: checks.AssertJSONPath, Path: "$.data.id", Operator: checks.OpExists}}, ""},
		{"every name that matches, numbers written out", withChecks(`{"logic": "AND", "checks": [
				{"property": "$.a", "comparison": "not_equals", "target": "down"}, {"property": "$.b", "comparison": "contains", "target": "ok"},
				{"property": "$.c", "comparison": "greater_than", "target": 5}, {"property": "$.d", "comparison": "less_than", "target": 2.5},
				{"property": "$.e", "comparison": "is_null", "target": null}, {"property": "$.f", "comparison": "equals", "target": true}]}`),
			[]checks.Assertion{
				{Type: checks.AssertJSONPath, Path: "$.a", Operator: checks.OpNotEquals, Value: "down"},
				{Type: checks.AssertJSONPath, Path: "$.b", Operator: checks.OpContains, Value: "ok"},
				{Type: checks.AssertJSONPath, Path: "$.c", Operator: checks.OpGreaterThan, Value: "5"},
				{Type: checks.AssertJSONPath, Path: "$.d", Operator: checks.OpLessThan, Value: "2.5"},
				{Type: checks.AssertJSONPath, Path: "$.e", Operator: checks.OpNotExists},
				{Type: checks.AssertJSONPath, Path: "$.f", Operator: checks.OpEquals, Value: "true"},
			}, ""},
		{"OR with two checks doesn't move", withChecks(`{"logic": "OR", "checks": [{"property": "$.a", "comparison": "equals", "target": "x"},
				{"property": "$.b", "comparison": "equals", "target": "y"}]}`), nil, "OR"},
		{"OR with one check moves", withChecks(`{"logic": "OR", "checks": [{"property": "$.a", "comparison": "equals", "target": "x"}]}`),
			[]checks.Assertion{{Type: checks.AssertJSONPath, Path: "$.a", Operator: checks.OpEquals, Value: "x"}}, ""},
		{"a comparison HawkEye lacks keeps every check back", withChecks(`{"logic": "AND", "checks": [{"property": "$.a", "comparison": "equals", "target": "x"},
				{"property": "$.items", "comparison": "is_array", "target": null}]}`), nil, "is_array"},
		{"a path HawkEye can't read keeps them back", withChecks(`{"logic": "AND", "checks": [{"property": "$.items[*].id", "comparison": "is_not_null", "target": null}]}`),
			nil, "$.items[*].id"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, _ := mapMonitors(proPlan, c.mon)
			if len(p.Items) != 1 {
				t.Fatalf("items %+v", p.Items)
			}
			it := p.Items[0]
			if got := it.Monitor.Input.Assertions; !slices.Equal(got, c.want) {
				t.Errorf("assertions %+v, want %+v", got, c.want)
			}
			text, ok := hasReason(it)
			switch {
			case c.mentions == "" && ok:
				t.Errorf("an api_assertions change remains: %q", text)
			case c.mentions != "" && (!ok || !strings.Contains(text, c.mentions)):
				t.Errorf("the change %q (present %v) should mention %q", text, ok, c.mentions)
			}
			if c.name == "the spec's check moves" && it.Outcome != imports.OutcomeAsIs {
				t.Errorf("outcome %q, changes %+v", it.Outcome, it.Changes)
			}
		})
	}
}

// DNS stops at 30 seconds, even on a plan that checks websites every 15.
func TestDNSMonitorsStopAtThirtySeconds(t *testing.T) {
	fast := agencyPlan
	fast.MinimumCheckIntervalSeconds = 15
	mon := specMonitor(t, "monitors_dns.json")
	mon.Interval = 15
	p, _ := mapMonitors(fast, mon)
	it := p.Items[0]
	if got := *it.Monitor.Input.CheckIntervalSeconds; got != 30 || len(asked(p, it.Ref)) != 0 ||
		!slices.ContainsFunc(it.Changes, func(c imports.Change) bool {
			return c.Text == "Checked every 30 seconds, HawkEye's shortest interval for DNS."
		}) {
		t.Errorf("every %d seconds, changes %+v, asks %v", got, it.Changes, asked(p, it.Ref))
	}
	site := baseMonitor(t, func(m *Monitor) { m.Interval = 15 })
	if p, _ := mapMonitors(fast, site); *p.Items[0].Monitor.Input.CheckIntervalSeconds != 15 {
		t.Errorf("a website on the same plan: %+v", p.Items[0].Monitor.Input)
	}
}
