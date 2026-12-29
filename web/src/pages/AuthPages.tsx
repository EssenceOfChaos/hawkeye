import { useCallback, useEffect, useState, type SubmitEvent } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router'
import { api, ApiError } from '../api'
import { afterLoginPath } from '../navigation'
import { planChoicePath } from '../planChoice'
import { Alert } from '../components/Alert'
import { useAuth } from '../auth'
import { BrandMark } from '../components/Brand'
import { Field } from '../components/Field'
import { PasswordField } from '../components/PasswordField'
import { ConfirmAlertAside, ForgotPasswordAside, InviteAside, ResetPasswordAside, SignInAside, SignUpAside, UnsubscribeAside, VerifiedAside, WaitlistAside } from '../components/AuthAside'
import { CodeInput } from '../components/CodeInput'
import { Toggle } from '../components/Toggle'
import { LastUsedBadge, SocialButtons } from '../components/SocialButtons'
import plans from '../plans.json'
import { lastUsed, readSocialReturn, rememberSignIn, socialError } from '../socialSignIn'

const FREE_MONITORS = plans.find((p) => p.code === 'free')!.max_monitors

/** "Continue with Google / GitHub", then "or" and the email form, which works as before. The "or" shows only when a button does. */
function SocialChoice({ next }: { next: string }) {
  const [shown, setShown] = useState(false)
  const onShown = useCallback((v: boolean) => setShown(v), [])
  return (
    <>
      <SocialButtons next={next} onShown={onShown} />
      {shown && <div className="d-divider auth-divider">or</div>}
    </>
  )
}

/**
 * Reads the one-time `?token=` from the URL and immediately removes it from the address bar (history entry replaced), so it does not linger in
 * browser history, screen shares, bookmarks or later Referer headers. The value is kept in component state for the API call.
 */
function useTokenFromUrl(): string {
  const [params] = useSearchParams()
  const location = useLocation()
  const navigate = useNavigate()
  const [token] = useState(() => params.get('token') ?? '')
  useEffect(() => {
    if (new URLSearchParams(location.search).has('token')) navigate(location.pathname, { replace: true })
  }, [location.pathname, location.search, navigate])
  return token
}

/** The address an earlier page already knows: an invitation's, or the one typed on the sign-in page. */
const knownEmail = (state: unknown) => (state as { email?: string } | null)?.email ?? ''

function useSubmit() {
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  async function run(fn: () => Promise<void>) {
    setBusy(true)
    setError(null)
    try {
      await fn()
    } catch (e) {
      setError(e instanceof ApiError ? e : new ApiError(0, 'NETWORK', 'Could not reach the server. Try again.'))
    } finally {
      setBusy(false)
    }
  }
  return { error, busy, run }
}

function FormError({ error }: { error: ApiError | null }) {
  if (!error || Object.keys(error.fields).length) return null
  return <Alert>{error.message}</Alert>
}

export function LoginPage() {
  const { login, completeTwoFactor } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [params] = useSearchParams()
  const { error, busy, run } = useSubmit()
  const [email, setEmail] = useState(() => knownEmail(location.state))
  const [password, setPassword] = useState('')
  // After a provider, an account with two-factor sign-in comes back here with the code step in the fragment (#challenge=...&via=google).
  const [social] = useState(() => readSocialReturn(location.hash))
  // Set after a correct password (or a provider) for an account with two-factor sign-in: the second step asks for a code.
  const [challenge, setChallenge] = useState<string | null>(social.challenge ?? null)
  const [via, setVia] = useState(social.via)
  const [code, setCode] = useState('')
  const [useRecovery, setUseRecovery] = useState(false)
  const [last] = useState(lastUsed)
  const providerError = socialError(params.get('error'))
  const next = social.next ?? afterLoginPath(location.state)

  useEffect(() => {
    // The challenge is read; take it out of the address bar and history.
    if (location.hash) navigate(location.pathname + location.search, { replace: true, state: location.state })
  }, [location.hash, location.pathname, location.search, location.state, navigate])

  function onSubmit(e: SubmitEvent) {
    e.preventDefault()
    void run(async () => {
      const r = await login(email, password)
      if (r.challenge) {
        setChallenge(r.challenge)
        setVia(undefined)
        return
      }
      rememberSignIn('password')
      navigate(next)
    })
  }

  function onCode(e: SubmitEvent) {
    e.preventDefault()
    void run(async () => {
      try {
        const r = await completeTwoFactor(challenge!, code)
        rememberSignIn(via ?? 'password')
        navigate(r.usedRecoveryCode ? '/account#two-factor' : next)
      } catch (err) {
        // A timed-out or used-up step starts over from the password.
        if (err instanceof ApiError && err.code === 'SIGN_IN_EXPIRED') {
          setChallenge(null)
          setVia(undefined)
          setCode('')
        }
        throw err
      }
    })
  }

  if (challenge) {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>Enter your code</h1>
        <p>{useRecovery ? 'Enter one of the recovery codes you saved when you set up two-factor sign-in. Each works once.' : 'Open your authenticator app and enter the 6-digit code for HawkEye.'}</p>
        <form onSubmit={onCode}>
          {useRecovery ? (
            <Field label="Recovery code" autoComplete="off" autoCapitalize="off" spellCheck={false} required value={code}
              onChange={(e) => setCode(e.target.value)} placeholder="xxxx-xxxx-xxxx-xxxx" />
          ) : (
            <CodeInput label="Code" autoFocus value={code} onChange={setCode} />
          )}
          <FormError error={error} />
          <button type="submit" disabled={busy}>Continue</button>
        </form>
        <p>
          <button type="button" className="linklike" onClick={() => { setUseRecovery(!useRecovery); setCode('') }}>
            {useRecovery ? 'Use a code from your authenticator app' : 'Lost your phone? Use a recovery code'}
          </button>
        </p>
      </section>
    )
  }
  return (
    <div className="auth-split">
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>Sign in</h1>
        {next.startsWith('/verify-email') && <p>Sign in to finish verifying your email address.</p>}
        {providerError && <Alert>{providerError}</Alert>}
        <SocialChoice next={next} />
        <form onSubmit={onSubmit}>
          <Field label="Email" type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
          <PasswordField label="Password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
          <p className="auth-forgot"><Link to="/forgot-password" state={{ ...(location.state as object | null), email }}>Forgot your password?</Link></p>
          <FormError error={error} />
          <div className="row">
            <button type="submit" disabled={busy}>Sign in</button>
            {last === 'password' && <LastUsedBadge />}
          </div>
        </form>
        <p>No account? <Link to="/register" state={location.state}>Sign up free</Link></p>
      </section>
      <SignInAside />
    </div>
  )
}

export function RegisterPage() {
  const { register } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const { error, busy, run } = useSubmit()
  const [email, setEmail] = useState(() => knownEmail(location.state))
  const [password, setPassword] = useState('')
  // The plan from a pricing card's "Start with Pro"; signing up then leads to the billing page (`from`), where it is paid for.
  const plan = (location.state as { plan?: string } | null)?.plan

  function onSubmit(e: SubmitEvent) {
    e.preventDefault()
    void run(async () => {
      await register(email, password)
      rememberSignIn('password')
      navigate(afterLoginPath(location.state)) // the home page's domain field sends people on to the setup page
    })
  }
  return (
    <div className="auth-split">
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>{plan ? 'Create your account' : 'Create your free account'}</h1>
        {plan ? (
          <p>Sign up, then pay for {plan} at checkout. You aren’t charged before&nbsp;that.</p>
        ) : (
          <p>Monitor up to {FREE_MONITORS} websites free. No credit card&nbsp;needed.</p>
        )}
        <p className="hint">By creating an account you agree to the <Link to="/terms">Terms</Link> and the <Link to="/privacy">Privacy policy</Link>.</p>
        <SocialChoice next={afterLoginPath(location.state)} />
        <form onSubmit={onSubmit}>
          <Field label="Email" type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} error={error?.fields.email} />
          <PasswordField label="Password" autoComplete="new-password" required minLength={10} maxLength={128}
            hint="At least 10 characters." value={password} onChange={(e) => setPassword(e.target.value)} error={error?.fields.password} />
          <FormError error={error} />
          <button type="submit" disabled={busy}>{plan ? 'Create account' : 'Create free account'}</button>
        </form>
        <p>Already registered? <Link to="/login" state={location.state}>Sign in</Link></p>
      </section>
      <SignUpAside planName={plan} />
    </div>
  )
}

export function ForgotPasswordPage() {
  const location = useLocation()
  const { error, busy, run } = useSubmit()
  // Whatever was typed on the sign-in page comes along, so nobody types it twice.
  const [email, setEmail] = useState(() => knownEmail(location.state))
  const [sent, setSent] = useState(false)

  function onSubmit(e: SubmitEvent) {
    e.preventDefault()
    void run(async () => {
      await api('POST', '/auth/forgot-password', { email })
      setSent(true)
    })
  }
  return (
    <div className="auth-split">
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>{sent ? 'Check your email' : 'Reset your password'}</h1>
        {sent ? (
          <>
            <p role="status">If an account exists for <strong className="auth-email">{email}</strong>, a reset link is on its way.</p>
            <p>Nothing after a few minutes? Check your spam folder and the address above. We send only a few links an hour to each address.</p>
            <p><button type="button" className="linklike" onClick={() => setSent(false)}>Send again or change the address</button></p>
          </>
        ) : (
          <>
            <p>Enter your account’s email address and we’ll send you a link to choose a new password.</p>
            <form onSubmit={onSubmit}>
              <Field label="Email" type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
              <FormError error={error} />
              <button type="submit" disabled={busy}>Send reset link</button>
            </form>
          </>
        )}
        <p><Link to="/login" state={location.state}>Back to sign in</Link></p>
      </section>
      <ForgotPasswordAside />
    </div>
  )
}

export function ResetPasswordPage() {
  const token = useTokenFromUrl()
  const { error, busy, run } = useSubmit()
  const [password, setPassword] = useState('')
  const [revoke, setRevoke] = useState(true)
  const [done, setDone] = useState(false)
  // No token (the page was reloaded, or the address was cut short) or one the server refused: a form here could never work.
  const deadLink = !token || error?.code === 'INVALID_TOKEN'

  function onSubmit(e: SubmitEvent) {
    e.preventDefault()
    void run(async () => {
      await api('POST', '/auth/reset-password', { token, password, keep_api_access: !revoke })
      setDone(true)
    })
  }
  if (done || deadLink) {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>{done ? 'Password updated' : 'This link doesn’t work'}</h1>
        {done
          ? <p role="status">Sign in with your new password. You’ve been signed out everywhere else.</p>
          : <p role="alert">A reset link works once, for 1 hour, and only the newest one works. If you reloaded this page, open the link in the email again.</p>}
        {done && !revoke && <p>Your API keys and connected apps still work. Check that you know them all on the <Link to="/api-keys">API keys page</Link>.</p>}
        <p>{done ? <Link className="button primary auth-action" to="/login">Sign in</Link> : <Link className="button primary auth-action" to="/forgot-password">Get a new link</Link>}</p>
      </section>
    )
  }
  return (
    <div className="auth-split">
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>Choose a new password</h1>
        <form onSubmit={onSubmit}>
          <PasswordField label="New password" autoComplete="new-password" required minLength={10} maxLength={128}
            hint="At least 10 characters." value={password} onChange={(e) => setPassword(e.target.value)} error={error?.fields.password} />
          <div className="field auth-check">
            <label>
              <input type="checkbox" checked={revoke} aria-describedby="revoke-hint" onChange={(e) => setRevoke(e.target.checked)} />
              Revoke my API keys and disconnect my apps
            </label>
            <span id="revoke-hint" className="hint">Leave this on if someone else may have used your account. If you only forgot your password, you can turn it off.</span>
          </div>
          <FormError error={error} />
          <button type="submit" disabled={busy}>Update password</button>
        </form>
      </section>
      <ResetPasswordAside keepAccess={!revoke} />
    </div>
  )
}

/** Sends the signed-in person a fresh verification link, and says whether it went. */
function SendVerificationLink({ email, primary = false }: { email: string; primary?: boolean }) {
  const { error, busy, run } = useSubmit()
  const [sent, setSent] = useState(false)
  const send = () => void run(async () => {
    await api('POST', '/auth/resend-verification')
    setSent(true)
  })
  if (sent) return <p role="status">A new link is on its way to <strong className="auth-email">{email}</strong>. Only the newest one works.</p>
  return (
    <>
      <FormError error={error} />
      <button type="button" className={primary ? 'primary auth-action' : 'auth-action'} disabled={busy} onClick={send}>Send a new link</button>
    </>
  )
}

/** Opened, signed in, from the link in the "verify your email address" email. */
export function VerifyEmailPage() {
  const token = useTokenFromUrl()
  const { user, refresh } = useAuth()
  const [state, setState] = useState<'working' | 'ok' | 'dead' | 'offline'>(token ? 'working' : 'dead')
  const [payment] = useState(planChoicePath) // a plan picked before signing up, still to be paid for

  const verify = useCallback(async (live: () => boolean = () => true) => {
    try {
      await api('POST', '/auth/verify-email', { token })
      if (live()) setState('ok')
      void refresh()
    } catch (e) {
      const dead = e instanceof ApiError && e.code === 'INVALID_TOKEN'
      if (dead) await refresh() // the link may be dead because it already did its job, here or in another tab
      if (live()) setState(dead ? 'dead' : 'offline')
    }
  }, [token, refresh])

  useEffect(() => {
    if (!token) return
    let live = true
    // oxlint-disable-next-line react/set-state-in-effect -- verify() sets state only after its request returns, never synchronously
    void verify(() => live)
    return () => {
      live = false
    }
  }, [token, verify])

  // Opening the link twice, or reloading this page, leaves a dead link and a verified address: that is good news, not an error.
  if (state === 'ok' || (state === 'dead' && user?.email_verified_at)) {
    return (
      <div className="auth-split">
        <section className="card narrow">
          <BrandMark linkHome />
          <h1>You’re verified</h1>
          <p role="status">Your email address is verified. Thanks for confirming it.</p>
          <p>{payment
            ? <Link className="button primary auth-action" to={payment}>Continue to payment</Link>
            : <Link className="button primary auth-action" to="/dashboard">Go to the dashboard</Link>}</p>
        </section>
        <VerifiedAside />
      </div>
    )
  }
  return (
    <section className="card narrow">
      <BrandMark linkHome />
      {state === 'working' && (
        <>
          <h1>Verifying your email</h1>
          <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> This takes a second…</p>
        </>
      )}
      {state === 'dead' && (
        <>
          <h1>This link doesn’t work</h1>
          <p role="alert">A verification link works once, for 48 hours, and only the newest one works.</p>
          <SendVerificationLink email={user?.email ?? 'your address'} primary />
        </>
      )}
      {state === 'offline' && (
        <>
          <h1>We couldn’t verify your email</h1>
          <p role="alert">HawkEye didn’t answer. Your link is still good, so try again in a moment.</p>
          <button type="button" className="primary auth-action" onClick={() => { setState('working'); void verify() }}>Try again</button>
        </>
      )}
    </section>
  )
}

/**
 * Opened from the link in an alert-address confirmation email; the visitor may not have an account. It asks before it acts: some mail systems open
 * every link in a message to scan it, and that must never sign anyone up for someone else's alerts.
 */
export function ConfirmAlertAddressPage() {
  const token = useTokenFromUrl()
  const { error, busy, run } = useSubmit()
  const [done, setDone] = useState(false)

  const confirm = () => void run(async () => {
    await api('POST', '/notification-settings/confirm', { token })
    setDone(true)
  })
  if (done) {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>You’re on the alert list</h1>
        <p role="status">This address will now receive HawkEye alerts. You can close this page.</p>
      </section>
    )
  }
  if (!token || error?.code === 'INVALID_TOKEN') {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>This link doesn’t work</h1>
        <div role="alert">
          <p>A confirmation link works once, for 48 hours, and only the newest one works. Already confirmed? Then there’s nothing left to do.</p>
          <p>If you reloaded this page, open the link in the email again. Otherwise, ask the person who added you to send a new one.</p>
        </div>
      </section>
    )
  }
  return (
    <div className="auth-split">
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>Get alerts at this address?</h1>
        <p>Someone asked HawkEye to email you when their websites go down. The email we sent you says who.</p>
        <p>Don’t want them? Close this page, and we won’t send any.</p>
        <FormError error={error} />
        <button type="button" className="primary auth-action" onClick={confirm} disabled={busy}>Yes, send me alerts</button>
      </section>
      <ConfirmAlertAside />
    </div>
  )
}

/** What each unsubscribe link stops. An email names its own list in its link; links without one are from the getting-started emails. */
const LISTS: Record<string, { what: string; about: string }> = {
  onboarding: { what: 'getting-started emails', about: 'They’re a few short tips for your first days with HawkEye.' },
  weekly_summary: { what: 'weekly summary', about: 'It’s the Monday email with last week’s uptime and incidents, and what’s about to expire.' },
}

/**
 * Opened from the footer of an optional email; the visitor need not be signed in. Like confirming an alert address, it asks before it acts. (A mail
 * client's own "Unsubscribe" button uses the API directly.)
 */
export function UnsubscribePage() {
  const [params] = useSearchParams()
  // Read once, before the token hook tidies the address bar.
  const [list] = useState(() => {
    const l = params.get('list') ?? 'onboarding'
    return l in LISTS ? l : 'onboarding'
  })
  const token = useTokenFromUrl()
  const { error, busy, run } = useSubmit()
  const [done, setDone] = useState(false)
  const { what, about } = LISTS[list]

  const unsubscribe = () => void run(async () => {
    await api('POST', `/lifecycle/unsubscribe?token=${encodeURIComponent(token)}&list=${encodeURIComponent(list)}`)
    setDone(true)
  })
  if (!token || error?.code === 'INVALID_TOKEN') {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>This link doesn’t work</h1>
        <div role="alert">
          <p>If you reloaded this page, open the link in the email again.</p>
          <p>Still stuck? <Link to="/contact">Contact us</Link> and we’ll stop the emails for you.</p>
        </div>
      </section>
    )
  }
  return (
    <div className="auth-split">
      <section className="card narrow">
        <BrandMark linkHome />
        {done ? (
          <>
            <h1>You’re unsubscribed</h1>
            <p role="status">We won’t send you {list === 'onboarding' ? 'any more' : 'the'} {what}{list === 'onboarding' ? '' : ' anymore'}.</p>
            <p>Changed your mind? Turn {list === 'onboarding' ? 'them' : 'it'} back on under <Link to="/account">Email preferences</Link> in your account.</p>
          </>
        ) : (
          <>
            <h1>Stop the {what}?</h1>
            <p>{about}</p>
            <FormError error={error} />
            <button type="button" className="primary auth-action" onClick={unsubscribe} disabled={busy}>Stop these emails</button>
          </>
        )}
      </section>
      <UnsubscribeAside />
    </div>
  )
}

/**
 * Opened from the link in an invitation email. It says which team the invitation is for before anything happens, then joins it once the visitor is
 * signed in with the invited address. A visitor who is not signed in is sent to sign in or create an account and brought back here; the link's token
 * rides along in the router's history state (never the address bar, where it would linger), and is read from the address again on the way back.
 */
export function AcceptInvitePage() {
  const token = useTokenFromUrl()
  const { status, user, logout, refresh } = useAuth()
  const navigate = useNavigate()
  const [invite, setInvite] = useState<{ organization_name: string; email: string } | null>(null)
  const [state, setState] = useState<'loading' | 'ready' | 'dead' | 'offline'>(token ? 'loading' : 'dead')
  const { error, busy, run } = useSubmit()
  const [alerts, setAlerts] = useState(true) // also receive the team's alerts at this address
  const [full, setFull] = useState(false) // joined, but the team's alert list had no room
  const [stillUnverified, setStillUnverified] = useState(false)

  const load = useCallback((live: () => boolean = () => true) =>
    api<{ invitation: { organization_name: string; email: string } }>('POST', '/invitations/preview', { token }).then(
      (r) => {
        if (!live()) return
        setInvite(r.invitation)
        setState('ready')
      },
      (e: unknown) => live() && setState(e instanceof ApiError && e.code === 'INVALID_TOKEN' ? 'dead' : 'offline'),
    ), [token])

  useEffect(() => {
    if (!token) return
    let live = true
    void load(() => live)
    return () => {
      live = false
    }
  }, [token, load])

  // The verification link opens in another tab. Coming back to this one picks up that the address is verified now.
  const unverified = Boolean(user && !user.email_verified_at)
  useEffect(() => {
    if (!unverified) return
    const check = () => void refresh()
    window.addEventListener('focus', check)
    return () => window.removeEventListener('focus', check)
  }, [unverified, refresh])

  const accept = () => void run(async () => {
    const r = await api<{ organization: { id: string }; alerts?: 'added' | 'already' | 'full' }>('POST', '/invitations/accept', { token, alerts })
    await refresh(r.organization.id)
    if (r.alerts === 'full') setFull(true)
    else navigate('/dashboard', { replace: true })
  })

  if (state === 'loading' || status === 'loading') {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>Join a team on HawkEye</h1>
        <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading your invitation…</p>
      </section>
    )
  }
  if (state === 'dead') {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>This invitation doesn’t work</h1>
        <div role="alert">
          <p>An invitation works for 7 days, once, and only the newest one works. If you reloaded this page, open the link in the email again.</p>
          <p>Still stuck? Ask the person who invited you to send a new one.</p>
        </div>
        {status === 'authenticated' && <p><Link className="button primary auth-action" to="/dashboard">Go to the dashboard</Link></p>}
      </section>
    )
  }
  if (state === 'offline' || !invite) {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>Join a team on HawkEye</h1>
        <p role="alert">We couldn’t load your invitation. It’s still good, so try again in a moment.</p>
        <button type="button" className="primary auth-action" onClick={() => { setState('loading'); void load() }}>Try again</button>
      </section>
    )
  }

  if (full) {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1 className="auth-email">You joined {invite.organization_name}</h1>
        <p role="status">The team’s alert list is full, so we couldn’t add your address. We’ve told the owner, who can make room.</p>
        <p><Link className="button primary auth-action" to="/dashboard">Go to the dashboard</Link></p>
      </section>
    )
  }

  const back = { from: `/accept-invite?token=${encodeURIComponent(token)}`, email: invite.email }
  const address = <strong className="auth-email">{invite.email}</strong>
  const wrongAccount = user && user.email.toLowerCase() !== invite.email.toLowerCase()
  return (
    <div className="auth-split">
      <section className="card narrow">
        <BrandMark linkHome />
        <h1 className="auth-email">Join {invite.organization_name} on HawkEye</h1>
        {status === 'anonymous' ? (
          <>
            <p>This invitation is for {address}. Sign in with that address, or create a free account with it.</p>
            <p className="auth-actions">
              <Link className="button primary auth-action" to="/register" state={back}>Create account</Link>
              <Link className="button auth-action" to="/login" state={back}>Sign in</Link>
            </p>
          </>
        ) : wrongAccount ? (
          <>
            <p>You’re signed in as <strong className="auth-email">{user.email}</strong>, but this invitation is for {address}.</p>
            <button type="button" className="primary auth-action" onClick={() => void logout()}>Sign out and switch account</button>
          </>
        ) : unverified ? (
          <>
            <p>Verify your email address first. We sent a link to {address}: open it, then come back to this page.</p>
            {stillUnverified && <Alert tone="warning">Your address isn’t verified yet. Check your spam folder for the email, or get a new link.</Alert>}
            <div className="auth-actions">
              <button type="button" className="primary auth-action" onClick={() => void refresh().then(() => setStillUnverified(true))}>I’ve verified it</button>
              <SendVerificationLink email={invite.email} />
            </div>
          </>
        ) : (
          <>
            <p>You’ve been invited as {address}.</p>
            <div className="field auth-toggle">
              <Toggle checked={alerts} onToggle={setAlerts}>Email me this team’s alerts</Toggle>
              <span className="hint">Outages, recoveries, and certificates and domains about to expire. You can turn them off later under Alerts.</span>
            </div>
            <FormError error={error} />
            <button type="button" className="primary auth-action" onClick={accept} disabled={busy}>{busy ? 'Joining…' : 'Accept invitation'}</button>
          </>
        )}
      </section>
      <InviteAside />
    </div>
  )
}

/**
 * Opened from the link in a waitlist confirmation email ("Get notified" on the landing page and the website security report). Like unsubscribing, it
 * asks before it acts: mail scanners open every link in a message, and that alone must never sign anyone up.
 */
export function WaitlistConfirmPage() {
  const token = useTokenFromUrl()
  const { error, busy, run } = useSubmit()
  const [feature, setFeature] = useState<string | null>(null) // set once confirmed

  const confirm = () => void run(async () => {
    const r = await api<{ feature: string }>('POST', '/waitlist/confirm', { token })
    setFeature(r.feature)
  })
  if (feature !== null) {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>You’re on the list</h1>
        <p role="status">We’ll email you once, when HawkEye launches {feature}.</p>
        <p><Link className="button primary auth-action" to="/">See what HawkEye does today</Link></p>
      </section>
    )
  }
  if (!token || error?.code === 'INVALID_TOKEN') {
    return (
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>This link doesn’t work</h1>
        <div role="alert">
          <p>A confirmation link works once, for 48 hours, and only the newest one works. Already confirmed? Then you’re on the list.</p>
          <p>If you reloaded this page, open the link in the email again. Otherwise, sign up again on the page where you asked to be notified.</p>
        </div>
      </section>
    )
  }
  return (
    <div className="auth-split">
      <section className="card narrow">
        <BrandMark linkHome />
        <h1>Tell you when it’s ready?</h1>
        <p>You asked to hear when a new HawkEye feature launches. Confirm that this address is yours, and we’ll let you know.</p>
        <p>Wasn’t you? Close this page, and you won’t hear from us.</p>
        <FormError error={error} />
        <button type="button" className="primary auth-action" onClick={confirm} disabled={busy}>Yes, email me</button>
      </section>
      <WaitlistAside />
    </div>
  )
}

/** Opened from the "take this address off the list" link in a waitlist email. Asks first, for the same reason as above. */
export function WaitlistLeavePage() {
  const token = useTokenFromUrl()
  const { error, busy, run } = useSubmit()
  const [done, setDone] = useState(false)

  const leave = () => void run(async () => {
    await api('POST', '/waitlist/leave', { token }) // succeeds for an address that is already off the list
    setDone(true)
  })
  return (
    <section className="card narrow">
      <BrandMark linkHome />
      {done ? (
        <>
          <h1>You’re off the list</h1>
          <p role="status">We deleted your address from it, and won’t email you when the feature launches. You can close this page.</p>
        </>
      ) : !token ? (
        <>
          <h1>This link doesn’t work</h1>
          <div role="alert">
            <p>If you reloaded this page, open the link in the email again.</p>
            <p>Still stuck? <Link to="/contact">Contact us</Link> and we’ll take you off the list.</p>
          </div>
        </>
      ) : (
        <>
          <h1>Leave the list?</h1>
          <p>We’ll delete your address from it, and won’t email you when the feature launches.</p>
          <FormError error={error} />
          <button type="button" className="primary auth-action" onClick={leave} disabled={busy}>Take me off the list</button>
        </>
      )}
    </section>
  )
}
