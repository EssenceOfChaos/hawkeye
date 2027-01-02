// Command worker runs the monitoring engine: the scheduler, the check workers and a metrics endpoint.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"hawkeye/internal/adconversions"
	"hawkeye/internal/apitokens"
	"hawkeye/internal/audit"
	"hawkeye/internal/baselines"
	"hawkeye/internal/billing"
	"hawkeye/internal/branding"
	"hawkeye/internal/canary"
	"hawkeye/internal/checks"
	"hawkeye/internal/config"
	"hawkeye/internal/database"
	"hawkeye/internal/domains"
	"hawkeye/internal/email"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/healthcheck"
	"hawkeye/internal/heartbeats"
	"hawkeye/internal/incidentanalysis"
	"hawkeye/internal/incidents"
	"hawkeye/internal/jobs"
	"hawkeye/internal/lifecycle"
	"hawkeye/internal/logging"
	"hawkeye/internal/metrics"
	"hawkeye/internal/milestones"
	"hawkeye/internal/monthlyreport"
	"hawkeye/internal/notifications"
	"hawkeye/internal/oauth"
	"hawkeye/internal/otlpexport"
	"hawkeye/internal/packed"
	"hawkeye/internal/plans"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/results"
	"hawkeye/internal/retention"
	"hawkeye/internal/rollups"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/scheduler"
	"hawkeye/internal/slowshadow"
	"hawkeye/internal/statusbeat"
	"hawkeye/internal/statuspagedomains"
	"hawkeye/internal/waitlist"
	"hawkeye/internal/weeklysummary"
	"hawkeye/internal/worker"
)

func main() {
	if healthcheck.Requested() {
		port, _ := strconv.Atoi(os.Getenv("WORKER_METRICS_PORT"))
		if port == 0 {
			port = 9090
		}
		healthcheck.Run(port, "/healthz")
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	log := logging.New(os.Stdout, cfg.LogLevel, cfg.IsProduction())
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Connections: one per concurrent check, the scheduler, the sampler and some headroom.
	pool, err := database.Connect(ctx, cfg.DatabaseURL, cfg.WorkerPoolConns(), cfg.DBConnectTimout, database.Limits{IdleInTransaction: cfg.DBIdleTxTimeout, Statement: cfg.DBStatementTimeout})
	if err != nil {
		return err
	}
	defer pool.Close()

	reporter, flushErrors, err := errtrack.New(errtrack.Config{DSN: cfg.SentryDSN, Environment: cfg.AppEnv, Release: cfg.AppVersion})
	if err != nil {
		return err
	}
	defer flushErrors()
	errtrack.LogStatus(log, cfg.SentryDSN, cfg.AppEnv, cfg.AppVersion)
	box, err := cfg.SecretBox()
	if err != nil {
		return fmt.Errorf("secrets key: %w", err)
	}
	m := metrics.New()
	metrics.RegisterPool(m.Registry, pool)
	warnEmptyCheckDeny(log, cfg.CheckDeny)
	w := worker.New(pool,
		// Strict production SSRF policy. Dial stays unset: the safe dialer then checks every address again on the socket itself, which TCP checks rely on.
		checks.NewChecker(safehttp.Config{}).WithTCP(checks.TCPConfig{Deny: cfg.CheckDeny}),
		results.NewStore(pool, checks.Thresholds{Failure: cfg.FailureThreshold, Recovery: cfg.RecoveryThreshold}, incidents.Engine{Box: box}).WithRegions(cfg.Regions()).WithRecheck(cfg.RecheckDelay),
		worker.Config{Concurrency: cfg.WorkerConcurrency, Lease: cfg.JobLease, MaxAttempts: cfg.JobMaxAttempts, PollInterval: cfg.PollInterval},
		m, log).WithReporter(reporter).WithSecrets(box).WithRegion(cfg.Region())

	// The canary: independent public sites probed through the same SSRF-safe client the checks use. Without it, a network fault on this server
	// would fail every monitor at once and email every customer a false outage.
	var cn *canary.Canary
	if urls := cfg.CanaryURLList(); len(urls) > 0 {
		cn = canary.New(safehttp.New(safehttp.Config{}, 6*time.Second), urls).WithLogger(log).WithObserver(func(_, _ int, impaired bool) {
			if impaired {
				m.CanaryUp.Set(0)
			} else {
				m.CanaryUp.Set(1)
			}
		})
		w = w.WithCanary(cn)
	} else {
		log.Warn("canary disabled (CANARY_URLS=off): a network fault on this server will be reported to customers as outages")
	}

	var wg sync.WaitGroup
	spawn := func(fn func()) {
		wg.Add(1)
		go func() { defer wg.Done(); fn() }()
	}
	spawn(func() { w.Run(ctx) })
	if cn != nil {
		spawn(func() { cn.Run(ctx, cfg.CanaryInterval) })
	}
	// HawkEye's public status page: only the primary region's full worker reports, so a regional host can't vouch for the engine.
	if cfg.StatusHeartbeatURL != "" && !cfg.WorkerChecksOnly && cfg.Region() == cfg.Regions().Primary() {
		beat := statusbeat.New(pool, cfg.StatusHeartbeatURL, cfg.StatusHeartbeatToken, cfg.Region(), log)
		spawn(func() { beat.Run(ctx) })
	}
	if cfg.RunScheduler {
		sched := scheduler.New(pool, scheduler.Config{Interval: cfg.SchedulerInterval, Batch: cfg.SchedulerBatch, MaxQueueDepth: cfg.QueueMaxDepth}, m, log).WithReporter(reporter).WithRegions(cfg.Regions())
		spawn(func() { sched.Run(ctx) })
	}
	if cfg.RunScheduler {
		// Heartbeat monitors whose job has not pinged in time. It runs wherever the scheduler does; several sweepers share the work safely.
		store := results.NewStore(pool, heartbeats.Thresholds, incidents.Engine{}).WithRegions(cfg.Regions())
		sweeper := heartbeats.NewSweeper(pool, store, heartbeats.SweeperConfig{}, log).WithReporter(reporter)
		spawn(func() { sweeper.Run(ctx) })
		// Private locations whose agent stopped calling in: open and close their outages and alert. Several sweepers share it safely.
		locations := privatelocations.NewSweeper(pool, m, log).WithReporter(reporter)
		spawn(func() { locations.Run(ctx) })
	}
	if cfg.RunScheduler {
		// Hourly totals of check results for uptime, status pages, charts and reports. Runs beside the scheduler; instances take turns.
		job := rollups.NewJob(pool, rollups.JobConfig{}, m, log).WithReporter(reporter)
		spawn(func() { job.Run(ctx) })
		// What each monitor's response times usually are, learned from those totals, for "slower than usual" alerts.
		learn := baselines.NewJob(pool, baselines.JobConfig{}, m, log).WithReporter(reporter)
		spawn(func() { learn.Run(ctx) })
		// Shadow mode: the "slower than usual" slowdowns the baselines would open, recorded for the staff page, with no alerts.
		if cfg.RunShadowSlowdowns {
			shadow := slowshadow.New(pool, slowshadow.Config{Regions: cfg.Regions()}, m, log).WithReporter(reporter)
			spawn(func() { shadow.Run(ctx) })
		} else {
			log.Info("slowdown shadow mode disabled on this worker (DISABLE_SHADOW_SLOWDOWNS)")
		}
	}
	if cfg.RunRetention {
		// Results older than a few days, packed by day to take about a tenth of the space.
		pack := packed.NewJob(pool, packed.Config{}, m, log).WithReporter(reporter)
		spawn(func() { pack.Run(ctx) })
		job := retention.New(pool, retention.Config{Interval: cfg.RetentionInterval, Batch: cfg.RetentionBatch, Pause: 50 * time.Millisecond}, m, log).WithReporter(reporter)
		spawn(func() { job.Run(ctx) })
	}
	if cfg.RunDomainChecks {
		// Registry servers are reached through the same SSRF-safe client the checks use; WHOIS dials only validated public addresses.
		look := domains.Lookup{RDAP: domains.NewRDAP(safehttp.New(safehttp.Config{}, 20*time.Second)), WHOIS: domains.NewWHOIS()}
		job := domains.NewJob(pool, look, domains.JobConfig{Interval: cfg.DomainCheckInterval, Recheck: cfg.DomainRecheckInterval, Pace: cfg.DomainLookupPace}, m, log).WithReporter(reporter)
		spawn(func() { job.Run(ctx) })
	}
	// Billing and everything that sends email or alerts. A checks-only worker (a regional host) leaves all of it to the primary, so it needs none of
	// those secrets and cannot deliver anything twice: the incidents its checks open are delivered by the dispatcher on the primary.
	if !cfg.WorkerChecksOnly {
		// Billing webhook events accepted by the API but not yet applied (the API processes most inline).
		var billingProvider billing.Provider
		if bc := cfg.Billing(); bc.Enabled() {
			billingProvider = billing.NewStripeProvider(bc.SecretKey) // events are applied by re-reading the subscription from Stripe
		}
		billingSvc := billing.NewService(pool, billingProvider, cfg.Billing(), m, log).WithReporter(reporter)
		spawn(func() { billingSvc.RunEvents(ctx) })
		// Sign-ups, checkouts and purchases reported to OpenAI Ads' Conversions API, alongside the browser pixel (internal/adconversions).
		if cfg.OpenAIAdsAPIKey != "" {
			sender := adconversions.NewSender(pool, adconversions.SenderConfig{APIKey: cfg.OpenAIAdsAPIKey, PixelID: cfg.OpenAIAdsPixelID,
				AppBaseURL: cfg.AppBaseURL}, m, log).WithReporter(reporter)
			spawn(func() { sender.Run(ctx) })
		} else {
			log.Info("OpenAI Ads server-side conversions off (set OPENAI_ADS_API_KEY to send them)")
		}
		// Alert emails.
		mailer, err := email.New(cfg.EmailProvider, email.SMTPConfig{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword, TLS: cfg.SMTPTLS, CAFile: cfg.SMTPCAFile, From: cfg.EmailFromAddress}, log)
		if err != nil {
			return err
		}
		dispatcher := notifications.NewDispatcher(pool, mailer,
			notifications.DispatcherConfig{MaxAttempts: cfg.NotifyMaxAttempts, AppBaseURL: cfg.AppBaseURL, From: cfg.EmailFromAddress,
				GroupWindow: groupWindow(cfg.AlertGroupWindow)}, m, log).WithReporter(reporter).WithSecrets(box)
		if cfg.TelegramBotToken != "" {
			// Only sends: the API process registers the webhook and handles the bot's updates.
			dispatcher.WithTelegramBot(notifications.NewTelegramBot(cfg.TelegramBotToken, cfg.TelegramWebhookSecret, "", nil))
		}
		spawn(func() { dispatcher.Run(ctx) })
		// Flapping monitors: says when one settles, and alerts an outage of one that stays down (internal/incidents/flap.go). It queues alerts, so it
		// runs beside the dispatcher; several instances share the work safely.
		flaps := incidents.NewFlapJob(pool, 30*time.Second, log).WithReporter(reporter)
		spawn(func() { flaps.Run(ctx) })
		// Emails before and when API keys expire (account mail, from the alert address).
		expiryJob := apitokens.NewExpiryJob(pool, mailer, log, cfg.AppBaseURL, 15*time.Minute).WithReporter(reporter)
		spawn(func() { expiryJob.Run(ctx) })
		// And before and when private location agent keys expire (only those whose owner set a date).
		agentKeyJob := privatelocations.NewKeyExpiryJob(pool, mailer, log, cfg.AppBaseURL, 15*time.Minute).WithReporter(reporter).
			WithAudit(audit.New(pool, log))
		spawn(func() { agentKeyJob.Run(ctx) })
		// And once when a private location's agent is older than HawkEye supports (HawkEye refuses it, so its checks have stopped).
		agentUpdateJob := privatelocations.NewUpdateNoticeJob(pool, mailer, log, cfg.AppBaseURL, 5*time.Minute).WithReporter(reporter)
		spawn(func() { agentUpdateJob.Run(ctx) })
		// Used and expired OAuth codes and refresh tokens, and connections revoked long ago.
		oauthPurge := oauth.NewService(pool, nil, nil, mailer, log, cfg.AppBaseURL)
		spawn(func() {
			jobs.Loop{Name: "OAuth purge", Interval: time.Hour, Log: log, Reporter: reporter}.Every(ctx, oauthPurge.Purge)
		})
		// Onboarding emails to new accounts with no monitor. They are sent from their own address, so their engagement never affects the alerts' reputation.
		switch {
		case !cfg.RunLifecycle:
			log.Info("lifecycle emails disabled on this worker (DISABLE_LIFECYCLE_EMAILS)")
		case cfg.LifecycleFromAddress == "":
			log.Info("lifecycle emails off (set LIFECYCLE_FROM_ADDRESS to enable them)")
		default:
			job := lifecycle.NewJob(pool, mailer, lifecycle.Config{Interval: cfg.LifecycleInterval, From: cfg.LifecycleFromAddress, ReplyTo: cfg.LifecycleReplyTo,
				AppBaseURL: cfg.AppBaseURL, Address: cfg.LifecyclePostalAddress, Pace: time.Second}, m, log).WithReporter(reporter)
			spawn(func() { job.Run(ctx) })
		}
		// The Monday summary, on by default for every verified member (each can turn it off).
		if cfg.RunWeeklySummary {
			from, replyTo := cfg.LifecycleFromAddress, cfg.LifecycleReplyTo
			if from == "" {
				from, replyTo = cfg.EmailFromAddress, ""
			}
			job := weeklysummary.NewJob(pool, mailer, weeklysummary.Config{Interval: cfg.WeeklySummaryInterval, From: from, ReplyTo: replyTo,
				AppBaseURL: cfg.AppBaseURL, Address: cfg.LifecyclePostalAddress, Pace: time.Second}, m, log).WithReporter(reporter)
			spawn(func() { job.Run(ctx) })
		} else {
			log.Info("weekly summary emails disabled on this worker (DISABLE_WEEKLY_SUMMARY)")
		}
		// Launch announcements to a feature's waitlist, queued from the staff page (docs/plan-admin-and-ai-feedback.md). One email a second.
		announce := waitlist.NewAnnounceJob(pool, mailer, waitlist.AnnounceConfig{Pace: time.Second, AppBaseURL: cfg.AppBaseURL}, log)
		spawn(func() { announce.Run(ctx) })
		// Security notices about the private location agent, queued from the staff page (docs/plan-private-locations.md). One email a second.
		advisories := privatelocations.NewAdvisoryJob(pool, mailer, privatelocations.AdvisoryConfig{Pace: time.Second, AppBaseURL: cfg.AppBaseURL}, log).
			WithReporter(reporter)
		spawn(func() { advisories.Run(ctx) })
		// Milestones worth sharing (30 and 100 days, uptime, first incident resolved), for the one-time share cards in the app.
		if cfg.RunMilestones {
			job := milestones.NewJob(pool, cfg.MilestonesInterval, log).WithReporter(reporter)
			spawn(func() { job.Run(ctx) })
		} else {
			log.Info("milestones disabled on this worker (DISABLE_MILESTONES)")
		}
		// Monthly PDF reports, emailed on the first day of the month to organizations that turned that on.
		if cfg.RunMonthlyReports {
			job := monthlyreport.NewJob(pool, mailer, branding.NewService(pool), monthlyreport.Config{Interval: cfg.MonthlyReportInterval,
				AppBaseURL: cfg.AppBaseURL, Pace: time.Second}, m, log).WithReporter(reporter)
			spawn(func() { job.Run(ctx) })
		}
		// AI incident analysis: writes the likely cause of outages for organizations that turned it on (internal/incidentanalysis).
		switch {
		case cfg.AnthropicAPIKey == "":
			log.Info("AI incident analysis is off: ANTHROPIC_API_KEY is not set")
		case !cfg.RunAIAnalysis:
			log.Info("AI incident analysis is off on this worker (AI_ANALYSIS_ENABLED=false)")
		default:
			job := incidentanalysis.NewJob(pool, incidentanalysis.New(cfg.AnthropicAPIKey), m, log).WithReporter(reporter)
			spawn(func() { job.Run(ctx) })
		}
		// Status pages on customers' own domains: re-checks each claimed domain's DNS records on its schedule and tells the owner when one goes
		// live, needs attention or stops being served. Lookups use the system resolver, as DNS monitors do.
		if cfg.RunStatusPageDomains {
			v := &statuspagedomains.Verifier{Resolver: net.DefaultResolver, Target: cfg.DomainTarget()}
			svc := statuspagedomains.NewService(pool, plans.NewService(cfg.AppBaseURL), v, cfg.AppHost())
			job := statuspagedomains.NewJob(svc, mailer, audit.New(pool, log), statuspagedomains.JobConfig{AppBaseURL: cfg.AppBaseURL,
				From: cfg.EmailFromAddress}, log).WithReporter(reporter).WithMetrics(m.StatusPageDomainChecks)
			spawn(func() { job.Run(ctx) })
		}
		// OTLP export: sends the spans of checks that workers queued to each organization's OpenTelemetry endpoint. It runs here, not on
		// regional workers, because it opens the endpoints' sealed headers (internal/otlpexport).
		otlpJob := otlpexport.NewJob(pool, otlpexport.NewService(pool, box), nil, m.OTLPExport, log).WithReporter(reporter)
		spawn(func() { otlpJob.Run(ctx) })
	}
	spawn(func() {
		jobs.Loop{Name: "metrics sampling", Interval: 15 * time.Second, Log: log, Reporter: reporter}.Every(ctx, func(ctx context.Context) error {
			return worker.Sample(ctx, pool, m)
		})
	})

	mux := http.NewServeMux()
	mux.Handle("/metrics", m.Handler())
	mux.HandleFunc("/healthz", func(rw http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(rw, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		rw.Write([]byte("ok"))
	})
	srv := &http.Server{Addr: fmt.Sprintf(":%d", cfg.WorkerMetricsPort), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics server failed", "error", err)
		}
	}()

	log.Info("worker started", "concurrency", cfg.WorkerConcurrency, "region", cfg.Region(), "checks_only", cfg.WorkerChecksOnly, "scheduler", cfg.RunScheduler, "metrics_addr", srv.Addr)
	errtrack.AnnounceStart(reporter, "worker", cfg.AppVersion, time.Now())
	<-ctx.Done()
	log.Info("shutting down; waiting for in-flight checks")
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(cfg.ShutdownTimeout + 30*time.Second):
		log.Warn("in-flight checks did not finish in time; their leases will expire and be reclaimed")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// groupWindow maps ALERT_GROUP_WINDOW onto the dispatcher's setting, where 0 means the default and a negative value turns grouping off.
func groupWindow(d time.Duration) time.Duration {
	if d == 0 {
		return -1
	}
	return d
}

// warnEmptyCheckDeny warns once at startup when the deny list is empty (CHECK_DENY_OWN and CHECK_DENY_ADDRESSES): TCP checks then refuse only
// private addresses, not HawkEye's own public ones. A release sets CHECK_DENY_OWN by itself, so this means one that could not work it out. It is
// a warning, not a refusal, so development and a fresh host still start.
func warnEmptyCheckDeny(log *slog.Logger, deny []netip.Prefix) {
	if len(deny) == 0 {
		log.Warn("CHECK_DENY_OWN and CHECK_DENY_ADDRESSES are empty: TCP port monitors may check HawkEye's own servers")
	}
}
