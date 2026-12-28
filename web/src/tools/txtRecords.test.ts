import { expect, it } from 'vitest'
import { txtPurpose } from './txtRecords'

it.each([
  ['v=spf1 include:_spf.google.com ~all', 'example.com', 'SPF'],
  ['V=SPF1 -all', 'example.com', 'SPF'],
  ['v=spf10 nonsense', 'example.com', 'Other'],
  ['v=DMARC1; p=reject', '_dmarc.example.com', 'DMARC'],
  ['v=DMARC1 ;p=none', '_dmarc.example.com', 'DMARC'],
  ['v=DKIM1; k=rsa; p=MIGf', 's1._domainkey.example.com', 'DKIM'],
  ['k=rsa; p=MIGf', 's1._domainkey.example.com', 'DKIM'],
  ['k=rsa; p=MIGf', 'example.com', 'Other'],
  ['v=STSv1; id=1', '_mta-sts.example.com', 'MTA-STS'],
  ['v=TLSRPTv1; rua=mailto:a@example.com', '_smtp._tls.example.com', 'TLS reporting'],
  ['v=BIMI1; l=https://example.com/l.svg', 'default._bimi.example.com', 'BIMI'],
  ['google-site-verification=abc', 'example.com', 'Google verification'],
  ['MS=ms12345678', 'example.com', 'Microsoft verification'],
  ['apple-domain-verification=abc', 'example.com', 'Apple verification'],
  ['facebook-domain-verification=abc', 'example.com', 'Meta verification'],
  ['atlassian-domain-verification=abc', 'example.com', 'Atlassian verification'],
  ['some-tool-verification=abc', 'example.com', 'Domain verification'],
  ['hello world', 'example.com', 'Other'],
])('%s at %s is %s', (value, host, label) => {
  expect(txtPurpose(value, host).label).toBe(label)
  expect(txtPurpose(value, host).text).not.toBe('')
})
