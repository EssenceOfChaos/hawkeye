import { useEffect, useState } from 'react'
import { api, ApiError, type ClientLinkPage as Page } from '../api'
import { Alert } from '../components/Alert'
import { DailyBars } from '../components/DailyBars'
import { UpdateStatusBadge } from '../components/UpdateStatusBadge'
import { formatDuration, formatMs, formatRunTime, statusUptime } from '../format'

// A client view-only link (docs/plan-client-links.md): /client#<token>. The token is in the fragment, which the browser never sends to any
// server (requests, referrers, access logs, analytics); this page reads it and asks the API with ?token=, which the access log redacts.

type Monitor = Page['monitors'][number]
type Incident = Page['incidents'][number]

const nameList = (names: string[]) => (names.length < 2 ? names.join() : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`)

/** The answer to "is everything all right?", naming what isn't while the names still fit on a line. */
function headline(overall: Page['overall'], monitors: Monitor[]): string {
  if (overall === 'operational') return '✔ Everything is up'
  if (overall === 'maintenance') return '🛠 Scheduled maintenance in progress'
  const down = monitors.filter((m) => m.state === 'down')
  if (down.length === 0) return '✖ Something is down'
  if (down.length > 1 && down.length === monitors.length) return '✖ Everything is down'
  if (down.length > 3) return `✖ ${down.length} of ${monitors.length} are down`
  // A website is "down"; a scheduled job or a DNS record isn't, it has a problem.
  const one = down.length === 1
  const says = down.every((m) => m.kind === 'website' || m.kind === 'tcp') ? (one ? 'is down' : 'are down') : one ? 'has a problem' : 'have problems'
  return `✖ ${nameList(down.map((m) => m.name))} ${says}`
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

/** The state's badge. A scheduled job runs on time or fails, as in the app; it is never "online". */
function stateBadge(m: Monitor) {
  const { text, cls } = STATE[m.state]
  if (m.kind !== 'heartbeat') return <span className={cls}>{text}</span>
  return <span className={cls}>{m.state === 'up' ? '✔ On time' : m.state === 'down' ? '✖ Failing' : text}</span>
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
function averageLine(m: Monitor): string | null {
  if (m.avg_ms == null) return null
  if (m.kind === 'heartbeat') return `Average run time ${formatRunTime(m.avg_ms)}`
  return `${m.kind === 'dns' ? 'Average lookup time' : 'Average response time'} ${formatMs(m.avg_ms)}`
}

/** The token from the address's fragment, or "" (an address with nothing after #). */
function tokenFromHash(hash: string): string {
  return decodeURIComponent(hash.replace(/^#/, '')).trim()
}

const when = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
/** "Dec 25, 2026, 1:15 PM to 1:46 PM", with the second date only when it's another day. */
function span(from: string, to: string): string {
  const sameDay = new Date(from).toDateString() === new Date(to).toDateString()
  return `${when(from)} to ${sameDay ? new Date(to).toLocaleTimeString([], { timeStyle: 'short' }) : when(to)}`
}

const seconds = (from: string, to: string) => Math.max(1, Math.round((Date.parse(to) - Date.parse(from)) / 1000))

const monthName = (m: string) => new Date(`${m}-01T12:00:00Z`).toLocaleDateString('en-US', { month: 'long', year: 'numeric', timeZone: 'UTC' })
const shortMonth = (m: string) => new Date(`${m}-01T12:00:00Z`).toLocaleDateString('en-US', { month: 'short', year: 'numeric', timeZone: 'UTC' })

function IncidentList({ incidents, now }: { incidents: Incident[]; now: string }) {
  return (
    <ul className="incident-list">
      {incidents.map((i) => (
        <li key={`${i.monitor_id}-${i.started_at}`}>
          <strong>{i.monitor}</strong>
          {i.cause && <span className="client-cause"> · {i.cause}</span>}
          <div className="hint">
            {i.resolved_at
              ? `${span(i.started_at, i.resolved_at)} (${formatDuration(seconds(i.started_at, i.resolved_at))})`
              : `Since ${when(i.started_at)} (${formatDuration(seconds(i.started_at, now))} so far)`}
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
  )
}

// No links to places on this page (#incidents): the address's # part is the token, and such a link would replace it.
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
      <main className="auth">
        <section className="card narrow">
          <h1>This link isn’t available</h1>
          <p>It may have expired, or been replaced or turned off. Check that you copied the whole address, or ask whoever sent it to you for a new one.</p>
        </section>
      </main>
    )
  }
  if (state === 'error' || !data) {
    return (
      <main className="auth">
        <section className="card narrow">
          <h1>This page didn’t load</h1>
          <p>Your link is still fine. Check your connection, then try again.</p>
          <button type="button" onClick={() => window.location.reload()}>Try again</button>
        </section>
      </main>
    )
  }

  const q = `token=${encodeURIComponent(token)}`
  const ongoing = data.incidents.filter((i) => !i.resolved_at)
  const past = data.incidents.filter((i) => i.resolved_at)
  // What has a problem comes first; the rest keep their order (by name).
  const monitors = [...data.monitors].sort((a, b) => Number(b.state === 'down') - Number(a.state === 'down'))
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
            <strong>{headline(data.overall, data.monitors)}</strong>
          </Alert>

          {ongoing.length > 0 && (
            <section aria-labelledby="client-now" className="client-now">
              <h2 id="client-now">Happening now</h2>
              <IncidentList incidents={ongoing} now={data.generated_at} />
            </section>
          )}

          {monitors.map((m) => {
            const average = averageLine(m)
            return (
              <section key={m.id} className="status-row client-monitor" aria-label={m.name}>
                <div className="head">
                  <span>
                    {m.name}
                    <span className="hint client-kind">{KIND[m.kind]}</span>
                  </span>
                  {stateBadge(m)}
                </div>
                <dl className="client-uptime" aria-label="Uptime">
                  {PERIODS.filter(([k]) => k in m.uptime).map(([k, label]) => (
                    <div key={k}>
                      <dt>{label}</dt>
                      <dd>{m.uptime[k] == null ? '—' : statusUptime(m.uptime[k]!)}</dd>
                    </div>
                  ))}
                </dl>
                <DailyBars days={m.days} historyDays={data.history_days} />
                {average && <p className="hint client-average">{average} over the last 30 days</p>}
              </section>
            )
          })}
          {/* The server's bands (dayStatus in internal/clientlinks/view.go). */}
          <div className="client-legend">
            <span>Each bar is one day’s uptime:</span>
            <ul>
              <li><i className="ok" aria-hidden="true" />99.5% or more</li>
              <li><i className="degraded" aria-hidden="true" />95% to 99.5%</li>
              <li><i className="down" aria-hidden="true" />Below 95%</li>
              <li><i aria-hidden="true" />No data</li>
            </ul>
          </div>

          <section aria-labelledby="client-past">
            <h2 id="client-past">Past incidents</h2>
            {past.length === 0
              ? <p className="hint">{ongoing.length > 0 ? 'No other incidents' : 'No incidents'} in the last {data.history_days} days.</p>
              : <IncidentList incidents={past} now={data.generated_at} />}
          </section>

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
