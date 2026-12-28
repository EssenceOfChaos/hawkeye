import type { DnsReport } from '../api'
import { section } from './useDnsLookup'

/** What a DNS report says about a name's CNAME record (docs/plan-dns-record-pages.md). */
export type CnameReport =
  | {
      kind: 'alias'
      target: string
      ttl: number
      /** not-a-website: no address, as is normal for names such as selector1._domainkey. unknown: a resolver didn't answer for the addresses. */
      leads: 'address' | 'nowhere' | 'not-a-website' | 'unknown'
      addresses: string[]
    }
  /**
   * mainDomain: the name has its own SOA record, so it is the top of a zone (example.com, not app.example.com). addressesUnknown: none was found, but a
   * resolver didn't answer, so there may be one.
   */
  | { kind: 'none'; mainDomain: boolean; addresses: string[]; addressesUnknown: boolean }
  /** No resolver answered for the CNAME, so there may be one. */
  | { kind: 'failed' }

/** A part of the name starts with _, as in _dmarc or selector1._domainkey: it holds settings for a service and isn't a website. */
export const hasServiceLabel = (host: string) => host.split('.').some((label) => label.startsWith('_'))

export function readCname(r: DnsReport): CnameReport {
  const cname = section(r, 'CNAME')
  if (!cname || cname.failed) return { kind: 'failed' }
  const addressSections = [section(r, 'A'), section(r, 'AAAA')]
  const addresses = addressSections.flatMap((s) => s?.records.map((rec) => rec.value) ?? [])
  const unanswered = addressSections.some((s) => !s || s.failed)
  const alias = cname.records[0]
  if (!alias) {
    return { kind: 'none', mainDomain: (section(r, 'SOA')?.records.length ?? 0) > 0, addresses, addressesUnknown: addresses.length === 0 && unanswered }
  }
  const leads = addresses.length > 0
    ? 'address'
    : hasServiceLabel(r.host)
      ? 'not-a-website'
      : unanswered ? 'unknown' : 'nowhere'
  return { kind: 'alias', target: alias.value, ttl: alias.ttl, leads, addresses }
}
