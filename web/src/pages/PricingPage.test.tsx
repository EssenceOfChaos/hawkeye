import { fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import plans from '../plans.json'
import { COMPARE_PAGES, PAGES, PRICING_FAQ } from '../seo'
import { PricingPage } from './PricingPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn((url: string) => (url.includes('/plans')
    ? json(200, { plans, billing_enabled: true, annual_billing_enabled: true })
    : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }))))
  return render(<MemoryRouter initialEntries={['/pricing']}><AuthProvider><PricingPage /></AuthProvider></MemoryRouter>)
}
const section = (name: string) => screen.getByRole('heading', { level: 2, name }).closest('section')!

describe('PricingPage', () => {
  it('has one main heading, with the words people search for, and the sections in order', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Website monitoring pricing, with a free plan that stays free.')
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Choose your plan',
      'Free website monitoring, not a trial',
      'What 50 monitors cost a month',
      'Status page pricing: it’s included',
      'Everything in each plan',
      'No surprises on the bill',
      'Questions about pricing',
      'Try it on your own sites.The free plan isn’t a trial.',
    ])
  })

  it('shows the three plans on the first render, and yearly prices when asked', () => {
    renderPage()
    const cards = within(document.querySelector('ul.plans') as HTMLElement)
    expect(cards.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual(['Free', 'Pro', 'Agency'])
    fireEvent.click(screen.getByRole('radio', { name: 'Yearly · 2 months free' }))
    expect(cards.getByText('$190')).toBeInTheDocument()
  })

  it('shows the full table without anything to open', () => {
    renderPage()
    const table = within(section('Everything in each plan')).getByRole('table', { name: 'Plan comparison' })
    expect(table.closest('details')).toBeNull()
    const domains = within(table).getByRole('rowheader', { name: 'Domains watched for expiry' }).closest('tr')!
    expect([...domains.querySelectorAll('td')].map((td) => td.textContent)).toEqual(plans.map((p) => String(p.max_domains)))
  })

  it('sets HawkEye’s price beside every competitor it has a comparison page for, cheapest first, with links and dates', () => {
    renderPage()
    const rows = within(section('What 50 monitors cost a month')).getAllByRole('listitem')
    expect(rows[0]).toHaveTextContent('HawkEye Pro')
    expect(rows[0]).toHaveTextContent('$19')
    const links = rows.slice(1).map((r) => within(r).getByRole('link').getAttribute('href'))
    expect([...links].sort()).toEqual(COMPARE_PAGES.map((p) => p.path).sort())
    for (const r of rows.slice(1)) expect(r).toHaveTextContent(/checked \w+ \d+, 20\d\d/i)
    // UptimeRobot also holds 50 for free: leaving that out would make the list misleading.
    expect(rows.find((r) => r.textContent!.includes('UptimeRobot Solo'))).toHaveTextContent('Its free plan also holds 50')
    const prices = rows.map((r) => Number(r.querySelector('.price-row-amount')!.textContent!.replace('$', '')))
    expect(prices).toEqual([...prices].sort((a, b) => a - b))
  })

  it('says how many status pages each plan has', () => {
    renderPage()
    const items = within(section('Status page pricing: it’s included')).getAllByRole('listitem').map((li) => li.textContent)
    plans.forEach((p, i) => expect(items[i]).toContain(`${p.max_status_pages} status page${p.max_status_pages === 1 ? '' : 's'}`))
  })

  it('shows the same questions and prices its structured data gives search engines', () => {
    renderPage()
    expect(screen.getAllByText((_, el) => el?.tagName === 'SUMMARY').map((s) => s.textContent)).toEqual(PRICING_FAQ.map((f) => f.q))
    const graph = PAGES.find((p) => p.path === '/pricing')!.jsonLd!['@graph'] as { '@type': string; mainEntity?: { name: string }[]; offers?: { price: string }[] }[]
    expect(graph.find((n) => n['@type'] === 'FAQPage')!.mainEntity!.map((q) => q.name)).toEqual(PRICING_FAQ.map((f) => f.q))
    expect(graph.find((n) => n['@type'] === 'SoftwareApplication')!.offers!.map((o) => Number(o.price) * 100)).toEqual(plans.map((p) => p.monthly_price_cents))
  })

  it('says the Enterprise plan is being built, isn’t on sale and may change', () => {
    renderPage()
    const { a } = PRICING_FAQ.find((f) => f.q === 'What if I need more than the Agency plan?')!
    expect(screen.getByText(a)).toBeInTheDocument()
    for (const planned of ['1,000 monitors', '15-second checks', '2 years of history', '5,000 AI root cause analyses a month', '15 private locations', '8 or more regions']) {
      expect(a).toContain(planned)
    }
    expect(a).toMatch(/isn’t on sale yet.*may change before.*release/)
    // Nothing on the page prices or sells it.
    expect(plans.map((p) => p.code)).not.toContain('enterprise')
  })

  it('never calls the free plan a trial, or offers what isn’t built', () => {
    renderPage()
    expect(document.body).not.toHaveTextContent(/free trial of|start your trial|priority support|csv export/i)
  })

  it('never sends its own visitors to the pricing page again', () => {
    renderPage()
    expect(within(screen.getByRole('main')).queryByRole('link', { name: /pricing/i })).not.toBeInTheDocument()
  })
})
