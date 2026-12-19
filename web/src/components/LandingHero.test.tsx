import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { trackEvent } from '../analytics'
import * as motion from '../motion'
import { LandingHero } from './LandingHero'

vi.mock('../analytics', () => ({ trackEvent: vi.fn(), trackPageView: vi.fn() }))
vi.mock('../motion', async (original) => ({ ...(await original<typeof motion>()), parallax: vi.fn(), prefersReducedMotion: vi.fn() }))

beforeEach(() => vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('{}', { status: 401, headers: { 'Content-Type': 'application/json' } })))))
afterEach(() => {
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})

const show = () => render(<MemoryRouter><AuthProvider><LandingHero /></AuthProvider></MemoryRouter>).container

describe('LandingHero motion', () => {
  it('moves the sample incident a little slower than the page as the hero scrolls away', () => {
    vi.mocked(motion.prefersReducedMotion).mockReturnValue(false)
    const page = show()
    expect(motion.parallax).toHaveBeenCalledWith(page.querySelector('.home-hero-side'), page.querySelector('.home-hero'))
  })

  it('keeps it still for people who prefer reduced motion', () => {
    vi.mocked(motion.prefersReducedMotion).mockReturnValue(true)
    show()
    expect(motion.parallax).not.toHaveBeenCalled()
  })
})

const json = (status: number, body: unknown) => Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))
const fail = (code: string, message: string) => () => json(400, { error: { code, message } })
const ANSWERS = {
  'site-check': () => json(200, { host: 'shop.example.com', url: 'https://shop.example.com/', checked_at: '', verdict: 'up', reason: 'ok', status_code: 200, response_time_ms: 420, speed: 'fast' }),
  'ssl-check': () => json(200, { host: 'shop.example.com', status: 'expiring', days_remaining: 9, problems: [], certificate: { issuer_name: 'R11', issuer_org: 'Let’s Encrypt' }, chain: [] }),
  'domain-check': () => json(200, { domain: 'example.com', status: 'valid', expires_at: '2027-08-13T04:00:00Z', days_remaining: 240, registry_status: [], nameservers: [] }),
  'dns-lookup': () => json(200, { host: 'shop.example.com', dnssec: false, sections: [{ type: 'A', records: [{ value: '93.184.216.34', ttl: 60 }] }] }),
  'header-check': () => json(200, { host: 'shop.example.com', https: true, grade: 'F', headers: [], findings: [{ id: 'csp', graded: true, result: 'fail' }] }),
}
const me = { user: { id: 'u', email: 'a@b.co', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [] }

function Where() {
  const l = useLocation()
  return <output data-testid="where">{JSON.stringify({ to: l.pathname + l.search, state: l.state })}</output>
}
const where = () => JSON.parse(screen.getByTestId('where').textContent!)

function mount({ answers = {}, signedIn = false }: { answers?: Record<string, () => Promise<Response>>; signedIn?: boolean } = {}) {
  document.cookie = 'csrf_token=t; path=/'
  vi.mocked(motion.prefersReducedMotion).mockReturnValue(true)
  const asked: string[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const hit = Object.entries({ ...ANSWERS, ...answers }).find(([path]) => url.includes(path))
    if (hit) {
      asked.push(`${hit[0]} ${JSON.parse(init!.body as string).host}`)
      return hit[1]()
    }
    return signedIn ? json(200, me) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
  }))
  render(
    <MemoryRouter>
      <AuthProvider>
        <Routes>
          <Route path="/" element={<LandingHero />} />
          <Route path="*" element={<Where />} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
  return asked
}
const check = (text: string) => userEvent.type(screen.getByLabelText('Your website'), `${text}{Enter}`)

describe('checking a site from the hero', () => {
  it('replaces the sample incident with the visitor’s own results, problems first', async () => {
    const asked = mount()
    expect(screen.getByText(/^Sample incident\./)).toBeInTheDocument()
    await check(' shop.example.com ')
    const result = (await screen.findByRole('heading', { name: 'shop.example.com: 2 things need attention' })).closest('section')!
    expect(asked.sort()).toEqual(Object.keys(ANSWERS).sort().map((k) => `${k} shop.example.com`))
    expect(screen.queryByText(/^Sample incident\./)).not.toBeInTheDocument()
    expect(within(result).getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual([
      'Security headers: Grade F · Problem', 'SSL certificate: Expires in 9 days · Needs attention',
      'Website status: Up · Good', 'Domain registration: Registered for 240 more days · Good', 'DNS: Resolves · Good',
    ])
    // Only what needs attention is explained; the whole report is a click away.
    expect(within(result).getByText(/Renew it soon/)).toBeInTheDocument()
    expect(within(result).queryByText(/It answered with status 200/)).not.toBeInTheDocument()
    expect(within(result).getByRole('link', { name: 'See the full audit' })).toHaveAttribute('href', '/tools/website-audit?host=shop.example.com')
  })

  it('offers to keep watching, through sign-up, without promising alerts it doesn’t send', async () => {
    mount()
    await check('shop.example.com/a?b=c&d')
    const keep = await screen.findByRole('link', { name: 'Keep watching this site' })
    expect(keep.closest('.home-offer')).not.toHaveTextContent(/header/i) // header monitoring isn't built
    await userEvent.click(keep)
    expect(where()).toEqual({ to: '/register', state: { from: '/monitors/setup?domain=shop.example.com%2Fa%3Fb%3Dc%26d' } })
  })

  it('takes a signed-in visitor straight to the setup page', async () => {
    mount({ signedIn: true })
    await check('shop.example.com')
    await screen.findByRole('link', { name: 'Keep watching this site' })
    expect(screen.queryByText(/no credit card/i)).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'create a free account' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('link', { name: 'Keep watching this site' }))
    expect(where()).toEqual({ to: '/monitors/setup?domain=shop.example.com', state: null })
  })

  it('shows one message when nothing could be checked, and still offers an account', async () => {
    const bad = fail('INVALID_HOST', 'That does not look like a valid domain name.')
    mount({ answers: Object.fromEntries(Object.keys(ANSWERS).map((k) => [k, bad])) })
    await check('shop')
    expect(await screen.findByRole('alert')).toHaveTextContent('That does not look like a valid domain name.')
    expect(screen.queryByRole('link', { name: 'Keep watching this site' })).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'create a free account' })).toHaveAttribute('href', '/register')
    expect(screen.getByRole('button', { name: 'Check my site' })).toBeEnabled()
  })

  it('still shows the rest, and the offer, when one check fails', async () => {
    mount({ answers: { 'domain-check': fail('BUSY', 'The checker is busy. Try again in a minute.') } })
    await check('shop.example.com')
    expect(await screen.findByText('The checker is busy. Try again in a minute.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Keep watching this site' })).toBeInTheDocument()
  })

  it('asks for a website when the field is empty, and checks nothing', async () => {
    const asked = mount()
    await userEvent.click(screen.getByRole('button', { name: 'Check my site' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Enter your website, such as yourdomain.com.')
    expect(screen.getByLabelText('Your website')).toHaveFocus()
    expect(screen.getByLabelText('Your website')).toHaveAttribute('aria-invalid', 'true')
    expect(asked).toEqual([])
  })

  it('records the outcome and the click, never the site', async () => {
    mount()
    await check('shop.example.com')
    await userEvent.click(await screen.findByRole('link', { name: 'Keep watching this site' }))
    expect(vi.mocked(trackEvent).mock.calls).toEqual([
      ['tool_use', { tool: 'home' }], ['tool_result', { tool: 'home', status: '3/5' }], ['tool_cta_click', { tool: 'home' }],
    ])
  })
})
