import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { WaitlistConfirmPage, WaitlistLeavePage } from '../pages/AuthPages'
import { COMING_SOON } from '../comingSoon'
import { ComingSoon } from './ComingSoon'
import { NotifyMe } from './NotifyMe'

afterEach(() => vi.unstubAllGlobals())
beforeEach(() => {
  document.cookie = 'csrf_token=t; path=/'
})

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function stub(opts: { user?: 'verified' | 'unverified'; reply?: () => Promise<Response> } = {}) {
  const posts: { url: string; body: any }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (url.includes('/auth/me')) {
      return opts.user
        ? json(200, { user: { id: 'u', email: 'me@example.org', email_verified_at: opts.user === 'verified' ? '2026-01-01T00:00:00Z' : null }, organizations: [] })
        : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
    }
    if (init?.method === 'POST') {
      posts.push({ url, body: init.body ? JSON.parse(init.body as string) : undefined })
      return opts.reply ? opts.reply() : json(202, { status: 'check_email' })
    }
    return json(404, {})
  }))
  return posts
}

function mountSection() {
  render(
    <MemoryRouter>
      <AuthProvider>
        <ComingSoon />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('NotifyMe outside the landing page', () => {
  it('signs up for security monitoring, and reports once that someone started', async () => {
    const posts = stub()
    const onStart = vi.fn()
    render(
      <MemoryRouter>
        <AuthProvider>
          <NotifyMe feature="security_monitoring" title="security monitoring" onStart={onStart} />
        </AuthProvider>
      </MemoryRouter>,
    )
    expect(onStart).not.toHaveBeenCalled()
    await userEvent.click(await screen.findByRole('button', { name: 'Get notified about security monitoring' }))
    await userEvent.type(screen.getByLabelText('Your email address'), 'visitor@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Notify me' }))
    expect(await screen.findByText(/Check your inbox/)).toBeInTheDocument()
    expect(posts.map((p) => p.body)).toEqual([{ feature: 'security_monitoring', email: 'visitor@example.com', company: '' }])
    expect(onStart).toHaveBeenCalledTimes(1)
  })

  it('reports the start for someone signed in, who joins in one click, and not again when they retry', async () => {
    let fail = true
    stub({ user: 'verified', reply: () => (fail ? json(500, { error: { code: 'INTERNAL_ERROR', message: 'x' } }) : json(200, { status: 'added' })) })
    const onStart = vi.fn()
    render(
      <MemoryRouter>
        <AuthProvider>
          <NotifyMe feature="security_monitoring" title="security monitoring" onStart={onStart} />
        </AuthProvider>
      </MemoryRouter>,
    )
    const button = () => screen.findByRole('button', { name: 'Get notified about security monitoring' })
    await screen.findByRole('button')
    await vi.waitFor(() => expect(fetch).toHaveBeenCalled())
    await userEvent.click(await button())
    fail = false
    await userEvent.click(await button())
    expect(await screen.findByText(/You’re on the list/)).toBeInTheDocument()
    expect(onStart).toHaveBeenCalledTimes(1)
  })
})

describe('Coming soon', () => {
  it('doesn’t offer security monitoring: only the security report may feed that count', () => {
    stub()
    mountSection()
    expect(screen.queryByText(/security monitoring/i)).not.toBeInTheDocument()
  })

  it('shows every coming-soon feature with its own "Get notified" button', async () => {
    stub()
    mountSection()
    for (const f of COMING_SOON) {
      expect(screen.getByRole('heading', { name: f.title })).toBeInTheDocument()
      expect(await screen.findByRole('button', { name: `Get notified about ${f.title}` })).toBeInTheDocument()
    }
  })

  it('asks a signed-out visitor for an address, then to confirm it from their inbox', async () => {
    const posts = stub()
    mountSection()
    await userEvent.click(await screen.findByRole('button', { name: 'Get notified about Email updates for status page visitors' }))
    await userEvent.type(screen.getByLabelText('Your email address'), 'visitor@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Notify me' }))
    expect(await screen.findByText(/Check your inbox/)).toBeInTheDocument()
    expect(posts).toEqual([{ url: expect.stringContaining('/waitlist'), body: { feature: 'status_page_subscribers', email: 'visitor@example.com', company: '' } }])
  })

  it('adds a verified, signed-in person in one click', async () => {
    const posts = stub({ user: 'verified', reply: () => json(200, { status: 'added' }) })
    mountSection()
    await userEvent.click(await screen.findByRole('button', { name: 'Get notified about Email updates for status page visitors' }))
    expect(await screen.findByText(/You’re on the list\. We’ll email me@example\.org/)).toBeInTheDocument()
    expect(posts[0].body).toEqual({ feature: 'status_page_subscribers', company: '' })
    expect(screen.queryByLabelText('Your email address')).not.toBeInTheDocument()
  })

  it('asks an unverified, signed-in person for an address like anyone else', async () => {
    stub({ user: 'unverified' })
    mountSection()
    await userEvent.click(await screen.findByRole('button', { name: 'Get notified about Email updates for status page visitors' }))
    expect(screen.getByLabelText('Your email address')).toBeInTheDocument()
  })

  it('shows the error when signing up fails', async () => {
    stub({ reply: () => json(400, { error: { code: 'VALIDATION_ERROR', message: 'Enter a valid email address.' } }) })
    mountSection()
    await userEvent.click(await screen.findByRole('button', { name: 'Get notified about Email updates for status page visitors' }))
    await userEvent.type(screen.getByLabelText('Your email address'), 'a@b.co')
    await userEvent.click(screen.getByRole('button', { name: 'Notify me' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Enter a valid email address.')
  })
})

function mountPage(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <AuthProvider>
        <Routes>
          <Route path="/waitlist/confirm" element={<WaitlistConfirmPage />} />
          <Route path="/waitlist/leave" element={<WaitlistLeavePage />} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('waitlist links', () => {
  const invalid = () => json(400, { error: { code: 'INVALID_TOKEN', message: 'x' } })
  const ok = () => Promise.resolve(new Response(null, { status: 204 }))
  const heading = (name: string) => screen.findByRole('heading', { level: 1, name })
  /** The server can't be reached the first time, then answers with `then`. */
  const offlineOnce = (then: () => Promise<Response>) => {
    let first = true
    return () => {
      if (!first) return then()
      first = false
      return Promise.reject(new TypeError('offline'))
    }
  }

  it('confirms only when the button is pressed, never just by opening the link', async () => {
    const posts = stub({ reply: () => json(200, { feature: 'multi-step API checks' }) })
    mountPage('/waitlist/confirm?token=TOKEN1')
    const button = await screen.findByRole('button', { name: 'Yes, email me' })
    expect(posts).toEqual([])
    await userEvent.click(button)
    expect(await heading('You’re on the list')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('We’ll email you once, when HawkEye launches multi-step API checks.')
    expect(posts).toEqual([{ url: expect.stringContaining('/waitlist/confirm'), body: { token: 'TOKEN1' } }])
  })

  it('explains a dead confirmation link, including to someone who has already confirmed', async () => {
    stub({ reply: invalid })
    mountPage('/waitlist/confirm?token=OLD')
    await userEvent.click(await screen.findByRole('button', { name: 'Yes, email me' }))
    expect(await heading('This link doesn’t work')).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent(/for 48 hours.*Already confirmed\?.*sign up again/)
  })

  it('explains a reload, which loses the link’s token, on both pages', async () => {
    stub()
    mountPage('/waitlist/confirm')
    expect(await screen.findByRole('alert')).toHaveTextContent(/open the link in the email again/)
    cleanup()
    mountPage('/waitlist/leave')
    expect(await screen.findByRole('alert')).toHaveTextContent(/open the link in the email again/)
    expect(screen.getByRole('link', { name: 'Contact us' })).toHaveAttribute('href', '/contact')
  })

  it('removes an address only when the button is pressed', async () => {
    const posts = stub({ reply: ok })
    mountPage('/waitlist/leave?token=00000000-0000-0000-0000-000000000001')
    const button = await screen.findByRole('button', { name: 'Take me off the list' })
    expect(posts).toEqual([])
    await userEvent.click(button)
    expect(await heading('You’re off the list')).toBeInTheDocument()
    expect(posts[0].body).toEqual({ token: '00000000-0000-0000-0000-000000000001' })
  })

  it('keeps the button when the server could not be reached, rather than calling the link bad', async () => {
    stub({ reply: offlineOnce(() => json(200, { feature: 'x' })) })
    mountPage('/waitlist/confirm?token=T')
    await userEvent.click(await screen.findByRole('button', { name: 'Yes, email me' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not reach the server. Try again.')
    await userEvent.click(screen.getByRole('button', { name: 'Yes, email me' }))
    expect(await heading('You’re on the list')).toBeInTheDocument()
    cleanup()
    stub({ reply: offlineOnce(ok) })
    mountPage('/waitlist/leave?token=T')
    await userEvent.click(await screen.findByRole('button', { name: 'Take me off the list' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not reach the server. Try again.')
    await userEvent.click(screen.getByRole('button', { name: 'Take me off the list' }))
    expect(await heading('You’re off the list')).toBeInTheDocument()
  })
})
