import { describe, expect, it } from 'vitest'
import type { DnsReport, DomainReport, HeaderReport, SiteReport, SslReport } from '../api'
import { dnsVerdict, domainVerdict, headerVerdict, siteVerdict, sslVerdict } from './audit'

const site: SiteReport = { host: 'example.com', url: 'https://example.com/', checked_at: '', verdict: 'up', reason: 'ok', status_code: 200, response_time_ms: 420, speed: 'fast' }

describe('siteVerdict', () => {
  it.each<[Partial<SiteReport>, string, string, string]>([
    [{}, 'good', 'Up', 'It answered with status 200 in 420 ms.'],
    [{ response_time_ms: 2345, speed: 'slow' }, 'warn', 'Up, but slow', 'It answered with status 200 in 2.3 s.'],
    [{ https_error: 'tls' }, 'warn', 'Up, but only over plain http', 'It answered with status 200 in 420 ms, but HTTPS failed.'],
    [{ verdict: 'error_response', reason: 'http_4xx', status_code: 404 }, 'warn', 'Up, but answers with an error', 'The home page answered with status 404. Some sites refuse automated requests.'],
    [{ verdict: 'down', reason: 'http_5xx', status_code: 503 }, 'bad', 'Down (status 503)', 'The server is running but answers with an error, so visitors see one too.'],
    [{ verdict: 'down', reason: 'timeout', status_code: undefined }, 'bad', 'Down', 'The server didn’t answer within about six seconds.'],
  ])('sums up %o', (extra, tone, headline, detail) => {
    expect(siteVerdict({ ...site, ...extra })).toEqual({ tone, headline, detail })
  })
})

const ssl = {
  host: 'example.com', checked_at: '', status: 'valid', days_remaining: 60, trusted: true, hostname_match: true, problems: [],
  certificate: { issuer_name: 'R11', issuer_org: 'Let’s Encrypt' }, chain: [],
} as unknown as SslReport

describe('sslVerdict', () => {
  it('names the issuer and the days left', () => {
    expect(sslVerdict(ssl)).toEqual({ tone: 'good', headline: 'Valid for 60 more days', detail: 'Issued by Let’s Encrypt, trusted by browsers.' })
    expect(sslVerdict({ ...ssl, status: 'expiring', days_remaining: 1 }).headline).toBe('Expires in 1 day')
    expect(sslVerdict({ ...ssl, status: 'expiring', days_remaining: 0 }).headline).toBe('Expires today')
    expect(sslVerdict({ ...ssl, status: 'expired', days_remaining: -3 })).toMatchObject({ tone: 'bad', headline: 'Expired 2 days ago' })
  })

  it('gives the first error for a certificate browsers reject', () => {
    const r = { ...ssl, status: 'invalid' as const, problems: [{ code: 'x', severity: 'warning' as const, message: 'Weak key.' }, { code: 'y', severity: 'error' as const, message: 'Wrong name.' }] }
    expect(sslVerdict(r)).toEqual({ tone: 'bad', headline: 'Browsers will warn visitors', detail: 'Wrong name.' })
  })
})

const domain: DomainReport = {
  domain: 'example.com', checked_at: '', source: 'rdap', status: 'valid', expires_at: '2027-08-13T04:00:00Z', days_remaining: 240,
  registrar: 'Example Registrar', registry_status: [], nameservers: [],
}

describe('domainVerdict', () => {
  it('sums up each status', () => {
    expect(domainVerdict(domain)).toEqual({ tone: 'good', headline: 'Registered for 240 more days', detail: 'example.com is registered until August 13, 2027 with Example Registrar.' })
    expect(domainVerdict({ ...domain, registrar: 'MarkMonitor Inc.' }).detail).toBe('example.com is registered until August 13, 2027 with MarkMonitor Inc.')
    expect(domainVerdict({ ...domain, status: 'expiring', days_remaining: 9 })).toMatchObject({ tone: 'warn', headline: 'Expires in 9 days' })
    expect(domainVerdict({ ...domain, status: 'expired', days_remaining: -1 })).toMatchObject({ tone: 'bad', headline: 'Expired less than a day ago' })
    expect(domainVerdict({ ...domain, status: 'unknown', expires_at: undefined, days_remaining: undefined })).toMatchObject({ tone: 'none', headline: 'Registered' })
  })
})

function dns(a: DnsReport['sections'][number]['records'], aaaa: DnsReport['sections'][number]['records'], extra: Partial<DnsReport> = {}): DnsReport {
  return { host: 'example.com', checked_at: '', resolvers: [], dnssec: false, sections: [{ type: 'A', records: a }, { type: 'AAAA', records: aaaa }], ...extra }
}

describe('dnsVerdict', () => {
  it('says which address families the name has and whether it is signed', () => {
    expect(dnsVerdict(dns([{ value: '1.2.3.4', ttl: 60 }], [{ value: '2001:db8::1', ttl: 60 }], { dnssec: true })))
      .toEqual({ tone: 'good', headline: 'Resolves', detail: 'IPv4 and IPv6 addresses. DNSSEC signed.' })
    expect(dnsVerdict(dns([{ value: '1.2.3.4', ttl: 60 }], [])).detail).toBe('IPv4 addresses, no IPv6. Not DNSSEC signed.')
  })

  it('flags no addresses, a private address and an unanswered lookup', () => {
    expect(dnsVerdict(dns([], []))).toMatchObject({ tone: 'bad', headline: 'No addresses' })
    expect(dnsVerdict(dns([{ value: '10.0.0.5', ttl: 60, private: true }], []))).toMatchObject({ tone: 'warn', headline: 'Points to a private address' })
    const failed = dns([], [])
    failed.sections[0].failed = true
    expect(dnsVerdict(failed)).toMatchObject({ tone: 'warn', headline: 'Couldn’t read its addresses' })
  })
})

describe('headerVerdict', () => {
  const graded = (results: string[]) => results.map((result, i) => ({ id: 'hsts', header: `H${i}`, result, detail: '', graded: true })) as HeaderReport['findings']
  const report = (grade: HeaderReport['grade'], https = true) => ({ grade, https, findings: graded(['pass', 'pass', 'warn', 'fail', 'pass', 'pass']) }) as HeaderReport

  it('maps the grade to a tone and counts the headers set well', () => {
    expect(headerVerdict(report('A'))).toEqual({ tone: 'good', headline: 'Grade A', detail: '4 of 6 security headers set well.' })
    expect(headerVerdict(report('C')).tone).toBe('warn')
    expect(headerVerdict(report('D')).tone).toBe('bad')
    expect(headerVerdict(report('F', false)).detail).toBe('The site doesn’t serve HTTPS, so the grade is F.')
  })
})
