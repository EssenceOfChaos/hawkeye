import { Alert } from '../components/Alert'
import { useEffect, useState, type SubmitEvent, type SyntheticEvent } from 'react'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import {
  api,
  ApiError,
  BODY_METHODS,
  DNS_RECORD_TYPES,
  HTTP_METHODS,
  WRITE_METHODS,
  REPEAT_SAFE_MIN_MINUTES,
  WRITE_MIN_MINUTES,
  type Assertion,
  type AuthType,
  type DnsInput,
  type DnsRecordType,
  type HeartbeatInput,
  type HttpMethod,
  type JsonOperator,
  type Monitor,
  type MonitorInput,
  type MonitorType,
  type PrivateLocation,
  type RegionInfo,
  type RequestHeader,
  type QuietHours,
  type RecheckSetting,
  type RequestTest,
  type TagSummary,
  type TcpInput,
  type TcpPort,
  type WorkflowInput,
} from '../api'
import { LocationName } from '../components/Flag'
import { Field } from '../components/Field'
import { KeywordChecks, type Phrase } from '../components/KeywordChecks'
import { TagPicker } from '../components/Tags'
import { AlertTiming } from '../components/AlertTiming'
import { DurationField } from '../components/Heartbeat'
import { HeartbeatTiming, type TimingMode } from '../components/HeartbeatTiming'
import { browserZone } from '../heartbeatSchedule'
import { Toggle } from '../components/Toggle'
import { CurlImport } from '../components/CurlImport'
import { GraphQLFields } from '../components/GraphQLFields'
import { emptyGraphQL, graphqlBodyText, graphqlDraft, graphqlFromBody, graphqlInput, isMutation, MAX_CHECKS, withErrorsCheck, type BodyFormat, type GraphQLDraft } from '../graphqlOperation'
import { WorkflowEditor } from '../components/WorkflowEditor'
import { TestRequest, type SentTest } from '../components/TestRequest'
import { FormSection } from '../components/FormSection'
import { PageNotice, type Notice, type NoticeState } from '../components/PageNotice'
import { advancedSummary, alertsSummary, checksSummary, requestSummary } from '../monitorFormSummary'
import { requestIsSet, SECTION_IDS, sectionsForErrors, sectionsInUse, type SectionID } from '../monitorFormSections'
import { isNumberOperator, JSON_OPERATORS, needsValue } from '../jsonRules'
import { suggestName, type CurlRequest } from '../curl'
import { draftsFrom, newStep, secretsInput, stepsInput, usesWriteMethod, writeStepsKey, type SecretDraft, type StepDraft } from '../workflowDrafts'
import { checksAMinute, defaultTimeout, timeoutFor } from '../checkPace'
import { formatPeriod } from '../format'
import { statusCodesInput, statusCodesText } from '../statusCodes'

/** Where each submitted assertion came from, so a field error (assertions[i].…) can be shown on the right row. */
type Origin = { list: 'contains' | 'notContains' | 'json'; row: number }

/** A page-text check as the API takes it: ignore_case only when ticked, so an exact check is sent exactly as before. */
function textCheck(type: 'body_contains' | 'body_not_contains', p: Phrase): Assertion {
  return p.ignoreCase ? { type, value: p.text, ignore_case: true } : { type, value: p.text }
}

function limitMessage(e: ApiError): string {
  const next = e.details.next_plan as { name: string; max_monitors: number } | undefined
  return next ? `${e.message} ${next.name} includes ${next.max_monitors} monitors.` : e.message
}


/** A field error shown under a row of inputs that has no single label. */
function RowError({ id, children }: { id: string; children?: string }) {
  return children ? (
    <small id={id} className="error row-error">
      {children}
    </small>
  ) : null
}

/** What the expected value of each DNS record type looks like, and how it is compared with the answers. */
const DNS_EXPECTED: Record<DnsRecordType, { label: string; placeholder: string; hint: string }> = {
  A: { label: 'Expected IPv4 address (optional)', placeholder: '203.0.113.10', hint: 'One of the addresses must match exactly. Leave empty to accept any address.' },
  AAAA: { label: 'Expected IPv6 address (optional)', placeholder: '2001:db8::1', hint: 'One of the addresses must match exactly. Leave empty to accept any address.' },
  MX: { label: 'Expected mail server (optional)', placeholder: 'mail.example.com', hint: 'One of the mail servers must match exactly. Leave empty to accept any.' },
  NS: { label: 'Expected name server (optional)', placeholder: 'ns1.example.com', hint: 'One of the name servers must match exactly. Leave empty to accept any.' },
  TXT: { label: 'Expected text (optional)', placeholder: 'v=spf1 include:_spf.example.com', hint: 'One of the TXT records must contain this text, in the same upper and lower case. Leave empty to accept any.' },
}

/** The threshold offered when slow-response alerts are turned on. */
const DEFAULT_SLOW_MS = 2000

/** The slow-response alert: off, slower than what is usual for the monitor, or slower than a threshold. */
type SlowMode = 'off' | 'usual' | 'threshold'

export function MonitorFormPage() {
  const { monitorID } = useParams()
  const editing = Boolean(monitorID)
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const requested = params.get('type')
  // Which collapsed sections are open (docs/plan-monitor-form-redesign.md). Closed for a new monitor.
  const [openSections, setOpenSections] = useState<Record<string, boolean>>({})
  // The last save failed: its message is shown above the save button, where the person just clicked.
  const [saveFailed, setSaveFailed] = useState(false)
  const section = (id: string) => ({ open: Boolean(openSections[id]), onOpenChange: (open: boolean) => setOpenSections((o) => ({ ...o, [id]: open })) })
  // Sections open by themselves when something inside needs to be seen; the form never closes one.
  const openSectionsFor = (ids: SectionID[]) => { if (ids.length) setOpenSections((o) => ({ ...o, ...Object.fromEntries(ids.map((id) => [id, true])) })) }
  const { hash } = useLocation()
  const [kind, setKind] = useState<MonitorType>(requested === 'heartbeat' || requested === 'dns' || requested === 'workflow' || requested === 'tcp' ? requested : 'http')
  const [period, setPeriod] = useState(86400) // heartbeats: expected time between pings, in seconds
  const [grace, setGrace] = useState(3600)
  const [timing, setTiming] = useState<TimingMode>('every') // heartbeats: every period, or on a cron schedule
  const [schedule, setSchedule] = useState('')
  const [timezone, setTimezone] = useState(browserZone)
  const [maxRun, setMaxRun] = useState<number | null>(null) // heartbeats: how long a run started with /start may take; null: the grace time
  const [host, setHost] = useState('') // DNS monitors: the host name to look up
  const [recordType, setRecordType] = useState<DnsRecordType>('A')
  const [dnsExpected, setDnsExpected] = useState('')
  const [dnsChangeAlerts, setDnsChangeAlerts] = useState(true)
  const [dnsChangeStrict, setDnsChangeStrict] = useState(false)
  const [tcpPort, setTcpPort] = useState<number | ''>('') // TCP monitors: the port; the host is in host
  const [tcpPorts, setTcpPorts] = useState<TcpPort[]>([])
  const [tcpEnabled, setTcpEnabled] = useState(true) // the plan includes TCP monitors; corrected once /usage answers
  const [loaded, setLoaded] = useState(!editing)
  const [name, setName] = useState('')
  const [url, setUrl] = useState('https://')
  const [method, setMethod] = useState<HttpMethod>('GET')
  const [expected, setExpected] = useState('')
  const [intervalMin, setIntervalMin] = useState('')
  const [minAllowed, setMinAllowed] = useState(1)
  // Some plans check faster than every minute: a choice beside the minutes, since the minutes can't say it. 0 uses the minutes.
  const [minSeconds, setMinSeconds] = useState(60)
  const [fast, setFast] = useState(0)
  // What the monitor being edited was saved with: how long its checks wait, and how many it makes a minute (none while it's paused).
  const [was, setWas] = useState<{ timeout: number; interval: number; rate: number } | null>(null)
  // The account's checks a minute, on plans that limit them (docs/plan-fifteen-second-checks.md).
  const [pace, setPace] = useState<{ used: number; limit: number } | null>(null)
  const [headers, setHeaders] = useState<RequestHeader[]>([])
  const [body, setBody] = useState('')
  // A POST's body can be a GraphQL request instead (docs/plan-graphql.md); the text body is kept while GraphQL is chosen, and the other way round.
  const [bodyFormat, setBodyFormat] = useState<BodyFormat>('text')
  const [gql, setGql] = useState<GraphQLDraft>(emptyGraphQL)
  const [authType, setAuthType] = useState<AuthType>('none')
  const [authUsername, setAuthUsername] = useState('')
  const [authHeaderName, setAuthHeaderName] = useState('')
  const [authSecret, setAuthSecret] = useState('')
  // The auth type whose secret is already stored; leaving the secret empty keeps it.
  const [storedAuthType, setStoredAuthType] = useState<AuthType | null>(null)
  const [assertions, setAssertions] = useState<Assertion[]>([]) // JSON checks; text checks live in the two lists below
  const [contains, setContains] = useState<Phrase[]>([])
  const [notContains, setNotContains] = useState<Phrase[]>([])
  const [sent, setSent] = useState<Origin[]>([])
  const [allRegions, setAllRegions] = useState<RegionInfo[]>([])
  const [maxRegions, setMaxRegions] = useState(1)
  const [chosen, setChosen] = useState<string[]>([])
  // The organization's private locations (null until loaded, or when they can't be), and the ones this monitor runs from instead of regions.
  const [locations, setLocations] = useState<PrivateLocation[] | null>(null)
  const [maxPerMonitor, setMaxPerMonitor] = useState(5)
  const [privateIDs, setPrivateIDs] = useState<string[]>([])
  const [wasPrivate, setWasPrivate] = useState(false) // it ran from private locations when the form opened
  const hasLocations = locations !== null && locations.length > 0
  // The regions show when there is a choice to make: several regions, or a region instead of private locations.
  const showRegions = allRegions.length > 1 || (hasLocations && allRegions.length > 0)
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  const [slowMode, setSlowMode] = useState<SlowMode>('off')
  const [slowMs, setSlowMs] = useState(String(DEFAULT_SLOW_MS))
  const [slowChecks, setSlowChecks] = useState('3')
  // Choosing a slow-response mode brings its own default for checks in a row: 5 when slower than usual, 3 over a threshold.
  const chooseSlowMode = (m: SlowMode) => {
    if (m === slowMode) return
    setSlowMode(m)
    if (m !== 'off') setSlowChecks(m === 'usual' ? '5' : '3')
  }
  const [traceOn, setTraceOn] = useState(false)
  const [traceURL, setTraceURL] = useState('')
  const [recheck, setRecheck] = useState<RecheckSetting>('auto')
  // The request (requestKey) the person said is safe to repeat every minute, or null. Any other request that changes data needs its own yes.
  const [safeFor, setSafeFor] = useState<string | null>(null)
  const [flap, setFlap] = useState(true)
  const [captureBody, setCaptureBody] = useState(false)
  const [avgMs, setAvgMs] = useState<number | null>(null) // this monitor's average response over the last 24 hours, as a guide
  const [allTags, setAllTags] = useState<TagSummary[]>([])
  const [tagIDs, setTagIDs] = useState<string[]>([])
  const [alertDelay, setAlertDelay] = useState(0)
  const [quiet, setQuiet] = useState<QuietHours | null>(null)
  // Multi-step API checks.
  const [steps, setSteps] = useState<StepDraft[]>(() => [newStep(1)])
  const [secrets, setSecrets] = useState<SecretDraft[]>([])
  const [cookies, setCookies] = useState(false)
  const [maxSteps, setMaxSteps] = useState(3)

  useEffect(() => {
    api<{ usage: { plan: { minimum_check_interval_seconds: number; max_workflow_steps?: number; tcp_enabled?: boolean }; checks_per_minute?: number; checks_per_minute_limit?: number | null } }>('GET', '/usage')
      .then((r) => {
        setTcpEnabled(Boolean(r.usage.plan.tcp_enabled))
        setMinAllowed(Math.ceil(r.usage.plan.minimum_check_interval_seconds / 60))
        setMinSeconds(r.usage.plan.minimum_check_interval_seconds)
        if (r.usage.checks_per_minute_limit) setPace({ used: r.usage.checks_per_minute ?? 0, limit: r.usage.checks_per_minute_limit })
        if (r.usage.plan.max_workflow_steps) setMaxSteps(r.usage.plan.max_workflow_steps)
      })
      .catch(() => undefined)
    api<{ regions: RegionInfo[]; max_regions: number }>('GET', '/regions')
      .then((r) => {
        setAllRegions(r.regions ?? [])
        setMaxRegions(r.max_regions ?? 1)
      })
      .catch(() => undefined)
    api<{ locations: PrivateLocation[]; max_per_monitor: number }>('GET', '/private-locations')
      .then((r) => {
        setLocations(r.locations ?? [])
        setMaxPerMonitor(r.max_per_monitor ?? 5)
      })
      .catch(() => undefined)
    api<{ ports: TcpPort[] }>('GET', '/tcp-ports')
      .then((r) => setTcpPorts(r.ports ?? []))
      .catch(() => undefined)
    api<{ tags: TagSummary[] }>('GET', '/tags')
      .then((r) => setAllTags(r.tags ?? []))
      .catch(() => undefined)
    if (!monitorID) return
    api<{ monitor: Monitor }>('GET', `/monitors/${monitorID}`)
      .then(({ monitor: m }) => {
        setKind(m.type ?? 'http')
        if (m.heartbeat) {
          setPeriod(m.check_interval_seconds)
          setGrace(m.heartbeat.grace_seconds)
          setMaxRun(m.heartbeat.max_run_seconds)
          if (m.heartbeat.max_run_seconds != null) setOpenSections((o) => ({ ...o, advanced: true }))
          if (m.heartbeat.schedule) {
            setTiming('schedule')
            setSchedule(m.heartbeat.schedule)
            setTimezone(m.heartbeat.timezone ?? 'UTC')
          }
        }
        if (m.workflow) {
          const d = draftsFrom(m.workflow)
          setSteps(d.steps)
          setSecrets(d.secrets)
          setCookies(m.workflow.cookies)
        }
        if (m.tcp) {
          setHost(m.url)
          setTcpPort(m.tcp.port)
        }
        if (m.dns) {
          setHost(m.url)
          setRecordType(m.dns.record_type)
          setDnsExpected(m.dns.expected ?? '')
          setDnsChangeAlerts(m.dns.change_alerts ?? true)
          setDnsChangeStrict(Boolean(m.dns.change_strict))
        }
        setName(m.name)
        setUrl(m.url)
        setMethod(m.method)
        setExpected(statusCodesText(m))
        setFast(m.effective_check_interval_seconds < 60 ? m.effective_check_interval_seconds : 0)
        setWas({
          timeout: m.timeout_seconds, interval: m.effective_check_interval_seconds,
          rate: m.enabled ? checksAMinute(m.effective_check_interval_seconds, Math.max(1, m.private_location_ids?.length || (m.regions?.length ?? 0))) : 0,
        })
        setIntervalMin(String(Math.max(1, Math.round(m.effective_check_interval_seconds / 60))))
        setHeaders(m.headers ?? [])
        setBody(m.body ?? '')
        setBodyFormat(m.graphql ? 'graphql' : 'text')
        setGql(m.graphql ? graphqlDraft(m.graphql) : emptyGraphQL())
        if (m.auth) {
          setAuthType(m.auth.type)
          setAuthUsername(m.auth.username ?? '')
          setAuthHeaderName(m.auth.header_name ?? '')
          setStoredAuthType(m.auth.secret_set ? m.auth.type : null)
        }
        const all = m.assertions ?? []
        const phrase = (a: Assertion): Phrase => ({ text: a.value ?? '', ignoreCase: a.ignore_case === true })
        setContains(all.filter((a) => a.type === 'body_contains').map(phrase))
        setNotContains(all.filter((a) => a.type === 'body_not_contains').map(phrase))
        setAssertions(all.filter((a) => a.type === 'json_path'))
        setChosen(m.regions ?? [])
        setPrivateIDs(m.private_location_ids ?? [])
        setWasPrivate((m.private_location_ids ?? []).length > 0)
        setSlowMode(m.slow_usual ? 'usual' : m.slow_threshold_ms != null ? 'threshold' : 'off')
        if (m.slow_threshold_ms != null) setSlowMs(String(m.slow_threshold_ms))
        setSlowChecks(String(m.slow_checks ?? 3))
        setTraceOn(Boolean(m.trace_context))
        setTraceURL(m.trace_url ?? '')
        setRecheck(m.recheck ?? 'auto')
        if (m.repeat_safe) {
          setSafeFor(m.workflow ? writeStepsKey(draftsFrom(m.workflow).steps) : requestKey(m.method, m.url, m.graphql ? graphqlDraft(m.graphql) : m.body ?? ''))
        }
        setFlap(m.flap_suppression ?? true)
        setCaptureBody(Boolean(m.capture_failure_body))
        setTagIDs((m.tags ?? []).map((t) => t.id))
        setAlertDelay(m.alert_delay_minutes ?? 0)
        setQuiet(m.quiet_hours ?? null)
        // Editing: the sections where this monitor isn't on the defaults open, so nothing it uses is hidden.
        // Merged, not replaced: a section already opened (by #checks in the address) stays open if the monitor loads again.
        openSectionsFor(sectionsInUse(m))
        setLoaded(true)
      })
      .catch((e: ApiError) => setError(e))
    api<{ uptime: { avg_response_ms: number | null } }>('GET', `/monitors/${monitorID}/uptime?range=24h`)
      .then((r) => setAvgMs(r.uptime.avg_response_ms != null ? Math.round(r.uptime.avg_response_ms) : null))
      .catch(() => undefined)
  }, [monitorID])

  const bodyAllowed = BODY_METHODS.includes(method)
  const graphqlOn = method === 'POST' && bodyFormat === 'graphql'
  // POST, PUT, PATCH and DELETE change things on the target, and the request is repeated on every check. A GraphQL query only reads.
  const writeMethod = kind === 'workflow' ? usesWriteMethod(steps) : WRITE_METHODS.includes(method) && !(graphqlOn && !isMutation(gql))
  const writeKey = !writeMethod ? null : kind === 'workflow' ? writeStepsKey(steps) : requestKey(method, url, graphqlOn ? gql : body)
  const repeatSafe = writeKey !== null && safeFor === writeKey
  const writeMinutes = repeatSafe ? REPEAT_SAFE_MIN_MINUTES : WRITE_MIN_MINUTES
  const minIntervalMin = writeMethod ? Math.max(minAllowed, writeMinutes) : minAllowed
  // Offered only where the plan allows it: on Free, every check runs at most every 5 minutes.
  const repeatSafeChoice = writeMethod && minAllowed < WRITE_MIN_MINUTES ? { value: repeatSafe, onChange: (on: boolean) => setSafeFor(on ? writeKey : null), steps: kind === 'workflow' } : undefined
  const writeHint = (what: string) => `${what} run at most every ${minIntervalMin === 1 ? 'minute' : `${minIntervalMin} minutes`}. Leave empty for the default (${WRITE_MIN_MINUTES} minutes).`
  // Multi-step checks may take up to a minute, and checks that change data run at most every minute.
  const canFast = minSeconds < 60 && kind !== 'workflow' && !writeMethod
  // DNS records are looked up every 30 seconds at most, whatever the plan.
  const fastest = kind === 'dns' ? Math.max(minSeconds, FAST_SECONDS) : minSeconds
  const fastSeconds = canFast && fast ? Math.max(fast, fastest) : 0
  const intervalSeconds = () => (fastSeconds || (intervalMin === '' ? undefined : Number(intervalMin) * 60))
  const fastChoice = canFast ? { value: fastSeconds, fastest, onChange: setFast } : undefined
  /** Sets how often the monitor is checked, with the timeout that fits it. A new monitor's timeout is the server's to choose. */
  function applyInterval(p: { check_interval_seconds?: number; timeout_seconds?: number }) {
    const every = intervalSeconds()
    if (every === undefined) return
    p.check_interval_seconds = every
    const timeout = was && kind !== 'workflow' ? timeoutFor(was, every) : undefined
    if (timeout !== undefined) p.timeout_seconds = timeout
  }
  const assertionsAllowed = method !== 'HEAD'
  const keepsSecret = storedAuthType === authType

  // A failed save: the error shows above the save button (field errors also beside their fields, with their sections opened).
  function failed(err: unknown) {
    setError(err instanceof ApiError ? err : new ApiError(0, 'NETWORK', 'Could not reach the server. Try again.'))
    setSaveFailed(true)
  }

  // A successful save goes on to the next page with a notice for it: a warning when the monitor saved but isn't being checked.
  function saved(path: string, m: Monitor | undefined, created: boolean) {
    const n = m?.name ?? name
    const done = created ? `${n} was added` : `${n} has been updated`
    let notice: Notice = { tone: 'success', text: created ? `${n} has been added.` : `${n} has been updated successfully.` }
    if (m?.workflow?.secrets.some((x) => !x.set)) notice = { tone: 'warning', text: `${done}, but it’s paused until its secrets are entered.` }
    else if (m?.tcp?.paused_for_plan) notice = { tone: 'warning', text: `${done}, but TCP monitors need a paid plan, so it isn’t being checked.` }
    else if (m && !m.enabled) notice = { tone: 'warning', text: `${done}, but it’s paused, so it isn’t being checked.` }
    navigate(path, { state: { notice } satisfies NoticeState })
  }

  async function onSubmitHeartbeat() {
    const payload: HeartbeatInput = { name, grace_seconds: grace, max_run_seconds: maxRun, tag_ids: tagIDs, alert_delay_minutes: alertDelay, quiet_hours: quiet, flap_suppression: flap,
      // A schedule sets the interval itself; going back to a period clears it (and its time zone).
      ...(timing === 'schedule' ? { schedule: schedule.trim(), timezone } : { check_interval_seconds: period, ...(editing ? { schedule: null } : {}) }) }
    try {
      if (editing) {
        const r = await api<{ monitor: Monitor }>('PATCH', `/monitors/${monitorID}`, payload)
        saved(`/monitors/${monitorID}`, r?.monitor, false)
      } else {
        // The new monitor's page shows its ping address, which the job needs next.
        const r = await api<{ monitor: Monitor }>('POST', '/monitors', { ...payload, type: 'heartbeat' })
        saved(`/monitors/${r.monitor.id}`, r.monitor, true)
      }
    } catch (err) {
      failed(err)
    } finally {
      setBusy(false)
    }
  }

  /**
   * Where the monitor runs from: its private locations, or HawkEye's regions. Never both: sending the empty list of the other kind clears it,
   * so moving a monitor between them takes one save.
   */
  function applyLocations(p: { regions?: string[]; private_location_ids?: string[] }) {
    if (privateIDs.length > 0) {
      p.private_location_ids = privateIDs
      return
    }
    if (showRegions) p.regions = chosen
    if (hasLocations || wasPrivate) p.private_location_ids = []
  }

  async function onSubmitDns() {
    const payload: DnsInput = {
      name, url: host, dns_record_type: recordType, dns_expected: dnsExpected.trim() === '' ? null : dnsExpected,
      dns_change_alerts: dnsChangeAlerts, dns_change_strict: dnsChangeAlerts && (recordType === 'A' || recordType === 'AAAA') && dnsChangeStrict,
      tag_ids: tagIDs, alert_delay_minutes: alertDelay, quiet_hours: quiet, recheck, flap_suppression: flap,
    }
    applyLocations(payload)
    applyInterval(payload)
    try {
      const r = editing ? await api<{ monitor: Monitor }>('PATCH', `/monitors/${monitorID}`, payload)
        : await api<{ monitor: Monitor }>('POST', '/monitors', { ...payload, type: 'dns' })
      saved('/monitors', r?.monitor, !editing)
    } catch (err) {
      failed(err)
    } finally {
      setBusy(false)
    }
  }

  async function onSubmitTcp() {
    const payload: TcpInput = {
      name, url: host, tcp_port: Number(tcpPort), tag_ids: tagIDs, alert_delay_minutes: alertDelay, quiet_hours: quiet, recheck, flap_suppression: flap,
    }
    applyLocations(payload)
    applyInterval(payload)
    try {
      const r = editing ? await api<{ monitor: Monitor }>('PATCH', `/monitors/${monitorID}`, payload)
        : await api<{ monitor: Monitor }>('POST', '/monitors', { ...payload, type: 'tcp' })
      saved('/monitors', r?.monitor, !editing)
    } catch (err) {
      failed(err)
    } finally {
      setBusy(false)
    }
  }

  /**
   * A host:port (or tcp://host:port) fills both fields when the port is one HawkEye checks. It runs on paste and when the field is left,
   * never while typing, so typing db.example.com:1433 does not stop at 143.
   */
  function splitTcpHost(value: string): boolean {
    const m = /^(?:[a-z]+:\/\/)?([^\s/:[\]]+):(\d{1,5})\/?$/i.exec(value.trim())
    if (m && tcpPorts.some((p) => p.port === Number(m[2]))) {
      setHost(m[1])
      setTcpPort(Number(m[2]))
      return true
    }
    return false
  }

  async function onSubmitWorkflow() {
    const payload: WorkflowInput = {
      name, steps: stepsInput(steps), secrets: secretsInput(secrets), cookies, tag_ids: tagIDs, alert_delay_minutes: alertDelay, quiet_hours: quiet, recheck, flap_suppression: flap,
      repeat_safe: repeatSafe,
      capture_failure_body: captureBody, trace_context: traceOn, trace_url: traceURL.trim(),
    }
    applyLocations(payload)
    applyInterval(payload)
    try {
      if (editing) {
        const r = await api<{ monitor: Monitor }>('PATCH', `/monitors/${monitorID}`, payload)
        saved(`/monitors/${monitorID}`, r?.monitor, false)
      } else {
        const r = await api<{ monitor: Monitor }>('POST', '/monitors', { ...payload, type: 'workflow' })
        saved(`/monitors/${r.monitor.id}`, r.monitor, true)
      }
    } catch (err) {
      failed(err)
    } finally {
      setBusy(false)
    }
  }

  async function onSubmit(e: SubmitEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    setSaveFailed(false)
    if (kind === 'heartbeat') return onSubmitHeartbeat()
    if (kind === 'dns') return onSubmitDns()
    if (kind === 'tcp') return onSubmitTcp()
    if (kind === 'workflow') return onSubmitWorkflow()
    const payload: MonitorInput = {
      name,
      ...requestFields(),
      slow_threshold_ms: slowMode === 'threshold' ? Number(slowMs) : null,
      slow_usual: slowMode === 'usual',
      slow_checks: Number(slowChecks),
      trace_context: traceOn,
      trace_url: traceURL.trim(),
      recheck,
      repeat_safe: repeatSafe,
      tag_ids: tagIDs,
      alert_delay_minutes: alertDelay,
      quiet_hours: quiet,
      flap_suppression: flap,
      capture_failure_body: captureBody,
    }
    applyLocations(payload)
    applyInterval(payload)
    try {
      const r = editing ? await api<{ monitor: Monitor }>('PATCH', `/monitors/${monitorID}`, payload)
        : await api<{ monitor: Monitor }>('POST', '/monitors', payload)
      saved('/monitors', r?.monitor, !editing)
    } catch (err) {
      failed(err)
    } finally {
      setBusy(false)
    }
  }

  /**
   * The request and its checks as the form has them, shared by saving and by a test request. Text checks come first, then JSON checks; empty text
   * rows are dropped rather than refused. Records where each check came from, so field errors land on the right row.
   */
  function requestFields() {
    const checks: { assertion: Assertion; origin: Origin }[] = [
      ...contains.map((v, row) => ({ v, row })).filter((x) => x.v.text.trim() !== '')
        .map(({ v, row }) => ({ assertion: textCheck('body_contains', v), origin: { list: 'contains' as const, row } })),
      ...notContains.map((v, row) => ({ v, row })).filter((x) => x.v.text.trim() !== '')
        .map(({ v, row }) => ({ assertion: textCheck('body_not_contains', v), origin: { list: 'notContains' as const, row } })),
      ...assertions.map((a, row) => ({ assertion: a, origin: { list: 'json' as const, row } })),
    ]
    setSent(checks.map((c) => c.origin))
    const auth: MonitorInput['auth'] = { type: authType }
    if (authType === 'basic') auth.username = authUsername
    if (authType === 'header') auth.header_name = authHeaderName
    if (authType !== 'none' && authSecret !== '') auth.secret = authSecret
    return {
      url,
      method,
      expected_status_codes: statusCodesInput(expected),
      headers: headers.filter((h) => h.name.trim() !== '' || h.value !== ''),
      body: !graphqlOn && bodyAllowed && body !== '' ? body : null,
      graphql: graphqlOn ? graphqlInput(gql) : undefined,
      auth,
      assertions: assertionsAllowed ? checks.map((c) => c.assertion) : [],
    }
  }

  // Sends the form's request once without saving it. Field errors are shown on the form, like saving's; the response stays in TestRequest.
  async function runTest(): Promise<SentTest> {
    setError(null)
    const fields = requestFields()
    try {
      const result = await api<RequestTest>('POST', '/monitors/test-request', { ...fields, monitor_id: editing ? monitorID : undefined })
      return { result, rules: fields.assertions }
    } catch (e) {
      if (e instanceof ApiError && Object.keys(e.fields ?? {}).length > 0) setError(e)
      throw e
    }
  }

  // A field error inside a closed section opens it (after saving, or after a test request).
  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- opening sections follows the error the server just returned
    if (error?.fields) openSectionsFor(sectionsForErrors(error.fields))
  }, [error]) // eslint-disable-line react-hooks/exhaustive-deps

  // A link such as /monitors/:id/edit#checks opens that section and scrolls to it, once the form is shown.
  useEffect(() => {
    const id = hash.replace('#', '') as SectionID
    if (!loaded || !SECTION_IDS.includes(id)) return
    // oxlint-disable-next-line react/set-state-in-effect -- the section to open comes from the address, once the form has loaded
    openSectionsFor([id])
    requestAnimationFrame(() => document.getElementById(id)?.scrollIntoView?.({ block: 'start' }))
  }, [hash, loaded]) // eslint-disable-line react-hooks/exhaustive-deps

  // A pasted cURL command replaces the request (address, method, headers, body and credentials); the name is filled in only when empty.
  function importCurl(r: CurlRequest) {
    setUrl(r.url)
    setMethod(r.method)
    // A GraphQL request pasted from a browser's network tab or a GraphQL client becomes one here, so a query is checked as a read.
    const g = r.method === 'POST' ? graphqlFromBody(r.body) : null
    setBodyFormat(g ? 'graphql' : 'text')
    setGql(g ?? emptyGraphQL())
    if (g) setAssertions((as) => withErrorsCheck(as, contains.length + notContains.length))
    setHeaders(r.headers)
    setBody(g ? '' : r.body)
    setAuthType(r.auth.type)
    setAuthUsername(r.auth.username ?? '')
    setAuthHeaderName(r.auth.headerName ?? '')
    setAuthSecret(r.auth.secret ?? '')
    if (name.trim() === '') setName(suggestName(r))
    if (requestIsSet({ method: r.method, headers: r.headers, body: r.body, auth: r.auth })) openSectionsFor(['request'])
  }

  // A browser can't show a field inside a closed section, so when it blocks the submit because such a field is invalid, the section opens and the
  // browser's message is shown again, now that the field is visible.
  function openInvalid(e: SyntheticEvent<HTMLFormElement>) {
    const field = e.target as HTMLElement
    const details = field.closest<HTMLDetailsElement>('details.form-section')
    if (!details || details.open) return
    details.open = true // FormSection's onToggle records it in openSections
    requestAnimationFrame(() => (field as HTMLInputElement).reportValidity?.())
  }

  // Switching to GraphQL fills it from a GraphQL body already typed, and adds the check for errors in the response; switching back keeps what was
  // typed as the JSON body it is sent as.
  function chooseFormat(next: BodyFormat) {
    if (next === bodyFormat) return
    if (next === 'graphql') {
      const g = graphqlFromBody(body)
      if (g) setGql(g)
      setAssertions((as) => withErrorsCheck(as, contains.length + notContains.length))
    } else if (body.trim() === '') {
      setBody(graphqlBodyText(gql))
    }
    setBodyFormat(next)
  }

  // GraphQL is sent with POST: choosing another method turns it back into a text body.
  function chooseMethod(next: HttpMethod) {
    if (next !== 'POST' && bodyFormat === 'graphql') {
      if (body.trim() === '') setBody(graphqlBodyText(gql))
      setBodyFormat('text')
    }
    setMethod(next)
  }

  const setHeader = (i: number, patch: Partial<RequestHeader>) =>
    setHeaders((hs) => hs.map((h, j) => (j === i ? { ...h, ...patch } : h)))
  const setAssertion = (i: number, patch: Partial<Assertion>) =>
    setAssertions((as) => as.map((a, j) => (j === i ? { ...a, ...patch } : a)))

  const f = error?.fields ?? {}
  // Website, API and multi-step monitors: an opt-in, because it keeps text the monitored site wrote.
  const failureBodyField = (
    <fieldset className="group">
      <legend>Failure details</legend>
      <div className="field">
        <Toggle checked={captureBody} onToggle={setCaptureBody}>Keep the start of failed responses</Toggle>
        <small className="hint">
          Every outage already records the status, a short list of headers, the timings and what changed since the last good check. With this on,
          HawkEye also keeps the first 4 KB of the failed response, encrypted, so you can read the error page on the incident. Passwords, tokens and
          header values this monitor sends are hidden in it. It is never put in alerts, and it is deleted 30 days after the incident ends.
        </small>
        {f.capture_failure_body && <small className="error">{f.capture_failure_body}</small>}
      </div>
    </fieldset>
  )

  // Website, API and multi-step monitors. A multi-step check is one trace per run, each step its own span.
  const tracingField = (
    <fieldset className="group">
      <legend>Tracing</legend>
      <div className="field">
        <Toggle checked={traceOn} onToggle={setTraceOn}>Send a trace context header with each check</Toggle>
        <small className="hint">
          For sites that use distributed tracing (OpenTelemetry, Jaeger, Datadog, Honeycomb, Grafana and others).{' '}
          {kind === 'workflow'
            ? <>Each run sends a W3C <code>traceparent</code> header with a new trace ID, the same for every step, so the whole run appears as one trace in your tracing tool.</>
            : <>Each check sends a W3C <code>traceparent</code> header with a new trace ID, so the request appears in your tracing tool.</>}{' '}
          The check history and outage alerts show the ID. Leave it off if you don’t use tracing.
        </small>
        {f.trace_context && <small className="error">{f.trace_context}</small>}
      </div>
      {traceOn && (
        <Field label="Trace link (optional)" type="url" value={traceURL} onChange={(e) => setTraceURL(e.target.value)} maxLength={500}
          placeholder="https://jaeger.example.com/trace/{trace_id}" error={f.trace_url}
          hint={<>Where your tracing tool shows a trace, with <code>{'{trace_id}'}</code> where the ID goes. The check history and outage alerts then
            link straight to the trace. HawkEye never opens this address itself.</>} />
      )}
    </fieldset>
  )

  const totalChecks = contains.length + notContains.length + assertions.length
  // A field error for one submitted check, found through where that check came from.
  const errorAt = (list: Origin['list'], row: number): string | undefined => {
    const i = sent.findIndex((o) => o.list === list && o.row === row)
    if (i < 0) return undefined
    return f[`assertions[${i}].type`] ?? f[`assertions[${i}].path`] ?? f[`assertions[${i}].operator`] ?? f[`assertions[${i}].value`]
  }
  const rowErrors = (list: Origin['list'], n: number) => Object.fromEntries(Array.from({ length: n }, (_, row) => [row, errorAt(list, row)]))
  const generic = error && !Object.keys(f).length
  const secretLabel = authType === 'basic' ? 'Password' : authType === 'bearer' ? 'Token' : 'Header value'
  // Nothing chosen means the first location, which is shown ticked: it counts against the plan's limit like a chosen one. A monitor that
  // runs from private locations has none.
  const ticked = privateIDs.length > 0 ? 0 : chosen.length === 0 ? 1 : chosen.length
  const saveError = saveFailed && error && (
    <Alert>
      {generic
        ? error.code === 'PLAN_LIMIT_REACHED' ? limitMessage(error) : error.message
        : `${editing ? 'Your changes weren’t saved.' : 'The monitor wasn’t added.'} Fix the highlighted fields above.`}
    </Alert>
  )
  // A monitor runs from its private locations, or the locations ticked. The default interval is a minute, 5 for a request that changes data.
  const ownPace = checksAMinute(intervalSeconds() ?? (writeMethod ? WRITE_MIN_MINUTES * 60 : Math.max(60, minSeconds)), privateIDs.length || ticked)
  // A paused monitor makes none until it is resumed, which is when its checks are counted.
  const paceLine = pace && was?.rate !== 0 && <PaceLine own={ownPace} all={pace.used - (was?.rate ?? 0) + ownPace} limit={pace.limit} />
  const regionPicker = (showRegions || hasLocations) && (
    <fieldset className="group location-picker">
      <legend>Check from</legend>
      {hasLocations && <p className="location-group">HawkEye’s locations</p>}
      {allRegions.map((r, i) => {
        const on = privateIDs.length === 0 && (chosen.includes(r.code) || (chosen.length === 0 && i === 0))
        return (
          <label key={r.code}>
            <input type="checkbox" checked={on} disabled={!on && ticked >= maxRegions}
              onChange={(e) => {
                // Leaving everything unticked would mean "primary", so the list always starts from what is shown.
                const current = privateIDs.length > 0 ? [] : chosen.length === 0 ? [allRegions[0].code] : chosen
                setPrivateIDs([])
                setChosen(e.target.checked ? [...current, r.code] : current.filter((c) => c !== r.code))
              }} /> <LocationName name={r.name} country={r.country} />
          </label>
        )
      })}
      {f.regions && <small className="error">{f.regions}</small>}
      {allRegions.length > 1 && (
        <small className="hint">
          {maxRegions > 1
            ? `Your plan can check each monitor from up to ${maxRegions} locations. A monitor counts as offline only when most of its locations agree, so a problem at one location never raises an alert.`
            : 'Checking from several locations is available on paid plans. A monitor counts as offline only when most of its locations agree.'}
        </small>
      )}
      {hasLocations && (
        <>
          <p className="location-group">Your private locations</p>
          {locations.map((l) => {
            const on = privateIDs.includes(l.id)
            const state = l.over_plan ? 'beyond your plan' : l.online ? null : l.last_seen_at ? 'offline' : 'waiting for its agent'
            return (
              <label key={l.id}>
                <input type="checkbox" checked={on} disabled={!on && (l.over_plan || privateIDs.length >= maxPerMonitor)}
                  onChange={(e) => {
                    setChosen([])
                    setPrivateIDs(e.target.checked ? [...privateIDs, l.id] : privateIDs.filter((id) => id !== l.id))
                  }} /> {l.name}{state && <span className="hint"> ({state})</span>}
              </label>
            )
          })}
          {f.private_location_ids && <small className="error">{f.private_location_ids}</small>}
          <small className="hint">
            A monitor runs from HawkEye’s locations or from your private locations, not both, so choosing one clears the other. From a private
            location it can check private addresses and internal names. <Link to="/private-locations">Manage private locations</Link>
          </small>
        </>
      )}
    </fieldset>
  )
  return (
    <section className="card narrow">
      <h1>{editing ? 'Edit monitor' : kind === 'heartbeat' ? 'Monitor a cron job or scheduled task' : kind === 'dns' ? 'Monitor a DNS record' : kind === 'tcp' ? 'Monitor a TCP port'
        : kind === 'workflow' ? 'Add a multi-step API check' : 'Add a website or API to monitor'}</h1>
      <PageNotice />
      {!editing && (
        <fieldset className="field monitor-kind">
          <legend>What do you want to monitor?</legend>
          <div className="segmented">
            {KINDS.map((k) => (
              <label key={k.value} className={kind === k.value ? 'on' : undefined}>
                <input type="radio" name="kind" checked={kind === k.value} onChange={() => setKind(k.value)} /> {k.label}
              </label>
            ))}
          </div>
          <small className="hint">{KINDS.find((k) => k.value === kind)?.hint}</small>
        </fieldset>
      )}
      {!loaded && !error && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading…</p>}
      {generic && !saveFailed && (
        <Alert>{error.code === 'PLAN_LIMIT_REACHED' ? limitMessage(error) : error.message}</Alert>
      )}
      {loaded && kind === 'heartbeat' && (
        <form onSubmit={onSubmit} onInvalidCapture={openInvalid}>
          <Field label="Name" required maxLength={100} value={name} placeholder="Nightly database backup" onChange={(e) => setName(e.target.value)} error={f.name} />
          <HeartbeatTiming mode={timing} onMode={setTiming} period={period} onPeriod={setPeriod} schedule={schedule} onSchedule={setSchedule}
            timezone={timezone} onTimezone={setTimezone} errors={f} />
          <DurationField id="grace" label="Grace time" seconds={grace} onChange={setGrace} error={f.grace_seconds}
            hint="How late a ping may be before it counts as missed: allow for the job's usual run time and a little more (1 minute to 7 days)." />
          <TagPicker tags={allTags} selected={tagIDs} onChange={setTagIDs} error={f.tag_ids}
            onCreated={(t) => setAllTags((ts) => [...ts, t].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase())))} />
          <FormSection id="alerts" title="Alerts" {...section('alerts')}
            summary={alertsSummary({ delay: alertDelay, quiet, flap })}>
            <AlertTiming delay={alertDelay} onDelay={setAlertDelay} quiet={quiet} onQuiet={setQuiet} errors={f} flap={{ value: flap, onChange: setFlap }} />
          </FormSection>
          <FormSection id="advanced" title="Advanced" {...section('advanced')}
            summary={maxRun == null ? 'A started run may take up to the grace time' : `A started run may take up to ${formatPeriod(maxRun)}`}>
            <Toggle checked={maxRun != null} onToggle={(on) => setMaxRun(on ? Math.max(grace, 3600) : null)}>Set how long a run may take</Toggle>
            {maxRun != null && (
              <DurationField id="max-run" label="Alert if a run takes longer than" seconds={maxRun} onChange={setMaxRun} error={f.max_run_seconds}
                hint="Counted from the job’s /start ping, so it only applies to jobs that send one (1 minute to 7 days)." />
            )}
            {maxRun == null && <p className="hint">Jobs that ping <code>/start</code> when they begin must finish within the grace time unless you set a limit here.</p>}
          </FormSection>
          {saveError}
          <div className="row">
            <button type="submit" disabled={busy}>{editing ? 'Save changes' : 'Create and show the ping address'}</button>
            <Link to={editing ? `/monitors/${monitorID}` : '/monitors'}>Cancel</Link>
          </div>
        </form>
      )}
      {loaded && kind === 'tcp' && !editing && !tcpEnabled && (
        <p>
          TCP port monitors are included in the Pro and Agency plans. <Link to="/billing">See plans</Link>
        </p>
      )}
      {loaded && kind === 'tcp' && (editing || tcpEnabled) && (
        <form onSubmit={onSubmit} onInvalidCapture={openInvalid}>
          <Field label="Name" required maxLength={100} value={name} placeholder="Production database" onChange={(e) => setName(e.target.value)} error={f.name} />
          <Field label="Host" required value={host} placeholder="db.example.com" onChange={(e) => setHost(e.target.value)} error={f.url}
            onPaste={(e) => { if (splitTcpHost(e.clipboardData.getData('text'))) e.preventDefault() }} onBlur={(e) => splitTcpHost(e.target.value)}
            hint="A public host name or IPv4 address. Pasting host:port fills in the port too." />
          <div className="field">
            <label htmlFor="tcp-port">Port</label>
            <select id="tcp-port" required value={tcpPort} aria-invalid={f.tcp_port ? true : undefined}
              onChange={(e) => setTcpPort(e.target.value === '' ? '' : Number(e.target.value))}>
              <option value="">Choose a port</option>
              {[...new Set(tcpPorts.map((p) => p.group))].map((g) => (
                <optgroup key={g} label={g}>
                  {tcpPorts.filter((p) => p.group === g).map((p) => <option key={p.port} value={p.port}>{`${p.port} · ${p.label}`}</option>)}
                </optgroup>
              ))}
            </select>
            {tcpPorts.find((p) => p.port === tcpPort)?.warning && (
              <small className="hint" role="note">{tcpPorts.find((p) => p.port === tcpPort)?.warning}</small>
            )}
            {f.tcp_port && <small className="error">{f.tcp_port}</small>}
          </div>
          <IntervalField min={minAllowed} value={intervalMin} onChange={setIntervalMin} fast={fastChoice}
            error={f.check_interval_seconds ?? f.timeout_seconds} hint={planHint(minAllowed, canFast)} />
          {regionPicker}
          {paceLine}
          <TagPicker tags={allTags} selected={tagIDs} onChange={setTagIDs} error={f.tag_ids}
            onCreated={(t) => setAllTags((ts) => [...ts, t].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase())))} />
          <FormSection id="alerts" title="Alerts" {...section('alerts')}
            summary={alertsSummary({ recheck, delay: alertDelay, quiet, flap })}>
            <AlertTiming delay={alertDelay} onDelay={setAlertDelay} quiet={quiet} onQuiet={setQuiet} errors={f}
              recheck={{ value: recheck, onChange: setRecheck, writes: false, interval: intervalSeconds() }} flap={{ value: flap, onChange: setFlap }} />
          </FormSection>
          {saveError}
          <div className="row">
            <button type="submit" disabled={busy}>{editing ? 'Save changes' : 'Add monitor'}</button>
            <Link to={editing ? `/monitors/${monitorID}` : '/monitors'}>Cancel</Link>
          </div>
        </form>
      )}
      {loaded && kind === 'dns' && (
        <form onSubmit={onSubmit} onInvalidCapture={openInvalid}>
          <Field label="Name" required maxLength={100} value={name} placeholder="Mail records for example.com" onChange={(e) => setName(e.target.value)} error={f.name} />
          <Field label="Host name" required value={host} placeholder="example.com" onChange={(e) => setHost(e.target.value)} error={f.url}
            hint="A public host name, such as example.com or _dmarc.example.com. Addresses and names on private networks are not allowed." />
          <div className="field">
            <label htmlFor="record-type">Record type</label>
            <select id="record-type" value={recordType} aria-invalid={f.dns_record_type ? true : undefined}
              onChange={(e) => {
                setRecordType(e.target.value as DnsRecordType)
                setDnsExpected('') // a value written for one record type means nothing for another
              }}>
              {DNS_RECORD_TYPES.map((t) => <option key={t} value={t}>{t}</option>)}
            </select>
            {f.dns_record_type && <small className="error">{f.dns_record_type}</small>}
          </div>
          <Field label={DNS_EXPECTED[recordType].label} value={dnsExpected} maxLength={255} placeholder={DNS_EXPECTED[recordType].placeholder}
            onChange={(e) => setDnsExpected(e.target.value)} error={f.dns_expected} hint={DNS_EXPECTED[recordType].hint} />
          <IntervalField min={minAllowed} value={intervalMin} onChange={setIntervalMin} fast={fastChoice}
            error={f.check_interval_seconds ?? f.timeout_seconds}
            hint={`${planHint(minAllowed, canFast)} A changed record shows up here once the old one expires from DNS caches.`} />
          {regionPicker}
          {paceLine}
          <TagPicker tags={allTags} selected={tagIDs} onChange={setTagIDs} error={f.tag_ids}
            onCreated={(t) => setAllTags((ts) => [...ts, t].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase())))} />
          <FormSection id="alerts" title="Alerts" {...section('alerts')}
            summary={alertsSummary({ dnsChange: { on: dnsChangeAlerts, strict: dnsChangeStrict && (recordType === 'A' || recordType === 'AAAA') }, recheck, delay: alertDelay, quiet, flap })}>
            <fieldset className="group">
              <legend>Change alerts</legend>
              <div className="field">
                <Toggle checked={dnsChangeAlerts} onToggle={setDnsChangeAlerts}>Alert me when this record changes</Toggle>
                <small className="hint">
                  HawkEye remembers the record’s answer and tells you when it changes, even if it still matches the value above. A changed name server
                  or mail server is how domains get hijacked and email goes astray.
                </small>
              </div>
              {dnsChangeAlerts && (recordType === 'A' || recordType === 'AAAA') && (
                <div className="field">
                  <Toggle checked={dnsChangeStrict} onToggle={setDnsChangeStrict}>Alert on any address change</Toggle>
                  <small className="hint">
                    Off: HawkEye learns the addresses your CDN or load balancer rotates through, and only a new address alerts. Turn it on for a site
                    with one fixed address.
                  </small>
                </div>
              )}
              {(f.dns_change_alerts ?? f.dns_change_strict) && <small className="error">{f.dns_change_alerts ?? f.dns_change_strict}</small>}
            </fieldset>
            <AlertTiming delay={alertDelay} onDelay={setAlertDelay} quiet={quiet} onQuiet={setQuiet} errors={f}
              recheck={{ value: recheck, onChange: setRecheck, writes: writeMethod, interval: intervalSeconds() }} flap={{ value: flap, onChange: setFlap }} />
          </FormSection>
          {saveError}
          <div className="row">
            <button type="submit" disabled={busy}>{editing ? 'Save changes' : 'Add monitor'}</button>
            <Link to="/monitors">Cancel</Link>
          </div>
        </form>
      )}
      {loaded && kind === 'workflow' && (
        <form onSubmit={onSubmit} onInvalidCapture={openInvalid}>
          <Field label="Name" required maxLength={100} value={name} placeholder="Checkout API" onChange={(e) => setName(e.target.value)} error={f.name} />
          <WorkflowEditor steps={steps} onSteps={setSteps} secrets={secrets} onSecrets={setSecrets} cookies={cookies} onCookies={setCookies}
            maxSteps={maxSteps} errors={f} />
          {writeMethod && (
            <Alert tone="info" role="note">
              <strong>Some steps change data, and they run on every check.</strong> Point them at endpoints you are authorized to monitor and that are safe to
              call again and again, such as a test account. This needs a verified email address, and checks run every {WRITE_MIN_MINUTES} minutes unless you choose otherwise.
            </Alert>
          )}
          <IntervalField min={minIntervalMin} value={intervalMin} onChange={setIntervalMin} error={f.check_interval_seconds} repeatSafe={repeatSafeChoice}
            hint={writeMethod ? writeHint('Checks that change data')
              : planHint(minAllowed, false)} />
          {regionPicker}
          {paceLine}
          <TagPicker tags={allTags} selected={tagIDs} onChange={setTagIDs} error={f.tag_ids}
            onCreated={(t) => setAllTags((ts) => [...ts, t].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase())))} />
          <FormSection id="alerts" title="Alerts" {...section('alerts')}
            summary={alertsSummary({ recheck, delay: alertDelay, quiet, flap })}>
            <AlertTiming delay={alertDelay} onDelay={setAlertDelay} quiet={quiet} onQuiet={setQuiet} errors={f}
              recheck={{ value: recheck, onChange: setRecheck, writes: writeMethod, interval: intervalSeconds() }} flap={{ value: flap, onChange: setFlap }} />
          </FormSection>
          <FormSection id="advanced" title="Advanced" {...section('advanced')}
            summary={advancedSummary({ trace: traceOn, captureBody })}>
            {tracingField}
            {failureBodyField}
          </FormSection>
          {saveError}
          <div className="row">
            <button type="submit" disabled={busy}>{editing ? 'Save changes' : 'Add monitor'}</button>
            <Link to={editing ? `/monitors/${monitorID}` : '/monitors'}>Cancel</Link>
          </div>
        </form>
      )}
      {loaded && kind === 'http' && (
        <form onSubmit={onSubmit} onInvalidCapture={openInvalid}>
          <CurlImport onImport={importCurl} onRestore={(h) => setHeaders((hs) => [...hs, h])} />
          {!editing && (
            <p className="hint">
              Have an OpenAPI or Swagger file, or a Postman collection? <Link to="/monitors/import">Import it</Link> to add a check for each endpoint at once.
            </p>
          )}
          <Field label="Name" required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} error={f.name} />
          <Field label="URL" type="url" required value={url} onChange={(e) => setUrl(e.target.value)} error={f.url}
            hint="A public http(s) address. Private and internal addresses are not allowed." />
          <IntervalField min={minIntervalMin} value={intervalMin} onChange={setIntervalMin} fast={fastChoice}
            error={f.check_interval_seconds ?? f.timeout_seconds} repeatSafe={repeatSafeChoice}
            hint={writeMethod
              ? writeHint(graphqlOn ? 'GraphQL mutations' : `${method} monitors`)
              : planHint(minAllowed, canFast)} />
          {regionPicker}
          {paceLine}

          <TagPicker tags={allTags} selected={tagIDs} onChange={setTagIDs} error={f.tag_ids}
            onCreated={(t) => setAllTags((ts) => [...ts, t].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase())))} />
          <FormSection id="request" title="Request" {...section('request')}
            summary={requestSummary({ method, headers: headers.length, body: bodyAllowed && body.trim() !== '', graphql: graphqlOn, auth: authType })}>
            <div className="field">
              <label htmlFor="method">Request method</label>
              <select id="method" value={method} onChange={(e) => chooseMethod(e.target.value as HttpMethod)}
                aria-invalid={f.method ? true : undefined}>
                {HTTP_METHODS.map((m) => (
                  <option key={m} value={m}>{m}</option>
                ))}
              </select>
              {f.method && <small className="error">{f.method}</small>}
              {writeMethod && (
                <Alert tone="info" role="note">
                  <strong>This request is repeated on every check.</strong> Use {graphqlOn ? 'a mutation' : method} only on an endpoint you are authorized to monitor and that is safe to call
                  again and again. It needs a verified email address, and checks run every {WRITE_MIN_MINUTES} minutes unless you choose otherwise.
                </Alert>
              )}
            </div>
            <div className="field">
              <span id="headers-label">Headers</span>
              {headers.map((h, i) => (
                <div key={i}>
                  <div className="kv-row">
                    <input aria-label={`Header ${i + 1} name`} placeholder="X-Header-Name" value={h.name}
                      aria-invalid={f[`headers[${i}].name`] ? true : undefined}
                      onChange={(e) => setHeader(i, { name: e.target.value })} />
                    <input aria-label={`Header ${i + 1} value`} placeholder="value" value={h.value}
                      aria-invalid={f[`headers[${i}].value`] ? true : undefined}
                      onChange={(e) => setHeader(i, { value: e.target.value })} />
                    <button type="button" className="linklike" aria-label={`Remove header ${i + 1}`}
                      onClick={() => setHeaders((hs) => hs.filter((_, j) => j !== i))}>Remove</button>
                  </div>
                  <RowError id={`h${i}-err`}>{f[`headers[${i}].name`] ?? f[`headers[${i}].value`]}</RowError>
                </div>
              ))}
              <RowError id="headers-err">{f.headers}</RowError>
              <div>
                <button type="button" className="linklike" onClick={() => setHeaders((hs) => [...hs, { name: '', value: '' }])}>
                  Add header
                </button>
              </div>
              <small className="hint">Header values are visible to everyone in your organization. Put credentials under Authentication.</small>
            </div>

            {bodyAllowed && (
              <GraphQLFields id="body" showFormat={method === 'POST'} format={bodyFormat} onFormat={chooseFormat} draft={gql} onDraft={setGql}
                errors={{ graphql: f.graphql, query: f['graphql.query'], variables: f['graphql.variables'], operationName: f['graphql.operation_name'] }}>
                <div className="field">
                  <label htmlFor="body">Request body (optional)</label>
                  <textarea id="body" rows={4} value={body} onChange={(e) => setBody(e.target.value)} placeholder='{"ping": true}'
                    aria-invalid={f.body ? true : undefined} aria-describedby="body-hint" />
                  <small id="body-hint" className="hint">Sent as application/json when it is valid JSON, otherwise as text. Set a Content-Type header to override.</small>
                  {f.body && <small className="error">{f.body}</small>}
                </div>
              </GraphQLFields>
            )}

            <div className="field">
              <label htmlFor="auth-type">Authentication</label>
              <select id="auth-type" value={authType} onChange={(e) => setAuthType(e.target.value as AuthType)}>
                <option value="none">None</option>
                <option value="basic">Basic (username and password)</option>
                <option value="bearer">Bearer token</option>
                <option value="header">API key header</option>
              </select>
              {f['auth.type'] && <small className="error">{f['auth.type']}</small>}
            </div>
            {authType === 'basic' && (
              <Field label="Username" value={authUsername} onChange={(e) => setAuthUsername(e.target.value)} error={f['auth.username']} />
            )}
            {authType === 'header' && (
              <Field label="Header name" placeholder="X-API-Key" value={authHeaderName}
                onChange={(e) => setAuthHeaderName(e.target.value)} error={f['auth.header_name']} />
            )}
            {authType !== 'none' && (
              <Field label={secretLabel} type="password" autoComplete="new-password" value={authSecret}
                onChange={(e) => setAuthSecret(e.target.value)} error={f['auth.secret']}
                placeholder={keepsSecret ? '••••••••' : undefined}
                hint={keepsSecret ? 'Saved and hidden. Leave empty to keep it, or enter a new one to replace it.' : 'Stored encrypted and never shown again.'} />
            )}
          </FormSection>

          <FormSection id="checks" title="What counts as up" {...section('checks')}
            summary={checksSummary({ expected, pageChecks: contains.length + notContains.length, jsonChecks: assertions.length })}>
            <KeywordChecks contains={contains} notContains={notContains} onContains={setContains} onNotContains={setNotContains}
              disabled={!assertionsAllowed} full={totalChecks >= MAX_CHECKS}
              errors={{ contains: rowErrors('contains', contains.length), notContains: rowErrors('notContains', notContains.length) }} />

            <fieldset className="group">
              <legend>Response checks</legend>
              <Field label="Accepted status codes (optional)" inputMode="text" placeholder="200, 401 or 2xx" value={expected}
                onChange={(e) => setExpected(e.target.value)} error={f.expected_status_codes ?? f.expected_status_code}
                hint="Separate codes with commas. A class such as 2xx accepts all of 200 to 299. Leave empty to treat any response below 400 as online." />
              <div className="field">
                <span>JSON checks (for APIs)</span>
                {!assertionsAllowed && <small className="hint">HEAD responses have no body. Use GET to check the content.</small>}
                {assertionsAllowed &&
                  assertions.map((a, i) => (
                    <div key={i}>
                      <div className="kv-row">
                        <input aria-label={`JSON check ${i + 1} path`} placeholder="data.status" value={a.path ?? ''}
                          aria-invalid={errorAt('json', i) ? true : undefined}
                          onChange={(e) => setAssertion(i, { path: e.target.value })} />
                        <select aria-label={`JSON check ${i + 1} operator`} value={a.operator ?? 'equals'}
                          onChange={(e) => setAssertion(i, { operator: e.target.value as JsonOperator })}>
                          {JSON_OPERATORS.map((o) => (
                            <option key={o.value} value={o.value}>{o.label}</option>
                          ))}
                        </select>
                        <button type="button" className="linklike" aria-label={`Remove JSON check ${i + 1}`}
                          onClick={() => setAssertions((as) => as.filter((_, j) => j !== i))}>Remove</button>
                      </div>
                      {needsValue(a) && (
                        <div className="kv-row">
                          <input aria-label={`JSON check ${i + 1} value`} placeholder={isNumberOperator(a.operator) ? '500' : 'ok'}
                            inputMode={isNumberOperator(a.operator) ? 'decimal' : undefined} value={a.value ?? ''} aria-invalid={errorAt('json', i) ? true : undefined}
                            onChange={(e) => setAssertion(i, { value: e.target.value })} />
                        </div>
                      )}
                      <RowError id={`a${i}-err`}>{errorAt('json', i)}</RowError>
                    </div>
                  ))}
                <RowError id="assertions-err">{f.assertions}</RowError>
                {assertionsAllowed && (
                  <div>
                    <button type="button" className="linklike" disabled={totalChecks >= MAX_CHECKS}
                      onClick={() => setAssertions((as) => [...as, { type: 'json_path', path: '', operator: 'equals', value: '' }])}>
                      Add JSON check
                    </button>
                  </div>
                )}
                <small className="hint">
                  For an API that answers in JSON: check a value at a path such as data.items[0].status, or compare a number, such as queue_size is at
                  most 500. Send a test request below to pick fields from the response. Every check (text and JSON) must pass for the monitor to count as
                  online; up to {MAX_CHECKS} in total.
                </small>
              </div>
            </fieldset>

            <TestRequest run={runTest} full={totalChecks >= MAX_CHECKS}
              onAddRule={(a) => setAssertions((as) => [...as, a])} />
          </FormSection>

          <FormSection id="alerts" title="Alerts" {...section('alerts')}
            summary={alertsSummary({ recheck, delay: alertDelay, slowMs: slowMode === 'threshold' ? Number(slowMs) || null : null, slowUsual: slowMode === 'usual', quiet, flap })}>
            <fieldset className="group">
              <legend>Alert on slow responses</legend>
              <div className="slow-modes">
                <label><input type="radio" name="slow-mode" checked={slowMode === 'off'} onChange={() => chooseSlowMode('off')} /> Off</label>
                <label>
                  <input type="radio" name="slow-mode" checked={slowMode === 'usual'} onChange={() => chooseSlowMode('usual')}
                    aria-describedby="slow-usual-hint" /> When slower than usual
                </label>
                <small id="slow-usual-hint" className="hint">
                  No setup: HawkEye learns how fast this site usually responds at each hour, then alerts when responses stay well above that. Learning
                  takes about 3 days.
                </small>
                <div className="slow-threshold">
                  <label><input type="radio" name="slow-mode" checked={slowMode === 'threshold'} onChange={() => chooseSlowMode('threshold')} /> When slower than</label>
                  <input type="number" aria-label="Slower than (milliseconds)" required disabled={slowMode !== 'threshold'} min={100} max={59999} step={100}
                    value={slowMs} onChange={(e) => setSlowMs(e.target.value)}
                    aria-invalid={f.slow_threshold_ms ? true : undefined} aria-describedby={slowMode === 'threshold' ? 'slow-ms-hint' : undefined} />
                  <span>ms</span>
                </div>
                {f.slow_threshold_ms && <small className="error">{f.slow_threshold_ms}</small>}
                {f.slow_usual && <small className="error">{f.slow_usual}</small>}
                {slowMode === 'threshold' && (
                  <small id="slow-ms-hint" className="hint">
                    {avgMs != null ? `Over the last 24 hours it averaged ${avgMs.toLocaleString()} ms. ` : 'Most websites answer well within 1,000 ms. '}A
                    threshold of two to three times the usual time avoids alerts for normal ups and downs.
                  </small>
                )}
              </div>
              {slowMode !== 'off' && (
                <div className="field">
                  <label htmlFor="slow-checks">For this many checks in a row</label>
                  <select id="slow-checks" value={slowChecks} onChange={(e) => setSlowChecks(e.target.value)} aria-invalid={f.slow_checks ? true : undefined}>
                    {[2, 3, 4, 5, 6, 8, 10].map((n) => <option key={n} value={n}>{n}</option>)}
                  </select>
                  {f.slow_checks && <small className="error">{f.slow_checks}</small>}
                  <small className="hint">
                    One slow response never alerts. You get one alert when slowness is confirmed and one when responses are back to normal for as many checks.
                    A slow site still counts as online.
                  </small>
                </div>
              )}
            </fieldset>
            <AlertTiming delay={alertDelay} onDelay={setAlertDelay} quiet={quiet} onQuiet={setQuiet} errors={f}
              recheck={{ value: recheck, onChange: setRecheck, writes: writeMethod, interval: intervalSeconds() }} flap={{ value: flap, onChange: setFlap }} />
          </FormSection>

          <FormSection id="advanced" title="Advanced" {...section('advanced')}
            summary={advancedSummary({ trace: traceOn, captureBody })}>
            {tracingField}
            {failureBodyField}
          </FormSection>

          {saveError}
          <div className="row">
            <button type="submit" disabled={busy}>{editing ? 'Save changes' : 'Add monitor'}</button>
            <Link to="/monitors">Cancel</Link>
          </div>
        </form>
      )}
    </section>
  )
}

const FAST_SECONDS = 30

/** The kinds of monitor, as the type choice shows them: a short name, and a sentence for the one chosen. */
const KINDS: { value: MonitorType; label: string; hint: string }[] = [
  { value: 'http', label: 'Website or API', hint: 'HawkEye requests the address on a schedule and alerts you when it fails.' },
  { value: 'heartbeat', label: 'Cron job', hint: 'Your job or scheduled task pings HawkEye each time it runs; you are alerted when a ping is late or reports a failure.' },
  { value: 'dns', label: 'DNS record', hint: 'HawkEye looks it up on a schedule; you are alerted when it disappears or stops matching the value you expect.' },
  { value: 'tcp', label: 'TCP port', hint: 'A mail server, database, SSH or game server: HawkEye checks that the port accepts connections.' },
  { value: 'workflow', label: 'Multi-step API', hint: 'Several requests in a row, such as sign in, then fetch the account: checks that what your customers do still works.' },
]

function planHint(minMinutes: number, canFast: boolean): string {
  if (canFast) return 'Leave empty for the default, every minute.'
  return `Your plan allows checks every ${minMinutes} minute${minMinutes === 1 ? '' : 's'} or slower. Leave empty for the default.`
}

/** A request as "safe to repeat" is said about it: its method, address and body (text, or a GraphQL request). */
const requestKey = (method: string, url: string, body: string | GraphQLDraft) => JSON.stringify([method, url.trim(), body])

/** What the monitor adds to the account's checks a minute, on a plan that limits them, with a warning before saving would be refused. */
function PaceLine({ own, all, limit }: { own: number; all: number; limit: number }) {
  const n = own < 1 ? 'less than 1 check' : `${Math.round(own).toLocaleString('en-US')} check${Math.round(own) === 1 ? '' : 's'}`
  const over = Math.ceil(all) > limit
  return (
    <p className={over ? 'error' : 'hint'} role={over ? 'alert' : undefined}>
      {`This monitor makes ${n} a minute, for ${Math.ceil(all).toLocaleString('en-US')} of the ${limit.toLocaleString('en-US')} your account can make.`}
      {over && ' Check it less often or from fewer locations, or contact us to raise the limit.'}
    </p>
  )
}

/**
 * How often HawkEye checks, in minutes, and on plans that allow it a choice faster than that: a switch when there is only every 30 seconds, a list
 * when there is more. Checks faster than every minute keep each check's details for 30 days (their uptime and charts keep the plan's full
 * history), which the choice says, so nobody finds out from the history list.
 * repeatSafe is given for a request that changes data: the switch that lets it run as often as every minute.
 */
function IntervalField({ min, value, onChange, fast, repeatSafe, error, hint }: {
  min: number
  value: string
  onChange: (v: string) => void
  /** value: seconds between checks, 0 to use the minutes. fastest: the fewest the plan and the kind of monitor allow. */
  fast?: { value: number; fastest: number; onChange: (seconds: number) => void }
  repeatSafe?: { value: boolean; onChange: (on: boolean) => void; steps: boolean }
  error?: string
  hint: string
}) {
  const on = fast?.value ?? 0
  // An interval set through the API that isn't one of ours is kept as a choice, so saving the form doesn't change it.
  const choices = fast ? [...new Set([FAST_SECONDS, 15, on])].filter((s) => s > 0 && s >= fast.fastest).sort((a, b) => b - a) : []
  const kept = 'Each check’s details are kept for 30 days; uptime, charts and reports keep your plan’s full history.'
  return (
    <>
      <Field label="Check every (minutes)" type="number" min={min} max={1440} value={on ? '' : value} disabled={on > 0}
        placeholder={on ? `Every ${on} seconds` : undefined} onChange={(e) => onChange(e.target.value)} error={error}
        hint={on ? `Checked every ${on} seconds.` : hint} />
      {fast && choices.length === 1 && choices[0] === FAST_SECONDS && (
        <div className="field">
          <Toggle checked={on > 0} onToggle={(v) => fast.onChange(v ? FAST_SECONDS : 0)}>Check every {FAST_SECONDS} seconds</Toggle>
          <small className="hint">Twice the requests to your site, and you hear about an outage sooner. {kept}</small>
        </div>
      )}
      {fast && !(choices.length === 1 && choices[0] === FAST_SECONDS) && (
        <div className="field">
          <label htmlFor="faster">Faster than every minute</label>
          <select id="faster" value={on} onChange={(e) => fast.onChange(Number(e.target.value))}>
            <option value={0}>No, use the minutes above</option>
            {choices.map((s) => <option key={s} value={s}>Every {s} seconds</option>)}
          </select>
          <small className="hint">
            {on === 0 ? 'You hear about an outage sooner, and your site gets more requests.'
              : `${Math.round(60 / on)} requests a minute to your site from each location. ${kept}`}
            {on > 0 && defaultTimeout(on) < 10 && ` A check waits up to ${defaultTimeout(on)} seconds for an answer instead of 10, and an outage of about 20 seconds is enough to alert you.`}
          </small>
        </div>
      )}
      {repeatSafe && (
        <div className="field">
          <Toggle checked={repeatSafe.value} onToggle={repeatSafe.onChange}>
            {repeatSafe.steps ? 'These steps are safe to repeat every minute' : 'This request is safe to repeat every minute'}
          </Toggle>
          <small className="hint">
            Lets you check as often as every minute. HawkEye really sends the request each time, so turn it on only if that won’t create orders,
            send messages or fill up your data.
          </small>
        </div>
      )}
    </>
  )
}
