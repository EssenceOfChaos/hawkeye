import { describe, expect, it } from 'vitest'
import { readCname } from './cnameReport'
import { dnsReport } from './dnsReportFixture'

describe('readCname', () => {
  it.each([
    ['www.example.com', { CNAME: ['x.example.net'], A: ['203.0.113.7'] }, 'address'],
    ['www.example.com', { CNAME: ['x.example.net'], AAAA: ['2001:db8::1'] }, 'address'],
    ['www.example.com', { CNAME: ['x.example.net'] }, 'nowhere'],
    ['www.example.com', { CNAME: ['x.example.net'], A: 'failed' }, 'unknown'],
    ['www.example.com', { CNAME: ['x.example.net'], AAAA: 'failed' }, 'unknown'],
    ['selector1._domainkey.example.com', { CNAME: ['s1.example.net'] }, 'not-a-website'],
    ['_abc.example.com', { CNAME: ['_x.acm-validations.aws'] }, 'not-a-website'],
  ] as const)('%s with %j leads to: %s', (host, records, leads) => {
    expect(readCname(dnsReport(host, records))).toMatchObject({ kind: 'alias', ttl: 300, leads })
  })

  it('lists the target and every address', () => {
    expect(readCname(dnsReport('www.example.com', { CNAME: ['x.example.net'], A: ['203.0.113.7'], AAAA: ['2001:db8::1'] }))).toEqual({
      kind: 'alias', target: 'x.example.net', ttl: 300, leads: 'address', addresses: ['203.0.113.7', '2001:db8::1'],
    })
  })

  it('tells a main domain from another name without a CNAME', () => {
    expect(readCname(dnsReport('example.com', { SOA: ['ns1 h 1 2 3 4 5'], A: ['203.0.113.7'] }))).toEqual({ kind: 'none', mainDomain: true, addresses: ['203.0.113.7'], addressesUnknown: false })
    expect(readCname(dnsReport('app.example.com', { A: ['203.0.113.7'] }))).toMatchObject({ kind: 'none', mainDomain: false })
  })

  it('never says there is no CNAME when nobody answered', () => {
    expect(readCname(dnsReport('www.example.com', { CNAME: 'failed', A: ['203.0.113.7'] }))).toEqual({ kind: 'failed' })
  })
})

it('doesn’t know the addresses of a name without a CNAME when a resolver didn’t answer for them', () => {
  expect(readCname(dnsReport('example.com', { A: 'failed' }))).toMatchObject({ kind: 'none', addresses: [], addressesUnknown: true })
  expect(readCname(dnsReport('example.com', { A: ['203.0.113.7'], AAAA: 'failed' }))).toMatchObject({ addresses: ['203.0.113.7'], addressesUnknown: false })
  expect(readCname(dnsReport('example.com'))).toMatchObject({ addresses: [], addressesUnknown: false })
})
