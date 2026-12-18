import { Fragment, useCallback, useEffect, useId, useRef, useState, type ComponentType, type CSSProperties, type SVGProps } from 'react'
import { EllipsisHorizontalIcon } from '@heroicons/react/24/outline'
import { useDismiss } from '../hooks'

export interface ActionItem {
  label: string
  icon: ComponentType<SVGProps<SVGSVGElement>>
  onSelect: () => void
  danger?: boolean
  /** Drawn after a divider, as Delete is in a monitor's menu. */
  separated?: boolean
}

/**
 * A row's ⋯ button with a short list of actions, looking and behaving like a monitor's (MonitorActions): a disclosure, not an ARIA menu, closed by
 * Escape (focus returns to the button), a click outside, scrolling or a resize, and fixed to the window so a table that scrolls sideways can't
 * clip it. Choosing an item closes it first, so an action that opens a confirmation starts from a closed menu.
 */
export function ActionsMenu({ label, items }: { label: string; items: ActionItem[] }) {
  const [open, setOpen] = useState(false)
  const [place, setPlace] = useState<CSSProperties>({})
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const id = useId()

  const close = useCallback((viaKeyboard: boolean) => {
    setOpen(false)
    if (viaKeyboard) button.current?.focus()
  }, [])
  useDismiss(root, open, close)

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
    const room = 48 * items.length + 24
    setPlace(window.innerHeight - r.bottom < room && r.top > window.innerHeight - r.bottom
      ? { right, bottom: window.innerHeight - r.top + 6 }
      : { right, top: r.bottom + 6 })
    setOpen(true)
  }

  const icon = { 'aria-hidden': true, className: 'monitor-action-icon' } as const
  return (
    <div className="monitor-actions" ref={root}
      onBlur={(e) => {
        if (open && !e.currentTarget.contains(e.relatedTarget as Node | null)) close(false)
      }}>
      <button ref={button} type="button" className="monitor-actions-button" aria-label={label} aria-expanded={open} aria-controls={`${id}-panel`}
        onClick={toggle}>
        <EllipsisHorizontalIcon aria-hidden="true" />
      </button>
      {open && (
        <div id={`${id}-panel`} className="monitor-actions-panel" role="group" aria-label={label} tabIndex={-1} style={place}>
          {items.map(({ label: text, icon: Icon, onSelect, danger, separated }) => (
            <Fragment key={text}>
              {separated && <hr />}
              <button type="button" className={danger ? 'danger' : undefined} onClick={() => { close(false); onSelect() }}>
                <Icon {...icon} />{text}
              </button>
            </Fragment>
          ))}
        </div>
      )}
    </div>
  )
}
