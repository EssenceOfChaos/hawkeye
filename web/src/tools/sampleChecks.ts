import type { HeaderFinding, HeaderReport, SslReport } from '../api'

// What the SSL and security headers checkers show before a check, drawn by the same code as a real report. The site is made up.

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
