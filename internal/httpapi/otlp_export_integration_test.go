package httpapi_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// otlpCollector is a TLS server that takes every https request (whatever host the client asked for) and answers with status.
func otlpCollector(t *testing.T, status int) (*http.Client, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, r.Host+r.URL.Path+" "+r.Header.Get("X-Api-Key")+" "+string(body))
		mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	c := srv.Client()
	tr := c.Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	c.Transport = tr
	return c, &seen
}

func TestOTLPExportSettingIsTheOwnersAndNeedsAPaidPlan(t *testing.T) {
	client, seen := otlpCollector(t, 200)
	e := newEnvOpts(t, 1000, envOpts{otlp: client})
	owner, org := e.register(t, "owner@example.com")
	e.markVerified(t, "owner@example.com")
	body := map[string]any{"endpoint": "https://example.com", "headers": []map[string]any{{"name": "X-Api-Key", "value": "k-123"}}}

	if r := owner.call("GET", "/api/v1/otlp-export", nil); r.Status != 200 || r.Body["included"] != false || r.Body["setting"] != nil {
		t.Fatalf("free: %d %v", r.Status, r.Body)
	}
	if r := owner.call("PUT", "/api/v1/otlp-export", body); r.Status != 403 || errCode(r) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("free plan saves: %d %v", r.Status, r.Body)
	}

	e.setOrgPlan(t, org, "agency") // Agency: room for a member
	if r := owner.call("POST", "/api/v1/otlp-export/test", nil); r.Status != 409 || errCode(r) != "OTLP_EXPORT_NOT_SET" {
		t.Fatalf("test before saving: %d %v", r.Status, r.Body)
	}
	if r := owner.call("PUT", "/api/v1/otlp-export", map[string]any{"endpoint": "https://example.com:4318"}); r.Status != 400 {
		t.Fatalf("port 4318: %d %v", r.Status, r.Body)
	}
	r := owner.call("PUT", "/api/v1/otlp-export", body)
	setting, _ := r.Body["setting"].(map[string]any)
	if r.Status != 200 || r.Body["included"] != true || setting["endpoint"] != "https://example.com/v1/traces" || strings.Contains(fmt.Sprint(r.Body), "k-123") {
		t.Fatalf("saved: %d %s", r.Status, fmt.Sprint(r.Body))
	}

	// A member sees where spans go, never the header value, and can't change or test it.
	member, _ := e.join(t, "m@example.com", e.invite(t, owner, org, "m@example.com"))
	if r := member.callIn(org, "GET", "/api/v1/otlp-export", nil); r.Status != 200 || strings.Contains(fmt.Sprint(r.Body), "k-123") || r.Body["setting"] == nil {
		t.Fatalf("member reads: %d %s", r.Status, fmt.Sprint(r.Body))
	}
	for _, c := range [][2]string{{"PUT", "/api/v1/otlp-export"}, {"DELETE", "/api/v1/otlp-export"}, {"POST", "/api/v1/otlp-export/test"}} {
		if r := member.callIn(org, c[0], c[1], body); r.Status != 403 {
			t.Errorf("member %s %s: %d %v", c[0], c[1], r.Status, r.Body)
		}
	}

	r = owner.call("POST", "/api/v1/otlp-export/test", nil)
	if r.Status != 200 || r.Body["ok"] != true || r.Body["status"] != float64(200) {
		t.Fatalf("test span: %d %v", r.Status, r.Body)
	}
	if len(*seen) != 1 || !strings.HasPrefix((*seen)[0], "example.com/v1/traces k-123 ") || !strings.Contains((*seen)[0], "HawkEye test span") {
		t.Fatalf("collector saw %v", *seen)
	}
	if r := owner.call("GET", "/api/v1/otlp-export", nil); r.Body["setting"].(map[string]any)["last_success_at"] == nil {
		t.Errorf("no last success after the test: %v", r.Body)
	}

	if r := owner.call("DELETE", "/api/v1/otlp-export", nil); r.Status != 204 {
		t.Fatalf("delete: %d %v", r.Status, r.Body)
	}
	if r := owner.call("GET", "/api/v1/otlp-export", nil); r.Body["setting"] != nil {
		t.Fatalf("after delete: %v", r.Body)
	}
	// Both changes are in the security log, with the endpoint's host.
	if n := e.countRows(t, `SELECT count(*) FROM audit_events WHERE organization_id = $1 AND action IN ('organization.otlp_export_changed', 'organization.otlp_export_removed')
		AND details->>'endpoint' = 'example.com'`, org); n != 2 {
		t.Errorf("%d security log entries", n)
	}
}
