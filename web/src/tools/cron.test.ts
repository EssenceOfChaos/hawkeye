import { describe, expect, it } from 'vitest'
// ?raw, as seo.test.ts reads the Caddyfile: the web image is built from web/ alone, where type-checking a JSON import outside it fails.
import agreementText from '../../../internal/cronschedule/testdata/agreement.json?raw'
import { clock, explain, fieldText, firstRunWithin, nextRuns, ordinal, parseCron } from './cron'

type Case = { expr: string; tz?: string; from: string; invalid?: boolean; next?: string[] }

const agreement = JSON.parse(agreementText) as Case[]

const iso = (t: number) => new Date(t).toISOString().replace('.000Z', 'Z')

function read(expr: string) {
  const r = parseCron(expr)
  if (!r.ok) throw new Error(`${expr}: ${r.error}`)
  return r.cron
}

describe('the explainer agrees with heartbeat monitors (internal/cronschedule)', () => {
  it('has the cases', () => {
    expect(agreement.length).toBeGreaterThan(100)
  })

  it.each(agreement.map((c) => [`${c.expr || '(empty)'}${c.tz ? ` in ${c.tz}` : ''} from ${c.from}`, c] as const))('%s', (_, c) => {
    const from = Date.parse(c.from)
    const zone = c.tz || 'UTC'
    const r = parseCron(c.expr)
    const valid = r.ok && firstRunWithin(r.cron, from, zone) !== null
    expect(!valid, r.ok ? 'reads it' : r.error).toBe(Boolean(c.invalid))
    if (r.ok && valid) expect(nextRuns(r.cron, from, zone, 5).map(iso)).toEqual(c.next)
  })
})

describe('parseCron', () => {
  it.each([
    ['', 'Enter a cron expression'],
    ['0 9 * *', 'This has 4 fields. Cron needs five'],
    ['0 0 9 * * *', 'A seconds or year field (as in Quartz or Spring)'],
    ['61 * * * *', 'Minute: 61 is above the largest value, 59.'],
    ['0 9 * * 7', 'Use 0 (or SUN) for Sunday.'],
    ['0 9 L * *', 'Quartz’s L, W or # syntax'],
    ['0 9 * * MON#1', 'Quartz’s L, W or # syntax'],
    ['5-1 * * * *', 'Minute: the range 5-1 runs backward.'],
    ['*/0 * * * *', 'a step of 0 isn’t allowed'],
    ['0 9 * * funday', 'Day of week: “funday” isn’t a number or a name.'],
    ['@every 5m', '@every is a fixed interval'],
    ['@HOURLY', 'in lowercase'],
    ['CRON_TZ=UTC 0 9 * * *', 'Choose the time zone below'],
  ])('explains what is wrong with %j', (expr, message) => {
    const r = parseCron(expr)
    expect(r.ok).toBe(false)
    if (!r.ok) expect(r.error).toContain(message)
  })

  it('reads a shortcut as its expression and keeps the shortcut', () => {
    const c = read('@weekly')
    expect(c.shortcut).toBe('@weekly')
    expect(c.fields.dow.values).toEqual([0])
  })

  it('refuses a schedule that never runs', () => {
    expect(firstRunWithin(read('0 0 30 2 *'), Date.parse('2027-01-04T12:00:00Z'), 'UTC')).toBeNull()
  })
})

describe('explain', () => {
  it.each([
    ['* * * * *', 'Every minute'],
    ['*/15 * * * *', 'Every 15 minutes'],
    ['0 * * * *', 'Every hour, on the hour'],
    ['30 * * * *', 'Every hour, at 30 minutes past'],
    ['0,15,45 * * * *', 'At 0, 15 and 45 minutes past the hour'],
    ['0 9 * * *', 'At 9:00 AM, every day'],
    ['0 0 * * *', 'At midnight, every day'],
    ['30 12 * * *', 'At 12:30 PM, every day'],
    ['0 9 * * 1-5', 'At 9:00 AM, on weekdays'],
    ['0 9,17 * * 1-5', 'At 9:00 AM and 5:00 PM, on weekdays'],
    ['0 10 * * 6,0', 'At 10:00 AM, on weekends'],
    ['0 9 * * mon,wed,fri', 'At 9:00 AM, on Monday, Wednesday and Friday'],
    ['5 4 * * sun', 'At 4:05 AM, on Sundays'],
    ['0 0 1 * *', 'At midnight, on the 1st of the month'],
    ['0 0 1,15 * *', 'At midnight, on the 1st and 15th of the month'],
    ['0 0 1 */3 *', 'At midnight, on the 1st of the month, in January, April, July and October'],
    ['30 2 * JAN-MAR MON,FRI', 'At 2:30 AM, on Monday and Friday, in January through March'],
    ['*/10 9-17 * * *', 'Every 10 minutes, from 9:00 AM through 5:50 PM'],
    ['0 9-17 * * 1-5', 'On the hour, from 9:00 AM through 5:00 PM, on weekdays'],
    ['0 */6 * * *', 'At midnight, 6:00 AM, noon and 6:00 PM, every day'],
    ['0 */4 * * *', 'On the hour, every 4 hours'],
    ['*/15 9,17 * * *', 'Every 15 minutes, in the 9 AM and 5 PM hours'],
    ['23 0-20/2 * * *', 'At 23 minutes past the hour, every 2 hours from midnight through 8 PM'],
    ['0 12 13 * 5', 'At noon, on the 13th of the month, and on Fridays'],
    ['*/45 * * * *', 'At 0 and 45 minutes past the hour'],
    ['*/45 9-17 * * *', 'At 0 and 45 minutes past the hour, from 9:00 AM through 5:45 PM'],
    ['0 */5 * * *', 'On the hour, every 5 hours from midnight through 8 PM'],
    ['*/10 */30 * * *', 'Every 10 minutes, in the midnight hour'],
    ['*/10 */24 * * *', 'Every 10 minutes, in the midnight hour'],
    ['*/60 * * * *', 'Every hour, on the hour'],
    ['0 9 ? * 1', 'At 9:00 AM, on Mondays'],
    ['0 9 1-31/1 * 1', 'At 9:00 AM, every day'],
    ['0 0 */2 * *', 'At midnight, on every 2nd day of the month (the 1st, 3rd and 5th and so on)'],
    ['@monthly', 'At midnight, on the 1st of the month'],
  ])('%s → %s', (expr, sentence) => {
    expect(explain(read(expr)).sentence).toBe(sentence)
  })

  it('says that an uneven step counts from the start of the hour or day, whichever hours and days run', () => {
    const minutes = 'Steps count from the start of each hour, so this isn’t a steady every 45 minutes.'
    const hours = 'Steps count from midnight each day, so this isn’t a steady every 5 hours.'
    // After the last run in an hour or day the gap can be shorter, longer or days long, so the note says nothing about it.
    for (const expr of ['*/45 * * * *', '*/45 9 * * *', '*/45 */2 * * *']) expect(explain(read(expr)).notes, expr).toEqual([minutes])
    for (const expr of ['0 */5 * * *', '0 */5 * * 1', '0 */5 1 * *']) expect(explain(read(expr)).notes, expr).toEqual([hours])
    for (const even of ['*/15 * * * *', '0 */6 * * *', '*/60 * * * *', '0 0 */2 * *']) expect(explain(read(even)).notes.join()).not.toContain('Steps count')
    expect(fieldText('minute', read('*/45 * * * *').fields.minute)).toBe('0 and 45')
  })

  it('warns that either day field matches, and that short months skip late days', () => {
    expect(explain(read('0 12 13 * 5')).notes[0]).toContain('a day matching either one counts')
    expect(explain(read('0 0 31 * *')).notes).toEqual(['Months without the 31st skip that run: cron doesn’t move a run to the last day of a shorter month.'])
    expect(explain(read('0 9 * * 1-5')).notes).toEqual([])
  })
})

describe('words', () => {
  it('formats clock times, ordinals and field values', () => {
    expect([clock(0, 0), clock(12, 0), clock(0, 30), clock(13, 5), clock(23, 59)]).toEqual(['midnight', 'noon', '12:30 AM', '1:05 PM', '11:59 PM'])
    expect([1, 2, 3, 4, 11, 12, 13, 21, 22, 23, 31].map(ordinal)).toEqual(['1st', '2nd', '3rd', '4th', '11th', '12th', '13th', '21st', '22nd', '23rd', '31st'])
    const c = read('*/15 9-17 1,15 * 1-5')
    expect(fieldText('minute', c.fields.minute)).toBe('every 15 minutes (0, 15, 30 and 45)')
    expect(fieldText('hour', c.fields.hour)).toBe('9 AM through 5 PM')
    expect(fieldText('dom', c.fields.dom)).toBe('1st and 15th')
    expect(fieldText('month', c.fields.month)).toBe('every month')
    expect(fieldText('dow', c.fields.dow)).toBe('Monday through Friday')
    expect(fieldText('dow', read('0 9 * * *').fields.dow)).toBe('any')
  })
})
