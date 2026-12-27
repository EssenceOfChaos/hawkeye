import type { ReactNode } from 'react'
import { graphqlOperation, graphqlOperations, type BodyFormat, type GraphQLDraft } from '../graphqlOperation'

interface Props {
  /** Prefix for element ids: "body" on the monitor form, "step-3-body" for a step. */
  id: string
  /** Shown only for POST: GraphQL requests are sent with POST. */
  showFormat: boolean
  format: BodyFormat
  onFormat: (f: BodyFormat) => void
  draft: GraphQLDraft
  onDraft: (d: GraphQLDraft) => void
  /** The server's field errors: graphql, graphql.query, graphql.variables and graphql.operation_name. */
  errors: { graphql?: string; query?: string; variables?: string; operationName?: string }
  /** What reads a step's values ("{{token}}"), shown under the variables of a step. */
  variablesHint?: ReactNode
  /** The text body field, shown when the format is text. */
  children: ReactNode
}

/**
 * The request body as text or as a GraphQL request (docs/plan-graphql.md): the query, its variables, and which operation to run when the query
 * holds several. Says while the query is typed whether it reads (a query) or changes data (a mutation), which sets how often it may run.
 */
export function GraphQLFields({ id, showFormat, format, onFormat, draft, onDraft, errors: e, variablesHint, children }: Props) {
  const graphql = showFormat && format === 'graphql'
  const typed = graphql && draft.query.trim() !== ''
  const named = typed ? graphqlOperations(draft.query).ops.filter((o) => o.name !== '') : []
  const { operation, error } = typed ? graphqlOperation(draft.query, draft.operationName) : {}
  // An operation chosen earlier that the query no longer has: still shown, so it can be cleared.
  const stale = typed && draft.operationName.trim() !== '' && !named.some((o) => o.name === draft.operationName.trim())
  const set = (patch: Partial<GraphQLDraft>) => onDraft({ ...draft, ...patch })

  return (
    <>
      {showFormat && (
        <fieldset className="field body-format">
          <legend>Body type</legend>
          <div className="segmented">
            {(['text', 'graphql'] as const).map((f) => (
              <label key={f} className={format === f ? 'on' : undefined}>
                <input type="radio" name={`${id}-format`} checked={format === f} onChange={() => onFormat(f)} /> {f === 'text' ? 'Text or JSON' : 'GraphQL'}
              </label>
            ))}
          </div>
          {e.graphql && <small className="error">{e.graphql}</small>}
        </fieldset>
      )}
      {!graphql && children}
      {graphql && (
        <>
          <div className="field">
            <label htmlFor={`${id}-query`}>GraphQL query</label>
            <textarea id={`${id}-query`} rows={6} value={draft.query} spellCheck={false} onChange={(ev) => set({ query: ev.target.value })}
              placeholder={'query Health {\n  status\n}'} aria-invalid={e.query ? true : undefined} aria-describedby={`${id}-query-hint`} />
            <small id={`${id}-query-hint`} className="hint">
              {operation === 'mutation'
                ? 'A mutation changes data on every check, so it runs every 5 minutes unless you say it is safe to repeat, and needs a verified email address.'
                : operation === 'query'
                  ? 'A query only reads, so it can run as often as your plan allows.'
                  : error
                    ? `This query ${error}.`
                    : 'A query or mutation. Sent as JSON with POST; the check fails when the response has errors.'}
            </small>
            {e.query && <small className="error">{e.query}</small>}
          </div>
          {(named.length > 1 || stale) && (
            <div className="field">
              <label htmlFor={`${id}-operation`}>Operation to run</label>
              <select id={`${id}-operation`} value={draft.operationName.trim()} onChange={(ev) => set({ operationName: ev.target.value })}
                aria-invalid={e.operationName ? true : undefined}>
                <option value="">{named.length > 1 ? 'Choose one' : 'None: run the only operation'}</option>
                {named.map((o) => <option key={o.name} value={o.name}>{o.name} ({o.kind})</option>)}
                {stale && <option value={draft.operationName.trim()}>{draft.operationName.trim()} (no longer in the query)</option>}
              </select>
              {e.operationName && <small className="error">{e.operationName}</small>}
            </div>
          )}
          {named.length <= 1 && !stale && e.operationName && <small className="error">{e.operationName}</small>}
          <div className="field">
            <label htmlFor={`${id}-variables`}>Variables (optional)</label>
            <textarea id={`${id}-variables`} rows={3} value={draft.variables} spellCheck={false} onChange={(ev) => set({ variables: ev.target.value })}
              placeholder='{"id": "42"}' aria-invalid={e.variables ? true : undefined} aria-describedby={`${id}-variables-hint`} />
            <small id={`${id}-variables-hint`} className="hint">
              A JSON object. {variablesHint ?? 'Variables are visible to everyone in your organization: put credentials under Authentication.'}
            </small>
            {e.variables && <small className="error">{e.variables}</small>}
          </div>
        </>
      )}
    </>
  )
}
