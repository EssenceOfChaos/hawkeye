import { useEffect, useRef, useState, type SubmitEvent } from 'react'
import { Link } from 'react-router'
import { trackEvent } from '../analytics'
import { useAuth } from '../auth'
import { inScope, parallax, prefersReducedMotion } from '../motion'
import { siteHost } from '../tools/securityReport'
import { toolLink } from '../tools/useHostParam'
import { AUDIT_PARTS, useSiteAudit, type Outcome } from '../tools/useSiteAudit'
import { useToolUse } from '../tools/useToolTracking'
import { Alert } from './Alert'
import { Appear } from './Appear'
import { AuditPart } from './AuditPart'
import { ReorderList } from './ReorderList'
import { SampleIncident } from './SampleIncident'

const TOOL = 'home' // in analytics, beside the free tools

/**
 * The top of the home page: what HawkEye does, and a field that checks the visitor's own site (the website audit, run by the browser). Their results take
 * the place of the sample incident, with an offer to keep watching: that hands the domain to "Set up from your domain" (SetupPage). A new visitor signs up
 * first, so the domain travels in the router's state (afterLoginPath), which keeps it out of the address.
 */
export function LandingHero() {
  const signedIn = useAuth().status === 'authenticated'
  const [site, setSite] = useState('')
  const [empty, setEmpty] = useState(false)
  const used = useToolUse(TOOL)
  const audit = useSiteAudit(TOOL)
  const hero = useRef<HTMLElement>(null)
  const side = useRef<HTMLDivElement>(null)
  const input = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const root = hero.current
    const card = side.current
    if (!root || !card || prefersReducedMotion()) return
    return inScope(root, () => parallax(card, root))
  }, [])

  // On a phone the results are below the field: bring them into view when a check starts. Nothing moves when they are already visible.
  useEffect(() => {
    if (audit.busy) side.current?.scrollIntoView?.({ block: 'nearest' })
  }, [audit.busy])

  function onSubmit(e: SubmitEvent) {
    e.preventDefault()
    if (audit.busy) return
    const asked = site.trim()
    setEmpty(!asked)
    if (!asked) return input.current?.focus()
    used()
    void audit.start(asked)
  }

  return (
    <section className="home-hero" aria-labelledby="home-h" ref={hero}>
      <div className="home-hero-copy">
        <h1 id="home-h">Know your site is down before your customers do</h1>
        <p className="home-hero-lead">
          HawkEye runs deep health checks: it monitors your website’s uptime, tests your APIs and watches your cron jobs. It also checks your DNS, and
          warns you before your SSL certificate or domain registration expires.
        </p>
        <form className="home-start" onSubmit={onSubmit} noValidate>
          <label htmlFor="home-domain">Your website</label>
          <div className="home-start-row">
            <input id="home-domain" ref={input} type="text" inputMode="url" autoComplete="url" autoCapitalize="none" spellCheck={false} maxLength={253}
              placeholder="yourdomain.com" aria-describedby="home-start-note" aria-invalid={empty || undefined} value={site}
              onChange={(e) => {
                setSite(e.target.value)
                setEmpty(false)
              }} />
            <button type="submit" disabled={audit.busy}>{audit.busy ? 'Checking…' : 'Check my site'}</button>
          </div>
          {empty && <p role="alert" className="home-start-error">Enter your website, such as yourdomain.com.</p>}
          <p id="home-start-note">
            Checks your site’s status, SSL certificate, domain, DNS and security headers in seconds.{' '}
            {!signedIn && <>No account needed, or <Link to="/register">create a free account</Link>.</>}
          </p>
        </form>
      </div>

      <div className="home-hero-side" ref={side}>
        {audit.started ? <Results audit={audit} signedIn={signedIn} /> : <SampleIncident />}
      </div>
    </section>
  )
}

const ORDER = { bad: 0, warn: 1, error: 2, none: 3, good: 4 }
const rank = (o?: Outcome) => (o?.state === 'done' ? ORDER[o.verdict.tone] : ORDER.error)

/** The visitor's own site: each line fills in as it answers, then the ones that need attention glide to the top. */
function Results({ audit, signedIn }: { audit: ReturnType<typeof useSiteAudit>; signedIn: boolean }) {
  const { busy, outcomes, results, good } = audit
  if (audit.failure) return <Alert>{audit.failure}</Alert>

  const host = audit.host ?? siteHost(audit.checked)
  const attention = results - good
  let heading = `${host}: everything looks good`
  if (busy) heading = `Checking ${host}…`
  else if (results === 0) heading = `We couldn’t check ${host}`
  else if (attention > 0) heading = `${host}: ${attention} thing${attention === 1 ? ' needs' : 's need'} attention`
  else if (results < AUDIT_PARTS.length) heading = `${host}: ${good} of ${AUDIT_PARTS.length} checks look good`

  const parts = busy ? AUDIT_PARTS : [...AUDIT_PARTS].sort((a, b) => rank(outcomes[a.key]) - rank(outcomes[b.key]))
  const setup = `/monitors/setup?domain=${encodeURIComponent(audit.checked)}`
  return (
    <section className="home-card home-result" aria-labelledby="home-result-h">
      {/* Only the heading is read out as it changes, not every line. */}
      <h2 id="home-result-h">{heading}</h2>
      <p role="status" className="sr-only">{heading}</p>
      <ReorderList className="audit-parts" order={parts.map((p) => p.key)}>
        {parts.map((p) => <AuditPart key={p.key} name={p.name} outcome={outcomes[p.key] ?? { state: 'loading' }} brief />)}
      </ReorderList>
      {!busy && (
        <Appear className="home-offer">
          <p><strong>Want to know when this changes?</strong> Get an alert if your site goes down, its DNS records change, or its certificate or domain is about to expire.</p>
          <div className="home-offer-actions">
            <Link className="button primary" to={signedIn ? setup : '/register'} state={signedIn ? undefined : { from: setup }}
              onClick={() => trackEvent('tool_cta_click', { tool: TOOL })}>
              Keep watching this site
            </Link>
            <Link to={toolLink('/tools/website-audit', audit.checked)}>See the full audit</Link>
          </div>
          {!signedIn && <p className="home-offer-note">Free, with no credit card required.</p>}
        </Appear>
      )}
    </section>
  )
}
