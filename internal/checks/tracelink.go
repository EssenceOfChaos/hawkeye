package checks

import (
	"errors"
	"net/url"
	"strings"
)

// TraceIDPlaceholder is where a trace link template puts the check's trace ID.
const TraceIDPlaceholder = "{trace_id}"

// MaxTraceURLLen bounds a monitor's trace link template.
const MaxTraceURLLen = 500

// ValidateTraceURL checks a trace link template, such as https://jaeger.example.com/trace/{trace_id}: an http or https address with a host and
// no user name or password, that contains {trace_id}. HawkEye never fetches it; it is only shown as a link.
func ValidateTraceURL(s string) error {
	if len(s) > MaxTraceURLLen {
		return errors.New("must be at most 500 characters")
	}
	if !strings.Contains(s, TraceIDPlaceholder) {
		return errors.New("must contain {trace_id}, where the trace ID goes")
	}
	u, err := url.Parse(TraceLink(s, "0af7651916cd43dd8448eb211c80319c"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("must be an http or https address, such as https://jaeger.example.com/trace/{trace_id}")
	}
	if u.User != nil {
		return errors.New("can't include a user name or password")
	}
	return nil
}

// TraceLink fills a trace link template with a trace ID. Either empty gives "".
func TraceLink(template, traceID string) string {
	if template == "" || traceID == "" {
		return ""
	}
	return strings.ReplaceAll(template, TraceIDPlaceholder, traceID)
}
