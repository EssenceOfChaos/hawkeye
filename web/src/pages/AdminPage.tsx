import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { limitName } from '../accountLimits'
import { StackedTable } from '../components/StackedTable'
import { api, ApiError, type AdminAccount, type AdminOverview, type AdminShadow, type AdminTally, type AgentAdvisory } from '../api'
import { serviceName } from '../imports'
import { NotFoundPage } from './NotFoundPage'

/**
 * The staff page (docs/plan-admin-and-ai-feedback.md). It is linked from nowhere, and the server answers its API with the same 404 as an unknown
 * path to anyone who isn't listed staff with two-factor on: this page then shows the ordinary not-found page, so it looks like any missing page.
 */
export default function AdminPage() {
  const [data, setData] = useState<AdminOverview | null | 'missing'>(null)
  const [error, setError] = useState<string | null>(null)
  const [loadedAt, setLoadedAt] = useState<Date | null>(null)

  const load = useCallback(async () => {
    try {
      setData(await api<AdminOverview>('GET', '/admin/overview'))
      setLoadedAt(new Date())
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
  const sending = data !== null && data !== 'missing' &&
    (data.waitlist.some((w) => w.announcement && !w.announcement.finished_at) || data.agent_advisories.some((a) => !a.finished_at))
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
      <header className="admin-head">
        <div>
          <h1>Staff</h1>
          <p className="hint">Only listed staff with two-factor sign-in can open this page. Customers appear by the start of their organization’s ID, never by name or address.</p>
        </div>
        <div className="admin-reload">
          {loadedAt && <span className="hint">Loaded at {loadedAt.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</span>}
          <button type="button" onClick={() => void load()}>Reload</button>
        </div>
      </header>
      <nav className="admin-nav" aria-label="Staff page sections">
        <a href="#glance">At a glance</a>
        <a href="#shadow">Slower than usual</a>
        <a href="#feedback">AI feedback</a>
        <a href="#waitlist">Waitlist</a>
        <a href="#imports">Import gaps</a>
        <a href="#agent-advisories">Agent security notices</a>
        <a href="#account-limits">Account limits</a>
      </nav>
      <Glance data={data.glance} />
      <Shadow data={data.shadow} />
      <Feedback data={data.feedback} />
      <Waitlist data={data.waitlist} onChange={load} />
      <ImportGaps data={data.imports} />
      <AgentAdvisories data={data.agent_advisories} onChange={load} />
      <AccountLimits data={data.account_limits} onChange={load} />
    </main>
  )
}

const percent = (share: number) => `${Math.round(share * 1000) / 10}%`
const share = (t: AdminTally) => (t.helpful + t.not_helpful === 0 ? '–' : `${Math.round((t.helpful / (t.helpful + t.not_helpful)) * 100)}%`)

/** A thin bar split in two, for a share at a glance. Decorative: the numbers beside it say the same. */
function Split({ a, b, className }: { a: number; b: number; className: string }) {
  const total = a + b
  return (
    <span className={`admin-split ${className}`} aria-hidden="true">
      {total > 0 && <span style={{ width: `${(a / total) * 100}%` }} />}
    </span>
  )
}

function TallyRows({ rows }: { rows: [string, AdminTally][] }) {
  return (
    <>
      {rows.map(([name, t]) => (
        <tr key={name}>
          <th scope="row">{name.replaceAll('_', ' ')}</th>
          <td className="num">{t.helpful}</td>
          <td className="num">{t.not_helpful}</td>
          <td className="num">{share(t)}</td>
          <td className="admin-bar-cell"><Split a={t.helpful} b={t.not_helpful} className="admin-split-votes" /></td>
        </tr>
      ))}
    </>
  )
}

function TallyTable({ caption, rows }: { caption: string; rows: [string, AdminTally][] }) {
  return (
    <div className="table-wrap">
      <table className="admin-table">
        <caption>{caption}</caption>
        <thead><tr><th scope="col" /><th scope="col" className="num">Helpful</th><th scope="col" className="num">Not helpful</th><th scope="col" className="num">Helpful share</th><th scope="col"><span className="sr-only">Split</span></th></tr></thead>
        <tbody>{rows.length ? <TallyRows rows={rows} /> : <tr><td colSpan={5} className="hint">No votes yet.</td></tr>}</tbody>
      </table>
    </div>
  )
}

function Feedback({ data }: { data: AdminOverview['feedback'] }) {
  return (
    <section id="feedback" className="admin-section">
      <h2>AI analysis feedback</h2>
      <TallyTable caption="All votes" rows={[['Last 30 days', data.last_30_days], ['All time', data.all_time]]} />
      <div className="admin-columns">
        <TallyTable caption="By category" rows={Object.entries(data.by_category)} />
        <TallyTable caption="By confidence" rows={Object.entries(data.by_confidence)} />
      </div>
      <h3>Latest “not helpful”</h3>
      {data.misses.length === 0 && <p className="hint">None yet.</p>}
      <div className="admin-misses">
        {data.misses.map((m, i) => (
          <article key={i} className="admin-miss">
            <p className="admin-miss-meta">
              <time dateTime={m.at}>{new Date(m.at).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}</time>
              <code>{m.org}</code>
              <span className="admin-pill">{m.category.replaceAll('_', ' ')}</span>
              <span className="admin-pill">{m.confidence} confidence</span>
              <span className="hint">{m.model}</span>
            </p>
            <p className="admin-miss-cause">{m.likely_cause}</p>
            {m.evidence.length > 0 && <ul>{m.evidence.map((e, j) => <li key={j}>{e}</li>)}</ul>}
            <p>Next step: {m.next_step}</p>
            <p className="admin-miss-verdict">Reason: {m.reason ? m.reason.replaceAll('_', ' ') : 'none given'}{m.note && <> (“{m.note}”)</>}</p>
            <details><summary>Facts it was given</summary><pre>{JSON.stringify(m.facts, null, 2)}</pre></details>
          </article>
        ))}
      </div>
    </section>
  )
}

function Glance({ data }: { data: AdminOverview['glance'] }) {
  const paying = Object.entries(data.paying_by_plan)
  const kinds = Object.entries(data.monitors).sort(([, a], [, b]) => b.active + b.paused - (a.active + a.paused))
  return (
    <section id="glance" className="admin-section">
      <h2>At a glance</h2>
      <dl className="admin-stats">
        <div><dt>Organizations</dt><dd>{data.organizations}</dd></div>
        <div>
          <dt>Paying</dt>
          <dd>{paying.reduce((n, [, c]) => n + c, 0)}</dd>
          <dd className="admin-stat-detail">{paying.map(([plan, n]) => `${n} ${plan}`).join(', ') || 'none yet'}</dd>
        </div>
        <div><dt>Incidents, last 7 days</dt><dd>{data.incidents_last_7_days}</dd></div>
        <div><dt>AI analyses, last 30 days</dt><dd>{data.analyses_last_30_days}</dd></div>
      </dl>
      <div className="table-wrap">
        <table className="admin-table">
          <thead><tr><th scope="col">Monitor kind</th><th scope="col" className="num">Checking</th><th scope="col" className="num">Paused</th><th scope="col"><span className="sr-only">Split</span></th></tr></thead>
          <tbody>
            {kinds.map(([kind, c]) => (
              <tr key={kind}>
                <th scope="row">{kind}</th><td className="num">{c.active}</td><td className="num">{c.paused}</td>
                <td className="admin-bar-cell"><Split a={c.active} b={c.paused} className="admin-split-monitors" /></td>
              </tr>
            ))}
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
      <section id="shadow" className="admin-section">
        <h2>Slower than usual (shadow mode)</h2>
        <p className="hint">Shadow mode hasn’t started. Baselines: {baselines}.</p>
      </section>
    )
  }
  const under = data.under_two_a_month
  const state = under === null ? 'early' : under >= releaseBar ? 'met' : 'below'
  const verdict = { early: 'Too early to tell (less than a day).', met: 'Meets the release bar.', below: 'Below the release bar: tune before release.' }[state]
  const facts: [string, number][] = [
    ['Would have alerted', data.opened], ['Still open', data.open], ['Lasted 30 minutes or more', data.lasted_half_hour],
    ['Overlapped an outage', data.with_outage], ['New normal after a week', data.new_normal],
  ]
  return (
    <section id="shadow" className="admin-section admin-shadow" data-state={state}>
      <h2>Slower than usual (shadow mode)</h2>
      <div className="admin-gauge">
        <p className="admin-gauge-value">{under === null ? '–' : percent(under)}</p>
        <div className="admin-gauge-body">
          <p>
            {under === null ? '–' : percent(under)} of {data.monitors} monitors would get fewer than 2 alerts a month
            (the bar is {releaseBar * 100}%). <strong>{verdict}</strong>
          </p>
          <div className="admin-track" role="img"
            aria-label={under === null ? 'Not enough data yet' : `${percent(under)} of monitors are under 2 alerts a month, against a bar of ${releaseBar * 100}%`}>
            {under !== null && <span className="admin-fill" style={{ width: `${under * 100}%` }} />}
            <span className="admin-mark" style={{ left: `${releaseBar * 100}%` }}><span className="admin-mark-label">{releaseBar * 100}% bar</span></span>
          </div>
          <p className="hint">
            Over {data.days.toFixed(1)} days, since {new Date(data.since).toLocaleDateString()}. Baselines: {baselines}.
          </p>
        </div>
      </div>
      <dl className="admin-facts">
        {facts.map(([label, n]) => <div key={label}><dt>{label}</dt><dd>{n}</dd></div>)}
      </dl>
      {data.top.length > 0 && (
        <div className="table-wrap">
          <table className="admin-table">
            <caption>Most shadow slowdowns</caption>
            <thead><tr><th scope="col">Organization</th><th scope="col">Monitor kind</th><th scope="col" className="num">Would have alerted</th></tr></thead>
            <tbody>
              {data.top.map((m, i) => <tr key={i}><th scope="row"><code>{m.org}</code></th><td>{m.kind}</td><td className="num">{m.count}</td></tr>)}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

// ImportGaps shows what other services had that HawkEye couldn't take, by reason: the list of what to build next for people switching.
function ImportGaps({ data }: { data: AdminOverview['imports'] }) {
  const recent = data.last_30_days
  const wider = data.last_90_days
  const [from, setFrom] = useState('')
  const id = (r: { source: string; reason: string }) => `${r.source} ${r.reason}`
  const last30 = new Map(recent.reasons.map((r) => [id(r), r]))
  const zero = { imports: 0, items: 0, moved: 0, left: 0, runs: 0 }
  const services = [...new Set(wider.reasons.map((r) => r.source))].sort()
  return (
    <section id="imports" className="admin-section">
      <h2>Import gaps</h2>
      {wider.previewed === 0 ? (
        <p className="hint">No imports yet.</p>
      ) : (
        <>
          <p className="hint">
            {recent.previewed} previewed, {recent.applied} applied in the last 30 days; {wider.previewed} previewed, {wider.applied} applied in the last 90.
            Each row counts the imports a reason came up in, its items, how many of those moved anyway or were left behind, and, for browser and
            multi-step checks, how often they ran in a month.
          </p>
          <label className="row">
            Moved from
            <select value={from} onChange={(e) => setFrom(e.target.value)}>
              <option value="">Every service</option>
              {services.map((s) => <option key={s} value={s}>{serviceName(s)}</option>)}
            </select>
          </label>
          <div className="table-wrap">
            <table className="admin-table">
              <thead>
                <tr><td colSpan={2} /><th scope="colgroup" colSpan={5}>Last 30 days</th><th scope="colgroup" colSpan={5}>Last 90 days</th></tr>
                <tr>
                  <th scope="col">Reason</th>
                  <th scope="col">From</th>
                  {[30, 90].flatMap((d) => ['Imports', 'Items', 'Moved', 'Left', 'Runs'].map((h) => <th key={`${d}${h}`} scope="col" className="num">{h}</th>))}
                </tr>
              </thead>
              <tbody>
                {wider.reasons.filter((r) => from === '' || r.source === from).map((r) => {
                  const last = last30.get(id(r)) ?? zero
                  return (
                    <tr key={id(r)}>
                      <th scope="row"><code>{r.reason}</code></th>
                      <td>{serviceName(r.source)}</td>
                      {[last, r].flatMap((c, i) => [c.imports, c.items, c.moved, c.left, c.runs].map((n, j) => <td key={`${i}${j}`} className="num">{n.toLocaleString('en-US')}</td>))}
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
    </section>
  )
}

function Waitlist({ data, onChange }: { data: AdminOverview['waitlist']; onChange: () => Promise<void> }) {
  return (
    <section id="waitlist" className="admin-section">
      <h2>Feature waitlist</h2>
      <div className="table-wrap">
        <table className="admin-table admin-waitlist">
          <thead><tr><th scope="col">Feature</th><th scope="col" className="num">Confirmed</th><th scope="col" className="num">Pending</th><th scope="col" className="num">Customers</th><th scope="col">Launch</th></tr></thead>
          <tbody>
            {data.map((w) => (
              <tr key={w.key}>
                <th scope="row">{w.name}</th><td className="num">{w.confirmed}</td><td className="num">{w.pending}</td><td className="num">{w.customers}</td>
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

interface AdvisoryPreview { organizations: number; recipients: number; subject: string; text: string }

/**
 * Security notices about the private location agent (docs/plan-private-locations.md): the Terms promise to notify affected customers of
 * material vulnerabilities. A notice goes to the owner of every organization with an agent older than the fixed version, or one that
 * hasn't reported a version yet, and names that organization's outdated agents.
 */
function AgentAdvisories({ data, onChange }: { data: AgentAdvisory[]; onChange: () => Promise<void> }) {
  const [title, setTitle] = useState('')
  const [details, setDetails] = useState('')
  const [fixedVersion, setFixedVersion] = useState('')
  const [preview, setPreview] = useState<AdvisoryPreview | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const sendingNow = data.some((a) => !a.finished_at)
  const draft = { title, details, fixed_version: fixedVersion }

  function message(e: unknown, fallback: string) {
    if (!(e instanceof ApiError)) return fallback
    const fields = (e.details as { fields?: Record<string, string> } | undefined)?.fields
    if (!fields) return e.message
    const names: Record<string, string> = { title: 'Title', details: 'Details', fixed_version: 'Fixed in version' }
    return Object.entries(fields).map(([f, why]) => `${names[f] ?? f} ${why}.`).join(' ')
  }
  async function showPreview(ev: FormEvent) {
    ev.preventDefault()
    setBusy(true)
    setError(null)
    try {
      setPreview(await api<AdvisoryPreview>('POST', '/admin/agent-advisories/preview', draft))
    } catch (e) {
      setError(message(e, 'Could not load the preview.'))
    } finally {
      setBusy(false)
    }
  }
  async function send(recipients: number) {
    setBusy(true)
    setError(null)
    try {
      await api('POST', '/admin/agent-advisories', { ...draft, recipients })
      setPreview(null)
      setTitle('')
      setDetails('')
      setFixedVersion('')
      await onChange()
    } catch (e) {
      setError(message(e, 'That did not work. Try again.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section id="agent-advisories" className="admin-section">
      <h2>Agent security notices</h2>
      <p className="hint">
        For a vulnerability in the private location agent, after the fixed version is released. It emails the owner of every organization with an agent
        older than that version (or none reported yet), naming its outdated agents. Owners can’t turn these off, so use it only for security fixes.
      </p>
      {preview ? (
        <div className="admin-advisory">
          <p>
            Goes to <strong>{preview.recipients} {preview.recipients === 1 ? 'owner' : 'owners'}</strong> of {preview.organizations}{' '}
            {preview.organizations === 1 ? 'organization' : 'organizations'}. Each email names that organization’s own agents; this one shows an example.
          </p>
          <p><strong>{preview.subject}</strong></p>
          <pre className="admin-advisory-text">{preview.text}</pre>
          <div>
            <button type="button" onClick={() => void send(preview.recipients)} disabled={busy || preview.recipients === 0}>
              Send to {preview.recipients} {preview.recipients === 1 ? 'owner' : 'owners'}
            </button>{' '}
            <button type="button" className="linklike" onClick={() => setPreview(null)}>Edit</button>
          </div>
          {preview.recipients === 0 && <p className="hint">Every agent already reports this version or later: there is nobody to tell.</p>}
        </div>
      ) : (
        <form className="admin-advisory" onSubmit={(ev) => void showPreview(ev)}>
          <label>Title<input value={title} onChange={(ev) => setTitle(ev.target.value)} maxLength={100} required /></label>
          <label>
            Details
            <textarea value={details} onChange={(ev) => setDetails(ev.target.value)} maxLength={2000} rows={6} required />
            <small className="hint">What was wrong, who could exploit it and how, and whether there’s any sign it was used. A blank line starts a new paragraph.</small>
          </label>
          <label>Fixed in version<input value={fixedVersion} onChange={(ev) => setFixedVersion(ev.target.value)} placeholder="1.0.3" required /></label>
          <div><button type="submit" disabled={busy || sendingNow}>Preview</button></div>
          {sendingNow && <p className="hint">The last notice is still being sent.</p>}
        </form>
      )}
      {error && <p className="error" role="alert">{error}</p>}
      {data.length > 0 && (
        <div className="table-wrap">
          <table className="admin-table">
            <caption className="sr-only">Notices sent</caption>
            <thead><tr><th scope="col">Sent</th><th scope="col">Title</th><th scope="col">Fixed in</th><th scope="col">Emails</th></tr></thead>
            <tbody>
              {data.map((a) => (
                <tr key={a.id}>
                  <td>{new Date(a.created_at).toLocaleDateString()}</td>
                  <th scope="row">{a.title}</th>
                  <td>{a.fixed_version}</td>
                  <td>
                    {a.finished_at
                      ? <>{a.sent} sent, {a.failed} failed</>
                      : <span role="status">Sending: {a.sent + a.failed} of {a.recipients}</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

const count = (n: number) => n.toLocaleString('en-US')

/**
 * Limits raised for one account when a customer needs more than their plan includes (plans.OwnLimits). An account is found by its owner's email
 * address or its organization ID, both typed by staff, and shown by the start of its ID.
 */
function AccountLimits({ data, onChange }: { data: AdminAccount[]; onChange: () => Promise<void> }) {
  const [account, setAccount] = useState('')
  const [found, setFound] = useState<AdminAccount[] | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function run(what: () => Promise<void>) {
    setBusy(true)
    setError(null)
    try {
      await what()
    } catch (e) {
      const field = e instanceof ApiError ? Object.values(e.fields)[0] : undefined
      setError(field ? `The limit ${field}.` : e instanceof ApiError ? e.message : 'That did not work. Try again.')
    } finally {
      setBusy(false)
    }
  }
  const find = (ev: FormEvent) => {
    ev.preventDefault()
    setFound(null)
    void run(async () => setFound((await api<{ accounts: AdminAccount[] }>('POST', '/admin/account-limits/lookup', { account: account.trim() })).accounts))
  }
  const save = (a: AdminAccount, limit: string, value: number | null) => run(async () => {
    const now = await api<AdminAccount>('POST', '/admin/account-limits', { organization_id: a.id, limit, value })
    setFound((all) => (all ?? []).map((x) => (x.id === now.id ? now : x)))
    await onChange()
  })
  const raised = data.flatMap((a) => a.limits.filter((l) => l.own !== null).map((l) => ({ a, l })))

  return (
    <section id="account-limits" className="admin-section">
      <h2>Account limits</h2>
      <p className="hint">
        Raise a limit for one account above what its plan includes. It applies at once, and it shows in the organization’s security log as a change
        made by HawkEye. An account that changes plan gets the new plan’s limits.
      </p>
      <form className="admin-advisory" onSubmit={find}>
        <label>Owner’s email or organization ID<input value={account} onChange={(ev) => setAccount(ev.target.value)} maxLength={254} autoComplete="off" required /></label>
        <div><button type="submit" disabled={busy}>Find account</button></div>
      </form>
      {found?.length === 0 && <p role="status">No account found. Use the owner’s address: other members don’t match.</p>}
      {found?.map((a) => <AccountLimit key={a.id} account={a} busy={busy} onSave={(limit, value) => void save(a, limit, value)} />)}
      {error && <p className="error" role="alert">{error}</p>}
      {raised.length > 0 && (
        <StackedTable className="admin-stacked">
            <caption>Accounts with a raised limit</caption>
            <thead>
              <tr>
                <th scope="col">Organization</th><th scope="col">Plan</th><th scope="col">Limit</th>
                <th scope="col" className="num">Plan’s</th><th scope="col" className="num">Raised to</th>
              </tr>
            </thead>
            <tbody>
              {raised.map(({ a, l }) => (
                <tr key={`${a.id} ${l.name}`}>
                  <td><code>{a.org}</code></td>
                  <td>{a.plan}</td>
                  <td>{limitName(l.name)}</td>
                  <td className="num">{l.plan === null ? 'None' : count(l.plan)}</td>
                  <td className="num">{count(l.own!)}</td>
                </tr>
              ))}
            </tbody>
        </StackedTable>
      )}
    </section>
  )
}

function AccountLimit({ account: a, busy, onSave }: { account: AdminAccount; busy: boolean; onSave: (limit: string, value: number | null) => void }) {
  const can = a.limits.filter((l) => l.plan !== null)
  const [name, setName] = useState(can[0]?.name ?? '')
  const [value, setValue] = useState('')
  const chosen = can.find((l) => l.name === name)
  const submit = (ev: FormEvent) => {
    ev.preventDefault()
    onSave(name, Number(value))
    setValue('')
  }
  return (
    <div className="admin-account">
      <p role="status">
        <code>{a.org}</code> is on the {a.plan} plan, with {count(a.monitors)} monitor{a.monitors === 1 ? '' : 's'} making {count(a.checks_per_minute)} checks a minute.
      </p>
      <StackedTable className="admin-stacked">
          <caption className="sr-only">Limits of {a.org}</caption>
          <thead>
            <tr><th scope="col">Limit</th><th scope="col" className="num">Plan’s</th><th scope="col" className="num">Raised to</th><th scope="col"><span className="sr-only">Undo</span></th></tr>
          </thead>
          <tbody>
            {a.limits.map((l) => (
              <tr key={l.name}>
                <td>{limitName(l.name)}</td>
                <td className="num">{l.plan === null ? 'None' : count(l.plan)}</td>
                <td className="num">{l.own === null ? '–' : count(l.own)}</td>
                <td>
                  {l.own !== null && (
                    <button type="button" className="linklike" disabled={busy} aria-label={`Use the plan’s limit: ${limitName(l.name)}`} onClick={() => onSave(l.name, null)}>
                      Use the plan’s
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
      </StackedTable>
      <form className="admin-raise" onSubmit={submit}>
        <label>
          Limit to raise
          <select value={name} onChange={(ev) => setName(ev.target.value)}>
            {can.map((l) => <option key={l.name} value={l.name}>{limitName(l.name)}</option>)}
          </select>
        </label>
        <label>
          Raise it to
          <input type="number" min={(chosen?.plan ?? 0) + 1} value={value} onChange={(ev) => setValue(ev.target.value)} required />
        </label>
        <button type="submit" disabled={busy}>Raise limit</button>
      </form>
    </div>
  )
}
