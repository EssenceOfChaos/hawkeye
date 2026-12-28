# Plan: free security report

Status: **built** (2026-12-18), not in production yet. The 60 days of the decision rule start the day it is. Build plan (local only): `docs/superpowers/plans/2026-12-18-security-report.md`.

Step 1 of HawkEye Security: a free page that tells someone what is exposed on their live site and how to fix it, and measures whether people want
HawkEye to keep watching. Steps 2 (paid security monitoring) and later are not designed here; they depend on what this step shows.

## Why

HawkEye wants a second reason for people to come, beside uptime monitoring, and something more for current customers to pay for. Security of the
live site fits what HawkEye already does: look at a site from the outside and say when something changes. Before building monitoring, this step
finds out cheaply whether anyone wants it.

## What exists today

- **Website Audit** (`/tools/website-audit`, shipped 2026-12-16) already runs the five free checks together and gives each one line. It answers
  "is everything working?". Its security part is one line: a headers grade.
- **The checkers** (`internal/sslcheck`, `headercheck`, `domaincheck`, `dnslookup`) have SSRF protection, caches and limits. `headercheck`
  already judges cookie flags, the http to https redirect and exposed software versions.
- **Fix examples** for each header are in `web/src/tools/headerAdvice.ts`.
- **"Get notified"** (`internal/waitlist`) collects confirmed addresses for a coming feature, with counts on the staff page.
- **Missing:** nothing checks whether a domain can be spoofed in email (SPF and DMARC), and no page puts the problems in order.

## Goals

- Enter a domain and get a short, ordered list of problems in plain English, each with how to fix it.
- Useful to someone who has never heard of HawkEye and doesn't need uptime monitoring.
- A clear count of people who want security monitoring.
- Honest: it never calls a site "secure", and never counts a check that didn't run as a pass.

## Non-goals

- Paid security monitoring, security alerts, history, or a change to plans and pricing cards.
- Looking for exposed files (`.env`, `.git`), open ports, subdomains or known vulnerabilities. Those need proof that the person owns the domain.
- Scanning source code.
- Saved or shareable reports, and PDF export.
- An overall score or letter grade. The headers grade stays on its own tool; a second grade that disagreed with it would confuse people.

## What people see

`/tools/security-report`, headed "Website Security Check" (the words people search for) and called the Website Security Report elsewhere, in the same frame as the other free tools.

```
Website Security Check
Scan your live site from the outside. Get a free report of what's exposed, and how to fix it.

[ example.com                    ]  [ Check security ]

example.com: 4 things to fix

FIX FIRST
✖ Anyone can send email that looks like it's from example.com
  There is no DMARC record, so mail servers aren't told to reject fakes.     How to fix ▾

WORTH FIXING
⚠ No Content Security Policy                                                 How to fix ▾
⚠ Cookies can be sent without encryption                                     How to fix ▾
⚠ The server shows its software version                                      How to fix ▾

LOOKS GOOD (7)                                                               Show ▾

COULDN'T CHECK (1)
? Domain registration: the registry didn't answer. Try again in a moment.

┌ Get told when this changes ────────────────────────────────┐
│ Coming soon: HawkEye repeats these checks and alerts you   │
│ when one gets worse.                  [ Get notified ]     │
│ Available today: alerts for downtime, expiring             │
│ certificates and DNS changes. Create free account          │
└────────────────────────────────────────────────────────────┘
```

Since 2026-12-27 the form and the report stand side by side on wide screens. Until a check starts, the report's place holds a sample for a made-up
site, labeled as one; while the checks run it ticks them off, in a mark that means "answered", not "passed".

### Rules

- The four checks start together. Results appear once all have answered or failed, with "2 of 4 checks done" meanwhile, so the list doesn't
  reorder while someone reads it.
- If no problems are found: "No problems found in what we checked", never "secure" or "safe". With a failed check: "No problems found in the
  checks that ran."
- If every check fails for the same reason (a typo, a private address, a name that doesn't exist), show one message, as the audit does.
- Within each group the order is by urgency and effect: certificate, registration, HTTPS, redirect, DMARC, SPF, then the browser protections.
- Only the host that was typed is sent to the checks: a typed `http://` would have the header check read the site without HTTPS.
- If the site itself can't be found, show that one message, even when the domain's other checks answered.
- If the home page answers with an error (a 403 from a bot blocker, say), its headers may describe the error page and not the site, so browser
  protection goes under "Couldn't check" with that reason, and a missing http to https redirect isn't reported (the blocker answers plain http too).
- A site on a provider's domain (`name.github.io`) has no registration or email of its own: those two are listed as not checked, with the reason.
- `?host=` fills in the field but never starts a check, as on the other tools.
- "How to fix" opens in place, with the `button.disclosure` chevron. It has one or two sentences, and an example where one is safe to copy.
- A line under the results says what wasn't checked: the site's code, pages behind a sign-in, and whether anything has already been broken into.

### What is checked

| Area | Finding | Fix first | Worth fixing |
|---|---|---|---|
| Connection | Certificate | expired or not trusted | expires soon (the SSL checker's own rule), or a weak key or signature |
| Connection | HTTPS | not served over HTTPS | |
| Connection | http to https redirect | plain http serves the site, or its redirects end on an http address | |
| Browser protection | The six graded headers | | missing or weak |
| Browser protection | Cookie flags (over HTTPS only) | | sent without `Secure` |
| Browser protection | Software versions shown | | shown |
| Email spoofing | DMARC | missing or invalid | `p=none` (blocks nothing; with no `rua`, the advice is to ask for reports first), `p=quarantine` with `pct` below 100, or `sp=none` |
| Email spoofing | SPF | `+all`, or more than one record | missing, `?all`, or no `all` and no `redirect=` |
| Domain | Registration | expired | expires soon (the domain checker's own rule) |

Findings `headercheck` treats as information only (COOP, the old XSS filter header, a missing SameSite) are left out. A site that isn't served over HTTPS shows that
one problem, and not also HSTS and the redirect. DNSSEC is left out: most sites don't use it, and telling everyone to turn it on isn't useful advice.

**Email findings apply to domains that don't send email too,** because those can also be spoofed. The fix text covers both cases. For DMARC the
example is a starting record (`v=DMARC1; p=none; rua=mailto:you@example.com`), with the advice to tighten it once reports look right. For SPF there
is no ready-made record, because the right one depends on who sends the domain's mail; a copied one could block real mail. DKIM can't be checked
from outside without knowing the sender's selector, and the page says so.

## Approaches considered

| | Approach | Trade-off |
|---|---|---|
| **A (recommended)** | A new page that runs the existing checks plus one new email check, with its own ordered list | Reuses nearly everything, gives security its own page to find in search and link from ads, and gives a clean measurement. Two pages overlap a little. |
| B | Turn the Website Audit into the security report | One page fewer, but mixes "is it up?" with "is it exposed?", and muddies the measurement of who came for security. |
| C | One server endpoint that runs everything, with saved, shareable reports | Good for sharing, but stores which sites people check, which the tools promise not to do, and lets anyone publish a list of someone else's weaknesses. Much more to build before knowing if anyone wants it. |

With A, the audit stays as it is, except that its headers line also links to the security report.

## How it is built

**Server**

- `internal/emailcheck`: given a host, finds its registrable domain (`domains.Registrable`), reads the TXT records of that domain and of
  `_dmarc.<domain>`, and returns the SPF and DMARC findings. It uses `dnslookup`'s resolvers, so it connects only to the two fixed public
  resolvers and never to the visitor's host. `dnslookup` gains a TXT lookup that returns every record in full: the public tool shows at most 50 records of
  1,024 characters, and a cut-off list would report a large company's SPF record as missing.
- A lookup that fails is an error for that finding, never "missing". Only an answer with no such record counts as missing.
- `POST /api/v1/tools/email-check`, with the same `toolLimits`, `toolguard` limits and CSRF rule as the other tools.
- SPF is judged from the record itself. `include:` and `redirect=` are not followed, so a record that relies on `redirect=` is reported as set,
  not as strong.
- Waitlist feature `security_monitoring`: a migration widening the table's `CHECK`, `waitlist.Features`, and `waitlist.Links` (`/dashboard` until
  launch).

**Web**

- `pages/tools/SecurityReportPage.tsx` calls `ssl-check`, `header-check`, `domain-check` and the new `email-check`.
- `tools/securityReport.ts`: a pure function from the four answers to the ordered findings, so the table above is tested without a page.
- `NotifyMe` moves out of `ComingSoon.tsx` into its own file so the report can use it. `ToolShell` gains a way to replace its sign-up card.
- The feature is **not** added to the landing page's "Coming soon" cards: the waitlist doesn't record where a sign-up came from, so only the
  report page may feed this count. The failed-confirmation message, which sends people back to the home page, becomes neutral.

**Privacy.** The site checked is not stored, sent to analytics or logged above debug level, and is not attached to the waitlist sign-up. So at launch HawkEye can't
start watching the site for them; the launch email links to setting it up. The waitlist address is already covered by the privacy policy. The
policy's sentence about asking domain registries names only the domain expiry checker, and should say "free tools".

## Measuring it

Existing analytics events, with the tool name `security-report` and never the site: `tool_use`, `tool_result` (number of problems) and
`tool_cta_click` (which of the two offers). Confirmed sign-ups come from the waitlist count on the staff page. Analytics leaves out visitors who
opted out, so the true number of reports is somewhat higher.

**Decision rule, 60 days after launch** (the numbers are a starting guess, not based on traffic data):

| Result | Decision |
|---|---|
| At least 200 finished reports, at least 5% of them lead to a confirmed sign-up, and at least 3 of 5 paying customers asked say they'd turn it on | Design paid security monitoring |
| At least 200 finished reports, but sign-ups or customers fall short | Keep the free page; don't build monitoring |
| Fewer than 200 finished reports | Inconclusive: it's a traffic problem. Promote the page before deciding |

The last row matters. The private locations waitlist ended with nobody on it, so a page that is only published, not promoted, may tell us nothing.

## Tests

- `emailcheck`: each row of the SPF and DMARC table, several SPF records, records split into strings, a missing name, a resolver failure (not
  "missing"), a subdomain, and domains such as `example.co.uk`.
- `securityReport.ts`: each row of the table, ordering, partial failures, no HTTPS, and that a failed check never counts as good.
- Page: the single message when everything fails, `?host=` not starting a check, the sign-up form, and that no analytics event carries the site.
- API: limits and errors, as in `tools_integration_test.go`. The migration, and that the new waitlist feature can be joined.
- In a browser, on desktop and phone widths, against a few real sites we own.

## Also updated

- **Changes:** route (`App.tsx`), `seo.ts`, the `@app` regex in `deploy/Caddyfile`, the tools index, `llms.txt`, `README.md` if it lists the
  tools, `docs/api.md`, `docs/architecture.md`, `docs/security.md`, `docs/operations.md` (waitlist), the privacy policy sentence above, and the copy sync tests.
- **Doesn't apply:** pricing cards and plan limits (nothing is sold yet), alert wording. The landing page stays as it is until monitoring exists.

## Size

One pull request, in three parts that can each be reviewed alone: the email check, the report page, then the waitlist offer.

## Decisions (approved 2026-12-18)

1. **The main button.** "Get notified", marked "Coming soon", with a free account as the second offer. "Watch this site" would promise
   security monitoring that doesn't exist yet.
2. **The numbers in the decision rule** are the three above. They were set before launch, so the result can't move them.
