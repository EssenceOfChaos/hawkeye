import { useEffect, useRef } from 'react'
import { CheckIcon, MinusIcon, PlayIcon, XMarkIcon } from '@heroicons/react/20/solid'
import {
  ArrowPathIcon, ClipboardDocumentListIcon, ClockIcon, CodeBracketIcon, CubeIcon, PaperAirplaneIcon,
} from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { brand } from '../brand'
import { CodeBlock } from '../components/CodeBlock'
import { Reveal } from '../components/Reveal'
import { SiteFooter } from '../components/SiteFooter'
import { SiteHeader } from '../components/SiteHeader'
import { inScope, parallax, pingWhileVisible, prefersReducedMotion, rotateScramble } from '../motion'
import { ELIXIR_FAQ } from '../seo'
import { useCta } from './compare/compare'
import { CompareFaq, ComparePoints, type Point } from './compare/CompareParts'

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

// What each kind of report looks like in the table. The words beside it say the same.
const MARKS = { start: PlayIcon, success: CheckIcon, failure: XMarkIcon, nothing: MinusIcon }

const OUTCOMES: { outcome: string; mark: keyof typeof MARKS; sent: string }[] = [
  { outcome: 'Succeeded', mark: 'success', sent: 'A success ping, with how long the job took' },
  { outcome: 'Failed, and Oban will retry it', mark: 'nothing', sent: 'Nothing: a transient error wakes nobody' },
  { outcome: 'Failed on its last attempt', mark: 'failure', sent: 'A failure, with the error message' },
  { outcome: 'Discarded by the worker', mark: 'failure', sent: 'A failure' },
  { outcome: 'Snoozed or canceled', mark: 'nothing', sent: 'Nothing (canceled jobs are configurable)' },
  { outcome: 'Never ran at all', mark: 'nothing', sent: 'Nothing, so HawkEye alerts when the deadline passes' },
  { outcome: 'Started (with report_start: true)', mark: 'start', sent: 'A start ping, so HawkEye times the run and alerts if it doesn’t finish' },
]

const FEATURES: Point[] = [
  { icon: ClockIcon, title: 'Catches jobs that never run', text: 'HawkEye checks the deadline from outside your app, so a stopped scheduler or a crashed node still alerts you.' },
  { icon: ArrowPathIcon, title: 'Ignores retries', text: 'Only a job’s last attempt reports a failure, so errors that fix themselves alert nobody.' },
  { icon: ClipboardDocumentListIcon, title: 'The error, kept for you', text: 'A failure carries its error message, shown in the monitor’s ping log. Job arguments are never sent.' },
  { icon: PaperAirplaneIcon, title: 'Never in the way', text: 'Pings are sent in the background and retried. They never raise, block a job or stop your app from starting.' },
  { icon: CubeIcon, title: 'No extra HTTP client', text: 'It uses Erlang’s built-in client with certificate checks. Its only dependency is telemetry.' },
  { icon: CodeBracketIcon, title: 'Open source', text: 'MIT licensed. Issues and pull requests are welcome on GitHub.' },
]

export function ElixirPage() {
  const { cta, ctaTo } = useCta()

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
      <SiteHeader />

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="elixir-h1" ref={heroRef}>
          <img className="mon-earth-bg art-servers art-network" ref={artRef} src={brand.art.network} alt="" width={1733} height={907} decoding="async" />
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
              <code>hawk_eye</code> is an open-source Elixir package that reports your scheduled Oban jobs to HawkEye. You hear about a job that fails for good,
              or doesn’t run at all, even if your whole application is down.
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

        <section className="section" aria-labelledby="reported-h">
          <p className="eyebrow">Real failures only</p>
          <h2 id="reported-h">Alerts on what matters, not on every retry.</h2>
          <Reveal className="cron-caught">
            <figure className="home-incident" data-reveal>
              <div className="home-card">
                <p className="home-incident-title"><span className="home-incident-dot" aria-hidden="true" /><span>NightlyReport reported a failure</span></p>
                <ol>
                  <li><span className="incident-time">2:00:00</span> <span><strong>Attempt 1 of 3 fails</strong> <span className="incident-detail">Oban will retry it, so nothing is sent</span></span></li>
                  <li><span className="incident-time">2:00:17</span> <span><strong>Attempt 2 of 3 fails</strong> <span className="incident-detail">One more try left, so nothing is sent</span></span></li>
                  <li>
                    <span className="incident-time">2:00:36</span>{' '}
                    <span><strong className="confirmed">Attempt 3 of 3 fails</strong> <span className="incident-detail">Alert sent by email and Slack, error kept in the ping log</span></span>
                  </li>
                </ol>
              </div>
              <figcaption>Sample job, not live data.</figcaption>
            </figure>
            <div className="table-wrap" data-reveal>
              <table className="elixir-outcomes">
                <caption className="sr-only">What each Oban job outcome sends to HawkEye</caption>
                <thead>
                  <tr><th>Job outcome</th><th>Sent to HawkEye</th></tr>
                </thead>
                <tbody>
                  {OUTCOMES.map(({ outcome, mark, sent }) => {
                    const Mark = MARKS[mark]
                    return <tr key={outcome}><td>{outcome}</td><td><span className={`outcome ${mark}`}><Mark aria-hidden="true" /><span>{sent}</span></span></td></tr>
                  })}
                </tbody>
              </table>
            </div>
          </Reveal>
        </section>

        <section className="section" aria-labelledby="setup-h">
          <p className="eyebrow">Set up in minutes</p>
          <h2 id="setup-h">Monitor Oban jobs in three steps.</h2>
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
          <p className="about-lede">That’s all. The package listens to Oban’s telemetry events, so your workers stay exactly as they are.</p>
          <p className="about-note">
            Run times are off by default. Add <code>report_start: true</code> to the <code>oban</code> config to time each attempt, and give the monitor a
            maximum run time that covers the retries’ backoff.
          </p>
        </section>

        <section className="section" aria-labelledby="why-h">
          <p className="eyebrow">Built for production</p>
          <h2 id="why-h">Small package. Careful defaults.</h2>
          <ComparePoints points={FEATURES} />
        </section>

        <section className="section" aria-labelledby="other-h">
          <p className="eyebrow">Not using Oban?</p>
          <h2 id="other-h">Monitor Quantum jobs and other scheduled tasks.</h2>
          <p className="about-lede">
            Wrap a Quantum job, a GenServer timer or a release task in <code>HawkEye.track/2</code>. It reports success when the function returns, and a
            failure when it raises.
          </p>
          <CodeBlock>{TRACK}</CodeBlock>
          <p className="about-note">
            With <code>start: true</code>, HawkEye times each run too. Read the <a href={HAWK_EYE_HEXDOCS}>package documentation</a> for every option, or the{' '}
            <Link to="/docs/cron-job-monitoring">heartbeat guide</Link> for how deadlines, grace time and alerts work.
          </p>
        </section>

        <CompareFaq id="elixir-faq-h" title="Questions about monitoring Oban" faq={ELIXIR_FAQ} />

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
              <Link className="button large" to="/pricing">Explore Pricing</Link>
            </div>
            <p className="hint">No credit card required · Set up in minutes</p>
          </div>
        </section>
      </main>

      <SiteFooter />
    </div>
  )
}
