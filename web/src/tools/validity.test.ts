import { describe, expect, it } from 'vitest'
import { validityUsed } from './validity'

const days = (n: number) => new Date(Date.UTC(2026, 0, 1 + n)).toISOString()

describe('validityUsed', () => {
  it('is the share of the certificate’s life that has passed, from 0 to 1', () => {
    expect(validityUsed(days(0), days(100), days(25))).toBe(0.25)
    expect(validityUsed(days(0), days(100), days(130))).toBe(1)
    expect(validityUsed(days(10), days(100), days(5))).toBe(0)
  })
  it('counts a certificate with no life at all as used up', () => {
    expect(validityUsed(days(5), days(5), days(5))).toBe(1)
    expect(validityUsed('nonsense', days(5), days(5))).toBe(1)
  })
})
