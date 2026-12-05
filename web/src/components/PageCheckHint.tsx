import { useState } from 'react'
import { Link } from 'react-router'
import type { Monitor } from '../api'

const key = (id: string) => `hawkeye.pageCheckHint.dismissed.${id}`

function dismissed(id: string): boolean {
  try {
    return localStorage.getItem(key(id)) === '1'
  } catch {
    return false
  }
}

/**
 * On a website or API monitor with no page or JSON checks, one short hint that it only checks that the server answers, with a link to the form's
 * "What counts as up" section (docs/plan-monitor-form-redesign.md). Dismissed per monitor in this browser; nothing changes without a click.
 */
export function PageCheckHint({ monitor: m }: { monitor: Monitor }) {
  const [hidden, setHidden] = useState(() => dismissed(m.id))
  const applies = m.type === 'http' && m.method !== 'HEAD' && (m.assertions?.length ?? 0) === 0
  if (!applies || hidden) return null
  return (
    <p className="page-check-hint" role="note">
      <span>
        This only checks that the server answers. <Link to={`/monitors/${m.id}/edit#checks`}>Add a page check</Link> to catch a page that loads but is broken.
      </span>
      <button type="button" className="linklike" onClick={() => {
        try {
          localStorage.setItem(key(m.id), '1')
        } catch {
          // no storage: hidden until the page is opened again
        }
        setHidden(true)
      }}>Dismiss</button>
    </p>
  )
}
