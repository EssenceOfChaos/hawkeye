package checkspec_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"hawkeye/internal/checks"
	"hawkeye/internal/checkspec"
)

// A Spec travels to private location agents as JSON: every setting a check uses, credentials included, must arrive unchanged, or an agent
// would run a different check than HawkEye's own workers.
func TestASpecSurvivesJSON(t *testing.T) {
	target := checks.Target{
		URL: "https://intranet.example/health", Method: "POST", ExpectedStatus: checks.StatusCodes{"2xx", "418"}, Timeout: 7 * time.Second,
		Headers: []checks.Header{{Name: "X-Env", Value: "prod"}}, Body: `{"ping":true}`,
		Auth:       checks.Auth{Type: "header", HeaderName: "X-Api-Key", Secret: "s3cret"},
		Assertions: []checks.Assertion{{Type: "json", Path: "status", Operator: "equals", Value: "ok", IgnoreCase: true}},
		UserAgent:  "ua", TraceContext: true, CaptureBody: true,
	}
	specs := []checkspec.Spec{
		{Kind: checkspec.KindHTTP, HTTP: &target},
		{Kind: checkspec.KindWorkflow, Workflow: &checks.Workflow{
			Steps:   []checks.Step{{Name: "login", Target: target, Extractions: []checks.Extraction{{Name: "token", From: "json", Path: "token"}}}},
			Secrets: map[string]string{"password": "hunter2"}, Cookies: true, CaptureBody: true, TraceContext: true,
		}},
		{Kind: checkspec.KindTCP, TCP: &checks.TCPTarget{Host: "db.internal", Port: 5432, Timeout: 3 * time.Second, MaxSharedAge: 5 * time.Second}},
		{Kind: checkspec.KindDNS, DNS: &checks.DNSTarget{Host: "intranet.example", RecordType: checks.RecordA, Expected: "10.0.0.5", Timeout: 2 * time.Second}},
	}
	for _, s := range specs {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var back checkspec.Spec
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(s, back) {
			t.Errorf("%s spec changed in JSON:\n sent %+v\n got  %+v", s.Kind, s, back)
		}
	}
}
