import { describe, expect, it } from 'vitest'
import cases from '../../internal/monitors/testdata/graphql_operations.json?raw'
import { graphqlBodyText, graphqlDraft, graphqlFromBody, graphqlInput, graphqlOperation, graphqlOperations, withErrorsCheck } from './graphqlOperation'

interface Case { case: string; query: string; operation_name?: string; want?: string; error?: string }

// The same cases as internal/monitors/graphql_test.go: the form and the server must agree on what a request reads or writes.
describe('graphqlOperation', () => {
  for (const c of JSON.parse(cases) as Case[]) {
    it(c.case, () => {
      const r = graphqlOperation(c.query, c.operation_name)
      if (c.error) expect(r.error).toContain(c.error)
      else expect(r).toEqual({ operation: c.want })
    })
  }

  it('lists the operations a document defines, for the operation choice', () => {
    expect(graphqlOperations('query A { a } fragment F on X { y } mutation B { b } { c }').ops).toEqual([
      { kind: 'query', name: 'A' }, { kind: 'mutation', name: 'B' }, { kind: 'query', name: '' },
    ])
  })
})

describe('GraphQL drafts', () => {
  it('sends variables as JSON, and as typed when they aren’t valid JSON so the server can say why', () => {
    expect(graphqlInput({ query: '{ a }', variables: ' {"id": 1} ', operationName: '' })).toEqual({ query: '{ a }', variables: { id: 1 } })
    expect(graphqlInput({ query: '{ a }', variables: '{id: 1}', operationName: ' A ' })).toEqual({ query: '{ a }', variables: '{id: 1}', operation_name: 'A' })
    expect(graphqlInput({ query: '{ a }', variables: '', operationName: '' })).toEqual({ query: '{ a }' })
  })

  it('round-trips a saved request, and turns it into the JSON body it is sent as', () => {
    const d = graphqlDraft({ query: 'query A { a }', variables: { id: 1 }, operation_name: 'A', operation: 'query' })
    expect(d).toEqual({ query: 'query A { a }', variables: '{\n  "id": 1\n}', operationName: 'A' })
    expect(JSON.parse(graphqlBodyText(d))).toEqual({ query: 'query A { a }', operationName: 'A', variables: { id: 1 } })
    expect(graphqlFromBody(graphqlBodyText(d))).toEqual(d)
  })

  it('recognizes a pasted GraphQL body, but not other JSON or a persisted query', () => {
    expect(graphqlFromBody('{"query":"{ me { id } }","variables":{"a":1}}')).toEqual({ query: '{ me { id } }', variables: '{\n  "a": 1\n}', operationName: '' })
    expect(graphqlFromBody('{"query":"{ a }","variables":null,"operationName":null}')).toEqual({ query: '{ a }', variables: '', operationName: '' })
    expect(graphqlFromBody('{"query":"search term","page":2}')).toBeNull()
    expect(graphqlFromBody('{"extensions":{"persistedQuery":{"sha256Hash":"abc"}}}')).toBeNull()
    expect(graphqlFromBody('{"query":"{ a }","extensions":{"persistedQuery":{}}}')).toBeNull()
    expect(graphqlFromBody('[{"query":"{ a }"}]')).toBeNull()
    expect(graphqlFromBody('not json')).toBeNull()
  })

  it('adds the errors check once', () => {
    const one = withErrorsCheck([])
    expect(one).toEqual([{ type: 'json_path', path: 'errors[0]', operator: 'not_exists' }])
    expect(withErrorsCheck(one)).toBe(one)
    const own = [{ type: 'json_path' as const, path: 'errors', operator: 'not_exists' as const }]
    expect(withErrorsCheck(own)).toBe(own)
    const dollar = [{ type: 'json_path' as const, path: '$.errors[0].message', operator: 'not_exists' as const }]
    expect(withErrorsCheck(dollar)).toBe(dollar)
  })

  it('leaves the checks alone when there is no room for one more (the server takes 10, text checks included)', () => {
    const nine = Array.from({ length: 9 }, (_, i) => ({ type: 'json_path' as const, path: `a${i}`, operator: 'exists' as const }))
    expect(withErrorsCheck(nine)).toHaveLength(10)
    expect(withErrorsCheck(nine, 1)).toBe(nine)
    expect(withErrorsCheck([...nine, nine[0]])).toHaveLength(10)
  })
})
