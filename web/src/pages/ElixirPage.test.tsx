import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { ELIXIR_FAQ, PAGES } from '../seo'
import { ElixirPage, HAWK_EYE_GITHUB } from './ElixirPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })))
  return render(
    <MemoryRouter initialEntries={['/elixir']}>
      <AuthProvider>
        <ElixirPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('ElixirPage', () => {
  it('has one main heading and the sections in order', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Know when an Oban job fails. Or never runs.')
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Alerts on what matters, not on every retry.',
      'Monitor Oban jobs in three steps.',
      'Small package. Careful defaults.',
      'Monitor Quantum jobs and other scheduled tasks.',
      'Questions about monitoring Oban',
      'Your jobs run while you sleep.We’ll notice when they don’t.',
    ])
  })

  it('shows the install and config snippets with copy buttons, and links to the package', () => {
    renderPage()
    expect(screen.getByText(/\{:hawk_eye, "~> 0\.2"\}/)).toBeInTheDocument()
    expect(screen.getByText(/MyApp\.Workers\.NightlyReport => System\.get_env/)).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Copy code' })).toHaveLength(3)
    expect(screen.getByRole('link', { name: 'View on GitHub' })).toHaveAttribute('href', HAWK_EYE_GITHUB)
    expect(screen.getAllByRole('link', { name: 'Create Your Free Account' })[0]).toHaveAttribute('href', '/register')
  })

  it('says retries are not reported and that a job that never runs still alerts', () => {
    renderPage()
    const rows = screen.getAllByRole('row').map((r) => r.textContent)
    expect(rows).toContain('Failed, and Oban will retry itNothing: a transient error wakes nobody')
    expect(rows).toContain('Never ran at allNothing, so HawkEye alerts when the deadline passes')
  })

  it('offers run times as an option, off by default, with the retry caveat', () => {
    renderPage()
    const rows = screen.getAllByRole('row').map((r) => r.textContent)
    expect(rows).toContain('Started (with report_start: true)A start ping, so HawkEye times the run and alerts if it doesn’t finish')
    expect(document.body.textContent).toMatch(/Run times are off by default.*covers the retries’ backoff/)
    expect(screen.getAllByText(/end, start: true\)/).length).toBeGreaterThan(0)
  })

  it('keeps the error text in the ping log, never promising it in the alert', () => {
    renderPage()
    expect(screen.getByText(/shown in the monitor’s ping log/)).toBeInTheDocument()
    expect(document.body.textContent).not.toMatch(/error[^.]*in the alert/i)
  })

  it('shows a job that fails for good as an example: retries send nothing, the last attempt alerts', () => {
    renderPage()
    const sample = screen.getByRole('figure')
    expect(within(sample).getByText(/^Sample/)).toBeInTheDocument()
    expect(within(sample).getByText('NightlyReport reported a failure')).toBeInTheDocument() // the alert's own words (internal/notifications/render.go)
    expect(within(sample).getAllByText(/nothing is sent/)).toHaveLength(2)
    expect(sample).toHaveTextContent(/Attempt 3 of 3.*Alert sent/)
  })

  it('marks each outcome in the table with an icon that screen readers skip, since the words say the same', () => {
    renderPage()
    const cells = screen.getAllByRole('row').slice(1).map((r) => within(r).getAllByRole('cell')[1]!)
    expect(cells).toHaveLength(7)
    for (const c of cells) expect(c.querySelector('svg')).toHaveAttribute('aria-hidden', 'true')
  })

  it('shows the same questions its structured data gives search engines', () => {
    renderPage()
    expect(screen.getAllByText((_, el) => el?.tagName === 'SUMMARY').map((s) => s.textContent)).toEqual(ELIXIR_FAQ.map((f) => f.q))
    const ld = PAGES.find((p) => p.path === '/elixir')!.jsonLd!
    expect((ld.mainEntity as { name: string }[]).map((q) => q.name)).toEqual(ELIXIR_FAQ.map((f) => f.q))
  })

  it('gives each feature card its own hidden icon', () => {
    const { container } = renderPage()
    const icons = [...container.querySelectorAll('.compare-cards > li svg')]
    expect(icons).toHaveLength(6)
    expect(new Set(icons.map((i) => i.innerHTML)).size).toBe(6)
    for (const i of icons) expect(i).toHaveAttribute('aria-hidden', 'true')
  })
})
