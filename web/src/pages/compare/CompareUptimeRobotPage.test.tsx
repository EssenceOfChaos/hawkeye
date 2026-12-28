import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import plans from '../../plans.json'
import { PAGES, UPTIMEROBOT, UPTIMEROBOT_FAQ } from '../../seo'
import { CompareUptimeRobotPage } from './CompareUptimeRobotPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
  return render(
    <MemoryRouter initialEntries={['/compare/uptimerobot']}>
      <AuthProvider>
        <CompareUptimeRobotPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

const free = plans.find((p) => p.code === 'free')!
const pro = plans.find((p) => p.code === 'pro')!
const row = (label: string) => screen.getAllByRole('row').filter((r) => r.querySelector('th')?.textContent === label)

describe('CompareUptimeRobotPage', () => {
  it('names both products in its main heading, and has the sections in order', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('HawkEye vs UptimeRobot: more from every monitor.')
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'HawkEye or UptimeRobot: which one fits you?',
      `${UPTIMEROBOT.free.monitors} simple monitors, or ${free.max_monitors} that check everything.`,
      'The same 50 monitors, for less.',
      'What HawkEye adds.',
      'When UptimeRobot is the better fit.',
      'HawkEye Pro and UptimeRobot Solo.',
      'Switch in a few minutes.',
      'Questions about HawkEye and UptimeRobot',
      'Try it on your own sites.The free plan isn’t a trial.',
    ])
  })

  it('answers in its FAQ how to move from UptimeRobot, and offers it to search engines', () => {
    renderPage()
    expect(screen.getByText('Can I move my monitors from UptimeRobot to HawkEye?')).toBeInTheDocument()
    expect(screen.queryByText(/There is no UptimeRobot importer/)).not.toBeInTheDocument()
    expect(screen.getByText(/paste a read-only UptimeRobot API key/)).toBeInTheDocument()
    const ld = PAGES.find((p) => p.path === '/compare/uptimerobot')!.jsonLd as { mainEntity: { name: string }[] }
    expect(ld.mainEntity.map((q) => q.name)).toContain('Can I move my monitors from UptimeRobot to HawkEye?')
  })

  it('links switchers to the import guide', () => {
    renderPage()
    const section = screen.getByRole('heading', { name: 'Switch in a few minutes.' }).closest('section')!
    expect(section.querySelector('a[href="/docs/move-from-uptimerobot"]')).not.toBeNull()
    expect(section.textContent).toMatch(/ask Claude/)
  })

  it('gives UptimeRobot’s larger free plan its due, in the table and in its own card', () => {
    renderPage()
    expect(row('Monitors')[0]).toHaveTextContent(`${UPTIMEROBOT.free.monitors}, every 5 minutes`)
    expect(screen.getByRole('heading', { name: 'More free monitors' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Status pages on your own domain' })).toBeInTheDocument()
  })

  it('puts heartbeat and API monitoring on UptimeRobot’s paid plans, and credits its paid API checks with JSON checks', () => {
    renderPage()
    for (const label of ['Cron job (heartbeat) monitoring', 'API checks with headers and JSON checks']) expect(row(label)[0]).toHaveTextContent('IncludedPaid plans')
    expect(row('API checks with JSON checks')[0]).toHaveTextContent('IncludedIncluded')
    expect(row('Maintenance windows')[0]).toHaveTextContent('IncludedIncluded')
  })

  it('compares resetting a monitor’s stats, which HawkEye can undo', () => {
    renderPage()
    expect(row('Reset a monitor’s stats')[0]).toHaveTextContent('Can be undoneCan’t be undone')
  })

  it('never says UptimeRobot lacks DNS change alerts, which its DNS page offers', () => {
    renderPage()
    expect(document.body.textContent).not.toMatch(/UptimeRobot[^.]*(no|without|lacks?)[^.]*DNS change/i)
  })

  it('takes HawkEye’s figures from plans.json and UptimeRobot’s from its dated, linked source pages', () => {
    renderPage()
    expect(row('Price a month')[0]).toHaveTextContent(`$${pro.monthly_price_cents / 100}$${UPTIMEROBOT.solo.price50}`)
    expect(row('History')[0]).toHaveTextContent(`${pro.history_retention_days} days`)
    expect(screen.getAllByText(/checked November 29, 2026/).length).toBeGreaterThan(0)
    for (const url of Object.values(UPTIMEROBOT.sources)) expect(screen.getAllByRole('link').some((a) => a.getAttribute('href') === url), url).toBe(true)
  })

  it('shows the same questions its structured data gives search engines', () => {
    renderPage()
    expect(screen.getAllByText((_, el) => el?.tagName === 'SUMMARY').map((s) => s.textContent)).toEqual(UPTIMEROBOT_FAQ.map((f) => f.q))
    const ld = PAGES.find((p) => p.path === '/compare/uptimerobot')!.jsonLd!
    expect((ld.mainEntity as { name: string }[]).map((q) => q.name)).toEqual(UPTIMEROBOT_FAQ.map((f) => f.q))
  })

  it('links from the top to sections that are on the page', () => {
    renderPage()
    const links = [...screen.getByRole('navigation', { name: 'On this page' }).querySelectorAll('a')]
    expect(links.length).toBeGreaterThan(3)
    for (const a of links) expect(document.querySelector(a.getAttribute('href')!), a.textContent!).not.toBeNull()
  })
})
