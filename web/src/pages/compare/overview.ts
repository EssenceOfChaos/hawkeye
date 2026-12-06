import { BETTERSTACK, betterStackFifty, CHECKLY, CRONITOR, STATUSCAKE, UPTIMEROBOT } from '../../seo'
import { count, dollars, every, plan } from './compare'

// The table on /compare: HawkEye against every competitor it has a comparison page for, one column each, in COMPARE_PAGES order. To add a
// competitor, add its comparison page (and its COMPARE_PAGES entry), then its column here; ROWS's type makes every cell required, and
// CompareIndexPage.test.tsx fails when a COMPARE_PAGES competitor has no column. Each cell says only what that competitor's own pages say, and
// "Not listed" means its pricing page and docs don't mention it (never write "Not offered" for a competitor). HawkEye's cells come from plans.json.

export const ROWS = [
  { key: 'paid', feature: 'Cheapest paid plan' },
  { key: 'pricing', feature: 'How the price grows' },
  { key: 'free', feature: 'Free plan' },
  { key: 'cron', feature: 'Cron job monitoring' },
  { key: 'json', feature: 'JSON checks on API responses' },
  { key: 'multistep', feature: 'Multi-step API checks' },
  { key: 'dns', feature: 'DNS monitoring' },
  { key: 'domains', feature: 'Domain expiry warnings' },
  { key: 'statusPages', feature: 'Status pages' },
  { key: 'ai', feature: 'AI incident analysis' },
  { key: 'browser', feature: 'Browser checks' },
  { key: 'sms', feature: 'SMS alerts' },
] as const

export type RowKey = (typeof ROWS)[number]['key']
export type Column = Record<RowKey, string>

const free = plan('free')
const pro = plan('pro')
const minutes = (m: number) => (m === 1 ? 'every minute' : `every ${m} minutes`)

export const HAWKEYE: Column = {
  paid: `${pro.name}, ${dollars(pro.monthly_price_cents)} a month for ${count(pro.max_monitors)} monitors`,
  pricing: 'Flat price per plan',
  free: `${free.max_monitors} monitors, ${every(free.minimum_check_interval_seconds)}`,
  cron: 'Every plan, with cron schedules and run times',
  json: 'Every plan',
  multistep: 'Every plan',
  dns: 'Every plan, alerts on any change',
  domains: `Every plan, ${count(free.max_domains)} domains on Free`,
  statusPages: `Included, ${free.max_status_pages} on Free`,
  ai: `Every plan, ${count(free.max_ai_analyses)} a month on Free`,
  browser: 'Coming soon',
  sms: 'Not offered',
}

/** Each competitor's column, keyed by its name in COMPARE_PAGES, and the date its figures were last checked. */
export const COMPETITORS: Record<string, { checkedOn: string; summary: string; cells: Column }> = {
  UptimeRobot: {
    checkedOn: UPTIMEROBOT.checkedOn,
    summary: 'More free monitors there. Cron, DNS and webhooks on every HawkEye plan.',
    cells: {
      paid: `Solo, $${UPTIMEROBOT.solo.price10} a month for 10 monitors`,
      pricing: 'By plan and number of monitors',
      free: `${UPTIMEROBOT.free.monitors} monitors, ${minutes(UPTIMEROBOT.free.minutes)}`,
      cron: 'Paid plans',
      json: 'Paid plans',
      multistep: 'Not listed',
      dns: 'Paid plans',
      domains: 'Paid plans',
      statusPages: `Included, ${UPTIMEROBOT.free.statusPages} on Free`,
      ai: 'Not listed',
      browser: 'Not listed',
      sms: 'Paid plans, with credits',
    },
  },
  StatusCake: {
    checkedOn: STATUSCAKE.checkedOn,
    summary: 'Status pages and AI included, deeper API checks, and a free plan for work.',
    cells: {
      paid: `Superior, $${STATUSCAKE.superior.price} a month for ${STATUSCAKE.superior.monitors} monitors`,
      pricing: 'Flat price per plan',
      free: `${STATUSCAKE.free.monitors} monitors, ${minutes(STATUSCAKE.free.minutes)}, personal use`,
      cron: 'Paid plans',
      json: 'Not listed (text match)',
      multistep: 'Not listed',
      dns: 'Record rules, with domain monitors',
      domains: `${STATUSCAKE.superior.domains} domain monitors on Superior`,
      statusPages: `Separate product, from $${STATUSCAKE.pages.bronze} a month`,
      ai: 'Not listed',
      browser: 'Not listed',
      sms: `${STATUSCAKE.superior.sms} a month on Superior`,
    },
  },
  Checkly: {
    checkedOn: CHECKLY.checkedOn,
    summary: 'Flat pricing with no metered check runs. Status pages and AI included.',
    cells: {
      paid: `Starter, $${CHECKLY.starter.detect} a month for monitoring`,
      pricing: 'Per module, plus API check runs past the allowance',
      free: `${CHECKLY.hobby.uptimeMonitors} uptime monitors, ${minutes(CHECKLY.hobby.uptimeMinutes)}`,
      cron: 'Every plan',
      json: 'Every plan',
      multistep: 'Every plan',
      dns: 'Checks values you write',
      domains: 'Not listed',
      statusPages: `Separate module, $${CHECKLY.starter.communicate} a month`,
      ai: `${CHECKLY.hobby.ai} a month on Hobby, a $${CHECKLY.starter.resolve} module on Starter`,
      browser: 'Included',
      sms: 'Paid plans',
    },
  },
  Cronitor: {
    checkedOn: CRONITOR.checkedOn,
    summary: 'One flat price instead of per monitor and per user, plus DNS and AI.',
    cells: {
      paid: `Business, $${CRONITOR.business.perMonitor} a month per monitor plus $${CRONITOR.business.perUser} per user`,
      pricing: 'Per monitor and per user',
      free: `${CRONITOR.hacker.monitors} monitors, ${minutes(CRONITOR.hacker.minutes)}`,
      cron: 'Every plan, with cron schedules',
      json: 'Included',
      multistep: 'Not listed',
      dns: 'Not listed',
      domains: 'Not listed',
      statusPages: `${CRONITOR.business.statusPages} included, branding $${CRONITOR.business.brandedPage} a month`,
      ai: 'Not listed',
      browser: `$${CRONITOR.business.browserPer1k} per 1,000 checks`,
      sms: 'Paid plan',
    },
  },
  'Better Stack': {
    checkedOn: BETTERSTACK.checkedOn,
    summary: 'One price with status pages and AI included, deeper API and DNS checks, a free plan for work.',
    cells: {
      paid: `$${betterStackFifty.monthly} a month for one Responder seat and ${betterStackFifty.monitors} monitors`,
      pricing: 'Per Responder seat, monitor block and add-on',
      free: `${BETTERSTACK.free.monitors} monitors and ${BETTERSTACK.free.heartbeats} heartbeats, ${minutes(BETTERSTACK.free.minutes)}, personal projects`,
      cron: 'Every plan',
      json: 'Not listed (keyword match)',
      multistep: 'Not listed',
      dns: 'Checks a DNS server responds',
      domains: 'Paid plans',
      statusPages: `1 included, $${BETTERSTACK.paid.statusPage} a month each more`,
      ai: 'AI SRE, billed per token',
      browser: `Playwright, $${BETTERSTACK.paid.playwrightPer100Min} per 100 minutes`,
      sms: 'Paid plans, unlimited, with phone calls',
    },
  },
}
