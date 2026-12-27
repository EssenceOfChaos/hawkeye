import type { Assertion, GraphQLInfo, GraphQLInput } from './api'

/**
 * GraphQL requests in the monitor form and the multi-step editor (docs/plan-graphql.md). The server decides whether a request reads or writes
 * (internal/monitors/graphql.go); this copy gives the same answers so the form can say so while the query is typed. Both are tested with
 * internal/monitors/testdata/graphql_operations.json.
 */

export type BodyFormat = 'text' | 'graphql'

/** The form's working copy of a GraphQL request: the variables as typed. */
export interface GraphQLDraft {
  query: string
  variables: string
  operationName: string
}

export const emptyGraphQL = (): GraphQLDraft => ({ query: '', variables: '', operationName: '' })

export interface GraphQLOp {
  kind: 'query' | 'mutation' | 'subscription'
  name: string
}

const isNameStart = (c: string) => /[_A-Za-z]/.test(c)
const isNameChar = (c: string) => /[_A-Za-z0-9]/.test(c)

/** Names, brackets and punctuation; whitespace, commas and comments dropped; strings, numbers and variables reduced to one token each. */
function tokens(doc: string): { toks: string[]; error?: string } {
  const toks: string[] = []
  const s = doc.replace(/^\ufeff/, '')
  let i = 0
  while (i < s.length) {
    const c = s[i]
    if (c === ' ' || c === '\t' || c === '\n' || c === '\r' || c === ',') {
      i++
    } else if (c === '#') {
      while (i < s.length && s[i] !== '\n' && s[i] !== '\r') i++
    } else if (s.startsWith('"""', i)) {
      let end = -1
      for (let j = i + 3; j + 3 <= s.length; j++) {
        if (s[j] === '\\' && s.startsWith('"""', j + 1)) {
          j += 3
          continue
        }
        if (s.startsWith('"""', j)) {
          end = j + 3
          break
        }
      }
      if (end < 0) return { toks, error: 'isn’t valid GraphQL: a """ string is never closed' }
      toks.push('""')
      i = end
    } else if (c === '"') {
      let j = i + 1
      while (j < s.length && s[j] !== '"' && s[j] !== '\n') {
        if (s[j] === '\\') j++
        j++
      }
      if (j >= s.length || s[j] !== '"') return { toks, error: 'isn’t valid GraphQL: a string is never closed' }
      toks.push('""')
      i = j + 1
    } else if (isNameStart(c)) {
      let j = i + 1
      while (j < s.length && isNameChar(s[j])) j++
      toks.push(s.slice(i, j))
      i = j
    } else if (c === '$') {
      let j = i + 1
      while (j < s.length && isNameChar(s[j])) j++
      toks.push('$')
      i = j
    } else if (c === '-' || (c >= '0' && c <= '9')) {
      let j = i + 1
      while (j < s.length && '0123456789.eE+-'.includes(s[j])) j++
      toks.push('0')
      i = j
    } else {
      toks.push(c)
      i++
    }
  }
  return { toks }
}

/** The index after the bracket opened at toks[i] is closed, or -1. */
function skipBlock(toks: string[], i: number): number {
  let depth = 0
  for (; i < toks.length; i++) {
    const t = toks[i]
    if (t === '{' || t === '(' || t === '[') depth++
    else if (t === '}' || t === ')' || t === ']') {
      depth--
      if (depth === 0) return i + 1
    }
  }
  return -1
}

/** The operations a document defines, or why it can't be read. Fragments are left out. */
export function graphqlOperations(doc: string): { ops: GraphQLOp[]; error?: string } {
  const { toks, error } = tokens(doc)
  if (error) return { ops: [], error }
  const ops: GraphQLOp[] = []
  let i = 0
  while (i < toks.length) {
    const t = toks[i]
    if (t === '{') {
      ops.push({ kind: 'query', name: '' })
      i = skipBlock(toks, i)
    } else if (t === 'query' || t === 'mutation' || t === 'subscription' || t === 'fragment') {
      let name = ''
      i++
      if (i < toks.length && isNameStart(toks[i][0] ?? '')) name = toks[i++]
      while (i < toks.length && toks[i] !== '{') {
        if (toks[i] === '(' || toks[i] === '[') {
          i = skipBlock(toks, i)
          if (i < 0) return { ops, error: 'isn’t valid GraphQL: a bracket is never closed' }
          continue
        }
        if (toks[i] === '}' || toks[i] === ')' || toks[i] === ']') return { ops, error: 'isn’t valid GraphQL: a bracket is closed that was never opened' }
        i++
      }
      if (i === toks.length) return { ops, error: `isn’t valid GraphQL: the ${t} has no { … } of fields` }
      i = skipBlock(toks, i)
      if (t !== 'fragment') ops.push({ kind: t, name })
    } else if (isNameStart(t[0] ?? '')) {
      return { ops, error: 'is a schema or another kind of GraphQL document, not a query or mutation' }
    } else {
      return { ops, error: 'isn’t valid GraphQL: expected query, mutation or {' }
    }
    if (i < 0) return { ops, error: 'isn’t valid GraphQL: a bracket is never closed' }
  }
  return { ops }
}

/** The type of the operation a request runs (the one named, or the only one), or why it can't be told. Same answers as the server's. */
export function graphqlOperation(doc: string, name = ''): { operation?: 'query' | 'mutation'; error?: string } {
  const { ops, error } = graphqlOperations(doc)
  if (error) return { error }
  const wanted = name.trim()
  let chosen: GraphQLOp | undefined
  if (wanted !== '') {
    chosen = ops.find((o) => o.name === wanted)
    if (!chosen) return { error: `has no operation named ${wanted}` }
  } else if (ops.length === 0) {
    return { error: 'has no query or mutation' }
  } else if (ops.length > 1) {
    return { error: 'holds several operations: choose the one to run' }
  } else {
    chosen = ops[0]
  }
  if (chosen.kind === 'subscription') return { error: 'is a subscription, which HawkEye can’t check: it sends one request and reads one response' }
  return { operation: chosen.kind }
}

/** Whether the request is a mutation, and so a write (verified email, at most every 5 minutes unless it is safe to repeat). Unknown counts as a read; saving says why. */
export const isMutation = (g: GraphQLDraft) => graphqlOperation(g.query, g.operationName).operation === 'mutation'

/** The request as the API takes it. Variables that aren't valid JSON are sent as typed, so the server's message says what is wrong. */
export function graphqlInput(g: GraphQLDraft): GraphQLInput {
  const out: GraphQLInput = { query: g.query }
  const v = g.variables.trim()
  if (v !== '') {
    try {
      out.variables = JSON.parse(v) as Record<string, unknown>
    } catch {
      out.variables = v
    }
  }
  if (g.operationName.trim() !== '') out.operation_name = g.operationName.trim()
  return out
}

/** The form's copy of a saved request. */
export function graphqlDraft(g: GraphQLInfo): GraphQLDraft {
  return {
    query: g.query,
    variables: g.variables == null ? '' : JSON.stringify(g.variables, null, 2),
    operationName: g.operation_name ?? '',
  }
}

/** The JSON body a GraphQL request is sent as, for switching it to a text body without losing anything typed. */
export function graphqlBodyText(g: GraphQLDraft): string {
  if (g.query.trim() === '' && g.variables.trim() === '') return ''
  const out: Record<string, unknown> = { query: g.query }
  if (g.operationName.trim() !== '') out.operationName = g.operationName.trim()
  const v = g.variables.trim()
  if (v !== '') {
    try {
      out.variables = JSON.parse(v)
    } catch {
      out.variables = v
    }
  }
  return JSON.stringify(out, null, 2)
}

/**
 * A text body that is a GraphQL request ({"query": "…"} with at most variables, operationName and extensions), as pasted from a cURL command or
 * imported from Postman; null when it isn't one.
 */
export function graphqlFromBody(body: string): GraphQLDraft | null {
  let v: unknown
  try {
    v = JSON.parse(body)
  } catch {
    return null
  }
  if (typeof v !== 'object' || v === null || Array.isArray(v)) return null
  const o = v as Record<string, unknown>
  if (typeof o.query !== 'string' || o.query.trim() === '') return null
  if (Object.keys(o).some((k) => !['query', 'variables', 'operationName', 'extensions'].includes(k))) return null
  if (o.extensions !== undefined) return null // a persisted query: kept as text, where it counts as a write
  if (o.variables != null && (typeof o.variables !== 'object' || Array.isArray(o.variables))) return null
  if (o.operationName != null && typeof o.operationName !== 'string') return null
  return {
    query: o.query,
    variables: o.variables == null ? '' : JSON.stringify(o.variables, null, 2),
    operationName: typeof o.operationName === 'string' ? o.operationName : '',
  }
}

/** The check a GraphQL request gets: GraphQL reports most failures with HTTP 200 and an errors list. Same as the server's GraphQLErrorsCheck. */
export const GRAPHQL_ERRORS_CHECK: Assertion = { type: 'json_path', path: 'errors[0]', operator: 'not_exists' }

/** The most checks a request may have, text and JSON together: the server's monitors.MaxAssertions. */
export const MAX_CHECKS = 10

/**
 * The checks with the GraphQL errors check added, unless one already looks at errors or there is no room (others: the request's text checks, which
 * count toward MAX_CHECKS too). Same as the server's WithGraphQLErrorsCheck.
 */
export function withErrorsCheck(as: Assertion[], others = 0): Assertion[] {
  if (as.some((a) => a.type === 'json_path' && /^errors(\[|\.|$)/.test((a.path ?? '').trim().replace(/^\$\./, '')))) return as
  if (as.length + others >= MAX_CHECKS) return as
  return [...as, { ...GRAPHQL_ERRORS_CHECK }]
}
