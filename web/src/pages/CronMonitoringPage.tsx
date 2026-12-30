import { useEffect, useRef } from 'react'
import {
  ArrowPathIcon, ArrowPathRoundedSquareIcon, ArrowUturnLeftIcon, BellAlertIcon, CalendarDaysIcon, ChartBarIcon, CircleStackIcon, ClipboardDocumentListIcon, ClockIcon,
  CommandLineIcon, DocumentChartBarIcon, FolderOpenIcon, GlobeAltIcon, LockClosedIcon, NoSymbolIcon, PauseCircleIcon, PercentBadgeIcon, QueueListIcon, ScaleIcon,
  ServerStackIcon, StopCircleIcon, TrashIcon, XCircleIcon,
} from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { brand } from '../brand'
import { CodeBlock } from '../components/CodeBlock'
import { Reveal } from '../components/Reveal'
import { SiteFooter } from '../components/SiteFooter'
import { SiteHeader } from '../components/SiteHeader'
import { inScope, parallax, pingWhileVisible, prefersReducedMotion, rotateScramble } from '../motion'
import { CRON_FAQ } from '../seo'
import { useCta } from './compare/compare'
import { CompareFaq, ComparePoints, type Point } from './compare/CompareParts'

// The cron job monitoring page (/cron-job-monitoring): the page that sells heartbeat monitors. The how-to is /docs/cron-job-monitoring; this page links
// there, so the two don't compete for the same searches. Like the home page it may only say what works today: keep it in step with that guide and
// with the Claude Code plugin (/docs/claude#setup). AI incident analysis doesn't cover heartbeat incidents, so this page doesn't offer it.

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['catches missed backups.', 'flags failed reports.', 'notices stalled queue workers.', 'spots jobs that run late.', 'times every run.']

const PLUGIN = `/plugin marketplace add EssenceOfChaos/hawkeye
/plugin install hawkeye@hawkeye`

const CRONTAB = `# Run the backup at 02:00, then report its exit status to HawkEye (0 = success)
0 2 * * * /usr/local/bin/backup.sh; curl -fsS -m 10 --retry 5 -o /dev/null https://hawkeye.observer/ping/<your-token>/$?`

const CATCHES: Point[] = [
  { icon: NoSymbolIcon, title: 'The job never ran', text: 'An alert when its deadline passes, checked from outside your servers.' },
  { icon: XCircleIcon, title: 'The job failed', text: 'An alert at once, with the exit status, when the job reports it.' },
  { icon: ClockIcon, title: 'The job ran late', text: 'An alert once it is later than the grace time you allow.' },
  { icon: PauseCircleIcon, title: 'The job hung', text: 'An alert when a run that pinged its start doesn’t finish in time.' },
  { icon: ServerStackIcon, title: 'The server or scheduler is down', text: 'Nothing pings, so the deadline passes and you hear about it.' },
  { icon: ArrowUturnLeftIcon, title: 'The job works again', text: 'One recovery message with the next successful ping.' },
]

const JOBS: Point[] = [
  { icon: CircleStackIcon, title: 'Database and file backups', text: 'Hear the same night when a backup didn’t run or ended with an error, not on the day you need it.' },
  { icon: DocumentChartBarIcon, title: 'Reports and invoices', text: 'Know that the monthly invoice run finished before a customer asks where theirs is.' },
  { icon: ArrowPathRoundedSquareIcon, title: 'Imports and syncs', text: 'Catch a feed or data import that stopped, while the data is only a little out of date.' },
  { icon: QueueListIcon, title: 'Queue workers', text: 'Have a small job ping through the queue every few minutes. When the workers stall, the pings stop.' },
  { icon: LockClosedIcon, title: 'Certificate renewals', text: 'Watch the renewal job itself, as well as the certificate on your website.' },
  { icon: TrashIcon, title: 'Cleanup and maintenance', text: 'Notice when log rotation or a cleanup script stops, before the disk fills up.' },
]

const FEATURES: Point[] = [
  { icon: CalendarDaysIcon, title: 'Your cron schedule', text: 'Paste the job’s cron expression and time zone. Weekends and daylight saving are handled for you.' },
  { icon: ChartBarIcon, title: 'Run times', text: 'Ping when a job starts to see how long each run takes, and hear when one hangs.' },
  { icon: ClipboardDocumentListIcon, title: 'The output, kept', text: 'Send the job’s output with the ping. The first 1,000 characters appear in the monitor’s ping log.' },
  { icon: BellAlertIcon, title: 'Alerts where you work', text: 'Email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty or webhook, with routing, delays and quiet hours.' },
  { icon: ScaleIcon, title: 'Fair to your jobs', text: 'If HawkEye itself was unreachable, every job gets until its next run to ping before it counts as missed.' },
  { icon: ArrowPathIcon, title: 'Uptime for every job', text: 'Each job’s uptime appears on status pages, badges and reports, like any other monitor.' },
]

// General cron advice, not about HawkEye. The setup guide has none of it, so the two pages don't answer the same search.
const REASONS: Point[] = [
  { icon: FolderOpenIcon, title: 'Cron can’t find the command', text: 'Cron runs with a much shorter PATH than your shell. Use full paths, such as /usr/local/bin/backup.sh.' },
  { icon: GlobeAltIcon, title: 'A different time zone', text: 'Cron follows the server’s time zone, often UTC, so the job may run hours from when you expect.' },
  { icon: CalendarDaysIcon, title: 'The schedule says something else', text: 'One field in the wrong place changes everything. Read the expression in plain English before you trust it.' },
  { icon: CommandLineIcon, title: 'The script can’t be run', text: 'Make it executable with chmod +x, and check that the crontab’s user may read everything it needs.' },
  { icon: PercentBadgeIcon, title: 'A percent sign in the command', text: 'In a crontab, % starts a new line. Write it as \\%, for example in date +\\%F.' },
  { icon: StopCircleIcon, title: 'Cron isn’t running', text: 'Check the service with systemctl status cron. On Red Hat and Fedora it’s called crond.' },
]

export function CronMonitoringPage() {
  const { cta, ctaTo } = useCta()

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
      <SiteHeader />

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="cron-h1" ref={heroRef}>
          <img className="mon-earth-bg art-servers" ref={artRef} src={brand.art.servers} alt="" width={1733} height={907} decoding="async" />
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
              Scheduled jobs fail quietly: nothing is down, the job just stops. HawkEye alerts you when one fails, runs late or never runs at all.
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

        <section className="section" aria-labelledby="catches-h">
          <p className="eyebrow">What it catches</p>
          <h2 id="catches-h">Silent failures, caught.</h2>
          <p className="about-lede">Your job requests a private address each time it finishes. When that ping doesn’t come, HawkEye tells you.</p>
          <Reveal className="cron-caught">
            <figure className="home-incident" data-reveal>
              <div className="home-card">
                <p className="home-incident-title"><span className="home-incident-dot" aria-hidden="true" />Nightly backup did not check in on time</p>
                <ol>
                  <li><span className="incident-time">Mon 2:04</span> <span><strong>Ping received</strong> <span className="incident-detail">Exit status 0, a success</span></span></li>
                  <li><span className="incident-time">Tue 2:05</span> <span><strong>Ping received</strong> <span className="incident-detail">Exit status 0, a success</span></span></li>
                  <li><span className="incident-time">Wed 2:00</span> <span><strong>Run due</strong> <span className="incident-detail">No ping, so the 30 minutes of grace time start</span></span></li>
                  <li>
                    <span className="incident-time">Wed 2:30</span>{' '}
                    <span><strong className="confirmed">Still no ping, so the run is missed</strong> <span className="incident-detail">Alert sent by email and Slack</span></span>
                  </li>
                </ol>
              </div>
              <figcaption>Sample job, not live data.</figcaption>
            </figure>
            <ul className="cron-catches">
              {CATCHES.map(({ icon: Icon, title, text }) => (
                <li key={title} data-reveal>
                  <Icon aria-hidden="true" />
                  <div>
                    <h3>{title}</h3>
                    <p>{text}</p>
                  </div>
                </li>
              ))}
            </ul>
          </Reveal>
        </section>

        <section className="section" aria-labelledby="setup-h">
          <p className="eyebrow">Set up from your code</p>
          <h2 id="setup-h">Your cron jobs, found for you.</h2>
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
          <h2 id="manual-h">Or add one line to the cron job.</h2>
          <p className="about-lede">Create a heartbeat monitor, copy its ping address, and request it when the job finishes.</p>
          <CodeBlock>{CRONTAB}</CodeBlock>
          <p className="about-note">
            The <Link to="/docs/cron-job-monitoring">setup guide</Link> has examples for systemd, Kubernetes, GitHub Actions, PowerShell, Python and Node.
          </p>
        </section>

        <section className="section" aria-labelledby="jobs-h">
          <p className="eyebrow">What to watch</p>
          <h2 id="jobs-h">Backup monitoring, and every other scheduled job.</h2>
          <ComparePoints points={JOBS} />
          <p className="about-note">
            A ping says the job finished. To know that a backup is usable, test restoring it now and then, and give that job a heartbeat too.
          </p>
        </section>

        <section className="section" aria-labelledby="why-h">
          <p className="eyebrow">Built for production</p>
          <h2 id="why-h">Heartbeat monitoring for the jobs nobody watches.</h2>
          <ComparePoints points={FEATURES} />
          <p className="about-note">
            Using Elixir and Oban? The open-source <Link to="/elixir">hawk_eye package</Link> reports your jobs with no changes to your workers.
          </p>
        </section>

        <section className="section" aria-labelledby="reasons-h">
          <p className="eyebrow">Fix it first</p>
          <h2 id="reasons-h">Why is my cron job not running?</h2>
          <p className="about-lede">These six reasons explain many jobs that work by hand but not from cron.</p>
          <ComparePoints points={REASONS} />
          <p className="about-note">
            Still stuck? <Link to="/blog/cron-job-not-running">Find out why a cron job isn’t running</Link>, step by step. Not sure what your schedule means? Paste it into the free <Link to="/tools/cron-expression-explainer">cron expression explainer</Link> to see its next runs.
          </p>
        </section>

        <CompareFaq id="cron-faq-h" title="Questions about cron job monitoring" faq={CRON_FAQ} />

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
