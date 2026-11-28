import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { CRON_FAQ, PAGES } from '../seo'
import { CronMonitoringPage } from './CronMonitoringPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
  return render(
    <MemoryRouter initialEntries={['/cron-job-monitoring']}>
      <AuthProvider>
        <CronMonitoringPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('CronMonitoringPage', () => {
  it('has one main heading, with the words people search for, and the sections in order', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Cron job monitoring, set up from your code.')
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Your jobs, found for you.',
      'Or add one line to the job.',
      'Silent failures, caught.',
      'For the jobs nobody watches.',
      'Questions about cron job monitoring',
      'The backup didn’t run last night.You’ll know by morning.',
    ])
  })

  it('shows the plugin and crontab snippets with copy buttons, and links to the how-to guide and sign-up', () => {
    renderPage()
    expect(screen.getByText(/\/plugin install hawkeye@hawkeye/)).toBeInTheDocument()
    expect(screen.getByText(/backup\.sh; curl -fsS -m 10 --retry 5/)).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Copy code' })).toHaveLength(2)
    expect(screen.getByRole('link', { name: 'Read the setup guide' })).toHaveAttribute('href', '/docs/cron-job-monitoring')
    expect(screen.getAllByRole('link', { name: 'Create Your Free Account' })[0]).toHaveAttribute('href', '/register')
  })

  it('never offers AI incident analysis, which does not cover heartbeat incidents', () => {
    renderPage()
    expect(document.body.textContent).not.toMatch(/\bAI\b|root cause|analys/i)
  })

  it('shows the same questions its structured data gives search engines', () => {
    renderPage()
    expect(screen.getAllByText((_, el) => el?.tagName === 'SUMMARY').map((s) => s.textContent)).toEqual(CRON_FAQ.map((f) => f.q))
    const ld = PAGES.find((p) => p.path === '/cron-job-monitoring')!.jsonLd!
    expect((ld.mainEntity as { name: string }[]).map((q) => q.name)).toEqual(CRON_FAQ.map((f) => f.q))
  })
})
