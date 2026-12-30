import { useState } from 'react'
import {
  ArrowDownTrayIcon, BuildingOffice2Icon, CalendarDaysIcon, ClockIcon, FingerPrintIcon, GlobeAltIcon, KeyIcon, LockClosedIcon, NoSymbolIcon, ScaleIcon, ShieldCheckIcon, SignalIcon,
} from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { type BillingInterval, type Plan } from '../api'
import { usePlans } from '../hooks'
import { billingPath } from '../planChoice'
import { useSignedIn } from '../auth'
import { brand, STATUS_URL } from '../brand'
import { AnimatedScout } from '../components/AnimatedScout'
import { PlanIncluded } from '../components/PlanComparison'
import { IntervalToggle, PlanDetails } from '../components/PlanDetails'
import { ComingSoon } from '../components/ComingSoon'
import { LandingHero } from '../components/LandingHero'
import { MonitoringFlow } from '../components/MonitoringFlow'
import { ProductShots } from '../components/ProductShots'
import { Reveal } from '../components/Reveal'
import { SiteFooter } from '../components/SiteFooter'
import { SiteHeader } from '../components/SiteHeader'
import { AgentShowcase, RootCauseShowcase } from '../components/LandingShowcases'

/**
 * Everything HawkEye does, in six groups: a new feature is a line in one of them, not a card of its own (web/CLAUDE.md). Some lines appear only when the
 * plans offer them: checks from several locations, and private locations (docs/plan-private-locations.md). Each card leads to the page that says more.
 */
function featureGroups({ multiLocation, privateLocations }: { multiLocation: boolean; privateLocations: boolean }) {
  return [
    {
      icon: brand.icons.websites,
      title: 'Websites and APIs',
      lead: 'Know when one stops responding, or slows down.',
      points: [
        'Checks of REST and GraphQL APIs: status, text and JSON values',
        'Multi-step API checks, such as signing in first',
        'Import from OpenAPI, Postman or a cURL command',
        'Response times, split into DNS, connecting, TLS and server',
      ],
      more: { to: '/docs/api-workflows', text: 'How API monitoring works' },
    },
    {
      icon: brand.icons.cron,
      title: 'Cron jobs and servers',
      lead: 'Know when the work behind your site stops.',
      points: [
        'Cron jobs, backups and queue workers that miss a run, hang or fail',
        'TCP ports of databases, mail and game servers, on Pro and Agency',
        ...(privateLocations ? ['Services behind your firewall, on Pro and Agency'] : []),
      ],
      more: { to: '/cron-job-monitoring', text: 'More on cron job monitoring' },
    },
    {
      icon: brand.icons.ssl,
      title: 'Certificates, domains and DNS',
      lead: 'Never be surprised by an expiry or a changed record.',
      points: [
        'SSL certificate warnings 30, 14, 7 and 1 days before expiry',
        'The same warnings before a domain registration expires',
        'An alert when a DNS record changes or disappears',
      ],
      more: { to: '/docs/dns-monitoring', text: 'How DNS monitoring works' },
    },
    {
      icon: brand.icons.notifications,
      title: 'Alerts where you work',
      lead: 'One alert when an outage is confirmed, one when it ends.',
      points: [
        'Email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty or webhook',
        'Maintenance windows and quiet deploys, on Pro and Agency',
        ...(multiLocation ? ['Checks from several locations on paid plans: most must agree before you’re alerted'] : []),
      ],
      more: { to: '/docs/alerts', text: 'How alerts work' },
    },
    {
      icon: brand.icons.statusPage,
      title: 'Status pages and reports',
      lead: 'Tell your customers before they ask.',
      points: [
        'Public status pages, on your client’s own domain with Agency',
        'Monthly PDF reports on Pro and Agency, with your logo on Agency',
        'Uptime badges for a website or README',
      ],
      more: { href: STATUS_URL, text: 'See our own status page' },
    },
    {
      icon: brand.icons.rootCause,
      title: 'AI analysis and assistants',
      lead: 'Know what broke before you open a browser.',
      points: [
        'The likely cause of an outage, on every plan. Claude sees only what the check saw, never your addresses, credentials or page content',
        'Ask Claude or Codex about your monitoring, or let the Claude Code plugin find what to monitor in your code',
      ],
      more: { to: '/docs/claude', text: 'Use HawkEye with Claude' },
    },
  ]
}

const AUDIENCES = [
  { icon: brand.audience.freelancer, title: 'Freelancers', lead: 'Spend less time checking. More time creating.', text: 'Know when a client site is offline without refreshing every project.' },
  { icon: brand.audience.agency, title: 'Web agencies', lead: 'Keep an eye on every client website.', text: 'Monitor every client in one place, and give each a private page with their uptime and reports.' },
  { icon: brand.audience.business, title: 'Independent business owners', lead: 'Your website is too important to leave unchecked.', text: 'Hear about downtime before your customers do.' },
  { icon: brand.audience.developer, title: 'Developers and small teams', lead: 'Make availability visible.', text: 'Check your APIs, cron jobs and DNS records too: authenticated requests, JSON checks, heartbeats and record lookups, no complex stack.' },
]

// "Set up from your domain" (internal/discovery, SetupPage: the useful suggestions are preselected, one button adds them) and the OpenAPI/Postman
// import (OpenApiImportPage). Keep this in step with what those pages do.
const STEPS = [
  { title: 'Enter your domain', text: 'HawkEye suggests what to monitor. Or upload an OpenAPI, Swagger or Postman file to check your API.' },
  { title: 'Choose where alerts go', text: 'Email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty or a webhook.' },
  { title: 'Get back to work', text: 'HawkEye alerts you when an outage is confirmed, and again when it’s over.' },
]

// A few of the free tools (pages/tools/ToolsIndexPage.tsx has them all). The website audit isn't here: it's the field at the top of the page.
const TOOLS = [
  { icon: SignalIcon, to: '/tools/is-website-down', title: 'Is My Website Down?' },
  { icon: LockClosedIcon, to: '/tools/ssl-certificate-checker', title: 'SSL Certificate Checker' },
  { icon: GlobeAltIcon, to: '/tools/dns-lookup', title: 'DNS Lookup' },
  { icon: CalendarDaysIcon, to: '/tools/domain-expiry-checker', title: 'Domain Expiry Checker' },
  { icon: ShieldCheckIcon, to: '/tools/security-headers-checker', title: 'Security Headers Checker' },
  { icon: ClockIcon, to: '/tools/cron-expression-explainer', title: 'Cron Expression Generator' },
]

// The footer has each comparison; these are the overview and the two guides for bringing monitors along.
const SWITCH = [
  { icon: ScaleIcon, to: '/compare', title: 'HawkEye beside five other tools' },
  { icon: ArrowDownTrayIcon, to: '/docs/move-from-uptimerobot', title: 'Move from UptimeRobot' },
  { icon: ArrowDownTrayIcon, to: '/docs/move-from-checkly', title: 'Move from Checkly' },
]

const SAFETY = [
  { icon: FingerPrintIcon, text: 'Passwords are hashed with Argon2id, and two-factor sign-in is on every plan.' },
  { icon: KeyIcon, text: 'API credentials are stored encrypted and never shown again.' },
  { icon: BuildingOffice2Icon, text: 'Each organization’s data is kept separate.' },
  { icon: NoSymbolIcon, text: 'Checks can’t be used to probe private networks.' },
]

// The ten questions people ask before signing up. Everything else is answered in the docs: swap a question rather than adding one (web/CLAUDE.md).
// A line break in an answer starts a new paragraph.
const FAQ = [
  { q: 'Do I need a credit card?', a: 'No. The free plan does not ask for one. A payment method is only needed if you choose a paid plan.' },
  { q: 'What happens when my website goes offline?', a: 'HawkEye checks again 15 seconds later. If that fails too, it opens an incident and alerts you by email, Slack, Microsoft Teams, Discord, Telegram, ntfy (push notifications on your phone), PagerDuty or a signed webhook, on every plan.\nIt keeps checking, and tells you when the website recovers. SMS is not available yet.' },
  { q: 'Can HawkEye tell me why a site went down?', a: 'Every outage alert for a website or API says what HawkEye’s check actually saw: the status code, how long each step took, what each location saw and what changed since the last good check.\nOn every plan you can also turn on AI incident analysis: HawkEye sends those facts (never your addresses, credentials or page content) to Claude, which writes the likely cause and the first thing to check.\nIt is labeled as AI analysis that may be wrong. Plans include 25, 250 or 1,000 analyses a month.' },
  { q: 'Can HawkEye tell when my page loads but shows an error?', a: 'Yes, on every plan. Some failures still answer “200 OK”: a WordPress database error, a hosting “Account Suspended” page, a server’s default page, or an expired domain that has been parked.\nIn a monitor’s “Page content” section, add text the page must contain (such as “Add to cart” or your company name) and text it must not contain, or pick a common problem from the list with one click.\nText matches exactly, capital letters included, unless you tick “Ignore case” beside it.' },
  { q: 'Can I monitor an API?', a: 'Yes. Choose the request method, headers, body and authentication, or paste a cURL command and HawkEye fills them in. Check the status code, text or JSON values that come back.\nGraphQL APIs get their own fields for the query and variables, and a check fails when the response lists errors.\nImport an OpenAPI, Swagger or Postman file to get a check for each endpoint, or run several requests in a row, such as signing in and then fetching an account.\nPasswords, tokens and API keys are stored encrypted and never shown again.\nRequests that change data, such as POST, need a verified email address. They run every 5 minutes, or as often as every minute on paid plans once you confirm they are safe to repeat. A GraphQL query only reads, so it runs as often as your plan allows.' },
  { q: 'Can HawkEye monitor cron jobs and scheduled tasks?', a: 'Yes, on every plan. HawkEye gives each job a private ping address; add one line so the job requests it each time it runs. If a ping doesn’t arrive on schedule, or the job reports a failure, you are alerted as you would be for a website that is down.\nPing when the job starts too, and HawkEye times each run and tells you when one doesn’t finish.' },
  { q: 'Does HawkEye warn me before my SSL certificate or domain expires?', a: 'Yes, on every plan: 30, 14, 7 and 1 days before, and again if it does expire.\nHawkEye reads the certificate of each HTTPS website you monitor and looks up the domain’s expiry date with its registry once a day, up to the number of domains your plan lists. Not every registry shares this date. Warnings are a reminder; you remain responsible for renewing.' },
  { q: 'Can I show my customers a status page?', a: 'Yes, on every plan: one page on Free and several on paid plans, so each client can have its own.\nIt shows current state, daily uptime and recent incidents, with the updates you post, and never your monitored addresses or error details.\nAgency can serve it on your client’s own domain without HawkEye’s branding. On Pro and Agency you can also give a client a private page with their uptime, incidents and monthly PDF reports, no login needed.' },
  { q: 'Can I use HawkEye with Claude or another AI assistant?', a: 'Yes. Add HawkEye from Claude’s connector directory, use the plugins for Claude Code and Codex, or connect any MCP client with an API key.\nAsk “what’s down right now?” or “how was uptime this month?” With read and write access it can also add monitors and move your monitors from UptimeRobot or Checkly.\nClaude asks you before posting anything public, and the assistant can never reach your password, billing or team settings.' },
  { q: 'What happens if I downgrade?', a: 'Your existing monitors are never deleted automatically. You may not be able to add new ones until you are within the new plan’s limits, and history older than the new plan’s retention period is removed.\nMaintenance windows you already created keep working, but you cannot create new ones until you are on a paid plan.\nDomains beyond the new plan’s limit stay in your list but are no longer looked up. API keys keep reading, but stop making changes until you upgrade again.' },
]

export function PlanCard({ plan, previous, featured, billingEnabled, signedIn, interval = 'month' }: {
  plan: Plan; previous?: Plan; featured: boolean; billingEnabled: boolean; signedIn: boolean; interval?: BillingInterval
}) {
  const chosen = billingPath(plan.code, interval)
  const action = (
    <>
      {plan.monthly_price_cents === 0 ? (
        <Link className="button primary" to="/register">Create free account</Link>
      ) : billingEnabled ? (
        // Signed out, the choice goes along through sign-up, which shows it and then opens the billing page with this plan ready to pay for.
        <Link className="button primary" to={signedIn ? chosen : '/register'} state={signedIn ? undefined : { from: chosen, plan: plan.name }}>
          {signedIn ? `Choose ${plan.name}` : `Start with ${plan.name}`}
        </Link>
      ) : (
        <button disabled>Paid plans open soon</button>
      )}
    </>
  )
  const card = (
    <div className={`plan${featured ? ' featured' : ''}`}>
      <h3>{plan.name}</h3>
      <PlanDetails plan={plan} previous={previous} interval={interval} action={action} />
    </div>
  )
  // The featured plan gets daisyUI's gold aura instead of a solid border.
  return <li className="plan-slot" data-reveal>{featured ? <div className="d-aura d-aura-gold plan-aura">{card}</div> : card}</li>
}

export function LandingPage() {
  const { plans, billingEnabled, annualEnabled } = usePlans()
  const [period, setPeriod] = useState<BillingInterval>('month')
  const multiLocation = plans.some((p) => (p.max_regions ?? 1) > 1)
  const privateLocations = plans.some((p) => (p.max_private_locations ?? 0) > 0)

  const signedIn = useSignedIn()

  return (
    <div className="landing" data-theme="light">
      <SiteHeader onHome />

      <main className="public-main">
        <LandingHero />

        <section aria-labelledby="how-h" className="section how-it-works">
          <p className="eyebrow">How it works</p>
          <h2 id="how-h">From a failed check to the right people.</h2>
          <p>
            When a check fails, HawkEye checks again 15 seconds later. If that fails too, it alerts you, and tells you again when it’s over.
          </p>
          <MonitoringFlow />
        </section>

        <ProductShots />

        <RootCauseShowcase />

        <section className="section alert-trust" aria-labelledby="truth-h">
          <p className="eyebrow">Smart alerts</p>
          <h2 id="truth-h">Fewer false alarms. Earlier warnings.</h2>
          <Reveal className="alert-trust-cols">
            <div className="alert-col" data-reveal>
              <img src={brand.icons.notifications} alt="" width={48} height={48} />
              <h3>A failed check is not an incident</h3>
              <ul>
                <li>A failure is checked again 15 seconds later, and a site counts as offline only when that fails too.</li>
                <li>If HawkEye’s own connection is down, it sets the failed check aside instead of alerting you.</li>
                <li>Many monitors failing together send one message saying what they share, and a flapping site one alert.</li>
              </ul>
            </div>
            <div className="alert-col" data-reveal>
              <img src={brand.icons.ssl} alt="" width={48} height={48} />
              <h3>Hear about problems before they become outages</h3>
              <ul>
                <li><strong>Expiring certificates and domains.</strong> Warnings 30, 14, 7 and 1 days before.</li>
                <li><strong>Slowdowns.</strong> When a site stays slower than usual, or than your limit, naming which part got slower.</li>
                <li><strong>DNS changes.</strong> When a record changes or disappears.</li>
              </ul>
            </div>
          </Reveal>
        </section>

        <AgentShowcase />

        <section aria-labelledby="features-h" className="section">
          <h2 id="features-h">Website monitoring, and everything behind it.</h2>
          <p>Know what’s working, see what isn’t, and understand what happened.</p>
          <Reveal as="ul" className="features feature-groups">
            {featureGroups({ multiLocation, privateLocations }).map((f) => (
              <li key={f.title} className="feature" data-reveal>
                <img src={f.icon} alt="" width={64} height={64} />
                <h3>{f.title}</h3>
                <p><strong>{f.lead}</strong></p>
                <ul className="feature-points">{f.points.map((point) => <li key={point}>{point}</li>)}</ul>
                <p className="feature-more">{f.more.to ? <Link to={f.more.to}>{f.more.text}</Link> : <a href={f.more.href}>{f.more.text}</a>}</p>
              </li>
            ))}
          </Reveal>
        </section>

        <section aria-labelledby="audience-h" className="section">
          <h2 id="audience-h">Built for the people who keep the web running</h2>
          <Reveal as="ul" className="features audiences">
            {AUDIENCES.map((f) => (
              <li key={f.title} className="feature" data-reveal>
                <div className="audience-head">
                  <img src={f.icon} alt="" width={64} height={64} />
                  <h3>{f.title}</h3>
                </div>
                <p><strong>{f.lead}</strong></p>
                <p>{f.text}</p>
              </li>
            ))}
          </Reveal>
        </section>

        <section aria-labelledby="setup-h" className="section">
          <h2 id="setup-h">Start monitoring your website in a few clicks.</h2>
          <Reveal as="ol" className="steps">
            {STEPS.map((f, i) => (
              <li key={f.title} className="feature" data-reveal>
                <h3><span className="step-no d-badge d-badge-primary">{String(i + 1).padStart(2, '0')}</span> {f.title}</h3>
                <p>{f.text}</p>
              </li>
            ))}
          </Reveal>
        </section>

        <section aria-labelledby="pricing-h" className="section">
          <h2 id="pricing-h">Free website monitoring, with room to grow.</h2>
          <p>The free plan isn’t a trial: use it for as long as you like. Move to a bigger plan when you need more monitors or faster checks.</p>
          {billingEnabled && annualEnabled && <IntervalToggle value={period} onChange={setPeriod} plans={plans} />}
          <Reveal as="ul" className="plans">
            {plans.map((p, i) => (
              <PlanCard key={p.code} plan={p} previous={plans[i - 1]} featured={p.code === 'pro'} billingEnabled={billingEnabled} signedIn={signedIn} interval={period} />
            ))}
          </Reveal>
          <div className="plan-compare-section">
            <PlanIncluded />
            <p className="plan-more"><Link className="button large" to="/pricing">Compare the plans in full</Link></p>
          </div>
        </section>

        <ComingSoon />

        <section className="section home-next" aria-label="Free tools and comparisons">
          <Reveal className="alert-trust-cols">
            <div className="alert-col" data-reveal>
              <h2>Check one thing now, free</h2>
              <p>No account needed.</p>
              <ul className="home-links">
                {TOOLS.map(({ icon: Icon, to, title }) => <li key={to}><Icon aria-hidden="true" /><Link to={to}>{title}</Link></li>)}
              </ul>
              <p className="feature-more"><Link to="/tools">See all the free tools</Link></p>
            </div>
            <div className="alert-col" data-reveal>
              <h2>Compare website monitoring tools</h2>
              <p>See where HawkEye fits, and where another tool suits you better.</p>
              <ul className="home-links home-switch">
                {SWITCH.map(({ icon: Icon, to, title }) => <li key={to}><Icon aria-hidden="true" /><Link to={to}>{title}</Link></li>)}
              </ul>
            </div>
          </Reveal>
        </section>

        <section className="section split trust" aria-labelledby="safe-h">
          <img src={brand.icons.shield} alt="" width={170} height={170} />
          <div>
            <h2 id="safe-h">Built to be safe</h2>
            <ul className="home-links home-safety">
              {SAFETY.map(({ icon: Icon, text }) => <li key={text}><Icon aria-hidden="true" /><span>{text}</span></li>)}
            </ul>
          </div>
        </section>

        <section aria-labelledby="faq-h" className="section">
          <h2 id="faq-h" className="centered">Website monitoring questions, answered</h2>
          <Reveal className="faq">
            {FAQ.map((f) => (
              <details key={f.q} className="d-collapse d-collapse-arrow border border-base-300 bg-base-100" data-reveal>
                <summary className="d-collapse-title font-semibold">{f.q}</summary>
                <div className="d-collapse-content">
                  {f.a.split('\n').map((p) => <p key={p}>{p}</p>)}
                </div>
              </details>
            ))}
          </Reveal>
          <p className="faq-more">More questions? Read the <Link to="/docs">docs</Link> or <Link to="/contact">ask us</Link>.</p>
        </section>

        <section aria-labelledby="start-h" className="section split home-final">
          <AnimatedScout size={260} className="home-scout" />
          <div>
            <p className="eyebrow">Meet Scout</p>
            <h2 id="start-h">Scout will take it from here.</h2>
            <p>Add your site and our hawk keeps watch day and night, so you hear about a problem before your customers do.</p>
            <div className="home-final-actions">
              {signedIn ? <Link className="button primary" to="/dashboard">Open dashboard</Link> : <Link className="button primary" to="/register">Create free account</Link>}
              <a href="#home-domain">Check my site first</a>
            </div>
            {!signedIn && <p className="hint">No credit card required.</p>}
          </div>
        </section>
      </main>

      <SiteFooter onHome />
    </div>
  )
}
