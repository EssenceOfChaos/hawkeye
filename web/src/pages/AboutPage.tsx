import { CheckIcon, XMarkIcon } from '@heroicons/react/20/solid'
import {
  BanknotesIcon, ChatBubbleLeftRightIcon, CodeBracketIcon, EnvelopeIcon, GiftIcon, GlobeAltIcon, HeartIcon, LockClosedIcon, ScaleIcon, ShieldCheckIcon, SignalIcon,
} from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { brand, STATUS_URL } from '../brand'
import { Reveal } from '../components/Reveal'
import { Scout } from '../components/Scout'
import { SiteFooter } from '../components/SiteFooter'
import { SiteHeader } from '../components/SiteHeader'
import goLogo from '../assets/brand/tech/go.svg'
import { useCta, useHeroMotion } from './compare/compare'
import { type Point } from './compare/CompareParts'
import postgresLogo from '../assets/brand/tech/postgresql.svg'
import reactLogo from '../assets/brand/tech/react.svg'

// The About page (/about): who builds HawkEye and why. Like the home page it may only say what the product does today: the setup and import
// panels describe internal/discovery and the OpenAPI/Postman import as they work, and the stack is the one in docs/architecture.md (no Redis:
// the job queue is in PostgreSQL). Each principle and commitment names something a visitor can check, not only a belief. No team photos, customer quotes, statistics or certifications. Its title and description come from src/seo.ts.

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['sets up from your domain.', 'checks twice before it alerts.', 'shows you what changed.', 'has a free plan that stays free.']

const INSTEAD_OF = ['Hours of configuration before the first check', 'Dashboards that need a manual', 'Alerts for every blip', 'Enterprise features you pay for and never open']
const YOU_GET = ['Suggested monitors from your domain name', 'The health of every service at a glance', 'An alert once a second check confirms the failure', 'A flat price for each plan, and a free one']

const PRINCIPLES = [
  {
    icon: brand.icons.simple,
    title: 'Simple',
    lead: 'Powerful technology should feel effortless.',
    proof: ['Enter a domain and pick from suggested monitors', 'Import an OpenAPI or Postman file', 'Move over from UptimeRobot or Checkly'],
  },
  {
    icon: brand.icons.analytics,
    title: 'Effective',
    lead: 'Simple doesn’t mean sacrificing capability.',
    proof: ['Failures re-checked within seconds before alerting', 'Alerts that show what changed since the last good check', 'Checks for websites, APIs, cron jobs and DNS'],
  },
  {
    icon: brand.icons.shield,
    title: 'Secure',
    lead: 'Trust is fundamental to everything we do.',
    proof: ['API credentials stored encrypted and never shown again', 'Two-factor sign-in on every plan', 'A security log of who changed what'],
  },
]

// What "set up from your domain" suggests (internal/discovery).
const DISCOVERY = [
  { icon: GlobeAltIcon, title: 'Your website', text: 'A monitor for your home page, the address your visitors use.' },
  { icon: SignalIcon, title: 'Health and API endpoints', text: 'Addresses such as /healthz and api.yourdomain.com, which can report problems the home page hides.' },
  { icon: ShieldCheckIcon, title: 'SSL certificates and domains', text: 'Warnings before a certificate or domain registration expires.' },
  { icon: EnvelopeIcon, title: 'Mail (MX) records', text: 'An alert if they disappear, which stops email without any sign on your website.' },
]

// What the OpenAPI/Postman import does with a file (OpenApiImportPage).
const IMPORT = [
  { icon: CodeBracketIcon, title: 'A check for each endpoint', text: 'We tick a sensible set that only reads data. Endpoints that change data are listed, but left unticked.' },
  { icon: LockClosedIcon, title: 'Credentials entered once', text: 'They’re stored encrypted and used by the checks that need them.' },
]

const STACK = [
  { logo: goLogo, title: 'Go', text: 'Runs the checks and the API. Simple, fast, and good at doing many things at once.' },
  { logo: postgresLogo, title: 'PostgreSQL', text: 'Keeps the data behind every check. It runs our job queue too, so scheduled checks survive a restart.' },
  { logo: reactLogo, title: 'React', text: 'Powers the dashboard, written in TypeScript.' },
]

// Each one links to where a visitor can check it.
const COMMITMENTS = [
  { icon: GiftIcon, title: 'A free plan that stays free', text: 'It isn’t a trial, it asks for no card, and you can use it for business.', to: '/pricing', link: 'See the plans' },
  { icon: BanknotesIcon, title: 'No surprise bills', text: 'Each plan has one flat price. We never charge per check, re-check or location.', to: '/pricing#bill-h', link: 'See how billing works' },
  { icon: ScaleIcon, title: 'Fair comparisons', text: 'We say when another tool suits you better, with dated prices from its own pages.', to: '/compare', link: 'Compare HawkEye' },
  { icon: SignalIcon, title: 'Open about our own uptime', text: 'HawkEye has a public status page too, and its incidents are posted there.', href: STATUS_URL, link: 'See our status page' },
  { icon: HeartIcon, title: 'Your data isn’t for sale', text: 'We don’t sell your personal information. The policy says what we collect and why.', to: '/privacy', link: 'Read the Privacy Policy' },
  { icon: ChatBubbleLeftRightIcon, title: 'We want to hear from you', text: 'Have an idea or a problem? Your message goes to the people who build HawkEye.', to: '/contact', link: 'Send us a message' },
]

function AboutPoints({ points }: { points: readonly Point[] }) {
  return (
    <ul className="about-points">
      {points.map(({ icon: Icon, title, text }) => (
        <li key={title}>
          <Icon aria-hidden="true" />
          <div>
            <h4>{title}</h4>
            <p>{text}</p>
          </div>
        </li>
      ))}
    </ul>
  )
}

export function AboutPage() {
  const { cta, ctaTo } = useCta()
  const { rootRef, heroRef, artRef, scrambleRef } = useHeroMotion(PHRASES)

  return (
    <div className="landing mon about compare bleed" data-theme="light" ref={rootRef}>
      <SiteHeader />

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="about-h1" ref={heroRef}>
          <img className="mon-earth-bg art-hawk" ref={artRef} src={brand.art.hawk} alt="" width={1733} height={907} decoding="async" />
          <div className="mon-earth-copy">
            <p className="eyebrow">Built by developers. For developers.</p>
            <h1 id="about-h1">Monitoring should be powerful. <span className="gold nowrap">Not complicated.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye sets up from your domain, checks twice before it alerts, shows you what changed and has a free plan that stays free.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              HawkEye was born from a simple idea: monitoring your websites, APIs and infrastructure shouldn’t require enterprise-level complexity.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <Link className="button large" to="/#features-h">Explore Features</Link>
            </div>
          </div>
        </section>

        <section className="section" aria-labelledby="mission-h">
          <p className="eyebrow">Why we exist</p>
          <h2 id="mission-h">Great software doesn’t need to be complicated.</h2>
          <p className="about-lede">
            Developers should spend their time building great software, not wrestling with monitoring tools. Too many of those tools have become
            complicated, so we set out to build something different.
          </p>
          <Reveal className="compare-cost">
            <div className="about-panel" data-reveal>
              <h3>What gets in the way</h3>
              <ul className="compare-picks">{INSTEAD_OF.map((t) => <li key={t}><XMarkIcon aria-hidden="true" /><span>{t}</span></li>)}</ul>
            </div>
            <div className="about-panel compare-us" data-reveal>
              <h3>What HawkEye does instead</h3>
              <ul className="compare-picks">{YOU_GET.map((t) => <li key={t}><CheckIcon aria-hidden="true" /><span>{t}</span></li>)}</ul>
            </div>
          </Reveal>
        </section>

        <section className="section" aria-labelledby="principles-h">
          <p className="eyebrow">What guides us</p>
          <h2 id="principles-h">Three principles. Everything we build.</h2>
          <Reveal as="ul" className="features about-three">
            {PRINCIPLES.map((p) => (
              <li key={p.title} className="feature" data-reveal>
                <img src={p.icon} alt="" width={64} height={64} loading="lazy" />
                <h3>{p.title}</h3>
                <p><strong>{p.lead}</strong></p>
                <ul className="compare-picks about-proof">{p.proof.map((t) => <li key={t}><CheckIcon aria-hidden="true" /><span>{t}</span></li>)}</ul>
              </li>
            ))}
          </Reveal>
        </section>

        <section className="section" aria-labelledby="setup-h">
          <p className="eyebrow">Less configuration. More coverage.</p>
          <h2 id="setup-h">Your monitoring suite. One click away.</h2>
          <p className="about-lede">Start from what you already have: a domain name, or a file that describes your API.</p>
          <Reveal className="about-panels">
            <article className="about-panel" data-reveal aria-labelledby="discover-h">
              <h3 id="discover-h">Set up from your domain</h3>
              <p>HawkEye looks at your site from the outside, the way its checks will, and suggests what to monitor. Add it all with one click.</p>
              <div className="about-flow" aria-hidden="true">
                <span className="about-flow-input mono">yourdomain.com</span>
                <span className="about-flow-arrow">↓</span>
                <ul className="about-flow-out">
                  <li><span className="tick">✓</span> Home page</li>
                  <li><span className="tick">✓</span> Health endpoint</li>
                  <li><span className="tick">✓</span> api.yourdomain.com</li>
                  <li><span className="tick">✓</span> Mail (MX) records</li>
                </ul>
              </div>
              <AboutPoints points={DISCOVERY} />
            </article>
            <article className="about-panel" data-reveal aria-labelledby="import-h">
              <h3 id="import-h">Turn your API documentation into actionable health checks.</h3>
              <p>Upload the Swagger/OpenAPI specification or Postman collections you already keep, and choose which endpoints to check.</p>
              <div className="about-flow" aria-hidden="true">
                <span className="about-flow-input mono">openapi.yaml · collection.json</span>
                <span className="about-flow-arrow">↓</span>
                <ul className="about-flow-out mono">
                  <li><span className="tick">✓</span> GET /health</li>
                  <li><span className="tick">✓</span> GET /users</li>
                  <li><span className="tick">✓</span> GET /orders/{'{id}'}</li>
                </ul>
              </div>
              <AboutPoints points={IMPORT} />
              <p className="about-panel-more"><Link to="/docs/getting-started">How setup works, step by step</Link></p>
            </article>
          </Reveal>
        </section>

        <section className="section" aria-labelledby="stack-h">
          <p className="eyebrow">Engineered with purpose</p>
          <h2 id="stack-h">Built on technology we believe in.</h2>
          <p className="about-lede">We choose technology that helps us build better software, not simply what’s trending.</p>
          <Reveal as="ul" className="features about-three">
            {STACK.map((t) => (
              <li key={t.title} className="feature about-tech" data-reveal>
                <img src={t.logo} alt="" width={48} height={48} loading="lazy" />
                <h3>{t.title}</h3>
                <p>{t.text}</p>
              </li>
            ))}
          </Reveal>
        </section>

        <section className="section split about-team" aria-labelledby="team-h">
          <div>
            <p className="eyebrow">The people behind the product</p>
            <h2 id="team-h">Small team. Big ambitions.</h2>
            <p>
              HawkEye is an independent startup, built by a small team of experienced software engineers. We’re developers ourselves, so we know the
              frustration of unreliable services and tools that create more work than they save.
            </p>
            <p>
              Being small lets us listen closely and improve quickly. We don’t add features just to make a longer list: each one has to earn its place.
            </p>
            <p className="about-tagline">We’re just getting started.</p>
          </div>
          <Scout pose="wave" size={220} className="about-scout" />
        </section>

        <section className="section" aria-labelledby="commit-h">
          <p className="eyebrow">What you can expect</p>
          <h2 id="commit-h">Always watching. Always improving.</h2>
          <p className="about-lede">Don’t take our word for it. Here’s where to check.</p>
          <Reveal as="ul" className="features about-three compare-cards">
            {COMMITMENTS.map(({ icon: Icon, ...c }) => (
              <li key={c.title} className="feature" data-reveal>
                <Icon aria-hidden="true" />
                <div>
                  <h3>{c.title}</h3>
                  <p>{c.text}</p>
                  <p className="about-check">{c.to ? <Link to={c.to}>{c.link}</Link> : <a href={c.href}>{c.link}</a>}</p>
                </div>
              </li>
            ))}
          </Reveal>
        </section>

        <section className="mon-final" aria-labelledby="about-final-h">
          <img className="mon-hero-bg" src={brand.art.hawkEye} alt="" width={1672} height={941} loading="lazy" decoding="async" />
          <div className="mon-final-inner">
            <h2 id="about-final-h">
              <span className="line">You focus on building.</span>
              <span className="line gold">We’ll keep watch.</span>
            </h2>
            <p>Enter your domain, pick from the suggested monitors, and get back to your own work.</p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <Link className="button large" to="/pricing">Explore Pricing</Link>
            </div>
            <p className="hint">No credit card required</p>
          </div>
        </section>
      </main>

      <SiteFooter />
    </div>
  )
}
