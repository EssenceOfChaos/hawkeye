import { useEffect, useRef, useState } from 'react'
import { ArrowPathIcon, CircleStackIcon, ClockIcon, ExclamationTriangleIcon, LockClosedIcon, MagnifyingGlassIcon, ServerStackIcon, WifiIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { api, ApiError, type SiteReport } from '../../api'
import { trackEvent } from '../../analytics'
import { Alert } from '../../components/Alert'
import { Appear } from '../../components/Appear'
import { Field } from '../../components/Field'
import { ToolBusy, ToolResult, ToolSample } from '../../components/ToolResult'
import { ToolShell } from '../../components/ToolShell'
import { pop } from '../../motion'
import { SAMPLE_SITE } from '../../tools/sampleChecks'
import { siteHost } from '../../tools/securityReport'
import { siteSteps, speedPosition } from '../../tools/siteSteps'
import { statusLabel } from '../../tools/httpStatus'
import { useHostParam } from '../../tools/useHostParam'
import { useToolUse } from '../../tools/useToolTracking'

type Look = { icon: string; tone: 'up' | 'warn' | 'down'; headline: (host: string) => string; detail: (r: SiteReport) => React.ReactNode }

const code = (r: SiteReport) => (r.status_code ? statusLabel(r.status_code) : '')

const LOOKS: Record<SiteReport['reason'], Look> = {
  ok: {
    icon: '✔', tone: 'up', headline: (h) => `${h} is up`,
    detail: (r) => `It answered with HTTP ${code(r)}${r.response_time_ms !== undefined ? ` in ${r.response_time_ms.toLocaleString()} ms` : ''}.`,
  },
  http_4xx: {
    icon: '⚠', tone: 'warn', headline: (h) => `${h} is reachable, but it returned an error`,
    detail: (r) => (
      <>
        The server answered with HTTP {code(r)}, so it is running. {r.status_code === 403 || r.status_code === 429 || r.status_code === 401
          ? 'Many sites refuse automated requests with this code (to block bots), so visitors in a browser may be fine.'
          : r.status_code === 404 ? 'The home page itself was not found, which usually means a configuration problem on the site.' : 'This request was refused, which does not always mean visitors are affected.'}
      </>
    ),
  },
  http_5xx: {
    icon: '✖', tone: 'down', headline: (h) => `${h} is down`,
    detail: (r) => `The server answered with HTTP ${code(r)}. It is running, but it is failing to serve the page, so visitors will see an error too.`,
  },
  dns: {
    icon: '✖', tone: 'down', headline: (h) => `We could not find ${h}`,
    detail: () => 'The domain name did not resolve, so no browser can reach it either. Check the spelling. If it is your domain, check that it has not expired and that its DNS records exist.',
  },
  connect: {
    icon: '✖', tone: 'down', headline: (h) => `${h} is not accepting connections`,
    detail: () => 'The name resolves, but the server did not accept a connection on the standard web ports. The server may be offline, restarting, or blocking connections.',
  },
  tls: {
    icon: '✖', tone: 'down', headline: (h) => `${h} has a problem with its secure connection`,
    detail: () => (
      <>
        The server answered, but the secure (HTTPS) connection failed, usually because of a certificate problem. Browsers would show visitors a security warning.{' '}
        <Link to="/tools/ssl-certificate-checker">Check the certificate</Link> to see what is wrong.
      </>
    ),
  },
  timeout: {
    icon: '✖', tone: 'down', headline: (h) => `${h} did not answer in time`,
    detail: () => 'The server accepted the connection or the request but did not respond within about six seconds. It may be overloaded or stuck.',
  },
  redirect: {
    icon: '✖', tone: 'down', headline: (h) => `${h} redirects in a loop`,
    detail: () => (
      <>
        The home page sends visitors from address to address too many times without arriving anywhere. Browsers stop with a “too many redirects” error.{' '}
        <Link to="/blog/err-too-many-redirects">How to find and fix the loop</Link>
      </>
    ),
  },
  other: {
    icon: '✖', tone: 'down', headline: (h) => `${h} could not be checked`,
    detail: () => 'The request failed in a way we could not classify. Try again in a moment.',
  },
}

const SPEED: Record<NonNullable<SiteReport['speed']>, string> = { fast: 'Fast', moderate: 'Moderate', slow: 'Slow' }

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt>{label}</dt>
      <dd>{children}</dd>
    </div>
  )
}

const MARK = { good: '✔', warn: '⚠', bad: '✖', none: '•' }
const SAID = { good: 'Good', warn: 'Needs attention', bad: 'Problem', none: 'Not checked' }

const stepsOf = (r: SiteReport) => siteSteps(r).map(({ title, tone, note }) => (
  <li key={title} className={`audit-part audit-${tone}`}>
    <span className="audit-icon" aria-hidden="true">{MARK[tone]}</span>
    <div><strong>{title}</strong><span className={note ? 'hint' : 'sr-only'}> · {note ?? SAID[tone]}</span></div>
  </li>
))

/** The response time on a scale of fast, moderate and slow. */
function Speed({ ms, speed }: { ms: number; speed?: SiteReport['speed'] }) {
  const mark = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    if (mark.current) pop(mark.current)
  }, [])
  return (
    <div className="speed-scale">
      <dl>
        <Row label="Response time">
          <span className="mono">{ms.toLocaleString()} ms</span>
          {speed && <span className={`speed speed-${speed}`}> · {SPEED[speed]}</span>}
        </Row>
      </dl>
      {speed && (
        <div aria-hidden="true">
          <div className="speed-bar"><span /><span /><span /><span ref={mark} className="speed-mark" style={{ left: `${speedPosition(ms) * 100}%` }} /></div>
          <p className="speed-ticks"><span>0.8 s</span><span>1.8 s</span></p>
        </div>
      )}
    </div>
  )
}

function Sample() {
  return (
    <ToolSample caption="Sample result for a made-up site.">
      <div className="card tool-report">
        <div className="tool-status site-up">
          <span aria-hidden="true">{LOOKS.ok.icon}</span>
          <div>
            <p className="tool-status-title">{LOOKS.ok.headline(SAMPLE_SITE.host)}</p>
            <p>{LOOKS.ok.detail(SAMPLE_SITE)}</p>
          </div>
        </div>
        <Speed ms={SAMPLE_SITE.response_time_ms!} speed={SAMPLE_SITE.speed} />
        <ul className="audit-parts audit-parts-short">{stepsOf(SAMPLE_SITE)}</ul>
      </div>
    </ToolSample>
  )
}

function Result({ r }: { r: SiteReport }) {
  const look = LOOKS[r.reason]
  return (
    <section className="card tool-report" aria-labelledby="site-result-h">
      <div className={`tool-status site-${look.tone}`}>
        <span aria-hidden="true">{look.icon}</span>
        <div>
          <h2 className="tool-status-title" id="site-result-h">{look.headline(r.host)}</h2>
          <p>{look.detail(r)}</p>
        </div>
      </div>
      {r.https_error && (
        <p className="tool-warn">
          The secure (HTTPS) version could not be reached ({r.https_error === 'tls' ? 'a TLS or certificate problem' : 'it did not accept connections'}), but plain HTTP answered. Visitors
          using HTTPS will not get through.
        </p>
      )}
      {r.response_time_ms !== undefined && <Speed ms={r.response_time_ms} speed={r.speed} />}
      {siteSteps(r).length > 0 && <Appear as="ul" className="audit-parts audit-parts-short" label="How far the request got">{stepsOf(r)}</Appear>}
      <dl className="tool-details">
        {r.status_code !== undefined && <Row label="Status code">{statusLabel(r.status_code)}</Row>}
        <Row label="Address checked"><span className="mono">{r.url}</span></Row>
        {r.final_url && <Row label="Ended up at"><span className="mono">{r.final_url}</span></Row>}
        <Row label="Checked">{new Date(r.checked_at).toLocaleString()}</Row>
      </dl>
      {r.speed && (
        <p className="hint">
          Speed is judged against Google’s guidance for time to first byte (good up to 0.8 s, poor above 1.8 s). This is one measurement from one location and includes
          redirects, DNS, connecting and TLS, so it varies from run to run. Results are reused for up to 30 seconds.
        </p>
      )}
    </section>
  )
}

export function WebsiteStatusPage() {
  const used = useToolUse('is-website-down')
  const [host, setHost] = useState(useHostParam())
  const [busy, setBusy] = useState(false)
  const [asked, setAsked] = useState('')
  const [report, setReport] = useState<SiteReport | null>(null)
  const [error, setError] = useState<string | null>(null)

  async function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    setAsked(siteHost(host))
    setBusy(true)
    setError(null)
    try {
      const r = await api<SiteReport>('POST', '/tools/site-check', { host })
      setReport(r)
      trackEvent('tool_result', { tool: 'is-website-down', status: r.verdict })
    } catch (err) {
      setReport(null)
      setError(err instanceof ApiError ? err.message : 'We could not reach the checker. Check your connection and try again.')
    } finally {
      setBusy(false)
    }
  }

  let announcement = ''
  if (busy) announcement = `Checking ${asked}…`
  else if (report) announcement = LOOKS[report.reason].headline(report.host)
  const bad = report !== null && report.verdict !== 'up'
  return (
    <ToolShell
      tool="is-website-down"
      title="Is My Website Down for Everyone or Just Me?"
      intro="Use this free website down checker to see whether a site answers from outside your network, its HTTP status code and how long it takes to respond."
      cta={{
        heading: bad ? 'Be the first to know next time' : 'Do not wait for a customer to tell you',
        text: 'HawkEye checks your website or API on a schedule and alerts you by email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty or webhook as soon as an outage is confirmed, then tells you when it is back.',
      }}
      form={(
        <form className="card" onSubmit={onSubmit} noValidate aria-labelledby="site-form-h">
          <h2 id="site-form-h">Check if a website is down</h2>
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
            hint="A domain name, for example example.com. We check its home page."
          />
          <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Checking…' : 'Check website'}</button>
        </form>
      )}
      result={(
        <ToolResult busy={busy} announcement={announcement}>
          {!busy && !error && !report && <Sample />}
          {busy && <ToolBusy host={asked} doing="Contacting the website…" />}
          {error && !busy && <Alert>{error}</Alert>}
          {report && !busy && <Result r={report} />}
        </ToolResult>
      )}
    >
      <section aria-labelledby="site-help-h">
        <h2 id="site-help-h">Is it down for everyone or just me?</h2>
        <p>
          This checks from our server, so it shows whether the website answers from outside your network. If it is <strong>up here but not for you</strong>, the problem is
          probably on your side. Things to try:
        </p>
        <ul className="tool-points tool-points-pairs">
          <li><ArrowPathIcon aria-hidden="true" /><div>Reload the page with the cache bypassed (Ctrl+Shift+R, or Cmd+Shift+R on a Mac), or try a private window.</div></li>
          <li><WifiIcon aria-hidden="true" /><div>Try another network, such as your phone’s mobile data. Your router, ISP or a VPN may be blocking the site.</div></li>
          <li><CircleStackIcon aria-hidden="true" /><div>Restart your browser or flush your computer’s DNS cache; an old DNS answer can send you to the wrong place.</div></li>
          <li><ClockIcon aria-hidden="true" /><div>Check your computer’s date and time: a wrong clock makes secure sites fail.</div></li>
        </ul>
        <p>
          If it is <strong>down here too</strong>, the problem is probably with the website, not your connection. If it isn’t your site, all you can do is
          try again later or look for a status page from its owner.
        </p>
      </section>

      <section aria-labelledby="site-why-h">
        <h2 id="site-why-h">Why is my website down?</h2>
        <p>If the site is yours, run the check above and match its result:</p>
        <ul className="tool-points">
          <li>
            <MagnifyingGlassIcon aria-hidden="true" />
            <div>
              <strong>We could not find it:</strong> the domain may have expired, or its DNS records may be missing or wrong. Check{' '}
              <Link to="/tools/domain-expiry-checker">when the domain expires</Link> and <Link to="/tools/dns-lookup">its DNS records</Link>.
            </div>
          </li>
          <li><ServerStackIcon aria-hidden="true" /><div><strong>It is not accepting connections:</strong> the server may be off, restarting or behind a firewall. Look at your hosting provider’s status page first.</div></li>
          <li>
            <LockClosedIcon aria-hidden="true" />
            <div>
              <strong>The secure connection failed:</strong> the SSL certificate may have expired or not match the domain. Check{' '}
              <Link to="/tools/ssl-certificate-checker">the certificate</Link>.
            </div>
          </li>
          <li><ClockIcon aria-hidden="true" /><div><strong>It did not answer in time:</strong> the server may be overloaded, or waiting on something slow such as a database.</div></li>
          <li><ExclamationTriangleIcon aria-hidden="true" /><div><strong>It answered with a 5xx error:</strong> the server is running, but the website’s code or a service behind it is failing. Read the server’s logs, and undo your last change if the timing fits.</div></li>
        </ul>
      </section>

      <section aria-labelledby="site-codes-h">
        <h2 id="site-codes-h">What the HTTP status codes mean</h2>
        <ul className="tool-points">
          <li><span className="code-chip code-good" aria-hidden="true">200</span><div><strong>2xx and 3xx</strong> (such as 200 OK or 301 redirect): the site answered normally.</div></li>
          <li><span className="code-chip code-warn" aria-hidden="true">404</span><div><strong>4xx:</strong> the request was refused or the page was not found. 404 is a missing page, and 403 or 429 often mean an automated visitor was turned away.</div></li>
          <li>
            <span className="code-chip code-bad" aria-hidden="true">503</span>
            <div>
              <strong>5xx:</strong> the server itself failed. 500 is a general error, 502 and 504 mean a gateway could not get an answer from the server behind it, and 503
              means it is overloaded or in maintenance. A <Link to="/blog/error-520">520</Link> comes from Cloudflare, when the server behind it sent an answer it could not use, and
              a <Link to="/blog/error-522">522</Link> when that server did not answer at all.
            </div>
          </li>
        </ul>
        <details className="explain">
          <summary>How does this check work?</summary>
          <p>
            We send one GET request for the home page of the domain you enter (any path or query after the domain is ignored), follow up to five redirects, and note the
            status code and how long the response took. We do not keep the page, and we do not save a record of the domains people check (a domain is only held in memory for a few minutes to limit repeat checks). Requests identify themselves as{' '}
            <code>HawkEye-StatusChecker/1.0</code>. We never check private or internal addresses, and only use the standard web ports (80 and 443).
          </p>
        </details>
      </section>
    </ToolShell>
  )
}
