import { useState } from 'react'
import { Link } from 'react-router'
import {
  ArrowUturnLeftIcon, BellAlertIcon, BriefcaseIcon, BuildingOffice2Icon, CalculatorIcon, ClockIcon, CreditCardIcon, GlobeAltIcon, PaintBrushIcon, RectangleStackIcon,
  ShieldCheckIcon, SparklesIcon, XCircleIcon,
} from '@heroicons/react/24/outline'
import { type BillingInterval } from '../api'
import { useSignedIn } from '../auth'
import { brand } from '../brand'
import { PlanTable, PlanIncluded } from '../components/PlanComparison'
import { IntervalToggle } from '../components/PlanDetails'
import { Reveal } from '../components/Reveal'
import { SiteFooter } from '../components/SiteFooter'
import { SiteHeader } from '../components/SiteHeader'
import { usePlans } from '../hooks'
import { BETTERSTACK, betterStackFifty, CHECKLY, CRONITOR, cronitorBusiness, PRICING_FAQ, STATUSCAKE, UPTIMEROBOT } from '../seo'
import { checkedDate, count, plan, useCta, useHeroMotion } from './compare/compare'
import { CompareFaq, CompareFinal, ComparePoints } from './compare/CompareParts'
import { PlanCard } from './LandingPage'

// The pricing page (/pricing). Hardly anyone searches for "website monitoring pricing" itself (checked 2026-12-28), so besides the plans it answers what
// people do search for: free website monitoring, status page pricing, and what the other tools cost. The home page keeps the cards and links here for the
// full table. HawkEye's figures come from plans.json and the API, competitors' from seo.ts (dated, with sources on each comparison page), and the
// billing answers from the Terms (sections 6 and 7) and docs/billing.md: keep them in step.

const free = plan('free')
const pro = plan('pro')
const agency = plan('agency')
const SIZE = 50

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['never bills per check.', 'never bills per seat.', 'includes status pages.', 'includes every alert channel.']

const FREE_POINTS = [
  { icon: GlobeAltIcon, title: `${free.max_monitors} monitors of any common kind`, text: 'Websites, APIs, cron jobs and DNS records, with SSL certificate and domain expiry warnings.' },
  { icon: BellAlertIcon, title: 'Every alert channel', text: 'Email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty and webhooks. None is kept for paid plans.' },
  { icon: SparklesIcon, title: `${count(free.max_ai_analyses)} AI root cause analyses`, text: 'Every month, if you turn it on: the likely cause of an outage and the first thing to check.' },
  { icon: RectangleStackIcon, title: 'A public status page', text: 'Show your users what’s up, how it has been, and the updates you post.' },
  { icon: BriefcaseIcon, title: 'Fine for business use', text: 'Watch your shop, your product or a client’s site. It isn’t limited to personal projects.' },
  { icon: ClockIcon, title: 'No end date', text: 'There is no trial clock and no card to enter. Upgrade only when you need more.' },
]

/** The cheapest paid setup each tool sells that holds SIZE monitors, billed monthly. The bars share one scale. */
const COSTS = [
  { name: `HawkEye ${pro.name}`, amount: pro.monthly_price_cents / 100, text: `${pro.max_monitors} monitors, ${pro.max_status_pages} status pages and ${count(pro.max_ai_analyses)} AI analyses included.` },
  {
    name: 'StatusCake Superior', to: '/compare/statuscake', competitor: 'StatusCake', amount: STATUSCAKE.superior.price, checkedOn: STATUSCAKE.checkedOn,
    text: `Holds ${STATUSCAKE.superior.monitors} monitors. Status pages are a separate product, from $${STATUSCAKE.pages.bronze}.`,
  },
  {
    name: 'UptimeRobot Solo', to: '/compare/uptimerobot', competitor: 'UptimeRobot', amount: UPTIMEROBOT.solo.price50, checkedOn: UPTIMEROBOT.checkedOn,
    text: `At its ${SIZE}-monitor size, checked every minute. Its free plan also holds ${UPTIMEROBOT.free.monitors}, for simple checks every ${UPTIMEROBOT.free.minutes} minutes.`,
  },
  {
    name: 'Checkly Starter', to: '/compare/checkly', competitor: 'Checkly', amount: CHECKLY.starter.detect, checkedOn: CHECKLY.checkedOn,
    text: `${CHECKLY.starter.uptimeMonitors} uptime monitors; API checks are counted by the run. Status pages add $${CHECKLY.starter.communicate}, AI $${CHECKLY.starter.resolve}.`,
  },
  {
    name: 'Better Stack', to: '/compare/betterstack', competitor: 'Better Stack', amount: betterStackFifty.monthly, checkedOn: BETTERSTACK.checkedOn,
    text: `${betterStackFifty.monitors} monitors and one Responder seat, with on-call and phone alerts.`,
  },
  {
    name: 'Monitor.io Business', to: '/compare/cronitor', competitor: 'Monitor.io', amount: cronitorBusiness(SIZE), checkedOn: CRONITOR.checkedOn,
    text: `Formerly Cronitor. $${CRONITOR.business.perMonitor} per monitor, with unlimited users. Cheaper than HawkEye for a few monitors.`,
  },
].sort((a, b) => a.amount - b.amount)
const DEAREST = Math.max(...COSTS.map((c) => c.amount))

const pages = (n: number) => `${n} status page${n === 1 ? '' : 's'}`
const STATUS_POINTS = [
  { icon: GlobeAltIcon, title: `${free.name}: ${pages(free.max_status_pages)}`, text: 'Current state, daily uptime, incidents and the updates you post.' },
  { icon: PaintBrushIcon, title: `${pro.name}: ${pages(pro.max_status_pages)}`, text: 'Each with its own logo and colors, so every client or product has a page that looks like theirs.' },
  { icon: BuildingOffice2Icon, title: `${agency.name}: ${pages(agency.max_status_pages)}`, text: 'On your clients’ own domains, with no HawkEye branding.' },
]

const BILL_POINTS = [
  { icon: CalculatorIcon, title: 'No usage fees', text: 'Checks, re-checks and extra regions are never counted. The price on the card is the price.' },
  { icon: XCircleIcon, title: 'Cancel any time', text: 'From your billing page. You keep the paid plan until the end of the time you’ve paid for.' },
  { icon: ShieldCheckIcon, title: '14 days to change your mind', text: 'New to a yearly plan? Ask within 14 days of buying it for a full refund.' },
  { icon: ArrowUturnLeftIcon, title: 'Downgrades delete no monitors', text: 'They stay on a smaller plan. You add new ones once you’re within its limits.' },
  { icon: CreditCardIcon, title: 'Cards handled by Stripe', text: 'You pay on Stripe’s pages. HawkEye never stores your card details.' },
]

export function PricingPage() {
  const { plans, billingEnabled, annualEnabled } = usePlans()
  const [period, setPeriod] = useState<BillingInterval>('month')
  const signedIn = useSignedIn()
  const { cta, ctaTo } = useCta()
  const { rootRef, heroRef, artRef, scrambleRef } = useHeroMotion(PHRASES)

  return (
    <div className="landing mon about compare pricing bleed" data-theme="light" ref={rootRef}>
      <SiteHeader />

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="pricing-h1" ref={heroRef}>
          <img className="mon-earth-bg art-hawk" ref={artRef} src={brand.art.hawk} alt="" width={1733} height={907} decoding="async" />
          <div className="mon-earth-copy">
            <h1 id="pricing-h1">Website monitoring pricing, <span className="gold">with a free plan that stays free.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye never bills per check or per seat, and includes status pages and every alert channel.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              One flat price per plan for websites, APIs, cron jobs and DNS. Start free with {free.max_monitors} monitors, or
              watch {pro.max_monitors} on {pro.name} for ${pro.monthly_price_cents / 100} a month.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <a className="button large" href="#pricing-h">See the plans</a>
            </div>
            <p className="hint">No credit card required for the free plan</p>
          </div>
        </section>

        <section className="section" aria-labelledby="pricing-h">
          <h2 id="pricing-h">Choose your plan</h2>
          {billingEnabled && annualEnabled && <IntervalToggle value={period} onChange={setPeriod} plans={plans} />}
          <Reveal as="ul" className="plans">
            {plans.map((p, i) => (
              <PlanCard key={p.code} plan={p} previous={plans[i - 1]} featured={p.code === 'pro'} billingEnabled={billingEnabled} signedIn={signedIn} interval={period} />
            ))}
          </Reveal>
          <div className="plan-compare-section"><PlanIncluded /></div>
          <nav className="compare-jump" aria-label="On this page">
            <ul className="docs-jump">
              <li><a href="#free-h">The free plan</a></li>
              <li><a href="#cost-h">Other tools’ prices</a></li>
              <li><a href="#status-pages-h">Status pages</a></li>
              <li><a href="#plan-table-h">Everything in each plan</a></li>
              <li><a href="#pricing-faq-h">Questions</a></li>
            </ul>
          </nav>
        </section>

        <section className="section" aria-labelledby="free-h">
          <h2 id="free-h">Free website monitoring, not a trial</h2>
          <p className="about-lede">The free plan checks up to {free.max_monitors} sites, APIs or jobs, every {free.minimum_check_interval_seconds / 60} minutes, for as long as you like. Cron jobs can ping every minute.</p>
          <ComparePoints points={FREE_POINTS} />
          <p className="about-note">Only want to check a site once? The <Link to="/tools">free tools</Link> need no account.</p>
        </section>

        <section className="section" aria-labelledby="cost-h">
          <h2 id="cost-h">What {SIZE} monitors cost a month</h2>
          <p className="about-lede">The cheapest paid setup each tool sells that holds {SIZE} monitors, billed monthly in US dollars.</p>
          <Reveal as="ul" className="price-rows about-panel">
            {COSTS.map((c) => (
              <li key={c.name} className={c.to ? undefined : 'compare-us'} data-reveal>
                <h3>{c.name}</h3>
                <p className="price-row-amount">${c.amount}</p>
                <div className="compare-bar" aria-hidden="true"><span style={{ width: `${Math.round((c.amount / DEAREST) * 100)}%` }} /></div>
                <p className="price-row-text">
                  {c.text}
                  {c.to && <> <Link to={c.to}>HawkEye vs {c.competitor}</Link>, checked {checkedDate(c.checkedOn)}.</>}
                </p>
              </li>
            ))}
          </Reveal>
          <p className="about-note">
            The plans differ in more than price: each comparison lists its sources and says when the other tool is the better fit. Prices change, so check theirs before you decide.
          </p>
        </section>

        <section className="section" aria-labelledby="status-pages-h">
          <h2 id="status-pages-h">Status page pricing: it’s included</h2>
          <p className="about-lede">Status pages come with your monitoring plan, updated by the same checks that alert you. There’s no separate product to buy.</p>
          <ComparePoints points={STATUS_POINTS} />
        </section>

        <section className="section" aria-labelledby="plan-table-h">
          <h2 id="plan-table-h">Everything in each plan</h2>
          <PlanTable plans={plans} />
        </section>

        <section className="section" aria-labelledby="bill-h">
          <h2 id="bill-h">No surprises on the bill</h2>
          <ComparePoints points={BILL_POINTS} plain />
          <p className="about-note">The full wording is in the <Link to="/terms">Terms of Service</Link>, sections 6 and 7.</p>
        </section>

        <CompareFaq id="pricing-faq-h" title="Questions about pricing" faq={PRICING_FAQ} />
        <CompareFinal id="pricing-final-h" second={{ to: '/compare', text: 'Compare HawkEye' }} />
      </main>

      <SiteFooter />
    </div>
  )
}
