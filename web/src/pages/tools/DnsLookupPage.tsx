import { useState } from 'react'
import { Link } from 'react-router'
import { api, ApiError, type DnsReport } from '../../api'
import { trackEvent } from '../../analytics'
import { Alert } from '../../components/Alert'
import { Field } from '../../components/Field'
import { ToolShell } from '../../components/ToolShell'
import { ttlText } from '../../tools/dnsTtl'
import { useHostParam } from '../../tools/useHostParam'
import { useToolUse } from '../../tools/useToolTracking'

/** What each record type is for, in the order the lookup returns them. */
const TYPES: { type: string; text: string }[] = [
  { type: 'A', text: 'The IPv4 address the name points to: where browsers connect.' },
  { type: 'AAAA', text: 'The IPv6 address the name points to.' },
  { type: 'CNAME', text: 'An alias: this name takes its records from another name.' },
  { type: 'MX', text: 'The servers that receive email for the domain, lowest number tried first.' },
  { type: 'NS', text: 'The name servers that hold the domain’s records.' },
  { type: 'TXT', text: 'Free text, used for email security (SPF, DKIM, DMARC) and to prove you own the domain.' },
  { type: 'SOA', text: 'The zone’s primary name server, its contact, and its serial number and timers.' },
  { type: 'CAA', text: 'Which certificate authorities may issue SSL certificates for the domain.' },
]

function Result({ r }: { r: DnsReport }) {
  const found = r.sections.filter((s) => s.records.length > 0)
  const empty = r.sections.filter((s) => s.records.length === 0 && !s.failed).map((s) => s.type)
  const failed = r.sections.filter((s) => s.failed).map((s) => s.type)
  const alias = r.sections.find((s) => s.type === 'CNAME')?.records[0]?.value
  return (
    <section className="card tool-report" aria-labelledby="dns-result-h">
      <h2 id="dns-result-h">DNS records for {r.host}</h2>
      <p className="hint">
        Answered by {r.resolvers.join(' and ')} · {r.dnssec ? <span className="tool-pass">DNSSEC signed and validated</span> : 'Not validated with DNSSEC'} ·{' '}
        {new Date(r.checked_at).toLocaleString()}
      </p>
      {alias && (
        <p>
          <strong>{r.host}</strong> is an alias (CNAME) of <span className="mono">{alias}</span>, so the other records shown here are the ones the alias leads to.
        </p>
      )}
      {found.length === 0 ? (
        <p>The domain exists, but it has none of these record types.</p>
      ) : (
        <div className="table-wrap">
          <table className="tool-table dns-table">
            <thead>
              <tr><th scope="col">Type</th><th scope="col">Value</th><th scope="col" className="num">TTL</th></tr>
            </thead>
            <tbody>
              {found.flatMap((s) => [
                ...s.records.map((rec, i) => (
                  <tr key={`${s.type}-${i}`}>
                    <th scope="row">{s.type}</th>
                    <td className="mono dns-value">
                      {rec.value}
                      {rec.private && <span className="dns-private"> private address</span>}
                    </td>
                    <td className="num" title={`${rec.ttl} seconds`}>{ttlText(rec.ttl)}</td>
                  </tr>
                )),
                ...(s.more ? [<tr key={`${s.type}-more`}><th scope="row">{s.type}</th><td colSpan={2} className="hint">and {s.more} more</td></tr>] : []),
              ])}
            </tbody>
          </table>
        </div>
      )}
      {empty.length > 0 && <p className="hint">No records: {empty.join(', ')}.</p>}
      {failed.length > 0 && <p className="tool-warn">The resolvers did not answer for {failed.join(', ')}. Try again in a moment.</p>}
      {found.some((s) => s.records.some((rec) => rec.private)) && (
        <p className="hint">
          A private address (such as 10.0.0.5) is published here, but only devices inside that network can reach it. From the internet, that name leads nowhere.
        </p>
      )}
    </section>
  )
}

export function DnsLookupPage() {
  const used = useToolUse('dns-lookup')
  const [host, setHost] = useState(useHostParam())
  const [busy, setBusy] = useState(false)
  const [report, setReport] = useState<DnsReport | null>(null)
  const [error, setError] = useState<string | null>(null)

  async function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    setBusy(true)
    setError(null)
    try {
      const r = await api<DnsReport>('POST', '/tools/dns-lookup', { host })
      setReport(r)
      trackEvent('tool_result', { tool: 'dns-lookup', status: r.sections.some((s) => s.records.length > 0) ? 'found' : 'empty' })
    } catch (err) {
      setReport(null)
      setError(err instanceof ApiError ? err.message : 'We could not reach the lookup. Check your connection and try again.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <ToolShell
      tool="dns-lookup"
      title="DNS Lookup: Check Any Domain’s DNS Records"
      intro="Look up the DNS records of any domain: A, AAAA, CNAME, MX, NS, TXT, SOA and CAA, with their TTLs, as a public resolver sees them."
      cta={{
        heading: 'Get an alert when a record changes',
        text: 'HawkEye watches your DNS records and alerts you when one changes or disappears, with the record before and after. On every plan, including Free.',
      }}
    >
      <form className="card" onSubmit={onSubmit} noValidate aria-labelledby="dns-form-h">
        <h2 id="dns-form-h">Look up DNS records</h2>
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
          hint="A domain or subdomain, for example example.com or _dmarc.example.com."
        />
        <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Looking up…' : 'Look up records'}</button>
      </form>

      <div aria-live="polite">
        {busy && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Asking a public resolver…</p>}
        {error && <Alert>{error}</Alert>}
        {report && !busy && <Result r={report} />}
      </div>

      <section aria-labelledby="dns-what-h">
        <h2 id="dns-what-h">What is a DNS lookup?</h2>
        <p>
          A DNS lookup asks the Domain Name System, often called the domain name service, what a name points to. Your browser does one before it opens a
          website, to turn a name such as example.com into an IP address. Looking up the records yourself shows where a domain’s website and email go, and
          whether a change you made can be seen yet.
        </p>
      </section>

      <section aria-labelledby="dns-help-h">
        <h2 id="dns-help-h">DNS record types and what they mean</h2>
        <dl className="dns-types">
          {TYPES.map((t) => (
            <div key={t.type}>
              <dt>{t.type}</dt>
              <dd>{t.text}</dd>
            </div>
          ))}
        </dl>
        <h3>CNAME lookup</h3>
        <p>
          Enter the full name that has the alias, such as <span className="mono">www.example.com</span>. A CNAME is normally on a subdomain, so looking up
          the main domain won’t show the one on <span className="mono">www</span>.
        </p>
        <h3>TXT record lookup</h3>
        <p>
          Enter the domain to see its SPF record and most domain verification codes. Two email records have names of their own: DMARC is at{' '}
          <span className="mono">_dmarc.example.com</span>, and DKIM is at <span className="mono">selector._domainkey.example.com</span>, where your email
          provider tells you the selector.
        </p>
        <h3>MX record lookup</h3>
        <p>
          Enter the part of an email address after the @. Mail goes to the server with the lowest number first, and the others are backups. If you
          just moved to a new email provider and still see the old servers, check that the change was saved, then allow time for the old record’s TTL to run out.
        </p>
      </section>

      <section aria-labelledby="dns-whois-h">
        <h2 id="dns-whois-h">DNS lookup or domain registration lookup?</h2>
        <p>
          DNS records say where a domain leads. Its registration says which company it is registered with and when it expires, which people often call a WHOIS
          lookup. To see that, use the <Link to="/tools/domain-expiry-checker">domain registration lookup</Link>.
        </p>
        <details className="explain">
          <summary>I changed a record. Why does it still show the old value?</summary>
          <p>
            Resolvers keep an answer for as long as its TTL says, so a change reaches everyone only once the old record’s TTL has run out. A record with a TTL of
            1 h can take up to an hour to change here and for your visitors. Lowering the TTL a day before a planned change makes the switch quicker. Results here
            are also reused for up to 30 seconds.
          </p>
        </details>
        <details className="explain">
          <summary>How does this lookup work?</summary>
          <p>
            We ask Cloudflare’s public resolver (1.1.1.1) over an encrypted connection, and Google Public DNS (8.8.8.8) if Cloudflare does not answer, so you see what
            anyone on the internet sees. We only read the records: we never connect to the addresses they name. We do not save a record of the domains people look up
            (a domain is only held in memory for a few minutes to limit repeat lookups).
          </p>
        </details>
        <p>
          Checking a website rather than its records? Try <Link to="/tools/is-website-down">Is My Website Down?</Link> or the{' '}
          <Link to="/tools/ssl-certificate-checker">SSL Certificate Checker</Link>.
        </p>
      </section>
    </ToolShell>
  )
}
