import type { DnsReport } from '../api'

/** Test data: a DNS report with these values (TTL 300) by record type, or 'failed' for a type no resolver answered. Other types are empty. */
export function dnsReport(host: string, records: Record<string, readonly string[] | 'failed'> = {}): DnsReport {
  return {
    host,
    checked_at: '2026-12-27T12:00:00Z',
    resolvers: ['Cloudflare (1.1.1.1)'],
    dnssec: false,
    sections: ['A', 'AAAA', 'CNAME', 'MX', 'NS', 'TXT', 'SOA', 'CAA'].map((type) => {
      const values = records[type] ?? []
      return values === 'failed' ? { type, records: [], failed: true } : { type, records: values.map((value) => ({ value, ttl: 300 })) }
    }),
  }
}
