package otlpexport

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"strconv"
	"time"

	"hawkeye/internal/checks"
)

// check is one traced check as queued: what its spans are built from. It holds no response content, header values, query strings or workflow
// values (workflow steps arrive already redacted).
type check struct {
	TraceID       string    `json:"trace_id"`
	MonitorID     string    `json:"monitor_id"`
	Region        string    `json:"region,omitempty"`
	CheckedAt     time.Time `json:"checked_at"`
	FinishedAt    time.Time `json:"finished_at"`
	Success       bool      `json:"success"`
	Recheck       bool      `json:"recheck,omitempty"`
	ErrorCategory string    `json:"error_category,omitempty"`
	ErrorSummary  string    `json:"error_summary,omitempty"`
	Requests      []request `json:"requests"`
	Workflow      bool      `json:"workflow,omitempty"`
	MonitorName   string    `json:"monitor_name,omitempty"` // filled in when queued
	Method        string    `json:"method,omitempty"`       // a single check's, filled in when queued
	URL           string    `json:"url,omitempty"`          // a single check's monitored address, filled in when queued (query dropped when sent)
}

// request is one HTTP request of a check: a single check has one, a workflow run one per step that ran.
type request struct {
	SpanID     string          `json:"span_id"`
	Name       string          `json:"name,omitempty"` // a workflow step's name
	Method     string          `json:"method,omitempty"`
	Host       string          `json:"host,omitempty"`
	Path       string          `json:"path,omitempty"`
	Start      time.Time       `json:"start"`
	Millis     *int            `json:"ms,omitempty"` // until response headers
	StatusCode *int            `json:"status_code,omitempty"`
	Timings    *checks.Timings `json:"timings,omitempty"`
	Success    bool            `json:"success"`
	Error      string          `json:"error,omitempty"`
}

// fromResult is what a result queues, or false when it has nothing to export (no trace context).
func fromResult(monitorID string, r checks.Result) (check, bool) {
	if r.TraceID == "" {
		return check{}, false
	}
	c := check{TraceID: r.TraceID, MonitorID: monitorID, Region: r.Region, CheckedAt: r.CheckedAt, FinishedAt: r.FinishedAt, Success: r.Success,
		Recheck: r.Recheck, ErrorCategory: r.ErrorCategory, ErrorSummary: r.ErrorSummary, Requests: []request{}}
	if len(r.Steps) > 0 {
		c.Workflow = true
		for _, st := range r.Steps {
			if st.SpanID == "" {
				continue // never sent: it failed before its request (a missing value)
			}
			c.Requests = append(c.Requests, request{SpanID: st.SpanID, Name: st.Name, Method: st.Method, Host: st.Host, Path: st.Path, Start: st.StartedAt,
				Millis: st.ResponseTimeMs, StatusCode: st.StatusCode, Timings: st.Timings, Success: st.Success, Error: st.ErrorSummary})
		}
		return c, true
	}
	if r.SpanID == "" {
		return check{}, false
	}
	c.Requests = append(c.Requests, request{SpanID: r.SpanID, Start: r.CheckedAt, Millis: r.ResponseTimeMs, StatusCode: r.StatusCode, Timings: r.Timings,
		Success: r.Success, Error: r.ErrorSummary})
	return c, true
}

// OTLP/HTTP JSON (https://opentelemetry.io/docs/specs/otlp/#json-protobuf-encoding): trace and span IDs as hex, times and 64-bit integers as
// strings.
type exportRequest struct {
	ResourceSpans []resourceSpans `json:"resourceSpans"`
}

type resourceSpans struct {
	Resource   resource     `json:"resource"`
	ScopeSpans []scopeSpans `json:"scopeSpans"`
}

type resource struct {
	Attributes []attr `json:"attributes"`
}

type scopeSpans struct {
	Scope scope  `json:"scope"`
	Spans []span `json:"spans"`
}

type scope struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

type span struct {
	TraceID           string  `json:"traceId"`
	SpanID            string  `json:"spanId"`
	ParentSpanID      string  `json:"parentSpanId,omitempty"`
	Name              string  `json:"name"`
	Kind              int     `json:"kind"`
	StartTimeUnixNano string  `json:"startTimeUnixNano"`
	EndTimeUnixNano   string  `json:"endTimeUnixNano"`
	Attributes        []attr  `json:"attributes,omitempty"`
	Status            *status `json:"status,omitempty"`
}

type attr struct {
	Key   string    `json:"key"`
	Value attrValue `json:"value"`
}

type attrValue struct {
	StringValue *string `json:"stringValue,omitempty"`
	IntValue    *string `json:"intValue,omitempty"`
	BoolValue   *bool   `json:"boolValue,omitempty"`
}

type status struct {
	Code    int    `json:"code"` // 1 ok, 2 error
	Message string `json:"message,omitempty"`
}

const (
	kindInternal = 1
	kindClient   = 3
	statusOK     = 1
	statusError  = 2
	// ServiceName is the service HawkEye's spans belong to in the customer's tracing.
	ServiceName = "hawkeye"
)

func str(k, v string) attr { return attr{Key: k, Value: attrValue{StringValue: &v}} }
func integer(k string, v int) attr {
	s := strconv.Itoa(v)
	return attr{Key: k, Value: attrValue{IntValue: &s}}
}
func boolean(k string, v bool) attr { return attr{Key: k, Value: attrValue{BoolValue: &v}} }
func nanos(t time.Time) string      { return strconv.FormatInt(t.UnixNano(), 10) }

// newSpanID is 8 random bytes as hex. crypto/rand never fails on supported platforms.
func newSpanID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// build turns queued checks into one export request. The root span of each check has no parent; its requests hang under it, and under each
// request the phases of checks.Timings, laid end to end from the request's start (each phase is summed over redirects, so with redirects
// their placement is approximate).
func build(checksIn []check) exportRequest {
	var spans []span
	for _, c := range checksIn {
		spans = append(spans, checkSpans(c)...)
	}
	return exportRequest{ResourceSpans: []resourceSpans{{
		Resource:   resource{Attributes: []attr{str("service.name", ServiceName)}},
		ScopeSpans: []scopeSpans{{Scope: scope{Name: "hawkeye.observer/checks", Version: "1"}, Spans: spans}},
	}}}
}

func checkSpans(c check) []span {
	root := newSpanID()
	location := c.Region
	if location == "" {
		location = "primary"
	}
	end := c.FinishedAt
	if end.Before(c.CheckedAt) {
		end = c.CheckedAt
	}
	name := "HawkEye check"
	if c.Workflow {
		name = "HawkEye multi-step check"
	}
	if c.MonitorName != "" {
		name += ": " + c.MonitorName
	}
	attrs := []attr{str("hawkeye.monitor.id", c.MonitorID), str("hawkeye.location", location), str("hawkeye.check.result", result(c.Success))}
	if c.MonitorName != "" {
		attrs = append(attrs, str("hawkeye.monitor.name", c.MonitorName))
	}
	if c.Recheck {
		attrs = append(attrs, boolean("hawkeye.check.recheck", true))
	}
	st := &status{Code: statusOK}
	if !c.Success {
		attrs = append(attrs, str("error.type", c.ErrorCategory))
		st = &status{Code: statusError, Message: c.ErrorSummary}
	}
	out := []span{{TraceID: c.TraceID, SpanID: root, Name: name, Kind: kindInternal, StartTimeUnixNano: nanos(c.CheckedAt), EndTimeUnixNano: nanos(end),
		Attributes: attrs, Status: st}}

	for _, r := range c.Requests {
		method, host, path := r.Method, r.Host, r.Path
		if !c.Workflow {
			method = c.Method
			if u, err := url.Parse(c.URL); err == nil {
				host, path = u.Hostname(), u.EscapedPath()
			}
		}
		if method == "" {
			method = "GET"
		}
		if path == "" {
			path = "/"
		}
		reqEnd := end
		if r.Millis != nil {
			reqEnd = r.Start.Add(time.Duration(*r.Millis) * time.Millisecond)
		}
		if reqEnd.Before(r.Start) {
			reqEnd = r.Start
		}
		rname := method + " " + host + path
		ra := []attr{str("http.request.method", method), str("server.address", host), str("url.path", path)}
		if r.Name != "" {
			ra = append(ra, str("hawkeye.step.name", r.Name))
		}
		if r.StatusCode != nil {
			ra = append(ra, integer("http.response.status_code", *r.StatusCode))
		}
		rst := &status{Code: statusOK}
		if !r.Success {
			rst = &status{Code: statusError, Message: r.Error}
		}
		out = append(out, span{TraceID: c.TraceID, SpanID: r.SpanID, ParentSpanID: root, Name: rname, Kind: kindClient,
			StartTimeUnixNano: nanos(r.Start), EndTimeUnixNano: nanos(reqEnd), Attributes: ra, Status: rst})

		if t := r.Timings; t != nil {
			at := r.Start
			for _, ph := range []struct {
				name string
				ms   int
			}{{"DNS lookup", t.DNSMs}, {"connect", t.ConnectMs}, {"TLS handshake", t.TLSMs}, {"server wait", t.WaitMs}} {
				if ph.ms <= 0 && ph.name != "server wait" {
					continue
				}
				pe := at.Add(time.Duration(ph.ms) * time.Millisecond)
				out = append(out, span{TraceID: c.TraceID, SpanID: newSpanID(), ParentSpanID: r.SpanID, Name: ph.name, Kind: kindInternal,
					StartTimeUnixNano: nanos(at), EndTimeUnixNano: nanos(pe)})
				at = pe
			}
		}
	}
	return out
}

func result(ok bool) string {
	if ok {
		return "success"
	}
	return "failure"
}
