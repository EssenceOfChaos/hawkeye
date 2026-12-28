import { ArrowRightCircleIcon, CheckCircleIcon, ClockIcon, CloudIcon, ExclamationTriangleIcon, MagnifyingGlassIcon, QuestionMarkCircleIcon, TagIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import type { DnsReport } from '../../api'
import { Appear } from '../../components/Appear'
import { DnsLookupForm, DnsLookupResult } from '../../components/DnsLookupForm'
import { ToolSample } from '../../components/ToolResult'
import { ToolShell } from '../../components/ToolShell'
import { type CnameReport, readCname } from '../../tools/cnameReport'
import { ttlText } from '../../tools/dnsTtl'
import { SAMPLE_CNAME } from '../../tools/sampleChecks'
import { section, useDnsLookup } from '../../tools/useDnsLookup'

type Alias = Extract<CnameReport, { kind: 'alias' }>

function titleOf(r: DnsReport): string {
  const c = readCname(r)
  if (c.kind === 'alias') return `${r.host} is an alias of ${c.target}`
  return c.kind === 'none' ? `${r.host} has no CNAME record` : `We couldn’t read the CNAME record of ${r.host}`
}

const ENDS: Record<Alias['leads'], { Icon: typeof TagIcon; name: string; className?: string; text: string }> = {
  address: { Icon: CheckCircleIcon, name: '', className: 'tool-pass', text: 'The alias leads to an address.' },
  nowhere: {
    Icon: ExclamationTriangleIcon, name: 'No address', className: 'tool-warn',
    text: 'This alias leads to no address, so a website at this name won’t open. The service it pointed to may have been removed. If it is yours, point the record somewhere that works or delete it: on some services, someone else could claim the old name.',
  },
  'not-a-website': { Icon: QuestionMarkCircleIcon, name: 'No address', text: 'Names with a part that starts with an underscore hold settings for a service. They aren’t websites, so having no address is normal.' },
  unknown: {
    Icon: QuestionMarkCircleIcon, name: 'Address not checked', className: 'tool-warn',
    text: 'We could not check whether it leads to an address, because the resolvers did not answer. Try again in a moment.',
  },
}

/** From the name that was looked up, through the name it is an alias of, to its addresses. */
function Path({ host, c }: { host: string; c: Alias }) {
  const { Icon, name, className, text } = ENDS[c.leads]
  return (
    <Appear as="ol" className="chain-steps alias-path" label="Where the alias leads">
      <li><MagnifyingGlassIcon aria-hidden="true" /><div><strong className="mono">{host}</strong><p>The name you looked up.</p></div></li>
      <li>
        <ArrowRightCircleIcon aria-hidden="true" />
        <div><strong className="mono">{c.target}</strong><p>The name it is an alias of. Resolvers may keep this answer for up to {ttlText(c.ttl)} (its TTL).</p></div>
      </li>
      <li className={className}>
        <Icon aria-hidden="true" />
        <div>{c.leads === 'address' ? <strong className="mono">{c.addresses.join(', ')}</strong> : <strong>{name}</strong>}<p>{text}</p></div>
      </li>
    </Appear>
  )
}

function Sample() {
  const c = readCname(SAMPLE_CNAME)
  return (
    <ToolSample caption="Sample result for a made-up name.">
      <div className="card tool-report">
        <p className="tool-sample-title">{titleOf(SAMPLE_CNAME)}</p>
        {c.kind === 'alias' && <Path host={SAMPLE_CNAME.host} c={c} />}
      </div>
    </ToolSample>
  )
}

function Result({ r, onCheck }: { r: DnsReport; onCheck: (www: string) => void }) {
  const c = readCname(r)
  if (c.kind === 'failed') {
    return <section className="card tool-report"><p className="tool-warn">The resolvers did not answer. Try again in a moment.</p></section>
  }
  const privateAddress = [section(r, 'A'), section(r, 'AAAA')].some((s) => s?.records.some((rec) => rec.private))
  const www = `www.${r.host}`
  return (
    <section className="card tool-report" aria-labelledby="cname-result-h">
      <h2 id="cname-result-h">{titleOf(r)}</h2>
      {c.kind === 'alias' ? (
        <Path host={r.host} c={c} />
      ) : (
        <>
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
      form={<DnsLookupForm lookup={lookup} id="cname-form-h" heading="Look up a CNAME record" button="Look up CNAME" hint="The full name that has the alias, for example www.example.com." />}
      result={(
        <DnsLookupResult lookup={lookup} sample={<Sample />} outcome={titleOf}>
          {(r) => <Result r={r} onCheck={(www) => void lookup.lookUp(www, `${www} does not exist in DNS, so it has no CNAME record.`)} />}
        </DnsLookupResult>
      )}
    >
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
        <ul className="tool-points">
          <li>
            <TagIcon aria-hidden="true" />
            <div>
              <strong>The name is different.</strong> The record is on the full name, such as <span className="mono">shop.example.com</span>, not on the main domain.
            </div>
          </li>
          <li>
            <CloudIcon aria-hidden="true" />
            <div>
              <strong>Your DNS provider answers with addresses instead.</strong> Cloudflare does this for names that go through its proxy, and some providers do it for
              the main domain (called CNAME flattening). The record is in your dashboard, but no lookup can see it.
            </div>
          </li>
          <li>
            <ClockIcon aria-hidden="true" />
            <div>
              <strong>The old answer hasn’t run out.</strong> Resolvers keep an answer for as long as its TTL says, including the answer that there was no record.
            </div>
          </li>
        </ul>
        <p>
          To see all of a name’s records, use the <Link to="/tools/dns-lookup">DNS Lookup</Link>. For email and verification records, use the{' '}
          <Link to="/tools/txt-record-lookup">TXT Record Lookup</Link>.
        </p>
      </section>
    </ToolShell>
  )
}
