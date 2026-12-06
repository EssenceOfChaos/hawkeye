import { useEffect, useRef } from 'react'
import { Link } from 'react-router'
import { useAuth } from '../auth'
import { brand } from '../brand'
import { CodeBlock } from '../components/CodeBlock'
import { Reveal } from '../components/Reveal'
import { SiteFooter } from '../components/SiteFooter'
import { inScope, parallax, pingWhileVisible, prefersReducedMotion, rotateScramble } from '../motion'

// The Elixir page (/elixir): the open-source hawk_eye package, which reports Oban jobs to heartbeat monitors. Like the home page it may only say
// what works today: keep it in step with the package's README (github.com/EssenceOfChaos/hawk_eye) and with heartbeat monitors in docs/api.md.
// The error text of a failure is kept in the monitor's ping log; alerts say only that the job reported a failure.

export const HAWK_EYE_GITHUB = 'https://github.com/EssenceOfChaos/hawk_eye'
export const HAWK_EYE_HEXDOCS = 'https://hexdocs.pm/hawk_eye'

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['reports failed Oban jobs.', 'ignores retries that recover.', 'notices workers that never run.', 'keeps the error message for you.',
  'times every run.']

const INSTALL = `def deps do
  [
    {:hawk_eye, "~> 0.2"}
  ]
end`

const CONFIG = `# config/runtime.exs
if config_env() == :prod do
  config :hawk_eye,
    oban: [
      workers: %{
        MyApp.Workers.NightlyReport => System.get_env("HAWKEYE_NIGHTLY_REPORT"),
        MyApp.Workers.SyncInvoices => System.get_env("HAWKEYE_SYNC_INVOICES")
      }
    ]
end`

const TRACK = `HawkEye.track(System.get_env("HAWKEYE_CLEANUP"), fn ->
  MyApp.Cleanup.run()
end, start: true)`

const OUTCOMES = [
  { outcome: 'Started (with report_start: true)', sent: 'A start ping, so HawkEye times the run and alerts if it doesn’t finish' },
  { outcome: 'Succeeded', sent: 'A success ping, with how long the job took' },
  { outcome: 'Failed, and Oban will retry it', sent: 'Nothing: a transient error wakes nobody' },
  { outcome: 'Failed on its last attempt', sent: 'A failure, with the error message' },
  { outcome: 'Discarded by the worker', sent: 'A failure' },
  { outcome: 'Snoozed or canceled', sent: 'Nothing (canceled jobs are configurable)' },
  { outcome: 'Never ran at all', sent: 'Nothing, so HawkEye alerts when the deadline passes' },
]

const FEATURES = [
  { title: 'Catches jobs that never run', text: 'HawkEye checks the deadline from outside your app, so a stopped scheduler or a crashed node still alerts you.' },
  { title: 'Ignores retries', text: 'Only a job’s last attempt reports a failure, so errors that fix themselves alert nobody.' },
  { title: 'The error, kept for you', text: 'A failure carries its error message, shown in the monitor’s ping log. Job arguments are never sent.' },
  { title: 'Never in the way', text: 'Pings are sent in the background and retried. They never raise, block a job or stop your app from starting.' },
  { title: 'No extra HTTP client', text: 'It uses Erlang’s built-in client with certificate checks. Its only dependency is telemetry.' },
  { title: 'Open source', text: 'MIT licensed. Issues and pull requests are welcome on GitHub.' },
]

export function ElixirPage() {
  const { status } = useAuth()
  const signedIn = status === 'authenticated'
  const cta = signedIn ? 'Open dashboard' : 'Create Your Free Account'
  const ctaTo = signedIn ? '/dashboard' : '/register'

  const rootRef = useRef<HTMLDivElement>(null)
  const heroRef = useRef<HTMLElement>(null)
  const artRef = useRef<HTMLImageElement>(null)
  const scrambleRef = useRef<HTMLSpanElement>(null)
  const pulseRef = useRef<HTMLSpanElement>(null)

  // The same motion as the cron job page: the rotating line, the artwork drifting slower than the page, and a heartbeat pulse that only runs
  // while it is on screen. Sections further down fade in as they scroll into view (Reveal). All of it is skipped for reduced motion.
  useEffect(() => {
    if (prefersReducedMotion() || !rootRef.current) return
    return inScope(rootRef.current, (add) => {
      if (scrambleRef.current) add(rotateScramble(scrambleRef.current, PHRASES))
      if (artRef.current && heroRef.current) parallax(artRef.current, heroRef.current)
      if (pulseRef.current) add(pingWhileVisible(pulseRef.current))
    })
  }, [])

  return (
    <div className="landing mon about elixir bleed" data-theme="light" ref={rootRef}>
      <header className="landing-header">
        <Link to="/" aria-label="HawkEye home"><img className="landing-logo" src={brand.logoWhite} alt="HawkEye" width={220} height={43} /></Link>
        <span className="spacer" />
        {!signedIn && <Link to="/login">Sign in</Link>}
        <Link className="button primary" to={ctaTo}>{signedIn ? 'Open dashboard' : 'Sign up free'}</Link>
      </header>

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="elixir-h1" ref={heroRef}>
          <img className="mon-earth-bg" ref={artRef} src={brand.art.earth} alt="" width={1774} height={887} decoding="async" />
          <div className="mon-earth-copy">
            <p className="eyebrow">For Elixir and Oban</p>
            <h1 id="elixir-h1">Know when an Oban job fails. <span className="gold nowrap">Or never runs.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">hawk_eye reports failed Oban jobs, ignores retries that recover, notices workers that never run and keeps the error message for you.</span>
              <span aria-hidden="true">
                hawk_eye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              <code>hawk_eye</code> is an open-source Elixir package that reports your scheduled Oban jobs to HawkEye. A job that fails on its last attempt
              alerts you at once. A job that doesn’t run at all alerts you when its deadline passes, even if your whole application is down.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <a className="button large" href={HAWK_EYE_GITHUB}>View on GitHub</a>
            </div>
            <p className="hint pulse-hint">
              <span className="heartbeat-pulse" ref={pulseRef} aria-hidden="true"><span className="ring" /><span className="ring" /><span className="dot" /></span>
              MIT licensed · Heartbeat monitors are on every plan, including Free
            </p>
          </div>
        </section>

        <section className="section" aria-labelledby="setup-h">
          <p className="eyebrow">Set up in minutes</p>
          <h2 id="setup-h">Three steps. No changes to your workers.</h2>
          <Reveal as="ol" className="setup-steps">
            <li className="about-panel" data-reveal>
              <h3>Add the package</h3>
              <CodeBlock>{INSTALL}</CodeBlock>
            </li>
            <li className="about-panel" data-reveal>
              <h3>Create a heartbeat monitor</h3>
              <p>
                Add a heartbeat monitor in HawkEye for each scheduled worker, on the worker’s cron schedule from your Oban Cron plugin and its time
                zone. Then copy its ping address.
              </p>
            </li>
            <li className="about-panel" data-reveal>
              <h3>Map each worker to its ping address</h3>
              <CodeBlock>{CONFIG}</CodeBlock>
            </li>
          </Reveal>
          <p className="about-lede">
            That’s all. The package listens to Oban’s telemetry events, so your workers stay exactly as they are.
          </p>
        </section>

        <section className="section" aria-labelledby="reported-h">
          <p className="eyebrow">Real failures only</p>
          <h2 id="reported-h">Alerts on what matters, not on every retry.</h2>
          <div className="table-wrap about-panel">
            <table>
              <caption className="sr-only">What each Oban job outcome sends to HawkEye</caption>
              <thead>
                <tr><th>Job outcome</th><th>Sent to HawkEye</th></tr>
              </thead>
              <Reveal as="tbody">
                {OUTCOMES.map((o) => (
                  <tr key={o.outcome} data-reveal><td>{o.outcome}</td><td>{o.sent}</td></tr>
                ))}
              </Reveal>
            </table>
          </div>
          <p className="about-note">
            Run times are off by default. Add <code>report_start: true</code> to the <code>oban</code> config and each attempt also reports when it starts:
            HawkEye times every run and alerts when one starts but doesn’t finish in time. A retried job starts again on each attempt, so give the
            monitor a maximum run time that covers the retries’ backoff.
          </p>
        </section>

        <section className="section" aria-labelledby="why-h">
          <p className="eyebrow">Built for production</p>
          <h2 id="why-h">Small package. Careful defaults.</h2>
          <Reveal as="ul" className="features about-three">
            {FEATURES.map((f) => (
              <li key={f.title} className="feature" data-reveal>
                <h3>{f.title}</h3>
                <p>{f.text}</p>
              </li>
            ))}
          </Reveal>
        </section>

        <section className="section" aria-labelledby="other-h">
          <p className="eyebrow">Not using Oban?</p>
          <h2 id="other-h">Wrap any scheduled job.</h2>
          <p className="about-lede">
            For Quantum jobs, GenServer timers or release tasks, <code>HawkEye.track/2</code> reports success when the function returns and a failure when it
            raises. With <code>start: true</code> it reports the start first, so HawkEye times each run.
          </p>
          <CodeBlock>{TRACK}</CodeBlock>
          <p className="about-note">
            Read the <a href={HAWK_EYE_HEXDOCS}>package documentation</a> for every option, or the{' '}
            <Link to="/docs/cron-job-monitoring">heartbeat guide</Link> for how deadlines, grace time and alerts work.
          </p>
        </section>

        <section className="mon-final" aria-labelledby="elixir-final-h">
          <img className="mon-hero-bg" src={brand.art.hawkEye} alt="" width={1672} height={941} loading="lazy" decoding="async" />
          <div className="mon-final-inner">
            <h2 id="elixir-final-h">
              <span className="line">Your jobs run while you sleep.</span>
              <span className="line gold">We’ll notice when they don’t.</span>
            </h2>
            <p>The same account monitors your websites, APIs and DNS records, with status pages for your users.</p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <Link className="button large" to="/#pricing-h">Explore Pricing</Link>
            </div>
            <p className="hint">No credit card required · Set up in minutes</p>
          </div>
        </section>
      </main>

      <SiteFooter />
    </div>
  )
}
