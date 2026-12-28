import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { CronMonitoringPage } from '../pages/CronMonitoringPage'
import { AboutPage } from '../pages/AboutPage'
import { CompareIndexPage } from '../pages/compare/CompareIndexPage'
import { ContactPage } from '../pages/ContactPage'
import { DocsIndexPage } from '../pages/docs/DocsPages'
import { ElixirPage } from '../pages/ElixirPage'
import { LandingPage } from '../pages/LandingPage'
import { SiteHeader } from './SiteHeader'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))
const me = { user: { id: 'u', email: 'a@b.co', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [] }

function show(ui: React.ReactNode, { signedIn = false, at = '/docs' } = {}) {
  vi.stubGlobal('fetch', vi.fn((url: string) => {
    if (url.includes('/auth/me')) return signedIn ? json(200, me) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
    return json(200, { plans: [], categories: [] })
  }))
  return render(<MemoryRouter initialEntries={[at]}><AuthProvider>{ui}</AuthProvider></MemoryRouter>)
}
const href = (name: string) => within(screen.getByRole('banner')).getByRole('link', { name }).getAttribute('href')

describe('SiteHeader', () => {
  it('links to the real pages, and to the home page’s sections', () => {
    show(<SiteHeader />)
    expect(href('HawkEye home')).toBe('/')
    expect(href('Features')).toBe('/#features-h')
    expect(href('Pricing')).toBe('/pricing')
    expect(href('Docs')).toBe('/docs')
    expect(href('Compare')).toBe('/compare')
    expect(href('Blog')).toBe('/blog')
    expect(href('Sign in')).toBe('/login')
    expect(href('Sign up free')).toBe('/register')
  })

  it('jumps to the features within the home page, and to the pricing page from everywhere', () => {
    const { container } = show(<LandingPage />, { at: '/' })
    const to = href('Features')!
    expect(to).toMatch(/^#/)
    expect(container.querySelector(to)).not.toBeNull()
    expect(href('Pricing')).toBe('/pricing')
  })

  it('marks the page the visitor is on', () => {
    show(<SiteHeader />)
    expect(screen.getByRole('link', { name: 'Docs' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByRole('link', { name: 'Compare' })).not.toHaveAttribute('aria-current')
  })

  it('offers a signed-in visitor their dashboard instead', async () => {
    show(<SiteHeader />, { signedIn: true })
    expect(await screen.findByRole('link', { name: 'Open dashboard' })).toHaveAttribute('href', '/dashboard')
    expect(screen.queryByRole('link', { name: 'Sign in' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Sign up free' })).not.toBeInTheDocument()
  })

  it('shows a browser that was signed in last time its dashboard from the first render, while the session is still being checked', async () => {
    const { unmount } = show(<SiteHeader />, { signedIn: true })
    expect(await within(screen.getByRole('banner')).findByRole('link', { name: 'Open dashboard' })).toBeInTheDocument() // remembered from here on
    unmount()
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {}))) // the check never answers
    render(<MemoryRouter><AuthProvider><SiteHeader /></AuthProvider></MemoryRouter>)
    const banner = screen.getByRole('banner')
    expect(within(banner).getByRole('link', { name: 'Open dashboard' })).toHaveAttribute('href', '/dashboard')
    expect(within(banner).queryByRole('link', { name: 'Sign in' })).not.toBeInTheDocument()
  })

  it('goes back to Sign in once the check says the session is over, and forgets it', async () => {
    localStorage.setItem('hawkeye_signed_in', '1')
    show(<SiteHeader />)
    expect(await within(screen.getByRole('banner')).findByRole('link', { name: 'Sign in' })).toBeInTheDocument()
    expect(localStorage.getItem('hawkeye_signed_in')).toBeNull()
  })

  it('starts signed out in a browser with nothing remembered', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {})))
    render(<MemoryRouter><AuthProvider><SiteHeader /></AuthProvider></MemoryRouter>)
    expect(within(screen.getByRole('banner')).getByRole('link', { name: 'Sign in' })).toBeInTheDocument()
  })

  it('opens and closes the phone menu from the keyboard, and Escape returns to the button', async () => {
    show(<SiteHeader />)
    const button = screen.getByRole('button', { name: 'Menu' })
    const menu = document.getElementById(button.getAttribute('aria-controls')!)!
    expect(within(menu).getByRole('link', { name: 'Sign in' })).toBeInTheDocument()
    expect(button).toHaveAttribute('aria-expanded', 'false')
    button.focus()
    await userEvent.keyboard('{Enter}')
    expect(button).toHaveAttribute('aria-expanded', 'true')
    expect(button).toHaveTextContent('Close')
    expect(menu).toHaveClass('open')
    await userEvent.tab()
    expect(within(menu).getByRole('link', { name: 'Features' })).toHaveFocus()
    await userEvent.keyboard('{Escape}')
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(button).toHaveFocus()
    expect(menu).not.toHaveClass('open')
  })

  it('closes the menu when a link is chosen, also one to a section of the same page', async () => {
    show(<SiteHeader onHome />, { at: '/' })
    const button = screen.getByRole('button', { name: 'Menu' })
    await userEvent.click(button)
    await userEvent.click(screen.getByRole('link', { name: 'Pricing' }))
    expect(button).toHaveAttribute('aria-expanded', 'false')
  })

  it.each([
    ['home', LandingPage], ['docs', DocsIndexPage], ['contact', ContactPage], ['compare', CompareIndexPage], ['about', AboutPage], ['cron', CronMonitoringPage], ['elixir', ElixirPage],
  ])('is the one header on the %s page', (_, Page) => {
    show(<Page />)
    expect(screen.getAllByRole('banner')).toHaveLength(1)
    expect(within(screen.getByRole('banner')).getByRole('navigation', { name: 'Main' })).toBeInTheDocument()
  })
})
