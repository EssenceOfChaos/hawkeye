import { PageNotice } from '../components/PageNotice'
import { MilestoneCard } from '../components/SharePrompt'
import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router'
import { api, ApiError, MAX_TAG_NAME, type BulkAction, type Monitor, type MonitorStatus, type TagSummary, type Usage } from '../api'
import { useLatestRequest } from '../hooks'
import { formatDateTime, formatMoney, timeAgo } from '../format'
import { Alert } from '../components/Alert'
import { brand } from '../brand'
import { PageIcon } from '../components/Brand'
import { Scout } from '../components/Scout'
import { CertBadge } from '../components/Certificate'
import { StatusBadge } from '../components/StatusBadge'
import { TagList } from '../components/Tags'
import { BulkAlertTiming, type AlertTimingChange } from '../components/AlertTiming'
import { useConfirm } from '../components/useConfirm'
import { MaintenanceUntil, MonitorActions } from '../components/MonitorActions'
import { maintenanceAllowed } from '../monitorActions'
import { useAuth } from '../auth'
import { formatPeriod, shortInterval } from '../format'
import { zoneName } from '../heartbeatSchedule'

/** The UptimeRobot import shipped on 2026-12-14; its link is marked New for about two months. */
const UPTIMEROBOT_NEW_UNTIL = Date.parse('2027-02-15T00:00:00Z')

const PAGE_SIZE = 25

function money(cents: number) {
  return cents === 0 ? 'Free' : `${formatMoney(cents)}/month`
}

export function UsagePanel({ usage }: { usage: Usage }) {
  const { monitors_used: used, monitor_limit: limit, plan, next_plan: next, over_limit } = usage
  const atLimit = used >= limit
  return (
    <section className="card" aria-labelledby="usage-h">
      <h2 id="usage-h">{plan.name} plan</h2>
      <p>
        <strong>{used}</strong> of <strong>{limit}</strong> monitors used
      </p>
      <progress max={limit} value={Math.min(used, limit)} aria-label={`${used} of ${limit} monitors used`} />
      {over_limit && (
        <Alert>
          You have more monitors than your plan includes. Nothing was deleted, but you can't add more until you remove{' '}
          {used - limit} or upgrade.
        </Alert>
      )}
      {atLimit && !over_limit && <p role="status">You've used all of your monitors.</p>}
      {atLimit && next && (
        <p>
          {next.name} ({money(next.monthly_price_cents)}) includes {next.max_monitors} monitors and checks every{' '}
          {formatPeriod(next.minimum_check_interval_seconds)}.
        </p>
      )}
    </section>
  )
}

const plural = (n: number) => `${n} monitor${n === 1 ? '' : 's'}`

/** What a finished bulk action did, for the status line. */
const DONE: Record<BulkAction, string> = {
  pause: 'Paused', resume: 'Resumed', delete: 'Deleted', set_interval: 'Changed the interval of',
  add_tags: 'Tagged', remove_tags: 'Removed the tag from', set_alert_timing: 'Changed the alert timing of',
}

type BulkExtra = { check_interval_seconds?: number; tag_ids?: string[] } & AlertTimingChange

/** Acts on the selected monitors. Every action is all or nothing on the server. */
export function BulkBar({ count, tags, minMinutes, onRun, onClear }: {
  count: number
  tags: TagSummary[]
  minMinutes: number
  onRun: (action: BulkAction, extra?: BulkExtra) => void
  onClear: () => void
}) {
  const [minutes, setMinutes] = useState('')
  const [timing, setTiming] = useState(false)
  const [addTag, setAddTag] = useState('')
  const [removeTag, setRemoveTag] = useState('')
  return (
    <div className="bulk-bar" role="region" aria-label="Bulk actions">
      <strong>{plural(count)} selected</strong>
      <button type="button" onClick={() => onRun('pause')}>Pause</button>
      <button type="button" onClick={() => onRun('resume')}>Resume</button>
      {tags.length > 0 && (
        <>
          <select aria-label="Tag to add" value={addTag} onChange={(e) => setAddTag(e.target.value)}>
            <option value="">Add tag…</option>
            {tags.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </select>
          <button type="button" disabled={!addTag} onClick={() => onRun('add_tags', { tag_ids: [addTag] })}>Add</button>
          <select aria-label="Tag to remove" value={removeTag} onChange={(e) => setRemoveTag(e.target.value)}>
            <option value="">Remove tag…</option>
            {tags.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </select>
          <button type="button" disabled={!removeTag} onClick={() => onRun('remove_tags', { tag_ids: [removeTag] })}>Remove</button>
        </>
      )}
      <input type="number" aria-label="Check every (minutes)" title="Website monitors only: a heartbeat's period follows its job's schedule" placeholder="min" min={minMinutes} max={1440} value={minutes}
        onChange={(e) => setMinutes(e.target.value)} />
      <button type="button" disabled={minutes === ''} onClick={() => onRun('set_interval', { check_interval_seconds: Number(minutes) * 60 })}>
        Set interval
      </button>
      <button type="button" aria-expanded={timing} onClick={() => setTiming(!timing)}>Alert timing…</button>
      <button type="button" className="danger" onClick={() => onRun('delete')}>Delete</button>
      <span className="spacer" />
      <button type="button" className="linklike" onClick={onClear}>Clear selection</button>
      {timing && (
        <BulkAlertTiming onCancel={() => setTiming(false)} onApply={(change) => {
          setTiming(false)
          onRun('set_alert_timing', change)
        }} />
      )}
    </div>
  )
}

/** Rename, recolor and delete the organization's tags. */
export function TagManager({ tags, onChanged }: { tags: TagSummary[]; onChanged: () => void }) {
  const [error, setError] = useState<string | null>(null)
  const [name, setName] = useState('')
  const { confirm, dialog } = useConfirm()

  async function run(fn: () => Promise<unknown>) {
    try {
      await fn()
      setError(null)
      onChanged()
    } catch (e) {
      setError(e instanceof ApiError ? (e.fields.name ?? e.fields.color ?? e.message) : 'That did not work. Try again.')
    }
  }

  return (
    <details className="card tag-manager">
      <summary>Manage tags ({tags.length})</summary>
      {error && <Alert>{error}</Alert>}
      {tags.length === 0 && <p className="hint">No tags yet. Tag monitors by client or project to filter the list and change several at once.</p>}
      <ul>
        {tags.map((t) => (
          <li key={t.id}>
            <input type="color" aria-label={`Color of ${t.name}`} defaultValue={t.color ?? '#888888'}
              onBlur={(e) => {
                const v = e.target.value
                if (v !== (t.color ?? '#888888')) void run(() => api('PATCH', `/tags/${t.id}`, { color: v }))
              }} />
            <input aria-label={`Name of ${t.name}`} defaultValue={t.name} maxLength={MAX_TAG_NAME}
              onBlur={(e) => {
                const v = e.target.value.trim()
                if (v && v !== t.name) void run(() => api('PATCH', `/tags/${t.id}`, { name: v }))
              }} />
            <span className="hint">{plural(t.monitor_count)}</span>
            {t.color && (
              <button type="button" className="linklike" onClick={() => void run(() => api('PATCH', `/tags/${t.id}`, { color: null }))}>
                Reset color
              </button>
            )}
            <span className="spacer" />
            <Link to={`/status-pages?share=${t.id}#client-links`} aria-label={`Share ${t.name} with a client`}>Share with a client</Link>
            <button type="button" className="danger" aria-label={`Delete tag ${t.name}`}
              onClick={async () => {
                const links = t.client_links ?? 0
                const ok = await confirm({ title: `Delete the tag “${t.name}”?`, confirmLabel: 'Delete tag', danger: true,
                  message: `Its monitors are kept, without this tag.${links > 0 ? ` ${links === 1 ? '1 client link uses' : `${links} client links use`} this tag and will stop working.` : ''}` })
                if (ok) void run(() => api('DELETE', `/tags/${t.id}`))
              }}>
              Delete
            </button>
          </li>
        ))}
      </ul>
      <form className="kv-row" onSubmit={(e) => {
        e.preventDefault()
        if (name.trim()) void run(async () => {
          await api('POST', '/tags', { name: name.trim() })
          setName('')
        })
      }}>
        <input aria-label="New tag name" placeholder="New tag" maxLength={MAX_TAG_NAME} value={name} onChange={(e) => setName(e.target.value)} />
        <button type="submit" disabled={name.trim() === ''}>Create tag</button>
      </form>
      {dialog}
    </details>
  )
}

/** "3 minutes ago", with the exact date and time on hover. */
function Ago({ iso, now, what }: { iso: string; now: number; what: string }) {
  return <time dateTime={iso} title={`${what}: ${formatDateTime(iso)}`}>{timeAgo(iso, now)}</time>
}

export function MonitorsPage() {
  const [monitors, setMonitors] = useState<Monitor[] | null>(null)
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [usage, setUsage] = useState<Usage | null>(null)
  const [tags, setTags] = useState<TagSummary[]>([])
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const [search, setSearch] = useState('') // query, applied after typing pauses
  const [status, setStatus] = useState<MonitorStatus | ''>('')
  const [tag, setTag] = useState('')
  const [selected, setSelected] = useState<string[]>([])
  const { confirm, dialog } = useConfirm()
  const { organization } = useAuth()
  // Read once: whether the UptimeRobot import is still new enough to be marked so.
  const [uptimeRobotNew] = useState(() => Date.now() < UPTIMEROBOT_NEW_UNTIL)

  // A new filter starts from the first page with nothing selected; these updates are batched, so the list loads once.
  const restart = () => {
    setOffset(0)
    setSelected([])
  }

  useEffect(() => {
    const t = setTimeout(() => {
      const v = query.trim()
      if (v !== search) {
        setSearch(v)
        restart()
      }
    }, 300)
    return () => clearTimeout(t)
  }, [query, search])

  const startRequest = useLatestRequest()
  const load = useCallback(async () => {
    const current = startRequest()
    const params = new URLSearchParams({ limit: String(PAGE_SIZE), offset: String(offset) })
    if (search) params.set('q', search)
    if (status) params.set('status', status)
    if (tag) params.set('tag', tag)
    try {
      const [list, u, t] = await Promise.all([
        api<{ monitors: Monitor[]; total: number }>('GET', `/monitors?${params}`),
        api<{ usage: Usage }>('GET', '/usage'),
        // Tags only add filters and bulk actions; the list still works without them.
        api<{ tags?: TagSummary[] }>('GET', '/tags').catch(() => ({ tags: [] })),
      ])
      if (!current()) return // a newer search, filter or page has been asked for
      setMonitors(list.monitors)
      setTotal(list.total)
      setUsage(u.usage)
      setTags(t.tags ?? [])
      // Keep only selections still on the page.
      setSelected((s) => s.filter((id) => list.monitors.some((m) => m.id === id)))
      setError(null)
    } catch (e) {
      if (current()) setError(e instanceof ApiError ? e.message : 'Could not load monitors.')
    }
  }, [offset, search, status, tag, startRequest])

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- load() sets state only after its request returns, never synchronously
    void load()
  }, [load])

  async function bulk(action: BulkAction, extra: BulkExtra = {}) {
    const n = selected.length
    if (action === 'delete') {
      const ok = await confirm({
        title: `Delete ${plural(n)}?`,
        message: n === 1 ? 'Its monitoring stops and this cannot be undone.' : 'Their monitoring stops and this cannot be undone.',
        confirmLabel: n === 1 ? 'Delete monitor' : `Delete ${n} monitors`,
        danger: true,
      })
      if (!ok) return
    }
    setNotice(null)
    try {
      await api('POST', '/monitors/bulk', { monitor_ids: selected, action, ...extra })
      setNotice(`${DONE[action]} ${plural(n)}.`)
      if (action === 'delete') setSelected([])
      await load()
    } catch (e) {
      if (e instanceof ApiError) {
        const field = Object.values(e.fields)[0]
        setError(field ? `${e.message} ${field[0].toUpperCase()}${field.slice(1)}.` : e.message)
      } else {
        setError('That did not work. Try again.')
      }
    }
  }

  const canAdd = usage ? usage.monitors_used < usage.monitor_limit : true
  const cloneable = { ok: canAdd, reason: 'Your plan has no monitors left: see the usage box above.' }
  const maintenance = maintenanceAllowed(usage?.plan, organization?.role)
  const filtered = search !== '' || status !== '' || tag !== ''
  // "3 minutes ago" has to keep moving while the page is open.
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 30_000)
    return () => clearInterval(t)
  }, [])
  const allOnPage = monitors !== null && monitors.length > 0 && monitors.every((m) => selected.includes(m.id))
  const minMinutes = usage ? Math.ceil(usage.plan.minimum_check_interval_seconds / 60) : 1
  const toggle = (id: string, on: boolean) => setSelected((s) => (on ? [...s, id] : s.filter((x) => x !== id)))

  return (
    <>
      <PageNotice />
      <MilestoneCard />
      <div className="row">
        <PageIcon src={brand.icons.monitors} />
        <h1>Monitors</h1>
        <span className="spacer" />
        {canAdd ? (
          <>
            {/* The quickest way to add monitors is the one offered first: HawkEye looks at the site and proposes them. */}
            <Link className="button primary" to="/monitors/setup">Set up from your domain</Link>
            <Link className="button" to="/monitors/new">Add a monitor yourself</Link>
          </>
        ) : (
          <button disabled aria-describedby="limit-reason">Add monitor</button>
        )}
      </div>
      {canAdd && (
        <nav className="add-more hint" aria-label="Other ways to add monitors">
          {uptimeRobotNew ? (
            <span className="d-indicator new-indicator">
              <span className="d-indicator-item d-badge new-badge" aria-hidden="true">New</span>
              <Link to="/monitors/import/uptimerobot">Import from UptimeRobot<span className="sr-only"> (new)</span></Link>
            </span>
          ) : (
            <Link to="/monitors/import/uptimerobot">Import from UptimeRobot</Link>
          )}
          <span aria-hidden="true"> · </span><Link to="/monitors/import/checkly">Import from Checkly</Link>
          <span aria-hidden="true"> · </span><Link to="/monitors/import">Import from OpenAPI or Postman</Link>
          <span aria-hidden="true"> · </span><Link to="/monitors/new?type=heartbeat">Monitor a cron job</Link>
          <span aria-hidden="true"> · </span><Link to="/monitors/new?type=dns">Monitor a DNS record</Link>
          <span aria-hidden="true"> · </span><Link to="/monitors/new?type=workflow">Add a multi-step API check</Link>
        </nav>
      )}
      {!canAdd && <p id="limit-reason" className="hint">Plan limit reached — see the usage box below.</p>}
      {error && <Alert>{error}</Alert>}
      {notice && <p role="status">{notice}</p>}
      {usage && <UsagePanel usage={usage} />}

      {(filtered || (monitors?.length ?? 0) > 0) && (
        <div className="monitor-filters" role="search">
          <input type="search" aria-label="Search monitors" placeholder="Search by name or URL" value={query}
            onChange={(e) => setQuery(e.target.value)} />
          <select aria-label="Filter by status" value={status} onChange={(e) => { setStatus(e.target.value as MonitorStatus | ''); restart() }}>
            <option value="">Any status</option>
            <option value="up">Online</option>
            <option value="down">Offline</option>
            <option value="unknown">Pending first check</option>
          </select>
          {tags.length > 0 && (
            <select aria-label="Filter by tag" value={tag} onChange={(e) => { setTag(e.target.value); restart() }}>
              <option value="">All tags</option>
              {tags.map((t) => <option key={t.id} value={t.id}>{t.name} ({t.monitor_count})</option>)}
            </select>
          )}
          {filtered && (
            <button type="button" className="linklike" onClick={() => { setQuery(''); setSearch(''); setStatus(''); setTag(''); restart() }}>
              Clear filters
            </button>
          )}
        </div>
      )}

      {monitors === null && !error && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading monitors…</p>}
      {monitors?.length === 0 && !filtered && (
        <section className="card empty">
          <Scout pose="wave" size={150} className="empty-scout" />
          <h2>Add your first website</h2>
          <p>Your watch starts here. Enter your domain and HawkEye will suggest what to monitor, then alert you when an outage is confirmed.</p>
          <div className="empty-actions">
            <Link className="button" to="/monitors/setup">Set up from your domain</Link>
            <div className="d-divider sm:d-divider-horizontal">OR</div>
            <Link to="/monitors/new">Add a website yourself</Link>
          </div>
          <p className="hint">Or <Link to="/monitors/new?type=heartbeat">monitor a cron job or scheduled task</Link>: backups, reports, queue workers. Have an API spec or a Postman collection? <Link to="/monitors/import">Import it</Link>.</p>
        </section>
      )}
      {monitors?.length === 0 && filtered && <p>No monitors match these filters.</p>}

      {selected.length > 0 && (
        <BulkBar count={selected.length} tags={tags} minMinutes={minMinutes} onRun={(a, x) => void bulk(a, x)} onClear={() => setSelected([])} />
      )}
      {monitors && monitors.length > 0 && (
        <div className="table-wrap monitor-table">
          <table>
            <caption className="sr-only">Your monitors</caption>
            <thead>
              <tr>
                <th className="select-col">
                  <input type="checkbox" aria-label="Select all monitors on this page" checked={allOnPage}
                    onChange={(e) => setSelected(e.target.checked ? monitors.map((m) => m.id) : [])} />
                </th>
                <th>Name</th><th>Status</th><th>SSL</th><th>Interval</th><th>Last check</th><th className="actions">Actions</th>
              </tr>
            </thead>
            <tbody>
              {monitors.map((m) => (
                <tr key={m.id}>
                  <td className="select-col">
                    <input type="checkbox" aria-label={`Select ${m.name}`} checked={selected.includes(m.id)}
                      onChange={(e) => toggle(m.id, e.target.checked)} />
                  </td>
                  <td className="name">
                    <Link to={`/monitors/${m.id}`}>{m.name}</Link>
                    {m.type === 'heartbeat' ? <div className="hint">Cron job heartbeat</div>
                      : m.workflow ? <div className="hint">Multi-step API check · {m.workflow.steps.length} step{m.workflow.steps.length === 1 ? '' : 's'}</div>
                      : <div className="hint mono">{m.dns ? `${m.dns.record_type} ${m.url}` : m.tcp ? `${m.url}:${m.tcp.port}` : m.url}</div>}
                    <TagList tags={m.tags ?? []} />
                  </td>
                  <td><StatusBadge monitor={m} /> <MaintenanceUntil monitor={m} /></td>
                  <td>{m.type === 'dns' || m.type === 'tcp' ? <span className="hint">—</span> : <CertBadge monitor={m} />}</td>
                  <td title={m.heartbeat?.schedule ? `Runs on the schedule ${m.heartbeat.schedule} (${zoneName(m.heartbeat.timezone)})`
                    : m.type === 'heartbeat' ? `A ping is expected every ${formatPeriod(m.effective_check_interval_seconds)}` : `Checked every ${formatPeriod(m.effective_check_interval_seconds)}`}>
                    {m.heartbeat?.schedule ? <code className="schedule-cell">{m.heartbeat.schedule}</code> : shortInterval(m.effective_check_interval_seconds)}
                  </td>
                  <td>{m.type === 'heartbeat' && m.heartbeat
                    ? m.heartbeat.last_ping_at ? <Ago iso={m.heartbeat.last_ping_at} now={now} what="Last ping" /> : 'No ping yet'
                    : m.last_checked_at ? <Ago iso={m.last_checked_at} now={now} what="Last check" /> : 'Not yet'}</td>
                  <td className="actions">
                    <MonitorActions monitor={m} canAdd={cloneable} maintenance={maintenance} onChanged={() => void load()} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {total > PAGE_SIZE && (
        <nav className="row" aria-label="Pagination">
          <button disabled={offset === 0} onClick={() => { setSelected([]); setOffset(Math.max(0, offset - PAGE_SIZE)) }}>Previous</button>
          <span>{offset + 1}–{Math.min(offset + PAGE_SIZE, total)} of {total}</span>
          <button disabled={offset + PAGE_SIZE >= total} onClick={() => { setSelected([]); setOffset(offset + PAGE_SIZE) }}>Next</button>
        </nav>
      )}
      {monitors !== null && (monitors.length > 0 || tags.length > 0) && <TagManager tags={tags} onChanged={() => void load()} />}
      {dialog}
    </>
  )
}
