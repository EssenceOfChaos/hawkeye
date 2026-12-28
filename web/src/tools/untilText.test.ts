import { describe, expect, it } from 'vitest'
import { untilText } from './untilText'

const MIN = 60_000, HOUR = 60 * MIN, DAY = 24 * HOUR

describe('untilText', () => {
  it.each([
    [20_000, 'in under a minute'], [MIN, 'in 1m'], [5 * MIN - 10_000, 'in 5m'], [HOUR, 'in 1h'], [14 * HOUR + 5 * MIN, 'in 14h 5m'], [DAY, 'in 1 day'], [DAY + 3 * HOUR, 'in 1 day 3h'],
    [3 * DAY + 23 * HOUR, 'in 3 days'], [40 * DAY, 'in 40 days'],
  ])('%i ms is %s', (ms, text) => {
    expect(untilText(ms)).toBe(text)
  })
})
