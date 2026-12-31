import { describe, expect, it } from 'vitest'
import app from './App.tsx?raw'
import caddy from '../../deploy/Caddyfile?raw'
import indexHtml from '../index.html?raw'
import robots from '../public/robots.txt?raw'
import footer from './components/SiteFooter.tsx?raw'
import checklyPrices from './checklyPrices.json'
import plans from './plans.json'
import uptimeRobotPrices from './uptimerobotPrices.json'
import { CHECKLY, COMPARE_PAGES, CRONITOR_FAQ, cronitorBreakEven, cronitorBusiness, DEFAULT_SHARE_IMAGE, HOME_DESCRIPTION, HOME_TITLE, PAGES, PLAN_PRICES, SOCIAL_PROFILES, STATIC_PAGES, STATUSCAKE_FAQ, UPTIMEROBOT } from './seo'

// The preview images in public/share. Vite lists the files that exist; a missing one is a link preview with a broken picture.
const shareImages = Object.keys(import.meta.glob('../public/share/*.jpg')).map((f) => f.replace('../public', ''))

// The page map (seo.ts) drives each page's title, the prerendered HTML and the sitemap. These tests keep it in step with the app's routes,
// the web server and the shell, so a new page cannot ship without a title, and a prerendered page cannot be unreachable.

const appRoutes = [...app.matchAll(/<Route[^>]*\spath="([^"]+)"/g)].map((m) => m[1]).filter((p) => p !== '*')
const caddyPattern = new RegExp(caddy.match(/@app path_regexp app (\S+)/)![1].replace('(?i)', ''), 'i')
// A status page names itself (it has the organization's title), so it is the one route that is not in the map.
const selfTitled = ['/status/:slug']

describe('page map', () => {
  it('has an entry for every route in App.tsx, and no entry for a route that does not exist', () => {
    expect(appRoutes.length).toBeGreaterThan(15)
    expect(PAGES.map((p) => p.path).sort()).toEqual(appRoutes.filter((r) => !selfTitled.includes(r)).sort())
  })

  it('names the cron tool for what it does, at its old address', () => {
    const page = PAGES.find((p) => p.path === '/tools/cron-expression-explainer')
    expect(page?.title).toBe('Cron Expression Generator & Explainer | HawkEye')
    expect(page?.jsonLd).toMatchObject({ name: 'Cron Expression Generator and Explainer' })
  })

  it('gives every page its own title and a description of a sensible length', () => {
    const titles = PAGES.map((p) => p.title)
    expect(new Set(titles).size, 'titles must be unique').toBe(titles.length)
    for (const p of PAGES) {
      expect(p.title.length, p.path).toBeGreaterThan(0)
      expect(p.title.length, `${p.path} title is cut off in search results`).toBeLessThanOrEqual(60)
      expect(p.description.length, p.path).toBeGreaterThan(0)
      expect(p.description.length, `${p.path} description is cut off in search results`).toBeLessThanOrEqual(160)
    }
  })

  it('only offers search engines the public pages: nothing behind a login, and the pages robots.txt blocks are never indexable', () => {
    const disallowed = [...robots.matchAll(/^Disallow:\s*(\S+)/gm)].map((m) => m[1])
    for (const p of PAGES.filter((p) => p.index)) {
      expect(disallowed.some((d) => p.path.startsWith(d)), `${p.path} is indexable but robots.txt blocks it`).toBe(false)
    }
    expect(PAGES.filter((p) => p.index).map((p) => p.path)).toEqual(['/', '/pricing', '/tools', '/tools/website-audit', '/tools/security-report', '/tools/is-website-down', '/tools/ssl-certificate-checker', '/tools/dns-lookup', '/tools/cname-lookup', '/tools/txt-record-lookup', '/tools/domain-expiry-checker', '/tools/security-headers-checker', '/tools/cron-expression-explainer', '/tools/uptime-sla-calculator', '/tools/downtime-cost-calculator', '/docs', '/docs/move-from-uptimerobot', '/docs/move-from-checkly', '/docs/getting-started', '/docs/cron-job-monitoring', '/docs/api-workflows', '/docs/graphql-monitoring', '/docs/dns-monitoring', '/docs/tcp-monitoring', '/docs/private-locations', '/docs/jaeger-monitoring', '/docs/client-links', '/docs/status-page-domains', '/docs/alerts', '/docs/claude', '/docs/codex', '/docs/n8n', '/docs/deploys', '/docs/webhooks', '/docs/api', '/about', '/compare', '/compare/checkly', '/compare/uptimerobot', '/compare/statuscake', '/compare/cronitor', '/compare/betterstack', '/cron-job-monitoring', '/elixir', '/blog', '/blog/post-quantum-cryptography', '/blog/what-is-mttr', '/blog/error-522', '/blog/err-too-many-redirects', '/blog/crontab-every-5-minutes', '/blog/error-520', '/blog/err-cert-date-invalid', '/blog/cron-job-not-running', '/blog/what-is-a-cron-expression', '/blog/the-backup-warning-nobody-saw', '/contact', '/privacy', '/terms'])
  })

  it('reaches every prerendered page through the web server (a page the Caddyfile calls unknown would 404)', () => {
    for (const p of STATIC_PAGES) expect(p.path === '/' || caddyPattern.test(p.path), p.path).toBe(true)
  })

  it('lets crawlers fetch what the public pages render from (the pricing cards, the contact form’s topics), and nothing else of the API', () => {
    // Google applies the longest matching rule, and Allow wins a tie. It obeys robots.txt for the requests a page makes while it renders it, so a
    // blocked /api/v1/plans showed crawlers "Pricing is temporarily unavailable" in place of the plans, and a
    // blocked /api/v1/contact/categories showed "The contact form could not be loaded", which Google reported as a soft 404.
    const rules = [...robots.matchAll(/^(Allow|Disallow):\s*(\S+)/gm)].map((m) => ({ allow: m[1] === 'Allow', path: m[2] }))
    const allowed = (url: string) => {
      const hits = rules.filter((r) => url.startsWith(r.path)).sort((a, b) => b.path.length - a.path.length || Number(b.allow) - Number(a.allow))
      return hits.length === 0 || hits[0].allow
    }
    for (const needed of ['/api/v1/plans', '/api/v1/contact/categories']) expect(allowed(needed), needed).toBe(true)
    for (const blocked of ['/api/v1/contact', '/api/v1/auth/me', '/api/v1/monitors', '/api/v1/plansx', '/api/v1/tools/ssl-check']) {
      expect(allowed(blocked), blocked).toBe(blocked === '/api/v1/plansx') // a prefix rule: plansx is allowed too, which is harmless (no such route)
    }
  })

  it('keeps the shell index.html in step with the home entry, and neutral (no canonical or robots tag that other routes would inherit)', () => {
    expect(indexHtml).toContain(`<title>${HOME_TITLE.replaceAll('&', '&amp;')}</title>`)
    expect(indexHtml).toContain(`content="${HOME_DESCRIPTION}"`)
    expect(indexHtml).not.toMatch(/rel="canonical"|name="robots"/)
  })
})

describe('preview images', () => {
  it('exist for every indexable page, and the default one exists', () => {
    expect(shareImages).toContain(DEFAULT_SHARE_IMAGE)
    for (const p of PAGES.filter((p) => p.index && p.image)) expect(shareImages, `${p.path} names ${p.image}`).toContain(p.image)
  })

  it('give every tool page its own image', () => {
    for (const p of PAGES.filter((p) => p.path.startsWith('/tools'))) expect(p.image, p.path).toBeDefined()
  })
})

describe('web server', () => {
  it('serves the prerendered file for a page and falls back to the shell', () => {
    expect(caddy).toContain('try_files /pages{path}.html /index.html')
    expect(caddy).toContain('rewrite * /pages/home.html')
  })
})

describe('home page structured data', () => {
  const graph = (PAGES.find((p) => p.path === '/')!.jsonLd!['@graph'] as Record<string, unknown>[])
  const app = graph.find((n) => n['@type'] === 'SoftwareApplication')!

  it('states the monthly price of every plan as plans.json gives it (which internal/plans keeps equal to the plans table)', () => {
    expect(PLAN_PRICES.map((p) => ({ code: p.code, name: p.name, cents: p.monthlyCents }))).toEqual(plans.map((p) => ({ code: p.code, name: p.name, cents: p.monthly_price_cents })))
    expect(app.offers).toEqual(PLAN_PRICES.map((p) => expect.objectContaining({ name: p.name, price: (p.monthlyCents / 100).toFixed(2), priceCurrency: 'USD' })))
  })

  it('names the same profiles as the site footer links to', () => {
    const footerLinks = [...footer.matchAll(/href: '(https:[^']+)'/g)].map((m) => m[1])
    expect(footerLinks.length).toBeGreaterThan(0)
    expect([...SOCIAL_PROFILES].sort()).toEqual(footerLinks.sort())
    expect(graph.find((n) => n['@type'] === 'Organization')!.sameAs).toEqual(SOCIAL_PROFILES)
  })
})

describe('comparison pages', () => {
  it('lists every /compare/ page in the footer’s Compare column, and nothing else', () => {
    expect(COMPARE_PAGES.map((p) => p.path).sort()).toEqual(PAGES.filter((p) => p.path.startsWith('/compare/')).map((p) => p.path).sort())
    expect(footer).toContain('COMPARE_PAGES.map')
  })

  it('quotes UptimeRobot’s prices as uptimerobotPrices.json gives them (which the import’s price comparison reads, kept equal by a Go test)', () => {
    const cents = (plan: string, monitors: number) => uptimeRobotPrices.plans.find((p) => p.plan === plan && p.monitors === monitors)?.monthly_cents
    expect(UPTIMEROBOT.checkedOn).toBe(uptimeRobotPrices.checked_on)
    expect(UPTIMEROBOT.sources.pricing).toBe(uptimeRobotPrices.source)
    expect(UPTIMEROBOT.solo.price10 * 100).toBe(cents('Solo', 10))
    expect(UPTIMEROBOT.solo.price50 * 100).toBe(cents('Solo', 50))
    expect(UPTIMEROBOT.team.price * 100).toBe(cents('Team', UPTIMEROBOT.team.monitors))
  })

  it('quotes Checkly’s prices as checklyPrices.json gives them (which the import’s price comparison reads, kept equal by a Go test)', () => {
    const starter = checklyPrices.plans.find((p) => p.plan === 'Starter')!
    const addon = (name: string) => checklyPrices.addons.find((a) => a.addon === name && a.tier === 'starter')?.monthly_cents
    expect(CHECKLY.checkedOn).toBe(checklyPrices.checked_on)
    expect(CHECKLY.sources.pricing).toBe(checklyPrices.source)
    expect(CHECKLY.starter.detect * 100).toBe(starter.monthly_cents)
    expect(CHECKLY.starter.uptimeMonitors).toBe(starter.uptime_monitors)
    expect(CHECKLY.starter.apiRuns).toBe(starter.api_runs)
    expect(CHECKLY.starter.communicate * 100).toBe(addon('communicate'))
    expect(CHECKLY.starter.resolve * 100).toBe(addon('resolve'))
    expect(CHECKLY.starter.prepaidPer10k * 100).toBe(checklyPrices.prepaid_per_10k_cents)
  })

  it('quotes HawkEye Pro’s monitor count from plans.json in the StatusCake answers', () => {
    const pro = plans.find((p) => p.code === 'pro')!
    expect(STATUSCAKE_FAQ[0].a).toContain(`against ${pro.max_monitors}`)
  })

  it('links the footer’s Compare column to the page of all comparisons, and lists each comparison in its structured data', () => {
    expect(footer).toContain('to="/compare"')
    const ld = PAGES.find((p) => p.path === '/compare')!.jsonLd!
    expect((ld.itemListElement as { url: string }[]).map((i) => i.url)).toEqual(COMPARE_PAGES.map((p) => `https://hawkeye.observer${p.path}`))
  })

  it('works out Monitor.io’s price from its per-monitor rate, and quotes HawkEye’s limits from plans.json', () => {
    const free = plans.find((p) => p.code === 'free')!
    const pro = plans.find((p) => p.code === 'pro')!
    expect(cronitorBusiness(50)).toBe(100)
    expect(cronitorBreakEven).toBe(9)
    expect(cronitorBusiness(cronitorBreakEven)).toBeLessThanOrEqual(pro.monthly_price_cents / 100)
    expect(cronitorBusiness(cronitorBreakEven + 1)).toBeGreaterThan(pro.monthly_price_cents / 100)
    expect(CRONITOR_FAQ.find((f) => f.q.includes('cheaper'))!.a).toContain(`up to ${pro.max_monitors} monitors`)
    expect(CRONITOR_FAQ.find((f) => f.q.includes('free plan'))!.a).toContain(`its ${free.max_monitors} monitors`)
  })

  it('calls Cronitor by its new name, Monitor.io, and keeps the old one where people search for it', () => {
    expect(COMPARE_PAGES.find((p) => p.path === '/compare/cronitor')!.competitor).toBe('Monitor.io')
    const page = PAGES.find((p) => p.path === '/compare/cronitor')!
    for (const text of [page.title, page.description]) expect(text).toMatch(/Monitor\.io.*formerly Cronitor/i)
    expect(PAGES.find((p) => p.path === '/compare')!.description).toContain('Monitor.io (formerly Cronitor)')
  })
})
