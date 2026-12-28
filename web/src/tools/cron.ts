// The free cron expression explainer reads cron in the browser, so it can explain an expression as it is typed. It reads cron the way
// heartbeat monitors do (internal/cronschedule, robfig/cron's standard parser, as Kubernetes CronJobs): five fields with names, ranges, lists and
// steps, or an @ shortcut, in an IANA time zone. internal/cronschedule/testdata/agreement.json holds what the Go package makes of a list of
// expressions; cron.test.ts checks this file agrees, so the explainer never says something a heartbeat would do differently.

export const MAX_LENGTH = 100

type Bounds = { min: number; max: number; names?: string[] }

const MONTH_NAMES = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec']
const DAY_NAMES = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat']

export const FIELDS = [
  { key: 'minute', label: 'Minute', bounds: { min: 0, max: 59 } },
  { key: 'hour', label: 'Hour', bounds: { min: 0, max: 23 } },
  { key: 'dom', label: 'Day of month', bounds: { min: 1, max: 31 } },
  { key: 'month', label: 'Month', bounds: { min: 1, max: 12, names: MONTH_NAMES } },
  { key: 'dow', label: 'Day of week', bounds: { min: 0, max: 6, names: DAY_NAMES } },
] as const satisfies readonly { key: string; label: string; bounds: Bounds }[]

export type FieldKey = (typeof FIELDS)[number]['key']

/** One comma-separated part of a field: start-end/step. `star` is robfig's star bit: the part was * or ? with no step above 1. */
export interface Part {
  start: number
  end: number
  step: number
  star: boolean
}

export interface Field {
  text: string
  parts: Part[]
  /** Every value the field allows, ascending. */
  values: number[]
  /** The field is * (or ?) as far as the day-of-month and day-of-week rule is concerned: any part has the star bit. */
  star: boolean
}

export interface Cron {
  /** The expression as read: whitespace collapsed. */
  expr: string
  /** The @ shortcut it was written as, if any. */
  shortcut?: string
  fields: Record<FieldKey, Field>
}

const SHORTCUTS: Record<string, string> = {
  '@yearly': '0 0 1 1 *',
  '@annually': '0 0 1 1 *',
  '@monthly': '0 0 1 * *',
  '@weekly': '0 0 * * 0',
  '@daily': '0 0 * * *',
  '@midnight': '0 0 * * *',
  '@hourly': '0 * * * *',
}

class CronError extends Error {}

function number(text: string, label: string, b: Bounds): number {
  const name = b.names?.indexOf(text.toLowerCase()) ?? -1
  if (name >= 0) return name + b.min
  if (!/^[+-]?\d+$/.test(text)) {
    if (/[LW#]/i.test(text)) throw new CronError(`${label}: “${text}” uses Quartz’s L, W or # syntax, which standard cron doesn’t have.`)
    throw new CronError(`${label}: “${text}” isn’t a number${b.names ? ' or a name' : ''}.`)
  }
  const n = Number(text)
  if (n < 0) throw new CronError(`${label}: negative numbers aren’t allowed.`)
  return n
}

function parsePart(text: string, label: string, b: Bounds): Part {
  const rangeAndStep = text.split('/')
  if (rangeAndStep.length > 2) throw new CronError(`${label}: “${text}” has more than one /.`)
  const lowAndHigh = rangeAndStep[0].split('-')
  const single = lowAndHigh.length === 1
  let start: number
  let end: number
  let star = false
  if (lowAndHigh[0] === '*' || lowAndHigh[0] === '?') {
    start = b.min
    end = b.max
    star = true
  } else {
    start = number(lowAndHigh[0], label, b)
    if (lowAndHigh.length === 1) end = start
    else if (lowAndHigh.length === 2) end = number(lowAndHigh[1], label, b)
    else throw new CronError(`${label}: “${rangeAndStep[0]}” has more than one -.`)
  }
  let step = 1
  if (rangeAndStep.length === 2) {
    step = number(rangeAndStep[1], label, { min: 0, max: 0 })
    if (single) end = b.max
    if (step > 1) star = false
  }
  if (start < b.min) throw new CronError(`${label}: ${start} is below the smallest value, ${b.min}.`)
  if (end > b.max) {
    if (label === 'Day of week' && end === 7) throw new CronError('Day of week: 7 isn’t accepted. Use 0 (or SUN) for Sunday.')
    throw new CronError(`${label}: ${end} is above the largest value, ${b.max}.`)
  }
  if (start > end) throw new CronError(`${label}: the range ${start}-${end} runs backward.`)
  if (step === 0) throw new CronError(`${label}: a step of 0 isn’t allowed.`)
  return { start, end, step, star }
}

function parseField(text: string, label: string, b: Bounds): Field {
  const parts = text.split(',').filter((p) => p !== '').map((p) => parsePart(p, label, b))
  const set = new Set<number>()
  for (const p of parts) for (let v = p.start; v <= p.end; v += p.step) set.add(v)
  return { text, parts, values: [...set].sort((x, y) => x - y), star: parts.some((p) => p.star) }
}

/** Reads an expression, or explains what is wrong with it. It does not check that it ever runs: `firstRunWithin` does. */
export function parseCron(input: string): { ok: true; cron: Cron } | { ok: false; error: string } {
  const expr = input.trim().split(/\s+/).filter(Boolean).join(' ')
  if (expr === '') return { ok: false, error: 'Enter a cron expression, such as 0 9 * * 1-5.' }
  if (expr.length > MAX_LENGTH) return { ok: false, error: `An expression can be at most ${MAX_LENGTH} characters.` }
  if (expr.startsWith('CRON_TZ=') || expr.startsWith('TZ=')) return { ok: false, error: 'Choose the time zone below instead of writing it into the expression.' }
  if (expr.startsWith('@every')) return { ok: false, error: '@every is a fixed interval (every 5 minutes), not a schedule, so it has no run times to explain.' }
  let shortcut: string | undefined
  let spec = expr
  if (expr.startsWith('@')) {
    if (!(expr in SHORTCUTS)) return { ok: false, error: `“${expr}” isn’t a shortcut. Use @hourly, @daily, @weekly, @monthly or @yearly (in lowercase).` }
    shortcut = expr
    spec = SHORTCUTS[expr]
  }
  const words = spec.split(' ')
  if (words.length !== 5) {
    if (words.length === 6 || words.length === 7) {
      return { ok: false, error: `This has ${words.length} fields. Standard cron has five: minute, hour, day of month, month and day of week. A seconds or year field (as in Quartz or Spring) isn’t part of it.` }
    }
    return { ok: false, error: `This has ${words.length} field${words.length === 1 ? '' : 's'}. Cron needs five: minute, hour, day of month, month and day of week.` }
  }
  try {
    const fields = Object.fromEntries(FIELDS.map((f, i) => [f.key, parseField(words[i], f.label, f.bounds)])) as Record<FieldKey, Field>
    return { ok: true, cron: { expr, shortcut, fields } }
  } catch (e) {
    if (e instanceof CronError) return { ok: false, error: e.message }
    throw e
  }
}

// --- When it runs ---------------------------------------------------------------------------------------------------------------------------

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const formatters = new Map<string, Intl.DateTimeFormat>()

/** Milliseconds to add to an instant to get its wall clock reading in zone (as a UTC timestamp). */
function offset(instant: number, zone: string): number {
  if (zone === 'UTC') return 0
  let f = formatters.get(zone)
  if (!f) {
    f = new Intl.DateTimeFormat('en-US', { timeZone: zone, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' })
    formatters.set(zone, f)
  }
  const p = Object.fromEntries(f.formatToParts(new Date(instant)).map((x) => [x.type, Number(x.value)]))
  const wall = Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second)
  return wall - Math.floor(instant / 1000) * 1000
}

/** The instants whose wall clock reads `wall`: none in the hour skipped when clocks go forward, two in the hour repeated when they go back. */
function instants(wall: number, zone: string): number[] {
  const offs = new Set([offset(wall - 13 * HOUR, zone), offset(wall + 13 * HOUR, zone)])
  return [...offs].map((o) => wall - o).filter((t) => t + offset(t, zone) === wall).sort((a, b) => a - b)
}

function dayMatches(c: Cron, day: Date): boolean {
  const { dom, dow } = c.fields
  const domMatch = dom.values.includes(day.getUTCDate())
  const dowMatch = dow.values.includes(day.getUTCDay())
  return dom.star || dow.star ? domMatch && dowMatch : domMatch || dowMatch
}

/** Wall clock times (as UTC timestamps) the expression matches, from `from` on, ascending, for at most five years (as robfig/cron). */
function* walls(c: Cron, from: number): Generator<number> {
  const { minute, hour, month } = c.fields
  const start = new Date(from)
  const lastYear = start.getUTCFullYear() + 5
  for (let day = Date.UTC(start.getUTCFullYear(), start.getUTCMonth(), start.getUTCDate()); ; day += DAY) {
    const d = new Date(day)
    if (d.getUTCFullYear() > lastYear) return
    if (!month.values.includes(d.getUTCMonth() + 1) || !dayMatches(c, d)) continue
    for (const h of hour.values) {
      for (const m of minute.values) {
        const w = day + h * HOUR + m * MINUTE
        if (w >= from) yield w
      }
    }
  }
}

/** robfig/cron's next run strictly after t: both copies of a repeated wall time, none in a skipped hour. */
function cronNext(c: Cron, t: number, zone: string): number | null {
  const after = Math.floor(t / MINUTE) * MINUTE
  let best: number | null = null
  let stop = Infinity
  for (const w of walls(c, after + offset(t, zone) - 3 * HOUR)) {
    if (w > stop) break
    for (const i of instants(w, zone)) {
      if (i > t && (best === null || i < best)) {
        best = i
        stop = w + 3 * HOUR // a later wall time can still be an earlier instant around a clock change
      }
    }
  }
  return best
}

/** The second time a wall clock reading happens that day (an hour earlier, the clock read the same). */
function repeated(t: number, zone: string): boolean {
  const before = t - HOUR
  const o1 = offset(before, zone)
  const o2 = offset(t, zone)
  return o1 !== o2 && (before + o1) % HOUR === (t + o2) % HOUR && new Date(before + o1).getUTCHours() === new Date(t + o2).getUTCHours()
}

/**
 * The next run strictly after t, as heartbeat monitors expect it (cronschedule.Next): a job at a fixed hour runs once when clocks go back,
 * at the first of the two times; one whose hour field covers every hour runs in both copies of the hour.
 */
export function nextRun(c: Cron, t: number, zone: string): number | null {
  const n = cronNext(c, t, zone)
  if (n !== null && c.fields.hour.values.length < 24 && repeated(n, zone)) return cronNext(c, n, zone)
  return n
}

export function nextRuns(c: Cron, from: number, zone: string, n: number): number[] {
  const out: number[] = []
  for (let t: number | null = from; out.length < n; ) {
    t = nextRun(c, t, zone)
    if (t === null) break
    out.push(t)
  }
  return out
}

/** Heartbeats refuse a schedule that doesn't run within 400 days (February 30th): the first run, or null with the reason. */
export function firstRunWithin(c: Cron, from: number, zone: string): number | null {
  const first = nextRun(c, from, zone)
  return first !== null && first - from <= 400 * DAY ? first : null
}

// --- In words -------------------------------------------------------------------------------------------------------------------------------

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

/** "a", "a and b", "a, b and c". */
export function listText(items: string[]): string {
  return items.length <= 1 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`
}

export function ordinal(n: number): string {
  const tens = n % 100
  const suffix = tens >= 11 && tens <= 13 ? 'th' : ['th', 'st', 'nd', 'rd'][n % 10] ?? 'th'
  return `${n}${suffix}`
}

export function clock(h: number, m: number): string {
  if (m === 0 && h === 0) return 'midnight'
  if (m === 0 && h === 12) return 'noon'
  return `${h % 12 === 0 ? 12 : h % 12}:${String(m).padStart(2, '0')} ${h < 12 ? 'AM' : 'PM'}`
}

const hourName = (h: number) => (h === 0 ? 'midnight' : h === 12 ? 'noon' : `${h % 12} ${h < 12 ? 'AM' : 'PM'}`)

/** Values as runs: three or more in a row become "a through b". */
function runsText(values: number[], name: (v: number) => string): string {
  const out: string[] = []
  for (let i = 0; i < values.length; ) {
    let j = i
    while (j + 1 < values.length && values[j + 1] === values[j] + 1) j++
    if (j - i >= 2) out.push(`${name(values[i])} through ${name(values[j])}`)
    else for (let k = i; k <= j; k++) out.push(name(values[k]))
    i = j + 1
  }
  return listText(out)
}

/** A field that is one "every n" part (such as 0-59/15) from its smallest value: the step, else 0. */
function everyStep(f: Field, min: number, max: number): number {
  const p = f.parts[0]
  return f.parts.length === 1 && p.step > 1 && p.start === min && p.end === max ? p.step : 0
}

/** The step of a minute or hour field that is a steady "every n": it divides the hour or day, so the gap never changes. Else 0,
 * also for a step so long that the field has only its first value. */
function evenStep(f: Field, max: 59 | 23): number {
  const step = everyStep(f, 0, max)
  return f.values.length > 1 && (max + 1) % step === 0 ? step : 0
}

/** Whether a field steps unevenly: `0-59/45` runs at :00 and :45, then starts again. */
const uneven = (f: Field, max: 59 | 23) => everyStep(f, 0, max) > 0 && evenStep(f, max) === 0 && f.values.length > 1

const all = (f: Field, size: number) => f.values.length === size

/** The allowed values of one field, in words, for the field table. */
export function fieldText(key: FieldKey, f: Field): string {
  switch (key) {
    case 'minute':
      if (all(f, 60)) return 'every minute'
      if (evenStep(f, 59)) return `every ${evenStep(f, 59)} minutes (${listText(f.values.map(String))})`
      return runsText(f.values, String)
    case 'hour':
      if (all(f, 24)) return 'every hour'
      return runsText(f.values, hourName)
    case 'dom':
      if (all(f, 31)) return f.star ? 'any' : 'every day of the month'
      return runsText(f.values, ordinal)
    case 'month':
      if (all(f, 12)) return 'every month'
      return runsText(f.values, (v) => MONTHS[v - 1])
    case 'dow':
      if (all(f, 7)) return f.star ? 'any' : 'every day of the week'
      return runsText(f.values, (v) => DAYS[v])
  }
}

function timeText(c: Cron): { text: string; fixed: boolean } {
  const { minute: M, hour: H } = c.fields
  const plural = (n: number, w: string) => `${n} ${w}${n === 1 ? '' : 's'}`
  if (M.values.length * H.values.length <= 4 && !all(H, 24)) {
    const times = H.values.flatMap((h) => M.values.map((m) => clock(h, m)))
    return { text: `At ${listText(times)}`, fixed: true }
  }
  const mStep = evenStep(M, 59)
  const minutes = all(M, 60)
    ? 'Every minute'
    : mStep
      ? `Every ${mStep} minutes`
      : M.values.length === 1 && M.values[0] === 0
        ? 'On the hour'
        : M.values.length === 1
          ? `At ${plural(M.values[0], 'minute')} past the hour`
          : `At ${runsText(M.values, String)} minutes past the hour`
  if (all(H, 24)) {
    if (M.values.length === 1 && M.values[0] === 0) return { text: 'Every hour, on the hour', fixed: false }
    if (M.values.length === 1) return { text: `Every hour, at ${plural(M.values[0], 'minute')} past`, fixed: false }
    return { text: minutes, fixed: false }
  }
  const hStep = evenStep(H, 23)
  if (hStep) return { text: `${minutes}, every ${hStep} hours`, fixed: false }
  const lastMinute = M.values[M.values.length - 1]
  if (H.parts.length === 1 && H.parts[0].step === 1 && !H.parts[0].star) {
    return { text: `${minutes}, from ${clock(H.parts[0].start, M.values[0])} through ${clock(H.parts[0].end, lastMinute)}`, fixed: false }
  }
  if (H.parts.length === 1 && H.parts[0].step > 1 && H.values.length > 1) {
    return { text: `${minutes}, every ${H.parts[0].step} hours from ${hourName(H.values[0])} through ${hourName(H.values[H.values.length - 1])}`, fixed: false }
  }
  const hours = H.values.map(hourName)
  return { text: `${minutes}, in the ${runsText(H.values, hourName)} hour${hours.length === 1 ? '' : 's'}`, fixed: false }
}

function domText(f: Field): string {
  const step = everyStep(f, 1, 31)
  if (step && f.values.length > 6) return `every ${ordinal(step)} day of the month (the ${runsText(f.values.slice(0, 3), ordinal)} and so on)`
  return `the ${runsText(f.values, ordinal)} of the month`
}

function dowText(f: Field): string {
  const v = f.values.join(',')
  if (v === '1,2,3,4,5') return 'weekdays'
  if (v === '0,6') return 'weekends'
  if (f.values.length === 1) return `${DAYS[f.values[0]]}s`
  return runsText(f.values, (d) => DAYS[d])
}

export interface Explanation {
  /** One sentence: "At 9:00 AM, on weekdays". */
  sentence: string
  /** Things worth knowing about this expression. */
  notes: string[]
}

/** The expression in words. */
export function explain(c: Cron): Explanation {
  const { dom, month, dow } = c.fields
  const time = timeText(c)
  const notes: string[] = []
  const domAll = all(dom, 31)
  const dowAll = all(dow, 7)
  let days = ''
  if (dom.star || dow.star) {
    // A day must match both; the field written as * allows every day, so only the other one narrows it.
    if (!domAll) days = `on ${domText(dom)}`
    else if (!dowAll) days = `on ${dowText(dow)}`
  } else if (!domAll && !dowAll) {
    // Neither is *: a day matching either one counts.
    days = `on ${domText(dom)}, and on ${dowText(dow)}`
    notes.push('When both the day of month and the day of week are set, a day matching either one counts, not only a day matching both.')
  }
  if (!days && time.fixed) days = 'every day'
  const months = all(month, 12) ? '' : `in ${runsText(month.values, (m) => MONTHS[m - 1])}`
  const sentence = [time.text, days, months].filter(Boolean).join(', ')
  const late = dom.values.filter((d) => d >= 29)
  if (!domAll && late.length > 0) {
    notes.push(`Months without the ${listText(late.map(ordinal))} skip ${late.length === 1 ? 'that run' : 'those runs'}: cron doesn’t move a run to the last day of a shorter month.`)
  }
  const { minute, hour } = c.fields
  if (uneven(minute, 59)) {
    notes.push(`Steps count from the start of each hour, so this isn’t a steady every ${minute.parts[0].step} minutes.`)
  }
  if (uneven(hour, 23)) {
    notes.push(`Steps count from midnight each day, so this isn’t a steady every ${hour.parts[0].step} hours.`)
  }
  return { sentence, notes }
}
