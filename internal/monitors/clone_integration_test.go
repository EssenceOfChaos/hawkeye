package monitors_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/testutil"
)

// asMap is a monitor as the API shows it, without the fields a copy must not share.
func asMap(t *testing.T, m monitors.Monitor) map[string]any {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"id", "name", "enabled", "created_at", "updated_at", "heartbeat"} {
		delete(out, k)
	}
	return out
}

func sameSettings(t *testing.T, src, clone monitors.Monitor) {
	t.Helper()
	a, b := asMap(t, src), asMap(t, clone)
	for k, v := range a {
		if !reflect.DeepEqual(v, b[k]) {
			t.Errorf("%s differs: source %v, clone %v", k, v, b[k])
		}
	}
	if clone.Enabled || clone.Name != src.Name+" (copy)" || clone.ID == src.ID {
		t.Errorf("the clone is a paused, renamed copy: enabled %v, name %q", clone.Enabled, clone.Name)
	}
}

func open(t *testing.T, pool *pgxpool.Pool, query string, id uuid.UUID, context string) string {
	t.Helper()
	var sealed string
	if err := pool.QueryRow(t.Context(), query, id).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	plain, err := testutil.SecretBox().Open(sealed, context)
	if err != nil {
		t.Fatalf("open %s: %v", context, err)
	}
	return plain
}

func TestCloneCopiesEverySetting(t *testing.T) {
	svc, pool, org := regionSvc(t, "agency")
	ctx := t.Context()
	var tags []uuid.UUID
	for _, name := range []string{"Acme", "Prod"} {
		tag, err := svc.CreateTag(ctx, org, monitors.TagInput{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		tags = append(tags, tag.ID)
	}
	src, err := svc.Create(ctx, org, monitors.CreateInput{Name: "Shop", URL: "https://shop.example.com/health", Method: ptr("POST"),
		ExpectedStatusCodes: []string{"2xx", "401"}, CheckIntervalSeconds: ptr(300), TimeoutSeconds: ptr(20),
		Headers: []checks.Header{{Name: "X-Env", Value: "prod"}}, Body: ptr(`{"ping":true}`),
		Auth:       &monitors.AuthInput{Type: checks.AuthBasic, Username: "ops", Secret: ptr("s3cret-basic")},
		Assertions: []checks.Assertion{{Type: checks.AssertBodyContains, Value: "Welcome", IgnoreCase: true}},
		Regions:    []string{"us", "eu"}, SlowThresholdMs: ptr(2000), SlowChecks: ptr(3), TraceContext: ptr(true), TraceURL: ptr("https://jaeger.example.com/trace/{trace_id}"), CaptureFailureBody: ptr(true),
		Recheck: ptr("always"), TagIDs: tags, AlertDelayMinutes: ptr(5), FlapSuppression: ptr(false),
		QuietHours: &monitors.QuietHours{Start: "22:00", End: "06:00", Timezone: "America/New_York"}})
	if err != nil {
		t.Fatal(err)
	}
	clone, err := svc.Clone(ctx, org, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	sameSettings(t, src, clone)
	if got := open(t, pool, `SELECT auth_secret FROM monitors WHERE id = $1`, clone.ID, clone.ID.String()); got != "s3cret-basic" {
		t.Fatalf("the clone's password, sealed for the clone: %q", got)
	}
}

func TestCloneReSealsWorkflowSecrets(t *testing.T) {
	svc, pool, org := setup(t, "agency", "active")
	ctx := t.Context()
	src, err := svc.Create(ctx, org, monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Login flow", Cookies: ptr(true),
		TraceContext: ptr(true), TraceURL: ptr("https://jaeger.example.com/trace/{trace_id}"),
		Secrets: map[string]*string{"api_token": ptr("tok-123")},
		Steps: []monitors.StepInput{
			{Name: "Login", Method: "POST", URL: "https://api.example.com/login", Auth: &monitors.AuthInput{Type: checks.AuthBearer, Secret: ptr("step-secret")}},
			{Name: "Me", Method: "GET", URL: "https://api.example.com/me", Headers: []checks.Header{{Name: "X-Token", Value: "{{secret.api_token}}"}}},
		}})
	if err != nil {
		t.Fatal(err)
	}
	clone, err := svc.Clone(ctx, org, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	sameSettings(t, src, clone)
	if got := open(t, pool, `SELECT value FROM monitor_secrets WHERE monitor_id = $1 AND name = 'api_token'`, clone.ID, clone.ID.String()+"/secret/api_token"); got != "tok-123" {
		t.Fatalf("workflow secret: %q", got)
	}
	if got := open(t, pool, `SELECT auth_secret FROM monitor_steps WHERE monitor_id = $1 AND position = (SELECT min(position) FROM monitor_steps WHERE monitor_id = $1)`,
		clone.ID, clone.ID.String()+"/step"); got != "step-secret" {
		t.Fatalf("step secret: %q", got)
	}
}

func TestCloneWorkflowWithUnsetSecrets(t *testing.T) {
	svc, _, org := setup(t, "agency", "active")
	src, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Flow", SecretNames: []string{"password"},
		Steps: []monitors.StepInput{{Name: "Home", Method: "GET", URL: "https://api.example.com/?p={{secret.password}}"}}})
	if err != nil {
		t.Fatal(err)
	}
	clone, err := svc.Clone(t.Context(), org, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	sameSettings(t, src, clone)
}

func TestCloneHeartbeatGetsItsOwnPingAddress(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	src, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeHeartbeat, Name: "Backup", CheckIntervalSeconds: ptr(3600), GraceSeconds: ptr(600)})
	if err != nil {
		t.Fatal(err)
	}
	clone, err := svc.Clone(t.Context(), org, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	sameSettings(t, src, clone)
	if clone.Heartbeat == nil || clone.Heartbeat.PingToken == src.Heartbeat.PingToken || clone.Heartbeat.GraceSeconds != 600 {
		t.Fatalf("heartbeat: %+v vs %+v", clone.Heartbeat, src.Heartbeat)
	}
}

func TestCloneOtherKinds(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	for _, in := range []monitors.CreateInput{
		tcpIn("db.example.com", 5432),
		{Type: monitors.TypeDNS, Name: "MX", URL: "example.com", DNSRecordType: ptr("MX"), DNSExpected: ptr("mail.example.com"), DNSChangeAlerts: ptr(false)},
	} {
		src, err := svc.Create(t.Context(), org, in)
		if err != nil {
			t.Fatalf("%s: %v", in.Name, err)
		}
		clone, err := svc.Clone(t.Context(), org, src.ID)
		if err != nil {
			t.Fatalf("clone %s: %v", in.Name, err)
		}
		sameSettings(t, src, clone)
	}
}

func TestCloneRespectsThePlan(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	ctx := t.Context()
	tcp, err := svc.Create(ctx, org, tcpIn("db.example.com", 5432))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'free') WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	var le *plans.LimitError
	if _, err := svc.Clone(ctx, org, tcp.ID); !errors.As(err, &le) || le.Kind != plans.LimitTCP {
		t.Fatalf("a TCP monitor on Free: %v", err)
	}
	web, err := svc.Create(ctx, org, newIn("Site"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds)
		SELECT $1, 'm' || g, 'https://example.com/' || g, 300 FROM generate_series(1, 10) g`, org); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Clone(ctx, org, web.ID); !errors.As(err, &le) || le.Kind != plans.LimitMonitors {
		t.Fatalf("at the monitor limit: %v", err)
	}
	if _, err := svc.Clone(ctx, uuid.New(), web.ID); !errors.Is(err, monitors.ErrNotFound) {
		t.Fatalf("another organization's monitor: %v", err)
	}
}
