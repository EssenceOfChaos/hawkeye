package worker_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"hawkeye/internal/checks"
	"hawkeye/internal/domains"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/testutil"
)

// A GraphQL monitor saved through the monitors service is sent as the GraphQL-over-HTTP spec asks (a JSON POST with query, operationName and
// variables), and the default check catches what a status check misses: a resolver that fails with HTTP 200 and an errors list. A server that
// answers "errors": null, or with the spec's application/graphql-response+json type, still counts as up (docs/plan-graphql.md).
func TestAGraphQLMonitorCatchesErrorsSentWithStatus200(t *testing.T) {
	e := newEnv(t)
	var answer atomic.Value
	answer.Store(`{"data":{"status":"ok"}}`)
	type request struct {
		Query         string          `json:"query"`
		OperationName string          `json:"operationName"`
		Variables     json.RawMessage `json:"variables"`
	}
	got := make(chan request, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req request
		b, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || json.Unmarshal(b, &req) != nil {
			http.Error(w, `{"errors":[{"message":"not a GraphQL request"}]}`, http.StatusBadRequest)
			return
		}
		got <- req
		w.Header().Set("Content-Type", "application/graphql-response+json")
		_, _ = io.WriteString(w, answer.Load().(string))
	}))
	defer srv.Close()

	svc := monitors.NewService(e.pool, plans.NewService("http://app.test"), monitors.WithSecretBox(testutil.SecretBox()), monitors.WithDomainSync(domains.SyncTx))
	name := "Status"
	m, err := svc.Create(t.Context(), e.org, monitors.CreateInput{Name: "Shop API", URL: "https://api.example.com/graphql",
		GraphQL: &monitors.GraphQLInput{Query: "query Ping { a } query Status($region: String) { status(region: $region) }",
			Variables: json.RawMessage(`{"region":"us"}`), OperationName: &name},
		Assertions: []checks.Assertion{monitors.GraphQLErrorsCheck()}})
	if err != nil {
		t.Fatal(err)
	}
	// Saved with a public address (monitors only take ports 80 and 443), then pointed at the local test server.
	if _, err := e.pool.Exec(t.Context(), `UPDATE monitors SET url = $2 WHERE id = $1`, m.ID, srv.URL); err != nil {
		t.Fatal(err)
	}

	w := e.worker(loopbackCfg())
	e.round(t, w)
	req := <-got
	if req.Query != "query Ping { a } query Status($region: String) { status(region: $region) }" || req.OperationName != "Status" ||
		string(req.Variables) != `{"region":"us"}` {
		t.Fatalf("the server got %+v", req)
	}
	answer.Store(`{"data":{"status":"ok"},"errors":null}`)
	e.round(t, w)
	if s := e.state(t, m.ID); s.Successes != 2 || s.Failures != 0 {
		t.Fatalf("after good answers: %+v", s)
	}

	answer.Store(`{"data":null,"errors":[{"message":"database unavailable"}]}`)
	e.round(t, w)
	e.round(t, w)
	var summary string
	e.pool.QueryRow(t.Context(), `SELECT error_summary FROM check_results WHERE monitor_id = $1 ORDER BY id DESC LIMIT 1`, m.ID).Scan(&summary)
	if s := e.state(t, m.ID); s.Status != "down" || summary != "JSON path errors[0] exists" {
		t.Fatalf("after two answers with errors: %+v, %q", s, summary)
	}
}
