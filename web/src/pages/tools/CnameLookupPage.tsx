import { Link } from 'react-router'
import type { DnsReport } from '../../api'
import { DnsLookupForm } from '../../components/DnsLookupForm'
import { ToolShell } from '../../components/ToolShell'
import { readCname } from '../../tools/cnameReport'
import { ttlText } from '../../tools/dnsTtl'
import { section, useDnsLookup } from '../../tools/useDnsLookup'

function Result({ r, onCheck }: { r: DnsReport; onCheck: (www: string) => void }) {
  const c = readCname(r)
  if (c.kind === 'failed') {
    return <section className="card tool-report"><p className="tool-warn">The resolvers did not answer. Try again in a moment.</p></section>
  }
  const privateAddress = [section(r, 'A'), section(r, 'AAAA')].some((s) => s?.records.some((rec) => rec.private))
  const www = `www.${r.host}`
  return (
    <section className="card tool-report" aria-labelledby="cname-result-h">
      {c.kind === 'alias' ? (
        <>
          <h2 id="cname-result-h">{r.host} is an alias of {c.target}</h2>
          {c.leads === 'address' && <p className="tool-pass">The alias leads to an address: {c.addresses.join(', ')}</p>}
          {c.leads === 'nowhere' && (
            <p className="tool-warn">
              This alias leads to no address, so a website at this name won’t open. The service it pointed to may have been removed. If it is yours, point the
              record somewhere that works or delete it: on some services, someone else could claim the old name.
            </p>
          )}
          {c.leads === 'not-a-website' && <p>Names with a part that starts with an underscore hold settings for a service. They aren’t websites, so having no address is normal.</p>}
          {c.leads === 'unknown' && <p className="tool-warn">We could not check whether it leads to an address, because the resolvers did not answer. Try again in a moment.</p>}
          <p className="hint">Resolvers may keep this answer for up to {ttlText(c.ttl)} (its TTL).</p>
        </>
      ) : (
        <>
          <h2 id="cname-result-h">{r.host} has no CNAME record</h2>
          <p>
            {c.mainDomain && 'That is normal for a main domain, which can’t usually have one. '}
            {c.addresses.length > 0 && `It has its own address instead: ${c.addresses.join(', ')}`}
            {c.addresses.length === 0 && (c.addressesUnknown
              ? 'We could not check whether it has an address of its own, because the resolvers did not answer. Try again in a moment.'
              : 'It has no address of its own either.')}
          </p>
          {c.mainDomain && !r.host.startsWith('www.') && <p><button type="button" onClick={() => onCheck(www)}>Check {www}</button></p>}
        </>
      )}
      {privateAddress && <p className="hint">That includes a private address, which only devices inside its own network can reach.</p>}
      <p className="hint">Answered by {r.resolvers.join(' and ')} · {new Date(r.checked_at).toLocaleString()}</p>
    </section>
  )
}

export function CnameLookupPage() {
  const lookup = useDnsLookup('cname-lookup', (r) => readCname(r).kind === 'alias')
  return (
    <ToolShell
      tool="cname-lookup"
      title="CNAME Lookup: See Where a CNAME Record Points"
      intro="Look up the CNAME record of any name to see what it is an alias of, and whether the alias leads to an address."
      cta={{
        heading: 'Know when a name stops leading anywhere',
        text: 'HawkEye can watch the addresses a name leads to and alert you when they change or disappear. On every plan, including Free.',
      }}
    >
      <DnsLookupForm lookup={lookup} id="cname-form-h" heading="Look up a CNAME record" button="Look up CNAME" hint="The full name that has the alias, for example www.example.com.">
        {lookup.report && <Result r={lookup.report} onCheck={(www) => void lookup.lookUp(www, `${www} does not exist in DNS, so it has no CNAME record.`)} />}
      </DnsLookupForm>

      <section aria-labelledby="cname-what-h">
        <h2 id="cname-what-h">What is a CNAME record?</h2>
        <p>
          A CNAME record makes one name an alias of another. Whoever looks up <span className="mono">www.example.com</span> is sent on to the other name and uses
          its records. It is common for <span className="mono">www</span>, and for a shop, help center or blog hosted by another company: when that company
          changes its servers, your record doesn’t have to change.
        </p>
        <p>
          A main domain such as <span className="mono">example.com</span> can’t usually have a CNAME, because a name with a CNAME can’t hold other records, and a
          main domain always has some.
        </p>
      </section>

      <section aria-labelledby="cname-missing-h">
        <h2 id="cname-missing-h">Why doesn’t my CNAME record show?</h2>
        <ul>
          <li><strong>The name is different.</strong> The record is on the full name, such as <span className="mono">shop.example.com</span>, not on the main domain.</li>
          <li>
            <strong>Your DNS provider answers with addresses instead.</strong> Cloudflare does this for names that go through its proxy, and some providers do it for
            the main domain (called CNAME flattening). The record is in your dashboard, but no lookup can see it.
          </li>
          <li><strong>The old answer hasn’t run out.</strong> Resolvers keep an answer for as long as its TTL says, including the answer that there was no record.</li>
        </ul>
        <p>
          To see all of a name’s records, use the <Link to="/tools/dns-lookup">DNS Lookup</Link>. For email and verification records, use the{' '}
          <Link to="/tools/txt-record-lookup">TXT Record Lookup</Link>.
        </p>
      </section>
    </ToolShell>
  )
}
