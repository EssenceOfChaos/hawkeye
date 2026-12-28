import { expiredAgo } from '../format'
import type { DnsReport, DomainReport, HeaderReport, SiteReport, SslReport } from '../api'

/** How one part of the website audit came out. `none` is for a part that has nothing to judge (a registry that publishes no expiry date). */
export type Tone = 'good' | 'warn' | 'bad' | 'none'

/** One part of the audit, shortened to a line: what it found and one sentence of detail. */
export interface Verdict {
  tone: Tone
  headline: string
  detail: string
}

const plural = (n: number, word: string) => `${n.toLocaleString()} ${word}${n === 1 ? '' : 's'}`
const date = (iso: string) => new Date(iso).toLocaleDateString('en-US', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' })

function expiresIn(days: number): string {
  if (days < 0) return `Expired ${expiredAgo(days)}`
  if (days === 0) return 'Expires today'
  return `Expires in ${plural(days, 'day')}`
}

const DOWN: Record<Exclude<SiteReport['reason'], 'ok' | 'http_4xx'>, string> = {
  http_5xx: 'The server is running but answers with an error, so visitors see one too.',
  dns: 'The name doesn’t resolve, so no browser can reach it.',
  connect: 'The server didn’t accept a connection on the web ports.',
  tls: 'The secure (HTTPS) connection failed, usually because of the certificate.',
  timeout: 'The server didn’t answer within about six seconds.',
  redirect: 'The home page redirects in a loop.',
  other: 'The request failed in a way we couldn’t classify.',
}

function responseTime(ms: number): string {
  return ms < 1000 ? `${ms.toLocaleString()} ms` : `${(ms / 1000).toFixed(1)} s`
}

export function siteVerdict(r: SiteReport): Verdict {
  if (r.reason === 'ok') {
    const time = r.response_time_ms !== undefined ? ` in ${responseTime(r.response_time_ms)}` : ''
    if (r.https_error) {
      return { tone: 'warn', headline: 'Up, but only over plain http', detail: `It answered with status ${r.status_code}${time}, but HTTPS failed.` }
    }
    const slow = r.speed === 'slow'
    return {
      tone: slow ? 'warn' : 'good',
      headline: slow ? 'Up, but slow' : 'Up',
      detail: `It answered with status ${r.status_code}${time}.`,
    }
  }
  if (r.reason === 'http_4xx') {
    return { tone: 'warn', headline: 'Up, but answers with an error', detail: `The home page answered with status ${r.status_code}. Some sites refuse automated requests.` }
  }
  return { tone: 'bad', headline: r.reason === 'http_5xx' && r.status_code ? `Down (status ${r.status_code})` : 'Down', detail: DOWN[r.reason] }
}

export function sslVerdict(r: SslReport): Verdict {
  const issuer = r.certificate.issuer_org ?? r.certificate.issuer_name
  switch (r.status) {
    case 'valid':
      return { tone: 'good', headline: `Valid for ${plural(r.days_remaining, 'more day')}`, detail: `Issued by ${issuer}, trusted by browsers.` }
    case 'expiring':
      return { tone: 'warn', headline: expiresIn(r.days_remaining), detail: `Renew it soon. Issued by ${issuer}.` }
    case 'expired':
      return { tone: 'bad', headline: expiresIn(r.days_remaining), detail: 'Browsers show visitors a security warning.' }
    case 'invalid': {
      const problem = r.problems.find((p) => p.severity === 'error') ?? r.problems[0]
      return { tone: 'bad', headline: 'Browsers will warn visitors', detail: problem?.message ?? 'The certificate doesn’t verify.' }
    }
  }
}

export function domainVerdict(r: DomainReport): Verdict {
  const registrar = r.registrar ? ` with ${r.registrar.replace(/\.$/, '')}` : ''
  switch (r.status) {
    case 'valid':
      return { tone: 'good', headline: `Registered for ${plural(r.days_remaining ?? 0, 'more day')}`, detail: `${r.domain} is registered until ${date(r.expires_at!)}${registrar}.` }
    case 'expiring':
      return { tone: 'warn', headline: expiresIn(r.days_remaining ?? 0), detail: `Renew ${r.domain}${registrar} before ${date(r.expires_at!)}.` }
    case 'expired':
      return { tone: 'bad', headline: expiresIn(r.days_remaining ?? 0), detail: `${r.domain}’s registration has lapsed; the site and its email can stop working.` }
    case 'unknown':
      return { tone: 'none', headline: 'Registered', detail: `${r.domain}’s registry doesn’t publish an expiry date.` }
  }
}

export function dnsVerdict(r: DnsReport): Verdict {
  const section = (type: string) => r.sections.find((s) => s.type === type)
  const records = (type: string) => section(type)?.records ?? []
  const v4 = records('A')
  const v6 = records('AAAA')
  const signed = r.dnssec ? 'DNSSEC signed.' : 'Not DNSSEC signed.'
  if (v4.length + v6.length === 0) {
    if (section('A')?.failed || section('AAAA')?.failed) {
      return { tone: 'warn', headline: 'Couldn’t read its addresses', detail: 'The resolver didn’t answer for A or AAAA records. Try again in a moment.' }
    }
    return { tone: 'bad', headline: 'No addresses', detail: 'The name has no A or AAAA records, so browsers can’t find it.' }
  }
  if ([...v4, ...v6].some((x) => x.private)) {
    return { tone: 'warn', headline: 'Points to a private address', detail: 'At least one address is a private one that visitors on the internet can’t reach.' }
  }
  const families = v4.length && v6.length ? 'IPv4 and IPv6 addresses.' : v4.length ? 'IPv4 addresses, no IPv6.' : 'IPv6 addresses only, no IPv4.'
  return { tone: 'good', headline: 'Resolves', detail: `${families} ${signed}` }
}

export function headerVerdict(r: HeaderReport): Verdict {
  const graded = r.findings.filter((f) => f.graded)
  const good = graded.filter((f) => f.result === 'pass').length
  const tone: Tone = r.grade === 'A+' || r.grade === 'A' ? 'good' : r.grade === 'B' || r.grade === 'C' ? 'warn' : 'bad'
  const detail = r.https ? `${good} of ${graded.length} security headers set well.` : 'The site doesn’t serve HTTPS, so the grade is F.'
  return { tone, headline: `Grade ${r.grade}`, detail }
}
