import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import plans from '../../plans.json'
import { PAGES, STATUSCAKE, STATUSCAKE_FAQ } from '../../seo'
import { CompareStatusCakePage } from './CompareStatusCakePage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
  return render(
    <MemoryRouter initialEntries={['/compare/statuscake']}>
      <AuthProvider>
        <CompareStatusCakePage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const pro = plans.find((p) => p.code === 'pro')!
const row = (label: string) => screen.getAllByRole('row').filter((r) => r.querySelector('th')?.textContent === label)

describe('CompareStatusCakePage', () => {
  it('names both products in its main heading, and has the sections in order', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('HawkEye vs StatusCake: status pages and AI, included.')
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'HawkEye or StatusCake: which one fits you?',
      'Status pages, included.',
      'A free plan you can use for work.',
      'Deeper checks for your APIs.',
      'When StatusCake is the better fit.',
      'HawkEye Pro and StatusCake Superior.',
      'Questions about HawkEye and StatusCake',
      'Try it on your own sites.The free plan isn’t a trial.',
    ])
  })

  it('adds StatusCake’s separate status page price to Superior, and says Superior has more monitors', () => {
    renderPage()
    const total = (STATUSCAKE.superior.price + STATUSCAKE.pages.bronze).toFixed(2)
    expect(total).toBe('39.44')
    expect(screen.getAllByText(`$${total}`, { exact: false }).length).toBeGreaterThan(0)
    expect(document.body.textContent).toContain(`StatusCake Superior does include more monitors: ${STATUSCAKE.superior.monitors} against ${pro.max_monitors}`)
  })

  it('gives StatusCake its due: more monitors, page speed, servers, locations and SMS', () => {
    renderPage()
    for (const name of ['More monitors', 'Page speed monitoring', 'Server monitoring', 'More locations', 'SMS alerts']) {
      expect(screen.getByRole('heading', { name })).toBeInTheDocument()
    }
    // StatusCake Superior includes 2 people and HawkEye Pro 3, so seats are in the table, not among its advantages.
    expect(screen.queryByRole('heading', { name: 'More team members' })).not.toBeInTheDocument()
    expect(row('Team members')[0]).toHaveTextContent('32')
    expect(row('Cron job monitoring')[0]).toHaveTextContent('IncludedIncluded (push tests)')
  })

  it('cites StatusCake’s terms for its personal-use free plan, and its API docs for its check options', () => {
    renderPage()
    expect(row('Use')[0]).toHaveTextContent('Personal or businessPersonal use')
    for (const url of Object.values(STATUSCAKE.sources)) expect(screen.getAllByRole('link').some((a) => a.getAttribute('href') === url), url).toBe(true)
    expect(screen.getAllByText(/checked November 28, 2026/).length).toBeGreaterThan(0)
  })

  it('takes HawkEye’s figures from plans.json', () => {
    renderPage()
    expect(row('Uptime monitors')[0]).toHaveTextContent(`${pro.max_monitors}, every minute`)
    expect(row('AI incident analyses')[0]).toHaveTextContent(`${pro.max_ai_analyses} a month`)
  })

  it('shows the same questions its structured data gives search engines', () => {
    renderPage()
    expect(screen.getAllByText((_, el) => el?.tagName === 'SUMMARY').map((s) => s.textContent)).toEqual(STATUSCAKE_FAQ.map((f) => f.q))
    const ld = PAGES.find((p) => p.path === '/compare/statuscake')!.jsonLd!
    expect((ld.mainEntity as { name: string }[]).map((q) => q.name)).toEqual(STATUSCAKE_FAQ.map((f) => f.q))
  })

  it('links from the top to sections that are on the page', () => {
    renderPage()
    const links = [...screen.getByRole('navigation', { name: 'On this page' }).querySelectorAll('a')]
    expect(links.length).toBeGreaterThan(3)
    for (const a of links) expect(document.querySelector(a.getAttribute('href')!), a.textContent!).not.toBeNull()
  })
})
