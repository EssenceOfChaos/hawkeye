import { expiredAgo } from '../../format'
import { useState } from 'react'
import { BuildingStorefrontIcon, CalendarDaysIcon, ClockIcon, FlagIcon, ServerStackIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { api, ApiError, type DomainReport } from '../../api'
import { trackEvent } from '../../analytics'
import { Alert } from '../../components/Alert'
import { Appear } from '../../components/Appear'
import { Field } from '../../components/Field'
import { ToolBusy, ToolResult, ToolSample } from '../../components/ToolResult'
import { ToolShell } from '../../components/ToolShell'
import { registrationDates } from '../../tools/registrationDates'
import { SAMPLE_DOMAIN } from '../../tools/sampleChecks'
import { siteHost } from '../../tools/securityReport'
import { REGISTRY_STATUS } from '../../tools/registryStatus'
import { useHostParam } from '../../tools/useHostParam'
import { useToolUse } from '../../tools/useToolTracking'

const date = (iso: string) => new Date(iso).toLocaleDateString('en-US', { dateStyle: 'long', timeZone: 'UTC' }) // the same day as the website audit and the SSL checker show
const shortDate = (iso: string) => new Date(iso).toLocaleDateString('en-US', { dateStyle: 'medium', timeZone: 'UTC' })
const days = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'day' : 'days'}`

function headline(r: DomainReport): { icon: string; title: string; detail: string } {
  const d = r.days_remaining ?? 0
  switch (r.status) {
    case 'valid':
      return { icon: '✔', title: `${r.domain} is registered until ${date(r.expires_at!)}`, detail: `${days(d)} left.` }
    case 'expiring':
      return { icon: '⚠', title: d <= 0 ? `${r.domain} expires today` : `${r.domain} expires in ${days(d)}`, detail: `It expires on ${date(r.expires_at!)}. Renew it soon, or check that it is set to renew automatically.` }
    case 'expired':
      return {
        icon: '✖', title: `${r.domain} expired ${expiredAgo(d)}`,
        detail: `It expired on ${date(r.expires_at!)}. Many registries give the owner a grace period to renew; after that, a domain can be deleted and registered by anyone.`,
      }
  }
  return { icon: '?', title: `${r.domain} is registered, but its registry does not publish an expiry date`, detail: 'Your registrar’s account page will show when it expires.' }
}

/** The registration's dates in order. The last stretch is drawn up to its end only once it has passed. */
function Dates({ r, label }: { r: DomainReport; label?: string }) {
  const all = registrationDates(r)
  if (all.length === 0) return null
  return (
    <Appear as="ol" className={`date-line date-line-${r.status}`} label={label}>
      {all.map((d) => (
        <li key={d.label} className={d.label.startsWith('Expire') ? 'is-expiry' : d.label === 'Checked' ? 'is-now' : undefined}>
          <span className="date-line-label">{d.label}</span>
          <span>{shortDate(d.at)}</span>
        </li>
      ))}
    </Appear>
  )
}

function Status({ r, sample = false }: { r: DomainReport; sample?: boolean }) {
  const h = headline(r)
  const Title = sample ? 'p' : 'h2'
  return (
    <div className={`tool-status ssl-${r.status}`}>
      <span aria-hidden="true">{h.icon}</span>
      <div>
        <Title className="tool-status-title" id={sample ? undefined : 'domain-result-h'}>{h.title}</Title>
        <p>{h.detail}</p>
      </div>
    </div>
  )
}

function Details({ r }: { r: DomainReport }) {
  return (
    <dl className="tool-details">
      {r.registrar && <div><dt>Registrar</dt><dd>{r.registrar}</dd></div>}
      {r.nameservers.length > 0 && (
        <div><dt>Name servers</dt><dd className="mono">{r.nameservers.map((n) => <span key={n} className="domain-ns">{n}</span>)}</dd></div>
      )}
      {r.dnssec !== undefined && <div><dt>DNSSEC</dt><dd>{r.dnssec ? <span className="tool-pass">Signed</span> : 'Not signed'}</dd></div>}
      <div><dt>Source</dt><dd>{r.source === 'rdap' ? 'The registry, over RDAP' : 'The registry’s WHOIS server'} · {new Date(r.checked_at).toLocaleString()}</dd></div>
    </dl>
  )
}

function Sample() {
  return (
    <ToolSample caption="Sample result for a made-up domain. Yours also explains its registry status.">
      <div className="card tool-report">
        <Status r={SAMPLE_DOMAIN} sample />
        <Dates r={SAMPLE_DOMAIN} />
        <Details r={SAMPLE_DOMAIN} />
      </div>
    </ToolSample>
  )
}

function Result({ r }: { r: DomainReport }) {
  const statuses = r.registry_status.map((s) => ({ code: s, ...(REGISTRY_STATUS[s] ?? { text: '' }) }))
  return (
    <section className="card tool-report" aria-labelledby="domain-result-h">
      <Status r={r} />
      {r.host && (
        <p className="hint">
          <span className="mono">{r.host}</span> is part of <span className="mono">{r.domain}</span>, so this is {r.domain}’s registration.
        </p>
      )}
      <Dates r={r} label="Dates" />
      <Details r={r} />
      {statuses.length > 0 && (
        <>
          <h3>Registry status</h3>
          <ul className="audit-parts">
            {statuses.map((s) => (
              <li key={s.code} className={`audit-part audit-${s.tone === 'down' ? 'bad' : s.tone === 'warn' ? 'warn' : 'none'}`}>
                <span className="audit-icon" aria-hidden="true">{s.tone === 'down' ? '✖' : s.tone === 'warn' ? '⚠' : '•'}</span>
                <div>
                  <strong className="mono">{s.code}</strong>
                  {s.text && <p className={s.tone ? `tool-${s.tone === 'down' ? 'fail' : 'warn'}` : undefined}>{s.text}</p>}
                </div>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  )
}

export function DomainExpiryPage() {
  const used = useToolUse('domain-expiry-checker')
  const [host, setHost] = useState(useHostParam())
  const [busy, setBusy] = useState(false)
  const [asked, setAsked] = useState('')
  const [report, setReport] = useState<DomainReport | null>(null)
  const [error, setError] = useState<string | null>(null)

  async function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    setAsked(siteHost(host))
    setBusy(true)
    setError(null)
    try {
      const r = await api<DomainReport>('POST', '/tools/domain-check', { host })
      setReport(r)
      trackEvent('tool_result', { tool: 'domain-expiry-checker', status: r.status })
    } catch (err) {
      setReport(null)
      setError(err instanceof ApiError ? err.message : 'We could not reach the checker. Check your connection and try again.')
    } finally {
      setBusy(false)
    }
  }

  let announcement = ''
  if (busy) announcement = `Checking ${asked}…`
  else if (report) announcement = headline(report).title
  const soon = report !== null && (report.status === 'expiring' || report.status === 'expired')
  return (
    <ToolShell
      tool="domain-expiry-checker"
      title="Domain Expiry Checker and Registration Lookup"
      intro="Look up a domain’s expiration date, the registrar it is registered with and its registry status, straight from the registry (RDAP, the successor to WHOIS)."
      cta={{
        heading: soon ? 'Never lose a domain to a missed renewal' : 'Get warned before a domain expires',
        text: 'HawkEye checks your domains’ registrations every day and warns you 30, 14, 7 and 1 days before one expires. On every plan, including Free.',
      }}
      form={(
        <form className="card" onSubmit={onSubmit} noValidate aria-labelledby="domain-form-h">
          <h2 id="domain-form-h">Look up a domain’s expiration date</h2>
          <Field
            label="Domain"
            type="text"
            inputMode="url"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="example.com"
            value={host}
            onChange={(e) => setHost(e.target.value)}
            hint="A domain such as example.com. For a subdomain or a web address, we check the domain it belongs to."
          />
          <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Checking…' : 'Check domain'}</button>
        </form>
      )}
      result={(
        <ToolResult busy={busy} announcement={announcement}>
          {!busy && !error && !report && <Sample />}
          {busy && <ToolBusy host={asked} doing="Asking the registry…" />}
          {error && !busy && <Alert>{error}</Alert>}
          {report && !busy && <Result r={report} />}
        </ToolResult>
      )}
    >
      <section aria-labelledby="domain-shows-h">
        <h2 id="domain-shows-h">What a domain registration lookup shows</h2>
        <ul className="tool-points">
          <li><CalendarDaysIcon aria-hidden="true" /><div><strong>Expiration date:</strong> when the registration ends unless it is renewed.</div></li>
          <li><BuildingStorefrontIcon aria-hidden="true" /><div><strong>Registrar:</strong> the company the domain is registered with, and where its owner renews it.</div></li>
          <li><ClockIcon aria-hidden="true" /><div><strong>Registered and last changed:</strong> when the domain was first registered, and when its registration last changed.</div></li>
          <li><ServerStackIcon aria-hidden="true" /><div><strong>Name servers:</strong> who answers for the domain’s DNS.</div></li>
          <li><FlagIcon aria-hidden="true" /><div><strong>Registry status:</strong> codes such as <span className="mono">client transfer prohibited</span>, which stops the domain being moved to another registrar.</div></li>
        </ul>
        <p>Not every registry publishes all of these, so some can be missing.</p>
      </section>

      <section aria-labelledby="domain-help-h">
        <h2 id="domain-help-h">What happens when a domain expires?</h2>
        <ol className="tool-steps tool-steps-four">
          <li><strong>It expires.</strong> Your website and email can stop working at once, when the registrar points the domain at a parking page instead of your servers.</li>
          <li><strong>Grace period.</strong> Most registrars let the owner renew at the usual price, for up to 45 days for most endings. The registrar sets how long.</li>
          <li><strong>Redemption period.</strong> Often, the domain can still be restored after that, for a fee.</li>
          <li><strong>It is deleted.</strong> Anyone can register it.</li>
        </ol>
        <p>
          At most registrars, renewing early costs nothing extra: the new year is added to the current expiry date. Turning on automatic renewal and keeping the payment card at your
          registrar up to date prevents most accidental expiries.
        </p>
        <details className="explain">
          <summary>Can I look up who owns a domain?</summary>
          <p>
            Not here: this shows the registrar, not the owner. Most registries hide contact details for privacy, and this checker never shows them even where they are published. To contact the owner of a
            domain, use the registrar’s contact form, which is usually linked from the registrar’s own WHOIS page.
          </p>
        </details>
        <details className="explain">
          <summary>How does this check work?</summary>
          <p>
            We ask the registry that runs the domain’s ending (found through the Internet Assigned Numbers Authority) over RDAP, the modern replacement for WHOIS,
            and use WHOIS for the expiry date where a registry offers nothing else. Some registries, such as the one for .de, do not publish expiry dates at all.
            We do not save a record of the domains people check, answers are reused for up to 10 minutes, and we keep our requests to each registry low.
          </p>
        </details>
        <p>
          Looking for a domain’s DNS records instead? Try the <Link to="/tools/dns-lookup">DNS Lookup</Link>. Checking a certificate? Use the{' '}
          <Link to="/tools/ssl-certificate-checker">SSL Certificate Checker</Link>.
        </p>
      </section>
    </ToolShell>
  )
}
