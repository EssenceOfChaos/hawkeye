// Package agentapi is the API private location agents use (docs/plan-private-locations.md): they claim their location's check jobs and report
// the results, over outbound HTTPS only. It lives at /api/v1/agent, outside the session, CSRF and API-key middleware, and accepts nothing but
// an agent key ("hka_…"), which identifies one location and can do nothing else.
//
// The agent runs on the customer's machine, so what it reports is checked before it is recorded: a result is accepted only while the lease it
// names is still held by this location, and every field is bounded. A customer can at most fake results for their own monitors.
package agentapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"hawkeye/internal/agentproto"
	"hawkeye/internal/checks"
	"hawkeye/internal/metrics"
	"hawkeye/internal/plans"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/queue"
	"hawkeye/internal/results"
	"hawkeye/internal/runcheck"
	"hawkeye/internal/secrets"
	"hawkeye/internal/worker"
)

const (
	// MinAgentVersion is the oldest agent the server still serves.
	MinAgentVersion = "1.0"
	maxJobs         = 20
	maxWait         = 25 * time.Second
	maxResults      = 50
	pollEvery       = time.Second
	maxBody         = 1 << 20 // bytes: 50 results with their snapshots fit easily
	// unsupportedDelay is how long a job of a kind the agent can't run waits before it is offered again (step 4 shows "update the agent").
	unsupportedDelay = 5 * time.Minute
)

// Config is how jobs are leased: the same settings as the worker's (worker.Config).
type Config struct {
	Lease       time.Duration
	MaxAttempts int
}

type Handler struct {
	pool      *pgxpool.Pool
	box       *secrets.Box
	locations *privatelocations.Service
	finisher  *worker.Worker // records results exactly as our own workers do (worker.Finish)
	cfg       Config
	m         *metrics.Metrics
	log       *slog.Logger
}

// New builds the agent API. store is the same result store the worker uses (thresholds, incidents, re-check delay).
func New(pool *pgxpool.Pool, box *secrets.Box, locations *privatelocations.Service, store *results.Store, cfg Config, m *metrics.Metrics, log *slog.Logger) *Handler {
	if cfg.Lease <= 0 {
		cfg.Lease = 2 * time.Minute
	}
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = 3
	}
	fin := worker.New(pool, nil, store, worker.Config{Lease: cfg.Lease, MaxAttempts: cfg.MaxAttempts}, m, log)
	return &Handler{pool: pool, box: box, locations: locations, finisher: fin, cfg: cfg, m: m, log: log}
}

// Register adds the agent routes to e.
func (h *Handler) Register(e *echo.Echo) {
	g := e.Group("/api/v1/agent", middleware.BodyLimit(maxBody), h.authenticate, h.limitPerLocation())
	g.POST("/claim", h.claim)
	g.POST("/results", h.results)
	g.GET("/config", h.config)
}

func agentOf(c *echo.Context) privatelocations.Agent { return c.Get("agent").(privatelocations.Agent) }

func fail(c *echo.Context, status int, code, msg string) error {
	return c.JSON(status, map[string]any{"error": map[string]any{"code": code, "message": msg}})
}

// authenticate accepts only an agent key. An API key, a session or no key at all is refused, so a leaked agent key opens nothing else and
// nothing else opens these routes.
func (h *Handler) authenticate(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		raw, ok := strings.CutPrefix(c.Request().Header.Get("Authorization"), "Bearer ")
		if !ok || !privatelocations.LooksLikeKey(raw) {
			return fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "An agent key is required (Authorization: Bearer hka_…).")
		}
		hdr := c.Request().Header
		var caps []string
		for _, k := range strings.Split(hdr.Get(agentproto.HeaderCapabilities), ",") {
			if k = strings.TrimSpace(k); k != "" {
				caps = append(caps, k)
			}
		}
		a, err := h.locations.Authenticate(c.Request().Context(), raw, privatelocations.Report{Version: hdr.Get(agentproto.HeaderVersion),
			Hostname: hdr.Get(agentproto.HeaderHostname), Address: c.RealIP(), Capabilities: caps})
		switch {
		case errors.Is(err, privatelocations.ErrExpired):
			return fail(c, http.StatusUnauthorized, "KEY_EXPIRED", "This agent key has expired. Create a new one on the Private locations page.")
		case errors.Is(err, privatelocations.ErrInvalid):
			return fail(c, http.StatusUnauthorized, "UNAUTHORIZED", "This agent key is not valid: it was revoked, or its location was deleted.")
		case err != nil:
			return err
		}
		c.Set("agent", a)
		c.Set("capabilities", caps)
		return next(c)
	}
}

// limitPerLocation caps each location's requests (a long poll is one request per 25 seconds per agent; results come in batches), kept in
// memory so an agent never costs a rate-limiter query.
func (h *Handler) limitPerLocation() echo.MiddlewareFunc {
	return middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Store:               middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{Rate: 10, Burst: 60, ExpiresIn: time.Hour}),
		IdentifierExtractor: func(c *echo.Context) (string, error) { return agentOf(c).LocationID.String(), nil },
		DenyHandler: func(c *echo.Context, _ string, _ error) error {
			c.Response().Header().Set("Retry-After", "5")
			return fail(c, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests from this location. Slow down.")
		},
	})
}

func (h *Handler) config(c *echo.Context) error {
	return c.JSON(http.StatusOK, agentproto.Config{MinVersion: MinAgentVersion, MaxJobs: maxJobs, WaitSeconds: int(maxWait / time.Second), MaxResults: maxResults})
}

// tooOld reports whether an agent version is below MinAgentVersion (major.minor compared as numbers; a missing version is too old).
func tooOld(v string) bool {
	maj, min, ok := majorMinor(v)
	wantMaj, wantMin, _ := majorMinor(MinAgentVersion)
	return !ok || maj < wantMaj || maj == wantMaj && min < wantMin
}

func majorMinor(v string) (int, int, bool) {
	parts := strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	n := func(s string) (int, bool) {
		x := 0
		if s == "" || len(s) > 6 {
			return 0, false
		}
		for _, r := range s {
			if r < '0' || r > '9' {
				return 0, false
			}
			x = x*10 + int(r-'0')
		}
		return x, true
	}
	a, ok1 := n(parts[0])
	b, ok2 := n(parts[1])
	return a, b, ok1 && ok2
}

// claim leases up to the requested number of the location's due jobs, waiting up to the requested time (a long poll) when none is due.
func (h *Handler) claim(c *echo.Context) error {
	a := agentOf(c)
	ctx := c.Request().Context()
	if tooOld(c.Request().Header.Get(agentproto.HeaderVersion)) {
		return fail(c, http.StatusUpgradeRequired, "AGENT_TOO_OLD", "This agent is too old for HawkEye. Install version "+MinAgentVersion+" or newer.")
	}
	var in agentproto.ClaimRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&in); err != nil {
		return fail(c, http.StatusBadRequest, "INVALID_REQUEST", "The claim request is not valid JSON.")
	}
	p, err := plans.EffectivePlan(ctx, h.pool, a.OrganizationID)
	if err != nil {
		return err
	}
	switch {
	case p.MaxPrivateLocations == 0:
		h.m.AgentClaims.WithLabelValues("refused").Inc()
		return fail(c, http.StatusForbidden, "NOT_IN_PLAN", "Private locations are not included in this organization's plan.")
	case a.OverPlan:
		h.m.AgentClaims.WithLabelValues("refused").Inc()
		return fail(c, http.StatusForbidden, "NOT_IN_PLAN", "This location is beyond the number of private locations the organization's plan includes. "+
			"Upgrade, or delete another location.")
	}
	n := min(max(in.Max, 1), maxJobs)
	wait := min(max(time.Duration(in.WaitSeconds)*time.Second, 0), maxWait)
	caps, _ := c.Get("capabilities").([]string)
	deadline := time.Now().Add(wait)
	var out []agentproto.Job
	for {
		jobs, err := h.claimDue(ctx, a, caps, n)
		if err != nil {
			return err
		}
		out = jobs
		if len(out) > 0 || !time.Now().Add(pollEvery).Before(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return nil // the agent went away; anything it would have got stays queued
		case <-time.After(pollEvery):
		}
	}
	h.m.AgentClaims.WithLabelValues(map[bool]string{true: "jobs", false: "empty"}[len(out) > 0]).Inc()
	if out == nil {
		out = []agentproto.Job{}
	}
	return c.JSON(http.StatusOK, agentproto.ClaimResponse{Jobs: out})
}

// claimDue leases due jobs one at a time, as our workers do, and loads each one's check. A job that can't be run (deleted or paused monitor,
// credentials that can't be opened, a kind the agent doesn't support) is handled as the worker would, and not handed out.
func (h *Handler) claimDue(ctx context.Context, a privatelocations.Agent, caps []string, n int) ([]agentproto.Job, error) {
	var out []agentproto.Job
	for len(out) < n {
		job, dropped, err := queue.ClaimRegion(ctx, h.pool, a.Region(), h.cfg.Lease, h.cfg.MaxAttempts)
		if dropped > 0 {
			h.m.JobsDropped.Add(float64(dropped))
		}
		if err != nil {
			return out, err
		}
		if job == nil {
			break
		}
		spec, err := runcheck.Load(ctx, h.pool, h.box, job.MonitorID, 0)
		switch {
		case errors.Is(err, runcheck.ErrInactive), errors.Is(err, runcheck.ErrHeartbeat):
			_ = queue.Complete(ctx, h.pool, job.ID)
			continue
		case errors.Is(err, runcheck.ErrSetup):
			h.log.ErrorContext(ctx, "cannot prepare monitor for a private location", "monitor_id", job.MonitorID, "location_id", a.LocationID, "error", err)
			_ = queue.Release(ctx, h.pool, job.ID, time.Duration(job.Attempts)*5*time.Second)
			continue
		case err != nil:
			_ = queue.Release(ctx, h.pool, job.ID, time.Duration(job.Attempts)*5*time.Second)
			return out, err
		}
		if !slices.Contains(caps, spec.Kind) {
			_ = queue.Release(ctx, h.pool, job.ID, unsupportedDelay)
			continue
		}
		out = append(out, agentproto.Job{ID: job.ID, Attempt: job.Attempts, MonitorID: job.MonitorID, Recheck: job.Recheck,
			Lease: time.Now().Add(h.cfg.Lease), Spec: spec})
	}
	return out, nil
}

// results records the reported results whose leases this location still holds.
func (h *Handler) results(c *echo.Context) error {
	a := agentOf(c)
	ctx := c.Request().Context()
	var in agentproto.ResultsRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&in); err != nil {
		return fail(c, http.StatusBadRequest, "INVALID_REQUEST", "The results are not valid JSON.")
	}
	if len(in.Results) > maxResults {
		return fail(c, http.StatusRequestEntityTooLarge, "TOO_MANY_RESULTS", "Send at most 50 results at a time.")
	}
	out := agentproto.ResultsResponse{Rejected: []agentproto.Rejection{}}
	for _, rep := range in.Results {
		reject := func(reason string) {
			out.Rejected = append(out.Rejected, agentproto.Rejection{JobID: rep.JobID, Reason: reason})
			h.m.AgentResults.WithLabelValues(reason).Inc()
		}
		job, err := h.heldBy(ctx, a, rep.JobID, rep.Attempt)
		if errors.Is(err, pgx.ErrNoRows) {
			reject(agentproto.RejectStaleLease)
			continue
		}
		if err != nil {
			return err
		}
		res, ok := sanitize(rep.Result.Unwrap(), time.Now())
		if !ok {
			reject(agentproto.RejectInvalid)
			// The check ran but said nothing usable: put the job back so the next check isn't lost to this one.
			_ = queue.Release(ctx, h.pool, job.ID, 0)
			continue
		}
		res.Region, res.Recheck = a.Region(), job.Recheck
		if err := h.finisher.Finish(ctx, job, res); err != nil {
			h.m.AgentResults.WithLabelValues("error").Inc()
			h.log.ErrorContext(ctx, "could not record a private location's result", "monitor_id", job.MonitorID, "location_id", a.LocationID, "error", err)
			out.Rejected = append(out.Rejected, agentproto.Rejection{JobID: rep.JobID, Reason: "error"})
			continue
		}
		h.m.AgentResults.WithLabelValues("recorded").Inc()
		out.Recorded++
	}
	return c.JSON(http.StatusOK, out)
}

// heldBy returns the job if this location still holds the lease the report names: the job is the location's, running, not expired, and on
// the same attempt (a later claim, by this agent or another of the location's, makes the earlier lease stale).
func (h *Handler) heldBy(ctx context.Context, a privatelocations.Agent, id int64, attempt int) (*queue.Job, error) {
	j := queue.Job{ID: id, Attempts: attempt}
	err := h.pool.QueryRow(ctx, `SELECT monitor_id, recheck FROM check_jobs
		WHERE id = $1 AND region = $2 AND attempts = $3 AND status = 'running' AND locked_until > now()`, id, a.Region(), attempt).
		Scan(&j.MonitorID, &j.Recheck)
	if err != nil {
		return nil, err
	}
	return &j, nil
}

var (
	hex32 = regexp.MustCompile(`^[0-9a-f]{32}$`)
	hex16 = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

var categories = []string{"", checks.CatDNS, checks.CatConnect, checks.CatTLS, checks.CatTimeout, checks.CatRedirect, checks.CatBlocked,
	checks.CatHTTPStatus, checks.CatAssertion, checks.CatOther, checks.CatWorkflowConfig}

// sanitize bounds what an agent reported, so a broken or hostile agent can't store huge values, impossible times or another format's data.
// It reports false for a result too broken to record.
func sanitize(r checks.Result, now time.Time) (checks.Result, bool) {
	if r.CheckedAt.IsZero() || r.FinishedAt.Before(r.CheckedAt) || r.CheckedAt.Before(now.Add(-15*time.Minute)) || r.FinishedAt.After(now.Add(time.Minute)) ||
		r.FinishedAt.Sub(r.CheckedAt) > 10*time.Minute || !slices.Contains(categories, r.ErrorCategory) || r.Success && r.ErrorCategory != "" {
		return r, false
	}
	r.StatusCode = statusOrNil(r.StatusCode)
	r.ResponseTimeMs = msOrNil(r.ResponseTimeMs)
	r.ErrorSummary = cut(r.ErrorSummary, 500)
	r.FinalURL = cut(r.FinalURL, 2048)
	r.ContentType = cut(r.ContentType, 100)
	if !hex32.MatchString(r.TraceID) {
		r.TraceID = ""
	}
	if !hex16.MatchString(r.SpanID) {
		r.SpanID = ""
	}
	if r.CertExpiresAt != nil && (r.CertExpiresAt.Before(now.AddDate(-30, 0, 0)) || r.CertExpiresAt.After(now.AddDate(30, 0, 0))) {
		r.CertExpiresAt = nil
	}
	r.DNSAnswers = cutList(r.DNSAnswers, 50, 300)
	r.Timings = timings(r.Timings)
	r.Facts = facts(r.Facts)
	if r.Excerpt != nil {
		r.Excerpt.Text = cut(r.Excerpt.Text, 4096)
	}
	if len(r.Steps) > 10 {
		return r, false
	}
	if r.FailedStep < -1 || r.FailedStep >= max(len(r.Steps), 1) {
		r.FailedStep = -1
	}
	for i := range r.Steps {
		st := &r.Steps[i]
		if !slices.Contains(categories, st.ErrorCategory) {
			return r, false
		}
		st.Name, st.ErrorSummary = cut(st.Name, 100), cut(st.ErrorSummary, 500)
		st.StatusCode, st.ResponseTimeMs, st.Timings, st.Facts = statusOrNil(st.StatusCode), msOrNil(st.ResponseTimeMs), timings(st.Timings), facts(st.Facts)
		st.Method, st.Host, st.Path = cut(st.Method, 10), cut(st.Host, 255), cut(st.Path, 2048)
		if !hex16.MatchString(st.SpanID) {
			st.SpanID = ""
		}
	}
	return r, true
}

func statusOrNil(p *int) *int {
	if p == nil || *p < 100 || *p > 599 {
		return nil
	}
	return p
}

func msOrNil(p *int) *int {
	if p == nil || *p < 0 || *p > 600000 {
		return nil
	}
	return p
}

func timings(t *checks.Timings) *checks.Timings {
	if t == nil {
		return nil
	}
	clamp := func(v int) int { return min(max(v, 0), 32767) }
	return &checks.Timings{DNSMs: clamp(t.DNSMs), ConnectMs: clamp(t.ConnectMs), TLSMs: clamp(t.TLSMs), WaitMs: clamp(t.WaitMs), Redirects: clamp(t.Redirects)}
}

func facts(f *checks.ResponseFacts) *checks.ResponseFacts {
	if f == nil {
		return nil
	}
	g := *f
	if g.StatusCode != 0 && (g.StatusCode < 100 || g.StatusCode > 599) {
		g.StatusCode = 0
	}
	g.FinalURL, g.ContentType, g.ServerAddr, g.CertIssuer = cut(g.FinalURL, 2048), cut(g.ContentType, 100), cut(g.ServerAddr, 64), cut(g.CertIssuer, 200)
	if len(g.Headers) > 20 {
		g.Headers = g.Headers[:20]
	}
	hs := make([]checks.Header, 0, len(g.Headers))
	for _, h := range g.Headers {
		hs = append(hs, checks.Header{Name: cut(h.Name, 100), Value: cut(h.Value, 500)})
	}
	g.Headers = hs
	g.Timings = timings(g.Timings)
	return &g
}

func cutList(in []string, n, each int) []string {
	if len(in) > n {
		in = in[:n]
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, cut(s, each))
	}
	return out
}

// cut keeps at most n bytes of s, at a character boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8Valid(s) {
		s = s[:len(s)-1]
	}
	return s
}

func utf8Valid(s string) bool { return strings.ToValidUTF8(s, "�") == s }
