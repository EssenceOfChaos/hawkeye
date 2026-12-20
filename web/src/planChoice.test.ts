import { beforeEach, describe, expect, it, vi } from 'vitest'
import { billingPath, forgetPlanChoice, planChoicePath, rememberPlanChoice } from './planChoice'

beforeEach(() => {
  vi.useRealTimers()
  localStorage.clear()
})

describe('the plan chosen before signing up', () => {
  it('is an address on the billing page, monthly unless yearly was picked', () => {
    expect(billingPath('pro', 'month')).toBe('/billing?plan=pro')
    expect(billingPath('agency', 'year')).toBe('/billing?plan=agency&interval=year')
  })

  it('is remembered until forgotten', () => {
    expect(planChoicePath()).toBeNull()
    rememberPlanChoice('pro', 'year')
    expect(planChoicePath()).toBe('/billing?plan=pro&interval=year')
    forgetPlanChoice()
    expect(planChoicePath()).toBeNull()
  })

  it('runs out after a week', () => {
    vi.useFakeTimers({ now: new Date('2026-12-01T00:00:00Z') })
    rememberPlanChoice('pro', 'month')
    vi.setSystemTime(new Date('2026-12-09T00:00:00Z'))
    expect(planChoicePath()).toBeNull()
  })

  it('ignores anything else found in its place', () => {
    for (const bad of ['not json', '{}', 'null', JSON.stringify({ plan: '//evil.example', at: Date.now() })]) {
      localStorage.setItem('hawkeye_plan_choice', bad)
      expect(planChoicePath()).toBeNull()
    }
  })

  it('is simply not remembered when the browser has no storage', () => {
    const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('blocked') })
    expect(() => rememberPlanChoice('pro', 'month')).not.toThrow()
    set.mockRestore()
  })
})
