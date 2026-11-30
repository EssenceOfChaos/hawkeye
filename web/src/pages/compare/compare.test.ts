import { describe, expect, it } from 'vitest'
import { checkedDate } from './compare'

describe('checkedDate', () => {
  it('prints the date in words, with non-breaking spaces so a line never splits it', () => {
    expect(checkedDate('2026-11-29')).toBe('November 29, 2026')
    expect(checkedDate('2026-11-29')).not.toMatch(/ /)
  })
})
