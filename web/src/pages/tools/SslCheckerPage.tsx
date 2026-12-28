import { expiredAgo } from '../../format'
import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { BuildingLibraryIcon, CalendarDaysIcon, CommandLineIcon, DocumentCheckIcon, EnvelopeIcon, GlobeAltIcon, IdentificationIcon, LinkIcon, ShieldCheckIcon } from '@heroicons/react/24/outline'
import { api, ApiError, type SslReport } from '../../api'
import { trackEvent } from '../../analytics'
import { Alert } from '../../components/Alert'
import { Appear } from '../../components/Appear'
import { CodeBlock } from '../../components/CodeBlock'
import { Field } from '../../components/Field'
import { ToolBusy, ToolResult, ToolSample } from '../../components/ToolResult'
import { ToolShell } from '../../components/ToolShell'
import { grow } from '../../motion'
import { SAMPLE_CERTIFICATE } from '../../tools/sampleChecks'
import { siteHost } from '../../tools/securityReport'
import { useHostParam } from '../../tools/useHostParam'
import { useToolUse } from '../../tools/useToolTracking'
import { validityUsed } from '../../tools/validity'

const HEADLINE: Record<SslReport['status'], string> = {
  valid: 'Certificate is valid',
  expiring: 'Certificate expires soon',
  expired: 'Certificate has expired',
  invalid: 'Certificate has a problem',
}

/** Reads a site's certificate from a terminal. -servername picks the right certificate on a server with several sites. */
const OPENSSL = `openssl s_client -connect example.com:443 \\
  -servername example.com </dev/null 2>/dev/null \\
  | openssl x509 -noout -subject -issuer -enddate`

/** Fails when the certificate expires within 14 days (1,209,600 seconds), or already has. */
const EXPIRES_SOON = `openssl s_client -connect example.com:443 \\
  -servername example.com </dev/null 2>/dev/null \\
  | openssl x509 -noout -checkend 1209600`

const MAIL_SERVER = `openssl s_client -starttls smtp \\
  -connect mail.example.com:587 \\
  -servername mail.example.com </dev/null 2>/dev/null \\
  | openssl x509 -noout -enddate`

const ALL_SITES = `#!/bin/sh
for host in example.com www.example.com shop.example.com; do
  openssl s_client -connect "$host:443" -servername "$host" </dev/null 2>/dev/null \\
    | openssl x509 -noout -checkend 1209600 >/dev/null 2>&1 \\
    || echo "$host: expires within 14 days, or could not be checked"
done`

const date = (iso: string) => new Date(iso).toLocaleDateString('en-US', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' })

function daysText(days: number): string {
  if (days < 0) return `Expired ${expiredAgo(days)}`
  return `${days} day${days === 1 ? '' : 's'} left`
}

function Row({ label, wide, children }: { label: string; wide?: boolean; children: React.ReactNode }) {
  return (
    <div className={wide ? 'is-wide' : undefined}>
      <dt>{label}</dt>
      <dd>{children}</dd>
    </div>
  )
}

/** How much of the certificate's life is used up, between its two dates. */
function Validity({ r }: { r: SslReport }) {
  const used = useRef<HTMLSpanElement>(null)
  const { not_before: from, not_after: until } = r.certificate
  useEffect(() => {
    if (used.current) grow(used.current)
  }, [])
  return (
    <div className={`validity validity-${r.status}`}>
      <div className="validity-bar" aria-hidden="true"><span ref={used} style={{ width: `${validityUsed(from, until, r.checked_at) * 100}%` }} /></div>
      <dl>
        <Row label="Valid from">{date(from)}</Row>
        <Row label="Valid until">{date(until)}</Row>
      </dl>
    </div>
  )
}

type Line = { tone: 'good' | 'warn' | 'bad'; title: string; detail: string }
const MARK: Record<Line['tone'], string> = { good: '✔', warn: '⚠', bad: '✖' }

function dates(r: SslReport): Line {
  if (Date.parse(r.certificate.not_before) > Date.parse(r.checked_at)) return { tone: 'bad', title: 'Not valid yet', detail: 'Its start date is still to come.' }
  if (r.status === 'expired') return { tone: 'bad', title: 'Out of date', detail: 'Browsers warn every visitor until it is renewed.' }
  if (r.status === 'expiring') return { tone: 'warn', title: 'Expires soon', detail: 'Renew it now, before browsers start to warn visitors.' }
  return { tone: 'good', title: 'In date', detail: 'It is between its start and end dates.' }
}

/** The three things a browser checks, in the order the page explains them. */
const browserChecks = (r: SslReport): Line[] => [
  dates(r),
  r.hostname_match
    ? { tone: 'good', title: 'Issued for this name', detail: `It covers ${r.host}.` }
    : { tone: 'bad', title: 'Issued for another name', detail: `It doesn’t cover ${r.host}.` },
  r.trusted
    ? { tone: 'good', title: 'Trusted by browsers', detail: 'Its chain leads to an authority browsers know.' }
    : { tone: 'bad', title: 'Not trusted by browsers', detail: 'Its chain doesn’t lead to an authority browsers know.' },
]

function Verdict({ r, heading: Heading }: { r: SslReport; heading: 'h2' | 'p' }) {
  return (
    <>
      <div className={`tool-status ssl-${r.status}`}>
        <span aria-hidden="true">{r.status === 'valid' ? '✔' : r.status === 'expiring' ? '⚠' : '✖'}</span>
        <div>
          <Heading className="tool-status-title" id={Heading === 'h2' ? 'ssl-result-h' : undefined}>{HEADLINE[r.status]}</Heading>
          <p className="mono">{r.host} · {daysText(r.days_remaining)}</p>
        </div>
      </div>
      <Validity r={r} />
    </>
  )
}

const checksOf = (r: SslReport) => browserChecks(r).map(({ tone, title, detail }) => (
  <li key={title} className={`audit-part audit-${tone}`}>
    <span className="audit-icon" aria-hidden="true">{MARK[tone]}</span>
    <div>
      <strong>{title}</strong>
      <p>{detail}</p>
    </div>
  </li>
))

function Sample() {
  return (
    <ToolSample caption="Sample result for a made-up site.">
      <div className="card tool-report">
        <Verdict r={SAMPLE_CERTIFICATE} heading="p" />
        <ul className="audit-parts">{checksOf(SAMPLE_CERTIFICATE)}</ul>
      </div>
    </ToolSample>
  )
}

function Report({ r }: { r: SslReport }) {
  const c = r.certificate
  const errors = r.problems.filter((p) => p.severity === 'error')
  const warnings = r.problems.filter((p) => p.severity === 'warning')
  return (
    <section className="card tool-report" aria-labelledby="ssl-result-h">
      <Verdict r={r} heading="h2" />
      {r.problems.length > 0 && (
        <ul className="ssl-problems">
          {[...errors, ...warnings].map((p) => (
            <li key={p.code} className={p.severity === 'error' ? 'tool-fail' : 'tool-warn'}>
              <span className="sr-only">{p.severity === 'error' ? 'Problem: ' : 'Warning: '}</span>
              {p.message}
            </li>
          ))}
        </ul>
      )}

      <Appear as="ul" className="audit-parts" label="What browsers check">{checksOf(r)}</Appear>

      <dl className="tool-details">
        <Row label="Issued to">{c.subject_name}{c.subject_org && <span className="hint"> · {c.subject_org}</span>}</Row>
        <Row label="Issued by">{c.issuer_name}{c.issuer_org && c.issuer_org !== c.issuer_name && <span className="hint"> · {c.issuer_org}</span>}</Row>
        <Row label="Covers" wide>
          <span className="mono">{c.dns_names.join(', ') || '—'}</span>
          {c.dns_names_truncated && <span className="hint"> and more</span>}
        </Row>
      </dl>

      {r.chain.length > 0 && (
        <details className="explain">
          <summary>Certificate chain ({r.chain.length})</summary>
          <ol className="ssl-chain">
            {r.chain.map((l, i) => (
              <li key={i}>
                <strong>{l.subject_name}</strong>
                <span className="hint"> issued by {l.issuer_name}, valid until {date(l.not_after)}</span>
              </li>
            ))}
          </ol>
        </details>
      )}
      <details className="explain">
        <summary>Technical details</summary>
        <dl className="tool-details">
          <Row label="Public key">{c.key_algorithm}{c.key_bits ? ` ${c.key_bits}-bit` : ''}</Row>
          <Row label="Signature">{c.signature_algorithm}</Row>
          {r.tls_version && <Row label="Connection">{r.tls_version}, {r.cipher_suite}</Row>}
          <Row label="SHA-256 fingerprint" wide><span className="mono ssl-fp">{c.sha256_fingerprint.match(/.{2}/g)?.join(':')}</span></Row>
          <Row label="Serial number"><span className="mono ssl-fp">{c.serial_number}</span></Row>
        </dl>
      </details>
      <p className="hint">Checked {new Date(r.checked_at).toLocaleString()}. Results may be up to a minute old.</p>
    </section>
  )
}

export function SslCheckerPage() {
  const used = useToolUse('ssl-certificate-checker')
  const [host, setHost] = useState(useHostParam())
  const [busy, setBusy] = useState(false)
  const [asked, setAsked] = useState('')
  const [report, setReport] = useState<SslReport | null>(null)
  const [error, setError] = useState<string | null>(null)

  async function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    setAsked(siteHost(host))
    setBusy(true)
    setError(null)
    try {
      const r = await api<SslReport>('POST', '/tools/ssl-check', { host })
      setReport(r)
      trackEvent('tool_result', { tool: 'ssl-certificate-checker', status: r.status })
    } catch (err) {
      setReport(null)
      setError(err instanceof ApiError ? err.message : 'We could not reach the checker. Check your connection and try again.')
    } finally {
      setBusy(false)
    }
  }

  let announcement = ''
  if (busy) announcement = `Checking ${asked}…`
  else if (report) announcement = `${report.host}: ${HEADLINE[report.status]}`
  const needsAttention = report !== null && report.status !== 'valid'
  return (
    <ToolShell
      tool="ssl-certificate-checker"
      title="SSL Checker: Check Any Website’s SSL Certificate"
      intro="Enter a domain to check its SSL/TLS certificate: when it expires, who issued it, its certificate chain, and whether browsers will trust it."
      cta={{
        heading: needsAttention ? 'Do not be caught out by the next expiry' : 'Get warned before it expires',
        text: 'HawkEye emails you 30, 14, 7 and 1 days before an HTTPS certificate expires, on every plan, and tells you if the site itself goes down. Add the address once and it keeps watching.',
      }}
      form={(
        <form className="card" onSubmit={onSubmit} noValidate aria-labelledby="ssl-form-h">
          <h2 id="ssl-form-h">Check an SSL certificate</h2>
          <Field
            label="Domain name"
            type="text"
            inputMode="url"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="example.com"
            value={host}
            onChange={(e) => setHost(e.target.value)}
            hint="A public website, for example example.com. We connect on the standard HTTPS port (443)."
          />
          <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Checking…' : 'Check certificate'}</button>
        </form>
      )}
      result={(
        <ToolResult busy={busy} announcement={announcement}>
          {!busy && !error && !report && <Sample />}
          {busy && <ToolBusy host={asked} doing="Connecting to the server…" />}
          {error && !busy && <Alert>{error}</Alert>}
          {report && !busy && <Report r={report} />}
        </ToolResult>
      )}
    >
      <section aria-labelledby="ssl-what-h">
        <h2 id="ssl-what-h">What this SSL checker tests</h2>
        <p>The checker opens a secure connection to the domain on port 443, reads the certificate the server presents, and checks it the way a browser would:</p>
        <ul className="tool-points">
          <li><CalendarDaysIcon aria-hidden="true" /><div><strong>Its dates:</strong> that it has started and hasn’t expired.</div></li>
          <li><IdentificationIcon aria-hidden="true" /><div><strong>Its name:</strong> that it was issued for the domain you typed.</div></li>
          <li><ShieldCheckIcon aria-hidden="true" /><div><strong>Its chain:</strong> that it leads to an authority browsers trust.</div></li>
        </ul>
        <p>It reads the certificate and disconnects; it does not load the website or look at its pages.</p>
        <details className="explain">
          <summary>The checker says it cannot connect or find the domain</summary>
          <p>
            Check the spelling first. We can only check public websites that answer on port 443 with a TLS certificate. A site that is down, only serves plain
            HTTP, or is on a private network cannot be checked here. If the domain was only just set up, its DNS records may not have spread yet.
          </p>
        </details>
      </section>

      <section aria-labelledby="ssl-mean-h">
        <h2 id="ssl-mean-h">What the results mean</h2>
        <ul className="tool-points tool-points-pairs">
          <li className="audit-good"><span className="audit-icon" aria-hidden="true">✔</span><div><strong>Valid:</strong> more than 30 days remain and nothing is wrong.</div></li>
          <li className="audit-warn"><span className="audit-icon" aria-hidden="true">⚠</span><div><strong>Expires soon:</strong> 30 days or fewer remain. Renew it now.</div></li>
          <li className="audit-bad"><span className="audit-icon" aria-hidden="true">✖</span><div><strong>Expired:</strong> browsers show a full-page warning to every visitor. Chrome calls it <Link to="/blog/err-cert-date-invalid">NET::ERR_CERT_DATE_INVALID</Link>.</div></li>
          <li className="audit-bad">
            <span className="audit-icon" aria-hidden="true">✖</span>
            <div>
              <strong>Has a problem:</strong> it is in date but browsers would still object. It was issued for a different name, comes from an authority they do
              not trust, is self-signed, or is not valid yet.
            </div>
          </li>
        </ul>
      </section>

      <div className="tool-pair">
        <section aria-labelledby="ssl-about-h">
          <h2 id="ssl-about-h">What is an SSL certificate?</h2>
          <p>
            An SSL certificate proves that a website is the one named in the address bar, and lets the browser and the site encrypt what they send each other. It
            is issued for one or more names by a certificate authority, and works only until its expiration date.
          </p>
          <p>The modern version of SSL is called TLS, so an SSL certificate and a TLS certificate are the same thing.</p>
          <details className="explain">
            <summary>Why do certificates expire so often now?</summary>
            <p>
              Publicly trusted certificates are being made shorter-lived. Since March 15, 2026 they can last at most 200 days, and the maximum falls to 47 days
              in 2029. Most sites renew automatically, but automatic renewal can fail silently, so watching the expiry date is still worth doing.
            </p>
          </details>
        </section>

        <section aria-labelledby="ssl-chain-h">
          <h2 id="ssl-chain-h">What is an SSL certificate chain?</h2>
          <p>Browsers don’t know your certificate, but they do know a list of trusted authorities, called roots. The chain links the two:</p>
          <ol className="chain-steps">
            <li><DocumentCheckIcon aria-hidden="true" /><div><strong>Your certificate</strong> is signed by the intermediate. Your server sends it.</div></li>
            <li><LinkIcon aria-hidden="true" /><div><strong>The intermediate certificate</strong> is signed by the root. Your server has to send it too.</div></li>
            <li><BuildingLibraryIcon aria-hidden="true" /><div><strong>The root</strong> is already in the browser.</div></li>
          </ol>
          <p>
            When the intermediate is missing, some browsers find it themselves and others show a warning, so the site can work for you and fail for a visitor. To
            fix it, install the full chain file from your certificate provider, often named <span className="mono">fullchain.pem</span>.
          </p>
        </section>
      </div>

      <section aria-labelledby="ssl-manual-h">
        <h2 id="ssl-manual-h">How to check an SSL certificate yourself</h2>
        <ul className="tool-points tool-points-pairs">
          <li>
            <GlobeAltIcon aria-hidden="true" />
            <div>
              <h3>In Chrome</h3>
              <p>
                Open the site and click the icon to the left of the address, then <strong>Connection is secure</strong>, then{' '}
                <strong>Certificate is valid</strong>. You see who issued the certificate and its expiration date.
              </p>
            </div>
          </li>
          <li>
            <CommandLineIcon aria-hidden="true" />
            <div>
              <h3>On the command line</h3>
              <p>OpenSSL shows the same. Replace both names with yours:</p>
              <CodeBlock>{OPENSSL}</CodeBlock>
            </div>
          </li>
          <li>
            <CalendarDaysIcon aria-hidden="true" />
            <div>
              <h3>Does it expire soon?</h3>
              <p>For a script, ask for a yes or no. This command fails if the certificate has less than 14 days left (1209600 seconds):</p>
              <CodeBlock>{EXPIRES_SOON}</CodeBlock>
            </div>
          </li>
          <li>
            <EnvelopeIcon aria-hidden="true" />
            <div>
              <h3>On a mail server</h3>
              <p>Mail servers have certificates too, and they’re easy to forget. For one that uses port 587:</p>
              <CodeBlock>{MAIL_SERVER}</CodeBlock>
            </div>
          </li>
        </ul>
        <h3>Check all your sites with one script</h3>
        <p>Put your own names in the second line. It prints a line for each site that needs attention, and nothing when all is well.</p>
        <CodeBlock>{ALL_SITES}</CodeBlock>
        <p>
          Run it every morning with <Link to="/tools/cron-expression-explainer?cron=0%208%20*%20*%20*">cron</Link>, which emails what a job prints if the server
          can send mail. To test it, add <span className="mono">expired.badssl.com</span>, a site kept expired on purpose.
        </p>
      </section>
    </ToolShell>
  )
}
