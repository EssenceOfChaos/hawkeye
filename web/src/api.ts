export interface User {
  id: string
  email: string
  email_verified_at: string | null
}

export interface Organization {
  id: string
  name: string
  role: 'owner' | 'member'
  /** The owner requires two-factor sign-in of everyone in it. */
  require_two_factor?: boolean
  /** When a member without two-factor sign-in is shut out of it; absent when they use it or it isn't required. */
  two_factor_grace_ends_at?: string
  /** Shut out now, until they set up two-factor sign-in. */
  two_factor_blocked?: boolean
}

/** A person's two-factor sign-in. */
export interface TwoFactorStatus {
  enabled: boolean
  enabled_at: string | null
  recovery_codes_left: number
}

export interface Plan {
  code: string
  name: string
  monthly_price_cents: number
  /** The price of a year paid at once; null when the plan is not sold yearly. */
  annual_price_cents?: number | null
  max_monitors: number
  minimum_check_interval_seconds: number
  history_retention_days: number
  /** Seats: the people (including the owner) who can belong to an organization on this plan. */
  max_team_members?: number
  maintenance_enabled?: boolean
  /** How many locations one monitor may be checked from on this plan (never more than the installation has). */
  max_regions?: number
  /** How many private locations (agents in the customer's own network) an organization may have on this plan (Pro 1, Agency 5). */
  max_private_locations?: number
  /** Checks a minute all monitors may make together, counting each location; null when the plan has no such limit (every plan today). */
  max_checks_per_minute?: number | null
  /** How many days each single check is listed; absent when it is as long as the plan's history. Uptime and charts always cover the history. */
  individual_results_days?: number
  /** How many domains HawkEye looks up the registration expiry of on this plan. */
  max_domains?: number
  /** How many public status pages an organization may have on this plan. */
  max_status_pages?: number
  /** A logo, accent color and website link on status pages (Pro and Agency). */
  status_page_branding?: boolean
  /** Hiding "Powered by HawkEye" on status pages (Agency). */
  status_page_white_label?: boolean
  /** Status pages served on the customer's own domain, one per page (Agency). 0 or absent: not included. */
  max_status_page_domains?: number
  /** Monthly PDF uptime reports (Pro and Agency). */
  reports_enabled?: boolean
  /** TCP port monitors (Pro and Agency). */
  tcp_enabled?: boolean
  /** Sending HawkEye's spans to the organization's OpenTelemetry endpoint (Pro and Agency). */
  otlp_export_enabled?: boolean
  /** The organization's own name and logo on those reports (Agency). */
  branded_reports_enabled?: boolean
  /** API keys may change data (Pro and Agency). Reading through the API is on every plan. */
  api_write_enabled?: boolean
  /** AI-drafted incident updates, once the owner turns them on (Pro and Agency). */
  ai_drafts_enabled?: boolean
  /** AI incident analyses a calendar month (UTC), once the owner turns them on. */
  max_ai_analyses?: number
  /** Multi-step API checks the plan allows (each also counts as a monitor), and steps in each. */
  max_workflows?: number
  max_workflow_steps?: number
  /** Private view-only links for clients, one per tag (Pro 3, Agency 50). */
  max_client_links?: number
}

/** Where HawkEye sends its spans (OTLP/HTTP). Header values are write-only: the server says only that one is saved. */
export interface OTLPExportSetting {
  endpoint: string
  headers: { name: string; set: boolean }[]
  enabled: boolean
  last_success_at: string | null
  last_error: string | null
  last_error_at: string | null
}

/** GET /otlp-export: whether the plan includes the export, and the setting (null when none is saved). */
export interface OTLPExportState {
  included: boolean
  setting: OTLPExportSetting | null
}

/** What the endpoint answered a test span. */
export interface OTLPTestOutcome {
  ok: boolean
  status: number
  message?: string
}

/** An API key as listed. The token itself is only ever in the response that creates the key. */
export interface ApiKey {
  id: string
  name: string
  scope: 'read' | 'write' | 'deploy'
  /** The first characters of the token, so people can tell keys apart. */
  prefix: string
  owner_email: string
  /** Made by the person viewing the page. */
  mine: boolean
  created_at: string
  last_used_at: string | null
  /** Null when the owner chose no expiry. */
  expires_at: string | null
  expired: boolean
}

/** What the Reports page edits: the name and logo printed on PDF reports, and the monthly email switch. */
export interface Branding {
  display_name: string
  has_logo: boolean
  logo_width: number
  logo_height: number
  monthly_report_email: boolean
}

export interface BrandingView {
  branding: Branding
  /** The plan includes PDF reports. */
  can_report: boolean
  /** The plan lets reports carry the organization's own name and logo. */
  can_brand: boolean
}

/** A person who belongs to an organization. */
export interface Member {
  user_id: string
  email: string
  role: 'owner' | 'member'
  created_at: string
}

/** An invitation that has been sent and not yet accepted. */
export interface Invitation {
  id: string
  email: string
  created_at: string
  expires_at: string
}

/** A milestone worth sharing (GET /milestones/next; docs/plan-share-milestones.md). `detail` has `percent` and `checks` for uptime, and
 * `incident_id` and `seconds` for the first resolved incident. */
export interface Milestone {
  id: string
  kind: 'first_monitor' | 'days_30' | 'days_100' | 'uptime' | 'first_incident_resolved' | (string & {})
  reached_at: string
  detail: Record<string, unknown>
}

export interface Usage {
  plan: Plan
  monitors_used: number
  monitor_limit: number
  over_limit: boolean
  next_plan: Plan | null
  /** Checks the running monitors make a minute together, counting each location, and the account's limit (null: none). */
  checks_per_minute?: number
  checks_per_minute_limit?: number | null
}

export type MonitorStatus = 'unknown' | 'up' | 'down'

export const HTTP_METHODS = ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'] as const
export type HttpMethod = (typeof HTTP_METHODS)[number]

/** Methods that may send a request body. */
export const BODY_METHODS: readonly HttpMethod[] = ['POST', 'PUT', 'PATCH', 'DELETE']

/**
 * Methods that change state on the target. The request is repeated on every check, so the server requires a verified email address and a
 * slower interval for them (monitors.MinWriteIntervalSeconds = 300 s), or a minute once the person says the request is safe to repeat
 * (repeat_safe, monitors.MinRepeatSafeIntervalSeconds = 60 s).
 */
export const WRITE_METHODS: readonly HttpMethod[] = BODY_METHODS
export const WRITE_MIN_MINUTES = 5
export const REPEAT_SAFE_MIN_MINUTES = 1

export interface RequestHeader {
  name: string
  value: string
}

export type AuthType = 'none' | 'basic' | 'bearer' | 'header'

/** A monitor's authentication as the API returns it: the secret itself is never sent back. */
export interface MonitorAuth {
  type: AuthType
  username?: string
  header_name?: string
  secret_set: boolean
}

/** Sets authentication. Omit `secret` (or leave it empty) to keep the stored one when the type is unchanged. */
export interface MonitorAuthInput {
  type: AuthType
  username?: string
  header_name?: string
  secret?: string
}

export type JsonOperator =
  | 'equals'
  | 'not_equals'
  | 'contains'
  | 'exists'
  | 'not_exists'
  // Number comparisons: the value must be a number.
  | 'greater_than'
  | 'greater_or_equal'
  | 'less_than'
  | 'less_or_equal'

export interface Assertion {
  type: 'body_contains' | 'body_not_contains' | 'json_path'
  path?: string
  operator?: JsonOperator
  value?: string
  /** body_contains and body_not_contains only: match whatever the capital letters. Left out means exact. */
  ignore_case?: boolean
}

/** A website or API that HawkEye checks, a heartbeat (a cron job or scheduled task that pings HawkEye each time it runs), or a DNS record HawkEye looks up. */
export type MonitorType = 'http' | 'heartbeat' | 'dns' | 'workflow' | 'tcp'

/** A port a TCP monitor may check (GET /tcp-ports), grouped for the form. warning is shown when the port is chosen. */
export interface TcpPort {
  port: number
  label: string
  group: string
  warning?: string
}

/** What a TCP monitor checks: url is the host, this is the port. paused_for_plan: not checked until the plan includes TCP monitors again. */
export interface TcpCheck {
  port: number
  label: string
  paused_for_plan: boolean
}

export type DnsRecordType = 'A' | 'AAAA' | 'MX' | 'NS' | 'TXT'

export const DNS_RECORD_TYPES: DnsRecordType[] = ['A', 'AAAA', 'MX', 'NS', 'TXT']

/** What HawkEye has learned of a monitor's usual response times. Values are for the current UTC hour; the arrays hold 24 (index = UTC hour). */
export interface UsualResponse {
  status: 'learning' | 'ready'
  p50_ms: number | null
  p90_ms: number | null
  limit_ms: number | null
  /** While learning: about how many days until it can alert. */
  learning_days_left?: number
  p50_by_hour?: number[]
  p90_by_hour?: number[]
}

/** A saved GraphQL request (docs/plan-graphql.md). operation is what the server worked out: a query only reads, a mutation writes. */
export interface GraphQLInfo {
  query: string
  variables: Record<string, unknown> | null
  operation_name: string | null
  operation: 'query' | 'mutation'
}

/** A GraphQL request as sent, in place of body. variables may be sent as typed (a string) when it isn't valid JSON, so the server can say why. */
export interface GraphQLInput {
  query: string
  variables?: Record<string, unknown> | string | null
  operation_name?: string
}

export interface Monitor {
  id: string
  /**
   * Fixed when the monitor is created. For a heartbeat, url and the request fields are unused and check_interval_seconds is the expected time between pings.
   * For a DNS monitor, url is the host name looked up and the request fields are unused.
   */
  type: MonitorType
  name: string
  url: string
  method: HttpMethod
  /** The one exact status accepted, when the list is just that; kept for older clients. */
  expected_status_code: number | null
  /** Accepted statuses: exact codes such as "401" and classes such as "2xx". Empty: any status below 400. */
  expected_status_codes: string[]
  headers: RequestHeader[]
  /** Null for a GraphQL request: see graphql. */
  body: string | null
  body_format?: 'text' | 'graphql'
  graphql?: GraphQLInfo | null
  auth: MonitorAuth
  assertions: Assertion[]
  check_interval_seconds: number
  effective_check_interval_seconds: number
  timeout_seconds: number
  enabled: boolean
  current_status: MonitorStatus
  /** A maintenance window covers this monitor right now: checks run but raise no alerts. */
  in_maintenance: boolean
  /** When its maintenance ends (the latest end of the windows covering it now); null when it isn't in maintenance. */
  maintenance_until?: string | null
  /** A window covering only this monitor is active, so DELETE /monitors/:id/maintenance would end it early. */
  maintenance_endable?: boolean
  /** When its stats were last reset: uptime, charts, reports and public pages count from it. Null: from the start. */
  stats_since?: string | null
  /** Where it is checked from; empty means the primary location only (or, with private_location_ids, none of HawkEye's regions). */
  regions: string[]
  /** The organization's private locations it runs from instead of HawkEye's regions; empty when it runs from regions. */
  private_location_ids?: string[]
  /** Every private location it runs from is offline, so it isn't being checked. */
  locations_offline?: boolean
  last_checked_at: string | null
  /** The HTTPS certificate as last seen by a check; null until the first one (and for http:// monitors). */
  ssl: SSLInfo | null
  /** Slow-response alerts: alert when successful checks stay above this many ms for `slow_checks` checks in a row; null means off. */
  slow_threshold_ms: number | null
  slow_checks: number
  /** The other slow-response mode: alert when responses stay well above what is usual for this monitor at that hour (never with a threshold). */
  slow_usual?: boolean
  /** What is usual for this monitor (website, TCP and multi-step monitors; in GET /monitors/{id} only). */
  usual_response?: UsualResponse
  /** Set while responses are confirmed slow (a slowdown is open). */
  slow_since: string | null
  /** While a slowdown is open: what got slower, compared with the past week; null when it can't be said. */
  slow_cause?: string | null
  /** Each check sends a W3C traceparent header with a new trace ID (website, API and multi-step monitors; off by default). */
  trace_context?: boolean
  /** A link to a check's trace in your tracing tool, with {trace_id} where the ID goes; null for none. */
  trace_url?: string | null
  /** Keep the first 4 KB of a failed response with the incident, encrypted, shown in the app only. Off by default. */
  capture_failure_body?: boolean
  /**
   * After a first failure, check again from the same location 15 seconds later before alerting. `auto` does so only when every request is
   * read-only (GET, HEAD, OPTIONS; DNS lookups), `always` whatever the methods, `off` never. Not used by heartbeats.
   */
  recheck?: RecheckSetting
  /** Its request changes data and is safe to repeat every minute, so it may run faster than every 5 minutes. */
  repeat_safe?: boolean
  /** The public uptime badge's token (/badge/<token>.svg); null while the badge is off. */
  badge_token: string | null
  /** Sorted by name. */
  tags: Tag[]
  /** Announce an outage only once it has lasted this many minutes (0: as soon as it is confirmed). */
  alert_delay_minutes: number
  /** Alerts for this monitor are held during this daily window and sent when it ends; null for none. */
  quiet_hours: QuietHours | null
  /**
   * When it keeps going down and coming back (3 outages within an hour), one "flapping" alert instead of an alert per outage and recovery; it is
   * still alerted at once if it stays down. On by default.
   */
  flap_suppression?: boolean
  /** Set while it is flapping: its outage and recovery alerts are held back. */
  flapping_since?: string | null
  /** Set for heartbeat monitors only. */
  heartbeat: HeartbeatInfo | null
  /** Set for DNS monitors only. */
  dns?: DnsCheck | null
  /** Set for TCP port monitors only. url is the host. */
  tcp?: TcpCheck | null
  /** Set for multi-step API checks only: their steps and the names of their secrets. url is the first step's address. */
  workflow?: WorkflowInfo | null
}

/** Where a workflow step reads a value to save for later steps. */
export type ExtractFrom = 'json_path' | 'header' | 'cookie'

/** Saves a value from a step's response under a name later steps use as {{name}}. */
export interface Extraction {
  name: string
  from: ExtractFrom
  path: string
}

/** One step of a multi-step API check, as stored (never its secret). */
export interface WorkflowStep {
  name: string
  method: HttpMethod
  url: string
  headers: RequestHeader[]
  /** Null for a GraphQL request: see graphql. */
  body: string | null
  body_format?: 'text' | 'graphql'
  graphql?: GraphQLInfo | null
  auth: MonitorAuth
  /** The one exact status accepted, when the list is just that; kept for older clients. */
  expected_status_code: number | null
  /** Accepted statuses: exact codes such as "401" and classes such as "2xx". Empty: any status below 400. */
  expected_status_codes: string[]
  assertions: Assertion[]
  extractions: Extraction[]
  timeout_seconds: number
}

export interface WorkflowInfo {
  steps: WorkflowStep[]
  /** The secrets' names; values are never returned. */
  secrets: { name: string; set: boolean }[]
  cookies: boolean
}

/** What one step of a run did. Never response content or saved values. */
export interface StepOutcome {
  name: string
  success: boolean
  status_code: number | null
  response_time_ms: number | null
  /** Where this step's time went. */
  timings?: Timings | null
  error_category?: string
  error_summary?: string
}

/** A step's response in a test run: secrets and saved values replaced with "[hidden]". Shown once, never stored. */
export interface StepResponse {
  body: string
  truncated: boolean
  binary: boolean
  /** One per check of the step, in order. */
  checks: { passed: boolean; message: string | null }[]
}

/** What POST /monitors/test-workflow answers: the run, and each step's response (null for a step that got none; steps that didn't run have none). */
export interface WorkflowTest {
  result: WorkflowRun
  responses: (StepResponse | null)[]
}

/** A test run of an unsaved workflow (POST /monitors/test-workflow). */
export interface WorkflowRun {
  success: boolean
  status_code: number | null
  response_time_ms: number | null
  error_category: string | null
  error_summary: string | null
  steps: StepOutcome[]
}

/** A test request of an unsaved website or API monitor (POST /monitors/test-request). The response is shown once and never stored. */
export interface RequestTest {
  result: {
    success: boolean
    status_code: number | null
    response_time_ms: number | null
    error_category: string | null
    error_summary: string | null
    content_type: string | null
    final_url: string | null
    timings: Timings | null
  }
  /** Null when no response arrived (the address didn't resolve, the connection failed, ...). */
  response: { body: string; truncated: boolean; binary: boolean } | null
  /** One per check sent, in order. Empty when no response arrived. */
  checks: { passed: boolean; message: string | null }[]
}

/** What a DNS monitor looks up. */
export interface DnsCheck {
  record_type: DnsRecordType
  /** What an answer must match; null means any answer will do. */
  expected: string | null
  /** Alert when the record's answers change (on by default). */
  change_alerts?: boolean
  /** A/AAAA: alert on any change, not only on an address outside the 7-day pool. */
  change_strict?: boolean
  /** Set while a change is open: detected, not yet accepted or changed back. */
  changed_since?: string | null
}

/** A change of a DNS monitor's record (GET /monitors/:id/dns-changes). */
export interface DnsChange {
  id: string
  record_type: DnsRecordType
  before: string[]
  after: string[]
  /** "mail.example.com → mx.other.net", or "1 answer added". */
  summary: string
  detected_at: string
  status: 'open' | 'accepted' | 'reverted'
  closed_at: string | null
  /** Who marked it as intended. */
  accepted_by: string | null
}

/** A heartbeat monitor's ping address and timing. */
export interface HeartbeatInfo {
  /** The job requests /ping/<ping_token> each time it runs. */
  ping_token: string
  /** Extra time allowed after the expected time before a ping counts as missed. */
  grace_seconds: number
  last_ping_at: string | null
  /** When HawkEye will call the job missed: the next expected run plus the grace time. Null until the first ping. */
  due_by: string | null
  /** A cron expression read in timezone, or null when a ping is expected every check_interval_seconds. */
  schedule: string | null
  /** The schedule's IANA time zone; null is UTC. */
  timezone: string | null
  /** The run the next ping is expected for (due_by without the grace time). Null until the first ping, and while a run is in progress. */
  next_expected_at: string | null
  /** How long a run started with /start may take; null means the grace time. */
  max_run_seconds: number | null
  /** When the current run started (/start), or null when none is in progress (due_by is then when it must finish). */
  running_since: string | null
}

/** What a cron schedule means, from POST /monitors/heartbeat-schedule/preview. */
export interface SchedulePreview {
  /** The next 5 runs, RFC 3339 in the schedule's time zone. */
  next_runs: string[]
  shortest_gap_seconds: number
  timezone: string
}

/** One request a job made to its ping address. */
export interface HeartbeatPing {
  id: number
  received_at: string
  kind: 'start' | 'success' | 'fail'
  /** A finish after a start: how long the run took. */
  run_ms: number | null
  exit_status: number | null
  method: string
  source_ip: string
  user_agent: string | null
  /** The start of what the job sent (at most 1,000 characters). */
  body: string | null
  /** Received while the monitor was paused: logged but not counted. */
  ignored: boolean
}

/** The full ping address for a heartbeat token, on this site's own origin. */
export function pingURL(token: string): string {
  return `${window.location.origin}/ping/${token}`
}

/** A daily window in local time ("HH:MM"); an end earlier than the start crosses midnight. */
export interface QuietHours {
  start: string
  end: string
  /** An IANA time zone such as America/New_York. */
  timezone: string
}

/** Groups monitors, for example by client or project. */
export interface Tag {
  id: string
  name: string
  /** #rrggbb, or null for the default look. */
  color: string | null
}

export interface TagSummary extends Tag {
  monitor_count: number
  /** Client view-only links that show this tag; deleting the tag ends them. */
  client_links?: number
}

/** The server's limits (monitors.MaxTagsPerMonitor, MaxTagNameChars, MaxBulkMonitors). */
export const MAX_TAGS_PER_MONITOR = 10
export const MAX_TAG_NAME = 40

export type BulkAction = 'pause' | 'resume' | 'delete' | 'set_interval' | 'add_tags' | 'remove_tags' | 'set_alert_timing'

export interface SSLInfo {
  expires_at: string
  checked_at: string
  /** Whole days left; negative once expired. */
  days_remaining: number
  status: 'valid' | 'expiring' | 'expired'
}

export interface CertificateAlert {
  monitor_id: string
  monitor_name: string
  expires_at: string
  days_remaining: number
  status: 'expiring' | 'expired'
}

export interface DomainAlert {
  domain_id: string
  name: string
  expires_at: string
  days_remaining: number
  status: 'expiring' | 'expired'
}

/** A domain whose registration expiry HawkEye tracks. */
export interface TrackedDomain {
  id: string
  name: string
  /** Added by hand; otherwise derived from the organization's monitors. */
  manual: boolean
  monitor_count: number
  /** False for domains beyond the plan's limit: listed, but not looked up. */
  tracked: boolean
  /** pending: not looked up yet. unavailable: the registry gives no expiry date. */
  status: 'pending' | 'unavailable' | 'valid' | 'expiring' | 'expired'
  expires_at: string | null
  /** Whole days left; negative once expired. */
  days_remaining: number | null
  source: 'rdap' | 'whois' | null
  unavailable_reason: string | null
  checked_at: string | null
  /** Set while the latest lookups are failing; the last known date is still shown. */
  lookup_error: string | null
  created_at: string
}

export interface MaintenanceWindow {
  id: string
  name: string
  starts_at: string
  duration_minutes: number
  repeat: 'none' | 'daily' | 'weekly'
  all_monitors: boolean
  monitor_ids: string[]
  status: 'active' | 'upcoming' | 'ended'
  next_start: string | null
  /** When a one-off window was ended early (from a monitor's menu); null when it ran, or runs, its full length. */
  ended_at?: string | null
  created_at: string
}

export interface StatusPageConfig {
  id: string
  slug: string
  title: string
  description: string
  published: boolean
  monitors: { monitor_id: string; display_name: string }[]
  /** Branding: '' means the standard look. Kept after a downgrade, but only shown while the plan includes it. */
  accent_color: string
  website_url: string
  hide_powered_by: boolean
  /** Read-only: the logo is uploaded separately; the version changes whenever it does. */
  has_logo: boolean
  logo_version: number
  /** Read-only: the page's custom domain (Agency) and its state; '' when none. Set through /status-pages/:id/domain. */
  custom_domain?: string
  custom_domain_state?: StatusPageDomainState | ''
  /** While the domain is served, /status/<slug> sends visitors there. Left out of a save, the stored value is kept. */
  redirect_to_domain?: boolean
}

/** pending: records not seen yet (not served); active: served; failing: a record went wrong (still served for 7 days); disabled: not served. */
export type StatusPageDomainState = 'pending' | 'active' | 'failing' | 'disabled'

/** A status page's custom domain (GET /status-pages/:id/domain). */
export interface StatusPageDomain {
  id: string
  page_id: string
  hostname: string
  state: StatusPageDomainState
  /** The DNS records the owner adds: a CNAME to HawkEye and a TXT record proving control of the name. */
  records: { type: 'CNAME' | 'TXT'; name: string; value: string }[]
  /** What is wrong, in plain words; '' when nothing is. */
  last_error: string
  last_checked_at: string | null
  next_check_at: string | null
  verified_at: string | null
  failing_since: string | null
  created_at: string
}

/** A client view-only link as the agency sees it (GET /client-links). The address itself is only in the create and replace answers. */
export interface ClientLink {
  id: string
  name: string
  tag_id: string
  tag_name: string
  /** How many monitors carry the tag now. */
  monitors: number
  /** The first characters of the address's token, to tell links apart. */
  token_hint: string
  show_causes: boolean
  show_reports: boolean
  expires_at: string | null
  created_by: string | null
  created_at: string
  replaced_at: string | null
  last_viewed_at: string | null
}

/** A client view-only link's public page (GET /public/client?token=…): one client's monitors, with no addresses or error text. */
export interface ClientLinkPage {
  name: string
  /** Who monitors it: the agency's report branding name, or its organization's name. */
  organization: string
  /** The agency's logo (branded plans); the page adds the token. */
  logo_url?: string
  powered_by: boolean
  overall: 'operational' | 'partial_outage' | 'major_outage' | 'maintenance'
  monitors: {
    id: string
    name: string
    kind: 'website' | 'heartbeat' | 'dns' | 'tcp' | 'workflow'
    state: 'up' | 'down' | 'maintenance' | 'paused' | 'unknown'
    /** Uptime for "24h", "7d", "30d" and "90d", only for periods the plan keeps; null with too few checks. */
    uptime: Record<string, number | null>
    /** 30-day average time of successful checks: response, lookup or run time by kind. */
    avg_ms: number | null
    days: { date: string; uptime_percent: number | null; status: 'ok' | 'degraded' | 'down' | 'none' }[]
  }[]
  incidents: {
    monitor_id: string
    monitor: string
    started_at: string
    resolved_at: string | null
    /** The kind of failure in fixed words, when the agency shares it. */
    cause?: string
    updates: { status: string; message: string; posted_at: string }[]
  }[]
  history_days: number
  /** Months ("2026-11") with a report for each monitor, newest first; empty when none are offered. */
  reports: string[]
  generated_at: string
}

/** Every domain endpoint's answer: the domain (null when none), the name CNAME records point at, and the plan's limit (0: not included). */
export interface StatusPageDomainView {
  domain: StatusPageDomain | null
  target: string
  max: number
}

export interface PublicStatus {
  /** The page's look as far as the plan allows it; absent fields mean the standard HawkEye look. */
  branding?: { logo_url?: string; accent_color?: string; website_url?: string; powered_by: boolean }
  title: string
  description: string
  overall: 'operational' | 'partial_outage' | 'major_outage' | 'maintenance'
  monitors: {
    name: string
    state: 'up' | 'down' | 'maintenance' | 'unknown'
    uptime_percent: number | null
    days: { date: string; uptime_percent: number | null; status: 'ok' | 'degraded' | 'down' | 'none' }[]
  }[]
  /** Updates are plain text, newest first, without who posted them. */
  incidents: { monitor: string; started_at: string; resolved_at: string | null; updates?: { status: string; message: string; posted_at: string }[] }[]
  history_days: number
  generated_at: string
  /** The page's own domain while it is served there (https://status.example.com), and whether /status/<slug> should send visitors there. */
  custom_domain_url?: string
  redirect_to_domain?: boolean
  /** On a customer's own domain only: HawkEye's address, for "Powered by HawkEye". */
  home_url?: string
}

/** A one-time link that connects a Telegram chat through HawkEye's bot (POST /notification-settings/telegram-link). */
export interface TelegramLink {
  bot: string // the bot's @name, without the @
  code: string // for a channel: post "/connect <code>" there
  chat_url: string
  group_url: string
  channel_url: string
  expires_at: string
}

export interface NotificationSetting {
  id: string
  user_id: string | null
  channel: 'email' | 'webhook' | 'slack' | 'discord' | 'teams' | 'telegram' | 'pagerduty' | 'ntfy'
  destination: string // the address; for webhook and chat URLs a masked host such as hooks.slack.com/…; for Telegram "chat <id>"; for PagerDuty "US service, key ending abcd"; for ntfy "ntfy.sh topic ending a91f"
  enabled: boolean
  verified: boolean
  /** Which monitors it gets alerts for: every monitor, or only those carrying one of tag_ids. */
  monitor_scope: 'all' | 'tags'
  tag_ids: string[]
  created_at: string
}

/** Monitors that no destination is routed to, and whether their alerts can fall back to the team's own email addresses. */
export interface AlertCoverage {
  uncovered_monitors: { id: string; name: string }[]
  fallback_available: boolean
}

export interface Incident {
  id: string
  monitor_id: string
  monitor_name: string
  started_at: string
  resolved_at: string | null
  status: 'open' | 'resolved'
  cause_category: string | null
  summary: string | null
  duration_seconds: number
  /** How many updates the team has posted on it. */
  update_count?: number
  /** The monitor was flapping when this outage began. */
  flapping?: boolean
  /** So no outage or recovery alert was sent for it (one "flapping" alert covered it). */
  alerts_paused?: boolean
  /** It has a failure snapshot: what HawkEye saw when the outage was confirmed (GET /incidents/:id/snapshot). */
  has_snapshot?: boolean
  /** An AI analysis was asked for, written or tried (GET /incidents/:id/analysis). */
  has_analysis?: boolean
  /** 'plan': closed because the plan no longer includes TCP monitors (shown in the app only, never on status pages). */
  stopped_reason?: 'plan' | null
  /** How many of the organization's other outages share a cause with it and started within 30 minutes (GET /incidents/:id/related). */
  related_count?: number
  /** It was over before its monitor's stats were last reset: the monitor's page, status pages and client links leave it out. */
  before_stats_reset?: boolean
}

/** Related outages that share one cause key with an incident (GET /incidents/:id/related), strongest first. */
export interface RelatedOutageGroup {
  /** Such as "ip:203.0.113.7". */
  key: string
  kind: 'server' | 'network' | 'domain' | 'provider_answer' | 'provider' | 'failure'
  /** What they have in common, for people: "On the same server (203.0.113.7)". */
  shared: string
  incidents: { id: string; monitor_id: string; monitor_name: string; started_at: string; resolved_at: string | null; status: 'open' | 'resolved' }[]
}

/** An incident's AI analysis: the likely cause, written by a model from the failure snapshot. It may be wrong. */
export interface IncidentAnalysis {
  /** pending or running (not written yet), done, declined, failed, over_limit (the month's analyses were used up) or off. */
  status: 'pending' | 'running' | 'done' | 'declined' | 'failed' | 'over_limit' | 'off'
  category: string | null
  likely_cause: string | null
  evidence: string[]
  next_step: string | null
  confidence: 'low' | 'medium' | 'high' | null
  model: string | null
  requested_at: string
  finished_at: string | null
  /** The caller's own vote on this run, or null (absent from older servers). */
  my_vote?: AnalysisVote | null
}

/** One member's answer to "Was this helpful?" about one analysis run. reason and note are only for helpful: false, and optional. */
export interface AnalysisVote {
  helpful: boolean
  reason?: 'wrong_cause' | 'too_vague' | 'nothing_new' | 'other' | null
  note?: string | null
  at: string
}

/** What a check saw of a response (no body). Headers come from a fixed allowlist, so cookies and credentials are never among them. */
export interface ResponseFacts {
  /** 0 when no response arrived (a timeout, a refused connection). */
  status_code?: number
  final_url?: string
  content_type?: string
  /** -1 when unknown. */
  size_bytes: number
  size_at_least?: boolean
  headers?: { name: string; value: string }[]
  server_addr?: string
  cert_expires_at?: string
  cert_issuer?: string
  timings?: Timings
}

export interface SnapshotChange {
  /** status, server_addr, final_url, content_type, certificate, header, size or timing */
  field: string
  /** The header's name, or the timing phase (dns, connect, tls, wait). */
  name?: string
  before: string
  after: string
}

export interface LocationState {
  region: string
  name: string
  status: 'up' | 'down' | 'unknown'
  error?: string
  checked_at: string
}

/** What HawkEye saw when an incident's outage was confirmed. The body excerpt is fetched on its own (GET /incidents/:id/snapshot/body). */
export interface FailureSnapshot {
  checked_at: string
  region: string
  facts: ResponseFacts
  step_index: number | null
  step_name: string | null
  changes: SnapshotChange[]
  locations: LocationState[]
  has_body_excerpt: boolean
  body_excerpt_cleared_at: string | null
  /** The monitor kept failed responses when this outage was confirmed. */
  body_requested?: boolean
  /** With nothing kept: the response wasn't text. */
  body_binary?: boolean
  /** The trace ID the confirming check sent (trace context on), and the monitor's trace link to it. */
  trace_id?: string | null
  trace_url?: string | null
}

export type IncidentUpdateStatus = 'investigating' | 'identified' | 'monitoring' | 'resolved'

export interface IncidentUpdate {
  id: string
  incident_id: string
  status: IncidentUpdateStatus
  message: string
  /** Who posted it; for the team only, and null once that account is gone. */
  author_email: string | null
  created_at: string
}

/** A published status page that shows an incident's updates. */
export interface StatusPageRef {
  title: string
  slug: string
}

export type BillingInterval = 'month' | 'year'

export interface BillingSubscription {
  billing_enabled: boolean
  /** Plans can also be bought for a year at a time. */
  annual_billing_enabled?: boolean
  /** How the current paid plan is billed; null while not paying. */
  billing_interval?: BillingInterval | null
  plan: Plan
  status: 'active' | 'trialing' | 'past_due' | 'canceled' | 'incomplete'
  paid_access: boolean
  cancel_at_period_end: boolean
  current_period_end: string | null
  can_manage: boolean
  has_subscription: boolean
  /** Identifies the paid period to OpenAI Ads, so the pixel and the server's report count one purchase; null while not paying. */
  purchase_event_id?: string | null
}

export interface RangeInfo {
  from: string
  to: string
  preset: string
  clamped_to_retention: boolean
  retention_days: number
}

export interface Uptime {
  from: string
  to: string
  clamped_to_retention: boolean
  total_checks: number
  successful_checks: number
  failed_checks: number
  uptime_percent: number | null
  insufficient_data: boolean
  min_checks: number
  avg_response_ms: number | null
  /** Where the average successful check's time went (website and API checks); null when none was measured. */
  avg_timings?: AvgTimings | null
  method: 'check_based'
}

/** A check's time split into phases, each summed over every connection it made (one per redirect). */
export interface Timings {
  dns_ms: number
  connect_ms: number
  tls_ms: number
  /** Server wait: from sending the request to the first byte of the response. */
  wait_ms: number
  redirects: number
}

export interface AvgTimings {
  dns_ms: number
  connect_ms: number
  tls_ms: number
  wait_ms: number
  /** The rest of the average response time; null unless every check in the range was measured. */
  other_ms: number | null
  checks: number
}

export interface SeriesPoint {
  t: string
  avg_ms: number | null
  max_ms: number | null
  checks: number
  failed: number
}

export interface RegionInfo {
  code: string
  name: string
  /** Two-letter country code, for the flag beside the name; absent when not configured. */
  country?: string
}

export interface RegionStatus {
  region: string
  name: string
  country?: string
  status: 'unknown' | 'up' | 'down'
  last_checked_at: string | null
  last_error: string | null
  /** One of the organization's private locations (name is its name). */
  private?: boolean
  /** That private location's agent isn't calling in, so nothing is checked from there. */
  offline?: boolean
  /** That private location's agent has never called in yet. */
  waiting?: boolean
  /** That private location's agent is older than HawkEye supports, so nothing is checked from there until it is updated. */
  update_needed?: boolean
}

/** An agent the organization runs inside its own network (the Private locations page). */
export interface PrivateLocation {
  id: string
  name: string
  created_at: string
  last_seen_at: string | null
  agent_version: string
  agent_hostname: string
  agent_address: string
  capabilities: string[]
  offline_since: string | null
  /** Its agent called in within the last 90 seconds. Neither online nor offline_since: its agent has never called in. */
  online: boolean
  /** Beyond the plan's number of locations (after a downgrade), so nothing runs from it. */
  over_plan: boolean
  /** Set while its agent is older than HawkEye supports: HawkEye refuses it, so nothing runs from it until it is updated. */
  update_needed_since: string | null
  /** With update_needed_since: the oldest agent version HawkEye supports. */
  min_agent_version?: string
  monitors: { id: string; name: string }[]
}

/** A private location's agent key. Only its prefix is ever shown after it is created. */
export interface AgentKey {
  id: string
  prefix: string
  created_at: string
  /** Null: it never expires (the default). */
  expires_at: string | null
  last_used_at: string | null
  expired: boolean
}

export interface CheckResult {
  id: number
  checked_at: string
  success: boolean
  http_status_code: number | null
  response_time_ms: number | null
  error_category: string | null
  error_summary: string | null
  region: string
  /** An immediate re-check after a failure or a recovery: it decides the monitor's health, but isn't counted in uptime. */
  recheck?: boolean
  /** Where the check's time went; null for other monitor types and older results. */
  timings?: Timings | null
  /** Multi-step API checks: what each step that ran did. */
  steps?: StepOutcome[] | null
  /** The trace ID the check sent in its traceparent header, when the monitor has trace context on. */
  trace_id?: string | null
  /** The monitor's trace link with that ID filled in; null without both. */
  trace_url?: string | null
}

export interface DashboardSummary {
  monitors: { total: number; up: number; down: number; pending: number; paused: number }
  open_incidents: number
  uptime: Uptime
  certificates: CertificateAlert[]
  certificates_tracked: number
  domains?: DomainAlert[]
  domains_tracked?: number
  generated_at: string
}

export interface MonitorInput {
  name: string
  url: string
  method: HttpMethod
  /** Accepted statuses: exact codes such as "401" and classes such as "2xx". Null: any status below 400. */
  expected_status_codes?: string[] | null
  /** One accepted status; send expected_status_codes instead. */
  expected_status_code?: number | null
  check_interval_seconds?: number
  headers?: RequestHeader[]
  body?: string | null
  /** A GraphQL request in place of body (POST only); sending body instead makes it text again. */
  graphql?: GraphQLInput
  auth?: MonitorAuthInput
  assertions?: Assertion[]
  regions?: string[]
  private_location_ids?: string[]
  slow_threshold_ms?: number | null
  slow_checks?: number
  slow_usual?: boolean
  trace_context?: boolean
  /** With {trace_id} where the ID goes; null or "" removes it. */
  trace_url?: string | null
  /** Keep the first 4 KB of a failed response with the incident, encrypted, shown in the app only. Off by default. */
  capture_failure_body?: boolean
  recheck?: RecheckSetting
  /** Its request changes data and is safe to repeat every minute, so it may run faster than every 5 minutes. */
  repeat_safe?: boolean
  /** Replaces the monitor's tags. */
  tag_ids?: string[]
  alert_delay_minutes?: number
  quiet_hours?: QuietHours | null
  flap_suppression?: boolean
}

/** One step as sent when saving or testing a multi-step API check. auth.secret left out keeps the step's stored secret (by position). */
export interface WorkflowStepInput {
  name: string
  method: HttpMethod
  url: string
  headers: RequestHeader[]
  body: string | null
  graphql?: GraphQLInput
  auth: MonitorAuthInput
  /** Accepted statuses: exact codes such as "401" and classes such as "2xx". Null: any status below 400. */
  expected_status_codes?: string[] | null
  /** One accepted status; send expected_status_codes instead. */
  expected_status_code?: number | null
  assertions: Assertion[]
  extractions: Extraction[]
  timeout_seconds: number
}

/** Creates or edits a multi-step API check. secrets: a value sets one, null removes it, names left out are kept. */
export interface WorkflowInput {
  type?: 'workflow' // only when creating
  name: string
  steps: WorkflowStepInput[]
  secrets?: Record<string, string | null>
  cookies: boolean
  check_interval_seconds?: number
  regions?: string[]
  private_location_ids?: string[]
  tag_ids?: string[]
  alert_delay_minutes?: number
  quiet_hours?: QuietHours | null
  flap_suppression?: boolean
  capture_failure_body?: boolean
  recheck?: RecheckSetting
  /** Its request changes data and is safe to repeat every minute, so it may run faster than every 5 minutes. */
  repeat_safe?: boolean
  /** One trace per run: every step sends the run's trace ID with its own span ID. */
  trace_context?: boolean
  trace_url?: string | null
}

/** Creates or edits a heartbeat monitor: a ping every check_interval_seconds, or on a cron schedule (which then sets the interval). */
export interface HeartbeatInput {
  type?: 'heartbeat' // only when creating
  name: string
  check_interval_seconds?: number
  /** A cron expression; null (on edit) goes back to the period. */
  schedule?: string | null
  /** The schedule's IANA time zone; null is UTC. */
  timezone?: string | null
  /** How long a run started with /start may take; null (on edit) goes back to the grace time. */
  max_run_seconds?: number | null
  grace_seconds: number
  tag_ids?: string[]
  alert_delay_minutes?: number
  quiet_hours?: QuietHours | null
  flap_suppression?: boolean
}

/** Creates or edits a DNS monitor. url is the host name to look up. */
/** Creates or edits a TCP port monitor. url is the host (a pasted host:port is split by the form). */
export interface TcpInput {
  type?: 'tcp' // only when creating
  name: string
  url: string
  tcp_port: number
  check_interval_seconds?: number
  regions?: string[]
  private_location_ids?: string[]
  tag_ids?: string[]
  alert_delay_minutes?: number
  quiet_hours?: QuietHours | null
  recheck?: RecheckSetting
  flap_suppression?: boolean
  slow_threshold_ms?: number | null
  slow_checks?: number
}

export interface DnsInput {
  type?: 'dns' // only when creating
  name: string
  url: string
  dns_record_type: DnsRecordType
  dns_expected: string | null
  dns_change_alerts?: boolean
  dns_change_strict?: boolean
  check_interval_seconds?: number
  regions?: string[]
  private_location_ids?: string[]
  tag_ids?: string[]
  alert_delay_minutes?: number
  quiet_hours?: QuietHours | null
  flap_suppression?: boolean
  recheck?: RecheckSetting
}

/** A deploy a CI pipeline reported (POST /deploys): a short quiet period for some monitors, and the check that followed. */
export interface Deploy {
  id: string
  tag: string | null
  all_monitors: boolean
  monitors: number
  note: string | null
  started_at: string
  /** When alerts came back on (or will). */
  ends_at: string
  active: boolean
  /** The last check after the deploy passed or failed; null if none ran. */
  verified: boolean | null
  started_by_key: string | null
  finished_at: string | null
}

/** See Monitor.recheck. */
export type RecheckSetting = 'auto' | 'always' | 'off'

/** An error response from the API, using the common `{error: {code, message, details}}` envelope. */
export class ApiError extends Error {
  status: number
  code: string
  details: Record<string, unknown>

  constructor(status: number, code: string, message: string, details: Record<string, unknown> = {}) {
    super(message)
    this.status = status
    this.code = code
    this.details = details
  }

  /** Field-level validation messages, if any. */
  get fields(): Record<string, string> {
    const f = this.details.fields
    return f && typeof f === 'object' ? (f as Record<string, string>) : {}
  }
}

/** What the free SSL checker (POST /tools/ssl-check) reports about a host's certificate. */
export interface SslReport {
  host: string
  checked_at: string
  /** valid, expiring (30 days or fewer), expired, or invalid (not expired, but browsers would warn: wrong name, untrusted, not yet valid). */
  status: 'valid' | 'expiring' | 'expired' | 'invalid'
  /** Whole days left; negative once expired. */
  days_remaining: number
  trusted: boolean
  hostname_match: boolean
  /** The protocol and cipher, when the handshake completed; absent for a certificate that does not verify. */
  tls_version?: string
  cipher_suite?: string
  problems: { code: string; severity: 'error' | 'warning'; message: string }[]
  certificate: {
    subject_name: string
    subject_org?: string
    issuer_name: string
    issuer_org?: string
    not_before: string
    not_after: string
    dns_names: string[]
    dns_names_truncated?: boolean
    serial_number: string
    signature_algorithm: string
    key_algorithm: string
    key_bits?: number
    sha256_fingerprint: string
  }
  chain: { subject_name: string; issuer_name: string; not_after: string }[]
}

/** What the free website status checker (POST /tools/site-check) reports about a site's home page. */
export interface SiteReport {
  host: string
  /** The address that was requested (always the home page, whatever the visitor typed after the domain). */
  url: string
  checked_at: string
  /** up: answered with a success or redirect. error_response: answered with a 4xx (reachable, but this request was refused or not found). down: no usable answer, or a 5xx. */
  verdict: 'up' | 'error_response' | 'down'
  reason: 'ok' | 'http_4xx' | 'http_5xx' | 'dns' | 'connect' | 'tls' | 'timeout' | 'redirect' | 'other'
  status_code?: number
  response_time_ms?: number
  /** From Google's time-to-first-byte guidance: fast up to 0.8 s, slow above 1.8 s. Present when a response arrived. */
  speed?: 'fast' | 'moderate' | 'slow'
  /** Where redirects ended, when that is not the address requested. */
  final_url?: string
  /** Why https failed, when the visitor typed no scheme and the answer comes from plain http. */
  https_error?: SiteReport['reason']
}

/** One DNS record from the free DNS lookup: its value as text and its TTL in seconds. */
export interface DnsRecord {
  value: string
  ttl: number
  /** An A or AAAA record whose address is not a public internet address (for example 10.0.0.5). */
  private?: boolean
}

/** What the free DNS lookup (POST /tools/dns-lookup) found for one name, from a public resolver. */
export interface DnsReport {
  host: string
  checked_at: string
  /** The public resolvers that answered, in the order they were asked (Cloudflare, then Google Public DNS). */
  resolvers: string[]
  /** The resolver validated the answers with DNSSEC. */
  dnssec: boolean
  /** One section per record type, always in this order: A, AAAA, CNAME, MX, NS, TXT, SOA, CAA. */
  sections: { type: string; records: DnsRecord[]; more?: number; failed?: boolean }[]
}

/** What the free domain expiry checker (POST /tools/domain-check) read from a domain's registry. Never contact details. */
export interface DomainReport {
  /** The registered domain (example.co.uk). */
  domain: string
  /** What was asked about, when it was a name under the domain (www.example.co.uk). */
  host?: string
  checked_at: string
  source: 'rdap' | 'whois'
  /** expiring: 30 days or fewer left. unknown: the registry publishes no expiry date. */
  status: 'valid' | 'expiring' | 'expired' | 'unknown'
  expires_at?: string
  days_remaining?: number
  created_at?: string
  updated_at?: string
  registrar?: string
  /** Registry status codes as RDAP writes them, for example "client transfer prohibited". */
  registry_status: string[]
  nameservers: string[]
  dnssec?: boolean
}

/** One verdict of the security headers checker (POST /tools/header-check). */
export interface HeaderFinding {
  id: 'hsts' | 'csp' | 'content_type_options' | 'frame' | 'referrer_policy' | 'permissions_policy' | 'https_redirect' | 'coop' | 'server_info'
    | 'xss_protection' | 'cookies'
  /** The header (or headers) it is about. */
  header: string
  result: 'pass' | 'warn' | 'fail' | 'info'
  /** What the site sent, shortened. */
  value?: string
  detail: string
  /** One of the six headers the grade is made from. */
  graded: boolean
}

export interface HeaderReport {
  host: string
  /** What was requested: always the home page. */
  url: string
  /** Where redirects ended, when somewhere else (without its query). */
  final_url?: string
  status_code: number
  /** The headers came over https. */
  https: boolean
  /** Why https failed, when the answer came over plain http instead. */
  https_error?: 'connect' | 'tls'
  checked_at: string
  grade: 'A+' | 'A' | 'B' | 'C' | 'D' | 'F'
  findings: HeaderFinding[]
  /** Names and flags of the cookies the page sets; their values are never returned. */
  cookies?: { name: string; secure: boolean; http_only: boolean; same_site?: string }[]
  /** Every response header, Set-Cookie values hidden. */
  headers: { name: string; value: string }[]
}

/** The verdict on one email record, from POST /tools/email-check. `unknown` means it couldn't be looked up, never that it is missing. */
export interface EmailFinding {
  id: 'dmarc' | 'spf'
  result: 'pass' | 'warn' | 'fail' | 'unknown'
  code: 'ok' | 'missing' | 'unavailable' | 'invalid' | 'monitor_only' | 'no_reports' | 'partial' | 'subdomains_open' | 'multiple' | 'allow_all' | 'neutral' | 'no_all'
  /** The record, shortened. */
  value?: string
}

/** Whether a domain can be faked in email (POST /tools/email-check), for the website security report. */
export interface EmailReport {
  /** The registered domain (example.co.uk) whose records were read. */
  domain: string
  /** What was asked about, when it was a name under the domain. */
  host?: string
  checked_at: string
  /** Always two: dmarc, then spf. */
  findings: EmailFinding[]
}

const UNSAFE = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])

/**
 * The organization every request acts for, when it is not the caller's first one. Without the header the server uses the oldest organization, which is
 * a person's own; this is how someone who has joined a team looks at the team's monitors instead. Set by the auth provider.
 */
let activeOrganization: string | null = null
export function setApiOrganization(id: string | null): void {
  activeOrganization = id
}

/** Fired when the server says the organization being acted for is gone (the person was removed from it), so the app can pick another. */
export const ORGANIZATION_LOST_EVENT = 'hawkeye:organization-lost'

function csrfCookie(): string | undefined {
  return document.cookie
    .split('; ')
    .find((c) => c.startsWith('csrf_token='))
    ?.slice('csrf_token='.length)
}

/** The CSRF cookie fetch in flight, shared by requests sent together (the website audit sends five at once). */
let csrfPriming: Promise<unknown> | null = null

async function request<T>(method: string, path: string, body: BodyInit | undefined, contentType?: string): Promise<T> {
  const headers: Record<string, string> = {}
  if (contentType) headers['Content-Type'] = contentType
  if (activeOrganization) headers['X-Organization-ID'] = activeOrganization
  if (UNSAFE.has(method)) {
    if (!csrfCookie()) {
      csrfPriming ??= fetch('/api/v1/auth/me', { credentials: 'same-origin' }).finally(() => { csrfPriming = null })
      await csrfPriming
    }
    const token = csrfCookie()
    if (token) headers['X-CSRF-Token'] = decodeURIComponent(token)
  }
  const res = await fetch(`/api/v1${path}`, { method, headers, credentials: 'same-origin', body })
  if (res.status === 204) return undefined as T
  let data: any = null
  try {
    data = await res.json()
  } catch {
    // non-JSON body; handled below
  }
  if (!res.ok) {
    const e = data?.error
    if (activeOrganization && res.status === 404 && e?.message === 'Organization not found.') window.dispatchEvent(new Event(ORGANIZATION_LOST_EVENT))
    throw new ApiError(res.status, e?.code ?? 'UNKNOWN', e?.message ?? 'Something went wrong.', e?.details)
  }
  return data as T
}

/** Calls the JSON API. Unsafe methods echo the CSRF cookie in a header, fetching one first if needed. */
export function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  return request<T>(method, path, body === undefined ? undefined : JSON.stringify(body), body === undefined ? undefined : 'application/json')
}

/** Sends a chosen file as the request body itself (the logo upload), with the same CSRF handling and error format as `api`. */
export function apiUpload<T = unknown>(method: string, path: string, file: Blob): Promise<T> {
  return request<T>(method, path, file, file.type || 'application/octet-stream')
}

/** Asks the backend whether it and its dependencies are ready. Never throws. */
export async function fetchApiStatus(signal?: AbortSignal): Promise<'ok' | 'unavailable'> {
  try {
    const res = await fetch('/readyz', { signal })
    return res.ok ? 'ok' : 'unavailable'
  } catch {
    return 'unavailable'
  }
}

/** The staff page (GET /admin/overview; docs/plan-admin-and-ai-feedback.md). Never carries names, addresses or emails. */
export interface AdminTally { helpful: number; not_helpful: number }
export interface AdminMiss {
  at: string
  /** The first 8 characters of the organization's ID. */
  org: string
  category: string
  confidence: string
  likely_cause: string
  evidence: string[]
  next_step: string
  model: string
  reason: string
  note: string
  /** Exactly as sent to the model. */
  facts: unknown
}
/** A security notice about the private location agent, sent from the staff page (docs/plan-private-locations.md). */
export interface AgentAdvisory { id: string; title: string; fixed_version: string; created_at: string; recipients: number; sent: number; failed: number; finished_at: string | null }
/** An account's limit on checks a minute, on the staff page. plan_limit is null when its plan has none, and own_limit when it uses the plan's. */
/** One limit staff can raise for an account: `plan` is null when its plan has no such limit, `own` when the plan's applies. */
export interface AdminLimit { name: string; plan: number | null; own: number | null }
export interface AdminAccount { id: string; org: string; plan: string; monitors: number; checks_per_minute: number; limits: AdminLimit[] }
export interface WaitlistAnnouncement { announced_at: string; recipients: number; sent: number; failed: number; finished_at: string | null }
/** Shadow mode for "slower than usual" alerts (docs/plan-anomaly-baselines.md, step 3): over the last 30 days, or since it started. */
export interface AdminShadow {
  /** When shadow mode started; null before it has. */
  since: string | null
  days: number
  baselines: Record<string, number>
  /** Monitors with a ready or frozen baseline, which could alert. */
  monitors: number
  opened: number
  open: number
  lasted_half_hour: number
  with_outage: number
  new_normal: number
  /** The share of `monitors` at a rate under 2 a month; null before a day of shadow mode. */
  under_two_a_month: number | null
  top: { org: string; kind: string; count: number }[]
}
export interface AdminOverview {
  shadow: AdminShadow
  feedback: { last_30_days: AdminTally; all_time: AdminTally; by_category: Record<string, AdminTally>; by_confidence: Record<string, AdminTally>; misses: AdminMiss[] }
  glance: { organizations: number; paying_by_plan: Record<string, number>; monitors: Record<string, { active: number; paused: number }>; incidents_last_7_days: number; analyses_last_30_days: number }
  waitlist: { key: string; name: string; confirmed: number; pending: number; customers: number; announcement: WaitlistAnnouncement | null }[]
  imports: { last_30_days: AdminImportPeriod; last_90_days: AdminImportPeriod }
  agent_advisories: AgentAdvisory[]
  /** The accounts with a limit of their own. */
  account_limits: AdminAccount[]
}
export interface AdminImportPeriod {
  previewed: number
  applied: number
  /** runs is how often those items ran in a month, for the reasons that count it (browser checks). */
  reasons: { source: string; reason: string; imports: number; items: number; moved: number; left: number; runs: number }[]
}
