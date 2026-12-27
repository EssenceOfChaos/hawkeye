import { useId, useRef, useState, type SubmitEvent } from 'react'
import { api, ApiError } from '../api'
import { useAuth } from '../auth'
import type { WaitlistFeature } from '../comingSoon'

/**
 * "Get notified": joins a coming-soon feature's waitlist, in one click for someone signed in with a verified address. `onStart` is called once, when
 * the button is first pressed. `label` replaces "Get notified", where the words around the button say what it is about.
 */
export function NotifyMe({ feature, title, label, onStart }: { feature: WaitlistFeature; title: string; label?: string; onStart?: () => void }) {
  const { user } = useAuth()
  const id = useId()
  const verified = Boolean(user?.email_verified_at)
  const [open, setOpen] = useState(false)
  const [email, setEmail] = useState('')
  const [company, setCompany] = useState('') // honeypot: real visitors never see or fill this
  const [state, setState] = useState<'idle' | 'busy' | 'added' | 'already' | 'check_email'>('idle')
  const [error, setError] = useState<string | null>(null)
  const started = useRef(false)
  const text = label ?? 'Get notified'
  const name = label ? undefined : `Get notified about ${title}` // a label is its own accessible name

  function start() {
    if (started.current) return
    started.current = true
    onStart?.()
  }

  async function join(e?: SubmitEvent) {
    e?.preventDefault()
    setState('busy')
    setError(null)
    try {
      const r = await api<{ status: 'added' | 'already' | 'check_email' }>('POST', '/waitlist', { feature, email: verified ? undefined : email, company })
      setState(r.status)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'That did not work. Try again.')
      setState('idle')
    }
  }

  if (state === 'added' || state === 'already') {
    return <p className="hint" role="status">{state === 'added' ? 'You’re on the list.' : 'You’re already on the list.'} We’ll email {user?.email} when it’s ready.</p>
  }
  if (state === 'check_email') {
    return <p className="hint" role="status">Check your inbox: click the link in our email to confirm, and we’ll tell you when it’s ready.</p>
  }
  // Signed in with a verified address: one click, no form.
  if (verified) {
    return <button type="button" disabled={state === 'busy'} onClick={() => { start(); void join() }} aria-label={name}>{text}</button>
  }
  if (!open) {
    return <button type="button" onClick={() => { start(); setOpen(true) }} aria-label={name}>{text}</button>
  }
  return (
    <form className="notify-form" onSubmit={join}>
      <label htmlFor={id} className="sr-only">Your email address</label>
      <input id={id} type="email" autoComplete="email" required placeholder="you@example.com" value={email} onChange={(e) => setEmail(e.target.value)} />
      {/* Honeypot: hidden from people and assistive technology; bots that fill every field give themselves away. */}
      <div className="hp" aria-hidden="true">
        <label>Company<input tabIndex={-1} autoComplete="off" value={company} onChange={(e) => setCompany(e.target.value)} /></label>
      </div>
      <button type="submit" disabled={state === 'busy'}>Notify me</button>
      {error && <small className="error" role="alert">{error}</small>}
      <small className="hint">One email when it launches, nothing else. You’ll confirm your address first.</small>
    </form>
  )
}
