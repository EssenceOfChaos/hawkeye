import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useEffect } from 'react'
import { MemoryRouter, useLocation } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AppRoutes } from './App'
import { AuthProvider } from './AuthProvider'

afterEach(() => vi.unstubAllGlobals())

function jsonResponse(status: number, body: unknown) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))
}

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('routing', () => {
  it('shows the 404 page for an unknown address instead of redirecting a visitor who is not signed in', async () => {
    vi.stubGlobal('fetch', vi.fn(() => jsonResponse(401, { error: { code: 'UNAUTHENTICATED', message: 'Authentication required.' } })))
    renderAt('/no-such-page')
    expect(await screen.findByRole('heading', { level: 1, name: /Beyond our field of view/ })).toBeInTheDocument()
  })

  it('shows the 404 page for an unknown address to signed-in users too', async () => {
    const user = { id: 'u', email: 'a@example.com', email_verified_at: '2026-01-01T00:00:00Z' }
    vi.stubGlobal('fetch', vi.fn(() => jsonResponse(200, { user, organizations: [] })))
    renderAt('/monitors/1/unknown/extra')
    expect(await screen.findByRole('heading', { level: 1, name: /Beyond our field of view/ })).toBeInTheDocument()
  })

  it('sends anonymous visitors to the login page', async () => {
    vi.stubGlobal('fetch', vi.fn(() => jsonResponse(401, { error: { code: 'UNAUTHENTICATED', message: 'Authentication required.' } })))
    renderAt('/monitors')
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument()
  })

  it('brings a visitor back to the page they were sent from once they sign in (the emailed "add your first website" link)', async () => {
    const user = { id: 'u', email: 'a@example.com', email_verified_at: '2026-01-01T00:00:00Z' }
    let signedIn = false
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) => {
        if (url.includes('/auth/login')) {
          signedIn = true
          return jsonResponse(200, { user, organizations: [] })
        }
        if (url.includes('/auth/me')) return signedIn ? jsonResponse(200, { user, organizations: [] }) : jsonResponse(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
        if (url.includes('/usage')) return jsonResponse(200, { usage: { plan: { name: 'Free', max_monitors: 5 }, monitors_used: 0, monitor_limit: 5, over_limit: false, next_plan: null } })
        return init?.method === 'POST' ? jsonResponse(200, {}) : jsonResponse(200, { monitors: [], total: 0 })
      }),
    )
    document.cookie = 'csrf_token=t; path=/'
    renderAt('/monitors/new')
    await userEvent.type(await screen.findByLabelText('Email'), 'a@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'a-long-password')
    await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByRole('heading', { name: /Add a (website|monitor)/i })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: /dashboard/i })).not.toBeInTheDocument()
  })

  it('verifies the email address after signing in when the emailed link was opened signed out, without showing its token in the address', async () => {
    const user = { id: 'u', email: 'a@example.com', email_verified_at: null }
    let signedIn = false
    const verified: unknown[] = []
    const addresses: string[] = []
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
      if (url.includes('/auth/login')) signedIn = true
      if (url.includes('/auth/verify-email')) {
        verified.push(JSON.parse(init!.body as string))
        return Promise.resolve(new Response(null, { status: 204 }))
      }
      if (url.includes('/auth/me') && !signedIn) return jsonResponse(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
      if (url.includes('/usage')) return jsonResponse(200, { usage: { monitors_used: 0 } })
      return jsonResponse(200, { user, organizations: [], providers: [] })
    }))
    document.cookie = 'csrf_token=t; path=/'
    function Address() {
      const l = useLocation()
      useEffect(() => void addresses.push(l.pathname + l.search))
      return null
    }
    render(<MemoryRouter initialEntries={['/verify-email?token=VERIFY456']}><AuthProvider><AppRoutes /><Address /></AuthProvider></MemoryRouter>)
    await userEvent.type(await screen.findByLabelText('Email'), 'a@example.com')
    expect(addresses.at(-1)).toBe('/login')
    expect(verified).toEqual([]) // opening the link alone, as a mail scanner does, verifies nothing
    await userEvent.type(screen.getByLabelText('Password'), 'a-long-password')
    await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByText(/Your email address is verified/)).toBeInTheDocument()
    expect(screen.getAllByRole('main')).toHaveLength(1)
    expect(screen.queryByRole('navigation', { name: 'Main' })).not.toBeInTheDocument() // shown on its own, like the sign-in page
    expect(verified).toEqual([{ token: 'VERIFY456' }])
    await waitFor(() => expect(addresses.at(-1)).toBe('/verify-email'))
  })

  it('shows the monitors page to signed-in users', async () => {
    const user = { id: 'u', email: 'a@example.com', email_verified_at: '2026-01-01T00:00:00Z' }
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) => {
        if (url.includes('/auth/me')) return jsonResponse(200, { user, organizations: [] })
        if (url.includes('/usage')) return jsonResponse(200, { usage: { plan: { name: 'Free', max_monitors: 5 }, monitors_used: 0, monitor_limit: 5, over_limit: false, next_plan: null } })
        return jsonResponse(200, { monitors: [], total: 0 })
      }),
    )
    renderAt('/monitors')
    expect(await screen.findByRole('heading', { name: 'Add your first website' })).toBeInTheDocument()
    expect(screen.getByText(/of/)).toBeInTheDocument()
  })
})
