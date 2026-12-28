import { ArrowsRightLeftIcon, BanknotesIcon, BellAlertIcon, BoltIcon, CalendarDaysIcon, CodeBracketIcon, ComputerDesktopIcon, DocumentTextIcon, PhoneIcon, QueueListIcon, RectangleStackIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { brand } from '../../brand'
import { SiteFooter } from '../../components/SiteFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { BETTERSTACK, BETTERSTACK_FAQ, betterStackFifty } from '../../seo'
import { checkedDate, count, dollars, every, plan, useCta, useHeroMotion } from './compare'
import { CompareFaq, CompareFinal, ComparePoints, ComparePrices, CompareTable, CompareVerdict } from './CompareParts'

// HawkEye vs Better Stack (/compare/betterstack). Better Stack is an incident platform: on-call schedules, unlimited phone and SMS alerts, and
// logs, metrics and traces beside its uptime checks, none of which HawkEye has. This page compares one included price against Better Stack's
// parts (monitor blocks, Responder seats, status pages), how deep API and DNS checks go, and the free plans, and says plainly where Better Stack is
// the better choice. Every Better Stack figure is linked and dated (BETTERSTACK in seo.ts). Its paid plan starts with one Responder seat, so the
// price for 50 monitors is the seat plus a block of monitors (betterStackFifty), billed monthly, with the annual price named beside it. HawkEye's
// figures come from plans.json.

const free = plan('free')
const pro = plan('pro')
const agency = plan('agency')
const checked = checkedDate(BETTERSTACK.checkedOn)

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['has one price, no add-ons.', 'checks the JSON your API returns.', 'alerts on any DNS change.', 'warns before domains expire, free.']

const FREE_ROWS = [
  { feature: 'Monitors', hawkeye: `${free.max_monitors}, ${every(free.minimum_check_interval_seconds)}`, them: `${BETTERSTACK.free.monitors}, plus ${BETTERSTACK.free.heartbeats} heartbeats, every ${BETTERSTACK.free.minutes} minutes` },
  { feature: 'Status pages', hawkeye: `${free.max_status_pages}`, them: `${BETTERSTACK.free.statusPages}` },
  { feature: 'Alert channels', hawkeye: 'Email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty, webhooks', them: 'Slack and email' },
  { feature: 'Domain expiry', hawkeye: `${count(free.max_domains)} domains`, them: 'Paid plans' },
  { feature: 'JSON checks on API responses', hawkeye: 'Included', them: 'Not listed (keyword match)' },
  { feature: 'Multi-step API checks', hawkeye: `${count(free.max_workflows)}`, them: 'Not listed' },
  { feature: 'AI incident analysis', hawkeye: `${count(free.max_ai_analyses)} a month`, them: 'Not listed on Free' },
  { feature: 'Use', hawkeye: 'Personal or business', them: '“Free for personal projects”' },
]

const BEYOND = [
  { icon: BanknotesIcon, title: 'One price, no add-ons', text: `Status pages with your logo, AI analysis and every alert channel come with ${pro.name}. Nothing is sold separately.` },
  { icon: CodeBracketIcon, title: 'Checks on the JSON', text: 'Check that a field equals, contains or exceeds a value. Better Stack’s docs list matching a keyword in the response.' },
  { icon: QueueListIcon, title: 'Multi-step API checks', text: `Sign in, pass the token to the next request and check the answer. ${count(pro.max_workflows)} on ${pro.name}.` },
  { icon: ArrowsRightLeftIcon, title: 'DNS change alerts', text: 'An alert when a record changes, with before and after. Better Stack’s DNS monitor checks that a DNS server responds.' },
  { icon: CalendarDaysIcon, title: 'Domain expiry on Free', text: `Warnings before a domain lapses, ${count(free.max_domains)} domains on Free. Better Stack’s need a paid plan.` },
  { icon: BellAlertIcon, title: 'Every channel on Free', text: 'Teams, Discord, Telegram, ntfy, PagerDuty and webhooks on every plan. Better Stack Free lists Slack and email.' },
]

const BETTERSTACK_WINS = [
  { icon: PhoneIcon, title: 'Phone calls and SMS', text: 'Unlimited phone and SMS alerts on paid plans. HawkEye sends neither.' },
  { icon: CalendarDaysIcon, title: 'On-call schedules', text: 'Rotations and escalations built in. HawkEye routes alerts but has no on-call schedules.' },
  { icon: DocumentTextIcon, title: 'Logs and traces too', text: 'Logs, metrics, traces and errors on the same platform, priced separately.' },
  { icon: BoltIcon, title: 'Faster checks', text: `Every ${BETTERSTACK.paid.seconds} seconds on paid plans. HawkEye needs ${agency.name} for that.` },
  { icon: RectangleStackIcon, title: 'More free monitors', text: `${BETTERSTACK.free.monitors} monitors and ${BETTERSTACK.free.heartbeats} heartbeats every ${BETTERSTACK.free.minutes} minutes, against ${free.max_monitors} on HawkEye Free.` },
  { icon: ComputerDesktopIcon, title: 'Browser checks', text: 'Playwright checks in a real browser today. HawkEye’s are coming soon.' },
]

const PAID_GROUPS = [
  {
    title: 'Price and size',
    rows: [
      { feature: 'Price a month', hawkeye: dollars(pro.monthly_price_cents), them: `$${betterStackFifty.monthly} (one Responder seat and ${betterStackFifty.monitors} monitors)` },
      { feature: 'Responder seats', hawkeye: 'None to buy', them: `One in the price, $${BETTERSTACK.paid.responder} a month each more` },
      { feature: 'Fastest check', hawkeye: every(pro.minimum_check_interval_seconds), them: `every ${BETTERSTACK.paid.seconds} seconds` },
      { feature: 'Heartbeats', hawkeye: 'Count as monitors', them: `${BETTERSTACK.paid.heartbeatBlock} included, $${BETTERSTACK.paid.heartbeatBlockPrice} per ${BETTERSTACK.paid.heartbeatBlock} more` },
      { feature: 'Locations', hawkeye: `Up to ${pro.max_regions}`, them: `At least ${BETTERSTACK.minLocations} per monitor` },
    ],
  },
  {
    title: 'What it checks',
    rows: [
      { feature: 'API checks', hawkeye: 'Any method, JSON checks, bearer or API-key auth', them: 'Methods and body, Basic or bearer auth, keyword match' },
      { feature: 'Multi-step API checks', hawkeye: `${count(pro.max_workflows)}`, them: 'Not listed' },
      { feature: 'DNS monitoring', hawkeye: 'Alerts on any record change', them: 'Checks a DNS server responds' },
      { feature: 'Domain expiry', hawkeye: `${count(pro.max_domains)} domains`, them: 'Included' },
    ],
  },
  {
    title: 'Alerts and reports',
    rows: [
      { feature: 'Status pages', hawkeye: `${pro.max_status_pages}, branded, included`, them: `1 included, $${BETTERSTACK.paid.statusPage} a month each more` },
      { feature: 'AI', hawkeye: `${count(pro.max_ai_analyses)} incident analyses a month`, them: 'AI SRE, billed per token' },
      { feature: 'Phone and SMS alerts', hawkeye: 'Not offered', them: 'Unlimited' },
      { feature: 'On-call schedules', hawkeye: 'Not offered', them: 'Included' },
    ],
  },
]

// The short answer under the hero. Each line is backed by a row or a card further down.
const OURS = [
  'One price, with no seats or add-ons to buy',
  'JSON checks and multi-step API checks',
  'Alerts on any DNS change',
  'A free plan you can use for work',
]
const THEIRS = [
  'On-call schedules and escalations',
  'Unlimited phone calls and SMS',
  'Logs, metrics and traces on the same platform',
  'Browser checks, today',
]
const JUMP = [
  ['pricing-h', 'Price'],
  ['free-h', 'Free plans'],
  ['beyond-h', 'What’s included'],
  ['betterstack-wins-h', 'When Better Stack fits'],
  ['side-by-side-h', 'Side by side'],
  ['compare-faq-h', 'Questions'],
] as const

export function CompareBetterStackPage() {
  const { cta, ctaTo } = useCta()
  const { rootRef, heroRef, artRef, scrambleRef } = useHeroMotion(PHRASES)

  return (
    <div className="landing mon about compare bleed" data-theme="light" ref={rootRef}>
      <SiteHeader />

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="compare-h1" ref={heroRef}>
          <img className="mon-earth-bg" ref={artRef} src={brand.art.earth} alt="" width={1774} height={887} decoding="async" />
          <div className="mon-earth-copy">
            <p className="eyebrow">Compare</p>
            <h1 id="compare-h1">HawkEye vs Better Stack: <span className="gold">one price, nothing extra.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye has one price with no add-ons, checks the JSON your API returns, alerts on any DNS change and warns before domains expire, free.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              Better Stack is an incident platform, with on-call schedules, phone alerts and logs. HawkEye is uptime monitoring at one price, with status
              pages and AI included, deeper API and DNS checks, and a free plan you can use for work.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <a className="button large" href="#side-by-side-h">See the comparison</a>
            </div>
            <p className="hint">Better Stack figures from Better Stack’s own pages, checked {checked}</p>
          </div>
        </section>

        <CompareVerdict them="Better Stack" ours={OURS} theirs={THEIRS} jump={JUMP} />

        <section className="section" aria-labelledby="pricing-h">
          <p className="eyebrow">What {pro.max_monitors} monitors cost</p>
          <h2 id="pricing-h">One price, nothing sold separately.</h2>
          <ComparePrices
            them={{ name: 'Better Stack', amount: betterStackFifty.monthly, text: (
              <>
                ${BETTERSTACK.paid.responder} for one Responder seat, with unlimited phone and SMS alerts, plus ${BETTERSTACK.paid.blockPrice} for 50 more
                monitors ({betterStackFifty.monitors} in all). Status pages after the first are ${BETTERSTACK.paid.statusPage} each.
              </>
            ) }}
            us={{ name: `HawkEye ${pro.name}`, amount: pro.monthly_price_cents / 100, text: (
              <>
                {count(pro.max_monitors)} monitors, {pro.max_status_pages} branded status pages and {count(pro.max_ai_analyses)} AI incident analyses a
                month, all included.
              </>
            ) }}
          />
          <p className="about-note">
            Both billed monthly. Better Stack’s paid plan starts with one Responder seat, which its{' '}
            <a href={BETTERSTACK.sources.pricing}>pricing page</a> says gives access to monitoring and status pages. Billed annually, Better Stack is $
            {count(betterStackFifty.annual * 12)} a year and HawkEye {pro.name} is {dollars(pro.annual_price_cents ?? 0)}.
          </p>
        </section>

        <section className="section" aria-labelledby="free-h">
          <p className="eyebrow">The free plans</p>
          <h2 id="free-h">A free plan you can use for work.</h2>
          <p className="about-lede">
            Better Stack’s free tier has more monitors, and its pricing page labels it for personal projects. HawkEye Free is a real plan for any use,
            with domain expiry, JSON checks and every alert channel.
          </p>
          <CompareTable caption="What HawkEye Free and Better Stack’s free tier include" head={['HawkEye Free', 'Better Stack free']} groups={[{ rows: FREE_ROWS }]} />
          <p className="about-note">
            Better Stack’s free tier from its <a href={BETTERSTACK.sources.pricing}>pricing page</a> and its{' '}
            <a href={BETTERSTACK.sources.domains}>domain expiration</a> docs. “Not listed” means its pricing page and docs don’t mention it.
          </p>
        </section>

        <section className="section" aria-labelledby="beyond-h">
          <p className="eyebrow">Deeper checks</p>
          <h2 id="beyond-h">More included for the price.</h2>
          <ComparePoints points={BEYOND} />
          <p className="about-note">
            Better Stack’s check options from its <a href={BETTERSTACK.sources.api}>API monitor</a> and <a href={BETTERSTACK.sources.dns}>DNS monitor</a>{' '}
            docs.
          </p>
        </section>

        <section className="section" aria-labelledby="betterstack-wins-h">
          <p className="eyebrow">To be fair</p>
          <h2 id="betterstack-wins-h">When Better Stack is the better fit.</h2>
          <ComparePoints points={BETTERSTACK_WINS} plain />
        </section>

        <section className="section" aria-labelledby="side-by-side-h">
          <p className="eyebrow">Side by side</p>
          <h2 id="side-by-side-h">HawkEye {pro.name} and Better Stack.</h2>
          <CompareTable caption={`HawkEye ${pro.name} and Better Stack compared for ${pro.max_monitors} monitors, billed monthly`} head={[`HawkEye ${pro.name}`, 'Better Stack']} groups={PAID_GROUPS} />
          <p className="about-note">
            Billed monthly. Better Stack figures from its <a href={BETTERSTACK.sources.pricing}>pricing page</a>,{' '}
            <a href={BETTERSTACK.sources.frequency}>check frequency</a> and <a href={BETTERSTACK.sources.locations}>locations</a> docs, checked {checked}.
            Prices and limits change, so check theirs before you decide.
          </p>
        </section>

        <CompareFaq id="compare-faq-h" title="Questions about HawkEye and Better Stack" faq={BETTERSTACK_FAQ} />
        <CompareFinal id="compare-final-h" />
      </main>

      <SiteFooter />
    </div>
  )
}
