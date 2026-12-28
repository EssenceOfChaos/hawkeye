/** A kind of TXT record: how to recognize it, its label, and one sentence on what it is for. */
type Rule = { is: (value: string, host: string) => boolean; label: string; text: string }

/** The record starts with this version, and the version ends there: v=DMARC10 isn't v=DMARC1. These records allow spaces around the =; SPF doesn't. */
const version = (name: string) => (value: string) => new RegExp(`^v\\s*=\\s*${name}(?=[\\s;]|$)`, 'i').test(value)
const isDmarc = version('DMARC1')
const startsWith = (prefix: string) => (value: string) => value.toLowerCase().startsWith(prefix)
const proves = (company: string) => `Proves to ${company} that you own the domain.`

/** The first rule that matches decides, so the general ones come last. */
const RULES: Rule[] = [
  { is: (value) => /^v=spf1(?=\s|$)/i.test(value), label: 'SPF', text: 'Lists the servers that may send email for the domain.' },
  { is: isDmarc, label: 'DMARC', text: 'Says what to do with email that fails the SPF and DKIM checks.' },
  // Many DKIM records leave the version out, so the name they are at decides too.
  {
    is: (value, host) => version('DKIM1')(value) || (/(^|\.)_domainkey(\.|$)/i.test(host) && /(^|;)\s*p\s*=/i.test(value)),
    label: 'DKIM',
    text: 'The public key that checks the signature on the domain’s email.',
  },
  { is: version('STSv1'), label: 'MTA-STS', text: 'Says the domain has a policy for receiving email over encrypted connections.' },
  { is: version('TLSRPTv1'), label: 'TLS reporting', text: 'Says where to send reports about encrypted email delivery.' },
  { is: version('BIMI1'), label: 'BIMI', text: 'Points to the logo that some inboxes show beside the domain’s email.' },
  { is: startsWith('google-site-verification='), label: 'Google verification', text: proves('Google') },
  { is: startsWith('ms='), label: 'Microsoft verification', text: proves('Microsoft') },
  { is: startsWith('apple-domain-verification='), label: 'Apple verification', text: proves('Apple') },
  { is: startsWith('facebook-domain-verification='), label: 'Meta verification', text: proves('Meta') },
  { is: startsWith('atlassian-domain-verification='), label: 'Atlassian verification', text: proves('Atlassian') },
  // The name before = or : ends in verification or verify, or has a code after it, as in shopify-verification-code and acme-domain-verification-4az7qn.
  { is: (value) => /^([\w.-]*verification|([\w.-]*[-_.])?verify)([-_.][\w.-]*)?\s*[=:]/i.test(value), label: 'Domain verification', text: proves('a service') },
]

/** What a TXT record at this name is for. */
export function txtPurpose(value: string, host: string): { label: string; text: string } {
  const v = value.trim()
  const rule = RULES.find((r) => r.is(v, host))
  return rule ? { label: rule.label, text: rule.text } : { label: 'Other', text: 'Free text in a format we don’t recognize.' }
}

/** A DMARC record whose version isn't written DMARC1 in capitals, which mail servers skip (RFC 7489; internal/emailcheck judges it the same way). */
export const dmarcIgnored = (value: string) => isDmarc(value.trim()) && !/^v\s*=\s*DMARC1/.test(value.trim().replace(/^V/, 'v'))
