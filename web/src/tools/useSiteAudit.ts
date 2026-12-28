import { useRef, useState } from 'react'
import { trackEvent } from '../analytics'
import { api, ApiError, type DnsReport, type DomainReport, type HeaderReport, type SiteReport, type SslReport } from '../api'
import { dnsVerdict, domainVerdict, headerVerdict, siteVerdict, sslVerdict, type Verdict } from './audit'

/**
 * The parts of the audit, in the order they are shown. Each is one of the free tools: the browser asks all five at once through their own
 * endpoints, so each keeps its own limits and cache, and shows its line as soon as it answers.
 */
export const AUDIT_PARTS = [
  { key: 'site', name: 'Website status', path: '/tools/is-website-down', endpoint: '/tools/site-check', verdict: (r: unknown) => siteVerdict(r as SiteReport) },
  { key: 'ssl', name: 'SSL certificate', path: '/tools/ssl-certificate-checker', endpoint: '/tools/ssl-check', verdict: (r: unknown) => sslVerdict(r as SslReport) },
  { key: 'domain', name: 'Domain registration', path: '/tools/domain-expiry-checker', endpoint: '/tools/domain-check', verdict: (r: unknown) => domainVerdict(r as DomainReport) },
  { key: 'dns', name: 'DNS', path: '/tools/dns-lookup', endpoint: '/tools/dns-lookup', verdict: (r: unknown) => dnsVerdict(r as DnsReport) },
  { key: 'headers', name: 'Security headers', path: '/tools/security-headers-checker', endpoint: '/tools/header-check', verdict: (r: unknown) => headerVerdict(r as HeaderReport) },
] as const

type Key = (typeof AUDIT_PARTS)[number]['key']
/** `missing`: the website check found that the name doesn't resolve. */
export type Outcome = { state: 'loading' } | { state: 'done'; verdict: Verdict; host: string; missing?: boolean } | { state: 'error'; message: string; code?: string }

export type Outcomes = Partial<Record<Key, Outcome>>

const RANK = { bad: 0, warn: 1, error: 2, none: 3, good: 4 }
const rank = (o?: Outcome) => (o?.state === 'done' ? RANK[o.verdict.tone] : RANK.error)
/** The parts of a finished audit, the ones that need attention first. */
export const attentionFirst = (outcomes: Outcomes) => [...AUDIT_PARTS].sort((a, b) => rank(outcomes[a.key]) - rank(outcomes[b.key]))

function failureText(err: unknown): { message: string; code?: string } {
  if (err instanceof ApiError) return { message: err.message, code: err.code }
  return { message: 'We could not reach the checker. Check your connection and try again.' }
}

/**
 * The one message to show instead of five lines, when every part failed for the same reason: the same error from all five (a typo, a
 * private address), or a name that doesn't exist (DNS says so and nothing else found it either).
 */
function oneFailure(outcomes: Outcomes, host: string): string | null {
  const all = AUDIT_PARTS.map((p) => outcomes[p.key])
  const errors = all.filter((o): o is Extract<Outcome, { state: 'error' }> => o?.state === 'error')
  if (errors.length === AUDIT_PARTS.length && errors.every((e) => e.code === errors[0].code)) return errors[0].message
  const dns = outcomes.dns
  const nothingFound = all.every((o) => o?.state === 'error' || (o?.state === 'done' && o.missing))
  if (dns?.state === 'error' && dns.code === 'HOST_NOT_FOUND' && nothingFound) {
    const domain = outcomes.domain
    return `We couldn’t find ${host}. ${domain?.state === 'error' && domain.code === 'DOMAIN_NOT_REGISTERED' ? domain.message : dns.message}`
  }
  return null
}

const passes = (o: Outcome) => o.state === 'done' && (o.verdict.tone === 'good' || o.verdict.tone === 'none')

/** Runs the website audit and follows its answers, for the audit page and the home page. `tool` names it in analytics, which never get the site. */
export function useSiteAudit(tool: string) {
  const [checked, setChecked] = useState('')
  const [outcomes, setOutcomes] = useState<Outcomes>({})
  const run = useRef(0)

  const started = Object.keys(outcomes).length > 0
  const all = AUDIT_PARTS.map((p) => outcomes[p.key])
  const answered = all.filter((o) => o && o.state !== 'loading').length
  const busy = started && answered < AUDIT_PARTS.length
  const done = all.filter((o): o is Extract<Outcome, { state: 'done' }> => o?.state === 'done')

  async function start(asked: string) {
    if (busy) return
    const id = ++run.current
    setChecked(asked)
    setOutcomes(Object.fromEntries(AUDIT_PARTS.map((p) => [p.key, { state: 'loading' }])))
    const results = await Promise.all(AUDIT_PARTS.map(async (p) => {
      let outcome: Outcome
      try {
        const r = await api<{ host?: string; domain?: string }>('POST', p.endpoint, { host: asked })
        outcome = { state: 'done', verdict: p.verdict(r), host: r.host ?? r.domain ?? asked, missing: p.key === 'site' && (r as SiteReport).reason === 'dns' }
      } catch (err) {
        outcome = { state: 'error', ...failureText(err) }
      }
      if (run.current === id) setOutcomes((prev) => ({ ...prev, [p.key]: outcome }))
      return outcome
    }))
    if (run.current !== id) return
    const checkedCount = results.filter((o) => o.state === 'done').length
    const failed = checkedCount === 0 || oneFailure(Object.fromEntries(AUDIT_PARTS.map((p, i) => [p.key, results[i]])), asked) !== null
    trackEvent('tool_result', { tool, status: failed ? 'error' : `${results.filter(passes).length}/${checkedCount}` }) // never the site
  }

  return {
    start,
    started,
    busy,
    /** What the visitor typed. */
    checked,
    /** The host as the server read it, once something has answered. */
    host: done[0]?.host,
    outcomes,
    /** How many parts have answered, how many of those gave a result, and how many results look good. */
    answered,
    results: done.length,
    good: done.filter(passes).length,
    /** The one message to show instead of the parts, when they all failed for the same reason. */
    failure: started && !busy ? oneFailure(outcomes, checked) : null,
  }
}

export type SiteAudit = ReturnType<typeof useSiteAudit>
