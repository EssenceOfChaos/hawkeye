import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import plans from '../plans.json'
import { ConfirmAlertAddressPage, ForgotPasswordPage, LoginPage, RegisterPage, ResetPasswordPage, UnsubscribePage, VerifyEmailPage } from './AuthPages'
import { forgetPlanChoice, rememberPlanChoice } from '../planChoice'

afterEach(() => vi.unstubAllGlobals())
beforeEach(() => {
  document.cookie = 'csrf_token=t; path=/'
})

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function Where() {
  const l = useLocation()
  return <output data-testid="where">{l.pathname + l.search}</output>
}

function mount(path: string) {
  const posts: { url: string; body: any }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (url.includes('/auth/me')) return json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
    if (init?.method === 'POST') {
      posts.push({ url, body: init.body ? JSON.parse(init.body as string) : undefined })
      return Promise.resolve(new Response(null, { status: 204 }))
    }
    return json(404, {})
  }))
  render(
    <MemoryRouter initialEntries={[path]}>
      <AuthProvider>
        <Where />
        <Routes>
          <Route path="/reset-password" element={<ResetPasswordPage />} />
          <Route path="/verify-email" element={<VerifyEmailPage />} />
          <Route path="*" element={<p>elsewhere</p>} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
  return posts
}

describe('one-time tokens in links', () => {
  it('removes the token from the address bar but still uses it (password reset)', async () => {
    const posts = mount('/reset-password?token=SECRET123')
    await userEvent.type(await screen.findByLabelText('New password'), 'a-brand-new-password')
    expect(screen.getByTestId('where')).toHaveTextContent('/reset-password')
    expect(screen.getByTestId('where')).not.toHaveTextContent('SECRET123')
    await userEvent.click(screen.getByRole('button', { name: 'Update password' }))
    expect(posts[0]).toEqual({ url: '/api/v1/auth/reset-password', body: { token: 'SECRET123', password: 'a-brand-new-password', keep_api_access: false } })
  })

  it('removes the token and verifies the email (verification link)', async () => {
    const posts = mount('/verify-email?token=VERIFY456')
    expect(await screen.findByText(/Your email address is verified/)).toBeInTheDocument()
    expect(screen.getByTestId('where')).not.toHaveTextContent('VERIFY456')
    expect(posts.some((p) => p.url.endsWith('/auth/verify-email') && p.body.token === 'VERIFY456')).toBe(true)
  })

  it('goes back to the plan chosen before signing up, once the email address is verified', async () => {
    rememberPlanChoice('pro', 'year')
    mount('/verify-email?token=VERIFY456')
    expect(await screen.findByRole('link', { name: 'Continue to payment' })).toHaveAttribute('href', '/billing?plan=pro&interval=year')
    forgetPlanChoice()
  })
})

describe('VerifyEmailPage', () => {
  const invalid = () => json(400, { error: { code: 'INVALID_TOKEN', message: 'This link is invalid or has expired.' } })
  function open(path: string, o: { verified?: boolean; monitors?: number; verify?: (() => Promise<Response>)[]; resend?: () => Promise<Response> }) {
    const posts: string[] = []
    const verify = [...(o.verify ?? [])]
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
      if (url.includes('/auth/me')) return json(200, { user: { id: 'u', email: 'ada@example.com', email_verified_at: o.verified ? '2026-01-01T00:00:00Z' : null }, organizations: [] })
      if (init?.method === 'POST') posts.push(url)
      if (url.includes('/auth/verify-email')) return (verify.shift() ?? (() => Promise.resolve(new Response(null, { status: 204 }))))()
      if (url.includes('/auth/resend-verification')) return o.resend?.() ?? Promise.resolve(new Response(null, { status: 202 }))
      if (url.endsWith('/usage') && o.monitors !== undefined) return json(200, { usage: { monitors_used: o.monitors, monitor_limit: 5 } })
      return json(404, {})
    }))
    render(<MemoryRouter initialEntries={[path]}><AuthProvider><VerifyEmailPage /></AuthProvider></MemoryRouter>)
    return posts
  }

  it('says the address is verified and leads on to the dashboard', async () => {
    open('/verify-email?token=T', {})
    expect(await screen.findByRole('heading', { level: 1, name: 'You’re verified' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Go to the dashboard' })).toHaveAttribute('href', '/dashboard')
  })

  it('suggests adding a monitor only to someone without one, and says alerts are on to the rest', async () => {
    open('/verify-email?token=T', { monitors: 2 })
    expect(await screen.findByText('Your alerts are on')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '2 monitors' })).toHaveAttribute('href', '/monitors')
    expect(screen.queryByText('Watch a website')).not.toBeInTheDocument()
  })

  it('suggests a first monitor to someone who has none', async () => {
    open('/verify-email?token=T', { monitors: 0 })
    expect(await screen.findByText('Watch a website')).toBeInTheDocument()
    expect(screen.queryByText('Your alerts are on')).not.toBeInTheDocument()
  })

  it('does not call a used link broken when the address is already verified (the link opened twice)', async () => {
    open('/verify-email?token=USED', { verified: true, verify: [invalid] })
    expect(await screen.findByRole('heading', { level: 1, name: 'You’re verified' })).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('does not call it broken after a reload either, and asks the server nothing', async () => {
    const posts = open('/verify-email', { verified: true })
    expect(await screen.findByRole('heading', { level: 1, name: 'You’re verified' })).toBeInTheDocument()
    expect(posts).toEqual([])
  })

  it('sends a new link when this one is dead', async () => {
    const posts = open('/verify-email?token=OLD', { verify: [invalid] })
    expect(await screen.findByRole('heading', { level: 1, name: 'This link doesn’t work' })).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent(/for 48 hours/)
    await userEvent.click(screen.getByRole('button', { name: 'Send a new link' }))
    expect(await screen.findByText(/new link is on its way to/)).toHaveTextContent('ada@example.com')
    expect(posts.at(-1)).toContain('/auth/resend-verification')
  })

  it('says why a new link could not be sent', async () => {
    open('/verify-email', { resend: () => json(429, { error: { code: 'RATE_LIMITED', message: 'Too many attempts. Try again later.' } }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Send a new link' }))
    expect(await screen.findByText('Too many attempts. Try again later.')).toBeInTheDocument()
  })

  it('can try again when the server could not be reached', async () => {
    open('/verify-email?token=T', { verify: [() => Promise.reject(new TypeError('offline'))] })
    await userEvent.click(await screen.findByRole('button', { name: 'Try again' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'You’re verified' })).toBeInTheDocument()
  })
})

describe('arriving at sign-in or sign-up from an emailed link', () => {
  function at(path: string, state: unknown) {
    vi.stubGlobal('fetch', vi.fn((url: string) => (url.includes('/auth/me') ? json(401, {}) : json(200, { providers: [] }))))
    render(<MemoryRouter initialEntries={[{ pathname: path, state }]}><AuthProvider><Routes><Route path="/login" element={<LoginPage />} /><Route path="/register" element={<RegisterPage />} /></Routes></AuthProvider></MemoryRouter>)
  }

  it('fills in the invited address, on both pages', async () => {
    at('/login', { from: '/accept-invite?token=T', email: 'bob@example.com' })
    expect(screen.getByLabelText('Email')).toHaveValue('bob@example.com')
    await userEvent.click(screen.getByRole('link', { name: 'Sign up free' }))
    expect(screen.getByLabelText('Email')).toHaveValue('bob@example.com')
  })

  it('says why a verification link asks for a sign-in', () => {
    at('/login', { from: '/verify-email?token=T' })
    expect(screen.getByText('Sign in to finish verifying your email address.')).toBeInTheDocument()
  })

  it('says nothing extra on an ordinary sign-in', () => {
    at('/login', null)
    expect(screen.queryByText(/finish verifying/)).not.toBeInTheDocument()
  })
})

/** Opens a page from an emailed link, signed out, with the server's answers in turn (then 204). */
function openLink(path: string, ...answers: (() => Promise<Response>)[]) {
  const posts: { url: string; body: unknown }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (init?.method !== 'POST') return json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
    posts.push({ url, body: init.body ? JSON.parse(init.body as string) : undefined })
    return (answers.shift() ?? (() => Promise.resolve(new Response(null, { status: 204 }))))()
  }))
  render(<MemoryRouter initialEntries={[path]}><AuthProvider><Where /><Routes><Route path="/confirm-alert-address" element={<ConfirmAlertAddressPage />} /><Route path="/unsubscribe" element={<UnsubscribePage />} /></Routes></AuthProvider></MemoryRouter>)
  return posts
}
const invalidLink = () => json(400, { error: { code: 'INVALID_TOKEN', message: 'This link is invalid or has expired.' } })
const offline = () => Promise.reject(new TypeError('offline'))

describe('ConfirmAlertAddressPage', () => {
  it('asks first, so a mail scanner opening the link signs nobody up, then uses the token without leaving it in the address bar', async () => {
    const posts = openLink('/confirm-alert-address?token=ALERT789')
    const confirm = await screen.findByRole('button', { name: 'Yes, send me alerts' })
    expect(posts).toHaveLength(0)
    expect(screen.getByTestId('where')).not.toHaveTextContent('ALERT789')
    await userEvent.click(confirm)
    expect(await screen.findByRole('heading', { level: 1, name: 'You’re on the alert list' })).toBeInTheDocument()
    expect(posts).toEqual([{ url: '/api/v1/notification-settings/confirm', body: { token: 'ALERT789' } }])
  })

  it('says before anyone agrees how to stop the alerts later', async () => {
    openLink('/confirm-alert-address?token=T')
    expect(await screen.findByRole('complementary', { name: 'Before you agree' })).toHaveTextContent(/person who added you/)
  })

  it('explains a dead link, including to someone who has already confirmed', async () => {
    openLink('/confirm-alert-address?token=USED', invalidLink)
    await userEvent.click(await screen.findByRole('button', { name: 'Yes, send me alerts' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'This link doesn’t work' })).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent(/for 48 hours.*Already confirmed\?/)
  })

  it('explains a reload, which loses the link’s token', async () => {
    openLink('/confirm-alert-address')
    expect(await screen.findByRole('alert')).toHaveTextContent(/open the link in the email again/)
    expect(screen.queryByRole('button', { name: 'Yes, send me alerts' })).not.toBeInTheDocument()
  })

  it('keeps the button when the server could not be reached', async () => {
    openLink('/confirm-alert-address?token=T', offline)
    await userEvent.click(await screen.findByRole('button', { name: 'Yes, send me alerts' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not reach the server. Try again.')
    await userEvent.click(screen.getByRole('button', { name: 'Yes, send me alerts' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'You’re on the alert list' })).toBeInTheDocument()
  })
})

describe('UnsubscribePage', () => {
  it('asks first, so a link scanner opening the page unsubscribes nobody, then uses the token without leaving it in the address bar', async () => {
    const posts = openLink('/unsubscribe?token=UNSUB-1')
    expect(await screen.findByRole('heading', { level: 1, name: 'Stop the getting-started emails?' })).toBeInTheDocument()
    expect(posts).toHaveLength(0)
    expect(screen.getByTestId('where')).not.toHaveTextContent('UNSUB-1')
    await userEvent.click(screen.getByRole('button', { name: 'Stop these emails' }))
    expect(await screen.findByText(/won’t send you any more getting-started emails/)).toBeInTheDocument()
    expect(posts).toEqual([{ url: '/api/v1/lifecycle/unsubscribe?token=UNSUB-1&list=onboarding', body: undefined }])
  })

  it('stops only the weekly summary from the summary’s own link, and says how to get it back', async () => {
    const posts = openLink('/unsubscribe?token=UNSUB-2&list=weekly_summary')
    expect(await screen.findByRole('heading', { level: 1, name: 'Stop the weekly summary?' })).toBeInTheDocument()
    expect(screen.getByTestId('where')).not.toHaveTextContent('UNSUB-2')
    await userEvent.click(screen.getByRole('button', { name: 'Stop these emails' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'You’re unsubscribed' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Email preferences' })).toHaveAttribute('href', '/account')
    expect(posts).toEqual([{ url: '/api/v1/lifecycle/unsubscribe?token=UNSUB-2&list=weekly_summary', body: undefined }])
  })

  it('says that alerts and security emails keep coming', async () => {
    openLink('/unsubscribe?token=T')
    expect(await screen.findByRole('complementary', { name: 'What you’ll still get' })).toHaveTextContent(/Alerts.*security/)
  })

  it('treats a list it does not know as the getting-started emails', async () => {
    openLink('/unsubscribe?token=UNSUB-3&list=everything')
    expect(await screen.findByRole('heading', { level: 1, name: 'Stop the getting-started emails?' })).toBeInTheDocument()
  })

  it('offers help when the link is not valid', async () => {
    openLink('/unsubscribe?token=WRONG', invalidLink)
    await userEvent.click(await screen.findByRole('button', { name: 'Stop these emails' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'This link doesn’t work' })).toBeInTheDocument()
    expect(within(screen.getByRole('alert')).getByRole('link', { name: 'Contact us' })).toHaveAttribute('href', '/contact')
  })

  it('does not offer to unsubscribe when the link has no token', async () => {
    openLink('/unsubscribe')
    expect(await screen.findByRole('alert')).toHaveTextContent(/open the link in the email again/)
    expect(screen.queryByRole('button', { name: 'Stop these emails' })).not.toBeInTheDocument()
  })

  it('keeps the button when the server could not be reached, rather than calling the link bad', async () => {
    openLink('/unsubscribe?token=T', offline)
    await userEvent.click(await screen.findByRole('button', { name: 'Stop these emails' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not reach the server. Try again.')
    await userEvent.click(screen.getByRole('button', { name: 'Stop these emails' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'You’re unsubscribed' })).toBeInTheDocument()
  })
})

describe('the logo on the account pages', () => {
  it('links back to the home page from sign-in and sign-up', () => {
    for (const Page of [LoginPage, RegisterPage]) {
      const { unmount } = render(<MemoryRouter><AuthProvider><Page /></AuthProvider></MemoryRouter>)
      expect(screen.getByRole('link', { name: 'HawkEye home' })).toHaveAttribute('href', '/')
      unmount()
    }
  })
})

describe('what the sign-up and sign-in pages say', () => {
  const show = (path: string, state?: unknown) => {
    vi.stubGlobal('fetch', vi.fn((url: string) => (url.includes('/auth/me') ? json(401, {}) : json(200, { providers: [] }))))
    return render(
      <MemoryRouter initialEntries={[{ pathname: path, state }]}>
        <AuthProvider>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/register" element={<RegisterPage />} />
          </Routes>
        </AuthProvider>
      </MemoryRouter>,
    )
  }
  const plan = (code: string) => plans.find((p) => p.code === code)!

  it('lists what the Free plan includes beside the sign-up form, from plans.json', () => {
    show('/register')
    expect(screen.getByRole('heading', { level: 1, name: 'Create your free account' })).toBeInTheDocument()
    const aside = screen.getByRole('complementary', { name: 'What you get on Free' })
    expect(aside).toHaveTextContent(`${plan('free').max_monitors} monitors`)
    expect(aside).toHaveTextContent(`${plan('free').max_domains} domains`)
    expect(aside).toHaveTextContent('1 public status page')
    expect(aside).toHaveTextContent('isn’t a trial')
  })

  it('lists the chosen plan instead for someone who came from a pricing card, and doesn’t call it free', () => {
    show('/register', { from: '/billing?plan=pro', plan: 'Pro' })
    expect(screen.getByRole('heading', { level: 1, name: 'Create your account' })).toBeInTheDocument()
    const aside = screen.getByRole('complementary', { name: 'What you get on Pro' })
    expect(aside).toHaveTextContent(`${plan('pro').max_monitors} monitors`)
    expect(aside).toHaveTextContent(`${plan('pro').max_status_pages} public status pages`)
    expect(aside).not.toHaveTextContent('isn’t a trial')
  })

  it('links the terms beside the buttons that agree to them', () => {
    show('/register')
    expect(screen.getByRole('link', { name: 'Terms' })).toHaveAttribute('href', '/terms')
    expect(screen.getByRole('link', { name: 'Privacy policy' })).toHaveAttribute('href', '/privacy')
  })

  it('shows only the form on the sign-in page, with no panel about problems', () => {
    show('/login')
    expect(screen.getByRole('link', { name: 'Forgot your password?' })).toHaveAttribute('href', '/forgot-password')
    expect(screen.queryByRole('complementary')).not.toBeInTheDocument()
  })

  it.each(['/login', '/register'])('lets people check the password they typed on %s', async (path) => {
    show(path)
    const field = screen.getByLabelText('Password')
    await userEvent.type(field, 'my-long-password')
    expect(field).toHaveAttribute('type', 'password')
    await userEvent.click(screen.getByRole('button', { name: 'Show password' }))
    expect(field).toHaveAttribute('type', 'text')
    expect(field).toHaveValue('my-long-password')
    await userEvent.click(screen.getByRole('button', { name: 'Hide password' }))
    expect(field).toHaveAttribute('type', 'password')
  })
})

describe('resetting a password', () => {
  function show(path: string, reply: () => Promise<Response> = () => Promise.resolve(new Response(null, { status: 204 }))) {
    const posts: unknown[] = []
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
      if (url.includes('/auth/me')) return json(401, {})
      if (init?.method !== 'POST') return json(200, { providers: [] })
      posts.push(JSON.parse(init.body as string))
      return reply()
    }))
    render(
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/forgot-password" element={<ForgotPasswordPage />} />
            <Route path="/reset-password" element={<ResetPasswordPage />} />
          </Routes>
        </AuthProvider>
      </MemoryRouter>,
    )
    return posts
  }
  const save = async () => {
    await userEvent.type(screen.getByLabelText('New password'), 'a-brand-new-password')
    await userEvent.click(screen.getByRole('button', { name: 'Update password' }))
  }

  it('brings along the email already typed on the sign-in page', async () => {
    show('/login')
    await userEvent.type(screen.getByLabelText('Email'), 'ada@example.com')
    await userEvent.click(screen.getByRole('link', { name: 'Forgot your password?' }))
    expect(screen.getByLabelText('Email')).toHaveValue('ada@example.com')
  })

  it('says where the link went without saying whether an account exists, and lets people fix the address', async () => {
    const posts = show('/forgot-password')
    expect(screen.getByRole('complementary', { name: 'What happens next' })).toHaveTextContent('1 hour')
    await userEvent.type(screen.getByLabelText('Email'), 'ada@exmple.com')
    await userEvent.click(screen.getByRole('button', { name: 'Send reset link' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Check your email' })).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('If an account exists for ada@exmple.com')
    await userEvent.click(screen.getByRole('button', { name: 'Send again or change the address' }))
    expect(screen.getByLabelText('Email')).toHaveValue('ada@exmple.com')
    expect(posts).toEqual([{ email: 'ada@exmple.com' }])
  })

  it('warns that a reset signs out every device and stops API keys, before it is saved', () => {
    show('/reset-password?token=T')
    const aside = screen.getByRole('complementary', { name: 'When you save it' })
    expect(aside).toHaveTextContent('signed out everywhere')
    expect(aside).toHaveTextContent('API keys and connected apps stop working')
  })

  it('leads to signing in once the password is changed', async () => {
    show('/reset-password?token=T')
    await save()
    expect(await screen.findByRole('heading', { level: 1, name: 'Password updated' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Sign in' })).toHaveAttribute('href', '/login')
  })

  it('revokes API keys and connected apps unless people turn that off', async () => {
    const posts = show('/reset-password?token=T')
    const aside = screen.getByRole('complementary', { name: 'When you save it' })
    const box = screen.getByRole('checkbox', { name: 'Revoke my API keys and disconnect my apps' })
    expect(box).toBeChecked()
    expect(box).toHaveAccessibleDescription(/someone else may have used your account/)
    expect(aside).toHaveTextContent('API keys and connected apps stop working')
    await userEvent.click(box)
    expect(aside).toHaveTextContent('API keys and connected apps keep working')
    expect(aside).toHaveTextContent('signed out everywhere')
    await save()
    expect(posts).toEqual([{ token: 'T', password: 'a-brand-new-password', keep_api_access: true }])
    expect(await screen.findByRole('link', { name: 'API keys page' })).toHaveAttribute('href', '/api-keys')
  })

  it('offers a new link, not a dead form, when the address has no token', () => {
    show('/reset-password')
    expect(screen.queryByLabelText('New password')).toBeNull()
    expect(screen.getByRole('link', { name: 'Get a new link' })).toHaveAttribute('href', '/forgot-password')
  })

  it('offers a new link when the server says the link has expired', async () => {
    show('/reset-password?token=OLD', () => json(400, { error: { code: 'INVALID_TOKEN', message: 'This link is invalid or has expired.' } }))
    await save()
    expect(await screen.findByRole('link', { name: 'Get a new link' })).toHaveAttribute('href', '/forgot-password')
  })

  it('keeps the form when only the password was refused', async () => {
    show('/reset-password?token=T', () => json(400, { error: { code: 'VALIDATION_ERROR', message: 'One or more fields are invalid.', details: { fields: { password: 'Choose a less common password.' } } } }))
    await save()
    expect(await screen.findByText('Choose a less common password.')).toBeInTheDocument()
    expect(screen.getByLabelText('New password')).toHaveValue('a-brand-new-password')
  })
})

describe('after signing up', () => {
  async function signUp(state: unknown, button = 'Create free account') {
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
      if (init?.method === 'POST' && url.includes('/auth/register')) return json(201, { user: { id: 'u', email: 'a@b.co', email_verified_at: null }, organizations: [] })
      if (url.includes('/auth/me')) return json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
      return json(200, { providers: [] })
    }))
    render(
      <MemoryRouter initialEntries={[{ pathname: '/register', state }]}>
        <AuthProvider>
          <Routes>
            <Route path="/register" element={<RegisterPage />} />
            <Route path="*" element={<Where />} />
          </Routes>
        </AuthProvider>
      </MemoryRouter>,
    )
    await userEvent.type(screen.getByLabelText('Email'), 'a@b.co')
    await userEvent.type(screen.getByLabelText(/Password/), 'a-long-enough-password')
    await userEvent.click(screen.getByRole('button', { name: button }))
    return (await screen.findByTestId('where')).textContent
  }

  it('opens the setup page with the domain from the home page', async () => {
    expect(await signUp({ from: '/monitors/setup?domain=example.com' })).toBe('/monitors/setup?domain=example.com')
  })

  it('opens the dashboard when there is nowhere else to go', async () => {
    expect(await signUp(null)).toBe('/dashboard')
  })

  it('goes on to pay for the plan chosen on a pricing card, and says so before creating the account', async () => {
    const landed = signUp({ from: '/billing?plan=pro&interval=year', plan: 'Pro' }, 'Create account')
    expect(screen.getByText(/then pay for Pro at checkout/)).toBeInTheDocument()
    expect(screen.queryByText(/no credit card needed/)).not.toBeInTheDocument()
    expect(await landed).toBe('/billing?plan=pro&interval=year')
  })

  it('keeps the chosen plan when going from sign-in to sign-up', async () => {
    vi.stubGlobal('fetch', vi.fn((url: string) => (url.includes('/auth/me') ? json(401, {}) : json(200, { providers: [] }))))
    render(
      <MemoryRouter initialEntries={[{ pathname: '/login', state: { from: '/billing?plan=pro', plan: 'Pro' } }]}>
        <AuthProvider>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/register" element={<RegisterPage />} />
          </Routes>
        </AuthProvider>
      </MemoryRouter>,
    )
    await userEvent.click(screen.getByRole('link', { name: 'Sign up free' }))
    expect(screen.getByText(/then pay for Pro at checkout/)).toBeInTheDocument()
  })

  it('never follows an address on another site', async () => {
    expect(await signUp({ from: '//evil.example' })).toBe('/dashboard')
  })
})
