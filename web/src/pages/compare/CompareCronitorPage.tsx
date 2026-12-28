import { ArrowsRightLeftIcon, BanknotesIcon, CalendarDaysIcon, CodeBracketIcon, ComputerDesktopIcon, DevicePhoneMobileIcon, MapPinIcon, SparklesIcon, WindowIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { brand } from '../../brand'
import { SiteFooter } from '../../components/SiteFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { CRONITOR, CRONITOR_FAQ, cronitorBreakEven, cronitorBusiness } from '../../seo'
import { checkedDate, count, dollars, every, plan, useCta, useHeroMotion } from './compare'
import { CompareFaq, CompareFinal, ComparePoints, ComparePrices, CompareTable, CompareVerdict } from './CompareParts'

// HawkEye vs Cronitor (/compare/cronitor). Cronitor is built around cron jobs; both read cron schedules and time each run (HawkEye since
// docs/plan-heartbeat-schedules.md). Cronitor checks from more locations and sends SMS, which HawkEye doesn't. This page compares what each charges (one flat price against per monitor and per user), what's included
// beyond cron jobs, and the free plans, and says plainly where Cronitor is the better choice, including that it costs less for a few monitors.
// Every Cronitor figure is linked and dated (CRONITOR in seo.ts). Its docs list no DNS, domain expiry, multi-step or AI features: say "Not listed",
// never "Not offered". HawkEye's figures come from plans.json.

const free = plan('free')
const pro = plan('pro')
const agency = plan('agency')
const checked = checkedDate(CRONITOR.checkedOn)
const fifty = cronitorBusiness(pro.max_monitors)

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['costs the same for 5 monitors or 50.', 'includes branded status pages.', 'suggests what broke.', 'warns before domains expire.']

const FREE_ROWS = [
  { feature: 'Monitors', hawkeye: `${free.max_monitors}, ${every(free.minimum_check_interval_seconds)}`, them: `${CRONITOR.hacker.monitors}, every ${CRONITOR.hacker.minutes} minutes` },
  { feature: 'Cron job monitoring', hawkeye: 'Included, jobs as often as every minute', them: 'Included' },
  { feature: 'Users', hawkeye: `${free.max_team_members}`, them: `${CRONITOR.hacker.users}` },
  { feature: 'Status pages', hawkeye: `${free.max_status_pages}`, them: `${CRONITOR.hacker.statusPages}, with ${CRONITOR.hacker.subscribers} subscribers` },
  { feature: 'PagerDuty alerts', hawkeye: 'Included', them: 'Paid plan' },
  { feature: 'DNS monitoring', hawkeye: 'Included', them: 'Not listed' },
  { feature: 'Domain expiry', hawkeye: `${count(free.max_domains)} domains`, them: 'Not listed' },
  { feature: 'AI incident analysis', hawkeye: `${count(free.max_ai_analyses)} a month`, them: 'Not listed' },
  { feature: 'Multi-step API checks', hawkeye: `${count(free.max_workflows)}`, them: 'Not listed' },
]

const BEYOND = [
  { icon: BanknotesIcon, title: 'One flat price', text: `${dollars(pro.monthly_price_cents)} a month for up to ${pro.max_monitors} monitors. Adding a monitor never changes the bill.` },
  { icon: WindowIcon, title: 'Branded status pages', text: `${pro.max_status_pages} on ${pro.name}, with your logo and colors, included. Cronitor charges $${CRONITOR.business.brandedPage} a month per branded page.` },
  { icon: SparklesIcon, title: 'AI incident analysis', text: `HawkEye suggests the likely cause of an outage and the first thing to check. ${count(pro.max_ai_analyses)} a month on ${pro.name}.` },
  { icon: ArrowsRightLeftIcon, title: 'DNS change alerts', text: 'An alert when a DNS record changes, with before and after. Cronitor’s docs don’t list DNS monitoring.' },
  { icon: CalendarDaysIcon, title: 'Domain expiry warnings', text: `Warnings before a domain registration lapses, for ${count(pro.max_domains)} domains on ${pro.name}.` },
  { icon: CodeBracketIcon, title: 'Set up from your code', text: 'The Claude Code and Codex plugins find your cron jobs and create the monitors you approve.' },
]

const CRONITOR_WINS = [
  { icon: MapPinIcon, title: 'More locations', text: `${CRONITOR.regions} regions, against up to ${pro.max_regions} on HawkEye ${pro.name} and ${agency.max_regions} on ${agency.name}.` },
  { icon: DevicePhoneMobileIcon, title: 'SMS and on-call tools', text: 'Text messages, Opsgenie and more on Business. HawkEye has PagerDuty but no SMS.' },
  { icon: ComputerDesktopIcon, title: 'Browser checks', text: `Synthetic browser checks at $${CRONITOR.business.browserPer1k} per 1,000. HawkEye’s are coming soon.` },
  { icon: BanknotesIcon, title: 'Cheaper for a few monitors', text: `With ${cronitorBreakEven} monitors or fewer for one person, Cronitor Business costs ${dollars(pro.monthly_price_cents)} or less.` },
]

const PAID_GROUPS = [
  {
    title: 'Price and size',
    rows: [
      { feature: 'Price a month', hawkeye: dollars(pro.monthly_price_cents), them: `$${fifty} (${pro.max_monitors} monitors and one user)` },
      { feature: 'How the price grows', hawkeye: 'Flat, up to the plan’s monitors', them: `$${CRONITOR.business.perMonitor} per monitor, $${CRONITOR.business.perUser} per user` },
      { feature: 'Fastest check', hawkeye: every(pro.minimum_check_interval_seconds), them: `every ${CRONITOR.business.seconds} seconds` },
      { feature: 'History', hawkeye: `${pro.history_retention_days} days`, them: `${CRONITOR.business.retentionMonths} months` },
      { feature: 'Locations', hawkeye: `Up to ${pro.max_regions}`, them: `${CRONITOR.regions} regions` },
    ],
  },
  {
    title: 'What it checks',
    rows: [
      { feature: 'Cron job schedules', hawkeye: 'Cron expressions in your time zone, or a period', them: 'Cron expressions, intervals or a time of day' },
      { feature: 'Run times', hawkeye: 'Timed from a start ping, with an alert past a limit', them: 'Included' },
      { feature: 'Multi-step API checks', hawkeye: `${count(pro.max_workflows)}`, them: 'Not listed' },
      { feature: 'DNS monitoring', hawkeye: 'Included', them: 'Not listed' },
      { feature: 'Domain expiry', hawkeye: `${count(pro.max_domains)} domains`, them: 'Not listed' },
      { feature: 'SSL expiry', hawkeye: 'With every HTTPS monitor', them: 'Included' },
    ],
  },
  {
    title: 'Alerts and reports',
    rows: [
      { feature: 'Status pages', hawkeye: `${pro.max_status_pages}, branded, included`, them: `${CRONITOR.business.statusPages} included, branding $${CRONITOR.business.brandedPage} a month` },
      { feature: 'AI incident analyses', hawkeye: `${count(pro.max_ai_analyses)} a month`, them: 'Not listed' },
      { feature: 'SMS alerts', hawkeye: 'Not offered', them: 'Included' },
    ],
  },
]

// The short answer under the hero. Each line is backed by a row or a card further down.
const OURS = [
  `One price for up to ${count(pro.max_monitors)} monitors`,
  'DNS changes and domain expiry, watched too',
  'Branded status pages included',
  'A likely cause suggested when something breaks',
]
const THEIRS = [
  `${cronitorBreakEven} monitors or fewer, for one person`,
  `Checks from ${CRONITOR.regions} regions`,
  'SMS and Opsgenie alerts',
  'Browser checks, today',
]
const JUMP = [
  ['pricing-h', 'Price'],
  ['free-h', 'Free plans'],
  ['beyond-h', 'What’s included'],
  ['cronitor-wins-h', 'When Cronitor fits'],
  ['side-by-side-h', 'Side by side'],
  ['compare-faq-h', 'Questions'],
] as const

export function CompareCronitorPage() {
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
            <h1 id="compare-h1">HawkEye vs Cronitor: <span className="gold">one price, not per monitor.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye costs the same for 5 monitors or 50, includes branded status pages, suggests what broke and warns before domains expire.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              Both read cron schedules and time each run. Cronitor checks from more locations; HawkEye charges one flat price instead of per
              monitor and per user, and adds DNS, domain expiry and AI incident analysis.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <a className="button large" href="#side-by-side-h">See the comparison</a>
            </div>
            <p className="hint">Cronitor figures from Cronitor’s own pages, checked {checked}</p>
          </div>
        </section>

        <CompareVerdict them="Cronitor" ours={OURS} theirs={THEIRS} jump={JUMP} />

        <section className="section" aria-labelledby="pricing-h">
          <p className="eyebrow">What {pro.max_monitors} monitors cost</p>
          <h2 id="pricing-h">One price, however many monitors.</h2>
          <ComparePrices
            them={{ name: 'Cronitor Business', amount: fifty, text: (
              <>
                {pro.max_monitors} monitors at ${CRONITOR.business.perMonitor} each, plus ${CRONITOR.business.perUser} for one user. Branded status pages
                are ${CRONITOR.business.brandedPage} a month more each.
              </>
            ) }}
            us={{ name: `HawkEye ${pro.name}`, amount: pro.monthly_price_cents / 100, text: (
              <>
                Up to {count(pro.max_monitors)} monitors, {pro.max_status_pages} branded status pages and {count(pro.max_ai_analyses)} AI incident
                analyses a month, all included.
              </>
            ) }}
          />
          <p className="about-note">
            Both billed monthly, from Cronitor’s <a href={CRONITOR.sources.pricing}>pricing page</a>. With {cronitorBreakEven} monitors or fewer for
            one person, Cronitor Business costs {dollars(pro.monthly_price_cents)} or less.
          </p>
        </section>

        <section className="section" aria-labelledby="free-h">
          <p className="eyebrow">The free plans</p>
          <h2 id="free-h">Five monitors free, and more in each.</h2>
          <p className="about-lede">
            Both free plans have {free.max_monitors} monitors checked every 5 minutes, cron jobs included; HawkEye Free watches cron jobs that run
            every minute too. It adds DNS, domain expiry, AI incident analysis and PagerDuty alerts.
          </p>
          <CompareTable caption="What HawkEye Free and Cronitor Hacker include" head={['HawkEye Free', 'Cronitor Hacker']} groups={[{ rows: FREE_ROWS }]} />
          <p className="about-note">
            Cronitor Hacker from its <a href={CRONITOR.sources.pricing}>pricing page</a>. “Not listed” means Cronitor’s pricing page and docs don’t
            mention it.
          </p>
        </section>

        <section className="section" aria-labelledby="beyond-h">
          <p className="eyebrow">Beyond cron jobs</p>
          <h2 id="beyond-h">More included for the price.</h2>
          <ComparePoints points={BEYOND} />
        </section>

        <section className="section" aria-labelledby="cronitor-wins-h">
          <p className="eyebrow">To be fair</p>
          <h2 id="cronitor-wins-h">When Cronitor is the better fit.</h2>
          <ComparePoints points={CRONITOR_WINS} plain />
          <p className="about-note">
            Cronitor’s job and check options from its <a href={CRONITOR.sources.cron}>cron job</a> and{' '}
            <a href={CRONITOR.sources.uptime}>uptime monitoring</a> docs.
          </p>
        </section>

        <section className="section" aria-labelledby="side-by-side-h">
          <p className="eyebrow">Side by side</p>
          <h2 id="side-by-side-h">HawkEye {pro.name} and Cronitor Business.</h2>
          <CompareTable
            caption={`HawkEye ${pro.name} and Cronitor Business compared for ${pro.max_monitors} monitors and one user, billed monthly`}
            head={[`HawkEye ${pro.name}`, 'Cronitor Business']}
            groups={PAID_GROUPS}
          />
          <p className="about-note">
            Billed monthly. Cronitor figures from its <a href={CRONITOR.sources.pricing}>pricing page</a>,{' '}
            <a href={CRONITOR.sources.uptime}>uptime monitoring</a> and <a href={CRONITOR.sources.statusPages}>status page</a> docs, checked {checked}.
            Prices and limits change, so check theirs before you decide.
          </p>
        </section>

        <CompareFaq id="compare-faq-h" title="Questions about HawkEye and Cronitor" faq={CRONITOR_FAQ} />
        <CompareFinal id="compare-final-h" />
      </main>

      <SiteFooter />
    </div>
  )
}
