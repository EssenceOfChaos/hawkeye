import { expect, it } from 'vitest'
import { dmarcIgnored, txtPurpose } from './txtRecords'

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
  ['v = DMARC1; p=none', '_dmarc.example.com', 'DMARC'],
  ['v = DKIM1; p=MIGf', 'example.com', 'DKIM'],
  ['v = spf1 -all', 'example.com', 'Other'], // SPF allows no spaces there
  ['anthropic-domain-verification-4az7qn=abc', 'example.com', 'Domain verification'],
  ['shopify-verification-code=abc', 'example.com', 'Domain verification'],
  ['webexdomainverification.8YX=abc', 'example.com', 'Domain verification'],
  ['yandex-verification: abc', 'example.com', 'Domain verification'],
  ['tool-verify=abc', 'example.com', 'Domain verification'],
  ['not-verified: x', 'example.com', 'Other'],
  ['verifier=x', 'example.com', 'Other'],
  ['hello world', 'example.com', 'Other'],
])('%s at %s is %s', (value, host, label) => {
  expect(txtPurpose(value, host).label).toBe(label)
  expect(txtPurpose(value, host).text).not.toBe('')
})

it.each([
  ['v=DMARC1; p=none', false],
  ['V = DMARC1 ;p=none', false],
  ['v=dmarc1; p=none', true],
  ['v=Dmarc1', true],
  ['v=spf1 -all', false],
])('mail servers ignore %s: %s', (value, ignored) => {
  expect(dmarcIgnored(value)).toBe(ignored)
})
