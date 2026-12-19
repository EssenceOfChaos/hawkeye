import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { trackEvent } from '../../analytics'
import { AuthProvider } from '../../AuthProvider'
import { DocPage, DocsIndexPage } from './DocsPages'

vi.mock('../../analytics', () => ({ trackEvent: vi.fn(), trackPageView: vi.fn(), openCookieSettings: vi.fn(), initAnalytics: vi.fn(), analyticsEnabled: () => false, useConsent: () => ({}) }))
const fetched = vi.fn((_url: string) => Promise.resolve(new Response('{}', { status: 401, headers: { 'Content-Type': 'application/json' } })))
vi.stubGlobal('fetch', fetched)

function Where() {
  const l = useLocation()
  return <output data-testid="where">{l.pathname + l.hash}</output>
}
const open = (at = '/docs/alerts') => render(
  <MemoryRouter initialEntries={[at]}>
    <AuthProvider>
      <Where />
      <Routes>
        <Route path="/docs" element={<DocsIndexPage />} />
        <Route path="/docs/getting-started" element={<DocPage path="/docs/getting-started" />} />
        <Route path="/docs/alerts" element={<DocPage path="/docs/alerts" />} />
      </Routes>
    </AuthProvider>
  </MemoryRouter>,
)
const box = () => screen.getByRole('combobox', { name: 'Search the docs' })
const where = () => screen.getByTestId('where').textContent

beforeEach(() => vi.clearAllMocks())

describe('docs search', () => {
  it('lists matching sections as you type, with the article each is in, and opens one with the arrow keys and Enter', async () => {
    open()
    expect(box()).toHaveAttribute('aria-expanded', 'false')
    await userEvent.type(box(), 'two-factor')
    expect(box()).toHaveAttribute('aria-expanded', 'true')
    const options = within(screen.getByRole('listbox')).getAllByRole('option')
    expect(options[0]).toHaveTextContent('Two-factor sign-in')
    expect(options[0]).toHaveTextContent('Getting started')
    expect(options[0].querySelector('mark')).toHaveTextContent(/two-factor/i)
    expect(box()).toHaveAttribute('aria-activedescendant', options[0].id)
    await userEvent.keyboard('{ArrowDown}')
    expect(box()).toHaveAttribute('aria-activedescendant', options[1].id)
    await userEvent.keyboard('{ArrowUp}{Enter}')
    expect(where()).toBe('/docs/getting-started#two-factor')
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
    expect(box()).toHaveValue('')
    expect(screen.getByRole('heading', { name: 'Two-factor sign-in' })).toHaveFocus()
  })

  it('opens a result with a click', async () => {
    open()
    await userEvent.type(box(), 'badge')
    await userEvent.click(screen.getAllByRole('option')[0])
    expect(where()).toBe('/docs/getting-started#share')
  })

  it('closes with Escape and keeps what was typed, then shows the results again', async () => {
    open()
    await userEvent.type(box(), 'ntfy{Escape}')
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
    expect(box()).toHaveValue('ntfy')
    expect(box()).toHaveFocus()
    await userEvent.keyboard('{ArrowDown}')
    expect(screen.getByRole('listbox')).toBeInTheDocument()
  })

  it('jumps to the box with /, unless someone is typing', async () => {
    open()
    await userEvent.keyboard('/')
    expect(box()).toHaveFocus()
    expect(box()).toHaveValue('')
    await userEvent.keyboard('/fail')
    expect(box()).toHaveValue('/fail')
  })

  it('offers a person when nothing matches, and says so to a screen reader', async () => {
    open()
    await userEvent.type(box(), 'zzzzqq')
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
    expect(box()).toHaveAttribute('aria-expanded', 'false')
    const status = within(screen.getByRole('search')).getByRole('status')
    expect(status).toHaveTextContent('Nothing found')
    expect(screen.getByRole('link', { name: 'Ask us' })).toHaveAttribute('href', '/contact')
  })

  it('keeps what people type on their device: no request, no analytics', async () => {
    open()
    await screen.findByRole('link', { name: 'Sign in' }) // the session check is over
    fetched.mockClear()
    await userEvent.type(box(), 'badge{Enter}')
    expect(fetched).not.toHaveBeenCalled()
    expect(trackEvent).not.toHaveBeenCalled()
  })

  it('has one search box on the docs home page too', () => {
    open('/docs')
    expect(box().closest('main')).not.toBeNull()
  })
})

describe('docs menu', () => {
  it('opens and closes on phones with a button, and closes when a page is chosen', async () => {
    open()
    const button = screen.getByRole('button', { name: 'Browse docs' })
    expect(button).toHaveAttribute('aria-expanded', 'false')
    await userEvent.click(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    await userEvent.click(within(screen.getByRole('navigation', { name: 'Documentation' })).getByRole('link', { name: 'Getting started' }))
    expect(where()).toBe('/docs/getting-started')
    expect(screen.getByRole('button', { name: 'Browse docs' })).toHaveAttribute('aria-expanded', 'false')
  })

  it('groups the articles under four headings', () => {
    open()
    const nav = screen.getByRole('navigation', { name: 'Documentation' })
    expect(within(nav).getAllByRole('list').map((l) => l.getAttribute('aria-labelledby') && document.getElementById(l.getAttribute('aria-labelledby')!)?.textContent))
      .toEqual(['Start here', 'Monitors', 'Alerts and sharing', 'API, AI and tracing'])
  })
})
