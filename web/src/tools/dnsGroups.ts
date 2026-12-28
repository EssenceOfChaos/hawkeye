import type { DnsReport } from '../api'

/** The record types the lookup returns, grouped by what people look them up for. */
export const DNS_GROUPS = [
  {
    key: 'website', name: 'Website', types: [
      { type: 'A', text: 'The IPv4 address the name points to: where browsers connect.' },
      { type: 'AAAA', text: 'The IPv6 address the name points to.' },
      { type: 'CNAME', text: 'An alias: this name takes its records from another name.' },
    ],
  },
  { key: 'email', name: 'Email', types: [{ type: 'MX', text: 'The servers that receive email for the domain, lowest number tried first.' }] },
  {
    key: 'text', name: 'Text and certificates', types: [
      { type: 'TXT', text: 'Free text, used for email security (SPF, DKIM, DMARC) and to prove you own the domain.' },
      { type: 'CAA', text: 'Which certificate authorities may issue SSL certificates for the domain.' },
    ],
  },
  {
    key: 'servers', name: 'Name servers', types: [
      { type: 'NS', text: 'The name servers that hold the domain’s records.' },
      { type: 'SOA', text: 'The zone’s primary name server, its contact, and its serial number and timers.' },
    ],
  },
] as const

/** The records a lookup found, by group. Groups without any are left out, and a type that belongs to none comes last, under Other. */
export function groupRecords(r: DnsReport): { key: string; name: string; sections: DnsReport['sections'] }[] {
  const found = r.sections.filter((s) => s.records.length > 0)
  const known = new Set<string>(DNS_GROUPS.flatMap((g) => g.types.map((t) => t.type)))
  return [
    ...DNS_GROUPS.map((g) => ({ key: g.key as string, name: g.name as string, sections: found.filter((s) => g.types.some((t) => t.type === s.type)) })),
    { key: 'other', name: 'Other', sections: found.filter((s) => !known.has(s.type)) },
  ].filter((g) => g.sections.length > 0)
}
