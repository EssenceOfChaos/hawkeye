import { useEffect, useRef, useState } from 'react'
import { CodeBracketIcon, DocumentMagnifyingGlassIcon, EyeSlashIcon, LockClosedIcon, VideoCameraIcon, WindowIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { api, ApiError, type HeaderFinding, type HeaderReport } from '../../api'
import { trackEvent } from '../../analytics'
import { Alert } from '../../components/Alert'
import { Appear } from '../../components/Appear'
import { CodeBlock } from '../../components/CodeBlock'
import { CodeTab, CodeTabs } from '../../components/CodeTabs'
import { Field } from '../../components/Field'
import { ToolBusy, ToolResult, ToolSample } from '../../components/ToolResult'
import { ToolShell } from '../../components/ToolShell'
import { pop } from '../../motion'
import { HEADER_ADVICE } from '../../tools/headerAdvice'
import { SAMPLE_HEADERS } from '../../tools/sampleChecks'
import { siteHost } from '../../tools/securityReport'
import { useHostParam } from '../../tools/useHostParam'
import { useToolUse } from '../../tools/useToolTracking'

// Both were run on a real server, and the checker gave the answers an A. The policy is report-only, so that adding it can't break a site.
const NGINX = `add_header Strict-Transport-Security "max-age=31536000" always;
add_header X-Content-Type-Options "nosniff" always;
add_header X-Frame-Options "SAMEORIGIN" always;
add_header Referrer-Policy "strict-origin-when-cross-origin" always;
add_header Permissions-Policy "camera=(), microphone=(), geolocation=()" always;
add_header Content-Security-Policy-Report-Only "default-src 'self'" always;`

const APACHE = `Header always set Strict-Transport-Security "max-age=31536000"
Header always set X-Content-Type-Options "nosniff"
Header always set X-Frame-Options "SAMEORIGIN"
Header always set Referrer-Policy "strict-origin-when-cross-origin"
Header always set Permissions-Policy "camera=(), microphone=(), geolocation=()"
Header always set Content-Security-Policy-Report-Only "default-src 'self'"`

const ICON: Record<HeaderFinding['result'], string> = { pass: '✔', warn: '⚠', fail: '✖', info: 'ℹ' }
/** The website audit's colors for the same meanings (index.css). */
const TONE: Record<HeaderFinding['result'], string> = { pass: 'good', warn: 'warn', fail: 'bad', info: 'none' }
/** What needs work first. */
const RANK: Record<HeaderFinding['result'], number> = { fail: 0, warn: 1, info: 2, pass: 3 }
const worstFirst = (findings: HeaderFinding[]) => [...findings].sort((a, b) => RANK[a.result] - RANK[b.result])
const LABEL: Record<HeaderFinding['result'], string> = { pass: 'Good', warn: 'Could be better', fail: 'Missing or ineffective', info: 'Note' }

function gradeTone(g: HeaderReport['grade']): 'valid' | 'expiring' | 'expired' {
  if (g === 'A+' || g === 'A') return 'valid'
  if (g === 'B' || g === 'C') return 'expiring'
  return 'expired'
}

function Finding({ f }: { f: HeaderFinding }) {
  const advice = HEADER_ADVICE[f.id]
  const suggest = advice?.example && (f.result === 'fail' || f.result === 'warn' || (f.id === 'xss_protection' && f.result === 'info'))
  return (
    <li className={`audit-part audit-${TONE[f.result]}`}>
      <span className="audit-icon" aria-hidden="true">{ICON[f.result]}</span>
      <div>
        <h4>
          {advice?.title ?? f.header}<span className="sr-only"> · {LABEL[f.result]}</span>
        </h4>
        <p className="header-name mono">{f.header}</p>
        <p>{f.detail}</p>
        {f.value && <p className="header-value mono">{f.value}</p>}
        {suggest && <p className="hint">For example: <span className="mono">{advice.example}</span></p>}
      </div>
    </li>
  )
}

/** The grade, and a segment for each of the six headers it is made from. */
function Score({ r, heading: Heading }: { r: HeaderReport; heading: 'h2' | 'p' }) {
  const grade = useRef<HTMLSpanElement>(null)
  const graded = worstFirst(r.findings.filter((f) => f.graded)).reverse()
  const good = graded.filter((f) => f.result === 'pass').length
  useEffect(() => {
    if (grade.current) pop(grade.current)
  }, [])
  return (
    <>
      <div className={`tool-status ssl-${gradeTone(r.grade)}`}>
        <span className="header-grade" aria-hidden="true" ref={grade}>{r.grade}</span>
        <div>
          <Heading className="tool-status-title" id={Heading === 'h2' ? 'headers-result-h' : undefined}>{r.host} scores {r.grade}</Heading>
          <p>{good} of {graded.length} security headers set well.</p>
        </div>
      </div>
      <div className="score-bar" aria-hidden="true">{graded.map((f) => <span key={f.id} className={`score-${TONE[f.result]}`} />)}</div>
    </>
  )
}

function Sample() {
  return (
    <ToolSample caption="Sample result for a made-up site. Yours also shows what each header is set to and what to add.">
      <div className="card tool-report">
        <Score r={SAMPLE_HEADERS} heading="p" />
        <ul className="audit-parts header-sample">
          {worstFirst(SAMPLE_HEADERS.findings).map((f) => (
            <li key={f.id} className={`audit-part audit-${TONE[f.result]}`}>
              <span className="audit-icon" aria-hidden="true">{ICON[f.result]}</span>
              <div><strong>{HEADER_ADVICE[f.id].title}</strong><span className="sr-only"> · {LABEL[f.result]}</span></div>
            </li>
          ))}
        </ul>
      </div>
    </ToolSample>
  )
}

function Result({ r }: { r: HeaderReport }) {
  const graded = worstFirst(r.findings.filter((f) => f.graded))
  const others = worstFirst(r.findings.filter((f) => !f.graded))
  return (
    <section className="card tool-report" aria-labelledby="headers-result-h">
      <Score r={r} heading="h2" />
      {!r.https && (
        <Alert tone="warning">
          {r.https_error === 'tls'
            ? 'HTTPS failed (the certificate may be invalid or expired), so these are the headers sent over plain http.'
            : 'The site doesn’t answer over HTTPS, so these are the headers sent over plain http.'}{' '}
          Without HTTPS, the grade is F. <Link to="/tools/ssl-certificate-checker">Check the certificate</Link>.
        </Alert>
      )}
      {r.final_url && <p className="hint">Redirected to <span className="mono">{r.final_url}</span>: these are its headers.</p>}
      {r.status_code >= 400 && (
        <p className="hint">The page answered with status {r.status_code}. Error pages sometimes send different headers from the rest of the site.</p>
      )}

      <h3>Graded headers</h3>
      <div data-graded><Appear as="ul" className="audit-parts">{graded.map((f) => <Finding key={f.id} f={f} />)}</Appear></div>
      <h3>Also checked</h3>
      <ul className="audit-parts">{others.map((f) => <Finding key={f.id} f={f} />)}</ul>

      {r.cookies && r.cookies.length > 0 && (
        <>
          <h3>Cookies the page sets</h3>
          <div className="table-wrap">
            <table className="tool-table">
              <thead>
                <tr><th scope="col">Name</th><th scope="col">Secure</th><th scope="col">HttpOnly</th><th scope="col">SameSite</th></tr>
              </thead>
              <tbody>
                {r.cookies.map((c, i) => (
                  <tr key={`${c.name}-${i}`}>
                    <th scope="row" className="mono cookie-name">{c.name}</th>
                    <td>{c.secure ? <span className="tool-pass">Yes</span> : <span className="tool-fail">No</span>}</td>
                    <td>{c.http_only ? 'Yes' : 'No'}</td>
                    <td>{c.same_site ?? <span className="hint">Not set (Lax)</span>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}

      <details className="explain">
        <summary>All response headers ({r.headers.length})</summary>
        <dl className="header-raw mono">
          {r.headers.map((h, i) => (
            <div key={`${h.name}-${i}`}><dt>{h.name}</dt><dd>{h.value}</dd></div>
          ))}
        </dl>
        <p className="hint">Cookie values are hidden: we never return or keep them.</p>
      </details>
      <p className="hint">Checked {new Date(r.checked_at).toLocaleString()} from <span className="mono">{r.url}</span>.</p>
    </section>
  )
}

export function SecurityHeadersPage() {
  const used = useToolUse('security-headers-checker')
  const [host, setHost] = useState(useHostParam())
  const [busy, setBusy] = useState(false)
  const [asked, setAsked] = useState('')
  const [report, setReport] = useState<HeaderReport | null>(null)
  const [error, setError] = useState<string | null>(null)

  async function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    setAsked(siteHost(host))
    setBusy(true)
    setError(null)
    try {
      const r = await api<HeaderReport>('POST', '/tools/header-check', { host })
      setReport(r)
      trackEvent('tool_result', { tool: 'security-headers-checker', status: r.grade })
    } catch (err) {
      setReport(null)
      setError(err instanceof ApiError ? err.message : 'We could not reach the checker. Check your connection and try again.')
    } finally {
      setBusy(false)
    }
  }

  let announcement = ''
  if (busy) announcement = `Checking ${asked}…`
  else if (report) announcement = `${report.host} scores ${report.grade}`

  return (
    <ToolShell
      tool="security-headers-checker"
      title="Security Headers Checker: Check Any Website’s HTTP Headers"
      intro="Check a website’s HTTP security headers (HSTS, Content Security Policy, X-Frame-Options and more), get a grade, and see what to add."
      cta={{
        heading: 'Keep watching your site, not just its headers',
        text: 'HawkEye checks your website around the clock, alerts you when it goes down, and warns you before its certificate expires.',
      }}
      form={(
        <form className="card" onSubmit={onSubmit} noValidate aria-labelledby="headers-form-h">
          <h2 id="headers-form-h">Check a website’s security headers</h2>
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
          <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Checking…' : 'Check headers'}</button>
        </form>
      )}
      result={(
        <ToolResult busy={busy} announcement={announcement}>
          {!busy && !error && !report && <Sample />}
          {busy && <ToolBusy host={asked} doing="Requesting the home page…" />}
          {error && !busy && <Alert>{error}</Alert>}
          {report && !busy && <Result r={report} />}
        </ToolResult>
      )}
    >
      <section aria-labelledby="headers-help-h">
        <h2 id="headers-help-h">What are HTTP security headers?</h2>
        <p>
          They are lines a web server adds to every response that tell the browser how to protect visitors: to always use HTTPS, which scripts may run,
          whether other sites may show the page in a frame, and how much to reveal when a visitor follows a link elsewhere. They cost nothing to add, and
          most are one line in your web server, CDN or framework configuration.
        </p>
        <details className="explain">
          <summary>How is the grade worked out?</summary>
          <p>
            Six headers are graded: Strict-Transport-Security, Content-Security-Policy, X-Content-Type-Options, clickjacking protection (X-Frame-Options or
            the policy’s frame-ancestors), Referrer-Policy and Permissions-Policy. Each set well counts one point, and one with a weakness half. Six points is
            an A, and an A+ also needs plain http to redirect to https. Five and a half or more is A, then B, C and D a point apart; below that is F. A site
            that doesn’t serve HTTPS gets F, whatever else it sends.
          </p>
        </details>
        <details className="explain">
          <summary>How does this check work?</summary>
          <p>
            We request the site’s home page once over HTTPS (or plain http, if HTTPS doesn’t answer), follow its redirects, and read the headers of the page
            it ends on. We also ask for the http address without following it, to see whether it redirects to https. We don’t read the page itself, we never
            return or keep cookie values, and we don’t save a record of the sites people check. Answers are reused for up to 30 seconds.
          </p>
        </details>
      </section>

      <section aria-labelledby="headers-each-h">
        <h2 id="headers-each-h">What each security header does</h2>
        <ul className="tool-points tool-points-pairs">
          <li>
            <LockClosedIcon aria-hidden="true" />
            <div>
              <h3>HSTS (Strict-Transport-Security)</h3>
              <p>
                HSTS stands for HTTP Strict Transport Security. It tells the browser to use only HTTPS for your site, for as long as{' '}
                <span className="mono">max-age</span> says. Set it once HTTPS works on every page, because browsers that saw it won’t go back to plain http.
              </p>
            </div>
          </li>
          <li>
            <CodeBracketIcon aria-hidden="true" />
            <div>
              <h3>Content-Security-Policy (CSP)</h3>
              <p>
                A list of the places scripts, styles and images may load from. It is the main defense against cross-site scripting, where an attacker gets their own
                script to run on your page.
              </p>
            </div>
          </li>
          <li>
            <WindowIcon aria-hidden="true" />
            <div>
              <h3>X-Frame-Options</h3>
              <p>
                Stops other sites from showing your page inside a frame, where visitors can be tricked into clicking something they can’t see (clickjacking). Use{' '}
                <span className="mono">DENY</span> to block every frame, or <span className="mono">SAMEORIGIN</span> to allow your own site. The newer way is{' '}
                <span className="mono">frame-ancestors</span> in a Content-Security-Policy, and we accept either.
              </p>
            </div>
          </li>
          <li>
            <DocumentMagnifyingGlassIcon aria-hidden="true" />
            <div>
              <h3>X-Content-Type-Options</h3>
              <p>
                Its only value is <span className="mono">nosniff</span>. It stops the browser from guessing what kind of file it received, so that an uploaded text file
                can’t run as a script.
              </p>
            </div>
          </li>
          <li>
            <EyeSlashIcon aria-hidden="true" />
            <div>
              <h3>Referrer-Policy</h3>
              <p>
                Decides how much of your page’s address other sites see when a visitor follows a link to them. With{' '}
                <span className="mono">strict-origin-when-cross-origin</span>, they see your domain but not the page.
              </p>
            </div>
          </li>
          <li>
            <VideoCameraIcon aria-hidden="true" />
            <div>
              <h3>Permissions-Policy</h3>
              <p>Turns off browser features your site doesn’t use, such as the camera, microphone and location, for your pages and anything embedded in them.</p>
            </div>
          </li>
        </ul>
      </section>

      <section aria-labelledby="headers-add-h">
        <h2 id="headers-add-h">How to add missing security headers</h2>
        <ol className="tool-steps">
          <li><strong>Add them</strong> to your web server’s configuration. Many hosting providers and CDNs have a setting for this too.</li>
          <li><strong>Reload the server,</strong> then check your site again here.</li>
          <li>
            <strong>Watch the policy.</strong> The last line only reports what a Content-Security-Policy would block: look for its messages in your browser’s
            console. Once it lists every source your site uses, remove <span className="mono">-Report-Only</span> from the name to enforce it.
          </li>
        </ol>
        <CodeTabs label="Web server">
          <CodeTab label="nginx">
            <CodeBlock>{NGINX}</CodeBlock>
            <p>
              Put these in the <span className="mono">server</span> block. If a <span className="mono">location</span> block has an{' '}
              <span className="mono">add_header</span> of its own, nginx leaves these out there, so repeat them in it.
            </p>
          </CodeTab>
          <CodeTab label="Apache">
            <CodeBlock>{APACHE}</CodeBlock>
            <p>
              Put these in the site’s configuration or its <span className="mono">.htaccess</span> file. They need the{' '}
              <span className="mono">mod_headers</span> module.
            </p>
          </CodeTab>
        </CodeTabs>
        <p>
          Checking a certificate? Use the <Link to="/tools/ssl-certificate-checker">SSL Certificate Checker</Link>. Wondering whether a site is up at all?
          Try <Link to="/tools/is-website-down">Is My Website Down?</Link>
        </p>
      </section>
    </ToolShell>
  )
}
