import type { ReactNode } from 'react'
import { kindLabel, namesFor, sections, serviceName, type ImportItem, type ImportPreview } from '../../imports'
import { BrowserChecksNote } from './BrowserChecksNote'
import { SavingsBanner } from './SavingsBanner'

/** A section longer than this is folded, so a large account's preview stays scannable. */
const FOLD_AFTER = 20

interface Props {
  preview: ImportPreview
  answers: Record<string, string>
  onAnswer: (id: string, value: string) => void
  /** Refs of items the person unticked: they are left out when applying. */
  leave: string[]
  onLeave: (refs: string[]) => void
}

const moves = (n: number) => `${n} ${n === 1 ? 'moves' : 'move'}`

/**
 * What an import would do, before it is applied: the price comparison when there is one, a count, the notes about the whole account, browser
 * checks HawkEye doesn't have yet, the questions (one per kind of decision, with the items each is about), then what moves as is, what moves
 * with a change, and what can't move. Items that move can be unticked.
 */
export function ImportPreviewPanel({ preview, answers, onAnswer, leave, onLeave }: Props) {
  const { asIs, changed, cantMove } = sections(preview)
  const toggle = (ref: string, on: boolean) => onLeave(on ? leave.filter((r) => r !== ref) : [...leave, ref])

  const row = (it: ImportItem, tickable: boolean) => (
    <li key={it.ref} className="import-item">
      {tickable ? (
        <label>
          <input type="checkbox" checked={!leave.includes(it.ref)} onChange={(e) => toggle(it.ref, e.target.checked)} /> {it.name}
        </label>
      ) : (
        <span className="import-item-name">{it.name}</span>
      )}
      <span className="hint"> · {kindLabel(it.kind, 1)}{it.paused ? ', paused' : ''}</span>
      {it.changes.length > 0 && (
        <ul className="hint import-changes">
          {it.changes.map((c, i) => <li key={i}>{c.text}</li>)}
        </ul>
      )}
    </li>
  )

  return (
    <div className="import-preview">
      {preview.savings && <SavingsBanner savings={preview.savings} />}

      <p className="import-counts"><strong>{moves(asIs.length)} as is, {moves(changed.length)} with a change, {cantMove.length} can’t move</strong></p>

      {preview.notes.length > 0 && (
        <ul className="import-notes">
          {preview.notes.map((n, i) => <li key={i}>{n.text}</li>)}
        </ul>
      )}

      <BrowserChecksNote preview={preview} serviceName={serviceName(preview.source)} />

      {preview.questions.length > 0 && (
        <section className="card" aria-labelledby="import-questions-h">
          <h2 id="import-questions-h">Questions</h2>
          {preview.questions.map((q) => (
            <fieldset key={q.id} className="import-question" aria-describedby={`import-about-${q.id}`}>
              <legend>{q.text}</legend>
              <AboutNames id={`import-about-${q.id}`} names={namesFor(preview, q.about)} />
              {q.options.map((o) => (
                <label key={o.value} className="import-option">
                  <input type="radio" name={`answer-${q.id}`} value={o.value} checked={answers[q.id] === o.value} onChange={() => onAnswer(q.id, o.value)} />{' '}
                  {o.label}{o.recommended ? ' (recommended)' : ''}
                </label>
              ))}
            </fieldset>
          ))}
        </section>
      )}

      <Section id="import-as-is-h" title="Moves as is" items={asIs} hint="Untick what you don’t want to move.">
        {(it) => row(it, true)}
      </Section>
      <Section id="import-changed-h" title="Moves with a change" items={changed}>
        {(it) => row(it, true)}
      </Section>
      <Section id="import-cant-h" title="Can’t move" items={cantMove}>
        {(it) => row(it, false)}
      </Section>
    </div>
  )
}

function Section({ id, title, items, hint, children }: { id: string; title: string; items: ImportItem[]; hint?: string; children: (it: ImportItem) => ReactNode }) {
  if (items.length === 0) return null
  const list = <ul className="import-items">{items.map(children)}</ul>
  return (
    <section className="card" aria-labelledby={id}>
      <h2 id={id}>{title} ({items.length})</h2>
      {hint && <p className="hint">{hint}</p>}
      {items.length > FOLD_AFTER ? (
        <details>
          <summary>Show all {items.length}</summary>
          {list}
        </details>
      ) : list}
    </section>
  )
}

/** The items a question is about: up to 10 by name, the rest folded, so a large account's questions stay short. */
function AboutNames({ id, names }: { id: string; names: string[] }) {
  if (names.length <= 10) return <p id={id} className="hint">{names.join(', ')}</p>
  return (
    <div id={id}>
      <p className="hint">{names.slice(0, 10).join(', ')} and {names.length - 10} more</p>
      <details>
        <summary>Show all {names.length}</summary>
        <p className="hint">{names.join(', ')}</p>
      </details>
    </div>
  )
}
