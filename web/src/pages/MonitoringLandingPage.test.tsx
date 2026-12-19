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
    expect(await screen.findAllByRole('link', { name: 'Create Your Free Account' })).not.toHaveLength(0)
    for (const link of screen.getAllByRole('link', { name: 'Create Your Free Account' })) expect(link).toHaveAttribute('href', '/register')
    expect(screen.getByRole('link', { name: 'View Pricing' })).toHaveAttribute('href', '#pricing-h')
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
