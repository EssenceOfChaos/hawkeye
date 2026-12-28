/** A kind of TXT record: how to recognize it, its label, and one sentence on what it is for. */
type Rule = { is: (value: string, host: string) => boolean; label: string; text: string }

/** The record starts with this version tag, and the tag ends there: v=spf10 isn't v=spf1. */
const version = (tag: string) => (value: string) => new RegExp(`^${tag}(?=[\\s;]|$)`, 'i').test(value)
const startsWith = (prefix: string) => (value: string) => value.toLowerCase().startsWith(prefix)
const proves = (company: string) => `Proves to ${company} that you own the domain.`

/** The first rule that matches decides, so the general ones come last. */
const RULES: Rule[] = [
  { is: version('v=spf1'), label: 'SPF', text: 'Lists the servers that may send email for the domain.' },
  { is: version('v=DMARC1'), label: 'DMARC', text: 'Says what to do with email that fails the SPF and DKIM checks.' },
  // Many DKIM records leave the version out, so the name they are at decides too.
  {
    is: (value, host) => version('v=DKIM1')(value) || (/(^|\.)_domainkey(\.|$)/i.test(host) && /(^|;)\s*p\s*=/i.test(value)),
    label: 'DKIM',
    text: 'The public key that checks the signature on the domain’s email.',
  },
  { is: version('v=STSv1'), label: 'MTA-STS', text: 'Says the domain has a policy for receiving email over encrypted connections.' },
  { is: version('v=TLSRPTv1'), label: 'TLS reporting', text: 'Says where to send reports about encrypted email delivery.' },
  { is: version('v=BIMI1'), label: 'BIMI', text: 'Points to the logo that some inboxes show beside the domain’s email.' },
  { is: startsWith('google-site-verification='), label: 'Google verification', text: proves('Google') },
  { is: startsWith('ms='), label: 'Microsoft verification', text: proves('Microsoft') },
  { is: startsWith('apple-domain-verification='), label: 'Apple verification', text: proves('Apple') },
  { is: startsWith('facebook-domain-verification='), label: 'Meta verification', text: proves('Meta') },
  { is: startsWith('atlassian-domain-verification='), label: 'Atlassian verification', text: proves('Atlassian') },
  { is: (value) => /^[\w.-]*verif[\w.-]*\s*[=:]/i.test(value), label: 'Domain verification', text: proves('a service') },
]

/** What a TXT record at this name is for. */
export function txtPurpose(value: string, host: string): { label: string; text: string } {
  const v = value.trim()
  const rule = RULES.find((r) => r.is(v, host))
  return rule ? { label: rule.label, text: rule.text } : { label: 'Other', text: 'Free text in a format we don’t recognize.' }
}
