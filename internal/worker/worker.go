// Package worker claims check jobs from the queue, runs them and records the results.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/billing"
	"hawkeye/internal/canary"
	"hawkeye/internal/checks"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/metrics"
	"hawkeye/internal/notifications"
	"hawkeye/internal/otlpexport"
	"hawkeye/internal/queue"
	"hawkeye/internal/results"
	"hawkeye/internal/runcheck"
	"hawkeye/internal/scheduler"
	"hawkeye/internal/secrets"
)

type Config struct {
	Concurrency  int           // bounded number of simultaneous checks
	Lease        time.Duration // must exceed the longest possible check
	MaxAttempts  int
	PollInterval time.Duration
}

func (c Config) withDefaults() Config {
	if c.Concurrency < 1 {
		c.Concurrency = 10
	}
	if c.Lease <= 0 {
		c.Lease = 2 * time.Minute
	}
	if c.MaxAttempts < 1 {
		c.MaxAttempts = 3
	}
	if c.PollInterval <= 0 {
		c.PollInterval = time.Second
	}
	return c
}

type Worker struct {
	pool    *pgxpool.Pool
	checker *checks.Checker
	store   *results.Store
	cfg     Config
	m       *metrics.Metrics
	log     *slog.Logger
	rep     errtrack.Reporter
	box     *secrets.Box   // opens stored monitor credentials
	region  string         // only jobs queued for this region are run
	canary  *canary.Canary // optional: tells our own network trouble apart from a customer's site being down
}

func New(pool *pgxpool.Pool, checker *checks.Checker, store *results.Store, cfg Config, m *metrics.Metrics, log *slog.Logger) *Worker {
	return &Worker{pool: pool, checker: checker, store: store, cfg: cfg.withDefaults(), m: m, log: log, rep: errtrack.Noop{}, region: queue.DefaultRegion}
}

// exportSpans queues a recorded check for the organization's OpenTelemetry endpoint, when it has one (internal/otlpexport). The check is
// already recorded: a failure here is logged and counted, never retried.
func (w *Worker) exportSpans(ctx context.Context, monitorID uuid.UUID, res checks.Result) {
	if res.TraceID == "" {
		return
	}
	switch q, err := otlpexport.Enqueue(ctx, w.pool, monitorID, res); {
	case err != nil:
		w.m.WorkerErrors.WithLabelValues("otlp").Inc()
		w.log.WarnContext(ctx, "could not queue spans for export", "monitor_id", monitorID, "error", err)
	case q == otlpexport.Added:
		w.m.OTLPExport("queued", 1)
	case q == otlpexport.DroppedFull:
		w.m.OTLPExport("dropped_full", 1)
	}
}

// WithRegion makes the worker run only the jobs queued for region, and label its results with it.
func (w *Worker) WithRegion(region string) *Worker {
	w.region = region
	return w
}

// WithCanary makes the worker double-check suspicious failures: a failed check whose cause could be this server's own network (DNS, connection,
// timeout) is dropped, not recorded, when the canary says the server cannot reach independent public sites either.
func (w *Worker) WithCanary(c *canary.Canary) *Worker {
	w.canary = c
	return w
}

// WithSecrets sets the cipher used to open stored monitor credentials. Without it, checks that need a credential fail and are retried.
func (w *Worker) WithSecrets(b *secrets.Box) *Worker {
	w.box = b
	return w
}

// WithReporter sends unexpected worker errors to an error tracker.
func (w *Worker) WithReporter(r errtrack.Reporter) *Worker {
	w.rep = r
	return w
}

// Run starts Concurrency polling loops and returns after ctx is canceled and in-flight checks have
// finished. In-flight checks are not canceled by shutdown, so results are not lost.
func (w *Worker) Run(ctx context.Context) {
	loop := jobs.Loop{Name: "worker", Interval: w.cfg.PollInterval, Jitter: 0.5, Log: w.log, Reporter: w.rep}
	var wg sync.WaitGroup
	for range w.cfg.Concurrency {
		wg.Go(func() {
			loop.Run(ctx, func(ctx context.Context) (bool, error) { return w.ProcessOne(context.WithoutCancel(ctx)) })
		})
	}
	wg.Wait()
}

// ProcessOne claims and executes at most one job. It reports whether a job was found.
func (w *Worker) ProcessOne(ctx context.Context) (worked bool, err error) {
	w.m.LastPollUnix.SetToCurrentTime()
	job, dropped, err := queue.ClaimRegion(ctx, w.pool, w.region, w.cfg.Lease, w.cfg.MaxAttempts)
	if dropped > 0 {
		w.m.JobsDropped.Add(float64(dropped))
		w.log.Warn("dropped jobs that exhausted their attempts", "count", dropped)
	}
	if err != nil {
		w.m.WorkerErrors.WithLabelValues("claim").Inc()
		return false, err
	}
	if job == nil {
		return false, nil
	}
	if job.Reclaimed {
		w.m.JobsReclaimed.Inc()
		w.log.Warn("reclaimed job", "job_id", job.ID, "monitor_id", job.MonitorID, "attempt", job.Attempts)
	}
	// A check that panics (an unexpected response, a bug) goes back to the queue with a backoff, like any other failure to run it, so it is dropped
	// after MaxAttempts instead of waiting out its lease each time. The panic is returned for the loop to log and report.
	defer func() {
		if p := recover(); p != nil {
			w.m.WorkerErrors.WithLabelValues("panic").Inc()
			w.retry(ctx, job)
			worked, err = true, fmt.Errorf("monitor %s: %w", job.MonitorID, jobs.Recovered(p))
		}
	}()

	checkCtx := ctx
	if job.Recheck {
		checkCtx = checks.WithFresh(ctx) // a re-check confirms a change of health, so it opens its own TCP connection instead of reusing a shared result
	}
	res, err := runcheck.Run(checkCtx, w.pool, w.checker, w.box, job.MonitorID, 0)
	switch {
	case errors.Is(err, runcheck.ErrInactive), errors.Is(err, runcheck.ErrHeartbeat):
		return true, w.complete(ctx, job) // deleted or paused since it was scheduled (heartbeats are never scheduled)
	case errors.Is(err, runcheck.ErrSetup):
		// A credential or workflow that cannot be opened (missing or wrong key) is an operator problem, not a failing website: retry and report
		// it, and never record a check result, so no false incident is opened for the customer.
		w.m.WorkerErrors.WithLabelValues("secrets").Inc()
		w.log.ErrorContext(ctx, "cannot prepare monitor for checking", "monitor_id", job.MonitorID, "error", err)
		w.rep.Capture(ctx, fmt.Errorf("monitor %s: %w", job.MonitorID, err), map[string]string{"component": "worker"})
		w.retry(ctx, job)
		return true, nil
	case errors.Is(err, runcheck.ErrWorkerOnly):
		// This worker's checker was built without TCP support: a deployment mistake, never a failing port. Handled like ErrSetup.
		w.m.WorkerErrors.WithLabelValues("tcp").Inc()
		w.log.ErrorContext(ctx, "worker cannot run TCP checks", "monitor_id", job.MonitorID, "error", err)
		w.rep.Capture(ctx, fmt.Errorf("monitor %s: %w", job.MonitorID, err), map[string]string{"component": "worker"})
		w.retry(ctx, job)
		return true, nil
	case err != nil && ctx.Err() != nil: // shutting down: the check did not complete and must not be recorded
		w.retry(ctx, job)
		return true, nil
	case err != nil:
		w.m.WorkerErrors.WithLabelValues("load").Inc()
		w.retry(ctx, job)
		return true, err
	}
	res.Region, res.Recheck = w.region, job.Recheck
	if !res.Success && w.canary != nil && mayBeOurNetwork(res.ErrorCategory) && w.canary.Impaired(ctx) {
		// Not recorded at all: no failed row in the history, no failure streak, no incident, no alert. The monitor's next scheduled check counts
		// normally once the network is back.
		w.m.ChecksTotal.WithLabelValues("inconclusive", res.ErrorCategory).Inc()
		w.log.WarnContext(ctx, "check result discarded: this server cannot reach independent public sites, so the failure says nothing about the monitored site",
			"monitor_id", job.MonitorID, "category", res.ErrorCategory)
		return true, w.complete(ctx, job)
	}
	return true, w.Finish(ctx, job, res)
}

// Finish records a check's result for its job: the result, incidents and alerts (results.Store.Record), spans for OTLP export and metrics, then
// either an immediate re-check from the same place or the job's completion. res.Region and res.Recheck must already be set. Private location
// results take this path too (internal/agentapi), so a check from an agent is recorded exactly like one from our own regions.
func (w *Worker) Finish(ctx context.Context, job *queue.Job, res checks.Result) error {
	out, err := w.store.Record(ctx, job.MonitorID, res)
	switch {
	case errors.Is(err, results.ErrDiscarded):
		return w.complete(ctx, job)
	case err != nil:
		w.m.WorkerErrors.WithLabelValues("record").Inc()
		w.retry(ctx, job)
		return err
	}

	w.exportSpans(ctx, job.MonitorID, res)

	result, category := "success", ""
	if !res.Success {
		result, category = "failure", res.ErrorCategory
	}
	w.m.ChecksTotal.WithLabelValues(result, category).Inc()
	w.m.CheckDuration.Observe(res.FinishedAt.Sub(res.CheckedAt).Seconds())
	if job.Recheck {
		// Failure re-checks run only while the monitor is healthy and recovery re-checks only while it is down, so the state the result found
		// says which this was.
		after := map[bool]string{true: "recovery", false: "failure"}[out.Before.Status == checks.StatusDown]
		w.m.Rechecks.WithLabelValues(after, map[bool]string{true: "passed", false: "failed"}[res.Success]).Inc()
	}
	if out.Recheck {
		// A first failure, or a first success of a down monitor: check again soon from here (out.RecheckAfter), rather than waiting a whole
		// interval to confirm it. The job is reused, not removed.
		if err := queue.Recheck(ctx, w.pool, job.ID, out.RecheckAfter); err != nil {
			w.m.WorkerErrors.WithLabelValues("complete").Inc()
			return err // the lease expiry runs it again as an ordinary check
		}
		return nil
	}
	return w.complete(ctx, job)
}

// mayBeOurNetwork is true for failures this server's own network trouble could cause. A response from the site (an error status, a failed
// assertion), a certificate problem or a blocked destination show the network worked, so they are never second-guessed.
func mayBeOurNetwork(category string) bool {
	switch category {
	case checks.CatDNS, checks.CatConnect, checks.CatTimeout, checks.CatOther:
		return true
	}
	return false
}

func (w *Worker) complete(ctx context.Context, job *queue.Job) error {
	if err := queue.Complete(ctx, w.pool, job.ID); err != nil {
		w.m.WorkerErrors.WithLabelValues("complete").Inc()
		return err
	}
	return nil
}

// retry puts a job back after a transient failure; if even that fails the lease expiry reclaims it.
func (w *Worker) retry(ctx context.Context, job *queue.Job) {
	delay := time.Duration(job.Attempts) * 5 * time.Second
	if err := queue.Release(ctx, w.pool, job.ID, delay); err != nil {
		w.log.Error("release job failed; lease expiry will recover it", "job_id", job.ID, "error", err)
	}
}

// Sample publishes queue and scheduler gauges. Call it periodically.
func Sample(ctx context.Context, pool *pgxpool.Pool, m *metrics.Metrics) error {
	s, err := queue.Snapshot(ctx, pool)
	if err != nil {
		m.WorkerErrors.WithLabelValues("sample").Inc()
		return err
	}
	m.QueueDepth.WithLabelValues("queued").Set(float64(s.Queued))
	m.QueueDepth.WithLabelValues("running").Set(float64(s.Running))
	m.OldestQueuedAge.Set(s.OldestRunnable.Seconds())
	lag, err := scheduler.Lag(ctx, pool)
	if err != nil {
		m.WorkerErrors.WithLabelValues("sample").Inc()
		return err
	}
	m.SchedulerLag.Set(lag.Seconds())
	n, oldest, err := notifications.Pending(ctx, pool)
	if err != nil {
		m.WorkerErrors.WithLabelValues("sample").Inc()
		return err
	}
	m.NotificationsPending.Set(float64(n))
	m.NotificationsOldest.Set(oldest.Seconds())
	bn, boldest, err := billing.Pending(ctx, pool)
	if err != nil {
		m.WorkerErrors.WithLabelValues("sample").Inc()
		return err
	}
	m.BillingPending.Set(float64(bn))
	m.BillingOldest.Set(boldest.Seconds())
	bf, err := billing.Failed(ctx, pool)
	if err != nil {
		m.WorkerErrors.WithLabelValues("sample").Inc()
		return err
	}
	m.BillingFailed.Set(float64(bf))
	return nil
}
