package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	promtest "github.com/prometheus/client_golang/prometheus/testutil"

	"hawkeye/internal/agent"
	"hawkeye/internal/agentapi"
	"hawkeye/internal/checks"
	"hawkeye/internal/config"
	"hawkeye/internal/database"
	"hawkeye/internal/incidents"
	"hawkeye/internal/metrics"
	"hawkeye/internal/plans"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/queue"
	"hawkeye/internal/results"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/scheduler"
	"hawkeye/internal/secrets"
	"hawkeye/internal/worker"
)

// ---- agents

// agentOpts drives private location agents (docs/plan-private-locations.md) against the real agent API: each simulated agent is the real
// internal/agent, long-polling /api/v1/agent/claim on a local server with production's timeouts, while the real scheduler queues their jobs,
// the sweeper watches for silent locations and our own worker runs the -base monitors.
type agentOpts struct {
	agents, perAgent, interval  int
	base, baseInterval          int
	concurrency, agentConc      int
	apiConns                    int
	duration, warmup, latency   time.Duration
	startSpread                 time.Duration
	schedBatch, schedQueueDepth int
}

func parseAgents(args []string) *agentOpts {
	o := &agentOpts{}
	fs := flag.NewFlagSet("agents", flag.ExitOnError)
	fs.IntVar(&o.agents, "agents", 300, "private locations, each with one agent (each on its own Pro organization)")
	fs.IntVar(&o.perAgent, "per-agent", 10, "monitors per location")
	fs.IntVar(&o.interval, "interval", 60, "check interval of the locations' monitors, seconds")
	fs.IntVar(&o.base, "base", 0, "monitors checked by HawkEye's own worker at the same time, standing in for everyone else's load")
	fs.IntVar(&o.baseInterval, "base-interval", 60, "check interval of the -base monitors, seconds")
	fs.IntVar(&o.concurrency, "concurrency", 10, "WORKER_CONCURRENCY of our worker (production: 10)")
	fs.IntVar(&o.agentConc, "agent-concurrency", 10, "HAWKEYE_AGENT_CONCURRENCY of each agent (the agent's default: 10)")
	fs.IntVar(&o.apiConns, "api-conns", 20, "DB_MAX_CONNS of the API process serving the agents (production: 20)")
	fs.DurationVar(&o.duration, "duration", 5*time.Minute, "measured run time, after the warm-up")
	fs.DurationVar(&o.warmup, "warmup", 0, "unmeasured start-up time (default: two intervals)")
	fs.DurationVar(&o.latency, "latency", 150*time.Millisecond, "typical response time of the fake site the agents check")
	fs.DurationVar(&o.startSpread, "start-spread", 20*time.Second, "agents start at random times over this long, as real ones do")
	fs.IntVar(&o.schedBatch, "scheduler-batch", 200, "SCHEDULER_BATCH")
	fs.IntVar(&o.schedQueueDepth, "queue-max-depth", 1000, "QUEUE_MAX_DEPTH")
	_ = fs.Parse(args)
	if o.warmup == 0 {
		o.warmup = 2 * time.Duration(max(o.interval, o.baseInterval)) * time.Second
	}
	return o
}

// requestLog keeps how long each agent API request took, by route, and the statuses that weren't 200.
type requestLog struct {
	mu        sync.Mutex
	measuring bool
	took      map[string][]float64 // seconds
	statuses  map[string]int       // "route status" for non-200 answers
}

func (l *requestLog) middleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		start := time.Now()
		err := next(c)
		_, status := echo.ResolveResponseStatus(c.Response(), err)
		route := c.Request().URL.Path[strings.LastIndex(c.Request().URL.Path, "/")+1:]
		l.mu.Lock()
		if l.measuring {
			l.took[route] = append(l.took[route], time.Since(start).Seconds())
			if status != http.StatusOK {
				l.statuses[fmt.Sprintf("%s %d", route, status)]++
			}
		}
		l.mu.Unlock()
		return err
	}
}

func (o *agentOpts) run(ctx context.Context, dsn string) error {
	workerConns := config.Config{WorkerConcurrency: o.concurrency, DBMaxConns: 20}.WorkerPoolConns()
	pool, err := database.Connect(ctx, dsn, workerConns, 10*time.Second, database.Limits{}) // the worker's pool; also seeds
	if err != nil {
		return err
	}
	defer pool.Close()
	apiPool, err := database.Connect(ctx, dsn, int32(o.apiConns), 10*time.Second, database.Limits{}) // the API's pool, which serves the agents
	if err != nil {
		return err
	}
	defer apiPool.Close()
	if err := allowInterval(ctx, pool, min(o.interval, o.baseInterval)); err != nil {
		return fmt.Errorf("allow %ds interval: %w", o.interval, err)
	}
	if o.interval < 60 { // the agents' organizations are on Pro, whose minimum is 60 s; allowInterval lowers only Agency's
		if _, err := pool.Exec(ctx, `UPDATE plans SET minimum_check_interval_seconds = $1 WHERE code = 'pro'`, o.interval); err != nil {
			return err
		}
	}

	site := (&liveOpts{latency: o.latency, slowLatency: o.latency}).fakeSite()
	defer site.Close()
	locs := privatelocations.NewService(pool, plans.NewService("http://localhost"))
	var user uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash) VALUES ('load@example.com', 'x') RETURNING id`).Scan(&user); err != nil {
		return err
	}
	keys := make([]string, o.agents)
	fmt.Printf("agents: creating %d locations with %d monitors each...\n", o.agents, o.perAgent)
	for i := range o.agents {
		org, err := newOrg(ctx, pool, fmt.Sprintf("customer %d", i+1), "pro")
		if err != nil {
			return err
		}
		loc, key, err := locs.Create(ctx, org, user, "Office")
		if err != nil {
			return fmt.Errorf("location: %w", err)
		}
		keys[i] = key
		if _, err := pool.Exec(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, timeout_seconds, next_check_at, private_location_ids)
			SELECT $1, 'inside ' || g, $2 || '/ok?m=' || g, $3::int, 10, now() + random() * make_interval(secs => $3::int), ARRAY[$4::uuid]
			FROM generate_series(1, $5) g`, org, site.URL, o.interval, loc.ID, o.perAgent); err != nil {
			return fmt.Errorf("seed monitors: %w", err)
		}
	}
	if o.base > 0 {
		org, err := newOrg(ctx, pool, "everyone else", "agency")
		if err != nil {
			return err
		}
		lo := &liveOpts{timeout: 10}
		if err := lo.seed(ctx, pool, site.URL, org, o.base, o.baseInterval); err != nil {
			return fmt.Errorf("seed base monitors: %w", err)
		}
	}

	nominal := float64(o.agents*o.perAgent)/float64(o.interval) + float64(o.base)/float64(o.baseInterval)
	fmt.Printf("agents: %d agents x %d monitors at %ds, %d monitors on our worker at %ds: %.1f checks/s nominal\n",
		o.agents, o.perAgent, o.interval, o.base, o.baseInterval, nominal)
	fmt.Printf("        API pool %d connections, worker pool %d; warm-up %v, measuring %v. Everything runs on this machine, agents included.\n",
		o.apiConns, workerConns, o.warmup, o.duration)

	quiet := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	m, apiM := metrics.New(), metrics.New()
	box, err := secrets.NewFromPassphrase("load-test-only")
	if err != nil {
		return err
	}
	thresholds := checks.Thresholds{Failure: 2, Recovery: 2}
	reqs := &requestLog{took: map[string][]float64{}, statuses: map[string]int{}}
	e := echo.New()
	e.Use(reqs.middleware)
	agentapi.New(apiPool, box, privatelocations.NewService(apiPool, plans.NewService("http://localhost")),
		results.NewStore(apiPool, thresholds, incidents.Engine{}), agentapi.Config{Lease: 2 * time.Minute, MaxAttempts: 3}, apiM, quiet).Register(e)

	// The API's real server settings (cmd/api): a long poll must finish inside the write timeout.
	var open, maxOpen atomic.Int64
	api := httptest.NewUnstartedServer(e)
	api.Config.ReadTimeout, api.Config.WriteTimeout, api.Config.IdleTimeout = 15*time.Second, 35*time.Second, 60*time.Second
	api.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		switch s {
		case http.StateNew:
			if n := open.Add(1); n > maxOpen.Load() {
				maxOpen.Store(n)
			}
		case http.StateClosed, http.StateHijacked:
			open.Add(-1)
		}
	}
	api.Start()
	defer api.Close()

	loopback := safehttp.Config{AllowIP: func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") }, AllowPort: func(int) bool { return true }}
	sched := scheduler.New(pool, scheduler.Config{Interval: time.Second, Batch: o.schedBatch, MaxQueueDepth: o.schedQueueDepth}, m, quiet)
	w := worker.New(pool, checks.NewChecker(loopback), results.NewStore(pool, thresholds, incidents.Engine{}), worker.Config{Concurrency: o.concurrency}, m, quiet)
	sweeper := privatelocations.NewSweeper(pool, m, quiet)

	runCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for _, f := range []func(context.Context){sched.Run, w.Run, sweeper.Run} {
		wg.Go(func() { f(runCtx) })
	}
	rules, err := agent.ParseRules("127.0.0.1", "")
	if err != nil {
		cancel()
		return err
	}
	var agentErrs atomic.Int64
	for i, key := range keys {
		a, err := agent.New(agent.Options{URL: api.URL, Key: key, Concurrency: o.agentConc, Hostname: fmt.Sprintf("load-%d", i+1), Rules: rules, Log: quiet})
		if err != nil {
			cancel()
			wg.Wait()
			return err
		}
		delay := time.Duration(mrand.Int64N(int64(o.startSpread) + 1))
		wg.Go(func() {
			select {
			case <-runCtx.Done():
				return
			case <-time.After(delay):
			}
			if err := a.Run(runCtx); err != nil {
				agentErrs.Add(1)
			}
		})
	}

	var mu sync.Mutex
	var samples []sample
	var acquired []float64
	measuring := false
	wg.Go(func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-t.C:
			}
			q, err := queue.Snapshot(runCtx, pool)
			if err != nil {
				continue
			}
			mu.Lock()
			if measuring {
				samples = append(samples, sample{queued: q.Queued, running: q.Running, oldest: q.OldestRunnable})
				acquired = append(acquired, float64(apiPool.Stat().AcquiredConns()))
			}
			mu.Unlock()
		}
	})

	select {
	case <-ctx.Done():
	case <-time.After(o.warmup):
	}
	var start time.Time
	if err := pool.QueryRow(ctx, `SELECT now()`).Scan(&start); err != nil {
		cancel()
		wg.Wait()
		return err
	}
	before, _ := readDBStats(ctx, pool)
	apiBefore := apiPool.Stat()
	counters := func() map[string]float64 {
		c := map[string]float64{}
		for _, o := range []string{"jobs", "empty", "refused"} {
			c["claim "+o] = promtest.ToFloat64(apiM.AgentClaims.WithLabelValues(o))
		}
		for _, o := range []string{"recorded", "stale_lease", "invalid", "error"} {
			c["result "+o] = promtest.ToFloat64(apiM.AgentResults.WithLabelValues(o))
		}
		c["offline"] = promtest.ToFloat64(m.PrivateLocationTransitions.WithLabelValues("offline"))
		c["missed"], c["dropped"], c["reclaimed"] = promtest.ToFloat64(m.Missed), promtest.ToFloat64(m.JobsDropped), promtest.ToFloat64(m.JobsReclaimed)
		return c
	}
	c0 := counters()
	mu.Lock()
	measuring = true
	mu.Unlock()
	reqs.mu.Lock()
	reqs.measuring = true
	reqs.mu.Unlock()
	fmt.Printf("        warm-up done (%d connections open), measuring...\n", open.Load())

	select {
	case <-ctx.Done():
	case <-time.After(o.duration):
	}
	bg := context.WithoutCancel(ctx)
	var end time.Time
	_ = pool.QueryRow(bg, `SELECT now()`).Scan(&end)
	after, _ := readDBStats(bg, pool)
	apiAfter := apiPool.Stat()
	c1 := counters()
	reqs.mu.Lock()
	reqs.measuring = false
	reqs.mu.Unlock()
	openAtEnd := open.Load()
	cancel()
	wg.Wait()

	window := end.Sub(start).Seconds()
	fmt.Printf("\nTimeliness (gap between the starts of consecutive checks of one monitor; 'late' is more than 1.5x the interval)\n\n")
	fmt.Printf("| run by | interval | monitors | checks/s achieved | of nominal | gap p50 | gap p95 | gap p99 | gap max | late |\n|---|---|---|---|---|---|---|---|---|---|\n")
	rows, err := pool.Query(bg, `WITH r AS (
			SELECT r.monitor_id, r.region LIKE 'pl:%' AS agent, m.check_interval_seconds AS iv, r.checked_at,
				extract(epoch FROM r.checked_at - lag(r.checked_at) OVER (PARTITION BY r.monitor_id, r.region ORDER BY r.checked_at))::float8 AS gap
			FROM check_results r JOIN monitors m ON m.id = r.monitor_id WHERE r.checked_at < $2)
		SELECT agent, iv, count(DISTINCT monitor_id), count(*) FILTER (WHERE checked_at >= $1),
			COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY gap) FILTER (WHERE checked_at >= $1), 0),
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY gap) FILTER (WHERE checked_at >= $1), 0),
			COALESCE(percentile_cont(0.99) WITHIN GROUP (ORDER BY gap) FILTER (WHERE checked_at >= $1), 0),
			COALESCE(max(gap) FILTER (WHERE checked_at >= $1), 0),
			COALESCE(count(*) FILTER (WHERE checked_at >= $1 AND gap > iv * 1.5)::float8 / NULLIF(count(gap) FILTER (WHERE checked_at >= $1), 0), 0)
		FROM r GROUP BY agent, iv ORDER BY agent DESC, iv`, start, end)
	if err != nil {
		return err
	}
	for rows.Next() {
		var byAgent bool
		var iv, mons, n int
		var p50, p95, p99, mx, late float64
		if err := rows.Scan(&byAgent, &iv, &mons, &n, &p50, &p95, &p99, &mx, &late); err != nil {
			rows.Close()
			return err
		}
		who := map[bool]string{true: "agents", false: "our worker"}[byAgent]
		got, want := float64(n)/window, float64(mons)/float64(iv)
		fmt.Printf("| %s | %ds | %d | %.2f | %.0f%% | %.1fs | %.1fs | %.1fs | %.1fs | %.2f%% |\n", who, iv, mons, got, got/want*100, p50, p95, p99, mx, late*100)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	fmt.Printf("\nAgent API (requests that finished during the measured window)\n\n| request | count | per second | p50 | p95 | max |\n|---|---|---|---|---|---|\n")
	for _, route := range []string{"claim", "results", "config"} {
		ds := reqs.took[route]
		fmt.Printf("| %s | %d | %.1f | %.2fs | %.2fs | %.2fs |\n", route, len(ds), float64(len(ds))/window, pct(ds, 0.5), pct(ds, 0.95), pct(ds, 1))
	}
	var refusals []string
	for k, n := range reqs.statuses {
		refusals = append(refusals, fmt.Sprintf("%s: %d", k, n))
	}
	slices.Sort(refusals)
	d := func(k string) float64 { return c1[k] - c0[k] }
	fmt.Printf("\n| measure | value |\n|---|---|\n")
	fmt.Printf("| claims: with jobs / empty (a long poll that found nothing) / refused | %.0f / %.0f / %.0f |\n", d("claim jobs"), d("claim empty"), d("claim refused"))
	fmt.Printf("| results: recorded / stale lease / invalid / error | %.0f / %.0f / %.0f / %.0f |\n", d("result recorded"), d("result stale_lease"),
		d("result invalid"), d("result error"))
	fmt.Printf("| answers other than 200 | %s |\n", map[bool]string{true: "none", false: strings.Join(refusals, ", ")}[len(refusals) == 0])
	fmt.Printf("| locations marked offline (should be 0) | %.0f |\n| agents that stopped with an error | %d |\n", d("offline"), agentErrs.Load())
	fmt.Printf("| open connections: at the end / max | %d / %d |\n", openAtEnd, maxOpen.Load())
	fmt.Printf("| API pool connections in use, p95 / max | %.0f / %.0f (of %d) |\n", pct(acquired, 0.95), pct(acquired, 1), o.apiConns)
	fmt.Printf("| API pool: waits for a connection | %d (avg acquire %v) |\n", apiAfter.EmptyAcquireCount()-apiBefore.EmptyAcquireCount(), avgAcquire(apiBefore, apiAfter))

	var maxQ int
	var oldest []float64
	for _, s := range samples {
		maxQ = max(maxQ, s.queued)
		oldest = append(oldest, s.oldest.Seconds())
	}
	fmt.Printf("| queued jobs, max (all regions and locations) | %d |\n| oldest queued job, p95 / max | %.1fs / %.1fs |\n", maxQ, pct(oldest, 0.95), pct(oldest, 1))
	fmt.Printf("| missed checks / jobs dropped / reclaimed | %.0f / %.0f / %.0f |\n", d("missed"), d("dropped"), d("reclaimed"))
	fmt.Printf("| DB commits/s | %.1f |\n| DB rows written/s (insert+update+delete) | %.1f |\n", float64(after.commits-before.commits)/window,
		float64((after.inserted-before.inserted)+(after.updated-before.updated)+(after.deleted-before.deleted))/window)
	return nil
}
