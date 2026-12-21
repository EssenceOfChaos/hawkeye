import { Children, isValidElement, useId, useRef, useState, type KeyboardEvent, type ReactElement, type ReactNode } from 'react'

type CodeTabProps = { label: string; children: ReactNode }

/** One tab of a CodeTabs: its label, and what shows when it is chosen (a code block, and a note if it needs one). */
export function CodeTab({ children }: CodeTabProps) {
  return <>{children}</>
}

/**
 * The same example in several languages, one shown at a time, chosen from a row of tabs (the WAI-ARIA tabs pattern: the arrow keys, Home and End
 * move between tabs). Every panel is rendered and the others are `hidden`, so the prerendered page and the docs search, which reads children
 * without running components, hold every language.
 */
export function CodeTabs({ label, children }: { label: string; children: ReactElement<CodeTabProps> | ReactElement<CodeTabProps>[] }) {
  const tabs = Children.toArray(children).filter((c): c is ReactElement<CodeTabProps> => isValidElement<CodeTabProps>(c))
  const [active, setActive] = useState(0)
  const id = useId()
  const buttons = useRef<(HTMLButtonElement | null)[]>([])

  const choose = (i: number) => {
    setActive(i)
    buttons.current[i]?.focus()
  }
  const onKeyDown = (e: KeyboardEvent) => {
    const last = tabs.length - 1
    const next = { ArrowRight: active === last ? 0 : active + 1, ArrowLeft: active === 0 ? last : active - 1, Home: 0, End: last }[e.key]
    if (next === undefined) return
    e.preventDefault()
    choose(next)
  }

  return (
    <div className="code-tabs">
      <div role="tablist" aria-label={label} className="code-tabs-list" onKeyDown={onKeyDown}>
        {tabs.map((t, i) => (
          <button
            key={t.props.label}
            ref={(el) => { buttons.current[i] = el }}
            type="button"
            role="tab"
            id={`${id}-tab-${i}`}
            aria-selected={i === active}
            aria-controls={`${id}-panel-${i}`}
            tabIndex={i === active ? 0 : -1}
            onClick={() => setActive(i)}
          >
            {t.props.label}
          </button>
        ))}
      </div>
      {tabs.map((t, i) => (
        <div key={t.props.label} role="tabpanel" id={`${id}-panel-${i}`} aria-labelledby={`${id}-tab-${i}`} hidden={i !== active}>
          {t.props.children}
        </div>
      ))}
    </div>
  )
}
