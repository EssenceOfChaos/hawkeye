import type { ReactNode } from 'react'

/**
 * A collapsed section of a long form (docs/plan-monitor-form-redesign.md): its name and a one-line summary of its settings, opened with a click.
 * Native <details>, so the keyboard and screen readers work without extra code. The form owns `open`, so it can open a section itself (an error
 * inside, a monitor being edited); `onOpenChange` keeps it in step with the person's clicks.
 */
export function FormSection({ id, title, summary, open, onOpenChange, children }: {
  id: string
  title: string
  summary: string
  open: boolean
  onOpenChange: (open: boolean) => void
  children: ReactNode
}) {
  return (
    <details id={id} className="form-section" open={open} onToggle={(e) => {
      const now = e.currentTarget.open
      if (now !== open) onOpenChange(now)
    }}>
      <summary>
        <span className="form-section-title">{title}</span>
        <span className="form-section-summary">{summary}</span>
      </summary>
      <div className="form-section-body">{children}</div>
    </details>
  )
}
