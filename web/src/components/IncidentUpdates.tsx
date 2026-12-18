import { useEffect, useState, type SubmitEvent } from 'react'
import { api, ApiError, type Incident, type IncidentUpdate, type IncidentUpdateStatus, type StatusPageRef } from '../api'
import { Alert } from './Alert'
import { Appear } from './Appear'
import { UPDATE_STATUS } from '../updateStatus'
import { UpdateStatusBadge } from './UpdateStatusBadge'
import { useConfirm } from './useConfirm'

const MAX_UPDATE_LENGTH = 1000

// The badge lives in its own module, so the status page served on customers' own domains (src/status-main.tsx) needs nothing else from here.
export { UpdateStatusBadge }

const when = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })

/**
 * An incident's updates, and (for owners) the form to post one. Updates are public on every published status page that lists the monitor,
 * so the panel says where they will appear, or that nobody outside the team will see them.
 */
export function IncidentUpdates({ incident, isOwner, canDraft = false, onCountChange }: {
  incident: Incident
  isOwner: boolean
  /** Offer "Draft with AI": the owner turned AI-drafted updates on and the plan includes them. */
  canDraft?: boolean
  onCountChange?: (n: number) => void
}) {
  const { confirm, dialog } = useConfirm()
  const [updates, setUpdates] = useState<IncidentUpdate[] | null>(null)
  const [pages, setPages] = useState<StatusPageRef[]>([])
  const [error, setError] = useState<string | null>(null)
  const [status, setStatus] = useState<IncidentUpdateStatus>(incident.status === 'open' ? 'investigating' : 'resolved')
  const [message, setMessage] = useState('')
  const [fieldError, setFieldError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [justPosted, setJustPosted] = useState<string | null>(null)
  const [drafting, setDrafting] = useState(false)
  const [drafted, setDrafted] = useState(false)
  const base = `/incidents/${incident.id}/updates`

  useEffect(() => {
    let live = true
    api<{ updates: IncidentUpdate[]; status_pages: StatusPageRef[] }>('GET', base).then(
      (r) => {
        if (!live) return
        setUpdates(r.updates)
        setPages(r.status_pages)
      },
      (e: unknown) => live && setError(e instanceof ApiError ? e.message : 'Could not load the updates.'),
    )
    return () => {
      live = false
    }
  }, [base])

  function changed(next: IncidentUpdate[]) {
    setUpdates(next)
    onCountChange?.(next.length)
  }

  async function post(e: SubmitEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    setFieldError(null)
    try {
      const r = await api<{ update: IncidentUpdate }>('POST', base, { status, message })
      changed([r.update, ...(updates ?? [])])
      setJustPosted(r.update.id)
      setMessage('')
      setDrafted(false)
      if (status !== 'resolved') setStatus(status === 'investigating' ? 'identified' : status === 'identified' ? 'monitoring' : 'resolved')
    } catch (err) {
      const fields = err instanceof ApiError ? (err.details?.fields as Record<string, string> | undefined) : undefined
      if (fields?.message) setFieldError(`This update ${fields.message}.`)
      else setError(err instanceof ApiError ? err.message : 'Could not post the update. Try again.')
    } finally {
      setBusy(false)
    }
  }

  // Fills the box with a first draft for the chosen status. The person edits it and posts it themselves; replacing their own text asks first.
  async function draft() {
    if (message.trim() && !(await confirm({ title: 'Replace your text with a draft?', message: 'What you have written so far is replaced.', confirmLabel: 'Replace with draft', danger: true }))) return
    setDrafting(true)
    setError(null)
    try {
      const r = await api<{ message: string }>('POST', `${base}/draft`, { status })
      setMessage(r.message)
      setDrafted(true)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Could not write a draft. Write the update yourself, or try again.')
    } finally {
      setDrafting(false)
    }
  }

  async function remove(u: IncidentUpdate) {
    if (!(await confirm({ title: 'Delete this update?', message: pages.length ? 'It also disappears from the public status page.' : 'This cannot be undone.', confirmLabel: 'Delete update', danger: true }))) return
    try {
      await api('DELETE', `${base}/${u.id}`)
      changed((updates ?? []).filter((x) => x.id !== u.id))
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Could not delete the update.')
    }
  }

  const left = MAX_UPDATE_LENGTH - message.length
  // An update announces; it doesn't change the incident, which only check results close (a "Resolved" update on an open one used to look broken).
  const closesItself = incident.status === 'open' && status === 'resolved'
  const fieldID = `update-${incident.id}`
  return (
    <div className="incident-updates">
      {error && <Alert>{error}</Alert>}
      {updates !== null && (pages.length > 0 ? (
        <p className="hint">
          Shown publicly on {pages.map((p, n) => (
            <span key={p.slug}>{n > 0 && ', '}<a href={`/status/${p.slug}`} target="_blank" rel="noopener noreferrer">{p.title}</a></span>
          ))}.
        </p>
      ) : (
        <Alert tone="info">This website is not on a published status page, so only your team sees these updates.</Alert>
      ))}

      {isOwner ? (
        <form className="update-form" onSubmit={(e) => void post(e)}>
          <div className="field">
            <label htmlFor={`${fieldID}-status`}>Status</label>
            <select id={`${fieldID}-status`} value={status} onChange={(e) => setStatus(e.target.value as IncidentUpdateStatus)}
              aria-describedby={closesItself ? `${fieldID}-closes` : undefined}>
              {(Object.keys(UPDATE_STATUS) as IncidentUpdateStatus[]).map((s) => <option key={s} value={s}>{UPDATE_STATUS[s].label}</option>)}
            </select>
            {closesItself && (
              <small id={`${fieldID}-closes`} className="hint">
                This only posts an update. The incident closes by itself once HawkEye’s checks confirm it’s back.
              </small>
            )}
          </div>
          <div className="field">
            <label htmlFor={`${fieldID}-message`}>Update</label>
            <textarea id={`${fieldID}-message`} rows={3} maxLength={MAX_UPDATE_LENGTH} value={message} required
              placeholder="What is happening, and what you are doing about it"
              aria-describedby={`${fieldID}-count`} aria-invalid={fieldError ? true : undefined}
              onChange={(e) => setMessage(e.target.value)} />
            <small id={`${fieldID}-count`} className="hint">{left} characters left. Plain text: links and formatting are shown as typed.</small>
            {drafted && <small className="hint">Written by AI from this incident’s details. Check it says what you want before posting.</small>}
            {fieldError && <small className="error">{fieldError}</small>}
          </div>
          <div className="row">
            <button type="submit" disabled={busy || drafting || !message.trim()}>{busy ? 'Posting…' : 'Post update'}</button>
            {canDraft && (
              <button type="button" className="linklike" disabled={busy || drafting} onClick={() => void draft()}>
                {drafting ? 'Drafting…' : 'Draft with AI'}
              </button>
            )}
          </div>
        </form>
      ) : (
        <p className="hint">Only the organization’s owner can post updates.</p>
      )}

      {updates === null && !error && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading updates…</p>}
      {updates?.length === 0 && <p className="hint">No updates yet.</p>}
      {updates && updates.length > 0 && (
        <ol className="update-list" aria-label="Updates, newest first">
          {updates.map((u) => {
            const item = (
              <>
                <div className="update-head">
                  <UpdateStatusBadge status={u.status} />
                  <time dateTime={u.created_at}>{when(u.created_at)}</time>
                  {u.author_email && <span className="hint">by {u.author_email}</span>}
                  {isOwner && <button type="button" className="linklike" onClick={() => void remove(u)} aria-label={`Delete the update from ${when(u.created_at)}`}>Delete</button>}
                </div>
                <p className="update-message">{u.message}</p>
              </>
            )
            return <li key={u.id}>{u.id === justPosted ? <Appear>{item}</Appear> : item}</li>
          })}
        </ol>
      )}
      {dialog}
    </div>
  )
}
