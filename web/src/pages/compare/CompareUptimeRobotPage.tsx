import { ArrowUpTrayIcon, BoltIcon, CalendarDaysIcon, ClockIcon, CodeBracketIcon, DevicePhoneMobileIcon, GlobeAltIcon, QueueListIcon, RectangleStackIcon, SparklesIcon, TrophyIcon, WindowIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { brand } from '../../brand'
import { Reveal } from '../../components/Reveal'
import { SiteFooter } from '../../components/SiteFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { UPTIMEROBOT, UPTIMEROBOT_FAQ } from '../../seo'
import { checkedDate, count, dollars, every, plan, useCta, useHeroMotion } from './compare'
import { CompareFaq, CompareFinal, ComparePoints, ComparePrices, CompareTable, CompareVerdict } from './CompareParts'

// HawkEye vs UptimeRobot (/compare/uptimerobot). UptimeRobot gives far more free monitors, so this page compares what each monitor does and what
// 50 monitors cost, and says plainly where UptimeRobot is the better choice. Every UptimeRobot figure is linked and dated (UPTIMEROBOT in seo.ts).
// What its Free plan leaves out is stated only as its own pages state it. Heartbeat and API monitoring are stated on its plan list (pricing.md) and
// were seen locked in a Free account on 2026-11-28, as were maintenance windows (not on HawkEye Free either, so not in the free table) (the API upsell reads "Validate API responses with JSON assertions", so its paid plans check
// JSON too). HawkEye's figures come from plans.json. Never claim UptimeRobot lacks DNS change alerts: its DNS page has them.

const free = plan('free')
const pro = plan('pro')
const agency = plan('agency')
const checked = checkedDate(UPTIMEROBOT.checkedOn)

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['checks cron jobs on the free plan.', 'watches DNS and domains on Free.', 'alerts webhooks on every plan.', 'suggests what broke.']

// What each free plan checks. UptimeRobot's column says only what its own pages say.
const FREE_ROWS = [
  { feature: 'Monitors', hawkeye: `${free.max_monitors}, ${every(free.minimum_check_interval_seconds)}`, them: `${UPTIMEROBOT.free.monitors}, every ${UPTIMEROBOT.free.minutes} minutes` },
  { feature: 'Cron job (heartbeat) monitoring', hawkeye: 'Included', them: 'Paid plans' },
  { feature: 'API checks with headers and JSON checks', hawkeye: 'Included', them: 'Paid plans' },
  { feature: 'DNS monitoring', hawkeye: 'Included', them: 'Paid plans' },
  { feature: 'SSL certificate expiry', hawkeye: 'Included', them: 'Paid plans' },
  { feature: 'Domain expiry', hawkeye: `${count(free.max_domains)} domains`, them: 'Paid plans' },
  { feature: 'AI incident analysis', hawkeye: `${count(free.max_ai_analyses)} a month`, them: 'Not listed' },
  { feature: 'Slack, Teams and Telegram alerts', hawkeye: 'Included', them: 'Paid plans' },
  { feature: 'Webhooks and PagerDuty', hawkeye: 'Included', them: `From Team ($${UPTIMEROBOT.team.price})` },
  { feature: 'Status pages', hawkeye: `${free.max_status_pages}`, them: `${UPTIMEROBOT.free.statusPages}` },
  { feature: 'Reset a monitor’s stats', hawkeye: 'Can be undone', them: 'Can’t be undone' },
  { feature: 'Commercial use', hawkeye: 'Allowed', them: 'Allowed' },
]

const MORE = [
  { icon: SparklesIcon, title: 'AI incident analysis', text: `When a site or API goes down, HawkEye suggests the likely cause and the first thing to check. ${count(pro.max_ai_analyses)} a month on Pro. UptimeRobot’s plans list nothing like it.` },
  { icon: QueueListIcon, title: 'Multi-step API checks', text: 'Sign in, pass the token to the next request and check the answer, with an alert that names the failing step. Not on UptimeRobot’s plan list.' },
  { icon: ClockIcon, title: 'Where the time goes', text: 'Each check is split into DNS lookup, connecting, TLS and server wait, so a slowdown points to its cause.' },
  { icon: GlobeAltIcon, title: 'Set up from your domain', text: 'Enter a domain and HawkEye suggests monitors for the site, its health endpoint, its mail and its DNS records.' },
  { icon: CodeBracketIcon, title: 'Set up from your code', text: 'The Claude Code and Codex plugins find your cron jobs and endpoints and create the monitors you approve.' },
  { icon: ArrowUpTrayIcon, title: 'Import your API', text: 'Turn an OpenAPI or Postman file into a check per endpoint, or paste a cURL command.' },
]

const UPTIMEROBOT_WINS = [
  { icon: RectangleStackIcon, title: 'More free monitors', text: `${UPTIMEROBOT.free.monitors} on UptimeRobot Free, against ${free.max_monitors} on HawkEye Free. For many simple checks at no cost, it gives you more.` },
  { icon: WindowIcon, title: 'Status pages on your own domain', text: `Included from UptimeRobot Solo. On HawkEye, status pages on your own domain come with ${agency.name}.` },
  { icon: CalendarDaysIcon, title: 'Longer history', text: `${UPTIMEROBOT.solo.retentionMonths} months on Solo and ${UPTIMEROBOT.team.retentionMonths} on Team, against ${pro.history_retention_days} days on HawkEye ${pro.name}.` },
  { icon: DevicePhoneMobileIcon, title: 'SMS and voice alerts', text: 'Text messages and phone calls, with credits included on paid plans. HawkEye has neither.' },
  { icon: BoltIcon, title: 'Faster checks', text: `As often as every ${UPTIMEROBOT.scale.seconds} seconds on Scale. HawkEye’s fastest is ${every(agency.minimum_check_interval_seconds)}, on ${agency.name}.` },
  { icon: TrophyIcon, title: 'A long track record', text: 'UptimeRobot has been around for years and is used by a great many sites.' },
]

const PAID_GROUPS = [
  {
    title: 'Price and size',
    rows: [
      { feature: 'Price a month', hawkeye: dollars(pro.monthly_price_cents), them: `$${UPTIMEROBOT.solo.price50}` },
      { feature: 'Monitors', hawkeye: `${count(pro.max_monitors)}, ${every(pro.minimum_check_interval_seconds)}`, them: `50, ${UPTIMEROBOT.solo.minutes === 1 ? 'every minute' : `every ${UPTIMEROBOT.solo.minutes} minutes`}` },
      { feature: 'History', hawkeye: `${pro.history_retention_days} days`, them: `${UPTIMEROBOT.solo.retentionMonths} months` },
      { feature: 'Locations', hawkeye: `Up to ${pro.max_regions}`, them: `${UPTIMEROBOT.solo.regions} regions` },
    ],
  },
  {
    title: 'What it checks',
    rows: [
      { feature: 'Cron, DNS, SSL and domain expiry', hawkeye: 'Included', them: 'Included' },
      { feature: 'API checks with JSON checks', hawkeye: 'Included', them: 'Included' },
      { feature: 'Multi-step API checks', hawkeye: `${count(pro.max_workflows)}`, them: 'Not listed' },
    ],
  },
  {
    title: 'Alerts and reports',
    rows: [
      { feature: 'Slack, Teams and Telegram alerts', hawkeye: 'Included', them: 'Included' },
      { feature: 'Webhooks and PagerDuty', hawkeye: 'Included', them: `From Team ($${UPTIMEROBOT.team.price})` },
      { feature: 'SMS and voice alerts', hawkeye: 'Not offered', them: 'With credits' },
      { feature: 'AI incident analyses', hawkeye: `${count(pro.max_ai_analyses)} a month`, them: 'Not listed' },
      { feature: 'Status pages', hawkeye: `${pro.max_status_pages}`, them: `${UPTIMEROBOT.solo.statusPages}, on your own domain` },
      { feature: 'Maintenance windows', hawkeye: pro.maintenance_enabled ? 'Included' : 'Not included', them: 'Included' },
    ],
  },
]

// The short answer under the hero. Each line is backed by a row or a card further down.
const OURS = [
  'Cron jobs, APIs, DNS and domain expiry, watched on the free plan',
  'Webhooks and PagerDuty on every plan',
  `${count(pro.max_monitors)} monitors for ${dollars(pro.monthly_price_cents)} a month, against $${UPTIMEROBOT.solo.price50}`,
  'A likely cause suggested when something breaks',
]
const THEIRS = [
  `${UPTIMEROBOT.free.monitors} simple monitors at no cost`,
  'SMS and voice alerts',
  'Status pages on your own domain from the first paid plan',
  `${UPTIMEROBOT.solo.retentionMonths} months of history or more`,
]
const JUMP = [
  ['free-h', 'Free plans'],
  ['pricing-h', 'Price'],
  ['more-h', 'What HawkEye adds'],
  ['uptimerobot-wins-h', 'When UptimeRobot fits'],
  ['side-by-side-h', 'Side by side'],
  ['switch-h', 'Moving over'],
  ['compare-faq-h', 'Questions'],
] as const

export function CompareUptimeRobotPage() {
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
            <h1 id="compare-h1">HawkEye vs UptimeRobot: <span className="gold">more from every monitor.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye checks cron jobs on the free plan, watches DNS and domains on Free, alerts webhooks on every plan and suggests what broke.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              UptimeRobot gives you more monitors for free. HawkEye checks more with each one: cron jobs, APIs, DNS records, certificates and domain
              expiry on every plan, with alerts wherever your team works.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <a className="button large" href="#side-by-side-h">See the comparison</a>
            </div>
            <p className="hint">UptimeRobot figures from UptimeRobot’s own pages, checked {checked}</p>
          </div>
        </section>

        <CompareVerdict them="UptimeRobot" ours={OURS} theirs={THEIRS} jump={JUMP} />

        <section className="section" aria-labelledby="free-h">
          <p className="eyebrow">The free plans</p>
          <h2 id="free-h">{UPTIMEROBOT.free.monitors} simple monitors, or {free.max_monitors} that check everything.</h2>
          <p className="about-lede">
            UptimeRobot Free covers website, keyword, ping and port checks. HawkEye Free covers every kind of monitor it has, and alerts every channel
            it supports.
          </p>
          <CompareTable caption="What HawkEye Free and UptimeRobot Free include" head={['HawkEye Free', 'UptimeRobot Free']} groups={[{ rows: FREE_ROWS }]} />
          <p className="about-note">
            UptimeRobot’s Free plan from its <a href={UPTIMEROBOT.sources.pricing}>pricing page</a>, its <a href={UPTIMEROBOT.sources.plans}>plan list</a>,
            and its <a href={UPTIMEROBOT.sources.dns}>DNS</a> and <a href={UPTIMEROBOT.sources.domain}>domain expiry</a> pages.
          </p>
        </section>

        <section className="section" aria-labelledby="pricing-h">
          <p className="eyebrow">Fifty monitors</p>
          <h2 id="pricing-h">The same 50 monitors, for less.</h2>
          <ComparePrices
            them={{ name: 'UptimeRobot Solo', amount: UPTIMEROBOT.solo.price50, text: (
              <>
                50 monitors checked every minute. Webhooks and PagerDuty need Team, at ${UPTIMEROBOT.team.price} a month for {count(UPTIMEROBOT.team.monitors)} monitors.
              </>
            ) }}
            us={{ name: `HawkEye ${pro.name}`, amount: pro.monthly_price_cents / 100, text: (
              <>
                {count(pro.max_monitors)} monitors checked {every(pro.minimum_check_interval_seconds)}, with webhooks, PagerDuty and {count(pro.max_ai_analyses)} AI
                incident analyses a month included.
              </>
            ) }}
          />
          <p className="about-note">Both billed monthly. UptimeRobot’s prices from its <a href={UPTIMEROBOT.sources.pricing}>pricing page</a>.</p>
        </section>

        <section className="section" aria-labelledby="more-h">
          <p className="eyebrow">More than up or down</p>
          <h2 id="more-h">What HawkEye adds.</h2>
          <ComparePoints points={MORE} />
        </section>

        <section className="section" aria-labelledby="uptimerobot-wins-h">
          <p className="eyebrow">To be fair</p>
          <h2 id="uptimerobot-wins-h">When UptimeRobot is the better fit.</h2>
          <ComparePoints points={UPTIMEROBOT_WINS} plain />
        </section>

        <section className="section" aria-labelledby="side-by-side-h">
          <p className="eyebrow">Side by side</p>
          <h2 id="side-by-side-h">HawkEye {pro.name} and UptimeRobot Solo.</h2>
          <CompareTable caption={`HawkEye ${pro.name} and UptimeRobot Solo with 50 monitors compared, billed monthly`} head={[`HawkEye ${pro.name}`, 'UptimeRobot Solo (50 monitors)']} groups={PAID_GROUPS} />
          <p className="about-note">
            Billed monthly. UptimeRobot figures from its <a href={UPTIMEROBOT.sources.pricing}>pricing page</a> and <a href={UPTIMEROBOT.sources.plans}>plan list</a>,
            checked {checked}. Prices and limits change, so check theirs before you decide.
          </p>
        </section>

        <section className="section" aria-labelledby="switch-h">
          <p className="eyebrow">Moving over</p>
          <h2 id="switch-h">Switch in a few minutes.</h2>
          <Reveal as="ol" className="tool-steps">
            <li data-reveal><h3>Paste an API key</h3><p>A read-only UptimeRobot key is enough.</p></li>
            <li data-reveal><h3>See what moves</h3><p>Your monitors, alert contacts, maintenance windows and status pages.</p></li>
            <li data-reveal><h3>Answer a few questions</h3><p>Nothing is created until you have.</p></li>
          </Reveal>
          <p>
            Or ask Claude: it gives you the page, then goes through the questions with you.{' '}
            <Link to="/docs/move-from-uptimerobot">How moving from UptimeRobot works</Link>
          </p>
        </section>

        <CompareFaq id="compare-faq-h" title="Questions about HawkEye and UptimeRobot" faq={UPTIMEROBOT_FAQ} />
        <CompareFinal id="compare-final-h" />
      </main>

      <SiteFooter />
    </div>
  )
}
