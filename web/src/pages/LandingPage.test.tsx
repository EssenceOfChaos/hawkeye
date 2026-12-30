import { render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { STATUS_URL } from '../brand'
import { PAGES } from '../seo'
import { LandingPage } from './LandingPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const plans = [
  { code: 'free', name: 'Free', monthly_price_cents: 0, max_monitors: 5, minimum_check_interval_seconds: 300, history_retention_days: 7, max_domains: 3, max_team_members: 1 },
  { code: 'pro', name: 'Pro', monthly_price_cents: 1900, max_monitors: 50, minimum_check_interval_seconds: 60, history_retention_days: 90, max_domains: 25, max_team_members: 3 },
]

function renderLanding(fetchImpl: (url: string) => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn(fetchImpl))
  return render(
    <MemoryRouter>
      <AuthProvider>
        <LandingPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('LandingPage', () => {
  it('mentions private locations only when a plan includes them', async () => {
    const { unmount } = renderLanding((url) => (url.includes('/plans') ? json(200, { plans }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    await screen.findByText('50 monitors')
    // The page starts from the built-in plans (which include private locations), then shows what the API sent.
    await waitFor(() => expect(screen.queryByText(/behind your firewall/)).not.toBeInTheDocument())
    unmount()
    const withPrivate = [plans[0], { ...plans[1], max_private_locations: 1 }]
    renderLanding((url) => (url.includes('/plans') ? json(200, { plans: withPrivate }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    expect(await screen.findByText('Services behind your firewall, on Pro and Agency')).toBeInTheDocument()
    expect(screen.getByText('1 private location inside your network')).toBeInTheDocument() // on the Pro card
    expect(screen.queryByRole('button', { name: 'Get notified about Private locations' })).not.toBeInTheDocument()
  })

  it('advertises team seats only on plans that add some, with the number from the plans table', async () => {
    const withSeats = [plans[0], plans[1], { code: 'agency', name: 'Agency', monthly_price_cents: 5900, max_monitors: 200, minimum_check_interval_seconds: 60, history_retention_days: 365, max_domains: 100, max_team_members: 5 }]
    renderLanding((url) => (url.includes('/plans') ? json(200, { plans: withSeats }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    await screen.findByText('200 monitors')
    const cards = document.querySelector('ul.plans') as HTMLElement
    expect(within(cards).getAllByText(/team members/).map((e) => e.textContent)).toEqual(['3 team members, with two-factor sign-in you can require', '5 team members'])
    expect([...cards.querySelectorAll('.plan-plus')].map((e) => e.textContent)).toEqual(['Everything in Free, plus:', 'Everything in Pro, plus:'])
  })

  it('lists reports on a plan only when that plan includes them', async () => {
    const withReports = [
      plans[0],
      { ...plans[1], reports_enabled: true },
      { code: 'agency', name: 'Agency', monthly_price_cents: 5900, max_monitors: 200, minimum_check_interval_seconds: 60, history_retention_days: 365, max_domains: 100, reports_enabled: true, branded_reports_enabled: true },
    ]
    renderLanding((url) => (url.includes('/plans') ? json(200, { plans: withReports }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    await screen.findByText('200 monitors')
    // Each card names only what its plan adds: Pro adds reports, Agency adds the branding on them.
    const cards = document.querySelector('ul.plans') as HTMLElement
    expect(within(cards).getAllByText('Monthly PDF uptime reports')).toHaveLength(1)
    expect(within(cards).getAllByText('Reports with your name and logo')).toHaveLength(1)
  })

  it('shows the brand, pricing from the API and honest availability labels', async () => {
    renderLanding((url) =>
      url.includes('/plans') ? json(200, { plans }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }),
    )
    expect(screen.getAllByRole('img', { name: 'HawkEye' }).length).toBeGreaterThan(0)
    expect(await screen.findByText('50 monitors')).toBeInTheDocument()
    expect(within(document.querySelector('ul.plans') as HTMLElement).getByText('$19')).toBeInTheDocument()
    // Paid checkout is not built yet, so the page must not pretend it is.
    expect(screen.getByRole('button', { name: /open soon/i })).toBeDisabled()
    expect(screen.getAllByRole('link', { name: 'Create free account' }).length).toBeGreaterThan(0)
    // Features that are not built (CSV exports, priority support, SMS) must not be advertised, and neither may team seats on Free, which is for one person.
    expect(screen.queryByText(/priority support|csv export/i)).not.toBeInTheDocument()
    expect(document.querySelector('ul.plans > li')).toHaveTextContent('5 monitors')
    expect(document.querySelector('ul.plans > li')).not.toHaveTextContent(/team members/)
    expect(screen.getByRole('heading', { level: 1, name: 'Know your site is down before your customers do' })).toBeInTheDocument()
  })

  it('offers real upgrade links once billing is enabled', async () => {
    renderLanding((url) =>
      url.includes('/plans') ? json(200, { plans, billing_enabled: true }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }),
    )
    expect(await screen.findByRole('link', { name: 'Start with Pro' })).toHaveAttribute('href', '/register')
    expect(screen.queryByRole('button', { name: /open soon/i })).not.toBeInTheDocument()
  })

  it('sets up in three steps, with importing an API as another way to do the first', () => {
    renderLanding(() => json(200, { plans: [] }))
    const steps = within(screen.getByRole('heading', { name: 'Start monitoring your website in a few clicks.' }).closest('section')!).getAllByRole('listitem')
    expect(steps.map((s) => within(s).getByRole('heading').textContent)).toEqual(['01 Enter your domain', '02 Choose where alerts go', '03 Get back to work'])
    expect(steps[0]).toHaveTextContent(/OpenAPI, Swagger or Postman/)
  })

  it('never words the free plan like a trial that runs out', async () => {
    renderLanding((url) => (url.includes('/plans') ? json(200, { plans, billing_enabled: true }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    await screen.findByText('50 monitors')
    expect(document.body).not.toHaveTextContent(/start (monitoring )?(for )?free|free trial/i)
    const freeCard = screen.getByRole('heading', { name: 'Free', level: 3 }).closest('.plan')!
    expect(within(freeCard as HTMLElement).getByRole('link', { name: 'Create free account' })).toHaveAttribute('href', '/register')
  })

  it('shows the plans on its first render, before the API answers, so the prerendered page and crawlers get them too', () => {
    renderLanding(() => new Promise<Response>(() => {}))
    const cards = document.querySelector('ul.plans') as HTMLElement
    expect(within(cards).getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual(['Free', 'Pro', 'Agency'])
    expect(within(cards).getByText('200 monitors')).toBeInTheDocument()
    expect(screen.queryByRole('status', { name: 'Loading plans' })).not.toBeInTheDocument()
  })

  it('leaves the full comparison to the pricing page, and links there', () => {
    renderLanding(() => json(200, { plans: [] }))
    const pricing = within(document.querySelector('#pricing-h')!.closest('section')!)
    expect(pricing.queryByRole('table')).not.toBeInTheDocument()
    expect(pricing.getByRole('link', { name: 'Compare the plans in full' })).toHaveAttribute('href', '/pricing')
  })

  it('keeps the built-in plans when pricing cannot be loaded', async () => {
    renderLanding(() => Promise.reject(new Error('offline')))
    await new Promise((r) => setTimeout(r, 0))
    const freeCard = screen.getByRole('heading', { name: 'Free', level: 3 }).closest('.plan') as HTMLElement
    expect(within(freeCard).getByRole('link', { name: 'Create free account' })).toHaveAttribute('href', '/register')
    expect(screen.getByRole('heading', { name: 'Agency', level: 3 })).toBeInTheDocument()
  })

  it('marks its main content, with the header and footer outside it', async () => {
    renderLanding(() => json(200, { plans, billing_enabled: false }))
    const main = await screen.findByRole('main')
    expect(main).toContainElement(screen.getByRole('heading', { level: 1 }))
    expect(main).not.toContainElement(screen.getByRole('contentinfo'))
  })

  it('gives each art panel its own background', async () => {
    renderLanding(() => json(200, { plans, billing_enabled: false }))
    await screen.findByRole('heading', { name: 'Just ask.' })
    const art = [...document.querySelectorAll<HTMLImageElement>('.showcase-bg')].map((i) => i.src)
    expect(art).toHaveLength(2)
    expect(new Set(art).size).toBe(2)
  })

  it('shows the dashboard once, in “See it in action”', () => {
    renderLanding(() => json(200, { plans: [] }))
    const shots = screen.getAllByRole('img', { name: /HawkEye dashboard/ })
    expect(shots).toHaveLength(1)
    expect(shots[0].closest('section')).toBe(screen.getByRole('heading', { name: 'See it in action.' }).closest('section'))
  })

  it('shows a sample incident in the hero: confirmed by a second failure, its cause labeled as AI analysis that may be wrong', () => {
    renderLanding(() => json(200, { plans: [] }))
    const sample = screen.getByText(/^Sample incident\./).closest('figure')!
    expect(within(sample).getAllByRole('listitem').map((li) => li.querySelector('.incident-time')?.textContent)).toEqual(['2:14:00', '2:20:00', '2:20:15'])
    expect(within(sample).getByText('Fails again, so the outage is confirmed')).toBeInTheDocument()
    expect(sample.querySelector('figcaption')).toHaveTextContent('Sample incident. The cause is optional AI analysis, which may be wrong.')
  })

  it('promises the likely cause only where it says the analysis is optional', () => {
    renderLanding(() => json(200, { plans: [] }))
    const intro = screen.getByText(/^HawkEye runs deep health checks/)
    for (const what of [/uptime/, /APIs/, /cron jobs/, /DNS/, /SSL certificate/, /domain registration/]) expect(intro).toHaveTextContent(what)
    expect(intro).not.toHaveTextContent(/cause/)
  })

  it('decorative feature icons are hidden from assistive technology', () => {
    const { container } = renderLanding(() => json(200, { plans: [] }))
    const icons = container.querySelectorAll('.feature img')
    expect(icons.length).toBeGreaterThanOrEqual(6)
    icons.forEach((img) => expect(img).toHaveAttribute('alt', ''))
  })

  it('groups the features in six cards, each with its own icon, and still names every one', async () => {
    const { container } = renderLanding(() => json(200, { plans: [{ code: 'pro', max_regions: 3, max_private_locations: 1 }] }))
    await screen.findByText(/behind your firewall/)
    const groups = container.querySelector<HTMLElement>('.feature-groups')!
    expect(within(groups).getAllByRole('heading', { level: 3 })).toHaveLength(6)
    const icons = [...groups.querySelectorAll('img')].map((img) => img.getAttribute('src'))
    expect(new Set(icons).size).toBe(6)
    for (const list of groups.querySelectorAll('.feature-points')) expect(list.children.length).toBeLessThanOrEqual(4)
    for (const what of [/OpenAPI/, /multi-step/i, /response times/i, /cron jobs/i, /TCP ports/, /firewall/, /SSL certificate/, /domain/i, /DNS record/, /PagerDuty/, /maintenance windows/i,
      /several locations/i, /status pages/i, /PDF reports/, /uptime badges/i, /likely cause/i, /Claude Code/, /Codex/]) expect(groups).toHaveTextContent(what)
  })

  it('mentions several locations only when a plan offers them', async () => {
    const { container } = renderLanding((url) => (url.includes('/plans') ? json(200, { plans }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    await screen.findByText('50 monitors')
    expect(container.querySelector('.feature-groups')).not.toHaveTextContent(/several locations/i)
  })

  it('answers ten questions, and points to the docs and a person for the rest', () => {
    const { container } = renderLanding(() => json(200, { plans: [{ code: 'pro', max_regions: 3, max_private_locations: 1 }] }))
    expect(container.querySelectorAll('.faq details')).toHaveLength(10)
    const section = screen.getByRole('heading', { name: 'Website monitoring questions, answered' }).closest('section')!
    expect(within(section).getByRole('link', { name: 'docs' })).toHaveAttribute('href', '/docs')
    expect(within(section).getByRole('link', { name: 'ask us' })).toHaveAttribute('href', '/contact')
  })

  it('gives every audience card its own icon', () => {
    const { container } = renderLanding(() => json(200, { plans: [] }))
    const icons = Array.from(container.querySelectorAll('.audiences .feature img')).map((img) => img.getAttribute('src'))
    expect(icons).toHaveLength(4)
    expect(new Set(icons).size).toBe(4)
    expect(container.querySelectorAll('.audience-head img + h3')).toHaveLength(4) // the name sits beside its icon
  })

  it('social icons link to the HawkEye accounts in a new tab', () => {
    renderLanding(() => json(200, { plans: [] }))
    const expected = {
      X: 'https://x.com/HawkEyeOnX',
      Bluesky: 'https://bsky.app/profile/hawkeye-observer.bsky.social',
      Facebook: 'https://www.facebook.com/people/HawkEye/61595561066921/',
      LinkedIn: 'https://www.linkedin.com/company/hawkeye-observer/',
      Telegram: 'https://t.me/hawkeye_community',
    }
    for (const [name, href] of Object.entries(expected)) {
      const link = screen.getByRole('link', { name: `HawkEye on ${name}` })
      expect(link).toHaveAttribute('href', href)
      expect(link).toHaveAttribute('target', '_blank')
      expect(link).toHaveAttribute('rel', expect.stringContaining('noopener'))
    }
  })

  it('footer links to the free tools, in the Product column, for everyone', async () => {
    renderLanding((url) =>
      url.includes('/plans') ? json(200, { plans: [] }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }),
    )
    const product = within(screen.getByRole('contentinfo')).getByRole('navigation', { name: 'Product' })
    expect(within(product).getByRole('link', { name: 'Free tools' })).toHaveAttribute('href', '/tools')
  })

  it('footer offers sign up and log in only to visitors who are not signed in', async () => {
    renderLanding((url) =>
      url.includes('/plans') ? json(200, { plans: [] }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }),
    )
    const footer = screen.getByRole('contentinfo')
    expect(await within(footer).findByRole('link', { name: 'Sign up' })).toBeInTheDocument()
    expect(within(footer).getByRole('link', { name: 'Sign in' })).toBeInTheDocument()
  })

  it('footer hides sign up and log in for a signed-in user', async () => {
    const me = { user: { id: 'u', email: 'a@b.co', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [] }
    renderLanding((url) => (url.includes('/plans') ? json(200, { plans: [] }) : json(200, me)))
    const footer = screen.getByRole('contentinfo')
    expect(await within(footer).findByRole('link', { name: 'Dashboard' })).toBeInTheDocument()
    expect(within(footer).queryByRole('link', { name: 'Sign up' })).not.toBeInTheDocument()
    expect(within(footer).queryByRole('link', { name: 'Sign in' })).not.toBeInTheDocument()
  })

  it('advertises what the product really does: website and API checks and SSL certificate warnings, on every plan', async () => {
    renderLanding((url) =>
      url.includes('/plans') ? json(200, { plans }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }),
    )
    await screen.findByText('50 monitors')
    expect(screen.getByRole('heading', { name: 'Websites and APIs' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Certificates, domains and DNS' })).toBeInTheDocument()
    // Said once under the cards, so visitors can see they are not paid extras.
    const included = screen.getByRole('heading', { name: 'Every plan includes' }).parentElement!
    expect(within(included).getByText('Website, API, cron job and DNS monitoring')).toBeInTheDocument()
    expect(within(included).getByText('SSL certificate and domain expiry warnings')).toBeInTheDocument()
    expect(screen.getByText(/SMS is not available yet/)).toBeInTheDocument()
    expect(screen.getByText('Does HawkEye warn me before my SSL certificate or domain expires?')).toBeInTheDocument()
    expect(screen.getByText(/Can I monitor an API\?/)).toBeInTheDocument()
  })

  it('advertises domain expiry warnings, and is honest that not every registry shares the date', async () => {
    renderLanding((url) =>
      url.includes('/plans') ? json(200, { plans }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }),
    )
    await screen.findByText('50 monitors')
    expect(screen.getByText(/Not every registry shares this date/)).toBeInTheDocument()
    expect(screen.getByText('SSL certificate and domain expiry warnings')).toBeInTheDocument()
  })

  it('shows what is coming after the plans, so nobody reads it as part of them', () => {
    renderLanding(() => json(200, { plans: [] }))
    const order = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    expect(order.indexOf('Coming soon')).toBe(order.indexOf('Free website monitoring, with room to grow.') + 1)
  })

  it('ends with Scout and a way to start', () => {
    renderLanding((url) => (url.includes('/plans') ? json(200, { plans: [] }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    const last = screen.getAllByRole('heading', { level: 2 }).at(-1)!
    expect(last).toHaveTextContent('Scout will take it from here.')
    const section = last.closest('section')!
    expect(section.querySelector('.scout')).toHaveAttribute('aria-hidden', 'true')
    expect(within(section).getByRole('link', { name: 'Create free account' })).toHaveAttribute('href', '/register')
    expect(within(section).getByRole('link', { name: 'Check my site first' })).toHaveAttribute('href', '#home-domain')
  })

  it('leaves the dashboard and incident tracking out of the feature list', () => {
    renderLanding(() => json(200, { plans: [] }))
    expect(screen.queryByRole('heading', { name: 'One dashboard, clear reports' })).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Incident tracking' })).not.toBeInTheDocument()
  })

  it('puts the no-false-alarms message and the early warnings in one section above the feature list, each something HawkEye really does', () => {
    renderLanding(() => json(200, { plans: [] }))
    const heading = screen.getByRole('heading', { name: 'Fewer false alarms. Earlier warnings.' })
    const features = screen.getByRole('heading', { name: 'Website monitoring, and everything behind it.' })
    expect(heading.compareDocumentPosition(features) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    const section = heading.closest('section')!
    expect(within(section).getByRole('heading', { name: 'A failed check is not an incident' })).toBeInTheDocument()
    expect(within(section).getByText(/checked again 15 seconds later, and a site counts as offline only when that fails too/)).toBeInTheDocument()
    expect(within(section).getByText(/own connection is down/)).toBeInTheDocument()
    expect(within(section).getByText(/one message saying what they share, and a flapping site one alert/)).toBeInTheDocument()
    expect(within(section).getByRole('heading', { name: 'Hear about problems before they become outages' })).toBeInTheDocument()
    const warnings = [...section.querySelectorAll('li strong')].map((e) => e.textContent)
    expect(warnings).toEqual(['Expiring certificates and domains.', 'Slowdowns.', 'DNS changes.'])
    expect(within(section).getByText(/When a site stays slower than usual, or than your limit/)).toBeInTheDocument()
  })

  it('shows AI root cause analysis with sample data, and only what the analysis really returns', () => {
    renderLanding(() => json(200, { plans: [] }))
    const section = screen.getByRole('heading', { name: 'Root cause, not just alerts.' }).closest('section')!
    expect(within(section).getByText(/Likely cause:/)).toBeInTheDocument()
    expect(within(section).getByText(/First thing to check:/)).toBeInTheDocument()
    expect(within(section).getByText(/may be wrong. Shown with sample data./)).toBeInTheDocument()
    expect(within(section).queryByRole('button')).not.toBeInTheDocument() // no actions HawkEye does not take, such as rolling back
  })

  it('keeps AI analysis and Claude in the feature list, saying what their panels do not', () => {
    const { container } = renderLanding(() => json(200, { plans: [] }))
    const card = screen.getByRole('heading', { name: 'AI analysis and assistants' }).closest('li')!
    expect(container.querySelector('.feature-groups')).toContainElement(card)
    expect(within(card).getByText(/never your addresses, credentials or page content/)).toBeInTheDocument()
    expect(within(card).getByText(/Claude Code plugin find what to monitor/)).toBeInTheDocument()
  })

  it('gives each plan a one-line description that names no unbuilt feature', async () => {
    const all = [
      ...plans,
      { code: 'agency', name: 'Agency', monthly_price_cents: 5900, max_monitors: 200, minimum_check_interval_seconds: 60, history_retention_days: 365 },
    ]
    const { container } = renderLanding((url) =>
      url.includes('/plans') ? json(200, { plans: all, billing_enabled: true }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }),
    )
    expect(await screen.findByText(/Everything you need to watch a personal site/)).toBeInTheDocument()
    expect(screen.getByText(/Faster checks and deeper history/)).toBeInTheDocument()
    expect(screen.getByText(/Room for many client websites/)).toBeInTheDocument()
    const taglines = [...container.querySelectorAll('.plan-tagline')].map((e) => e.textContent).join(' ')
    expect(taglines).not.toMatch(/team|branded|priority|sms|csv|export/i)
  })

  it('shows HawkEye answering in an AI assistant with its real tools, labeled as sample data, with links to set it up', () => {
    renderLanding(() => json(200, { plans: [] }))
    const section = screen.getByRole('heading', { name: 'Just ask.' }).closest('section')!
    const chips = [...section.querySelectorAll('.showcase-chips li')].map((e) => e.textContent)
    expect(chips).toEqual(['Claude', 'Claude Code', 'Codex', 'MCP server'])
    const tools = [...section.querySelectorAll('.chat-tool')].map((e) => e.textContent?.replace('▸ ', ''))
    expect(tools).toEqual(['get_incident', 'get_uptime', 'create_monitor'])
    expect(within(section).getByText('Shown with sample data.')).toBeInTheDocument()
    expect(within(section).getByRole('link', { name: 'Set up with Claude' })).toHaveAttribute('href', '/docs/claude')
    expect(within(section).getByRole('link', { name: 'Set up with Codex' })).toHaveAttribute('href', '/docs/codex')
  })

  it('says in the Claude FAQ answer that Claude can move an UptimeRobot account', () => {
    renderLanding(() => json(200, { plans: [] }))
    expect(screen.getByText(/move your monitors from UptimeRobot/)).toBeInTheDocument()
  })

  it('leaves moving from UptimeRobot to the comparison page’s FAQ', () => {
    renderLanding(() => json(200, { plans: [] }))
    expect(screen.queryByText('Can I move my monitors from UptimeRobot?')).not.toBeInTheDocument()
  })

  it('says in the FAQ that page text matches exactly unless the check ignores capital letters', () => {
    renderLanding(() => json(200, { plans: [] }))
    expect(screen.getByText(/Text matches exactly, capital letters included, unless you tick “Ignore case” beside it/)).toBeInTheDocument()
  })

  it('shows real product screens, labeled as sample data, before the AI assistant section', () => {
    const { container } = renderLanding(() => json(200, { plans: [] }))
    const demo = screen.getByRole('heading', { name: 'See it in action.' })
    const agents = screen.getByRole('heading', { name: 'Just ask.' })
    expect(demo.compareDocumentPosition(agents) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(within(demo.closest('section')!).getByText(/shown with sample data/)).toBeInTheDocument()
    const shots = [...container.querySelectorAll('.shot img')]
    expect(shots).toHaveLength(3)
    shots.forEach((img) => {
      expect(img.getAttribute('alt')).toMatch(/sample data/i)
      expect(img).toHaveAttribute('width')
      expect(img).toHaveAttribute('height') // reserved space, so the page does not jump while they load
      expect(img).toHaveAttribute('loading', 'lazy')
    })
  })

  it('leads from each feature card to the page that says more', () => {
    const { container } = renderLanding((url) => (url.includes('/plans') ? json(200, { plans: [] }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    const links = [...container.querySelectorAll('.feature-groups > li')].map((card) => within(card as HTMLElement).getByRole('link').getAttribute('href'))
    expect(links).toEqual(['/docs/api-workflows', '/cron-job-monitoring', '/docs/dns-monitoring', '/docs/alerts', STATUS_URL, '/docs/claude'])
  })

  it('links to the free tools, the comparisons and the guides for moving monitors over', () => {
    renderLanding((url) => (url.includes('/plans') ? json(200, { plans: [] }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    const tools = screen.getByRole('heading', { name: 'Check one thing now, free' }).parentElement!
    const toolLinks = within(tools).getAllByRole('link').map((l) => l.getAttribute('href'))
    expect(toolLinks.at(-1)).toBe('/tools')
    expect(toolLinks).toHaveLength(7)
    for (const href of toolLinks) expect(PAGES.find((p) => p.path === href)?.index).toBe(true)
    const compare = screen.getByRole('heading', { name: 'Compare website monitoring tools' }).parentElement!
    expect(within(compare).getAllByRole('link').map((l) => l.getAttribute('href'))).toEqual(['/compare', '/docs/move-from-uptimerobot', '/docs/move-from-checkly'])
  })

  it('keeps every setup step, FAQ paragraph and security point short enough to scan', () => {
    const { container } = renderLanding((url) => (url.includes('/plans') ? json(200, { plans: [] }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    const words = (e: Element) => e.textContent!.trim().split(/\s+/).length
    for (const p of container.querySelectorAll('.steps p')) expect(words(p), p.textContent!).toBeLessThanOrEqual(20)
    for (const p of container.querySelectorAll('.faq p')) expect(words(p), p.textContent!).toBeLessThanOrEqual(50)
    const safe = screen.getByRole('heading', { name: 'Built to be safe' }).closest('section')!
    expect(within(safe).getAllByRole('listitem')).toHaveLength(4)
  })
})
