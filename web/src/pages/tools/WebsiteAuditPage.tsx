import { useState } from 'react'
import { Link } from 'react-router'
import { Alert } from '../../components/Alert'
import { AuditPart } from '../../components/AuditPart'
import { Field } from '../../components/Field'
import { ToolShell } from '../../components/ToolShell'
import { toolLink, useHostParam } from '../../tools/useHostParam'
import { AUDIT_PARTS, useSiteAudit } from '../../tools/useSiteAudit'
import { useToolUse } from '../../tools/useToolTracking'

export function WebsiteAuditPage() {
  const used = useToolUse('website-audit')
  const [host, setHost] = useState(useHostParam())
  const audit = useSiteAudit('website-audit')
  const { started, busy, checked, outcomes, results, good } = audit
  const shownHost = audit.host ?? checked

  function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    void audit.start(host.trim())
  }

  return (
    <ToolShell
      tool="website-audit"
      title="Website Audit"
      intro="Check a website’s uptime, SSL certificate, domain registration, DNS and security headers in one go, and see what needs fixing."
      cta={{
        heading: 'Get told when any of this changes',
        text: 'HawkEye checks your site around the clock, warns you before its certificate or domain expires, and alerts you when its DNS records change.',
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
        {audit.failure && <Alert>{audit.failure}</Alert>}
        {started && !audit.failure && (
          <section className="card tool-report" aria-labelledby="audit-result-h">
            <h2 id="audit-result-h">
              {busy
                ? `Checking ${shownHost}…`
                : results === 0
                  ? `We couldn’t check ${shownHost}`
                  : good === AUDIT_PARTS.length
                    ? `${shownHost}: everything looks good`
                    : `${shownHost}: ${good} of ${results} checks look good`}
            </h2>
            {busy && <p role="status" className="hint">{audit.answered} of {AUDIT_PARTS.length} checks done.</p>}
            <ul className="audit-parts">
              {AUDIT_PARTS.map((p) => {
                const o = outcomes[p.key]
                const also = p.key === 'headers' && <p>What else is exposed? <Link to={toolLink('/tools/security-report', checked)}>Security report</Link></p>
                return o ? <AuditPart key={p.key} name={p.name} outcome={o} href={toolLink(p.path, checked)} also={also} /> : null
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
