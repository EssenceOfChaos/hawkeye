package checks

import (
	"strings"
	"testing"
)

func TestValidateTraceURL(t *testing.T) {
	good := []string{
		"https://jaeger.example.com/trace/{trace_id}",
		"http://localhost:16686/trace/{trace_id}",
		"https://grafana.example.com/explore?left={\"queries\":[{\"query\":\"{trace_id}\"}]}",
	}
	for _, s := range good {
		if err := ValidateTraceURL(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	bad := map[string]string{
		"https://jaeger.example.com/trace/":                                     "{trace_id}",
		"javascript:alert(1)//{trace_id}":                                       "http or https",
		"ftp://example.com/{trace_id}":                                          "http or https",
		"https:///trace/{trace_id}":                                             "http or https",
		"/trace/{trace_id}":                                                     "http or https",
		"https://user:pass@jaeger.example.com/{trace_id}":                       "user name",
		"https://jaeger.example.com/" + strings.Repeat("a", 500) + "{trace_id}": "500",
	}
	for s, want := range bad {
		err := ValidateTraceURL(s)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error mentioning %q", s, err, want)
		}
	}
}

func TestTraceLink(t *testing.T) {
	if got := TraceLink("https://j.example.com/trace/{trace_id}?x={trace_id}", "abc"); got != "https://j.example.com/trace/abc?x=abc" {
		t.Errorf("got %q", got)
	}
	if TraceLink("", "abc") != "" || TraceLink("https://j.example.com/{trace_id}", "") != "" {
		t.Error("an empty template or trace ID should give no link")
	}
}
