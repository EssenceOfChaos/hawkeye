// Package agent is HawkEye's private location agent (cmd/agent, docs/plan-private-locations.md). It runs inside a customer's network, claims
// its location's check jobs from HawkEye over outbound HTTPS, runs them with the same code as HawkEye's own workers (internal/checks), and
// reports the results. It opens no port to the internet; the optional health endpoint is for the customer's own orchestrator.
//
// What the agent may reach is decided here, on the customer's machine (Rules), not by HawkEye's server.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hawkeye/internal/agentproto"
	"hawkeye/internal/checks"
	"hawkeye/internal/checkspec"
)

// Version is this agent's version, set at build time (-ldflags "-X hawkeye/internal/agent.Version=1.2.3"). A build without it calls itself a
// development build of the protocol version it speaks, which the server accepts.
var Version = agentproto.Version + ".0-dev"

// Capabilities are the check kinds this agent runs.
var Capabilities = []string{checkspec.KindHTTP, checkspec.KindWorkflow, checkspec.KindTCP, checkspec.KindDNS}

const (
	defaultWait        = 25 * time.Second
	defaultMaxJobs     = 20
	defaultMaxResults  = 50
	configRefresh      = time.Hour
	flushAfter         = 500 * time.Millisecond
	reportAttempts     = 5
	maxBackoff         = 30 * time.Second
	refusedBackoff     = 5 * time.Minute // a plan without private locations, or an agent too old: nothing will change for a while
	unauthorizedPause  = time.Minute
	healthyWithin      = 90 * time.Second // the server marks a location offline after the same time
	shutdownGrace      = 30 * time.Second
	maxErrorBodyLength = 4 << 10
)

// Options configure an Agent. URL and Key are required.
type Options struct {
	URL         string // HawkEye's base URL, such as https://hawkeye.observer
	Key         string // the location's agent key, hka_…
	Concurrency int    // checks run at once; default 10
	Hostname    string // shown to the customer on the Private locations page
	Rules       Rules
	Client      *http.Client    // for HawkEye's API; default: a client with sensible timeouts that honors HTTPS_PROXY
	Checker     *checks.Checker // default: one built from Rules
	Log         *slog.Logger
	// Wait is the longest long poll to ask for, capped by the server's config. Tests shorten it.
	Wait time.Duration
}

type Agent struct {
	o       Options
	checker *checks.Checker
	slots   chan struct{}
	results chan pending
	log     *slog.Logger

	mu          sync.Mutex
	cfg         agentproto.Config
	lastContact time.Time
	lastProblem string

	running  atomic.Int64
	recorded atomic.Int64
}

// pending is a finished check waiting to be reported, with the lease that must still be held when it arrives.
type pending struct {
	report agentproto.Report
	lease  time.Time
}

func New(o Options) (*Agent, error) {
	if o.URL == "" || o.Key == "" {
		return nil, errors.New("the HawkEye URL and an agent key are required")
	}
	o.URL = strings.TrimSuffix(o.URL, "/")
	if o.Concurrency <= 0 {
		o.Concurrency = 10
	}
	if o.Wait <= 0 {
		o.Wait = defaultWait
	}
	if o.Log == nil {
		o.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if o.Client == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.ResponseHeaderTimeout = 0 // a long poll answers late on purpose; the client timeout below bounds it
		o.Client = &http.Client{Transport: t, Timeout: o.Wait + 30*time.Second}
	}
	checker := o.Checker
	if checker == nil {
		checker = checks.NewChecker(o.Rules.SafeHTTP()).WithTCP(checks.TCPConfig{AnyPort: true})
	}
	return &Agent{
		o: o, checker: checker, log: o.Log,
		slots:   make(chan struct{}, o.Concurrency),
		results: make(chan pending, o.Concurrency*2),
		cfg:     agentproto.Config{MaxJobs: defaultMaxJobs, WaitSeconds: int(defaultWait / time.Second), MaxResults: defaultMaxResults},
	}, nil
}

// Run claims and runs checks until ctx ends, then finishes the checks under way (for up to 30 seconds), reports them and returns.
func (a *Agent) Run(ctx context.Context) error {
	a.log.Info("HawkEye agent starting", "version", Version, "url", a.o.URL, "concurrency", a.o.Concurrency, "allow_list", a.o.Rules.Restricted())
	if !a.o.Rules.Restricted() {
		a.log.Warn("HAWKEYE_AGENT_ALLOW is not set: checks may reach any address on this network except cloud metadata and loopback. " +
			"Setting it to the networks or hosts you monitor is recommended.")
	}
	// Checks keep running for a while after ctx ends, so a restart doesn't throw away work that is almost done.
	checkCtx, stopChecks := context.WithCancel(context.WithoutCancel(ctx))
	defer stopChecks()

	reporterDone := make(chan struct{})
	go func() { defer close(reporterDone); a.reportLoop() }()

	a.refreshConfig(ctx)
	nextConfig := time.Now().Add(configRefresh)
	var inflight sync.WaitGroup
	backoff := time.Duration(0)
	for ctx.Err() == nil {
		if time.Now().After(nextConfig) {
			a.refreshConfig(ctx)
			nextConfig = time.Now().Add(configRefresh)
		}
		n := a.takeSlots(ctx)
		if n == 0 {
			break
		}
		jobs, pause, err := a.claim(ctx, n)
		for range n - len(jobs) {
			<-a.slots
		}
		for _, j := range jobs {
			inflight.Add(1)
			go func() {
				defer inflight.Done()
				defer func() { <-a.slots }()
				a.runJob(checkCtx, j)
			}()
		}
		switch {
		case ctx.Err() != nil:
		case err != nil:
			backoff = min(max(2*backoff, time.Second), maxBackoff)
			if pause > 0 {
				backoff = pause
			}
			a.problem(err)
			sleep(ctx, backoff)
		default:
			backoff = 0
		}
	}

	a.log.Info("stopping: finishing the checks under way", "running", a.running.Load())
	done := make(chan struct{})
	go func() { inflight.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(shutdownGrace):
		stopChecks()
		<-done
	}
	close(a.results)
	<-reporterDone
	a.log.Info("stopped")
	return nil
}

// takeSlots waits for at least one free slot and takes as many more as are free, up to the server's per-claim maximum.
func (a *Agent) takeSlots(ctx context.Context) int {
	select {
	case a.slots <- struct{}{}:
	case <-ctx.Done():
		return 0
	}
	n, limit := 1, a.config().MaxJobs
	for ; n < limit; n++ {
		select {
		case a.slots <- struct{}{}:
		default:
			return n
		}
	}
	return n
}

func (a *Agent) config() agentproto.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *Agent) refreshConfig(ctx context.Context) {
	var cfg agentproto.Config
	if _, err := a.call(ctx, http.MethodGet, agentproto.PathConfig, nil, &cfg); err != nil {
		a.log.Warn("could not read HawkEye's agent settings; using the defaults", "error", err)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if cfg.MaxJobs > 0 {
		a.cfg.MaxJobs = cfg.MaxJobs
	}
	if cfg.MaxResults > 0 {
		a.cfg.MaxResults = cfg.MaxResults
	}
	if cfg.WaitSeconds > 0 {
		a.cfg.WaitSeconds = cfg.WaitSeconds
	}
	a.cfg.MinVersion = cfg.MinVersion
}

// claim asks for up to n jobs. pause is how long to wait before asking again when HawkEye said so (or refused for a reason that won't pass soon).
func (a *Agent) claim(ctx context.Context, n int) (jobs []agentproto.Job, pause time.Duration, err error) {
	wait := min(a.o.Wait, time.Duration(a.config().WaitSeconds)*time.Second)
	var out agentproto.ClaimResponse
	pause, err = a.call(ctx, http.MethodPost, agentproto.PathClaim, agentproto.ClaimRequest{Max: n, WaitSeconds: int(wait / time.Second)}, &out)
	if err != nil {
		return nil, pause, err
	}
	if len(out.Jobs) > n {
		out.Jobs = out.Jobs[:n] // never more than was asked for; the rest come back when their leases expire
	}
	return out.Jobs, 0, nil
}

// runJob runs one check and queues its result. A check stops at its lease: a result after that would be dropped.
func (a *Agent) runJob(ctx context.Context, j agentproto.Job) {
	a.running.Add(1)
	defer a.running.Add(-1)
	ctx, cancel := context.WithDeadline(ctx, j.Lease)
	defer cancel()
	if j.Recheck {
		ctx = checks.WithFresh(ctx) // a re-check confirms a change of health, so it opens its own connection
	}
	defer func() {
		if p := recover(); p != nil {
			a.log.Error("a check failed unexpectedly", "monitor_id", j.MonitorID, "panic", fmt.Sprint(p))
		}
	}()
	res, err := checkspec.Execute(ctx, a.checker, j.Spec)
	if err != nil {
		// Shutting down, past the lease, or a spec this agent can't read: say nothing, and the job runs again when its lease expires.
		if ctx.Err() == nil {
			a.log.Error("could not run a check", "monitor_id", j.MonitorID, "kind", j.Spec.Kind, "error", err)
		}
		return
	}
	a.results <- pending{report: agentproto.Report{JobID: j.ID, Attempt: j.Attempt, Result: agentproto.Wrap(res)}, lease: j.Lease}
}

// reportLoop sends finished checks in batches: as soon as a batch is full, or shortly after the first result of one arrives.
func (a *Agent) reportLoop() {
	var batch []pending
	var flush <-chan time.Time
	for {
		select {
		case p, ok := <-a.results:
			if !ok {
				a.send(batch)
				return
			}
			batch = append(batch, p)
			if len(batch) >= a.config().MaxResults {
				a.send(batch)
				batch, flush = nil, nil
			} else if flush == nil {
				flush = time.After(flushAfter)
			}
		case <-flush:
			a.send(batch)
			batch, flush = nil, nil
		}
	}
}

// send reports a batch, retrying while the leases last. Results whose lease has passed are dropped: HawkEye would refuse them.
func (a *Agent) send(batch []pending) {
	backoff := time.Second
	for attempt := 1; len(batch) > 0; attempt++ {
		now := time.Now()
		live := batch[:0]
		for _, p := range batch {
			if p.lease.After(now) {
				live = append(live, p)
			}
		}
		if dropped := len(batch) - len(live); dropped > 0 {
			a.log.Warn("results not sent before their leases ended were dropped", "count", dropped)
		}
		batch = live
		if len(batch) == 0 {
			return
		}
		req := agentproto.ResultsRequest{Results: make([]agentproto.Report, len(batch))}
		for i, p := range batch {
			req.Results[i] = p.report
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		var out agentproto.ResultsResponse
		pause, err := a.call(ctx, http.MethodPost, agentproto.PathResults, req, &out)
		cancel()
		if err == nil {
			a.recorded.Add(int64(out.Recorded))
			for _, r := range out.Rejected {
				a.log.Warn("HawkEye did not record a result", "job_id", r.JobID, "reason", r.Reason)
			}
			return
		}
		a.problem(err)
		if attempt >= reportAttempts {
			a.log.Error("results dropped after repeated failures to send them", "count", len(batch), "error", err)
			return
		}
		time.Sleep(max(pause, backoff))
		backoff = min(2*backoff, maxBackoff)
	}
}

// apiError is a refusal from HawkEye, with its code and message.
type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string {
	if e.message != "" {
		return fmt.Sprintf("HawkEye answered %d %s: %s", e.status, e.code, e.message)
	}
	return fmt.Sprintf("HawkEye answered %d", e.status)
}

// call sends one request to HawkEye's agent API. On a refusal it returns how long HawkEye asked the agent to wait, if it did.
func (a *Agent) call(ctx context.Context, method, path string, in, out any) (time.Duration, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.o.URL+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+a.o.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "HawkEye-Agent/"+Version)
	req.Header.Set(agentproto.HeaderVersion, Version)
	req.Header.Set(agentproto.HeaderCapabilities, strings.Join(Capabilities, ","))
	if a.o.Hostname != "" {
		req.Header.Set(agentproto.HeaderHostname, a.o.Hostname)
	}
	resp, err := a.o.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		a.contact()
		return 0, json.NewDecoder(resp.Body).Decode(out)
	}
	var e struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyLength))
	_ = json.Unmarshal(raw, &e)
	apiErr := &apiError{status: resp.StatusCode, code: e.Error.Code, message: e.Error.Message}
	switch resp.StatusCode {
	case http.StatusUpgradeRequired, http.StatusForbidden:
		a.contact() // HawkEye is reachable and knows this location; it just won't hand out work
		return refusedBackoff, apiErr
	case http.StatusUnauthorized:
		return unauthorizedPause, apiErr
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			return min(time.Duration(s)*time.Second, refusedBackoff), apiErr
		}
	}
	return 0, apiErr
}

func (a *Agent) contact() {
	a.mu.Lock()
	a.lastContact, a.lastProblem = time.Now(), ""
	a.mu.Unlock()
}

// problem logs a failure to talk to HawkEye, once per kind of failure in a row, so an outage doesn't fill the log.
func (a *Agent) problem(err error) {
	msg := err.Error()
	a.mu.Lock()
	repeat := msg == a.lastProblem
	a.lastProblem = msg
	a.mu.Unlock()
	if repeat {
		return
	}
	var apiErr *apiError
	switch {
	case errors.As(err, &apiErr) && apiErr.status == http.StatusUpgradeRequired:
		a.log.Error("this agent is too old for HawkEye: install the latest version", "version", Version, "detail", apiErr.message)
	case errors.As(err, &apiErr) && apiErr.status == http.StatusUnauthorized:
		a.log.Error("HawkEye refused the agent key: check HAWKEYE_AGENT_KEY, or create a new key on the Private locations page", "detail", apiErr.message)
	default:
		a.log.Warn("could not reach HawkEye; retrying", "error", err)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// Health is what the health endpoint reports.
type Health struct {
	Healthy     bool       `json:"healthy"`
	Version     string     `json:"version"`
	LastContact *time.Time `json:"last_contact"`
	Running     int64      `json:"running"`
	Recorded    int64      `json:"recorded"`
}

func (a *Agent) Health() Health {
	a.mu.Lock()
	defer a.mu.Unlock()
	h := Health{Version: Version, Running: a.running.Load(), Recorded: a.recorded.Load()}
	if !a.lastContact.IsZero() {
		t := a.lastContact
		h.LastContact = &t
		h.Healthy = time.Since(t) < healthyWithin
	}
	return h
}

// HealthHandler answers 200 while HawkEye has been reachable in the last 90 seconds, otherwise 503: the same rule HawkEye uses to call a
// location offline.
func (a *Agent) HealthHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
			return
		}
		h := a.Health()
		w.Header().Set("Content-Type", "application/json")
		if !h.Healthy {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(h)
	})
}
