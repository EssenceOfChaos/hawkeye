// Command api runs the REST API server.
package main

import (
	"context"
	"errors"
	"fmt"
	"hawkeye/internal/agentapi"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/results"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"hawkeye/internal/account"
	"hawkeye/internal/adconversions"
	"hawkeye/internal/apitokens"
	"hawkeye/internal/audit"
	"hawkeye/internal/auth"
	"hawkeye/internal/badges"
	"hawkeye/internal/billing"
	"hawkeye/internal/branding"
	"hawkeye/internal/checks"
	"hawkeye/internal/clientlinks"
	"hawkeye/internal/config"
	"hawkeye/internal/contact"
	"hawkeye/internal/database"
	"hawkeye/internal/deploys"
	"hawkeye/internal/discovery"
	"hawkeye/internal/dnslookup"
	"hawkeye/internal/domaincheck"
	"hawkeye/internal/domains"
	"hawkeye/internal/email"
	"hawkeye/internal/emailcheck"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/headercheck"
	"hawkeye/internal/healthcheck"
	"hawkeye/internal/heartbeats"
	"hawkeye/internal/httpapi"
	"hawkeye/internal/incidentdraft"
	"hawkeye/internal/incidents"
	"hawkeye/internal/invitations"
	"hawkeye/internal/jobs"
	"hawkeye/internal/lifecycle"
	"hawkeye/internal/logging"
	"hawkeye/internal/maintenance"
	"hawkeye/internal/metrics"
	"hawkeye/internal/milestones"
	"hawkeye/internal/monitors"
	"hawkeye/internal/notifications"
	"hawkeye/internal/oauth"
	"hawkeye/internal/organizations"
	"hawkeye/internal/plans"
	"hawkeye/internal/ratelimit"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/sitecheck"
	"hawkeye/internal/socialauth"
	"hawkeye/internal/sslcheck"
	"hawkeye/internal/statuspage"
	"hawkeye/internal/statuspagedomains"
	"hawkeye/internal/twofactor"
	"hawkeye/internal/waitlist"
)

func main() {
	if healthcheck.Requested() { // used by the container HEALTHCHECK: this image has no shell or curl
		port, _ := strconv.Atoi(os.Getenv("APP_PORT"))
		if port == 0 {
			port = 8080
		}
		healthcheck.Run(port, "/readyz")
	}
	if len(os.Args) == 2 && os.Args[1] == "sentry-test" { // docker compose exec api /usr/local/bin/api sentry-test
		os.Exit(sentryTest())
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
	if cfg.WorkerChecksOnly { // it relaxes the production checks, which is only safe for a worker that serves nobody
		return errors.New("invalid configuration:\nWORKER_CHECKS_ONLY: for regional workers only; it must not reach the API")
	}
	log := logging.New(os.Stdout, cfg.LogLevel, cfg.IsProduction())
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL, cfg.DBMaxConns, cfg.DBConnectTimout, database.Limits{IdleInTransaction: cfg.DBIdleTxTimeout, Statement: cfg.DBStatementTimeout})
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
	apiMetrics := metrics.NewAPI()
	metrics.RegisterPool(apiMetrics.Registry, pool)

	mailer, err := email.New(cfg.EmailProvider, email.SMTPConfig{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword, TLS: cfg.SMTPTLS, CAFile: cfg.SMTPCAFile, From: cfg.EmailFromAddress}, log)
	if err != nil {
		return err
	}
	if cfg.EmailProvider == "console" {
		log.Warn("EMAIL_PROVIDER=console: emails are logged, not delivered (development only)")
	}
	box, err := cfg.SecretBox()
	if err != nil {
		return fmt.Errorf("secrets key: %w", err)
	}
	twoFactorSvc := twofactor.NewService(pool, box, mailer, log, cfg.AppBaseURL)
	auditLog := audit.New(pool, log).WithMetrics(apiMetrics.AuditWrites)
	authSvc, err := auth.NewService(pool, mailer, log, auth.Config{SessionTTL: cfg.SessionTTL, AppBaseURL: cfg.AppBaseURL, TwoFactor: twoFactorSvc, Audit: auditLog,
		AlertsActivated: notifications.AnnounceOpenOutages})
	if err != nil {
		return err
	}

	planSvc := plans.NewService(cfg.AppBaseURL)
	locations := privatelocations.NewService(pool, planSvc).WithAudit(auditLog)
	monitorSvc := monitors.NewService(pool, planSvc, monitors.WithSecretBox(box), monitors.WithRegions(cfg.Regions()), monitors.WithDomainSync(domains.SyncTx))
	// Credentials saved in plain text by an earlier version are encrypted once, here, before any request is served.
	if n, err := monitorSvc.EncryptLegacySecrets(ctx); err != nil {
		return fmt.Errorf("encrypt stored credentials: %w", err)
	} else if n > 0 {
		log.InfoContext(ctx, "encrypted stored monitor credentials", "count", n)
	}

	var provider billing.Provider
	if bc := cfg.Billing(); bc.Enabled() {
		provider = billing.NewStripeProvider(bc.SecretKey)
	} else {
		log.Info("billing disabled: set STRIPE_SECRET_KEY, STRIPE_WEBHOOK_SECRET and the price IDs to enable it")
	}
	billingSvc := billing.NewService(pool, provider, cfg.Billing(), apiMetrics.App, log).WithReporter(reporter)
	// Compare Stripe's prices with the advertised plan prices now and hourly; a mismatch refuses that plan's checkout (internal/billing/prices.go).
	go billingSvc.WatchPrices(ctx, time.Hour)

	// HawkEye's own Telegram bot: learn its name and register its webhook in the background (Telegram may be unreachable at startup).
	var telegramBot *notifications.TelegramBot
	if cfg.TelegramBotToken != "" {
		telegramBot = notifications.NewTelegramBot(cfg.TelegramBotToken, cfg.TelegramWebhookSecret, "", nil)
		jobs.Go(ctx, "telegram setup", log, reporter, func() { telegramBot.Run(ctx, cfg.APIBaseURL+notifications.TelegramWebhookPath, log) })
	} else {
		log.Info("telegram bot disabled: set TELEGRAM_BOT_TOKEN and TELEGRAM_WEBHOOK_SECRET to let customers connect chats with one tap")
	}

	freeTools := newFreeTools(cfg.FreeToolsEnabled, log)
	var apiTokens *apitokens.Service
	var oauthSvc *oauth.Service // connecting Claude and other MCP clients; its tokens are API tokens, so the same switch turns it off
	if cfg.APIKeysEnabled {
		apiTokens = apitokens.NewService(pool, planSvc, mailer, log, cfg.AppBaseURL)
		oauthSvc = oauth.NewService(pool, planSvc, twoFactorSvc, mailer, log, cfg.AppBaseURL)
	} else {
		log.Warn("API keys are turned off (DISABLE_API_KEYS): requests made with a key answer 503")
	}
	socialProviders := newSocialProviders(cfg, log)
	e := httpapi.New(httpapi.Options{
		Logger: log, DB: pool, RequestTimeout: cfg.RequestTimeout, BodyLimit: cfg.BodyLimit,
		Auth: authSvc, Orgs: organizations.NewService(pool), Plans: planSvc, Monitors: monitorSvc, Pool: pool, PgPool: pool,
		Billing: billingSvc, UptimeRobotBaseURL: cfg.UptimeRobotAPIURL, ChecklyBaseURL: cfg.ChecklyAPIURL,
		// Sign-ups and checkouts for OpenAI Ads' Conversions API, sent by the worker. Off (nothing recorded) without OPENAI_ADS_API_KEY.
		AdConversions: adconversions.NewRecorder(pool, cfg.OpenAIAdsAPIKey != ""),
		Account:       account.NewService(pool, authSvc, provider, mailer, log, cfg.AppBaseURL),
		SSLCheck:      freeTools.ssl,
		SiteCheck:     freeTools.site,
		DNSLookup:     freeTools.dns,
		DomainCheck:   freeTools.domain,
		HeaderCheck:   freeTools.headers,
		EmailCheck:    freeTools.email,
		// "Set up from your domain" is for signed-in customers, so it stays on when the public free tools are turned off.
		Discovery: discovery.New(safehttp.Config{}),
		Drafts:    newDrafts(cfg.AnthropicAPIKey, log),
		// The worker runs the analyses (internal/incidentanalysis); the API lets people turn it on and read the results.
		AIAnalysis: cfg.AnthropicAPIKey != "" && cfg.RunAIAnalysis,
		APITokens:  apiTokens,
		TwoFactor:  twoFactorSvc,
		Admins:     cfg.Admins,
		OAuth:      oauthSvc,
		Waitlist:   waitlist.NewService(pool, mailer, log, cfg.AppBaseURL),
		Audit:      auditLog,
		// Test runs of multi-step API checks, through the same SSRF-safe client (and strict policy) as the worker's checks.
		WorkflowChecker: checks.NewChecker(safehttp.Config{}),
		SecretBox:       box,
		SocialProviders: socialProviders,
		AppBaseURL:      cfg.AppBaseURL,
		Version:         cfg.AppVersion,
		Invitations:     invitations.NewService(pool, planSvc, mailer, log, cfg.AppBaseURL),
		Lifecycle:       lifecycle.NewService(pool),
		Milestones:      milestones.NewService(pool),
		Branding:        branding.NewService(pool),
		Contact:         contact.NewService(mailer, log, cfg.SupportAddress, cfg.EmailFromAddress, cfg.AppBaseURL),
		Maintenance:     maintenance.NewService(pool, planSvc),
		// Checks a pipeline asks for after a deploy go through the same SSRF-safe client and strict policy as the worker's.
		Deploys:     deploys.NewService(pool, planSvc, checks.NewChecker(safehttp.Config{}), box),
		Domains:     domains.NewService(pool, planSvc),
		Regions:     cfg.Regions(),
		StatusPages: statuspage.NewService(pool, planSvc),
		ClientLinks: clientlinks.NewService(pool, planSvc),
		PageDomains: statuspagedomains.NewService(pool, planSvc,
			&statuspagedomains.Verifier{Resolver: net.DefaultResolver, Target: cfg.DomainTarget()}, cfg.AppHost()),
		Badges: badges.NewService(pool),
		// The Private locations page and the API's read-only list (docs/plan-private-locations.md).
		PrivateLocations: locations,
		Heartbeats:       heartbeats.NewService(pool, results.NewStore(pool, heartbeats.Thresholds, incidents.Engine{}).WithRegions(cfg.Regions())),
		// Private location agents report results here; they're recorded with the worker's own store settings (docs/plan-private-locations.md).
		Agents: agentapi.New(pool, box, locations,
			results.NewStore(pool, checks.Thresholds{Failure: cfg.FailureThreshold, Recovery: cfg.RecoveryThreshold}, incidents.Engine{Box: box}).
				WithRegions(cfg.Regions()).WithRecheck(cfg.RecheckDelay),
			agentapi.Config{Lease: cfg.JobLease, MaxAttempts: cfg.JobMaxAttempts}, apiMetrics.App, log),
		Notifications: notifications.NewService(pool, mailer, log, cfg.AppBaseURL, cfg.EmailFromAddress, notifications.WithSecretBox(box), notifications.WithTelegramBot(telegramBot),
			notifications.WithAudit(auditLog)),
		TelegramBot:   telegramBot,
		SecureCookies: cfg.IsProduction(), AuthRateLimitPerMin: cfg.AuthRateLimitPerMin, TrustForwardedFor: cfg.TrustForwardedFor,
		HSTS: cfg.IsProduction(), Metrics: apiMetrics, Limiter: ratelimit.New(pool), Errors: reporter,
		GlobalRateLimitPerMin: cfg.GlobalRateLimitPerMin, OAuthTokenPerMin: cfg.OAuthTokenRateLimitPerMin, EmailActionLimitPerHour: cfg.EmailActionLimitPerHour,
	})
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           e,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      cfg.RequestTimeout + 5*time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Metrics are served on a separate port that must not be published or proxied: they describe internals.
	mux := http.NewServeMux()
	mux.Handle("/metrics", apiMetrics.Handler())
	metricsSrv := &http.Server{Addr: fmt.Sprintf(":%d", cfg.APIMetricsPort), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics server failed", "error", err)
		}
	}()

	// Tell the heartbeat sweeper that pings can reach HawkEye, so it never reports a ping lost while the API was down as a missed job.
	go heartbeats.RunIntake(ctx, pool, log)

	errCh := make(chan error, 1)
	go func() {
		log.Info("api listening", "addr", srv.Addr, "metrics_addr", metricsSrv.Addr, "env", cfg.AppEnv, "version", cfg.AppVersion)
		errtrack.AnnounceStart(reporter, "api", cfg.AppVersion, time.Now())
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		_ = metricsSrv.Shutdown(shutdownCtx)
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}

// sentryTest sends one test event to the configured Sentry project and says whether it was accepted. It exits 0 only when it was.
func sentryTest() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid configuration:\n%v\n", err)
		return 1
	}
	if cfg.SentryDSN == "" {
		fmt.Fprintln(os.Stderr, "SENTRY_DSN is not set in this container's environment, so error tracking is off. Set it in .env.production and redeploy.")
		return 1
	}
	if host, project, ok := errtrack.Describe(cfg.SentryDSN); ok {
		fmt.Printf("sending a test event to project %s at %s (environment %q, release %q)\n", project, host, cfg.AppEnv, cfg.AppVersion)
	}
	rep, err := errtrack.SendTest(errtrack.Config{DSN: cfg.SentryDSN, Environment: cfg.AppEnv, Release: cfg.AppVersion},
		"HawkEye test event: sent on purpose by `api sentry-test`. Nothing is wrong.", 15*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sentry-test:", err)
		return 1
	}
	if !rep.Delivered {
		fmt.Fprintln(os.Stderr, "the test event was NOT delivered:")
		for _, p := range rep.Problems {
			fmt.Fprintln(os.Stderr, "  -", p)
		}
		fmt.Fprintln(os.Stderr, "check that SENTRY_DSN is the DSN of a Go project (Project Settings > Client Keys) and that this server can reach it.")
		return 1
	}
	fmt.Printf("delivered (event %s). It appears under Issues in Sentry within a minute, tagged component=sentry-test.\n", rep.EventID)
	return 0
}

// freeToolSet holds the public checkers. They stay nil when DISABLE_FREE_TOOLS is set, and their endpoints then answer 503.
type freeToolSet struct {
	ssl     *sslcheck.Service
	site    *sitecheck.Service
	dns     *dnslookup.Service
	domain  *domaincheck.Service
	headers *headercheck.Service
	email   *emailcheck.Service
}

func newFreeTools(enabled bool, log *slog.Logger) freeToolSet {
	if !enabled {
		log.Info("free tools disabled (DISABLE_FREE_TOOLS): the SSL checker, website checker, DNS lookup, domain expiry checker, security headers checker and email check answer 503")
		return freeToolSet{}
	}
	// The zero safehttp.Config is the strict production destination policy: public addresses only, ports 80 and 443. The DNS lookup asks
	// public resolvers over HTTPS, never this server's own resolver, and the email check reads its records through it. The domain expiry checker asks registries with the same clients as the
	// worker's expiry job.
	dns := dnslookup.New(dnslookup.PublicResolvers())
	return freeToolSet{ssl: sslcheck.New(safehttp.Config{}), site: sitecheck.New(safehttp.Config{}), dns: dns, email: emailcheck.New(dns),
		domain:  domaincheck.New(domains.NewRDAP(safehttp.New(safehttp.Config{}, 20*time.Second)), domains.NewWHOIS()),
		headers: headercheck.New(safehttp.Config{})}
}

// newDrafts returns the AI incident-update drafter, or nil (the feature off, and the app says so) when no Anthropic API key is set.
func newDrafts(key string, log *slog.Logger) *incidentdraft.Service {
	if key == "" {
		log.Info("AI-drafted incident updates are off: ANTHROPIC_API_KEY is not set")
		return nil
	}
	return incidentdraft.New(key)
}

// newSocialProviders sets up sign-in with Google, GitHub and X: each provider whose client ID and secret are set, unless DISABLE_SOCIAL_SIGN_IN.
// The callback is on the app's own address, which proxies /api to this server.
func newSocialProviders(cfg config.Config, log *slog.Logger) map[string]socialauth.Provider {
	if !cfg.SocialSignInEnabled {
		log.Warn("sign in with Google, GitHub and X is turned off (DISABLE_SOCIAL_SIGN_IN): email and password still work")
		return nil
	}
	out := map[string]socialauth.Provider{}
	callback := func(p string) string {
		return strings.TrimSuffix(cfg.AppBaseURL, "/") + "/api/v1/auth/social/" + p + "/callback"
	}
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		out[socialauth.Google] = socialauth.NewGoogle(socialauth.Config{ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret,
			RedirectURL: callback(socialauth.Google)})
	}
	if cfg.GitHubClientID != "" && cfg.GitHubClientSecret != "" {
		out[socialauth.GitHub] = socialauth.NewGitHub(socialauth.Config{ClientID: cfg.GitHubClientID, ClientSecret: cfg.GitHubClientSecret,
			RedirectURL: callback(socialauth.GitHub)})
	}
	if cfg.XClientID != "" && cfg.XClientSecret != "" {
		out[socialauth.X] = socialauth.NewX(socialauth.Config{ClientID: cfg.XClientID, ClientSecret: cfg.XClientSecret, RedirectURL: callback(socialauth.X)})
	}
	if len(out) == 0 {
		log.Info("sign in with Google, GitHub and X is not set up: set GOOGLE_CLIENT_ID/GOOGLE_CLIENT_SECRET, GITHUB_CLIENT_ID/GITHUB_CLIENT_SECRET or X_CLIENT_ID/X_CLIENT_SECRET to offer it")
	}
	return out
}
