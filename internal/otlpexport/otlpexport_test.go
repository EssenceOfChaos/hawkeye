package otlpexport

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/checks"
)

func TestNormalizeEndpoint(t *testing.T) {
	good := map[string]string{
		"https://otlp.example.com":                         "https://otlp.example.com/v1/traces",
		"https://OTLP.example.com/":                        "https://otlp.example.com/v1/traces",
		"https://otlp.example.com:443/otlp":                "https://otlp.example.com/otlp/v1/traces",
		"  https://api.honeycomb.io/v1/traces ":            "https://api.honeycomb.io/v1/traces",
		"https://otlp-gateway.grafana.net/otlp/v1/traces/": "https://otlp-gateway.grafana.net/otlp/v1/traces",
	}
	for in, want := range good {
		got, err := NormalizeEndpoint(in)
		if err != nil || got != want {
			t.Errorf("NormalizeEndpoint(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "http://otlp.example.com", "otlp.example.com", "https://", "https://otlp.example.com:4318",
		"https://user:pass@otlp.example.com", "https://otlp.example.com/?key=1", "https://otlp.example.com/#x", "https://" + strings.Repeat("a", 500) + ".com"} {
		if got, err := NormalizeEndpoint(bad); err == nil {
			t.Errorf("NormalizeEndpoint(%q) = %q, want an error", bad, got)
		}
	}
}

func TestValidName(t *testing.T) {
	for _, ok := range []string{"Authorization", "x-honeycomb-team", "DD-API-KEY"} {
		if !validName(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "Bad Name", "x:y", "naïve", "a\nb"} {
		if validName(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestClean(t *testing.T) {
	if got := clean("  bad\n\ttoken \x00\x1b[31m "); got != "bad token [31m" {
		t.Errorf("got %q", got)
	}
	long := clean(strings.Repeat("é", 300))
	if r := []rune(long); len(r) != maxErrorLen || !strings.HasSuffix(long, "…") {
		t.Errorf("long answer kept as %d runes: %q", len(r), long)
	}
}

func intp(n int) *int { return &n }

func TestFromResultSingleCheck(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	r := checks.Result{TraceID: strings.Repeat("a", 32), SpanID: strings.Repeat("b", 16), CheckedAt: at, FinishedAt: at.Add(300 * time.Millisecond),
		Success: true, StatusCode: intp(200), ResponseTimeMs: intp(250), Timings: &checks.Timings{DNSMs: 10, ConnectMs: 20, TLSMs: 30, WaitMs: 190}}
	c, ok := fromResult("m1", r)
	if !ok || len(c.Requests) != 1 || c.Requests[0].SpanID != r.SpanID {
		t.Fatalf("got %+v, %v", c, ok)
	}
	if _, ok := fromResult("m1", checks.Result{CheckedAt: at}); ok {
		t.Error("a check without trace context was exported")
	}
	if _, ok := fromResult("m1", checks.Result{TraceID: r.TraceID, CheckedAt: at}); ok {
		t.Error("a check whose request was never sent (no span ID) was exported")
	}
}

func TestBuildSpans(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	trace := strings.Repeat("a", 32)
	single := check{TraceID: trace, MonitorID: "m1", CheckedAt: at, FinishedAt: at.Add(300 * time.Millisecond), Success: false,
		ErrorCategory: "http_status", ErrorSummary: "HTTP 503", MonitorName: "Shop", Method: "POST", URL: "https://shop.example.com/api/cart",
		Requests: []request{{SpanID: strings.Repeat("b", 16), Start: at, Millis: intp(250), StatusCode: intp(503), Success: false, Error: "HTTP 503",
			Timings: &checks.Timings{DNSMs: 10, ConnectMs: 20, TLSMs: 0, WaitMs: 220}}}}
	flow := check{TraceID: strings.Repeat("c", 32), MonitorID: "m2", Region: "eu", CheckedAt: at, FinishedAt: at.Add(time.Second), Success: true,
		Workflow: true, Requests: []request{
			{SpanID: strings.Repeat("d", 16), Name: "Sign in", Method: "POST", Host: "api.example.com", Path: "/login", Start: at, Millis: intp(100), Success: true},
			{SpanID: strings.Repeat("e", 16), Name: "Orders", Method: "GET", Host: "api.example.com", Path: "/orders", Start: at.Add(200 * time.Millisecond), Success: true},
		}}
	req := build([]check{single, flow})
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"stringValue":"hawkeye"`) || !strings.Contains(string(raw), `"startTimeUnixNano":"`) {
		t.Errorf("not OTLP JSON: %s", raw)
	}
	spans := req.ResourceSpans[0].ScopeSpans[0].Spans
	// single: root, request, DNS, connect, server wait (no TLS: 0 ms); flow: root and two requests.
	if len(spans) != 8 {
		t.Fatalf("got %d spans: %+v", len(spans), spans)
	}
	root, client := spans[0], spans[1]
	if root.Name != "HawkEye check: Shop" || root.ParentSpanID != "" || root.Status.Code != statusError || root.Kind != kindInternal {
		t.Errorf("root: %+v", root)
	}
	if client.Name != "POST shop.example.com/api/cart" || client.SpanID != strings.Repeat("b", 16) || client.ParentSpanID != root.SpanID || client.Kind != kindClient {
		t.Errorf("request: %+v", client)
	}
	if client.EndTimeUnixNano != nanos(at.Add(250*time.Millisecond)) {
		t.Errorf("request ends at %s", client.EndTimeUnixNano)
	}
	var names []string
	for _, s := range spans[2:5] {
		if s.ParentSpanID != client.SpanID {
			t.Errorf("phase %q is not under the request", s.Name)
		}
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "DNS lookup,connect,server wait" {
		t.Errorf("phases: %v", names)
	}
	if spans[4].StartTimeUnixNano != nanos(at.Add(30*time.Millisecond)) || spans[4].EndTimeUnixNano != nanos(at.Add(250*time.Millisecond)) {
		t.Errorf("server wait placed at %s–%s", spans[4].StartTimeUnixNano, spans[4].EndTimeUnixNano)
	}
	if spans[5].Name != "HawkEye multi-step check" || spans[6].Name != "POST api.example.com/login" || spans[7].Name != "GET api.example.com/orders" {
		t.Errorf("workflow spans: %q, %q, %q", spans[5].Name, spans[6].Name, spans[7].Name)
	}
	for _, a := range spans[5].Attributes {
		if a.Key == "hawkeye.location" && *a.Value.StringValue != "eu" {
			t.Errorf("location %q", *a.Value.StringValue)
		}
	}
	// A request without its time ends with the check.
	if spans[7].EndTimeUnixNano != nanos(at.Add(time.Second)) {
		t.Errorf("unmeasured step ends at %s", spans[7].EndTimeUnixNano)
	}
}

func TestSendOutcomes(t *testing.T) {
	cases := []struct {
		status     int
		retryAfter string
		body       string
		ok, retry  bool
		wait       time.Duration
		msg        string
	}{
		{status: 200, ok: true},
		{status: 202, ok: true},
		{status: 429, retryAfter: "30", retry: true, wait: 30 * time.Second, msg: "the endpoint answered HTTP 429"},
		{status: 503, retry: true, msg: "the endpoint answered HTTP 503: down for maintenance", body: "down for\nmaintenance"},
		{status: 401, body: `{"error":"bad token"}`, msg: `the endpoint answered HTTP 401: {"error":"bad token"}`},
		{status: 400, msg: "the endpoint answered HTTP 400"},
		{status: 302, msg: "the endpoint answered HTTP 302, a redirect; enter the address it redirects to"},
	}
	for _, c := range cases {
		var got *http.Request
		var body []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, body = r, must(io.ReadAll(r.Body))
			if c.retryAfter != "" {
				w.Header().Set("Retry-After", c.retryAfter)
			}
			if c.status == 302 {
				w.Header().Set("Location", "https://elsewhere.example.com/")
			}
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.body)
		}))
		tgt := target{Endpoint: srv.URL + "/v1/traces", Headers: []Header{{Name: "Authorization", Value: "Bearer k"}}, Enabled: true}
		o := send(context.Background(), noRedirects(srv.Client()), tgt, build(nil))
		srv.Close()
		if o.OK != c.ok || o.Retry != c.retry || o.RetryAfter != c.wait || o.Status != c.status || o.Message != c.msg {
			t.Errorf("HTTP %d: got %+v", c.status, o)
		}
		if got.Method != http.MethodPost || got.URL.Path != "/v1/traces" || got.Header.Get("Content-Type") != "application/json" ||
			got.Header.Get("Authorization") != "Bearer k" || got.Header.Get("User-Agent") != userAgent || !json.Valid(body) {
			t.Errorf("HTTP %d: request %s %s %v %s", c.status, got.Method, got.URL, got.Header, body)
		}
	}
}

func TestSendUnreachableIsRetried(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	o := send(context.Background(), noRedirects(&http.Client{}), target{Endpoint: url}, build(nil))
	if o.OK || !o.Retry || o.Status != 0 || o.Message != "the endpoint could not be reached" {
		t.Errorf("got %+v", o)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
