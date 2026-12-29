import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { AcceptInvitePage } from './AuthPages'

afterEach(() => vi.unstubAllGlobals())
beforeEach(() => {
  document.cookie = 'csrf_token=t; path=/'
  window.localStorage.clear()
})

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function Where() {
  const l = useLocation()
  return <output data-testid="where">{l.pathname + l.search + ((l.state as { email?: string } | null)?.email ?? '')}</output>
}

const PREVIEW = { invitation: { organization_name: 'Acme', email: 'bob@example.com' } }

function mount(o: { signedInAs?: { email: string; verified?: boolean }; preview?: Promise<Response>; accept?: Promise<Response>; resend?: Promise<Response>; token?: string }) {
  const calls: { m: string; url: string; body?: any }[] = []
  let signedIn = Boolean(o.signedInAs)
  const account = { verified: o.signedInAs?.verified !== false }
  let previews = 0
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      const m = init?.method ?? 'GET'
      calls.push({ m, url, body: init?.body ? JSON.parse(init.body as string) : undefined })
      if (url.includes('/auth/me')) {
        if (!signedIn) return json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
        const orgs = [{ id: 'own', name: 'Mine', role: 'owner' }, ...(calls.some((c) => c.url.endsWith('/invitations/accept')) ? [{ id: 'team', name: 'Acme', role: 'member' }] : [])]
        return json(200, { user: { id: 'u', email: o.signedInAs!.email, email_verified_at: account.verified ? '2026-01-01T00:00:00Z' : null }, organizations: orgs })
      }
      if (url.endsWith('/auth/logout')) {
        signedIn = false
        return Promise.resolve(new Response(null, { status: 204 }))
      }
      if (url.endsWith('/invitations/preview')) return (previews++ === 0 && o.preview) || json(200, PREVIEW)
      if (url.endsWith('/auth/resend-verification')) return o.resend ?? Promise.resolve(new Response(null, { status: 202 }))
      if (url.endsWith('/invitations/accept')) return o.accept ?? json(200, { organization: { id: 'team', name: 'Acme', role: 'member' } })
      return json(404, {})
    }),
  )
  render(
    <MemoryRouter initialEntries={[`/accept-invite?token=${o.token ?? 'INVITE-1'}`]}>
      <AuthProvider>
        <Where />
        <Routes>
          <Route path="/accept-invite" element={<AcceptInvitePage />} />
          <Route path="/dashboard" element={<p>dashboard</p>} />
          <Route path="/login" element={<p>login page</p>} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
  return Object.assign(calls, { account })
}

describe('AcceptInvitePage', () => {
  it('says who the invitation is for, keeps the token out of the address bar, and offers to log in or sign up', async () => {
    const calls = mount({})
    expect(await screen.findByRole('heading', { level: 1, name: 'Join Acme on HawkEye' })).toBeInTheDocument()
    expect(screen.getAllByText('bob@example.com').length).toBeGreaterThan(0)
    expect(screen.getByTestId('where')).not.toHaveTextContent('INVITE-1')
    expect(calls.find((c) => c.url.endsWith('/invitations/preview'))?.body).toEqual({ token: 'INVITE-1' })
    expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute('href', '/login')
    expect(screen.getByRole('link', { name: 'Create account' })).toHaveAttribute('href', '/register')
    // Nothing has been accepted by merely opening the link.
    expect(calls.some((c) => c.url.endsWith('/invitations/accept'))).toBe(false)
  })

  it('joins the team with the signed-in account, switches to it and lands on the dashboard', async () => {
    const calls = mount({ signedInAs: { email: 'Bob@example.com' } })
    await userEvent.click(await screen.findByRole('button', { name: 'Accept invitation' }))
    expect(await screen.findByText('dashboard')).toBeInTheDocument()
    expect(calls.find((c) => c.url.endsWith('/invitations/accept'))?.body).toEqual({ token: 'INVITE-1', alerts: true })
    expect(window.localStorage.getItem('hawkeye_organization')).toBe('team')
  })

  it('lets the person join without receiving the team’s alerts', async () => {
    const calls = mount({ signedInAs: { email: 'bob@example.com' } })
    const box = await screen.findByLabelText(/Email me this team’s alerts/)
    expect(box).toBeChecked()
    await userEvent.click(box)
    await userEvent.click(screen.getByRole('button', { name: 'Accept invitation' }))
    expect(await screen.findByText('dashboard')).toBeInTheDocument()
    expect(calls.find((c) => c.url.endsWith('/invitations/accept'))?.body).toEqual({ token: 'INVITE-1', alerts: false })
  })

  it('says so when the team’s alert list was full, instead of leaving silently', async () => {
    mount({ signedInAs: { email: 'bob@example.com' }, accept: json(200, { organization: { id: 'team', name: 'Acme', role: 'member' }, alerts: 'full' }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Accept invitation' }))
    expect(await screen.findByText(/alert list is full/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Go to the dashboard' })).toHaveAttribute('href', '/dashboard')
  })

  it('does not offer to accept as the wrong account, and lets the person log out', async () => {
    mount({ signedInAs: { email: 'someone-else@example.com' } })
    expect(await screen.findByText(/signed in as/)).toHaveTextContent('someone-else@example.com, but this invitation is for bob@example.com')
    expect(screen.queryByRole('button', { name: 'Accept invitation' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Sign out and switch account' }))
    expect(await screen.findByRole('link', { name: 'Sign in' })).toBeInTheDocument()
  })

  it('fills in the invited address on the sign-in page, since only that one can accept', async () => {
    mount({})
    await userEvent.click(await screen.findByRole('link', { name: 'Sign in' }))
    expect(screen.getByTestId('where')).toHaveTextContent('/loginbob@example.com')
  })

  it('asks a new account to verify its address first, and offers to join as soon as it has', async () => {
    const m = mount({ signedInAs: { email: 'bob@example.com', verified: false } })
    expect(await screen.findByText(/Verify your email address first/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Accept invitation' })).not.toBeInTheDocument() // the server would refuse it
    m.account.verified = true // in the tab the emailed link opened
    // The page starts listening just after its text appears, so an event sent once can arrive too early and be missed.
    await waitFor(() => {
      window.dispatchEvent(new Event('focus'))
      expect(screen.getByRole('button', { name: 'Accept invitation' })).toBeEnabled()
    })
  })

  it('can be told that the address is verified, for someone who did it on another device', async () => {
    const m = mount({ signedInAs: { email: 'bob@example.com', verified: false } })
    await userEvent.click(await screen.findByRole('button', { name: 'I’ve verified it' }))
    expect(await screen.findByText(/isn’t verified yet/)).toBeInTheDocument()
    m.account.verified = true
    await userEvent.click(screen.getByRole('button', { name: 'I’ve verified it' }))
    expect(await screen.findByRole('button', { name: 'Accept invitation' })).toBeEnabled()
  })

  it('sends the verification link again, and says when it could not', async () => {
    mount({ signedInAs: { email: 'bob@example.com', verified: false }, resend: json(429, { error: { code: 'RATE_LIMITED', message: 'Too many attempts. Try again later.' } }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Send a new link' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Too many attempts. Try again later.')
  })

  it('shows the server’s message when it refuses, and lets them try again', async () => {
    mount({ signedInAs: { email: 'bob@example.com' }, accept: json(403, { error: { code: 'PLAN_LIMIT', message: 'This team is full.' } }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Accept invitation' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('This team is full.')
    expect(screen.getByRole('button', { name: 'Accept invitation' })).toBeEnabled()
  })

  it('says so when the link is no good', async () => {
    mount({ preview: json(400, { error: { code: 'INVALID_TOKEN', message: 'This invitation is invalid or has expired.' } }) })
    expect(await screen.findByRole('heading', { level: 1, name: 'This invitation doesn’t work' })).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent(/works for 7 days/)
    expect(screen.queryByRole('link', { name: 'Sign in' })).not.toBeInTheDocument()
  })

  it('says so when there is no token at all, as after a reload', async () => {
    mount({ token: '' })
    expect(await screen.findByRole('alert')).toHaveTextContent(/open the link in the email again/)
  })

  it('does not blame the invitation when the server could not be reached', async () => {
    mount({ preview: Promise.reject(new TypeError('offline')) })
    expect(await screen.findByRole('alert')).toHaveTextContent(/couldn’t load/)
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Join Acme on HawkEye' })).toBeInTheDocument()
  })
})
