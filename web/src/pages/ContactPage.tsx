import { useEffect, useRef, useState, type ComponentType, type SubmitEvent, type SVGProps } from 'react'
import {
  BookOpenIcon, BriefcaseIcon, BugAntIcon, ChatBubbleLeftRightIcon, CheckCircleIcon, CreditCardIcon, EnvelopeIcon, LightBulbIcon, ShieldCheckIcon, SignalIcon, TagIcon,
  UserCircleIcon, WrenchScrewdriverIcon,
} from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { api, ApiError } from '../api'
import { Alert } from '../components/Alert'
import { useAuth } from '../auth'
import { STATUS_URL } from '../brand'
import { Field } from '../components/Field'
import { PageFooter } from '../components/PageFooter'
import { SiteHeader } from '../components/SiteHeader'
import contactCategories from '../contactCategories.json'

interface Category {
  code: string
  label: string
  hint: string
  priority: string
}

/**
 * The topics, in display order: a copy of internal/contact's Categories built into the site (a Go test keeps them equal), so the form is in the
 * prerendered page instead of a loading message. GET /contact/categories still answers with the same list for other clients.
 */
const CATEGORIES: Category[] = contactCategories

/** An icon for each topic (codes from internal/contact); a topic added later gets the speech bubble until it has its own. */
const TOPIC_ICONS: Record<string, ComponentType<SVGProps<SVGSVGElement>>> = {
  technical: WrenchScrewdriverIcon,
  billing: CreditCardIcon,
  account: ShieldCheckIcon,
  sales: BriefcaseIcon,
  bug: BugAntIcon,
  feature: LightBulbIcon,
  other: ChatBubbleLeftRightIcon,
}

/** What to put in the message, by topic, so the first reply can be an answer rather than a question. */
const INCLUDE: Record<string, string> = {
  technical: 'Include the monitor’s name, roughly when it happened, and what you saw.',
  billing: 'Write from the email address on your account if you can. It helps us find your subscription quickly.',
  account: 'Tell us which email address the account uses. Never send a password or a sign-in code.',
  sales: 'Tell us roughly how many sites, APIs or jobs you want to monitor, and for how many clients if you’re an agency.',
  bug: 'Include the steps that led to it, what you expected, and what happened instead.',
  feature: 'Tell us what you’re trying to do, not only the feature. There may already be a way.',
}

const ANSWERS = [
  { icon: BookOpenIcon, title: 'Read the docs', text: 'Setup, alerts, cron jobs and the API.', to: '/docs' },
  { icon: SignalIcon, title: 'Check HawkEye’s status', text: 'See if the problem is on our side.', href: STATUS_URL },
  { icon: TagIcon, title: 'Compare the plans', text: 'Prices, limits, refunds and canceling.', to: '/pricing' },
  { icon: UserCircleIcon, title: 'Open your account page', text: 'Export your data or delete your account.', to: '/account' },
]

const MAX_MESSAGE = 5000
// Topics where the website in question helps support reproduce the problem.
const WANTS_URL = new Set(['technical', 'bug', 'other'])

/** Public contact form. The chosen topic is the triage: it tags the support email and sets its priority. */
export function ContactPage() {
  const { user } = useAuth()
  const [category, setCategory] = useState('')
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [subject, setSubject] = useState('')
  const [message, setMessage] = useState('')
  const [url, setUrl] = useState('')
  const [company, setCompany] = useState('') // honeypot: real visitors never see or fill this
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const [reference, setReference] = useState<string | null>(null)

  // Signed-in visitors start with their own address; they can still change it.
  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- deliberate: fills in the signed-in address once it is known, without overwriting what the visitor typed
    if (user?.email) setEmail((current) => current || user.email)
  }, [user?.email])

  // The form is longer than a screen, so a mistake near the top would go unseen from the button at the end.
  const form = useRef<HTMLFormElement>(null)
  useEffect(() => {
    if (error) form.current?.querySelector<HTMLElement>('.topics[data-invalid] input, [aria-invalid="true"]')?.focus()
  }, [error])
  // The thank-you message replaces a much longer page: focus brings it into view and has it read out.
  const thanks = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    if (reference) thanks.current?.focus()
  }, [reference])

  const fields = error?.fields ?? {}

  async function onSubmit(e: SubmitEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const r = await api<{ reference: string }>('POST', '/contact', {
        category, name, email, subject, message, company,
        url: WANTS_URL.has(category) ? url : '',
      })
      setReference(r.reference)
    } catch (err) {
      setError(err instanceof ApiError ? err : new ApiError(0, 'UNKNOWN', 'Something went wrong. Please try again.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <SiteHeader />
      <div className="legal contact">
        <main>
          <h1>Contact HawkEye</h1>

          {reference ? (
            <section className="card contact-thanks">
              <CheckCircleIcon aria-hidden="true" />
              <h2 ref={thanks} tabIndex={-1}>Thanks, your message is on its way</h2>
              <p>
                Your reference is <strong className="mono">{reference}</strong>. We’ve sent a confirmation to <strong>{email}</strong> and will reply to that address.
              </p>
              <p>Estimated response time: <strong>less than 24 hours</strong></p>
              <p className="hint">Can’t find the confirmation? Check your spam folder, and quote the reference if you write to us again.</p>
              <p><Link to={user ? '/dashboard' : '/'}>{user ? 'Back to the dashboard' : 'Back to the home page'}</Link></p>
            </section>
          ) : (
            <>
              <p className="contact-intro">Pick a topic, tell us what you need, and we’ll reply by email.</p>
              <div className="contact-layout">
                <form ref={form} onSubmit={onSubmit} noValidate>
                  <fieldset className="topics" data-invalid={fields.category ? true : undefined} aria-describedby={fields.category ? 'contact-topic-error' : undefined}>
                    <legend>What is this about?</legend>
                    {fields.category && <small id="contact-topic-error" className="error" role="alert">{fields.category}</small>}
                    <div className="topic-grid">
                      {CATEGORIES.map((c) => {
                        const Icon = TOPIC_ICONS[c.code] ?? ChatBubbleLeftRightIcon
                        return (
                          <label key={c.code} className={`topic${category === c.code ? ' selected' : ''}`}>
                            <input type="radio" name="category" value={c.code} checked={category === c.code} onChange={() => setCategory(c.code)} />
                            <Icon className="topic-icon" aria-hidden="true" data-topic-icon={c.code} />
                            <span className="topic-text">
                              <span className="topic-label">{c.label}</span>
                              <span className="hint">{c.hint}</span>
                            </span>
                          </label>
                        )
                      })}
                    </div>
                  </fieldset>

                  {category === 'account' && <p className="hint">For data export or deletion you can also use the self-service options on your <Link to="/account">account page</Link> when signed in.</p>}

                  <div className="contact-who">
                    <Field label="Your name" autoComplete="name" required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} error={fields.name} />
                    <Field label="Email address" type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)}
                      hint="We’ll reply here." error={fields.email} />
                  </div>
                  <Field label="Subject" required maxLength={150} value={subject} onChange={(e) => setSubject(e.target.value)} error={fields.subject} />
                  {WANTS_URL.has(category) && (
                    <Field label="Website concerned (optional)" type="url" inputMode="url" placeholder="https://example.com" value={url} onChange={(e) => setUrl(e.target.value)}
                      hint="The address of the website this is about, if any." error={fields.url} />
                  )}
                  <div className="field">
                    <label htmlFor="contact-message">Message</label>
                    {INCLUDE[category] && <small id="contact-include" className="contact-include"><LightBulbIcon aria-hidden="true" /><span>{INCLUDE[category]}</span></small>}
                    <textarea id="contact-message" required rows={8} maxLength={MAX_MESSAGE} value={message} onChange={(e) => setMessage(e.target.value)}
                      aria-invalid={fields.message ? true : undefined} aria-describedby={INCLUDE[category] ? 'contact-include contact-message-count' : 'contact-message-count'} />
                    <small id="contact-message-count" className={fields.message ? 'error' : 'hint'}>
                      {fields.message ?? `${message.length} / ${MAX_MESSAGE} characters`}
                    </small>
                  </div>

                  {/* Honeypot: hidden from people and assistive technology; bots that fill every field give themselves away. */}
                  <div className="hp" aria-hidden="true">
                    <label>Company<input tabIndex={-1} autoComplete="off" value={company} onChange={(e) => setCompany(e.target.value)} /></label>
                  </div>

                  {error && !Object.keys(fields).length && <Alert>{error.message}</Alert>}
                  <button type="submit" className="primary" disabled={busy}>{busy ? 'Sending…' : 'Send message'}</button>
                </form>
                <aside className="contact-aside" aria-label="Help and reply times">
                  <section aria-labelledby="contact-answers-h">
                    <h2 id="contact-answers-h">Find an answer now</h2>
                    <ul className="contact-answers">
                      {ANSWERS.map(({ icon: Icon, title, text, to, href }) => (
                        <li key={title}>
                          <Icon aria-hidden="true" />
                          <div>
                            {to ? <Link to={to}>{title}</Link> : <a href={href}>{title}</a>}
                            <p>{text}</p>
                          </div>
                        </li>
                      ))}
                    </ul>
                  </section>
                  <section aria-labelledby="contact-next-h">
                    <h2 id="contact-next-h">What happens next</h2>
                    <ol className="contact-answers">
                      <li><EnvelopeIcon aria-hidden="true" /><p>We email you a confirmation with a reference number.</p></li>
                      <li><ChatBubbleLeftRightIcon aria-hidden="true" /><p>We reply to your email address. Estimated response time: <strong>less than 24 hours</strong>.</p></li>
                      <li><CheckCircleIcon aria-hidden="true" /><p>Reply to that email to continue the conversation.</p></li>
                    </ol>
                  </section>
                </aside>
              </div>
            </>
          )}
        </main>
      </div>
      <PageFooter home />
    </>
  )
}
