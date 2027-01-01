package checkly

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"hawkeye/internal/checks"
	"hawkeye/internal/imports"
	"hawkeye/internal/plans"
)

var (
	freePlan   = plans.Plan{Code: "free", MaxMonitors: 10, MinimumCheckIntervalSeconds: 300, MaxRegions: 1}
	proPlan    = plans.Plan{Code: "pro", MaxMonitors: 50, MinimumCheckIntervalSeconds: 60, MaxRegions: 3, TCPEnabled: true}
	agencyPlan = plans.Plan{Code: "agency", MaxMonitors: 200, MinimumCheckIntervalSeconds: 30, MaxRegions: 5, TCPEnabled: true}

	serverRegions = []string{"us-east", "eu-central", "us-west"} // primary first
)

func ptr[T any](v T) *T { return &v }

// recorded is a Step 0 check by name, switched on and not muted, with the change applied.
func recorded(t *testing.T, name string, change func(c *Check)) Check {
	t.Helper()
	for _, c := range recordedChecks(t) {
		if c.Name == name {
			c.Activated, c.Muted = true, false
			if change != nil {
				change(&c)
			}
			return c
		}
	}
	t.Fatalf("no check %q in checks.json", name)
	return Check{}
}

func recordedChecks(t *testing.T) []Check {
	t.Helper()
	var all []Check
	if err := json.Unmarshal([]byte(fixture(t, "checks.json")), &all); err != nil {
		t.Fatal(err)
	}
	return all
}

// plain is a GET of a page every 10 minutes that moves as is.
func plain(change func(c *Check)) Check {
	c := Check{ID: "c1", Name: "Shop", Type: "API", Frequency: ptr(10), Activated: true, Locations: []string{"us-east-1"},
		Request: &Request{Method: "GET", URL: "https://example.com/"}}
	if change != nil {
		change(&c)
	}
	return c
}

func mapChecks(plan plans.Plan, cs ...Check) (imports.Preview, imports.Secrets) {
	return Map(&Account{Checks: cs}, Target{Plan: plan, Regions: serverRegions})
}

// mapOne maps one check and returns its only item.
func mapOne(t *testing.T, plan plans.Plan, c Check) (imports.Item, imports.Preview, imports.Secrets) {
	t.Helper()
	p, s := mapChecks(plan, c)
	if len(p.Items) != 1 {
		t.Fatalf("%d items, want 1", len(p.Items))
	}
	it := p.Items[0]
	if it.Outcome != imports.OutcomeCantMove && (it.Monitor == nil || it.Monitor.Destinations == nil) {
		t.Fatalf("an item that moves needs a draft with a list of destinations: %+v", it.Monitor)
	}
	if it.Monitor != nil && it.Paused != it.Monitor.Input.Paused {
		t.Errorf("item paused %v, draft %v", it.Paused, it.Monitor.Input.Paused)
	}
	return it, p, s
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

func asked(p imports.Preview) []imports.Reason {
	var out []imports.Reason
	for _, q := range p.Questions {
		out = append(out, q.Reason)
	}
	return out
}

func changed(it imports.Item, text string) bool {
	return slices.ContainsFunc(it.Changes, func(c imports.Change) bool { return strings.Contains(c.Text, text) })
}

func TestMapCheckTypes(t *testing.T) {
	noAssertions := func(c *Check) { c.Request.Assertions = nil }
	port := func(n int) func(c *Check) {
		return func(c *Check) { c.Request.Assertions, c.Request.Port = nil, n }
	}
	cases := []struct {
		name, check string
		plan        plans.Plan
		change      func(c *Check)
		kind, url   string // of the draft
		outcome     string
		reasons     []imports.Reason
		asks        []imports.Reason
	}{
		{name: "URL", check: "url 1", kind: "", url: "https://example.com/url-1", outcome: imports.OutcomeAsIs},
		{name: "API", check: "api setup", change: func(c *Check) { c.LocalSetup = false }, url: "https://example.com/", outcome: imports.OutcomeAsIs},
		{name: "TCP", check: "tcp", change: port(5432), kind: "tcp", url: "example.com", outcome: imports.OutcomeAsIs},
		{name: "TCP on a web port", check: "tcp", change: noAssertions, url: "https://example.com", outcome: imports.OutcomeAsk,
			asks: []imports.Reason{imports.ReasonPortNotSupported}},
		{name: "TCP on another port", check: "tcp", change: port(12345), outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonPortNotSupported}},
		{name: "TCP without a paid plan", check: "tcp", plan: freePlan, change: port(5432), outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonPortNeedsPlan}},
		{name: "DNS", check: "dns", change: func(c *Check) { c.Request.Assertions = c.Request.Assertions[:1]; c.DegradedTime = 0 },
			kind: "dns", url: "example.com", outcome: imports.OutcomeAsIs},
		{name: "DNS of another record type", check: "dns", change: func(c *Check) { c.Request.RecordType = "CNAME" }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonDNSRecordType}},
		{name: "SSL", check: "ssl", url: "https://example.com", outcome: imports.OutcomeAsk, asks: []imports.Reason{imports.ReasonSSLCheck}},
		{name: "SSL on another port", check: "ssl", change: func(c *Check) { c.Request.SSLConfig.Port = 8443 }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonSSLCheck}},
		{name: "ICMP", check: "icmp", url: "https://example.com", outcome: imports.OutcomeAsk, asks: []imports.Reason{imports.ReasonPing}},
		{name: "browser", check: "browser", outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonMonitorTypeBrowser}},
		{name: "Playwright", check: "browser", change: func(c *Check) { c.Type = "PLAYWRIGHT" }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonMonitorTypeBrowser}},
		{name: "agentic", check: "browser", change: func(c *Check) { c.Type = "AGENTIC" }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonMonitorTypeBrowser}},
		{name: "multi-step", check: "multistep", outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonMonitorTypeMultistep}},
		{name: "traceroute", check: "icmp", change: func(c *Check) { c.Type = "TRACEROUTE" }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonMonitorTypeOther}},
		{name: "gRPC", check: "icmp", change: func(c *Check) { c.Type = "GRPC" }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonMonitorTypeOther}},
		{name: "a type that doesn't exist yet", check: "url 1", change: func(c *Check) { c.Type = "QUANTUM" }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonMonitorTypeOther}},
		{name: "error statuses pass", check: "url 1", change: func(c *Check) { c.ShouldFail = true }, url: "https://example.com/url-1", outcome: imports.OutcomeAsIs},
		{name: "a port that should be closed", check: "tcp", change: func(c *Check) { c.ShouldFail = true }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonShouldFail}},
		{name: "a lookup that should fail", check: "dns", change: func(c *Check) { c.ShouldFail = true }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonShouldFail}},
		{name: "a setup script", check: "api setup", outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonCheckScript}},
		{name: "a teardown snippet", check: "url 1", change: func(c *Check) { c.TearDownSnippet = true }, outcome: imports.OutcomeCantMove,
			reasons: []imports.Reason{imports.ReasonCheckScript}},
		{name: "a port HawkEye's website checks don't use", check: "url 1", change: func(c *Check) { c.Request.URL = "https://example.com:8443/" },
			outcome: imports.OutcomeCantMove, reasons: []imports.Reason{imports.ReasonURLRefused}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := tc.plan
			if plan.Code == "" {
				plan = proPlan
			}
			c := recorded(t, tc.check, tc.change)
			it, p, _ := mapOne(t, plan, c)
			if it.Ref != "ck:monitor:"+c.ID || it.Kind != imports.KindMonitor || it.Name != c.Name {
				t.Errorf("item %s %s %q", it.Ref, it.Kind, it.Name)
			}
			if it.Outcome != tc.outcome || !slices.Equal(reasons(it), tc.reasons) || !slices.Equal(asked(p), tc.asks) {
				t.Errorf("outcome %s, reasons %v, asks %v; changes %+v", it.Outcome, reasons(it), asked(p), it.Changes)
			}
			if tc.outcome == imports.OutcomeCantMove {
				if it.Monitor != nil {
					t.Error("a check that can't move has a draft")
				}
				return
			}
			if in := it.Monitor.Input; in.Type != tc.kind || in.URL != tc.url {
				t.Errorf("draft %q %s", in.Type, in.URL)
			}
		})
	}
}

func TestMonthlyRuns(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    Check
		want int
	}{
		{"every hour, one location at a time", Check{Type: "BROWSER", Activated: true, Frequency: ptr(60), Locations: []string{"a", "b"}}, 720},
		{"every hour from two at once", Check{Type: "BROWSER", Activated: true, Frequency: ptr(60), Locations: []string{"a", "b"}, RunParallel: true}, 1440},
		{"a private location counts too", Check{Type: "API", Activated: true, Frequency: ptr(60), Locations: []string{"a"}, PrivateLocations: []string{"p"},
			RunParallel: true}, 1440},
		{"every 30 seconds", Check{Type: "API", Activated: true, Frequency: ptr(0), FrequencyOffset: 30, Locations: []string{"a"}}, 86400},
		{"parallel with no locations", Check{Type: "API", Activated: true, Frequency: ptr(60), RunParallel: true}, 720},
		{"switched off", Check{Type: "API", Frequency: ptr(1)}, 0},
		{"a heartbeat", Check{Type: "HEARTBEAT", Activated: true}, 0},
		{"no interval", Check{Type: "API", Activated: true, Frequency: ptr(0)}, 0},
	} {
		if got := monthlyRuns(tc.c); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestOnlyScriptedChecksCarryRuns(t *testing.T) {
	for name, want := range map[string]int{"browser": 720, "multistep": 720, "url 1": 0, "icmp": 0} {
		if it, _, _ := mapOne(t, proPlan, recorded(t, name, nil)); it.MonthlyRuns != want {
			t.Errorf("%s: %d runs, want %d", name, it.MonthlyRuns, want)
		}
	}
	if it, _, _ := mapOne(t, proPlan, recorded(t, "browser", func(c *Check) { c.Activated = false })); it.MonthlyRuns != 0 {
		t.Errorf("a browser check that is off has %d runs", it.MonthlyRuns)
	}
}

// A check missing the part its type needs is listed, not a panic.
func TestChecksWithoutTheirSettings(t *testing.T) {
	for _, typ := range []string{"API", "URL", "TCP", "DNS", "SSL", "ICMP", "HEARTBEAT", "BROWSER", ""} {
		it, _, _ := mapOne(t, proPlan, Check{ID: "c1", Type: typ})
		if it.Outcome != imports.OutcomeCantMove || it.Name == "" || len(it.Changes) != 1 {
			t.Errorf("%q: %+v", typ, it)
		}
	}
	if it, _, _ := mapOne(t, proPlan, Check{ID: "c1", Type: "SSL", Request: &Request{}}); it.Outcome != imports.OutcomeCantMove {
		t.Errorf("SSL without its settings: %+v", it)
	}
}

func TestMapAssertions(t *testing.T) {
	status := func(cmp, target string) Assertion {
		return Assertion{Source: "STATUS_CODE", Comparison: cmp, Target: text(target)}
	}
	jsonBody := func(path, cmp, target string) Assertion {
		return Assertion{Source: "JSON_BODY", Property: path, Comparison: cmp, Target: text(target)}
	}
	textBody := func(cmp, target string) Assertion {
		return Assertion{Source: "TEXT_BODY", Comparison: cmp, Target: text(target)}
	}
	path := func(p, op, v string) []checks.Assertion {
		return []checks.Assertion{{Type: checks.AssertJSONPath, Path: p, Operator: op, Value: v}}
	}
	errorsPass := func(c *Check) { c.ShouldFail = true }
	const secret = "sentinel-value-5d1c"
	cases := []struct {
		name    string
		in      []Assertion
		change  func(c *Check)
		codes   []string
		out     []checks.Assertion
		dropped []string // the kind each assertion_dropped change names
		asks    bool
	}{
		{name: "none at all"},
		{name: "status equals", in: []Assertion{status("EQUALS", "200")}, codes: []string{"200"}},
		{name: "the same status twice", in: []Assertion{status("EQUALS", "200"), status("EQUALS", "200")}, codes: []string{"200"}},
		{name: "a range that is a class", in: []Assertion{status("GREATER_THAN", "199"), status("LESS_THAN", "300")}, codes: []string{"2xx"}},
		{name: "below 400", in: []Assertion{status("LESS_THAN", "400")}, codes: []string{"1xx", "2xx", "3xx"}},
		{name: "Checkly fails 400 and above on its own", in: []Assertion{status("LESS_THAN", "500")}, codes: []string{"1xx", "2xx", "3xx"}},
		{name: "not equals an error status", in: []Assertion{status("NOT_EQUALS", "500")}, codes: []string{"1xx", "2xx", "3xx"}},
		{name: "only an error status", in: []Assertion{status("EQUALS", "404")}, codes: []string{"404"}},
		{name: "error statuses pass, no assertion", change: errorsPass, codes: []string{"1xx", "2xx", "3xx", "4xx", "5xx"}},
		{name: "error statuses pass, below 500", in: []Assertion{status("LESS_THAN", "500")}, change: errorsPass, codes: []string{"1xx", "2xx", "3xx", "4xx"}},
		{name: "error statuses pass, one asserted", in: []Assertion{status("EQUALS", "404")}, change: errorsPass, codes: []string{"404"}},
		// HawkEye's default would fail the error statuses this check allows.
		{name: "error statuses pass, too many codes to list", in: []Assertion{status("NOT_EQUALS", "500")}, change: errorsPass,
			codes: []string{"1xx", "2xx", "3xx", "4xx", "5xx"}, dropped: []string{"status code"}, asks: true},
		{name: "a class and a few codes", in: []Assertion{status("GREATER_THAN", "199"), status("LESS_THAN", "302")}, codes: []string{"2xx", "300", "301"}},
		{name: "one meets the other", in: []Assertion{status("EQUALS", "204"), status("LESS_THAN", "300"), status("NOT_EQUALS", "200")}, codes: []string{"204"}},
		{name: "contradictory statuses", in: []Assertion{status("EQUALS", "201"), status("EQUALS", "200")}, dropped: []string{"status code", "status code"}, asks: true},
		{name: "too many codes to list", in: []Assertion{status("NOT_EQUALS", "204"), textBody("CONTAINS", "ok")}, dropped: []string{"status code"},
			out: []checks.Assertion{{Type: checks.AssertBodyContains, Value: "ok"}}},
		{name: "a status that isn't a number leaves the other", in: []Assertion{status("EQUALS", "ok"), status("EQUALS", "200")}, codes: []string{"200"},
			dropped: []string{"status code"}},
		{name: "a redirect status with redirects off could never be seen", in: []Assertion{status("EQUALS", "301")},
			change: func(c *Check) { c.Request.FollowRedirects = ptr(false) }, dropped: []string{"status code"}, asks: true},

		{name: "JSON equals", in: []Assertion{jsonBody("$.status", "EQUALS", "ok")}, out: path("$.status", checks.OpEquals, "ok")},
		{name: "JSON not equals", in: []Assertion{jsonBody("$.a[0].b", "NOT_EQUALS", "ok")}, out: path("$.a[0].b", checks.OpNotEquals, "ok")},
		{name: "JSON greater than", in: []Assertion{jsonBody("$.count", "GREATER_THAN", "3")}, out: path("$.count", checks.OpGreaterThan, "3")},
		{name: "JSON less than", in: []Assertion{jsonBody("$.count", "LESS_THAN", "3")}, out: path("$.count", checks.OpLessThan, "3")},
		{name: "JSON contains", in: []Assertion{jsonBody("$.name", "CONTAINS", "x")}, out: path("$.name", checks.OpContains, "x")},
		// HawkEye's "exists" passes on null, so not null is "isn't null".
		{name: "JSON not null", in: []Assertion{jsonBody("$.id", "NOT_NULL", "")}, out: path("$.id", checks.OpNotEquals, "null")},
		{name: "JSON greater than text", in: []Assertion{jsonBody("$.count", "GREATER_THAN", "many")}, dropped: []string{"JSON body"}, asks: true},
		{name: "a length isn't a key", in: []Assertion{jsonBody("$.items.length", "GREATER_THAN", "3")}, dropped: []string{"JSON body"}, asks: true},
		{name: "a wildcard", in: []Assertion{jsonBody("$.*.id", "EQUALS", "3")}, dropped: []string{"JSON body"}, asks: true},
		{name: "a filter", in: []Assertion{jsonBody("$.items[?(@.id==1)].name", "EQUALS", "3")}, dropped: []string{"JSON body"}, asks: true},
		{name: "a deep search", in: []Assertion{jsonBody("$..id", "EQUALS", "3")}, dropped: []string{"JSON body"}, asks: true},
		{name: "the whole document", in: []Assertion{jsonBody("$", "NOT_NULL", "")}, dropped: []string{"JSON body"}, asks: true},
		{name: "a JSON value past HawkEye's length", in: []Assertion{jsonBody("$.a", "EQUALS", strings.Repeat("x", 1001))}, dropped: []string{"JSON body"}, asks: true},
		{name: "a JSON regular expression", in: []Assertion{{Source: "JSON_BODY", Property: "$.a", Comparison: "EQUALS", Target: "1", Regex: "(.*)"}},
			dropped: []string{"regular expression"}, asks: true},

		{name: "text contains", in: []Assertion{textBody("CONTAINS", "Welcome")}, out: []checks.Assertion{{Type: checks.AssertBodyContains, Value: "Welcome"}}},
		{name: "text doesn't contain", in: []Assertion{textBody("NOT_CONTAINS", "Error")}, out: []checks.Assertion{{Type: checks.AssertBodyNotContains, Value: "Error"}}},
		{name: "text equals", in: []Assertion{textBody("EQUALS", secret)}, dropped: []string{"text body"}, asks: true},
		{name: "text contains nothing", in: []Assertion{textBody("CONTAINS", "")}, dropped: []string{"text body"}, asks: true},
		{name: "a text regular expression", in: []Assertion{{Source: "TEXT_BODY", Comparison: "EQUALS", Target: secret, Regex: "v(.*)"}},
			dropped: []string{"regular expression"}, asks: true},
		{name: "a text regular expression in property", in: []Assertion{{Source: "TEXT_BODY", Property: "v(.*)", Comparison: "CONTAINS", Target: secret}},
			dropped: []string{"regular expression"}, asks: true},

		{name: "a header", in: []Assertion{{Source: "HEADERS", Property: "x-token", Comparison: "EQUALS", Target: secret}}, dropped: []string{"header"}, asks: true},
		{name: "response time", in: []Assertion{{Source: "RESPONSE_TIME", Comparison: "LESS_THAN", Target: "2000"}, status("EQUALS", "200")},
			codes: []string{"200"}, dropped: []string{"response time"}},
		{name: "a kind we don't know", in: []Assertion{{Source: secret, Comparison: "EQUALS", Target: secret}}, dropped: []string{"doesn't know"}, asks: true},
		{name: "a body assertion on HEAD", in: []Assertion{textBody("CONTAINS", "x"), status("EQUALS", "200")}, change: func(c *Check) { c.Request.Method = "HEAD" },
			codes: []string{"200"}, dropped: []string{"text body"}},
	}
	for _, cmp := range []string{"IS_EMPTY", "NOT_EMPTY", "IS_NULL", "HAS_KEY", "NOT_HAS_KEY", "HAS_VALUE", "NOT_HAS_VALUE", "NOT_CONTAINS", "SOMETHING_NEW"} {
		cases = append(cases, struct {
			name    string
			in      []Assertion
			change  func(c *Check)
			codes   []string
			out     []checks.Assertion
			dropped []string
			asks    bool
		}{name: "JSON " + cmp, in: []Assertion{jsonBody("$.a", cmp, "b")}, dropped: []string{"JSON body"}, asks: true})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it, p, _ := mapOne(t, proPlan, plain(func(c *Check) {
				c.Request.Assertions = tc.in
				if tc.change != nil {
					tc.change(c)
				}
			}))
			in := it.Monitor.Input
			if !slices.Equal(in.ExpectedStatusCodes, tc.codes) || !slices.Equal(in.Assertions, tc.out) {
				t.Errorf("codes %v, assertions %+v", in.ExpectedStatusCodes, in.Assertions)
			}
			var dropped []string
			for _, c := range it.Changes {
				if c.Reason == imports.ReasonAssertionDropped {
					dropped = append(dropped, c.Text)
				}
			}
			if len(dropped) != len(tc.dropped) {
				t.Fatalf("dropped %q, want %q", dropped, tc.dropped)
			}
			for i, kind := range tc.dropped {
				if !strings.Contains(dropped[i], kind) {
					t.Errorf("%q doesn't name %q", dropped[i], kind)
				}
			}
			if got := slices.Contains(asked(p), imports.ReasonAssertionsAllDropped); got != tc.asks {
				t.Errorf("asks %v", asked(p))
			}
			if raw, _ := json.Marshal(p); strings.Contains(string(raw), secret) {
				t.Error("a dropped assertion's value is in the preview")
			}
		})
	}
}

func TestAssertionsPastHawkEyesNumber(t *testing.T) {
	it, _, _ := mapOne(t, proPlan, plain(func(c *Check) {
		for i := range 12 {
			c.Request.Assertions = append(c.Request.Assertions, Assertion{Source: "TEXT_BODY", Comparison: "CONTAINS", Target: text(fmt.Sprint("t", i))})
		}
	}))
	if len(it.Monitor.Input.Assertions) != 10 || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonAssertionDropped, imports.ReasonAssertionDropped}) {
		t.Errorf("%d assertions, changes %+v", len(it.Monitor.Input.Assertions), it.Changes)
	}
}

func TestMapDNSAssertions(t *testing.T) {
	answer := func(cmp, v string) Assertion {
		return Assertion{Source: "TEXT_ANSWER", Comparison: cmp, Target: text(v)}
	}
	code := func(cmp, v string) Assertion {
		return Assertion{Source: "RESPONSE_CODE", Comparison: cmp, Target: text(v)}
	}
	for _, tc := range []struct {
		name, record string
		in           []Assertion
		expected     string
		dropped      int
		asks         bool
	}{
		{name: "NOERROR is what HawkEye needs anyway", record: "A", in: []Assertion{code("EQUALS", "NOERROR")}},
		{name: "an address", record: "A", in: []Assertion{answer("CONTAINS", "93.184.216.34")}, expected: "93.184.216.34"},
		{name: "part of an address", record: "A", in: []Assertion{answer("CONTAINS", "93.184.")}, dropped: 1, asks: true},
		{name: "two addresses", record: "A", in: []Assertion{answer("CONTAINS", "93.184.216.34"), answer("CONTAINS", "93.184.216.35")},
			expected: "93.184.216.34", dropped: 1},
		{name: "text in a TXT record", record: "TXT", in: []Assertion{answer("CONTAINS", "v=spf1")}, expected: "v=spf1"},
		{name: "quoted text in a TXT record", record: "TXT", in: []Assertion{answer("CONTAINS", `"v=spf1`)}, dropped: 1, asks: true},
		{name: "a mail server may be part of a name", record: "MX", in: []Assertion{answer("CONTAINS", "example.com")}, dropped: 1, asks: true},
		{name: "the whole answer", record: "A", in: []Assertion{answer("EQUALS", "93.184.216.34")}, dropped: 1, asks: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it, p, _ := mapOne(t, proPlan, recorded(t, "dns", func(c *Check) {
				c.Request.RecordType, c.Request.Assertions, c.DegradedTime = tc.record, tc.in, 0
			}))
			in, got := it.Monitor.Input, ""
			if in.DNSExpected != nil {
				got = *in.DNSExpected
			}
			if got != tc.expected || *in.DNSRecordType != tc.record || len(reasons(it)) != tc.dropped {
				t.Errorf("expected %q, type %s, changes %+v", got, *in.DNSRecordType, it.Changes)
			}
			if (len(asked(p)) > 0) != tc.asks {
				t.Errorf("asks %v", asked(p))
			}
		})
	}
	it, _, _ := mapOne(t, proPlan, recorded(t, "dns", func(c *Check) { c.Request.Assertions = []Assertion{code("EQUALS", "NXDOMAIN")} }))
	if it.Outcome != imports.OutcomeCantMove || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonShouldFail}) {
		t.Errorf("a lookup expected to fail: %+v", it)
	}
	it, _, _ = mapOne(t, proPlan, recorded(t, "dns", func(c *Check) { c.Request.Assertions, c.Request.NameServer = nil, "8.8.8.8" }))
	if !changed(it, "name server") || !changed(it, "slow") {
		t.Errorf("a DNS check's own name server and slow limit don't move, so they are listed: %+v", it.Changes)
	}
}

func TestIntervals(t *testing.T) {
	post := func(c *Check) { c.Request.Method = "POST" }
	graphql := func(query string) func(c *Check) {
		return func(c *Check) { c.Request.Method, c.Request.BodyType, c.Request.Body = "POST", "GRAPHQL", query }
	}
	for _, tc := range []struct {
		name            string
		plan            plans.Plan
		minutes, offset int
		change          func(c *Check)
		want            int
		safe, slowed    bool // marked safe to repeat; listed as checked less often than in Checkly
		asks            []imports.Reason
	}{
		{name: "10 minutes, with its offset ignored", plan: proPlan, minutes: 10, offset: 34, want: 600},
		{name: "30 seconds on Pro", plan: proPlan, offset: 30, want: 60, asks: []imports.Reason{imports.ReasonIntervalBelowPlan}},
		{name: "30 seconds on Agency", plan: agencyPlan, offset: 30, want: 30},
		{name: "10 seconds fits no plan", plan: agencyPlan, offset: 10, want: 30, asks: []imports.Reason{imports.ReasonIntervalBelowPlan}},
		{name: "a POST every minute on Free", plan: freePlan, minutes: 1, change: post, want: 300, asks: []imports.Reason{imports.ReasonIntervalBelowPlan}},
		{name: "a POST every minute on Pro", plan: proPlan, minutes: 1, change: post, want: 60, safe: true, asks: []imports.Reason{imports.ReasonWriteInterval}},
		{name: "a POST every minute on Agency", plan: agencyPlan, minutes: 1, change: post, want: 60, safe: true, asks: []imports.Reason{imports.ReasonWriteInterval}},
		{name: "a POST every 2 minutes", plan: proPlan, minutes: 2, change: post, want: 120, safe: true, asks: []imports.Reason{imports.ReasonWriteInterval}},
		{name: "a POST every 30 seconds", plan: agencyPlan, offset: 30, change: post, want: 60, safe: true, slowed: true,
			asks: []imports.Reason{imports.ReasonWriteInterval}},
		{name: "a POST every 5 minutes", plan: proPlan, minutes: 5, change: post, want: 300},
		{name: "a GraphQL query", plan: proPlan, minutes: 1, change: graphql("query { me { id } }"), want: 60},
		{name: "a GraphQL mutation", plan: proPlan, minutes: 1, change: graphql("mutation { go }"), want: 60, safe: true, asks: []imports.Reason{imports.ReasonWriteInterval}},
		{name: "every two days", plan: proPlan, minutes: 2880, want: 86400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it, p, _ := mapOne(t, tc.plan, plain(func(c *Check) {
				c.Frequency, c.FrequencyOffset = &tc.minutes, tc.offset
				if tc.change != nil {
					tc.change(c)
				}
			}))
			if got := *it.Monitor.Input.CheckIntervalSeconds; got != tc.want || !slices.Equal(asked(p), tc.asks) {
				t.Errorf("every %d seconds, asks %v", got, asked(p))
			}
			if safe := it.Monitor.Input.RepeatSafe; (safe != nil && *safe) != tc.safe {
				t.Errorf("safe to repeat: %v", safe)
			}
			if slices.Contains(reasons(it), imports.ReasonWriteInterval) != tc.slowed {
				t.Errorf("changes %+v", it.Changes)
			}
		})
	}
	_, p, _ := mapOne(t, proPlan, plain(func(c *Check) { c.Frequency = ptr(1); c.Request.Method = "DELETE" }))
	want := []imports.Option{{Value: imports.OptionMove, Label: "They're safe to repeat: keep their speed, up to every minute"},
		{Value: imports.OptionSlow, Label: "Check them every 5 minutes", Recommended: true}, {Value: imports.OptionSkip, Label: "Leave it out"}}
	if q := p.Questions[0]; q.Text != "Some checks change data (POST, PUT, PATCH or DELETE) more often than every 5 minutes. Are their requests safe to repeat that often?" ||
		!slices.Equal(q.Options, want) {
		t.Errorf("question %+v", q)
	}
	if it, _, _ := mapOne(t, proPlan, plain(func(c *Check) { c.Frequency = nil })); *it.Monitor.Input.CheckIntervalSeconds != 60 || len(it.Changes) != 1 {
		t.Errorf("an interval we weren't told is said to be a guess: %+v", it.Changes)
	}
}

// On a plan that allows 15 seconds, a website keeps them, with the 7-second timeout that leaves half the interval free; DNS stops at 30.
func TestFifteenSecondChecks(t *testing.T) {
	fast := agencyPlan
	fast.MinimumCheckIntervalSeconds = 15
	every15 := func(c *Check) { c.Frequency, c.FrequencyOffset = ptr(0), 15 }
	it, p, _ := mapOne(t, fast, plain(func(c *Check) { every15(c); c.DegradedTime = 8000 }))
	if in := it.Monitor.Input; *in.CheckIntervalSeconds != 15 || in.SlowThresholdMs != nil || len(asked(p)) != 0 ||
		len(it.Changes) != 1 || !strings.Contains(it.Changes[0].Text, "below the timeout (7 seconds)") {
		t.Errorf("website: %+v, changes %+v, asks %v", in, it.Changes, asked(p))
	}
	it, p, _ = mapOne(t, fast, plain(func(c *Check) { every15(c); c.Type, c.Request = "DNS", &Request{Query: "example.com", RecordType: "A"} }))
	if in := it.Monitor.Input; *in.CheckIntervalSeconds != 30 || len(asked(p)) != 0 ||
		len(it.Changes) != 1 || it.Changes[0].Text != "Checked every 30 seconds, HawkEye's shortest interval for DNS." {
		t.Errorf("DNS: %+v, changes %+v, asks %v", in, it.Changes, asked(p))
	}
}

func TestResponseTimes(t *testing.T) {
	for _, tc := range []struct {
		name              string
		offset, max, slow int // offset: the interval in seconds; 0 is 10 minutes
		timeout, slowMs   int // 0: not set
		reasons           []imports.Reason
		changes           int
	}{
		{name: "a limit in range", max: 20000, slow: 5000, timeout: 20, slowMs: 5000},
		{name: "past HawkEye's longest", max: 45000, timeout: 30, reasons: []imports.Reason{imports.ReasonTimeoutCapped}, changes: 1},
		{name: "past half the interval", offset: 30, max: 20000, timeout: 15, reasons: []imports.Reason{imports.ReasonTimeoutCapped}, changes: 1},
		{name: "rounded up to a second", max: 2500, timeout: 3, changes: 1},
		{name: "slow at the timeout", max: 5000, slow: 5000, timeout: 5, changes: 1},
		{name: "slow above the timeout", max: 5000, slow: 9000, timeout: 5, changes: 1},
		{name: "slow above a capped timeout", offset: 30, max: 30000, slow: 16000, timeout: 15, reasons: []imports.Reason{imports.ReasonTimeoutCapped}, changes: 2},
		{name: "slow below HawkEye's least", max: 5000, slow: 50, timeout: 5, changes: 1},
		{name: "no limits"},
		{name: "slow above the default timeout", slow: 12000, changes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it, _, _ := mapOne(t, agencyPlan, plain(func(c *Check) {
				if tc.offset > 0 {
					c.Frequency, c.FrequencyOffset = ptr(0), tc.offset
				}
				c.MaxResponseTime, c.DegradedTime = tc.max, tc.slow
			}))
			got := func(p *int) int {
				if p == nil {
					return 0
				}
				return *p
			}
			in := it.Monitor.Input
			if got(in.TimeoutSeconds) != tc.timeout || got(in.SlowThresholdMs) != tc.slowMs {
				t.Errorf("timeout %d, slow %d", got(in.TimeoutSeconds), got(in.SlowThresholdMs))
			}
			if !slices.Equal(reasons(it), tc.reasons) || len(it.Changes) != tc.changes {
				t.Errorf("changes %+v", it.Changes)
			}
		})
	}
}

func TestLocations(t *testing.T) {
	for _, tc := range []struct {
		name    string
		plan    plans.Plan
		regions []string
		from    []string
		want    []string // nil is the primary region
		far     string   // named by the location_far change
		cut     bool
	}{
		{name: "two in Europe", from: []string{"eu-west-1", "eu-central-1"}, want: []string{"eu-central"}},
		{name: "California", from: []string{"us-west-1"}, want: []string{"us-west"}},
		{name: "Virginia", from: []string{"us-east-1"}},
		{name: "Singapore alone", from: []string{"ap-southeast-1"}, far: "Singapore"},
		{name: "Ireland and Singapore", from: []string{"eu-west-1", "ap-southeast-1"}, want: []string{"eu-central"}, far: "Singapore"},
		{name: "a location that is new", from: []string{"mars-north-1"}, far: "mars-north-1"},
		{name: "all three", from: []string{"us-west-2", "us-east-1", "eu-west-2"}, want: []string{"us-west", "us-east", "eu-central"}},
		{name: "more than the plan has", plan: freePlan, from: []string{"eu-west-1", "us-east-1"}, want: []string{"eu-central"}, cut: true},
		{name: "more than the plan has, primary first", plan: freePlan, from: []string{"us-east-1", "eu-west-1"}, cut: true},
		{name: "a region the server doesn't have", regions: []string{"us-east", "us-west"}, from: []string{"eu-west-1"}, far: "Ireland"},
		{name: "a server with one region", regions: []string{"primary"}, from: []string{"us-east-1", "eu-west-1"}, far: "Ireland"},
		{name: "none given"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, regions := tc.plan, tc.regions
			if plan.Code == "" {
				plan = proPlan
			}
			if regions == nil {
				regions = serverRegions
			}
			p, _ := Map(&Account{Checks: []Check{plain(func(c *Check) { c.Locations = tc.from })}}, Target{Plan: plan, Regions: regions})
			it := p.Items[0]
			if got := it.Monitor.Input.Regions; !slices.Equal(got, tc.want) {
				t.Errorf("regions %v, want %v", got, tc.want)
			}
			if far := slices.Contains(reasons(it), imports.ReasonLocationFar); far != (tc.far != "") || far && !changed(it, tc.far) {
				t.Errorf("changes %+v", it.Changes)
			}
			if cut := changed(it, "your plan"); cut != tc.cut {
				t.Errorf("changes %+v", it.Changes)
			}
		})
	}
}

func TestPrivateLocationsCantMove(t *testing.T) {
	it, _, _ := mapOne(t, proPlan, plain(func(c *Check) { c.PrivateLocations = []string{"office-1"} }))
	if it.Outcome != imports.OutcomeCantMove || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonPrivateLocation}) {
		t.Errorf("%+v", it)
	}
}

func TestHeartbeatsArePaused(t *testing.T) {
	it, _, _ := mapOne(t, freePlan, recorded(t, "heartbeat", nil))
	in := it.Monitor.Input
	if in.Type != "heartbeat" || !it.Paused || *in.CheckIntervalSeconds != 86400 || *in.GraceSeconds != 7200 || in.Schedule != nil || in.Regions != nil {
		t.Errorf("every day: %+v", in)
	}
	if it.Outcome != imports.OutcomeChanged || !changed(it, "ping address") {
		t.Errorf("%s %+v", it.Outcome, it.Changes)
	}

	it, _, _ = mapOne(t, freePlan, recorded(t, "heartbeat cron", nil))
	in = it.Monitor.Input
	if !it.Paused || in.CheckIntervalSeconds != nil || *in.Schedule != "0 3 * * *" || *in.Timezone != "America/New_York" || *in.GraceSeconds != 1800 {
		t.Errorf("on a cron expression: %+v", in)
	}

	it, _, _ = mapOne(t, freePlan, recorded(t, "heartbeat", func(c *Check) {
		c.Heartbeat = &Heartbeat{Period: 30, PeriodUnit: "seconds", Grace: 365, GraceUnit: "days"}
	}))
	if in = it.Monitor.Input; *in.CheckIntervalSeconds != 60 || *in.GraceSeconds != 7*86400 || len(it.Changes) != 3 {
		t.Errorf("past HawkEye's limits: %+v, %+v", in, it.Changes)
	}

	for name, h := range map[string]Heartbeat{
		"no period":        {},
		"an unknown unit":  {Period: 1, PeriodUnit: "fortnights"},
		"a bad expression": {Expression: "whenever"},
		"a bad time zone":  {Expression: "0 3 * * *", Timezone: "Mars/Olympus"},
	} {
		if it, _, _ := mapOne(t, freePlan, recorded(t, "heartbeat", func(c *Check) { c.Heartbeat = &h })); it.Outcome != imports.OutcomeCantMove {
			t.Errorf("%s: %+v", name, it)
		}
	}
}

func TestDeactivatedIsPaused(t *testing.T) {
	it, _, _ := mapOne(t, proPlan, plain(func(c *Check) { c.Activated, c.Muted = false, true }))
	if !it.Paused || it.Outcome != imports.OutcomeAsIs {
		t.Errorf("paused %v, %+v", it.Paused, it.Changes)
	}
}

func TestAMutedHeartbeatIsNotSaidToAlert(t *testing.T) {
	it, _, _ := mapOne(t, proPlan, recorded(t, "heartbeat", func(c *Check) { c.Muted = true }))
	if changed(it, "it will alert") {
		t.Errorf("it starts paused, so it won't alert yet: %+v", it.Changes)
	}
}

func TestMutedMovesActiveWithANote(t *testing.T) {
	it, _, _ := mapOne(t, proPlan, plain(func(c *Check) { c.Muted = true }))
	if it.Paused || it.Outcome != imports.OutcomeChanged || !changed(it, "muted") {
		t.Errorf("paused %v, %+v", it.Paused, it.Changes)
	}
}

// A check whose group couldn't be read may need its script, or be switched off there, so it doesn't start on its own.
func TestAnUnreadableGroupPausesItsChecks(t *testing.T) {
	it, _, _ := mapOne(t, proPlan, plain(func(c *Check) { c.GroupID = ptr(int64(9)) }))
	if !it.Paused || !changed(it, "group") {
		t.Errorf("paused %v, %+v", it.Paused, it.Changes)
	}
}

func TestMapRequest(t *testing.T) {
	it, _, s := mapOne(t, proPlan, plain(func(c *Check) {
		c.Tags = []string{"shop", "", "checkly", "shop"}
		c.Request = &Request{Method: "post", URL: "https://example.com/orders?a=1#top", Body: "x=1&y=2", BodyType: "FORM",
			QueryParameters: []KeyValue{{Key: "q", Value: "a b&c"}, {}}, BasicAuth: &BasicAuth{Username: "user", Password: "fake-password"},
			Headers: []KeyValue{{Key: "X-One", Value: "1"}, {Key: "User-Agent", Value: "me"}, {Key: "x-one", Value: "2"}, {}}}
	}))
	in := it.Monitor.Input
	if in.URL != "https://example.com/orders?a=1&q=a+b%26c" || *in.Method != "POST" || *in.Body != "x=1&y=2" {
		t.Errorf("request %s %s %q", *in.Method, in.URL, *in.Body)
	}
	if want := []checks.Header{{Name: "X-One", Value: "1"}, {Name: "Content-Type", Value: "application/x-www-form-urlencoded"}}; !slices.Equal(in.Headers, want) {
		t.Errorf("headers %+v", in.Headers)
	}
	if !changed(it, "User-Agent") || len(it.Changes) != 2 {
		t.Errorf("both headers left out are listed: %+v", it.Changes)
	}
	if in.Auth.Type != "basic" || in.Auth.Username != "user" || in.Auth.Secret != nil || !it.Monitor.HasSecret || s[it.Ref] != "fake-password" {
		t.Errorf("auth %+v", in.Auth)
	}
	if !slices.Equal(it.Monitor.Tags, []string{"checkly", "shop"}) {
		t.Errorf("tags %v", it.Monitor.Tags)
	}
}

func TestMapGraphQL(t *testing.T) {
	it, _, _ := mapOne(t, proPlan, recorded(t, "api graphql", nil))
	in := it.Monitor.Input
	if in.GraphQL == nil || in.GraphQL.Query != "query { me { id } }" || in.Body != nil || *in.Method != "POST" {
		t.Errorf("draft %+v", in)
	}
}

func TestMapCredentials(t *testing.T) {
	const secret = "sentinel-credential-81"
	for _, tc := range []struct {
		name               string
		basic              *BasicAuth
		header             string
		typ, field, stored string
	}{
		{name: "nothing filled in", basic: &BasicAuth{}, typ: ""},
		{name: "a bearer token", header: "Bearer " + secret, typ: "bearer", stored: secret},
		{name: "another scheme", header: "Token " + secret, typ: "header", field: "Authorization", stored: "Token " + secret},
		// HawkEye's basic auth needs both; an API key sent as the user name alone is common, and is the secret.
		{name: "a user name alone", basic: &BasicAuth{Username: secret}, typ: "header", field: "Authorization", stored: "Basic c2VudGluZWwtY3JlZGVudGlhbC04MTo="},
		{name: "basic auth wins", basic: &BasicAuth{Username: "u", Password: secret}, header: "Bearer other-" + secret, typ: "basic", stored: secret},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it, p, s := mapOne(t, proPlan, plain(func(c *Check) {
				c.Request.BasicAuth = tc.basic
				if tc.header != "" {
					c.Request.Headers = []KeyValue{{Key: "authorization", Value: tc.header}}
				}
			}))
			in := it.Monitor.Input
			if tc.typ == "" {
				if in.Auth != nil || len(s) != 0 {
					t.Errorf("auth %+v", in.Auth)
				}
				return
			}
			if in.Auth == nil || in.Auth.Type != tc.typ || in.Auth.HeaderName != tc.field || !it.Monitor.HasSecret || s[it.Ref] != tc.stored || len(in.Headers) != 0 {
				t.Errorf("auth %+v, stored %q, headers %+v", in.Auth, s[it.Ref], in.Headers)
			}
			if raw, _ := json.Marshal(p); strings.Contains(string(raw), secret) {
				t.Error("the credential is in the preview")
			}
		})
	}
}

func TestSettingsWithNoMatchAreNoted(t *testing.T) {
	it, p, _ := mapOne(t, proPlan, plain(func(c *Check) {
		c.Request.FollowRedirects, c.Request.SkipSSL, c.Request.IPFamily = ptr(false), true, "IPv6"
	}))
	if !slices.Equal(reasons(it), []imports.Reason{imports.ReasonRedirectsOff}) || !changed(it, "IPv6") {
		t.Errorf("changes %+v", it.Changes)
	}
	var ssl, retries int
	for _, n := range p.Notes {
		if n.Reason == imports.ReasonSSLErrorsIgnored && slices.Equal(n.About, []string{it.Ref}) {
			ssl++
		}
		if strings.Contains(n.Text, "retry") {
			retries++
		}
	}
	if ssl != 1 || retries != 1 {
		t.Errorf("notes %+v", p.Notes)
	}
	p, _ = Map(&Account{Unreadable: []string{"Shop"}}, Target{Plan: proPlan})
	if len(p.Notes) != 1 || !strings.Contains(p.Notes[0].Text, "Shop") {
		t.Errorf("something that couldn't be read is said: %+v", p.Notes)
	}
}
