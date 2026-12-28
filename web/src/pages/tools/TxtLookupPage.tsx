import { useState } from 'react'
import { Link } from 'react-router'
import type { DnsRecord, DnsReport } from '../../api'
import { Alert } from '../../components/Alert'
import { DnsLookupForm } from '../../components/DnsLookupForm'
import { ToolShell } from '../../components/ToolShell'
import { hasServiceLabel } from '../../tools/cnameReport'
import { ttlText } from '../../tools/dnsTtl'
import { dmarcIgnored, txtPurpose } from '../../tools/txtRecords'
import { type LookupError, requestDns, section, useDnsLookup } from '../../tools/useDnsLookup'

/** The lookup's limit for one value (MaxValue in internal/dnslookup). A longer one arrives cut, with … at its end. */
const MAX_VALUE = 1024
const isCut = (value: string) => value.endsWith('…') && [...value].length > MAX_VALUE

const NoAnswer = () => <p className="tool-warn">The resolvers did not answer. Try again in a moment.</p>

function Records({ host, records, more = 0 }: { host: string; records: DnsRecord[]; more?: number }) {
  return (
    <>
      <div className="table-wrap">
        <table className="tool-table dns-table txt-table">
          <thead>
            <tr><th scope="col">What it’s for</th><th scope="col">Value</th><th scope="col" className="num">TTL</th></tr>
          </thead>
          <tbody>
            {records.map((rec, i) => {
              const purpose = txtPurpose(rec.value, host)
              return (
                <tr key={i}>
                  <th scope="row">{purpose.label}<span className="txt-purpose"> {purpose.text}</span></th>
                  <td className="mono dns-value">{rec.value}</td>
                  <td className="num" title={`${rec.ttl} seconds`}>{ttlText(rec.ttl)}</td>
                </tr>
              )
            })}
            {more > 0 && <tr><td colSpan={3} className="hint">and {more} more</td></tr>}
          </tbody>
        </table>
      </div>
      {records.some((rec) => dmarcIgnored(rec.value)) && (
        <p className="tool-warn">
          Mail servers ignore this DMARC record, because its version isn’t in capitals. It must start with <span className="mono">v=DMARC1</span>.
        </p>
      )}
      {records.some((rec) => isCut(rec.value)) && <p className="hint">Long records are cut to 1,024 characters here.</p>}
    </>
  )
}

type Dmarc =
  | { state: 'idle' | 'busy' | 'none' | 'no-answer' }
  | { state: 'found'; records: DnsRecord[] }
  | { state: 'error'; message: string }

/** DMARC is at a name of its own, so seeing it takes a second lookup. The first result stays on screen. */
function DmarcCheck({ r }: { r: DnsReport }) {
  const [dmarc, setDmarc] = useState<Dmarc>({ state: 'idle' })
  const name = `_dmarc.${r.host}`
  // Only the top of a zone has an SOA record of its own. A name with a CNAME shows its target's.
  const soa = section(r, 'SOA')
  const subdomain = !soa?.failed && (soa?.records.length === 0 || (section(r, 'CNAME')?.records.length ?? 0) > 0)

  async function check() {
    setDmarc({ state: 'busy' })
    try {
      const txt = section(await requestDns(name), 'TXT')
      // A wildcard record can answer for _dmarc with something else.
      const records = txt?.records.filter((rec) => txtPurpose(rec.value, name).label === 'DMARC') ?? []
      if (!txt || txt.failed) setDmarc({ state: 'no-answer' })
      else setDmarc(records.length > 0 ? { state: 'found', records } : { state: 'none' })
    } catch (err) {
      const { code, message } = err as LookupError
      setDmarc(code === 'HOST_NOT_FOUND' ? { state: 'none' } : { state: 'error', message })
    }
  }

  return (
    <>
      <p>The domain’s DMARC record is at a name of its own, <span className="mono txt-name">{name}</span>.</p>
      <p><button type="button" disabled={dmarc.state === 'busy'} onClick={() => void check()}>{dmarc.state === 'busy' ? 'Checking…' : 'Check DMARC'}</button></p>
      {dmarc.state === 'found' && <Records host={name} records={dmarc.records} />}
      {dmarc.state === 'none' && (
        <p>No DMARC record at {name}.{subdomain && ' This looks like a subdomain, so the main domain’s DMARC policy may still apply.'}</p>
      )}
      {dmarc.state === 'no-answer' && <NoAnswer />}
      {dmarc.state === 'error' && <Alert>{dmarc.message}</Alert>}
    </>
  )
}

function Result({ r }: { r: DnsReport }) {
  const txt = section(r, 'TXT')
  const records = txt?.records ?? []
  const unanswered = !txt || txt.failed
  const spfCount = records.filter((rec) => txtPurpose(rec.value, r.host).label === 'SPF').length
  return (
    <section className="card tool-report" aria-labelledby="txt-result-h">
      <h2 id="txt-result-h">{!unanswered && records.length === 0 ? `${r.host} has no TXT records` : `TXT records for ${r.host}`}</h2>
      {unanswered && <NoAnswer />}
      {records.length > 0 && <Records host={r.host} records={records} more={txt?.more} />}
      {spfCount > 1 && (
        <p className="tool-warn">
          This name has more than one SPF record. Only one is allowed, and receiving servers treat two as an error, so join them into one.
        </p>
      )}
      {(txt?.more ?? 0) > 0 && spfCount < 2 && <p className="hint">There are too many records to show here, and {spfCount === 0 ? 'an' : 'another'} SPF record may be among the ones not shown.</p>}
      <p className="hint">Answered by {r.resolvers.join(' and ')} · {new Date(r.checked_at).toLocaleString()}</p>
      {!hasServiceLabel(r.host) && <DmarcCheck r={r} />}
    </section>
  )
}

export function TxtLookupPage() {
  const lookup = useDnsLookup('txt-record-lookup', (r) => (section(r, 'TXT')?.records.length ?? 0) > 0)
  return (
    <ToolShell
      tool="txt-record-lookup"
      title="TXT Record Lookup: Check a Domain’s DNS TXT Records"
      intro="See every TXT record at a domain and what each one is for: SPF, DKIM, DMARC, and the codes that prove who owns it."
      cta={{
        heading: 'Get an alert when a TXT record changes',
        text: 'HawkEye watches your TXT records and alerts you when one changes or disappears, with the record before and after. On every plan, including Free.',
      }}
    >
      <DnsLookupForm lookup={lookup} id="txt-form-h" heading="Look up TXT records" button="Look up TXT records" hint="A domain or subdomain, for example example.com or _dmarc.example.com.">
        {lookup.report && <Result r={lookup.report} />}
      </DnsLookupForm>

      <section aria-labelledby="txt-what-h">
        <h2 id="txt-what-h">What is a TXT record?</h2>
        <p>
          A TXT record is a piece of text stored in a domain’s DNS. People don’t see it, but other services read it. Email providers use it to check that
          messages really come from the domain, and companies such as Google and Microsoft ask you to add one to prove that you own it.
        </p>
      </section>

      <section aria-labelledby="txt-email-h">
        <h2 id="txt-email-h">Where to find SPF, DKIM and DMARC records</h2>
        <p>All three are TXT records about email, but each is at a different name:</p>
        <ul>
          <li><strong>SPF</strong> is at the domain itself: <span className="mono">example.com</span>.</li>
          <li><strong>DMARC</strong> is at <span className="mono">_dmarc.example.com</span>.</li>
          <li>
            <strong>DKIM</strong> is at <span className="mono">selector._domainkey.example.com</span>. Your email provider tells you the selector, and a domain can
            have several.
          </li>
        </ul>
        <p>
          To check whether a domain’s SPF and DMARC records protect it, run the <Link to="/tools/security-report">Website Security Report</Link>. For its other
          records, use the <Link to="/tools/dns-lookup">DNS Lookup</Link> or the <Link to="/tools/cname-lookup">CNAME Lookup</Link>.
        </p>
      </section>
    </ToolShell>
  )
}
