import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { MonitoringLandingPage } from './MonitoringLandingPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const plans = [
  { code: 'free', name: 'Free', monthly_price_cents: 0, max_monitors: 5, minimum_check_interval_seconds: 300, history_retention_days: 7 },
  { code: 'pro', name: 'Pro', monthly_price_cents: 1900, max_monitors: 50, minimum_check_interval_seconds: 60, history_retention_days: 90, max_regions: 3 },
]

function renderPage(fetchImpl: (url: string) => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn(fetchImpl))
  return render(
    <MemoryRouter>
      <AuthProvider>
        <MonitoringLandingPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const anonymous = (url: string) => (url.includes('/plans') ? json(200, { plans }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }))

describe('MonitoringLandingPage', () => {
  it('leads with the campaign headline and one clear call to action to sign up', async () => {
    renderPage(anonymous)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Know Before Your Customers Do.')
    // The same words as on the Free plan's card, so the page asks for one thing.
    expect((await screen.findAllByRole('link', { name: 'Create free account' })).length).toBeGreaterThanOrEqual(3)
    for (const link of screen.getAllByRole('link', { name: 'Create free account' })) expect(link).toHaveAttribute('href', '/register')
    expect(screen.getByRole('link', { name: 'See pricing' })).toHaveAttribute('href', '#pricing-h')
    expect(screen.getAllByText(/No credit card required/).length).toBeGreaterThan(0)
  })

  it('marks its main content, with the header and footer outside it', () => {
    renderPage(anonymous)
    const main = screen.getByRole('main')
    expect(main).toContainElement(screen.getByRole('heading', { level: 1 }))
    expect(main).not.toContainElement(screen.getByRole('contentinfo'))
    expect(main).not.toContainElement(screen.getByRole('banner'))
  })

  it('leaves out the sign-up note for someone who is signed in', async () => {
    renderPage((url) => (url.includes('/plans') ? json(200, { plans })
      : json(200, { user: { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [{ id: 'o', name: 'Org', role: 'owner' }] })))
    expect((await screen.findAllByRole('link', { name: 'Open dashboard' })).length).toBeGreaterThan(1)
    expect(screen.queryByText(/No credit card required · /)).not.toBeInTheDocument()
  })

  it('says what HawkEye watches in six short cards, under a heading', () => {
    renderPage(anonymous)
    const section = screen.getByRole('heading', { level: 2, name: 'What HawkEye watches for you' }).closest('section')!
    const cards = [...section.querySelectorAll('li.feature')]
    expect(cards.map((c) => c.querySelector('h3')?.textContent)).toEqual([
      'Websites and APIs', 'Response times', 'Cron jobs', 'SSL and domain expiry', 'Alerts where you work', 'Status pages'])
    for (const c of cards) {
      const words = c.querySelector('p')!.textContent!.split(/\s+/).length
      expect(words, c.textContent!).toBeGreaterThanOrEqual(10)
      expect(words, c.textContent!).toBeLessThanOrEqual(20)
    }
  })

  it('answers the last questions before signing up, without leading off the page', () => {
    renderPage(anonymous)
    const section = screen.getByRole('heading', { name: 'Before you sign up' }).closest('section')!
    const answers = [...section.querySelectorAll('details')]
    expect(answers).toHaveLength(4)
    for (const a of answers) expect(a.querySelector('.d-collapse-content')!.textContent!.split(/\s+/).length).toBeLessThanOrEqual(50)
    expect(within(section).queryByRole('link')).not.toBeInTheDocument()
  })

  it('shows the three audiences, each with its own decorative icon', () => {
    renderPage(anonymous)
    const section = screen.getByRole('heading', { name: /keep the web running/ }).closest('section')!
    const cards = [...section.querySelectorAll('li.feature')]
    expect(cards.map((c) => c.querySelector('h3')?.textContent)).toEqual(['Freelancers', 'Web agencies', 'Business owners'])
    const icons = cards.map((c) => c.querySelector('img'))
    for (const img of icons) expect(img, 'every audience card has an icon').not.toBeNull()
    for (const img of icons) expect(img).toHaveAttribute('alt', '') // decorative: the heading says it
    expect(new Set(icons.map((i) => i!.getAttribute('src'))).size).toBe(3) // a different one each, not repeated
  })

  it('has no site navigation to wander off to', () => {
    renderPage(anonymous)
    expect(screen.queryByRole('navigation', { name: /product|company/i })).not.toBeInTheDocument()
  })

  it('shows live plan prices and the multi-location note only when plans offer several locations', async () => {
    renderPage(anonymous)
    expect(await screen.findByText('50 monitors')).toBeInTheDocument()
    expect(within(document.querySelector('ul.plans') as HTMLElement).getByText('$19')).toBeInTheDocument()
    expect(screen.getByText(/Checks from several locations/)).toBeInTheDocument()
  })

  it('does not claim several locations when no plan offers them', async () => {
    renderPage((url) => (url.includes('/plans') ? json(200, { plans: [plans[0]] }) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
    expect(await screen.findByText('5 monitors')).toBeInTheDocument()
    expect(screen.queryByText(/Checks from several locations/)).not.toBeInTheDocument()
  })

  it('treats the background art as decorative and labels the sample incident as a sample', () => {
    const { container } = renderPage(anonymous)
    const sample = within(container.querySelector<HTMLElement>('.mon-hero')!).getByRole('figure')
    expect(sample).toHaveTextContent('Checkout API is offline')
    expect(sample.querySelector('figcaption')).toHaveTextContent('Sample incident. The cause is optional AI analysis, which may be wrong.')
    for (const img of container.querySelectorAll('.mon-hero-bg, .mon-earth-bg')) expect(img).toHaveAttribute('alt', '')
  })
})
