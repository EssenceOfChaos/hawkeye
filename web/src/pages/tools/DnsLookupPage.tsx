import { DocumentTextIcon, EnvelopeIcon, GlobeAltIcon, QuestionMarkCircleIcon, ServerStackIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import type { DnsReport } from '../../api'
import { Appear } from '../../components/Appear'
import { DnsLookupForm, DnsLookupResult } from '../../components/DnsLookupForm'
import { ToolSample } from '../../components/ToolResult'
import { ToolShell } from '../../components/ToolShell'
import { DNS_GROUPS, groupRecords } from '../../tools/dnsGroups'
import { ttlText } from '../../tools/dnsTtl'
import { SAMPLE_DNS } from '../../tools/sampleChecks'
import { useDnsLookup } from '../../tools/useDnsLookup'

const ICONS: Record<string, typeof GlobeAltIcon> = { website: GlobeAltIcon, email: EnvelopeIcon, text: DocumentTextIcon, servers: ServerStackIcon }

const titleOf = (r: DnsReport) => `DNS records for ${r.host}`

/** Who answered and when, and the records by what they are for. */
function Records({ r }: { r: DnsReport }) {
  const groups = groupRecords(r)
  return (
    <>
      <p className="hint">
        Answered by {r.resolvers.join(' and ')} · {r.dnssec ? <span className="tool-pass">DNSSEC signed and validated</span> : 'Not validated with DNSSEC'} ·{' '}
        {new Date(r.checked_at).toLocaleString()}
      </p>
      {groups.length === 0 ? (
        <p>The domain exists, but it has none of these record types.</p>
      ) : (
        <table className="tool-table dns-table">
          <thead>
            <tr><th scope="col">Type</th><th scope="col">Value</th><th scope="col" className="num">TTL</th></tr>
          </thead>
          {groups.map((g) => {
            const Icon = ICONS[g.key] ?? QuestionMarkCircleIcon
            return (
              <Appear as="tbody" key={g.key}>
                <tr className="dns-group"><th scope="rowgroup" colSpan={3}><Icon aria-hidden="true" />{g.name}</th></tr>
                {g.sections.flatMap((s) => [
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
              </Appear>
            )
          })}
        </table>
      )}
    </>
  )
}

const Sample = () => (
  <ToolSample caption="Sample result for a made-up domain.">
    <div className="card tool-report">
      <p className="tool-sample-title">{titleOf(SAMPLE_DNS)}</p>
      <Records r={SAMPLE_DNS} />
    </div>
  </ToolSample>
)

function Result({ r }: { r: DnsReport }) {
  const empty = r.sections.filter((s) => s.records.length === 0 && !s.failed).map((s) => s.type)
  const failed = r.sections.filter((s) => s.failed).map((s) => s.type)
  const alias = r.sections.find((s) => s.type === 'CNAME')?.records[0]?.value
  return (
    <section className="card tool-report" aria-labelledby="dns-result-h">
      <h2 id="dns-result-h">{titleOf(r)}</h2>
      {alias && (
        <p>
          <strong>{r.host}</strong> is an alias (CNAME) of <span className="mono">{alias}</span>, so the other records shown here are the ones the alias leads to.
        </p>
      )}
      <Records r={r} />
      {empty.length > 0 && <p className="hint">No records: {empty.join(', ')}.</p>}
      {failed.length > 0 && <p className="tool-warn">The resolvers did not answer for {failed.join(', ')}. Try again in a moment.</p>}
      {r.sections.some((s) => s.records.some((rec) => rec.private)) && (
        <p className="hint">
          A private address (such as 10.0.0.5) is published here, but only devices inside that network can reach it. From the internet, that name leads nowhere.
        </p>
      )}
    </section>
  )
}

export function DnsLookupPage() {
  const lookup = useDnsLookup('dns-lookup', (r) => r.sections.some((x) => x.records.length > 0))
  return (
    <ToolShell
      tool="dns-lookup"
      title="DNS Lookup: Check Any Domain’s DNS Records"
      intro="Look up the DNS records of any domain: A, AAAA, CNAME, MX, NS, TXT, SOA and CAA, with their TTLs, as a public resolver sees them."
      cta={{
        heading: 'Get an alert when a record changes',
        text: 'HawkEye watches your DNS records and alerts you when one changes or disappears, with the record before and after. On every plan, including Free.',
      }}
      form={<DnsLookupForm lookup={lookup} id="dns-form-h" heading="Look up DNS records" button="Look up records" hint="A domain or subdomain, for example example.com or _dmarc.example.com." />}
      result={(
        <DnsLookupResult lookup={lookup} sample={<Sample />} outcome={titleOf}>
          {(r) => <Result r={r} />}
        </DnsLookupResult>
      )}
    >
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
        <ul className="tool-points tool-points-pairs">
          {DNS_GROUPS.map((g) => {
            const Icon = ICONS[g.key]
            return (
              <li key={g.key}>
                <Icon aria-hidden="true" />
                <div>
                  <h3>{g.name}</h3>
                  <dl className="dns-types">
                    {g.types.map((t) => <div key={t.type}><dt>{t.type}</dt><dd>{t.text}</dd></div>)}
                  </dl>
                </div>
              </li>
            )
          })}
        </ul>
        <p>
          To see where an alias leads, use the <Link to="/tools/cname-lookup">CNAME lookup</Link>. To see what each TXT record is for, including SPF, DKIM and
          DMARC, use the <Link to="/tools/txt-record-lookup">TXT record lookup</Link>.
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
