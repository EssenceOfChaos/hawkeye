import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, ApiError, type ClientLink, type TagSummary } from '../api'
import { useAuth } from '../auth'
import { formatDateTime } from '../format'
import { Alert } from './Alert'
import { CopyField } from './BadgeCard'
import { Field } from './Field'
import { Toggle } from './Toggle'
import { useConfirm } from './useConfirm'

// Client view-only links (docs/plan-client-links.md), on the Status pages page: a private page per client, for one tag. Owners make, change,
// replace and revoke them; members see the list. The address is shown once, right after a link is made or replaced: HawkEye keeps only a hash.

type Draft = { name: string; tagID: string; showCauses: boolean; showReports: boolean; expires: string }

const blank = (tagID = ''): Draft => ({ name: '', tagID, showCauses: false, showReports: true, expires: '' })

const fromLink = (l: ClientLink): Draft => ({
  name: l.name, tagID: l.tag_id, showCauses: l.show_causes, showReports: l.show_reports, expires: l.expires_at ? l.expires_at.slice(0, 10) : '',
})

/** The end of the chosen day in the viewer's time zone, as the API wants it; null for no expiry. */
function expiryFor(date: string): string | null {
  if (!date) return null
  return new Date(`${date}T23:59:59`).toISOString()
}

/** The address, just made or replaced, with what sharing it means. */
function NewAddress({ name, url, onDone }: { name: string; url: string; onDone: () => void }) {
  return (
    <div className="card client-address" role="status">
      <h3>The address for {name}</h3>
      <CopyField label="Client link address" value={url} mono />
      <p className="hint">
        Copy it now: HawkEye doesn’t keep it, so it can’t be shown again. Anyone with this link can see these monitors, their uptime and incidents.
        It isn’t listed or searchable, and you can replace or revoke it at any time.
      </p>
      <button type="button" onClick={onDone}>I’ve copied it</button>
    </div>
  )
}

function LinkForm({ tags, draft, onChange, onSubmit, onCancel, busy, errors, submitLabel }: {
  tags: TagSummary[]
  draft: Draft
  onChange: (d: Draft) => void
  onSubmit: () => void
  onCancel: () => void
  busy: boolean
  errors: Record<string, string>
  submitLabel: string
}) {
  const [today] = useState(() => new Date().toISOString().slice(0, 10))
  return (
    <form className="card client-link-form" onSubmit={(e) => { e.preventDefault(); onSubmit() }}>
      <Field label="Client’s name" required maxLength={100} value={draft.name} placeholder="Acme Corp" error={errors.name}
        hint="Shown as the page’s title." onChange={(e) => onChange({ ...draft, name: e.target.value })} />
      <div className="field">
        <label htmlFor="client-link-tag">Monitors with the tag</label>
        <select id="client-link-tag" required value={draft.tagID} aria-invalid={errors.tag_id ? true : undefined}
          onChange={(e) => onChange({ ...draft, tagID: e.target.value })}>
          <option value="">Choose a tag</option>
          {tags.map((t) => <option key={t.id} value={t.id}>{t.name} ({t.monitor_count} monitor{t.monitor_count === 1 ? '' : 's'})</option>)}
        </select>
        {errors.tag_id && <small className="error">{errors.tag_id}</small>}
        <small className="hint">The page shows the monitors with this tag as they are when it’s opened: tag a monitor and it appears.</small>
      </div>
      <div className="client-toggles">
        <Toggle checked={draft.showReports} onToggle={(on) => onChange({ ...draft, showReports: on })}>Offer monthly reports to download</Toggle>
        <Toggle checked={draft.showCauses} onToggle={(on) => onChange({ ...draft, showCauses: on })}>
          Show the kind of failure on incidents (“Timed out”, “Server error (503)”), never addresses or error text
        </Toggle>
      </div>
      <Field label="Stops working after (optional)" type="date" min={today} value={draft.expires} error={errors.expires_at}
        hint="Leave empty to keep it until you revoke it." onChange={(e) => onChange({ ...draft, expires: e.target.value })} />
      <div className="row">
        <button type="submit" className="primary" disabled={busy}>{submitLabel}</button>
        <button type="button" className="linklike" onClick={onCancel}>Cancel</button>
      </div>
    </form>
  )
}

export function ClientLinks() {
  const { organization } = useAuth()
  const isOwner = organization?.role === 'owner'
  const [params, setParams] = useSearchParams()
  const [links, setLinks] = useState<ClientLink[] | null>(null)
  const [limit, setLimit] = useState(0)
  const [tags, setTags] = useState<TagSummary[]>([])
  const [error, setError] = useState<string | null>(null)
  // "Share with a client" from a tag on the Monitors page (?share=<tag id>) opens the form with that tag chosen.
  const shareTag = params.get('share')
  const [editing, setEditing] = useState<string | 'new' | null>(() => (shareTag ? 'new' : null)) // a link's id, a new link, or nothing
  const [draft, setDraft] = useState<Draft>(() => blank(shareTag ?? ''))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const [address, setAddress] = useState<{ name: string; url: string } | null>(null)
  const { confirm, dialog } = useConfirm()

  const load = () =>
    api<{ client_links: ClientLink[]; limit: number }>('GET', '/client-links')
      .then((r) => { setLinks(r.client_links); setLimit(r.limit) })
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : 'Could not load your client links.'))

  useEffect(() => {
    void load()
    api<{ tags: TagSummary[] }>('GET', '/tags').then((r) => setTags(r.tags ?? [])).catch(() => undefined)
  }, [])

  // Once the form is open, the address loses ?share= (a reload shouldn't open it again) and the section is brought into view.
  useEffect(() => {
    if (!shareTag) return
    setParams((p) => { p.delete('share'); return p }, { replace: true })
    document.getElementById('client-links')?.scrollIntoView?.()
  }, [shareTag, setParams])

  async function run(fn: () => Promise<void>) {
    setBusy(true)
    setError(null)
    setErrors({})
    try {
      await fn()
    } catch (e) {
      if (e instanceof ApiError && Object.keys(e.fields).length > 0) setErrors(e.fields)
      else setError(e instanceof ApiError ? e.message : 'That did not work. Try again.')
    } finally {
      setBusy(false)
    }
  }

  const body = () => ({ name: draft.name, tag_id: draft.tagID, show_causes: draft.showCauses, show_reports: draft.showReports, expires_at: expiryFor(draft.expires) })

  const save = () => run(async () => {
    if (editing === 'new') {
      const r = await api<{ client_link: ClientLink; url: string }>('POST', '/client-links', body())
      setAddress({ name: r.client_link.name, url: r.url })
    } else if (editing) {
      await api('PATCH', `/client-links/${editing}`, body())
    }
    setEditing(null)
    await load()
  })

  const replace = async (l: ClientLink) => {
    const ok = await confirm({ title: `Make a new link for ${l.name}?`, message: 'The current address stops working at once, so send the new one to your client.',
      confirmLabel: 'Make a new link', danger: true })
    if (ok) void run(async () => {
      const r = await api<{ client_link: ClientLink; url: string }>('POST', `/client-links/${l.id}/replace`)
      setAddress({ name: l.name, url: r.url })
      await load()
    })
  }

  const revoke = async (l: ClientLink) => {
    const ok = await confirm({ title: `Revoke the link for ${l.name}?`, message: 'Its address stops working at once. The monitors and their history are kept.',
      confirmLabel: 'Revoke', danger: true })
    if (ok) void run(async () => {
      await api('DELETE', `/client-links/${l.id}`)
      await load()
    })
  }

  const full = links !== null && links.length >= limit
  return (
    <section className="client-links" id="client-links" aria-labelledby="client-links-h">
      <div className="row">
        <h2 id="client-links-h">Client links</h2>
        <span className="spacer" />
        {isOwner && links !== null && !full && editing === null && (
          <button type="button" className="primary" onClick={() => { setEditing('new'); setDraft(blank()); setErrors({}) }}>New client link</button>
        )}
      </div>
      <p>
        A private page for one client: the monitors with one tag, their uptime, incidents and monthly reports, with no login. It isn’t listed or
        searchable, and you can revoke it at any time. <Link to="/docs/client-links">How client links work</Link>
      </p>
      {error && <Alert>{error}</Alert>}
      {address && <NewAddress name={address.name} url={address.url} onDone={() => setAddress(null)} />}
      {editing !== null && isOwner && (
        <LinkForm tags={tags} draft={draft} onChange={setDraft} onSubmit={() => void save()} onCancel={() => setEditing(null)} busy={busy} errors={errors}
          submitLabel={editing === 'new' ? 'Make the link' : 'Save changes'} />
      )}
      {links === null && !error && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading…</p>}
      {links !== null && limit === 0 && links.length === 0 && (
        <p className="hint">Client links are included in the Pro and Agency plans. <Link to="/billing">See plans</Link></p>
      )}
      {links !== null && links.length === 0 && limit > 0 && editing === null && (
        <p className="hint">{isOwner ? 'No client links yet. Tag a client’s monitors, then make a link for that tag.' : 'There are no client links yet.'}</p>
      )}
      {links !== null && links.length > 0 && (
        <div className="table-wrap">
          <table>
            <caption className="sr-only">Client links</caption>
            <thead>
              <tr><th>Client</th><th>Tag</th><th>Address</th><th>Last opened</th>{isOwner && <th>Actions</th>}</tr>
            </thead>
            <tbody>
              {links.map((l) => (
                <tr key={l.id}>
                  <td>
                    {l.name}
                    <div className="hint">
                      {l.show_reports ? 'Reports' : 'No reports'} · {l.show_causes ? 'Kind of failure shown' : 'Kind of failure hidden'}
                      {l.expires_at && ` · until ${formatDateTime(l.expires_at)}`}
                    </div>
                  </td>
                  <td>{l.tag_name}<div className="hint">{l.monitors} monitor{l.monitors === 1 ? '' : 's'}</div></td>
                  <td><span className="mono">…/client#{l.token_hint}…</span></td>
                  <td>{l.last_viewed_at ? formatDateTime(l.last_viewed_at) : <span className="hint">Not yet</span>}</td>
                  {isOwner && (
                    <td className="actions">
                      <button type="button" className="linklike" onClick={() => { setEditing(l.id); setDraft(fromLink(l)); setErrors({}) }}>Edit</button>
                      <button type="button" className="linklike" onClick={() => void replace(l)}>Make a new link</button>
                      <button type="button" className="linklike danger" onClick={() => void revoke(l)}>Revoke</button>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {links !== null && limit > 0 && (
        <p className="hint">
          {links.length} of {limit} client link{limit === 1 ? '' : 's'} used.
          {full && isOwner && <> <Link to="/billing">Upgrade</Link> for more.</>}
        </p>
      )}
      {dialog}
    </section>
  )
}
