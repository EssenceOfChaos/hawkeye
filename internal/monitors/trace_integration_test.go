package monitors_test

import (
	"testing"

	"hawkeye/internal/checks"
	"hawkeye/internal/monitors"
)

const traceLink = "https://jaeger.example.com/trace/{trace_id}"

func TestTraceLinksAreSavedEditedAndCleared(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	ctx := t.Context()
	in := newIn("API")
	in.TraceContext, in.TraceURL = ptr(true), ptr("  "+traceLink+" ")
	m, err := svc.Create(ctx, org, in)
	if err != nil || m.TraceURL == nil || *m.TraceURL != traceLink {
		t.Fatalf("%v %+v", err, m.TraceURL)
	}
	// Absent: kept. Trace context can be turned off without losing the link.
	u, err := svc.Update(ctx, org, m.ID, monitors.UpdateInput{TraceContext: ptr(false)})
	if err != nil || u.TraceURL == nil || *u.TraceURL != traceLink {
		t.Fatalf("%v %+v", err, u.TraceURL)
	}
	// Null and "" both remove it.
	u, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{TraceURL: monitors.Nullable[string]{Set: true}})
	if err != nil || u.TraceURL != nil {
		t.Fatalf("%v %+v", err, u.TraceURL)
	}
	if _, err := svc.Update(ctx, org, m.ID, monitors.UpdateInput{TraceURL: monitors.Nullable[string]{Set: true, Value: ptr("https://x.example.com/")}}); err == nil {
		t.Fatal("a link without {trace_id} was saved")
	} else {
		fieldError(t, err, "trace_url")
	}
	u, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{TraceURL: monitors.Nullable[string]{Set: true, Value: ptr("")}})
	if err != nil || u.TraceURL != nil {
		t.Fatalf("%v %+v", err, u.TraceURL)
	}
}

func TestTraceLinksAreValidated(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	ctx := t.Context()
	for _, bad := range []string{"https://jaeger.example.com/", "javascript:{trace_id}", "https://u:p@jaeger.example.com/{trace_id}"} {
		in := newIn("API")
		in.TraceURL = &bad
		_, err := svc.Create(ctx, org, in)
		fieldError(t, err, "trace_url")
	}
	// Only website, API and multi-step monitors send trace context.
	_, err := svc.Create(ctx, org, monitors.CreateInput{Type: monitors.TypeHeartbeat, Name: "Nightly", TraceURL: ptr(traceLink)})
	fieldError(t, err, "trace_url")
	// A step's own traceparent header would be overwritten: refused, as on a website monitor.
	_, err = svc.Create(ctx, org, monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Flow", TraceContext: ptr(true),
		Steps: []monitors.StepInput{{Name: "Home", Method: "GET", URL: "https://api.example.com/", Headers: []checks.Header{{Name: "TraceParent", Value: "x"}}}}})
	fieldError(t, err, "trace_context")
	m, err := svc.Create(ctx, org, monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Flow", TraceContext: ptr(true), TraceURL: ptr(traceLink),
		Steps: []monitors.StepInput{{Name: "Home", Method: "GET", URL: "https://api.example.com/"}}})
	if err != nil || !m.TraceContext || m.TraceURL == nil {
		t.Fatalf("%v %+v", err, m)
	}
}
