import { describe, expect, it } from 'vitest'
import { defaultAnswers, expired, kindLabel, namesFor, sections, type ImportItem, type ImportPreview, type StoredImport } from './imports'

const item = (ref: string, outcome: ImportItem['outcome'], kind: ImportItem['kind'] = 'monitor'): ImportItem => ({
  ref, kind, name: `Name ${ref}`, outcome, changes: [], paused: false,
})

const preview: ImportPreview = {
  source: 'uptimerobot',
  items: [item('a', 'as_is'), item('b', 'ask'), item('c', 'cant_move'), item('d', 'changed'), item('e', 'as_is')],
  questions: [
    { id: 'q1', reason: 'interval_too_short', about: ['b', 'missing', 'd'], text: 'Faster than your plan.',
      options: [{ value: 'skip', label: 'Leave them out', recommended: false }, { value: 'plan_fastest', label: 'Every 60 seconds', recommended: true }] },
    { id: 'q2', reason: 'digest_auth', about: ['b'], text: 'Digest.', options: [{ value: 'move', label: 'Move', recommended: false }, { value: 'skip', label: 'Skip', recommended: false }] },
  ],
  notes: [],
}

describe('import helpers', () => {
  it('sorts items into what moves as is, with a change (questions included), and what cannot move', () => {
    const s = sections(preview)
    expect(s.asIs.map((i) => i.ref)).toEqual(['a', 'e'])
    expect(s.changed.map((i) => i.ref)).toEqual(['b', 'd'])
    expect(s.cantMove.map((i) => i.ref)).toEqual(['c'])
  })

  it('answers each question with its recommended option, or its first', () => {
    expect(defaultAnswers(preview)).toEqual({ q1: 'plan_fastest', q2: 'move' })
  })

  it('names kinds in the singular and plural', () => {
    expect(kindLabel('destination', 2)).toBe('alert destinations')
    expect(kindLabel('destination', 1)).toBe('alert destination')
    expect(kindLabel('monitor', 3)).toBe('monitors')
    expect(kindLabel('maintenance_window', 1)).toBe('maintenance window')
    expect(kindLabel('status_page', 2)).toBe('status pages')
  })

  it('knows when a preview has expired', () => {
    const st = { expires_at: '2026-12-14T12:00:00Z' } as StoredImport
    expect(expired(st, new Date('2026-12-14T11:59:59Z'))).toBe(false)
    expect(expired(st, new Date('2026-12-14T12:00:00Z'))).toBe(true)
    expect(expired(st, new Date('2026-12-15T00:00:00Z'))).toBe(true)
  })

  it('names the items a question is about, in preview order, skipping unknown refs', () => {
    expect(namesFor(preview, ['d', 'missing', 'b'])).toEqual(['Name b', 'Name d'])
  })
})
