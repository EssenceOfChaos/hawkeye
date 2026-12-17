package agent_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/agent"
	"hawkeye/internal/agentapi"
	"hawkeye/internal/checks"
	"hawkeye/internal/metrics"
	"hawkeye/internal/plans"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/results"
	"hawkeye/internal/testutil"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type env struct {
	pool *pgxpool.Pool
	api  *httptest.Server
	org  uuid.UUID
	loc  uuid.UUID
	key  string
}

// newEnv runs HawkEye's real agent API on a local server, over a fresh database, with one Pro organization and one private location.
func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testutil.NewPoolSize(t, 10)
	ctx := t.Context()
	var org, user uuid.UUID
	pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org)
	pool.Exec(ctx, `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = 'pro'`, org)
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id`, uuid.NewString()+"@example.com").Scan(&user); err != nil {
		t.Fatal(err)
	}
	locs := privatelocations.NewService(pool, plans.NewService("http://app.test"))
	loc, key, err := locs.Create(ctx, org, user, "Office")
	if err != nil {
		t.Fatal(err)
	}
	store := results.NewStore(pool, checks.Thresholds{Failure: 1, Recovery: 1}, nil)
	e := echo.New()
	agentapi.New(pool, testutil.SecretBox(), locs, store, agentapi.Config{Lease: time.Minute, MaxAttempts: 3}, metrics.New(), quiet).Register(e)
	api := httptest.NewServer(e)
	t.Cleanup(api.Close)
	return &env{pool: pool, api: api, org: org, loc: loc.ID, key: key}
}

func (v *env) monitor(t *testing.T, url string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := v.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, timeout_seconds, private_location_ids)
		VALUES ($1, 'm', $2, 60, 3, ARRAY[$3::uuid]) RETURNING id`, v.org, url, v.loc).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := v.pool.Exec(t.Context(), `INSERT INTO check_jobs (monitor_id, region) VALUES ($1, $2)`, id, privatelocations.Region(v.loc)); err != nil {
		t.Fatal(err)
	}
	return id
}

// start runs an agent for the location until the returned stop is called; stop waits for Run to return.
func (v *env) start(t *testing.T, allow string) (*agent.Agent, func()) {
	t.Helper()
	rules, err := agent.ParseRules(allow, "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(agent.Options{URL: v.api.URL, Key: v.key, Concurrency: 4, Hostname: "probe-1", Rules: rules, Log: quiet, Wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run: %v", err)
			}
		case <-time.After(40 * time.Second):
			t.Error("the agent did not stop")
		}
	}
	t.Cleanup(stop)
	return a, stop
}

// result waits for the monitor's first recorded result.
func (v *env) result(t *testing.T, monitor uuid.UUID) (region string, success bool, category string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		err := v.pool.QueryRow(t.Context(), `SELECT region, success, COALESCE(error_category, '') FROM check_results WHERE monitor_id = $1 LIMIT 1`, monitor).
			Scan(&region, &success, &category)
		if err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no result for monitor %s", monitor)
	return
}

func TestTheAgentChecksItsLocationsMonitors(t *testing.T) {
	v := newEnv(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer site.Close()
	up := v.monitor(t, site.URL)
	metadata := v.monitor(t, "http://169.254.169.254/latest/meta-data/")

	a, stop := v.start(t, "127.0.0.1")
	region, success, _ := v.result(t, up)
	if region != privatelocations.Region(v.loc) || !success {
		t.Fatalf("the site's result: region %q, success %v", region, success)
	}
	// The metadata service is refused on the agent, and HawkEye records that as the check's outcome.
	if _, success, category := v.result(t, metadata); success || category != checks.CatBlocked {
		t.Fatalf("the metadata monitor: success %v, %q", success, category)
	}
	var status string
	v.pool.QueryRow(t.Context(), `SELECT current_status FROM monitors WHERE id = $1`, up).Scan(&status)
	if status != checks.StatusUp {
		t.Fatalf("monitor %s", status)
	}
	var version, host string
	var caps []string
	v.pool.QueryRow(t.Context(), `SELECT agent_version, agent_hostname, capabilities FROM private_locations WHERE id = $1`, v.loc).Scan(&version, &host, &caps)
	if version != agent.Version || host != "probe-1" || len(caps) != len(agent.Capabilities) {
		t.Fatalf("the location shows %q on %q with %v", version, host, caps)
	}
	// The rows are committed before the API's answer reaches the agent, so its count can lag them for a moment.
	h := a.Health()
	for deadline := time.Now().Add(5 * time.Second); h.Recorded < 2 && time.Now().Before(deadline); h = a.Health() {
		time.Sleep(20 * time.Millisecond)
	}
	if !h.Healthy || h.Recorded != 2 {
		t.Fatalf("health %+v", h)
	}
	start := time.Now()
	stop()
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("an idle agent took %s to stop", took)
	}
}

// Stopping the agent (a restart, a deploy) finishes the checks under way and reports them, rather than leaving them to time out.
func TestStoppingFinishesTheChecksUnderWay(t *testing.T) {
	v := newEnv(t)
	started := make(chan struct{}, 1)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		started <- struct{}{}
		time.Sleep(time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer slow.Close()
	mon := v.monitor(t, slow.URL)
	_, stop := v.start(t, "127.0.0.1")
	select {
	case <-started:
	case <-time.After(15 * time.Second):
		t.Fatal("the check never started")
	}
	stop()
	var n int
	v.pool.QueryRow(t.Context(), `SELECT count(*) FROM check_results WHERE monitor_id = $1 AND success`, mon).Scan(&n)
	if n != 1 {
		t.Fatalf("%d results after stopping", n)
	}
}

// After a downgrade the agent keeps in touch but runs nothing, and the job waits in the queue.
func TestAnAgentWithoutAPlanRunsNothing(t *testing.T) {
	v := newEnv(t)
	v.pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'free') WHERE organization_id = $1`, v.org)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer site.Close()
	mon := v.monitor(t, site.URL)
	a, stop := v.start(t, "127.0.0.1")
	deadline := time.Now().Add(10 * time.Second)
	for a.Health().LastContact == nil && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)
	stop()
	var status string
	v.pool.QueryRow(t.Context(), `SELECT status FROM check_jobs WHERE monitor_id = $1`, mon).Scan(&status)
	if h := a.Health(); h.LastContact == nil || h.Recorded != 0 || status != "queued" {
		t.Fatalf("health %+v, job %q", h, status)
	}
}

// A revoked key gets nothing, and the agent stays unhealthy so the customer's orchestrator notices.
func TestARevokedKeyIsUnhealthy(t *testing.T) {
	v := newEnv(t)
	v.pool.Exec(t.Context(), `UPDATE private_location_keys SET revoked_at = now() WHERE location_id = $1`, v.loc)
	a, stop := v.start(t, "")
	time.Sleep(time.Second)
	stop()
	rec := httptest.NewRecorder()
	a.HealthHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusServiceUnavailable || a.Health().LastContact != nil {
		t.Fatalf("health %d %s", rec.Code, rec.Body)
	}
}
