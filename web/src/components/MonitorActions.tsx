import { useCallback, useEffect, useId, useRef, useState, type CSSProperties } from 'react'
import { Link, useNavigate } from 'react-router'
import {
  ArrowPathIcon, DocumentDuplicateIcon, EllipsisHorizontalIcon, PauseIcon, PencilSquareIcon, PlayIcon, TagIcon, TrashIcon, WrenchIcon,
} from '@heroicons/react/24/outline'
import { api, ApiError, MAX_TAGS_PER_MONITOR, type Monitor, type TagSummary } from '../api'
import type { Allowed } from '../monitorActions'
import { formatUntil } from '../format'
import { useDismiss } from '../hooks'
import type { NoticeState } from './PageNotice'
import { useConfirm } from './useConfirm'

/** "until 6:30 PM" beside a monitor's Maintenance badge. */
export function MaintenanceUntil({ monitor }: { monitor: Pick<Monitor, 'maintenance_until'> }) {
  if (!monitor.maintenance_until) return null
  return <small className="hint maintenance-until">until {formatUntil(monitor.maintenance_until)}</small>
}

/** The quick maintenance lengths, as the server accepts them (maintenance.QuickDurations). */
const DURATIONS: [number, string][] = [[15, '15 minutes'], [30, '30 minutes'], [60, '1 hour'], [120, '2 hours'], [240, '4 hours']]

type View = 'main' | 'tags' | 'maintenance'

const message = (e: unknown) => (e instanceof ApiError ? e.message : 'That did not work. Try again.')

/**
 * The ⋯ button on a monitor (the list's rows and the monitor's own page): edit, tags, maintenance, clone, pause or resume, reset stats and delete.
 *
 * Like AccountMenu it is a disclosure, not an ARIA menu: a plain button that shows a group of ordinary buttons and links, closed by Escape (focus
 * returns to the button), a click outside, or scrolling. The group is fixed to the window beside the button, so a table that scrolls sideways
 * can't clip it. Tags… and Maintenance… swap the group's content for their own choices.
 *
 * `onChanged` gets the monitor as it is after a change (fetched again when the action doesn't return it); `onDeleted` runs after a delete
 * (`onChanged()` without a monitor when it isn't given).
 */
export function MonitorActions({ monitor: m, canAdd, maintenance, onChanged, onDeleted }: {
  monitor: Monitor
  canAdd: Allowed
  maintenance: Allowed & { upgrade?: boolean }
  onChanged: (m?: Monitor) => void
  onDeleted?: () => void
}) {
  const [open, setOpen] = useState(false)
  const [view, setView] = useState<View>('main')
  const [place, setPlace] = useState<CSSProperties>({})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [orgTags, setOrgTags] = useState<TagSummary[] | null>(null)
  const [mine, setMine] = useState<string[]>([])
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const id = useId()
  const navigate = useNavigate()
  const { confirm, dialog } = useConfirm()
  const label = `Actions for ${m.name}`

  const close = useCallback((viaKeyboard: boolean) => {
    setOpen(false)
    setView('main')
    if (viaKeyboard) button.current?.focus()
  }, [])
  useDismiss(root, open, close)

  // Fixed to the window, so it would drift from its button: close it instead.
  useEffect(() => {
    if (!open) return
    const away = () => close(false)
    window.addEventListener('scroll', away, true)
    window.addEventListener('resize', away)
    return () => {
      window.removeEventListener('scroll', away, true)
      window.removeEventListener('resize', away)
    }
  }, [open, close])

  function toggle() {
    if (open) return close(false)
    const r = button.current!.getBoundingClientRect()
    const right = Math.max(8, window.innerWidth - r.right)
    // Open upward when there isn't room below for the longest list.
    setPlace(window.innerHeight - r.bottom < 380 && r.top > window.innerHeight - r.bottom
      ? { right, bottom: window.innerHeight - r.top + 6 }
      : { right, top: r.bottom + 6 })
    setError(null)
    setOpen(true)
  }

  /** Runs an action; on success refreshes the monitor (unless it came back) and tells the page. */
  async function run(fn: () => Promise<{ monitor?: Monitor } | unknown>, keepOpen = false) {
    setBusy(true)
    setError(null)
    try {
      const out = (await fn()) as { monitor?: Monitor } | undefined
      const fresh = out?.monitor ?? (await api<{ monitor: Monitor }>('GET', `/monitors/${m.id}`).then((r) => r.monitor).catch(() => undefined))
      if (!keepOpen) close(false)
      onChanged(fresh)
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy(false)
    }
  }

  async function clone() {
    setBusy(true)
    setError(null)
    try {
      const { monitor: copy } = await api<{ monitor: Monitor }>('POST', `/monitors/${m.id}/clone`)
      navigate(`/monitors/${copy.id}/edit`, {
        state: { notice: { tone: 'success', text: 'Copied as paused. Change what you need, then resume it.' } } satisfies NoticeState,
      })
    } catch (e) {
      setError(message(e))
      setBusy(false)
    }
  }

  async function ask(options: Parameters<typeof confirm>[0], then: () => Promise<void>) {
    close(false)
    const ok = await confirm(options)
    button.current?.focus()
    if (ok) await then()
  }

  const resetStats = () => ask({
    title: "Start this monitor's stats fresh?",
    message: "Uptime, charts, reports, badges, status pages and client links will count from now. Nothing is deleted, and you can restore the earlier history from this monitor's page.",
    confirmLabel: 'Reset stats',
  }, () => run(() => api('POST', `/monitors/${m.id}/reset-stats`)))

  const remove = () => ask({
    title: `Delete “${m.name}”?`, message: 'Its monitoring stops and this cannot be undone.', confirmLabel: 'Delete monitor', danger: true,
  }, async () => {
    try {
      await api('DELETE', `/monitors/${m.id}`)
      if (onDeleted) onDeleted()
      else onChanged()
    } catch (e) {
      setError(message(e))
    }
  })

  async function showTags() {
    setView('tags')
    setMine(m.tags.map((t) => t.id))
    try {
      const r = await api<{ tags?: TagSummary[] }>('GET', '/tags')
      setOrgTags(r.tags ?? [])
    } catch (e) {
      setError(message(e))
    }
  }

  /** Ticks the box at once and puts it back if the change fails. */
  async function setTag(tagID: string, on: boolean) {
    const flip = (add: boolean) => setMine((s) => (add ? [...s, tagID] : s.filter((x) => x !== tagID)))
    flip(on)
    await run(async () => {
      try {
        await api('POST', '/monitors/bulk', { monitor_ids: [m.id], action: on ? 'add_tags' : 'remove_tags', tag_ids: [tagID] })
      } catch (e) {
        flip(!on)
        throw e
      }
    }, true)
  }

  const memberOnly = !maintenance.ok && !maintenance.upgrade // a member: the owner decides on maintenance
  const icon = { 'aria-hidden': true, className: 'monitor-action-icon' } as const

  function maintenanceItem() {
    if (m.maintenance_until && m.maintenance_endable) {
      return (
        <Reason text={memberOnly ? maintenance.reason : undefined} id={`${id}-mw`}>
          <button type="button" disabled={busy || memberOnly} aria-describedby={memberOnly ? `${id}-mw` : undefined}
            onClick={() => void run(() => api('DELETE', `/monitors/${m.id}/maintenance`))}>
            <WrenchIcon {...icon} />End maintenance
          </button>
        </Reason>
      )
    }
    if (m.maintenance_until) {
      return <Link to="/maintenance" onClick={() => close(false)}><WrenchIcon {...icon} />In maintenance until {formatUntil(m.maintenance_until)}</Link>
    }
    return (
      <Reason text={memberOnly ? maintenance.reason : undefined} id={`${id}-mw`}>
        <button type="button" disabled={busy || memberOnly} aria-describedby={memberOnly ? `${id}-mw` : undefined} onClick={() => setView('maintenance')}>
          <WrenchIcon {...icon} />Maintenance…
        </button>
      </Reason>
    )
  }

  return (
    <div className="monitor-actions" ref={root}
      onBlur={(e) => {
        if (open && !e.currentTarget.contains(e.relatedTarget as Node | null)) close(false)
      }}>
      <button ref={button} type="button" className="monitor-actions-button" aria-label={label} aria-expanded={open} aria-controls={`${id}-panel`}
        onClick={toggle}>
        <EllipsisHorizontalIcon aria-hidden="true" />
      </button>
      {error && !open && <p className="monitor-actions-error" role="alert">{error}</p>}
      {open && (
        // tabIndex keeps a click on the panel's own text inside it, so it doesn't count as focus leaving.
        <div id={`${id}-panel`} className="monitor-actions-panel" role="group" aria-label={label} tabIndex={-1} style={place}>
          {error && <p className="monitor-actions-error" role="alert">{error}</p>}
          {view === 'main' && (
            <>
              <Link to={`/monitors/${m.id}/edit`} onClick={() => close(false)}><PencilSquareIcon {...icon} />Edit</Link>
              <button type="button" disabled={busy} onClick={() => void showTags()}><TagIcon {...icon} />Tags…</button>
              {maintenanceItem()}
              <Reason text={canAdd.ok ? undefined : canAdd.reason} id={`${id}-clone`}>
                <button type="button" disabled={busy || !canAdd.ok} aria-describedby={canAdd.ok ? undefined : `${id}-clone`} onClick={() => void clone()}>
                  <DocumentDuplicateIcon {...icon} />Clone
                </button>
              </Reason>
              <button type="button" disabled={busy} onClick={() => void run(() => api('POST', `/monitors/${m.id}/${m.enabled ? 'pause' : 'resume'}`))}>
                {m.enabled ? <PauseIcon {...icon} /> : <PlayIcon {...icon} />}{m.enabled ? 'Pause' : 'Resume'}
              </button>
              <button type="button" disabled={busy} onClick={() => void resetStats()}><ArrowPathIcon {...icon} />Reset stats</button>
              <hr />
              <button type="button" className="danger" disabled={busy} onClick={() => void remove()}><TrashIcon {...icon} />Delete</button>
            </>
          )}
          {view === 'tags' && (
            <fieldset className="plain monitor-actions-tags" disabled={busy}>
              <legend>Tags</legend>
              {orgTags === null && !error && <p className="hint">Loading…</p>}
              {orgTags?.length === 0 && <p className="hint">No tags yet. Create them under Manage tags on the Monitors page.</p>}
              {orgTags?.map((t) => {
                const on = mine.includes(t.id)
                return (
                  <label key={t.id}>
                    <input type="checkbox" checked={on} disabled={!on && mine.length >= MAX_TAGS_PER_MONITOR}
                      onChange={(e) => void setTag(t.id, e.target.checked)} />
                    {t.name}
                  </label>
                )
              })}
              {mine.length >= MAX_TAGS_PER_MONITOR && <p className="hint">A monitor can have up to {MAX_TAGS_PER_MONITOR} tags.</p>}
            </fieldset>
          )}
          {view === 'maintenance' && (maintenance.upgrade ? (
            <p className="hint monitor-actions-note">
              Maintenance windows are included in Pro and Agency: checks keep running, but no alerts go out. <Link to="/billing">See plans</Link>
            </p>
          ) : (
            <>
              <p className="monitor-actions-note">Start maintenance now for</p>
              {DURATIONS.map(([minutes, name]) => (
                <button key={minutes} type="button" disabled={busy}
                  onClick={() => void run(() => api('POST', `/monitors/${m.id}/maintenance`, { duration_minutes: minutes }))}>
                  {name}
                </button>
              ))}
              <p className="hint monitor-actions-note">Checks keep running; no alerts go out until it ends.</p>
            </>
          ))}
        </div>
      )}
      {dialog}
    </div>
  )
}

/** An item and, when it is turned off, why. */
function Reason({ text, id, children }: { text?: string; id: string; children: React.ReactNode }) {
  if (!text) return <>{children}</>
  return (
    <>
      {children}
      <span id={id} className="hint monitor-actions-reason">{text}</span>
    </>
  )
}
