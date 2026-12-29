import { Link } from 'react-router'
import { PageFooter } from '../components/PageFooter'
import { SiteHeader } from '../components/SiteHeader'
import { DocToc } from './docs/DocToc'
import type { Article } from './docs/sections'

/**
 * The wording is counsel's: see docs/legal-placeholders.md before changing any. The contents list is made from the numbered headings, so the bodies are
 * plain functions without hooks. An id leaves its section's number out, so a link to a section still works after renumbering; a mention of another section links to it.
 */
function LegalPage({ doc, effective, updated }: { doc: Article; effective: string; updated: string }) {
  return (
    <>
      <SiteHeader />
      <div className="legal docs legal-doc">
        <main>
          <article className="docs-article">
            <header>
              <h1>{doc.title}</h1>
              <p className="post-meta"><strong>Effective date:</strong> {effective}<br /><strong>Last updated:</strong> {updated}</p>
            </header>
            <DocToc key={doc.path} doc={doc} numbered />
            <div className="docs-body"><doc.body /></div>
          </article>
        </main>
      </div>
      <PageFooter home />
    </>
  )
}

const SUPPORT = 'customer_support@hawkeye.observer'

function Privacy() {
  return (
    <>
      <p>
        HawkEye Observer (“HawkEye,” “we,” “us,” or “our”) respects your privacy. This Privacy Policy explains how we collect, use, disclose, and retain information when you
        visit our website, create an account, or use our website-monitoring service (together, the “Service”).
      </p>

      <h2 id="who-we-are">1. Who We Are</h2>
      <p>The Service is operated by <strong>HawkEye Observer</strong>, a limited liability company.</p>
      <ul>
        <li><strong>Legal business name:</strong> HawkEye Observer</li>
        <li><strong>Privacy and support contact:</strong> <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a> (or use our <Link to="/contact">contact form</Link>)</li>
        <li><strong>Website:</strong> https://hawkeye.observer</li>
      </ul>
      <p>For privacy inquiries, requests concerning your personal information, or questions about this Policy, contact us at <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a>.</p>

      <h2 id="information-we-collect">2. Information We Collect</h2>
      <p>The information we collect depends on how you use the Service.</p>

      <h3 id="account-and-contact-information">A. Account and contact information</h3>
      <p>When you create or manage an account, we collect or generate:</p>
      <ul>
        <li>Your email address.</li>
        <li>Your password, which we never store. We keep only a one-way hash made with the Argon2id algorithm.</li>
        <li>If you choose “Continue with Google,” “Continue with GitHub” or “Continue with X”: the account ID that the provider gives us, the email address it shares (and whether it has verified it), and when you connected it and last used it. We read only your account ID and email address: we don’t receive your contacts, repositories, posts or anything else, and we don’t keep the access the provider grants us after you are signed in. (X requires that access to include reading posts; we never use it for that.) You can disconnect it under Account → Sign-in methods.</li>
        <li>Whether your email address has been verified, and the name of the workspace (organization) created for your account.</li>
        <li>Your subscription plan, account status, and related service records.</li>
        <li>Alert destinations you add: email addresses you ask us to notify and their confirmation status, Slack, Discord, Microsoft Teams or webhook URLs, Telegram bot tokens and chat IDs, PagerDuty integration keys, and ntfy server addresses, topic names and optional access tokens. We store those URLs, tokens, keys, topics and any webhook signing secret encrypted, and show you only the host name (or, for Telegram, the chat ID; for PagerDuty, the region and the key’s last four characters; for ntfy, the server and the topic’s last four characters) afterwards. If you connect a Telegram chat through our bot, we store that chat’s ID and its name (for a private chat, the person’s Telegram username or first name) so we can deliver alerts there and show you which chat it is.</li>
        <li>If you use PDF reports on the Agency plan: the name and logo image you add to put on them. We check the image and store a cleaned copy, and print it on your reports.</li>
        <li>If you join a team and choose to receive its alerts: your email address is added to that team’s alert recipients, and its owner can see it. It is removed when you leave the team or are removed from it, and you can turn it off or remove it yourself at any time.</li>
        <li>If you brand a status page: the logo image, accent color and website address you add to it. We check the image and store a cleaned copy, and show these on that page while it is published.</li>
        <li>If you serve a status page on your own domain: the domain name you enter, the verification value we give you for it, and the results and times of our checks of its DNS records. We look those records up through public DNS, which shares only the domain name, and we obtain a security certificate for that name from a certificate authority (Let’s Encrypt), which publishes the name in public certificate logs.</li>
        <li>Milestone cards. When your workspace reaches a milestone, such as its first monitor or 30 days of monitoring, we record which milestone and when, and, for each person shown its card, when it was shown and whether they chose to share it on X or Telegram or closed it. Sharing opens X or Telegram with a suggested post; we never post for you and learn nothing about what you post. You can turn these cards off under Account → Sharing.</li>
        <li>Feature sign-ups. If you ask to be told when an upcoming feature launches (“Get notified”), we receive your email address, which feature you chose, and, if you are signed in, your account identifier. An address entered while signed out is only kept if you confirm it from the email we send.</li>
        <li>Communications you send to us. If you use our contact form we receive the name, email address, subject, message, and optional website address you enter and, if you are signed in, your account identifier and plan.</li>
      </ul>
      <p>
        We do not ask for your name when you create an account. HawkEye runs its own sign-in system: we do not use a third-party sign-in provider. You can turn on two-factor
        sign-in with an authenticator app (see <a href="#website-monitoring-information">Section 2B</a> for what we store).
      </p>

      <h3 id="website-monitoring-information">B. Website-monitoring information</h3>
      <p>When you configure a website or endpoint for monitoring, we process information needed to operate the Service, which includes:</p>
      <ul>
        <li>Monitor name and URL, and your monitoring settings (such as check interval and accepted status codes).</li>
        <li>For API checks, the request you configure: the request method, custom headers, a request body, authentication credentials (a username and password, a bearer token, or an API key), and the response checks you define. For multi-step API checks, the same for each step, the values you choose to pass from one step to the next, and secrets you save for them (such as a test account’s password), which are encrypted like other credentials. For each run we keep each step’s name, status code, time and, if it failed, the reason; secrets and passed values are hidden in results and alerts.</li>
        <li>When an outage is confirmed, a record of what the check saw, kept with the incident: the status code, content type and size, the address it ended up at, the server’s IP address and certificate, the time each step took, what each check location saw, a fixed list of response headers that never includes cookies or credentials, and what changed since the last successful check. We keep the last successful check’s same details with the monitor to compare against. We do not store what responses contained, unless you turn on <strong>Keep the start of failed responses</strong> for a monitor: we then keep the first 4 KB of a failed response, encrypted, with the credentials, header values and request body that monitor sends hidden, and show it only in the app to your team.</li>
        <li>For each check: the time, the HTTP status code, the response time, whether your response checks passed, and a short error category if it failed. To evaluate response checks we read the response (up to the first 1 MB) while the check runs; we do not store its content.</li>
        <li>For heartbeat (cron job) monitors, each ping your job sends to its private ping address: the time, the request method, the IP address and user agent it came from, whether it reported success or failure (and any exit status), and the first 1,000 characters of anything your job sends with it. We keep the last 100 pings of each heartbeat monitor, show them only to your organization, and delete them with the monitor. Do not send passwords or other secrets in a ping.</li>
        <li>Incident and recovery records, alert settings, and records of the notifications we sent.</li>
        <li>For DNS monitors, the host name, record type and any expected value you enter, and whether each lookup succeeded and matched. With DNS change alerts on (the default), we also keep the record’s answers (public DNS data about the domain, such as its mail or name servers) so we can tell when they change and show you the answers before and after. Changes are kept for your plan’s history period; turning change alerts off, or deleting the monitor, removes the stored answers.</li>
        <li>If you run a private location (our agent inside your own network): the name you give it, when its agent last connected, and what the agent reports about itself each time it does, namely its version, the host name of the machine it runs on, the kinds of check it supports, and the IP address we see it connect from. We keep the latest of these with the location, record a change of address in your organization’s security log, and store agent keys only as hashes. Checks run from a private location send us the same results as other checks; the agent runs on your machine and reaches only what your network and its settings allow.</li>
        <li>If you send HawkEye’s spans to your tracing (OTLP export, Pro and Agency plans): the endpoint address you enter, up to five headers for it (such as an API key; their values are stored encrypted and never shown again), whether it is turned on, and when sending last succeeded or failed, with a short error message. Each check of a monitor with trace context turned on waits in a queue for up to an hour until it is sent.</li>
        <li>Maintenance windows you schedule: their names, times, repeat settings, and the monitors they cover. Checks made during a window are recorded and marked as such.</li>
        <li>Deploys your CI pipeline reports: when they started and ended, the monitors they cover, any note you send with them (such as a commit or version), which API key reported them, and whether the check afterwards passed. We keep them for 30 days.</li>
        <li>For HTTPS monitors, the expiry date of the SSL certificate your website presents, and when we last read it. We do not store the certificate itself or any other detail from it.</li>
        <li>Domain names: the registered domain of each monitor’s web address or host name (for example example.com for https://www.example.com) and any domain you add yourself, the registration expiry date a public domain registry reports for it, and when we last looked it up.</li>
        <li>API keys you create: the name you give each key, its access (read only, or read and write), the first few characters of the key, a one-way fingerprint of the key (we never store the key itself), when it was created and last used, and when it expires.</li>
        <li>If you connect an app such as Claude to your account: which app, the organization and access you chose, when you connected it and when it last used HawkEye, and one-way fingerprints of the temporary credentials it uses.</li>
        <li>If you turn on two-factor sign-in: the key your authenticator app uses (stored encrypted), when you turned it on, a one-way fingerprint of each recovery code, and, for up to 10 minutes while you sign in, a one-way fingerprint of the sign-in step. We never see or store the codes your app shows.</li>
        <li>If you import from another monitoring service (currently UptimeRobot or Checkly): you give us a key for your account there, and we use it once, only to read your monitors, alert contacts, variables, maintenance windows and status pages, and your plan and add-ons there (to compare their list price with ours); we do not keep the key. We ask for a read-only key. Checkly offers one only on its paid plans, so there we also accept a key that could make changes, and still only read with it. The preview of what will move is kept for 24 hours. Passwords, tokens and webhook addresses being moved are kept encrypted until you import or the preview’s details are deleted (within about two days), and are then stored like any you type in. We keep counts of what couldn’t move (the reason, a number and how often those checks ran, never names or addresses) for 13 months, to decide what to build next.</li>
        <li>Usage counts needed to enforce your plan’s limits.</li>
      </ul>
      <p>
        A monitored URL may itself contain information identifying a person or account. Do not include passwords, secret tokens, private credentials, or other sensitive
        information in monitor URLs, custom headers, or request bodies. Put credentials only in the monitor’s Authentication fields: they are stored encrypted, are never shown again
        after you save them, are not included in data exports, and are sent only to the website or API you configure (they are removed from any request redirected to a different host). Custom headers and request bodies are not encrypted, are visible to the other members of your organization, and are included in your data export. HawkEye is designed to monitor websites and endpoints that you are authorized to monitor; do not configure monitoring in a way that exposes
        information you are not authorized to share.
      </p>

      <h3 id="information-you-choose-to-publish">Information you choose to publish</h3>
      <p>
        If you create a public status page, anyone who has its address can see the page title and description you enter, any logo, accent color and website link you add to it, the names you give the monitors you add to it, each one’s current state (up, down, or under maintenance),
        daily and overall uptime percentages, the start and end times of recent incidents, and any updates you post on those incidents (their text, status and time, but not who posted them). We do not show monitored web addresses, error messages, or the causes of incidents on the page. The page is not visible until you
        publish it, and you can unpublish or delete it at any time. If you set up your own domain for a status page, the page is also shown at that address while its DNS records point to us. Likewise, if you turn on a public uptime badge for a monitor, anyone with the badge’s address can see that monitor’s uptime percentage, the period it covers and whether it is currently up, but never its name or web address; turning the badge off makes its address stop working. If you make a client link (on plans that include it), anyone with
        its private address can see the client name you enter, your organization’s name (or your report name and logo, where your plan includes them), and, for the monitors with the tag you chose,
        their names, what kind of check each is, their current state, uptime percentages, average response or run times, the start and end times of their incidents and your updates on them,
        and, if you allow it, each monitor’s monthly reports and the kind of failure behind each incident in fixed words (such as “Timed out”). Never monitored web addresses or error
        messages. The address is not listed anywhere, and replacing or revoking the link, or deleting its tag, makes it stop working; we record when a link was last opened, but nothing about who
        opened it. Do not put personal or confidential information in the title, description, or monitor names. Public status pages may be cached by us for a short time (under a minute)
        and, once published, may be copied or indexed by others, which we cannot control.
      </p>

      <h3 id="technical-and-security-information">C. Technical and security information</h3>
      <p>
        When you access the Service, our systems process technical information such as your IP address, browser type, timestamps, the pages and API paths requested, response
        codes, and security events. We keep these in server logs to run and secure the Service and diagnose problems. Our web server removes one-time tokens from logged addresses and does
        not log cookies, authorization headers, or the page you came from. Server logs are kept on our hosting server and rotated automatically by size, so they cover roughly the most
        recent days to weeks depending on traffic.
      </p>
      <p>
        We keep a <strong>security log</strong> so you can see what happened to your account and workspace. For sign-ins (including failed attempts on your
        account), sign-outs, password and two-factor changes and data exports, it records the time, the IP address and browser or tool used, and is shown only to you.
        For changes in a workspace (to monitors, status pages, maintenance windows, incident updates, alert recipients, API keys, connected apps and the team), it records who made
        the change (their email address, and the name of the API key or connected app if one was used), what changed, the time, the IP address and browser or tool used, and is
        shown only to the workspace’s owner. A failed sign-in for an address that has no account is not recorded.
      </p>
      <p>
        To limit abuse we keep short-lived rate-limit counters. They are keyed by a one-way hash of the IP address or email address involved and are deleted within 24 hours.
      </p>
      <p>
        We use <strong>Google Analytics</strong> (provided by Google LLC) to understand how people use our website, for example which pages are visited and from what kind of device. Google receives the
        page address (without any query string or fragment, so one-time links and tokens are not shared; the one exception is campaign tags such as <code>utm_source</code> and advertising click identifiers, which tell us which of our ads or links brought you here and contain no personal information), the page title, whether you created an account (an event with no name or email attached), your IP address, browser and device information, and an identifier stored in a cookie, and it processes
        them for us under its own terms. We turn off Google’s advertising features and ad personalization, and we do not send your name, email address, or monitoring data to Google. You can turn analytics off at any time (see <a href="#cookies-and-similar-technologies">Section E</a>), and we also treat a Global Privacy Control signal from your browser as a choice to opt out. When analytics is off, no Google script is loaded and nothing is sent to Google. We also use <strong>Google Ads</strong> conversion measurement, which tells us whether a visit that began with one of our ads ended in a paid subscription. When a payment is confirmed, Google receives a
        “purchase” event with the price you paid (the plan’s monthly or yearly price) and a timestamp that identifies the purchase, together with the same technical information described above; it contains no name, email address, or card details. We use this only to measure our own advertising, not to build audiences or show you ads elsewhere. Google Ads conversion measurement is covered by the same opt-out: when analytics is off, nothing is sent to Google Ads either.
      </p>
      <p>
        We also advertise in ChatGPT and use the <strong>OpenAI Ads measurement pixel</strong> (provided by OpenAI) to learn whether a visit that began with one of those ads led to a
        sign-up or a paid subscription. The pixel is a script from OpenAI that runs on our pages. It receives the address of the page (we load it only on pages whose address contains
        no one-time link, token, or other personal information, and never on pages that do), that a page was viewed, that an account was created (with no name or email
        attached), that you went to checkout (with the plan and its price), and, when a payment is confirmed, a subscription event with the plan, the price you paid, and an identifier for that purchase, together with your IP address
        and browser and device information. It stores two cookies, listed below: an ad-click reference when you arrive from an OpenAI ad, and a random reference for your browser.
        Because ad blockers and closed tabs can stop the pixel, our servers also report the same sign-up, checkout and purchase events to OpenAI directly. Those reports contain
        the event, its time, the page it happened on, the plan and price, the values of the two OpenAI cookies, and a one-way hash of your account’s internal identifier (not your
        email address), so OpenAI can count each event once and connect it to the ad that led to it. They do not include your IP address, browser details, name, or email address. We keep them for 30 days, and they are deleted with your account.
        We do not send your name, email address, or monitoring data to OpenAI, and we use this only to measure our own advertising, not to build audiences or show you ads elsewhere.
        The pixel and our server’s reports are covered by the same opt-out as Google Analytics: when analytics is off (or your browser sends Global Privacy Control), the pixel is not loaded, nothing is sent to OpenAI from your browser or our servers, and its cookies are deleted. We do not
        use any other advertising or error-tracking service. If that changes, we will update this Policy first.
      </p>
      <p>
        <strong>How you found us.</strong> When you visit our website, your browser remembers how you arrived, so that if you create an account we can record it with your
        account and learn which of our ads, listings and links bring people who sign up. It keeps only the campaign tags in the link you followed (such as{' '}
        <code>utm_source</code> or <code>ref=producthunt</code>), which kind of ad you clicked (for example, a Google ad, but not the ad’s click identifier), the name of the
        website that linked to us (such as www.producthunt.com, but not the page), the path of the first page you visited (without its query string), and when you first
        arrived. It is kept in your browser’s local storage for up to 90 days, sent to us only when you create an account, and then deleted from your browser. We store it with
        your account, do not share it with anyone, include it in your data export, and delete it with your account. It follows your analytics choice: while analytics is off,
        nothing is remembered or sent, and turning analytics off deletes what your browser kept.
      </p>

      <h3 id="subscription-and-payment-information">D. Subscription and payment information</h3>
      <p>
        We use <strong>Stripe</strong> to process paid subscriptions. When you subscribe, you enter your payment details on a page hosted by Stripe, and Stripe processes your name,
        email address, billing details, payment method information, transaction details, and fraud-prevention signals. <strong>Your card details are sent to Stripe and never pass through or
        are stored on our servers.</strong>
      </p>
      <p>
        We receive and store from Stripe your Stripe customer and subscription identifiers, plan, subscription status, renewal and cancellation dates, and related billing events. We keep copies of
        Stripe’s event notifications (which can include billing contact details) for a limited time, described in <a href="#data-retention">Section 5</a>. Stripe processes information under its own terms and
        privacy notice, and acts as an independent controller for some activities, such as fraud prevention and compliance with financial regulation.
      </p>

      <h3 id="cookies-and-similar-technologies">E. Cookies and similar technologies</h3>
      <p>HawkEye always uses the cookies it needs to work. Google Analytics cookies, which measure how the site is used, are set by default, and you can turn them off at any time (see below). We do not use advertising cookies for ad targeting or remarketing; the only advertising-related cookies are the Google and OpenAI conversion-measurement cookies in the table below, and we host our fonts ourselves so your browser does not contact a font provider.</p>
      <div className="table-wrap">
        <table className="doc-table cookie-table">
          <thead><tr><th>Cookie</th><th>Purpose</th><th>Category</th><th>Lifetime</th></tr></thead>
          <tbody>
            <tr><td><code>hawkeye_session</code></td><td>Keeps you signed in. HTTP-only, SameSite=Lax, and Secure.</td><td>Strictly necessary</td><td>Up to 14 days, or until you sign out</td></tr>
            <tr><td><code>hawkeye_social_state</code></td><td>Only while you sign in with Google, GitHub or X: ties the sign-in to your browser, so it can’t be finished from anywhere else. HTTP-only, SameSite=Lax.</td><td>Strictly necessary</td><td>10 minutes, or until you return from the provider</td></tr>
            <tr><td><code>hawkeye_last_sign_in</code> (local storage)</td><td>Remembers which way you last signed in on this browser (Google, GitHub, X, or email and password, never your email address), to mark it “Last used” on the sign-in page.</td><td>Functional</td><td>Until you clear your browser’s site data</td></tr>
            <tr><td><code>hawkeye_signed_in</code> (local storage)</td><td>Remembers that this browser was signed in, so a page you reload shows “Open dashboard” straight away instead of flashing “Sign in” first. Holds no account details and never signs you in; it is removed when you sign out or your session ends.</td><td>Functional</td><td>Until you sign out or your session ends</td></tr>
            <tr><td><code>hawkeye_plan_choice</code> (local storage)</td><td>Remembers the paid plan you picked before signing up, so verifying your email address leads back to it. Never sent to us.</td><td>Functional</td><td>Until your email address is verified, or 7 days</td></tr>
            <tr><td><code>csrf_token</code></td><td>Protects your account against cross-site request forgery.</td><td>Strictly necessary</td><td>Up to 24 hours</td></tr>
            <tr><td><code>hawkeye_analytics</code></td><td>Remembers your analytics choice (on or off) if you use “Cookie settings.”</td><td>Strictly necessary</td><td>1 year</td></tr>
            <tr><td><code>_ga</code>, <code>_ga_ZNT8EMTFGY</code></td><td>Set by Google Analytics, unless you turn analytics off, to tell visitors and sessions apart and measure site usage.</td><td>Analytics (opt-out)</td><td>Up to 2 years</td></tr>
            <tr><td><code>_gcl_au</code>, <code>_gcl_aw</code></td><td>Set by the Google tag for Google Ads conversion measurement, unless you turn analytics off, to connect a visit that began with one of our ads to a later purchase. <code>_gcl_aw</code> is set only when you arrive from a Google ad.</td><td>Advertising measurement (opt-out)</td><td>Up to 90 days</td></tr>
            <tr><td><code>__oppref</code></td><td>Set by the OpenAI Ads pixel, unless you turn analytics off, when you arrive from an ad in ChatGPT, to connect that visit to a later sign-up or purchase. Our servers read it when you sign up or go to checkout, to report those events to OpenAI.</td><td>Advertising measurement (opt-out)</td><td>30 days from your last visit from an OpenAI ad</td></tr>
            <tr><td><code>hawkeye_first_touch</code> (local storage)</td><td>Remembers how you first arrived (campaign tags, the kind of ad, the linking site and your first page) until you create an account, unless you turn analytics off. Kept by HawkEye only; see “How you found us” in <a href="#technical-and-security-information">Section C</a>.</td><td>Analytics (opt-out)</td><td>Up to 90 days, or until you create an account</td></tr>
            <tr><td><code>__obref</code></td><td>Set by the OpenAI Ads pixel, unless you turn analytics off: a random reference for your browser on our site, used for the same measurement (our servers include it in the same reports).</td><td>Advertising measurement (opt-out)</td><td>1 year</td></tr>
          </tbody>
        </table>
      </div>
      <p>
        The sign-in, security, and cookie-choice cookies are strictly necessary to provide the Service you ask for. The Google Analytics, Google Ads, and OpenAI Ads measurement cookies, and the record of how you found us, are not, so you are free to refuse them: use the “Cookie settings” link at the bottom
        of our pages and choose “Turn off analytics,” which stops Google Analytics, Google Ads, and OpenAI Ads measurement, deletes their cookies, and deletes the record of how you found us. If your browser sends a Global Privacy Control signal, we treat that as turning analytics off. You can also block or delete cookies in your browser settings, or install Google’s <a href="https://tools.google.com/dlpage/gaoptout" target="_blank" rel="noopener noreferrer">Analytics opt-out browser add-on</a>; the Service works the same without them. Google’s handling of the data is described in its
        <a href="https://policies.google.com/technologies/partner-sites" target="_blank" rel="noopener noreferrer">“How Google uses information from sites or apps that use our services”</a> page. When you pay, Stripe’s hosted checkout page may set its own cookies; see Stripe’s
        policies. Our emails do not contain tracking pixels, and we do not track whether you open them. Links to HawkEye in our getting-started and weekly summary emails carry campaign
        tags (<code>utm_source=hawkeye</code>, <code>utm_medium=email</code> and the name of the email), so that, while analytics is on, Google Analytics can count visits that came from those
        emails. The tags do not identify you, and we do not record which person clicked.
      </p>
      <p>If we add other non-essential cookies, we will update this Policy and, where the law requires, ask for your consent before using them.</p>

      <h2 id="how-we-use-information">3. How We Use Information</h2>
      <p>We use information to:</p>
      <ul>
        <li>Create, authenticate, and administer accounts.</li>
        <li>Provide website checks, response-time measurements, incident tracking, and notifications.</li>
        <li>Display monitoring history and enforce plan-specific limits.</li>
        <li>Create, manage, renew, and administer subscriptions, and handle billing questions through Stripe.</li>
        <li>Send account and security emails, such as email verification, password reset, and alerts.</li>
        <li>If you have not added a website yet, send up to three short getting-started emails during your first ten days. Each one has an unsubscribe link, and unsubscribing does not affect alerts or account and security emails.</li>
        <li>Each Monday, email you a short summary of the past week for each team you belong to that monitors websites: uptime, incidents, the slowest sites, and certificates and domains about to expire. It is on by default; turn it off under Account → Email preferences or with the link in the email, which does not affect alerts or account and security emails.</li>
        <li>Now and then, suggest sharing a milestone your workspace reached (such as 30 days of monitoring) on X or Telegram, at most once a week. It is on by default; turn it off under Account → Sharing.</li>
        <li>Produce monthly uptime reports from your monitoring results and, if you turn that on, email them as PDF files to the owners of your workspace.</li>
        <li>If you asked to hear about an upcoming feature, email you when it launches. We use that address for nothing else, and each email has a link that removes it.</li>
        <li>Respond to support requests.</li>
        <li>Maintain, troubleshoot, and improve the reliability and performance of the Service.</li>
        <li>Detect fraud, abuse, unauthorized access, and security incidents.</li>
        <li>Enforce our Terms and Conditions.</li>
        <li>Comply with legal obligations and respond to lawful requests, and establish, exercise, or defend legal claims.</li>
      </ul>
      <p>
        Where applicable law requires a legal basis for processing, we rely on: performance of a contract (providing the Service you signed up for); our legitimate interests in operating,
        securing, and improving the Service, helping new customers get started with it, and preventing abuse, which are not overridden by your rights; compliance with legal obligations; and consent, where we ask for it. Our legitimate interest in understanding how the website is used, and whether our advertising works, is the basis for Google Analytics, Google Ads conversion measurement, and recording how you found us, and you can opt out at any time. We do not use your
        information to target advertising at you and we do not make decisions about you by automated means that have legal or similarly significant effects.
      </p>

      <h2 id="how-we-share-information">4. How We Share Information</h2>
      <p>We do not sell your personal information. We share information only in the following circumstances.</p>

      <h3 id="service-providers">A. Service providers</h3>
      <p>We use these providers to operate HawkEye. They may process information only to provide their services to us.</p>
      <ul>
        <li><strong>Vultr</strong>: server hosting. Our application and database run on servers in the United States. We also run checks from servers in the Netherlands and in the western United States; for monitors checked from those locations, the servers there temporarily handle your monitor settings and credentials while they perform your checks, and send the results back to our database.</li>
        <li><strong>Stripe</strong>: payment processing and subscription billing.</li>
        <li><strong>Resend</strong>: delivery of our emails, such as verification, password reset, and alert emails. Resend processes the recipient address and the content of those emails.</li>
        <li><strong>Cloudflare</strong>: domain name (DNS) services and the forwarding of messages sent to our support address.</li>
        <li><strong>Google (Gmail)</strong>: the mailbox where we read and answer support messages.</li>
        <li><strong>Google, GitHub and X</strong>: signing in, only if you choose “Continue with Google,” “Continue with GitHub” or “Continue with X.” They confirm who you are and share your account ID and email address with us; they also learn that you signed in to HawkEye, under their own privacy policies.</li>
        <li><strong>Sentry</strong>: error tracking. When something unexpected goes wrong in our software, a technical error report is sent from our servers to Sentry so we can find and fix the problem. A report contains the error message, the software version and the part of the service that failed, and may include technical identifiers or a web address that appeared in the error. We remove email addresses, passwords, tokens and keys from it before it leaves our servers, and we do not send request contents, cookies, or the names of the people using the Service.</li>
        <li><strong>Google (Analytics and Ads)</strong>: website usage analytics and measurement of our own advertising, unless you opt out, as described in <a href="#technical-and-security-information">Section 2.C</a> and <a href="#cookies-and-similar-technologies">E</a>. Google receives page addresses without query strings or fragments, your IP address, browser and device information, and, when a payment is confirmed, a purchase event with the price paid.</li>
        <li><strong>Anthropic</strong>: AI-drafted incident updates, only for organizations whose owner turns them on (Pro and Agency). When the owner asks for a draft, we send Anthropic’s Claude model the incident’s details: the monitor’s name and kind, when the incident started and ended, the kind of failure and its summary, HTTP status codes, the locations of failed checks, the updates already posted, and, when an AI incident analysis of it was written, the general kind of cause it found (such as “a domain name problem”). We never send the monitored address, request settings, credentials, or response content, and we do not store the drafts. Anthropic processes this to return the draft and does not use it to train its models under its commercial terms. Anthropic also writes AI incident analyses, only for organizations whose owner turns that on: when an outage of a website or API is confirmed, we send the Claude model what our check saw (the HTTP status code, response headers from a fixed list, timings, the certificate’s issuer and expiry date, what changed since the last good check, and what each check location saw). We never send the monitor’s name or address, request settings, credentials, or response content. The analysis, and the facts we sent, are stored with the incident and deleted with it. If a member of your organization tells us whether an analysis was helpful, we keep that answer, any reason and note they add, and a copy of the analysis (and, when it wasn’t helpful, the facts it was given) for up to a year, deleted sooner with your organization or that member’s account. HawkEye staff read these to improve the feature; the facts can include the names you gave the steps of a multi-step check and text sent by the monitored site, but never the monitor’s name or address or your organization’s name.</li>
        <li><strong>OpenAI (Ads measurement)</strong>: measurement of our own advertising in ChatGPT, unless you opt out, as described in <a href="#technical-and-security-information">Section 2.C</a> and <a href="#cookies-and-similar-technologies">E</a>. OpenAI receives page addresses that contain no personal information, page-view, sign-up and checkout events, your IP address, browser and device information, and, when a payment is confirmed, a subscription event with the plan and the price paid. From our servers it also receives the sign-up, checkout and purchase events with OpenAI’s own cookie values and a one-way hash of your account identifier.</li>
      </ul>
      <p>
        To find when a domain’s registration expires, for your monitors and in our free tools, we ask the public registry that runs the domain’s top-level domain (and the Internet Assigned Numbers Authority, which tells us which registry to ask). Those requests contain the domain name
        and our server’s address, but nothing about your account, and registries handle them under their own policies.
      </p>
      <p>
        Our free DNS lookup and website security report ask Cloudflare’s public DNS resolver, and Google Public DNS if Cloudflare does not answer, for the records of the domain you
        enter. Those requests contain the domain name and our server’s address, but nothing about you, and Cloudflare and Google handle them under their own policies.
      </p>

      <h3 id="payment-processing">B. Payment processing</h3>
      <p>
        Information is shared with Stripe and relevant financial institutions and payment networks as necessary to complete transactions, manage subscriptions, prevent fraud, and meet legal requirements.
      </p>

      <h3 id="legal-safety-and-security-reasons">C. Legal, safety, and security reasons</h3>
      <p>
        We may disclose information when reasonably necessary to comply with applicable law, respond to lawful legal process, protect the rights or safety of HawkEye or others, investigate suspected fraud or abuse,
        or enforce our agreements.
      </p>

      <h3 id="business-transfers">D. Business transfers</h3>
      <p>If HawkEye is involved in a merger, acquisition, financing, reorganization, or sale of assets, information may be transferred as part of that transaction, subject to applicable legal requirements.</p>

      <h3 id="at-your-direction">E. At your direction</h3>
      <p>We may disclose information when you request or authorize us to do so, for example by adding an alert recipient.</p>

      <h3 id="chat-and-webhook-destinations">F. Chat and webhook destinations</h3>
      <p>
        If you add a Slack, Discord, Microsoft Teams, Telegram, ntfy, PagerDuty or webhook destination, we send alert content to the address you provide: the monitor’s name and web address, the time of the event, a short description of the failure (or the certificate
        or domain expiry date), for outages what the check saw (status, timings, server address, what changed since the last successful check and, for email and webhooks, the kept response headers; never the response itself), and a link back to HawkEye. That destination is operated by you or by a third party you chose (for example Slack, Discord, Microsoft, Telegram, the ntfy.sh service or PagerDuty), and its handling of the information is governed by its own terms and policies, not this
        Policy. Treat these addresses and bot tokens as secrets: anyone who has one can post to your channel.
      </p>
      <p>
        If you set up OTLP export, we send each check of a monitor with trace context turned on to the endpoint you provide: the monitor’s ID and name,
        the check location, whether the check passed and a short description of any failure, and for each request its method, host name, path (never
        the query string), status code and timings. That endpoint is operated by you or by a third party you chose (for example a hosted tracing
        service), and its handling of the information is governed by its own terms and policies, not this Policy.
      </p>

      <h3 id="information-on-a-public-status-page">G. Information on a public status page</h3>
      <p>Information you publish on a status page or share through a client link (see <a href="#information-we-collect">Section 2</a>) is visible to anyone with its address.</p>

      <p>
        We do not sell personal information or share it for cross-context behavioral advertising, and we do not use it for targeted advertising. Google Ads and the OpenAI Ads pixel are used only to measure whether our ads led to a sign-up or purchase, with Google’s ad personalization turned off.
      </p>

      <h2 id="data-retention">5. Data Retention</h2>
      <p>Monitoring results and related history are kept for the period included in your subscription plan, then deleted automatically (our systems check hourly):</p>
      <ul>
        <li><strong>Free:</strong> 7 days.</li>
        <li><strong>Pro:</strong> 90 days.</li>
        <li><strong>Agency:</strong> 365 days.</li>
      </ul>
      <p>
        For a monitor checked more often than once a minute, the details of each individual check are kept for 30 days; its hourly totals (number
        of checks, failures and response times) are kept for the plan’s period above.
      </p>
      <p>Other retention periods:</p>
      <ul>
        <li><strong>Resolved incidents</strong> follow the same plan periods. Incidents that are still open are kept until they are resolved.</li>
        <li><strong>Failed responses</strong> you chose to keep for a monitor are deleted 30 days after their incident is resolved, on every plan; the rest of what the check saw is kept with the incident.</li>
        <li><strong>Monitors you delete</strong> are permanently removed after 30 days. Their credentials, custom headers, and request body are erased immediately when you delete them.</li>
        <li><strong>Sessions and one-time links</strong> (sign-in sessions, password-reset and verification links) expire automatically, within 14 days, 1 hour, and 48 hours respectively, and are then removed.</li>
        <li><strong>API keys</strong> are deleted 30 days after you revoke them, 90 days after they expire, or as soon as you leave the organization or close your account.</li>
        <li><strong>Connected apps</strong> stop working as soon as you disconnect them; the record of a disconnected app is deleted after 30 days, and its temporary credentials expire within an hour (access) or 30 days (refresh).</li>
        <li><strong>Two-factor sign-in</strong> data is deleted when you turn it off or close your account; the sign-in step expires after 10 minutes.</li>
        <li><strong>Copies of Stripe event notifications</strong> are deleted after 90 days (180 days if processing failed).</li>
        <li><strong>Rate-limit counters</strong> are deleted within 24 hours.</li>
        <li><strong>Imports from another service</strong> (<a href="#website-monitoring-information">Section 2B</a>): the preview, and the encrypted credentials not yet imported, are deleted about a day after the preview expires; the counts of what couldn’t move are deleted after 13 months.</li>
        <li><strong>How you found us</strong> (<a href="#technical-and-security-information">Section 2C</a>): kept in your browser for up to 90 days or until you create an account; once you sign up, kept with your account until you delete it.</li>
        <li><strong>Security log</strong> entries are deleted after one year. Your own entries are deleted at once when you close your account; a workspace’s entries are deleted with the workspace, and entries about changes you made in someone else’s workspace (with your email address) stay in that workspace’s log until they are a year old.</li>
        <li><strong>Report name and logo</strong> are deleted when you remove them or close your account. Reports themselves are generated when you ask for them or on the 1st of the month, are not stored by us, and, once emailed, are in your mailbox.</li>
        <li><strong>Feature sign-ups</strong> that are not confirmed are deleted once the 48-hour confirmation link expires. Confirmed sign-ups are kept until we have emailed you about that feature’s launch, you remove yourself with the link in our email, or you close your account, whichever is first.</li>
        <li><strong>Support messages</strong> are kept in our support mailbox for as long as needed to help you and to keep a record of the request.</li>
        <li><strong>Backups:</strong> we keep routine backups for disaster recovery for up to about 60 days. Data you delete from the live Service can remain in backups until they expire, and is not used for any other purpose. Stored monitor credentials remain encrypted in backups, and the encryption key is kept separately from them.</li>
        <li><strong>Billing records:</strong> Stripe keeps the transaction records it is legally required to keep. We keep only the identifiers and subscription state described in <a href="#subscription-and-payment-information">Section 2D</a>, and delete them when you delete your account.</li>
      </ul>
      <p>
        <strong>Closing your account.</strong> You can delete your account at any time under <Link to="/account">Account</Link>. Deletion is immediate: your account, your workspaces and monitoring history, your alert destinations (including stored Slack and webhook addresses), maintenance windows and
        status page are removed, and your subscription is canceled and your Stripe customer record deleted. You can download your data first using the export on the same page. If you own a workspace that has other members, you must remove them or
        transfer it before you can delete your account.
      </p>
      <p>
        <strong>Changing plans.</strong> If you move to a plan with shorter history, existing monitors are kept, and history older than the new plan’s period is removed on our next hourly clean-up. We do not hold it back.
      </p>
      <p>
        We may keep information longer where the law requires it or where it is reasonably necessary for security, fraud prevention, dispute resolution, or legal compliance.
      </p>

      <h2 id="security">6. Security</h2>
      <p>
        We use reasonable administrative, technical, and organizational measures designed to protect information against unauthorized access, loss, misuse, alteration, or disclosure. These include:
      </p>
      <ul>
        <li>Encrypted connections (HTTPS) for all traffic to and from the Service, with strict transport security.</li>
        <li>Passwords stored only as Argon2id hashes; one-time tokens stored only as hashes.</li>
        <li>Monitor credentials (passwords, tokens, and API keys you give us for API checks) encrypted before storage, and never returned by our API or included in data exports.</li>
        <li>Strict separation of each customer’s data, and protection against cross-site request forgery.</li>
        <li>Restrictions that stop monitoring checks from our servers from reaching private or internal networks. Checks you run from your own private location reach only what you allow, on your own machine.</li>
        <li>Rate limiting and abuse protection on sign-in and email-sending features.</li>
        <li>Application servers that run in containers with minimal privileges.</li>
      </ul>
      <p>
        No internet-based service or storage system can be guaranteed to be completely secure. We cannot promise absolute security, and you should protect your account credentials and avoid submitting secrets or
        sensitive information in monitor configurations. If a security incident affects your personal information, we will notify you and the relevant authorities as the law requires.
      </p>

      <h2 id="international-processing">7. International Processing</h2>
      <p>
        Our application and database servers are in the United States. Monitors checked from our European location are checked from a server in the Netherlands, which handles their settings and credentials only while performing those checks. Our service providers may process information in the United States and other countries where they operate. If you use the Service from outside the United States, your information
        will be transferred to, stored, and processed in the United States, where privacy laws may differ from those where you live.
      </p>
      <p>
        Where required by law, we rely on appropriate safeguards for these transfers, such as the European Commission’s Standard Contractual Clauses (and the UK equivalent) included in our providers’ data-processing terms, or
        a provider’s participation in the EU–U.S. Data Privacy Framework and its UK extension. Contact us if you would like more information.
      </p>

      <h2 id="your-privacy-rights">8. Your Privacy Rights</h2>
      <p>Depending on where you live and the laws that apply, you may have the right to:</p>
      <ul>
        <li>Access the personal information we hold about you.</li>
        <li>Correct inaccurate information.</li>
        <li>Delete certain information.</li>
        <li>Receive a copy of certain information in a portable format.</li>
        <li>Object to or restrict certain processing.</li>
        <li>Withdraw consent where processing is based on consent.</li>
        <li>Opt out of sales, sharing for targeted advertising, or profiling (we do not engage in these).</li>
        <li>Appeal our decision about a privacy request, where the law provides that right.</li>
        <li>Lodge a complaint with a privacy or data-protection authority.</li>
      </ul>
      <p>
        You can exercise the rights to access, portability, and deletion yourself under <Link to="/account">Account</Link>. For any other request, contact <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a> with the subject line
        <strong> “Privacy Request.”</strong> Please identify the account involved and describe your request. We may need to verify your identity or authority before acting.
      </p>
      <p>
        We will respond within the time required by applicable law (generally within 45 days, or one month where GDPR applies). We will not unlawfully discriminate against you for exercising a privacy right. These rights are
        subject to legal conditions and exceptions: for example, we may need to keep certain records for legal compliance, security, billing, or dispute resolution.
      </p>

      <h2 id="united-states-state-privacy-laws">9. United States State Privacy Laws</h2>
      <p>
        Certain U.S. state privacy laws give residents specific rights over their personal information, including the rights listed in <a href="#your-privacy-rights">Section 8</a>. Whether a particular state law applies to HawkEye depends on its
        scope and thresholds. Where an applicable law gives you additional rights, we will honor them.
      </p>
      <p>
        In the past 12 months we have collected the categories of information described in <a href="#information-we-collect">Section 2</a> (identifiers and contact details, account and subscription records, monitoring and usage data, and technical data such as IP addresses) for the
        purposes described in <a href="#how-we-use-information">Section 3</a>, and disclosed them to the service providers described in <a href="#how-we-share-information">Section 4</a>. We have not sold personal information or shared it for cross-context behavioral advertising.
      </p>
      <p>
        To exercise your rights, use the methods in <a href="#your-privacy-rights">Section 8</a>. If we decline a request, you may appeal by replying to our response, or by emailing <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a> with the subject line
        <strong> “Privacy Appeal.”</strong> We will respond to appeals within the time the applicable law requires. Because we do not engage in targeted advertising or sales of personal information, we do not need to honor opt-out preference signals for those activities.
      </p>

      <h2 id="european-economic-area-united-kingdom-and-other-regions">10. European Economic Area, United Kingdom, and Other Regions</h2>
      <p>If you are in the European Economic Area (EEA), the United Kingdom, or another region with comprehensive data-protection law, the following also applies.</p>
      <ul>
        <li><strong>Controller.</strong> HawkEye Observer is the controller of the personal information described in this Policy. For the website-monitoring data you ask us to process on your behalf, we act on your instructions as your service provider (processor); our Terms and this Policy describe that processing. Contact us if you need a data-processing agreement.</li>
        <li><strong>Legal bases.</strong> We process personal information on the bases described in <a href="#how-we-use-information">Section 3</a>: contract, legitimate interests, legal obligation, and consent where we ask for it.</li>
        <li><strong>Your rights.</strong> You have the rights described in <a href="#your-privacy-rights">Section 8</a>, including access, rectification, erasure, restriction, objection, data portability, and the right to withdraw consent at any time. You may also complain to your local supervisory authority.</li>
        <li><strong>Transfers.</strong> Your information is processed in the United States, using the safeguards described in <a href="#international-processing">Section 7</a>.</li>
      </ul>

      <h2 id="children">11. Children</h2>
      <p>
        HawkEye is intended for business and general website-monitoring use, not for children. You must be at least 18 years old to create an account or use the Service.
      </p>
      <p>
        We do not knowingly collect personal information from anyone under 18. If you believe a child has provided personal information to HawkEye, contact <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a> so we can review the matter and delete it.
      </p>

      <h2 id="third-party-websites-and-services">12. Third-Party Websites and Services</h2>
      <p>The Service may link to third-party websites or integrate with third-party services. Their privacy practices are governed by their own policies, not this Policy. Review their policies before providing information to them.</p>

      <h2 id="changes-to-this-policy">13. Changes to This Policy</h2>
      <p>
        We may update this Policy to reflect changes in the Service, our practices, or legal requirements. We will update the “Last updated” date when changes are made. For material changes, we will notify you by email or through the
        Service before they take effect, and where the law requires it we will obtain your consent. Continued use of the Service does not override any consent or notice requirements imposed by applicable law.
      </p>

      <h2 id="contact-us">14. Contact Us</h2>
      <p>For privacy questions or requests, contact:</p>
      <p>
        <strong>HawkEye Observer</strong><br />
        Email: <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a><br />
        Contact form: <Link to="/contact">hawkeye.observer/contact</Link>
      </p>
    </>
  )
}

function Terms() {
  return (
    <>
      <p>
        These Terms and Conditions (“Terms”) govern access to and use of the HawkEye website, applications, and website-monitoring services (together, the “Service”).
      </p>
      <p>The Service is operated by <strong>HawkEye Observer</strong>, a limited liability company (“HawkEye,” “we,” “us,” or “our”).</p>
      <p>
        By creating an account, purchasing a subscription, or using the Service, you agree to these Terms. If you do not agree, do not use the Service.
      </p>

      <h2 id="business-information-and-contact">1. Business Information and Contact</h2>
      <ul>
        <li><strong>Legal business name:</strong> HawkEye Observer, a limited liability company</li>
        <li><strong>Email:</strong> <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a> (or use our <Link to="/contact">contact form</Link>)</li>
        <li><strong>Website:</strong> https://hawkeye.observer</li>
      </ul>

      <h2 id="eligibility-and-accounts">2. Eligibility and Accounts</h2>
      <p>
        You must be at least 18 years old and legally able to enter into a binding agreement under the laws that apply to you in order to use the Service.
      </p>
      <p>
        If you use the Service on behalf of a company, agency, or other organization, you represent that you have authority to bind that organization to these Terms. In that case, “you” includes the organization.
      </p>
      <p>
        You agree to provide accurate account information, maintain the security of your login credentials, and promptly update information that becomes inaccurate.
      </p>
      <p>
        You are responsible for activities conducted through your account, except to the extent caused by circumstances for which applicable law makes HawkEye responsible. Notify us promptly at{' '}
        <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a> if you suspect unauthorized access.
      </p>

      <h2 id="description-of-the-service">3. Description of the Service</h2>
      <p>
        HawkEye is a website-monitoring service designed to help users monitor website availability, record response times, track incidents, and receive configured notifications.
      </p>
      <p>Depending on your plan, the Service includes:</p>
      <ul>
        <li>Periodic HTTP or HTTPS availability checks, including API checks with a chosen request method, custom headers, a request body, authentication, and checks of the response.</li>
        <li>Response-time measurements and monitoring history.</li>
        <li>On paid plans, checks of a monitor from more than one location, where the Service offers them, with the monitor treated as down only when most of its locations report a failure.</li>
        <li>SSL certificate expiry tracking for HTTPS monitors, with email warnings as the expiry date approaches (currently 30, 14, 7, and 1 days before, and when the certificate has expired).</li>
        <li>Domain expiry tracking, with email warnings as a domain’s registration expiry date approaches (currently 30, 14, 7, and 1 days before, and when it has expired).</li>
        <li>Incident detection, incident records, and recovery status.</li>
        <li>Alert notifications by email, to a Slack, Discord, Microsoft Teams or Telegram channel, to an ntfy topic, to PagerDuty, or to a webhook address you provide, as described in <a href="#alerts-maintenance-windows-and-status-pages">Section 9</a>.</li>
        <li>Optional public status pages, each showing the monitors you choose, up to the number your plan includes.</li>
        <li>Maintenance windows, on the plans that include them, during which alerts and incidents are suppressed for the monitors you choose.</li>
        <li>Dashboard views and historical uptime and response-time reports.</li>
        <li>Plan-based monitor limits, check intervals, and history-retention periods.</li>
      </ul>
      <p>
        Features, limits, and availability may differ by plan and may change as the Service develops. The current plan descriptions and checkout information form part of the offer presented to you.
        Marketing material is not a guarantee that a feature is available in every plan or in every technical circumstance. If a feature is expressly included in your paid plan, any material change to that
        entitlement will be handled subject to applicable law and the terms of your subscription.
      </p>

      <h2 id="your-authority-to-monitor-websites">4. Your Authority to Monitor Websites</h2>
      <p>
        You may configure HawkEye to monitor only websites, domains, and endpoints that you own or are authorized to test or monitor. You are responsible for ensuring that your use of the Service complies with
        applicable laws, contracts, website terms, and third-party rights.
      </p>
      <p>You must not use HawkEye to:</p>
      <ul>
        <li>Monitor a website or endpoint without the necessary authorization.</li>
        <li>Check a server’s ports (TCP port monitors) unless you run that server or are authorized to monitor it, or use port checks to probe or scan networks.</li>
        <li>Send alerts to a chat channel, bot or webhook address that you are not authorized to use, or use alerts to send unsolicited or unlawful content to others.</li>
        <li>Publish on a status page anything that is unlawful, infringing, misleading, or that you are not authorized to publish, including another party’s name or marks in a way that suggests their endorsement.</li>
        <li>Conduct denial-of-service attacks, stress tests, or excessive request campaigns.</li>
        <li>Attempt to bypass authentication, access controls, rate limits, or security measures.</li>
        <li>Probe internal networks, private systems, or infrastructure without explicit authorization. Checks from our servers are restricted from reaching private networks, and attempts to get around that restriction are prohibited. Use a private location only to check systems you run or are authorized to monitor.</li>
        <li>Interfere with or impair the operation of any website, network, or service.</li>
        <li>Place credentials, confidential data, or sensitive personal information anywhere in a monitor except its Authentication fields. In particular, do not put secrets in the URL, custom headers, or request body: those are not encrypted and are visible to the other members of your organization.</li>
        <li>Send requests that create, change, or delete data on a system you are not authorized to modify.</li>
        <li>Harass, threaten, defraud, or unlawfully surveil others.</li>
        <li>Circumvent subscription limits, security controls, or access restrictions.</li>
        <li>Reverse engineer or exploit the Service, except where applicable law expressly permits it.</li>
        <li>Use the Service in a manner that violates applicable law or infringes another party’s rights.</li>
      </ul>
      <p>
        <strong>Requests that change data.</strong> Monitors that use the POST, PUT, PATCH, or DELETE methods send that request on every check. You are solely responsible for the effects of the requests
        your monitors send, including requests that create, change, or delete data, and for choosing endpoints that are safe to call repeatedly. To limit misuse, these monitors require a verified email address
        and run at most every five minutes. You authorize us to store the credentials you provide, encrypted, and to use them only to make the checks you configure.
      </p>
      <p>
        We may suspend or restrict monitoring that reasonably appears to violate these Terms, create a security risk, or expose HawkEye or others to material harm. Where reasonably practicable and legally
        permitted, we will provide notice and an opportunity to address the issue.
      </p>

      <h2 id="free-and-paid-plans">5. Free and Paid Plans</h2>
      <p>
        HawkEye offers a free plan and paid subscription plans. Available features, monitor limits, check intervals, and retention periods are described on the pricing page and at checkout. At the time of these Terms:
      </p>
      <ul>
        <li><strong>Free:</strong> up to 5 monitors, checks every 5 minutes, and 7 days of monitoring history.</li>
        <li><strong>Pro:</strong> up to 50 monitors, checks every minute, 90 days of monitoring history, and up to 3 team members (you and up to two invited colleagues).</li>
        <li><strong>Agency:</strong> up to 200 monitors, checks as often as every 30 seconds, 365 days of monitoring history, and up to 5 team members (you and up to four invited colleagues).</li>
      </ul>
      <p>
        Paid plans may check each monitor from several locations, up to the limit shown at checkout. Every plan includes email, chat (Slack, Discord, Microsoft Teams and Telegram), ntfy, PagerDuty and webhook alerts and at least one public status page; the number of status pages depends on the plan, up to the limit shown at checkout. Maintenance windows are included in the Pro and Agency plans. If you move to a plan that does not include maintenance windows, windows you
        already created keep working, but you cannot create new ones.
      </p>
      <p>
        On plans with more than one seat, the owner can invite colleagues by email. People you invite can see and change your workspace’s monitors and see its incidents and uptime data; only the owner manages
        billing, alert recipients, the status page, and the team itself. You are responsible for whom you invite and for what they do in your workspace, and you can remove anyone at any time. An invitation holds a seat until it is accepted or canceled.
        If you move to a plan with fewer seats, existing members keep their access, but you cannot invite anyone new until there is room.
      </p>
      <p>
        Monthly PDF uptime reports for each website are included in the Pro and Agency plans, and the Agency plan lets you put your own name and logo on them. A report is produced from the same check results as your
        dashboard, covers a calendar month in UTC, and is provided for your information: it describes what HawkEye observed and is not a guarantee, warranty, or certification of any website’s availability.
        Reports are emailed only to the owners of your workspace. You decide whether and to whom to forward them, and you are responsible for what you share. You may add only a logo you have the right to use. If you
        move to a plan without branding, your stored logo is kept but not printed.
      </p>
      <p>
        We enforce plan limits through the application. If your account exceeds the limits of a plan (for example, after a downgrade), your existing monitors are kept, but we may prevent you from adding monitors or
        using features reserved for a higher plan until you are within the limits, consistently with the plan terms and applicable law.
      </p>

      <h2 id="subscription-billing-through-stripe">6. Subscription Billing Through Stripe</h2>
      <p>
        Paid subscriptions are processed using Stripe. By purchasing a subscription, you authorize the applicable charges through the payment method you select, subject to the terms presented at checkout.
      </p>

      <h3 id="prices-and-billing-periods">A. Prices and billing periods</h3>
      <p>
        The applicable price, billing interval, currency, taxes, and subscription terms are displayed before you complete your purchase. Current prices, in US dollars, are $19 per month or $190 per year for Pro, and $59 per month or
        $590 per year for Agency. You choose monthly or yearly billing at checkout; a yearly subscription is paid in advance for the whole year. We do not currently offer free
        trials of paid plans.
      </p>

      <h3 id="recurring-payments">B. Recurring payments</h3>
      <p>
        Unless the checkout offer states otherwise, a paid subscription renews automatically for the disclosed billing period until canceled. Before you authorize payment, HawkEye will provide the applicable price, billing
        frequency, renewal terms, and cancellation method as required by law. You authorize recurring charges until your subscription is canceled or otherwise ends. We will not rely on this provision to bypass any consent,
        disclosure, notification, or cancellation requirement imposed by applicable law.
      </p>

      <h3 id="stripe-and-payment-information">C. Stripe and payment information</h3>
      <p>
        Stripe processes payments and supports subscription management. Your payment information is also subject to the applicable terms and privacy disclosures of Stripe and any relevant financial institution or payment
        provider. HawkEye receives billing status, subscription identifiers, and related information needed to administer your account, as described in our <Link to="/privacy">Privacy Policy</Link>. Your card details are
        entered on Stripe’s pages and are not stored by HawkEye.
      </p>

      <h3 id="failed-payments">D. Failed payments</h3>
      <p>
        If a payment fails, Stripe or HawkEye may notify you and Stripe may retry the charge. While a failed payment is being retried, your paid features remain available. If the payment remains unresolved and the subscription is
        ended, your account returns to the Free plan: your existing monitors and data are kept, subject to the Free plan’s limits and retention period. This is subject to applicable law and any required notice or grace period.
      </p>

      <h3 id="taxes">E. Taxes</h3>
      <p>
        Prices are presented with any applicable taxes or additional charges as required by law. You are responsible for taxes applicable to your purchase, except for taxes imposed on HawkEye’s income.
      </p>

      <h3 id="price-changes">F. Price changes</h3>
      <p>
        We may change subscription prices prospectively. We will provide advance notice and obtain any consent required by applicable law before charging a new price. If you do not accept a price change, you may cancel
        before the change takes effect, subject to your rights under applicable law.
      </p>

      <h2 id="cancellation-renewal-and-refunds">7. Cancellation, Renewal, and Refunds</h2>

      <h3 id="cancellation">A. Cancellation</h3>
      <p>
        You may cancel your subscription at any time from the <Link to="/billing">Billing</Link> page in your account, or by contacting <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a>.
        When you cancel, your subscription remains active until the end of your current billing period (for an annual subscription, the end of your prepaid subscription term), it
        does not renew, and you will not be charged for subsequent periods.
      </p>

      <h3 id="automatic-renewal">B. Automatic renewal</h3>
      <p>
        Monthly subscriptions renew automatically each month, and annual subscriptions renew automatically each year, unless canceled before the renewal date. HawkEye will provide
        the disclosures, acknowledgments, renewal reminders, and other notices required by applicable law, within the applicable time frame and through a permitted communication
        method.
      </p>

      <h3 id="refunds">C. Refunds</h3>
      <p>
        <strong>Monthly subscriptions.</strong> HawkEye monthly subscriptions are billed in advance and are generally non-refundable.
      </p>
      <p>
        <strong>Annual subscriptions: 14-day money-back guarantee.</strong> We want you to feel confident choosing HawkEye. New customers purchasing a HawkEye Pro Annual or HawkEye
        Agency Annual subscription are eligible for a full refund if they request cancellation within 14 calendar days of their initial annual purchase. To request a refund, contact{' '}
        <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a> within 14 days of your purchase date. After the 14-day guarantee period, annual subscription payments are generally
        non-refundable, and no prorated refunds will be provided for unused subscription time.
      </p>
      <p>
        <strong>Annual renewals.</strong> If your annual subscription renews unintentionally, you may request a refund within seven calendar days of the renewal charge. We will
        generally approve eligible requests where there has been no material use of the paid service following renewal.
      </p>
      <p>
        <strong>Billing errors and service issues.</strong> HawkEye will correct duplicate or erroneous charges. We may also provide refunds or account credits at our discretion
        when significant service issues prevent customers from using the platform as intended. If you believe you were charged in error, contact us at{' '}
        <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a>.
      </p>
      <p>
        When a refund is granted for a subscription, the subscription ends and your account returns to the Free plan: your existing monitors and data are kept, subject to the Free
        plan’s limits and retention period. Nothing in this policy limits refund, cancellation, or other rights available under applicable law, including any non-waivable statutory
        rights or mandatory refund entitlements.
      </p>
      <p>
        For billing questions, cancellations, or refund requests, contact <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a>.
      </p>

      <h3 id="cancellation-confirmation">D. Cancellation confirmation</h3>
      <p>Where required, HawkEye will provide confirmation of cancellation and disclose the date on which renewal stops and any remaining access ends.</p>

      <h2 id="monitoring-accuracy-and-service-limitations">8. Monitoring Accuracy and Service Limitations</h2>
      <p>
        HawkEye performs periodic checks. Monitoring results are observations made from the Service’s monitoring environment at particular times; they are not a guarantee of how a website will behave for every visitor,
        network, or location.
      </p>
      <p>
        Monitoring may be affected by network conditions, DNS resolution, hosting-provider issues, firewalls, rate limits, third-party outages, configuration errors, or other circumstances outside HawkEye’s control.
      </p>
      <p>
        Certificate expiry information is read from the certificate the monitored address presented to HawkEye during a check. It can differ from what other visitors see (for example, if your site serves different certificates to different locations or hostnames), and HawkEye does not detect revoked or otherwise invalid certificates other than by failing the check. Certificate warnings are a courtesy reminder; you remain responsible for renewing your certificates.
      </p>
      <p>
        Domain expiry dates are read from public domain registries, which differ in what they publish: some do not share expiry dates, some hide them for privacy, and a date can be out of date or wrong. Where HawkEye cannot find a date it says so,
        and that is not a statement that the domain is safe. Domain warnings are a courtesy reminder; you remain responsible for renewing your domains with your registrar.
      </p>
      <p>
        Response checks evaluate the response body (up to its first 1 MB) at the time of the check. A successful check does not prove that a website is free from defects or security vulnerabilities. A failed check does not necessarily establish that a website is unavailable to all visitors.
      </p>
      <p>
        HawkEye cannot guarantee that every outage or performance problem will be detected, that every alert will be delivered immediately, or that all incidents will be correctly classified. You remain responsible for
        investigating monitoring results and taking appropriate action.
      </p>
      <p>
        Unless a separate written agreement expressly provides otherwise, the Service is provided on a best-effort basis, has no service-level commitment, and is not intended to be an emergency-response system, a
        safety-critical monitoring system, or a substitute for your own operational and security controls.
      </p>

      <h2 id="alerts-maintenance-windows-and-status-pages">9. Alerts, Maintenance Windows, and Status Pages</h2>

      <h3 id="alerts-and-notifications">A. Alerts and notifications</h3>
      <p>
        You may configure the Service to send notifications about incidents, recovery events, and approaching certificate and domain expiry to email addresses, to a Slack, Discord or Microsoft Teams channel through a webhook address that app gives you, to a Telegram chat
        through our bot or one you create, to an ntfy topic on ntfy.sh or on a server you run, to a PagerDuty service through its integration key, and to a webhook address of your choice. SMS is not currently available. You are responsible for providing valid destinations, confirming email addresses as the Service requires,
        keeping your notification settings current, and for the systems that receive webhooks, including verifying the signature we send and handling repeated deliveries.
      </p>
      <p>
        A chat or webhook address, a Telegram bot token, an ntfy topic name or access token, and a PagerDuty integration key, is a credential. Keep it confidential: anyone who has it may be able to post to your channel or to send requests to your endpoint pretending to be HawkEye. We store these addresses
        encrypted, but you are responsible for revoking and replacing any that you believe have been exposed. Chat services, ntfy servers, PagerDuty and your own endpoints are third-party systems outside HawkEye’s control, and their terms apply to your use of them.
      </p>
      <p>
        Alerts may be delayed, filtered, rejected, rate-limited, duplicated, or interrupted by systems outside HawkEye’s control, including email providers, chat services, and your own servers. We retry failed deliveries for a limited
        time and then stop. You should not rely on any single alert as your sole means of detecting or responding to a critical event.
      </p>

      <h3 id="maintenance-windows">B. Maintenance windows</h3>
      <p>
        During a maintenance window you schedule, the Service continues to run checks and record them, but does not open incidents, send alerts, or change a monitor’s status for the monitors the window covers, and excludes
        those checks from uptime figures. You are responsible for the times, repeat settings, and monitors you select. We do not alert you to problems that occur during a window. If a monitor is still unavailable when a window ends,
        alerting resumes only after the Service’s normal confirmation checks. Repeating windows run at fixed 24-hour or 7-day intervals in UTC and do not adjust for daylight saving time.
      </p>

      <h3 id="public-status-pages">C. Public status pages</h3>
      <p>
        If you publish a status page, the information described in the Privacy Policy becomes visible to anyone with its address. You are solely responsible for what you publish and for choosing the monitors and names shown.
        You may add to a status page only a logo, name, or link you have the right to use; if a page shows a client’s brand, you are responsible for having their permission. Status pages are generated automatically from check results, which are periodic and may be incomplete, delayed, or wrong. A status page is not a guarantee, certification, or statement by HawkEye about the availability of
        your services, and you should not present it as one. We may unpublish or remove a status page that violates these Terms.
      </p>

      <h2 id="data-monitoring-history-and-retention">10. Data, Monitoring History, and Retention</h2>
      <p>
        You retain any rights you have in information and content that you submit to the Service. You grant HawkEye permission to process that information as reasonably necessary to provide, secure, and maintain the Service,
        administer your account, and comply with applicable law.
      </p>
      <p>HawkEye stores monitoring results, response-time measurements, incident records, and related information for the period included in your subscription plan:</p>
      <ul>
        <li>Free: 7 days.</li>
        <li>Pro: 90 days.</li>
        <li>Agency: 365 days.</li>
      </ul>
      <p>
        For a monitor checked more often than once a minute, the details of each individual check are kept for 30 days, and its hourly totals for the
        period above.
      </p>
      <p>
        Older history is deleted automatically. If you move to a plan with a shorter period, history older than the new period is removed. If your subscription ends, your account returns to the Free plan and Free plan
        retention applies. You can export your data and delete your account at any time from your account page; deletion is immediate and described in the <Link to="/privacy">Privacy Policy</Link>.
      </p>
      <p>
        HawkEye may retain billing, security, support, and other records for different periods where reasonably necessary for legitimate business purposes or required by law. Your use of the Service is also subject to
        the HawkEye <Link to="/privacy">Privacy Policy</Link>, which describes how personal information is handled.
      </p>

      <h2 id="intellectual-property">11. Intellectual Property</h2>
      <p>
        The Service, including its software, design, branding, text, graphics, and other materials provided by HawkEye, is owned by HawkEye or its licensors and is protected by applicable intellectual-property laws.
      </p>
      <p>
        Subject to these Terms and payment of applicable subscription fees, HawkEye grants you a limited, non-exclusive, non-transferable, revocable license to access and use the Service for its intended purpose during your
        permitted use of the Service.
      </p>
      <p>
        You may not copy, distribute, resell, sublicense, or create derivative works from the Service except as expressly authorized by HawkEye or permitted by applicable law. You may not use HawkEye’s name, logos, or
        other branding in a way that implies endorsement or affiliation without prior written permission.
      </p>

      <h3 id="agent-software">Agent software</h3>
      <p>
        Some features, such as private locations, require you to install software that HawkEye provides (the “Agent”). The Agent is proprietary software. HawkEye publishes its source code so that you can inspect it;
        publishing it grants no rights beyond those in this section, and all intellectual-property rights in the Agent remain with HawkEye.
      </p>
      <p>
        Subject to these Terms, while your subscription includes such a feature, HawkEye grants you a limited, non-exclusive, non-transferable, non-sublicensable, revocable license to download, install, and run copies of
        the Agent as HawkEye provides it, or built without modification from source code HawkEye publishes for a released version, on systems you control or are authorized to use, only to use the Service for your
        organization. You may not modify, distribute, sell, sublicense, or otherwise commercially exploit the Agent, or use it with any service other than HawkEye, without HawkEye’s prior written permission. The Agent
        includes third-party components licensed under their own terms, listed in the notices provided with it; nothing in these Terms limits your rights under those licenses.
      </p>
      <p>
        The Agent connects to the systems you configure it to check. You are responsible for its configuration, including what it is allowed to reach, for your authority to monitor those systems (<a href="#your-authority-to-monitor-websites">Section 4</a>), and for
        use of the Agent by your personnel and anyone you allow to install it. When the feature is no longer included in your plan or your subscription ends, you must stop running the Agent.
      </p>
      <p>
        HawkEye will use commercially reasonable efforts to address identified security vulnerabilities affecting the Agent, publish security updates when appropriate, and notify affected customers of material
        vulnerabilities that HawkEye becomes aware of. The Agent is part of the Service for the purposes of <a href="#disclaimer-of-warranties">Sections 15</a> (Disclaimer of Warranties) and <a href="#limitation-of-liability">16</a> (Limitation of Liability).
      </p>

      <h2 id="feedback">12. Feedback</h2>
      <p>
        If you provide suggestions, ideas, or feedback about the Service, you grant HawkEye permission to use that feedback to improve or develop the Service without compensation or restriction, except where prohibited by
        law. This provision does not transfer ownership of your pre-existing intellectual property.
      </p>

      <h2 id="third-party-services">13. Third-Party Services</h2>
      <p>
        The Service relies on or links to third-party services, including Stripe and infrastructure and email providers. HawkEye does not control all third-party systems and is not responsible for their independent terms,
        policies, or availability, except to the extent applicable law provides otherwise. Your use of third-party services may be subject to separate agreements between you and the relevant provider.
      </p>

      <h2 id="suspension-and-termination">14. Suspension and Termination</h2>
      <p>You may stop using the Service at any time and cancel paid subscriptions in accordance with <a href="#cancellation-renewal-and-refunds">Section 7</a>.</p>
      <p>
        HawkEye may suspend or terminate access if reasonably necessary to address a material breach of these Terms, nonpayment, fraud, abuse, security threats, unlawful activity, or a risk to the Service or its users.
        Where reasonably practicable and legally permitted, we will provide notice and a reasonable opportunity to resolve the issue before taking action. We may act immediately when necessary to address urgent security
        risks, unlawful conduct, or material harm.
      </p>
      <p>
        We may discontinue or materially change the Service, subject to applicable law and any contractual commitments that apply to your subscription. If we discontinue a paid feature or the Service in a manner that
        materially affects a paid subscription, we will address any applicable notice, refund, or other obligations required by law or the relevant offer.
      </p>
      <p>
        Upon termination, your access to the Service may end. Data handling and retention are governed by the Privacy Policy, the applicable plan terms, and any mandatory legal requirements.
      </p>

      <h2 id="disclaimer-of-warranties">15. Disclaimer of Warranties</h2>
      <p>
        To the maximum extent permitted by applicable law, the Service is provided on an “as is” and “as available” basis. HawkEye disclaims warranties that the law permits it to disclaim, including implied warranties of
        merchantability, fitness for a particular purpose, and non-infringement.
      </p>
      <p>
        HawkEye does not warrant that the Service will be uninterrupted, error-free, completely secure, or capable of detecting every incident. Nothing in these Terms excludes a warranty or consumer right that cannot
        lawfully be excluded.
      </p>

      <h2 id="limitation-of-liability">16. Limitation of Liability</h2>
      <p>
        To the maximum extent permitted by applicable law, HawkEye will not be liable for indirect, incidental, special, consequential, exemplary, or punitive damages, or for loss of profits, revenue, business
        opportunities, goodwill, data, or business interruption arising from or related to your use of or inability to use the Service.
      </p>
      <p>To the maximum extent permitted by applicable law, HawkEye’s aggregate liability for claims arising out of or relating to the Service or these Terms will not exceed the greater of:</p>
      <ol>
        <li>The total subscription fees you paid to HawkEye for the Service during the twelve months immediately preceding the event giving rise to the claim; or</li>
        <li>US $100.</li>
      </ol>
      <p>This limitation applies to the extent permitted by law and does not limit liability that cannot lawfully be limited or excluded. It does not affect any non-waivable consumer rights.</p>

      <h2 id="indemnification">17. Indemnification</h2>
      <p>
        To the extent permitted by applicable law, you agree to be responsible for third-party claims, losses, and reasonable costs arising from your unlawful use of the Service, your unauthorized monitoring of
        third-party systems, or your material breach of these Terms.
      </p>
      <p>
        This provision does not require you to indemnify HawkEye for losses caused by HawkEye’s own conduct where such indemnification would be unlawful or unenforceable.
      </p>

      <h2 id="governing-law-and-disputes">18. Governing Law and Disputes</h2>
      <p>
        These Terms are governed by the laws of the <strong>Commonwealth of Pennsylvania, United States</strong>, without regard to conflict-of-law principles, except where mandatory law requires otherwise.
      </p>
      <p>
        Subject to any non-waivable rights or mandatory jurisdictional rules, disputes arising from these Terms or the Service will be brought in the state or federal courts located in the Commonwealth of Pennsylvania, and
        the parties consent to the jurisdiction of those courts.
      </p>
      <p>Nothing in this section prevents a consumer from bringing a claim in a forum where applicable law gives that consumer a non-waivable right to do so.</p>

      <h2 id="changes-to-these-terms">19. Changes to These Terms</h2>
      <p>
        We may update these Terms to reflect changes in the Service, our business, or applicable law. We will update the “Last updated” date when changes are made. Where a change is material or applicable law requires it,
        we will provide appropriate notice, for example by email or through the Service, before it takes effect, and obtain any required consent. Continued use of the Service will not substitute for consent where consent is
        legally required.
      </p>

      <h2 id="general-provisions">20. General Provisions</h2>
      <p>If any provision of these Terms is found unenforceable, the remaining provisions will remain in effect to the extent permitted by law.</p>
      <p>Our failure to enforce a provision does not waive our right to enforce it later.</p>
      <p>
        You may not transfer your rights or obligations under these Terms without our prior written consent, except where applicable law provides otherwise. HawkEye may transfer its rights and obligations as part of a
        merger, reorganization, or transfer of the relevant business, subject to applicable law.
      </p>
      <p>
        These Terms, together with the applicable plan details, checkout terms, and <Link to="/privacy">Privacy Policy</Link>, form the agreement governing your use of the Service. If a separate written agreement signed by
        HawkEye expressly conflicts with these Terms, that written agreement will control to the extent of the conflict.
      </p>
      <p>Nothing in these Terms creates a partnership, agency, employment, or joint-venture relationship between you and HawkEye.</p>
      <p>
        You may not access, download, use, export, or re-export the Service in violation of applicable US export control and sanctions laws and regulations. You represent that you are not located in, ordinarily
        resident in, or organized under the laws of a country or territory subject to comprehensive US sanctions, and that you are not a prohibited or restricted party under applicable sanctions or export control
        laws. You may not use the Service for any prohibited end use.
      </p>

      <h2 id="contact">21. Contact</h2>
      <p>Questions about these Terms, subscriptions, or the Service can be sent to:</p>
      <p>
        <strong>HawkEye Observer</strong><br />
        Email: <a href={`mailto:${SUPPORT}`}>{SUPPORT}</a><br />
        Contact form: <Link to="/contact">hawkeye.observer/contact</Link>
      </p>
    </>
  )
}

const PRIVACY: Article = { path: '/privacy', title: 'HawkEye Privacy Policy', summary: '', body: Privacy }
const TERMS: Article = { path: '/terms', title: 'HawkEye Terms and Conditions', summary: '', body: Terms }

export function PrivacyPage() {
  return <LegalPage doc={PRIVACY} effective="October 14, 2026" updated="December 26, 2026" />
}

export function TermsPage() {
  return <LegalPage doc={TERMS} effective="October 14, 2026" updated="December 26, 2026" />
}
