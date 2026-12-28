import { describe, expect, it } from 'vitest'
import { parseCron } from './cron'
import { buildCron, MINUTE_STEPS, readSchedule, withMode, type Schedule } from './cronBuilder'

const read = (expr: string) => {
  const r = parseCron(expr)
  if (!r.ok) throw new Error(r.error)
  return readSchedule(r.cron)
}

const PAIRS: [Schedule, string][] = [
  [{ mode: 'minutes', step: 1 }, '* * * * *'],
  [{ mode: 'minutes', step: 15 }, '*/15 * * * *'],
  [{ mode: 'hourly', minute: 0 }, '0 * * * *'],
  [{ mode: 'daily', hour: 0, minute: 5 }, '5 0 * * *'],
  [{ mode: 'weekly', days: [1, 2, 3, 4, 5], hour: 8, minute: 30 }, '30 8 * * 1-5'],
  [{ mode: 'weekly', days: [0, 6], hour: 10, minute: 0 }, '0 10 * * 0,6'],
  [{ mode: 'weekly', days: [0, 2, 3, 4], hour: 9, minute: 0 }, '0 9 * * 0,2-4'],
  [{ mode: 'weekly', days: [0, 1, 2, 3, 4, 5, 6], hour: 9, minute: 0 }, '0 9 * * 0-6'],
  [{ mode: 'monthly', day: 31, hour: 23, minute: 59 }, '59 23 31 * *'],
]

describe('the cron builder', () => {
  it.each(PAIRS)('%j is %s, both ways', (schedule, expr) => {
    expect(buildCron(schedule)).toBe(expr)
    expect(read(expr)).toEqual(schedule)
  })

  it('offers only steps that keep a steady gap', () => {
    expect(MINUTE_STEPS).toEqual([1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30])
    for (const step of MINUTE_STEPS) expect(read(buildCron({ mode: 'minutes', step }))).toEqual({ mode: 'minutes', step })
  })

  it('reads other spellings of the same schedule', () => {
    expect(read('@daily')).toEqual({ mode: 'daily', hour: 0, minute: 0 })
    expect(read('0 9 * * MON-FRI')).toEqual({ mode: 'weekly', days: [1, 2, 3, 4, 5], hour: 9, minute: 0 })
    expect(read('0-59/5 * * * *')).toEqual({ mode: 'minutes', step: 5 })
    expect(read('*/60 * * * *')).toEqual({ mode: 'hourly', minute: 0 })
  })

  it.each(['*/45 * * * *', '*/15 9-17 * * 1-5', '0 9,17 * * *', '0 9 13 * 5', '0 9 13 * 0-6', '0 9 1,15 * *', '0 0 1 1 *', '0 9 1-31/1 * 1'])(
    'leaves %s to be typed',
    (expr) => expect(read(expr)).toBeNull(),
  )

  it('keeps the time when the mode changes, else uses the defaults', () => {
    expect(withMode({ mode: 'daily', hour: 8, minute: 30 }, 'weekly')).toEqual({ mode: 'weekly', days: [1, 2, 3, 4, 5], hour: 8, minute: 30 })
    expect(withMode({ mode: 'hourly', minute: 20 }, 'monthly')).toEqual({ mode: 'monthly', day: 1, hour: 9, minute: 0 })
    expect(withMode(null, 'minutes')).toEqual({ mode: 'minutes', step: 5 })
    expect(withMode(null, 'hourly')).toEqual({ mode: 'hourly', minute: 0 })
  })
})
