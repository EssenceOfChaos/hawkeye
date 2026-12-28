import { fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { DNS_RECORD_TYPES } from '../../api'
import { AuthProvider } from '../../AuthProvider'
import { PAGES } from '../../seo'
import { DocPage, DocsIndexPage } from './DocsPages'
import { DOC_GROUPS, DOCS } from './docs'
import { docSections } from './searchDocs'

vi.mock('../../analytics', () => ({ trackEvent: vi.fn(), trackPageView: vi.fn(), openCookieSettings: vi.fn(), initAnalytics: vi.fn(), analyticsEnabled: () => false, useConsent: () => ({}) }))
vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('{}', { status: 401, headers: { 'Content-Type': 'application/json' } }))))

const page = (node: React.ReactNode) => render(<MemoryRouter><AuthProvider>{node}</AuthProvider></MemoryRouter>)

describe('docs', () => {
  it('lists every article once on the index, under the menu’s groups', () => {
    page(<DocsIndexPage />)
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([...DOC_GROUPS, 'Can’t find an answer?'])
    for (const group of DOC_GROUPS) {
      const names = within(screen.getByRole('region', { name: group })).getAllByRole('heading', { level: 3 }).map((h) => h.textContent)
      expect(names).toEqual(DOCS.filter((d) => d.group === group).map((d) => d.title))
    }
    for (const d of DOCS) expect(screen.getByRole('link', { name: d.title })).toHaveAttribute('href', d.path)
    expect(screen.queryByRole('navigation', { name: 'Documentation' })).not.toBeInTheDocument() // the page is the menu
  })

  it('links from the index to sections that exist, and names the setup steps as the article does', () => {
    page(<DocsIndexPage />)
    const sections = new Map(docSections().map((s) => [s.to, s.heading]))
    const links = within(screen.getByRole('main')).getAllByRole('link').filter((l) => l.getAttribute('href')!.includes('#'))
    expect(links.length).toBeGreaterThanOrEqual(10)
    for (const l of links) expect(sections.has(l.getAttribute('href')!), l.getAttribute('href')!).toBe(true)
    const steps = within(screen.getByRole('list', { name: 'Setup steps' })).getAllByRole('link')
    expect(steps.map((l, i) => `${i + 1}. ${l.textContent}`)).toEqual([...sections].filter(([to, h]) => to.startsWith('/docs/getting-started#') && /^\d/.test(h!)).map(([, h]) => h))
  })

  it.each(DOCS.map((d) => d.path))('%s has a title and is indexed', (path) => {
    page(<DocPage path={path} />)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(DOCS.find((d) => d.path === path)!.title)
    expect(PAGES.find((p) => p.path === path)?.index).toBe(true)
  })

  it.each(DOCS.map((d) => d.path))('%s lists its own sections, in order, and says where it is', (path) => {
    page(<DocPage path={path} />)
    const main = within(screen.getByRole('main'))
    const listed = within(main.getByRole('navigation', { name: 'On this page' })).getAllByRole('link').map((l) => [l.getAttribute('href'), l.textContent])
    const headings = [...screen.getByRole('main').querySelectorAll('.docs-body :is(h2, h3)[id]')].map((h) => [`#${h.id}`, h.textContent])
    expect(listed).toEqual(headings)
    expect(listed.length).toBeGreaterThan(2)
    expect(main.getByRole('link', { name: 'Docs' })).toHaveAttribute('href', '/docs')
  })

  it('links to the articles before and after, and to none past the ends', () => {
    const around = (path: string) => {
      const { unmount } = page(<DocPage path={path} />)
      const links = within(screen.getByRole('navigation', { name: 'More articles' })).getAllByRole('link').map((l) => [l.textContent, l.getAttribute('href')])
      unmount()
      return links
    }
    expect(around(DOCS[0].path)).toEqual([[`Next${DOCS[1].title}`, DOCS[1].path]])
    expect(around(DOCS[1].path)).toEqual([[`Previous${DOCS[0].title}`, DOCS[0].path], [`Next${DOCS[2].title}`, DOCS[2].path]])
    expect(around(DOCS.at(-1)!.path)).toEqual([[`Previous${DOCS.at(-2)!.title}`, DOCS.at(-2)!.path]])
  })

  it('marks the section being read in the list as the page scrolls', () => {
    page(<DocPage path="/docs/webhooks" />)
    const tops: Record<string, number> = { add: -900, request: 40, events: 700 }
    for (const h of document.querySelectorAll<HTMLElement>('.docs-body h2')) h.getBoundingClientRect = () => ({ top: tops[h.id] ?? 2000 }) as DOMRect
    Object.defineProperty(document.documentElement, 'scrollHeight', { value: 5000, configurable: true })
    fireEvent.scroll(window)
    const nav = screen.getByRole('navigation', { name: 'On this page' })
    expect(within(nav).getByRole('link', { current: 'location' })).toHaveTextContent('What HawkEye sends')
    // At the end of the page a link to a short section can't scroll it to the top, so there is no scroll to follow.
    for (const h of document.querySelectorAll<HTMLElement>('.docs-body h2')) h.getBoundingClientRect = () => ({ top: { retries: 200, 'good-to-know': 500 }[h.id] ?? -900 }) as DOMRect
    Object.defineProperty(document.documentElement, 'scrollHeight', { value: 0, configurable: true })
    vi.stubGlobal('scrollY', 4000)
    window.location.hash = '#retries'
    fireEvent(window, new HashChangeEvent('hashchange'))
    expect(within(nav).getByRole('link', { current: 'location' })).toHaveTextContent('Answering, retries and duplicates')
    window.location.hash = ''
    vi.stubGlobal('scrollY', 0)
  })

  it.each(DOCS.map((d) => d.path))('%s has no paragraph or list item of more than 100 words', (path) => {
    page(<DocPage path={path} />)
    const long = [...document.querySelectorAll('.docs-body :is(p, li:not(:has(> p)))')].map((el) => el.textContent!.trim().split(/\s+/)).filter((w) => w.length > 100)
    expect(long.map((w) => `${w.length}: ${w.slice(0, 8).join(' ')}`)).toEqual([])
  })

  // JSX drops the space where a line ends next to a tag, which runs two words together.
  it.each(DOCS.map((d) => d.path))('%s keeps a space between bold words, links or code and the text around them', (path) => {
    page(<DocPage path={path} />)
    const glued = [...screen.getByRole('main').querySelectorAll('strong, code, em, a')].filter((el) =>
      (el.nextSibling instanceof Text && /^\p{L}/u.test(el.nextSibling.data)) || (el.previousSibling instanceof Text && /[\p{L},.:;]$/u.test(el.previousSibling.data)))
    expect(glued.map((el) => `${el.previousSibling?.textContent?.slice(-20) ?? ''}[${el.textContent}]${el.nextSibling?.textContent?.slice(0, 20) ?? ''}`)).toEqual([])
  })

  it('marks only the current article in the menu, and gives every link a decorative icon', () => {
    render(<MemoryRouter initialEntries={['/docs/alerts']}><AuthProvider><DocPage path="/docs/alerts" /></AuthProvider></MemoryRouter>)
    const nav = screen.getByRole('navigation', { name: 'Documentation' })
    const links = within(nav).getAllByRole('link')
    expect(links.map((l) => l.textContent)).toEqual(DOCS.map((d) => d.title))
    expect(links.filter((l) => l.classList.contains('d-menu-active')).map((l) => l.textContent)).toEqual(['Alerts'])
    expect(within(nav).getByRole('link', { current: 'page' })).toHaveTextContent('Alerts')
    for (const l of links) expect(l.querySelector('svg')).toHaveAttribute('aria-hidden', 'true')
  })

  it('tells a new user about cloning a monitor and resetting its stats', () => {
    page(<DocPage path="/docs/getting-started" />)
    expect(screen.getByRole('heading', { name: 'Copying a monitor and starting fresh' })).toBeInTheDocument()
    expect(screen.getByText(/Clone/)).toBeInTheDocument()
    expect(screen.getByText(/Reset stats/)).toBeInTheDocument()
  })

  it('says maintenance can start from a monitor’s menu', () => {
    page(<DocPage path="/docs/alerts" />)
    expect(screen.getByText(/from the monitor’s ⋯ menu/)).toBeInTheDocument()
  })

  it('explains both slow-response modes: slower than usual, and a threshold', () => {
    page(<DocPage path="/docs/alerts" />)
    expect(screen.getAllByText(/slower than usual/).length).toBeGreaterThan(0)
    expect(screen.getByText(/about 3 days/)).toBeInTheDocument()
    expect(screen.getByText(/the new normal/)).toBeInTheDocument()
  })

  it('names every record type a DNS monitor accepts', () => {
    page(<DocPage path="/docs/dns-monitoring" />)
    for (const t of DNS_RECORD_TYPES) expect(screen.getAllByText(new RegExp(`\\b${t}\\b`)).length).toBeGreaterThan(0)
  })

  it('gives the Jaeger trace link form, the documented query API, and says not to publish the health check', () => {
    page(<DocPage path="/docs/jaeger-monitoring" />)
    expect(screen.getByText('https://jaeger.example.com/trace/{trace_id}')).toBeInTheDocument()
    expect(screen.getByText('https://jaeger.example.com/api/v3/services')).toBeInTheDocument()
    expect(screen.getByText(/Don’t publish the health check on port 13133/)).toBeInTheDocument()
    expect(screen.getByText(/jaeger-es-index-cleaner:2\.23\.0 14/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Send HawkEye’s spans to your tracing' })).toBeInTheDocument()
    expect(screen.getByText(/on https port 443/)).toBeInTheDocument()
  })

  it('explains private locations: the agent, the allow list, offline handling and keys', () => {
    page(<DocPage path="/docs/private-locations" />)
    expect(screen.getAllByText(/ghcr\.io\/essenceofchaos\/hawkeye-agent:latest/).length).toBeGreaterThan(0)
    expect(screen.getByRole('heading', { name: 'Choose what the agent may reach' })).toBeInTheDocument()
    expect(screen.getByText(/169\.254\.0\.0\/16/)).toBeInTheDocument()
    expect(screen.getByText(/instead of\s+reporting your services as down/)).toBeInTheDocument()
    expect(screen.getByText(/Agent keys don’t expire unless you set a date/)).toBeInTheDocument()
    expect(screen.getByText(/cosign verify-blob/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Update the agent' })).toHaveAttribute('id', 'update')
    expect(screen.getByText(/docker rm -f hawkeye-agent/)).toBeInTheDocument()
  })

  it('lists the TCP ports and says port 25 is not offered', () => {
    page(<DocPage path="/docs/tcp-monitoring" />)
    for (const p of ['5432', '993', '3389', '25565']) expect(screen.getAllByText(new RegExp(`\\b${p}\\b`)).length).toBeGreaterThan(0)
    expect(screen.getByText(/Port 25 is not offered/)).toBeInTheDocument()
  })

  it('explains moving from UptimeRobot: the read-only key, what is left to do, and what does not move', () => {
    page(<DocPage path="/docs/move-from-uptimerobot" />)
    expect(screen.getByRole('heading', { level: 1, name: 'Move from UptimeRobot' })).toBeInTheDocument()
    expect(screen.getAllByText(/read-only API key/).length).toBeGreaterThan(0)
    expect(screen.getByRole('link', { name: 'Import from UptimeRobot' })).toHaveAttribute('href', '/monitors/import/uptimerobot')
    expect(screen.getByText(/then resume the monitor/)).toBeInTheDocument()
    expect(screen.getByText(/Maintenance windows need the Pro or Agency plan, and a status page on your own domain needs Agency/)).toBeInTheDocument()
    for (const t of [/ping address/, /unpublished/, /subscribers/, /uptime history/i, /24 hours/]) expect(screen.getAllByText(t).length).toBeGreaterThan(0)
  })

  it('explains moving from Checkly: which key, what is left to do, and what does not move', () => {
    page(<DocPage path="/docs/move-from-checkly" />)
    expect(screen.getByRole('heading', { level: 1, name: 'Move from Checkly' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Import from Checkly' })).toHaveAttribute('href', '/monitors/import/checkly')
    expect(screen.getByText(/Delete the key in Checkly when you’re done/)).toBeInTheDocument()
    expect(screen.getByText(/Checkly doesn’t share the value of a secret, so a monitor that uses one arrives paused/)).toBeInTheDocument()
    for (const t of [/ping address/, /Browser, Playwright and multi-step checks/, /never in the chat/, /check history/, /24 hours/]) expect(screen.getAllByText(t).length).toBeGreaterThan(0)
  })

  it('tells Claude users they can move from UptimeRobot, with the key pasted on HawkEye’s page', () => {
    page(<DocPage path="/docs/claude" />)
    expect(screen.getAllByRole('link', { name: 'move from UptimeRobot' })[0]).toHaveAttribute('href', '/docs/move-from-uptimerobot')
    expect(screen.getAllByRole('link', { name: 'Checkly' })[0]).toHaveAttribute('href', '/docs/move-from-checkly')
  })

  it('explains asking Claude to move from UptimeRobot', () => {
    page(<DocPage path="/docs/move-from-uptimerobot" />)
    expect(screen.getByRole('heading', { name: 'Or ask Claude' })).toBeInTheDocument()
    expect(screen.getByText(/never in the chat/)).toBeInTheDocument()
  })

  it('shows the heartbeat ping forms the API accepts', () => {
    page(<DocPage path="/docs/cron-job-monitoring" />)
    expect(screen.getAllByText(/\/fail/).length).toBeGreaterThan(0)
    expect(screen.getByText(/0 2 \* \* \* \/usr\/local\/bin\/backup\.sh; curl .*\/\$\?/)).toBeInTheDocument()
  })
})
