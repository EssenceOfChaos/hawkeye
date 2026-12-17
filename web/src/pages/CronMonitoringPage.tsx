import { useEffect, useRef } from 'react'
import { Link } from 'react-router'
import { useAuth } from '../auth'
import { brand } from '../brand'
import { CodeBlock } from '../components/CodeBlock'
import { Reveal } from '../components/Reveal'
import { SiteFooter } from '../components/SiteFooter'
import { inScope, parallax, pingWhileVisible, prefersReducedMotion, rotateScramble } from '../motion'
import { CRON_FAQ } from '../seo'

// The cron job monitoring page (/cron-job-monitoring): the page that sells heartbeat monitors. The how-to is /docs/cron-job-monitoring; this page links
// there, so the two don't compete for the same searches. Like the home page it may only say what works today: keep it in step with that guide and
// with the Claude Code plugin (/docs/claude#setup). AI incident analysis doesn't cover heartbeat incidents, so this page doesn't offer it.

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['catches missed backups.', 'flags failed reports.', 'notices stalled queue workers.', 'spots jobs that run late.', 'times every run.']

const PLUGIN = `/plugin marketplace add EssenceOfChaos/hawkeye
/plugin install hawkeye@hawkeye`

const CRONTAB = `# Run the backup at 02:00, then report its exit status to HawkEye (0 = success)
0 2 * * * /usr/local/bin/backup.sh; curl -fsS -m 10 --retry 5 -o /dev/null https://hawkeye.observer/ping/<your-token>/$?`

const CATCHES = [
  { problem: 'The job never ran', caught: 'An alert when its deadline passes, checked from outside your servers' },
  { problem: 'The job failed', caught: 'An alert at once, with the exit status, when the job reports it' },
  { problem: 'The job ran late', caught: 'An alert once it is later than the grace time you allow' },
  { problem: 'The job hung', caught: 'An alert when a run that pinged its start doesn’t finish in time' },
  { problem: 'The server or scheduler is down', caught: 'Nothing pings, so the deadline passes and you hear about it' },
  { problem: 'The job works again', caught: 'One recovery message with the next successful ping' },
]

const FEATURES = [
  { title: 'Your cron schedule', text: 'Paste the job’s cron expression and time zone. Weekends and daylight saving are handled for you.' },
  { title: 'Run times', text: 'Ping when a job starts to see how long each run takes, and hear when one hangs.' },
  { title: 'Failures, not just silence', text: 'Report a failure or an exit status and HawkEye alerts at once, instead of waiting for the deadline.' },
  { title: 'The output, kept', text: 'Send the job’s output with the ping. The last 1,000 characters appear in the monitor’s ping log.' },
  { title: 'Alerts where you work', text: 'Email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty or webhook, with routing, delays and quiet hours.' },
  { title: 'Any scheduler', text: 'cron, systemd timers, Kubernetes, GitHub Actions or Windows Task Scheduler. One HTTP request is all it takes.' },
  { title: 'Fair to your jobs', text: 'If HawkEye itself was unreachable, every job gets until its next run to ping before it counts as missed.' },
  { title: 'Uptime for every job', text: 'Each job’s uptime appears on status pages, badges and reports, like any other monitor.' },
]

export function CronMonitoringPage() {
  const { status } = useAuth()
  const signedIn = status === 'authenticated'
  const cta = signedIn ? 'Open dashboard' : 'Create Your Free Account'
  const ctaTo = signedIn ? '/dashboard' : '/register'

  const rootRef = useRef<HTMLDivElement>(null)
  const heroRef = useRef<HTMLElement>(null)
  const artRef = useRef<HTMLImageElement>(null)
  const scrambleRef = useRef<HTMLSpanElement>(null)
  const pulseRef = useRef<HTMLSpanElement>(null)

  // The hero's motion, as on the home page: the rotating line, the artwork drifting slower than the page, and a heartbeat pulse that only
  // runs while it is on screen. Sections further down fade in as they scroll into view (Reveal). All of it is skipped for reduced motion.
  useEffect(() => {
    if (prefersReducedMotion() || !rootRef.current) return
    return inScope(rootRef.current, (add) => {
      if (scrambleRef.current) add(rotateScramble(scrambleRef.current, PHRASES))
      if (artRef.current && heroRef.current) parallax(artRef.current, heroRef.current)
      if (pulseRef.current) add(pingWhileVisible(pulseRef.current))
    })
  }, [])

  return (
    <div className="landing mon about cron bleed" data-theme="light" ref={rootRef}>
      <header className="landing-header">
        <Link to="/" aria-label="HawkEye home"><img className="landing-logo" src={brand.logoWhite} alt="HawkEye" width={220} height={43} /></Link>
        <span className="spacer" />
        {!signedIn && <Link to="/login">Sign in</Link>}
        <Link className="button primary" to={ctaTo}>{signedIn ? 'Open dashboard' : 'Sign up free'}</Link>
      </header>

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="cron-h1" ref={heroRef}>
          <img className="mon-earth-bg" ref={artRef} src={brand.art.earth} alt="" width={1774} height={887} decoding="async" />
          <div className="mon-earth-copy">
            <p className="eyebrow">For cron jobs and scheduled tasks</p>
            <h1 id="cron-h1">Cron job monitoring, <span className="gold nowrap">set up from your code.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye catches missed backups, flags failed reports, notices stalled queue workers and spots jobs that run late.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              Backups, reports and queue workers fail quietly: nothing is down, the job just stops. HawkEye alerts you when a scheduled job fails, runs
              late or never runs at all. Claude Code can find your jobs and add the pings for you.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <Link className="button large" to="/docs/cron-job-monitoring">Read the setup guide</Link>
            </div>
            <p className="hint pulse-hint">
              <span className="heartbeat-pulse" ref={pulseRef} aria-hidden="true"><span className="ring" /><span className="ring" /><span className="dot" /></span>
              Heartbeat monitors are on every plan, including Free
            </p>
          </div>
        </section>

        <section className="section" aria-labelledby="setup-h">
          <p className="eyebrow">Set up from your code</p>
          <h2 id="setup-h">Your jobs, found for you.</h2>
          <Reveal as="ol" className="setup-steps">
            <li className="about-panel" data-reveal>
              <h3>Install the plugin</h3>
              <p>In Claude Code. Codex has the same plugin.</p>
              <CodeBlock>{PLUGIN}</CodeBlock>
            </li>
            <li className="about-panel" data-reveal>
              <h3>Ask Claude to set it up</h3>
              <p>
                Say “set up monitoring for this project”. Claude finds your crontab entries, GitHub Actions schedules, Kubernetes CronJobs, platform crons
                and in-app schedulers.
              </p>
            </li>
            <li className="about-panel" data-reveal>
              <h3>Approve the plan</h3>
              <p>
                Claude creates a heartbeat for each job you approve and adds the ping to the end of it. Ping addresses go in environment variables or CI
                secrets, never in your code.
              </p>
            </li>
          </Reveal>
          <p className="about-lede">
            Your code stays on your machine. HawkEye receives only the monitors you approve. <Link to="/docs/claude#setup">How the plugin works</Link>
          </p>
        </section>

        <section className="section" aria-labelledby="manual-h">
          <p className="eyebrow">Prefer to do it yourself?</p>
          <h2 id="manual-h">Or add one line to the job.</h2>
          <p className="about-lede">Create a heartbeat monitor, copy its ping address, and request it when the job finishes.</p>
          <CodeBlock>{CRONTAB}</CodeBlock>
          <p className="about-note">
            The <Link to="/docs/cron-job-monitoring">setup guide</Link> has examples for systemd, Kubernetes, GitHub Actions, PowerShell, Python and Node.
          </p>
        </section>

        <section className="section" aria-labelledby="catches-h">
          <p className="eyebrow">What it catches</p>
          <h2 id="catches-h">Silent failures, caught.</h2>
          <div className="table-wrap about-panel">
            <table>
              <caption className="sr-only">What HawkEye does when a scheduled job goes wrong</caption>
              <thead>
                <tr><th>When</th><th>You get</th></tr>
              </thead>
              <Reveal as="tbody">
                {CATCHES.map((c) => (
                  <tr key={c.problem} data-reveal><td>{c.problem}</td><td>{c.caught}</td></tr>
                ))}
              </Reveal>
            </table>
          </div>
        </section>

        <section className="section" aria-labelledby="why-h">
          <p className="eyebrow">Built for production</p>
          <h2 id="why-h">For the jobs nobody watches.</h2>
          <Reveal as="ul" className="features about-three">
            {FEATURES.map((f) => (
              <li key={f.title} className="feature" data-reveal>
                <h3>{f.title}</h3>
                <p>{f.text}</p>
              </li>
            ))}
          </Reveal>
          <p className="about-note">
            Using Elixir and Oban? The open-source <Link to="/elixir">hawk_eye package</Link> reports your jobs with no changes to your workers.
          </p>
        </section>

        <section className="section" aria-labelledby="cron-faq-h">
          <h2 id="cron-faq-h" className="centered">Questions about cron job monitoring</h2>
          <Reveal className="faq">
            {CRON_FAQ.map((f) => (
              <details key={f.q} className="d-collapse d-collapse-arrow border border-base-300 bg-base-100" data-reveal>
                <summary className="d-collapse-title font-semibold">{f.q}</summary>
                <div className="d-collapse-content">
                  <p>{f.a}</p>
                </div>
              </details>
            ))}
          </Reveal>
        </section>

        <section className="mon-final" aria-labelledby="cron-final-h">
          <img className="mon-hero-bg" src={brand.art.hawkEye} alt="" width={1672} height={941} loading="lazy" decoding="async" />
          <div className="mon-final-inner">
            <h2 id="cron-final-h">
              <span className="line">The backup didn’t run last night.</span>
              <span className="line gold">You’ll know by morning.</span>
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
