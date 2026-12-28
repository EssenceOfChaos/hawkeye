# Plan: CNAME and TXT record lookup pages

Status: **built** (2026-12-27). Build plan: `docs/superpowers/plans/2026-12-27-dns-record-pages.md`.

## Why

People search for "cname lookup" and "txt record lookup" by name, and the results are pages about that one record. Our DNS Lookup shows both records among
six others, without saying what a given one means. Each new page answers a question the general tool doesn't: where does this alias lead, and what is this
TXT record for?

## Goals

- `/tools/cname-lookup`: where an alias points, and whether it leads to an address.
- `/tools/txt-record-lookup`: what each TXT record is for, and whether the domain has a DMARC record.
- Each page is useful by itself. A DNS Lookup with a filter, repeated per record type, would be the near-identical pages search engines treat as spam.

## Non-goals

- MX, SPF, DMARC and DKIM pages. They are much harder to rank for; see how these two do first.
- Judging whether an SPF or DMARC policy is good. The security report does that, and the TXT page links to it.
- Following a chain of aliases step by step.
- Any new endpoint, limit or database change.

## Approaches

1. **Two pages on the existing `POST /tools/dns-lookup` (chosen).** It already returns every record both pages need, with its limits in place.
2. **One page with a tab per record type.** Less to build, but one page can't answer each search in its own title and headings.
3. **New endpoints that ask for one record type.** Fewer DNS queries, but more server code and alert rules for the same answers.

## Design

### CNAME

```
www.example.com is an alias of shops.example.net
✔ The alias leads to an address: 203.0.113.7
```

| What the lookup found | What the page says |
|---|---|
| A CNAME, and an A or AAAA record | the alias, and that it leads to an address, listing the addresses |
| A CNAME, no A or AAAA, and both were answered | a warning: the alias leads to no address, so a website there won't open; the service it pointed to may have been removed |
| The same, for a name with a part starting with `_` | the alias, with no warning: names such as `selector1._domainkey` and certificate checks aren't websites and normally have no address |
| A CNAME, but A or AAAA wasn't answered | the alias, and that we couldn't check where it leads |
| No CNAME, and the name has its own SOA record | no CNAME, which is normal for a main domain, and a button to check `www.` |
| No CNAME otherwise | no CNAME, and the name's own addresses if it has any |
| The CNAME query wasn't answered | try again in a moment; never "no CNAME" |

The help text explains CNAME flattening: Cloudflare's proxy and similar services answer with addresses instead of the CNAME, so a record set in the
dashboard may not show in any lookup.

### TXT

Each record gets a label and one sentence on what it is for, from its own text:

| Starts with or contains | Label |
|---|---|
| `v=spf1` | SPF |
| `v=DMARC1` | DMARC |
| `v=DKIM1`, or any `p=` record at a `._domainkey.` name | DKIM |
| `v=STSv1`, `v=TLSRPTv1` | MTA-STS, TLS reporting |
| `v=BIMI1` | BIMI |
| `google-site-verification=`, `MS=`, `apple-domain-verification=`, `facebook-domain-verification=`, `atlassian-domain-verification=` | Google, Microsoft, Apple, Meta or Atlassian verification |
| another name ending in `verification` or `-verify` before `=` or `:`, or with a code after that word (`shopify-verification-code=`) | Domain verification |
| anything else | Other |

- A DMARC record whose version isn't in capitals (`v=dmarc1`) gets a warning: mail servers ignore it.
- When a name has more records than the lookup returns (50), the page says that an SPF record may be among the ones not shown.
- Two or more SPF records at one name get a warning: receivers treat that as an error, so SPF stops working.
- **Check DMARC** looks up `_dmarc.` in front of the name just checked. It is hidden for names that already have a part starting with `_`. When that name
  doesn't exist, or has TXT records but none is DMARC, the page says there is no DMARC record at that name. For a subdomain it adds that the main domain's
  policy may still apply. It never shows this as an error.
- A record longer than 1,024 characters is cut by the server and ends in `…`; the page says so.

### Shared

- The form, the request, its errors and analytics move out of `DnsLookupPage` into a hook and a form component that all three pages use.
- Nothing is looked up until the visitor presses a button. `?host=` only fills the field, as on the other tools.
- **Calls to action.** DNS monitors watch A, AAAA, MX, NS and TXT records but not CNAME (`internal/checks/dns.go` says why). The TXT page offers an alert
  when a TXT record changes. The CNAME page offers to watch the address the name leads to, and never says HawkEye monitors CNAME records.
- Analytics gets the tool's name and whether something was found, never the name looked up.
- The CNAME and TXT sections on the DNS Lookup page become a sentence and a link each. The MX section stays.
- **Copy that changes:** the tools list, search titles, share images, `llms.txt`, README and `docs/architecture.md`; the Caddy route and smoke checks.
  Pricing, the home page, legal pages, emails and alert rules don't apply: same endpoint, same data, no plan limit.

## Left to the builder of this

Exact spacing, using the existing `.tool-report`, `.tool-status` and `.tool-table` styles.
