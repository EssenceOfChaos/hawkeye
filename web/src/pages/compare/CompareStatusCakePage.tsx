import { ArrowsRightLeftIcon, BoltIcon, CodeBracketIcon, DevicePhoneMobileIcon, KeyIcon, MapPinIcon, QueueListIcon, RectangleStackIcon, ServerStackIcon, SparklesIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { brand } from '../../brand'
import { SiteFooter } from '../../components/SiteFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { STATUSCAKE, STATUSCAKE_FAQ } from '../../seo'
import { checkedDate, count, dollars, every, plan, useCta, useHeroMotion } from './compare'
import { CompareFaq, CompareFinal, ComparePoints, ComparePrices, CompareTable, CompareVerdict } from './CompareParts'

// HawkEye vs StatusCake (/compare/statuscake). StatusCake gives more monitors on its paid plans and has page speed and server monitoring, which
// HawkEye doesn't; this page compares what's included for the price (status pages, AI analysis), how deep API checks go, and the free plans, and
// says plainly where StatusCake is the better choice. Every StatusCake figure is linked and dated (STATUSCAKE in seo.ts), from its pricing page's
// full comparison table, its status page pricing, its API docs and its terms. HawkEye's figures come from plans.json.

const free = plan('free')
const pro = plan('pro')
const checked = checkedDate(STATUSCAKE.checkedOn)
const withPage = (STATUSCAKE.superior.price + STATUSCAKE.pages.bronze).toFixed(2)

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['includes status pages.', 'suggests what broke.', 'checks the JSON your API returns.', 'has a free plan for work.']

const FREE_ROWS = [
  { feature: 'Monitors', hawkeye: `${free.max_monitors}, ${every(free.minimum_check_interval_seconds)}`, them: `${STATUSCAKE.free.monitors}, every ${STATUSCAKE.free.minutes} minutes` },
  { feature: 'Monitor types', hawkeye: 'Websites, APIs, cron jobs and DNS records', them: 'Websites (HTTP and HTTPS)' },
  { feature: 'SSL and domain expiry', hawkeye: `With every HTTPS monitor, and ${count(free.max_domains)} domains`, them: 'Not listed on Free' },
  { feature: 'AI incident analysis', hawkeye: `${count(free.max_ai_analyses)} a month`, them: 'Not listed' },
  { feature: 'Status pages', hawkeye: `${free.max_status_pages}`, them: `Separate product, from $${STATUSCAKE.pages.bronze} a month` },
  { feature: 'Alert emails', hawkeye: 'Any number of addresses', them: `${STATUSCAKE.free.alertEmails} email address` },
  { feature: 'Use', hawkeye: 'Personal or business', them: 'Personal use' },
]

const DEEPER = [
  { icon: ArrowsRightLeftIcon, title: 'Any request method', text: 'GET, POST, PUT, PATCH, DELETE and more, with any headers and body. StatusCake’s API docs list GET and HEAD, or POST when a body is set.' },
  { icon: CodeBracketIcon, title: 'Checks on the JSON', text: 'Check that a field equals, contains or exceeds a value, such as queue_size at most 500. StatusCake’s docs list matching text in the response.' },
  { icon: KeyIcon, title: 'Bearer and API-key auth', text: 'Bearer tokens, API keys in a header, or Basic auth, kept encrypted. StatusCake’s docs list Basic auth.' },
  { icon: QueueListIcon, title: 'Multi-step API checks', text: `Sign in, pass the token to the next request and check the answer. ${count(pro.max_workflows)} on Pro.` },
  { icon: SparklesIcon, title: 'AI incident analysis', text: `When a site or API goes down, HawkEye suggests the likely cause and the first thing to check. ${count(pro.max_ai_analyses)} a month on Pro.` },
  { icon: BoltIcon, title: 'Set up in seconds', text: 'Enter a domain and HawkEye suggests monitors, or import an OpenAPI or Postman file and get a check per endpoint.' },
]

const STATUSCAKE_WINS = [
  { icon: RectangleStackIcon, title: 'More monitors', text: `${STATUSCAKE.superior.monitors} uptime monitors on Superior, against ${pro.max_monitors} on HawkEye ${pro.name}, plus separate SSL and domain monitors.` },
  { icon: BoltIcon, title: 'Page speed monitoring', text: `${STATUSCAKE.superior.pageSpeed} page speed monitors on Superior. HawkEye times each check but doesn’t test page speed.` },
  { icon: ServerStackIcon, title: 'Server monitoring', text: 'CPU, memory and disk alerts from inside your servers. HawkEye watches only from outside.' },
  { icon: MapPinIcon, title: 'More locations', text: `${STATUSCAKE.locations} locations in ${STATUSCAKE.countries} countries, and paid plans choose where tests run from.` },
  { icon: DevicePhoneMobileIcon, title: 'SMS alerts', text: `${STATUSCAKE.superior.sms} text messages a month on Superior. HawkEye doesn’t send SMS.` },
]

const PAID_GROUPS = [
  {
    title: 'Price and size',
    rows: [
      { feature: 'Price a month', hawkeye: dollars(pro.monthly_price_cents), them: `$${STATUSCAKE.superior.price}, or $${withPage} with a status page` },
      { feature: 'Uptime monitors', hawkeye: `${count(pro.max_monitors)}, ${every(pro.minimum_check_interval_seconds)}`, them: `${STATUSCAKE.superior.monitors}, every minute` },
      { feature: 'Team members', hawkeye: `${pro.max_team_members}`, them: `${STATUSCAKE.superior.team}` },
    ],
  },
  {
    title: 'What it checks',
    rows: [
      { feature: 'API checks', hawkeye: 'Any method, JSON checks, bearer or API-key auth', them: 'GET, HEAD or POST, text match, Basic auth' },
      { feature: 'Multi-step API checks', hawkeye: `${count(pro.max_workflows)}`, them: 'Not listed' },
      { feature: 'Cron job monitoring', hawkeye: 'Included', them: 'Included (push tests)' },
      { feature: 'Domain expiry', hawkeye: `${count(pro.max_domains)} domains`, them: `${STATUSCAKE.superior.domains} domain monitors` },
      { feature: 'SSL expiry', hawkeye: 'With every HTTPS monitor', them: `${STATUSCAKE.superior.ssl} SSL monitors` },
      { feature: 'Page speed and server monitoring', hawkeye: 'Not offered', them: `${STATUSCAKE.superior.pageSpeed} page speed, ${STATUSCAKE.superior.servers} servers` },
    ],
  },
  {
    title: 'Alerts and reports',
    rows: [
      { feature: 'Status pages', hawkeye: `${pro.max_status_pages}, included`, them: `Separate product, from $${STATUSCAKE.pages.bronze}` },
      { feature: 'AI incident analyses', hawkeye: `${count(pro.max_ai_analyses)} a month`, them: 'Not listed' },
      { feature: 'SMS alerts', hawkeye: 'Not offered', them: `${STATUSCAKE.superior.sms} a month` },
    ],
  },
]

// The short answer under the hero. Each line is backed by a row or a card further down.
const OURS = [
  'Status pages and AI analysis in one price',
  'JSON checks and multi-step API checks',
  'A free plan you can use for work',
  'Every kind of monitor on the free plan',
]
const THEIRS = [
  `${STATUSCAKE.superior.monitors} uptime monitors on one plan`,
  'Page speed monitoring',
  'CPU, memory and disk alerts from your servers',
  'SMS alerts',
]
const JUMP = [
  ['pricing-h', 'Price'],
  ['free-h', 'Free plans'],
  ['deeper-h', 'API checks'],
  ['statuscake-wins-h', 'When StatusCake fits'],
  ['side-by-side-h', 'Side by side'],
  ['compare-faq-h', 'Questions'],
] as const

export function CompareStatusCakePage() {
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
            <h1 id="compare-h1">HawkEye vs StatusCake: <span className="gold">status pages and AI, included.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye includes status pages, suggests what broke, checks the JSON your API returns and has a free plan for work.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              StatusCake gives you more monitors, plus page speed and server monitoring. HawkEye includes status pages and AI incident analysis in one
              lower price, checks your APIs more deeply, and has a free plan you can use for work.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <a className="button large" href="#side-by-side-h">See the comparison</a>
            </div>
            <p className="hint">StatusCake figures from StatusCake’s own pages, checked {checked}</p>
          </div>
        </section>

        <CompareVerdict them="StatusCake" ours={OURS} theirs={THEIRS} jump={JUMP} />

        <section className="section" aria-labelledby="pricing-h">
          <p className="eyebrow">One price</p>
          <h2 id="pricing-h">Status pages, included.</h2>
          <ComparePrices
            them={{ name: 'StatusCake Superior', amount: Number(withPage), text: (
              <>
                ${STATUSCAKE.superior.price} for monitoring, plus ${STATUSCAKE.pages.bronze} for StatusCake Pages, its separate status page product. No AI incident analysis.
              </>
            ) }}
            us={{ name: `HawkEye ${pro.name}`, amount: pro.monthly_price_cents / 100, text: (
              <>
                {count(pro.max_monitors)} monitors, {pro.max_status_pages} status pages and {count(pro.max_ai_analyses)} AI incident analyses a month, all included.
              </>
            ) }}
          />
          <p className="about-note">
            Both billed monthly. StatusCake’s prices from its <a href={STATUSCAKE.sources.pricing}>pricing page</a> and{' '}
            <a href={STATUSCAKE.sources.statusPages}>status page pricing</a>. StatusCake Superior does include more monitors: {STATUSCAKE.superior.monitors} against {pro.max_monitors}.
          </p>
        </section>

        <section className="section" aria-labelledby="free-h">
          <p className="eyebrow">The free plans</p>
          <h2 id="free-h">A free plan you can use for work.</h2>
          <p className="about-lede">
            StatusCake’s terms say its Free Account is for your own personal use. HawkEye Free is a real plan for any use, with every kind of monitor.
          </p>
          <CompareTable caption="What HawkEye Free and StatusCake Free include" head={['HawkEye Free', 'StatusCake Free']} groups={[{ rows: FREE_ROWS }]} />
          <p className="about-note">
            StatusCake Free from the full comparison table on its <a href={STATUSCAKE.sources.pricing}>pricing page</a> and its{' '}
            <a href={STATUSCAKE.sources.terms}>terms</a> (clause 4.5).
          </p>
        </section>

        <section className="section" aria-labelledby="deeper-h">
          <p className="eyebrow">API monitoring</p>
          <h2 id="deeper-h">Deeper checks for your APIs.</h2>
          <ComparePoints points={DEEPER} />
          <p className="about-note">StatusCake’s check options from its <a href={STATUSCAKE.sources.api}>API documentation</a>.</p>
        </section>

        <section className="section" aria-labelledby="statuscake-wins-h">
          <p className="eyebrow">To be fair</p>
          <h2 id="statuscake-wins-h">When StatusCake is the better fit.</h2>
          <ComparePoints points={STATUSCAKE_WINS} plain />
        </section>

        <section className="section" aria-labelledby="side-by-side-h">
          <p className="eyebrow">Side by side</p>
          <h2 id="side-by-side-h">HawkEye {pro.name} and StatusCake Superior.</h2>
          <CompareTable caption={`HawkEye ${pro.name} and StatusCake Superior compared, billed monthly`} head={[`HawkEye ${pro.name}`, 'StatusCake Superior']} groups={PAID_GROUPS} />
          <p className="about-note">
            Billed monthly. StatusCake figures from its <a href={STATUSCAKE.sources.pricing}>pricing page</a>,{' '}
            <a href={STATUSCAKE.sources.statusPages}>status page pricing</a>, <a href={STATUSCAKE.sources.api}>API documentation</a> and{' '}
            <a href={STATUSCAKE.sources.locations}>locations</a>, checked {checked}. Prices and limits change, so check theirs before you decide.
          </p>
        </section>

        <CompareFaq id="compare-faq-h" title="Questions about HawkEye and StatusCake" faq={STATUSCAKE_FAQ} />
        <CompareFinal id="compare-final-h" />
      </main>

      <SiteFooter />
    </div>
  )
}
