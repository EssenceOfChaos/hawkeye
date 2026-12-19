import type { ReactNode } from 'react'
import { Link } from 'react-router'
import type { Tone } from '../tools/audit'
import type { Outcome } from '../tools/useSiteAudit'

const ICON: Record<Tone | 'error', string> = { good: '✔', warn: '⚠', bad: '✖', none: '•', error: '?' }
const TONE_TEXT: Record<Tone | 'error', string> = { good: 'Good', warn: 'Needs attention', bad: 'Problem', none: 'Note', error: 'Not checked' }

/** One line of the website audit. `brief` explains only what needs attention, for the home page; `href` links to that part’s own tool. */
export function AuditPart({ name, outcome, href, also, brief = false }: { name: string; outcome: Outcome; href?: string; also?: ReactNode; brief?: boolean }) {
  const tone = outcome.state === 'done' ? outcome.verdict.tone : outcome.state === 'error' ? 'error' : null
  return (
    <li className={`audit-part${tone ? ` audit-${tone}` : ''}`} aria-busy={outcome.state === 'loading'}>
      <span className="audit-icon" aria-hidden="true">
        {tone ? ICON[tone] : <span className="d-loading d-loading-spinner d-loading-xs" />}
      </span>
      <div>
        <h3>
          {name}
          {outcome.state === 'done' && <>: <span className="audit-headline">{outcome.verdict.headline}</span></>}
          {tone && <span className="sr-only"> · {TONE_TEXT[tone]}</span>}
        </h3>
        {outcome.state === 'loading' && <p className="hint">Checking…</p>}
        {outcome.state === 'done' && !(brief && (tone === 'good' || tone === 'none')) && <p>{outcome.verdict.detail}</p>}
        {outcome.state === 'error' && <p>{outcome.message}</p>}
        {outcome.state !== 'loading' && also}
      </div>
      {href && outcome.state !== 'loading' && <Link className="audit-more" to={href} aria-label={`Full report: ${name}`}>Full report</Link>}
    </li>
  )
}
