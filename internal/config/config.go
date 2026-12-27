// Package config loads and validates application configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"github.com/labstack/gommon/bytes"
	"hawkeye/internal/billing"
	"hawkeye/internal/canary"
	"hawkeye/internal/regions"
	"hawkeye/internal/secrets"
	"log/slog"
	"math"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"

	placeholderSessionSecret = "replace_with_a_secure_random_secret"
	minSessionSecretLen      = 32
)

// Config holds all runtime settings. Later phases add email, Stripe, worker and retention settings.
type Config struct {
	AppEnv     string
	Port       int
	AppBaseURL string
	APIBaseURL string

	DatabaseURL     string
	DBMaxConns      int32
	DBConnectTimout time.Duration
	// Admins (ADMINS: comma-separated email addresses) may open the staff page, with a verified address and two-factor on. Lowercase; empty: nobody.
	Admins []string
	// DBIdleTxTimeout and DBStatementTimeout (DB_IDLE_TX_TIMEOUT, DB_STATEMENT_TIMEOUT) bound HawkEye's own database connections; 0 turns one off
	// (database.Limits, docs/plan-database-timeouts.md).
	DBIdleTxTimeout    time.Duration
	DBStatementTimeout time.Duration

	SessionSecret string
	// SecretsKey (base64, 32 bytes) encrypts stored monitor credentials. Required in production; development derives a key from SESSION_SECRET.
	SecretsKey string

	LogLevel slog.Level

	RequestTimeout  time.Duration
	BodyLimit       int64 // bytes; BODY_LIMIT takes a size such as 1M
	ShutdownTimeout time.Duration

	SessionTTL          time.Duration
	AuthRateLimitPerMin int
	TrustForwardedFor   bool
	// FreeToolsEnabled turns the public SSL and website checkers on (the default). DISABLE_FREE_TOOLS=true makes their endpoints answer 503: the
	// switch to reach for if they are being abused.
	FreeToolsEnabled bool
	// APIKeysEnabled lets API keys authenticate (the default). DISABLE_API_KEYS=true makes every request with a key answer 503 while browser sessions
	// keep working: the switch to reach for if keys are being abused.
	APIKeysEnabled bool
	// Sign in with Google, GitHub and X (docs/plan-social-sign-in.md). A provider is offered only when both its client ID and secret are set;
	// DISABLE_SOCIAL_SIGN_IN=true turns them all off (email and password keep working).
	GoogleClientID      string
	GoogleClientSecret  string
	GitHubClientID      string
	GitHubClientSecret  string
	XClientID           string
	XClientSecret       string
	SocialSignInEnabled bool

	EmailProvider    string
	EmailFromAddress string
	SupportAddress   string // where contact-form messages are delivered
	SMTPHost         string
	SMTPPort         int
	SMTPUsername     string
	SMTPPassword     string
	SMTPTLS          string
	SMTPCAFile       string

	APIMetricsPort        int
	GlobalRateLimitPerMin int
	// OAuthTokenRateLimitPerMin caps requests to /oauth/token and /oauth/revoke per client IP address. Every Claude user's token requests come from
	// Anthropic's servers (a small address range), so this is in effect a ceiling on all Claude traffic, not a per-person limit: keep it generous.
	OAuthTokenRateLimitPerMin int
	EmailActionLimitPerHour   int
	AllowInsecureDatabase     bool

	SentryDSN  string
	AppVersion string
	// AnthropicAPIKey turns on AI-drafted incident updates (internal/incidentdraft) and AI incident analysis (internal/incidentanalysis). Empty:
	// both are off and say so.
	AnthropicAPIKey string
	// RunAIAnalysis runs AI incident analyses on this worker, when AnthropicAPIKey is set. AI_ANALYSIS_ENABLED=false turns off only this feature
	// (on both the API and the worker), for example during an incident with the model provider; analyses wait until it is back on.
	RunAIAnalysis bool
	// OpenAIAdsAPIKey turns on server-side conversion reporting to OpenAI Ads (internal/adconversions), for the pixel OpenAIAdsPixelID (the one the
	// web app's pixel uses). Empty: nothing is recorded or sent from the server; the browser pixel still runs.
	OpenAIAdsAPIKey  string
	OpenAIAdsPixelID string

	// Monitoring engine (worker process).
	// CheckRegions lists where checks can run: "code[:Name],…", the first being the primary. WorkerRegion is the one this worker process serves
	// (default: the primary). Every process (API, scheduler, workers) must be given the same CheckRegions.
	CheckRegions string
	WorkerRegion string
	// CheckDeny lists HawkEye's own public addresses, which TCP checks refuse like private ones so a customer can't point a monitor at HawkEye's
	// own services. It joins two comma-separated lists of IPs or CIDRs: CHECK_DENY_OWN, which scripts/deploy.sh works out on every release (this
	// server's addresses and every linked regional worker's), and CHECK_DENY_ADDRESSES, any extra ones set in the secret manager. Empty denies
	// nothing beyond the private ranges.
	CheckDeny []netip.Prefix

	// WorkerConcurrency is how many checks a worker runs at once (default 30). Checks mostly wait on the network, so 30 kept 1,400 monitors on
	// time on a 2-CPU server with the database at a quarter of its CPU; 10 fell behind at about 1,100 monitors checked every minute
	// (docs/plan-sub-minute-checks.md, cmd/loadtest).
	WorkerConcurrency int
	// WorkerChecksOnly makes a worker run checks and nothing else: no scheduler, alert delivery, billing or scheduled emails. It is for regional
	// hosts, which then need only the database and the secrets key, and it switches off the production rules for settings such a host never uses.
	WorkerChecksOnly bool
	RunScheduler     bool
	// RunShadowSlowdowns replays new results against response-time baselines on workers running the scheduler, recording the "slower than usual"
	// slowdowns that would have opened, without alerting (internal/slowshadow). DISABLE_SHADOW_SLOWDOWNS=true turns it off.
	RunShadowSlowdowns bool
	SchedulerInterval  time.Duration
	SchedulerBatch     int
	QueueMaxDepth      int
	JobLease           time.Duration
	JobMaxAttempts     int
	PollInterval       time.Duration
	FailureThreshold   int
	RecoveryThreshold  int
	// RecheckDelay is how long after a healthy monitor's first failure the same location checks it again, instead of waiting a whole interval to
	// confirm the failure (docs/plan-immediate-recheck.md). 0 turns immediate re-checks off.
	RecheckDelay      time.Duration
	WorkerMetricsPort int
	NotifyMaxAttempts int
	// AlertGroupWindow: after an alert reaches a destination, further alerts of the same kind within this window are sent together as one message
	// (docs/plan-alert-grouping.md). 0 turns grouping off for the installation; each organization's owner can also turn it off.
	AlertGroupWindow time.Duration
	// CanaryURLs: comma-separated https endpoints the worker probes to tell its own network trouble from a customer's site being down. Empty uses the
	// built-in three (Cloudflare, Google, Apple); "off" disables the canary. CanaryInterval is how often it probes in the background.
	CanaryURLs     string
	CanaryInterval time.Duration
	// StatusHeartbeatURL and StatusHeartbeatToken: the primary worker tells HawkEye's public status page (status/, internal/statusbeat) every
	// minute that checks are running. Both or neither; empty sends nothing.
	StatusHeartbeatURL string
	// UptimeRobotAPIURL points UptimeRobot imports at a recorded account for local runs (UPTIMEROBOT_API_URL). Refused in production, where
	// imports only ever read https://api.uptimerobot.com/v3.
	UptimeRobotAPIURL string
	// ChecklyAPIURL is the same for Checkly imports (CHECKLY_API_URL): production ones only ever read https://api.checklyhq.com.
	ChecklyAPIURL        string
	StatusHeartbeatToken string
	RunRetention         bool
	RetentionInterval    time.Duration
	RetentionBatch       int
	// Domain expiry lookups (RDAP, WHOIS fallback). A pass looks for due domains every DomainCheckInterval; each domain is looked up again after
	// DomainRecheckInterval, with DomainLookupPace between lookups so registries are not hammered.
	RunDomainChecks       bool
	DomainCheckInterval   time.Duration
	DomainRecheckInterval time.Duration
	DomainLookupPace      time.Duration

	// Status pages on customers' own domains (internal/statuspagedomains). StatusPageDomainTarget is the name their CNAME records point at; it must
	// reach this server, unproxied (infra/ makes it a CNAME to the apex). Unset, it is "domains." plus APP_BASE_URL's host (domains.hawkeye.observer). The primary worker re-checks
	// claimed domains' records (RunStatusPageDomains); a checks-only worker never does.
	StatusPageDomainTarget string
	RunStatusPageDomains   bool

	// Onboarding emails to new accounts that have not added a monitor (internal/lifecycle). Off until LifecycleFromAddress is set, so deploying the
	// code sends nothing before the sender is verified with the email provider and its replies reach a mailbox someone reads.
	RunLifecycle           bool
	LifecycleInterval      time.Duration
	LifecycleFromAddress   string // "HawkEye <customer_support@hawkeye.observer>"; empty turns the emails off
	LifecycleReplyTo       string // defaults to the From address
	LifecyclePostalAddress string // optional, shown in the footer of these emails

	// The Monday summary email (internal/weeklysummary), on by default for every verified member; each person can turn it off. It is sent from the
	// lifecycle sender when one is set (so bulk mail never affects the alert sender's reputation), otherwise from the normal sender.
	RunWeeklySummary      bool
	WeeklySummaryInterval time.Duration

	// Finds the milestones organizations reach (30 and 100 days, uptime, first incident resolved) for the share cards (internal/milestones).
	RunMilestones      bool
	MilestonesInterval time.Duration

	// Monthly PDF report emails to organizations that turned them on (internal/monthlyreport). They come from the normal sender, so nothing to set up.
	RunMonthlyReports     bool
	MonthlyReportInterval time.Duration

	StripeSecretKey     string
	StripeWebhookSecret string
	StripePricePro      string
	StripePriceAgency   string
	// Yearly prices (both or neither); named in the secret manager as billing.EnvPriceProAnnual and billing.EnvPriceAgencyAnnual.
	StripePriceProAnnual    string
	StripePriceAgencyAnnual string

	// HawkEye's own Telegram bot (from @BotFather), which customers add to a chat to receive alerts there. Both or neither: without them only the
	// "use your own bot" option is offered. The webhook secret is what Telegram sends back on every update, so the endpoint knows the caller.
	TelegramBotToken      string
	TelegramWebhookSecret string
}

var (
	telegramBotToken      = regexp.MustCompile(`^\d{3,20}:[A-Za-z0-9_-]{20,100}$`)
	telegramWebhookSecret = regexp.MustCompile(`^[A-Za-z0-9_-]{16,256}$`)
	openAIAdsToken        = regexp.MustCompile(`^[!#-&(-~]{1,512}$`) // visible ASCII without a space, double or single quote (unsafe in a .env file)
)

// dbSSLMode extracts sslmode from a PostgreSQL URL ("" if absent or unparseable).
func dbSSLMode(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Query().Get("sslmode")
}

func (c Config) IsProduction() bool { return c.AppEnv == EnvProduction }

// Billing returns the payment-provider settings. Billing is simply disabled when none are set.
// SecretBox returns the cipher used to protect stored monitor credentials. Outside production a key is derived from SESSION_SECRET when none
// is set, so a fresh checkout works; production refuses to start without a dedicated key (see validation).
// Regions returns the configured regions (a single "primary" region when CHECK_REGIONS is empty).
// DomainTarget is the name customers point their status page domains' CNAME records at: STATUS_PAGE_DOMAIN_TARGET, or "domains." plus
// APP_BASE_URL's host.
func (c Config) DomainTarget() string {
	if t := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.StatusPageDomainTarget), ".")); t != "" {
		return t
	}
	host := c.AppBaseURL
	if u, err := url.Parse(c.AppBaseURL); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	return "domains." + strings.ToLower(host)
}

// AppHost is APP_BASE_URL's host name: HawkEye's own, which nobody may claim for a status page.
func (c Config) AppHost() string {
	if u, err := url.Parse(c.AppBaseURL); err == nil {
		return strings.ToLower(u.Hostname())
	}
	return ""
}

func (c Config) CanaryURLList() []string {
	switch strings.ToLower(strings.TrimSpace(c.CanaryURLs)) {
	case "":
		return canary.DefaultURLs
	case "off", "none", "false", "disabled":
		return nil
	}
	var out []string
	for _, u := range strings.Split(c.CanaryURLs, ",") {
		if u = strings.TrimSpace(u); u != "" {
			out = append(out, u)
		}
	}
	return out
}

func (c Config) Regions() regions.Set {
	set, _ := regions.Parse(c.CheckRegions) // validated by Load
	return set
}

// Region is the region this worker process serves: WORKER_REGION, or the primary.
func (c Config) Region() string {
	if c.WorkerRegion != "" {
		return c.WorkerRegion
	}
	return c.Regions().Primary()
}

// MaxWorkerConcurrency bounds WORKER_CONCURRENCY (validated at load); it also keeps the worker's pool size far inside int32.
const MaxWorkerConcurrency = 1000

// WorkerPoolConns is the database pool size for the worker: one connection per concurrent check, the scheduler, the sampler and some
// headroom, but never fewer than DB_MAX_CONNS. The range is checked here, next to the conversion, not only at load time.
func (c Config) WorkerPoolConns() int32 {
	n := min(max(c.WorkerConcurrency, 1), MaxWorkerConcurrency) // load() rejects values outside 1..MaxWorkerConcurrency; this keeps the sum below small
	want := int64(n) + 4
	if want > math.MaxInt32 { // cannot happen while MaxWorkerConcurrency is small; stated here so the narrowing below is checked where it happens
		return math.MaxInt32
	}
	return max(c.DBMaxConns, int32(want))
}

func (c Config) SecretBox() (*secrets.Box, error) {
	if c.SecretsKey != "" {
		return secrets.New(c.SecretsKey)
	}
	if c.IsProduction() {
		return nil, secrets.ErrNoKey
	}
	return secrets.NewFromPassphrase("development:" + c.SessionSecret)
}

func (c Config) Billing() billing.Config {
	return billing.Config{SecretKey: c.StripeSecretKey, WebhookSecret: c.StripeWebhookSecret,
		PricePro: c.StripePricePro, PriceAgency: c.StripePriceAgency,
		PriceProAnnual: c.StripePriceProAnnual, PriceAgencyAnnual: c.StripePriceAgencyAnnual, AppBaseURL: c.AppBaseURL}
}

// Load reads configuration from the process environment and validates it.
func Load() (Config, error) { return load(os.Getenv) }

func load(get func(string) string) (Config, error) {
	var errs []error
	str := func(key, def string) string {
		if v := strings.TrimSpace(get(key)); v != "" {
			return v
		}
		return def
	}
	integer := func(key string, def int) int {
		v := strings.TrimSpace(get(key))
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: must be an integer", key))
			return def
		}
		return n
	}
	// integer32 is for settings stored in an int32: ParseInt with bitSize 32 rejects values that would silently wrap (for example
	// 4294967297 becoming 1) instead of narrowing an int after the fact.
	integer32 := func(key string, def int32) int32 {
		v := strings.TrimSpace(get(key))
		if v == "" {
			return def
		}
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: must be an integer that fits in 32 bits", key))
			return def
		}
		return int32(n)
	}
	duration := func(key string, def time.Duration) time.Duration {
		v := strings.TrimSpace(get(key))
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s: must be a positive duration such as 10s", key))
			return def
		}
		return d
	}

	// limit is a duration that may also be 0, which turns the limit off.
	limit := func(key string, def time.Duration) time.Duration {
		v := strings.TrimSpace(get(key))
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			errs = append(errs, fmt.Errorf("%s: must be a duration such as 30s, or 0 to turn the limit off", key))
			return def
		}
		return d
	}

	byteSize := func(key, def string) int64 {
		n, err := bytes.Parse(str(key, def))
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("%s: must be a size such as 1M", key))
		}
		return n
	}

	boolean := func(key string) bool {
		v := strings.TrimSpace(get(key))
		if v == "" {
			return false
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: must be true or false", key))
		}
		return b
	}

	c := Config{
		AppEnv:             str("APP_ENV", EnvDevelopment),
		Port:               integer("APP_PORT", 8080),
		AppBaseURL:         str("APP_BASE_URL", "http://localhost:3000"),
		APIBaseURL:         str("API_BASE_URL", "http://localhost:8080"),
		DatabaseURL:        str("DATABASE_URL", ""),
		DBMaxConns:         integer32("DB_MAX_CONNS", 10),
		DBConnectTimout:    duration("DB_CONNECT_TIMEOUT", 10*time.Second),
		DBIdleTxTimeout:    limit("DB_IDLE_TX_TIMEOUT", time.Minute),
		DBStatementTimeout: limit("DB_STATEMENT_TIMEOUT", 30*time.Second),
		SessionSecret:      str("SESSION_SECRET", ""),
		SecretsKey:         str("SECRETS_ENCRYPTION_KEY", ""),
		RequestTimeout:     duration("REQUEST_TIMEOUT", 30*time.Second),
		BodyLimit:          byteSize("BODY_LIMIT", "1M"),
		ShutdownTimeout:    duration("SHUTDOWN_TIMEOUT", 15*time.Second),

		SessionTTL:          duration("SESSION_TTL", 14*24*time.Hour),
		AuthRateLimitPerMin: integer("AUTH_RATE_LIMIT_PER_MIN", 10),
		TrustForwardedFor:   boolean("TRUST_FORWARDED_FOR"),
		FreeToolsEnabled:    !boolean("DISABLE_FREE_TOOLS"),
		APIKeysEnabled:      !boolean("DISABLE_API_KEYS"),
		GoogleClientID:      str("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret:  str("GOOGLE_CLIENT_SECRET", ""),
		GitHubClientID:      str("GITHUB_CLIENT_ID", ""),
		GitHubClientSecret:  str("GITHUB_CLIENT_SECRET", ""),
		XClientID:           str("X_CLIENT_ID", ""),
		XClientSecret:       str("X_CLIENT_SECRET", ""),
		SocialSignInEnabled: !boolean("DISABLE_SOCIAL_SIGN_IN"),

		CheckRegions:         str("CHECK_REGIONS", ""),
		CanaryURLs:           str("CANARY_URLS", ""),
		CanaryInterval:       duration("CANARY_INTERVAL", time.Minute),
		StatusHeartbeatURL:   str("STATUS_HEARTBEAT_URL", ""),
		UptimeRobotAPIURL:    str("UPTIMEROBOT_API_URL", ""),
		ChecklyAPIURL:        str("CHECKLY_API_URL", ""),
		StatusHeartbeatToken: str("STATUS_HEARTBEAT_TOKEN", ""),
		WorkerRegion:         str("WORKER_REGION", ""),
		WorkerConcurrency:    integer("WORKER_CONCURRENCY", 30),
		WorkerChecksOnly:     boolean("WORKER_CHECKS_ONLY"),
		RunScheduler:         !boolean("DISABLE_SCHEDULER"),
		RunShadowSlowdowns:   !boolean("DISABLE_SHADOW_SLOWDOWNS"),
		SchedulerInterval:    duration("SCHEDULER_INTERVAL", time.Second),
		SchedulerBatch:       integer("SCHEDULER_BATCH", 200),
		QueueMaxDepth:        integer("QUEUE_MAX_DEPTH", 1000),
		JobLease:             duration("JOB_LEASE", 2*time.Minute),
		JobMaxAttempts:       integer("JOB_MAX_ATTEMPTS", 3),
		PollInterval:         duration("WORKER_POLL_INTERVAL", time.Second),
		FailureThreshold:     integer("FAILURE_THRESHOLD", 2),
		RecoveryThreshold:    integer("RECOVERY_THRESHOLD", 2),
		RecheckDelay:         duration("RECHECK_DELAY", 15*time.Second),
		WorkerMetricsPort:    integer("WORKER_METRICS_PORT", 9090),
		NotifyMaxAttempts:    integer("NOTIFY_MAX_ATTEMPTS", 6),
		AlertGroupWindow:     duration("ALERT_GROUP_WINDOW", 2*time.Minute),
		RunRetention:         !boolean("DISABLE_RETENTION"),
		RetentionInterval:    duration("RETENTION_INTERVAL", time.Hour),
		RetentionBatch:       integer("RETENTION_BATCH", 5000),

		RunDomainChecks:       !boolean("DISABLE_DOMAIN_CHECKS"),
		DomainCheckInterval:   duration("DOMAIN_CHECK_INTERVAL", 10*time.Minute),
		DomainRecheckInterval: duration("DOMAIN_RECHECK_INTERVAL", 24*time.Hour),
		DomainLookupPace:      duration("DOMAIN_LOOKUP_PACE", 500*time.Millisecond),

		StatusPageDomainTarget: str("STATUS_PAGE_DOMAIN_TARGET", ""),
		RunStatusPageDomains:   !boolean("DISABLE_STATUS_PAGE_DOMAIN_CHECKS"),

		RunLifecycle:           !boolean("DISABLE_LIFECYCLE_EMAILS"),
		LifecycleInterval:      duration("LIFECYCLE_INTERVAL", 10*time.Minute),
		LifecycleFromAddress:   str("LIFECYCLE_FROM_ADDRESS", ""),
		LifecycleReplyTo:       str("LIFECYCLE_REPLY_TO", ""),
		LifecyclePostalAddress: str("LIFECYCLE_POSTAL_ADDRESS", ""),

		RunWeeklySummary:      !boolean("DISABLE_WEEKLY_SUMMARY"),
		WeeklySummaryInterval: duration("WEEKLY_SUMMARY_INTERVAL", 15*time.Minute),
		RunMonthlyReports:     !boolean("DISABLE_MONTHLY_REPORTS"),
		RunMilestones:         !boolean("DISABLE_MILESTONES"),
		MilestonesInterval:    duration("MILESTONES_INTERVAL", time.Hour),
		RunAIAnalysis:         str("AI_ANALYSIS_ENABLED", "true") != "false",
		MonthlyReportInterval: duration("MONTHLY_REPORT_INTERVAL", time.Hour),

		StripeSecretKey:         str("STRIPE_SECRET_KEY", ""),
		StripeWebhookSecret:     str("STRIPE_WEBHOOK_SECRET", ""),
		StripePricePro:          str("STRIPE_PRICE_PRO_ID", ""),
		StripePriceAgency:       str("STRIPE_PRICE_AGENCY_ID", ""),
		StripePriceProAnnual:    str(billing.EnvPriceProAnnual, ""),
		StripePriceAgencyAnnual: str(billing.EnvPriceAgencyAnnual, ""),

		TelegramBotToken:      str("TELEGRAM_BOT_TOKEN", ""),
		TelegramWebhookSecret: str("TELEGRAM_WEBHOOK_SECRET", ""),

		EmailProvider: str("EMAIL_PROVIDER", "console"),
		SMTPHost:      str("SMTP_HOST", ""),
		SMTPPort:      integer("SMTP_PORT", 587),
		SMTPUsername:  str("SMTP_USERNAME", ""),
		SMTPPassword:  str("SMTP_PASSWORD", ""),
		SMTPTLS:       str("SMTP_TLS", "starttls"),
		SMTPCAFile:    str("SMTP_CA_FILE", ""),

		APIMetricsPort:            integer("API_METRICS_PORT", 9091),
		GlobalRateLimitPerMin:     integer("GLOBAL_RATE_LIMIT_PER_MIN", 600),
		OAuthTokenRateLimitPerMin: integer("OAUTH_TOKEN_RATE_LIMIT_PER_MIN", 1200),
		EmailActionLimitPerHour:   integer("EMAIL_ACTION_LIMIT_PER_HOUR", 3),
		AllowInsecureDatabase:     boolean("ALLOW_INSECURE_DATABASE"),

		SentryDSN:        str("SENTRY_DSN", ""),
		AnthropicAPIKey:  str("ANTHROPIC_API_KEY", ""),
		OpenAIAdsAPIKey:  str("OPENAI_ADS_API_KEY", ""),
		OpenAIAdsPixelID: str("OPENAI_ADS_PIXEL_ID", "BQzFQqkTH5HXxdU4vT171u"), // OPENAI_PIXEL_ID in web/src/analytics.ts
		AppVersion:       str("APP_VERSION", "dev"),
		EmailFromAddress: str("EMAIL_FROM_ADDRESS", "alerts@example.com"),
		SupportAddress:   str("CONTACT_TO_ADDRESS", "support@example.com"),
	}

	for _, a := range strings.Split(get("ADMINS"), ",") {
		if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
			c.Admins = append(c.Admins, a)
		}
	}
	c.CheckDeny = append(parseDeny("CHECK_DENY_OWN", get("CHECK_DENY_OWN"), &errs), parseDeny("CHECK_DENY_ADDRESSES", get("CHECK_DENY_ADDRESSES"), &errs)...)

	if c.SecretsKey != "" {
		if _, err := secrets.New(c.SecretsKey); err != nil {
			errs = append(errs, fmt.Errorf("SECRETS_ENCRYPTION_KEY: %w", err))
		}
	}
	if err := c.LogLevel.UnmarshalText([]byte(str("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, errors.New("LOG_LEVEL: must be one of debug, info, warn, error"))
	}

	switch c.AppEnv {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV: must be %s, %s or %s", EnvDevelopment, EnvTest, EnvProduction))
	}
	if c.Port < 1 || c.Port > 65535 {
		errs = append(errs, errors.New("APP_PORT: must be between 1 and 65535"))
	}
	if c.DBMaxConns < 1 {
		errs = append(errs, errors.New("DB_MAX_CONNS: must be at least 1"))
	}
	if c.AuthRateLimitPerMin < 1 {
		errs = append(errs, errors.New("AUTH_RATE_LIMIT_PER_MIN: must be at least 1"))
	}
	switch c.EmailProvider {
	case "console":
	case "smtp":
		if c.SMTPHost == "" {
			errs = append(errs, errors.New("SMTP_HOST: required when EMAIL_PROVIDER=smtp"))
		}
		if c.SMTPPort < 1 || c.SMTPPort > 65535 {
			errs = append(errs, errors.New("SMTP_PORT: must be between 1 and 65535"))
		}
		switch c.SMTPTLS {
		case "starttls", "implicit", "none":
		default:
			errs = append(errs, errors.New("SMTP_TLS: must be starttls, implicit or none"))
		}
		if _, err := mail.ParseAddress(c.SupportAddress); err != nil {
			errs = append(errs, errors.New("CONTACT_TO_ADDRESS: must be a valid email address"))
		}
		if _, err := mail.ParseAddress(c.EmailFromAddress); err != nil {
			errs = append(errs, errors.New("EMAIL_FROM_ADDRESS: must be a valid email address"))
		}
	default:
		errs = append(errs, errors.New("EMAIL_PROVIDER: must be console or smtp"))
	}
	if c.APIMetricsPort < 1 || c.APIMetricsPort > 65535 || c.APIMetricsPort == c.Port {
		errs = append(errs, errors.New("API_METRICS_PORT: must be a valid port different from APP_PORT"))
	}
	if c.GlobalRateLimitPerMin < 1 {
		errs = append(errs, errors.New("GLOBAL_RATE_LIMIT_PER_MIN: must be at least 1"))
	}
	if c.OAuthTokenRateLimitPerMin < 1 {
		errs = append(errs, errors.New("OAUTH_TOKEN_RATE_LIMIT_PER_MIN: must be at least 1"))
	}
	if c.EmailActionLimitPerHour < 1 {
		errs = append(errs, errors.New("EMAIL_ACTION_LIMIT_PER_HOUR: must be at least 1"))
	}
	for key, v := range map[string]int{
		"WORKER_CONCURRENCY": c.WorkerConcurrency, "SCHEDULER_BATCH": c.SchedulerBatch, "QUEUE_MAX_DEPTH": c.QueueMaxDepth,
		"JOB_MAX_ATTEMPTS": c.JobMaxAttempts, "FAILURE_THRESHOLD": c.FailureThreshold, "RECOVERY_THRESHOLD": c.RecoveryThreshold, "NOTIFY_MAX_ATTEMPTS": c.NotifyMaxAttempts, "RETENTION_BATCH": c.RetentionBatch,
	} {
		if v < 1 {
			errs = append(errs, fmt.Errorf("%s: must be at least 1", key))
		}
	}
	if c.WorkerConcurrency > MaxWorkerConcurrency {
		errs = append(errs, fmt.Errorf("WORKER_CONCURRENCY: must be at most %d", MaxWorkerConcurrency))
	}
	// A lease shorter than the longest possible check (30s timeout plus connection setup) would let a second
	// worker pick up a job that is still running.
	if c.JobLease < time.Minute {
		errs = append(errs, errors.New("JOB_LEASE: must be at least 1m (longer than the maximum check time)"))
	}
	if set, err := regions.Parse(c.CheckRegions); err != nil {
		errs = append(errs, fmt.Errorf("CHECK_REGIONS: %w", err))
	} else if c.WorkerRegion != "" && !set.Has(c.WorkerRegion) {
		errs = append(errs, errors.New("WORKER_REGION: must be one of the codes listed in CHECK_REGIONS"))
	}
	for _, u := range c.CanaryURLList() {
		if p, err := url.Parse(u); err != nil || p.Scheme != "https" || p.Hostname() == "" {
			errs = append(errs, fmt.Errorf("CANARY_URLS: %q is not an https URL", u))
		}
	}
	if c.RecheckDelay != 0 && (c.RecheckDelay < 5*time.Second || c.RecheckDelay > 5*time.Minute) {
		errs = append(errs, errors.New("RECHECK_DELAY: must be 0 (off) or between 5s and 5m"))
	}
	if c.AlertGroupWindow != 0 && (c.AlertGroupWindow < 30*time.Second || c.AlertGroupWindow > 15*time.Minute) {
		errs = append(errs, errors.New("ALERT_GROUP_WINDOW: must be 0 (off) or between 30s and 15m"))
	}
	if c.DomainCheckInterval < time.Minute {
		errs = append(errs, errors.New("DOMAIN_CHECK_INTERVAL: must be at least 1m"))
	}
	if c.DomainRecheckInterval < time.Hour {
		errs = append(errs, errors.New("DOMAIN_RECHECK_INTERVAL: must be at least 1h (registries rate-limit lookups)"))
	}
	if c.DomainLookupPace < 0 {
		errs = append(errs, errors.New("DOMAIN_LOOKUP_PACE: must not be negative"))
	}
	if c.MonthlyReportInterval < time.Minute {
		errs = append(errs, errors.New("MONTHLY_REPORT_INTERVAL: must be at least 1m"))
	}
	if c.LifecycleInterval < time.Minute {
		errs = append(errs, errors.New("LIFECYCLE_INTERVAL: must be at least 1m"))
	}
	for key, v := range map[string]string{"LIFECYCLE_FROM_ADDRESS": c.LifecycleFromAddress, "LIFECYCLE_REPLY_TO": c.LifecycleReplyTo} {
		if v == "" {
			continue
		}
		if _, err := mail.ParseAddress(v); err != nil {
			errs = append(errs, fmt.Errorf("%s: must be a valid email address", key))
		}
	}
	if c.OpenAIAdsAPIKey != "" && !openAIAdsToken.MatchString(c.OpenAIAdsAPIKey) {
		errs = append(errs, errors.New("OPENAI_ADS_API_KEY: must be the Conversions API key from OpenAI Ads Manager (visible characters, no spaces or quotes)"))
	}
	if !openAIAdsToken.MatchString(c.OpenAIAdsPixelID) || len(c.OpenAIAdsPixelID) > 64 {
		errs = append(errs, errors.New("OPENAI_ADS_PIXEL_ID: must be the pixel id from OpenAI Ads Manager (Conversions), at most 64 characters"))
	}
	if (c.TelegramBotToken == "") != (c.TelegramWebhookSecret == "") {
		errs = append(errs, errors.New("TELEGRAM_BOT_TOKEN and TELEGRAM_WEBHOOK_SECRET: set both or neither"))
	}
	if c.TelegramBotToken != "" && !telegramBotToken.MatchString(c.TelegramBotToken) {
		errs = append(errs, errors.New("TELEGRAM_BOT_TOKEN: must be the token from @BotFather (digits, a colon, then letters, digits, _ and -)"))
	}
	if c.TelegramWebhookSecret != "" && !telegramWebhookSecret.MatchString(c.TelegramWebhookSecret) {
		errs = append(errs, errors.New("TELEGRAM_WEBHOOK_SECRET: must be 16 to 256 letters, digits, _ or - (generate with: openssl rand -hex 32)"))
	}
	if c.CanaryInterval < 10*time.Second {
		errs = append(errs, errors.New("CANARY_INTERVAL: must be at least 10s"))
	}
	if c.WorkerMetricsPort < 1 || c.WorkerMetricsPort > 65535 {
		errs = append(errs, errors.New("WORKER_METRICS_PORT: must be between 1 and 65535"))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL: required"))
	}

	if (c.StatusHeartbeatURL == "") != (c.StatusHeartbeatToken == "") {
		errs = append(errs, errors.New("STATUS_HEARTBEAT_URL and STATUS_HEARTBEAT_TOKEN: set both, or neither"))
	} else if c.StatusHeartbeatURL != "" && !strings.HasPrefix(c.StatusHeartbeatURL, "https://") && c.IsProduction() {
		errs = append(errs, errors.New("STATUS_HEARTBEAT_URL: must use https in production (the token travels with every heartbeat)"))
	}

	if c.WorkerChecksOnly {
		c.RunScheduler, c.RunRetention, c.RunDomainChecks, c.RunLifecycle, c.RunWeeklySummary, c.RunMonthlyReports = false, false, false, false, false, false
		c.RunStatusPageDomains, c.RunAIAnalysis, c.RunMilestones = false, false, false
	}

	// Production must never fall back to a development secret.
	if c.IsProduction() {
		if c.ChecklyAPIURL != "" {
			errs = append(errs, errors.New("CHECKLY_API_URL: development only; production imports read Checkly's own API"))
		}
		if c.UptimeRobotAPIURL != "" {
			errs = append(errs, errors.New("UPTIMEROBOT_API_URL: development only; production imports read UptimeRobot's own API"))
		}
		if c.SecretsKey == "" {
			errs = append(errs, errors.New("SECRETS_ENCRYPTION_KEY: required in production (generate with: openssl rand -base64 32); it encrypts stored monitor credentials"))
		}
		if !c.WorkerChecksOnly { // such a worker holds no session, sends no email and builds no links, so it is not given these settings
			if c.SessionSecret == "" || c.SessionSecret == placeholderSessionSecret {
				errs = append(errs, errors.New("SESSION_SECRET: must be set to a unique random value in production"))
			} else if len(c.SessionSecret) < minSessionSecretLen {
				errs = append(errs, fmt.Errorf("SESSION_SECRET: must be at least %d characters in production", minSessionSecretLen))
			}
			if !strings.HasPrefix(c.AppBaseURL, "https://") {
				errs = append(errs, errors.New("APP_BASE_URL: must use https in production"))
			}
			if !strings.HasPrefix(c.APIBaseURL, "https://") {
				errs = append(errs, errors.New("API_BASE_URL: must use https in production"))
			}
			// Alerts and password resets must actually be delivered, and never over an unencrypted channel.
			if c.EmailProvider != "smtp" {
				errs = append(errs, errors.New("EMAIL_PROVIDER: must be smtp in production (console only logs messages)"))
			}
			if c.EmailProvider == "smtp" && c.SMTPTLS == "none" {
				errs = append(errs, errors.New("SMTP_TLS: none is not allowed in production"))
			}
			if strings.HasSuffix(strings.ToLower(c.EmailFromAddress), "@example.com") {
				errs = append(errs, errors.New("EMAIL_FROM_ADDRESS: set a real sender address you control (the default is a placeholder)"))
			}
			if strings.HasSuffix(strings.ToLower(c.SupportAddress), "@example.com") {
				errs = append(errs, errors.New("CONTACT_TO_ADDRESS: set the support inbox that should receive contact-form messages (the default is a placeholder)"))
			}
		}
		if !c.AllowInsecureDatabase {
			if mode := dbSSLMode(c.DatabaseURL); mode == "" || mode == "disable" || mode == "allow" || mode == "prefer" {
				errs = append(errs, fmt.Errorf("DATABASE_URL: sslmode must be require, verify-ca or verify-full in production (got %q); set ALLOW_INSECURE_DATABASE=true only for a database on a private network you control", mode))
			}
		}
	}

	if err := c.Billing().Validate(c.IsProduction()); err != nil {
		errs = append(errs, err)
	}

	return c, errors.Join(errs...)
}

// parseDeny reads one deny list (CHECK_DENY_OWN or CHECK_DENY_ADDRESSES): IP addresses (each its own one-address prefix) and CIDR ranges,
// separated by commas.
func parseDeny(name, v string, errs *[]error) []netip.Prefix {
	var out []netip.Prefix
	for _, item := range strings.Split(v, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if ip, err := netip.ParseAddr(item); err == nil {
			ip = ip.Unmap()
			out = append(out, netip.PrefixFrom(ip, ip.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(item)
		if err != nil {
			*errs = append(*errs, fmt.Errorf("%s: %q is not an IP address or CIDR range", name, item))
			continue
		}
		out = append(out, p.Masked())
	}
	return out
}
