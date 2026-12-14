import { Link } from 'react-router'
import { kindLabel, type ImportResult, type ImportResultItem } from '../../imports'
import { CodeBlock } from '../CodeBlock'

const items = (n: number) => `${n} ${n === 1 ? 'item' : 'items'}`

/**
 * What an applied import did. What the person still has to do comes first (heartbeat ping addresses, custom domain DNS, addresses to
 * confirm), then webhook signing secrets, which the server returns once and never stores, then what was made, found, left out and refused.
 */
export function ImportSummary({ result }: { result: ImportResult }) {
  const secrets = Object.entries(result.webhook_secrets ?? {})
  const nameOf = (ref: string) => [...result.created, ...result.existing].find((i) => i.ref === ref)?.name ?? ref
  return (
    <div className="import-summary">
      <h2>Imported {items(result.created.length)}</h2>
      {result.existing.length + result.failed.length > 0 && (
        <p className="hint">
          {result.existing.length > 0 && `${items(result.existing.length)} already in HawkEye. `}
          {result.failed.length > 0 && `${items(result.failed.length)} couldn’t be created; see below.`}
        </p>
      )}

      {result.to_do.length > 0 && (
        <section className="card" aria-labelledby="import-todo-h">
          <h2 id="import-todo-h">What’s left for you to do</h2>
          <ul>{result.to_do.map((line, i) => <li key={i}>{line}</li>)}</ul>
        </section>
      )}

      {secrets.length > 0 && (
        <section className="card" aria-labelledby="import-secrets-h">
          <h2 id="import-secrets-h">Webhook signing secrets</h2>
          <p className="hint">Shown only now, and never again: store each secret where its webhook receiver can read it. HawkEye signs each webhook’s requests with its secret.</p>
          {secrets.map(([ref, secret]) => (
            <div key={ref}>
              <p><strong>{nameOf(ref)}</strong></p>
              <CodeBlock>{secret}</CodeBlock>
            </div>
          ))}
        </section>
      )}

      <List id="import-created-h" title="Created" items={result.created} link />
      <List id="import-existing-h" title="Already in HawkEye" items={result.existing} link />
      <List id="import-skipped-h" title="Left out" items={result.skipped} />
      <List id="import-failed-h" title="Couldn’t be created" items={result.failed} />

      <p><Link className="button primary" to="/monitors">Go to your monitors</Link></p>
    </div>
  )
}

function List({ id, title, items: list, link = false }: { id: string; title: string; items: ImportResultItem[]; link?: boolean }) {
  if (list.length === 0) return null
  return (
    <section className="card" aria-labelledby={id}>
      <h2 id={id}>{title} ({list.length})</h2>
      <ul className="import-items">
        {list.map((it) => (
          <li key={it.ref} className="import-item">
            {link && it.kind === 'monitor' && it.id ? <Link to={`/monitors/${it.id}`}>{it.name}</Link> : <span>{it.name}</span>}
            <span className="hint"> · {kindLabel(it.kind, 1)}</span>
            {it.text && <p className="hint">{it.text}</p>}
          </li>
        ))}
      </ul>
    </section>
  )
}
