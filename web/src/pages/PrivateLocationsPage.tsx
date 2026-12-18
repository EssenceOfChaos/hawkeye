import { useCallback, useEffect, useState, type SubmitEvent } from 'react'
import { Link } from 'react-router'
import { api, ApiError, type AgentKey, type PrivateLocation } from '../api'
import { KeyIcon, PencilSquareIcon, TrashIcon } from '@heroicons/react/24/outline'
import { ActionsMenu } from '../components/ActionsMenu'
import { Alert } from '../components/Alert'
import { useAuth } from '../auth'
import { CopyField } from '../components/BadgeCard'
import { CodeBlock } from '../components/CodeBlock'
import { Field } from '../components/Field'
import { useConfirm } from '../components/useConfirm'
import { timeAgo } from '../format'
import { AGENT_DOWNLOADS, AGENT_IMAGE, dockerRun } from '../privateLocations'

const day = (iso: string) => new Date(iso).toLocaleDateString([], { dateStyle: 'medium' })
const DAY_MS = 24 * 60 * 60 * 1000

/** The yyyy-mm-dd of a date in local time, for a date input's min. */
function localDate(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/** The end of a chosen day, in local time, as the API takes it. */
function endOfDay(date: string): string {
  const [y, m, d] = date.split('-').map(Number)
  return new Date(y, m - 1, d, 23, 59, 0).toISOString()
}

function Status({ l }: { l: PrivateLocation }) {
  if (l.over_plan) return <span className="error">Beyond your plan<div className="hint">Nothing runs from it. <Link to="/billing">See plans</Link></div></span>
  if (l.update_needed_since) {
    return (
      <span className="error">Update needed
        <div className="hint">
          Its agent{l.agent_version && ` (${l.agent_version})`} is too old, so nothing runs from it. Install {l.min_agent_version} or later.{' '}
          <Link to="/docs/private-locations#update">How to update</Link>
        </div>
      </span>
    )
  }
  if (l.online) return <span className="ok">Online</span>
  if (!l.last_seen_at) return <span className="hint">Waiting for its agent</span>
  return <span className="error">Offline<div className="hint">Last heard from {timeAgo(l.last_seen_at)}</div></span>
}

/** The organization's private locations: agents it runs in its own network, so monitors can check what only that network reaches. */
export function PrivateLocationsPage() {
  const { confirm, dialog } = useConfirm()
  const { user, organization } = useAuth()
  const isOwner = organization?.role === 'owner'
  const verified = Boolean(user?.email_verified_at)

  const [locations, setLocations] = useState<PrivateLocation[] | null>(null)
  const [max, setMax] = useState(0)
  const [error, setError] = useState<ApiError | string | null>(null)
  const [name, setName] = useState('')
  const [nameError, setNameError] = useState<string | undefined>()
  const [busy, setBusy] = useState(false)
  const [created, setCreated] = useState<{ location: string; token: string } | null>(null)
  const [open, setOpen] = useState<string | null>(null) // the location whose keys are shown

  const load = useCallback(async () => {
    try {
      const r = await api<{ locations: PrivateLocation[]; max_locations: number }>('GET', '/private-locations')
      setLocations(r.locations)
      setMax(r.max_locations)
      setError(null)
    } catch (e) {
      setError(e instanceof ApiError ? e : 'Could not load private locations.')
    }
  }, [])

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- load() sets state only after its request returns, never synchronously
    void load()
  }, [load])

  async function create(e: SubmitEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    setNameError(undefined)
    setCreated(null)
    try {
      const r = await api<{ location: PrivateLocation; key: string }>('POST', '/private-locations', { name })
      setCreated({ location: r.location.name, token: r.key })
      setName('')
      await load()
    } catch (err) {
      if (err instanceof ApiError && err.fields.name) setNameError(err.fields.name)
      else setError(err instanceof ApiError ? err : 'That did not work. Try again.')
    } finally {
      setBusy(false)
    }
  }

  /** Renames a location; returns the field error to show beside the name, if any. */
  async function rename(l: PrivateLocation, next: string): Promise<string | undefined> {
    try {
      await api('PATCH', `/private-locations/${l.id}`, { name: next })
      await load()
      return undefined
    } catch (err) {
      if (err instanceof ApiError && err.fields.name) return `The name ${err.fields.name}.`
      setError(err instanceof ApiError ? err : 'That did not work. Try again.')
      return undefined
    }
  }

  async function remove(l: PrivateLocation) {
    if (!(await confirm({ title: `Delete “${l.name}”?`, message: 'Its keys stop working right away, and its agent stops.', confirmLabel: 'Delete location', danger: true }))) return
    try {
      await api('DELETE', `/private-locations/${l.id}`)
      if (open === l.id) setOpen(null)
      await load()
    } catch (err) {
      if (err instanceof ApiError && err.code === 'LOCATION_IN_USE') {
        const names = Array.isArray(err.details.monitors) ? (err.details.monitors as string[]) : []
        setError(`${err.message}${names.length ? ` Monitors using it: ${names.join(', ')}.` : ''}`)
      } else setError(err instanceof ApiError ? err : 'That did not work. Try again.')
    }
  }

  const upgrade = error instanceof ApiError && error.code === 'PLAN_LIMIT_REACHED'
  const live = locations?.filter((l) => !l.over_plan).length ?? 0
  const outdated = locations?.filter((l) => l.update_needed_since && !l.over_plan) ?? []

  return (
    <>
      <h1>Private locations</h1>
      <p>
        A private location is a small agent you run inside your own network. Monitors that run from it can check private addresses, internal
        host names and services behind your firewall. The agent only makes outbound HTTPS connections to HawkEye, so you open no ports.{' '}
        <Link to="/docs/private-locations">How to set it up</Link>
      </p>

      {error && (
        <Alert>
          {typeof error === 'string' ? error : error.message} {upgrade && <Link to="/billing">See plans</Link>}
        </Alert>
      )}
      {outdated.length > 0 && (
        <Alert tone="warning">
          {outdated.length === 1 ? `The agent at ${outdated[0].name} needs an update. HawkEye no longer supports its version, so no checks run from that location.`
            : `${outdated.length} agents need an update. HawkEye no longer supports their version, so no checks run from those locations.`}{' '}
          Pull <code>{AGENT_IMAGE}</code> again and restart it, or <a href={AGENT_DOWNLOADS} target="_blank" rel="noreferrer">download the latest
          release</a>. <Link to="/docs/private-locations#update">How to update</Link>
        </Alert>
      )}
      {locations === null && !error && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading…</p>}

      {created && (
        <section className="card" aria-labelledby="created-h">
          <h2 id="created-h">Start the agent for “{created.location}”</h2>
          <p>This is the only time HawkEye shows its key. If you lose it, create another key and revoke this one.</p>
          <CopyField label="Agent key" value={created.token} mono />
          <p>Run it with Docker on a machine inside the network you want to check:</p>
          <CodeBlock>{dockerRun(created.token, window.location.origin)}</CodeBlock>
          <p className="hint">
            Or <a href={AGENT_DOWNLOADS} target="_blank" rel="noreferrer">download the agent</a> for Linux, macOS or Windows and run it with{' '}
            <code>HAWKEYE_AGENT_KEY</code> set. We recommend <code>HAWKEYE_AGENT_ALLOW</code> (such as <code>10.0.0.0/8,*.internal</code>), so
            the agent checks only what you list. <Link to="/docs/private-locations#allow">More about the allow list</Link>
          </p>
          <button type="button" onClick={() => setCreated(null)}>I’ve copied it</button>
        </section>
      )}

      {locations && locations.length === 0 && (max > 0 ? <p className="hint">No private locations yet.</p> : (
        <p className="hint">Private locations are part of the Pro and Agency plans. <Link to="/billing">See plans</Link></p>
      ))}
      {locations && locations.length > 0 && (
        <div className="table-wrap">
          <table>
            <caption className="sr-only">Private locations</caption>
            <thead>
              <tr><th>Name</th><th>Status</th><th>Agent</th><th>Monitors</th>{isOwner && <th>Actions</th>}</tr>
            </thead>
            <tbody>
              {locations.map((l) => (
                <LocationRow key={l.id} l={l} isOwner={isOwner} open={open === l.id} onToggle={() => setOpen(open === l.id ? null : l.id)}
                  onRename={(next) => rename(l, next)} onDelete={() => void remove(l)} />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {locations && max > 0 && <p className="hint">Your plan includes {max} private location{max === 1 ? '' : 's'}; each monitor can run from up to 5.</p>}
      {locations && !isOwner && <p className="hint">Only the organization’s owner can add private locations and manage their keys.</p>}

      {locations && isOwner && max > 0 && live < max && (
        verified ? (
          <section className="card narrow-left" aria-labelledby="new-h">
            <h2 id="new-h">Add a private location</h2>
            <form onSubmit={create}>
              <Field label="Name" required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} error={nameError}
                placeholder="Office network" hint="Shown on your monitors and in alerts, so name the network or site it is in." />
              <button type="submit" disabled={busy}>Add location</button>
            </form>
          </section>
        ) : (
          <p className="hint">Verify your email address first (see the link we sent you), so agent keys are tied to an address you control.</p>
        )
      )}
      {dialog}
    </>
  )
}

function LocationRow({ l, isOwner, open, onToggle, onRename, onDelete }: {
  l: PrivateLocation; isOwner: boolean; open: boolean; onToggle: () => void; onRename: (name: string) => Promise<string | undefined>; onDelete: () => void
}) {
  const [editing, setEditing] = useState<string | null>(null) // the name being typed, while renaming
  const [nameError, setNameError] = useState<string | undefined>()
  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (editing === null) return
    const err = editing.trim() === l.name ? undefined : await onRename(editing)
    setNameError(err)
    if (!err) setEditing(null)
  }
  return (
    <>
      <tr>
        <td>
          {editing === null ? <>{l.name}<div className="hint">Added {day(l.created_at)}</div></> : (
            <form className="kv-row" onSubmit={(e) => void save(e)}>
              <input aria-label={`New name for ${l.name}`} required maxLength={100} value={editing} onChange={(e) => setEditing(e.target.value)}
                aria-invalid={nameError ? true : undefined} />
              <button type="submit">Save</button>
              <button type="button" onClick={() => { setEditing(null); setNameError(undefined) }}>Cancel</button>
              {nameError && <small className="error">{nameError}</small>}
            </form>
          )}
        </td>
        <td><Status l={l} /></td>
        <td>
          {l.last_seen_at ? (
            <>
              {l.agent_hostname || 'Unknown host'}{l.agent_version && <span className="hint"> · {l.agent_version}</span>}
              <div className="hint">{l.agent_address && `${l.agent_address} · `}last seen {timeAgo(l.last_seen_at)}</div>
            </>
          ) : <span className="hint">Not connected yet</span>}
        </td>
        <td>
          {l.monitors.length === 0 ? <span className="hint">None</span> : l.monitors.map((m, i) => (
            <span key={m.id}>{i > 0 && ', '}<Link to={`/monitors/${m.id}`}>{m.name}</Link></span>
          ))}
        </td>
        {isOwner && (
          <td className="actions">
            <ActionsMenu label={`Actions for ${l.name}`} items={[
              { label: open ? 'Hide keys' : 'Keys', icon: KeyIcon, onSelect: onToggle },
              { label: 'Rename', icon: PencilSquareIcon, onSelect: () => setEditing(l.name) },
              { label: 'Delete', icon: TrashIcon, onSelect: onDelete, danger: true, separated: true },
            ]} />
          </td>
        )}
      </tr>
      {open && (
        <tr>
          <td colSpan={5}><AgentKeys location={l} /></td>
        </tr>
      )}
    </>
  )
}

/** A location's agent keys: replace one without a gap (a second key, then revoke the first), and set or clear when each expires. */
function AgentKeys({ location }: { location: PrivateLocation }) {
  const { confirm, dialog } = useConfirm()
  const [keys, setKeys] = useState<AgentKey[] | null>(null)
  const [maxKeys, setMaxKeys] = useState(2)
  const [error, setError] = useState<string | null>(null)
  const [created, setCreated] = useState<string | null>(null)
  const [expiry, setExpiry] = useState('') // empty: the new key never expires
  const [now] = useState(() => Date.now())
  const base = `/private-locations/${location.id}/keys`

  const load = useCallback(async () => {
    try {
      const r = await api<{ keys: AgentKey[]; max_keys: number }>('GET', base)
      setKeys(r.keys)
      setMaxKeys(r.max_keys)
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Could not load the keys.')
    }
  }, [base])

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- load() sets state only after its request returns, never synchronously
    void load()
  }, [load])

  const act = async (f: () => Promise<unknown>) => {
    setError(null)
    try {
      await f()
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? Object.values(err.fields)[0] ?? err.message : 'That did not work. Try again.')
    }
  }

  const create = () => act(async () => {
    const r = await api<{ key: AgentKey; token: string }>('POST', base, { expires_at: expiry ? endOfDay(expiry) : null })
    setCreated(r.token)
    setExpiry('')
  })

  async function revoke(k: AgentKey) {
    if (!(await confirm({ title: `Revoke the key ${k.prefix}…?`, message: 'An agent using it stops right away.', confirmLabel: 'Revoke key', danger: true }))) return
    if (created) setCreated(null)
    await act(() => api('DELETE', `${base}/${k.id}`))
  }

  const live = keys?.filter((k) => !k.expired).length ?? 0
  return (
    <div className="agent-keys">
      <h3>Agent keys for “{location.name}”</h3>
      {error && <Alert>{error}</Alert>}
      {created && (
        <>
          <CopyField label="New agent key (shown once)" value={created} mono />
          <p className="hint">Give it to the agent (restart it with the new <code>HAWKEYE_AGENT_KEY</code>), check it shows as online, then revoke the old key.</p>
          <CodeBlock>{dockerRun(created, window.location.origin)}</CodeBlock>
        </>
      )}
      {keys && (
        <div className="table-wrap">
          <table>
            <caption className="sr-only">Agent keys</caption>
            <thead><tr><th>Key</th><th>Created</th><th>Last used</th><th>Expires</th><th>Actions</th></tr></thead>
            <tbody>
              {keys.map((k) => (
                <KeyRow key={k.id} k={k} now={now} onExpiry={(at) => act(() => api('PATCH', `${base}/${k.id}`, { expires_at: at }))}
                  onRevoke={() => void revoke(k)} />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {keys && keys.length < maxKeys && (
        <div className="kv-row">
          <Field label="Expires (optional)" type="date" value={expiry} min={localDate(new Date(now + DAY_MS))} onChange={(e) => setExpiry(e.target.value)}
            hint={expiry ? 'HawkEye emails the owner a week before it expires, and again when it does.' : 'Leave empty for a key that never expires (the default).'} />
          <button type="button" onClick={() => void create()}>{live > 0 ? 'Create a second key' : 'Create a key'}</button>
        </div>
      )}
      {keys && keys.length >= maxKeys && <p className="hint">A location has at most {maxKeys} keys. Revoke one to create another.</p>}
      {dialog}
    </div>
  )
}

function KeyRow({ k, now, onExpiry, onRevoke }: { k: AgentKey; now: number; onExpiry: (at: string | null) => Promise<void>; onRevoke: () => void }) {
  const [date, setDate] = useState('')
  return (
    <tr>
      <td><code>{k.prefix}…</code></td>
      <td>{day(k.created_at)}</td>
      <td>{k.last_used_at ? timeAgo(k.last_used_at) : <span className="hint">Not used yet</span>}</td>
      <td>
        {k.expired ? <span className="error">Expired {day(k.expires_at ?? k.created_at)}</span> : (
          <>
            {k.expires_at ? day(k.expires_at) : <span className="hint">Never</span>}
            <div className="kv-row">
              <input type="date" aria-label={`New expiry date for ${k.prefix}`} value={date} min={localDate(new Date(now + DAY_MS))}
                onChange={(e) => setDate(e.target.value)} />
              <button type="button" disabled={!date} onClick={() => void onExpiry(endOfDay(date)).then(() => setDate(''))}>Set</button>
              {k.expires_at && <button type="button" onClick={() => void onExpiry(null)}>Never expire</button>}
            </div>
          </>
        )}
      </td>
      <td className="actions">
        <button type="button" className="danger" onClick={onRevoke} aria-label={`Revoke ${k.prefix}`}>Revoke</button>
      </td>
    </tr>
  )
}
