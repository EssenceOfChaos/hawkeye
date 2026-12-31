// What each page says about itself to browsers and search engines. This is the single source for three things:
//   * the title, description and robots tags the app sets when you navigate (usePageMeta),
//   * the per-page HTML written at build time (build/prerender-plugin.ts), so crawlers and link previews see them without running JavaScript,
//   * the generated sitemap.xml (every page with index: true).
// A path with a ":" is a pattern (one page, many addresses): it is titled in the browser but not prerendered or listed in the sitemap.
// KEEP IN STEP WITH THE ROUTES IN src/App.tsx (src/seo.test.ts checks this). The build reads this file directly, so it imports only blogPosts.ts,
// which imports nothing.

import { BLOG_POSTS } from './blogPosts.ts'

export const SITE_URL = 'https://hawkeye.observer'
export const SITE_NAME = 'HawkEye'

export interface PageMeta {
  path: string
  /** Under about 60 characters, or search results cut it off. */
  title: string
  /** Under about 160 characters. */
  description: string
  /** true: listed in the sitemap and open to search engines. false: the page asks not to be indexed. */
  index: boolean
  /** The staff page: never prerendered, so the web server answers it with HTTP 404 like any unknown address (docs/plan-admin-and-ai-feedback.md). */
  staffOnly?: boolean
  /** Link-preview image (1200x630, made by scripts/prepare_share_images.py): a path under /share. Defaults to DEFAULT_SHARE_IMAGE. */
  image?: string
  /** Structured data (schema.org) written into the prerendered page. Only state facts the page itself shows. */
  jsonLd?: Record<string, unknown>
  /** A blog post's date (YYYY-MM-DD): link previews are told the page is an article. */
  published?: string
  /** A blog post's tags, for link previews. */
  tags?: readonly string[]
}

/** The preview image for a page that has none of its own. */
export const DEFAULT_SHARE_IMAGE = '/share/home.jpg'
export const SHARE_IMAGE_ALT = 'HawkEye website monitoring dashboard on a glowing globe'

export const HOME_TITLE = 'HawkEye — Website Uptime Monitoring & Alerts'
export const HOME_DESCRIPTION =
  'Website and API uptime monitoring: alerts by email, chat apps, PagerDuty or webhook, SSL and domain expiry warnings, and status pages. Free plan, not a trial.'

/** A free tool page. With a name it also carries WebApplication structured data (a free, browser-based tool). */
function tool(path: string, title: string, description: string, name?: string): PageMeta {
  const page: PageMeta = { path, title, description, index: true, image: `/share/${path === '/tools' ? 'tools' : path.split('/').pop()}.jpg` }
  if (name) {
    page.jsonLd = {
      '@context': 'https://schema.org',
      '@type': 'WebApplication',
      name,
      url: `${SITE_URL}${path}`,
      applicationCategory: 'BusinessApplication',
      operatingSystem: 'Any',
      offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
      publisher: { '@type': 'Organization', name: SITE_NAME, url: SITE_URL },
    }
  }
  return page
}

/**
 * What each plan costs a month, in US cents, as the pricing cards on the home page show it. The plans table sets the real prices (migrations):
 * web/src/plans.json mirrors it (internal/plans checks that), and src/seo.test.ts checks this list against that file.
 */
export const PLAN_PRICES: readonly { code: string; name: string; monthlyCents: number }[] = [
  { code: 'free', name: 'Free', monthlyCents: 0 },
  { code: 'pro', name: 'Pro', monthlyCents: 1900 },
  { code: 'agency', name: 'Agency', monthlyCents: 5900 },
]

/** HawkEye's own profiles elsewhere, as the site footer links to them (src/seo.test.ts checks they match). */
export const SOCIAL_PROFILES: readonly string[] = [
  'https://x.com/HawkEyeOnX',
  'https://bsky.app/profile/hawkeye-observer.bsky.social',
  'https://www.facebook.com/people/HawkEye/61595561066921/',
  'https://www.linkedin.com/company/hawkeye-observer/',
  'https://t.me/hawkeye_community',
]

/** HawkEye's handle on X, from its profile above: link previews credit the page to it (twitter:site). */
export const X_HANDLE = `@${SOCIAL_PROFILES.find((p) => p.startsWith('https://x.com/'))!.slice('https://x.com/'.length)}`

const ORGANIZATION_ID = `${SITE_URL}/#organization`

/** A plan's monthly price as schema.org states it: an offer whose price is per month. */
function planOffer(plan: (typeof PLAN_PRICES)[number]) {
  const price = (plan.monthlyCents / 100).toFixed(2)
  return {
    '@type': 'Offer',
    name: plan.name,
    price,
    priceCurrency: 'USD',
    priceSpecification: { '@type': 'UnitPriceSpecification', price, priceCurrency: 'USD', referenceQuantity: { '@type': 'QuantitativeValue', value: 1, unitCode: 'MON' } },
  }
}

/**
 * The questions on the pricing page (/pricing), which its structured data repeats. The billing answers follow the Terms (sections 6 and 7) and the
 * Stripe portal's settings (docs/billing.md): keep them in step.
 */
export const PRICING_FAQ: readonly { q: string; a: string }[] = [
  {
    q: 'How much does website monitoring cost?',
    a: `With HawkEye, nothing for up to 5 monitors. ${PLAN_PRICES.filter((p) => p.monthlyCents > 0).map((p) => `${p.name} is $${p.monthlyCents / 100} a month`).join(' and ')}, or two months less if you pay for a year at once. Each plan is one flat price, with no fees per check, per alert or per user.`,
  },
  {
    q: 'Is the free plan really free?',
    a: 'Yes. It isn’t a trial, it has no end date, and it doesn’t ask for a credit card. You can use it for business as well as personal sites.',
  },
  {
    q: 'What counts as a monitor?',
    a: 'One website, API address, cron job, DNS record, TCP port or multi-step API check. Checking it more often or from more regions doesn’t use up more monitors, and SSL certificate warnings come with each HTTPS website.',
  },
  {
    q: 'What happens when I reach my plan’s limit?',
    a: 'Your monitors keep running, and you’re asked to upgrade before adding more. HawkEye never moves you to a dearer plan or charges you extra on its own.',
  },
  {
    q: 'Can I change plans later?',
    a: 'Yes. An upgrade starts at once, with the unused time on your old plan counted toward it. A move to a smaller plan, or from yearly to monthly billing, takes effect at the end of the time you’ve paid for.',
  },
  {
    q: 'Can I get a refund?',
    a: 'If you’re new to a yearly plan, yes: ask within 14 days of buying it for a full refund. Monthly payments are generally not refunded, but you can cancel any time and keep the plan until the month ends.',
  },
  {
    q: 'Do I pay extra for status pages or alerts?',
    a: 'No. Every plan includes at least one status page, and every alert channel: email, Slack, Microsoft Teams, Discord, Telegram, ntfy, PagerDuty and webhooks. SMS is not available yet.',
  },
  {
    q: 'What if I need more than the Agency plan?',
    // The owner announced Enterprise before it is built (2026-12-31). Update this with docs/plan-fifteen-second-checks.md when its limits are settled.
    a: 'We’re creating an Enterprise plan for that. We’re planning 1,000 monitors, 15-second checks, 2 years of history, 5,000 AI root cause analyses a month, 15 private locations and checks from 8 or more regions. It isn’t on sale yet, and the details may change before its official release. Until then, Agency is our largest plan. Tell us what you need through the contact page.',
  },
]

/**
 * The questions on the cron job monitoring page (/cron-job-monitoring). The page shows them and its structured data repeats them, so both read from here.
 * Only state what works today: keep in step with /docs/cron-job-monitoring and /docs/claude#setup.
 */
export const CRON_FAQ: readonly { q: string; a: string }[] = [
  {
    q: 'What is a heartbeat monitor?',
    a: 'A monitor that waits for your job to check in. Each time the job finishes, it requests a private ping address. If no ping arrives in time, or the job reports a failure, HawkEye opens an incident and alerts you.',
  },
  {
    q: 'Is cron job monitoring free?',
    a: 'Yes. Heartbeat monitors are on every plan, including Free, and count toward your plan’s monitor limit like any other monitor. On every plan a job can run as often as every minute, every so often or on a cron schedule in its time zone.',
  },
  {
    q: 'How do I check if a cron job is running?',
    a: 'On the server, look for its runs in the system log: journalctl -u cron on Debian and Ubuntu, journalctl -u crond on Red Hat and Fedora. The log shows that cron started the command, not that the command worked. A heartbeat monitor covers both: it expects a ping when the job finishes, and alerts you when none comes.',
  },
  {
    q: 'Can HawkEye follow my cron schedule?',
    a: 'Yes. Give a heartbeat the job’s cron expression, the same five fields as your crontab or Kubernetes CronJob, and the time zone its scheduler uses. HawkEye expects each run at its time, so a weekday job is never late on a Saturday, and it follows daylight saving. Ping /start as the job begins and HawkEye also times each run and alerts you when one doesn’t finish.',
  },
  {
    q: 'Does HawkEye see my code when Claude sets up monitoring?',
    a: 'No. Claude reads your repository on your machine, and HawkEye receives only the monitors you approve. Ping addresses are kept in environment variables or CI secrets, never written into your code.',
  },
  {
    q: 'Which plans can set up monitoring with Claude Code?',
    a: 'Every plan. The plugin needs a read and write API key, and those can add monitors on every plan, including Free. The same plugin is available for Codex.',
  },
  {
    q: 'What if HawkEye itself can’t be reached when my job pings?',
    a: 'Your job is never blamed for it. After any interruption on HawkEye’s side, every heartbeat gets until its next run, plus its grace time, to ping again before a run can be called missed.',
  },
]

/** The Elixir page's questions. Keep the answers in step with the hawk_eye package's README. */
export const ELIXIR_FAQ: readonly { q: string; a: string }[] = [
  {
    q: 'Do I have to change my Oban workers?',
    a: 'No. The package listens to the telemetry events Oban already sends. You map each worker to its ping address in your config, and the workers stay as they are.',
  },
  {
    q: 'How is this different from Oban Web?',
    a: 'Oban Web shows your queues and jobs from inside your application. hawk_eye reports to a service outside it, so you are alerted even when the whole application, or the server it runs on, is down. They work well together.',
  },
  {
    q: 'What does the package send to HawkEye?',
    a: 'The worker’s name, the attempt number, how long the job took and, when it fails for good, the error message. Job arguments are never sent. Set include_error: false to leave the error message out too.',
  },
  {
    q: 'Which workers should I monitor?',
    a: 'The ones that run on a schedule, such as nightly reports, hourly syncs and cleanup jobs. For a busy queue, schedule a small job that checks the queue and monitor that one: HawkEye accepts about one ping a second for each monitor.',
  },
  {
    q: 'Can HawkEye monitor my Phoenix app too?',
    a: 'Yes. Add a website or API monitor for your app’s home page or health endpoint. HawkEye checks it from outside, and warns you before its SSL certificate or domain expires.',
  },
  {
    q: 'Is Oban job monitoring free?',
    a: 'Yes. The package is open source under the MIT license, and heartbeat monitors are on every HawkEye plan. The free plan has 5 monitors, and each worker you map to its own ping address uses one.',
  },
]

/**
 * Checkly's plans as its own pages state them, for /compare/checkly. Prices are US dollars a month, billed monthly. The import's price comparison
 * uses them too: change them here and in internal/imports/checkly/prices.go, which writes checklyPrices.json (seo.test.ts checks this against it).
 * Check them again, and move checkedOn in both, whenever the page is edited: Checkly changes its modules and run prices. Its pricing page loads
 * on Annually: switch it to Monthly before reading a price (on 2026-12-26, runs bought ahead were $2.00 per 10,000 billed
 * monthly and $1.80 billed yearly). Its FAQ says how runs are counted. Sources: CHECKLY.sources.
 */
export const CHECKLY = {
  checkedOn: '2026-12-26',
  sources: {
    pricing: 'https://www.checklyhq.com/pricing/',
    dns: 'https://www.checklyhq.com/docs/detect/uptime-monitoring/dns-monitors/overview/',
  },
  // Detect (monitoring), Communicate (status pages) and Resolve (AI) are priced separately.
  starter: { detect: 29, communicate: 12, resolve: 19, apiRuns: 25_000, prepaidPer10k: 2, overagePer10k: 2.6, uptimeMonitors: 50, uptimeMinutes: 1, ai: 50, browserRuns: 3_000 },
  hobby: { apiRuns: 10_000, uptimeMonitors: 10, uptimeMinutes: 2, ai: 10 },
  team: { ai: 150 },
  locations: { starter: 6, team: 21 },
  rawRetentionDays: { starter: 7 },
} as const

const proPrice = (PLAN_PRICES.find((p) => p.code === 'pro')?.monthlyCents ?? 0) / 100
const checklyFull = CHECKLY.starter.detect + CHECKLY.starter.communicate + CHECKLY.starter.resolve

/** The questions on /compare/checkly, which its structured data repeats. Only state what both companies' pages say today. */
export const CHECKLY_FAQ: readonly { q: string; a: string }[] = [
  {
    q: 'Is HawkEye cheaper than Checkly?',
    a: `For monitoring websites, APIs, cron jobs and DNS, usually yes. HawkEye Pro is $${proPrice} a month with status pages and AI incident analysis included, and checks are never counted. Checkly Starter is $${CHECKLY.starter.detect} a month for monitoring, or $${checklyFull} with status pages and AI added, and API check runs past ${CHECKLY.starter.apiRuns.toLocaleString('en-US')} a month are billed extra.`,
  },
  {
    q: 'Does HawkEye count check runs?',
    a: 'No. Each plan has a number of monitors and a fastest check interval. Checks, the re-check before an alert, and checks from more locations are never counted or billed.',
  },
  {
    q: 'Does HawkEye have browser checks like Checkly?',
    a: 'Not yet. Browser checks, which go through your site in a real browser like a customer, are coming soon. You can ask to be told when they launch on the HawkEye home page.',
  },
  {
    q: 'Can I move my checks from Checkly to HawkEye?',
    a: 'Yes, for API, URL, heartbeat, TCP, DNS and SSL checks. It works on every plan; TCP checks and maintenance windows need Pro or Agency. On the Monitors page choose “Quick Setup,” then “Import from Checkly,” and paste an API key. HawkEye shows what will move, asks about anything that doesn’t move exactly, and creates nothing until you press Import. The key is used once and not kept. Browser, Playwright and multi-step checks can’t move, and your check history stays in Checkly.',
  },
]

/**
 * UptimeRobot's plans as its own pages state them, for /compare/uptimerobot. US dollars a month, billed monthly, as its pricing page shows them
 * to a US visitor (it has shown other prices on other visits, so check in a browser). Its pricing page loads on Annual billing, with the monthly
 * price struck through beside the annual one: switch it to Monthly before reading a price (on 2026-11-29: Solo $13 or $28, Team $39 billed
 * monthly; $12, $24 and $33 annual). Regions are the four on its locations help page. Check them again, and move checkedOn, whenever the page
 * is edited. What Free leaves out comes from its pricing page, its plan list (pricing.md), and its DNS and domain expiry pages: sources.
 * The prices and checkedOn are also in Prices (internal/imports/uptimerobot/prices.go), which the import's price comparison reads: change both,
 * then rerun its TestWebsitePricesMatch with UPDATE_PRICES_JSON=1; src/seo.test.ts checks these against the file that writes.
 */
export const UPTIMEROBOT = {
  checkedOn: '2026-11-29',
  sources: {
    pricing: 'https://uptimerobot.com/pricing/',
    plans: 'https://uptimerobot.com/pricing.md',
    dns: 'https://uptimerobot.com/dns-monitoring/',
    domain: 'https://uptimerobot.com/domain-expiration-monitoring/',
  },
  free: { monitors: 50, minutes: 5, statusPages: 1 },
  solo: { price10: 13, price50: 28, minutes: 1, statusPages: 3, retentionMonths: 12, regions: 4 },
  team: { price: 39, monitors: 100, seconds: 30, retentionMonths: 24 },
  scale: { seconds: 15 },
} as const

/** The questions on /compare/uptimerobot, which its structured data repeats. Only state what both companies' pages say today. */
export const UPTIMEROBOT_FAQ: readonly { q: string; a: string }[] = [
  {
    q: 'Is HawkEye cheaper than UptimeRobot?',
    a: `For 50 monitors checked every minute, yes. HawkEye Pro is $${proPrice} a month and UptimeRobot Solo with 50 monitors is $${UPTIMEROBOT.solo.price50}, both billed monthly. Webhooks and PagerDuty are on every HawkEye plan, and UptimeRobot includes them from its Team plan at $${UPTIMEROBOT.team.price}.`,
  },
  {
    q: 'Why does UptimeRobot’s free plan have more monitors?',
    a: `UptimeRobot Free gives you ${UPTIMEROBOT.free.monitors} monitors for up-or-down checks. HawkEye Free gives you fewer, but each one can watch a cron job, a DNS record, an API or a website with certificate warnings, and alert Slack, a webhook or PagerDuty. If you need many simple checks for free, UptimeRobot gives you more.`,
  },
  {
    q: 'Does HawkEye monitor cron jobs on the free plan?',
    a: 'Yes. Heartbeat monitors are on every plan, including Free, and count toward the plan’s monitor limit. UptimeRobot includes heartbeat monitoring on its paid plans.',
  },
  {
    q: 'Can I move my monitors from UptimeRobot to HawkEye?',
    a: 'Yes, on every plan. On the Monitors page choose “Quick Setup,” then “Import from UptimeRobot,” and paste a read-only UptimeRobot API key. HawkEye reads your monitors, alert contacts and integrations, maintenance windows and status pages, shows what will move, and asks about anything that doesn’t move exactly; nothing is created until you press Import. The key is used once and not kept, and your uptime history stays in UptimeRobot. The Move from UptimeRobot guide in our docs explains each step.',
  },
]

/**
 * StatusCake's plans as its own pages state them, for /compare/statuscake. US dollars a month, billed monthly. Its full comparison table on the
 * pricing page is the source for each plan (the plan cards above it list features the table gives Free no monitors for); its status pages are a
 * separate product (StatusCake Pages). Check them again, and move checkedOn, whenever the page is edited.
 */
export const STATUSCAKE = {
  checkedOn: '2026-11-28',
  sources: {
    pricing: 'https://www.statuscake.com/pricing/',
    statusPages: 'https://www.statuscake.com/status-page/',
    api: 'https://developers.statuscake.com/api/',
    terms: 'https://www.statuscake.com/terms-and-conditions/',
    locations: 'https://www.statuscake.com/locations/',
  },
  free: { monitors: 3, minutes: 15, alertEmails: 1 },
  superior: { price: 24.49, monitors: 100, minutes: 1, pageSpeed: 15, domains: 50, ssl: 50, servers: 3, sms: 75, team: 2 },
  business: { price: 79.99, monitors: 300, seconds: 30 },
  pages: { bronze: 14.95 },
  locations: 43,
  countries: 30,
} as const

const statusCakeWithPage = (STATUSCAKE.superior.price + STATUSCAKE.pages.bronze).toFixed(2)

/** The questions on /compare/statuscake, which its structured data repeats. Only state what both companies' pages say today. */
export const STATUSCAKE_FAQ: readonly { q: string; a: string }[] = [
  {
    q: 'Is HawkEye cheaper than StatusCake?',
    a: `HawkEye Pro is $${proPrice} a month with status pages and AI incident analysis included. StatusCake Superior is $${STATUSCAKE.superior.price} a month, and its status pages are a separate product from $${STATUSCAKE.pages.bronze}, so $${statusCakeWithPage} with one added. StatusCake Superior does include more monitors: ${STATUSCAKE.superior.monitors} against 50.`,
  },
  {
    q: 'Can I use HawkEye’s free plan for my business?',
    a: 'Yes. HawkEye Free is a real plan, not a trial, and business use is allowed. StatusCake’s terms say its Free Account is for your own personal use.',
  },
  {
    q: 'Does HawkEye do page speed or server monitoring?',
    a: 'No. HawkEye checks websites, APIs, cron jobs and DNS records from outside, with SSL certificate and domain expiry warnings. If you need page speed tests, or CPU, memory and disk alerts from inside your servers, StatusCake offers them.',
  },
  {
    q: 'Can I move my checks from StatusCake to HawkEye?',
    a: 'There is no StatusCake importer. Enter your domain and HawkEye suggests monitors, or import API checks from an OpenAPI or Postman file.',
  },
]

/**
 * Monitor.io's plans as its own pages state them, for /compare/cronitor (Cronitor became Monitor.io in late 2026; the address and the names here
 * stay). US dollars a month, billed monthly. Business has no base fee and no charge per user: it is priced per monitor, and branded status pages are an
 * add-on. Its docs list no DNS, domain expiry, multi-step or AI incident analysis features, so the page says "Not listed" rather than "Not offered".
 * Check them again, and move checkedOn, whenever the page is edited.
 */
export const CRONITOR = {
  checkedOn: '2026-12-28',
  sources: {
    pricing: 'https://monitor.io/pricing',
    cron: 'https://monitor.io/docs/cron-job-monitoring',
    uptime: 'https://monitor.io/docs/uptime-monitoring',
    statusPages: 'https://monitor.io/docs/status-pages',
  },
  hacker: { monitors: 5, minutes: 5, users: 1, statusPages: 1, subscribers: 50 },
  business: { perMonitor: 2, seconds: 30, statusPages: 1, brandedPage: 25, retentionMonths: 12, browserPer1k: 1 },
  regions: 14,
} as const

/** What Monitor.io Business costs a month for a number of monitors, with any number of users. */
export const cronitorBusiness = (monitors: number) => monitors * CRONITOR.business.perMonitor

/** The most monitors Monitor.io Business gives for the price of HawkEye Pro or less. */
export const cronitorBreakEven = Math.floor(proPrice / CRONITOR.business.perMonitor)

/** The questions on /compare/cronitor, which its structured data repeats. Only state what both companies' pages say today. */
export const CRONITOR_FAQ: readonly { q: string; a: string }[] = [
  {
    q: 'Is Monitor.io the same as Cronitor?',
    a: 'Yes. Cronitor changed its name to Monitor.io in late 2026, and its old addresses lead to the new site. It says the team, the platform and existing customers’ plans stay the same.',
  },
  {
    q: 'Is HawkEye cheaper than Monitor.io?',
    a: `Past ${cronitorBreakEven} monitors, yes. HawkEye Pro is $${proPrice} a month for up to 50 monitors. Monitor.io Business is $${CRONITOR.business.perMonitor} a month per monitor, so 50 monitors are $${cronitorBusiness(50)}. With ${cronitorBreakEven} monitors or fewer, Monitor.io Business costs the same or less.`,
  },
  {
    q: 'Does HawkEye read cron schedules like Monitor.io?',
    a: 'Yes. A HawkEye heartbeat can follow the job’s cron expression in its time zone, daylight saving included, or expect a ping every period. A job that pings when it starts gets each run timed, and an alert when a run doesn’t finish in time. Monitor.io does both too.',
  },
  {
    q: 'Is cron job monitoring on HawkEye’s free plan?',
    a: `Yes. Heartbeat monitors are on every plan, including Free, and count toward its 5 monitors. Monitor.io’s free Hacker plan also has ${CRONITOR.hacker.monitors} monitors.`,
  },
  {
    q: 'Can I move my jobs from Monitor.io to HawkEye?',
    a: 'There is no Monitor.io importer. Point each job’s ping at its HawkEye address instead, or ask the Claude Code or Codex plugin to find your jobs and add the monitors you approve.',
  },
]

/**
 * Better Stack's uptime prices as its own pages state them, for /compare/betterstack. Its pages show "$" without a currency. Paid uptime is priced
 * in parts, and the paid plan "Starts at just $34": one Responder seat, which its pricing page describes as "Access to Incidents, including
 * on-call, monitoring and status pages" (a $0 team member gets Telemetry only). So a paid account is at least one Responder, plus monitors in
 * blocks of 50 on top of the 10 included, heartbeats in blocks of 10, extra status pages and add-ons.
 *
 * Its pricing page has a "Pay annually" switch that can load switched ON, showing the lower annual prices. `paid` holds the prices with the switch
 * OFF (billed monthly), and `annual` the prices with it on; both were read in a browser by flipping the switch. Never put an annual price where the
 * page says "a month" without saying so. Its docs list keyword matching (no JSON checks), a DNS monitor that checks a DNS server responds, and domain
 * expiry on paid plans only. Check them again, and move checkedOn, whenever the page is edited.
 */
export const BETTERSTACK = {
  checkedOn: '2026-11-29',
  sources: {
    pricing: 'https://betterstack.com/pricing',
    frequency: 'https://betterstack.com/docs/uptime/check-frequency/',
    api: 'https://betterstack.com/docs/uptime/api-monitor/',
    dns: 'https://betterstack.com/docs/uptime/dns-monitor/',
    domains: 'https://betterstack.com/docs/uptime/domain-expiration-monitoring/',
    locations: 'https://betterstack.com/docs/uptime/locations-and-regions/',
  },
  free: { monitors: 10, heartbeats: 10, minutes: 3, statusPages: 1 },
  paid: { included: 10, block: 50, blockPrice: 25, heartbeatBlock: 10, heartbeatBlockPrice: 20, responder: 34, seconds: 30, statusPage: 15, playwrightPer100Min: 1 },
  annual: { blockPrice: 21, responder: 29 },
  minLocations: 4,
} as const

/** Better Stack's cheapest setup with 50 or more monitors: one Responder seat and one block of 50 on top of the 10 included, a month. */
export const betterStackFifty = {
  monitors: BETTERSTACK.paid.included + BETTERSTACK.paid.block,
  monthly: BETTERSTACK.paid.responder + BETTERSTACK.paid.blockPrice,
  annual: BETTERSTACK.annual.responder + BETTERSTACK.annual.blockPrice,
}

/** The questions on /compare/betterstack, which its structured data repeats. Only state what both companies' pages say today. */
export const BETTERSTACK_FAQ: readonly { q: string; a: string }[] = [
  {
    q: 'Is HawkEye cheaper than Better Stack?',
    a: `For 50 monitors, yes. HawkEye Pro is $${proPrice} a month with 3 status pages and AI incident analysis included. Better Stack’s paid plan starts with one Responder seat at $${BETTERSTACK.paid.responder} a month, and 50 more monitors are $${BETTERSTACK.paid.blockPrice}, so ${betterStackFifty.monitors} monitors are $${betterStackFifty.monthly} a month billed monthly, or $${betterStackFifty.annual} a month billed annually. Each Responder seat includes unlimited phone and SMS alerts, which HawkEye doesn’t offer.`,
  },
  {
    q: 'Does HawkEye do on-call schedules and phone alerts?',
    a: 'No. HawkEye alerts by email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty or webhook, with routing and quiet hours. For on-call rotations and phone calls, Better Stack has them built in, or send HawkEye’s alerts to PagerDuty.',
  },
  {
    q: 'Can I use HawkEye’s free plan for my business?',
    a: 'Yes. HawkEye Free is a real plan, not a trial, and business use is allowed. Better Stack’s pricing page labels its free tier “Free for personal projects”.',
  },
  {
    q: 'Can I move my monitors from Better Stack to HawkEye?',
    a: 'There is no Better Stack importer. Enter your domain and HawkEye suggests monitors, or import API checks from an OpenAPI or Postman file.',
  },
]

/**
 * The comparison pages, in the order the site footer's Compare column lists them. src/seo.test.ts fails when a /compare/ page in PAGES is missing
 * here (or this names one that doesn't exist), so a new comparison page shows up in the footer on its own.
 */
export const COMPARE_PAGES: readonly { path: string; competitor: string }[] = [
  { path: '/compare/uptimerobot', competitor: 'UptimeRobot' },
  { path: '/compare/statuscake', competitor: 'StatusCake' },
  { path: '/compare/checkly', competitor: 'Checkly' },
  { path: '/compare/cronitor', competitor: 'Monitor.io' },
  { path: '/compare/betterstack', competitor: 'Better Stack' },
]

export const PAGES: readonly PageMeta[] = [
  {
    path: '/',
    title: HOME_TITLE,
    description: HOME_DESCRIPTION,
    index: true,
    jsonLd: {
      '@context': 'https://schema.org',
      '@graph': [
        // sameAs ties the name to HawkEye's own profiles, so "HawkEye" is not confused with other products of the same name.
        { '@type': 'Organization', '@id': ORGANIZATION_ID, name: SITE_NAME, legalName: 'HawkEye Observer', url: SITE_URL, logo: `${SITE_URL}/icon-192.png`, sameAs: SOCIAL_PROFILES },
        { '@type': 'WebSite', name: SITE_NAME, url: SITE_URL, publisher: { '@id': ORGANIZATION_ID } },
        {
          '@type': 'SoftwareApplication',
          name: SITE_NAME,
          url: SITE_URL,
          description: HOME_DESCRIPTION,
          applicationCategory: 'DeveloperApplication',
          applicationSubCategory: 'Website and API uptime monitoring',
          operatingSystem: 'Web',
          offers: PLAN_PRICES.map(planOffer),
          publisher: { '@id': ORGANIZATION_ID },
        },
      ],
    },
  },
  {
    path: '/pricing',
    title: 'Website Monitoring Pricing: Free, Pro and Agency | HawkEye',
    description: 'Free website monitoring for 5 sites, APIs or cron jobs, with no end date. Pro is $19 a month for 50. Status pages and every alert channel included.',
    index: true,
    image: '/share/pricing.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@graph': [
        {
          '@type': 'SoftwareApplication',
          name: SITE_NAME,
          url: SITE_URL,
          applicationCategory: 'BusinessApplication',
          operatingSystem: 'Any',
          offers: PLAN_PRICES.map(planOffer),
        },
        {
          '@type': 'FAQPage',
          url: `${SITE_URL}/pricing`,
          mainEntity: PRICING_FAQ.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
        },
      ],
    },
  },
  tool('/tools', 'Free Website Monitoring Tools | HawkEye', 'Free tools to audit a website, check if it is down, its SSL certificate and security headers, look up DNS and domain expiry, and plan uptime. No sign-up.'),
  tool('/tools/website-audit', 'Free Website Audit: Uptime, SSL, DNS & Headers | HawkEye', 'Audit a website in one go: whether it is up, its SSL certificate, domain expiry, DNS records and security headers grade, with what to fix. Free.', 'Website Audit'),
  tool('/tools/security-report', 'Website Security Check: Free Online Scan | HawkEye', 'Scan your website’s security from the outside: its SSL certificate, security headers, cookies and whether your domain can be faked in email. Free, with fixes.', 'Website Security Report'),
  tool('/tools/is-website-down', 'Is My Website Down for Everyone or Just Me? | HawkEye', 'Check if a website is down for everyone or just you. This free website down checker shows if it answers, its HTTP status code and response time.', 'Website Status Checker'),
  tool('/tools/ssl-certificate-checker', 'Free SSL Checker: Check an SSL Certificate | HawkEye', 'Check a website’s SSL certificate: its expiration date, who issued it, its chain and whether browsers trust it. Free SSL and TLS checker, no sign-up.', 'SSL Certificate Checker'),
  tool('/tools/dns-lookup', 'Free DNS Lookup: CNAME, TXT, MX & More | HawkEye', 'Check the DNS records of any domain: A, AAAA, CNAME, MX, NS, TXT, SOA and CAA, with TTLs and DNSSEC status. Free, no sign-up.', 'DNS Lookup'),
  tool('/tools/cname-lookup', 'Free CNAME Lookup: Check a CNAME Record | HawkEye', 'Look up a CNAME record to see where a name points and whether the alias leads to an address. Free, no sign-up.', 'CNAME Lookup'),
  tool('/tools/txt-record-lookup', 'Free TXT Record Lookup: Check DNS TXT Records | HawkEye', 'Look up a domain’s DNS TXT records and see what each one is for: SPF, DKIM, DMARC or domain verification. Free, no sign-up.', 'TXT Record Lookup'),
  tool('/tools/domain-expiry-checker', 'Domain Expiry Checker & Registration Lookup | HawkEye', 'Look up a domain’s expiration date, registrar and registry status, straight from the registry over RDAP, the successor to WHOIS. Free, no sign-up.', 'Domain Expiry Checker'),
  tool('/tools/security-headers-checker', 'Check Security Headers: Free HTTP Header Checker | HawkEye', 'Check a website’s HTTP security headers, including HSTS, Content Security Policy and X-Frame-Options. Get a grade and see how to add what’s missing. Free.', 'Security Headers Checker'),
  tool('/tools/cron-expression-explainer', 'Cron Expression Generator & Explainer | HawkEye', 'Pick a schedule to build a cron expression, or paste one to read it in plain English and see its next run times. Free, no sign-up.', 'Cron Expression Generator and Explainer'),
  tool('/tools/uptime-sla-calculator', 'Uptime Calculator for SLAs: Allowed Downtime | HawkEye', 'Free uptime and downtime calculator: see how much downtime 99.9%, four nines or five nines allow per day, month and year, or work out your uptime.', 'Uptime SLA Calculator'),
  tool('/tools/downtime-cost-calculator', 'Downtime Cost Calculator: The Cost of Downtime | HawkEye', 'Work out the cost of downtime from your daily revenue, business hours and how long your website is down. With the formula and examples. Free.', 'Downtime Cost Calculator'),
  { path: '/docs', title: 'Documentation | HawkEye', description: 'How to monitor websites, APIs, cron jobs, DNS records and TCP ports with HawkEye, and how to route alerts, delay them and set quiet hours.', index: true },
  { path: '/docs/move-from-uptimerobot', title: 'Move from UptimeRobot | HawkEye Docs', description: 'Import your UptimeRobot monitors, alert contacts, maintenance windows and status pages into HawkEye with a read-only API key: what moves, what to check after.', index: true },
  { path: '/docs/move-from-checkly', title: 'Move from Checkly | HawkEye Docs', description: 'Import your Checkly API and uptime checks, alert channels and maintenance windows into HawkEye: what moves, what can’t, and what to check after.', index: true },
  { path: '/docs/getting-started', title: 'Getting Started with HawkEye | Docs', description: 'Set up HawkEye in minutes: add a website, API, cron job or DNS monitor, choose where alerts go, and share uptime with a status page.', index: true },
  {
    path: '/docs/cron-job-monitoring',
    // The how-to. /cron-job-monitoring is the page that targets "cron job monitoring" itself, so the two don't compete for the same searches.
    title: 'How to Monitor Cron Jobs with Heartbeats | HawkEye Docs',
    description: 'Get alerted when a cron job, backup or scheduled task stops running or fails. Ping examples for crontab, systemd, Kubernetes, GitHub Actions and Oban.',
    index: true,
  },
  {
    path: '/docs/api-workflows',
    title: 'Multi-Step API Checks | HawkEye Docs',
    description: 'Monitor an API flow, not just one address: sign in, pass the token to the next request, check the answer, and see which step failed.',
    index: true,
  },
  {
    path: '/docs/graphql-monitoring',
    title: 'GraphQL API Monitoring | HawkEye Docs',
    description: 'Monitor a GraphQL API with a query, and get alerted when it answers with errors, even with status 200. A query runs as often as your plan allows.',
    index: true,
  },
  {
    path: '/docs/dns-monitoring',
    title: 'DNS Monitoring | HawkEye Docs',
    description: 'Get alerted when a DNS record disappears or stops matching the value you expect. Watch A, AAAA, MX, NS and TXT records, including SPF and DMARC.',
    index: true,
  },
  {
    path: '/docs/tcp-monitoring',
    title: 'TCP Port Monitoring | HawkEye Docs',
    description: 'Get alerted when a mail server, database, SSH or game server stops accepting connections. Pro and Agency plans.',
    index: true,
  },
  { path: '/docs/private-locations', title: 'Private Locations: Behind Your Firewall | HawkEye Docs', description: 'Run HawkEye’s agent inside your network to monitor intranet sites, internal APIs, databases and private DNS, with no inbound ports. Pro and Agency.', index: true },
  { path: '/docs/jaeger-monitoring', title: 'Monitoring Jaeger & Trace Links | HawkEye Docs', description: 'Open the Jaeger trace of a failed uptime check in one click, and get alerted when the Jaeger UI, its query API, trace intake or index cleaner jobs stop working.', index: true },
  { path: '/docs/client-links', title: 'Client Links | HawkEye Docs', description: 'Give each client a private page with their monitors, uptime, incidents and monthly reports, with no login, and revoke it at any time.', index: true },
  { path: '/docs/status-page-domains', title: 'Status Pages on Your Own Domain | HawkEye Docs', description: 'Serve a HawkEye status page at an address on your client’s own domain, such as status.yourclient.com, with a certificate HawkEye looks after.', index: true },
  { path: '/docs/alerts', title: 'Alerts, Routing & Quiet Hours | HawkEye Docs', description: 'Send HawkEye alerts by email, chat, ntfy, PagerDuty or webhook, route them by client, group alerts that arrive together, and set quiet hours.', index: true },
  { path: '/docs/claude', title: 'Use HawkEye with Claude (MCP) | HawkEye Docs', description: 'Add HawkEye from Claude’s connector directory, or connect Claude Code with an API key: ask what is down, check uptime, pause monitors and post incident updates.', index: true },
  { path: '/docs/codex', title: 'Use HawkEye with Codex | HawkEye Docs', description: 'Install HawkEye’s Codex plugin to ask what is down and check uptime, and to set up website monitors and cron job heartbeats from your code.', index: true },
  { path: '/docs/n8n', title: 'Use HawkEye with n8n: Alerts & API | HawkEye Docs', description: 'Run an n8n workflow on every HawkEye alert, verify the webhook signature with built-in nodes, and call HawkEye’s API from a workflow.', index: true },
  { path: '/docs/deploys', title: 'Deploys & CI: Quiet Alerts, Check Sites | HawkEye Docs', description: 'Two lines in your CI pipeline: quiet HawkEye’s alerts while you deploy, then check your sites and fail the pipeline if one is down. GitHub and GitLab.', index: true },
  { path: '/docs/webhooks', title: 'Webhooks: Payloads & Signatures | HawkEye Docs', description: 'Send HawkEye alerts to your own code or an automation tool as signed JSON: the events, the payload, checking the signature, and retries.', index: true },
  { path: '/docs/api', title: 'API & API Keys | HawkEye Docs', description: 'Use the HawkEye API from scripts and tools: create a read-only or read and write API key, send requests, handle errors and keep keys safe.', index: true },
  {
    path: '/about',
    title: 'About HawkEye | Developer-First Website & API Monitoring',
    description: 'Meet HawkEye: website and API monitoring built by developers, for developers, with a mission to make powerful monitoring simple and accessible.',
    index: true,
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'AboutPage',
      name: 'About HawkEye',
      url: `${SITE_URL}/about`,
      about: { '@type': 'Organization', name: SITE_NAME, url: SITE_URL, logo: `${SITE_URL}/icon-192.png` },
    },
  },
  {
    path: '/compare',
    title: 'HawkEye vs the Alternatives: Monitoring Tools Compared',
    description: 'How HawkEye compares with UptimeRobot, StatusCake, Checkly, Monitor.io (formerly Cronitor) and Better Stack: prices, free plans and AI.',
    index: true,
    image: '/share/compare.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'ItemList',
      name: 'HawkEye comparisons',
      url: `${SITE_URL}/compare`,
      itemListElement: COMPARE_PAGES.map((p, i) => ({ '@type': 'ListItem', position: i + 1, name: `HawkEye vs ${p.competitor}`, url: `${SITE_URL}${p.path}` })),
    },
  },
  {
    path: '/compare/checkly',
    title: 'HawkEye vs Checkly: Pricing and Features Compared',
    description: 'HawkEye vs Checkly: flat pricing with no metered check runs, status pages and AI analysis included, domain expiry and DNS change alerts.',
    index: true,
    image: '/share/compare-checkly.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      url: `${SITE_URL}/compare/checkly`,
      mainEntity: CHECKLY_FAQ.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
    },
  },
  {
    path: '/compare/uptimerobot',
    title: 'HawkEye vs UptimeRobot: Plans and Features Compared',
    description: 'HawkEye vs UptimeRobot: cron, DNS, SSL and domain expiry monitoring on the free plan, webhooks on every plan, and AI incident analysis.',
    index: true,
    image: '/share/compare-uptimerobot.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      url: `${SITE_URL}/compare/uptimerobot`,
      mainEntity: UPTIMEROBOT_FAQ.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
    },
  },
  {
    path: '/compare/statuscake',
    title: 'HawkEye vs StatusCake: Plans and Features Compared',
    description: 'HawkEye vs StatusCake: status pages and AI incident analysis included, deeper API checks, and a free plan you can use for work.',
    index: true,
    image: '/share/compare-statuscake.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      url: `${SITE_URL}/compare/statuscake`,
      mainEntity: STATUSCAKE_FAQ.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
    },
  },
  {
    path: '/compare/cronitor',
    title: 'HawkEye vs Monitor.io (Formerly Cronitor), Compared',
    description: 'HawkEye vs Monitor.io, formerly Cronitor: one flat price instead of one per monitor, branded status pages, AI incident analysis and DNS alerts.',
    index: true,
    image: '/share/compare-cronitor.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      url: `${SITE_URL}/compare/cronitor`,
      mainEntity: CRONITOR_FAQ.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
    },
  },
  {
    path: '/compare/betterstack',
    title: 'HawkEye vs Better Stack: Pricing and Features Compared',
    description: 'HawkEye vs Better Stack: one price with status pages and AI included, JSON and multi-step API checks, DNS change alerts and a free plan for work.',
    index: true,
    image: '/share/compare-betterstack.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      url: `${SITE_URL}/compare/betterstack`,
      mainEntity: BETTERSTACK_FAQ.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
    },
  },
  {
    path: '/cron-job-monitoring',
    title: 'Cron Job Monitoring, Set Up From Your Code | HawkEye',
    description: 'Get alerted when a cron job or scheduled task fails or stops running. Claude Code finds your jobs and adds the pings. On every plan, including Free.',
    index: true,
    image: '/share/cron-job-monitoring.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      url: `${SITE_URL}/cron-job-monitoring`,
      mainEntity: CRON_FAQ.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
    },
  },
  {
    path: '/elixir',
    title: 'Oban Job Monitoring for Elixir | HawkEye',
    description: 'Get alerted when an Oban job fails on its last attempt or stops running. An open-source Elixir package, no changes to your workers, free plan.',
    index: true,
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      url: `${SITE_URL}/elixir`,
      mainEntity: ELIXIR_FAQ.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
    },
  },
  {
    path: '/blog',
    title: 'HawkEye Blog: Website Errors, Cron Jobs and Monitoring',
    description: 'Guides to website errors, cron jobs and monitoring, and what we learn running HawkEye: what an error means, why jobs don’t run, and how to fix both.',
    index: true,
    image: '/share/blog.jpg',
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'Blog',
      name: 'HawkEye Blog',
      url: `${SITE_URL}/blog`,
      blogPost: BLOG_POSTS.map((p) => ({ '@type': 'BlogPosting', headline: p.title, url: `${SITE_URL}${p.path}`, datePublished: p.published })),
    },
  },
  ...BLOG_POSTS.map((p): PageMeta => ({
    path: p.path,
    title: p.searchTitle,
    description: p.description,
    index: true,
    image: p.image,
    published: p.published,
    tags: p.tags,
    jsonLd: {
      '@context': 'https://schema.org',
      '@type': 'BlogPosting',
      headline: p.title,
      description: p.description,
      image: `${SITE_URL}${p.image}`,
      datePublished: p.published,
      dateModified: p.updated ?? p.published,
      keywords: p.tags.join(', '),
      mainEntityOfPage: `${SITE_URL}${p.path}`,
      author: { '@type': 'Organization', name: SITE_NAME, url: SITE_URL },
      publisher: { '@type': 'Organization', name: SITE_NAME, url: SITE_URL, logo: { '@type': 'ImageObject', url: `${SITE_URL}/icon-192.png` } },
    },
  })),
  { path: '/contact', title: 'Contact HawkEye', description: 'Contact HawkEye for help with a monitor, billing or your account, to report a bug, or to ask about plans. Write to us and we’ll reply by email.', index: true },
  { path: '/privacy', title: 'Privacy Policy | HawkEye', description: 'What personal information HawkEye collects, how it is used and shared, how long it is kept, and your privacy rights.', index: true },
  { path: '/terms', title: 'Terms of Service | HawkEye', description: 'The terms that apply when you use HawkEye website and API monitoring, including plans, acceptable use and your authority to monitor sites.', index: true },

  // Public, but not meant for search results.
  { path: '/monitoring', title: 'HawkEye: Know Before Your Customers Do', description: 'Know when your website goes down before your customers do. HawkEye’s free plan is a real plan, not a trial.', index: false },
  { path: '/login', title: 'Sign in | HawkEye', description: 'Sign in to your HawkEye account.', index: false },
  { path: '/register', title: 'Create your free account | HawkEye', description: 'Create a free HawkEye account and start monitoring your websites and APIs.', index: false },
  { path: '/forgot-password', title: 'Reset your password | HawkEye', description: 'Request a link to reset your HawkEye password.', index: false },
  { path: '/reset-password', title: 'Choose a new password | HawkEye', description: 'Choose a new password for your HawkEye account.', index: false },
  { path: '/confirm-alert-address', title: 'Confirm alert address | HawkEye', description: 'Confirm an email address for HawkEye alerts.', index: false },
  { path: '/unsubscribe', title: 'Stop these emails | HawkEye', description: 'Stop getting-started emails from HawkEye.', index: false },
  { path: '/waitlist/confirm', title: 'Confirm your spot | HawkEye', description: 'Confirm you want to hear when a HawkEye feature launches.', index: false },
  { path: '/waitlist/leave', title: 'Leave the list | HawkEye', description: 'Stop hearing about an upcoming HawkEye feature.', index: false },
  { path: '/accept-invite', title: 'Join a team | HawkEye', description: 'Accept an invitation to join a team on HawkEye.', index: false },

  // Signed-in app.
  { path: '/verify-email', title: 'Verify your email | HawkEye', description: 'Verify your email address for your HawkEye account.', index: false },
  { path: '/dashboard', title: 'Dashboard | HawkEye', description: 'Your HawkEye dashboard.', index: false },
  { path: '/monitors', title: 'Monitors | HawkEye', description: 'Your HawkEye monitors.', index: false },
  { path: '/monitors/new', title: 'Add a monitor | HawkEye', description: 'Add a website or API monitor.', index: false },
  { path: '/monitors/setup', title: 'Set up from your domain | HawkEye', description: 'Get suggested monitors for your website.', index: false },
  { path: '/monitors/import', title: 'Import from OpenAPI or Postman | HawkEye', description: 'Create API checks from an OpenAPI spec or a Postman collection.', index: false },
  { path: '/monitors/import/checkly', title: 'Import from Checkly | HawkEye', description: 'Move your Checkly checks, alert channels and maintenance windows to HawkEye.', index: false },
  { path: '/monitors/import/uptimerobot', title: 'Import from UptimeRobot | HawkEye', description: 'Move your UptimeRobot monitors, alert contacts, maintenance windows and status pages to HawkEye.', index: false },
  // A client view-only link (/client#<token>): private, so never indexed. The page sets its own title once it has loaded.
  { path: '/client', title: 'Client monitoring | HawkEye', description: 'A private page showing one client’s monitors, uptime and incidents.', index: false },
  { path: '/monitors/:monitorID', title: 'Monitor | HawkEye', description: 'Monitor details.', index: false },
  { path: '/monitors/:monitorID/edit', title: 'Edit monitor | HawkEye', description: 'Edit a monitor.', index: false },
  { path: '/incidents', title: 'Incidents | HawkEye', description: 'Your HawkEye incidents.', index: false },
  { path: '/notifications', title: 'Notifications | HawkEye', description: 'Your HawkEye alert channels.', index: false },
  { path: '/team', title: 'Team | HawkEye', description: 'The people on your HawkEye team.', index: false },
  { path: '/api-keys', title: 'API keys | HawkEye', description: 'Your HawkEye API keys.', index: false },
  { path: '/private-locations', title: 'Private locations | HawkEye', description: 'Your HawkEye private locations.', index: false },
  // The staff page: titled like the not-found page, because to anyone but staff it is one (docs/plan-admin-and-ai-feedback.md).
  { path: '/admin', title: 'Page Not Found (404) | HawkEye', description: 'This page does not exist.', index: false, staffOnly: true },
  { path: '/security-log', title: 'Security log | HawkEye', description: 'Who changed what in your HawkEye organization.', index: false },
  { path: '/connect', title: 'Connect an app | HawkEye', description: 'Allow an app such as Claude to use your HawkEye account.', index: false },
  { path: '/domains', title: 'Domains | HawkEye', description: 'Your HawkEye domain expiry monitoring.', index: false },
  { path: '/maintenance', title: 'Maintenance windows | HawkEye', description: 'Your HawkEye maintenance windows.', index: false },
  { path: '/reports', title: 'Reports | HawkEye', description: 'Your HawkEye monthly PDF reports.', index: false },
  { path: '/status-page', title: 'Status page | HawkEye', description: 'Moved to /status-pages.', index: false },
  { path: '/status-pages', title: 'Status pages | HawkEye', description: 'Your HawkEye public status pages.', index: false },
  { path: '/status-pages/new', title: 'New status page | HawkEye', description: 'Create a public status page.', index: false },
  { path: '/status-pages/:pageID', title: 'Edit status page | HawkEye', description: 'Edit a public status page.', index: false },
  { path: '/billing', title: 'Billing | HawkEye', description: 'Your HawkEye plan and billing.', index: false },
  { path: '/account', title: 'Account | HawkEye', description: 'Your HawkEye account.', index: false },
]

/** Pages with one fixed address: the ones that can be written out at build time. */
export const STATIC_PAGES: readonly PageMeta[] = PAGES.filter((p) => !p.path.includes(':') && !p.staffOnly)

/** The full public address of a path, which is what a canonical link and the sitemap use. */
export function canonicalUrl(path: string): string {
  return path === '/' ? `${SITE_URL}/` : `${SITE_URL}${path}`
}
