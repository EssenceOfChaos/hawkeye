package agentapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"hawkeye/internal/agentapi"
	"hawkeye/internal/agentproto"
	"hawkeye/internal/checks"
	"hawkeye/internal/checkspec"
	"hawkeye/internal/metrics"
	"hawkeye/internal/plans"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/results"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/testutil"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type env struct {
	pool *pgxpool.Pool
	e    *echo.Echo
	locs *privatelocations.Service
	org  uuid.UUID
	user uuid.UUID
}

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
	store := results.NewStore(pool, checks.Thresholds{Failure: 1, Recovery: 1}, nil)
	h := agentapi.New(pool, testutil.SecretBox(), locs, store, agentapi.Config{Lease: time.Minute, MaxAttempts: 3}, metrics.New(), quiet)
	e := echo.New()
	h.Register(e)
	return &env{pool: pool, e: e, locs: locs, org: org, user: user}
}

// location makes a location in org (on a plan that allows it) and returns it with its key.
func (v *env) location(t *testing.T, org uuid.UUID) (privatelocations.Location, string) {
	t.Helper()
	loc, key, err := v.locs.Create(t.Context(), org, v.user, "Office "+uuid.NewString()[:8])
	if err != nil {
		t.Fatal(err)
	}
	return loc, key
}

// monitor adds an HTTP monitor run from loc, with its job queued for that location.
func (v *env) monitor(t *testing.T, loc uuid.UUID, url string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := v.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, timeout_seconds, private_location_ids)
		VALUES ($1, 'Intranet', $2, 60, 2, ARRAY[$3::uuid]) RETURNING id`, v.org, url, loc).Scan(&id); err != nil {
		t.Fatal(err)
	}
	v.queue(t, id, loc)
	return id
}

func (v *env) queue(t *testing.T, monitor, loc uuid.UUID) {
	t.Helper()
	if _, err := v.pool.Exec(t.Context(), `INSERT INTO check_jobs (monitor_id, region) VALUES ($1, $2)`, monitor, privatelocations.Region(loc)); err != nil {
		t.Fatal(err)
	}
}

type agent struct {
	key, version, caps string
}

func (v *env) do(t *testing.T, a agent, method, path string, body any) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, r)
	req.Header.Set("Content-Type", "application/json")
	if a.key != "" {
		req.Header.Set("Authorization", "Bearer "+a.key)
	}
	if a.version != "" {
		req.Header.Set(agentproto.HeaderVersion, a.version)
	}
	if a.caps != "" {
		req.Header.Set(agentproto.HeaderCapabilities, a.caps)
	}
	req.Header.Set(agentproto.HeaderHostname, "probe-1")
	rec := httptest.NewRecorder()
	v.e.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func (v *env) claim(t *testing.T, a agent) []agentproto.Job {
	t.Helper()
	code, body := v.do(t, a, http.MethodPost, agentproto.PathClaim, agentproto.ClaimRequest{Max: 10})
	if code != http.StatusOK {
		t.Fatalf("claim: %d %s", code, body)
	}
	var out agentproto.ClaimResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out.Jobs
}

func (v *env) report(t *testing.T, a agent, reports ...agentproto.Report) agentproto.ResultsResponse {
	t.Helper()
	code, body := v.do(t, a, http.MethodPost, agentproto.PathResults, agentproto.ResultsRequest{Results: reports})
	if code != http.StatusOK {
		t.Fatalf("results: %d %s", code, body)
	}
	var out agentproto.ResultsResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func errorCode(body []byte) string {
	var out struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal(body, &out)
	return out.Error.Code
}

func loopbackChecker() *checks.Checker {
	return checks.NewChecker(safehttp.Config{
		AllowIP:   func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") },
		AllowPort: func(int) bool { return true },
	})
}

// The whole trip: the agent claims its location's job, runs the check from the spec it was sent (as cmd/agent will), and reports the result,
// which is recorded exactly as our own workers' results are.
func TestAnAgentRunsItsLocationsChecks(t *testing.T) {
	v := newEnv(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer site.Close()
	loc, key := v.location(t, v.org)
	mon := v.monitor(t, loc.ID, site.URL)
	a := agent{key: key, version: "1.0.0", caps: "http,workflow,tcp,dns"}

	jobs := v.claim(t, a)
	if len(jobs) != 1 || jobs[0].MonitorID != mon || jobs[0].Attempt != 1 || jobs[0].Spec.Kind != checkspec.KindHTTP || jobs[0].Spec.HTTP.URL != site.URL {
		t.Fatalf("jobs = %+v", jobs)
	}
	if again := v.claim(t, a); len(again) != 0 {
		t.Fatalf("a leased job was handed out again: %+v", again)
	}

	// The spec survives the trip as JSON and runs.
	res, err := checkspec.Execute(t.Context(), loopbackChecker(), jobs[0].Spec)
	if err != nil || !res.Success || res.StatusCode == nil || *res.StatusCode != http.StatusNoContent {
		t.Fatalf("result = %+v, %v", res, err)
	}
	res.Region = "eu" // whatever the agent says, the location's region is recorded
	out := v.report(t, a, agentproto.Report{JobID: jobs[0].ID, Attempt: jobs[0].Attempt, Result: agentproto.Wrap(res)})
	if out.Recorded != 1 || len(out.Rejected) != 0 {
		t.Fatalf("results response %+v", out)
	}

	var region, status string
	var left int
	v.pool.QueryRow(t.Context(), `SELECT region FROM check_results WHERE monitor_id = $1`, mon).Scan(&region)
	v.pool.QueryRow(t.Context(), `SELECT current_status FROM monitors WHERE id = $1`, mon).Scan(&status)
	v.pool.QueryRow(t.Context(), `SELECT count(*) FROM check_jobs WHERE monitor_id = $1`, mon).Scan(&left)
	if region != privatelocations.Region(loc.ID) || status != checks.StatusUp || left != 0 {
		t.Fatalf("recorded in %q, monitor %q, %d jobs left", region, status, left)
	}

	// The same report again is stale: the job is finished.
	out = v.report(t, a, agentproto.Report{JobID: jobs[0].ID, Attempt: jobs[0].Attempt, Result: agentproto.Wrap(res)})
	if out.Recorded != 0 || len(out.Rejected) != 1 || out.Rejected[0].Reason != agentproto.RejectStaleLease {
		t.Fatalf("a repeated report: %+v", out)
	}
	var results int
	v.pool.QueryRow(t.Context(), `SELECT count(*) FROM check_results WHERE monitor_id = $1`, mon).Scan(&results)
	if results != 1 {
		t.Fatalf("%d results recorded", results)
	}

	// The agent's own description of itself is kept for the app.
	list, _ := v.locs.List(t.Context(), v.org)
	if list[0].AgentVersion != "1.0.0" || list[0].Hostname != "probe-1" || len(list[0].Capabilities) != 4 {
		t.Fatalf("location %+v", list[0])
	}
}

func TestOnlyAnAgentKeyIsAccepted(t *testing.T) {
	v := newEnv(t)
	_, key := v.location(t, v.org)
	for name, a := range map[string]agent{
		"no key":      {version: "1.0.0"},
		"an API key":  {key: "hk_" + strings.Repeat("a", 43), version: "1.0.0"},
		"unknown key": {key: "hka_" + strings.Repeat("a", 43), version: "1.0.0"},
	} {
		for _, path := range []string{agentproto.PathClaim, agentproto.PathResults} {
			code, body := v.do(t, a, http.MethodPost, path, map[string]any{})
			if code != http.StatusUnauthorized || errorCode(body) != "UNAUTHORIZED" {
				t.Errorf("%s on %s: %d %s", name, path, code, body)
			}
		}
	}
	code, body := v.do(t, agent{key: key}, http.MethodGet, agentproto.PathConfig, nil)
	var cfg agentproto.Config
	_ = json.Unmarshal(body, &cfg)
	if code != http.StatusOK || cfg.MinVersion != agentapi.MinAgentVersion || cfg.MaxJobs != 20 || cfg.MaxResults != 50 || cfg.WaitSeconds != 25 {
		t.Fatalf("config: %d %s", code, body)
	}
}

func TestAnAgentGetsOnlyItsOwnLocationsJobsAndKinds(t *testing.T) {
	v := newEnv(t)
	v.pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'agency') WHERE organization_id = $1`, v.org)
	mine, key := v.location(t, v.org)
	theirs, otherKey := v.location(t, v.org)
	httpMon := v.monitor(t, mine.ID, "https://intranet.example")
	v.monitor(t, theirs.ID, "https://other.example")
	var dnsMon uuid.UUID
	if err := v.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, kind, dns_record_type, private_location_ids)
		VALUES ($1, 'd', 'intranet.example', 60, 'dns', 'A', ARRAY[$2::uuid]) RETURNING id`, v.org, mine.ID).Scan(&dnsMon); err != nil {
		t.Fatal(err)
	}
	v.queue(t, dnsMon, mine.ID)
	// A public region's job is never an agent's.
	v.pool.Exec(t.Context(), `INSERT INTO check_jobs (monitor_id, region) VALUES ($1, 'primary')`, httpMon)

	jobs := v.claim(t, agent{key: key, version: "1.2.0", caps: "http"})
	if len(jobs) != 1 || jobs[0].MonitorID != httpMon {
		t.Fatalf("an HTTP-only agent got %+v", jobs)
	}
	// The DNS job it can't run waits, rather than being lost or handed back at once.
	var runAt time.Time
	var status string
	v.pool.QueryRow(t.Context(), `SELECT run_at, status FROM check_jobs WHERE monitor_id = $1`, dnsMon).Scan(&runAt, &status)
	if status != "queued" || time.Until(runAt) < 4*time.Minute {
		t.Fatalf("the DNS job is %s, due in %s", status, time.Until(runAt))
	}

	// The other location's agent can't report this location's job.
	res := checks.Result{CheckedAt: time.Now(), FinishedAt: time.Now(), Success: true}
	out := v.report(t, agent{key: otherKey, version: "1.0.0"}, agentproto.Report{JobID: jobs[0].ID, Attempt: jobs[0].Attempt, Result: agentproto.Wrap(res)})
	if out.Recorded != 0 || len(out.Rejected) != 1 || out.Rejected[0].Reason != agentproto.RejectStaleLease {
		t.Fatalf("another location's report: %+v", out)
	}
}

func TestOldAgentsAndPlansWithoutLocationsAreRefused(t *testing.T) {
	v := newEnv(t)
	loc, key := v.location(t, v.org)
	v.monitor(t, loc.ID, "https://intranet.example")
	for _, version := range []string{"", "0.9.4", "v0.1", "junk"} {
		code, body := v.do(t, agent{key: key, version: version, caps: "http"}, http.MethodPost, agentproto.PathClaim, agentproto.ClaimRequest{})
		if code != http.StatusUpgradeRequired || errorCode(body) != "AGENT_TOO_OLD" {
			t.Errorf("version %q: %d %s", version, code, body)
		}
	}

	// After a downgrade to Free the agent is told why it gets nothing, and the job stays queued.
	v.pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'free') WHERE organization_id = $1`, v.org)
	code, body := v.do(t, agent{key: key, version: "1.0.0", caps: "http"}, http.MethodPost, agentproto.PathClaim, agentproto.ClaimRequest{})
	if code != http.StatusForbidden || errorCode(body) != "NOT_IN_PLAN" {
		t.Fatalf("free plan: %d %s", code, body)
	}
	var status string
	v.pool.QueryRow(t.Context(), `SELECT status FROM check_jobs WHERE region = $1`, privatelocations.Region(loc.ID)).Scan(&status)
	if status != "queued" {
		t.Fatalf("job %s", status)
	}

	// On a plan with locations, one beyond its count (the scheduler marks the newest after a downgrade) is refused too, and told why.
	v.pool.Exec(t.Context(), `UPDATE subscriptions SET plan_id = (SELECT id FROM plans WHERE code = 'pro') WHERE organization_id = $1`, v.org)
	v.pool.Exec(t.Context(), `UPDATE private_locations SET over_plan = true WHERE id = $1`, loc.ID)
	code, body = v.do(t, agent{key: key, version: "1.0.0", caps: "http"}, http.MethodPost, agentproto.PathClaim, agentproto.ClaimRequest{})
	if code != http.StatusForbidden || errorCode(body) != "NOT_IN_PLAN" || !strings.Contains(string(body), "beyond the number of private locations") {
		t.Fatalf("over plan: %d %s", code, body)
	}
}

func TestBrokenResultsAreRejected(t *testing.T) {
	v := newEnv(t)
	loc, key := v.location(t, v.org)
	mon := v.monitor(t, loc.ID, "https://intranet.example")
	a := agent{key: key, version: "1.0.0", caps: "http"}
	jobs := v.claim(t, a)
	if len(jobs) != 1 {
		t.Fatalf("jobs = %+v", jobs)
	}

	// A result from the future (or with no time at all) isn't recorded, and the job goes back to be run again.
	future := time.Now().Add(time.Hour)
	out := v.report(t, a, agentproto.Report{JobID: jobs[0].ID, Attempt: jobs[0].Attempt,
		Result: agentproto.Wrap(checks.Result{CheckedAt: future, FinishedAt: future, Success: true})})
	if out.Recorded != 0 || len(out.Rejected) != 1 || out.Rejected[0].Reason != agentproto.RejectInvalid {
		t.Fatalf("a result from the future: %+v", out)
	}
	var status string
	var results int
	v.pool.QueryRow(t.Context(), `SELECT status FROM check_jobs WHERE monitor_id = $1`, mon).Scan(&status)
	v.pool.QueryRow(t.Context(), `SELECT count(*) FROM check_results WHERE monitor_id = $1`, mon).Scan(&results)
	if status != "queued" || results != 0 {
		t.Fatalf("job %s, %d results", status, results)
	}

	// The next claim is a new lease: a report for the old attempt is stale.
	again := v.claim(t, a)
	if len(again) != 1 || again[0].Attempt != 2 {
		t.Fatalf("reclaimed %+v", again)
	}
	now := time.Now()
	out = v.report(t, a, agentproto.Report{JobID: jobs[0].ID, Attempt: jobs[0].Attempt, Result: agentproto.Wrap(checks.Result{CheckedAt: now, FinishedAt: now, Success: true})})
	if len(out.Rejected) != 1 || out.Rejected[0].Reason != agentproto.RejectStaleLease {
		t.Fatalf("an old attempt's report: %+v", out)
	}

	many := make([]agentproto.Report, 51)
	code, body := v.do(t, a, http.MethodPost, agentproto.PathResults, agentproto.ResultsRequest{Results: many})
	if code != http.StatusRequestEntityTooLarge || errorCode(body) != "TOO_MANY_RESULTS" {
		t.Fatalf("51 results: %d %s", code, body)
	}
	code, _ = v.do(t, a, http.MethodPost, agentproto.PathResults, strings.Repeat("x", 2<<20))
	if code != http.StatusRequestEntityTooLarge {
		t.Fatalf("a 2 MB body: %d", code)
	}
}

// A long poll waits for a job that becomes due, and returns it without waiting out the rest.
func TestALongPollReturnsAJobThatBecomesDue(t *testing.T) {
	v := newEnv(t)
	loc, key := v.location(t, v.org)
	mon := v.monitor(t, loc.ID, "https://intranet.example")
	v.pool.Exec(t.Context(), `UPDATE check_jobs SET run_at = now() + interval '1500 milliseconds' WHERE monitor_id = $1`, mon)
	start := time.Now()
	code, body := v.do(t, agent{key: key, version: "1.0.0", caps: "http"}, http.MethodPost, agentproto.PathClaim, agentproto.ClaimRequest{Max: 1, WaitSeconds: 10})
	took := time.Since(start)
	var out agentproto.ClaimResponse
	_ = json.Unmarshal(body, &out)
	if code != http.StatusOK || len(out.Jobs) != 1 || took < time.Second || took > 5*time.Second {
		t.Fatalf("%d after %s: %s", code, took, body)
	}
}
