package monitors_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"hawkeye/internal/checks"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/validation"
)

func tcpIn(host string, port int) monitors.CreateInput {
	return monitors.CreateInput{Type: monitors.TypeTCP, Name: "Database", URL: host, TCPPort: ptr(port)}
}

func fieldError(t *testing.T, err error, field string) string {
	t.Helper()
	var ve *validation.Error
	if !errors.As(err, &ve) || ve.Fields[field] == "" {
		t.Fatalf("want a %s field error, got %v", field, err)
	}
	return ve.Fields[field]
}

func TestCreateTCPMonitor(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	m, err := svc.Create(t.Context(), org, tcpIn(" tcp://DB.example.com:5432 ", 5432))
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != monitors.TypeTCP || m.URL != "db.example.com" || m.TCP == nil || m.TCP.Port != 5432 || m.TCP.Label != "PostgreSQL" || m.TCP.PausedForPlan {
		t.Fatalf("unexpected monitor: %+v, tcp %+v", m, m.TCP)
	}
	if m.DNS != nil || m.Heartbeat != nil || m.Method != "GET" || len(m.Headers) != 0 || m.Auth.Type != checks.AuthNone {
		t.Fatalf("unexpected request fields: %+v", m)
	}
	var port int
	var due bool
	if err := pool.QueryRow(t.Context(), `SELECT tcp_port, next_check_at <= now() FROM monitors WHERE id = $1`, m.ID).Scan(&port, &due); err != nil || port != 5432 || !due {
		t.Fatalf("stored port %d, due %v: %v", port, due, err)
	}

	// The port may come from the host alone, and a read sees the same object.
	split, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeTCP, Name: "Game", URL: "93.184.216.34:25565"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(t.Context(), org, split.ID)
	if err != nil || got.URL != "93.184.216.34" || got.TCP == nil || got.TCP.Port != 25565 || got.TCP.Label != "Minecraft" {
		t.Fatalf("read back: %+v, tcp %+v, %v", got, got.TCP, err)
	}

	// Other monitors carry no tcp object.
	web, err := svc.Create(t.Context(), org, newIn("Site"))
	if err != nil || web.TCP != nil {
		t.Fatalf("website monitor: %+v, %v", web.TCP, err)
	}
}

func TestCreateTCPRefusedOnFree(t *testing.T) {
	svc, _, org := setup(t, "free", "active")
	_, err := svc.Create(t.Context(), org, tcpIn("db.example.com", 5432))
	var le *plans.LimitError
	if !errors.As(err, &le) || le.Kind != plans.LimitTCP {
		t.Fatalf("want a %q limit error, got %v", plans.LimitTCP, err)
	}
}

func TestCreateTCPRefusesPort25AndOffList(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	_, err := svc.Create(t.Context(), org, tcpIn("mail.example.com", 25))
	if got := fieldError(t, err, "tcp_port"); got != "port 25 is blocked: checking mail servers from HawkEye's addresses risks them being listed as spam sources" {
		t.Fatalf("port 25: %q", got)
	}
	for _, p := range []int{2375, 8082, 23, 0, 70000} {
		_, err := svc.Create(t.Context(), org, tcpIn("db.example.com", p))
		if got := fieldError(t, err, "tcp_port"); got != "must be one of the supported ports" {
			t.Fatalf("port %d: %q", p, got)
		}
	}
	_, err = svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeTCP, Name: "No port", URL: "db.example.com"})
	fieldError(t, err, "tcp_port")
	_, err = svc.Create(t.Context(), org, tcpIn("db.example.com:3306", 5432))
	if got := fieldError(t, err, "tcp_port"); got != "doesn't match the port in the host" {
		t.Fatalf("disagreeing ports: %q", got)
	}
	_, err = svc.Create(t.Context(), org, tcpIn("2001:db8::1", 22))
	if got := fieldError(t, err, "url"); got != "IPv6 addresses aren't supported yet" {
		t.Fatalf("IPv6: %q", got)
	}
	_, err = svc.Create(t.Context(), org, tcpIn("10.0.0.5", 22))
	fieldError(t, err, "url")
	// tcp_port belongs to TCP monitors only.
	web := newIn("Site")
	web.TCPPort = ptr(5432)
	_, err = svc.Create(t.Context(), org, web)
	fieldError(t, err, "tcp_port")
}

func TestCreateTCPRejectsHTTPFields(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	cases := map[string]func(*monitors.CreateInput){
		"method":               func(in *monitors.CreateInput) { in.Method = ptr("GET") },
		"expected_status_code": func(in *monitors.CreateInput) { in.ExpectedStatusCode = ptr(200) },
		"headers":              func(in *monitors.CreateInput) { in.Headers = []checks.Header{{Name: "X-A", Value: "b"}} },
		"body":                 func(in *monitors.CreateInput) { in.Body = ptr("x") },
		"auth":                 func(in *monitors.CreateInput) { in.Auth = &monitors.AuthInput{Type: "bearer", Secret: ptr("t")} },
		"assertions": func(in *monitors.CreateInput) {
			in.Assertions = []checks.Assertion{{Type: checks.AssertBodyContains, Value: "ok"}}
		},
		"trace_context":        func(in *monitors.CreateInput) { in.TraceContext = ptr(true) },
		"capture_failure_body": func(in *monitors.CreateInput) { in.CaptureFailureBody = ptr(true) },
		"dns_record_type":      func(in *monitors.CreateInput) { in.DNSRecordType = ptr("A") },
		"dns_expected":         func(in *monitors.CreateInput) { in.DNSExpected = ptr("1.2.3.4") },
		"dns_change_alerts":    func(in *monitors.CreateInput) { in.DNSChangeAlerts = ptr(true) },
		"dns_change_strict":    func(in *monitors.CreateInput) { in.DNSChangeStrict = ptr(false) },
		"grace_seconds":        func(in *monitors.CreateInput) { in.GraceSeconds = ptr(600) },
		"steps":                func(in *monitors.CreateInput) { in.Steps = []monitors.StepInput{} },
		"secrets":              func(in *monitors.CreateInput) { in.Secrets = map[string]*string{"a": ptr("b")} },
		"cookies":              func(in *monitors.CreateInput) { in.Cookies = ptr(true) },
	}
	for field, edit := range cases {
		t.Run(field, func(t *testing.T) {
			in := tcpIn("db.example.com", 5432)
			edit(&in)
			_, err := svc.Create(t.Context(), org, in)
			fieldError(t, err, field)
		})
	}
	// The settings every checked monitor has are accepted.
	in := tcpIn("db.example.com", 6379)
	in.CheckIntervalSeconds, in.TimeoutSeconds, in.SlowThresholdMs, in.SlowChecks = ptr(120), ptr(5), ptr(500), ptr(4)
	in.Recheck, in.AlertDelayMinutes, in.FlapSuppression = ptr("off"), ptr(5), ptr(false)
	m, err := svc.Create(t.Context(), org, in)
	if err != nil {
		t.Fatal(err)
	}
	if m.CheckIntervalSeconds != 120 || m.TimeoutSeconds != 5 || m.SlowThresholdMs == nil || *m.SlowThresholdMs != 500 || m.Recheck != "off" || m.FlapSuppression {
		t.Fatalf("settings not kept: %+v", m)
	}
	// A slow threshold must stay below the timeout, as for website monitors.
	in = tcpIn("db.example.com", 6379)
	in.TimeoutSeconds, in.SlowThresholdMs = ptr(5), ptr(5000)
	_, err = svc.Create(t.Context(), org, in)
	fieldError(t, err, "slow_threshold_ms")
}

func TestTCPCountsTowardMonitorLimit(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	var limit int
	if err := pool.QueryRow(t.Context(), `SELECT max_monitors FROM plans WHERE code = 'pro'`).Scan(&limit); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds)
		SELECT $1, 'm' || g, 'https://example.com/' || g, 300 FROM generate_series(1, $2) g`, org, limit); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Create(t.Context(), org, tcpIn("db.example.com", 5432))
	var le *plans.LimitError
	if !errors.As(err, &le) || le.Kind != plans.LimitMonitors {
		t.Fatalf("want the monitor limit, got %v", err)
	}
}

func TestTCPDuplicateDetection(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	if _, err := svc.Create(t.Context(), org, tcpIn("db.example.com", 5432)); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Covers(t.Context(), org, []monitors.Target{
		{Type: monitors.TypeTCP, URL: "DB.example.com", Port: 5432},
		{Type: monitors.TypeTCP, URL: "db.example.com", Port: 3306},
		{Type: monitors.TypeDNS, URL: "db.example.com", DNSRecordType: "A"},
		{Type: monitors.TypeHTTP, URL: "db.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []bool{true, false, false, false}; !equalBools(got, want) {
		t.Fatalf("covers = %v, want %v", got, want)
	}
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestUpdateTCPPort(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	m, err := svc.Create(t.Context(), org, tcpIn("db.example.com", 5432))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET current_status = 'up', consecutive_successes = 3 WHERE id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	up, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{TCPPort: ptr(3306)})
	if err != nil {
		t.Fatal(err)
	}
	if up.Type != monitors.TypeTCP || up.TCP == nil || up.TCP.Port != 3306 || up.TCP.Label != "MySQL / MariaDB" {
		t.Fatalf("after the port change: %+v, tcp %+v", up, up.TCP)
	}
	if up.CurrentStatus != "unknown" || up.ConsecutiveSuccesses != 0 {
		t.Fatalf("a new port must reset the health state: %+v", up)
	}

	// A pasted host:port moves the port too; a name-only edit keeps it.
	up, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{URL: ptr("cache.example.com:6379")})
	if err != nil || up.URL != "cache.example.com" || up.TCP.Port != 6379 {
		t.Fatalf("host:port edit: %+v, %v", up.TCP, err)
	}
	up, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Name: ptr("Cache")})
	if err != nil || up.Name != "Cache" || up.TCP.Port != 6379 {
		t.Fatalf("name edit: %+v, %v", up, err)
	}

	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{TCPPort: ptr(25)})
	fieldError(t, err, "tcp_port")
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{URL: ptr("cache.example.com:6379"), TCPPort: ptr(5432)})
	fieldError(t, err, "tcp_port")
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Method: ptr("POST")})
	fieldError(t, err, "method")
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{DNSRecordType: ptr("A")})
	fieldError(t, err, "dns_record_type")
	_, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Headers: &[]checks.Header{}})
	fieldError(t, err, "headers")

	// The type stays fixed: a website monitor can't take a port.
	web, err := svc.Create(t.Context(), org, newIn("Site"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(t.Context(), org, web.ID, monitors.UpdateInput{TCPPort: ptr(5432)})
	fieldError(t, err, "tcp_port")

	// After a downgrade the port and host can't change and the monitor can't be resumed, but it can still be renamed, paused and deleted.
	if _, err := pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'free') WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	var le *plans.LimitError
	if _, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{TCPPort: ptr(5432)}); !errors.As(err, &le) || le.Kind != plans.LimitTCP {
		t.Fatalf("port change after a downgrade: %v", err)
	}
	if _, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{URL: ptr("db.example.com")}); !errors.As(err, &le) || le.Kind != plans.LimitTCP {
		t.Fatalf("host change after a downgrade: %v", err)
	}
	if _, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Name: ptr("Old cache")}); err != nil {
		t.Fatalf("rename after a downgrade: %v", err)
	}
	if _, err := svc.SetEnabled(t.Context(), org, m.ID, false); err != nil {
		t.Fatalf("pause after a downgrade: %v", err)
	}
	if _, err := svc.SetEnabled(t.Context(), org, m.ID, true); !errors.As(err, &le) || le.Kind != plans.LimitTCP {
		t.Fatalf("resume after a downgrade: %v", err)
	}
	if _, err := svc.Bulk(t.Context(), org, monitors.BulkInput{Action: monitors.BulkResume, MonitorIDs: []uuid.UUID{m.ID, web.ID}}); !errors.As(err, &le) || le.Kind != plans.LimitTCP {
		t.Fatalf("bulk resume after a downgrade: %v", err)
	}
	// Resuming other monitors in bulk still works.
	if _, err := svc.Bulk(t.Context(), org, monitors.BulkInput{Action: monitors.BulkResume, MonitorIDs: []uuid.UUID{web.ID}}); err != nil {
		t.Fatalf("bulk resume of a website monitor: %v", err)
	}
	if err := svc.Delete(t.Context(), org, m.ID); err != nil {
		t.Fatalf("delete after a downgrade: %v", err)
	}
}

func TestTCPPausedForPlanIsRead(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	m, err := svc.Create(t.Context(), org, tcpIn("db.example.com", 5432))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE monitors SET plan_paused = true WHERE id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(t.Context(), org, m.ID)
	if err != nil || got.TCP == nil || !got.TCP.PausedForPlan {
		t.Fatalf("paused_for_plan not read: %+v, %v", got.TCP, err)
	}
}
