import { describe, expect, it } from 'vitest'
import app from './App.tsx?raw'
import caddy from '../../deploy/Caddyfile?raw'
import indexHtml from '../index.html?raw'
import robots from '../public/robots.txt?raw'
import footer from './components/SiteFooter.tsx?raw'
import { DEFAULT_SHARE_IMAGE, HOME_DESCRIPTION, HOME_TITLE, PAGES, PLAN_PRICES, SOCIAL_PROFILES, STATIC_PAGES } from './seo'

// The database migrations, in the order they run: the plans table there sets what each plan costs.
const migrations = Object.entries(import.meta.glob<string>('../../migrations/*.up.sql', { query: '?raw', import: 'default', eager: true }))
  .sort(([a], [b]) => a.localeCompare(b))
  .map(([, sql]) => sql)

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
    expect(PAGES.filter((p) => p.index).map((p) => p.path)).toEqual(['/', '/tools', '/tools/is-website-down', '/tools/ssl-certificate-checker', '/tools/uptime-sla-calculator', '/tools/downtime-cost-calculator', '/docs', '/docs/getting-started', '/docs/cron-job-monitoring', '/docs/api-workflows', '/docs/dns-monitoring', '/docs/status-page-domains', '/docs/alerts', '/docs/claude', '/docs/codex', '/docs/deploys', '/docs/api', '/about', '/cron-job-monitoring', '/elixir', '/contact', '/privacy', '/terms'])
  })

  it('reaches every prerendered page through the web server (a page the Caddyfile calls unknown would 404)', () => {
    for (const p of STATIC_PAGES) expect(p.path === '/' || caddyPattern.test(p.path), p.path).toBe(true)
  })

  it('lets crawlers fetch what the public pages render from (the pricing cards), and nothing else of the API', () => {
    // Google applies the longest matching rule, and Allow wins a tie. It obeys robots.txt for the requests a page makes while it renders it, so a
    // blocked /api/v1/plans showed crawlers "Pricing is temporarily unavailable" in place of the plans.
    const rules = [...robots.matchAll(/^(Allow|Disallow):\s*(\S+)/gm)].map((m) => ({ allow: m[1] === 'Allow', path: m[2] }))
    const allowed = (url: string) => {
      const hits = rules.filter((r) => url.startsWith(r.path)).sort((a, b) => b.path.length - a.path.length || Number(b.allow) - Number(a.allow))
      return hits.length === 0 || hits[0].allow
    }
    expect(allowed('/api/v1/plans')).toBe(true)
    for (const blocked of ['/api/v1/auth/me', '/api/v1/monitors', '/api/v1/plansx', '/api/v1/tools/ssl-check']) {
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

  it('states the monthly price of every plan as the plans table sets it', () => {
    // Replays every statement that sets a monthly price: the first INSERT, then any UPDATE. Every other mention of the column (bar its
    // definition) is counted, so a migration that sets a price some other way fails here instead of being skipped.
    const prices = new Map<string, number>()
    let read = 0
    let mentions = 0
    for (const sql of migrations) {
      mentions += sql.replace(/^\s*monthly_price_cents\s+integer.*$/gm, '').match(/monthly_price_cents/g)?.length ?? 0
      for (const insert of sql.matchAll(/INSERT INTO plans \(code, name, monthly_price_cents[^)]*\)\s*VALUES([\s\S]*?);/g)) {
        read++
        for (const row of insert[1].matchAll(/\(\s*'(\w+)',\s*'[^']*',\s*(\d+)/g)) prices.set(row[1], Number(row[2]))
      }
      for (const update of sql.matchAll(/UPDATE plans SET monthly_price_cents\s*=\s*(\d+) WHERE code\s*=\s*'(\w+)'/g)) {
        read++
        prices.set(update[2], Number(update[1]))
      }
    }
    expect(read, 'a migration sets a plan price in a way this test does not read').toBe(mentions)
    expect(Object.fromEntries(PLAN_PRICES.map((p) => [p.code, p.monthlyCents]))).toEqual(Object.fromEntries(prices))
    expect(app.offers).toEqual(PLAN_PRICES.map((p) => expect.objectContaining({ name: p.name, price: (p.monthlyCents / 100).toFixed(2), priceCurrency: 'USD' })))
  })

  it('names the same profiles as the site footer links to', () => {
    const footerLinks = [...footer.matchAll(/href: '(https:[^']+)'/g)].map((m) => m[1])
    expect(footerLinks.length).toBeGreaterThan(0)
    expect([...SOCIAL_PROFILES].sort()).toEqual(footerLinks.sort())
    expect(graph.find((n) => n['@type'] === 'Organization')!.sameAs).toEqual(SOCIAL_PROFILES)
  })
})
