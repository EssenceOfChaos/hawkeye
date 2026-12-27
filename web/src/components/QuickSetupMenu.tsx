import { useCallback, useId, useRef, useState } from 'react'
import { ChevronDownIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { useDismiss } from '../hooks'

interface Entry {
  to: string
  label: string
  /** Marked New until this moment, about two months after it shipped, so the mark goes away by itself. */
  newUntil?: number
}

/** A new way to add monitors goes here, not beside the button. */
const GROUPS: { title: string; entries: Entry[] }[] = [
  {
    title: 'Import',
    entries: [
      { to: '/monitors/import/uptimerobot', label: 'Import from UptimeRobot', newUntil: Date.parse('2027-02-15T00:00:00Z') },
      { to: '/monitors/import/checkly', label: 'Import from Checkly', newUntil: Date.parse('2027-02-28T00:00:00Z') },
      { to: '/monitors/import', label: 'Import from OpenAPI or Postman' },
    ],
  },
  {
    title: 'Monitor',
    entries: [
      { to: '/monitors/new?type=heartbeat', label: 'Monitor a cron job' },
      { to: '/monitors/new?type=dns', label: 'Monitor a DNS record' },
      { to: '/monitors/new?type=workflow', label: 'Add a multi-step API check' },
    ],
  },
]

/** The panel's width (about 17rem) and a margin, in pixels. */
const PANEL_ROOM = 300

/**
 * "Quick Setup" on the Monitors page: the imports and the kinds of monitor people start from, behind one button so the list can grow. Like the
 * account menu it is a disclosure of ordinary links, not an ARIA menu, closed by Escape (focus returns to the button), a click outside, or focus
 * leaving it.
 */
export function QuickSetupMenu() {
  const [open, setOpen] = useState(false)
  const [fromLeft, setFromLeft] = useState(false)
  const [now] = useState(() => Date.now())
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const id = useId()

  const close = useCallback((viaKeyboard: boolean) => {
    setOpen(false)
    if (viaKeyboard) button.current?.focus()
  }, [])
  useDismiss(root, open, close)

  // The panel lines up with the button's right edge, or its left one where that would run off the screen: the header row wraps on narrow
  // screens, so the button can be anywhere across it.
  function toggle() {
    if (!open) setFromLeft(button.current!.getBoundingClientRect().right < PANEL_ROOM)
    setOpen(!open)
  }

  return (
    <div className="quick-setup" ref={root}
      onBlur={(e) => {
        if (open && !e.currentTarget.contains(e.relatedTarget as Node | null)) close(false)
      }}>
      <button ref={button} type="button" className="disclosure" aria-expanded={open} aria-controls={`${id}-panel`} onClick={toggle}>
        Quick Setup<ChevronDownIcon className="disclosure-chevron" aria-hidden="true" />
      </button>
      {open && (
        // tabIndex keeps a click on a heading inside the menu, so it does not count as focus leaving.
        <div id={`${id}-panel`} className={`quick-setup-panel${fromLeft ? ' from-left' : ''}`} tabIndex={-1}>
          {GROUPS.map((g, i) => (
            <div key={g.title} role="group" aria-labelledby={`${id}-${i}`}>
              <p id={`${id}-${i}`}>{g.title}</p>
              {g.entries.map((e) => (
                <Link key={e.to} to={e.to}>
                  {e.label}
                  {e.newUntil !== undefined && now < e.newUntil && (
                    <><span className="d-badge new-badge" aria-hidden="true">New</span><span className="sr-only"> (new)</span></>
                  )}
                </Link>
              ))}
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
