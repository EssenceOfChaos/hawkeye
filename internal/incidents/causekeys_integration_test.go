package incidents_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/checks"
)

// check records one check of a monitor, a minute after the last, with what it saw.
func (e *env) check(t *testing.T, monitor uuid.UUID, ok bool, category string, facts *checks.ResponseFacts) {
	t.Helper()
	e.clock = e.clock.Add(time.Minute)
	r := checks.Result{CheckedAt: e.clock, FinishedAt: e.clock.Add(200 * time.Millisecond), Success: ok, Facts: facts}
	if facts != nil && facts.StatusCode != 0 {
		code := facts.StatusCode
		r.StatusCode = &code
	}
	if !ok {
		r.ErrorCategory, r.ErrorSummary = category, "failed"
	}
	if _, err := e.store.Record(t.Context(), monitor, r); err != nil {
		t.Fatal(err)
	}
}

func (e *env) causeKeys(t *testing.T, monitor uuid.UUID) []string {
	t.Helper()
	rows, err := e.pool.Query(t.Context(), `SELECT k.key FROM incident_cause_keys k JOIN incidents i ON i.id = k.incident_id
		WHERE i.monitor_id = $1 AND k.organization_id = $2 AND k.started_at = i.started_at ORDER BY k.key`, monitor, e.org)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	return keys
}

func TestAnOutageStoresItsCauseKeys(t *testing.T) {
	e := newEnv(t, 4)
	own := &checks.ResponseFacts{StatusCode: 503, ServerAddr: "203.0.113.7", Headers: []checks.Header{{Name: "Server", Value: "nginx"}}}
	e.check(t, e.monitor, false, checks.CatHTTPStatus, own)
	e.check(t, e.monitor, false, checks.CatHTTPStatus, own)
	if got, want := e.causeKeys(t, e.monitor), []string{"domain:example.com", "ip:203.0.113.7", "net:203.0.113.0/24"}; !slices.Equal(got, want) {
		t.Fatalf("keys %v, want %v", got, want)
	}

	// Behind Cloudflare, which stops answering: the provider comes from the location's last good response.
	cdn := e.newMonitor(t)
	e.check(t, cdn, true, "", &checks.ResponseFacts{StatusCode: 200, ServerAddr: "104.16.1.1", Headers: []checks.Header{{Name: "Cf-Ray", Value: "8a-AMS"}}})
	silent := &checks.ResponseFacts{ServerAddr: "104.16.1.1"}
	e.check(t, cdn, false, checks.CatTimeout, silent)
	e.check(t, cdn, false, checks.CatTimeout, silent)
	want := []string{"domain:example.com", "fail:timeout", "provider:cloudflare", "provider:cloudflare:no-answer"}
	if got := e.causeKeys(t, cdn); !slices.Equal(got, want) {
		t.Fatalf("keys %v, want %v", got, want)
	}
}

func TestAnOutageWithoutFactsStillHasItsDomain(t *testing.T) {
	e := newEnv(t, 4)
	e.check(t, e.monitor, false, checks.CatDNS, nil)
	e.check(t, e.monitor, false, checks.CatDNS, nil)
	if got, want := e.causeKeys(t, e.monitor), []string{"domain:example.com", "fail:dns"}; !slices.Equal(got, want) {
		t.Fatalf("keys %v, want %v", got, want)
	}
}
