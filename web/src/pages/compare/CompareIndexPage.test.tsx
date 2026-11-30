import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import plans from '../../plans.json'
import { COMPARE_PAGES } from '../../seo'
import { CompareIndexPage } from './CompareIndexPage'
import { COMPETITORS, ROWS } from './overview'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
  return render(
    <MemoryRouter initialEntries={['/compare']}>
      <AuthProvider>
        <CompareIndexPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const overview = () => screen.getByRole('table', { name: /HawkEye compared with/ })

describe('CompareIndexPage', () => {
  it('has a column for every comparison page, in the footer’s order, each heading linking to its page', () => {
    renderPage()
    const heads = within(overview()).getAllByRole('columnheader').slice(1)
    expect(heads.map((h) => h.textContent)).toEqual(['HawkEye', ...COMPARE_PAGES.map((p) => p.competitor)])
    for (const p of COMPARE_PAGES) expect(within(overview()).getByRole('link', { name: p.competitor })).toHaveAttribute('href', p.path)
  })

  it('fills every row for every competitor, and only competitors with a comparison page have a column', () => {
    expect(Object.keys(COMPETITORS).sort()).toEqual(COMPARE_PAGES.map((p) => p.competitor).sort())
    for (const [name, c] of Object.entries(COMPETITORS)) {
      for (const r of ROWS) expect(c.cells[r.key], `${name}: ${r.feature}`).toBeTruthy()
    }
    renderPage()
    expect(within(overview()).getAllByRole('row')).toHaveLength(ROWS.length + 1)
  })

  it('never says a competitor doesn’t offer something: only that its pages don’t list it', () => {
    for (const [name, c] of Object.entries(COMPETITORS)) expect(Object.values(c.cells), name).not.toContain('Not offered')
  })

  it('gives screen readers the whole rotating hero line at once', () => {
    renderPage()
    expect(screen.getByText(/^HawkEye has one flat price per plan, includes status pages and AI/)).toHaveClass('sr-only')
  })

  it('takes HawkEye’s column from plans.json', () => {
    renderPage()
    const pro = plans.find((p) => p.code === 'pro')!
    const paid = within(overview()).getAllByRole('row').find((r) => r.querySelector('th')?.textContent === 'Cheapest paid plan')!
    expect(paid.querySelectorAll('td')[0]).toHaveTextContent(`Pro, $${pro.monthly_price_cents / 100} a month for ${pro.max_monitors} monitors`)
  })

  it('links to every full comparison, and dates the competitor figures', () => {
    renderPage()
    for (const p of COMPARE_PAGES) expect(screen.getByRole('link', { name: `HawkEye vs ${p.competitor}` })).toHaveAttribute('href', p.path)
    expect(screen.getByText(/checked between November 28, 2026 and November 29, 2026/)).toBeInTheDocument()
  })
})
