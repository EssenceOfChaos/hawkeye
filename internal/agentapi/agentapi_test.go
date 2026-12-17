package agentapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"hawkeye/internal/agentproto"
	"hawkeye/internal/checks"
)

func TestTooOld(t *testing.T) {
	for v, want := range map[string]bool{
		"1.0": false, "1.0.0": false, "v1.0.3": false, "1.12.0": false, "2.0.0-rc1": false,
		"": true, "0.9.9": true, "1": true, "a.b": true, "1.x": true, "-1.0": true, "1234567.0": true,
	} {
		if got := tooOld(v); got != want {
			t.Errorf("tooOld(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestSanitize(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	ok := func() checks.Result {
		return checks.Result{CheckedAt: now.Add(-2 * time.Second), FinishedAt: now.Add(-time.Second), Success: true, FailedStep: -1}
	}

	for name, mutate := range map[string]func(*checks.Result){
		"no time":             func(r *checks.Result) { r.CheckedAt = time.Time{} },
		"finished before":     func(r *checks.Result) { r.FinishedAt = r.CheckedAt.Add(-time.Second) },
		"long ago":            func(r *checks.Result) { r.CheckedAt, r.FinishedAt = now.Add(-time.Hour), now.Add(-time.Hour) },
		"in the future":       func(r *checks.Result) { r.CheckedAt, r.FinishedAt = now.Add(time.Hour), now.Add(time.Hour) },
		"unknown category":    func(r *checks.Result) { r.Success, r.ErrorCategory = false, "made_up" },
		"success with reason": func(r *checks.Result) { r.ErrorCategory = checks.CatTimeout },
		"too many steps":      func(r *checks.Result) { r.Steps = make([]checks.StepOutcome, 11) },
		"bad step category":   func(r *checks.Result) { r.Steps = []checks.StepOutcome{{ErrorCategory: "made_up"}} },
	} {
		r := ok()
		mutate(&r)
		if _, good := sanitize(r, now); good {
			t.Errorf("%s: accepted", name)
		}
	}

	bad, huge, ms := 42, 700000, -5
	r := ok()
	r.StatusCode, r.ResponseTimeMs = &bad, &huge
	r.ErrorSummary = strings.Repeat("é", 400)
	r.TraceID, r.SpanID = "NOT-A-TRACE", "0123456789abcdef"
	far := now.AddDate(100, 0, 0)
	r.CertExpiresAt = &far
	r.DNSAnswers = make([]string, 60)
	r.Timings = &checks.Timings{DNSMs: -3, ConnectMs: 1 << 20}
	r.Facts = &checks.ResponseFacts{StatusCode: 1000, Headers: make([]checks.Header, 30)}
	r.Steps = []checks.StepOutcome{{Name: strings.Repeat("n", 300), ResponseTimeMs: &ms, SpanID: "zz"}}
	r.FailedStep = 4
	got, good := sanitize(r, now)
	if !good {
		t.Fatal("rejected a fixable result")
	}
	if got.StatusCode != nil || got.ResponseTimeMs != nil || len(got.ErrorSummary) > 500 || !utf8.ValidString(got.ErrorSummary) {
		t.Errorf("status %v, time %v, summary %d bytes", got.StatusCode, got.ResponseTimeMs, len(got.ErrorSummary))
	}
	if got.TraceID != "" || got.SpanID != "0123456789abcdef" || got.CertExpiresAt != nil || len(got.DNSAnswers) != 50 {
		t.Errorf("trace %q, span %q, cert %v, %d answers", got.TraceID, got.SpanID, got.CertExpiresAt, len(got.DNSAnswers))
	}
	if got.Timings.DNSMs != 0 || got.Timings.ConnectMs != 32767 || got.Facts.StatusCode != 0 || len(got.Facts.Headers) != 20 {
		t.Errorf("timings %+v, facts status %d with %d headers", got.Timings, got.Facts.StatusCode, len(got.Facts.Headers))
	}
	if st := got.Steps[0]; len(st.Name) != 100 || st.ResponseTimeMs != nil || st.SpanID != "" || got.FailedStep != -1 {
		t.Errorf("step %+v, failed step %d", st, got.FailedStep)
	}
}

// What a workflow's steps keep out of JSON elsewhere reaches the server, so failure snapshots and trace export work for private locations too.
func TestStepDetailsSurviveTheTrip(t *testing.T) {
	started := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	res := checks.Result{Success: false, ErrorCategory: checks.CatHTTPStatus, Steps: []checks.StepOutcome{
		{Name: "login", Success: true, Method: "POST", Host: "api.internal", Path: "/login", SpanID: "00f067aa0ba902b7", StartedAt: started},
		{Name: "orders", ErrorCategory: checks.CatHTTPStatus, Facts: &checks.ResponseFacts{StatusCode: 503, SizeBytes: -1}},
	}}
	b, err := json.Marshal(agentproto.Wrap(res))
	if err != nil {
		t.Fatal(err)
	}
	var back agentproto.Result
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	got := back.Unwrap()
	if s := got.Steps[0]; s.Method != "POST" || s.Host != "api.internal" || s.Path != "/login" || s.SpanID != "00f067aa0ba902b7" || !s.StartedAt.Equal(started) {
		t.Errorf("first step %+v", s)
	}
	if f := got.Steps[1].Facts; f == nil || f.StatusCode != 503 {
		t.Errorf("second step's facts %+v", f)
	}
}
