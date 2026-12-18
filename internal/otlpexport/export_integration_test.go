package otlpexport

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/testutil"
	"hawkeye/internal/validation"
)

type env struct {
	pool  *pgxpool.Pool
	svc   *Service
	org   uuid.UUID
	mon   uuid.UUID
	count map[string]int
	mu    sync.Mutex
}

// newEnv makes an organization on plan with a monitor with trace context on, whose address has a query string.
func newEnv(t *testing.T, plan string) *env {
	t.Helper()
	pool := testutil.NewPool(t)
	e := &env{pool: pool, svc: NewService(pool, testutil.SecretBox()), count: map[string]int{}}
	ctx := t.Context()
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&e.org); err != nil {
		t.Fatal(err)
	}
	if plan != "free" {
		if _, err := pool.Exec(ctx, `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`, e.org, plan); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, trace_context)
		VALUES ($1, 'Shop', 'https://shop.example.com/cart?api_key=secret#top', 60, true) RETURNING id`, e.org).Scan(&e.mon); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) add(outcome string, n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.count[outcome] += n
}

// point stores the setting directly (Save allows only port 443; test servers listen elsewhere).
func (e *env) point(t *testing.T, endpoint string, enabled bool, headers map[string]string) {
	t.Helper()
	hs := []header{}
	for k, v := range headers {
		sealed, err := e.svc.box.Seal(v, sealContext(e.org))
		if err != nil {
			t.Fatal(err)
		}
		hs = append(hs, header{Name: k, Value: sealed})
	}
	raw, _ := json.Marshal(hs)
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO otlp_exports (organization_id, endpoint, headers, enabled) VALUES ($1, $2, $3, $4)
		ON CONFLICT (organization_id) DO UPDATE SET endpoint = $2, headers = $3, enabled = $4`, e.org, endpoint, raw, enabled); err != nil {
		t.Fatal(err)
	}
}

func (e *env) result() checks.Result {
	at := time.Now().UTC().Add(-time.Minute)
	code, ms := 200, 120
	return checks.Result{TraceID: strings.Repeat("a", 32), SpanID: strings.Repeat("b", 16), CheckedAt: at, FinishedAt: at.Add(150 * time.Millisecond),
		Success: true, StatusCode: &code, ResponseTimeMs: &ms, Timings: &checks.Timings{DNSMs: 5, ConnectMs: 10, TLSMs: 20, WaitMs: 85}}
}

func (e *env) queued(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM otlp_span_queue WHERE organization_id = $1`, e.org).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) job(srv *httptest.Server) *Job {
	return NewJob(e.pool, e.svc, noRedirects(srv.Client()), e.add, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestEnqueueFollowsPlanSettingAndMonitor(t *testing.T) {
	ctx := t.Context()
	free := newEnv(t, "free")
	free.point(t, "https://otlp.example.com/v1/traces", true, nil)
	if q, err := Enqueue(ctx, free.pool, free.mon, free.result()); err != nil || q != NotExported {
		t.Errorf("free plan: %v, %v", q, err)
	}

	e := newEnv(t, "pro")
	if q, err := Enqueue(ctx, e.pool, e.mon, e.result()); err != nil || q != NotExported {
		t.Errorf("no setting: %v, %v", q, err)
	}
	e.point(t, "https://otlp.example.com/v1/traces", false, nil)
	if q, _ := Enqueue(ctx, e.pool, e.mon, e.result()); q != NotExported {
		t.Errorf("turned off: %v", q)
	}
	e.point(t, "https://otlp.example.com/v1/traces", true, nil)
	if q, err := Enqueue(ctx, e.pool, e.mon, e.result()); err != nil || q != Added {
		t.Fatalf("set up: %v, %v", q, err)
	}
	noTrace := e.result()
	noTrace.TraceID = ""
	if q, _ := Enqueue(ctx, e.pool, e.mon, noTrace); q != NotExported {
		t.Errorf("no trace ID: %v", q)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE monitors SET trace_context = false WHERE id = $1`, e.mon); err != nil {
		t.Fatal(err)
	}
	if q, _ := Enqueue(ctx, e.pool, e.mon, e.result()); q != NotExported {
		t.Errorf("trace context off: %v", q)
	}

	// The queued check has the monitor's name and address, without the query string or fragment.
	var raw []byte
	if err := e.pool.QueryRow(ctx, `SELECT spans FROM otlp_span_queue WHERE organization_id = $1`, e.org).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var c check
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if c.MonitorName != "Shop" || c.URL != "https://shop.example.com/cart" || c.Method != "GET" || strings.Contains(string(raw), "secret") {
		t.Errorf("queued %s", raw)
	}
}

func TestEnqueueStopsAtTheCap(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "agency")
	e.point(t, "https://otlp.example.com/v1/traces", true, nil)
	if _, err := e.pool.Exec(ctx, `INSERT INTO otlp_span_queue (organization_id, spans) SELECT $1, '{}' FROM generate_series(1, $2)`, e.org, MaxQueuedPerOrg-1); err != nil {
		t.Fatal(err)
	}
	if q, err := Enqueue(ctx, e.pool, e.mon, e.result()); err != nil || q != Added {
		t.Fatalf("one below the cap: %v, %v", q, err)
	}
	if q, err := Enqueue(ctx, e.pool, e.mon, e.result()); err != nil || q != DroppedFull {
		t.Fatalf("at the cap: %v, %v", q, err)
	}
	if n := e.queued(t); n != MaxQueuedPerOrg {
		t.Errorf("%d queued", n)
	}
}

func TestSaveValidatesSealsAndKeepsValues(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "pro")
	val := func(s string) *string { return &s }

	_, err := e.svc.Save(ctx, e.org, Input{Endpoint: "http://otlp.example.com", Headers: []HeaderInput{
		{Name: "Content-Type", Value: val("x")}, {Name: "x-key"}, {Name: "bad name", Value: val("x")}, {Name: "a", Value: val("line\nbreak")},
	}})
	var ve *validation.Error
	if !errors.As(err, &ve) {
		t.Fatalf("got %v", err)
	}
	for _, f := range []string{"endpoint", "headers[0].name", "headers[1].value", "headers[2].name", "headers[3].value"} {
		if ve.Fields[f] == "" {
			t.Errorf("no error for %s: %v", f, ve.Fields)
		}
	}

	// The secret is long: the stored ciphertext is random, and a two-letter one turned up in it about one run in a hundred.
	const secret = "hny_7Qp2Lx9Wd4Zr8Tk3"
	st, err := e.svc.Save(ctx, e.org, Input{Endpoint: "https://otlp.example.com/otlp", Headers: []HeaderInput{{Name: "x-honeycomb-team", Value: val(" " + secret + " ")}}})
	if err != nil {
		t.Fatal(err)
	}
	if st.Endpoint != "https://otlp.example.com/otlp/v1/traces" || !st.Enabled || len(st.Headers) != 1 || !st.Headers[0].Set {
		t.Errorf("saved %+v", st)
	}
	var raw string
	if err := e.pool.QueryRow(ctx, `SELECT headers::text FROM otlp_exports WHERE organization_id = $1`, e.org).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, secret) {
		t.Errorf("header value stored in the clear: %s", raw)
	}

	// Saved again without the value: kept. A success is remembered until the endpoint changes.
	if _, err := e.pool.Exec(ctx, `UPDATE otlp_exports SET last_success_at = now() WHERE organization_id = $1`, e.org); err != nil {
		t.Fatal(err)
	}
	off := false
	st, err = e.svc.Save(ctx, e.org, Input{Endpoint: "https://otlp.example.com/otlp/", Headers: []HeaderInput{{Name: "x-honeycomb-team"}}, Enabled: &off})
	if err != nil || st.Enabled || st.LastSuccessAt == nil {
		t.Fatalf("kept: %+v, %v", st, err)
	}
	tgt, err := e.svc.load(ctx, e.pool, e.org)
	if err != nil || len(tgt.Headers) != 1 || tgt.Headers[0].Value != secret {
		t.Fatalf("opened %+v, %v", tgt, err)
	}

	// Same host, other path: the value is kept, the last outcome forgotten. Another host: the value must be entered again.
	st, err = e.svc.Save(ctx, e.org, Input{Endpoint: "https://otlp.example.com/other", Headers: []HeaderInput{{Name: "x-honeycomb-team"}}})
	if err != nil || st.LastSuccessAt != nil {
		t.Fatalf("new path: %+v, %v", st, err)
	}
	_, err = e.svc.Save(ctx, e.org, Input{Endpoint: "https://elsewhere.example.com", Headers: []HeaderInput{{Name: "x-honeycomb-team"}}})
	if !errors.As(err, &ve) || !strings.Contains(ve.Fields["headers[0].value"], "host changed") {
		t.Errorf("value reused on another host: %v", err)
	}
}

func TestSaveDropsQueuedSpansWhenTurnedOffOrMoved(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "pro")
	if _, err := e.svc.Save(ctx, e.org, Input{Endpoint: "https://otlp.example.com"}); err != nil {
		t.Fatal(err)
	}
	if q, _ := Enqueue(ctx, e.pool, e.mon, e.result()); q != Added {
		t.Fatal("not queued")
	}
	if _, err := e.svc.Save(ctx, e.org, Input{Endpoint: "https://otlp.example.com/v1/traces"}); err != nil {
		t.Fatal(err)
	}
	if n := e.queued(t); n != 1 {
		t.Errorf("unchanged setting dropped the queue (%d)", n)
	}
	if _, err := e.svc.Save(ctx, e.org, Input{Endpoint: "https://new.example.com"}); err != nil {
		t.Fatal(err)
	}
	if n := e.queued(t); n != 0 {
		t.Errorf("%d spans kept for the old endpoint", n)
	}
	if q, _ := Enqueue(ctx, e.pool, e.mon, e.result()); q != Added {
		t.Fatal("not queued")
	}
	if err := e.svc.Delete(ctx, e.org); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Get(ctx, e.org); !errors.Is(err, ErrNotSet) || e.queued(t) != 0 {
		t.Errorf("after delete: %v, %d queued", err, e.queued(t))
	}
}

// collector is a test OTLP endpoint answering with status.
type collector struct {
	mu       sync.Mutex
	status   int
	requests []exportRequest
	auth     []string
}

func (c *collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var body exportRequest
	_ = json.NewDecoder(r.Body).Decode(&body)
	c.requests, c.auth = append(c.requests, body), append(c.auth, r.Header.Get("Authorization"))
	w.WriteHeader(c.status)
}

func TestJobSendsBatchesAndRecordsSuccess(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "pro")
	col := &collector{status: 200}
	srv := httptest.NewServer(col)
	defer srv.Close()
	e.point(t, srv.URL+"/v1/traces", true, map[string]string{"Authorization": "Bearer k"})
	for range BatchSize + 5 {
		if q, err := Enqueue(ctx, e.pool, e.mon, e.result()); err != nil || q != Added {
			t.Fatalf("%v, %v", q, err)
		}
	}
	j := e.job(srv)
	for range 2 {
		if did, err := j.RunOne(ctx); err != nil || !did {
			t.Fatalf("%v, %v", did, err)
		}
	}
	if did, err := j.RunOne(ctx); err != nil || did {
		t.Fatalf("a third batch: %v, %v", did, err)
	}
	if len(col.requests) != 2 || col.auth[0] != "Bearer k" {
		t.Fatalf("%d requests, auth %v", len(col.requests), col.auth)
	}
	// 6 spans per check: the check, its request and four phases (DNS, connect, TLS, server wait).
	if n := len(col.requests[0].ResourceSpans[0].ScopeSpans[0].Spans); n != BatchSize*6 {
		t.Errorf("first batch: %d spans", n)
	}
	if e.queued(t) != 0 || e.count["sent"] != BatchSize+5 {
		t.Errorf("%d left, counted %v", e.queued(t), e.count)
	}
	st, err := e.svc.Get(ctx, e.org)
	if err != nil || st.LastSuccessAt == nil || st.LastError != nil {
		t.Errorf("setting after success: %+v, %v", st, err)
	}
}

func TestJobRetriesThenGivesUp(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "pro")
	col := &collector{status: 503}
	srv := httptest.NewServer(col)
	defer srv.Close()
	e.point(t, srv.URL+"/v1/traces", true, nil)
	if q, _ := Enqueue(ctx, e.pool, e.mon, e.result()); q != Added {
		t.Fatal("not queued")
	}
	j := e.job(srv)
	for attempt := 1; attempt <= MaxAttempts; attempt++ {
		if did, err := j.RunOne(ctx); err != nil || !did {
			t.Fatalf("attempt %d: %v, %v", attempt, did, err)
		}
		if attempt < MaxAttempts {
			var wait time.Duration
			if err := e.pool.QueryRow(ctx, `SELECT next_attempt_at - now() FROM otlp_span_queue WHERE organization_id = $1`, e.org).Scan(&wait); err != nil {
				t.Fatal(err)
			}
			if want := 10 * time.Second << (attempt - 1); wait < want-2*time.Second || wait > want {
				t.Errorf("attempt %d: next in %s, want about %s", attempt, wait, want)
			}
			if _, err := e.pool.Exec(ctx, `UPDATE otlp_span_queue SET next_attempt_at = now()`); err != nil { // skip the wait
				t.Fatal(err)
			}
		}
	}
	if e.queued(t) != 0 || e.count["retried"] != MaxAttempts-1 || e.count["dropped"] != 1 || len(col.requests) != MaxAttempts {
		t.Errorf("%d left, counted %v, %d requests", e.queued(t), e.count, len(col.requests))
	}
	st, _ := e.svc.Get(ctx, e.org)
	if st.LastError == nil || *st.LastError != "the endpoint answered HTTP 503" {
		t.Errorf("last error %v", st.LastError)
	}
}

func TestJobDropsWhatTheEndpointRefuses(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "pro")
	col := &collector{status: 401}
	srv := httptest.NewServer(col)
	defer srv.Close()
	e.point(t, srv.URL+"/v1/traces", true, nil)
	_, _ = Enqueue(ctx, e.pool, e.mon, e.result())
	if _, err := e.job(srv).RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	if e.queued(t) != 0 || e.count["dropped"] != 1 {
		t.Errorf("%d left, counted %v", e.queued(t), e.count)
	}
}

func TestJobDropsWithoutSendingWhenThePlanNoLongerIncludesIt(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "pro")
	col := &collector{status: 200}
	srv := httptest.NewServer(col)
	defer srv.Close()
	e.point(t, srv.URL+"/v1/traces", true, nil)
	_, _ = Enqueue(ctx, e.pool, e.mon, e.result())
	if _, err := e.pool.Exec(ctx, `UPDATE subscriptions SET status = 'canceled' WHERE organization_id = $1`, e.org); err != nil {
		t.Fatal(err)
	}
	if _, err := e.job(srv).RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	if len(col.requests) != 0 || e.queued(t) != 0 || e.count["dropped_off"] != 1 {
		t.Errorf("%d requests, %d left, counted %v", len(col.requests), e.queued(t), e.count)
	}
}

func TestJobExpiresOldSpans(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "pro")
	col := &collector{status: 200}
	srv := httptest.NewServer(col)
	defer srv.Close()
	e.point(t, srv.URL+"/v1/traces", true, nil)
	_, _ = Enqueue(ctx, e.pool, e.mon, e.result())
	if _, err := e.pool.Exec(ctx, `UPDATE otlp_span_queue SET created_at = now() - interval '61 minutes'`); err != nil {
		t.Fatal(err)
	}
	if did, err := e.job(srv).RunOne(ctx); err != nil || did {
		t.Fatalf("%v, %v", did, err)
	}
	if len(col.requests) != 0 || e.queued(t) != 0 || e.count["expired"] != 1 {
		t.Errorf("%d requests, %d left, counted %v", len(col.requests), e.queued(t), e.count)
	}
}

func TestTestSpanRecordsTheOutcome(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t, "pro")
	if _, err := e.svc.Test(ctx, http.DefaultClient, e.org); !errors.Is(err, ErrNotSet) {
		t.Errorf("no setting: %v", err)
	}
	col := &collector{status: 403}
	srv := httptest.NewServer(col)
	defer srv.Close()
	e.point(t, srv.URL+"/v1/traces", true, nil)
	o, err := e.svc.Test(ctx, noRedirects(srv.Client()), e.org)
	if err != nil || o.OK || o.Status != 403 {
		t.Fatalf("%+v, %v", o, err)
	}
	if spans := col.requests[0].ResourceSpans[0].ScopeSpans[0].Spans; len(spans) != 1 || spans[0].Name != "HawkEye test span" {
		t.Errorf("sent %+v", spans)
	}
	st, _ := e.svc.Get(ctx, e.org)
	if st.LastError == nil || *st.LastError != "the endpoint answered HTTP 403" {
		t.Errorf("last error %v", st.LastError)
	}
}
