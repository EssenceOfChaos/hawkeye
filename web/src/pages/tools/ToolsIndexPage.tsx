import { BanknotesIcon, CalculatorIcon, CalendarDaysIcon, ClipboardDocumentCheckIcon, ClockIcon, DocumentTextIcon, GlobeAltIcon, LinkIcon, LockClosedIcon, ShieldCheckIcon, ShieldExclamationIcon, SignalIcon } from '@heroicons/react/24/outline'
import { useState } from 'react'
import { Link } from 'react-router'
import { trackEvent } from '../../analytics'
import { useSignedIn } from '../../auth'
import { AuditForm, AuditResult } from '../../components/AuditTool'
import { PageFooter } from '../../components/PageFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { ToolCta } from '../../components/ToolCta'
import type { Tone } from '../../tools/audit'
import { TOOL_EXAMPLES, type ToolExample } from '../../tools/toolExamples'
import { useSiteAudit } from '../../tools/useSiteAudit'

/** When the "New" badge on the tools marked isNew goes away by itself. */
const NEW_UNTIL = Date.parse('2027-03-18T00:00:00Z')

const TOOL = 'tools_index' // in analytics, beside the tools themselves

interface Tool {
  to: string
  Icon: typeof SignalIcon
  title: string
  text: string
  example: ToolExample
  isNew?: boolean
}

const GROUPS: { id: string; title: string; text: string; layout: string; tools: Tool[] }[] = [
  {
    id: 'site', title: 'Check a website', text: 'Two full reports, and three quick checks of one thing each.', layout: 'tool-cards-2-3',
    tools: [
      { to: '/tools/website-audit', isNew: true, Icon: ClipboardDocumentCheckIcon, title: 'Website Audit', text: 'Check a site’s uptime, SSL certificate, domain expiry, DNS and security headers at once, with what to fix.', example: TOOL_EXAMPLES.audit },
      { to: '/tools/security-report', isNew: true, Icon: ShieldExclamationIcon, title: 'Website Security Report', text: 'See what’s exposed on a live site, from its certificate and headers to email spoofing, and how to fix it.', example: TOOL_EXAMPLES.security },
      { to: '/tools/is-website-down', Icon: SignalIcon, title: 'Is My Website Down?', text: 'Check whether a website answers right now, with its HTTP status code and response time.', example: TOOL_EXAMPLES.site },
      { to: '/tools/ssl-certificate-checker', Icon: LockClosedIcon, title: 'SSL Certificate Checker', text: 'See when a site’s SSL certificate expires, who issued it and whether browsers trust it.', example: TOOL_EXAMPLES.ssl },
      { to: '/tools/security-headers-checker', Icon: ShieldCheckIcon, title: 'Security Headers Checker', text: 'Grade a site’s security headers, such as HSTS and Content Security Policy, and see what to add.', example: TOOL_EXAMPLES.headers },
    ],
  },
  {
    id: 'domain', title: 'Look up a domain', text: 'What public DNS and the domain registry say about a name.', layout: 'tool-cards-2',
    tools: [
      { to: '/tools/dns-lookup', Icon: GlobeAltIcon, title: 'DNS Lookup', text: 'See a domain’s A, AAAA, CNAME, MX, NS, TXT, SOA and CAA records, with their TTLs.', example: TOOL_EXAMPLES.dns },
      { to: '/tools/cname-lookup', Icon: LinkIcon, title: 'CNAME Lookup', text: 'See where a CNAME record points and whether the alias leads to an address.', example: TOOL_EXAMPLES.cname },
      { to: '/tools/txt-record-lookup', Icon: DocumentTextIcon, title: 'TXT Record Lookup', text: 'See a domain’s TXT records and what each one is for, such as SPF, DMARC or verification.', example: TOOL_EXAMPLES.txt },
      { to: '/tools/domain-expiry-checker', Icon: CalendarDaysIcon, title: 'Domain Expiry Checker', text: 'See when a domain’s registration expires, its registrar and its status, from the registry itself.', example: TOOL_EXAMPLES.domain },
    ],
  },
  {
    id: 'plan', title: 'Plan and calculate', text: 'These work in your browser, with no site to check.', layout: 'tool-cards-3',
    tools: [
      { to: '/tools/cron-expression-explainer', Icon: ClockIcon, title: 'Cron Expression Generator and Explainer', text: 'Build a cron expression, or paste one to read it in plain English and see its next runs.', example: TOOL_EXAMPLES.cron },
      { to: '/tools/uptime-sla-calculator', Icon: CalculatorIcon, title: 'Uptime SLA Calculator', text: 'Turn an uptime target into the downtime it allows, or work out the uptime you delivered.', example: TOOL_EXAMPLES.sla },
      { to: '/tools/downtime-cost-calculator', Icon: BanknotesIcon, title: 'Downtime Cost Calculator', text: 'Estimate the revenue an outage puts at risk from your daily revenue and the outage’s length.', example: TOOL_EXAMPLES.cost },
    ],
  },
]

const MARK: Record<Tone, string> = { good: '✔', warn: '⚠', bad: '✖', none: '•' }

function Example({ tone, input, answer }: ToolExample) {
  return (
    <p className="tool-example">
      <span className="tool-example-label">Example</span>{' '}
      {input && <><code>{input}</code>{' '}</>}
      <span className={tone && `tool-example-${tone}`}>{tone && <span aria-hidden="true">{MARK[tone]} </span>}{answer}</span>
    </p>
  )
}

export function ToolsIndexPage() {
  const signedIn = useSignedIn()
  const [showNew] = useState(() => Date.now() < NEW_UNTIL)
  const audit = useSiteAudit(TOOL)
  return (
    <>
      <SiteHeader />
      <div className="legal tool tool-wide tools-index">
        <main>
          <div className="tool-hero">
            <div>
              <h1>Free website monitoring tools</h1>
              <p className="tool-intro">Twelve free tools to check a website, look up a domain and plan for downtime. Start with a full audit of your site, no sign-up needed.</p>
              <AuditForm tool={TOOL} heading="Audit your website" audit={audit} />
            </div>
            <div className="tool-hero-result"><AuditResult audit={audit} /></div>
          </div>
          {GROUPS.map(({ id, title, text, layout, tools }) => (
            <section key={id} aria-labelledby={`tools-${id}-h`}>
              <h2 id={`tools-${id}-h`}>{title}</h2>
              <p className="tool-group-text">{text}</p>
              <ul className={`tool-cards ${layout}`}>
                {tools.map(({ to, Icon, title: name, text: about, example, isNew }) => (
                  <li key={to} className="card tool-card">
                    <span className="tool-card-icon"><Icon aria-hidden="true" /></span>
                    <div>
                      <h3><Link to={to}>{name}</Link>{isNew && showNew && <>{' '}<span className="d-badge new-badge">New</span></>}</h3>
                      <p>{about}</p>
                    </div>
                    <Example {...example} />
                  </li>
                ))}
              </ul>
            </section>
          ))}
          <ToolCta heading="Keep watching, not just checking">
            <p>These tools check once. HawkEye checks your websites, APIs, cron jobs and DNS records on a schedule and alerts you when an outage is confirmed, then tells you when it is back.</p>
            <p>
              <Link className="button primary" to={signedIn ? '/dashboard' : '/register'} onClick={() => trackEvent('tool_cta_click', { tool: TOOL })}>
                {signedIn ? 'Open dashboard' : 'Create free account'}
              </Link>
            </p>
          </ToolCta>
        </main>
      </div>
      <PageFooter home />
    </>
  )
}
