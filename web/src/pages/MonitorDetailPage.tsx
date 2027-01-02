import { PageCheckHint } from '../components/PageCheckHint'
import { PageNotice } from '../components/PageNotice'
import { MilestoneCard } from '../components/SharePrompt'
import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { MaintenanceUntil, MonitorActions } from '../components/MonitorActions'
import { maintenanceAllowed } from '../monitorActions'
import type { NoticeState } from '../components/PageNotice'
import { useConfirm } from '../components/useConfirm'
import { api, ApiError, type CheckResult, type Incident, type Monitor, type Plan, type RangeInfo, type RegionStatus, type SeriesPoint, type Uptime, type Usage } from '../api'
import { LocationName } from '../components/Flag'
import { Alert } from '../components/Alert'
import { useAuth } from '../auth'
import { BadgeCard } from '../components/BadgeCard'
import { CertificateCard } from '../components/Certificate'
import { PingLog, PingSetup } from '../components/Heartbeat'
import { RangePicker } from '../components/RangePicker'
import { ResponseChart } from '../components/ResponseChart'
import { TimingBar } from '../components/TimingBar'
import { FailureSnapshot } from '../components/FailureSnapshot'
import { StackedTable } from '../components/StackedTable'
import { StatusBadge } from '../components/StatusBadge'
import { AvgResponseTile, StatTile, UptimeHero } from '../components/Uptime'
import { WorkflowRun } from '../components/WorkflowRun'
import { availableRanges, everyInterval, openingRange, formatDateTime, formatDuration, formatMs, formatPeriod, formatRunTime, RANGE_LABELS, reportMonths, reportPdfPath, formatShortDateTime, timingsLine, traceHref } from '../format'
import { useApi } from '../hooks'
import { incidentCause } from '../incidentCause'
import { IncidentStatus } from './IncidentsPage'
import { DnsChanges } from '../components/DnsChanges'
import { browserZone, formatInZone, zoneName } from '../heartbeatSchedule'

const PAGE = 25

/** One website's monthly PDF report: a month to pick and a download, or a note about which plans include it. */
function ReportDownload({ monitorID, plan }: { monitorID: string; plan: Plan | undefined }) {
  const months = reportMonths(plan?.history_retention_days ?? 7)
  const [month, setMonth] = useState<string | null>(null)
  if (!plan) return null
  if (!plan.reports_enabled) {
    return <p className="hint">A monthly PDF report for this website is included in the Pro and Agency plans. <Link to="/billing">See plans</Link></p>
  }
  // Only a month this page offered is used: the selected value is looked up in our own list, never passed on as typed.
  const chosen = months.find((x) => x.value === month)?.value ?? months[1]?.value ?? months[0].value
  return (
    <div className="row">
      <label htmlFor="report-month">Monthly report</label>
      <select id="report-month" value={chosen} onChange={(e) => setMonth(e.target.value)}>
        {months.map((x) => <option key={x.value} value={x.value}>{x.label}</option>)}
      </select>
      <a className="button" href={reportPdfPath(monitorID, chosen)} rel="noreferrer">Download PDF</a>
      <Link to="/reports">All reports</Link>
    </div>
  )
}

/**
 * A monitor's page. Resetting or restoring its stats changes every figure on it, so the page starts again (a new key) and fetches them anew;
 * other changes from the ⋯ menu only replace the monitor itself.
 */
export function MonitorDetailPage() {
  const { monitorID = '' } = useParams()
  const [round, setRound] = useState(0)
  return <MonitorDetail key={`${monitorID}/${round}`} monitorID={monitorID} reload={() => setRound((r) => r + 1)} />
}

function MonitorDetail({ monitorID, reload }: { monitorID: string; reload: () => void }) {
  const { organization } = useAuth()
  const navigate = useNavigate()
  const { confirm, dialog } = useConfirm()
  const [restoreError, setRestoreError] = useState<string | null>(null)
  const [picked, setPicked] = useState<string | null>(null)
  const [offset, setOffset] = useState(0)
  const [changed, setChanged] = useState<Monitor | null>(null) // after "Get a new ping address"

  const usage = useApi<{ usage: Usage }>('/usage')
  const monitor = useApi<{ monitor: Monitor }>(`/monitors/${monitorID}`)
  const m = changed?.id === monitorID ? changed : monitor.data?.monitor
  const hb = m?.heartbeat ?? null
  const dns = m?.dns ?? null
  const options = availableRanges(usage.data?.usage.plan.history_retention_days ?? 7)
  // Known once the monitor has loaded, and for a cron job the plan too, so the numbers are asked for once.
  const opening = !m || (hb && usage.loading) ? null : hb ? openingRange(m.effective_check_interval_seconds, options) : '24h'
  const range = picked ?? opening
  const forRange = (path: string) => (range ? `/monitors/${monitorID}/${path}` : null)
  const uptime = useApi<{ uptime: Uptime; range: RangeInfo }>(forRange(`uptime?range=${range}`))
  const series = useApi<{ points: SeriesPoint[]; bucket_seconds: number; range: RangeInfo }>(forRange(`response-times?range=${range}`))
  const results = useApi<{ results: CheckResult[]; total: number }>(forRange(`results?range=${range}&limit=${PAGE}&offset=${offset}`))
  const incidents = useApi<{ incidents: Incident[]; total: number }>(`/monitors/${monitorID}/incidents?limit=5`)
  const locations = useApi<{ regions: RegionStatus[] }>(`/monitors/${monitorID}/regions`)
  // Multi-step API checks: the latest run, whatever the range shown below.
  const latest = useApi<{ results: CheckResult[] }>(`/monitors/${monitorID}/results?range=24h&limit=1`)
  // Private locations are listed even when there is one, so their names and whether their agents are online are on the page.
  const ownLocations = locations.data?.regions?.some((r) => r.private) ?? false
  const several = (locations.data?.regions?.length ?? 0) > 1 || ownLocations

  if (monitor.error?.status === 404) {
    return (
      <section className="card empty">
        <h1>Monitor not found</h1>
        <p>It may have been deleted. <Link to="/monitors">Back to monitors</Link></p>
      </section>
    )
  }
  const outage = m?.enabled && m.current_status === 'down' ? incidents.data?.incidents.find((i) => i.status === 'open') : undefined
  // A heartbeat whose job pings /start has run times: shown as their own column when any result in view has one.
  const timed = Boolean(hb) && (results.data?.results ?? []).some((r) => r.response_time_ms != null)
  const loading = uptime.loading || series.loading
  const u = usage.data?.usage
  const onChanged = (next?: Monitor) => {
    if (!next) return
    if (next.stats_since !== m?.stats_since) reload()
    else setChanged(next)
  }
  async function restore(since: string) {
    const ok = await confirm({ title: 'Restore earlier history?', message: `Count this monitor's history from before ${formatDateTime(since)} again?`, confirmLabel: 'Restore' })
    if (!ok) return
    try {
      await api('DELETE', `/monitors/${monitorID}/reset-stats`)
      reload()
    } catch (e) {
      setRestoreError(e instanceof ApiError ? e.message : 'That did not work. Try again.')
    }
  }
  const changeRange = (r: string) => {
    setPicked(r)
    setOffset(0)
  }

  return (
    <>
      <PageNotice />
      <MilestoneCard />
      {!m && !monitor.error && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading…</p>}
      {monitor.error && !m && <Alert>{monitor.error.message}</Alert>}
      {m && (
        <>
          <p className="hint"><Link to="/monitors">← Monitors</Link></p>
          <div className="row">
            <h1>{m.name}</h1>
            <StatusBadge monitor={m} />
            <MaintenanceUntil monitor={m} />
            <span className="spacer" />
            <Link className="button" to={`/monitors/${m.id}/edit`}>Edit</Link>
            <MonitorActions monitor={m}
              canAdd={{ ok: !u || u.monitors_used < u.monitor_limit, reason: 'Your plan has no monitors left.' }}
              maintenance={maintenanceAllowed(u?.plan, organization?.role)}
              onChanged={onChanged}
              onDeleted={() => navigate('/monitors', { state: { notice: { tone: 'success', text: `Deleted ${m.name}.` } } satisfies NoticeState })} />
          </div>
          {m.stats_since && (
            <p className="hint stats-since">
              Stats since {formatDateTime(m.stats_since)}.{' '}
              <button type="button" className="linklike" onClick={() => void restore(m.stats_since!)}>Restore earlier history</button>
            </p>
          )}
          {restoreError && <Alert>{restoreError}</Alert>}
          {hb ? (
            <p className="hint">
              Cron job heartbeat ·{' '}
              {hb.schedule ? <>runs <code>{hb.schedule}</code> ({zoneName(hb.timezone)})</> : `expected ${everyInterval(m.effective_check_interval_seconds)}`}
              {' '}· grace {formatPeriod(hb.grace_seconds)} · {hb.last_ping_at ? `last ping ${formatDateTime(hb.last_ping_at)}` : 'no ping yet'}
              {hb.running_since && m.enabled && ` · running since ${formatDateTime(hb.running_since)}, must finish by ${formatDateTime(hb.due_by ?? hb.running_since)}`}
              {hb.due_by && m.enabled && !hb.running_since && (hb.schedule && hb.next_expected_at
                ? ` · next run expected ${formatInZone(hb.next_expected_at, hb.timezone)} (${zoneName(hb.timezone)})${
                  browserZone() !== (hb.timezone ?? 'UTC') ? `, ${formatDateTime(hb.next_expected_at)} your time` : ''}; late after ${formatDateTime(hb.due_by)}`
                : ` · next ping due by ${formatDateTime(hb.due_by)}`)}
            </p>
          ) : m.workflow ? (
            <p className="hint">
              Multi-step API check · {m.workflow.steps.length} step{m.workflow.steps.length === 1 ? '' : 's'} ·{' '}
              {everyInterval(m.effective_check_interval_seconds)} ·{' '}
              {m.last_checked_at ? `last run ${formatDateTime(m.last_checked_at)}` : 'not run yet'}
            </p>
          ) : m.tcp ? (
            <p className="hint">
              TCP port {m.url}:{m.tcp.port} ({m.tcp.label}) · {everyInterval(m.effective_check_interval_seconds)} ·{' '}
              {m.tcp.paused_for_plan ? 'Paused: TCP monitors need a paid plan'
                : m.last_checked_at ? `last checked ${formatDateTime(m.last_checked_at)}` : 'not checked yet'}
            </p>
          ) : dns ? (
            <p className="hint">
              {dns.record_type} record of {m.url} · {dns.expected ? `must match ${dns.expected}` : 'any answer will do'} ·{' '}
              {everyInterval(m.effective_check_interval_seconds)} ·{' '}
              {m.last_checked_at ? `last checked ${formatDateTime(m.last_checked_at)}` : 'not checked yet'}
            </p>
          ) : (
            <p className="hint">
              {m.method} {m.url} · {everyInterval(m.effective_check_interval_seconds)} ·{' '}
              {m.last_checked_at ? `last checked ${formatDateTime(m.last_checked_at)}` : 'not checked yet'}
              {m.slow_threshold_ms != null && ` · slow-response alert over ${m.slow_threshold_ms.toLocaleString()} ms`}
              {m.slow_usual && ' · slow-response alert when slower than usual'}
            </p>
          )}
          {m.slow_usual && m.usual_response?.status === 'learning' && m.usual_response.learning_days_left != null && (
            <p className="hint">
              Learning what’s usual: about {m.usual_response.learning_days_left} day{m.usual_response.learning_days_left === 1 ? '' : 's'} left.
            </p>
          )}
          {outage && (
            <Alert>
              {hb || dns ? 'Failing' : 'Offline'} for {formatDuration(outage.duration_seconds)}: {(incidentCause(outage) ?? 'the cause is not known').replace(/\.$/, '')}.{' '}
              <a href="#inc-h">See the incident</a>
            </Alert>
          )}
          <PageCheckHint key={`hint-${m.id}`} monitor={m} />
          {m.slow_since && m.current_status === 'up' && m.slow_usual && (
            <Alert tone="warning" role="status">
              Slower than usual since {formatDateTime(m.slow_since)}. The site is online; you will get one alert when response times are back to their
              usual speed.
              {m.slow_cause && <> {m.slow_cause}</>}
            </Alert>
          )}
          {m.slow_since && m.current_status === 'up' && !m.slow_usual && (
            <Alert tone="warning" role="status">
              Responding slowly since {formatDateTime(m.slow_since)}: responses have been over {m.slow_threshold_ms?.toLocaleString()} ms for{' '}
              {m.slow_checks} checks in a row. The site is online; you will get one alert when response times are back to normal.
              {m.slow_cause && <> {m.slow_cause}</>}
            </Alert>
          )}
          {m.flapping_since && (
            <Alert tone="warning" role="status">
              Flapping since {formatDateTime(m.flapping_since)}: it keeps going offline and coming back. HawkEye is holding back an alert for each
              outage. You’ll hear once it has stayed up for 30 minutes, or straight away if it stays offline.
            </Alert>
          )}
          {dns && <DnsChanges monitor={m} onChanged={() => void api<{ monitor: Monitor }>('GET', `/monitors/${m.id}`).then((r) => setChanged(r.monitor))} />}

          {m.workflow?.secrets.some((s) => !s.set) && (
            <Alert tone="warning" role="status">
              This check is paused until its secrets are entered: {m.workflow.secrets.filter((s) => !s.set).map((s) => s.name).join(', ')}.{' '}
              <Link to={`/monitors/${m.id}/edit`}>Enter them</Link>, then resume it.
            </Alert>
          )}
          {m.workflow && (
            <section className="card" aria-labelledby="latest-run-h">
              <h2 id="latest-run-h">Latest run</h2>
              {latest.data?.results[0]?.steps ? (
                <>
                  <p className="hint">
                    {formatDateTime(latest.data.results[0].checked_at)}
                    {latest.data.results[0].response_time_ms != null && ` · ${latest.data.results[0].response_time_ms.toLocaleString()} ms in total`}
                  </p>
                  <WorkflowRun names={m.workflow.steps.map((st) => st.name)} outcomes={latest.data.results[0].steps} label="Latest run" />
                </>
              ) : (
                <p className="hint">The first run shows here a minute or so after the check is added or changed.</p>
              )}
            </section>
          )}

          {/* A new cron job's ping address is the first thing its owner needs, so it stays above the numbers. */}
          {hb && <PingSetup monitor={m} onChanged={setChanged} />}

          {range && <RangePicker value={range} options={options} onChange={changeRange} />}

          <div style={{ opacity: loading ? 0.55 : 1 }}>
            {uptime.data && (
              <>
                <UptimeHero uptime={uptime.data.uptime} label={RANGE_LABELS[range ?? ''] ?? ''} />
                {hb ? (
                  <div className="stats">
                    <StatTile label="Pings and missed runs" value={uptime.data.uptime.total_checks.toLocaleString()} />
                    <StatTile label="Missed or failed" value={uptime.data.uptime.failed_checks.toLocaleString()} />
                  </div>
                ) : (
                  <div className="stats">
                    <StatTile label="Checks completed" value={uptime.data.uptime.total_checks.toLocaleString()} />
                    <StatTile label="Failed checks" value={uptime.data.uptime.failed_checks.toLocaleString()} />
                    <AvgResponseTile uptime={uptime.data.uptime} />
                  </div>
                )}
              </>
            )}
          </div>

          {series.data && (!hb || series.data.points.some((p) => p.avg_ms != null)) && (
            <ResponseChart
              title={hb ? 'Average run time' : dns ? 'Average lookup time' : 'Average response time'}
              points={series.data.points}
              bucketSeconds={series.data.bucket_seconds}
              range={series.data.range}
              loading={series.loading}
              usual={!hb && !dns && m.usual_response?.status === 'ready' && m.usual_response.p50_by_hour && m.usual_response.p90_by_hour
                ? { p50: m.usual_response.p50_by_hour, p90: m.usual_response.p90_by_hour } : undefined}
            />
          )}
          {!hb && !dns && uptime.data?.uptime.avg_timings && <TimingBar timings={uptime.data.uptime.avg_timings} loading={uptime.loading} />}

          {/* The numbers lead; the certificate and the badge, smaller and less often needed, share a row after them. */}
          <div className="detail-pair">
            {!hb && !dns && !m.tcp && <CertificateCard monitor={m} />}
            <BadgeCard key={`badge-${m.id}`} monitor={m} plan={usage.data?.usage.plan} isOwner={organization?.role === 'owner'} />
          </div>

          <ReportDownload monitorID={m.id} plan={usage.data?.usage.plan} />

          <section className="card" aria-labelledby="inc-h">
            <div className="row">
              <h2 id="inc-h">Incidents</h2>
              <span className="spacer" />
              <Link to="/incidents">All incidents</Link>
            </div>
            {incidents.data?.incidents.length === 0 && <p>No incidents for this {hb ? 'job' : dns ? 'record' : 'website'}.</p>}
            <ul className="plain-list">
              {incidents.data?.incidents.map((i) => (
                <li key={i.id}>
                  <IncidentStatus status={i.status} />{' '}
                  <span>{new Date(i.started_at).toLocaleString()}</span>
                  <span className="hint"> · {formatDuration(i.duration_seconds)}{i.summary ? ` · ${i.summary}` : ''}{i.alerts_paused ? ' · no alert (flapping)' : ''}{i.stopped_reason === 'plan' ? ' · Monitoring stopped: TCP monitors need a paid plan' : ''}</span>
                  {/* While it lasts, the outage's snapshot is the first thing to look at; past ones are a click away on the Incidents page. */}
                  {i.status === 'open' && i.has_snapshot && <FailureSnapshot incidentID={i.id} monitorID={monitorID} />}
                </li>
              ))}
            </ul>
          </section>

          {several && locations.data && (
            <section aria-labelledby="loc-h" className="card">
              <h2 id="loc-h">Locations</h2>
              <p className="hint">
                {ownLocations ? 'It runs from your private locations. ' : ''}
                {(locations.data.regions.length > 1) && 'The monitor counts as offline only when most locations agree.'}
                {ownLocations && <> <Link to="/private-locations">Manage private locations</Link></>}
              </p>
              <StackedTable>
                <caption className="sr-only">How each location currently sees this monitor</caption>
                <thead>
                  <tr><th>Location</th><th>Status</th><th>Last checked</th><th>Latest problem</th></tr>
                </thead>
                <tbody>
                  {locations.data.regions.map((r) => (
                    <tr key={r.region}>
                      <td><LocationName name={r.name} country={r.country} /></td>
                      <td>
                        <LocationBadge r={r} />
                      </td>
                      <td>{r.last_checked_at ? formatDateTime(r.last_checked_at) : '—'}</td>
                      <td>{r.status === 'down' ? r.last_error ?? '' : ''}</td>
                    </tr>
                  ))}
                </tbody>
              </StackedTable>
            </section>
          )}

          {hb && <PingLog monitorID={m.id} refresh={hb.last_ping_at ? Date.parse(hb.last_ping_at) : 0} />}

          <section aria-labelledby="hist-h" style={{ opacity: results.loading ? 0.55 : 1 }}>
            <h2 id="hist-h">{hb ? 'Run history' : 'Check history'}</h2>
            {u?.plan.individual_results_days ? (
              <p className="hint">
                Each {hb ? 'run' : 'check'}’s details are kept for {u.plan.individual_results_days} days on your plan. Uptime and response times above cover its full history.
              </p>
            ) : m.check_interval_seconds < 60 && (
              <p className="hint">
                Checked more often than once a minute, so each check’s details are kept for 30 days. Uptime and response times above cover your
                plan’s full history.
              </p>
            )}
            {hb && <p className="hint">Each ping and each missed run, which is what the uptime above is calculated from.</p>}
            {results.data?.results.length === 0 && <p>No {hb ? 'pings' : 'checks'} in this period yet.</p>}
            {results.data && results.data.results.length > 0 && (
              <StackedTable className="history-table">
                <caption className="sr-only">Individual checks, newest first</caption>
                <thead>
                  <tr><th>When</th>{several && <th>Location</th>}<th>Result</th>{!hb && <>{!dns && <th className="num">HTTP</th>}<th className="num">{dns ? 'Lookup' : 'Response'}</th></>}{timed && <th className="num">Run time</th>}<th>Details</th></tr>
                </thead>
                <tbody>
                  {results.data.results.map((r) => (
                    <tr key={r.id}>
                      <td className="nowrap"><time dateTime={r.checked_at} title={formatDateTime(r.checked_at)}>{formatShortDateTime(r.checked_at)}</time></td>
                      {several && <td className="nowrap">{(() => {
                        const loc = locations.data?.regions.find((x) => x.region === r.region)
                        return <LocationName name={loc?.name ?? r.region} country={loc?.country} />
                      })()}</td>}
                      <td className="result">
                        {r.success
                          ? <span className="badge up"><span aria-hidden="true">✔</span> {hb ? 'Ping' : 'Success'}</span>
                          : <span className="badge down"><span aria-hidden="true">✖</span> {hb ? (r.error_category === 'missed_ping' ? 'Missed' : r.error_category === 'run_too_long' ? 'Too long' : 'Failed') : 'Failed'}</span>}
                        {r.recheck && <div className="hint" title="Checked again right after a failure or a recovery. Not counted in uptime.">Re-check</div>}
                      </td>
                      {!hb && (
                        <>
                          {!dns && <td className="num">{r.http_status_code ?? '—'}</td>}
                          <td className="num">{formatMs(r.response_time_ms)}</td>
                        </>
                      )}
                      {timed && <td className="num">{formatRunTime(r.response_time_ms)}</td>}
                      <td className="details">
                        {r.error_summary ?? ''}
                        {r.timings && <div className="hint timings">{timingsLine(r.timings)}</div>}
                        {r.trace_id && (
                          <div className="hint">
                            Trace ID <code className="trace-id">{r.trace_id}</code>
                            {traceHref(r.trace_url) && <> · <a href={traceHref(r.trace_url)} target="_blank" rel="noopener noreferrer">Open trace</a></>}
                          </div>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </StackedTable>
            )}
            {results.data && results.data.total > PAGE && (
              <nav className="row" aria-label="Check history pagination">
                <button disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE))}>Newer</button>
                <span>{offset + 1}–{Math.min(offset + PAGE, results.data.total)} of {results.data.total.toLocaleString()}</span>
                <button disabled={offset + PAGE >= results.data.total} onClick={() => setOffset(offset + PAGE)}>Older</button>
              </nav>
            )}
          </section>
        </>
      )}
      {dialog}
    </>
  )
}

/** How one location sees the monitor. A private location's own trouble comes first: an agent too old to serve, then one not calling in. */
function LocationBadge({ r }: { r: RegionStatus }) {
  if (r.update_needed) return <span className="d-badge d-badge-soft d-badge-warning">Agent needs an update</span>
  if (r.offline) return <span className="d-badge d-badge-soft d-badge-warning">Location offline</span>
  if (r.waiting) return <span className="d-badge d-badge-soft d-badge-ghost">Waiting for its agent</span>
  if (r.status === 'up') return <span className="d-badge d-badge-soft d-badge-success"><span aria-hidden="true">✔</span> Online</span>
  if (r.status === 'down') return <span className="d-badge d-badge-soft d-badge-error"><span aria-hidden="true">✖</span> Offline</span>
  return <span className="d-badge d-badge-soft d-badge-ghost">Waiting</span>
}
