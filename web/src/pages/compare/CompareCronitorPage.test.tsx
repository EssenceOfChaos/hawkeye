import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import plans from '../../plans.json'
import { CRONITOR, CRONITOR_FAQ, PAGES } from '../../seo'
import { CompareCronitorPage } from './CompareCronitorPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
  return render(
    <MemoryRouter initialEntries={['/compare/cronitor']}>
      <AuthProvider>
        <CompareCronitorPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const pro = plans.find((p) => p.code === 'pro')!
const row = (label: string) => screen.getAllByRole('row').filter((r) => r.querySelector('th')?.textContent === label)

describe('CompareCronitorPage', () => {
  it('names both products in its main heading, and has the sections in order', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('HawkEye vs Cronitor: one price, not per monitor.')
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'HawkEye or Cronitor: which one fits you?',
      'One price, however many monitors.',
      'Five monitors free, and more in each.',
      'More included for the price.',
      'When Cronitor is the better fit.',
      'HawkEye Pro and Cronitor Business.',
      'Questions about HawkEye and Cronitor',
      'Try it on your own sites.The free plan isn’t a trial.',
    ])
  })

  it('prices 50 monitors on Cronitor Business per monitor and per user, and says where Cronitor costs less', () => {
    renderPage()
    expect(screen.getByText((_, el) => el?.className === 'compare-price' && el.textContent === '$105 a month')).toBeInTheDocument()
    expect(row('Price a month')[0]).toHaveTextContent('$19$105 (50 monitors and one user)')
    expect(document.body.textContent).toContain('With 7 monitors or fewer for one person, Cronitor Business costs $19 or less.')
  })

  it('gives Cronitor its due: locations, SMS, browser checks and a lower price for a few monitors', () => {
    renderPage()
    for (const name of ['More locations', 'SMS and on-call tools', 'Browser checks', 'Cheaper for a few monitors']) {
      expect(screen.getByRole('heading', { name })).toBeInTheDocument()
    }
    // Both read cron schedules and time runs now, so neither is listed as Cronitor's.
    for (const name of ['Cron schedules', 'Run times']) expect(screen.queryByRole('heading', { name })).not.toBeInTheDocument()
    expect(row('Cron job schedules')[0]).toHaveTextContent('Cron expressions, intervals or a time of day')
  })

  it('says “Not listed” for what Cronitor’s pages don’t mention, never “Not offered”', () => {
    renderPage()
    for (const r of screen.getAllByRole('row')) {
      const them = r.querySelectorAll('td')[1]
      if (them) expect(them.textContent).not.toBe('Not offered')
    }
    expect(row('DNS monitoring')[0]).toHaveTextContent('IncludedNot listed')
  })

  it('links and dates every Cronitor source', () => {
    renderPage()
    for (const url of Object.values(CRONITOR.sources)) expect(screen.getAllByRole('link').some((a) => a.getAttribute('href') === url), url).toBe(true)
    expect(screen.getAllByText(/checked November 29, 2026/).length).toBeGreaterThan(0)
  })

  it('takes HawkEye’s figures from plans.json', () => {
    renderPage()
    expect(row('AI incident analyses')[0]).toHaveTextContent(`${pro.max_ai_analyses} a month`)
    expect(row('History')[0]).toHaveTextContent(`${pro.history_retention_days} days`)
  })

  it('shows the same questions its structured data gives search engines', () => {
    renderPage()
    expect(screen.getAllByText((_, el) => el?.tagName === 'SUMMARY').map((s) => s.textContent)).toEqual(CRONITOR_FAQ.map((f) => f.q))
    const ld = PAGES.find((p) => p.path === '/compare/cronitor')!.jsonLd!
    expect((ld.mainEntity as { name: string }[]).map((q) => q.name)).toEqual(CRONITOR_FAQ.map((f) => f.q))
  })

  it('links from the top to sections that are on the page', () => {
    renderPage()
    const links = [...screen.getByRole('navigation', { name: 'On this page' }).querySelectorAll('a')]
    expect(links.length).toBeGreaterThan(3)
    for (const a of links) expect(document.querySelector(a.getAttribute('href')!), a.textContent!).not.toBeNull()
  })
})
