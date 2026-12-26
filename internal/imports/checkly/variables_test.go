package checkly

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"hawkeye/internal/checks"
	"hawkeye/internal/imports"
)

const sentinel = "sentinel-9f3c1a77d0b24e58"

func plainVar(k, v string) Variable  { return Variable{Key: k, Value: &v} }
func lockedVar(k, v string) Variable { return Variable{Key: k, Value: &v, Locked: true} }
func secretVar(k string) Variable    { return Variable{Key: k, Secret: true} }

func TestFill(t *testing.T) {
	v := newVars([]Variable{plainVar("HOST", "account.example.com"), plainVar("ONLY", "account"), lockedVar("LOCK", "shh"), secretVar("TOKEN"),
		plainVar("NESTED", "{{HOST}}"), plainVar("EMPTY", "")}, []Variable{plainVar("HOST", "group.example.com")})
	for _, tc := range []struct {
		in, out string
		st      fillState
	}{
		{"no variables", "no variables", filled},
		{"{{ONLY}}", "account", filled},
		{"https://{{HOST}}/{{ ONLY }}", "https://group.example.com/account", filled},
		{"{{{ONLY}}}", "account", filled},
		{"a{{EMPTY}}b", "ab", filled},
		{"{{NESTED}}", "{{HOST}}", filled}, // a value is used as it is
		{"x-{{LOCK}}", "x-shh", sensitive},
		{"{{LOCK}}{{TOKEN}}", "shh", missing},
		{"{{UNDEFINED}}", "{{UNDEFINED}}", unknown},
		{"{{$UUID}}", "{{$UUID}}", unknown},
		{`{{TOKEN}}{{moment "YYYY"}}`, `{{moment "YYYY"}}`, unknown},
		{`{"a":{"b":1}}`, `{"a":{"b":1}}`, filled},
		{"{{never closed", "{{never closed", filled},
	} {
		if out, st := v.fill(tc.in); out != tc.out || st != tc.st {
			t.Errorf("fill(%q) = %q, %v; want %q, %v", tc.in, out, st, tc.out, tc.st)
		}
	}
}

var testVars = []Variable{lockedVar("LOCK", sentinel), secretVar("TOKEN"), plainVar("HOST", "example.com"), plainVar("PATH", "status")}

// mapWith maps one check of an account with testVars, checking that the preview never holds the sentinel, encoded or not.
func mapWith(t *testing.T, change func(c *Check)) (imports.Item, imports.Secrets) {
	t.Helper()
	p, s := Map(&Account{Variables: testVars, Checks: []Check{plain(change)}}, Target{Plan: proPlan, Regions: serverRegions})
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, form := range []string{sentinel, url.QueryEscape(sentinel), "c2VudGluZWw", "\ue000"} {
		if strings.Contains(string(raw), form) {
			t.Errorf("%q is in the preview: %s", form, raw)
		}
	}
	return p.Items[0], s
}

func TestCredentialsNeverReachThePreview(t *testing.T) {
	headers := func(kv ...string) func(c *Check) {
		return func(c *Check) {
			for i := 0; i < len(kv); i += 2 {
				c.Request.Headers = append(c.Request.Headers, KeyValue{Key: kv[i], Value: kv[i+1]})
			}
		}
	}
	address := func(u string) func(c *Check) { return func(c *Check) { c.Request.URL = u } }
	param := func(kv KeyValue) func(c *Check) { return func(c *Check) { c.Request.QueryParameters = []KeyValue{kv} } }
	assertion := func(a Assertion) func(c *Check) { return func(c *Check) { c.Request.Assertions = []Assertion{a} } }
	for _, tc := range []struct {
		name   string
		change func(c *Check)
		secret string // in Secrets; "" for none, and then the monitor is paused
		auth   string // the credential's type, with its header
		url    string // the draft's address when it isn't https://example.com/
		todo   string
		active bool // nothing the person must do
	}{
		{name: "basic auth", change: func(c *Check) { c.Request.BasicAuth = &BasicAuth{Username: "u", Password: sentinel} }, secret: sentinel, auth: "basic", active: true},
		{name: "basic auth from a locked variable", change: func(c *Check) { c.Request.BasicAuth = &BasicAuth{Username: "u", Password: "{{LOCK}}"} },
			secret: sentinel, auth: "basic", active: true},
		{name: "a locked user name", change: func(c *Check) { c.Request.BasicAuth = &BasicAuth{Username: "{{LOCK}}", Password: "p"} },
			secret: "Basic c2VudGluZWwtOWYzYzFhNzdkMGIyNGU1ODpw", auth: "header Authorization", active: true},
		{name: "a bearer token", change: headers("Authorization", "Bearer "+sentinel), secret: sentinel, auth: "bearer", active: true},
		{name: "a whole Authorization header from a variable", change: headers("Authorization", "{{LOCK}}"), secret: sentinel,
			auth: "header Authorization", active: true},
		{name: "X-Api-Key", change: headers("X-Api-Key", sentinel), secret: sentinel, auth: "header X-Api-Key", active: true},
		{name: "a cookie", change: headers("Cookie", sentinel), secret: sentinel, auth: "header Cookie", active: true},
		{name: "a header named token", change: headers("Token", sentinel), secret: sentinel, auth: "header Token", active: true},
		{name: "a header named apikey", change: headers("apikey", sentinel), secret: sentinel, auth: "header apikey", active: true},
		{name: "any header using a locked variable", change: headers("X-Tenant", "t-{{LOCK}}"), secret: "t-" + sentinel, auth: "header X-Tenant", active: true},
		{name: "a header locked in Checkly", change: func(c *Check) { c.Request.Headers = []KeyValue{{Key: "X-Tenant", Value: sentinel, Locked: true}} },
			secret: sentinel, auth: "header X-Tenant", active: true},
		{name: "a second credential header", change: headers("X-Api-Key", "first", "X-Auth-Token", sentinel), secret: "first", auth: "header X-Api-Key",
			todo: "add its X-Auth-Token header, then resume the monitor."},
		{name: "Authorization wins over an earlier header", change: headers("X-Api-Key", sentinel, "Authorization", "Bearer b"), secret: "b", auth: "bearer",
			todo: "add its X-Api-Key header, then resume the monitor."},
		{name: "basic auth wins over Authorization", change: func(c *Check) {
			headers("Authorization", "Bearer "+sentinel)(c)
			c.Request.BasicAuth = &BasicAuth{Username: "u", Password: "p"}
		}, secret: "p", auth: "basic", todo: "add its Authorization header, then resume the monitor."},
		{name: "a header name from a variable", change: headers("X-{{LOCK}}", "v"), todo: "add a header, with the value of LOCK, then resume the monitor."},

		{name: "a query parameter", change: param(KeyValue{Key: "q", Value: "{{LOCK}}"}),
			todo: "add the q query parameter to its address, with the value of LOCK, then resume the monitor."},
		{name: "a query parameter with a telling name", change: param(KeyValue{Key: "access_token", Value: sentinel}),
			todo: "add the access_token query parameter to its address, then resume the monitor."},
		{name: "a query parameter locked in Checkly", change: param(KeyValue{Key: "q", Value: sentinel, Locked: true}),
			todo: "add the q query parameter to its address, then resume the monitor."},
		{name: "a query parameter's name", change: param(KeyValue{Key: "{{LOCK}}", Value: "1"}),
			todo: "add a query parameter to its address, with the value of LOCK, then resume the monitor."},
		{name: "a query in the address", change: address("https://example.com/?a=1&q={{LOCK}}&b=2"), url: "https://example.com/?a=1&b=2",
			todo: "add the q query parameter to its address, with the value of LOCK, then resume the monitor."},
		{name: "a credential in the address's query", change: address("https://example.com/?api%5Fkey=" + sentinel),
			todo: "add the api_key query parameter to its address, then resume the monitor."},
		{name: "a fragment is never sent", change: address("https://example.com/#" + sentinel), active: true},
		{name: "the address's path", change: address("https://{{HOST}}/{{LOCK}}/{{PATH}}"), url: "https://example.com//status",
			todo: "enter the value of LOCK in its address, then resume the monitor."},
		{name: "the body", change: func(c *Check) {
			c.Request.Method, c.Request.BodyType, c.Request.Body = "POST", "JSON", `{"a":"{{LOCK}}"}`
		},
			todo: "enter the value of LOCK in its body, then resume the monitor."},
		{name: "a GraphQL body that is all secret", change: func(c *Check) { c.Request.Method, c.Request.BodyType, c.Request.Body = "POST", "GRAPHQL", "{{LOCK}}" },
			todo: "enter the value of LOCK in its body, then resume the monitor."},

		{name: "a password in the address", change: address("https://u:" + sentinel + "@example.com/"), secret: sentinel, auth: "basic", active: true},
		{name: "an encoded password in the address", change: address("https://u:a%40b@example.com/"), secret: "a@b", auth: "basic", active: true},
		{name: "a locked password in the address", change: address("https://u:{{LOCK}}@example.com/"), secret: sentinel, auth: "basic", active: true},
		{name: "a key alone in the address", change: address("https://" + sentinel + "@example.com/"),
			secret: "Basic c2VudGluZWwtOWYzYzFhNzdkMGIyNGU1ODo=", auth: "header Authorization", active: true},
		{name: "a password in the address and another credential", change: func(c *Check) {
			headers("Authorization", "Bearer b")(c)
			c.Request.URL = "https://u:" + sentinel + "@example.com/"
		}, secret: "b", auth: "bearer", todo: "check how it signs in: the user name and password in its address are left out, then resume the monitor."},

		{name: "an assertion's target", change: assertion(Assertion{Source: "TEXT_BODY", Comparison: "CONTAINS", Target: "{{LOCK}}"}), active: true},
		{name: "an assertion's path", change: assertion(Assertion{Source: "JSON_BODY", Property: "$.{{LOCK}}", Comparison: "EQUALS", Target: "1"}), active: true},
		{name: "a reserved header", change: headers("User-Agent", "{{LOCK}}"), active: true},
		{name: "a header sent twice", change: headers("X-Api-Key", "first", "x-api-key", sentinel), secret: "first", auth: "header X-Api-Key", active: true},
		{name: "a credential too long to store", change: headers("X-Api-Key", strings.Repeat(sentinel, 100)),
			todo: "add its X-Api-Key header, then resume the monitor."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it, s := mapWith(t, tc.change)
			if it.Monitor == nil {
				t.Fatalf("can't move: %+v", it.Changes)
			}
			in, auth := it.Monitor.Input, ""
			if in.Auth != nil {
				auth = strings.TrimSpace(in.Auth.Type + " " + in.Auth.HeaderName)
			}
			if auth != tc.auth || s[it.Ref] != tc.secret || it.Monitor.HasSecret != (tc.secret != "") {
				t.Errorf("auth %q, stored %q, has secret %v", auth, s[it.Ref], it.Monitor.HasSecret)
			}
			want := tc.url
			if want == "" {
				want = "https://example.com/"
			}
			if in.URL != want {
				t.Errorf("address %s, want %s", in.URL, want)
			}
			if it.Paused == tc.active || in.Paused != it.Paused || it.Monitor.ToDo != tc.todo {
				t.Errorf("paused %v, to do %q", it.Paused, it.Monitor.ToDo)
			}
			if it.Paused && len(it.Changes) == 0 {
				t.Error("nothing says what was left out")
			}
		})
	}
}

func TestAMissingSecretPausesTheMonitor(t *testing.T) {
	for _, tc := range []struct{ name, key, value, todo string }{
		{"a bearer token", "Authorization", "Bearer {{TOKEN}}", "enter the value of TOKEN as its bearer token, then resume the monitor."},
		{"another scheme", "Authorization", "Token {{TOKEN}}", "enter the value of TOKEN in its Authorization header, then resume the monitor."},
		{"a header", "X-Api-Key", "{{TOKEN}}", "enter the value of TOKEN in its X-Api-Key header, then resume the monitor."},
	} {
		it, s := mapWith(t, func(c *Check) { c.Request.Headers = []KeyValue{{Key: tc.key, Value: tc.value}} })
		if !it.Paused || len(s) != 0 || it.Monitor.HasSecret || it.Monitor.Input.Auth != nil || it.Monitor.ToDo != tc.todo ||
			!slices.Equal(reasons(it), []imports.Reason{imports.ReasonSecretVariable}) {
			t.Errorf("%s: paused %v, secrets %d, to do %q, changes %+v", tc.name, it.Paused, len(s), it.Monitor.ToDo, it.Changes)
		}
	}
	it, s := mapWith(t, func(c *Check) {
		c.Request.BasicAuth = &BasicAuth{Username: "u", Password: "{{TOKEN}}"}
		c.Request.QueryParameters = []KeyValue{{Key: "q", Value: "{{TOKEN}}"}}
	})
	if len(s) != 0 || it.Monitor.ToDo != "add the q query parameter to its address, with the value of TOKEN; add its basic auth, with the value of TOKEN, then resume the monitor." {
		t.Errorf("two things to do: %q", it.Monitor.ToDo)
	}
	// The recorded check: a host from a variable and a key from a secret one.
	p, s := Map(&Account{Variables: accountVars(t), Checks: []Check{recorded(t, "api get", nil)}}, Target{Plan: proPlan, Regions: serverRegions})
	if it := p.Items[0]; it.Monitor == nil || it.Monitor.Input.URL != "https://example.com/status?v=1" || !it.Paused || len(s) != 0 {
		t.Errorf("recorded: %+v", it)
	}
}

func accountVars(t *testing.T) []Variable {
	t.Helper()
	var vs []Variable
	if err := json.Unmarshal([]byte(fixture(t, "variables.json")), &vs); err != nil {
		t.Fatal(err)
	}
	return vs
}

func TestAnUnknownVariableCantMove(t *testing.T) {
	for name, change := range map[string]func(c *Check){
		"address":         func(c *Check) { c.Request.URL = "https://example.com/{{NOPE}}" },
		"method":          func(c *Check) { c.Request.Method = "{{NOPE}}" },
		"query parameter": func(c *Check) { c.Request.QueryParameters = []KeyValue{{Key: "q", Value: "{{$UUID}}"}} },
		"header":          func(c *Check) { c.Request.Headers = []KeyValue{{Key: "X-A", Value: "{{NOPE}}"}} },
		"bearer token":    func(c *Check) { c.Request.Headers = []KeyValue{{Key: "Authorization", Value: "Bearer {{NOPE}}"}} },
		"basic auth":      func(c *Check) { c.Request.BasicAuth = &BasicAuth{Username: "u", Password: "{{NOPE}}"} },
		"body": func(c *Check) {
			c.Request.Method, c.Request.BodyType, c.Request.Body = "POST", "RAW", `{{moment "`+sentinel+`"}}`
		},
		"host of a port check": func(c *Check) { c.Type, c.Request.Hostname, c.Request.Port = "TCP", "{{NOPE}}", 5432 },
	} {
		if it, s := mapWith(t, change); it.Outcome != imports.OutcomeCantMove || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonUnknownVariable}) || len(s) != 0 {
			t.Errorf("%s: %+v", name, it)
		}
	}
	// A body that isn't sent doesn't matter.
	if it, _ := mapWith(t, func(c *Check) { c.Request.BodyType, c.Request.Body = "RAW", "{{NOPE}}" }); it.Outcome == imports.OutcomeCantMove {
		t.Errorf("a GET with a leftover body: %+v", it.Changes)
	}
}

func TestVariablesInAddresses(t *testing.T) {
	for name, change := range map[string]func(c *Check, host string){
		"API":  func(c *Check, h string) { c.Request.URL = "https://" + h + "/" },
		"TCP":  func(c *Check, h string) { c.Request.Hostname, c.Request.Port = h, 5432 },
		"ICMP": func(c *Check, h string) { c.Request.Hostname = h },
		"SSL":  func(c *Check, h string) { c.Request.SSLConfig = &SSLConfig{Hostname: h} },
		"DNS":  func(c *Check, h string) { c.Request.Query, c.Request.RecordType = h, "A" },
	} {
		it, _ := mapWith(t, func(c *Check) { c.Type = name; change(c, "{{HOST}}") })
		if it.Monitor == nil || !strings.Contains(it.Monitor.Input.URL, "example.com") {
			t.Errorf("%s: %+v", name, it)
		}
		// Without its host there is nothing to check.
		for _, v := range []string{"{{LOCK}}", "{{TOKEN}}", "{{LOCK}}.example.com"} {
			it, _ := mapWith(t, func(c *Check) { c.Type = name; change(c, v) })
			if it.Outcome != imports.OutcomeCantMove || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonSecretVariable}) {
				t.Errorf("%s with %s: %+v", name, v, it)
			}
		}
	}
	if it, _ := mapWith(t, func(c *Check) { c.Request.URL = "{{LOCK}}/status" }); it.Outcome != imports.OutcomeCantMove {
		t.Errorf("an address that starts with a locked variable: %+v", it)
	}
}

func TestVariablesInAssertions(t *testing.T) {
	it, _ := mapWith(t, func(c *Check) {
		c.Request.Assertions = []Assertion{
			{Source: "JSON_BODY", Property: "$.{{PATH}}", Comparison: "EQUALS", Target: "{{HOST}}"},
			{Source: "TEXT_BODY", Comparison: "CONTAINS", Target: "{{TOKEN}}"},
			{Source: "STATUS_CODE", Comparison: "EQUALS", Target: "{{NOPE}}"},
		}
	})
	if want := []checks.Assertion{{Type: checks.AssertJSONPath, Path: "$.status", Operator: checks.OpEquals, Value: "example.com"}}; !slices.Equal(it.Monitor.Input.Assertions, want) {
		t.Errorf("assertions %+v", it.Monitor.Input.Assertions)
	}
	if !slices.Equal(reasons(it), []imports.Reason{imports.ReasonAssertionDropped, imports.ReasonAssertionDropped}) || it.Paused {
		t.Errorf("paused %v, changes %+v", it.Paused, it.Changes)
	}
}

func groupedCheck(g Group, change func(c *Check)) Account {
	g.ID = 7
	return Account{Groups: []Group{g}, Checks: []Check{plain(func(c *Check) {
		c.GroupID = ptr(int64(7))
		if change != nil {
			change(c)
		}
	})}}
}

func mapGroup(t *testing.T, a Account) imports.Item {
	t.Helper()
	p, _ := Map(&a, Target{Plan: proPlan, Regions: serverRegions})
	return p.Items[0]
}

func TestADeactivatedGroupPausesItsChecks(t *testing.T) {
	if it := mapGroup(t, groupedCheck(Group{Name: "g"}, nil)); !it.Paused || !it.Monitor.Input.Paused {
		t.Errorf("%+v", it)
	}
	if it := mapGroup(t, groupedCheck(Group{Name: "g", Activated: true}, nil)); it.Paused {
		t.Errorf("%+v", it)
	}
	if it := mapGroup(t, groupedCheck(Group{Name: "g"}, func(c *Check) { c.Type = "BROWSER" })); it.MonthlyRuns != 0 {
		t.Errorf("a browser check in a group that is off has %d runs", it.MonthlyRuns)
	}
}

func TestAGroupsScriptCountsForItsChecks(t *testing.T) {
	it := mapGroup(t, groupedCheck(Group{Activated: true, scripts: scripts{LocalSetup: true}}, nil))
	if it.Outcome != imports.OutcomeCantMove || !slices.Equal(reasons(it), []imports.Reason{imports.ReasonCheckScript}) {
		t.Errorf("%+v", it)
	}
}

func TestGroupsBecomeTags(t *testing.T) {
	it := mapGroup(t, groupedCheck(Group{Name: "Payments", Activated: true}, func(c *Check) { c.Tags = []string{"api"} }))
	if !slices.Equal(it.Monitor.Tags, []string{"checkly", "api", "Payments"}) {
		t.Errorf("tags %v", it.Monitor.Tags)
	}
}

func TestVariablesThatCouldNotBeRead(t *testing.T) {
	a := Account{Refused: []string{ListVariables}, Checks: []Check{plain(func(c *Check) { c.Request.URL = "https://{{HOST}}/" })}}
	if it := mapGroup(t, a); it.Outcome != imports.OutcomeCantMove || !changed(it, "couldn't read your variables") {
		t.Errorf("%+v", it)
	}
}
