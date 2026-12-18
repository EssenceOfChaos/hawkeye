import { describe, expect, it } from 'vitest'
import type { DomainReport, EmailFinding, EmailReport, HeaderFinding, HeaderReport, SslReport } from '../api'
import { reportHeading, reportHost, reportItems, singleFailure, siteHost, type Answer, type Answers, type Item } from './securityReport'

const ok = <T,>(report: T): Answer<T> => ({ ok: true, report })
const failed = (code: string, message = `${code} message`) => ({ ok: false as const, code, message })

const ssl = {
  host: 'example.com', checked_at: '', status: 'valid', days_remaining: 60, trusted: true, hostname_match: true, problems: [],
  certificate: { issuer_name: 'R11', issuer_org: 'Let’s Encrypt' }, chain: [],
} as unknown as SslReport

const header = (id: HeaderFinding['id'], result: HeaderFinding['result'] = 'pass', value?: string): HeaderFinding =>
  ({ id, header: id, result, value, detail: `${id} detail`, graded: true })
const HEADER_IDS = ['hsts', 'csp', 'content_type_options', 'frame', 'referrer_policy', 'permissions_policy', 'https_redirect', 'cookies'] as const
/** A site whose headers are all set well, with some findings replaced. */
const headers = (changes: HeaderFinding[] = [], extra: Partial<HeaderReport> = {}): HeaderReport => ({
  host: 'example.com', url: 'https://example.com/', status_code: 200, https: true, checked_at: '', grade: 'A+', headers: [],
  findings: [...HEADER_IDS.filter((id) => !changes.some((c) => c.id === id)).map((id) => header(id)), header('coop', 'info'), ...changes],
  ...extra,
})

const domain: DomainReport = { domain: 'example.com', checked_at: '', source: 'rdap', status: 'valid', expires_at: '2027-08-13T04:00:00Z', days_remaining: 240, registry_status: [], nameservers: [] }
const email = (dmarc: EmailFinding['code'] = 'ok', spf: EmailFinding['code'] = 'ok'): EmailReport => ({
  domain: 'example.com', checked_at: '',
  findings: [
    { id: 'dmarc', code: dmarc, result: dmarc === 'ok' ? 'pass' : dmarc === 'unavailable' ? 'unknown' : ['monitor_only', 'no_reports', 'partial', 'subdomains_open'].includes(dmarc) ? 'warn' : 'fail' },
    { id: 'spf', code: spf, result: spf === 'ok' ? 'pass' : spf === 'unavailable' ? 'unknown' : spf === 'multiple' || spf === 'allow_all' ? 'fail' : 'warn' },
  ],
})

const good: Answers = { ssl: ok(ssl), headers: ok(headers()), domain: ok(domain), email: ok(email()) }
const items = (a: Partial<Answers>) => reportItems({ ...good, ...a })
const at = (level: Item['level'], list: Item[]) => list.filter((i) => i.level === level).map((i) => i.id)
const problems = (list: Item[]) => list.filter((i) => i.level === 'first' || i.level === 'worth')

describe('reportItems', () => {
  it('finds nothing to fix on a site that has everything, and leaves out what isn’t judged', () => {
    const list = reportItems(good)
    expect(problems(list)).toEqual([])
    expect(at('unchecked', list)).toEqual([])
    expect(at('good', list)).toEqual(['certificate', 'registration', 'https_redirect', 'dmarc', 'spf', 'csp', 'frame', 'hsts', 'content_type_options', 'cookies', 'referrer_policy', 'permissions_policy'])
  })

  it.each<[string, Partial<Answers>, Item['level'], string]>([
    ['certificate', { ssl: ok({ ...ssl, status: 'expired', days_remaining: -2 }) }, 'first', 'The certificate has expired'],
    ['certificate', { ssl: ok({ ...ssl, status: 'invalid' }) }, 'first', 'Browsers don’t trust the certificate'],
    ['certificate', { ssl: ok({ ...ssl, status: 'expiring', days_remaining: 12 }) }, 'worth', 'The certificate expires in 12 days'],
    ['certificate', { ssl: ok({ ...ssl, status: 'expiring', days_remaining: 1 }) }, 'worth', 'The certificate expires in 1 day'],
    ['certificate', { ssl: ok({ ...ssl, status: 'expiring', days_remaining: 0 }) }, 'worth', 'The certificate expires today'],
    ['certificate', { ssl: ok({ ...ssl, problems: [{ code: 'weak_key', severity: 'warning', message: 'Weak.' }] }) }, 'worth', 'The certificate is weak'],
    ['https', { headers: ok(headers([], { https: false })) }, 'first', 'The site isn’t served over HTTPS'],
    ['https_redirect', { headers: ok(headers([header('https_redirect', 'fail')])) }, 'first', 'http:// doesn’t lead to https://'],
    ['dmarc', { email: ok(email('missing')) }, 'first', 'Anyone can send email that looks like it’s from example.com'],
    ['dmarc', { email: ok(email('invalid')) }, 'first', 'Anyone can send email that looks like it’s from example.com'],
    ['dmarc', { email: ok(email('monitor_only')) }, 'worth', 'Fake email from example.com is watched, not blocked'],
    ['dmarc', { email: ok(email('no_reports')) }, 'worth', 'Fake email from example.com isn’t blocked'],
    ['dmarc', { email: ok(email('partial')) }, 'worth', 'Not all fake email from example.com is blocked'],
    ['dmarc', { email: ok(email('subdomains_open')) }, 'worth', 'Fake email from subdomains of example.com isn’t blocked'],
    ['spf', { email: ok(email('ok', 'multiple')) }, 'first', 'The list of servers allowed to send email for example.com doesn’t work'],
    ['spf', { email: ok(email('ok', 'allow_all')) }, 'first', 'The list of servers allowed to send email for example.com doesn’t work'],
    ['spf', { email: ok(email('ok', 'missing')) }, 'worth', 'No list of servers allowed to send email for example.com'],
    ['spf', { email: ok(email('ok', 'neutral')) }, 'worth', 'The list of servers allowed to send email for example.com isn’t enforced'],
    ['spf', { email: ok(email('ok', 'no_all')) }, 'worth', 'The list of servers allowed to send email for example.com isn’t enforced'],
    ['csp', { headers: ok(headers([header('csp', 'fail')])) }, 'worth', 'No Content Security Policy'],
    ['csp', { headers: ok(headers([header('csp', 'warn', 'script-src *')])) }, 'worth', 'The Content Security Policy has gaps'],
    ['frame', { headers: ok(headers([header('frame', 'fail')])) }, 'worth', 'Other sites can embed this one'],
    ['hsts', { headers: ok(headers([header('hsts', 'warn', 'max-age=60')])) }, 'worth', 'Browsers aren’t told to always use HTTPS'],
    ['content_type_options', { headers: ok(headers([header('content_type_options', 'fail')])) }, 'worth', 'Browsers may guess file types'],
    ['referrer_policy', { headers: ok(headers([header('referrer_policy', 'warn')])) }, 'worth', 'The referrer policy is missing or weak'],
    ['permissions_policy', { headers: ok(headers([header('permissions_policy', 'warn')])) }, 'worth', 'Unused browser features aren’t turned off'],
    ['cookies', { headers: ok(headers([header('cookies', 'warn')])) }, 'worth', 'Cookies can be sent without encryption'],
    ['server_info', { headers: ok(headers([header('server_info', 'warn', 'nginx/1.18')])) }, 'worth', 'The server shows its software version'],
    ['registration', { domain: ok({ ...domain, status: 'expired', days_remaining: -1 }) }, 'first', 'The domain’s registration has expired'],
    ['registration', { domain: ok({ ...domain, status: 'expiring', days_remaining: 9 }) }, 'worth', 'The domain expires in 9 days'],
  ])('%s: %o', (id, answers, level, title) => {
    const found = problems(items(answers))
    expect(found.map((i) => i.id)).toEqual([id])
    expect(found[0]).toMatchObject({ level, title })
    expect(found[0].detail).not.toBe('')
    expect(found[0].fix?.text).toBeTruthy()
  })

  it('never suggests copying a header that could break the site', () => {
    const list = items({ headers: ok(headers([header('csp', 'fail'), header('hsts', 'fail')])) })
    expect(list.find((i) => i.id === 'csp')?.fix?.example).toMatch(/^Content-Security-Policy-Report-Only: /)
    expect(list.find((i) => i.id === 'hsts')?.fix?.example).toBe('Strict-Transport-Security: max-age=31536000')
  })

  it('gives no ready-made SPF record for a domain that sends email', () => {
    const spf = items({ email: ok(email('missing', 'missing')) }).filter((i) => i.id === 'spf')[0]
    expect(spf.fix?.example).toBeUndefined()
  })

  it('tells someone with no DMARC reports to ask for them before blocking anything', () => {
    const [dmarc] = items({ email: ok(email('no_reports')) })
    expect(dmarc.detail).not.toContain('reports fakes')
    expect(dmarc.fix?.text).toMatch(/^First add rua=mailto:/)
  })

  it('says to replace the SPF record’s all, since a second one after it is never read', () => {
    const fix = (code: EmailFinding['code']) => items({ email: ok(email('ok', code)) }).find((i) => i.id === 'spf')?.fix?.text
    expect(fix('allow_all')).toMatch(/^Replace /)
    expect(fix('neutral')).toMatch(/^Replace \?all /)
    expect(fix('no_all')).toMatch(/^End the record with ~all/)
  })

  it('names the registered domain in the email findings, not the host', () => {
    const r = { ...email('missing'), domain: 'example.co.uk', host: 'shop.example.co.uk' }
    const dmarc = items({ email: ok(r) })[0]
    expect(dmarc.title).toBe('Anyone can send email that looks like it’s from example.co.uk')
    expect(dmarc.fix?.text).toContain('_dmarc.example.co.uk')
  })

  it('shows one problem, not four, for an expired certificate', () => {
    const plain = headers([header('hsts', 'fail'), header('https_redirect', 'fail')], { https: false, https_error: 'tls' })
    const list = items({ ssl: ok({ ...ssl, status: 'expired', days_remaining: -2 }), headers: ok(plain) })
    expect(problems(list).map((i) => i.id)).toEqual(['certificate'])
  })

  it('shows one problem for a site without HTTPS', () => {
    const plain = headers([header('hsts', 'fail'), header('https_redirect', 'fail')], { https: false, https_error: 'connect' })
    const list = items({ ssl: failed('CONNECT_FAILED'), headers: ok(plain) })
    expect(problems(list).map((i) => i.id)).toEqual(['https'])
    expect(at('unchecked', list)).toEqual([])
  })

  it('says the certificate wasn’t checked when that check didn’t run, though the page came over http', () => {
    const plain = ok(headers([], { https: false, https_error: 'tls' }))
    for (const code of ['HOST_RATE_LIMITED', 'BUSY', 'HOST_TIMEOUT']) expect(at('unchecked', items({ ssl: failed(code), headers: plain }))).toEqual(['certificate'])
    for (const code of ['CONNECT_FAILED', 'NO_TLS']) expect(at('unchecked', items({ ssl: failed(code), headers: plain }))).toEqual([])
  })

  it('doesn’t call cookies good on a page read over http, where Secure isn’t judged', () => {
    expect(items({ headers: ok(headers([], { https: false })) }).map((i) => i.id)).not.toContain('cookies')
  })

  it('doesn’t judge the headers of an error page', () => {
    const blocked = headers([header('csp', 'fail'), header('cookies', 'warn'), header('server_info', 'warn'), header('https_redirect', 'fail')], { status_code: 403 })
    const list = items({ headers: ok(blocked) })
    expect(problems(list)).toEqual([])
    expect(list.filter((i) => i.level === 'unchecked')).toEqual([
      { id: 'headers', level: 'unchecked', title: 'Browser protection', detail: 'The home page answered our check with status 403, so we can’t tell what it sends to visitors.' },
    ])
    expect(at('good', list)).toEqual(['certificate', 'registration', 'dmarc', 'spf'])
  })

  it('reports a site on a provider’s domain without domain or email', () => {
    const a = { ...good, domain: failed('INVALID_HOST', 'Not registered on its own.'), email: failed('INVALID_HOST', 'No email settings of its own.') }
    expect(singleFailure(a, 'name.github.io')).toBeNull()
    expect(reportItems(a).filter((i) => i.level === 'unchecked').map((i) => [i.title, i.detail])).toEqual([
      ['Domain registration', 'Not registered on its own.'], ['Email spoofing', 'No email settings of its own.'],
    ])
  })

  it('never counts a failed check as good', () => {
    const list = reportItems({ ssl: failed('HOST_TIMEOUT'), headers: failed('HOST_TIMEOUT'), domain: failed('BUSY'), email: ok(email('unavailable')) })
    expect(at('good', list)).toEqual(['spf'])
    expect(list.filter((i) => i.level === 'unchecked').map((i) => i.title)).toEqual(['Certificate', 'Domain registration', 'DMARC', 'Browser protection'])
    expect(at('unchecked', items({ domain: ok({ ...domain, status: 'unknown', expires_at: undefined, days_remaining: undefined }) }))).toEqual(['registration'])
  })

  it('puts what to fix first at the top', () => {
    const list = items({ email: ok(email('missing')), headers: ok(headers([header('csp', 'fail')])), domain: failed('BUSY') })
    expect([...new Set(list.map((i) => i.level))]).toEqual(['first', 'worth', 'good', 'unchecked'])
  })

  it('never calls a site secure or safe', () => {
    const every: Partial<Answers>[] = [
      {}, { ssl: ok({ ...ssl, status: 'expired' }) }, { ssl: ok({ ...ssl, status: 'invalid' }) }, { ssl: ok({ ...ssl, status: 'expiring' }) },
      { headers: ok(headers([], { https: false })) }, { headers: ok(headers([...HEADER_IDS, 'server_info' as const].map((id) => header(id, 'fail')))) },
      ...(['missing', 'invalid', 'monitor_only', 'no_reports', 'partial', 'subdomains_open', 'unavailable'] as const).map((c) => ({ email: ok(email(c)) })),
      ...(['missing', 'multiple', 'allow_all', 'neutral', 'no_all', 'unavailable'] as const).map((c) => ({ email: ok(email('ok', c)) })),
      ...(['expired', 'expiring', 'unknown'] as const).map((status) => ({ domain: ok({ ...domain, status }) })),
    ]
    for (const a of every) {
      const list = items(a)
      // The Secure cookie flag, with its capital, is a name.
      for (const text of [reportHeading('example.com', list), ...list.flatMap((i) => [i.title, i.detail, i.fix?.text ?? ''])]) {
        expect(text).not.toMatch(/\b(secure|safe)\b/)
      }
    }
  })
})

describe('singleFailure', () => {
  it('says once what all four checks said', () => {
    const f = failed('INVALID_HOST', 'Enter a domain name.')
    expect(singleFailure({ ssl: f, headers: f, domain: f, email: f }, 'localhost')).toBe('Enter a domain name.')
  })

  it('says a mistyped subdomain doesn’t exist, though its domain does', () => {
    const f = failed('HOST_NOT_FOUND', 'We could not find that domain.')
    expect(singleFailure({ ...good, ssl: f, headers: f }, 'wwww.example.com')).toBe('We couldn’t find wwww.example.com. Check the spelling and try again.')
  })

  it('says so when only one of the two site checks could tell, rather than reporting on the parent domain', () => {
    const f = failed('HOST_NOT_FOUND')
    const message = 'We couldn’t find wwww.example.com. Check the spelling and try again.'
    expect(singleFailure({ ...good, ssl: f, headers: failed('BUSY') }, 'wwww.example.com')).toBe(message)
    expect(singleFailure({ ...good, ssl: failed('HOST_RATE_LIMITED'), headers: f }, 'wwww.example.com')).toBe(message)
    expect(singleFailure({ ...good, ssl: f }, 'example.com')).toBeNull()
  })

  it('says when the name isn’t registered at all', () => {
    const f = failed('HOST_NOT_FOUND', 'We could not find that domain.')
    expect(singleFailure({ ssl: f, headers: f, email: f, domain: failed('DOMAIN_NOT_REGISTERED', 'The registry has no record of it.') }, 'nope-example.com'))
      .toBe('We couldn’t find nope-example.com. The registry has no record of it.')
  })

  it('lets a report stand when some checks answered', () => {
    expect(singleFailure(good, 'example.com')).toBeNull()
    expect(singleFailure({ ...good, ssl: failed('HOST_TIMEOUT'), headers: failed('HOST_TIMEOUT') }, 'example.com')).toBeNull()
  })
})

describe('siteHost', () => {
  it.each([
    ['example.com', 'example.com'], [' http://example.com ', 'example.com'], ['HTTPS://example.com/account?token=x#y', 'example.com'],
    ['example.com:80', 'example.com'], ['https://example.com:443/', 'example.com'], ['example.com/a', 'example.com'], ['example.com?a', 'example.com'],
    // Left for the server to refuse, with its reason.
    ['example.com:8080', 'example.com:8080'], ['ftp://example.com', 'ftp://example.com'], ['me@example.com', 'me@example.com'], ['https://', 'https://'],
  ])('%s', (typed, host) => expect(siteHost(typed)).toBe(host))
})

describe('reportHost', () => {
  it('is the host that was checked, not what was typed', () => {
    const f = failed('HOST_NOT_FOUND')
    expect(reportHost(good, 'https://example.com/account')).toBe('example.com')
    expect(reportHost({ ...good, ssl: f, headers: f, email: ok({ ...email(), host: 'wwww.example.com' }) }, 'https://wwww.example.com/x')).toBe('wwww.example.com')
    expect(reportHost({ ssl: f, headers: f, domain: f, email: f }, 'nope')).toBe('nope')
  })
})

describe('reportHeading', () => {
  const item = (level: Item['level']): Item => ({ id: level, level, title: 't', detail: 'd' })
  it.each<[Item['level'][], string]>([
    [['first', 'good'], 'example.com: 1 thing to fix'],
    [['first', 'worth', 'worth', 'worth', 'unchecked'], 'example.com: 4 things to fix'],
    [['good'], 'example.com: no problems found in what we checked'],
    [['good', 'unchecked'], 'example.com: no problems found in the checks that ran'],
    [['unchecked', 'unchecked'], 'We couldn’t check example.com'],
  ])('%o', (levels, heading) => {
    expect(reportHeading('example.com', levels.map(item))).toBe(heading)
  })
})
