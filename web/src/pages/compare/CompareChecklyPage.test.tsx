import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import plans from '../../plans.json'
import { CHECKLY, CHECKLY_FAQ, PAGES } from '../../seo'
import { CompareChecklyPage } from './CompareChecklyPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
  return render(
    <MemoryRouter initialEntries={['/compare/checkly']}>
      <AuthProvider>
        <CompareChecklyPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const pro = plans.find((p) => p.code === 'pro')!

describe('CompareChecklyPage', () => {
  it('names both products in its main heading, and has the sections in order', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('HawkEye vs Checkly: monitoring without a meter.')
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'HawkEye or Checkly: which one fits you?',
      'No meter on your checks.',
      'Status pages and AI, included.',
      'More analyses on every plan.',
      'More from each monitor.',
      'When Checkly is the better fit.',
      'HawkEye Pro and Checkly Starter.',
      'Questions about HawkEye and Checkly',
      'Try it on your own sites.The free plan isn’t a trial.',
    ])
  })

  it('works out the ten-endpoint example from Checkly’s run allowance and prepaid price, and gives the overage price too', () => {
    renderPage()
    // 10 endpoints × 43,200 checks = 432,000 runs; 407,000 over the allowance is 41 blocks of 10,000 bought ahead at $2.00, plus $29. At the $2.60 overage rate it is $136.
    expect(screen.getByText('432,000', { exact: false })).toBeInTheDocument()
    expect(screen.getByText(/About \$111/)).toBeInTheDocument()
    expect(document.body.textContent).toContain('Bought ahead, the rest cost $2.00 per 10,000. Otherwise they are billed at $2.60, about $136 in all.')
    expect(document.body.textContent).toContain('A second location checked in parallel doubles the runs.')
    expect(screen.getAllByText(`$${pro.monthly_price_cents / 100}`, { exact: false }).length).toBeGreaterThan(0)
  })

  it('says “with status pages and AI added” for Checkly’s full price, never that Checkly requires them', () => {
    renderPage()
    expect(document.body.textContent).toContain('$60 with status pages and AI added')
    expect(document.body.textContent).not.toMatch(/requires|must buy|forced/i)
  })

  it('says “Not listed” for what Checkly’s pages don’t mention, never “Not offered”', () => {
    renderPage()
    for (const r of screen.getAllByRole('row')) expect(r.querySelectorAll('td')[1]?.textContent ?? '').not.toBe('Not offered')
  })

  it('takes HawkEye’s figures from plans.json', () => {
    renderPage()
    const row = screen.getAllByRole('row').find((r) => r.textContent?.startsWith('AI incident analyses'))!
    expect(row).toHaveTextContent(`${pro.max_ai_analyses} a month, included`)
    expect(screen.getAllByRole('row').find((r) => r.textContent?.startsWith('History'))).toHaveTextContent(`${pro.history_retention_days} days`)
  })

  it('says where Checkly wins, keeps browser checks “coming soon” with no date, and dates every Checkly figure', () => {
    renderPage()
    expect(screen.getByRole('heading', { name: 'When Checkly is the better fit.' })).toBeInTheDocument()
    expect(document.body.textContent).toContain('browser checks are coming soon')
    // No launch year anywhere: the only years are the "checked on" dates and the footer's copyright.
    expect(document.body.textContent!.replace(/checked December\s26,\s2026|© 20\d\d/g, '')).not.toMatch(/\b20\d\d\b/)
    expect(screen.getAllByText(/checked December 26, 2026/).length).toBeGreaterThan(0)
    for (const url of Object.values(CHECKLY.sources)) expect(screen.getAllByRole('link').some((a) => a.getAttribute('href') === url), url).toBe(true)
  })

  it('shows the same questions its structured data gives search engines', () => {
    renderPage()
    expect(screen.getAllByText((_, el) => el?.tagName === 'SUMMARY').map((s) => s.textContent)).toEqual(CHECKLY_FAQ.map((f) => f.q))
    const ld = PAGES.find((p) => p.path === '/compare/checkly')!.jsonLd!
    expect((ld.mainEntity as { name: string }[]).map((q) => q.name)).toEqual(CHECKLY_FAQ.map((f) => f.q))
  })

  it('links from the top to sections that are on the page', () => {
    renderPage()
    const links = [...screen.getByRole('navigation', { name: 'On this page' }).querySelectorAll('a')]
    expect(links.length).toBeGreaterThan(3)
    for (const a of links) expect(document.querySelector(a.getAttribute('href')!), a.textContent!).not.toBeNull()
  })
})
