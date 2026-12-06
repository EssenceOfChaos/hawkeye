import { describe, expect, it } from 'vitest'
import { allZones, formatInZone, zoneName } from './heartbeatSchedule'

describe('heartbeat schedule helpers', () => {
  it('names zones for people', () => {
    expect(zoneName('America/New_York')).toBe('New York')
    expect(zoneName('America/Argentina/Buenos_Aires')).toBe('Buenos Aires')
    expect(zoneName(null)).toBe('UTC')
  })

  it('formats a run in its own time zone', () => {
    expect(formatInZone('2027-01-11T14:00:00Z', 'America/New_York')).toBe('Mon, Jan 11, 9:00 AM')
    expect(formatInZone('2027-01-11T14:00:00Z', null)).toBe('Mon, Jan 11, 2:00 PM')
  })

  it('lists UTC first, once', () => {
    const z = allZones()
    expect(z[0]).toBe('UTC')
    expect(z.filter((x) => x === 'UTC')).toHaveLength(1)
    expect(z).toContain('Europe/London')
  })
})
