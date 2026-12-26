package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/checks"
	"hawkeye/internal/config"
	"hawkeye/internal/database"
	"hawkeye/internal/email"
	"hawkeye/internal/incidents"
	"hawkeye/internal/metrics"
	"hawkeye/internal/notifications"
	"hawkeye/internal/results"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/scheduler"
	"hawkeye/internal/worker"
)

// ---- detect

// detectOpts measures how long an outage takes to reach an alert: the real scheduler, worker (with re-checks), incident engine and alert
// dispatcher run against a fake site whose pages go down at random moments, and each outage is timed from the moment its page started failing
// to the first failed check, the incident opening, the outage alert being sent, and (after the page is back) the recovery alert being sent.
// Short outages show which blips alert at each interval.
type detectOpts struct {
	intervals     []int
	outages       []time.Duration
	per, base     int
	concurrency   int
	recheck       time.Duration
	latency       time.Duration
	failure, recv int
}

func parseDetect(args []string) *detectOpts {
	o := &detectOpts{}
	var intervals, outages string
	fs := flag.NewFlagSet("detect", flag.ExitOnError)
	fs.StringVar(&intervals, "intervals", "15,30,60", "check intervals to compare, seconds")
	fs.StringVar(&outages, "outages", "8s,20s,3m", "how long each outage lasts (short ones are blips: does a check catch them, and do they alert?)")
	fs.IntVar(&o.per, "per", 50, "monitors for each interval and outage length")
	fs.IntVar(&o.base, "base", 0, "extra healthy monitors at 60 s, standing in for everyone else's load")
	fs.IntVar(&o.concurrency, "concurrency", 30, "WORKER_CONCURRENCY (production: 30)")
	fs.DurationVar(&o.recheck, "recheck", 15*time.Second, "RECHECK_DELAY (production: 15s)")
	fs.DurationVar(&o.latency, "latency", 100*time.Millisecond, "typical response time of the fake site")
	fs.IntVar(&o.failure, "failure-threshold", 2, "FAILURE_THRESHOLD")
	fs.IntVar(&o.recv, "recovery-threshold", 2, "RECOVERY_THRESHOLD")
	_ = fs.Parse(args)
	for _, s := range strings.Split(intervals, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 15 {
			fail(fmt.Errorf("-intervals: %q is not a number of seconds of at least 15", s))
		}
		o.intervals = append(o.intervals, n)
	}
	for _, s := range strings.Split(outages, ",") {
		d, err := time.ParseDuration(strings.TrimSpace(s))
		if err != nil || d <= 0 {
			fail(fmt.Errorf("-outages: %q is not a duration", s))
		}
		o.outages = append(o.outages, d)
	}
	return o
}

// outageWindow is when one fake page fails: [from, until) in Unix nanoseconds, 0 before it is set.
type outageWindow struct{ from, until atomic.Int64 }

type detectMonitor struct {
	id       uuid.UUID
	interval int
	outage   time.Duration
	down, up time.Time // the page's outage, on this process's clock
}

// discard is an email sender that sends nothing: alert emails are timed by notification_deliveries.sent_at.
type discard struct{}

func (discard) Send(context.Context, email.Message) error { return nil }

func (o *detectOpts) run(ctx context.Context, dsn string) error {
	conns := config.Config{WorkerConcurrency: o.concurrency, DBMaxConns: 20}.WorkerPoolConns()
	pool, err := database.Connect(ctx, dsn, conns, 10*time.Second, database.Limits{})
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := allowInterval(ctx, pool, slices.Min(o.intervals)); err != nil {
		return err
	}
	maxIv := time.Duration(slices.Max(o.intervals)) * time.Second

	// The fake site: /d/<n> fails with 503 during its outage window, /ok never does.
	n := len(o.intervals) * len(o.outages) * o.per
	windows := make([]outageWindow, n)
	spread := func(d time.Duration) time.Duration { return time.Duration(float64(d) * (0.5 + mrand.Float64())) }
	mux := http.NewServeMux()
	mux.HandleFunc("/d/{n}", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.PathValue("n"))
		if err != nil || i < 0 || i >= n {
			w.WriteHeader(404)
			return
		}
		time.Sleep(spread(o.latency))
		if now := time.Now().UnixNano(); now >= windows[i].from.Load() && now < windows[i].until.Load() {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	})
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) { time.Sleep(spread(o.latency)); w.WriteHeader(200) })
	site := httptest.NewServer(mux)
	defer site.Close()

	org, err := newOrg(ctx, pool, "detect", "agency")
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `INSERT INTO notification_settings (organization_id, channel, destination, verified_at)
		VALUES ($1, 'email', 'alerts@example.test', now())`, org); err != nil {
		return err
	}
	var mons []detectMonitor
	for _, iv := range o.intervals {
		for _, d := range o.outages {
			for range o.per {
				i := len(mons)
				var id uuid.UUID
				// Timeouts as the form sets them: at most half the interval. First checks spread over one interval, as a running system's are.
				if err := pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, timeout_seconds, next_check_at)
					VALUES ($1, $2, $3, $4::int, $5, now() + random() * make_interval(secs => $4::int)) RETURNING id`,
					org, fmt.Sprintf("d%d-%v-%d", iv, d, i), fmt.Sprintf("%s/d/%d", site.URL, i), iv, min(10, iv/2)).Scan(&id); err != nil {
					return err
				}
				mons = append(mons, detectMonitor{id: id, interval: iv, outage: d})
			}
		}
	}
	if o.base > 0 {
		other, err := newOrg(ctx, pool, "everyone else", "pro")
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, timeout_seconds, next_check_at)
			SELECT $1, 'base ' || g, $2 || '/ok?m=' || g, 60, 10, now() + random() * interval '60 seconds' FROM generate_series(1, $3) g`,
			other, site.URL, o.base); err != nil {
			return err
		}
	}

	quiet := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	m := metrics.New()
	loopback := safehttp.Config{
		AllowIP:   func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") },
		AllowPort: func(int) bool { return true },
	}
	store := results.NewStore(pool, checks.Thresholds{Failure: o.failure, Recovery: o.recv}, incidents.Engine{}).WithRecheck(o.recheck)
	sched := scheduler.New(pool, scheduler.Config{Interval: time.Second}, m, quiet)
	w := worker.New(pool, checks.NewChecker(loopback), store, worker.Config{Concurrency: o.concurrency}, m, quiet)
	// Grouping off: it holds the second and later alerts reaching one destination within 2 minutes, and every outage here reaches the same one.
	// A customer's first alert is never held, so this measures that one.
	disp := notifications.NewDispatcher(pool, discard{}, notifications.DispatcherConfig{GroupWindow: -1}, m, quiet)

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); sched.Run(runCtx) }()
	go func() { defer wg.Done(); w.Run(runCtx) }()
	go func() { defer wg.Done(); disp.Run(runCtx) }()
	defer wg.Wait()
	defer cancel()

	nominal := float64(o.base) / 60
	for _, mon := range mons {
		nominal += 1 / float64(mon.interval)
	}
	fmt.Printf("detect: %d monitors (%d for each of intervals %v and outages %v), %d others at 60s; %.1f checks/s nominal\n",
		len(mons), o.per, o.intervals, o.outages, o.base, nominal)
	fmt.Printf("        RECHECK_DELAY %v, thresholds %d/%d, worker concurrency %d, alert grouping off\n", o.recheck, o.failure, o.recv, o.concurrency)

	// Warm up until every monitor has been checked twice and is up, then start outages at random moments over two of the longest intervals,
	// so each falls at a random point between two checks.
	warm := 2*maxIv + 10*time.Second
	if !sleepCtx(ctx, warm) {
		return ctx.Err()
	}
	var notUp int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND current_status <> 'up'`, org).Scan(&notUp); err != nil {
		return err
	}
	if notUp > 0 {
		return fmt.Errorf("%d monitors not up after the warm-up", notUp)
	}
	start := time.Now()
	var lastUp time.Time
	for i := range mons {
		mons[i].down = start.Add(time.Duration(mrand.Int64N(int64(2 * maxIv))))
		mons[i].up = mons[i].down.Add(mons[i].outage)
		windows[i].until.Store(mons[i].up.UnixNano())
		windows[i].from.Store(mons[i].down.UnixNano())
		if mons[i].up.After(lastUp) {
			lastUp = mons[i].up
		}
	}
	fmt.Printf("        warm-up done; outages start over the next %v\n", 2*maxIv)

	// Wait for every recovery to be confirmed and alerted: at most two intervals plus a re-check after the last page is back, then the dispatcher.
	if !sleepCtx(ctx, time.Until(lastUp)+2*maxIv+o.recheck+20*time.Second) {
		return ctx.Err()
	}
	offset, err := clockOffset(ctx, pool)
	if err != nil {
		return err
	}
	cancel()
	wg.Wait()
	return o.report(context.WithoutCancel(ctx), pool, mons, offset)
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// clockOffset is the database's clock minus this process's, from the fastest of a few round trips.
func clockOffset(ctx context.Context, pool *pgxpool.Pool) (time.Duration, error) {
	best, offset := time.Hour, time.Duration(0)
	for range 9 {
		t0 := time.Now()
		var db time.Time
		if err := pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&db); err != nil {
			return 0, err
		}
		rtt := time.Since(t0)
		if rtt < best {
			best, offset = rtt, db.Sub(t0.Add(rtt/2))
		}
	}
	return offset, nil
}

func (o *detectOpts) report(ctx context.Context, pool *pgxpool.Pool, mons []detectMonitor, offset time.Duration) error {
	type timing struct {
		started, opened, alerted, recoveryAlerted *time.Time
		incidents                                 int
	}
	byMonitor := map[uuid.UUID]*timing{}
	rows, err := pool.Query(ctx, `SELECT i.monitor_id, i.started_at, i.created_at,
			(SELECT min(sent_at) FROM notification_deliveries WHERE incident_id = i.id AND event_type = 'outage' AND status = 'sent'),
			(SELECT min(sent_at) FROM notification_deliveries WHERE incident_id = i.id AND event_type = 'recovery' AND status = 'sent')
		FROM incidents i ORDER BY i.started_at`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id uuid.UUID
		var t timing
		if err := rows.Scan(&id, &t.started, &t.opened, &t.alerted, &t.recoveryAlerted); err != nil {
			rows.Close()
			return err
		}
		if cur, ok := byMonitor[id]; ok {
			cur.incidents++ // a second incident for one outage: counted, first one timed
			continue
		}
		t.incidents = 1
		byMonitor[id] = &t
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	since := func(at *time.Time, from time.Time) float64 { return at.Add(-offset).Sub(from).Seconds() }
	fmt.Printf("\nFrom the moment a page started failing (seconds; alerts as sent by the dispatcher)\n\n")
	fmt.Printf("| interval | outage | caught by a check | alerted | first failed check, avg | incident opened, avg / p90 / max | outage alert sent, avg / p90 / max | recovery alert after the page is back, avg / p90 / max |\n")
	fmt.Printf("|---|---|---|---|---|---|---|---|\n")
	extra := 0
	for _, iv := range o.intervals {
		for _, d := range o.outages {
			var caught, alertedN, total int
			var first, opened, alerted, recovered []float64
			for _, mon := range mons {
				if mon.interval != iv || mon.outage != d {
					continue
				}
				total++
				t := byMonitor[mon.id]
				var failedCheck bool
				// Was the outage seen at all: a failed check (re-check or not) after it started.
				_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM check_results WHERE monitor_id = $1 AND NOT success)`, mon.id).Scan(&failedCheck)
				if failedCheck {
					caught++
				}
				if t == nil {
					continue
				}
				extra += t.incidents - 1
				first = append(first, since(t.started, mon.down))
				opened = append(opened, since(t.opened, mon.down))
				if t.alerted != nil {
					alertedN++
					alerted = append(alerted, since(t.alerted, mon.down))
				}
				if t.recoveryAlerted != nil {
					recovered = append(recovered, since(t.recoveryAlerted, mon.up))
				}
			}
			fmt.Printf("| %ds | %v | %d%% | %d%% | %s | %s | %s | %s |\n", iv, d, caught*100/max(total, 1), alertedN*100/max(total, 1),
				one(first), three(opened), three(alerted), three(recovered))
		}
	}
	var healthy int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM incidents i JOIN monitors m ON m.id = i.monitor_id WHERE m.name LIKE 'base %'`).Scan(&healthy); err != nil {
		return err
	}
	fmt.Printf("\nIncidents on healthy monitors: %d. Second incidents during one outage: %d.\n", healthy, extra)
	return nil
}

func avg(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func one(v []float64) string {
	if len(v) == 0 {
		return "–"
	}
	return fmt.Sprintf("%.1f", avg(v))
}

func three(v []float64) string {
	if len(v) == 0 {
		return "–"
	}
	return fmt.Sprintf("%.1f / %.1f / %.1f", avg(v), pct(v, 0.9), pct(v, 1))
}
