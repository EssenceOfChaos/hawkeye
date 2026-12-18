import type { DomainReport, EmailReport, HeaderFinding, HeaderReport, SslReport } from '../api'
import { domainVerdict, sslVerdict } from './audit'
import { HEADER_ADVICE } from './headerAdvice'

// The website security report (docs/plan-security-report.md): the answers of four checks, turned into one ordered list. It never calls a site
// secure or safe, and a check that didn't run is listed as unchecked, never as good.

/** What one of the four checks answered: its report, or why there is none. */
export type Answer<T> = { ok: true; report: T } | { ok: false; code?: string; message: string }
export interface Answers {
  ssl: Answer<SslReport>
  headers: Answer<HeaderReport>
  domain: Answer<DomainReport>
  email: Answer<EmailReport>
}

/** Fix first, worth fixing, looks good, or couldn't be checked. */
export type Level = 'first' | 'worth' | 'good' | 'unchecked'
export interface Item {
  id: string
  level: Level
  title: string
  detail: string
  /** How to fix it, on every problem. The example is there only when it can be pasted without breaking the site. */
  fix?: { text: string; example?: string }
}

const LEVELS: readonly Level[] = ['first', 'worth', 'good', 'unchecked']
/** Within a level: what breaks the site on a date first, then by how much it exposes. */
const ORDER = ['certificate', 'registration', 'https', 'https_redirect', 'dmarc', 'spf', 'email', 'headers', 'csp', 'frame', 'hsts', 'content_type_options',
  'cookies', 'referrer_policy', 'permissions_policy', 'server_info']

const inDays = (n: number) => (n <= 0 ? 'today' : `in ${n.toLocaleString('en-US')} day${n === 1 ? '' : 's'}`)

const RENEW_CERTIFICATE = 'Renew it with your host or certificate provider, then turn on automatic renewal.'

function certificate(r: SslReport): Item {
  const id = 'certificate'
  const { detail } = sslVerdict(r)
  const problem = r.problems[0]?.message ?? detail
  switch (r.status) {
    case 'expired':
      return { id, level: 'first', title: 'The certificate has expired', detail, fix: { text: RENEW_CERTIFICATE } }
    case 'invalid':
      return {
        id, level: 'first', title: 'Browsers don’t trust the certificate', detail,
        fix: { text: 'Install a certificate for this exact name, with its full chain, from an authority browsers trust.' },
      }
    case 'expiring':
      return { id, level: 'worth', title: `The certificate expires ${inDays(r.days_remaining)}`, detail: problem, fix: { text: RENEW_CERTIFICATE } }
    case 'valid':
      if (r.problems.length > 0) {
        return { id, level: 'worth', title: 'The certificate is weak', detail: problem, fix: { text: 'Ask your host or certificate provider for a new one. Current ones use a strong key and signature.' } }
      }
      return { id, level: 'good', title: 'Certificate', detail }
  }
}

function registration(r: DomainReport): Item {
  const id = 'registration'
  const { detail } = domainVerdict(r)
  switch (r.status) {
    case 'expired':
      return { id, level: 'first', title: 'The domain’s registration has expired', detail, fix: { text: 'Renew it with your registrar now, before someone else can register it.' } }
    case 'expiring':
      return { id, level: 'worth', title: `The domain expires ${inDays(r.days_remaining ?? 0)}`, detail, fix: { text: 'Renew it with your registrar and turn on automatic renewal.' } }
    case 'valid':
      return { id, level: 'good', title: 'Domain registration', detail }
    case 'unknown':
      return { id, level: 'unchecked', title: 'Domain registration', detail: 'The registry doesn’t publish an expiry date.' }
  }
}

function email(r: EmailReport): Item[] {
  return r.findings.map(({ id, code }): Item => {
    const name = id === 'dmarc' ? 'DMARC' : 'SPF'
    if (code === 'unavailable') return { id, level: 'unchecked', title: name, detail: `We couldn’t look up the ${name} record. Try again in a moment.` }
    if (id === 'dmarc') {
      switch (code) {
        case 'ok':
          return { id, level: 'good', title: name, detail: `Mail servers are told to hold back or reject fake email from ${r.domain}.` }
        case 'monitor_only':
          return {
            id, level: 'worth', title: `Fake email from ${r.domain} is watched, not blocked`,
            detail: 'The DMARC record is set to p=none, which reports fakes but still delivers them.',
            fix: { text: 'Once the reports look right, change p=none to p=quarantine, then p=reject.' },
          }
        case 'no_reports':
          return {
            id, level: 'worth', title: `Fake email from ${r.domain} isn’t blocked`,
            detail: 'The DMARC record is set to p=none, which delivers fakes, and it has no address for reports, so nobody hears about them.',
            fix: { text: 'First add rua=mailto: and an address you read to the record. Once the reports show that your own email passes, change p=none to p=quarantine, then p=reject.' },
          }
        case 'partial':
          return {
            id, level: 'worth', title: `Not all fake email from ${r.domain} is blocked`,
            detail: 'The DMARC record’s pct is below 100, so mail servers deliver some or all fakes as usual.',
            fix: { text: 'Once you’re sure all your own email passes DMARC, remove pct so the policy covers everything.' },
          }
        case 'subdomains_open':
          return {
            id, level: 'worth', title: `Fake email from subdomains of ${r.domain} isn’t blocked`,
            detail: `The DMARC record protects ${r.domain} itself, but sp=none lets through fakes from names under it, such as billing.${r.domain}.`,
            fix: { text: 'Once you’re sure email you send from subdomains passes DMARC, remove sp=none so they follow the main policy.' },
          }
        default:
          return {
            id, level: 'first', title: `Anyone can send email that looks like it’s from ${r.domain}`,
            detail: code === 'missing'
              ? 'There is no DMARC record, so mail servers aren’t told to reject fakes.'
              : 'The DMARC record can’t be used, so mail servers ignore it.',
            fix: {
              text: `Add a TXT record at _dmarc.${r.domain}${code === 'missing' ? '' : ', and remove any other DMARC record there'}. Start by watching, then change p=none to p=quarantine or p=reject once the reports look right. If the domain sends no email, use p=reject now.`,
              example: 'v=DMARC1; p=none; rua=mailto:you@example.com',
            },
          }
      }
    }
    switch (code) {
      case 'ok':
        return { id, level: 'good', title: name, detail: `A record lists which servers may send email for ${r.domain}.` }
      case 'multiple':
      case 'allow_all':
        return {
          id, level: 'first', title: `The list of servers allowed to send email for ${r.domain} doesn’t work`,
          detail: code === 'multiple'
            ? 'There is more than one SPF record, so mail servers ignore them all.'
            : 'The SPF record has +all (or all on its own), which allows every server in the world.',
          fix: {
            text: code === 'multiple'
              ? 'Keep one record that starts with v=spf1, listing each service that sends your email, and end it with ~all or -all.'
              : 'Replace it with ~all, or -all, after making sure the record lists each service that sends your email.',
          },
        }
      case 'missing':
        // No example: the right record depends on who sends the domain's mail, and a copied one could block it.
        return {
          id, level: 'worth', title: `No list of servers allowed to send email for ${r.domain}`,
          detail: 'There is no SPF record, so mail servers can’t tell which senders are yours.',
          fix: { text: 'Add one TXT record that starts with v=spf1 and lists each service that sends your email; each service’s help pages give its part. If the domain sends no email, use v=spf1 -all.' },
        }
      default:
        return {
          id, level: 'worth', title: `The list of servers allowed to send email for ${r.domain} isn’t enforced`,
          detail: 'The SPF record doesn’t say what to do with other senders.',
          fix: { text: `${code === 'neutral' ? 'Replace ?all with ~all' : 'End the record with ~all'}, or -all once you’re sure the list is complete.` },
        }
    }
  })
}

const SEND_HEADER = 'Send this header with every page.'
/** The titles and fixes of the header findings. The examples of HEADER_ADVICE that could break a site are replaced with gentler ones. */
const HEADER_PROBLEMS: Partial<Record<HeaderFinding['id'], { title: string; text: string; example?: string }>> = {
  csp: {
    title: 'No Content Security Policy',
    text: 'Start with Content-Security-Policy-Report-Only to see what it would block, then enforce it.',
    example: "Content-Security-Policy-Report-Only: default-src 'self'",
  },
  frame: { title: 'Other sites can embed this one', text: SEND_HEADER, example: HEADER_ADVICE.frame.example },
  hsts: {
    title: 'Browsers aren’t told to always use HTTPS',
    text: `${SEND_HEADER} Add includeSubDomains only once every subdomain serves HTTPS.`,
    example: 'Strict-Transport-Security: max-age=31536000',
  },
  content_type_options: { title: 'Browsers may guess file types', text: SEND_HEADER, example: HEADER_ADVICE.content_type_options.example },
  referrer_policy: { title: 'The referrer policy is missing or weak', text: SEND_HEADER, example: HEADER_ADVICE.referrer_policy.example },
  permissions_policy: {
    title: 'Unused browser features aren’t turned off',
    text: 'Send this header, leaving out any feature your site uses.',
    example: HEADER_ADVICE.permissions_policy.example,
  },
  cookies: {
    title: 'Cookies can be sent without encryption',
    text: 'Add Secure to every cookie, and HttpOnly to session cookies.',
    example: HEADER_ADVICE.cookies.example,
  },
  server_info: { title: 'The server shows its software version', text: 'Turn off version numbers in your web server’s and framework’s settings.' },
  https_redirect: { title: 'http:// doesn’t lead to https://', text: 'Redirect every http:// address to the same address on https:// with a 301.' },
}

function headers(r: HeaderReport, certificateBroken: boolean): Item[] {
  const items: Item[] = []
  if (!r.https && !certificateBroken) {
    items.push({
      id: 'https', level: 'first', title: 'The site isn’t served over HTTPS',
      detail: 'Anyone on the same network can read or change what visitors see and send.',
      fix: { text: 'Turn on HTTPS at your host or CDN. Most include a free certificate.' },
    })
  }
  // An error page, often a bot blocker's, says nothing about the headers visitors get.
  const errorPage = r.status_code >= 400
  if (errorPage) {
    items.push({
      id: 'headers', level: 'unchecked', title: 'Browser protection',
      detail: `The home page answered our check with status ${r.status_code}, so we can’t tell what it sends to visitors.`,
    })
  }
  for (const f of r.findings) {
    const problem = HEADER_PROBLEMS[f.id]
    if (!problem || f.result === 'info' || errorPage) continue
    // Without HTTPS, that or its certificate is the problem to show, and the check doesn't judge whether cookies are Secure.
    if (!r.https && (f.id === 'hsts' || f.id === 'https_redirect' || f.id === 'cookies')) continue
    if (f.result === 'pass') {
      items.push({ id: f.id, level: 'good', title: HEADER_ADVICE[f.id].title, detail: f.detail })
      continue
    }
    items.push({
      id: f.id,
      level: f.id === 'https_redirect' ? 'first' : 'worth',
      title: f.id === 'csp' && f.value ? 'The Content Security Policy has gaps' : problem.title,
      detail: f.detail,
      fix: { text: problem.text, ...(problem.example ? { example: problem.example } : {}) },
    })
  }
  return items
}

const unchecked = (id: string, title: string, message: string): Item => ({ id, level: 'unchecked', title, detail: message })

/** Everything the four checks found, what to fix first at the top. */
export function reportItems(a: Answers): Item[] {
  const certificateBroken = a.ssl.ok && (a.ssl.report.status === 'expired' || a.ssl.report.status === 'invalid')
  const noHTTPS = a.headers.ok && !a.headers.report.https
  const items: Item[] = []
  if (a.ssl.ok) items.push(certificate(a.ssl.report))
  // Without HTTPS there is no certificate to check; any other failure means it wasn't.
  else if (!(noHTTPS && (a.ssl.code === 'CONNECT_FAILED' || a.ssl.code === 'NO_TLS'))) items.push(unchecked('certificate', 'Certificate', a.ssl.message))
  items.push(...(a.headers.ok ? headers(a.headers.report, certificateBroken) : [unchecked('headers', 'Browser protection', a.headers.message)]))
  items.push(a.domain.ok ? registration(a.domain.report) : unchecked('registration', 'Domain registration', a.domain.message))
  items.push(...(a.email.ok ? email(a.email.report) : [unchecked('email', 'Email spoofing', a.email.message)]))
  return items.sort((x, y) => LEVELS.indexOf(x.level) - LEVELS.indexOf(y.level) || ORDER.indexOf(x.id) - ORDER.indexOf(y.id))
}

/** The one message to show instead of a report: every check failed the same way, or there is no website at that name. */
export function singleFailure(a: Answers, host: string): string | null {
  const { ssl, headers: site, domain, email: mail } = a
  if (ssl.ok || site.ok) return null
  if (!domain.ok && !mail.ok && [site, domain, mail].every((x) => x.code === ssl.code)) return site.message
  if (ssl.code === 'HOST_NOT_FOUND' || site.code === 'HOST_NOT_FOUND') { // one is enough: the other may have been busy
    return `We couldn’t find ${host}. ${!domain.ok && domain.code === 'DOMAIN_NOT_REGISTERED' ? domain.message : 'Check the spelling and try again.'}`
  }
  return null
}

/**
 * What was typed, without http(s)://, the path and a standard port: the report is about the site, and a typed http:// would have the header check
 * read it without HTTPS. Anything else unusual is left for the server to refuse with its reason.
 */
export function siteHost(typed: string): string {
  const s = typed.trim()
  const host = s.replace(/^https?:\/\//i, '').replace(/[/?#].*$/s, '').replace(/:(80|443)$/, '')
  return host === '' || /[:@]/.test(host) ? s : host
}

/** The host the checks read out of what was typed, or what was typed when none of them answered. */
export function reportHost(a: Answers, typed: string): string {
  if (a.headers.ok) return a.headers.report.host
  if (a.ssl.ok) return a.ssl.report.host
  if (a.email.ok) return a.email.report.host ?? a.email.report.domain
  if (a.domain.ok) return a.domain.report.host ?? a.domain.report.domain
  return typed
}

export const isProblem = (i: Item) => i.level === 'first' || i.level === 'worth'

export function reportHeading(host: string, items: Item[]): string {
  const n = items.filter(isProblem).length
  if (n > 0) return `${host}: ${n} thing${n === 1 ? '' : 's'} to fix`
  if (items.every((i) => i.level === 'unchecked')) return `We couldn’t check ${host}`
  return `${host}: no problems found in ${items.some((i) => i.level === 'unchecked') ? 'the checks that ran' : 'what we checked'}`
}
