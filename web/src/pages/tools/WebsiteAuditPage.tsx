import { useState } from 'react'
import { CalendarDaysIcon, GlobeAltIcon, LockClosedIcon, ShieldCheckIcon, SignalIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { Alert } from '../../components/Alert'
import { AuditPart } from '../../components/AuditPart'
import { Field } from '../../components/Field'
import { ReorderList } from '../../components/ReorderList'
import { ToolResult, ToolSample } from '../../components/ToolResult'
import { ToolShell } from '../../components/ToolShell'
import { SAMPLE_AUDIT } from '../../tools/sampleChecks'
import { siteHost } from '../../tools/securityReport'
import { toolLink, useHostParam } from '../../tools/useHostParam'
import { attentionFirst, AUDIT_PARTS, useSiteAudit, type Outcomes } from '../../tools/useSiteAudit'
import { useToolUse } from '../../tools/useToolTracking'

/** One segment for each check, filled in as it answers, in the order of the lines below it. */
function Progress({ parts, outcomes }: { parts: readonly (typeof AUDIT_PARTS)[number][]; outcomes: Outcomes }) {
  return (
    <div className="score-bar" aria-hidden="true">
      {parts.map(({ key }) => {
        const o = outcomes[key]
        return <span key={key} className={`score-${o?.state === 'done' ? o.verdict.tone : 'none'}`} />
      })}
    </div>
  )
}

const goodOf = (host: string, good: number, results: number) => `${host}: ${good} of ${results} checks look good`

function Sample() {
  const { host, outcomes } = SAMPLE_AUDIT
  const parts = attentionFirst(outcomes)
  const good = AUDIT_PARTS.filter(({ key }) => { const o = outcomes[key]; return o?.state === 'done' && o.verdict.tone === 'good' }).length
  return (
    <ToolSample caption="Sample audit for a made-up site. Each line of yours links to its full report.">
      <div className="card tool-report">
        <p className="tool-sample-title">{goodOf(host, good, AUDIT_PARTS.length)}</p>
        <Progress parts={parts} outcomes={outcomes} />
        <ul className="audit-parts">{parts.map((p) => <AuditPart key={p.key} name={p.name} outcome={outcomes[p.key]!} sample />)}</ul>
      </div>
    </ToolSample>
  )
}

export function WebsiteAuditPage() {
  const used = useToolUse('website-audit')
  const [host, setHost] = useState(useHostParam())
  const audit = useSiteAudit('website-audit')
  const { started, busy, checked, outcomes, results, good } = audit
  const shownHost = audit.host ?? siteHost(checked)
  let heading = ''
  if (busy) heading = `Checking ${shownHost}…`
  else if (results === 0) heading = `We couldn’t check ${shownHost}`
  else if (good === AUDIT_PARTS.length) heading = `${shownHost}: everything looks good`
  else heading = goodOf(shownHost, good, results)
  // The order holds while the checks run; then the lines that need attention glide to the top.
  const parts = busy ? AUDIT_PARTS : attentionFirst(outcomes)

  function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    void audit.start(host.trim())
  }

  const announcement = started && !audit.failure ? heading : ''

  return (
    <ToolShell
      tool="website-audit"
      title="Website Audit"
      intro="Check a website’s uptime, SSL certificate, domain registration, DNS and security headers in one go, and see what needs fixing."
      cta={{
        heading: 'Get told when any of this changes',
        text: 'HawkEye checks your site around the clock, warns you before its certificate or domain expires, and alerts you when its DNS records change.',
      }}
      form={(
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
      )}
      result={(
        <ToolResult busy={busy} announcement={announcement}>
          {!started && <Sample />}
          {audit.failure && <Alert>{audit.failure}</Alert>}
          {started && !audit.failure && (
            <section className="card tool-report audit-live" aria-labelledby="audit-result-h">
              <h2 id="audit-result-h">{heading}</h2>
              <Progress parts={parts} outcomes={outcomes} />
              {busy && <p className="hint">{audit.answered} of {AUDIT_PARTS.length} checks done.</p>}
              <ReorderList className="audit-parts" order={parts.map((p) => p.key)}>
                {parts.map((p) => {
                  const o = outcomes[p.key] ?? { state: 'loading' as const }
                  const also = p.key === 'headers' && <p>What else is exposed? <Link to={toolLink('/tools/security-report', checked)}>Security report</Link></p>
                  return <AuditPart key={p.key} name={p.name} outcome={o} href={toolLink(p.path, checked)} also={also} />
                })}
              </ReorderList>
            </section>
          )}
        </ToolResult>
      )}
    >
      <section aria-labelledby="audit-help-h">
        <h2 id="audit-help-h">What does the audit check?</h2>
        <p>Five things, each of which is also a tool of its own:</p>
        <ul className="tool-points">
          <li>
            <SignalIcon aria-hidden="true" />
            <div>
              <h3>Website status</h3>
              <p>Whether the home page answers, its status code and how long it took.</p>
              <p><Link to="/tools/is-website-down">Is My Website Down?</Link></p>
            </div>
          </li>
          <li>
            <LockClosedIcon aria-hidden="true" />
            <div>
              <h3>SSL certificate</h3>
              <p>Whether browsers trust it and how many days it has left.</p>
              <p><Link to="/tools/ssl-certificate-checker">SSL Certificate Checker</Link></p>
            </div>
          </li>
          <li>
            <CalendarDaysIcon aria-hidden="true" />
            <div>
              <h3>Domain registration</h3>
              <p>When the domain expires, from its registry.</p>
              <p><Link to="/tools/domain-expiry-checker">Domain Expiry Checker</Link></p>
            </div>
          </li>
          <li>
            <GlobeAltIcon aria-hidden="true" />
            <div>
              <h3>DNS</h3>
              <p>Whether the name has IPv4 and IPv6 addresses, and whether it is DNSSEC signed.</p>
              <p><Link to="/tools/dns-lookup">DNS Lookup</Link></p>
            </div>
          </li>
          <li>
            <ShieldCheckIcon aria-hidden="true" />
            <div>
              <h3>Security headers</h3>
              <p>A grade from A+ to F for HSTS, Content Security Policy and four more headers.</p>
              <p><Link to="/tools/security-headers-checker">Security Headers Checker</Link></p>
            </div>
          </li>
        </ul>
        <details className="explain">
          <summary>How does the audit work?</summary>
          <p>
            It runs our five free checks at the same time and sums each one up in a line. Each line links to that check’s full report. We don’t read
            the page itself, and we don’t save a record of the sites people check. Answers are reused for up to 30 seconds, and domain registrations,
            which rarely change, for up to 10 minutes.
          </p>
        </details>
      </section>

      <section aria-labelledby="audit-first-h">
        <h2 id="audit-first-h">What to fix first</h2>
        <ol className="tool-steps">
          <li><strong>What stops visitors now:</strong> a site that is down, a name without addresses, or an expired certificate or domain.</li>
          <li><strong>What will stop them soon:</strong> a certificate or domain that expires within 30 days. Renew it, then turn on automatic renewal.</li>
          <li><strong>What makes the site safer:</strong> missing security headers. Most are one line in your web server’s configuration.</li>
        </ol>
      </section>
    </ToolShell>
  )
}
