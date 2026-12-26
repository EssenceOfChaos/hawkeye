# Legal placeholders: what counsel must decide

> **Status (2026-12-17): counsel approved every item in this file as it stood on that date**, including each entry marked "confirm with
> counsel", the open questions in them, the personal data inventory, the Terms' business decisions and the private location agent's license.
> No change was asked for. One answer to record: **an EU or UK representative (GDPR Art. 27) is not needed until HawkEye has customers in the
> EU or UK.** New entries from here on start as "confirm with counsel" again.
>
> **When the first EU or UK customer signs up,** take these back to counsel, as the entries below say they depend on it: the EU and UK
> representative; making Google Analytics opt-in (sign-up attribution follows it automatically); consent rather than opt-out or legitimate
> interest for the weekly summary and the onboarding emails; whether the "Last used" sign-in badge needs consent; and data-processing agreements
> naming the sub-processors (Anthropic among them).
>
> **Status (2026-11-08):** counsel reviewed the Privacy Policy and Terms, as they stand with API keys, two-factor sign-in, the MCP server and
> connected apps, and gave the go-ahead for launch and the Connectors Directory submission. Record here any change counsel asked for, and which of
> the open questions below they settled. (All of them were settled on 2026-12-17: see the status above.)
>
> **Changed since that review (2026-11-20):** the Privacy Policy, the Terms and the site's copyright notices now give the legal name as **HawkEye Observer** (was "Hawkeye"), still described as a limited liability company; "HawkEye" remains the product name and the short form defined in both documents. The registered name is **HawkEye Observer LLC**; the owner chose to show it without "LLC" (the documents say "a limited liability company" instead). Approved by counsel 2026-12-17.
>
> **Changed since that review (2026-11-19):** the Privacy Policy now names the check locations (section 4.A, Vultr, and section 7): servers in
> the Netherlands and the western United States that handle a monitor's settings and credentials while checking it.
> The safeguards wording in section 7 was already there. Approved by counsel 2026-12-17.

> **Status (2026-10-14):** the **Privacy Policy** (`/privacy`) is now complete text, written from the owner's template and checked against how the system actually works; the draft banner was removed from that page. It has **not** had attorney review. The **Terms and Conditions** (`/terms`) are now complete text too (same date, same decisions), also without attorney review, and the draft banner was removed from both pages. Decisions recorded for the Privacy Policy: operated by "Hawkeye", a limited liability company (exact legal name and state of formation not stated; no mailing address by choice); contact `support@hawkeye.observer`; minimum age 18; offered to the US plus EU/UK; hosted in the United States (Vultr); Google Analytics (GA4, measurement ID G-ZNT8EMTFGY) added 2026-10-20, on by default with an opt-out ("Cookie settings" link and Global Privacy Control), because the service is marketed to US customers; must become opt-in if EU/UK customers appear, and disclosed in the Privacy Policy (sections C and E); no advertising vendor in use. Error tracking (Sentry) is optional and off unless `SENTRY_DSN` is set; the Privacy Policy discloses it (section 4.A) so it can be switched on, but the wording describes what `internal/errtrack` really sends (scrubbed message, release, component tags; no user, request or server name), so keep the two in step.
>
> **API checks (added after the first version of these pages):** the Privacy Policy and Terms now describe request settings and stored credentials (encrypted, write-only, wiped on monitor deletion, excluded from exports), the state-changing-request rules (verified email, 5-minute minimum, customer responsibility), and that response bodies are read up to 1 MB to evaluate checks but never stored. Keep them in step with `docs/security.md`.
>
> **SSL certificate expiry (added later):** the Privacy Policy now lists the stored certificate expiry date (not the certificate), and the Terms describe the warning emails (30, 14, 7, 1 days and on expiry) as a courtesy with no guarantee. Keep both in step with `checks.SSLBuckets`.
>
> **Domain expiry (added later):** the Privacy Policy now lists the stored domain names, their registry-reported expiry dates and lookup times, and says that lookups send only the domain name (and our server's address) to the public registry and IANA. The Terms describe the warnings (30, 14, 7, 1 days and on expiry) as a courtesy, and say that registries may not share or may hide expiry dates ("Expiry unavailable" is not a statement that a domain is safe). Keep both in step with `domains.Bucket` (which reuses `checks.SSLBuckets`).
>
> **Status pages on customers' own domains (added later; approved by counsel 2026-12-17):** Agency customers can serve a status page on their own subdomain. The Privacy Policy (updated 2026-11-15) now lists the domain name, its verification value and the results and times of our DNS checks, says lookups go through public DNS with only the name, and that a certificate authority (Let's Encrypt) issues a certificate for the name and publishes it in public Certificate Transparency logs. The organization's owner gets transactional emails when the domain goes live, needs attention, works again or stops being served (no unsubscribe link: they are about the account's own setup). Open question for counsel: whether the Terms should say the customer must control the domain (or have the domain owner's permission), as for monitored sites' "authorized to monitor" clause.
>
> **Weekly summary email (added later; approved by counsel 2026-12-17):** every Monday, each verified member of an organization that has monitors receives a summary of the previous week (uptime, incidents, slowest sites, certificates and domains about to expire). It is **on by default** (opt-out): it reports on the person's own service, but it is also meant to keep quiet accounts engaged, so counsel should confirm whether opt-out is acceptable for EU/UK recipients or whether it needs prior consent. Each email carries an unsubscribe link and one-click `List-Unsubscribe` headers that stop only this email; the Account page has an Email preferences switch. It is sent from `LIFECYCLE_FROM_ADDRESS` when set, otherwise the normal sender, with the same optional `LIFECYCLE_POSTAL_ADDRESS` footer. The Privacy Policy lists it under "How We Use Information". `weekly_summaries` records which week's email went to whom (kept 91 days); `users.weekly_summary_opt_out_at` records the opt-out.

> **Onboarding emails (added later; approved by counsel 2026-12-17):** accounts that verified their email but have not added a monitor receive up to three short getting-started emails (about 1, 3 and 7 days after verifying; never to anyone older than 10 days, unsubscribed, or disabled). Each carries an unsubscribe link and one-click `List-Unsubscribe` headers; unsubscribing stops only these emails. The sender is `LIFECYCLE_FROM_ADDRESS` (their own address, separate from alerts), with replies to `LIFECYCLE_REPLY_TO`. The Privacy Policy now lists them under "How We Use Information" and names helping new customers get started as a legitimate interest. Open questions for counsel: whether these count as commercial email under CAN-SPAM (then a valid postal address is required; the policy deliberately states no mailing address, and `LIFECYCLE_POSTAL_ADDRESS` is the switch if one is needed), and whether EU/UK recipients need prior consent rather than legitimate interest. The table `lifecycle_emails` records which email was sent to whom and when; it is deleted with the account.

> **Imports from UptimeRobot (added 2026-12-14; approved by counsel 2026-12-17):** at the customer's request HawkEye reads their UptimeRobot account with a read-only key the customer pastes, uses it once and does not keep it. The Privacy Policy (section 2B and the retention list, updated 2026-12-14) says what is read, that credentials being moved are held encrypted until imported or for about two days at most, and that counts of what couldn't move (reason codes and numbers only) are kept 13 months. Open question: whether the Terms should say the customer must be entitled to the account they import from.
>
> **Imports from Checkly (added 2026-12-26; not yet reviewed by counsel):** the same import, from Checkly. What differs: the key may be able to make changes, because Checkly offers read-only keys only on paid plans (HawkEye only sends read requests and doesn't keep it); HawkEye also reads the account's variables, plan and add-ons; and the counts kept for 13 months include how often checks that couldn't move ran. The Privacy Policy (section 2B) was updated the same day.

> **PDF reports and branding (added later; approved by counsel 2026-12-17):** Pro and Agency can download a monthly PDF uptime report per website, and may have last month's reports emailed to the owners of the workspace on the 1st (attached PDFs, from the normal sender; never to the owner's clients). Agency can upload a name and logo that is printed on its reports. New personal data/content: a display name and a logo image per organization (stored in the database, cleaned and re-encoded on upload, deleted when removed or with the account), and a record of which owner was sent which month's email. The Privacy Policy (sections 2A, 3 and 5) and the Terms (section 5) now describe this: reports are informational and "not a guarantee, warranty, or certification" of availability, owners decide whom to forward them to, and the customer may upload only a logo they have the right to use. Open questions for counsel: whether the "not a guarantee" wording is strong enough for a document an agency hands to its own clients (who are not our users), and whether we need an indemnity for logo content. The reports carry a small "Monitoring by HawkEye" attribution in the footer of branded reports (`internal/reportpdf`, `footer`); remove it there if white-label reports are wanted.

> **Free tools (added later; approved by counsel 2026-12-17):** the public SSL certificate checker and website status checker (`/tools`) make our servers connect to a domain a visitor types, from our server's address, and the pages are covered by the same analytics as the rest of the site (events `tool_use`, `tool_result` with the outcome only, `tool_cta_click`; the domain is never sent to analytics). The checkers do not save the domains checked: a domain is held in memory for a few minutes to enforce limits and is logged only at debug level; rate-limit counters are keyed by a hash of the visitor's IP address (purged after 24 hours). The website checker identifies itself as `HawkEye-StatusChecker/1.0` and requests only a site's home page. Confirm the Privacy Policy and Terms cover this (what visitors submit to the tools, the connections we make on their behalf, and that the tools are provided as is, without guarantee that a result is current or complete).
>
> **Security log (added 2026-11-10; approved by counsel 2026-12-17):** a new kind of personal data: the IP address and user agent of sign-ins (including failed attempts on an existing account), sign-outs, password and two-factor changes and data exports, shown to that person; and, for changes in an organization, the acting person's email, the API key or connected app used, the IP address and user agent, shown to the organization's owner. Kept 365 days (`internal/audit`, purged by the retention job). It is included in the person's data export. Open questions for counsel: whether legitimate interest (security of the service and of the customer's workspace) is the right basis, especially for showing a member's IP address to the workspace owner; and whether keeping a deleted member's email in a workspace's log for up to a year is acceptable, or should be replaced by "a former member" when the account is deleted (one SQL update in `account.Delete`, but it would need the append-only trigger to allow it).

> **Sign-up attribution (added 2026-11-12; approved by counsel 2026-12-17):** the browser remembers how a visitor first arrived (campaign tags such as `utm_source` or `?ref=producthunt`, the kind of ad clicked but not its click id, the referring site's host, the landing path, the first-visit time) in `localStorage` for up to 90 days, and sends it with the sign-up, where it is stored with the account (`signup_attributions`), included in the export and deleted with the account. It is first-party only (no vendor receives it) and follows the analytics opt-out, including Global Privacy Control; turning analytics off deletes it. The Privacy Policy describes it in 2C ("How you found us"), the cookie table (2E), the legal bases (3) and retention (5). Open question for counsel: whether legitimate interest with an opt-out is enough here, as for Google Analytics, or whether it needs the same opt-in as analytics once EU/UK customers appear (it would follow `analyticsEnabled()` automatically).

> **Secret manager (added later; mentioned to counsel and approved 2026-12-17):** production settings (payment-provider keys, the database password, the credential-encryption key, the SMTP password, backup bucket keys) are stored in Infisical (`docs/secrets.md`). It holds no customer personal data, so it is not a sub-processor of customer data in the usual sense, but it is a vendor with access to the keys that protect it; list it wherever the policy or a security questionnaire lists vendors that can affect data security.
>
> **Team invitations (added later; approved by counsel 2026-12-17):** an owner on a plan with more than one seat (Agency; Pro too since 2026-12-26) can enter a colleague's email address, and HawkEye emails that address one invitation (a link valid for 7 days, only a hash of its token is stored). The invitee need not have an account and has not agreed to anything yet: the address is stored (with the inviting account and the time) until the invitation is accepted, canceled or expires (expired rows are cleared the next time that organization invites anyone, and all of them are deleted with the organization). It is a one-off transactional message sent at an account holder's request, carries no marketing and no unsubscribe link, and is capped per recipient address (3 per hour by default). Joining shows the organization's owner the person's email address, and a member can see the other members' addresses. The Privacy Policy does not yet mention invitations; open questions for counsel: whether it should list invited-but-not-yet-registered addresses as a category, and whether the invitation email needs a way for the recipient to say "I don't know this person".
>
> **Private locations (added 2026-12-17; approved by counsel 2026-12-17):** the agent reports its version, its machine's host name and the
> kinds of check it supports, and we see the IP address it connects from (`internal/privatelocations`). The Privacy Policy (section 2B) now
> lists this, section 6 says our own checks can't reach private networks while a customer's private location reaches what they allow, and the
> acceptable use rules (Terms section 4) limit private locations to systems the customer may monitor. The agent's license is decided (entry
> below) and its Terms text is in `LegalPages.tsx`. Security notices about the agent go to organizations' owners from the staff page (the
> Terms' promise to notify affected customers); they use the owner's account email, which the Privacy Policy already covers.

> **OpenAI Ads conversions from our server (added 2026-11-20; approved by counsel 2026-12-17):** besides the OpenAI pixel in the browser, our server reports the same sign-up, checkout and first-purchase events to OpenAI's Conversions API (`internal/adconversions`), so a blocked or interrupted pixel does not lose a conversion. Each event carries the plan and price (for a checkout or purchase), the page, OpenAI's own two cookie values (`__oppref`, `__obref`) and a one-way SHA-256 hash of the account id; no email, name, phone, IP address or user agent. It obeys the same opt-out (cookie choice and Global Privacy Control), events are kept 30 days, and the data export lists them. The Privacy Policy (Section 2.C, the processor list) says so. Questions for counsel: whether a hashed account id plus OpenAI's cookies is "sharing" under CCPA/CPRA when used only to measure our own ads (we say we do not share for cross-context behavioral advertising), and what must change first if hashed emails, IP addresses or user agents are ever added (OpenAI asks for them; we do not send them).
>
> **Google Ads conversion measurement (added 2026-10-30; approved by counsel 2026-12-17):** a confirmed purchase is reported to Google Ads (plan price and a period-end timestamp, no personal data) so we can measure our own ads; ad personalization and remarketing are off, and it shares the analytics opt-out. The Privacy Policy now lists the `_gcl_au` / `_gcl_aw` cookies, Google Ads as a processor, and says we measure but do not target advertising. If remarketing or audiences are ever turned on, the "no targeted advertising / no sharing for cross-context behavioral advertising" statements (Sections 5, 8 and 9) become untrue and must change first.
>
> **Keep the policy true:** it must be updated *before* any of these change: adding analytics or non-essential cookies, enabling Sentry (`SENTRY_DSN`), adding a sub-processor, changing retention windows (`internal/retention`), changing backup retention (the policy promises up to about 60 days), or hosting outside the US.
>
> **Terms: business decisions baked in (approved by counsel 2026-12-17):** refunds (no refunds for partially used periods unless the law requires), liability cap (greater of 12 months' fees or US $100), Pennsylvania governing law with courts located in Pennsylvania (no county named, no arbitration or class-action waiver), prices $19/$59 per month or $190/$590 per year in USD (yearly paid in advance, with a 14-day money-back guarantee on a first yearly purchase: `docs/billing.md`), failed payments keep paid features during Stripe's retries and then revert to Free. Check that the Stripe prices really are in USD and that tax collection (Stripe Tax / Managed Payments) matches "taxes shown at checkout". Keep the Terms' plan list in step with the `plans` table and the pricing page.
>
> **Open items for counsel (settled 2026-12-17; counsel approved the rest as they stand):** (1) whether an EU/UK representative (GDPR Art. 27) and/or a UK representative is required, since the Service is offered to EU/UK users from the US: **not until HawkEye has EU or UK customers**; (2) which US state privacy laws apply as the business grows; (3) the exact LLC name and state to show in Section 1; (4) data-processing agreements to offer business customers (the policy says one is available on request); (5) whether Gmail-as-support-mailbox and Cloudflare Email Routing need DPAs listed.

The app's `/privacy` and `/terms` pages are the reviewed text (see the status at the top); the "PLACEHOLDER — DRAFT FOR LEGAL REVIEW" banner is off on both (`draft={false}` in `web/src/pages/LegalPages.tsx`). This file lists the facts the documents must reflect, so they stay true as the product changes.

## Personal data inventory

| Data | Why | Retention |
|---|---|---|
| Email, password hash (Argon2id), name | account | until account deletion |
| Session records (hashed token, expiry; no IP or user agent stored) | sign-in | until expiry/sign-out |
| Connected apps (OAuth): which app, organization and access the person approved, when, and when it was last used; hashed authorization codes, refresh and access tokens | connecting apps such as Claude | until disconnected (records of revoked connections kept 30 days), codes a minute, access tokens an hour, refresh tokens 30 days |
| Two-factor sign-in: the authenticator secret (encrypted), when it was turned on, the last code step used, hashed recovery codes, and for 10 minutes during sign-in a hashed challenge | account security | until turned off or account deleted; challenges 10 minutes |
| API keys: name, access, a short prefix, hashed token, created, last used and expiry dates (no IP or user agent stored) | API access | deleted 30 days after revocation or 90 days after expiry (by the worker), and at once when the person leaves the organization or deletes the account |
| Private locations (`private_locations`, `private_location_keys`): the location's name; what its agent reports each time it connects (version, the host name of its machine, the kinds of check it supports) and the IP address it connects from, and when; hashed agent keys with a prefix, created, last used and expiry dates. A change of address is also in the security log | running checks inside the customer's network; spotting an agent that moved | the latest values only, until the location is deleted (keys revoked with it); the security log entry as for the security log. Added 2026-12-17; disclosed in the Privacy Policy (section 2B); approved by counsel 2026-12-17 |
| Monitor URLs/names, check results (status, latency, error class) | the service | per plan: 7 / 90 / 365 days; incidents kept |
| Hourly totals of check results per monitor (`check_rollups`: counts and response times, no personal data) | fast uptime, status pages and reports | per plan, as above; deleted with the monitor. For monitors checked more often than once a minute the individual results go after 30 days and only these totals cover the rest of the plan's window |
| Response-time baselines per monitor (`monitor_baselines`: usual response times by hour of the day, learned from the hourly totals; no personal data) | "slower than usual" alerts | replaced every 6 hours, from at most the last 14 days; deleted with the monitor |
| Cause keys per incident (`incident_cause_keys`: the server address, network, domain, CDN or host and how the check failed, worked out from the failure snapshot; no personal data) | saying which outages share a cause, within one organization | with the incident |
| Shadow slowdowns per monitor (`slowdown_shadows`: when a monitor would have been "slower than usual", the limit and the slowest response; no personal data) | deciding whether "slower than usual" alerts are ready to release; never sent to anyone | 30 days after each ends; deleted with the monitor; all of it when shadow mode ends |
| Alert recipient emails | alerts | until removed or account deleted |
| Multi-step API checks: steps (addresses, headers, bodies, saved-value names), secrets and step credentials (encrypted), and per run each step's name, status code, time and failure reason | the service | steps and secrets until the check is changed or deleted (deleted at once with it); run results follow the plan's history retention. Added 2026-11-11; disclosed in the Privacy Policy (sections 2 and 5) |
| Status page branding: a logo image (validated and re-encoded), accent color and website address per page, shown publicly while the page is published | status pages | until removed, the page is deleted, or account deleted |
| Slack, Discord, Teams and webhook destination URLs, customers' own Telegram bot tokens, and webhook signing secrets (stored encrypted; only the host, or a Telegram chat ID, is ever displayed); for chats connected through HawkEye's own bot, the Telegram chat ID and the chat's name (or the person's @username or first name, for a private chat) | alerts | until removed or account deleted |
| Maintenance windows (name, schedule, covered monitors) | suppress alerts during planned work | until removed or account deleted |
| Status page (address, title, description, chosen monitor names; **public once published**) | customer-facing status | until unpublished/deleted or account deleted; cached under a minute |
| Billing: Stripe customer ID, subscription state | billing | until account deletion; Stripe keeps its own records (tax/accounting law) |
| Webhook event payload copies | idempotency/debugging | 90/180 days |
| Rate-limit counters (hashed keys) | abuse protection | 24 h |
| Security log (`audit_events`): action, time, IP address, user agent, request id; for organization events also the acting person's email, the API key or connected app name, and the name of what changed | account and organization security; investigating misuse | 365 days. Account events go at once with the account; organization events go with the organization, and a former member's email stays in that organization's log until the entry is a year old. Added 2026-11-10; disclosed in the Privacy Policy (sections 2C and 5); approved by counsel 2026-12-17 |
| Sign-up attribution (`signup_attributions`): campaign tags (`utm_source`, `utm_medium`, `utm_campaign` or `?ref=`), the kind of ad click (not its id), the referring host, the landing path and first-visit time; held in the browser (`localStorage`, 90 days) until sign-up | measure which ads, listings and links bring sign-ups | with the account, deleted with it; not collected while analytics is off. Added 2026-11-12; disclosed in the Privacy Policy (sections 2C, 2E, 3 and 5); approved by counsel 2026-12-17 |
| Feature waitlist sign-ups (feature, email, account id if signed in, timestamps) | tell the person once when that feature launches | unconfirmed: deleted after the 48 h link expires; confirmed: until the launch email is sent, they remove themselves, or the account is deleted. Added 2026-11-08; disclosed in the Privacy Policy (sections 2, 3 and 5); approved by counsel 2026-12-17 |
| Milestone share cards (`milestones`, `milestone_views`): which milestones an organization reached and when, and per person when a card was shown and whether they shared it on X or Telegram or closed it; nothing about what they posted | the share cards | until the organization or person is deleted |
| Contact-form messages (name, email, message, optional website, account id/plan if signed in) | support | live in the support mailbox, not the database; decide a deletion period |
| Server logs (request ids, no bodies; tokens redacted) | operations | set by your log retention |

Alert content (monitor name and address, event time, short failure description and, for outages, the failure snapshot without any response body) is also sent to customer-chosen Slack, Discord, Microsoft Teams, Telegram and webhook endpoints; those services are third parties the customer chooses, not our sub-processors.

Sub-processors to list: hosting provider, database provider, SMTP provider, Stripe, Sentry (if `SENTRY_DSN` set; events are scrubbed of emails/tokens), uptime monitor.

## Decisions for counsel

Approved by counsel 2026-12-17, as they stand.


* Controller/processor roles (customers monitor their own sites, but alert-recipient emails may belong to third parties).
* Lawful bases, DPA for business customers, international transfers, cookie notice (the app sets only a strictly necessary session cookie and CSRF cookie).
* Self-service export (`GET /api/v1/account/export`) and deletion (`POST /api/v1/account/delete`) exist; confirm they satisfy access/erasure obligations, including the shared-organization case (owners must transfer or delete first) and backups (deleted data persists in backups until they expire: state the period).
* Terms: acceptable use (monitoring only sites you are authorized to test), SLA/no-SLA, liability, refunds/disputes (handled manually today), governing law, trademark check of the "HawkEye" name and logo.
* Stripe Managed Payments / tax registration.

> **AI-drafted incident updates (added 2026-11-13; approved by counsel 2026-12-17):** a new service provider, **Anthropic** (Claude API). Only for organizations on Pro or Agency whose owner turns the feature on (off by default); each draft is requested by the owner and sends the incident's details: the monitor's name and kind, start and end, failure category and summary (which can contain text from the monitored site), HTTP status codes, check locations, and the updates already posted (text the owner's team wrote). Never the monitored address, request settings, credentials or response content. Drafts are returned to the owner, never stored or posted by HawkEye; the owner edits and posts them as any update. The Privacy Policy lists Anthropic under 4.A (and the "Last updated" date moved to 2026-11-13). Open questions for counsel: whether the statement that Anthropic does not train on this data matches the API terms we accept (commercial terms at the time of writing), whether Anthropic needs to be named as a subprocessor in a DPA for EU/UK customers, and whether the Terms should say AI drafts may be inaccurate and the customer is responsible for what they post (the app already labels each draft "Written by AI" and asks the owner to check it).

> **AI incident analysis (added 2026-11-27; approved by counsel 2026-12-17):** a second use of **Anthropic**. Only for organizations whose owner turns it on (off by default; included on every plan with a monthly allowance). When an outage of a website, API or multi-step check is confirmed, the worker sends the failure snapshot's facts: the status code, allowlisted response headers (with any Location value replaced), timings, certificate issuer and expiry, the changes since the last good check (addresses replaced) and each location's result. Never the monitor's name or address, request settings, credentials, workflow secrets or the response body excerpt. The analysis (likely cause, evidence, next step, confidence) is stored with the incident, shown in the app, the API, MCP and recovery alerts labeled "AI analysis · may be wrong", included in the account export, and deleted with the incident. The Privacy Policy's Anthropic entry in 4.A says so. Drafts of incident updates (when both features are on) are also sent the general kind of cause an analysis found, as a fixed phrase such as "a domain name (DNS) problem", never its text; the Privacy Policy's drafts sentence says so. Open questions for counsel: the same as for drafts, plus whether the Terms should say an analysis may be wrong and is not advice the customer can rely on.
>
> **Related outages in AI incident analysis (added 2026-12-05; settled):** the facts sent to Anthropic now also say when other monitors of the same organization failed within 30 minutes and share something with the outage (a server, network, domain, CDN or host, or the way they failed), as counts and fixed phrases. The server, network and domain are only said to be shared, never given, and monitor names are never sent; a CDN or host is named (such as "Cloudflare"), which is a public company, not the customer's data. It is the same customer's own monitoring data, sent for the same purpose. Decided 2026-12-05: the existing Privacy Policy (the Anthropic entry in 4.A) already covers this, so no change and no question for counsel. The same decision covers "slower than usual" alerts and their shadow mode, which only use check results HawkEye already collects.

> **Recent deploys in AI incident analysis (added 2026-12-05; settled):** the facts sent to Anthropic now also say when a deploy or maintenance window covering the monitor ended in the hour before the outage: its kind (deploy or maintenance), how many minutes before, and whether the pipeline finished it or it ran out its time. Its name and note (a commit SHA, version or pipeline URL) are never sent. It is the same customer's own monitoring data, sent for the same purpose, so the 2026-12-05 decision above applies: no change to the Privacy Policy and no question for counsel.

> **DNS changes in AI incident analysis (added 2026-12-05; settled):** the facts sent to Anthropic now also say when one of the organization's DNS monitors saw a record of the outage's domain change in the 24 hours before: the record type, how many minutes before, and whether it was open, accepted or reverted. The host name and the before and after values are never sent. Same data, same purpose: the 2026-12-05 decision applies, with no change to the Privacy Policy.

> **Monitor history in AI incident analysis (added 2026-12-05; settled):** the facts sent to Anthropic now also count the monitor's own outages in the 7 and 30 days before, and give the categories (from a fixed list) of up to 3 earlier analyses. HawkEye already holds all of it, and no earlier analysis's text is sent. The 2026-12-05 decision applies: no change to the Privacy Policy.

> **PagerDuty alerts (added 2026-11-13):** a new alert destination of the same kind as Slack or Telegram: the customer enters a PagerDuty integration key, stored encrypted like the other destination credentials, and alert content (the monitor's name and address, what happened, a link back) is sent to PagerDuty, operated by a third party the customer chose. The Privacy Policy (stored destination data, and the list of third-party destinations) and the Terms (notifications, credentials, third-party systems) now name PagerDuty; both "Last updated" dates are 2026-11-13. No new question for counsel beyond those already open for the chat destinations.

> **Sign in with Google and GitHub (added 2026-11-23; approved by counsel 2026-12-17):** people may create an account or sign in with Google or GitHub
> instead of, or as well as, an email address and password. We receive only the provider's account ID and the email address it shares (and whether
> it is verified), and keep when it was connected and last used; provider access is not kept after sign-in. The Privacy Policy now says so in 2A
> (account information), lists Google and GitHub as providers used only at the person's choice (section 4A), and lists two items in the cookie
> table (2E): `hawkeye_social_state` (a 10-minute cookie during sign-in, strictly necessary) and `hawkeye_last_sign_in` (local storage remembering
> only the method last used on that browser, for the "Last used" badge; functional, never the email). Open question for counsel: whether the
> "Last used" item needs consent in the EU/UK as a functional preference, or is covered as strictly necessary to the sign-in experience.
>
> **X added (2026-11-24; approved by counsel 2026-12-17):** X is a third provider on the same terms, named in 2A, 2E and 4A. One difference: X grants
> sign-in only with access that also covers reading the person's posts (`tweet.read`). HawkEye reads only the account ID and confirmed email and
> drops the access at once; 2A now says so in plain words. X's Developer Agreement applies to the app.

> **Failure snapshots (added 2026-11-27; approved by counsel 2026-12-17):** when an outage is confirmed, HawkEye keeps with the incident what the confirming
> check saw: status code, content type and size, final address (no query), the server's IP address and certificate expiry and issuer, timings,
> each location's latest result, an allowlist of response headers (never cookies or credentials) and what changed since the last good check; the
> last good check's same details are kept on the monitor. All of it describes the customer's own site. New and opt-in per monitor (off by
> default): the first 4 KB of a failed response's body, encrypted, with the monitor's own credentials and header values hidden, shown only in the
> app to the organization's members, never in alerts, to API keys or to AI features, and cleared 30 days after the incident resolves. A response
> body can contain personal data about the customer's own visitors (an error page echoing an email address, for example), which is why it is off
> by default. The Privacy Policy now says so in 2A (the API checks item) and in 5 (retention), and its "Last updated" date is 2026-11-27. Open
> question for counsel: whether the excerpt makes HawkEye a processor of the customer's end users' personal data in a way the Terms or a DPA must
> cover, and whether the Terms should ask customers not to turn it on for responses that carry sensitive data.

> **TCP port monitors (added 2026-12-01; approved by counsel 2026-12-17):** paid customers can have HawkEye check that a server accepts connections on one
> of 32 fixed ports (mail, databases, SSH, Remote Desktop, game servers and similar). The check only opens a connection and closes it; nothing is
> sent or stored beyond the result. The Terms' acceptable use (updated 2026-12-01) now says customers may check only servers they run or are
> authorized to monitor, and may not use port checks to probe or scan networks. Open question for counsel: whether that clause is enough for a
> feature that connects to third-party servers' non-web ports, or whether the Terms should add an explicit indemnity for misuse.

> **Feedback on AI analyses and the staff page (added 2026-12-02; approved by counsel 2026-12-17):** members can say whether an AI incident analysis was
> helpful, with an optional reason and note. HawkEye keeps the answer with a copy of the analysis, and for an unhelpful one the facts it was given,
> for up to a year, and HawkEye staff read them on an internal staff page to improve the feature. The facts can include step names the customer
> chose and text sent by the monitored site. The Privacy Policy now says so (the Anthropic item) and its "Last updated" date is 2026-12-02. Open
> question for counsel: whether staff reading this data for product improvement needs more than the Privacy Policy's statement.

> **Client view-only links (added 2026-12-06; approved by counsel 2026-12-17):** the Privacy Policy's "Information you choose to publish" now says what
> a client link shows to anyone with its address (the client name, the organization or report name and logo, the tagged monitors' names, kinds,
> states, uptime, average times, incident times and updates, and optionally monthly reports and the kind of failure), that it is unlisted and stops
> working when replaced, revoked or its tag is deleted, and that only when it was last opened is recorded. Section G mentions client links beside
> status pages. "Last updated" moved to December 6, 2026. New data: the client name the customer types and `last_viewed_at`; nothing about
> visitors. It is the customer's own monitoring data, shared by the customer's choice like a status page, so the drafting followed the status page
> and badge sentences. Confirm the wording, or send it to counsel, before release.

> **The private location agent's license (added 2026-12-17; decided by the owner and approved by counsel 2026-12-17):** private locations
> (`docs/plan-private-locations.md`) let a customer run a small program of ours, the **agent**, on their own machines, so HawkEye can check
> websites and servers inside their network. It is the first HawkEye software that customers download and run themselves, so it needs a license.
>
> *Decisions (the owner's answers to the questions below, 2026-12-17).*
> 1. **Source-visible, proprietary.** Customers may inspect the source, build unmodified binaries from published releases and run the agent
>    internally; they may not redistribute, modify or commercially exploit it without permission, and HawkEye keeps all intellectual
>    property. The agent is distributed as compiled binaries under the existing Terms, which expressly let customers download, install and run
>    it in their own infrastructure for use with their subscription.
> 2. **Building from source** is allowed: the license covers "copies of the Agent as HawkEye provides it, or built without modification from
>    source code HawkEye publishes for a released version".
> 3. **The installer:** the Terms add "You are responsible for use of the Agent by your personnel and anyone you allow to install it."
> 4. **The public repository:** publishing the code keeps HawkEye's copyright; `CONTRIBUTING.md` says outside contributions aren't accepted.
> 5. **BSD notices:** no further decision; the notices ship as described.
> 6. **Export and sanctions:** a clause for the whole Service, in Terms section 20 (General Provisions).
> 7. **Security:** the Terms promise commercially reasonable efforts to address the agent's vulnerabilities, publish security updates when
>    appropriate, and notify affected customers of material vulnerabilities HawkEye becomes aware of.
>
> Built: Terms section 11, "Agent software" (the proposal below with these answers), the export clause, the `LICENSE` exception (building
> unmodified from a release's source) and `CONTRIBUTING.md`. The agent's license line is unchanged: it already points to the Terms.
>
> *Facts.*
> - **What it is:** one program (`hawkeye-agent`), distributed from our GitHub releases as signed binaries for Linux, macOS and Windows and as a
>   container image. Customers download it freely, but it does nothing without an agent key that a member of a paying organization creates in
>   the app, and it talks only to HawkEye.
> - **What it does:** it asks HawkEye for checks, runs them against the systems the customer chose (inside the customer's network, within allow
>   and deny lists the customer sets on the machine), and sends back the results. It never updates itself.
> - **What it reports about itself:** its version, its host name, and the address its requests come from. The Privacy Policy (section 2B)
>   says so.
> - **The source is public, and stays public (the owner's decision):** this whole repository, server included, is public on GitHub. Making it
>   private would mean paying for GitHub's security and code-quality checks, which are free for public repositories, and changing every place
>   that reads the repository today, Claude among them. Until now it had **no license file**, which by default means all rights reserved,
>   though GitHub's own terms let other users view and fork it on GitHub. It now has one (below).
> - **Third-party code inside it:** only Go's standard library and `github.com/google/uuid` v1.6.0, both under the BSD 3-Clause license. Its
>   conditions require their copyright notices to come with binary copies. They now do: `cmd/agent/THIRD_PARTY_NOTICES.txt` is published
>   beside every release's binaries, copied into the image (`/usr/share/doc/hawkeye-agent/`), built into the program (`hawkeye-agent
>   licenses` prints it), and a test fails if the agent ever links a module the file doesn't list. No agent release has been published yet.
>
> *Recommendation.* Keep the agent proprietary and license it through the Terms, not an open-source license. Items 2 to 4 are built (the
> owner chose to go ahead before counsel's review, as they are easy to change); item 1 is in the Terms (2026-12-17):
> 1. **The Terms:** a new subsection of section 11 (Intellectual Property), proposed text below.
> 2. **The repository:** a `LICENSE` file at its root, proposed text below, so nobody reads a public repository as open source.
> 3. **The notices:** the third-party notices file shipped with each release.
> 4. **The program:** it prints a one-line license notice with its version.
>
> Why not open source: the agent is only useful with a HawkEye subscription, so an open license gains customers little. Their security teams
> can already read the code, and the signed releases let them verify what they run. Opening it later stays possible; closing it after an open
> release does not.
>
> *Proposed Terms text (section 11, "Agent Software"):* "Some features, such as private locations, require you to install software that HawkEye
> provides (the "Agent"). Subject to these Terms, while your subscription includes such a feature, HawkEye grants you a limited, non-exclusive,
> non-transferable, non-sublicensable, revocable license to install and run copies of the Agent, unmodified and in the form HawkEye provides it,
> on systems you control or are authorized to use, only to use the Service for your organization. You may not modify, distribute, sell, or
> sublicense the Agent, or use it with any service other than HawkEye. The Agent includes third-party components licensed under their own terms,
> listed in the notices provided with it; nothing in these Terms limits your rights under those licenses. The Agent connects to the systems you
> configure it to check; you are responsible for its configuration, including what it is allowed to reach, and for your authority to monitor
> those systems (Section 4). When the feature is no longer included in your plan or your subscription ends, you must stop running the Agent.
> The Agent is part of the Service for the purposes of Sections 15 (Disclaimer of Warranties) and 16 (Limitation of Liability)."
>
> *The `LICENSE` file (now at the repository's root):* "Copyright (c) 2026 HawkEye Observer, a limited liability company. All rights reserved.
> This repository is published for transparency. No license is granted to use, copy, modify, or distribute it, except that HawkEye customers
> may install and run the HawkEye agent (cmd/agent) as the HawkEye Terms (https://hawkeye.observer/terms) allow." It then points to the
> third-party notices. The agent prints one line when it starts and with `hawkeye-agent licenses`: "Copyright HawkEye Observer, a limited
> liability company. Licensed under the HawkEye Terms: https://hawkeye.observer/terms"
>
> *Questions for counsel.*
> 1. Is a proprietary license through the Terms the right choice, or would a source-available license (one that lets anyone read and build the
>    code but limits commercial use) serve better?
> 2. Does the proposed Terms text cover the agent well enough, in particular the "unmodified" condition? A customer's security team may want to
>    build the agent from our source themselves to be sure what they run.
> 3. Often the person who installs the agent (a customer's IT staff) never accepted the Terms; the account member who created the agent key did.
>    Is that enough, or should the agent show the license notice, or require accepting it, on first start?
> 4. The repository stays public (see above). Do the `LICENSE` file and the Terms protect the server code in it well enough, or should either
>    say more?
> 5. Is a notices file in each download and in the image enough for the BSD 3-Clause conditions?
> 6. Does publicly distributing a program that uses standard encryption (HTTPS) raise any US export-control step (for example, a notification
>    under the Export Administration Regulations), or is it covered without one?
> 7. Are the disclaimer and liability cap enough for software that runs inside the customer's own network and connects to their internal
>    systems, or should the Terms add anything specific to it?
>
> *Preliminary analysis (written by Claude for the owner to bring to counsel, 2026-12-17; not legal advice: a starting point for counsel's
> review).*
>
> 1. **Proprietary or source-available.** Both work. Publishing the code with "all rights reserved" is a common, coherent position:
>    copyright protects the code whether or not it is visible, and the `LICENSE` file removes any argument that publishing implied a license.
>    A standard source-available license would grant clearer, more familiar rights; PolyForm Internal Use and the Elastic License 2.0 are
>    examples counsel will know. What a customer's security or procurement team usually asks is "may we read it, build it and run it
>    internally?", and a short standard license answers that faster than a clause in the Terms. Cost: one more document to maintain, and a
>    license can't be taken back for code already released under it. *Suggestion:* keep the Terms approach for launch, and reconsider if
>    customers' procurement asks for a standard license.
> 2. **"Unmodified", and building from source.** As drafted, a customer who builds the agent from our published source runs a copy that isn't
>    "in the form HawkEye provides it", which a security team that insists on building what it runs could read as a breach. *Suggested
>    wording:* "copies of the Agent as HawkEye provides it, or built without modification from source code HawkEye publishes for a released
>    version". Modifying it stays prohibited; the server already checks what any agent sends, so the condition protects support and
>    reputation, not security.
> 3. **The installer never accepted the Terms.** The license runs to the customer organization, not to the installer personally. Section 2
>    already says that a person accepting for an organization binds it, and that "you" includes the organization, so the IT staff run the
>    agent as the organization's personnel. The notice the agent prints on start (license line, link to the Terms) adds notice without
>    becoming a separate contract. A click-through on first start would be unusual for server software and impractical in containers.
>    *Suggestion:* add to the Agent clause "You are responsible for use of the Agent by your personnel and anyone you allow to install it";
>    no change to the program.
> 4. **The public server code.** Copyright protection doesn't depend on keeping the code private, but two things do change. (a) Anything
>    published can't be a trade secret. Keep secrets, keys and confidential business data out of the repository, as today (the secret
>    manager holds them). (b) Outside contributions: so far only the owner has committed, but a public repository invites pull requests, and
>    accepting one without terms leaves ownership of that code unclear. *Suggestion:* a short `CONTRIBUTING` note saying outside contributions
>    aren't accepted, or that they require assigning or licensing the contribution to HawkEye. GitHub's terms let its users view and fork
>    public repositories; the `LICENSE` file doesn't change that, and forking grants no right to run or distribute the code.
> 5. **The BSD 3-Clause notices.** Clause 2 requires binary redistributions to reproduce the copyright notice, the conditions and the
>    disclaimer "in the documentation and/or other materials provided with the distribution". The notices file in each download, in the image
>    and printed by the program meets that as it is usually read. Clause 3 forbids using the authors' names (Google, the Go Authors) to endorse
>    or promote the agent, so marketing must not say "built by" or "endorsed by" them. Saying "written in Go" is factual and is normally treated
>    as fine; counsel can confirm.
> 6. **Export rules (needs counsel's own check).** The agent encrypts its traffic with standard HTTPS (Go's standard library); it implements
>    no cryptography of its own. Under the US Export Administration Regulations, software containing encryption is generally in Category 5,
>    Part 2. Items to verify, not conclusions:
>    - whether the agent is excluded as a product whose primary function isn't information security (the decontrol notes in Category 5,
>      Part 2);
>    - whether it is otherwise "mass market" and needs any self-classification report;
>    - whether the source code being public makes it "publicly available" and so outside the regulations. As we understand the 2021 changes,
>      notification for publicly available encryption source code is no longer required unless the cryptography is non-standard.
>
>    Separately from classification, sanctions rules apply to who receives it. The Terms have no export or sanctions clause today. *Suggestion:*
>    a standard clause (no use or download in embargoed countries, by sanctioned persons, or for prohibited end uses), useful for the whole
>    Service, not only the agent.
> 7. **Liability for software inside the customer's network.** The realistic claims are:
>    - load or side effects on the customer's internal systems from checks they configured;
>    - a vulnerability in the agent being used to reach their network;
>    - checks reaching systems they had no right to monitor.
>
>    The proposed clause already places configuration and authority on the customer, and section 4 covers authority to monitor. *Suggestions:*
>    (a) say expressly that the customer is responsible for securing the host the agent runs on and for the network access they give it;
>    (b) keep the agent inside "the Service" for the disclaimer and the liability cap, as drafted. Counsel may want a narrow carve-out promise
>    instead of silence on security: that HawkEye will publish security fixes and tell customers about vulnerabilities it learns of. Customers'
>    security reviews tend to ask for that, and the release process (signed releases) already supports it.
> 8. **One repository or a separate one for the agent** (an extra question, added 2026-12-17). The agent lives in this repository and
>    shares its check code with the server, so both always behave the same; it has its own releases and links no server code. The owner
>    plans to keep it here. Two things would change that: making this repository private (customers should be able to read what runs in
>    their network, so the agent and its check code would move to a public one), or counsel preferring a different license for the agent
>    than for the server, which a separate repository expresses more cleanly than per-folder licenses. *Question for counsel:* does either
>    choice under question 1 make a separate repository advisable?
>
> When counsel has decided: record the answers here, adjust the `LICENSE` file and the agent's line if they ask, and add the Terms text to
> `web/src/pages/LegalPages.tsx` at launch (step 5 of the plan). The agent's license line already links to the Terms, which don't mention the
> agent until then; no agent is released before launch.
