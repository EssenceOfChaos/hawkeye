import { useRef, useState } from 'react'
import { Link } from 'react-router'
import { api, ApiError, type DnsReport, type DomainReport, type HeaderReport, type SiteReport, type SslReport } from '../../api'
import { trackEvent } from '../../analytics'
import { Alert } from '../../components/Alert'
import { Field } from '../../components/Field'
import { ToolShell } from '../../components/ToolShell'
import { dnsVerdict, domainVerdict, headerVerdict, siteVerdict, sslVerdict, type Tone, type Verdict } from '../../tools/audit'
import { toolLink, useHostParam } from '../../tools/useHostParam'
import { useToolUse } from '../../tools/useToolTracking'

/**
 * The parts of the audit, in the order they are shown. Each is one of the free tools: the page asks all five at once through their own
 * endpoints, so each keeps its own limits and cache, and shows its line as soon as it answers.
 */
const PARTS = [
  { key: 'site', name: 'Website status', path: '/tools/is-website-down', endpoint: '/tools/site-check', verdict: (r: unknown) => siteVerdict(r as SiteReport) },
  { key: 'ssl', name: 'SSL certificate', path: '/tools/ssl-certificate-checker', endpoint: '/tools/ssl-check', verdict: (r: unknown) => sslVerdict(r as SslReport) },
  { key: 'domain', name: 'Domain registration', path: '/tools/domain-expiry-checker', endpoint: '/tools/domain-check', verdict: (r: unknown) => domainVerdict(r as DomainReport) },
  { key: 'dns', name: 'DNS', path: '/tools/dns-lookup', endpoint: '/tools/dns-lookup', verdict: (r: unknown) => dnsVerdict(r as DnsReport) },
  { key: 'headers', name: 'Security headers', path: '/tools/security-headers-checker', endpoint: '/tools/header-check', verdict: (r: unknown) => headerVerdict(r as HeaderReport) },
] as const

type Key = (typeof PARTS)[number]['key']
/** `missing`: the website check found that the name doesn't resolve. */
type Outcome = { state: 'loading' } | { state: 'done'; verdict: Verdict; host: string; missing?: boolean } | { state: 'error'; message: string; code?: string }

const ICON: Record<Tone | 'error', string> = { good: '✔', warn: '⚠', bad: '✖', none: '•', error: '?' }
const TONE_TEXT: Record<Tone | 'error', string> = { good: 'Good', warn: 'Needs attention', bad: 'Problem', none: 'Note', error: 'Not checked' }

function Part({ name, outcome, href, also }: { name: string; outcome: Outcome; href: string; also?: React.ReactNode }) {
  const tone = outcome.state === 'done' ? outcome.verdict.tone : outcome.state === 'error' ? 'error' : null
  return (
    <li className={`audit-part${tone ? ` audit-${tone}` : ''}`} aria-busy={outcome.state === 'loading'}>
      <span className="audit-icon" aria-hidden="true">
        {tone ? ICON[tone] : <span className="d-loading d-loading-spinner d-loading-xs" />}
      </span>
      <div>
        <h3>
          {name}
          {outcome.state === 'done' && <>: <span className="audit-headline">{outcome.verdict.headline}</span></>}
          {tone && <span className="sr-only"> · {TONE_TEXT[tone]}</span>}
        </h3>
        {outcome.state === 'loading' && <p className="hint">Checking…</p>}
        {outcome.state === 'done' && <p>{outcome.verdict.detail}</p>}
        {outcome.state === 'error' && <p>{outcome.message}</p>}
        {outcome.state !== 'loading' && also}
      </div>
      {outcome.state !== 'loading' && <Link className="audit-more" to={href} aria-label={`Full report: ${name}`}>Full report</Link>}
    </li>
  )
}

function failureText(err: unknown): { message: string; code?: string } {
  if (err instanceof ApiError) return { message: err.message, code: err.code }
  return { message: 'We could not reach the checker. Check your connection and try again.' }
}

/**
 * The one message to show instead of five lines, when every part failed for the same reason: the same error from all five (a typo, a
 * private address), or a name that doesn't exist (DNS says so and nothing else found it either).
 */
function oneFailure(outcomes: Partial<Record<Key, Outcome>>, host: string): string | null {
  const all = PARTS.map((p) => outcomes[p.key])
  const errors = all.filter((o): o is Extract<Outcome, { state: 'error' }> => o?.state === 'error')
  if (errors.length === PARTS.length && errors.every((e) => e.code === errors[0].code)) return errors[0].message
  const dns = outcomes.dns
  const nothingFound = all.every((o) => o?.state === 'error' || (o?.state === 'done' && o.missing))
  if (dns?.state === 'error' && dns.code === 'HOST_NOT_FOUND' && nothingFound) {
    const domain = outcomes.domain
    return `We couldn’t find ${host}. ${domain?.state === 'error' && domain.code === 'DOMAIN_NOT_REGISTERED' ? domain.message : dns.message}`
  }
  return null
}

export function WebsiteAuditPage() {
  const used = useToolUse('website-audit')
  const [host, setHost] = useState(useHostParam())
  const [checked, setChecked] = useState('')
  const [outcomes, setOutcomes] = useState<Partial<Record<Key, Outcome>>>({})
  const run = useRef(0)

  const started = Object.keys(outcomes).length > 0
  const all = PARTS.map((p) => outcomes[p.key])
  const busy = started && all.some((o) => o?.state === 'loading')
  const done = all.filter((o): o is Extract<Outcome, { state: 'done' }> => o?.state === 'done')
  const errors = all.filter((o): o is Extract<Outcome, { state: 'error' }> => o?.state === 'error')
  const sameFailure = started && !busy ? oneFailure(outcomes, checked) : null
  const shownHost = done[0]?.host ?? checked
  const good = done.filter((o) => o.verdict.tone === 'good' || o.verdict.tone === 'none').length

  async function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    const id = ++run.current
    const asked = host.trim()
    setChecked(asked)
    setOutcomes(Object.fromEntries(PARTS.map((p) => [p.key, { state: 'loading' }])))
    const results = await Promise.all(PARTS.map(async (p) => {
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
    const passed = results.filter((o) => o.state === 'done' && (o.verdict.tone === 'good' || o.verdict.tone === 'none')).length
    const checkedCount = results.filter((o) => o.state === 'done').length
    const failed = checkedCount === 0 || oneFailure(Object.fromEntries(PARTS.map((p, i) => [p.key, results[i]])), asked) !== null
    trackEvent('tool_result', { tool: 'website-audit', status: failed ? 'error' : `${passed}/${checkedCount}` }) // never the site
  }

  return (
    <ToolShell
      tool="website-audit"
      title="Website Audit"
      intro="Check a website’s uptime, SSL certificate, domain registration, DNS and security headers in one go, and see what needs fixing."
      cta={{
        heading: 'Get told when any of this changes',
        text: 'HawkEye checks your site every minute, warns you before its certificate or domain expires, and alerts you when its DNS records change.',
      }}
    >
      <form className="card" onSubmit={onSubmit} noValidate aria-labelledby="audit-form-h">
        <h2 id="audit-form-h">Audit a website</h2>
        <Field
          label="Website"
          type="text"
          inputMode="url"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          placeholder="example.com"
          value={host}
          onChange={(e) => setHost(e.target.value)}
          hint="A domain such as example.com. We check its home page; anything after the domain is ignored."
        />
        <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Checking…' : 'Run audit'}</button>
      </form>

      <div aria-live="polite">
        {sameFailure && <Alert>{sameFailure}</Alert>}
        {started && !sameFailure && (
          <section className="card tool-report" aria-labelledby="audit-result-h">
            <h2 id="audit-result-h">
              {busy
                ? `Checking ${shownHost}…`
                : done.length === 0
                  ? `We couldn’t check ${shownHost}`
                  : good === done.length && errors.length === 0
                    ? `${shownHost}: everything looks good`
                    : `${shownHost}: ${good} of ${done.length} checks look good`}
            </h2>
            {busy && <p role="status" className="hint">{PARTS.length - all.filter((o) => o?.state === 'loading').length} of {PARTS.length} checks done.</p>}
            <ul className="audit-parts">
              {PARTS.map((p) => {
                const o = outcomes[p.key]
                const also = p.key === 'headers' && <p>What else is exposed? <Link to={toolLink('/tools/security-report', checked)}>Security report</Link></p>
                return o ? <Part key={p.key} name={p.name} outcome={o} href={toolLink(p.path, checked)} also={also} /> : null
              })}
            </ul>
          </section>
        )}
      </div>

      <section aria-labelledby="audit-help-h">
        <h2 id="audit-help-h">What does the audit check?</h2>
        <ul>
          <li><strong>Website status:</strong> whether the home page answers, its status code and how long it took.</li>
          <li><strong>SSL certificate:</strong> whether browsers trust it and how many days it has left.</li>
          <li><strong>Domain registration:</strong> when the domain expires, from its registry.</li>
          <li><strong>DNS:</strong> whether the name has IPv4 and IPv6 addresses, and whether it is DNSSEC signed.</li>
          <li><strong>Security headers:</strong> a grade from A+ to F for HSTS, Content Security Policy and four more headers.</li>
        </ul>
        <details className="explain">
          <summary>How does the audit work?</summary>
          <p>
            It runs our five free checks at the same time and sums each one up in a line. Each line links to that check’s full report. We don’t read
            the page itself, and we don’t save a record of the sites people check. Answers are reused for up to 30 seconds, and domain registrations,
            which rarely change, for up to 10 minutes.
          </p>
        </details>
        <p>
          Want the details on one part? Each check is also its own tool: <Link to="/tools/is-website-down">Is My Website Down?</Link>,{' '}
          <Link to="/tools/ssl-certificate-checker">SSL Certificate Checker</Link>, <Link to="/tools/domain-expiry-checker">Domain Expiry Checker</Link>,{' '}
          <Link to="/tools/dns-lookup">DNS Lookup</Link> and <Link to="/tools/security-headers-checker">Security Headers Checker</Link>.
        </p>
      </section>
    </ToolShell>
  )
}
