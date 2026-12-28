import { describe, expect, it } from 'vitest'
import { DNS_GROUPS, groupRecords } from './dnsGroups'
import { dnsReport } from './dnsReportFixture'

describe('groupRecords', () => {
  it('sorts the records found by what they are for, and leaves out empty groups', () => {
    const r = dnsReport('example.com', { NS: ['ns1.example.net'], A: ['203.0.113.7'], CAA: ['0 issue "ca.example"'], TXT: 'failed' })
    expect(groupRecords(r).map((g) => [g.name, g.sections.map((s) => s.type)])).toEqual([['Website', ['A']], ['Text and certificates', ['CAA']], ['Name servers', ['NS']]])
  })

  it('has a group for every type the lookup returns', () => {
    expect(DNS_GROUPS.flatMap((g) => g.types.map((t) => t.type)).sort()).toEqual(dnsReport('example.com').sections.map((s) => s.type).sort())
  })

  it('still shows a type it does not know', () => {
    const r = dnsReport('example.com')
    r.sections.push({ type: 'HTTPS', records: [{ value: '1 . alpn=h2', ttl: 300 }] })
    expect(groupRecords(r).map((g) => g.name)).toEqual(['Other'])
  })
})
