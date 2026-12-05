import { useCallback, useEffect, useState } from 'react'
import { api, ApiError, type AdminOverview, type AdminShadow, type AdminTally } from '../api'
import { NotFoundPage } from './NotFoundPage'

/**
 * The staff page (docs/plan-admin-and-ai-feedback.md). It is linked from nowhere, and the server answers its API with the same 404 as an unknown
 * path to anyone who isn't listed staff with two-factor on: this page then shows the ordinary not-found page, so it looks like any missing page.
 */
export default function AdminPage() {
  const [data, setData] = useState<AdminOverview | null | 'missing'>(null)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    try {
      setData(await api<AdminOverview>('GET', '/admin/overview'))
    } catch (e) {
      if (e instanceof ApiError && (e.status === 404 || e.status === 401)) setData('missing')
      else setError(e instanceof ApiError ? e.message : 'Could not load the staff page.')
    }
  }, [])

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- load() sets state only after its request returns
    void load()
  }, [load])

  // While anything is being sent, check again every few seconds.
  const sending = data !== null && data !== 'missing' && data.waitlist.some((w) => w.announcement && !w.announcement.finished_at)
  useEffect(() => {
    if (!sending) return
    const timer = setInterval(() => void load(), 5000)
    return () => clearInterval(timer)
  }, [sending, load])

  useEffect(() => {
    if (data && data !== 'missing') document.title = 'Staff | HawkEye'
  }, [data])

  if (data === 'missing') return <NotFoundPage />
  if (error) return <main className="container"><p className="error">{error}</p></main>
  if (!data) return <main className="container"><p className="hint" role="status">Loading…</p></main>
  return (
    <main className="container admin-page">
      <meta name="robots" content="noindex" />
      <h1>Staff</h1>
      <Feedback data={data.feedback} />
      <Glance data={data.glance} />
      <Shadow data={data.shadow} />
      <Waitlist data={data.waitlist} onChange={load} />
    </main>
  )
}

const share = (t: AdminTally) => (t.helpful + t.not_helpful === 0 ? '–' : `${Math.round((t.helpful / (t.helpful + t.not_helpful)) * 100)}%`)

function TallyRows({ rows }: { rows: [string, AdminTally][] }) {
  return (
    <>
      {rows.map(([name, t]) => (
        <tr key={name}><th scope="row">{name}</th><td>{t.helpful}</td><td>{t.not_helpful}</td><td>{share(t)}</td></tr>
      ))}
    </>
  )
}

function Feedback({ data }: { data: AdminOverview['feedback'] }) {
  const head = <thead><tr><th scope="col" /><th scope="col">Helpful</th><th scope="col">Not helpful</th><th scope="col">Helpful share</th></tr></thead>
  return (
    <section>
      <h2>AI analysis feedback</h2>
      <div className="table-wrap"><table>{head}<tbody><TallyRows rows={[['Last 30 days', data.last_30_days], ['All time', data.all_time]]} /></tbody></table></div>
      <h3>By category</h3>
      <div className="table-wrap"><table>{head}<tbody><TallyRows rows={Object.entries(data.by_category)} /></tbody></table></div>
      <h3>By confidence</h3>
      <div className="table-wrap"><table>{head}<tbody><TallyRows rows={Object.entries(data.by_confidence)} /></tbody></table></div>
      <h3>Latest “not helpful”</h3>
      {data.misses.length === 0 && <p className="hint">None yet.</p>}
      {data.misses.map((m, i) => (
        <article key={i} className="card admin-miss">
          <p><time dateTime={m.at}>{new Date(m.at).toLocaleString()}</time> · <code>{m.org}</code> · {m.category} · {m.confidence} confidence · {m.model}</p>
          <p><strong>{m.likely_cause}</strong></p>
          {m.evidence.length > 0 && <ul>{m.evidence.map((e, j) => <li key={j}>{e}</li>)}</ul>}
          <p>Next step: {m.next_step}</p>
          <p>Reason: {m.reason || 'none given'}{m.note && <> · “{m.note}”</>}</p>
          <details><summary>Facts it was given</summary><pre>{JSON.stringify(m.facts, null, 2)}</pre></details>
        </article>
      ))}
    </section>
  )
}

function Glance({ data }: { data: AdminOverview['glance'] }) {
  return (
    <section>
      <h2>At a glance</h2>
      <dl className="admin-glance">
        <dt>Organizations</dt><dd>{data.organizations}</dd>
        <dt>Paying</dt><dd>{Object.entries(data.paying_by_plan).map(([plan, n]) => `${plan} ${n}`).join(', ') || 'none'}</dd>
        <dt>Incidents, last 7 days</dt><dd>{data.incidents_last_7_days}</dd>
        <dt>AI analyses, last 30 days</dt><dd>{data.analyses_last_30_days}</dd>
      </dl>
      <div className="table-wrap">
        <table>
          <thead><tr><th scope="col">Monitor kind</th><th scope="col">Checking</th><th scope="col">Paused</th></tr></thead>
          <tbody>
            {Object.entries(data.monitors).map(([kind, c]) => <tr key={kind}><th scope="row">{kind}</th><td>{c.active}</td><td>{c.paused}</td></tr>)}
          </tbody>
        </table>
      </div>
    </section>
  )
}

/** The share of monitors that must be under 2 shadow slowdowns a month before "slower than usual" alerts are released (admin.ReleaseBar). */
const releaseBar = 0.95

function Shadow({ data }: { data: AdminShadow }) {
  const baselines = Object.entries(data.baselines).map(([status, n]) => `${status} ${n}`).join(', ') || 'none'
  if (!data.since) {
    return (
      <section>
        <h2>Slower than usual (shadow mode)</h2>
        <p className="hint">Shadow mode hasn’t started. Baselines: {baselines}.</p>
      </section>
    )
  }
  const under = data.under_two_a_month
  const verdict = under === null ? 'Too early to tell (less than a day).' : under >= releaseBar ? 'Meets the release bar.' : 'Below the release bar: tune before release.'
  return (
    <section>
      <h2>Slower than usual (shadow mode)</h2>
      <p>
        {under === null ? '–' : `${Math.round(under * 1000) / 10}%`} of {data.monitors} monitors would get fewer than 2 alerts a month
        (the bar is {releaseBar * 100}%). <strong>{verdict}</strong>
      </p>
      <dl className="admin-glance">
        <dt>Covers</dt><dd>{data.days.toFixed(1)} days, since {new Date(data.since).toLocaleDateString()}</dd>
        <dt>Baselines</dt><dd>{baselines}</dd>
        <dt>Would have alerted</dt><dd>{data.opened}</dd>
        <dt>Still open</dt><dd>{data.open}</dd>
        <dt>Lasted 30 minutes or more</dt><dd>{data.lasted_half_hour}</dd>
        <dt>Overlapped an outage</dt><dd>{data.with_outage}</dd>
        <dt>New normal after a week</dt><dd>{data.new_normal}</dd>
      </dl>
      {data.top.length > 0 && (
        <div className="table-wrap">
          <table>
            <thead><tr><th scope="col">Organization</th><th scope="col">Monitor kind</th><th scope="col">Would have alerted</th></tr></thead>
            <tbody>
              {data.top.map((m, i) => <tr key={i}><th scope="row"><code>{m.org}</code></th><td>{m.kind}</td><td>{m.count}</td></tr>)}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

function Waitlist({ data, onChange }: { data: AdminOverview['waitlist']; onChange: () => Promise<void> }) {
  return (
    <section>
      <h2>Feature waitlist</h2>
      <div className="table-wrap">
        <table>
          <thead><tr><th scope="col">Feature</th><th scope="col">Confirmed</th><th scope="col">Pending</th><th scope="col">Customers</th><th scope="col">Launch</th></tr></thead>
          <tbody>
            {data.map((w) => (
              <tr key={w.key}>
                <th scope="row">{w.name}</th><td>{w.confirmed}</td><td>{w.pending}</td><td>{w.customers}</td>
                <td><Announce feature={w.key} announcement={w.announcement} onChange={onChange} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}

function Announce({ feature, announcement, onChange }: { feature: string; announcement: AdminOverview['waitlist'][number]['announcement']; onChange: () => Promise<void> }) {
  const [preview, setPreview] = useState<{ recipients: number; subject: string; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  if (announcement) {
    return announcement.finished_at
      ? <>Announced on {new Date(announcement.announced_at).toLocaleDateString()}: {announcement.sent} sent, {announcement.failed} failed</>
      : <span role="status">Sending: {announcement.sent + announcement.failed} of {announcement.recipients}</span>
  }
  async function open() {
    setBusy(true)
    setError(null)
    try {
      setPreview(await api('GET', `/admin/waitlist/${feature}/announcement`))
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Could not load the preview.')
    } finally {
      setBusy(false)
    }
  }
  async function send(recipients: number) {
    setBusy(true)
    setError(null)
    try {
      await api('POST', `/admin/waitlist/${feature}/announcement`, { recipients })
      setPreview(null)
      await onChange()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'That did not work. Try again.')
    } finally {
      setBusy(false)
    }
  }
  if (!preview) {
    return <>
      <button type="button" onClick={() => void open()} disabled={busy}>Announce launch</button>
      {error && <small className="error"> {error}</small>}
    </>
  }
  return (
    <div className="admin-announce">
      <p><strong>{preview.subject}</strong></p>
      <p className="hint">{preview.text}</p>
      <button type="button" onClick={() => void send(preview.recipients)} disabled={busy}>
        Send to {preview.recipients} {preview.recipients === 1 ? 'person' : 'people'}
      </button>{' '}
      <button type="button" className="linklike" onClick={() => setPreview(null)}>Cancel</button>
      {error && <small className="error"> {error}</small>}
    </div>
  )
}
