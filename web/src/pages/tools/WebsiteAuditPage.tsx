import { CalendarDaysIcon, GlobeAltIcon, LockClosedIcon, ShieldCheckIcon, SignalIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { AuditForm, AuditResult } from '../../components/AuditTool'
import { ToolShell } from '../../components/ToolShell'
import { useSiteAudit } from '../../tools/useSiteAudit'

const TOOL = 'website-audit' // in analytics

export function WebsiteAuditPage() {
  const audit = useSiteAudit(TOOL)
  return (
    <ToolShell
      tool={TOOL}
      title="Website Audit"
      intro="Check a website’s uptime, SSL certificate, domain registration, DNS and security headers in one go, and see what needs fixing."
      cta={{
        heading: 'Get told when any of this changes',
        text: 'HawkEye checks your site around the clock, warns you before its certificate or domain expires, and alerts you when its DNS records change.',
      }}
      form={<AuditForm tool={TOOL} heading="Audit a website" audit={audit} />}
      result={<AuditResult audit={audit} />}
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
