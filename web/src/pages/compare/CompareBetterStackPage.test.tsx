import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import plans from '../../plans.json'
import { BETTERSTACK, BETTERSTACK_FAQ, PAGES } from '../../seo'
import { CompareBetterStackPage } from './CompareBetterStackPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
  return render(
    <MemoryRouter initialEntries={['/compare/betterstack']}>
      <AuthProvider>
        <CompareBetterStackPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const pro = plans.find((p) => p.code === 'pro')!
const row = (label: string) => screen.getAllByRole('row').filter((r) => r.querySelector('th')?.textContent === label)

describe('CompareBetterStackPage', () => {
  it('names both products in its main heading, and has the sections in order', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('HawkEye vs Better Stack: one price, nothing extra.')
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'HawkEye or Better Stack: which one fits you?',
      'One price, nothing sold separately.',
      'A free plan you can use for work.',
      'More included for the price.',
      'When Better Stack is the better fit.',
      'HawkEye Pro and Better Stack.',
      'Questions about HawkEye and Better Stack',
      'Try it on your own sites.The free plan isn’t a trial.',
    ])
  })

  it('prices Better Stack billed monthly: the Responder seat its paid plan starts with, plus a block of 50 monitors', () => {
    renderPage()
    expect(BETTERSTACK.paid.responder + BETTERSTACK.paid.blockPrice).toBe(59)
    expect(screen.getByText((_, el) => el?.className === 'compare-price' && el.textContent === '$59 a month')).toBeInTheDocument()
    expect(row('Price a month')[0]).toHaveTextContent('$19$59 (one Responder seat and 60 monitors)')
    expect(row('Responder seats')[0]).toHaveTextContent('None to buyOne in the price, $34 a month each more')
  })

  it('never shows an annual price as a monthly one: annual billing is named as such, in yearly totals', () => {
    renderPage()
    expect(document.body.textContent).toContain('Billed annually, Better Stack is $600 a year and HawkEye Pro is $190.')
    for (const annual of [BETTERSTACK.annual.blockPrice, BETTERSTACK.annual.responder]) {
      expect(document.body.textContent, `$${annual}`).not.toMatch(new RegExp(`\\$${annual}\\b`))
    }
    expect(BETTERSTACK_FAQ[0].a).toContain('$59 a month billed monthly, or $50 a month billed annually')
  })

  it('gives Better Stack its due: phone and SMS, on-call, logs, faster checks, more free monitors and browser checks', () => {
    renderPage()
    for (const name of ['Phone calls and SMS', 'On-call schedules', 'Logs and traces too', 'Faster checks', 'More free monitors', 'Browser checks']) {
      expect(screen.getByRole('heading', { name })).toBeInTheDocument()
    }
    expect(row('Phone and SMS alerts')[0]).toHaveTextContent('Not offeredUnlimited')
  })

  it('quotes Better Stack’s own label for its free tier, and never says it doesn’t offer something', () => {
    renderPage()
    expect(row('Use')[0]).toHaveTextContent('Personal or business“Free for personal projects”')
    for (const r of screen.getAllByRole('row')) expect(r.querySelectorAll('td')[1]?.textContent ?? '').not.toBe('Not offered')
  })

  it('links and dates every Better Stack source', () => {
    renderPage()
    for (const url of Object.values(BETTERSTACK.sources)) expect(screen.getAllByRole('link').some((a) => a.getAttribute('href') === url), url).toBe(true)
    expect(screen.getAllByText(/checked November 29, 2026/).length).toBeGreaterThan(0)
  })

  it('takes HawkEye’s figures from plans.json', () => {
    renderPage()
    expect(row('Multi-step API checks')[1]).toHaveTextContent(`${pro.max_workflows}Not listed`)
    expect(row('Domain expiry')[1]).toHaveTextContent(`${pro.max_domains} domains`)
  })

  it('shows the same questions its structured data gives search engines', () => {
    renderPage()
    expect(screen.getAllByText((_, el) => el?.tagName === 'SUMMARY').map((s) => s.textContent)).toEqual(BETTERSTACK_FAQ.map((f) => f.q))
    const ld = PAGES.find((p) => p.path === '/compare/betterstack')!.jsonLd!
    expect((ld.mainEntity as { name: string }[]).map((q) => q.name)).toEqual(BETTERSTACK_FAQ.map((f) => f.q))
  })

  it('links from the top to sections that are on the page', () => {
    renderPage()
    const links = [...screen.getByRole('navigation', { name: 'On this page' }).querySelectorAll('a')]
    expect(links.length).toBeGreaterThan(3)
    for (const a of links) expect(document.querySelector(a.getAttribute('href')!), a.textContent!).not.toBeNull()
  })
})
