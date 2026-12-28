import { ArrowPathIcon, ArrowsRightLeftIcon, BoltIcon, BuildingOffice2Icon, CalendarDaysIcon, CodeBracketIcon, ComputerDesktopIcon, DevicePhoneMobileIcon, GlobeAltIcon, LockClosedIcon, MapPinIcon, RectangleStackIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { brand } from '../../brand'
import { Reveal } from '../../components/Reveal'
import { SiteFooter } from '../../components/SiteFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { CHECKLY, CHECKLY_FAQ } from '../../seo'
import { checkedDate, count, dollars, every, plan, useCta, useHeroMotion } from './compare'
import { CompareFaq, CompareFinal, ComparePoints, ComparePrices, CompareTable, CompareVerdict } from './CompareParts'

// HawkEye vs Checkly (/compare/checkly). A comparison only earns trust if it is fair, so this page says where Checkly is the better choice, links
// every Checkly figure to Checkly's own pages and dates them (CHECKLY in seo.ts). HawkEye's figures come from plans.json, which internal/plans keeps
// equal to the plans table. Say only what works today: browser checks are "coming soon" (comingSoon.ts), with no date.

const free = plan('free')
const pro = plan('pro')
const agency = plan('agency')

// The worked example: ten API endpoints checked every minute from one location, for a 30-day month. Checkly bills runs past the plan's
// allowance in blocks of 10,000, so a part block is rounded up. The example uses the cheaper way to buy them, ahead of time.
const ENDPOINTS = 10
const runs = ENDPOINTS * 30 * 24 * 60
const extraBlocks = Math.ceil(Math.max(0, runs - CHECKLY.starter.apiRuns) / 10_000)
const checklyExample = Math.round(CHECKLY.starter.detect + extraBlocks * CHECKLY.starter.prepaidPer10k)
const checklyOverage = Math.round(CHECKLY.starter.detect + extraBlocks * CHECKLY.starter.overagePer10k)
const checklyFull = CHECKLY.starter.detect + CHECKLY.starter.communicate + CHECKLY.starter.resolve
const checked = checkedDate(CHECKLY.checkedOn)

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['never meters your checks.', 'includes status pages and AI.', 'watches DNS changes for you.', 'warns before domains expire.']

const AI_ROWS = [
  { feature: `${free.name} / Hobby`, hawkeye: `${count(free.max_ai_analyses)} a month`, them: `${count(CHECKLY.hobby.ai)} a month` },
  { feature: `${pro.name} / Starter`, hawkeye: `${count(pro.max_ai_analyses)} a month`, them: `${count(CHECKLY.starter.ai)} a month` },
  { feature: `${agency.name} / Team`, hawkeye: `${count(agency.max_ai_analyses)} a month`, them: `${count(CHECKLY.team.ai)} a month` },
]

const DEEPER = [
  { icon: CalendarDaysIcon, title: 'Domain expiry warnings', text: `Warnings 30, 14, 7 and 1 days before a domain registration lapses, for ${count(pro.max_domains)} domains on Pro. Checkly doesn’t list this in its plans or docs.` },
  { icon: ArrowsRightLeftIcon, title: 'DNS changes, no values to type', text: 'HawkEye alerts when a record changes and shows before and after. Checkly’s DNS monitors check the values you write into them.' },
  { icon: LockClosedIcon, title: 'SSL expiry on every HTTPS monitor', text: 'Certificate warnings 30, 14, 7 and 1 days ahead come with each website monitor, without using up another monitor.' },
  { icon: GlobeAltIcon, title: 'Set up from your domain', text: 'Enter a domain and HawkEye suggests monitors for the site, its health endpoint, its mail and its DNS records.' },
  { icon: CodeBracketIcon, title: 'Set up from your code', text: 'The Claude Code and Codex plugins find your cron jobs and endpoints and create the monitors you approve.' },
  { icon: BuildingOffice2Icon, title: 'Private locations on Pro', text: `Monitor inside your own network with ${pro.max_private_locations} private location on Pro and ${agency.max_private_locations} on Agency. Checkly offers them on Team.` },
  { icon: ArrowPathIcon, title: 'Re-checks that cost nothing', text: 'By default a failure is checked again 15 seconds later, before anyone is alerted. Checkly counts each retry as a run.' },
]

const CHECKLY_WINS = [
  { icon: ComputerDesktopIcon, title: 'Browser checks', text: 'Checkly runs Playwright scripts in a real browser today. HawkEye’s browser checks are coming soon.' },
  { icon: MapPinIcon, title: 'More locations', text: `${CHECKLY.locations.starter} locations on Starter and ${CHECKLY.locations.team} on Team.` },
  { icon: BoltIcon, title: 'Faster checks', text: 'API checks as often as every 10 seconds on Team.' },
  { icon: CodeBracketIcon, title: 'Monitoring as code', text: 'Checks defined in your repository with Checkly’s CLI and constructs.' },
  { icon: DevicePhoneMobileIcon, title: 'SMS and phone alerts', text: 'Text messages on paid plans, and phone calls on Team.' },
  { icon: RectangleStackIcon, title: 'More free monitors', text: `${CHECKLY.hobby.uptimeMonitors} uptime monitors on Hobby, against ${free.max_monitors} monitors on HawkEye Free.` },
]

const PAID_GROUPS = [
  {
    title: 'Price and size',
    rows: [
      { feature: 'Price a month', hawkeye: `${dollars(pro.monthly_price_cents)}`, them: `$${CHECKLY.starter.detect}, or $${checklyFull} with status pages and AI added` },
      { feature: 'Check runs', hawkeye: 'Not counted', them: `${count(CHECKLY.starter.apiRuns)} API runs, then $${CHECKLY.starter.prepaidPer10k.toFixed(2)} per 10,000 bought ahead, or $${CHECKLY.starter.overagePer10k.toFixed(2)}` },
      { feature: 'Monitors', hawkeye: `${count(pro.max_monitors)}, checked ${every(pro.minimum_check_interval_seconds)}`, them: `${CHECKLY.starter.uptimeMonitors} uptime monitors, ${CHECKLY.starter.uptimeMinutes === 1 ? 'every minute' : `every ${CHECKLY.starter.uptimeMinutes} minutes`}, plus API checks by the run` },
      { feature: 'History', hawkeye: `${pro.history_retention_days} days`, them: `${CHECKLY.rawRetentionDays.starter} days of raw results` },
      { feature: 'Locations', hawkeye: `Up to ${pro.max_regions}`, them: `${CHECKLY.locations.starter}` },
      {
        feature: 'Free plan',
        hawkeye: `${free.max_monitors} monitors ${every(free.minimum_check_interval_seconds)}, ${free.max_ai_analyses} AI analyses, ${free.max_domains} domains`,
        them: `${CHECKLY.hobby.uptimeMonitors} uptime monitors every ${CHECKLY.hobby.uptimeMinutes} minutes, ${count(CHECKLY.hobby.apiRuns)} API runs, ${CHECKLY.hobby.ai} AI analyses`,
      },
    ],
  },
  {
    title: 'What it checks',
    rows: [
      { feature: 'Domain expiry warnings', hawkeye: `${count(pro.max_domains)} domains`, them: 'Not listed' },
      { feature: 'DNS change alerts', hawkeye: 'Any change, no expected value needed', them: 'When a check you wrote fails' },
      { feature: 'Browser checks', hawkeye: 'Coming soon', them: `${count(CHECKLY.starter.browserRuns)} runs a month` },
    ],
  },
  {
    title: 'Alerts and reports',
    rows: [
      { feature: 'AI incident analyses', hawkeye: `${count(pro.max_ai_analyses)} a month, included`, them: `${CHECKLY.starter.ai} a month, in the AI module` },
      { feature: 'Status pages', hawkeye: `${pro.max_status_pages}, included`, them: `In the status page module ($${CHECKLY.starter.communicate})` },
    ],
  },
]

// What the three parts cost: a price each on Checkly, one price for all on HawkEye.
const MODULES = [
  {
    name: 'Checkly Starter',
    us: false,
    lines: [['Monitoring', `$${CHECKLY.starter.detect}`], ['Status pages', `+ $${CHECKLY.starter.communicate}`], ['AI analysis', `+ $${CHECKLY.starter.resolve}`]],
    total: `$${checklyFull}`,
  },
  {
    name: `HawkEye ${pro.name}`,
    us: true,
    lines: [['Monitoring', 'Included'], ['Status pages', 'Included'], ['AI analysis', 'Included']],
    total: dollars(pro.monthly_price_cents),
  },
]

// The short answer under the hero. Each line is backed by a row or a card further down.
const OURS = [
  'One price, however often your checks run',
  'Status pages and AI analysis included',
  'Alerts on any DNS change, with no values to type',
  'Warnings before a domain expires',
]
const THEIRS = [
  'Browser tests written as code, today',
  `${CHECKLY.locations.starter} locations or more`,
  'API checks as often as every 10 seconds',
  'Text messages and phone calls',
]
const JUMP = [
  ['pricing-h', 'Price'],
  ['included-h', 'What’s included'],
  ['ai-h', 'AI analysis'],
  ['deeper-h', 'Deeper checks'],
  ['checkly-wins-h', 'When Checkly fits'],
  ['side-by-side-h', 'Side by side'],
  ['compare-faq-h', 'Questions'],
] as const

export function CompareChecklyPage() {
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
            <h1 id="compare-h1">HawkEye vs Checkly: <span className="gold">monitoring without a meter.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye never meters your checks, includes status pages and AI, watches DNS changes for you and warns before domains expire.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              Checkly is a strong choice for teams that write browser tests as code. If you watch websites, APIs, cron jobs and DNS records, and want to
              know what broke, HawkEye costs less and never counts a check.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <a className="button large" href="#side-by-side-h">See the comparison</a>
            </div>
            <p className="hint">Checkly figures from Checkly’s own pages, checked {checked}</p>
          </div>
        </section>

        <CompareVerdict them="Checkly" ours={OURS} theirs={THEIRS} jump={JUMP} />

        <section className="section" aria-labelledby="pricing-h">
          <p className="eyebrow">Flat pricing</p>
          <h2 id="pricing-h">No meter on your checks.</h2>
          <p className="about-lede">
            Checkly counts every API check run, in every location checked in parallel, retries included. HawkEye gives each plan a number of monitors and checks them as
            often as the plan allows, without counting.
          </p>
          <ComparePrices
            them={{ name: 'Checkly Starter', amount: checklyExample, price: `About $${checklyExample}`, text: (
              <>
                ${CHECKLY.starter.detect} includes {count(CHECKLY.starter.apiRuns)} API check runs. {ENDPOINTS} endpoints checked every minute is{' '}
                {count(runs)} runs a month. Bought ahead, the rest cost ${CHECKLY.starter.prepaidPer10k.toFixed(2)} per 10,000. Otherwise they are billed at $
                {CHECKLY.starter.overagePer10k.toFixed(2)}, about ${checklyOverage} in all. A second location checked in parallel doubles the runs.
              </>
            ) }}
            us={{ name: `HawkEye ${pro.name}`, amount: pro.monthly_price_cents / 100, text: (
              <>
                {count(pro.max_monitors)} monitors checked {every(pro.minimum_check_interval_seconds)}. The same {ENDPOINTS} endpoints use {ENDPOINTS} of them, and
                nothing is counted.
              </>
            ) }}
          />
          <p className="about-note">
            Both checked from one location, for a 30-day month. Checkly’s prices, and how it counts runs, are from its{' '}
            <a href={CHECKLY.sources.pricing}>pricing page</a>.
          </p>
        </section>

        <section className="section" aria-labelledby="included-h">
          <p className="eyebrow">One price</p>
          <h2 id="included-h">Status pages and AI, included.</h2>
          <p className="about-lede">
            Checkly prices monitoring, status pages and AI analysis as separate modules. HawkEye {pro.name} has all three in one price.
          </p>
          <Reveal className="compare-cost">
            {MODULES.map((side) => (
              <div key={side.name} className={side.us ? 'about-panel compare-us' : 'about-panel'} data-reveal>
                <h3>{side.name}</h3>
                <dl className="compare-sum">
                  {side.lines.map(([what, price]) => <div key={what}><dt>{what}</dt><dd>{price}</dd></div>)}
                  <div className="compare-total"><dt>All three</dt><dd>{side.total} a month</dd></div>
                </dl>
              </div>
            ))}
          </Reveal>
          <p className="about-note">Both billed monthly. Checkly’s prices from its <a href={CHECKLY.sources.pricing}>pricing page</a>.</p>
        </section>

        <section className="section" aria-labelledby="ai-h">
          <p className="eyebrow">AI incident analysis</p>
          <h2 id="ai-h">More analyses on every plan.</h2>
          <p className="about-lede">
            When a website, API or multi-step check goes down, HawkEye reads what its check saw and suggests the likely cause, the evidence and the first
            thing to check. It never sends the monitor’s address, credentials or the response, and it stays off until the owner turns it on.
          </p>
          <CompareTable caption="AI incident analyses a month on each plan" head={['HawkEye', 'Checkly']} groups={[{ rows: AI_ROWS }]} />
          <p className="about-note">Checkly’s count is shared with its AI conversations and check repairs.</p>
        </section>

        <section className="section" aria-labelledby="deeper-h">
          <p className="eyebrow">Deeper checks</p>
          <h2 id="deeper-h">More from each monitor.</h2>
          <ComparePoints points={DEEPER} />
        </section>

        <section className="section" aria-labelledby="checkly-wins-h">
          <p className="eyebrow">To be fair</p>
          <h2 id="checkly-wins-h">When Checkly is the better fit.</h2>
          <ComparePoints points={CHECKLY_WINS} plain />
          <p className="about-note">
            Waiting for browser checks? <Link to="/#soon-h">Ask to be told when they launch</Link>.
          </p>
        </section>

        <section className="section" aria-labelledby="side-by-side-h">
          <p className="eyebrow">Side by side</p>
          <h2 id="side-by-side-h">HawkEye {pro.name} and Checkly Starter.</h2>
          <CompareTable caption={`HawkEye ${pro.name} and Checkly Starter compared, billed monthly`} head={[`HawkEye ${pro.name}`, 'Checkly Starter']} groups={PAID_GROUPS} />
          <p className="about-note">
            Billed monthly. Checkly figures from its <a href={CHECKLY.sources.pricing}>pricing page</a> and <a href={CHECKLY.sources.dns}>DNS monitor guide</a>, checked {checked}. Prices and limits change, so check theirs before you decide.
          </p>
        </section>

        <CompareFaq id="compare-faq-h" title="Questions about HawkEye and Checkly" faq={CHECKLY_FAQ} />

        <CompareFinal id="compare-final-h" />
      </main>

      <SiteFooter />
    </div>
  )
}
