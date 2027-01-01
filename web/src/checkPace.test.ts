import { describe, expect, it } from 'vitest'
import { checksAMinute, recheckSeconds, timeoutFor } from './checkPace'

describe('timeoutFor', () => {
  it('lowers a timeout that is over half the new interval', () => {
    expect(timeoutFor({ timeout: 10, interval: 60 }, 15)).toBe(7)
    expect(timeoutFor({ timeout: 30, interval: 60 }, 30)).toBe(15)
  })
  it('puts the usual 10 seconds back when a monitor slows down from 15', () => {
    expect(timeoutFor({ timeout: 7, interval: 15 }, 60)).toBe(10)
  })
  it('leaves a timeout somebody chose, and one that still fits', () => {
    expect(timeoutFor({ timeout: 5, interval: 15 }, 60)).toBeUndefined()
    expect(timeoutFor({ timeout: 7, interval: 60 }, 300)).toBeUndefined()
    expect(timeoutFor({ timeout: 10, interval: 60 }, 30)).toBeUndefined()
    expect(timeoutFor({ timeout: 7, interval: 15 }, 15)).toBeUndefined()
  })
})

describe('checksAMinute', () => {
  it('counts each location', () => {
    expect(checksAMinute(15, 3)).toBe(12)
    expect(checksAMinute(300, 1)).toBeCloseTo(0.2)
  })
})

describe('recheckSeconds', () => {
  it('comes sooner for faster checks', () => {
    expect([15, 30, 60, undefined].map(recheckSeconds)).toEqual([5, 10, 15, 15])
  })
})
