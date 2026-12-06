import { useEffect, useState } from 'react'
import { api, ApiError, type ClientLinkPage as Page } from '../api'
import { Alert } from '../components/Alert'
import { UpdateStatusBadge } from '../components/UpdateStatusBadge'
import { formatDuration, formatMs, formatRunTime, statusUptime } from '../format'

// A client view-only link (docs/plan-client-links.md): /client#<token>. The token is in the fragment, which the browser never sends to any
// server (requests, referrers, access logs, analytics); this page reads it and asks the API with ?token=, which the access log redacts.

const OVERALL: Record<Page['overall'], string> = {
  operational: '✔ Everything is up',
  partial_outage: '✖ Something is down',
  major_outage: '✖ Everything is down',
  maintenance: '🛠 Scheduled maintenance in progress',
}

const BANNER: Record<Page['overall'], 'success' | 'error' | 'info'> = {
  operational: 'success',
  partial_outage: 'error',
  major_outage: 'error',
  maintenance: 'info',
}

// Full class names so the CSS generator can see them.
const STATE: Record<Page['monitors'][number]['state'], { text: string; cls: string }> = {
  up: { text: '✔ Online', cls: 'd-badge d-badge-soft d-badge-success' },
  down: { text: '✖ Offline', cls: 'd-badge d-badge-soft d-badge-error' },
  maintenance: { text: '🛠 Maintenance', cls: 'd-badge d-badge-soft d-badge-info' },
  paused: { text: 'Paused', cls: 'd-badge d-badge-soft d-badge-ghost' },
  unknown: { text: 'No recent data', cls: 'd-badge d-badge-soft d-badge-ghost' },
}

const KIND: Record<Page['monitors'][number]['kind'], string> = {
  website: 'Website or API',
  heartbeat: 'Scheduled job',
  dns: 'DNS record',
  tcp: 'Network service',
  workflow: 'Multi-step API check',
}

const PERIODS: [string, string][] = [['24h', '24 hours'], ['7d', '7 days'], ['30d', '30 days'], ['90d', '90 days']]

/** What a monitor's 30-day average measures, and how to show it. */
function averageLine(m: Page['monitors'][number]): string | null {
  if (m.avg_ms == null) return null
  if (m.kind === 'heartbeat') return `Average run time ${formatRunTime(m.avg_ms)}`
  return `${m.kind === 'dns' ? 'Average lookup time' : 'Average response time'} ${formatMs(m.avg_ms)}`
}

/** The token from the address's fragment, or "" (an address with nothing after #). */
function tokenFromHash(hash: string): string {
  return decodeURIComponent(hash.replace(/^#/, '')).trim()
}

const when = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
const monthName = (m: string) => new Date(`${m}-01T12:00:00Z`).toLocaleDateString('en-US', { month: 'long', year: 'numeric', timeZone: 'UTC' })
const shortMonth = (m: string) => new Date(`${m}-01T12:00:00Z`).toLocaleDateString('en-US', { month: 'short', year: 'numeric', timeZone: 'UTC' })

function tipEdge(i: number, n: number): string {
  if (i < n / 3) return ' tip-start'
  if (i >= (2 * n) / 3) return ' tip-end'
  return ''
}

export function ClientLinkPage() {
  const [token] = useState(() => tokenFromHash(window.location.hash))
  const [data, setData] = useState<Page | null>(null)
  const [state, setState] = useState<'loading' | 'missing' | 'error' | 'ok'>(token ? 'loading' : 'missing')

  useEffect(() => {
    if (!token) return
    let live = true
    api<{ client_link: Page }>('GET', `/public/client?token=${encodeURIComponent(token)}`)
      .then((r) => {
        if (!live) return
        setData(r.client_link)
        setState('ok')
      })
      .catch((e) => {
        if (live) setState(e instanceof ApiError && e.status === 404 ? 'missing' : 'error')
      })
    return () => {
      live = false
    }
  }, [token])

  useEffect(() => {
    if (data) document.title = `${data.name}: monitoring`
  }, [data])

  if (state === 'loading') return <p role="status" className="center"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading…</p>
  if (state === 'missing') {
    return (
      <main className="status-wrap">
        <h1>This link isn’t available</h1>
        <p>It may have been replaced or turned off. Ask whoever sent it to you for a new one.</p>
      </main>
    )
  }
  if (state === 'error' || !data) return <main className="status-wrap"><Alert>This page could not be loaded. Try again in a moment.</Alert></main>

  const q = `token=${encodeURIComponent(token)}`
  const ongoing = data.incidents.filter((i) => !i.resolved_at).length
  return (
    <main className="status-wrap client-page">
      <section className="d-hero status-hero">
        <div className="d-hero-content">
          {data.logo_url && <img className="status-logo" src={`${data.logo_url}&${q}`} alt="" />}
          <div>
            <h1>{data.name}</h1>
            <p>Monitoring by {data.organization}</p>
          </div>
        </div>
      </section>

      {data.monitors.length === 0 ? (
        <p className="client-empty">Nothing is being monitored here yet. {data.organization} will add your sites and services.</p>
      ) : (
        <>
          <Alert tone={BANNER[data.overall]} role="status">
            <strong>{OVERALL[data.overall]}</strong>
            {ongoing > 0 && <> · {ongoing} ongoing incident{ongoing === 1 ? '' : 's'}</>}
          </Alert>

          {data.monitors.map((m) => {
            const known = m.days.filter((d) => d.status !== 'none')
            const average = averageLine(m)
            return (
              <section key={m.id} className="status-row client-monitor" aria-label={m.name}>
                <div className="head">
                  <span>
                    {m.name}
                    <span className="hint client-kind"> · {KIND[m.kind]}</span>
                  </span>
                  <span className={STATE[m.state].cls}>{STATE[m.state].text}</span>
                </div>
                <dl className="client-uptime">
                  {PERIODS.filter(([k]) => k in m.uptime).map(([k, label]) => (
                    <div key={k}>
                      <dt>{label}</dt>
                      <dd>{m.uptime[k] == null ? '—' : statusUptime(m.uptime[k]!)}</dd>
                    </div>
                  ))}
                </dl>
                <div className="status-bars" role="img"
                  aria-label={`Daily uptime for the last ${data.history_days} days: ${known.length} days with data, ${known.filter((d) => d.status === 'down').length} days with an outage`}>
                  {m.days.map((d, i) => (
                    <span key={d.date} className={`d-tooltip${tipEdge(i, m.days.length)}`} data-tip={`${d.date}: ${d.uptime_percent === null ? 'no data' : `${statusUptime(d.uptime_percent)} uptime`}`}>
                      <span className={d.status} />
                    </span>
                  ))}
                </div>
                <div className="scale" aria-hidden="true"><span>{data.history_days} days ago</span><span>Today</span></div>
                {average && <p className="hint client-average">{average} over the last 30 days</p>}
              </section>
            )
          })}

          <h2>Incidents</h2>
          {data.incidents.length === 0 ? (
            <p className="hint">No incidents in the last {data.history_days} days.</p>
          ) : (
            <ul className="incident-list">
              {data.incidents.map((i) => (
                <li key={`${i.monitor_id}-${i.started_at}`}>
                  <strong>{i.monitor}</strong>
                  {i.cause && <span className="client-cause"> · {i.cause}</span>}
                  <div className="hint">
                    {i.resolved_at
                      ? `${when(i.started_at)} to ${when(i.resolved_at)} (${formatDuration(Math.max(1, Math.round((Date.parse(i.resolved_at) - Date.parse(i.started_at)) / 1000)))})`
                      : `Since ${when(i.started_at)} (ongoing)`}
                  </div>
                  {/* Plain text from the agency: React shows it as text, so nothing in it can become markup or a link. */}
                  {i.updates.length > 0 && (
                    <ol className="update-list" aria-label={`Updates on ${i.monitor}, newest first`}>
                      {i.updates.map((u) => (
                        <li key={`${u.posted_at}-${u.status}`}>
                          <div className="update-head"><UpdateStatusBadge status={u.status} /><time dateTime={u.posted_at}>{when(u.posted_at)}</time></div>
                          <p className="update-message">{u.message}</p>
                        </li>
                      ))}
                    </ol>
                  )}
                </li>
              ))}
            </ul>
          )}

          {data.reports.length > 0 && (
            <>
              <h2>Monthly reports</h2>
              <div className="table-wrap">
                <table className="client-reports">
                  <caption className="sr-only">Monthly uptime reports to download, by monitor and month</caption>
                  <thead>
                    <tr><th scope="col">Monitor</th>{data.reports.map((r) => <th key={r} scope="col"><abbr title={monthName(r)}>{shortMonth(r)}</abbr></th>)}</tr>
                  </thead>
                  <tbody>
                    {data.monitors.map((m) => (
                      <tr key={m.id}>
                        <th scope="row">{m.name}</th>
                        {data.reports.map((r) => (
                          <td key={r}>
                            <a href={`/api/v1/public/client/reports/${m.id}/${r}?${q}`} download>
                              PDF<span className="sr-only">, {m.name}, {monthName(r)}</span>
                            </a>
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </>
      )}

      <p className="hint client-private">
        This page is private: anyone with its address can see it, and it isn’t listed or searchable. Ask {data.organization} if it should be replaced.
      </p>
      <p className="hint">Updated {when(data.generated_at)}{data.powered_by && <> · Powered by <a href="/">HawkEye</a></>}</p>
    </main>
  )
}
