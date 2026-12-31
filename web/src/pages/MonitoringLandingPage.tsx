import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { type BillingInterval } from '../api'
import { useSignedIn } from '../auth'
import { brand, STATUS_URL } from '../brand'
import { CookieSettingsButton } from '../components/CookieBanner'
import { PlanComparison } from '../components/PlanComparison'
import { IntervalToggle } from '../components/PlanDetails'
import { ProductShots } from '../components/ProductShots'
import { Reveal } from '../components/Reveal'
import { SampleIncident } from '../components/SampleIncident'
import { usePlans } from '../hooks'
import { inScope, parallax, prefersReducedMotion } from '../motion'
import { PlanCard } from './LandingPage'

// The campaign landing page (/monitoring) for paid ads: one message, one call to action, no site navigation. The copy follows the claims on the home page
// and may only say what the product does today. It is kept out of search results (it repeats the home page); its title and noindex tag come from the page map in src/seo.ts.

// The copyright year, worked out once when the page loads rather than on every render (render code must not read the clock).
const year = new Date().getFullYear()

const WATCHES = [
  { icon: brand.icons.websites, title: 'Websites and APIs', text: 'Know when a site or API stops responding, or loads with the wrong content.' },
  { icon: brand.icons.responseTime, title: 'Response times', text: 'Spot slowdowns early, and see whether DNS, the connection or your server is to blame.' },
  { icon: brand.icons.cron, title: 'Cron jobs', text: 'Get an alert when a backup, report or other scheduled job doesn’t run on time.' },
  { icon: brand.icons.ssl, title: 'SSL and domain expiry', text: 'Get warned 30, 14, 7 and 1 days before a certificate or domain registration expires.' },
  { icon: brand.icons.notifications, title: 'Alerts where you work', text: 'One alert when an outage is confirmed and one when it ends, by email, Slack, Teams and more.' },
  { icon: brand.icons.statusPage, title: 'Status pages', text: 'Show customers what’s working, on a page that never reveals your addresses or error details.' },
]

const AUDIENCES = [
  { icon: brand.audience.freelancer, title: 'Freelancers', text: 'Know when a client site is offline without refreshing every project.' },
  { icon: brand.audience.agency, title: 'Web agencies', text: 'Keep an eye on every client website from one place.' },
  { icon: brand.audience.business, title: 'Business owners', text: 'Hear about downtime before your customers do.' },
]

// What could still stop someone from signing up. No links: the page has one place to go.
const QUESTIONS = [
  { q: 'Is the free plan really free?', a: 'Yes. It’s a plan, not a trial, so it doesn’t run out, and it never asks for a credit card. You only add a payment method if you choose a paid plan.' },
  { q: 'Do I have to install anything on my site?', a: 'No. HawkEye checks your site from the outside: enter its address and the checks start. Only a cron job needs something added, one line that tells HawkEye it ran.' },
  { q: 'How will I hear about an outage?', a: 'By email, Slack, Microsoft Teams, Discord, Telegram, ntfy, PagerDuty or a signed webhook, on every plan. SMS is not available yet.' },
  { q: 'Can I cancel a paid plan?', a: 'Yes, any time, from your billing page. You keep the paid plan until the end of the time you’ve paid for, and your monitors are never deleted automatically.' },
]

export function MonitoringLandingPage() {
  const { plans, billingEnabled, annualEnabled } = usePlans()
  const [period, setPeriod] = useState<BillingInterval>('month')
  const signedIn = useSignedIn()
  const multiLocation = plans.some((p) => (p.max_regions ?? 1) > 1)
  const cta = signedIn ? 'Open dashboard' : 'Create free account'
  const ctaTo = signedIn ? '/dashboard' : '/register'
  const hero = useRef<HTMLElement>(null)
  const art = useRef<HTMLDivElement>(null)

  // The home page's hero motion: the sample incident drifts slower than the page. No rotating line, because an ad promises one message.
  useEffect(() => {
    const root = hero.current
    const card = art.current
    if (!root || !card || prefersReducedMotion()) return
    return inScope(root, () => parallax(card, root))
  }, [])

  return (
    <div className="landing mon bleed" data-theme="light">
      <header className="landing-header">
        <Link to="/" aria-label="HawkEye home"><img className="landing-logo" src={brand.logoWhite} alt="HawkEye" width={220} height={43} /></Link>
        <span className="spacer" />
        {!signedIn && <Link to="/login">Sign in</Link>}
        <Link className="button primary" to={ctaTo}>{signedIn ? 'Open dashboard' : 'Sign up free'}</Link>
      </header>

      <main className="public-main">
        <section className="mon-hero hero-bleed" aria-labelledby="mon-h1" ref={hero}>
          <img className="mon-hero-bg" src={brand.art.hawkEye} alt="" width={1672} height={941} decoding="async" />
          <div className="mon-hero-inner">
            <p className="eyebrow"><span className="eyebrow-part">Website monitoring,</span> <span className="eyebrow-part">without the guesswork</span></p>
            <div className="mon-hero-copy">
              <h1 id="mon-h1">Know Before <span className="gold">Your <span className="nowrap">Customers Do.</span></span></h1>
              <p>
                HawkEye monitors your websites and APIs, tracks response times, and alerts you when an outage is confirmed, so you can investigate problems before
                your customers have to tell you.
              </p>
              <div className="row">
                <Link className="button primary large" to={ctaTo}>{cta}</Link>
                <a className="button large" href="#pricing-h">See pricing</a>
              </div>
              {!signedIn && <p className="hint">No credit card required · Set up in seconds</p>}
            </div>
            <div className="mon-hero-art" ref={art}><SampleIncident /></div>
          </div>
        </section>

        <section className="section" aria-labelledby="mon-watches-h">
          <h2 id="mon-watches-h">What HawkEye watches for you</h2>
          <Reveal as="ul" className="features mon-benefits">
            {WATCHES.map((b) => (
              <li key={b.title} className="feature" data-reveal>
                <img src={b.icon} alt="" width={64} height={64} />
                <h3>{b.title}</h3>
                <p>{b.text}</p>
              </li>
            ))}
          </Reveal>
        </section>

        <section className="mon-earth" aria-labelledby="mon-truth-h">
          <img className="mon-earth-bg" src={brand.art.earth} alt="" width={1774} height={887} loading="lazy" decoding="async" />
          <div className="mon-earth-copy">
            <p className="eyebrow">Reduce false alarms</p>
            <h2 id="mon-truth-h">A failed check is <span className="gold">not <span className="nowrap">an incident.</span></span></h2>
            <p>When a check fails, HawkEye tries again 15 seconds later. Your site counts as offline only if that fails too.</p>
            <p>
              It also checks its own connection first. If other trusted websites are unreachable as well, it disregards the failed check, which helps prevent
              false alarms.
            </p>
            {multiLocation && (
              <p className="mon-earth-note">
                <strong>Checks from several locations.</strong> On paid plans, a monitor is offline only when most locations agree.
              </p>
            )}
          </div>
        </section>

        <ProductShots />

        <section aria-labelledby="mon-audience-h" className="section">
          <h2 id="mon-audience-h">Built for the people who keep the web running</h2>
          <Reveal as="ul" className="features audiences">
            {AUDIENCES.map((a) => (
              <li key={a.title} className="feature" data-reveal>
                <img src={a.icon} alt="" width={64} height={64} />
                <h3>{a.title}</h3>
                <p>{a.text}</p>
              </li>
            ))}
          </Reveal>
        </section>

        <section aria-labelledby="pricing-h" className="section">
          <h2 id="pricing-h">Simple plans. Clear visibility.</h2>
          <p className="hint">Use HawkEye free for as long as you like. Upgrade when your monitoring needs grow. The free plan is a real plan, not a trial.</p>
          {billingEnabled && annualEnabled && <IntervalToggle value={period} onChange={setPeriod} plans={plans} />}
          <Reveal as="ul" className="plans">
            {plans.map((p, i) => (
              <PlanCard key={p.code} plan={p} previous={plans[i - 1]} featured={p.code === 'pro'} billingEnabled={billingEnabled} signedIn={signedIn} interval={period} />
            ))}
          </Reveal>
          <PlanComparison plans={plans} />
        </section>

        <section aria-labelledby="mon-faq-h" className="section">
          <h2 id="mon-faq-h">Before you sign up</h2>
          <Reveal className="faq">
            {QUESTIONS.map((f) => (
              <details key={f.q} className="d-collapse d-collapse-arrow border border-base-300 bg-base-100" data-reveal>
                <summary className="d-collapse-title font-semibold">{f.q}</summary>
                <div className="d-collapse-content"><p>{f.a}</p></div>
              </details>
            ))}
          </Reveal>
        </section>

        <section className="mon-final" aria-labelledby="mon-final-h">
          <img className="mon-hero-bg" src={brand.art.hawkEye} alt="" width={1672} height={941} loading="lazy" decoding="async" />
          <div className="mon-final-inner">
            <h2 id="mon-final-h">
              <span className="line">Your website doesn’t <span className="nowrap">clock out.</span></span>
              <span className="line gold">Neither should <span className="nowrap">your monitoring.</span></span>
            </h2>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
            </div>
            {!signedIn && <p className="hint">No credit card required · Set up in seconds</p>}
          </div>
        </section>
      </main>

      <footer className="mon-footer">
        <span>© {year} HawkEye Observer</span>
        <nav aria-label="Legal">
          <Link to="/privacy">Privacy policy</Link>
          <Link to="/terms">Terms of service</Link>
          <Link to="/contact">Contact us</Link>
          <a href={STATUS_URL}>HawkEye status</a>
          <CookieSettingsButton />
        </nav>
      </footer>
    </div>
  )
}
