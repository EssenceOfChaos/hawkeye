import { useEffect, useId, useRef, useState } from 'react'
import { CalendarDaysIcon, CheckIcon, ChevronDownIcon, EnvelopeIcon, LockClosedIcon, WindowIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { api, ApiError, type DomainReport, type EmailReport, type HeaderReport, type SslReport } from '../../api'
import { trackEvent } from '../../analytics'
import { useSignedIn } from '../../auth'
import { Alert } from '../../components/Alert'
import { Appear } from '../../components/Appear'
import { CodeBlock } from '../../components/CodeBlock'
import { Field } from '../../components/Field'
import { NotifyMe } from '../../components/NotifyMe'
import { ToolCta } from '../../components/ToolCta'
import { ToolShell } from '../../components/ToolShell'
import { pop } from '../../motion'
import { SAMPLE_GOOD, SAMPLE_HOST, SAMPLE_PROBLEMS } from '../../tools/sampleReport'
import { isProblem, reportHeading, reportHost, reportItems, singleFailure, siteHost, type Answer, type Answers, type Item, type Level } from '../../tools/securityReport'
import { useHostParam } from '../../tools/useHostParam'
import { useToolUse } from '../../tools/useToolTracking'

const TOOL = 'security-report'
/** The four checks, as the progress list names them. */
const CHECKS: { key: keyof Answers; name: string }[] = [
  { key: 'ssl', name: 'Certificate' },
  { key: 'headers', name: 'Browser protection' },
  { key: 'domain', name: 'Domain registration' },
  { key: 'email', name: 'Email spoofing' },
]

const ICON: Record<Level, string> = { first: '✖', worth: '⚠', good: '✔', unchecked: '?' }
/** The website audit's colors for the same meanings (index.css). */
const TONE: Record<Level, string> = { first: 'bad', worth: 'warn', good: 'good', unchecked: 'error' }

async function ask<T>(endpoint: string, host: string): Promise<Answer<T>> {
  try {
    return { ok: true, report: await api<T>('POST', endpoint, { host }) }
  } catch (err) {
    if (err instanceof ApiError) return { ok: false, code: err.code, message: err.message }
    return { ok: false, message: 'We could not reach the checker. Check your connection and try again.' }
  }
}

function ReportItem({ item }: { item: Item }) {
  const [open, setOpen] = useState(false)
  const id = useId()
  return (
    <li className={`audit-part audit-${TONE[item.level]}`}>
      <span className="audit-icon" aria-hidden="true">{ICON[item.level]}</span>
      <div>
        <h4>{item.title}</h4>
        <p>{item.detail}</p>
        {item.fix && (
          <button type="button" className="linklike disclosure" aria-expanded={open} aria-controls={id} aria-label={`How to fix: ${item.title}`} onClick={() => setOpen(!open)}>
            How to fix<ChevronDownIcon className="disclosure-chevron" aria-hidden="true" />
          </button>
        )}
        {item.fix && (
          <div id={id} className="report-fix" hidden={!open}>
            {open && <p>{item.fix.text}</p>}
            {open && item.fix.example && <CodeBlock>{item.fix.example}</CodeBlock>}
          </div>
        )}
      </div>
    </li>
  )
}

const list = (items: Item[]) => <Appear as="ul" className="audit-parts">{items.map((i) => <ReportItem key={i.id} item={i} />)}</Appear>

/** The report for a made-up site, so the page shows what a check gives you before you run one. */
function Sample() {
  return (
    <figure className="tool-sample" aria-labelledby="report-sample-h">
      <div className="card tool-report">
        <p className="tool-sample-title">{SAMPLE_HOST}: {SAMPLE_PROBLEMS.length} things to fix</p>
        <ul className="audit-parts">
          {SAMPLE_PROBLEMS.map(({ level, title, detail }) => (
            <li key={title} className={`audit-part audit-${TONE[level]}`}>
              <span className="audit-icon" aria-hidden="true">{ICON[level]}</span>
              <div>
                <strong>{title}</strong>
                <p>{detail}</p>
              </div>
            </li>
          ))}
        </ul>
        <p className="tool-sample-good">Looks good ({SAMPLE_GOOD})</p>
      </div>
      <figcaption id="report-sample-h">Sample report for a made-up site. Yours also shows how to fix each problem.</figcaption>
    </figure>
  )
}

/** One of the four checks while they run. Its mark says only that the check has answered, not what it found. */
function Step({ name, done }: { name: string; done: boolean }) {
  const mark = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    if (done && mark.current) pop(mark.current)
  }, [done])
  return (
    <li className={done ? 'scan-step is-done' : 'scan-step'}>
      <span className="scan-mark" aria-hidden="true" ref={mark}>{done && <CheckIcon />}</span>
      <span>{name}<span className="sr-only">: {done ? 'done' : 'checking'}</span></span>
    </li>
  )
}

function Report({ answers, typed }: { answers: Answers; typed: string }) {
  const [showGood, setShowGood] = useState(false)
  const goodId = useId()
  const items = reportItems(answers)
  const at = (level: Level) => items.filter((i) => i.level === level)
  const [first, worth, good, unchecked] = [at('first'), at('worth'), at('good'), at('unchecked')]
  const followed = answers.headers.ok ? answers.headers.report.final_url : undefined
  return (
    <>
      <h2 id="report-result-h">{reportHeading(reportHost(answers, typed), items)}</h2>
      {followed && <p className="hint">We followed a redirect and checked {followed}.</p>}
      {first.length > 0 && <><h3>Fix first</h3>{list(first)}</>}
      {worth.length > 0 && <><h3>Worth fixing</h3>{list(worth)}</>}
      {good.length > 0 && (
        <>
          <h3>
            <button type="button" className="linklike disclosure" aria-expanded={showGood} aria-controls={goodId} onClick={() => setShowGood(!showGood)}>
              Looks good ({good.length})<ChevronDownIcon className="disclosure-chevron" aria-hidden="true" />
            </button>
          </h3>
          <div id={goodId} hidden={!showGood}>{showGood && list(good)}</div>
        </>
      )}
      {unchecked.length > 0 && <><h3>Couldn’t check ({unchecked.length})</h3>{list(unchecked)}</>}
      <p className="hint">
        This looks at your site from the outside. It doesn’t check your code, pages behind a sign-in, DKIM (which needs your mail provider’s selector), or
        whether someone has already broken in.
      </p>
    </>
  )
}

/** What comes next: security monitoring, which isn't built yet, and what HawkEye already watches. */
function Offer() {
  const signedIn = useSignedIn()
  return (
    <ToolCta heading="Get told when this changes">
      <p><span className="d-badge d-badge-soft d-badge-warning">Coming soon</span></p>
      <p>HawkEye repeats these checks and alerts you when one gets worse.</p>
      <NotifyMe feature="security_monitoring" title="security monitoring" onStart={() => trackEvent('tool_cta_click', { tool: TOOL, offer: 'notify' })} />
      <p className="report-today">
        Available today: alerts for downtime, expiring certificates and DNS changes.{' '}
        <Link to={signedIn ? '/dashboard' : '/register'} onClick={() => trackEvent('tool_cta_click', { tool: TOOL, offer: 'account' })}>
          {signedIn ? 'Open dashboard' : 'Create free account'}
        </Link>
      </p>
    </ToolCta>
  )
}

type Run = { id: number; typed: string; done: (keyof Answers)[]; answers?: Answers }

export function SecurityReportPage() {
  const used = useToolUse(TOOL)
  const [host, setHost] = useState(useHostParam())
  const [run, setRun] = useState<Run | null>(null)
  const busy = run !== null && !run.answers
  const failure = run?.answers ? singleFailure(run.answers, reportHost(run.answers, run.typed)) : null
  const runs = useRef(0)
  const result = useRef<HTMLDivElement>(null)
  // On a phone the report is below the form: bring it into view when a check starts. Nothing moves when it is already visible.
  useEffect(() => {
    if (busy) result.current?.scrollIntoView?.({ block: 'nearest' })
  }, [busy])
  let announcement = ''
  if (busy) announcement = `Checking ${run.typed}…`
  else if (run?.answers && !failure) announcement = reportHeading(reportHost(run.answers, run.typed), reportItems(run.answers))

  async function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    const typed = siteHost(host)
    const id = ++runs.current
    setRun({ id, typed, done: [] })
    const counted = <T,>(key: keyof Answers, answer: Promise<Answer<T>>) => answer.then((a) => {
      setRun((r) => (r?.id === id ? { ...r, done: [...r.done, key] } : r))
      return a
    })
    const [ssl, headers, domain, email] = await Promise.all([
      counted('ssl', ask<SslReport>('/tools/ssl-check', typed)),
      counted('headers', ask<HeaderReport>('/tools/header-check', typed)),
      counted('domain', ask<DomainReport>('/tools/domain-check', typed)),
      counted('email', ask<EmailReport>('/tools/email-check', typed)),
    ])
    const answers: Answers = { ssl, headers, domain, email }
    setRun({ id, typed, done: CHECKS.map((c) => c.key), answers })
    const items = reportItems(answers)
    const nothing = singleFailure(answers, typed) !== null || items.every((i) => i.level === 'unchecked')
    trackEvent('tool_result', { tool: TOOL, status: nothing ? 'error' : String(items.filter(isProblem).length) }) // never the site
  }

  return (
    <ToolShell
      tool={TOOL}
      title="Website Security Check"
      intro="Scan your live site from the outside. Get a free report of what’s exposed, and how to fix it."
      form={(
        <form className="card" onSubmit={onSubmit} noValidate aria-labelledby="report-form-h">
          <h2 id="report-form-h">Check your website’s security</h2>
          <Field
            label="Website"
            type="text"
            inputMode="url"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="example.com"
            value={host}
            onChange={(e) => setHost(e.target.value)}
            hint="A domain such as example.com. We check its home page; anything after the domain is ignored."
          />
          <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Checking…' : 'Check security'}</button>
        </form>
      )}
      result={(
        <>
          {/* Only this line is read out as it changes (a failure's Alert announces itself), not the whole report or a fix someone opens. */}
          <p role="status" className="sr-only">{announcement}</p>
          <div ref={result}>
            {!run && <Sample />}
            {failure && <Alert>{failure}</Alert>}
            {run && !failure && (
              <section className="card tool-report" aria-labelledby="report-result-h">
                {run.answers
                  ? <Report key={run.id} answers={run.answers} typed={run.typed} />
                  : (
                    <>
                      <h2 id="report-result-h">Checking {run.typed}…</h2>
                      <p className="hint">{run.done.length} of {CHECKS.length} checks done.</p>
                      <ul className="scan-steps" aria-label="Checks">
                        {CHECKS.map(({ key, name }) => <Step key={key} name={name} done={run.done.includes(key)} />)}
                      </ul>
                    </>
                  )}
              </section>
            )}
          </div>
        </>
      )}
      offer={<Offer />}
    >
      <section aria-labelledby="report-help-h">
        <h2 id="report-help-h">What does this website security scan check?</h2>
        <ul className="tool-points tool-points-pairs">
          <li>
            <LockClosedIcon aria-hidden="true" />
            <div>
              <strong>Connection:</strong> whether browsers trust the SSL certificate, and whether http:// leads to https://. For the full certificate, use
              the <Link to="/tools/ssl-certificate-checker">SSL Certificate Checker</Link>.
            </div>
          </li>
          <li>
            <WindowIcon aria-hidden="true" />
            <div>
              <strong>Browser protection:</strong> the headers that limit what an attacker can do on your pages, cookie flags, and software versions your
              server gives away. The <Link to="/tools/security-headers-checker">Security Headers Checker</Link> explains each header.
            </div>
          </li>
          <li>
            <EnvelopeIcon aria-hidden="true" />
            <div>
              <strong>Email spoofing:</strong> whether your SPF and DMARC records stop others from sending email that looks like yours. To read the records
              themselves, use the <Link to="/tools/txt-record-lookup">TXT Record Lookup</Link>.
            </div>
          </li>
          <li>
            <CalendarDaysIcon aria-hidden="true" />
            <div>
              <strong>Domain:</strong> whether its registration is about to expire. The <Link to="/tools/domain-expiry-checker">Domain Expiry Checker</Link>{' '}
              also shows the registrar.
            </div>
          </li>
        </ul>
        <details className="explain">
          <summary>How does the scan work?</summary>
          <p>
            It requests your home page as any visitor would, and reads public records about your domain. It doesn’t try to break in, and we don’t save a
            record of the sites people check. Answers are reused for up to a minute, and domain registrations, which rarely change, for up to 10 minutes.
          </p>
        </details>
        <p>
          Want to know whether the site is up as well? Run the <Link to="/tools/website-audit">Website Audit</Link>.
        </p>
      </section>

      <section aria-labelledby="report-checklist-h">
        <h2 id="report-checklist-h">Website security checklist</h2>
        <p>Start with what the scan lists under “Fix first”. Then go through what this scan can’t see:</p>
        <ul className="tool-points">
          <li><CheckIcon aria-hidden="true" /><div><strong>Updates:</strong> keep your CMS, plugins, server and libraries up to date, and remove the ones you don’t use.</div></li>
          <li><CheckIcon aria-hidden="true" /><div><strong>Sign-ins:</strong> turn on two-factor authentication (2FA) for your host, domain registrar, DNS and CMS.</div></li>
          <li><CheckIcon aria-hidden="true" /><div><strong>Accounts:</strong> remove people who have left, and give everyone else only the access they need.</div></li>
          <li><CheckIcon aria-hidden="true" /><div><strong>Backups:</strong> keep copies somewhere other than your server, and test that you can restore one.</div></li>
          <li><CheckIcon aria-hidden="true" /><div><strong>Secrets:</strong> keep passwords and API keys out of your code and out of any folder your server makes public.</div></li>
          <li><CheckIcon aria-hidden="true" /><div><strong>Renewals:</strong> renew your certificate and domain automatically, with a payment card that’s still valid.</div></li>
        </ul>
      </section>

      <div className="tool-pair">
        <section aria-labelledby="report-secure-h">
          <h2 id="report-secure-h">How to check if a website is secure</h2>
          <p>
            <strong>If it’s your site,</strong> run the scan above, fix what it finds, and work through the checklist. No single check can prove that a site is
            secure.
          </p>
          <p>
            <strong>If it’s someone else’s,</strong> look for https:// and read the domain name letter by letter. HTTPS only means that the connection is
            encrypted: a scam site can have it too. To see whether Google has flagged a site as dangerous, use its{' '}
            <a href="https://transparencyreport.google.com/safe-browsing/search" target="_blank" rel="noopener noreferrer">Safe Browsing site status</a> page.
          </p>
        </section>

        <section aria-labelledby="report-vulnerability-h">
          <h2 id="report-vulnerability-h">Is this a website vulnerability scanner?</h2>
          <p>
            No. It checks how your site is set up, as seen from the outside. It doesn’t test for known vulnerabilities or look for malware. For those, use a
            dedicated scanner, and only on sites you own or have permission to test.
          </p>
        </section>
      </div>
    </ToolShell>
  )
}
