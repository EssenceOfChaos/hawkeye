import type { DnsReport, DomainReport, HeaderFinding, HeaderReport, SiteReport, SslReport } from '../api'
import { dnsVerdict, domainVerdict, headerVerdict, siteVerdict, sslVerdict } from './audit'
import type { Outcome, Outcomes } from './useSiteAudit'

// What the free checkers show before a check, drawn by the same code as a real report. The site is made up.

const HOST = 'yoursite.example'

export const SAMPLE_CERTIFICATE: SslReport = {
  host: HOST, checked_at: '2026-12-10T12:00:00Z', status: 'valid', days_remaining: 52, trusted: true, hostname_match: true, problems: [], chain: [],
  certificate: {
    subject_name: HOST, issuer_name: 'Example CA', not_before: '2026-11-02T12:00:00Z', not_after: '2027-01-31T12:00:00Z', dns_names: [HOST, `www.${HOST}`],
    serial_number: '', signature_algorithm: '', key_algorithm: '', sha256_fingerprint: '',
  },
}

const graded = (id: HeaderFinding['id'], header: string, result: HeaderFinding['result']): HeaderFinding => ({ id, header, result, detail: '', graded: true })
export const SAMPLE_HEADERS: HeaderReport = {
  host: HOST, url: `https://${HOST}/`, status_code: 200, https: true, checked_at: '2026-12-10T12:00:00Z', grade: 'C', headers: [],
  findings: [
    graded('hsts', 'Strict-Transport-Security', 'pass'),
    graded('csp', 'Content-Security-Policy', 'fail'),
    graded('content_type_options', 'X-Content-Type-Options', 'pass'),
    graded('frame', 'X-Frame-Options', 'pass'),
    graded('referrer_policy', 'Referrer-Policy', 'pass'),
    graded('permissions_policy', 'Permissions-Policy', 'fail'),
  ],
}

export const SAMPLE_SITE: SiteReport = {
  host: HOST, url: `https://${HOST}/`, checked_at: '2026-12-10T12:00:00Z', verdict: 'up', reason: 'ok', status_code: 200, response_time_ms: 420, speed: 'fast',
}

export const SAMPLE_DOMAIN: DomainReport = {
  domain: HOST, checked_at: '2026-12-10T12:00:00Z', source: 'rdap', status: 'valid', created_at: '2019-08-10T12:00:00Z', updated_at: '2026-08-02T12:00:00Z',
  expires_at: '2027-08-10T12:00:00Z', days_remaining: 243, registrar: 'Example Registrar', registry_status: [], nameservers: [`ns1.${HOST}`, `ns2.${HOST}`], dnssec: true,
}

export const SAMPLE_DNS: DnsReport = {
  host: HOST, checked_at: '2026-12-10T12:00:00Z', resolvers: ['Cloudflare (1.1.1.1)'], dnssec: true,
  sections: [
    { type: 'A', records: [{ value: '192.0.2.10', ttl: 300 }] },
    { type: 'AAAA', records: [{ value: '2001:db8::10', ttl: 300 }] },
    { type: 'CNAME', records: [] },
    { type: 'MX', records: [{ value: '10 mail.example.net', ttl: 3600 }] },
    { type: 'NS', records: [{ value: 'ns1.example.net', ttl: 86400 }, { value: 'ns2.example.net', ttl: 86400 }] },
    { type: 'TXT', records: [{ value: 'v=spf1 include:_spf.example.net ~all', ttl: 3600 }, { value: 'google-site-verification=abc123', ttl: 3600 }] },
  ],
}

export const SAMPLE_CNAME: DnsReport = {
  ...SAMPLE_DNS, host: `www.${HOST}`,
  sections: [{ type: 'A', records: [{ value: '192.0.2.10', ttl: 300 }] }, { type: 'AAAA', records: [] }, { type: 'CNAME', records: [{ value: 'shops.example.net', ttl: 3600 }] }],
}

const done = (verdict: Extract<Outcome, { state: 'done' }>['verdict']): Outcome => ({ state: 'done', verdict, host: HOST })
/** The audit of the same site, with a certificate that is about to expire. */
export const SAMPLE_AUDIT: { host: string; outcomes: Outcomes } = {
  host: HOST,
  outcomes: {
    site: done(siteVerdict(SAMPLE_SITE)),
    ssl: done(sslVerdict({ ...SAMPLE_CERTIFICATE, status: 'expiring', days_remaining: 12 })),
    domain: done(domainVerdict(SAMPLE_DOMAIN)),
    dns: done(dnsVerdict(SAMPLE_DNS)),
    headers: done(headerVerdict(SAMPLE_HEADERS)),
  },
}
