import { Fragment, useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router'
import { ChevronDownIcon, ChevronUpIcon } from '@heroicons/react/24/outline'
import { api, ApiError, type Incident } from '../api'
import { useLatestRequest } from '../hooks'
import { formatDuration } from '../format'
import { Alert } from '../components/Alert'
import { brand } from '../brand'
import { PageIcon } from '../components/Brand'
import { AIDraftsSetting } from '../components/AIDrafts'
import { useAIDrafts } from '../useAIDrafts'
import { AIAnalysisSetting, IncidentAnalysisPanel } from '../components/AIAnalysis'
import { useAIAnalysis } from '../useAIAnalysis'
import { IncidentUpdates } from '../components/IncidentUpdates'
import { FailureSnapshot } from '../components/FailureSnapshot'
import { RelatedOutages } from '../components/RelatedOutages'
import { useAuth } from '../auth'

/** When an incident started. The date and the time each stay on one line: a narrow column puts the time below the date, never "PM" on its own. */
function StartedAt({ iso }: { iso: string }) {
  const d = new Date(iso)
  return (
    <time dateTime={iso}>
      <span className="nowrap">{d.toLocaleDateString()},</span> <span className="nowrap">{d.toLocaleTimeString()}</span>
    </time>
  )
}

/**
 * A link that opens and closes an incident's details row. Its chevron turns over when the row is open, so it is clear that clicking it again
 * closes the row.
 */
function DetailsToggle({ id, shown, onToggle, nowrap, children }: { id: string; shown: boolean; onToggle: () => void; nowrap?: boolean; children: React.ReactNode }) {
  return (
    <button type="button" className={`linklike disclosure${nowrap ? ' nowrap' : ''}`} aria-expanded={shown} aria-controls={`updates-${id}`} onClick={onToggle}>
      {children}<ChevronDownIcon className="disclosure-chevron" aria-hidden="true" />
    </button>
  )
}

const PAGE_SIZE = 25

const CAUSES: Record<string, string> = {
  dns: 'DNS lookup failed',
  connect: 'Could not connect',
  tls: 'TLS / certificate problem',
  timeout: 'Timed out',
  redirect: 'Too many redirects',
  blocked: 'Address not permitted',
  http_status: 'Unexpected HTTP status',
  assertion: 'Response check failed',
  other: 'Request failed',
  missed_ping: 'Missed ping',
  job_failed: 'Job reported a failure',
  run_too_long: 'Run didn’t finish in time',
}

export function IncidentStatus({ status }: { status: Incident['status'] }) {
  return status === 'open' ? (
    <span className="badge down"><span aria-hidden="true">✖</span> Ongoing</span>
  ) : (
    <span className="badge up"><span aria-hidden="true">✔</span> Resolved</span>
  )
}

export function IncidentsPage() {
  const [items, setItems] = useState<Incident[] | null>(null)
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [filter, setFilter] = useState<'' | 'open' | 'resolved'>('')
  const [error, setError] = useState<string | null>(null)
  const [open, setOpen] = useState<string | null>(null)
  const { organization } = useAuth()
  const isOwner = organization?.role === 'owner'
  const [drafts, setDrafts] = useAIDrafts()
  const [analysis, setAnalysis, reloadAnalysis] = useAIAnalysis()

  const startRequest = useLatestRequest()
  const load = useCallback(async () => {
    const current = startRequest()
    try {
      const q = new URLSearchParams({ limit: String(PAGE_SIZE), offset: String(offset) })
      if (filter) q.set('status', filter)
      const r = await api<{ incidents: Incident[]; total: number }>('GET', `/incidents?${q}`)
      if (!current()) return // a newer filter or page has been asked for
      setItems(r.incidents)
      setTotal(r.total)
      setError(null)
    } catch (e) {
      if (current()) setError(e instanceof ApiError ? e.message : 'Could not load incidents.')
    }
  }, [offset, filter, startRequest])

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- load() sets state only after its request returns, never synchronously
    void load()
  }, [load])

  return (
    <>
      <div className="row">
        <PageIcon src={brand.icons.warning} />
        <h1>Incidents</h1>
        <span className="spacer" />
        <label className="inline-label">
          Show{' '}
          <select value={filter} onChange={(e) => { setOffset(0); setFilter(e.target.value as typeof filter) }}>
            <option value="">All</option>
            <option value="open">Ongoing</option>
            <option value="resolved">Resolved</option>
          </select>
        </label>
      </div>
      <p>
        An incident starts when an outage is confirmed by consecutive failed checks and ends when the site has recovered. Post updates on an incident
        to tell visitors to your status pages what is happening.
      </p>

      {isOwner && drafts && <AIDraftsSetting state={drafts} onChange={setDrafts} />}
      {isOwner && analysis && <AIAnalysisSetting state={analysis} onChange={setAnalysis} />}

      {error && <Alert>{error}</Alert>}
      {items === null && !error && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading incidents…</p>}
      {items?.length === 0 && (
        <section className="card empty">
          <h2>{filter ? 'No incidents match' : 'No incidents to report'}</h2>
          <p>When a confirmed outage occurs you’ll see its timeline here, and HawkEye will alert your destinations.</p>
        </section>
      )}
      {items && items.length > 0 && (
        <div className="table-wrap">
          <table>
            <caption className="sr-only">Incidents, newest first</caption>
            <thead>
              <tr><th>Monitor</th><th>Status</th><th>Started</th><th>Duration</th><th>Cause</th><th>Updates</th></tr>
            </thead>
            <tbody>
              {items.map((i) => {
                const n = i.update_count ?? 0
                const shown = open === i.id
                const toggle = () => setOpen(shown ? null : i.id)
                return (
                  <Fragment key={i.id}>
                    <tr>
                      <td><Link to={`/monitors/${i.monitor_id}`}>{i.monitor_name}</Link></td>
                      <td>
                        <IncidentStatus status={i.status} />
                        {i.alerts_paused && <>{' '}<small className="hint" title="It was flapping: one “flapping” alert covered this outage">· no alert (flapping)</small></>}
                        {i.stopped_reason === 'plan' && <>{' '}<small className="hint">· Monitoring stopped: TCP monitors need a paid plan</small></>}
                        {i.before_stats_reset && <>{' '}<small className="hint" title="Its monitor's stats were reset after it ended, so the monitor's page and public pages leave it out">· Before stats reset</small></>}
                      </td>
                      <td><StartedAt iso={i.started_at} /></td>
                      <td>{formatDuration(i.duration_seconds)}</td>
                      <td>
                        {i.summary ?? (i.cause_category ? CAUSES[i.cause_category] ?? i.cause_category : '—')}
                        {i.has_snapshot && (
                          <>
                            {' '}
                            <DetailsToggle id={i.id} shown={shown} onToggle={toggle} nowrap>What HawkEye saw</DetailsToggle>
                          </>
                        )}
                        {(i.related_count ?? 0) > 0 && (
                          <>
                            {' '}
                            <DetailsToggle id={i.id} shown={shown} onToggle={toggle} nowrap>{i.related_count} related</DetailsToggle>
                          </>
                        )}
                      </td>
                      <td>
                        <DetailsToggle id={i.id} shown={shown} onToggle={toggle} nowrap>
                          {n > 0 ? `${n} update${n === 1 ? '' : 's'}` : isOwner ? 'Add update' : 'None'}
                        </DetailsToggle>
                      </td>
                    </tr>
                    {shown && (
                      <tr className="incident-updates-row" id={`updates-${i.id}`}>
                        <td colSpan={6}>
                          {(i.has_analysis || i.has_snapshot) && (
                            <IncidentAnalysisPanel incidentID={i.id} hasAnalysis={Boolean(i.has_analysis)} setting={analysis} onRequested={reloadAnalysis} />
                          )}
                          {(i.related_count ?? 0) > 0 && <RelatedOutages incidentID={i.id} />}
                          {i.has_snapshot && <FailureSnapshot incidentID={i.id} monitorID={i.monitor_id} />}
                          <IncidentUpdates incident={i} isOwner={isOwner} canDraft={Boolean(drafts?.available && drafts.included && drafts.enabled)}
                            onCountChange={(count) => setItems((all) => all?.map((x) => (x.id === i.id ? { ...x, update_count: count } : x)) ?? all)} />
                          <button type="button" className="linklike disclosure details-hide" aria-controls={`updates-${i.id}`} onClick={() => setOpen(null)}>
                            Hide details<ChevronUpIcon className="disclosure-chevron" aria-hidden="true" />
                          </button>
                        </td>
                      </tr>
                    )}
                  </Fragment>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {total > PAGE_SIZE && (
        <nav className="row" aria-label="Pagination">
          <button disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>Previous</button>
          <span>{offset + 1}–{Math.min(offset + PAGE_SIZE, total)} of {total}</span>
          <button disabled={offset + PAGE_SIZE >= total} onClick={() => setOffset(offset + PAGE_SIZE)}>Next</button>
        </nav>
      )}
    </>
  )
}
