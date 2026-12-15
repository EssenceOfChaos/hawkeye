import { describe, expect, it } from 'vitest'
import { usualBand, withGaps } from './chartData'

const hours = (base: number) => Array.from({ length: 24 }, (_, h) => base + h)
const usual = { p50: hours(100), p90: hours(400) }
const point = (t: string, avg: number | null = 200) => ({ t, avg_ms: avg, max_ms: avg, checks: 3, failed: 0 })

describe('usualBand', () => {
  it('gives each point its own UTC hour’s range, across midnight', () => {
    const data = withGaps([point('2026-12-14T23:30:00Z'), point('2026-12-15T00:00:00Z'), point('2026-12-15T01:30:00Z')], 1800)
    // 23:30 → hour 23; a gap point at 00:30 between 00:00 and 01:30; 01:30 → hour 1.
    expect(usualBand(data, 1800, usual)).toEqual([[123, 423], [100, 400], null, [101, 401]])
  })

  it('draws nothing for points without a measurement', () => {
    const data = withGaps([point('2026-12-15T14:00:00Z', null)], 900)
    expect(usualBand(data, 900, usual)).toEqual([null])
  })

  it('draws nothing for buckets longer than an hour, or without values', () => {
    const data = withGaps([point('2026-12-15T00:00:00Z')], 21600)
    expect(usualBand(data, 21600, usual)).toEqual([null])
    expect(usualBand(withGaps([point('2026-12-15T00:00:00Z')], 900), 900, undefined)).toEqual([null])
  })
})
