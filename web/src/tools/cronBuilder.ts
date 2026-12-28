import type { Cron } from './cron'

// The cron builder's choices as an expression, and an expression back as choices (docs/plan-cron-builder.md). The expression is the only state, so what
// is chosen and what is written can't disagree.

export type Schedule =
  | { mode: 'minutes'; step: number }
  | { mode: 'hourly'; minute: number }
  | { mode: 'daily'; hour: number; minute: number }
  /** days: 0 is Sunday; ascending, never empty. */
  | { mode: 'weekly'; days: number[]; hour: number; minute: number }
  | { mode: 'monthly'; day: number; hour: number; minute: number }

export type Mode = Schedule['mode']

/** The steps that divide an hour, so every gap is the same. */
export const MINUTE_STEPS: readonly number[] = [1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30]

/** Days as cron lists them, three or more in a row as a range: 0,2-4. */
function daysText(days: number[]): string {
  const out: string[] = []
  for (let i = 0; i < days.length; ) {
    let j = i
    while (j + 1 < days.length && days[j + 1] === days[j] + 1) j++
    if (j - i >= 2) out.push(`${days[i]}-${days[j]}`)
    else out.push(...days.slice(i, j + 1).map(String))
    i = j + 1
  }
  return out.join(',')
}

export function buildCron(s: Schedule): string {
  switch (s.mode) {
    case 'minutes': return s.step === 1 ? '* * * * *' : `*/${s.step} * * * *`
    case 'hourly': return `${s.minute} * * * *`
    case 'daily': return `${s.minute} ${s.hour} * * *`
    // All seven days are 0-6, not *, so ticking the last day doesn't turn a weekly schedule into a daily one.
    case 'weekly': return `${s.minute} ${s.hour} * * ${daysText(s.days)}`
    case 'monthly': return `${s.minute} ${s.hour} ${s.day} * *`
  }
}

/** The choices that make this expression, or null when it is valid but the builder can't show it. */
export function readSchedule(c: Cron): Schedule | null {
  const { minute: M, hour: H, dom, month, dow } = c.fields
  if (month.values.length !== 12) return null
  const anyDate = dom.star && dom.values.length === 31
  const anyDay = dow.star && dow.values.length === 7

  if (H.values.length === 24) {
    if (!anyDate || !anyDay) return null
    if (M.values.length === 1) return { mode: 'hourly', minute: M.values[0] }
    const step = MINUTE_STEPS.find((n) => M.values.length === 60 / n && M.values.every((v, i) => v === i * n))
    return step ? { mode: 'minutes', step } : null
  }

  if (H.values.length !== 1 || M.values.length !== 1) return null
  const time = { hour: H.values[0], minute: M.values[0] }
  if (anyDate && anyDay) return { mode: 'daily', ...time }
  // One day field must be *: with both set, cron runs on days matching either one, which no choice here means.
  if (anyDate && !dow.star) return { mode: 'weekly', days: dow.values, ...time }
  if (anyDay && !dom.star && dom.values.length === 1) return { mode: 'monthly', day: dom.values[0], ...time }
  return null
}

/** The schedule after choosing how often it runs: the time is kept where both kinds have one. */
export function withMode(s: Schedule | null, mode: Mode): Schedule {
  const time = s && 'hour' in s ? { hour: s.hour, minute: s.minute } : { hour: 9, minute: 0 }
  switch (mode) {
    case 'minutes': return { mode, step: 5 }
    case 'hourly': return { mode, minute: 0 }
    case 'daily': return { mode, ...time }
    case 'weekly': return { mode, days: [1, 2, 3, 4, 5], ...time }
    case 'monthly': return { mode, day: 1, ...time }
  }
}
