// Package monitors manages monitor definitions. Every query is scoped by organization ID, which
// callers must have authorized; a monitor in another organization is indistinguishable from a missing one.
package monitors

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/baselines"
	"hawkeye/internal/checks"
	"hawkeye/internal/cronschedule"
	"hawkeye/internal/milestones"
	"hawkeye/internal/plans"
	"hawkeye/internal/publichost"
	"hawkeye/internal/regions"
	"hawkeye/internal/secrets"
	"hawkeye/internal/validation"
)

var ErrNotFound = errors.New("monitor not found")

const (
	DefaultTimeoutSeconds = 10 // or half the check interval when that is shorter (DefaultTimeout)
	// Slow-response alerts: the threshold range (ms) and how many checks in a row confirm a slowdown (and its end).
	MinSlowThresholdMs = 100
	MaxSlowThresholdMs = 60000
	DefaultSlowChecks  = 3
	MinSlowChecks      = 2
	MaxSlowChecks      = 10
	MaxIntervalSeconds = 86400
	// MinIntervalSeconds is the shortest check interval any plan can allow, for websites, APIs and TCP ports. No plan goes that low yet
	// (Agency's minimum is 30; docs/plan-fifteen-second-checks.md). DNS stays at MinDNSIntervalSeconds or more, since resolvers cache
	// answers for minutes, and heartbeats and multi-step API checks at MinPeriodSeconds. A monitor's timeout may be at most half its
	// interval, so a 15-second check gives up after 7.
	MinIntervalSeconds    = 15
	MinDNSIntervalSeconds = 30
	MinPeriodSeconds      = 60
	// DefaultIntervalSeconds is how often a new monitor is checked when nothing is chosen, whatever shorter interval the plan allows: checking
	// every 30 seconds doubles the requests a site receives, so it is something a person picks.
	DefaultIntervalSeconds = 60
	MaxTimeoutSeconds      = 30

	// Heartbeat monitors: the expected time between pings (stored as the check interval; heartbeats are exempt from the plan's minimum, since a ping
	// costs one insert rather than a check) and the grace time. A scheduled heartbeat stores its shortest gap between runs as the interval.
	MaxPeriodSeconds     = 30 * 86400
	DefaultPeriodSeconds = 86400
	MinGraceSeconds      = 60
	MaxGraceSeconds      = 7 * 86400
	DefaultGraceSeconds  = 3600

	MaxHeaders     = 20
	MaxAssertions  = 10
	MaxBodyBytes   = 64 << 10
	maxSecretChars = 2048
)

// Monitor types. A website (HTTP) monitor is checked by HawkEye, a DNS monitor has a record looked up by HawkEye, a TCP monitor has a port connected
// to by HawkEye, and a heartbeat monitor waits for the customer's job to ping it.
const (
	TypeHTTP      = "http"
	TypeHeartbeat = "heartbeat"
	TypeDNS       = "dns"
	TypeTCP       = "tcp"
)

// Methods lists the accepted request methods. Only some of them may carry a body.
var Methods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

// A request that may change state on its target (SendsWrite, in graphql.go) is repeated on every check, so it needs a verified email address
// (enforced by the API layer) and a slower minimum interval, unless the customer says it is safe to repeat (repeat_safe). It is also never re-checked (after a failure or a recovery) unless the customer asks
// for it (checks.RecheckAlways).

// MinWriteIntervalSeconds is the fastest a monitor using a write method may run, whatever the plan allows, and its default.
// MinRepeatSafeIntervalSeconds is the fastest once the customer says the request is safe to repeat (repeat_safe).
const (
	MinWriteIntervalSeconds      = 300
	MinRepeatSafeIntervalSeconds = 60
)

// DefaultTimeout is the timeout, in seconds, of a monitor checked every interval seconds when none is chosen.
func DefaultTimeout(interval int) int {
	return max(1, min(DefaultTimeoutSeconds, interval/2))
}

// minWriteInterval is the fastest a request that may change data may be repeated.
func minWriteInterval(repeatSafe bool) int {
	if repeatSafe {
		return MinRepeatSafeIntervalSeconds
	}
	return MinWriteIntervalSeconds
}

func bodyAllowed(method string) bool {
	return method == "POST" || method == "PUT" || method == "PATCH" || method == "DELETE"
}

// reservedHeaders are set by the checker or the HTTP stack, or would change how the response is read.
// Authorization is reserved so credentials go through auth, which is never returned by the API.
var reservedHeaders = map[string]bool{
	"Host": true, "Content-Length": true, "Transfer-Encoding": true, "Connection": true, "Upgrade": true,
	"Te": true, "Trailer": true, "Keep-Alive": true, "Proxy-Authorization": true, "Proxy-Connection": true,
	"Accept-Encoding": true, "User-Agent": true, "Authorization": true, "Cookie2": true, "Expect": true,
}

type Monitor struct {
	ID                 uuid.UUID `json:"id"`
	OrganizationID     uuid.UUID `json:"organization_id"`
	Type               string    `json:"type"` // http, heartbeat, dns, tcp or workflow; fixed when the monitor is created
	Name               string    `json:"name"`
	URL                string    `json:"url"`
	Method             string    `json:"method"`
	ExpectedStatusCode *int      `json:"expected_status_code"` // the one code when exactly one exact code is accepted (older clients read this)
	// ExpectedStatusCodes are the accepted statuses (codes and classes such as 2xx); null means any status below 400.
	ExpectedStatusCodes  checks.StatusCodes `json:"expected_status_codes"`
	CheckIntervalSeconds int                `json:"check_interval_seconds"`
	// EffectiveCheckIntervalSeconds is what the scheduler uses: the stored value raised to the
	// plan minimum, so a downgrade takes effect without rewriting data.
	EffectiveCheckIntervalSeconds int             `json:"effective_check_interval_seconds"`
	TimeoutSeconds                int             `json:"timeout_seconds"`
	Headers                       []checks.Header `json:"headers"`
	Body                          *string         `json:"body"` // null for a GraphQL request: see GraphQL
	// BodyFormat is "text" (the body is sent as written) or "graphql" (GraphQL holds the request, docs/plan-graphql.md).
	BodyFormat    string             `json:"body_format"`
	GraphQL       *GraphQL           `json:"graphql"` // set when BodyFormat is graphql
	Auth          AuthInfo           `json:"auth"`
	Assertions    []checks.Assertion `json:"assertions"`
	SSL           *SSLInfo           `json:"ssl"` // null until a check has seen the monitor's TLS certificate
	Enabled       bool               `json:"enabled"`
	CurrentStatus string             `json:"current_status"`
	Regions       []string           `json:"regions"` // where it is checked from; empty means the primary region only
	// PrivateLocationIDs are the organization's private locations it runs from instead of HawkEye's regions (then regions is empty).
	PrivateLocationIDs []uuid.UUID `json:"private_location_ids"`
	// LocationsOffline: it runs from private locations and none of them is online, so it isn't being checked ("location offline").
	LocationsOffline bool `json:"locations_offline"`
	InMaintenance    bool `json:"in_maintenance"` // a maintenance window covers it right now: checks run but raise no alerts
	// StatsSince is when its stats were last reset: uptime, charts, reports and public pages count from it. Null: from the start.
	StatsSince *time.Time `json:"stats_since"`
	// MaintenanceUntil is when its maintenance ends (the latest end of the windows covering it now); null when not in maintenance.
	MaintenanceUntil *time.Time `json:"maintenance_until"`
	// MaintenanceEndable: a window covering only this monitor is active, so ending its maintenance (DELETE /monitors/:id/maintenance) would end it.
	MaintenanceEndable   bool       `json:"maintenance_endable"`
	LastCheckedAt        *time.Time `json:"last_checked_at"`
	LastSuccessAt        *time.Time `json:"last_success_at"`
	ConsecutiveFailures  int        `json:"consecutive_failures"`
	ConsecutiveSuccesses int        `json:"consecutive_successes"`
	// Slow-response alerts: alert when successful checks stay above SlowThresholdMs (nil: off) for SlowChecks checks in a row.
	SlowThresholdMs *int `json:"slow_threshold_ms"`
	SlowChecks      int  `json:"slow_checks"`
	// SlowUsual: the other mode, alert when responses stay well above what is usual for this monitor at that hour (never with a threshold).
	SlowUsual bool `json:"slow_usual"`
	// UsualResponse: what is usual for this monitor (website, TCP and multi-step monitors), set by Get only.
	UsualResponse *baselines.Usual `json:"usual_response,omitempty"`
	SlowSince     *time.Time       `json:"slow_since"` // set while a slowdown is open: responses are confirmed slow
	SlowCause     *string          `json:"slow_cause"` // while a slowdown is open: what got slower, compared with the past week (null when it can't be said)
	// TraceContext: each check sends a W3C traceparent header with a new trace ID (website, API and multi-step monitors; off by default). A
	// multi-step run sends one trace ID from every step.
	TraceContext bool `json:"trace_context"`
	// TraceURL: a link to a check's trace in the customer's tracing tool, with {trace_id} where the ID goes (docs/plan-tracing.md). HawkEye never
	// requests it. Null when not set.
	TraceURL *string `json:"trace_url"`
	// CaptureFailureBody: keep the first 4 KB of a failed response's body with the incident, encrypted, shown in the app only (website, API and
	// multi-step monitors; off by default). docs/plan-failure-snapshots.md.
	CaptureFailureBody bool `json:"capture_failure_body"`
	// Recheck: after a first failure, or a down monitor's first success, check again from the same location shortly after instead of waiting a
	// whole interval to confirm it.
	// "auto" (the default) does so only when every request is read-only (GET, HEAD, OPTIONS; DNS lookups), "always" whatever the methods,
	// "off" never. Not used by heartbeat monitors.
	Recheck string `json:"recheck"`
	// RepeatSafe: the customer says the request, which may change data, is safe to repeat every minute, so it may run that often
	// (MinRepeatSafeIntervalSeconds). Always false for a monitor that only reads.
	RepeatSafe bool `json:"repeat_safe"`
	// BadgeToken addresses the monitor's public uptime badge (/badge/<token>.svg); nil while the badge is off.
	BadgeToken *string `json:"badge_token"`
	Tags       []Tag   `json:"tags"` // sorted by name
	// Alert timing: announce an outage only once it has lasted this many minutes (0: as soon as it is confirmed), and hold this monitor's alerts during
	// quiet hours (nil: none).
	AlertDelayMinutes int         `json:"alert_delay_minutes"`
	QuietHours        *QuietHours `json:"quiet_hours"`
	// FlapSuppression: when the monitor keeps going down and coming back (3 outages within an hour), send one "flapping" alert instead of an
	// alert for every outage and recovery, and alert as usual once it stays down (on by default). FlappingSince is set while it is flapping.
	FlapSuppression bool       `json:"flap_suppression"`
	FlappingSince   *time.Time `json:"flapping_since"`
	// Heartbeat is set for heartbeat monitors only. For them check_interval_seconds is the expected time between pings, and URL and the request
	// fields are unused.
	Heartbeat *Heartbeat `json:"heartbeat"`
	// DNS is set for DNS monitors only. For them URL is the host name looked up, and the request fields are unused.
	DNS *DNSCheck `json:"dns"`
	// TCP is set for TCP monitors only. For them URL is the host connected to, and the request fields are unused.
	TCP *TCPCheck `json:"tcp"`
	// Workflow is set for multi-step API checks only: their steps and the names of their secrets. URL is the first step's address.
	Workflow  *Workflow `json:"workflow"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DNSCheck is what a DNS monitor looks up. Expected is what an answer must match; null means any answer will do.
type DNSCheck struct {
	RecordType string  `json:"record_type"`
	Expected   *string `json:"expected"`
	// ChangeAlerts: alert when the record's answers change (on by default). ChangeStrict (A/AAAA only): alert on any change, not only on an
	// address outside the 7-day pool. ChangedSince is set while a change is open (detected, not yet accepted or changed back).
	ChangeAlerts bool       `json:"change_alerts"`
	ChangeStrict bool       `json:"change_strict"`
	ChangedSince *time.Time `json:"changed_since"`
}

// Heartbeat is the state of a heartbeat monitor. The job pings /ping/<PingToken> each time it runs; DueBy is when HawkEye will call the job missed
// (the last ping, plus the period, plus the grace time), and is null until the first ping.
type Heartbeat struct {
	PingToken    string     `json:"ping_token"`
	GraceSeconds int        `json:"grace_seconds"`
	LastPingAt   *time.Time `json:"last_ping_at"`
	DueBy        *time.Time `json:"due_by"`
	// Schedule is a cron expression read in Timezone (an IANA name; null means UTC), or null when a ping is expected every
	// check_interval_seconds (docs/plan-heartbeat-schedules.md).
	Schedule *string `json:"schedule"`
	Timezone *string `json:"timezone"`
	// NextExpectedAt is the run the next ping is expected for (DueBy without the grace time); null until the first ping, and while a run is in
	// progress (DueBy is then when the run must finish).
	NextExpectedAt *time.Time `json:"next_expected_at"`
	// MaxRunSeconds is how long a run started with /start may take before it counts as failed; null means the grace time.
	MaxRunSeconds *int `json:"max_run_seconds"`
	// RunningSince is when the current run started (/start), or null when no run is in progress.
	RunningSince *time.Time `json:"running_since"`
}

// QuietHours is a daily window, in local time, during which a monitor's alerts are held until it ends. Start and End are "HH:MM"; a window whose end
// is earlier than its start crosses midnight.
type QuietHours struct {
	Start    string `json:"start"`
	End      string `json:"end"`
	Timezone string `json:"timezone"` // an IANA time zone such as America/New_York
}

const MaxAlertDelayMinutes = 1440

// parseClock reads "HH:MM" as minutes after midnight.
func parseClock(v string) (int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(v))
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

func formatClock(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// cleanQuiet validates quiet hours and returns the stored form (minutes after midnight and the zone name).
func cleanQuiet(q *QuietHours, bad map[string]string) (start, end *int, tz *string) {
	if q == nil {
		return nil, nil, nil
	}
	s, okS := parseClock(q.Start)
	e, okE := parseClock(q.End)
	zone := strings.TrimSpace(q.Timezone)
	switch {
	case !okS:
		bad["quiet_hours.start"] = "must be a time like 22:00"
	case !okE:
		bad["quiet_hours.end"] = "must be a time like 07:00"
	case s == e:
		bad["quiet_hours.end"] = "must differ from the start"
	}
	if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" || len(zone) > 64 {
		bad["quiet_hours.timezone"] = "must be a time zone such as America/New_York"
	}
	return &s, &e, &zone
}

// SSLInfo describes the TLS certificate of an HTTPS monitor as last seen by a check.
type SSLInfo struct {
	ExpiresAt     time.Time `json:"expires_at"`
	CheckedAt     time.Time `json:"checked_at"`
	DaysRemaining int       `json:"days_remaining"` // whole days; negative once expired
	Status        string    `json:"status"`         // valid, expiring (30 days or fewer) or expired
}

// AuthInfo describes a monitor's authentication without its secret, which the API never returns.
type AuthInfo struct {
	Type       string `json:"type"`
	Username   string `json:"username,omitempty"`
	HeaderName string `json:"header_name,omitempty"`
	SecretSet  bool   `json:"secret_set"`
}

// AuthInput sets a monitor's authentication. Secret is the Basic password, the Bearer token or the header
// value. When it is omitted or empty and the type is unchanged, the stored secret is kept.
type AuthInput struct {
	Type       string  `json:"type"`
	Username   string  `json:"username"`
	HeaderName string  `json:"header_name"`
	Secret     *string `json:"secret"`
}

// Nullable distinguishes "field absent" from "field set to null" in PATCH bodies.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

func (n *Nullable[T]) UnmarshalJSON(b []byte) error {
	n.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		n.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}

// Only client-editable fields exist here; state fields (status, counters, timestamps) cannot be set.
type CreateInput struct {
	Type                 string             `json:"type"` // http (the default), heartbeat, dns, tcp or workflow
	GraceSeconds         *int               `json:"grace_seconds"`
	Schedule             *string            `json:"schedule"`        // heartbeats: a cron expression instead of check_interval_seconds
	Timezone             *string            `json:"timezone"`        // heartbeats with a schedule: an IANA time zone (default UTC)
	MaxRunSeconds        *int               `json:"max_run_seconds"` // heartbeats: how long a run started with /start may take (default: the grace time)
	TCPPort              *int               `json:"tcp_port"`        // TCP monitors: the port connected to (the host goes in url)
	DNSRecordType        *string            `json:"dns_record_type"`
	DNSExpected          *string            `json:"dns_expected"`
	DNSChangeAlerts      *bool              `json:"dns_change_alerts"` // DNS monitors: default true
	DNSChangeStrict      *bool              `json:"dns_change_strict"` // A/AAAA DNS monitors: default false
	Name                 string             `json:"name"`
	URL                  string             `json:"url"`
	Method               *string            `json:"method"`
	ExpectedStatusCode   *int               `json:"expected_status_code"`  // one accepted code; or send expected_status_codes, not both
	ExpectedStatusCodes  []string           `json:"expected_status_codes"` // accepted codes and classes, such as ["2xx", "401"]
	CheckIntervalSeconds *int               `json:"check_interval_seconds"`
	TimeoutSeconds       *int               `json:"timeout_seconds"`
	Headers              []checks.Header    `json:"headers"`
	Body                 *string            `json:"body"`
	GraphQL              *GraphQLInput      `json:"graphql"` // a GraphQL request in place of body (POST only)
	Auth                 *AuthInput         `json:"auth"`
	Assertions           []checks.Assertion `json:"assertions"`
	Regions              []string           `json:"regions"`
	PrivateLocationIDs   []uuid.UUID        `json:"private_location_ids"` // run from these private locations instead of regions
	SlowThresholdMs      *int               `json:"slow_threshold_ms"`
	SlowChecks           *int               `json:"slow_checks"`
	SlowUsual            *bool              `json:"slow_usual"` // alert when slower than usual instead of over a threshold
	TraceContext         *bool              `json:"trace_context"`
	TraceURL             *string            `json:"trace_url"` // "" or null: none
	CaptureFailureBody   *bool              `json:"capture_failure_body"`
	Recheck              *string            `json:"recheck"` // auto (the default), always or off
	TagIDs               []uuid.UUID        `json:"tag_ids"`
	AlertDelayMinutes    *int               `json:"alert_delay_minutes"`
	QuietHours           *QuietHours        `json:"quiet_hours"`
	FlapSuppression      *bool              `json:"flap_suppression"` // default true
	RepeatSafe           *bool              `json:"repeat_safe"`      // default false
	// Multi-step API checks (type workflow) only: the steps, the secrets they use (name -> value), and whether cookies carry from step to step.
	Steps   []StepInput        `json:"steps"`
	Secrets map[string]*string `json:"secrets"`
	Cookies *bool              `json:"cookies"`
	// SecretNames declares secrets without values: the workflow is created paused, and a person enters the values in the app. Only the MCP server
	// sets it, so an assistant never handles a password; it is not part of the REST API.
	SecretNames []string `json:"-"`
	// Paused creates it paused (a clone). Not part of the REST API.
	Paused bool `json:"-"`
}

type UpdateInput struct {
	Name                 *string             `json:"name"`
	URL                  *string             `json:"url"`
	Method               *string             `json:"method"`
	ExpectedStatusCode   Nullable[int]       `json:"expected_status_code"`
	ExpectedStatusCodes  Nullable[[]string]  `json:"expected_status_codes"`
	CheckIntervalSeconds *int                `json:"check_interval_seconds"`
	TimeoutSeconds       *int                `json:"timeout_seconds"`
	Headers              *[]checks.Header    `json:"headers"`
	Body                 Nullable[string]    `json:"body"`    // sending it makes the body text again
	GraphQL              *GraphQLInput       `json:"graphql"` // replaces the request with a GraphQL one (POST only)
	Auth                 *AuthInput          `json:"auth"`
	Assertions           *[]checks.Assertion `json:"assertions"`
	Regions              *[]string           `json:"regions"`
	// PrivateLocationIDs replaces the private locations it runs from. Choosing some without sending regions clears the regions; choosing
	// regions without sending this clears the private locations ([] moves it back to HawkEye's regions).
	PrivateLocationIDs *[]uuid.UUID         `json:"private_location_ids"`
	SlowThresholdMs    Nullable[int]        `json:"slow_threshold_ms"`
	SlowChecks         *int                 `json:"slow_checks"`
	SlowUsual          *bool                `json:"slow_usual"`
	TraceContext       *bool                `json:"trace_context"`
	TraceURL           Nullable[string]     `json:"trace_url"` // null or "" removes it
	CaptureFailureBody *bool                `json:"capture_failure_body"`
	Recheck            *string              `json:"recheck"`
	TagIDs             *[]uuid.UUID         `json:"tag_ids"` // replaces the monitor's tags
	AlertDelayMinutes  *int                 `json:"alert_delay_minutes"`
	QuietHours         Nullable[QuietHours] `json:"quiet_hours"` // null turns quiet hours off
	FlapSuppression    *bool                `json:"flap_suppression"`
	RepeatSafe         *bool                `json:"repeat_safe"`
	GraceSeconds       *int                 `json:"grace_seconds"`
	Schedule           Nullable[string]     `json:"schedule"`        // heartbeats: a cron expression; null goes back to check_interval_seconds
	Timezone           Nullable[string]     `json:"timezone"`        // heartbeats with a schedule: an IANA time zone; null is UTC
	MaxRunSeconds      Nullable[int]        `json:"max_run_seconds"` // heartbeats: null goes back to the grace time
	DNSRecordType      *string              `json:"dns_record_type"`
	DNSExpected        Nullable[string]     `json:"dns_expected"` // null or empty: any answer will do
	DNSChangeAlerts    *bool                `json:"dns_change_alerts"`
	DNSChangeStrict    *bool                `json:"dns_change_strict"`
	TCPPort            *int                 `json:"tcp_port"` // TCP monitors only
	// Multi-step API checks only. Steps replace all the steps (a step's credentials are kept by position when not sent again). Secrets set the
	// listed values; null removes one; names left out are kept.
	Steps   *[]StepInput       `json:"steps"`
	Secrets map[string]*string `json:"secrets"`
	Cookies *bool              `json:"cookies"`
}

type ListFilter struct {
	Status  string // unknown|up|down, or empty
	Enabled *bool  // true: being checked; false: paused by the customer or by the plan
	Query   string
	TagID   *uuid.UUID // only monitors with this tag
	// ProblemsFirst lists monitors that are offline first, then those that are slow, flapping or have a changed DNS record. Without it, newest first.
	ProblemsFirst bool
	Limit         int
	Offset        int
}

type Service struct {
	pool  *pgxpool.Pool
	plans *plans.Service
	box   *secrets.Box // encrypts stored credentials; without it, saving a credential fails rather than storing plain text
	regs  regions.Set  // the regions a monitor may be checked from
	// domainSync runs inside the transaction of every change that can alter which domains the organization's monitors use.
	domainSync func(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error
}

// Option configures a Service.
type Option func(*Service)

// WithSecretBox sets the cipher that protects stored monitor credentials.
func WithSecretBox(b *secrets.Box) Option { return func(s *Service) { s.box = b } }

// WithRegions sets the regions monitors may choose from (the default is a single "primary" region).
func WithRegions(r regions.Set) Option { return func(s *Service) { s.regs = r } }

// WithDomainSync registers the function that keeps the organization's tracked domains in step with its monitors (domains.SyncTx).
func WithDomainSync(fn func(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error) Option {
	return func(s *Service) { s.domainSync = fn }
}

// syncDomains runs the registered domain sync, if any.
func (s *Service) syncDomains(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	if s.domainSync == nil {
		return nil
	}
	return s.domainSync(ctx, tx, orgID)
}

func NewService(pool *pgxpool.Pool, p *plans.Service, opts ...Option) *Service {
	s := &Service{pool: pool, plans: p, regs: regions.Default()}
	for _, o := range opts {
		o(s)
	}
	return s
}

// sealSecret encrypts a credential for storage, bound to the monitor it belongs to. An empty secret stays empty.
func (s *Service) sealSecret(secret string, monitorID uuid.UUID) (string, error) {
	if secret == "" {
		return "", nil
	}
	return s.box.Seal(secret, monitorID.String())
}

// EncryptLegacySecrets encrypts any credential stored in plain text by an earlier version. It is idempotent and safe to run from several
// processes at once, and returns how many values it converted.
func (s *Service) EncryptLegacySecrets(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, auth_secret FROM monitors WHERE auth_secret IS NOT NULL AND auth_secret NOT LIKE 'enc:v1:%'`)
	if err != nil {
		return 0, err
	}
	type row struct {
		id     uuid.UUID
		secret string
	}
	var todo []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.secret); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, r := range todo {
		sealed, err := s.sealSecret(r.secret, r.id)
		if err != nil {
			return n, err
		}
		tag, err := s.pool.Exec(ctx, `UPDATE monitors SET auth_secret = $2 WHERE id = $1 AND auth_secret = $3`, r.id, sealed, r.secret)
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

const cols = `id, organization_id, name, url, method, expected_status_code, expected_status_codes, check_interval_seconds, timeout_seconds,
	enabled, current_status, last_checked_at, last_success_at, consecutive_failures, consecutive_successes, created_at, updated_at,
	request_headers, request_body, auth_type, COALESCE(auth_username, ''), COALESCE(auth_header_name, ''), auth_secret IS NOT NULL,
	assertions, ssl_expires_at, ssl_checked_at, in_maintenance(organization_id, id, now()), regions,
	slow_threshold_ms, slow_checks, slow_usual, (SELECT started_at FROM slowdowns WHERE monitor_id = monitors.id AND status = 'open'),
	(SELECT cause FROM slowdowns WHERE monitor_id = monitors.id AND status = 'open'), badge_token, ` + tagsCol + `,
	alert_delay_minutes, quiet_start, quiet_end, quiet_timezone, kind, COALESCE(ping_token, ''), COALESCE(heartbeat_grace_seconds, 0), last_ping_at, ping_deadline,
	COALESCE(dns_record_type, ''), dns_expected, trace_context, recheck, dns_change_alerts, dns_change_strict,
	(SELECT detected_at FROM dns_changes WHERE monitor_id = monitors.id AND status = 'open'),
	flap_suppression, (SELECT started_at FROM flap_episodes WHERE monitor_id = monitors.id AND status = 'open'), capture_failure_body,
	COALESCE(tcp_port, 0), plan_paused, heartbeat_schedule, heartbeat_timezone, heartbeat_max_run_seconds, run_started_at,
	stats_since, monitor_maintenance_until(organization_id, id, now()), monitor_maintenance_endable(organization_id, id, now()), trace_url,
	private_location_ids, locations_offline, body_format, COALESCE(graphql_operation, ''), repeat_safe`

func scan(row pgx.Row, minInterval int) (Monitor, error) {
	var m Monitor
	var sslExpires, sslChecked *time.Time
	var quietStart, quietEnd *int
	var quietTZ *string
	var hb Heartbeat
	var dns DNSCheck
	var tcp TCPCheck
	var codes []string
	var graphqlOp string
	err := row.Scan(&m.ID, &m.OrganizationID, &m.Name, &m.URL, &m.Method, &m.ExpectedStatusCode, &codes, &m.CheckIntervalSeconds,
		&m.TimeoutSeconds, &m.Enabled, &m.CurrentStatus, &m.LastCheckedAt, &m.LastSuccessAt, &m.ConsecutiveFailures,
		&m.ConsecutiveSuccesses, &m.CreatedAt, &m.UpdatedAt, &m.Headers, &m.Body, &m.Auth.Type, &m.Auth.Username,
		&m.Auth.HeaderName, &m.Auth.SecretSet, &m.Assertions, &sslExpires, &sslChecked, &m.InMaintenance, &m.Regions,
		&m.SlowThresholdMs, &m.SlowChecks, &m.SlowUsual, &m.SlowSince, &m.SlowCause, &m.BadgeToken, &m.Tags, &m.AlertDelayMinutes, &quietStart, &quietEnd, &quietTZ,
		&m.Type, &hb.PingToken, &hb.GraceSeconds, &hb.LastPingAt, &hb.DueBy, &dns.RecordType, &dns.Expected, &m.TraceContext, &m.Recheck, &dns.ChangeAlerts, &dns.ChangeStrict, &dns.ChangedSince,
		&m.FlapSuppression, &m.FlappingSince, &m.CaptureFailureBody, &tcp.Port, &tcp.PausedForPlan, &hb.Schedule, &hb.Timezone, &hb.MaxRunSeconds, &hb.RunningSince,
		&m.StatsSince, &m.MaintenanceUntil, &m.MaintenanceEndable, &m.TraceURL, &m.PrivateLocationIDs, &m.LocationsOffline, &m.BodyFormat, &graphqlOp, &m.RepeatSafe)
	if m.BodyFormat == BodyGraphQL {
		m.GraphQL = graphqlFromBody(m.Body, graphqlOp)
	}
	m.ExpectedStatusCodes = checks.StatusCodesFrom(m.ExpectedStatusCode, codes)
	m.ExpectedStatusCode = m.ExpectedStatusCodes.Single()
	if quietStart != nil && quietEnd != nil && quietTZ != nil {
		m.QuietHours = &QuietHours{Start: formatClock(*quietStart), End: formatClock(*quietEnd), Timezone: *quietTZ}
	}
	if m.Type == TypeHeartbeat {
		if hb.DueBy != nil && hb.RunningSince == nil {
			next := hb.DueBy.Add(-time.Duration(hb.GraceSeconds) * time.Second)
			hb.NextExpectedAt = &next
		}
		m.Heartbeat = &hb
	}
	if m.Type == TypeDNS {
		m.DNS = &dns
	}
	if m.Type == TypeTCP {
		tcp.Label = tcpLabel(tcp.Port)
		m.TCP = &tcp
	}
	m.EffectiveCheckIntervalSeconds = max(m.CheckIntervalSeconds, minInterval)
	if m.Type == TypeHeartbeat {
		m.EffectiveCheckIntervalSeconds = m.CheckIntervalSeconds // exempt from the plan's minimum
	}
	if sslExpires != nil {
		now := time.Now()
		m.SSL = &SSLInfo{ExpiresAt: *sslExpires, DaysRemaining: checks.SSLDaysRemaining(*sslExpires, now), Status: checks.SSLStatus(*sslExpires, now)}
		if sslChecked != nil {
			m.SSL.CheckedAt = *sslChecked
		}
	}
	return m, err
}

// fields are the validated, normalized editable values of a monitor.
type fields struct {
	kind              string  // TypeHTTP, TypeHeartbeat, TypeDNS, TypeTCP or TypeWorkflow
	grace             int     // heartbeats: seconds allowed after the period before a ping counts as missed
	schedule          *string // heartbeats: a cron expression; nil: every interval
	timezone          *string // heartbeats with a schedule: an IANA time zone; nil: UTC
	maxRun            *int    // heartbeats: seconds a started run may take; nil: the grace time
	dnsType           string  // DNS monitors: the record to look up
	dnsExpected       string  // DNS monitors: what an answer must match; "": any answer will do
	dnsChangeAlerts   bool    // DNS monitors: alert when the answers change
	dnsChangeStrict   bool    // A/AAAA DNS monitors: on any change, not only an unseen address
	tcpPort           int     // TCP monitors: the port connected to
	tcpPortSet        bool    // TCP monitors: the port was sent in this request (a port in the host must then agree with it)
	name, url, method string
	expected          checks.StatusCodes // what is stored and checked: normalized by validate from expectedIn
	expectedIn        []string           // as sent, nil when not sent (create) or unchanged (edit); validate parses it
	expectedKey       string             // the request field expectedIn came from, for its error
	interval, timeout int
	headers           []checks.Header
	body              *string
	bodyFormat        string        // BodyText or BodyGraphQL
	graphqlIn         *GraphQLInput // a GraphQL request sent in this change; validateRequest builds body from it
	graphqlOp         string        // set by validateRequest for a GraphQL body: GraphQLQuery or GraphQLMutation
	auth              checks.Auth   // Secret is "" when no new secret was supplied
	keepSecret        bool          // the stored secret stays: auth type unchanged and no new secret
	assertions        []checks.Assertion
	regions           []string
	private           []uuid.UUID // private locations it runs from (then regions is empty); checked against the database by cleanPrivateLocations
	slowThreshold     *int        // ms; nil: slow-response alerts off
	slowChecks        int
	slowUsual         bool     // alert when slower than usual (never with slowThreshold)
	traceContext      bool     // website, API and multi-step monitors: send a traceparent header
	traceURL          string   // a link to the trace, with {trace_id}; "" for none
	captureBody       bool     // website, API and multi-step monitors: keep the start of a failed response's body
	recheck           string   // checks.RecheckAuto, RecheckAlways or RecheckOff
	repeatSafe        bool     // the request may change data and is safe to repeat every minute
	agreedFor         []string // on an update that doesn't send repeat_safe: the requests it was given for (writeRequests); nil otherwise
	flapSuppression   bool     // one "flapping" alert instead of one per outage
	alertDelay        int
	quiet             *QuietHours // nil: no quiet hours
	quietStart        *int        // stored form of quiet, set by validate
	quietEnd          *int
	quietTZ           *string
	// Multi-step API checks: what was sent, the stored workflow on update, and the validated result (set by validate).
	steps       []StepInput
	newSecrets  map[string]*string
	declared    []string // secret names without values (MCP)
	cookies     bool
	curWorkflow *storedWorkflow
	draft       workflowDraft
}

// dnsColumns is the stored form of the DNS fields: NULL unless a DNS monitor, and NULL for "any answer".
func (f *fields) dnsColumns() (recordType, expected any) {
	if f.kind != TypeDNS {
		return nil, nil
	}
	if f.dnsExpected == "" {
		return f.dnsType, nil
	}
	return f.dnsType, f.dnsExpected
}

// setAuth applies an auth input on top of the current type, keeping the stored secret when allowed.
func (f *fields) setAuth(in *AuthInput, curType string, curHasSecret bool) {
	if in == nil {
		f.keepSecret = curHasSecret
		return
	}
	f.auth = checks.Auth{Type: strings.ToLower(strings.TrimSpace(in.Type)), Username: in.Username,
		HeaderName: strings.TrimSpace(in.HeaderName)}
	if f.auth.Type == "" {
		f.auth.Type = checks.AuthNone
	}
	if in.Secret != nil && *in.Secret != "" {
		f.auth.Secret = *in.Secret
	} else {
		f.keepSecret = f.auth.Type == curType && curHasSecret
	}
}

// validToken reports whether s is a valid HTTP header field name (RFC 9110 token).
func validToken(s string) bool {
	if s == "" || len(s) > 100 {
		return false
	}
	for _, r := range s {
		if r > 0x7e || r <= ' ' || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r) {
			return false
		}
	}
	return true
}

// validHeaderValue rejects control characters, which could split or corrupt the request.
func validHeaderValue(s string) bool {
	for _, r := range s {
		if r == 0x7f || (r < ' ' && r != '\t') {
			return false
		}
	}
	return true
}

func (f *fields) validateRequest(bad map[string]string) {
	if f.headers == nil {
		f.headers = []checks.Header{}
	}
	if len(f.headers) > MaxHeaders {
		bad["headers"] = fmt.Sprintf("at most %d headers", MaxHeaders)
	}
	seen := map[string]bool{}
	for i, h := range f.headers {
		h.Name = strings.TrimSpace(h.Name)
		f.headers[i].Name = h.Name
		canon := http.CanonicalHeaderKey(h.Name)
		switch {
		case !validToken(h.Name):
			bad[fmt.Sprintf("headers[%d].name", i)] = "must be a valid header name"
		case canon == "Authorization":
			bad[fmt.Sprintf("headers[%d].name", i)] = "use authentication instead, so the credentials stay hidden"
		case reservedHeaders[canon]:
			bad[fmt.Sprintf("headers[%d].name", i)] = "is set by HawkEye and cannot be changed"
		case seen[canon]:
			bad[fmt.Sprintf("headers[%d].name", i)] = "is already set"
		}
		seen[canon] = true
		if !validHeaderValue(h.Value) || len(h.Value) > 1024 {
			bad[fmt.Sprintf("headers[%d].value", i)] = "must be at most 1024 characters without line breaks"
		}
	}

	f.validateGraphQL(bad)
	if f.body != nil && *f.body == "" {
		f.body = nil
	}
	if f.body != nil && f.bodyFormat != BodyGraphQL {
		switch {
		case !bodyAllowed(f.method):
			bad["body"] = "can only be sent with POST, PUT, PATCH or DELETE"
		case len(*f.body) > MaxBodyBytes:
			bad["body"] = fmt.Sprintf("must be at most %d KB", MaxBodyBytes>>10)
		case !utf8.ValidString(*f.body):
			bad["body"] = "must be text"
		}
	}

	a := &f.auth
	switch a.Type {
	case checks.AuthNone:
		*a = checks.Auth{Type: checks.AuthNone}
		f.keepSecret = false
	case checks.AuthBasic, checks.AuthBearer, checks.AuthHeader:
		if a.Type != checks.AuthBasic {
			a.Username = ""
		}
		if a.Type != checks.AuthHeader {
			a.HeaderName = ""
		}
		if a.Type == checks.AuthBasic && (a.Username == "" || utf8.RuneCountInString(a.Username) > 200 ||
			strings.Contains(a.Username, ":") || !validHeaderValue(a.Username)) {
			bad["auth.username"] = "is required, at most 200 characters, without a colon"
		}
		if a.Type == checks.AuthHeader {
			canon := http.CanonicalHeaderKey(a.HeaderName)
			switch {
			case !validToken(a.HeaderName):
				bad["auth.header_name"] = "must be a valid header name"
			case reservedHeaders[canon] && canon != "Authorization":
				bad["auth.header_name"] = "is set by HawkEye and cannot be changed"
			case seen[canon]:
				bad["auth.header_name"] = "is also set as a custom header"
			}
		}
		switch {
		case a.Secret == "" && !f.keepSecret:
			bad["auth.secret"] = "is required"
		case a.Secret != "" && (utf8.RuneCountInString(a.Secret) > maxSecretChars || !validHeaderValue(a.Secret)):
			bad["auth.secret"] = fmt.Sprintf("must be at most %d characters without line breaks", maxSecretChars)
		}
	default:
		bad["auth.type"] = "must be none, basic, bearer or header"
	}

	if f.assertions == nil {
		f.assertions = []checks.Assertion{}
	}
	if len(f.assertions) > MaxAssertions {
		bad["assertions"] = fmt.Sprintf("at most %d assertions", MaxAssertions)
	}
	if len(f.assertions) > 0 && f.method == "HEAD" {
		bad["assertions"] = "HEAD responses have no body; use GET to check the content"
	}
	for i, as := range f.assertions {
		key := func(k string) string { return fmt.Sprintf("assertions[%d].%s", i, k) }
		as.Type = strings.TrimSpace(as.Type)
		as.Path = strings.TrimSpace(as.Path)
		as.Operator = strings.TrimSpace(as.Operator)
		if utf8.RuneCountInString(as.Value) > 1000 {
			bad[key("value")] = "must be at most 1000 characters"
		}
		switch as.Type {
		case checks.AssertBodyContains, checks.AssertBodyNotContains:
			as.Path, as.Operator = "", ""
			if as.Value == "" {
				bad[key("value")] = "is required"
			}
		case checks.AssertJSONPath:
			as.IgnoreCase = false // page text only: JSON values compare exactly
			if err := checks.ValidatePath(as.Path); err != nil || len(as.Path) > 200 {
				bad[key("path")] = "must be a path like data.items[0].status"
			}
			switch as.Operator {
			case checks.OpExists, checks.OpNotExists:
				as.Value = ""
			case checks.OpEquals, checks.OpNotEquals, checks.OpContains:
			case checks.OpGreaterThan, checks.OpGreaterOrEqual, checks.OpLessThan, checks.OpLessOrEqual:
				if _, ok := checks.ParseNumber(as.Value); !ok {
					bad[key("value")] = "must be a number, such as 500 or 0.5"
				}
				as.Value = strings.TrimSpace(as.Value)
			default:
				bad[key("operator")] = "must be equals, not_equals, contains, exists, not_exists, greater_than, greater_or_equal, less_than or less_or_equal"
			}
		default:
			bad[key("type")] = "must be body_contains, body_not_contains or json_path"
		}
		f.assertions[i] = as
	}
}

func (f *fields) validate() error {
	bad := map[string]string{}
	if f.kind != TypeHTTP {
		if f.graphqlIn != nil {
			bad["graphql"] = "is only used by website and API monitors, and by the steps of multi-step checks"
		}
		f.bodyFormat, f.graphqlIn = BodyText, nil
	}
	f.name = strings.TrimSpace(f.name)
	if n := utf8.RuneCountInString(f.name); n < 1 || n > 100 {
		bad["name"] = "must be between 1 and 100 characters"
	}
	if f.alertDelay < 0 || f.alertDelay > MaxAlertDelayMinutes {
		bad["alert_delay_minutes"] = fmt.Sprintf("must be between 0 and %d minutes", MaxAlertDelayMinutes)
	}
	f.quietStart, f.quietEnd, f.quietTZ = cleanQuiet(f.quiet, bad)
	if f.traceContext && f.kind != TypeHTTP && f.kind != TypeWorkflow {
		bad["trace_context"] = "is only used by website, API and multi-step monitors"
	}
	f.traceURL = strings.TrimSpace(f.traceURL)
	if f.traceURL != "" {
		if f.kind != TypeHTTP && f.kind != TypeWorkflow {
			bad["trace_url"] = "is only used by website, API and multi-step monitors"
		} else if err := checks.ValidateTraceURL(f.traceURL); err != nil {
			bad["trace_url"] = err.Error()
		}
	}
	if f.captureBody && f.kind != TypeHTTP && f.kind != TypeWorkflow {
		bad["capture_failure_body"] = "is only used by website, API and multi-step monitors"
	}
	f.recheck = strings.ToLower(strings.TrimSpace(f.recheck))
	switch {
	case f.recheck == "":
		f.recheck = checks.RecheckAuto
	case f.recheck != checks.RecheckAuto && f.recheck != checks.RecheckAlways && f.recheck != checks.RecheckOff:
		bad["recheck"] = "must be auto, always or off"
	}
	if f.kind == TypeHeartbeat && f.recheck != checks.RecheckAuto {
		bad["recheck"] = "is not used by heartbeat monitors: HawkEye waits for their pings instead of checking them"
	}
	if f.kind != TypeHTTP && f.kind != TypeWorkflow {
		f.repeatSafe = false
	}
	f.validatePrivate(bad)
	switch f.kind {
	case TypeHeartbeat:
		f.validateHeartbeat(bad)
	case TypeDNS:
		f.validateDNS(bad)
	case TypeTCP:
		f.validateTCP(bad)
	case TypeWorkflow:
		f.validateWorkflowMonitor(bad)
	default:
		f.validateHTTP(bad)
	}
	if len(bad) > 0 {
		return &validation.Error{Fields: bad}
	}
	return nil
}

// validateHeartbeat checks a heartbeat's period (the interval) and grace time. A heartbeat makes no request, so the website fields must be left out.
func (f *fields) validateHeartbeat(bad map[string]string) {
	if f.schedule != nil {
		f.validateSchedule(bad)
	} else if f.timezone != nil {
		bad["timezone"] = "is only used with a schedule"
	}
	if f.interval < MinPeriodSeconds || f.interval > MaxPeriodSeconds {
		bad["check_interval_seconds"] = fmt.Sprintf("must be between %d seconds and %d days", MinPeriodSeconds, MaxPeriodSeconds/86400)
	}
	if f.maxRun != nil && (*f.maxRun < MinGraceSeconds || *f.maxRun > MaxGraceSeconds) {
		bad["max_run_seconds"] = fmt.Sprintf("must be between %d seconds and %d days", MinGraceSeconds, MaxGraceSeconds/86400)
	}
	if f.grace < MinGraceSeconds || f.grace > MaxGraceSeconds {
		bad["grace_seconds"] = fmt.Sprintf("must be between %d seconds and %d days", MinGraceSeconds, MaxGraceSeconds/86400)
	}
	notUsed := "is not used by heartbeat monitors"
	if strings.TrimSpace(f.url) != "" {
		bad["url"] = notUsed
	}
	if len(f.regions) > 0 {
		bad["regions"] = notUsed
	}
	if f.slowThreshold != nil {
		bad["slow_threshold_ms"] = notUsed
	}
	if f.slowUsual {
		bad["slow_usual"] = notUsed
	}
	if len(f.headers) > 0 || f.body != nil && *f.body != "" || len(f.assertions) > 0 || f.auth.Type != checks.AuthNone || f.hasExpected() {
		bad["type"] = "heartbeat monitors make no request: leave out the headers, body, authentication, assertions and expected status"
	}
	f.url, f.method, f.headers, f.body, f.assertions, f.regions = "", "GET", []checks.Header{}, nil, []checks.Assertion{}, []string{}
}

// validateSchedule checks a heartbeat's cron schedule and time zone, normalizes them, and keeps the shortest gap between runs as the interval
// (within the period's limits), so code that reads the interval keeps working.
func (f *fields) validateSchedule(bad map[string]string) {
	expr := strings.Join(strings.Fields(*f.schedule), " ")
	tz := ""
	if f.timezone != nil {
		tz = strings.TrimSpace(*f.timezone)
	}
	if _, err := cronschedule.Location(tz); err != nil {
		bad["timezone"] = err.Error()
		return
	}
	sched, err := cronschedule.Parse(expr, tz)
	if err != nil {
		bad["schedule"] = err.Error()
		return
	}
	gap, err := sched.Check(time.Now())
	if err != nil {
		bad["schedule"] = err.Error()
		return
	}
	f.schedule = &expr
	f.timezone = nil
	if tz != "" && tz != "UTC" {
		f.timezone = &tz
	}
	f.interval = min(max(int(gap/time.Second), MinPeriodSeconds), MaxPeriodSeconds)
}

// validateDNS checks the host name, the record type and the expected value. A DNS monitor makes no web request, so the website fields must be left out.
func (f *fields) validateDNS(bad map[string]string) {
	host, err := publichost.ParseDNSName(f.url)
	var invalid *publichost.InvalidHostError
	switch {
	case f.isPrivate():
		if h, reason := privateDNSName(f.url); reason != "" {
			bad["url"] = reason
		} else {
			f.url = h
		}
	case errors.As(err, &invalid):
		bad["url"] = invalid.Reason
		if _, r := privateDNSName(f.url); r == "" {
			bad["url"] += privateHint
		}
	case err != nil:
		bad["url"] = "must be a public host name"
	default:
		f.url = host
	}
	f.dnsType = strings.ToUpper(strings.TrimSpace(f.dnsType))
	if slices.Contains(checks.RecordTypes, f.dnsType) {
		expected, reason := checks.NormalizeDNSExpectedFor(f.dnsType, f.dnsExpected, f.isPrivate())
		if reason != "" {
			bad["dns_expected"] = reason
		}
		f.dnsExpected = expected
	} else {
		bad["dns_record_type"] = "must be one of " + strings.Join(checks.RecordTypes, ", ")
	}
	if f.dnsChangeStrict && f.dnsType != checks.RecordA && f.dnsType != checks.RecordAAAA {
		bad["dns_change_strict"] = "is only used by A and AAAA records: other records are always compared exactly"
	}
	f.validateTiming(bad)
	if f.slowThreshold != nil {
		bad["slow_threshold_ms"] = "is not used by DNS monitors"
	}
	if f.slowUsual {
		bad["slow_usual"] = "is not used by DNS monitors"
	}
	if len(f.headers) > 0 || f.body != nil && *f.body != "" || len(f.assertions) > 0 || f.auth.Type != checks.AuthNone || f.hasExpected() {
		bad["type"] = "DNS monitors make no web request: leave out the headers, body, authentication, assertions and expected status"
	}
	f.method, f.headers, f.body, f.assertions = "GET", []checks.Header{}, nil, []checks.Assertion{}
}

// validateWorkflowMonitor checks a multi-step API check: its steps and secrets, and the settings of the monitor itself. Its requests come from its
// steps, so the website fields must be left out; the monitor's address becomes the first step's.
func (f *fields) validateWorkflowMonitor(bad map[string]string) {
	if strings.TrimSpace(f.url) != "" {
		bad["url"] = "is not used by multi-step API checks: each step has its own address"
	}
	if len(f.headers) > 0 || f.body != nil && *f.body != "" || len(f.assertions) > 0 || f.auth.Type != checks.AuthNone || f.hasExpected() {
		bad["type"] = "multi-step API checks send their requests from their steps: leave out the headers, body, authentication, assertions and expected status"
	}
	f.draft = validateWorkflow(f.steps, f.newSecrets, f.declared, f.cookies, f.curWorkflow, f.isPrivate(), bad)
	if f.traceContext && slices.ContainsFunc(f.draft.steps, func(st draftStep) bool {
		return slices.ContainsFunc(st.Headers, func(h checks.Header) bool { return strings.EqualFold(strings.TrimSpace(h.Name), "traceparent") })
	}) {
		bad["trace_context"] = "can't be used with a traceparent header in a step: remove the header, or leave trace context off"
	}
	f.timeout = workflowTimeoutSeconds
	f.validateTiming(bad)
	if f.interval < MinPeriodSeconds {
		bad["check_interval_seconds"] = fmt.Sprintf("must be at least %d seconds for a multi-step API check, whose steps together may take %d seconds",
			MinPeriodSeconds, int(checks.WorkflowTimeout.Seconds()))
	}
	if t := f.slowThreshold; t != nil && (*t < MinSlowThresholdMs || *t > MaxSlowThresholdMs) {
		bad["slow_threshold_ms"] = fmt.Sprintf("must be between %d and %d milliseconds (for all the steps together), or null", MinSlowThresholdMs, MaxSlowThresholdMs)
	}
	if f.slowChecks < MinSlowChecks || f.slowChecks > MaxSlowChecks {
		bad["slow_checks"] = fmt.Sprintf("must be between %d and %d", MinSlowChecks, MaxSlowChecks)
	}
	f.validateSlowMode(bad)
	steps := make([]Step, len(f.draft.steps))
	for i, st := range f.draft.steps {
		steps[i] = st.Step
	}
	f.validateWriteInterval(writeSteps(steps), "when a step uses POST, PUT, PATCH or DELETE, because the requests are repeated on every check", bad)
	f.url = ""
	if len(f.draft.steps) > 0 {
		f.url = f.draft.steps[0].URL
	}
	f.method, f.headers, f.body, f.assertions, f.auth = "GET", []checks.Header{}, nil, []checks.Assertion{}, checks.Auth{Type: checks.AuthNone}
}

// validateTiming checks the two settings every monitor HawkEye checks itself has.
func (f *fields) validateTiming(bad map[string]string) {
	least, whose := MinIntervalSeconds, ""
	if f.kind == TypeDNS {
		least, whose = MinDNSIntervalSeconds, " for a DNS monitor"
	}
	if f.interval < least || f.interval > MaxIntervalSeconds {
		bad["check_interval_seconds"] = fmt.Sprintf("must be between %d and %d%s", least, MaxIntervalSeconds, whose)
	}
	if f.timeout < 1 || f.timeout > MaxTimeoutSeconds {
		bad["timeout_seconds"] = fmt.Sprintf("must be between 1 and %d", MaxTimeoutSeconds)
	} else if f.kind != TypeWorkflow && f.timeout > f.interval/2 && f.interval >= least {
		// A check still waiting when the next is due makes that one wait too, so the timeout leaves at least half the interval free.
		bad["timeout_seconds"] = fmt.Sprintf("must be at most %d seconds (half the check interval)", f.interval/2)
	}
}

// validateSlow checks the slow-response alert settings of a website or TCP monitor.
func (f *fields) validateSlow(bad map[string]string) {
	if f.slowThreshold != nil {
		switch t := *f.slowThreshold; {
		case t < MinSlowThresholdMs || t > MaxSlowThresholdMs:
			bad["slow_threshold_ms"] = fmt.Sprintf("must be between %d and %d milliseconds, or null to turn slow-response alerts off", MinSlowThresholdMs, MaxSlowThresholdMs)
		case t >= f.timeout*1000:
			// A response slower than the timeout is a failed check, so a threshold at or above it could never be reached.
			bad["slow_threshold_ms"] = fmt.Sprintf("must be lower than the timeout (%d seconds)", f.timeout)
		}
	}
	if f.slowChecks < MinSlowChecks || f.slowChecks > MaxSlowChecks {
		bad["slow_checks"] = fmt.Sprintf("must be between %d and %d", MinSlowChecks, MaxSlowChecks)
	}
	f.validateSlowMode(bad)
}

// checkLearnable refuses "slower than usual" on a monitor checked too rarely to ever learn what's usual within its plan's history window: it would
// stay learning for good, showing a countdown that never ends, and never alert.
func (s *Service) checkLearnable(ctx context.Context, db plans.DB, orgID uuid.UUID, f *fields) error {
	if !f.slowUsual {
		return nil
	}
	days, err := s.plans.GetHistoryRetention(ctx, db, orgID)
	if err != nil {
		return err
	}
	if most := baselines.MaxIntervalSeconds(days, len(f.regions)); f.interval > most {
		return validation.New("slow_usual", fmt.Sprintf("needs a check at least every %d minutes to learn what's usual (%d checks within %d days): check more often, or set a threshold instead",
			most/60, baselines.MinChecks, min(int(baselines.Window.Hours()/24), days)))
	}
	return nil
}

// validateSlowMode refuses both slow-response modes at once: a monitor alerts when slower than usual or over a threshold, not both.
func (f *fields) validateSlowMode(bad map[string]string) {
	if f.slowUsual && f.slowThreshold != nil {
		bad["slow_usual"] = "choose one: slower than usual, or a threshold in slow_threshold_ms"
	}
}

// errBothExpected refuses the single code and the list when they disagree. A monitor read back and sent again carries both, and they agree.
func errBothExpected() error {
	return validation.New("expected_status_codes", "send expected_status_code or expected_status_codes, not both")
}

// expectedAgree reports whether the single code is what the list reads as: its one exact code, or none for any other list.
func expectedAgree(single *int, list []string) bool {
	codes, msg := checks.ParseStatusCodes(list)
	if msg != "" {
		return true // the list's own error is the one to report
	}
	one := codes.Single()
	return single == nil && one == nil || single != nil && one != nil && *single == *one
}

// expectedInput reads a create request's accepted statuses: the list, or the one code as a list of one. Both are accepted when they agree.
func expectedInput(single *int, list []string) ([]string, string, error) {
	switch {
	case single != nil && list != nil && !expectedAgree(single, list):
		return nil, "", errBothExpected()
	case list != nil:
		return list, "expected_status_codes", nil
	case single != nil:
		return []string{strconv.Itoa(*single)}, "expected_status_code", nil
	}
	return nil, "", nil
}

// expectedUpdate is expectedInput for an edit, where null clears the list (any status below 400 again) and absent keeps it.
func expectedUpdate(single Nullable[int], list Nullable[[]string]) ([]string, string, error) {
	switch {
	case single.Set && list.Set && list.Value != nil && !expectedAgree(single.Value, *list.Value):
		return nil, "", errBothExpected()
	case single.Set && list.Set && list.Value == nil && single.Value != nil:
		return nil, "", errBothExpected()
	case list.Set && list.Value != nil:
		return *list.Value, "expected_status_codes", nil
	case list.Set, single.Set && single.Value == nil:
		return []string{}, "", nil
	case single.Set:
		return []string{strconv.Itoa(*single.Value)}, "expected_status_code", nil
	}
	return nil, "", nil
}

// hasExpected reports whether accepted statuses were sent or are stored, for the kinds of monitor that make no web request.
func (f *fields) hasExpected() bool { return len(f.expected) > 0 || len(f.expectedIn) > 0 }

// validateExpected normalizes the accepted statuses that were sent. An empty list clears them.
func (f *fields) validateExpected(bad map[string]string) {
	if f.expectedIn == nil {
		return
	}
	codes, msg := checks.ParseStatusCodes(f.expectedIn)
	if msg != "" {
		if f.expectedKey == "expected_status_code" {
			msg = "must be between 100 and 599, or null"
		}
		bad[f.expectedKey] = msg
		return
	}
	f.expected = codes
}

// expectedColumn is the list as stored: NULL for none, so a row reads the same as one saved before lists existed.
func (f *fields) expectedColumn() []string { return nilIfEmpty(f.expected) }

func nilIfEmpty(codes checks.StatusCodes) []string {
	if len(codes) == 0 {
		return nil
	}
	return []string(codes)
}

func (f *fields) validateHTTP(bad map[string]string) {
	if u, reason := normalizeTarget(f.url, f.isPrivate()); reason != "" {
		bad["url"] = reason
	} else {
		f.url = u
	}
	f.method = strings.ToUpper(strings.TrimSpace(f.method))
	if !slices.Contains(Methods, f.method) {
		bad["method"] = "must be one of " + strings.Join(Methods, ", ")
	}
	f.validateExpected(bad)
	f.validateTiming(bad)
	f.validateSlow(bad)
	if f.traceContext && slices.ContainsFunc(f.headers, func(h checks.Header) bool { return strings.EqualFold(strings.TrimSpace(h.Name), "traceparent") }) {
		bad["trace_context"] = "can't be used with a traceparent header of your own: remove the header, or leave trace context off"
	}
	f.validateRequest(bad)
	what := f.method
	if f.graphqlOp == GraphQLMutation {
		what = "a GraphQL mutation"
	}
	var writes []string
	if SendsWrite(f.method, f.graphqlOp) {
		writes = []string{writeRequest(f.method, f.url, f.body)}
	}
	f.validateWriteInterval(writes, "for "+what+", because the request is repeated on every check", bad)
}

// writeRequest identifies a request that may change data by what "safe to repeat" was said about: its method, address and body (which for
// GraphQL holds the query and variables). No body and an empty one are the same.
func writeRequest(method, url string, body *string) string {
	id := method + " " + url
	if body != nil && *body != "" {
		id += " " + *body
	}
	return id
}

// writeSteps are the writeRequests of a workflow's steps that may change data.
func writeSteps(steps []Step) []string {
	out := []string{}
	for _, st := range steps {
		if st.writes() {
			out = append(out, writeRequest(st.Method, st.URL, st.Body))
		}
	}
	return out
}

// covers reports whether every one of requests is in agreed, as many times.
func covers(agreed, requests []string) bool {
	left := slices.Clone(agreed)
	for _, r := range requests {
		i := slices.Index(left, r)
		if i < 0 {
			return false
		}
		left = slices.Delete(left, i, i+1)
	}
	return true
}

// validateWriteInterval holds a monitor whose requests may change data (writes, see writeRequest) to its slower minimum interval; why ends the
// message. "Safe to repeat" covers only the requests it was given for: it is dropped when the monitor only reads, and when an update brings a
// request that changes data it wasn't given for, unless the update says so again.
func (f *fields) validateWriteInterval(writes []string, why string, bad map[string]string) {
	f.repeatSafe = f.repeatSafe && len(writes) > 0 && (f.agreedFor == nil || covers(f.agreedFor, writes))
	switch {
	case len(writes) == 0 || f.interval >= minWriteInterval(f.repeatSafe):
	case f.repeatSafe:
		bad["check_interval_seconds"] = "must be at least 1 minute " + why
	default:
		bad["check_interval_seconds"] = fmt.Sprintf("must be at least %d minutes %s (1 minute if you confirm it is safe to repeat)", MinWriteIntervalSeconds/60, why)
	}
}

// lockOrg serializes monitor creation per organization so concurrent requests cannot both
// pass the limit check.
func lockOrg(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, orgID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// cleanRegions validates a requested list of regions: each must be configured, with no repeats. An empty list means the primary region.
func (s *Service) cleanRegions(chosen []string) ([]string, error) {
	out := []string{}
	for _, c := range chosen {
		c = strings.ToLower(strings.TrimSpace(c))
		switch {
		case !s.regs.Has(c):
			return nil, validation.New("regions", fmt.Sprintf("%q is not an available region", c))
		case slices.Contains(out, c):
			return nil, validation.New("regions", fmt.Sprintf("%q is listed twice", c))
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, in CreateInput) (Monitor, error) {
	var out Monitor
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockOrg(ctx, tx, orgID); err != nil {
			return err
		}
		minInterval, err := s.plans.GetMinimumCheckInterval(ctx, tx, orgID)
		if err != nil {
			return err
		}
		f := fields{kind: TypeHTTP, name: in.Name, url: in.URL, method: "GET",
			interval: max(DefaultIntervalSeconds, minInterval), dnsChangeAlerts: true, flapSuppression: true}
		if f.expectedIn, f.expectedKey, err = expectedInput(in.ExpectedStatusCode, in.ExpectedStatusCodes); err != nil {
			return err
		}
		if in.FlapSuppression != nil {
			f.flapSuppression = *in.FlapSuppression
		}
		switch strings.TrimSpace(in.Type) {
		case "", TypeHTTP:
		case TypeHeartbeat:
			f.kind, f.interval, f.grace = TypeHeartbeat, DefaultPeriodSeconds, DefaultGraceSeconds
			if in.GraceSeconds != nil {
				f.grace = *in.GraceSeconds
			}
			f.schedule, f.timezone, f.maxRun = in.Schedule, in.Timezone, in.MaxRunSeconds
		case TypeDNS:
			f.kind, f.dnsType = TypeDNS, checks.RecordA
			if in.DNSRecordType != nil {
				f.dnsType = *in.DNSRecordType
			}
			if in.DNSExpected != nil {
				f.dnsExpected = *in.DNSExpected
			}
			if in.DNSChangeAlerts != nil {
				f.dnsChangeAlerts = *in.DNSChangeAlerts
			}
			if in.DNSChangeStrict != nil {
				f.dnsChangeStrict = *in.DNSChangeStrict
			}
		case TypeTCP:
			if bad := tcpRejected(in); len(bad) > 0 {
				return &validation.Error{Fields: bad}
			}
			f.kind = TypeTCP
			if in.TCPPort != nil {
				f.tcpPort, f.tcpPortSet = *in.TCPPort, true
			}
		case TypeWorkflow:
			f.kind, f.steps, f.newSecrets, f.declared = TypeWorkflow, in.Steps, in.Secrets, in.SecretNames
			if in.Cookies != nil {
				f.cookies = *in.Cookies
			}
			if in.CheckIntervalSeconds == nil && StepsWrite(in.Steps) {
				f.interval = max(f.interval, MinWriteIntervalSeconds)
			}
		default:
			return validation.New("type", "must be http, heartbeat, dns, tcp or workflow")
		}
		if f.kind != TypeTCP && in.TCPPort != nil {
			return validation.New("tcp_port", "is only used by TCP monitors")
		}
		if f.kind != TypeWorkflow && (in.Steps != nil || in.Secrets != nil || in.Cookies != nil) {
			return validation.New("steps", "is only used by multi-step API checks (type workflow)")
		}
		if f.kind != TypeDNS && (in.DNSChangeAlerts != nil || in.DNSChangeStrict != nil) {
			return validation.New("dns_change_alerts", "is only used by DNS monitors")
		}
		if in.GraphQL != nil {
			if in.Body != nil {
				return validation.New("graphql", "send graphql or body, not both")
			}
			f.method, f.bodyFormat, f.graphqlIn = "POST", BodyGraphQL, in.GraphQL // GraphQL requests are POSTs
		}
		if in.Method != nil {
			f.method = *in.Method
		}
		if in.CheckIntervalSeconds != nil {
			f.interval = *in.CheckIntervalSeconds
		} else if SendsWrite(f.method, in.GraphQL.operation()) {
			f.interval = max(f.interval, MinWriteIntervalSeconds)
		}
		f.timeout = DefaultTimeout(f.interval)
		if in.TimeoutSeconds != nil {
			f.timeout = *in.TimeoutSeconds
		}
		f.headers, f.body, f.assertions = slices.Clone(in.Headers), in.Body, slices.Clone(in.Assertions)
		f.slowThreshold, f.slowChecks = in.SlowThresholdMs, DefaultSlowChecks
		if in.SlowUsual != nil && *in.SlowUsual {
			f.slowUsual, f.slowChecks = true, baselines.SlowChecks
		}
		if in.TraceContext != nil {
			f.traceContext = *in.TraceContext
		}
		if in.TraceURL != nil {
			f.traceURL = *in.TraceURL
		}
		if in.CaptureFailureBody != nil {
			f.captureBody = *in.CaptureFailureBody
		}
		if in.Recheck != nil {
			f.recheck = *in.Recheck
		}
		if in.RepeatSafe != nil {
			f.repeatSafe = *in.RepeatSafe
		}
		if in.SlowChecks != nil {
			f.slowChecks = *in.SlowChecks
		}
		if in.AlertDelayMinutes != nil {
			f.alertDelay = *in.AlertDelayMinutes
		}
		f.quiet = in.QuietHours
		if f.regions, err = s.cleanRegions(in.Regions); err != nil {
			return err
		}
		f.private = slices.Clone(in.PrivateLocationIDs)
		f.setAuth(in.Auth, checks.AuthNone, false)
		if in.Auth == nil {
			f.auth.Type = checks.AuthNone
		}
		if err := f.validate(); err != nil {
			return err
		}
		if f.private, err = s.cleanPrivateLocations(ctx, tx, orgID, f.private); err != nil {
			return err
		}
		if err := s.plans.CanCreateMonitor(ctx, tx, orgID); err != nil {
			return err
		}
		if f.kind == TypeTCP {
			if err := s.plans.CanUseTCP(ctx, tx, orgID); err != nil {
				return err
			}
		}
		if f.kind == TypeWorkflow {
			if err := s.plans.CanCreateWorkflow(ctx, tx, orgID); err != nil {
				return err
			}
			if err := s.plans.CheckWorkflowSteps(ctx, tx, orgID, len(f.draft.steps)); err != nil {
				return err
			}
		}
		if in.CheckIntervalSeconds != nil && f.kind != TypeHeartbeat { // heartbeats are exempt from the plan's minimum
			if err := s.plans.CheckInterval(ctx, tx, orgID, f.interval); err != nil {
				return err
			}
		}
		if err := s.plans.CheckRegions(ctx, tx, orgID, len(f.regions)); err != nil {
			return err
		}
		if err := s.checkLearnable(ctx, tx, orgID, &f); err != nil {
			return err
		}
		tagIDs, err := resolveTags(ctx, tx, orgID, in.TagIDs)
		if err != nil {
			return err
		}
		if len(tagIDs) > MaxTagsPerMonitor {
			return validation.New("tag_ids", fmt.Sprintf("at most %d tags per monitor", MaxTagsPerMonitor))
		}
		id := uuid.New() // chosen here so the credential can be encrypted for exactly this monitor
		sealed, err := s.sealSecret(f.auth.Secret, id)
		if err != nil {
			return fmt.Errorf("protect credentials: %w", err)
		}
		var pingToken, grace any // NULL unless a heartbeat
		if f.kind == TypeHeartbeat {
			pingToken, grace = NewPingToken(), f.grace
		} else if in.Schedule != nil || in.Timezone != nil {
			return validation.New("schedule", "is only used by heartbeat monitors")
		} else if in.MaxRunSeconds != nil {
			return validation.New("max_run_seconds", "is only used by heartbeat monitors")
		}
		withinCheckRate, err := s.plans.GuardCheckRate(ctx, tx, orgID)
		if err != nil {
			return err
		}
		dnsType, dnsExpected := f.dnsColumns()
		out, err = scan(tx.QueryRow(ctx, `INSERT INTO monitors
			(id, organization_id, name, url, method, expected_status_code, check_interval_seconds, timeout_seconds,
			 request_headers, request_body, auth_type, auth_username, auth_header_name, auth_secret, assertions, regions, slow_threshold_ms, slow_checks, slow_usual,
			 alert_delay_minutes, quiet_start, quiet_end, quiet_timezone, kind, ping_token, heartbeat_grace_seconds, dns_record_type, dns_expected, trace_context, recheck, dns_change_alerts, dns_change_strict, flap_suppression, capture_failure_body, tcp_port, next_check_at,
			 heartbeat_schedule, heartbeat_timezone, heartbeat_max_run_seconds, expected_status_codes, trace_url, body_format, graphql_operation, repeat_safe)
			VALUES ($15,$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''),NULLIF($12,''),NULLIF($13,''),$14,$16,$17,$18,$39,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,
				CASE WHEN $23 = 'heartbeat' THEN 'infinity'::timestamptz ELSE now() END, $35, $36, $37, $38, NULLIF($40,''), $41, NULLIF($42,''), $43) RETURNING `+cols,
			orgID, f.name, f.url, f.method, f.expected.Single(), f.interval, f.timeout,
			f.headers, f.body, f.auth.Type, f.auth.Username, f.auth.HeaderName, sealed, f.assertions, id, f.regions, f.slowThreshold, f.slowChecks,
			f.alertDelay, f.quietStart, f.quietEnd, f.quietTZ, f.kind, pingToken, grace, dnsType, dnsExpected, f.traceContext, f.recheck,
			f.dnsChangeAlerts, f.dnsChangeStrict, f.flapSuppression, f.captureBody, f.tcpColumn(), f.schedule, f.timezone, f.maxRun, f.expectedColumn(), f.slowUsual, f.traceURL,
			f.bodyFormat, f.graphqlOp, f.repeatSafe), minInterval)
		if err != nil {
			return err
		}
		if f.isPrivate() {
			if out.PrivateLocationIDs, out.LocationsOffline, err = savePrivateLocations(ctx, tx, id, f.private); err != nil {
				return err
			}
		}
		if in.Paused {
			if err := tx.QueryRow(ctx, `UPDATE monitors SET enabled = false WHERE id = $1 RETURNING enabled`, id).Scan(&out.Enabled); err != nil {
				return err
			}
		}
		if f.kind == TypeWorkflow {
			if err := s.saveWorkflow(ctx, tx, id, f.draft, nil); err != nil {
				return err
			}
			// Secrets still to be entered: it can't run yet, so it starts paused.
			if len(f.draft.declared) > 0 {
				if err := tx.QueryRow(ctx, `UPDATE monitors SET enabled = false WHERE id = $1 RETURNING enabled`, id).Scan(&out.Enabled); err != nil {
					return err
				}
			}
			one := []Monitor{out}
			if err := attachWorkflowsTx(ctx, tx, one); err != nil {
				return err
			}
			out = one[0]
		}
		if err := withinCheckRate(); err != nil {
			return err
		}
		if len(tagIDs) > 0 {
			// The row had to exist before it could be tagged, so its tags are read back separately.
			if err := setTags(ctx, tx, id, tagIDs); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT `+tagsCol+` FROM monitors WHERE id = $1`, id).Scan(&out.Tags); err != nil {
				return err
			}
		}
		// The organization's first monitor is a milestone worth sharing (internal/milestones); recorded here so its card shows at once.
		if err := milestones.RecordFirstMonitor(ctx, tx, orgID); err != nil {
			return err
		}
		return s.syncDomains(ctx, tx, orgID)
	})
	return out, err
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (Monitor, error) {
	minInterval, err := s.plans.GetMinimumCheckInterval(ctx, s.pool, orgID)
	if err != nil {
		return Monitor{}, err
	}
	m, err := scan(s.pool.QueryRow(ctx, `SELECT `+cols+` FROM monitors
		WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL`, id, orgID), minInterval)
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	if err != nil {
		return Monitor{}, err
	}
	one := []Monitor{m}
	if err := attachWorkflows(ctx, s.pool, one); err != nil {
		return Monitor{}, err
	}
	m = one[0]
	if m.Type != TypeDNS && m.Type != TypeHeartbeat {
		b, err := baselines.Get(ctx, s.pool, m.ID)
		if err != nil && !errors.Is(err, baselines.ErrNone) {
			return Monitor{}, err
		}
		u := baselines.UsualFor(b, err == nil, time.Now(), m.EffectiveCheckIntervalSeconds, len(m.Regions))
		m.UsualResponse = &u
	}
	return m, nil
}

// problemsFirst ranks what needs attention for ORDER BY. A paused monitor keeps its last status but isn't being checked, so it never counts.
const problemsFirst = `CASE
		WHEN NOT enabled OR plan_paused THEN 2
		WHEN current_status = 'down' THEN 0
		WHEN EXISTS (SELECT 1 FROM slowdowns WHERE monitor_id = monitors.id AND status = 'open')
			OR EXISTS (SELECT 1 FROM flap_episodes WHERE monitor_id = monitors.id AND status = 'open')
			OR EXISTS (SELECT 1 FROM dns_changes WHERE monitor_id = monitors.id AND status = 'open') THEN 1
		ELSE 2 END`

// List returns one page of monitors and the total matching count.
func (s *Service) List(ctx context.Context, orgID uuid.UUID, f ListFilter) ([]Monitor, int, error) {
	minInterval, err := s.plans.GetMinimumCheckInterval(ctx, s.pool, orgID)
	if err != nil {
		return nil, 0, err
	}
	where := `organization_id = $1 AND deleted_at IS NULL`
	args := []any{orgID}
	add := func(cond string, v any) {
		args = append(args, v)
		where += fmt.Sprintf(" AND "+cond, len(args))
	}
	if f.Status != "" {
		add("current_status = $%d", f.Status)
	}
	if f.Enabled != nil {
		// Being checked: a monitor paused because the plan no longer includes its type is listed with the paused ones.
		add("(enabled AND NOT plan_paused) = $%d", *f.Enabled)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		add(`(name ILIKE $%[1]d OR url ILIKE $%[1]d)`, "%"+esc+"%")
	}
	if f.TagID != nil {
		add("EXISTS (SELECT 1 FROM monitor_tags mt WHERE mt.monitor_id = monitors.id AND mt.tag_id = $%d)", *f.TagID)
	}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM monitors WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := `created_at DESC, id`
	if f.ProblemsFirst {
		order = problemsFirst + `, ` + order
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`SELECT %s FROM monitors WHERE %s
		ORDER BY %s LIMIT $%d OFFSET $%d`, cols, where, order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Monitor{}
	for rows.Next() {
		m, err := scan(rows, minInterval)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	if err := attachWorkflows(ctx, s.pool, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, in UpdateInput) (Monitor, error) {
	var out Monitor
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		minInterval, err := s.plans.GetMinimumCheckInterval(ctx, tx, orgID)
		if err != nil {
			return err
		}
		cur, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM monitors
			WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL FOR UPDATE`, id, orgID), minInterval)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur.TCP != nil {
			if bad := tcpUpdateRejected(in); len(bad) > 0 {
				return &validation.Error{Fields: bad}
			}
		} else if in.TCPPort != nil {
			return validation.New("tcp_port", "is only used by TCP monitors")
		}
		f := fields{kind: cur.Type, name: cur.Name, url: cur.URL, method: cur.Method, expected: cur.ExpectedStatusCodes,
			interval: cur.CheckIntervalSeconds, timeout: cur.TimeoutSeconds, headers: slices.Clone(cur.Headers),
			body: cur.Body, assertions: slices.Clone(cur.Assertions), regions: slices.Clone(cur.Regions),
			slowThreshold: cur.SlowThresholdMs, slowChecks: cur.SlowChecks, slowUsual: cur.SlowUsual, alertDelay: cur.AlertDelayMinutes, quiet: cur.QuietHours, traceContext: cur.TraceContext, captureBody: cur.CaptureFailureBody, recheck: cur.Recheck, repeatSafe: cur.RepeatSafe, flapSuppression: cur.FlapSuppression,
			auth: checks.Auth{Type: cur.Auth.Type, Username: cur.Auth.Username, HeaderName: cur.Auth.HeaderName}}
		f.setAuth(in.Auth, cur.Auth.Type, cur.Auth.SecretSet)
		if in.Headers != nil {
			f.headers = slices.Clone(*in.Headers)
		}
		if in.TraceContext != nil {
			f.traceContext = *in.TraceContext
		}
		if cur.TraceURL != nil {
			f.traceURL = *cur.TraceURL
		}
		if in.TraceURL.Set {
			f.traceURL = ""
			if in.TraceURL.Value != nil {
				f.traceURL = *in.TraceURL.Value
			}
		}
		if in.CaptureFailureBody != nil {
			f.captureBody = *in.CaptureFailureBody
		}
		if in.Recheck != nil {
			f.recheck = *in.Recheck
		}
		if in.RepeatSafe != nil {
			f.repeatSafe = *in.RepeatSafe
		}
		if in.FlapSuppression != nil {
			f.flapSuppression = *in.FlapSuppression
		}
		f.bodyFormat = cur.BodyFormat
		if in.RepeatSafe == nil && cur.RepeatSafe && cur.Type == TypeHTTP {
			f.agreedFor = []string{writeRequest(cur.Method, cur.URL, cur.Body)}
		}
		if in.Body.Set {
			if in.GraphQL != nil && in.Body.Value != nil {
				return validation.New("graphql", "send graphql or body, not both")
			}
			f.body, f.bodyFormat = in.Body.Value, BodyText
		}
		if in.GraphQL != nil {
			f.bodyFormat, f.graphqlIn = BodyGraphQL, in.GraphQL
		}
		if in.Assertions != nil {
			f.assertions = slices.Clone(*in.Assertions)
		}
		if in.Regions != nil {
			if f.regions, err = s.cleanRegions(*in.Regions); err != nil {
				return err
			}
		}
		// A monitor runs from regions or from private locations: choosing one kind without sending the other leaves the other.
		f.private = slices.Clone(cur.PrivateLocationIDs)
		switch {
		case in.PrivateLocationIDs != nil:
			f.private = slices.Clone(*in.PrivateLocationIDs)
			if len(f.private) > 0 && in.Regions == nil {
				f.regions = []string{}
			}
		case in.Regions != nil && len(f.regions) > 0:
			f.private = []uuid.UUID{}
		}
		if in.Name != nil {
			f.name = *in.Name
		}
		if in.URL != nil {
			f.url = *in.URL
		}
		if in.Method != nil {
			f.method = *in.Method
		} else if in.GraphQL != nil {
			f.method = "POST" // GraphQL requests are POSTs, as on create
		}
		if f.expectedIn, f.expectedKey, err = expectedUpdate(in.ExpectedStatusCode, in.ExpectedStatusCodes); err != nil {
			return err
		}
		if in.CheckIntervalSeconds != nil {
			f.interval = *in.CheckIntervalSeconds
		}
		if in.TimeoutSeconds != nil {
			f.timeout = *in.TimeoutSeconds
		}
		if in.SlowThresholdMs.Set {
			f.slowThreshold = in.SlowThresholdMs.Value
		}
		if in.SlowUsual != nil {
			f.slowUsual = *in.SlowUsual
		}
		// Switching modes brings the new mode's default for checks in a row (5 slower than usual, 3 over a threshold), unless one is sent below.
		switch {
		case f.slowUsual && !cur.SlowUsual:
			f.slowChecks = baselines.SlowChecks
		case cur.SlowUsual && !f.slowUsual && f.slowThreshold != nil:
			f.slowChecks = DefaultSlowChecks
		}
		if in.SlowChecks != nil {
			f.slowChecks = *in.SlowChecks
		}
		if in.AlertDelayMinutes != nil {
			f.alertDelay = *in.AlertDelayMinutes
		}
		if in.QuietHours.Set {
			f.quiet = in.QuietHours.Value
		}
		if cur.TCP != nil {
			f.tcpPort = cur.TCP.Port
			if in.TCPPort != nil {
				f.tcpPort, f.tcpPortSet = *in.TCPPort, true
			}
		}
		var grace any // NULL unless a heartbeat
		if cur.Heartbeat != nil {
			f.grace = cur.Heartbeat.GraceSeconds
			if in.GraceSeconds != nil {
				f.grace = *in.GraceSeconds
			}
			grace = f.grace
			f.schedule, f.timezone = cur.Heartbeat.Schedule, cur.Heartbeat.Timezone
			if in.Schedule.Set {
				f.schedule = in.Schedule.Value
				if f.schedule == nil {
					f.timezone = nil // back to the period: the time zone goes with the schedule
				}
			}
			if in.Timezone.Set {
				f.timezone = in.Timezone.Value
			}
			f.maxRun = cur.Heartbeat.MaxRunSeconds
			if in.MaxRunSeconds.Set {
				f.maxRun = in.MaxRunSeconds.Value
			}
		} else if in.GraceSeconds != nil {
			return validation.New("grace_seconds", "is only used by heartbeat monitors")
		} else if in.Schedule.Set || in.Timezone.Set {
			return validation.New("schedule", "is only used by heartbeat monitors")
		} else if in.MaxRunSeconds.Set {
			return validation.New("max_run_seconds", "is only used by heartbeat monitors")
		}
		if cur.Type == TypeWorkflow {
			if f.curWorkflow, err = loadWorkflow(ctx, tx, id); err != nil {
				return err
			}
			f.url, f.cookies, f.newSecrets = "", f.curWorkflow.cookies, in.Secrets
			if in.RepeatSafe == nil && cur.RepeatSafe {
				f.agreedFor = writeSteps(f.curWorkflow.steps)
			}
			f.steps = make([]StepInput, len(f.curWorkflow.steps))
			for i, st := range f.curWorkflow.steps {
				f.steps[i] = st.input()
			}
			if in.Steps != nil {
				f.steps = *in.Steps
			}
			if in.Cookies != nil {
				f.cookies = *in.Cookies
			}
			if in.URL != nil && *in.URL != "" {
				return validation.New("url", "is not used by multi-step API checks: each step has its own address")
			}
		} else if in.Steps != nil || in.Secrets != nil || in.Cookies != nil {
			return validation.New("steps", "is only used by multi-step API checks (type workflow)")
		}
		var curExpected string
		f.dnsChangeAlerts = true
		if cur.DNS != nil {
			f.dnsChangeAlerts, f.dnsChangeStrict = cur.DNS.ChangeAlerts, cur.DNS.ChangeStrict
			if in.DNSChangeAlerts != nil {
				f.dnsChangeAlerts = *in.DNSChangeAlerts
			}
			if in.DNSChangeStrict != nil {
				f.dnsChangeStrict = *in.DNSChangeStrict
			}
			f.dnsType = cur.DNS.RecordType
			if cur.DNS.Expected != nil {
				curExpected = *cur.DNS.Expected
			}
			f.dnsExpected = curExpected
			if in.DNSRecordType != nil {
				f.dnsType = *in.DNSRecordType
				if !in.DNSExpected.Set {
					f.dnsExpected = "" // the old value was written for another kind of record
				}
			}
			if in.DNSExpected.Set {
				f.dnsExpected = ""
				if in.DNSExpected.Value != nil {
					f.dnsExpected = *in.DNSExpected.Value
				}
			}
		} else if in.DNSRecordType != nil || in.DNSExpected.Set || in.DNSChangeAlerts != nil || in.DNSChangeStrict != nil {
			return validation.New("dns_record_type", "is only used by DNS monitors")
		}
		if err := f.validate(); err != nil {
			return err
		}
		// A TCP monitor's host or port can change only while the plan includes TCP monitors; after a downgrade, other edits still work.
		if cur.TCP != nil && (f.url != cur.URL || f.tcpPort != cur.TCP.Port) {
			if err := s.plans.CanUseTCP(ctx, tx, orgID); err != nil {
				return err
			}
		}
		// Only a requested interval change is checked: after a downgrade, unrelated edits still work. Heartbeats are exempt from the plan's minimum.
		if in.CheckIntervalSeconds != nil && cur.Heartbeat == nil {
			if err := s.plans.CheckInterval(ctx, tx, orgID, f.interval); err != nil {
				return err
			}
		}
		// Only a requested change of steps is checked against the plan's step limit, like the interval.
		if in.Steps != nil {
			if err := s.plans.CheckWorkflowSteps(ctx, tx, orgID, len(f.draft.steps)); err != nil {
				return err
			}
		}
		// Only a change that could add checks is held to the plan's checks a minute.
		withinCheckRate := func() error { return nil }
		if in.CheckIntervalSeconds != nil || in.Regions != nil || in.PrivateLocationIDs != nil {
			if withinCheckRate, err = s.plans.GuardCheckRate(ctx, tx, orgID); err != nil {
				return err
			}
		}
		// Only a requested change of private locations is checked against the plan and the locations, like the regions below.
		locationsChanged := !slices.Equal(f.private, cur.PrivateLocationIDs)
		if locationsChanged {
			if f.private, err = s.cleanPrivateLocations(ctx, tx, orgID, f.private); err != nil {
				return err
			}
			if _, _, err = savePrivateLocations(ctx, tx, id, f.private); err != nil {
				return err
			}
		}
		// Only a requested change of regions is checked against the plan, like the interval. Moving to or from private locations is a change
		// of where it runs too.
		regionsChanged := !slices.Equal(f.regions, cur.Regions) || locationsChanged
		if in.Regions != nil && !slices.Equal(f.regions, cur.Regions) {
			if err := s.plans.CheckRegions(ctx, tx, orgID, len(f.regions)); err != nil {
				return err
			}
		}
		// Checked when the mode turns on or the checks it learns from change, so an unrelated edit is never refused.
		if !cur.SlowUsual || f.interval != cur.CheckIntervalSeconds || regionsChanged {
			if err := s.checkLearnable(ctx, tx, orgID, &f); err != nil {
				return err
			}
		}
		// A changed request (target, headers, body, credentials, the DNS record looked up or the TCP port) invalidates the previous health state.
		reset := f.url != cur.URL || f.method != cur.Method || !slices.Equal(f.headers, cur.Headers) ||
			!equalPtr(f.body, cur.Body) || f.auth.Type != cur.Auth.Type || f.auth.Username != cur.Auth.Username || f.auth.HeaderName != cur.Auth.HeaderName ||
			f.auth.Secret != "" || cur.DNS != nil && (f.dnsType != cur.DNS.RecordType || f.dnsExpected != curExpected) || cur.TCP != nil && f.tcpPort != cur.TCP.Port ||
			cur.Type == TypeWorkflow && (in.Steps != nil || len(in.Secrets) > 0 || in.Cookies != nil && *in.Cookies != f.curWorkflow.cookies)
		dnsType, dnsExpected := f.dnsColumns()
		sealed, err := s.sealSecret(f.auth.Secret, id)
		if err != nil {
			return fmt.Errorf("protect credentials: %w", err)
		}
		// Streaks measured against another threshold, or another request, say nothing about the new one: start counting again, and close an
		// open slowdown without a "back to normal" alert, since nothing got faster.
		speedReset := reset || regionsChanged || !equalPtr(f.slowThreshold, cur.SlowThresholdMs) || f.slowChecks != cur.SlowChecks ||
			f.slowUsual != cur.SlowUsual
		// Another request, or other locations, make the last good responses say nothing about the next failure.
		if reset || regionsChanged {
			if _, err := tx.Exec(ctx, `DELETE FROM monitor_last_good WHERE monitor_id = $1`, id); err != nil {
				return err
			}
		}
		if speedReset {
			if err := resetSpeed(ctx, tx, id); err != nil {
				return err
			}
		}
		// Written before the UPDATE below, so its RETURNING sees the new tags.
		if in.TagIDs != nil {
			tagIDs, err := resolveTags(ctx, tx, orgID, *in.TagIDs)
			if err != nil {
				return err
			}
			if err := setTags(ctx, tx, id, tagIDs); err != nil {
				return err
			}
		}
		out, err = scan(tx.QueryRow(ctx, `UPDATE monitors SET name=$3, url=$4, method=$5, expected_status_code=$6, expected_status_codes=$39,
			check_interval_seconds=$7, timeout_seconds=$8,
			next_check_at = CASE WHEN $9 THEN now() ELSE next_check_at END,
			current_status = CASE WHEN $9 THEN 'unknown' ELSE current_status END,
			consecutive_failures = CASE WHEN $9 THEN 0 ELSE consecutive_failures END,
			consecutive_successes = CASE WHEN $9 THEN 0 ELSE consecutive_successes END,
			request_headers=$10, request_body=$11, auth_type=$12, auth_username=NULLIF($13,''),
			auth_header_name=NULLIF($14,''),
			auth_secret = CASE WHEN $12 = 'none' THEN NULL WHEN $15 THEN auth_secret ELSE NULLIF($16,'') END,
			assertions=$17, regions=$19, slow_threshold_ms=$20, slow_checks=$21, slow_usual=$40,
			alert_delay_minutes=$22, quiet_start=$23, quiet_end=$24, quiet_timezone=$25, heartbeat_grace_seconds=$26,
			dns_record_type=$28, dns_expected=$29, trace_context=$30, recheck=$31, dns_change_alerts=$32, dns_change_strict=$33, flap_suppression=$34, capture_failure_body=$35, tcp_port=$36,
			heartbeat_schedule=$27, heartbeat_timezone=$37, heartbeat_max_run_seconds=$38, trace_url=NULLIF($41,''), body_format=$42, graphql_operation=NULLIF($43,''), repeat_safe=$44,
			ssl_expires_at = CASE WHEN $18 THEN NULL ELSE ssl_expires_at END, ssl_checked_at = CASE WHEN $18 THEN NULL ELSE ssl_checked_at END,
			ssl_notified_bucket = CASE WHEN $18 THEN NULL ELSE ssl_notified_bucket END, ssl_notified_for = CASE WHEN $18 THEN NULL ELSE ssl_notified_for END
			WHERE id = $1 AND organization_id = $2 RETURNING `+cols,
			id, orgID, f.name, f.url, f.method, f.expected.Single(), f.interval, f.timeout, reset,
			f.headers, f.body, f.auth.Type, f.auth.Username, f.auth.HeaderName, f.keepSecret, sealed, f.assertions, f.url != cur.URL, f.regions,
			f.slowThreshold, f.slowChecks, f.alertDelay, f.quietStart, f.quietEnd, f.quietTZ, grace, f.schedule, dnsType, dnsExpected, f.traceContext, f.recheck,
			f.dnsChangeAlerts, f.dnsChangeStrict, f.flapSuppression, f.captureBody, f.tcpColumn(), f.timezone, f.maxRun, f.expectedColumn(), f.slowUsual, f.traceURL,
			f.bodyFormat, f.graphqlOp, f.repeatSafe), minInterval)
		if err != nil {
			return err
		}
		if err := withinCheckRate(); err != nil {
			return err
		}
		// A heartbeat whose timing changed is next due by the new rule, counted from its last ping.
		if hb := cur.Heartbeat; hb != nil && hb.DueBy != nil && hb.LastPingAt != nil && (cur.CheckIntervalSeconds != f.interval || hb.GraceSeconds != f.grace ||
			!sameString(hb.Schedule, f.schedule) || !sameString(hb.Timezone, f.timezone) || hb.RunningSince != nil && !sameInt(hb.MaxRunSeconds, f.maxRun)) {
			if err := restartHeartbeats(ctx, tx, []uuid.UUID{id}, false); err != nil {
				return err
			}
			if out, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM monitors WHERE id = $1`, id), minInterval); err != nil {
				return err
			}
		}
		if cur.Type == TypeWorkflow {
			if err := s.saveWorkflow(ctx, tx, id, f.draft, f.curWorkflow); err != nil {
				return err
			}
			one := []Monitor{out}
			if err := attachWorkflowsTx(ctx, tx, one); err != nil {
				return err
			}
			out = one[0]
		}
		// A DNS monitor's change-alert baselines describe one host and record type compared one way: after any of that changes, or with change
		// alerts turned off, they are dropped (the next lookup starts again, silently) and an open change is closed without an alert.
		if cur.DNS != nil && (f.url != cur.URL || f.dnsType != cur.DNS.RecordType || !f.dnsChangeAlerts || f.dnsChangeStrict != cur.DNS.ChangeStrict) {
			if err := resetDNSChanges(ctx, tx, id); err != nil {
				return err
			}
			if out.DNS != nil {
				out.DNS.ChangedSince = nil
			}
		}
		// Streaks recorded by each region no longer describe the monitor after its request or its regions changed.
		if reset || regionsChanged {
			if _, err = tx.Exec(ctx, `DELETE FROM monitor_region_state WHERE monitor_id = $1`, id); err != nil {
				return err
			}
		}
		if f.url != cur.URL || locationsChanged {
			return s.lockedDomainSync(ctx, tx, orgID)
		}
		return nil
	})
	return out, err
}

// resetDNSChanges drops a DNS monitor's change-alert baselines and address pools, and closes its open change without an alert (its held
// alerts are canceled too).
func resetDNSChanges(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	for _, q := range []string{
		`DELETE FROM dns_baselines WHERE monitor_id = $1`,
		`DELETE FROM dns_seen WHERE monitor_id = $1`,
		`UPDATE notification_deliveries SET status = 'skipped', suppressed = 'ended_while_held' WHERE status = 'pending' AND attempt_count = 0
			AND dns_change_id IN (SELECT id FROM dns_changes WHERE monitor_id = $1 AND status = 'open')`,
		`UPDATE dns_changes SET status = 'reverted', closed_at = GREATEST(detected_at, now()) WHERE monitor_id = $1 AND status = 'open'`,
	} {
		if _, err := tx.Exec(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// resetSpeed clears a monitor's slow-response streaks (its own and every location's) and quietly closes its open slowdown. A frozen baseline
// learns again: the "slower than usual" slowdown that froze it is closed, and nothing else would unfreeze it.
func resetSpeed(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if err := baselines.Unfreeze(ctx, tx, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE monitors SET slow_streak = 0, normal_streak = 0 WHERE id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE monitor_region_state SET slow = false, slow_streak = 0, normal_streak = 0 WHERE monitor_id = $1`, id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE slowdowns SET status = 'resolved', resolved_at = GREATEST(started_at, now()) WHERE monitor_id = $1 AND status = 'open'`, id)
	return err
}

func equalPtr[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// pausedHeartbeats are the ids, of those given, of paused heartbeats that have been pinged: the ones whose clock restarts when they are resumed. A
// heartbeat that has never been pinged keeps waiting for its first ping.
func pausedHeartbeats(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM monitors WHERE id = ANY($1) AND organization_id = $2 AND kind = 'heartbeat' AND NOT enabled
		AND last_ping_at IS NOT NULL AND deleted_at IS NULL FOR NO KEY UPDATE`, ids, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// restartHeartbeats sets when the given heartbeats are next due: from now when they were just resumed, or from their last ping when their timing
// was edited. The next run (a period on, or the schedule's next time) plus the grace time, as a ping sets it (internal/cronschedule). A run in
// progress (/start) keeps its own deadline through an edit, from its start plus the maximum run time; resuming forgets it, since its finish may
// have come while the heartbeat was paused.
func restartHeartbeats(ctx context.Context, tx pgx.Tx, ids []uuid.UUID, fromNow bool) error {
	if len(ids) == 0 {
		return nil
	}
	type hb struct {
		id            uuid.UUID
		period, grace int
		maxRun        *int
		schedule, tz  *string
		started       *time.Time
		lastPing, now time.Time
	}
	rows, err := tx.Query(ctx, `SELECT id, check_interval_seconds, heartbeat_grace_seconds, heartbeat_max_run_seconds, heartbeat_schedule, heartbeat_timezone,
			run_started_at, last_ping_at, now()
		FROM monitors WHERE id = ANY($1) AND kind = 'heartbeat' AND last_ping_at IS NOT NULL`, ids)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (hb, error) {
		var h hb
		err := r.Scan(&h.id, &h.period, &h.grace, &h.maxRun, &h.schedule, &h.tz, &h.started, &h.lastPing, &h.now)
		return h, err
	})
	if err != nil {
		return err
	}
	for _, h := range list {
		expect, _ := cronschedule.For(h.period, h.grace, h.schedule, h.tz) // checked when saved; the period if it no longer reads
		deadline := expect.Deadline(h.lastPing)
		switch {
		case fromNow:
			deadline = expect.Deadline(h.now)
		case h.started != nil:
			deadline = h.started.Add(maxRun(h.maxRun, h.grace))
		}
		if _, err := tx.Exec(ctx, `UPDATE monitors SET ping_deadline = $2, run_started_at = CASE WHEN $3 THEN NULL ELSE run_started_at END WHERE id = $1`,
			h.id, deadline, fromNow); err != nil {
			return err
		}
	}
	return nil
}

// maxRun is how long a started run may take: its maximum run time, or the grace time when none is set (as heartbeats.MaxRun).
func maxRun(maxRunSeconds *int, graceSeconds int) time.Duration {
	if maxRunSeconds != nil {
		return time.Duration(*maxRunSeconds) * time.Second
	}
	return time.Duration(graceSeconds) * time.Second
}

func sameInt(a, b *int) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func sameString(a, b *string) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// NewPingToken returns a new random heartbeat ping token (128 bits, URL-safe).
func NewPingToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // the system CSPRNG failing is unrecoverable
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// RotatePingToken gives a heartbeat monitor a new ping address. The old one stops working at once, so the job must be updated to the new one.
func (s *Service) RotatePingToken(ctx context.Context, orgID, id uuid.UUID) (Monitor, error) {
	minInterval, err := s.plans.GetMinimumCheckInterval(ctx, s.pool, orgID)
	if err != nil {
		return Monitor{}, err
	}
	m, err := scan(s.pool.QueryRow(ctx, `UPDATE monitors SET ping_token = $3
		WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL AND kind = 'heartbeat' RETURNING `+cols, id, orgID, NewPingToken()), minInterval)
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	return m, err
}

// SetEnabled pauses or resumes a monitor. A workflow with secrets not entered yet can't be resumed (*ErrSecretsNotSet), nor a TCP monitor on a plan
// without TCP monitors, nor one whose checks would take the account over its plan's checks a minute (*plans.LimitError).
func (s *Service) SetEnabled(ctx context.Context, orgID, id uuid.UUID, enabled bool) (Monitor, error) {
	minInterval, err := s.plans.GetMinimumCheckInterval(ctx, s.pool, orgID)
	if err != nil {
		return Monitor{}, err
	}
	if enabled {
		if names, err := unsetSecrets(ctx, s.pool, []uuid.UUID{id}); err != nil {
			return Monitor{}, err
		} else if len(names) > 0 {
			return Monitor{}, &ErrSecretsNotSet{Names: names}
		}
		if err := s.guardTCPResume(ctx, orgID, id); err != nil {
			return Monitor{}, err
		}
	}
	// Resuming makes the monitor due immediately instead of waiting out a stale schedule; a heartbeat gets until its next run (and its grace time).
	var m Monitor
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var resumed []uuid.UUID
		withinCheckRate := func() error { return nil }
		if enabled {
			// The monitor's row before the organization's (GuardCheckRate), as in Update.
			if _, err := tx.Exec(ctx, `SELECT 1 FROM monitors WHERE id = $1 AND organization_id = $2 FOR UPDATE`, id, orgID); err != nil {
				return err
			}
			if withinCheckRate, err = s.plans.GuardCheckRate(ctx, tx, orgID); err != nil {
				return err
			}
			if resumed, err = pausedHeartbeats(ctx, tx, orgID, []uuid.UUID{id}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE monitors SET enabled = $3,
			next_check_at = CASE WHEN $3 AND NOT enabled AND kind <> 'heartbeat' THEN now() ELSE next_check_at END
			WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL`, id, orgID, enabled); err != nil {
			return err
		}
		if err := withinCheckRate(); err != nil {
			return err
		}
		if err := restartHeartbeats(ctx, tx, resumed, true); err != nil {
			return err
		}
		m, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM monitors WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL`, id, orgID), minInterval)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	if err != nil {
		return Monitor{}, err
	}
	one := []Monitor{m}
	if err := attachWorkflows(ctx, s.pool, one); err != nil {
		return Monitor{}, err
	}
	return one[0], nil
}

// Delete soft-deletes a monitor: it stops counting toward limits and is no longer checked.
// An open incident is closed without notifications: nobody needs a recovery email for a monitor they removed.
func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := deleteTx(ctx, tx, orgID, []uuid.UUID{id})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return s.lockedDomainSync(ctx, tx, orgID)
	})
}

// deleteTx soft-deletes the listed monitors of the organization and returns how many it deleted.
func deleteTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID) (int64, error) {
	// A deleted monitor keeps its history for a while, but never its credentials, headers, request body, tags or a working ping address.
	tag, err := tx.Exec(ctx, `UPDATE monitors SET deleted_at = now(), enabled = false,
		auth_type = 'none', auth_secret = NULL, auth_username = NULL, auth_header_name = NULL,
		request_headers = '[]', request_body = NULL, body_format = 'text', graphql_operation = NULL, ping_token = NULL
		WHERE id = ANY($1) AND organization_id = $2 AND deleted_at IS NULL`, ids, orgID)
	if err != nil || tag.RowsAffected() == 0 {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM monitor_tags WHERE monitor_id = ANY($1)`, ids); err != nil {
		return 0, err
	}
	// A workflow's steps (their headers, bodies and credentials) and secrets go at once too, like a monitor's own request.
	if _, err = tx.Exec(ctx, `DELETE FROM monitor_steps WHERE monitor_id = ANY($1)`, ids); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM monitor_secrets WHERE monitor_id = ANY($1)`, ids); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `UPDATE incidents SET status = 'resolved', resolved_at = GREATEST(started_at, now())
		WHERE monitor_id = ANY($1) AND status = 'open'`, ids); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// lockedDomainSync is syncDomains for changes that did not already hold the organization row lock.
func (s *Service) lockedDomainSync(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	if s.domainSync == nil {
		return nil
	}
	if err := lockOrg(ctx, tx, orgID); err != nil {
		return err
	}
	return s.domainSync(ctx, tx, orgID)
}

// RegionStatus is how one of a monitor's regions currently sees it.
type RegionStatus struct {
	Region        string     `json:"region"`
	Name          string     `json:"name"`
	Country       string     `json:"country,omitempty"` // two-letter code, for the location's flag
	Status        string     `json:"status"`            // unknown, up or down
	LastCheckedAt *time.Time `json:"last_checked_at"`
	LastError     *string    `json:"last_error"`
	// Private is set for one of the organization's private locations (region pl:<id>, Name its name); Offline when its agent isn't calling
	// in, so nothing is checked from there.
	Private bool `json:"private,omitempty"`
	Offline bool `json:"offline,omitempty"`
	// Waiting: that private location's agent has never called in (set up, not started yet); never Offline as well.
	Waiting bool `json:"waiting,omitempty"`
	// UpdateNeeded: that private location's agent is older than HawkEye supports, so nothing is checked from there until it is updated.
	UpdateNeeded bool `json:"update_needed,omitempty"`
}

// RegionStatuses lists the regions the monitor runs in now, in the order chosen, with each region's own status.
func (s *Service) RegionStatuses(ctx context.Context, orgID, id uuid.UUID) ([]RegionStatus, error) {
	m, err := s.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	p, err := s.plans.Plan(ctx, s.pool, orgID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT region, status, last_checked_at, last_error FROM monitor_region_state WHERE monitor_id = $1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]RegionStatus{}
	for rows.Next() {
		var r RegionStatus
		if err := rows.Scan(&r.Region, &r.Status, &r.LastCheckedAt, &r.LastError); err != nil {
			return nil, err
		}
		known[r.Region] = r
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []RegionStatus{}
	if len(m.PrivateLocationIDs) > 0 {
		return s.privateStatuses(ctx, m, known)
	}
	for _, code := range s.regs.Effective(m.Regions, p.MaxRegions) {
		r, ok := known[code]
		if !ok {
			r = RegionStatus{Region: code, Status: "unknown"}
		}
		r.Name, r.Country = s.regs.Name(code), s.regs.Country(code)
		out = append(out, r)
	}
	return out, nil
}
