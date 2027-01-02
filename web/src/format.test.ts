import { describe, expect, it } from 'vitest'
import { availableRanges, everyInterval, openingRange, formatMoney, formatShortDateTime, formatMs, formatUntil, formatPeriod, formatUptime, reportMonths, reportPdfPath, shortInterval, statusUptime, timeAgo, traceHref, expiredAgo } from './format'

describe('format', () => {
  it('formats uptime without false precision or rounding up', () => {
    expect(formatUptime(100)).toBe('100%')
    expect(formatUptime(99.966)).toBe('99.966%')
    expect(formatUptime(99.9)).toBe('99.9%')
    expect(formatUptime(90)).toBe('90%')
  })
  it('shows status page uptime to three decimals, truncated, so 99.9% and 99.99% read apart and nothing rounds up to 100%', () => {
    expect(statusUptime(100)).toBe('100.000%')
    expect(statusUptime(99.9996)).toBe('99.999%')
    expect(statusUptime(99.99)).toBe('99.990%')
    for (const v of [99.957, 99.123, 98.765, 57.123, 99.001, 0.57]) expect(statusUptime(v)).toBe(`${v.toFixed(3)}%`) // floating-point error never costs a step
  })
  it('formats response times', () => {
    expect(formatMs(null)).toBe('—')
    expect(formatMs(250)).toBe('250 ms')
    expect(formatMs(1500)).toBe('1.50 s')
  })
  it('offers only ranges within the plan history', () => {
    expect(availableRanges(7)).toEqual(['24h', '7d'])
    expect(availableRanges(90)).toEqual(['24h', '7d', '30d', '90d'])
    expect(availableRanges(365)).toEqual(['24h', '7d', '30d', '90d', '365d'])
    expect(availableRanges(730)).toEqual(['24h', '7d', '30d', '90d', '365d', '730d'])
  })
  it('shows plan prices exactly, never rounded to the nearest dollar', () => {
    expect(formatMoney(0)).toBe('$0')
    expect(formatMoney(1900)).toBe('$19')
    expect(formatMoney(5900)).toBe('$59')
    expect(formatMoney(1999)).toBe('$19.99')
    expect(formatMoney(2050)).toBe('$20.50')
    expect(formatMoney(99)).toBe('$0.99')
    expect(formatMoney(100000)).toBe('$1,000')
  })
})

describe('reportMonths', () => {
  const now = new Date('2026-10-25T12:00:00Z')

  it('lists the current month so far, then whole months inside the history the plan keeps', () => {
    const months = reportMonths(90, now)
    expect(months.map((m) => m.value)).toEqual(['2026-10', '2026-09', '2026-08'])
    expect(months[0]).toMatchObject({ label: 'October 2026 (so far)', partial: true })
    expect(months[1]).toMatchObject({ label: 'September 2026', partial: false })
  })

  it('goes back about a year on a plan that keeps a year', () => {
    const months = reportMonths(365, now)
    expect(months[0].value).toBe('2026-10')
    expect(months.at(-1)?.value).toBe('2025-11')
  })

  it('always offers the current month and handles the turn of the year', () => {
    expect(reportMonths(7, now).map((m) => m.value)).toEqual(['2026-10'])
    // 60 days back from 5 Jan is 6 Nov: November is partly outside the kept history, so it is left out rather than reported short.
    expect(reportMonths(60, new Date('2027-01-05T00:00:00Z')).map((m) => m.value)).toEqual(['2027-01', '2026-12'])
  })
})

describe('reportPdfPath', () => {
  it('addresses one website and month', () => {
    expect(reportPdfPath('3f2a-b1', '2026-09')).toBe('/api/v1/monitors/3f2a-b1/report.pdf?month=2026-09')
  })

  it('cannot be made to change the path or the query by what is passed in', () => {
    expect(reportPdfPath('../../auth/me?x=', '2026-09')).toBe('/api/v1/monitors/..%2F..%2Fauth%2Fme%3Fx%3D/report.pdf?month=2026-09')
    expect(reportPdfPath('m1', '2026-09&download=1#x')).toBe('/api/v1/monitors/m1/report.pdf?month=2026-09%26download%3D1%23x')
    expect(reportPdfPath('m1', 'javascript:alert(1)')).toMatch(/^\/api\/v1\/monitors\/m1\/report\.pdf\?month=javascript%3Aalert/)
  })
})

describe('timeAgo', () => {
  const now = Date.parse('2026-11-07T12:00:00Z')
  const ago = (s: number) => timeAgo(new Date(now - s * 1000).toISOString(), now)
  it('says how long ago, in the largest whole unit', () => {
    expect(ago(10)).toBe('just now')
    expect(ago(50)).toBe('1 minute ago')
    expect(ago(3 * 60)).toBe('3 minutes ago')
    expect(ago(59 * 60 + 59)).toBe('59 minutes ago')
    expect(ago(60 * 60)).toBe('1 hour ago')
    expect(ago(5 * 3600 + 1800)).toBe('5 hours ago')
    expect(ago(24 * 3600)).toBe('1 day ago')
    expect(ago(2 * 86400 + 3600)).toBe('2 days ago')
  })
  it('treats a time slightly in the future, or nonsense, as now', () => {
    expect(ago(-30)).toBe('just now')
    expect(timeAgo('not a date', now)).toBe('just now')
  })
})

describe('the range a monitor’s page opens on', () => {
  const paid = ['24h', '7d', '30d', '90d']
  it('is the last 24 hours, unless a job runs too seldom to say anything about a day', () => {
    expect(openingRange(3600, paid)).toBe('24h')
    expect(openingRange(6 * 3600, paid)).toBe('7d')
    expect(openingRange(86400, paid)).toBe('30d')
    expect(openingRange(7 * 86400, paid)).toBe('90d')
  })
  it('is never longer than the plan keeps', () => {
    expect(openingRange(86400, ['24h', '7d'])).toBe('7d')
    expect(openingRange(30 * 86400, paid)).toBe('90d')
  })
})

describe('check intervals', () => {
  it('says seconds for intervals under a minute', () => {
    expect(formatPeriod(30)).toBe('30 seconds')
    expect(formatPeriod(60)).toBe('1 minute')
    expect(formatPeriod(300)).toBe('5 minutes')
    expect(shortInterval(30)).toBe('30 sec')
    expect(shortInterval(600)).toBe('10 min')
    expect(shortInterval(3600)).toBe('1 hour')
  })

  it('says “every minute” after “every”, never “every 1 min”', () => {
    expect(everyInterval(60)).toBe('every minute')
    expect(everyInterval(3600)).toBe('every hour')
    expect(everyInterval(86400)).toBe('every day')
    expect(everyInterval(30)).toBe('every 30 seconds')
    expect(everyInterval(300)).toBe('every 5 minutes')
  })
})

describe('formatShortDateTime', () => {
  it('leaves out the year only when it is the current one', () => {
    const now = new Date('2026-11-21T12:00:00')
    const thisYear = formatShortDateTime('2026-11-21T19:13:37', now)
    expect(thisYear).toMatch(/13:37/)
    expect(thisYear).not.toMatch(/2026/)
    expect(formatShortDateTime('2025-12-31T23:59:59', now)).toMatch(/2025/)
  })
})

describe('formatUntil', () => {
  const now = new Date(2026, 11, 13, 17, 0)
  it('gives only the time, without seconds, for later today', () => {
    expect(formatUntil(new Date(2026, 11, 13, 19, 54, 55).toISOString(), now)).toBe(new Date(2026, 11, 13, 19, 54).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' }))
  })
  it('adds the day when it ends on another day', () => {
    const s = formatUntil(new Date(2026, 11, 14, 1, 30).toISOString(), now)
    expect(s).toContain('14')
    expect(s).not.toMatch(/:\d\d:\d\d/)
  })
})

describe('traceHref', () => {
  it('keeps http and https links and drops anything else', () => {
    expect(traceHref('https://jaeger.example.com/trace/abc')).toBe('https://jaeger.example.com/trace/abc')
    expect(traceHref('http://localhost:16686/trace/abc')).toBe('http://localhost:16686/trace/abc')
    expect(traceHref('javascript:alert(1)')).toBeUndefined()
    expect(traceHref('not a url')).toBeUndefined()
    expect(traceHref(null)).toBeUndefined()
  })
})

describe('expiredAgo', () => {
  // The server's days_remaining is -1 from the moment something expires until a full day has passed (SSLDaysRemaining in internal/checks/ssl.go).
  it.each([[-1, 'less than a day ago'], [-2, '1 day ago'], [-3, '2 days ago'], [-4278, '4,277 days ago']])('%d is %s', (days, words) => {
    expect(expiredAgo(days)).toBe(words)
  })
})
