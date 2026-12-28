import { BanknotesIcon, CalculatorIcon, CalendarDaysIcon, ClipboardDocumentCheckIcon, ClockIcon, DocumentTextIcon, GlobeAltIcon, LinkIcon, LockClosedIcon, ShieldCheckIcon, ShieldExclamationIcon, SignalIcon } from '@heroicons/react/24/outline'
import { useState } from 'react'
import { Link } from 'react-router'
import { trackEvent } from '../../analytics'
import { useSignedIn } from '../../auth'
import { brand } from '../../brand'
import { PageFooter } from '../../components/PageFooter'

/** When the "New" badge on the tools marked isNew goes away by itself. */
const NEW_UNTIL = Date.parse('2027-03-18T00:00:00Z')

const TOOLS: { to: string; Icon: typeof SignalIcon; title: string; text: string; isNew?: boolean }[] = [
  { to: '/tools/website-audit', isNew: true, Icon: ClipboardDocumentCheckIcon, title: 'Website Audit', text: 'Check a site’s uptime, SSL certificate, domain expiry, DNS and security headers at once, with what to fix.' },
  { to: '/tools/security-report', isNew: true, Icon: ShieldExclamationIcon, title: 'Website Security Report', text: 'See what’s exposed on a live site, from its certificate and headers to email spoofing, and how to fix it.' },
  { to: '/tools/is-website-down', Icon: SignalIcon, title: 'Is My Website Down?', text: 'Check whether a website answers right now, with its HTTP status code and response time.' },
  { to: '/tools/ssl-certificate-checker', Icon: LockClosedIcon, title: 'SSL Certificate Checker', text: 'Enter a domain to see when its SSL certificate expires, who issued it and whether browsers will trust it.' },
  { to: '/tools/dns-lookup', Icon: GlobeAltIcon, title: 'DNS Lookup', text: 'See a domain’s A, AAAA, CNAME, MX, NS, TXT, SOA and CAA records, with their TTLs, as a public resolver sees them.' },
  { to: '/tools/cname-lookup', Icon: LinkIcon, title: 'CNAME Lookup', text: 'See where a CNAME record points and whether the alias leads to an address.' },
  { to: '/tools/txt-record-lookup', Icon: DocumentTextIcon, title: 'TXT Record Lookup', text: 'See a domain’s TXT records and what each one is for, such as SPF, DMARC or verification.' },
  { to: '/tools/domain-expiry-checker', Icon: CalendarDaysIcon, title: 'Domain Expiry Checker', text: 'See when a domain’s registration expires, who it is registered with and its registry status, from the registry itself.' },
  { to: '/tools/security-headers-checker', Icon: ShieldCheckIcon, title: 'Security Headers Checker', text: 'Grade a website’s security headers (HSTS, Content Security Policy, clickjacking protection and more) and see what to add.' },
  { to: '/tools/cron-expression-explainer', Icon: ClockIcon, title: 'Cron Expression Generator and Explainer', text: 'Pick a schedule to build a cron expression, or paste one to read it in plain English and see its next runs.' },
  { to: '/tools/uptime-sla-calculator', Icon: CalculatorIcon, title: 'Uptime SLA Calculator', text: 'Turn 99%, 99.9% or 99.99% into the downtime it allows per day, week, month, quarter and year, or work out the uptime you delivered.' },
  { to: '/tools/downtime-cost-calculator', Icon: BanknotesIcon, title: 'Downtime Cost Calculator', text: 'Estimate the revenue a website outage puts at risk from your daily revenue, trading hours and outage length.' },
]

export function ToolsIndexPage() {
  const signedIn = useSignedIn()
  const [showNew] = useState(() => Date.now() < NEW_UNTIL)
  return (
    <>
      <div className="legal tool">
        <header className="legal-header">
          <Link to="/" aria-label="HawkEye home"><img src={brand.logoWhite} alt="HawkEye" width={160} height={32} /></Link>
          <span className="spacer" />
          {signedIn ? <Link to="/dashboard">Dashboard</Link> : <Link to="/login">Sign in</Link>}
        </header>
        <main>
          <h1>Free website monitoring tools</h1>
          <p className="tool-intro">Free tools from HawkEye for auditing a website, checking whether a site is up, checking certificates and security headers, looking up DNS records, seeing when a domain expires, reading cron expressions, planning uptime and understanding what downtime costs. No sign-up needed.</p>
          <ul className="tool-list">
            {TOOLS.map(({ to, Icon, title, text, isNew }) => (
              <li key={to} className="card tool-card">
                <span className="tool-card-icon"><Icon aria-hidden="true" /></span>
                <h2><Link to={to}>{title}</Link>{isNew && showNew && <>{' '}<span className="d-badge new-badge">New</span></>}</h2>
                <p>{text}</p>
              </li>
            ))}
          </ul>
          <section className="card tool-cta" aria-labelledby="tool-cta-h">
            <h2 id="tool-cta-h">Keep watching, not just checking</h2>
            <p>These tools check once. HawkEye checks your websites, APIs, cron jobs and DNS records on a schedule and alerts you when an outage is confirmed, then tells you when it is back.</p>
            <p>
              <Link className="button primary" to={signedIn ? '/dashboard' : '/register'} onClick={() => trackEvent('tool_cta_click', { tool: 'tools_index' })}>
                {signedIn ? 'Open dashboard' : 'Create free account'}
              </Link>
            </p>
          </section>
        </main>
      </div>
      <PageFooter home />
    </>
  )
}
