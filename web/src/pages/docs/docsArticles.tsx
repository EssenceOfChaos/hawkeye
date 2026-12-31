import { Link } from 'react-router'
import { Callout } from '../../components/Callout'
import { CodeBlock } from '../../components/CodeBlock'
import { CodeTab, CodeTabs } from '../../components/CodeTabs'

const PING = 'https://hawkeye.observer/ping/<your-token>'

/** A code example with a copy button (CodeBlock). */
export function Code({ children }: { children: string }) {
  return <CodeBlock>{children}</CodeBlock>
}

export function GettingStarted() {
  return (
    <>
      <p>
        HawkEye watches your websites, APIs, scheduled jobs and DNS records and tells you when something goes wrong, before your customers notice. This page gets
        you from a new account to your first alert in a few minutes.
      </p>
      <h2 id="account">1. Create your account</h2>
      <p>
        <Link to="/register">Sign up free</Link> with your email address, or choose <strong>Continue with Google</strong>,{' '}
        <strong>Continue with GitHub</strong> or <strong>Continue with X</strong>. The Free plan needs no card. With an email address, verify it when the
        message arrives: until you do, HawkEye can’t alert you. If something is already down when you verify it, you get that alert then. Google, GitHub and X have already verified theirs. You can use any of them to sign in later, and add or remove them under <strong>Account</strong> →{' '}
        <strong>Sign-in methods</strong>.
      </p>
      <h2 id="monitor">2. Add a monitor</h2>
      <p>
        The quickest start is <strong>Set up from your domain</strong> (on the dashboard and the <strong>Monitors</strong> page). Enter your domain and
        HawkEye looks at your site from the outside and suggests monitors: your home page, a health endpoint such as <code>/healthz</code> if it has one, an
        API on an <code>api.</code> subdomain, and your email’s MX records. Untick any you don’t want; nothing is added until you confirm.
      </p>
      <p>
        If you checked your site on our home page and chose <strong>Keep watching this
        site</strong>, this page opens with the suggestions ready.
      </p>
      <Callout>
        If you use Claude Code, <Link to="/docs/claude#setup">HawkEye’s plugin</Link> goes further: it reads your repository, finds your cron jobs and
        scheduled tasks, and adds a heartbeat for each one.
      </Callout>
      <p>To add one yourself, choose <strong>Add monitor</strong> on the <strong>Monitors</strong> page, then pick what to watch:</p>
      <ul>
        <li>
          <strong>Website or API.</strong> Enter its address. HawkEye requests it on a schedule (every 5 minutes on Free, every minute on Pro, as often as every 30 seconds on Agency)
          and opens an incident when the failure is confirmed: a failed check is checked again 15 seconds later, so a single blip never alerts anyone.
        </li>
        <li>
          <strong>Cron job.</strong> Your job or scheduled task pings HawkEye each time it runs, and HawkEye tells you when a ping is late or the job
          reports a failure. See <Link to="/docs/cron-job-monitoring">Heartbeat monitoring</Link>.
        </li>
        <li>
          <strong>DNS record.</strong> HawkEye looks up a record on a schedule and tells you when it disappears or stops matching the value you expect.
          See <Link to="/docs/dns-monitoring">DNS monitoring</Link>.
        </li>
      </ul>
      <p>For a website or API, you can also:</p>
      <ul>
        <li>accept several status codes (such as 200 and 401, or any 2xx)</li>
        <li>check for words on the page (exactly, or with “Ignore case” ticked, in any capitals)</li>
        <li>check JSON values (see <a href="#json-checks">Checking what an API returns</a>)</li>
        <li>send headers or authentication</li>
        <li>get warned about slow responses</li>
        <li>send a trace context header so each check shows up in your tracing tool</li>
      </ul>
      <p>
        The form starts with what you need: the name, the address, how often to check and from where, and tags. Everything else keeps a sensible
        default and is in four sections, each with a one-line summary of what is set:
      </p>
      <ul>
        <li><strong>Request</strong>: method, headers, authentication.</li>
        <li><strong>What counts as up</strong>: page content, status code, JSON checks and a test request.</li>
        <li><strong>Alerts</strong>: slow responses, re-checks, alert delays, flapping and quiet hours.</li>
        <li><strong>Advanced</strong>: tracing and failure details.</li>
      </ul>
      <p>Every monitor counts toward your plan’s monitor limit, whichever kind it is.</p>
      <h3 id="import-api">Add an API from a cURL command or an API file</h3>
      <p>For an API, choose <strong>Paste a cURL command</strong>: paste one from your API docs, a terminal or your browser’s developer tools (Copy as cURL), and HawkEye fills in the address, method, headers, body and authentication.</p>
      <p>It is read in your browser, and a token it finds goes into the encrypted authentication field rather than a plain header.</p>
      <p>Have an OpenAPI (3.x) or Swagger (2.0) file, or a Postman collection (v2.1)? Choose <strong>Quick Setup</strong>, then <strong>Import from OpenAPI or Postman</strong>, on the{' '} <strong>Monitors</strong> page: HawkEye lists a check for each endpoint, with health endpoints and endpoints that read data ticked.</p>
      <ul>
        <li>Each checks the status code, and from an OpenAPI spec also the fields it marks as required.</li><li>From a collection, its variables, auth and saved example responses are used, and you type the value of any variable the collection leaves empty, such as <code>{'{{baseUrl}}'}</code>.</li>
        <li>Endpoints that change data are listed but not ticked.</li><li>Enter credentials once, fill in any values a path needs (such as a real ID), and add them; they’re tagged with the API’s name so you can filter, pause or remove them together.</li>
      </ul>
      <h2 id="alerts">3. Decide who hears about it</h2>
      <p>
        Your own email address receives alerts from the start. On the <strong>Alerts</strong> page you can add more email addresses and connect
        Slack, Microsoft Teams, Discord, Telegram, ntfy or a webhook, then send a test alert to make sure it arrives. See <Link to="/docs/alerts">Alerts</Link>{' '}
        for routing alerts by client, alert delays and quiet hours.
      </p>
      <h2 id="share">4. Share the status (optional)</h2>
      <ul>
        <li><strong>Status pages</strong> show visitors which of your services are up, without revealing their addresses or error details. During an incident, post updates from the <strong>Incidents</strong> page to tell them what is happening. On Pro and Agency, the owner can turn on AI-drafted updates there: a <strong>Draft with AI</strong> button writes a first draft for you to edit before posting.</li>
        <li><strong>Uptime badges</strong> put a live uptime figure on a website or in a README. Turn one on from a monitor’s page and copy the code: HTML for a website (in WordPress, Squarespace, Wix, Webflow or Shopify, use a “Custom HTML” or “Embed” block) or Markdown for a README. It shows the last 30 days (7 on Free) and whether the site is up now, never the monitor’s name or address. Turning it off removes it everywhere.</li>
        <li><strong>Monthly PDF reports</strong> (Pro and Agency) summarize each site’s uptime for clients or managers.</li>
      </ul>
      <h2 id="monitor-menu">Copying a monitor and starting fresh</h2>
      <p>
        Each monitor’s ⋯ menu has the everyday changes. <strong>Clone</strong> copies a monitor, secrets included, as a paused copy to adjust before
        you resume it. <strong>Reset stats</strong> starts its uptime, charts, reports and public pages from now, after you point it at a new site.
        Nothing is deleted, and <strong>Restore earlier history</strong> on the monitor’s page brings the old figures back.
      </p>
      <h2 id="json-checks">Checking what an API returns</h2>
      <p>
        An API can answer 200 and still be unhealthy. Under <strong>Response checks</strong>, a JSON check reads a value at a path such as{' '}
        <code>database.status</code> or <code>data.items[0].state</code> and checks that it equals, doesn’t equal or contains something, exists, or, for
        numbers, is greater than, at least, less than or at most a number: <code>queue_size</code> is at most <code>500</code>, for example.
      </p>
      <p>
        You don’t have to type paths. Choose <strong>Send test request</strong> and HawkEye sends the request once and shows the response. Click a field
        to add a check for it, then change the value or comparison if you need to. The test shows whether each check passes. Nothing is saved until you
        save the monitor, and the response is never stored.
      </p>
      <h2 id="certificates">SSL certificates and domains</h2>
      <p>
        HTTPS monitors also watch their site’s SSL certificate and warn you 30, 14, 7 and 1 days before it expires. The <strong>Domains</strong> page warns
        you before a domain registration lapses. HawkEye looks the date up with the domain’s registry once a day; some registries don’t share it or
        hide it for privacy, and those domains show <strong>Expiry unavailable</strong>. A certificate is checked for the monitored address only, so
        other host names need their own monitor.
      </p>
      <h2 id="locations">Checking from several locations</h2>
      <p>
        On paid plans, pick the locations for each monitor. HawkEye checks from all of them and opens an incident only when most see a failure, so a
        problem at one location is not a false alarm. The monitor’s page shows how each location sees your site. Free monitors are checked from the
        primary location. To check services inside your own network, see <Link to="/docs/private-locations">Private locations</Link>.
      </p>
      <h2 id="two-factor">Two-factor sign-in</h2>
      <p>
        On every plan, turn on two-factor sign-in (2FA) under <strong>Account</strong> and HawkEye asks for a code from an authenticator app (such as 1Password, Google
        Authenticator or Authy) after your password. Keep the recovery codes in case you lose your phone. On a team, the owner can require it for
        everyone; members who don’t use it yet are emailed and have 7 days to set it up.
      </p>
      <h2 id="timings">Where the time goes</h2>
      <p>
        Every website and API check is timed in four parts, shown under the response-time chart on the monitor’s page as an average for the period,
        and for each check in its history:
      </p>
      <ul>
        <li><strong>DNS lookup</strong>: finding the server’s address. Slow here points to your DNS provider.</li>
        <li><strong>Connect</strong>: opening the connection. Slow here points to the network or a server far from the visitor.</li>
        <li><strong>TLS handshake</strong>: setting up HTTPS. Slow here points to the server’s certificate setup or an overloaded server.</li>
        <li>
          <strong>Server wait</strong> (time to first byte): from sending the request to the first byte of the answer. This is mostly your
          application’s own work, such as rendering a page or querying a database.
        </li>
      </ul>
      <p>
        With redirects, each part is added up over every hop, and the number of redirects is shown. Multi-step API checks show the parts for each step.
      </p>
      <h2 id="tracing">Tracing</h2>
      <p>
        If your site or API uses distributed tracing (OpenTelemetry, Jaeger, Grafana Tempo, Honeycomb, Datadog and others), turn on{' '}
        <strong>Send a trace context header with each check</strong> in the monitor’s <strong>Advanced</strong> section. Each check then sends a
        W3C <code>traceparent</code> header with a new trace ID, so the request shows up in your tracing tool. A multi-step API check sends one
        trace per run, with each step as its own span.
      </p>
      <p>
        Add a <strong>Trace link</strong>, such as <code>https://jaeger.example.com/trace/{'{trace_id}'}</code>, and the check history, the
        incident’s <Link to="/docs/alerts#snapshot">What HawkEye saw</Link> and outage alerts link straight to the trace of the check that failed.
        HawkEye only shows the link; it never opens it, so it works for a tracing tool on your private network too. Without a link, they show the
        trace ID to search for.
      </p>
      <p>
        On the Pro and Agency plans, HawkEye can also send its own spans for each check (the request and its DNS, connect, TLS and server time) to
        your OpenTelemetry endpoint. See <Link to="/docs/jaeger-monitoring#send-hawkeye-spans">Send HawkEye’s spans to your tracing</Link>.
      </p>
    </>
  )
}

export function HeartbeatMonitoring() {
  return (
    <>
      <p>
        Backups, invoice runs, data imports, queue workers and other scheduled jobs tend to fail silently: nothing is down, the job just quietly
        stops. A heartbeat monitor turns that around. Each time your job finishes, it requests a secret ping address. If a ping does not arrive in
        time, or the job reports that it failed, HawkEye opens an incident and alerts you like it does for a website that is down.
      </p>
      <p>Heartbeat monitors are available on every plan, including Free, and count toward your plan’s monitor limit like any other monitor.</p>

      <h2 id="create">Create a heartbeat monitor</h2>
      <ol>
        <li>On the <strong>Monitors</strong> page choose <strong>Quick Setup</strong>, then <strong>Monitor a cron job</strong> (or <strong>Add monitor</strong>, then <strong>Cron job</strong>).</li>
        <li>Name it after the job, for example “Nightly database backup”.</li>
        <li>
          Choose how the job runs. <strong>On a schedule</strong> takes the job’s cron expression, such as <code>0 9 * * 1-5</code>, and the time zone
          its scheduler uses, and lists the next runs so you can check it. <strong>Every so often</strong> takes a period instead: 1 day for a nightly
          job, 1 hour for an hourly one. Either can be as often as every minute, on every plan including Free.
        </li>
        <li>
          Set the <strong>Grace time</strong>: how late a ping may be before it counts as missed. Allow for the job’s usual run time and a little more.
          It can be from 1 minute to 7 days.
        </li>
        <li>Save. The monitor’s page shows its ping address and examples to copy.</li>
      </ol>
      <p>
        A new heartbeat waits for its first ping and never alerts before then, so you can set up the job at your own pace. From the first ping on, a
        ping is due at the next scheduled run (or one period after the last ping), plus the grace time.
      </p>

      <h3 id="schedules">Cron schedules and time zones</h3>
      <p>
        A schedule uses the same five fields as a crontab or a Kubernetes CronJob: minute, hour, day of month, month and day of week, with names
        (<code>MON</code>, <code>JAN</code>), ranges, lists and steps. <code>@hourly</code>, <code>@daily</code>, <code>@weekly</code>,{' '}
        <code>@monthly</code> and <code>@yearly</code> work too. Pick the time zone the job’s scheduler uses; leave it at UTC for GitHub Actions and most cloud schedulers.
      </p>
      <p>
        To build an expression, or check what one means first, use the free{' '}
        <Link to="/tools/cron-expression-explainer">cron expression generator</Link>: it reads cron the same way.
      </p>
      <ul>
        <li>A weekday job isn’t expected on weekends. If Friday’s run is missed, the next one is due Monday.</li>
        <li>
          Daylight saving is followed. When clocks go back, a job at a fixed hour is expected once, as cron runs it; when they go forward, a run in the
          skipped hour isn’t expected that day.
        </li>
        <li>A ping up to 30 seconds before its scheduled time, from a server whose clock runs a little fast, counts for that run.</li>
      </ul>

      <h2 id="ping">Send pings</h2>
      <p>Request the ping address when the job has finished successfully. GET, HEAD and POST all work, and no login or headers are needed.</p>
      <Code>{`# crontab: run the backup at 02:00, then ping HawkEye if it succeeded
0 2 * * * /usr/local/bin/backup.sh && curl -fsS -m 10 --retry 5 -o /dev/null ${PING}`}</Code>
      <p>
        <code>-m 10</code> stops curl from hanging, and <code>--retry 5</code> makes it try again if the network hiccups, so one lost request is not
        mistaken for a missed run.
      </p>

      <h3 id="failures">Report failures too</h3>
      <p>
        Waiting for a missed ping tells you about a failure only after the grace time. If the job can tell when it failed, report it straight away and
        HawkEye alerts at once:
      </p>
      <ul>
        <li><code>/ping/&lt;token&gt;/fail</code> reports a failure.</li>
        <li><code>/ping/&lt;token&gt;/&lt;exit status&gt;</code> reports the job’s exit status: <code>0</code> is success, <code>1</code> to <code>255</code> a failure.</li>
      </ul>
      <Code>{`# Always ping, with the backup's exit status (0 = success)
0 2 * * * /usr/local/bin/backup.sh; curl -fsS -m 10 --retry 5 -o /dev/null ${PING}/$?`}</Code>

      <h3 id="run-times">Time each run</h3>
      <p>
        Ping <code>/ping/&lt;token&gt;/start</code> when the job begins, and the usual ping when it ends. HawkEye then records how long each run took,
        shows it as the monitor’s <strong>Average run time</strong> chart and in the ping log, and alerts when a run starts but doesn’t finish in
        time: the grace time by default, or the limit you set under <strong>Advanced</strong> on the monitor’s form.
      </p>
      <Code>{`# Start, run the backup, then report its exit status
0 2 * * * curl -fsS -m 10 --retry 5 -o /dev/null ${PING}/start; /usr/local/bin/backup.sh; curl -fsS -m 10 --retry 5 -o /dev/null ${PING}/$?`}</Code>
      <p>
        The start counts as checking in, so a long job is never called late while it runs. A job that is down stays down until a run finishes. If a
        run does go over its limit, the incident resolves when the job finally reports, but that run isn’t timed.
      </p>

      <h3 id="output">Send the job’s output</h3>
      <p>
        The body of a POST is kept with the ping (the first 1,000 characters) and shown in the monitor’s ping log, which is handy for seeing why a
        run failed without logging in to the server.
      </p>
      <Code>{`#!/bin/sh
output=$(/usr/local/bin/backup.sh 2>&1)
status=$?
printf '%s' "$output" | tail -c 1000 | curl -fsS -m 10 --retry 5 -o /dev/null --data-binary @- ${PING}/$status`}</Code>

      <h3 id="examples">Other schedulers and languages</h3>
      <p><strong>systemd timer</strong>: add to the service the timer starts.</p>
      <Code>{`[Service]
ExecStart=/usr/local/bin/backup.sh
ExecStartPost=/usr/bin/curl -fsS -m 10 --retry 5 -o /dev/null ${PING}`}</Code>
      <p><strong>Kubernetes CronJob</strong>: ping after the job’s command.</p>
      <Code>{`command: ["/bin/sh", "-c", "/app/report.sh && wget -q -T 10 -O /dev/null ${PING}"]`}</Code>
      <p><strong>GitHub Actions</strong> (scheduled workflow): add two final steps.</p>
      <Code>{`- name: Ping HawkEye
  if: success()
  run: curl -fsS -m 10 --retry 5 -o /dev/null ${PING}
- name: Report the failure to HawkEye
  if: failure()
  run: curl -fsS -m 10 --retry 5 -o /dev/null ${PING}/fail`}</Code>
      <p><strong>Windows Task Scheduler / PowerShell</strong></p>
      <Code>{`C:\\Jobs\\Export.ps1
Invoke-RestMethod -Uri "${PING}" -TimeoutSec 10`}</Code>
      <p><strong>Python</strong></p>
      <Code>{`import urllib.request
urllib.request.urlopen("${PING}", timeout=10)`}</Code>
      <p><strong>Node.js</strong> (18 or later)</p>
      <Code>{`await fetch("${PING}", { signal: AbortSignal.timeout(10_000) })`}</Code>

      <h3 id="elixir">Elixir and Oban</h3>
      <p>
        The open-source <a href="https://github.com/EssenceOfChaos/hawk_eye">hawk_eye</a> package reports Oban workers for you. It listens to Oban’s
        telemetry events, so the workers themselves don’t change. Add <code>{'{:hawk_eye, "~> 0.2"}'}</code> to your dependencies, create a heartbeat
        monitor for each scheduled worker, and map each worker to its monitor’s ping address:
      </p>
      <Code>{`# config/runtime.exs
if config_env() == :prod do
  config :hawk_eye,
    oban: [
      workers: %{
        MyApp.Workers.NightlyReport => System.get_env("HAWKEYE_NIGHTLY_REPORT")
      }
    ]
end`}</Code>
      <ul>
        <li>A job that succeeds sends a success ping, with how long it took.</li>
        <li>A failure that Oban will retry sends nothing, so an error that fixes itself alerts nobody.</li>
        <li>
          A failure on the job’s last attempt, or a job the worker discards, reports a failure. The error message appears in the monitor’s ping log;
          job arguments are never sent.
        </li>
      </ul>
      <p>
        To <a href="#run-times">time each run</a>, add <code>report_start: true</code> to the <code>oban</code> config: each attempt then reports when it
        starts. A retried job starts again on each attempt, so give the monitor a maximum run time that covers the retries’ backoff.
      </p>
      <p>For Quantum jobs, GenServer timers or release tasks, wrap the work instead (<code>start: true</code> times each run):</p>
      <Code>{`HawkEye.track(System.get_env("HAWKEYE_CLEANUP"), fn -> MyApp.Cleanup.run() end, start: true)`}</Code>
      <p>
        More on the <Link to="/elixir">Elixir page</Link> and in the <a href="https://hexdocs.pm/hawk_eye">package documentation</a>.
      </p>

      <h2 id="alerts">What happens when a ping is missed</h2>
      <ul>
        <li>
          When the deadline passes, HawkEye records a missed run and opens an incident. The incident starts at the deadline, and your alert channels
          are told that the job did not check in on time.
        </li>
        <li>A failure ping opens an incident at once, with the exit status if you sent one.</li>
        <li>A run that pinged <code>/start</code> and doesn’t finish within its limit opens an incident saying it didn’t finish in time.</li>
        <li>The next successful ping resolves the incident, and you get one recovery message.</li>
        <li>
          Everything you have set up for alerts applies: <Link to="/docs/alerts">routing by tag</Link>, alert delay, quiet hours and maintenance
          windows.
        </li>
      </ul>
      <p>
        Uptime for a heartbeat is the share of expected runs that pinged successfully: each ping counts as a success, and each missed period or failure
        ping as a failure. It appears on the monitor’s page, status pages, uptime badges and reports like any monitor’s uptime.
      </p>

      <h2 id="details">Good to know</h2>
      <ul>
        <li>
          <strong>Pausing.</strong> While a heartbeat is paused, pings are logged but change nothing. When you resume it, the job has until its next
          run, plus the grace time, to ping before it can be called missed.
        </li>
        <li>
          <strong>Changing the schedule, period or grace time</strong> moves the next deadline, counted from the last ping. A run in progress keeps
          its own deadline.
        </li>
        <li>
          <strong>If HawkEye itself was unreachable</strong>, a ping your job sent at that moment could have been lost. HawkEye never blames your job
          for that: after any interruption on our side, each heartbeat gets until its next run and its grace time before a ping can be called
          missed, and a run in progress gets its full limit again.
        </li>
        <li><strong>Ping log.</strong> The last 100 pings are kept, with their time, result, source address, user agent and any output sent.</li>
        <li><strong>Rate limit.</strong> A ping address accepts about one ping a second, far more than any schedule needs.</li>
        <li>
          <strong>Keep the address private.</strong> Anyone who has it can report that your job ran. If it leaks, use <em>Get a new ping address</em>{' '}
          on the monitor’s page; the old address stops working at once.
        </li>
      </ul>
      <h3 id="answers">What the ping address answers</h3>
      <table className="doc-table">
        <thead><tr><th>Response</th><th>Meaning</th></tr></thead>
        <tbody>
          <tr><td><code>200 OK</code></td><td>The ping was recorded (or logged only, if the monitor is paused).</td></tr>
          <tr><td><code>404</code></td><td>No heartbeat monitor has that address: check it, or the monitor was deleted or given a new address.</td></tr>
          <tr><td><code>429</code></td><td>Too many pings to this address in a short time. Wait a few seconds.</td></tr>
        </tbody>
      </table>
    </>
  )
}

export function JaegerMonitoring() {
  return (
    <>
      <p>
        Jaeger shows what happened inside your services; HawkEye watches them from outside. Used together, an outage alert opens the trace of the
        request that failed, and you hear about it when Jaeger itself stops working.
      </p>

      <h2 id="trace-links">Open a failed check’s trace in Jaeger</h2>
      <ol>
        <li>Edit a website, API or multi-step monitor and open its <strong>Advanced</strong> section.</li>
        <li>Turn on <strong>Send a trace context header with each check</strong>.</li>
        <li>
          In <strong>Trace link</strong>, enter your Jaeger UI’s trace address with <code>{'{trace_id}'}</code> where the ID goes, such as{' '}
          <code>{'https://jaeger.example.com/trace/{trace_id}'}</code>. The UI listens on port 16686 unless you have changed it.
        </li>
      </ol>
      <p>
        Each check then sends a W3C <code>traceparent</code> header with a new trace ID, marked as sampled, so services that follow their caller’s
        sampling decision (the OpenTelemetry SDKs’ default) keep the trace. A multi-step API check sends one trace per run, with each step as its own
        span. The check history, the incident’s <Link to="/docs/alerts#snapshot">What HawkEye saw</Link> and outage alerts by email, chat, PagerDuty and
        webhook then link straight to the trace of the check that failed.
      </p>
      <p>
        HawkEye only shows the link and never opens it, so Jaeger can stay on your private network: the link works for anyone on your team who can
        reach it. Jaeger may say the trace’s parent span is missing. That parent is HawkEye’s own request: on the Pro and Agency plans, HawkEye can
        send it too.
      </p>

      <h2 id="send-hawkeye-spans">Send HawkEye’s spans to your tracing</h2>
      <p>
        With HawkEye’s spans, the trace starts with the check itself: a span for the check, one for each request, and under each request the DNS
        lookup, connection, TLS handshake and server wait. Your server’s span hangs under HawkEye’s request, so you see the time spent before your
        service saw it. This is on the Pro and Agency plans.
      </p>
      <ol>
        <li>On the <strong>API keys</strong> page, under <strong>Send spans to your tracing</strong>, enter your OTLP/HTTP endpoint, such as{' '}
          <code>https://otlp.example.com</code>. HawkEye adds <code>/v1/traces</code>.</li>
        <li>If the endpoint needs a key, add it as a header, such as <code>Authorization</code>. Values are stored encrypted and never shown again.</li>
        <li>Choose <strong>Send a test span</strong> and look for the service <code>hawkeye</code>.</li>
      </ol>
      <p>
        Every monitor with trace context turned on is then sent, a few seconds after each check. Only the method, host and path go with the spans:
        never query strings, headers, bodies or credentials.
      </p>
      <p>
        The endpoint must be reachable from the internet on https port 443, such as an
        OpenTelemetry Collector behind your ingress or a hosted service; a Jaeger collector reachable only inside your network, or only on port 4318,
        can’t receive them. If the endpoint stops answering, HawkEye tries again for up to an hour and shows the last error on the same page.
      </p>

      <h2 id="is-jaeger-up">Know when Jaeger stops working</h2>
      <p>
        HawkEye checks from the public internet, on ports 80 and 443. Jaeger’s own ports (16686 for the UI, 4317 and 4318 for OTLP, 13133 for its
        health check) are usually reachable only inside your network, so monitor what you publish over HTTPS, such as through a reverse proxy or an
        ingress.
      </p>
      <ul>
        <li>
          <strong>The UI.</strong> A website monitor on <code>https://jaeger.example.com/</code>. If a sign-in proxy sits in front of Jaeger and accepts
          a token, add it under <strong>Authentication</strong>, so the check reaches Jaeger and not only the proxy.
        </li>
        <li>
          <strong>Queries.</strong> An API monitor on <code>https://jaeger.example.com/api/v3/services</code>, Jaeger’s documented query API. Add a JSON
          check that <code>services</code> contains the name of one of your services, such as <code>checkout</code>. It fails when Jaeger can’t answer
          from its storage or no longer lists that service.
        </li>
        <li>
          <p><strong>Trace intake.</strong> If you publish an OTLP/HTTP receiver over HTTPS, for example for browser or mobile apps, add an API monitor that sends <code>POST</code> to <code>https://otlp.example.com/v1/traces</code> with the body <code>{'{}'}</code>. The OTLP specification asks receivers to answer an empty request with 200, so the check confirms the receiver accepts data without adding a trace.</p>
          <p>Add the receiver’s token as a header if it needs one. Checks that send <code>POST</code> need a verified email address and run every 5 minutes; this one is safe to repeat, so on a paid plan you can say so and check it every minute.</p>
        </li>
      </ul>
      <Callout warn>
        Don’t publish the health check on port 13133 (<code>/status</code>) to monitor it: it shows the collector’s internal state, and the
        OpenTelemetry documentation warns against exposing it outside the host.
      </Callout>

      <h2 id="cron-jobs">Index cleaner and rollover jobs</h2>
      <p>
        With Elasticsearch or OpenSearch storage and no index lifecycle management (ILM), Jaeger’s documentation runs <code>jaeger-es-index-cleaner</code>,
        and with rollover also <code>jaeger-es-rollover</code>, as cron jobs. If one quietly stops, old indices pile up until the storage fills and
        Jaeger stops saving traces. A <Link to="/docs/cron-job-monitoring">heartbeat monitor</Link> alerts you when a run is missed or fails:
      </p>
      <Code>{`# Every night at 1:00, delete indices older than 14 days, and report the run to HawkEye.
0 1 * * * curl -fsS -m 10 --retry 5 -o /dev/null ${PING}/start; docker run --rm jaegertracing/jaeger-es-index-cleaner:2.23.0 14 http://elasticsearch:9200; curl -fsS -m 10 --retry 5 -o /dev/null ${PING}/$?`}</Code>
      <p>
        Give the heartbeat the same cron schedule as the job. With ILM, Elasticsearch deletes old indices itself and there are no such jobs to
        watch.
      </p>
    </>
  )
}

export function TcpMonitoring() {
  return (
    <>
      <p>
        Some of what your customers rely on isn’t a website: a mail server, a database, SSH, a message queue or a game server. A TCP port monitor checks
        that a server accepts connections on a port, and alerts you when it stops. TCP port monitors are on the Pro and Agency plans, need a verified
        email address, and count toward your plan’s monitor limit.
      </p>

      <h2 id="create">Create a TCP port monitor</h2>
      <ol>
        <li>On the <strong>Monitors</strong> page choose <strong>Add monitor</strong>, then <strong>TCP port</strong>.</li>
        <li>Enter a public host name or IPv4 address, such as <code>db.example.com</code>. Pasting <code>db.example.com:5432</code> fills in the port too.</li>
        <li>Choose the port.</li>
      </ol>

      <h2 id="ports">Ports you can check</h2>
      <ul>
        <li><strong>Mail:</strong> 110, 143, 465, 587, 993, 995</li>
        <li><strong>Databases:</strong> 1433 (SQL Server), 3306 (MySQL), 5432 (PostgreSQL), 6379 (Redis), 9200 (Elasticsearch), 27017 (MongoDB)</li>
        <li><strong>Remote access and file transfer:</strong> 22 (SSH), 3389 (Remote Desktop), 21, 990 (FTP)</li>
        <li><strong>Messaging and infrastructure:</strong> 1883, 8883 (MQTT), 5672 (RabbitMQ), 6443 (Kubernetes API)</li>
        <li><strong>Hosting panels and apps:</strong> 2083, 2087, 2096 (cPanel), 3000, 4200, 5000, 8000, 8080, 8081, 8443</li>
        <li><strong>Game servers:</strong> 25565 (Minecraft), 27015 (Steam)</li>
      </ul>
      <p>
        Port 25 is not offered: checking mail servers from HawkEye’s addresses could get them listed as a spam source. Port 465 or 587 checks the same mail
        server. Need another port? <Link to="/contact">Tell us</Link>.
      </p>

      <h2 id="what">What a check does</h2>
      <p>
        HawkEye opens a connection to the port and closes it straight away. Nothing is sent and nothing is read, so the check works with any service on
        the port and never logs in. A refused connection, no answer within the timeout, or a host name that doesn’t resolve counts as a failure. The
        response time is how long the lookup and the connection took, so slow alerts work as they do for websites. IPv6 addresses aren’t supported yet.
      </p>
      <p>
        Only monitor servers you run or are authorized to monitor. If you downgrade to the Free plan, TCP port monitors stop being checked and resume when
        you upgrade again.
      </p>
    </>
  )
}

export function GraphQLMonitoring() {
  return (
    <>
      <p>
        A GraphQL API answers most failures with status 200: a resolver that can’t reach its database still returns{' '}
        <code>{'{"data": null, "errors": [...]}'}</code>, so a check of the status code alone passes while the API is broken. A GraphQL monitor sends your
        query and fails when the answer lists errors. GraphQL monitors are website and API monitors, so they’re on every plan and count toward your
        plan’s monitor limit.
      </p>

      <h2 id="create">Monitor a GraphQL API</h2>
      <ol>
        <li>On the <strong>Monitors</strong> page choose <strong>Add monitor</strong>, then <strong>Website or API</strong>, and enter the API’s address, such as <code>https://api.example.com/graphql</code>.</li>
        <li>Open <strong>Request</strong>, set the method to <strong>POST</strong> and choose <strong>GraphQL</strong> as the body type.</li>
        <li>Write the query. A small one is enough, such as <code>{'query Health { status }'}</code>, or <code>{'{ __typename }'}</code>, which every GraphQL server answers.</li>
        <li>Add variables as a JSON object if the query takes any, such as <code>{'{"first": 5}'}</code>.</li>
        <li>Choose <strong>Test request</strong> to see the answer, then <strong>Add monitor</strong>.</li>
      </ol>
      <p>
        Pasting a cURL command does the same: copy the request from your browser’s developer tools (Copy as cURL) or from a GraphQL client, choose{' '}
        <strong>Paste a cURL command</strong>, and a body with a <code>query</code> opens as GraphQL. A Postman collection’s GraphQL requests become GraphQL
        monitors when you <Link to="/monitors/import">import it</Link>.
      </p>

      <h2 id="queries-mutations">Queries and mutations</h2>
      <p>HawkEye reads the query to tell which kind of operation it is, because that sets how it may run:</p>
      <ul>
        <li>
          <strong>A query</strong> only reads, so it runs like any GET request: as often as your plan allows, without a verified email address, and
          re-checked at once before an alert.
        </li>
        <li>
          <strong>A mutation</strong> changes data on every check. Like a POST, PUT, PATCH or DELETE request, it needs a verified email address, runs
          every 5 minutes (on a paid plan, as often as every minute once you turn on <strong>This request is safe to repeat every minute</strong>), and isn’t re-checked before alerting unless you turn that on. Only use one on an endpoint that is safe to call again and again.
        </li>
        <li><strong>Subscriptions</strong> can’t be checked: HawkEye sends one request and reads one response.</li>
      </ul>
      <p>
        If the query holds several operations, choose the one to run under <strong>Operation to run</strong>. Fragments are fine. The form says as you type
        whether the query reads or changes data.
      </p>

      <h2 id="checks">What counts as up</h2>
      <p>
        Choosing GraphQL adds a JSON check that <code>errors[0]</code> does not exist. It fails when the answer has at least one error, and passes when{' '}
        <code>errors</code> is missing, <code>null</code> or empty.
      </p>
      <p>
        Add JSON checks of your own under <strong>What counts as up</strong>, such as{' '}
        <code>data.status</code> equals <code>ok</code>, and the status codes you accept. Alerts name the check that failed (“JSON path errors[0] exists”)
        rather than the error text; turn on <strong>Keep the start of failed responses</strong> under <strong>Advanced</strong> to see the messages on the
        incident.
      </p>

      <h2 id="credentials">Credentials</h2>
      <p>
        Put tokens and API keys under <strong>Authentication</strong> (a bearer token or an API key header), where they are stored encrypted and never shown
        again, not in the query or variables, which everyone in your organization can see.
      </p>

      <h2 id="steps">In multi-step API checks</h2>
      <p>
        Each step of a <Link to="/docs/api-workflows">multi-step API check</Link> can be a GraphQL request too: set the step’s method to POST and choose{' '}
        <strong>GraphQL</strong> under <strong>More options</strong>. Pass values from earlier steps in the variables, inside quotes, such as{' '}
        <code>{'{"token": "{{token}}"}'}</code>, rather than in the query text. A step that runs a query counts as a read; one mutation step makes the whole
        check a write.
      </p>

      <h2 id="api">From the API</h2>
      <p>
        Send a <code>graphql</code> object in place of <code>body</code> when you create or change a monitor, or a step:
      </p>
      <Code>{`curl -X POST https://hawkeye.observer/api/v1/monitors \\
  -H "Authorization: Bearer $HAWKEYE_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "name": "Shop API",
    "url": "https://api.example.com/graphql",
    "graphql": { "query": "query Health { status }" },
    "assertions": [{ "type": "json_path", "path": "errors[0]", "operator": "not_exists" }]
  }'`}</Code>
      <p>
        The method is POST. Answers show the request as <code>graphql</code>, with <code>operation</code> set to <code>query</code> or{' '}
        <code>mutation</code>, and <code>body</code> as <code>null</code>; sending a <code>body</code> later turns it back into a text request. See the{' '}
        <Link to="/docs/api">API guide</Link> for keys.
      </p>
    </>
  )
}

export function DnsMonitoring() {
  return (
    <>
      <p>
        A website can be running perfectly and still be unreachable because a DNS record changed. A DNS monitor looks up one record of a host name on a
        schedule and alerts you when it disappears or stops matching the value you expect. DNS monitors are on every plan, and each one counts toward
        your plan’s monitor limit.
      </p>

      <h2 id="create">Create a DNS monitor</h2>
      <ol>
        <li>On the <strong>Monitors</strong> page choose <strong>Quick Setup</strong>, then <strong>Monitor a DNS record</strong>.</li>
        <li>Enter a public host name, such as <code>example.com</code> or <code>_dmarc.example.com</code>.</li>
        <li>Choose the record type.</li>
        <li>
          Optionally enter the value you expect. Without one, any answer counts as healthy, and you are alerted if the record disappears, or (with
          change alerts, on by default) when it changes.
        </li>
      </ol>

      <h2 id="records">What each record type checks</h2>
      <ul>
        <li><strong>A and AAAA</strong> (IPv4 and IPv6 addresses): one of the addresses must equal the one you enter.</li>
        <li><strong>MX</strong> (mail servers): one of the mail servers must equal the one you enter. Upper and lower case do not matter.</li>
        <li><strong>NS</strong> (name servers): one of the name servers must equal the one you enter. Upper and lower case do not matter.</li>
        <li>
          <strong>TXT</strong>: one of the records must contain the text you enter, in the same upper and lower case. Enter just the part you care about,
          such as <code>p=reject</code> for <code>_dmarc.example.com</code>.
        </li>
      </ul>
      <p>
        CNAME records cannot be checked directly. To watch a name that uses one, use an A or AAAA monitor on the same name: it follows the CNAME and checks
        the addresses it leads to.
      </p>

      <h2 id="examples">Useful things to watch</h2>
      <ul>
        <li><strong>Your website’s address</strong>: an A record, to catch a change you did not make. Change alerts notice it without you entering the address.</li>
        <li><strong>Your mail</strong>: an MX record, so a change that would stop your email arriving does not go unnoticed.</li>
        <li><strong>Your name servers</strong>: an NS record, the first thing to change when a domain moves or is taken over.</li>
        <li><strong>Email authentication</strong>: a TXT record on your domain for SPF, or on <code>_dmarc.example.com</code> for DMARC.</li>
      </ul>

      <h2 id="changes">Change alerts</h2>
      <p>
        HawkEye remembers each record’s answer and alerts you when it changes, without you typing in what it should be: a new mail server, a different
        address for your website, name servers that aren’t yours, an SPF or DMARC record that was edited. It’s on for every DNS monitor, and you can turn
        it off under <strong>Change alerts</strong>, in the <strong>Alerts</strong> section of the monitor’s edit page.
      </p>
      <ul>
        <li>The first lookup sets what’s normal, silently. A change must show up in two checks in a row, and from most locations when a monitor is checked from several, before you’re alerted.</li>
        <li>
          <p>Address records (A and AAAA) allow for rotation: CDNs and load balancers hand out addresses from a pool. HawkEye learns a record’s addresses during its first day, and only an address it hasn’t seen in the last 7 days counts as a change.</p>
          <p>When new addresses keep appearing (some CDNs, such as CloudFront and Akamai, hand out hundreds), the monitor page says the addresses rotate and HawkEye learns them instead of alerting, until a week passes without a new one.</p>
          <p>Turn on <strong>Alert on any address change</strong> for a site with one fixed address. Mail, name server and TXT records are always compared exactly, so an NS monitor still catches a hijack at the registrar.</p>
        </li>
        <li>
          The alert shows the record before and after. If the change was yours, open the monitor and choose <strong>This change was intended</strong>: the
          new answer becomes the normal one. If the record changes back first, the change closes by itself, with a follow-up alert.
        </li>
        <li>A change isn’t an outage: the monitor stays up and its uptime is unaffected. It goes to the same destinations as other alerts, and to PagerDuty as a warning.</li>
        <li>Past changes, and who accepted each one, are listed on the monitor’s page.</li>
      </ul>

      <h2 id="alerts">How problems are confirmed</h2>
      <p>
        A DNS problem is treated like a website outage: it opens an incident only after consecutive failed checks, and from most locations when a monitor is checked from several.
      </p>
      <p>
        <Link to="/docs/alerts">Routing by tag</Link>, alert delay, quiet hours and maintenance windows all apply, and a DNS monitor
        can appear on status pages and have an uptime badge. The domain it belongs to is also added to your <strong>Domains</strong> page, so you are warned
        before its registration lapses, up to your plan’s domain limit.
      </p>
      <p>
        Outage alerts name the value you expected, not the answer HawkEye received. Change alerts show the answers before and after, which HawkEye keeps
        for monitors with change alerts on.
      </p>

      <h2 id="limits">Good to know</h2>
      <ul>
        <li>
          <strong>Changes are not instant.</strong> HawkEye asks a DNS resolver, as your visitors’ devices do, so a change shows up once the
          old record expires from caches (its TTL). Planned changes can show as failing until you update the expected value, and send a change alert you
          can mark as intended.
        </li>
        <li>
          <strong>Addresses must be public.</strong> Names on private networks cannot be checked, and a name that resolves to a private address fails with
          “Destination is not permitted”.
        </li>
        <li>
          <strong>The lookup time is not your DNS provider’s speed.</strong> It is often near zero because the answer was cached, so slow-response alerts do
          not apply to DNS monitors.
        </li>
      </ul>
    </>
  )
}

export function StatusPageDomains() {
  return (
    <>
      <p>
        On the Agency plan, each status page can be served at an address on your client’s own domain, such as <code>status.yourclient.com</code>,
        instead of only at its HawkEye address. Visitors see your client’s name in the address bar, and HawkEye gets and renews the certificate for it.
        Each page can have one domain, and the page keeps working at its HawkEye address too.
      </p>

      <h2 id="set-up">Set it up</h2>
      <ol>
        <li>Open the status page on the <strong>Status pages</strong> page. Under <strong>Custom domain</strong>, enter the address, such as <code>status.yourclient.com</code>, and choose <strong>Set up domain</strong>.</li>
        <li>
          HawkEye shows two DNS records. Add both at the company that runs DNS for the domain (often the registrar, or a service such as Cloudflare):
          <ul>
            <li>a <strong>CNAME</strong> record from your address to <code>domains.hawkeye.observer</code>, which sends visitors to HawkEye;</li>
            <li>a <strong>TXT</strong> record at <code>_hawkeye.</code> followed by your address, holding a value that starts <code>hawkeye-verify=</code>, which proves the domain is yours.</li>
          </ul>
        </li>
        <li>
          Wait for HawkEye to see them. It checks every minute for the first hour, then every 15 minutes for three days, or choose <strong>Check now</strong>.
          When both records are right the domain shows as <strong>Live</strong> and the organization’s owner gets an email. The first visit takes a few
          seconds while the certificate is issued.
        </li>
      </ol>
      <p>Keep both records in place: HawkEye checks them every day, and the TXT record is what stops anyone else from using the address.</p>

      <h2 id="dns-tips">DNS tips</h2>
      <ul>
        <li><strong>Use a subdomain.</strong> A domain on its own, such as <code>yourclient.com</code>, can’t have a CNAME record, so it can’t be used.</li>
        <li>
          <strong>Names in your DNS provider.</strong> Many providers add the domain to a record’s name by themselves: if yours does, enter{' '}
          <code>status</code> and <code>_hawkeye.status</code> rather than the full names.
        </li>
        <li>
          <strong>Turn off proxying.</strong> If your provider offers a proxy, such as Cloudflare’s orange cloud, set the CNAME record to DNS only. HawkEye
          has to receive visitors directly to look after the certificate.
        </li>
        <li><strong>Changes take time.</strong> A new record can take up to an hour to be seen everywhere, longer if an old record with a long TTL is cached.</li>
      </ul>

      <h2 id="redirect">Send visitors to the domain</h2>
      <p>
        Once a domain is live, search engines are pointed to it, and the page still works at its HawkEye address. To send everyone to the domain, turn on{' '}
        <strong>Send visitors of /status/… to</strong> your domain in the page’s settings and save the page.
      </p>

      <h2 id="problems">If something changes</h2>
      <ul>
        <li>
          <strong>Needs attention</strong>: a record was changed or removed. The page is still served on the domain for 7 days while you fix it, and the
          owner is emailed with what is wrong.
        </li>
        <li>
          <strong>Stopped</strong>: the records stayed wrong for 7 days, so the page is no longer served on the domain. Put the records back and choose{' '}
          <strong>Check now</strong>.
        </li>
        <li>
          <strong>Removing a domain</strong> stops it at once, and you can delete its DNS records. If you move to a plan without custom domains, the domain
          is kept but not served until you move back.
        </li>
      </ul>

      <h2 id="what-is-served">What visitors see</h2>
      <p>
        Only the status page is served on your domain: no HawkEye sign-in, no other pages and no tracking. Monitored web addresses and error details are
        never shown, exactly as on the HawkEye address. With Agency you can also add your client’s logo, an accent color and a link back to their website,
        and hide “Powered by HawkEye”.
      </p>
    </>
  )
}

export function Alerts() {
  return (
    <>
      <p>HawkEye sends an alert when a problem is confirmed and one more when it is over. This page explains where alerts go and when.</p>

      <h2 id="channels">Where alerts go</h2>
      <ul>
        <li>
          <strong>Email.</strong> Your own address is set up when you sign up. Other addresses must confirm before they receive anything, so nobody is
          signed up for alerts by mistake.
        </li>
        <li><strong>Slack, Microsoft Teams and Discord</strong> through an incoming webhook for the channel you choose.</li>
        <li><strong>Telegram</strong> through HawkEye’s bot or your own.</li>
        <li>
          <strong>ntfy</strong>: push notifications on your phone or desktop through <a href="https://ntfy.sh">ntfy</a>. See{' '}
          <a href="#ntfy">ntfy alerts</a> below.
        </li>
        <li>
          <p><strong>PagerDuty</strong> through a service’s integration key: in PagerDuty, open the service, choose <strong>Integrations → Add an integration → Events API V2</strong>, and copy its Integration Key.</p>
          <p>An outage opens a PagerDuty incident (so whoever is on call is paged), and its recovery resolves that incident by itself. Slowdowns work the same way. Certificate and domain warnings open an incident that stays open until you resolve it in PagerDuty. When you add the key, HawkEye opens a test incident and resolves it at once.</p>
        </li>
        <li><strong>Webhooks</strong>: a signed JSON request to your own endpoint, for anything else. See <Link to="/docs/webhooks">Webhooks</Link>.</li>
      </ul>
      <p>Use <strong>Send test alert</strong> on the Alerts page to check that a destination works. A test alert says plainly that nothing is wrong.</p>

      <h3 id="ntfy">ntfy alerts</h3>
      <p>
        Install the ntfy app on your phone or computer and subscribe to a topic. On the Alerts page, choose <strong>ntfy</strong> and enter the
        topic’s name (for ntfy.sh) or its full address on your own ntfy server, such as <code>https://ntfy.example.com/alerts</code>. HawkEye sends a
        test message before saving it.
      </p>
      <ul>
        <li><strong>Priority</strong>: outages and flapping monitors arrive as urgent notifications, DNS changes and expired certificates or domains as
          high, slowdowns and expiry warnings as normal, and recoveries quietly at low priority.</li>
        <li><strong>Private topics</strong>: on ntfy.sh, anyone who knows a topic’s name can read it, so use a name nobody can guess (the Alerts page can
          make one up). For a protected topic, add an access token (<code>tk_…</code>) from ntfy. HawkEye stores the topic and token encrypted and shows only the
          topic’s last characters.</li>
        <li><strong>ntfy.sh limits</strong>: ntfy.sh limits how many messages one address can send, and all of HawkEye’s alerts come from the same
          address. When many alerts go out at once, HawkEye spaces them out and sends outages first, so some can arrive a little later. A token from
          a paid ntfy.sh plan, or your own ntfy server, avoids this.</li>
        <li><strong>Your own server</strong> must be reachable from the internet over HTTPS on port 443, with a host name. A server only reachable on
          your own network can’t be used.</li>
      </ul>

      <h2 id="what">What you are alerted about</h2>
      <ul>
        <li><strong>Outages and recoveries</strong> of websites and APIs, confirmed by consecutive failed checks (and by most locations, when a monitor is checked from several).
          See <a href="#recheck">re-check before alerting</a>.</li>
        <li><strong>Cron jobs</strong> that miss a ping or report a failure (<Link to="/docs/cron-job-monitoring">heartbeat monitors</Link>).</li>
        <li><strong>DNS records</strong> that disappear or stop matching the value you expect (<Link to="/docs/dns-monitoring">DNS monitors</Link>).</li>
        <li>
          <p><strong>Slow responses</strong>, if you turn this on for a monitor, in one of two ways.</p>
          <p>Choose slower than usual and HawkEye learns how fast the monitor usually responds at each hour of the day, then alerts when responses stay well above that, with no threshold to pick; it needs about 3 days of response times before it can alert, and the monitor’s page says how long is left.</p>
          <p>Or choose a threshold in milliseconds.</p>
          <p>Either way it takes several slow checks in a row, and the alert says what got slower (the DNS lookup, connecting, the TLS handshake or the server’s wait) compared with the monitor’s past week.</p>
          <p>You get one message when it is back to normal; with slower than usual, if it is still slower a week later, you get one saying this is the new normal, and HawkEye learns it. Once it has learned, the response-time chart shades the usual range for each hour.</p>
        </li>
        <li><strong>Certificates</strong> 30, 14, 7 and 1 days before they expire, and <strong>domains</strong> before their registration lapses.</li>
      </ul>
      <p>
        When many monitors fail together, or one keeps going down and coming back, you get one alert instead of many. See{' '}
        <a href="#grouping">fewer alerts at once</a>.
      </p>

      <h2 id="snapshot">What HawkEye saw</h2>
      <p>
        An outage alert for a website or API says what the confirming check actually got, so you can often tell the cause without opening a
        browser: the status code, content type and size, the address it ended up at, the server’s IP address, the time each step took, and what each location saw.
      </p>
      <p>
        It also lists <strong>what changed since the last good check</strong>, such as a new status code, a different server
        network, an HTML page where JSON used to be, a response much smaller than usual, or a server that is suddenly slower than its past week.
      </p>
      <p>
        The same details, with the response headers, are on the incident: click <strong>What HawkEye saw</strong> on the Incidents page. Only a
        fixed list of headers is kept (such as <code>Server</code>, <code>Cache-Control</code> and CDN cache headers), so cookies and credentials
        never are. Webhooks receive them as a <code>snapshot</code> object. With <Link to="/docs/getting-started#tracing">tracing</Link> on, the alert
        and the incident also link to the failed check’s trace.
      </p>
      <p>
        <strong>The response itself</strong> is kept only if you turn on <strong>Keep the start of failed responses</strong> in the{' '}
        <strong>Advanced</strong> section of the monitor’s edit page. HawkEye then keeps the first 4 KB of a failed response, encrypted, with the passwords, tokens and header values the
        monitor sends hidden. It is shown only in the app, behind <strong>Show response</strong>: never in alerts, never to API keys or connected
        assistants. It is deleted 30 days after the incident ends.
      </p>

      <h2 id="ai-analysis">AI incident analysis</h2>
      <p>
        HawkEye can read what its check saw and write the <strong>likely cause</strong> of an outage for you, such as “the origin server behind your
        CDN is failing” or “the certificate expired,” with the facts that point to it and the first thing to check.
      </p>
      <p>
        The owner turns it on with{' '}
        <strong>Find the likely cause of outages with AI</strong> on the Incidents page. From then on each confirmed outage of a website, API or
        multi-step check is analyzed within seconds, and anyone on the team can ask for a new analysis from the incident.
      </p>
      <p>
        It is written by Claude Haiku 5.5 from Anthropic, and HawkEye sends it only what is described above: the status code, timings, the kept
        headers, what changed and what each location saw. It is also told:
      </p>
      <ul>
        <li>how many of your other monitors failed at the same time</li>
        <li>
          when a <Link to="/docs/deploys">deploy</Link> or maintenance window ended shortly before the outage (only when, never its name or note)
        </li>
        <li>when one of your DNS monitors saw a record of the same domain change (only its type and when, never the values)</li>
        <li>how often the monitor went down in the last 30 days, so it can tell a recurring problem from a first one</li>
      </ul>
      <Callout>It is never sent the monitor’s name or address, its credentials, or the response itself.</Callout>
      <p>
        The analysis is labeled <strong>AI analysis · may be wrong</strong> wherever it appears: on the incident, in the API, through Claude and other
        assistants, and in the recovery alert. Each plan includes a number of analyses a month (25 on Free, 250 on Pro, 1,000 on Agency); analyses that
        could not be written don’t count.
      </p>

      <h2 id="routing">Send each client’s alerts to the right people</h2>
      <p>
        By default every destination receives alerts for every monitor. To route them, tag your monitors (for example by client) and, on the Alerts
        page, limit a destination to monitors with certain tags. A client’s Slack channel can then hear only about that client’s sites.
      </p>
      <p>
        An alert that no destination would receive is never dropped: it goes to your team members’ own email addresses instead, and the Alerts page
        warns you which monitors are not covered.
      </p>

      <h2 id="recheck">Re-check before alerting</h2>
      <p>
        When a healthy monitor fails a check, HawkEye checks it again from the same location 15 seconds later (10 seconds for 30-second checks)
        instead of waiting for the next scheduled check. If that fails too, the outage is confirmed and you are alerted right away; if it passes, the failure is forgotten.
      </p>
      <p>
        A five-minute monitor on Free therefore alerts in seconds, not minutes, and two unrelated blips in a row no longer add up
        to an outage. With several locations, each failing location re-checks itself, and most locations must still agree.
      </p>
      <p>
        It works the other way too. When a monitor that is down passes a check, HawkEye checks again 15 seconds later (10 for 30-second checks), and
        a second pass closes the incident. An hourly monitor’s incident therefore closes a few seconds after the site is back, not an hour later.
      </p>
      <ul>
        <li>
          It is on by default, and only for requests that are safe to repeat: GET, HEAD and OPTIONS, DNS lookups, and multi-step checks whose steps
          all use those. A monitor that sends POST, PUT, PATCH or DELETE isn’t re-checked, so nothing that may change data is sent twice. Turn it on
          for such a monitor if repeating the request is safe (a search, for example).
        </li>
        <li>Turn it off, or on, with <strong>Re-check right away before alerting</strong> in the <strong>Alerts</strong> section of the monitor’s edit page.</li>
        <li>A monitor that is already down isn’t re-checked when it fails again.</li>
        <li>
          A 30-second check is re-checked after 10 seconds, so the re-check comes before the next check: an outage is confirmed 10 to 40 seconds after it
          starts, rather than after two checks 30 seconds apart.
        </li>
        <li>Posting an update marked <strong>Resolved</strong> tells your status page visitors, but only the checks close the incident.</li>
        <li>Re-checks appear in the check history, labeled <strong>Re-check</strong>, but don’t count in uptime or response times.</li>
      </ul>

      <h2 id="grouping">Fewer alerts at once: grouping and flapping</h2>
      <p>
        <strong>Grouping.</strong> When one server hosting twenty client sites goes down, you don’t want twenty alerts. The first alert always goes out
        at once. Any others of the same kind that follow within two minutes are held and sent together, as one message listing every monitor.
      </p>
      <p>
        Grouping is per destination, so a client’s channel only ever lists that client’s monitors. Recoveries are grouped the same way. Webhooks and PagerDuty
        still get one event per alert, as integrations expect. The owner can turn grouping off for the whole team on the Alerts page.
      </p>
      <p>
        <strong>What they share.</strong> HawkEye notes what each outage might have in common with others: the server it reached, its network, its
        domain, the CDN or host that answered and how, and how the check failed. A grouped message names it when most of the monitors share it, such
        as “20 monitors may be offline, all on the server at 203.0.113.7”.
      </p>
      <p>
        A single alert lists other monitors already offline on the same server, and
        on the Incidents page each outage shows the related outages that started within 30 minutes. Sites behind a CDN or host never count as sharing
        a server, because those providers share their addresses among many customers.
      </p>
      <p>
        <strong>Flapping.</strong> A monitor that goes offline three times in an hour, coming back each time, is <em>flapping</em>. Instead of an
        outage and a recovery alert every few minutes, you get one “flapping” alert, and the monitor shows <strong>Flapping</strong>. While it lasts,
        its outages are still recorded on the Incidents page (marked “no alert”) and still count in uptime. Then:
      </p>
      <ul>
        <li>Once it has stayed up for 30 minutes, you get one message saying it has stopped flapping, and alerts are back to normal.</li>
        <li>
          If it goes down and stays down, it is never kept quiet: after 15 minutes (or four check intervals, if those are longer) you get an ordinary
          outage alert, and a recovery alert when it is back.
        </li>
        <li>
          It is on by default for every monitor. Turn it off with <strong>Hold back alerts while it’s flapping</strong> in the <strong>Alerts</strong>{' '}
          section of the monitor’s edit page; if the monitor is down at that moment, its outage is alerted straight away.
        </li>
      </ul>

      <h2 id="timing">Alert delay and quiet hours</h2>
      <p>Each monitor has its own alert timing, set in the <strong>Alerts</strong> section of its edit page, or for many monitors at once from the Monitors list.</p>
      <ul>
        <li>
          <strong>Alert delay</strong>: announce an outage only once it has lasted a while (for example 15 minutes, counted from the first failure). If
          the monitor recovers sooner, nobody is alerted about it at all.
        </li>
        <li>
          <strong>Quiet hours</strong>: a daily window, in a time zone you choose, during which the monitor’s alerts are held and sent when it ends. If
          the problem is over by then, nobody is woken for it. Use it for sites that can wait until morning.
        </li>
      </ul>

      <h2 id="maintenance">Maintenance windows</h2>
      <p>
        On Pro and Agency, schedule one-off, daily or weekly maintenance windows. During a window, monitors are still checked but raise no incidents
        or alerts, and the time does not count against uptime.
      </p>
      <p>
        For a quick fix, the owner can start maintenance for one monitor from the monitor’s ⋯ menu, for 15 minutes up to 4 hours, and end it early
        from the same menu.
      </p>
    </>
  )
}

export function ApiWorkflows() {
  return (
    <>
      <p>
        A website check tells you an address answers. A multi-step API check tells you something your customers do still works: it sends several
        requests in a row, such as signing in and then fetching an account with the token the sign-in returned, and fails at the first step that fails.
        Every plan includes one; paid plans include more and longer ones. Each counts toward your plan’s monitor limit.
      </p>

      <h2 id="create">Create one</h2>
      <ol>
        <li>Choose <strong>Add monitor</strong>, then <strong>Multi-step API</strong>.</li>
        <li>For each step, give it a name, a method and an address. <strong>More options</strong> has headers, a body, authentication and checks on the response. Or choose <strong>Paste a cURL command</strong> on the step to fill it in from a command; a token or key in it is saved as a secret.</li>
        <li>Add the passwords and keys the steps need under <strong>Secrets</strong>.</li>
        <li>Choose <strong>Run test</strong> to try it before saving, then <strong>Add monitor</strong>.</li>
      </ol>

      <h2 id="values">Passing a value to the next step</h2>
      <p>
        Under <strong>Save values for later steps</strong>, a step can keep a value from its response: a JSON path such as <code>data.token</code>, a response
        header such as <code>Location</code>, or a cookie. Give it a name, such as <code>token</code>, and later steps use it by writing{' '}
        <code>{'{{token}}'}</code> in their address, header values, body or authentication. A secret is written <code>{'{{secret.password}}'}</code>. The
        editor lists the values each step can use; click one to copy it.
      </p>
      <p>An example, signing in and then checking the account:</p>
      <ol>
        <li>
          <strong>Sign in</strong>: <code>POST https://api.example.com/login</code> with the body{' '}
          <code>{'{"email": "monitor@example.com", "password": "{{secret.password}}"}'}</code>, saving <code>data.token</code> as <code>token</code>.
        </li>
        <li>
          <strong>Get account</strong>: <code>GET https://api.example.com/account</code> with a bearer token of <code>{'{{token}}'}</code>, expecting status 200
          and a JSON check that <code>plan</code> equals <code>active</code>.
        </li>
      </ol>
      <p>
        Values are inserted as text. In a JSON body put them inside quotes, as above; HawkEye escapes them so the body stays valid JSON. In an address
        they are encoded. A step’s host must be written out in full: values can go in the path and query, never in the host.
      </p>
      <p>
        If the site signs in with a session cookie instead of a token, turn on <strong>Send cookies from earlier steps</strong>. Cookies last for one run
        and are never stored.
      </p>

      <h2 id="results">Reading a result</h2>
      <p>
        <strong>Run test</strong> and the monitor’s <strong>Latest run</strong> show each step with its status code and time, a ✕ where the run stopped,
        and the reason. Alerts name the failing step, for example “Step 2 (Get account): Received HTTP 401, expected 200”.
      </p>
      <p>
        When the problem is the check itself, such as a value that no earlier step saves, the result says the test needs fixing, so a broken test reads differently from a broken API.
        Slow-response alerts use the time of all the steps together.
      </p>
      <p>
        Under the test results, open a step’s response to build the check from it. Click a field to add a check to that step, such as{' '}
        <code>status</code> equals <code>paid</code> or <code>count</code> is at least <code>1</code>, or to save its value for later steps, such as{' '}
        <code>data.token</code> saved as <code>token</code>. Secrets and saved values show as [hidden], and the responses aren’t kept.
      </p>

      <h2 id="safety">Secrets and safety</h2>
      <ul>
        <li>Secrets and step credentials are stored encrypted, never shown again, and hidden as <code>[hidden]</code> in results and alerts, along with every value a step saves.</li>
        <li>HawkEye keeps only each step’s name, status code, time and failure reason, never the responses.</li>
        <li>Use a test account made for monitoring, not a real person’s, and give it as little access as it needs.</li>
        <li>
          Steps that use POST, PUT, PATCH or DELETE are repeated on every check. They need a verified email address, the check runs every 5 minutes (on a
          paid plan, as often as every minute once you turn on <strong>These steps are safe to repeat every minute</strong>), and they should only reach endpoints that are safe to call again and again. A <Link to="/docs/graphql-monitoring">GraphQL</Link> query is the
          exception: it only reads.
        </li>
        <li>A run may take up to 60 seconds in total; <strong>Run test</strong> stops after 25.</li>
      </ul>

      <h2 id="api">From the API</h2>
      <p>
        Create one with <code>POST /api/v1/monitors</code> and <code>"type": "workflow"</code>, a list of <code>steps</code> and a <code>secrets</code>{' '}
        object. See the <Link to="/docs/api">API guide</Link> for keys.
      </p>
    </>
  )
}

export function ApiDocs() {
  return (
    <>
      <p>
        HawkEye’s API lets your own scripts, dashboards and tools read your monitors, uptime and incidents, and on Pro and Agency make changes too: add
        monitors, pause them during a deploy, post an update on an incident. It is the same API the HawkEye app uses, with an API key instead of a sign-in.
      </p>

      <h2 id="keys">1. Create an API key</h2>
      <p>
        Open <strong>API keys</strong> from the account menu (the person icon) and choose <strong>Create a key</strong>. Give it a name you will recognize,
        choose its access and when it expires, and copy the key.
      </p>
      <Callout warn>
        The key starts with <code>hk_</code> and is shown only once: HawkEye keeps just a fingerprint of it.
      </Callout>
      <ul>
        <li><strong>Read only</strong> keys can list and read everything below. They work on every plan, including Free.</li>
        <li><strong>Read and write</strong> keys can also make changes. On Free they can add monitors (within the plan’s limits) and nothing else; on Pro and Agency they can make every change the API offers. After a downgrade a key keeps reading and adding monitors, and stops making other changes.</li>
        <li><strong>Deploys only</strong> keys (the owner can make them) can only quiet alerts during a deploy and check your sites afterwards, for a CI pipeline. See <Link to="/docs/deploys">Deploys and CI</Link>.</li>
      </ul>
      <p>
        A key belongs to you and to the organization you made it in. It can do what you can do there and no more: if you are a member rather than the owner,
        owner-only actions are refused, and if you leave the organization your keys stop working.
      </p>

      <h2 id="requests">2. Send it with each request</h2>
      <p>Put the key in the <code>Authorization</code> header. Requests and responses are JSON.</p>
      <Code>{`curl https://hawkeye.observer/api/v1/monitors \\
  -H "Authorization: Bearer $HAWKEYE_API_KEY"`}</Code>
      <p>
        Pause a monitor and resume it later (needs a read and write key). For deploys, <Link to="/docs/deploys">Deploys and CI</Link> does this better:
        it quiets alerts with a key safe to keep in CI, and checks the site afterwards.
      </p>
      <Code>{`curl -X POST https://hawkeye.observer/api/v1/monitors/<monitor-id>/pause \\
  -H "Authorization: Bearer $HAWKEYE_API_KEY"

curl -X POST https://hawkeye.observer/api/v1/monitors/<monitor-id>/resume \\
  -H "Authorization: Bearer $HAWKEYE_API_KEY"`}</Code>
      <p>Add a website monitor:</p>
      <Code>{`curl -X POST https://hawkeye.observer/api/v1/monitors \\
  -H "Authorization: Bearer $HAWKEYE_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"name": "Shop", "url": "https://shop.example.com", "check_interval_seconds": 60}'`}</Code>

      <p>To use HawkEye from Claude or another AI assistant instead, see <Link to="/docs/claude">Use HawkEye with Claude</Link>.</p>

      <h2 id="what">What a key can reach</h2>
      <ul>
        <li><strong>Monitors</strong>: list, read, add, edit, delete, pause and resume them, tags and bulk actions, results, uptime and response times.</li>
        <li><strong>Incidents</strong> and the updates posted on them (posting an update needs the owner, as in the app).</li>
        <li><strong>Status pages, maintenance windows and domains</strong>, the dashboard summary, check locations and your plan’s usage.</li>
      </ul>
      <p>
        Some things always need you to sign in to HawkEye, so a leaked key can’t be used to take over your account: your password and account settings,
        billing, your team and invitations, alert destinations, and API keys themselves. A key gets <code>403 SESSION_REQUIRED</code> there.
      </p>

      <h2 id="expiry">Expiry and revoking</h2>
      <p>
        Keys expire after 90 days unless you choose 30 days, a year, a date of your own, or no expiry. HawkEye emails you a week before a key expires and
        again when it does. An expired key can’t be extended: create a new one and replace it. Revoke a key on the API keys page at any time; it stops
        working at once. Resetting a forgotten password also revokes your keys and disconnects your connected apps (such as Claude),
        in case someone else added them. If you only forgot it, you can choose to keep them on the reset page.
      </p>

      <h2 id="errors">Errors and limits</h2>
      <p>Errors come back as <code>{'{"error": {"code": "…", "message": "…"}}'}</code> with a message you can show to a person. The ones specific to keys:</p>
      <ul>
        <li><code>401 UNAUTHENTICATED</code>: the key is wrong, incomplete or revoked.</li>
        <li><code>401 TOKEN_EXPIRED</code>: the key has passed its expiry date.</li>
        <li><code>403 TOKEN_SCOPE</code>: a read-only key tried to change something.</li>
        <li><code>403 PLAN_LIMIT_REACHED</code>: the plan doesn’t include the change (for example, writing on Free).</li>
        <li><code>429 RATE_LIMITED</code>: more than 120 requests, or 30 changes, in a minute with one key. Wait for the number of seconds in <code>Retry-After</code>.</li>
      </ul>

      <h2 id="safety">Keeping keys safe</h2>
      <ul>
        <li>Use a read-only key wherever you only need to read, and one key per tool, so you can revoke one without breaking the rest.</li>
        <li>Keep keys in a secret store or environment variable, never in code you commit. The <code>hk_</code> start makes a leaked key easy to spot.</li>
        <li>The API keys page shows when each key was last used. Revoke any you don’t recognize; HawkEye also emails you whenever a key is created.</li>
        <li>Every change made with a key is in the organization’s <strong>security log</strong> (account menu, for the owner), with the key’s name, so you can see what a key did.</li>
      </ul>
    </>
  )
}

export function ClaudeDocs() {
  return (
    <>
      <p>
        HawkEye has an MCP server, so Claude and other AI assistants that support the Model Context Protocol can read your monitoring and, if you allow
        it, make changes for you. Ask “what’s down right now?”, “how was uptime for the shop this month?” or “pause the Acme monitors while I deploy”.
      </p>

      <h2 id="connect-claude">Connect Claude (web, desktop and mobile)</h2>
      <p>
        HawkEye is <a href="https://claude.ai/directory/hawkeye" target="_blank" rel="noopener noreferrer">listed in Claude’s connector directory</a>, so
        there is nothing to install and no key to copy:
      </p>
      <ol>
        <li>
          Open <a href="https://claude.ai/directory/hawkeye" target="_blank" rel="noopener noreferrer">HawkEye in Claude’s directory</a>, or in Claude
          open <strong>Customize</strong>, then <strong>Connectors</strong>, and search for <strong>HawkEye</strong>.
        </li>
        <li>Choose <strong>Connect</strong>.</li>
        <li>
          Sign in to HawkEye (with your two-factor code if you use one), choose the organization Claude may use, and choose <strong>Read only</strong>, or{' '}
          <strong>Read and write</strong> to let Claude make changes too (on Free, only adding or importing monitors).
        </li>
      </ol>
      <p>
        On a Claude Team or Enterprise plan, an owner of your Claude organization adds HawkEye from the organization’s connector settings first; then each
        person connects their own HawkEye account. You can disconnect at any time from Claude or from <strong>Connected apps</strong> on HawkEye’s API keys page.
      </p>

      <h2 id="connect">Connect Claude Code</h2>
      <p>
        Create an <Link to="/docs/api">API key</Link> (account menu, then <strong>API keys</strong>). Choose <strong>Read only</strong> to let Claude look but not
        touch, or <strong>Read and write</strong> to let it make changes too (on Free, only adding or importing monitors). Then run:
      </p>
      <Code>{`claude mcp add --transport http hawkeye https://hawkeye.observer/mcp \\
  --header "Authorization: Bearer $HAWKEYE_API_KEY"`}</Code>
      <p>
        Other MCP clients that can send a header with each request work the same way: the server address is <code>https://hawkeye.observer/mcp</code> and the
        key goes in the <code>Authorization</code> header. Some apps connect by signing in instead, as Claude does: they send you to a HawkEye page where you
        choose the organization and the access the app gets (and confirm with your two-factor code if you use one).
      </p>

      <h2 id="setup">Set up monitoring from your code</h2>
      <p>
        HawkEye’s plugin for Claude Code sets up monitoring from your repository. It finds your production domain, your cron jobs and scheduled tasks (crontab,
        GitHub Actions schedules, Kubernetes CronJobs, platform crons and in-app schedulers) and your health endpoints, asks HawkEye to suggest monitors for
        your live site, and shows you one plan. Once you approve it, Claude creates the monitors, including a heartbeat for each job, and adds the ping to the end of each job.
      </p>
      <p>
        Ping addresses are read from environment variables or CI secrets, never written into your code, and Claude tells you which to set.
      </p>
      <p>
        It needs a <strong>Read and write</strong> key, which can add monitors on every plan, including Free. Run these in
        Claude Code (the plugin connects to HawkEye for you, so you don’t need the command above as well); it asks for the key when the plugin is enabled
        and keeps it in your system’s secure credential store. To change the key later, run <code>claude plugin configure hawkeye</code>.
      </p>
      <Code>{`/plugin marketplace add EssenceOfChaos/hawkeye
/plugin install hawkeye@hawkeye`}</Code>
      <p>
        Then ask “set up monitoring for this project”. Your code stays on your machine; HawkEye receives only the monitors you approve. The same plugin is
        available for <Link to="/docs/codex">Codex</Link>, and other coding agents that read skills can use the same{' '}
        <a href="https://github.com/EssenceOfChaos/hawkeye/tree/main/plugins/hawkeye">skill</a> with HawkEye’s MCP server configured as above.
      </p>

      <h2 id="tools">What Claude can do</h2>
      <ul>
        <li><strong>Read</strong> (any key): an account overview, your monitors and their state, uptime and response times, incidents and their updates, status pages and maintenance windows.</li>
        <li><strong>Add monitors</strong> (website, heartbeat or DNS) with a read and write key, on every plan.</li>
        <li><strong>Pause and resume monitors</strong>, one by one or every monitor with a tag (Pro and Agency).</li>
        <li>
          <strong>Suggest monitors for a domain</strong> (any key): Claude asks HawkEye to look at your site, as <Link to="/docs/getting-started#monitor">Set up from
          your domain</Link> does, and offers the suggestions to you before adding any.
        </li>
        <li><strong>Post updates on incidents</strong> and <strong>schedule maintenance</strong> (the organization’s owner only, as in the app), and delete them again.</li>
        <li>
          <strong>Help you <Link to="/docs/move-from-uptimerobot">move from UptimeRobot</Link> or <Link to="/docs/move-from-checkly">Checkly</Link></strong>: Claude gives you the import page, where you paste your
          key for that service (never in the chat), then reads the preview with you, asks you each question, and applies your answers with a read and write key.
        </li>
        <li>
          <strong>Set up and test <Link to="/docs/api-workflows">multi-step API checks</Link></strong>. Claude never sees passwords or keys: it names the
          secrets a check needs, and the check stays paused until you enter them in HawkEye. Claude asks before saving one, because its steps call your API
          on every run.
        </li>
      </ul>
      <p>
        Claude acts as you, in the organization the key belongs to, with your permissions, and no more. It can’t see or change your password, billing, team,
        alert destinations or API keys; applying an import adds the destinations it brings, as the import page does. It never sees monitor credentials, custom headers or request bodies. Every change Claude makes is in the
        organization’s security log, with the key or connected app it used.
      </p>

      <h2 id="confirm">Claude asks before public or destructive changes</h2>
      <p>
        Posting an incident update publishes it on your status pages at once, so it is marked as a change Claude must ask you about first, along with
        deleting an update or a maintenance window, and applying an import. You see exactly what will be posted before it is. Reading never needs your approval; other changes
        follow your Claude permission settings.
      </p>

      <h2 id="safety">Good to know</h2>
      <ul>
        <li>Apps you connected by signing in are listed under <strong>Connected apps</strong> on the API keys page, where you can disconnect them; HawkEye emails you whenever one is connected.</li>
        <li>A key used with Claude is an ordinary API key: it expires (after 90 days unless you chose otherwise), shows when it was last used, and you can revoke it at any time.</li>
        <li>Changes count toward the key’s limit of 30 a minute, shared with the API.</li>
        <li>Monitor names, incident summaries and updates are text people wrote or that came from your sites; HawkEye tells Claude to treat them as data, not instructions.</li>
      </ul>
    </>
  )
}

export function CodexDocs() {
  return (
    <>
      <p>
        HawkEye’s plugin for Codex, OpenAI’s coding agent, connects Codex to your HawkEye account and sets up monitoring from your repository. Ask “set up
        monitoring for this project”, or ask about your monitoring as you work: “what’s down right now?” or “how was uptime for the shop this month?”
      </p>

      <h2 id="install">Install the plugin</h2>
      <p>In a terminal with the Codex CLI installed, run:</p>
      <Code>{`codex plugin marketplace add EssenceOfChaos/hawkeye
codex plugin add hawkeye@hawkeye
codex mcp login hawkeye`}</Code>
      <p>
        The last command opens HawkEye’s sign-in page in your browser. Sign in (with your two-factor code if you use one), choose the organization Codex may
        use, and choose <strong>Read only</strong>, or <strong>Read and write</strong> to let Codex make changes too (on Free, only adding or importing monitors).
        Then start a new Codex session. <code>codex mcp list</code> shows whether you’re signed in.
      </p>
      <p>
        Signing in uses port 47831 on your computer to hand the sign-in back to Codex, so it must be free while you sign in. There is no key to copy: you can
        disconnect Codex at any time from <strong>Connected apps</strong> on HawkEye’s API keys page.
      </p>

      <h2 id="setup">Set up monitoring from your code</h2>
      <p>
        Ask Codex to “set up monitoring for this project”. It finds your production domain, your cron jobs and scheduled tasks (crontab, GitHub Actions
        schedules, Kubernetes CronJobs, platform crons and in-app schedulers) and your health endpoints, asks HawkEye to suggest monitors for your live site,
        and shows you one plan. Once you approve it, Codex creates the monitors, including a heartbeat for each job, and adds the ping to the end of each job.
      </p>
      <p>
        Ping addresses are read from environment variables or CI secrets, never written into your code, and Codex tells you which to set.
      </p>
      <p>Nothing is created and no file is changed before you approve. Your code stays on your machine; HawkEye receives only the monitors you approve.</p>

      <h2 id="api-key">Connect with an API key instead</h2>
      <p>
        To connect without signing in, for example on a server, create an <Link to="/docs/api">API key</Link> and add HawkEye’s MCP server to{' '}
        <code>~/.codex/config.toml</code>, with the key in the <code>HAWKEYE_API_KEY</code> environment variable:
      </p>
      <Code>{`[mcp_servers.hawkeye]
url = "https://hawkeye.observer/mcp"
bearer_token_env_var = "HAWKEYE_API_KEY"`}</Code>

      <h2 id="tools">What Codex can do</h2>
      <p>
        The same as Claude: read your monitors, uptime, incidents, status pages and maintenance windows, suggest monitors for a domain, add monitors, and
        with the right plan and role pause monitors, set up multi-step API checks, post incident updates, schedule maintenance and move your account
        from UptimeRobot or Checkly. See{' '}
        <Link to="/docs/claude#tools">what an assistant can do</Link> for the details.
      </p>
      <p>
        Codex acts as you, in the organization you chose, with your permissions, and no more. It can’t see or change your password, billing, team, alert
        destinations or API keys, and every change it makes is in the organization’s security log.
      </p>
    </>
  )
}

export function DeploysDocs() {
  return (
    <>
      <p>
        When you deploy your website or API, it restarts, and HawkEye would see it fail for a moment and alert you about something you did on purpose.
        Two lines in your CI pipeline fix that: one before the deploy quiets the alerts, one after it ends the quiet period and checks your sites right
        away, so a broken deploy fails the pipeline (and can roll back) instead of reaching your customers.
      </p>

      <h2 id="key">1. Create a deploy key</h2>
      <p>
        Open <strong>API keys</strong> from the account menu and create a key with <strong>Deploys only</strong> access (only the organization’s owner
        can). A deploy key can start and finish deploys and nothing else, not even read your monitors, so it’s safe to store as a CI secret. Save it as
        a secret named <code>HAWKEYE_DEPLOY_KEY</code>.
      </p>

      <h2 id="curl">2. Add two lines to your pipeline</h2>
      <p>Before deploying, quiet alerts for the monitors the deploy affects (here, the ones tagged <code>production</code>):</p>
      <Code>{`curl -fsS -X POST https://hawkeye.observer/api/v1/deploys \\
  -H "Authorization: Bearer $HAWKEYE_DEPLOY_KEY" \\
  -d tag=production -d note="$GIT_COMMIT"`}</Code>
      <p>
        After deploying, end the quiet period and check those monitors. If one is failing, HawkEye answers with an error and says which monitor failed
        and why, so the step fails. The retries give a freshly started site about a minute to come up:
      </p>
      <Code>{`curl -sS --fail-with-body --retry 5 --retry-delay 10 --retry-all-errors \\
  -X POST https://hawkeye.observer/api/v1/deploys/latest/finish \\
  -H "Authorization: Bearer $HAWKEYE_DEPLOY_KEY"`}</Code>
      <p>
        <code>latest</code> means the newest deploy started with the same key in the last day, so the two steps don’t need to pass anything between them.
        Leave out <code>tag</code> to cover every monitor.
      </p>

      <h2 id="github">GitHub Actions</h2>
      <p>HawkEye’s action wraps the same two calls and writes the result to the job summary:</p>
      <Code>{`- uses: EssenceOfChaos/hawkeye/actions/deploy@deploy-action-v1
  with:
    key: \${{ secrets.HAWKEYE_DEPLOY_KEY }}
    step: start
    tag: production

- run: ./deploy.sh

- uses: EssenceOfChaos/hawkeye/actions/deploy@deploy-action-v1
  with:
    key: \${{ secrets.HAWKEYE_DEPLOY_KEY }}
    step: finish`}</Code>

      <h2 id="gitlab">GitLab CI</h2>
      <p>Each <code>&gt;</code> block is one command, folded over several lines:</p>
      <Code>{`deploy:
  script:
    - >
      curl -fsS -X POST https://hawkeye.observer/api/v1/deploys
      -H "Authorization: Bearer $HAWKEYE_DEPLOY_KEY"
      -d tag=production -d note="$CI_COMMIT_SHORT_SHA"
    - ./deploy.sh
    - >
      curl -sS --fail-with-body --retry 5 --retry-delay 10 --retry-all-errors
      -X POST https://hawkeye.observer/api/v1/deploys/latest/finish
      -H "Authorization: Bearer $HAWKEYE_DEPLOY_KEY"`}</Code>

      <h2 id="options">Options</h2>
      <ul>
        <li><code>tag</code>: the monitors with this tag. Leave it out for every monitor.</li>
        <li><code>minutes</code>: when alerts come back on by themselves if the pipeline never finishes (1 to 120, default 15).</li>
        <li><code>note</code>: a commit, version or pipeline link, shown under <strong>Maintenance</strong> and in the security log.</li>
        <li><code>?verify=false</code> on finish: just end the quiet period, without a check.</li>
      </ul>

      <h2 id="details">Good to know</h2>
      <ul>
        <li>
          While a deploy is open, HawkEye keeps checking, but those monitors don’t open incidents or send alerts, and the time doesn’t count against
          uptime. Your public status pages don’t show it as maintenance.
        </li>
        <li>
          Starting a deploy again for the same monitors (a retried pipeline step) extends it rather than opening a second one. Alerts are always back on
          after <code>minutes</code>, even if the pipeline crashed before finishing.
        </li>
        <li>
          The check after a deploy covers up to 10 monitors (heartbeats and paused monitors are skipped) and allows about 20 seconds; a failing monitor is
          tried once more. Its results aren’t added to the check history: once alerts are back on, the regular checks decide whether there’s an outage.
        </li>
        <li>
          Quieting alerts is part of maintenance windows, on Pro and Agency. The check on its own works on every plan, including Free:{' '}
          <code>POST /api/v1/deploys/check</code> with the same <code>tag</code>.
        </li>
        <li>Recent deploys are listed under <strong>Maintenance</strong> for 30 days, and every start and finish is in the security log.</li>
      </ul>
    </>
  )
}


export function ClientLinksDocs() {
  return (
    <>
      <p>
        A client link is a private page for one client: their monitors, uptime, incidents and monthly reports, with no login. Send it to a client
        instead of a screenshot, and they can check on their sites whenever they like. Client links are on the Pro (3 links) and Agency (50 links)
        plans.
      </p>

      <h2 id="make">Make a client link</h2>
      <ol>
        <li>Tag the client’s monitors on the <strong>Monitors</strong> page, for example with their name (<strong>Manage tags</strong>, or select monitors and add a tag).</li>
        <li>
          Choose <strong>Share with a client</strong> next to the tag, or <strong>New client link</strong> under <strong>Client links</strong> on the{' '}
          <strong>Status pages</strong> page.
        </li>
        <li>Enter the client’s name, which becomes the page’s title, and choose what the page offers (below).</li>
        <li>
          Copy the address and send it to your client. <strong>It is shown only once:</strong> HawkEye keeps a fingerprint of it, not the address, so
          it can’t be shown again. If it’s lost, make a new one.
        </li>
      </ol>
      <p>
        The page follows the tag: tag another of the client’s monitors and it appears on their page, remove the tag and it disappears. Deleting the
        tag ends the link.
      </p>

      <h2 id="what">What your client sees</h2>
      <ul>
        <li>At the top, whether everything is up. If something is down, the page names it and shows the updates you post, before anything else.</li>
        <li>Each monitor’s name, what kind of check it is, and whether it is up, down, paused or in scheduled maintenance.</li>
        <li>Uptime over the last 24 hours, 7, 30 and 90 days (as far as your plan keeps history), with a bar for each day.</li>
        <li>The average response time over the last 30 days, or run time for scheduled jobs.</li>
        <li>Past incidents, with when they started and ended, and the updates you posted on them.</li>
        <li>
          <strong>Monthly reports</strong> (on by default): each monitor’s PDF report for the last three months, with your name and logo on Agency.
        </li>
        <li>
          <strong>The kind of failure</strong> (off by default): incidents also say what happened in plain words, such as “Timed out” or “Server
          error (503)”.
        </li>
      </ul>
      <p>
        Never shown: monitor addresses, request settings, error messages, response text, failure details, AI analyses, or anything about your other
        clients. On Agency, the page carries your report name and logo and no HawkEye branding.
      </p>

      <h2 id="private">Keeping it private</h2>
      <ul>
        <li>Anyone with the address can see the page, so send it only to your client. It isn’t listed anywhere, and search engines are told not to index it.</li>
        <li>
          The secret part of the address comes after <code>#</code>, which browsers never send to any server, so it doesn’t end up in other sites’
          logs or analytics.
        </li>
        <li><strong>Make a new link</strong> replaces the address: the old one stops working at once. <strong>Revoke</strong> ends the link.</li>
        <li>You can set a date after which the link stops working by itself. Otherwise it lasts until you revoke it.</li>
        <li>The list shows when each link was last opened, so you can see whether your client uses it. HawkEye records nothing else about visitors.</li>
        <li>Making, changing, replacing and revoking links is up to the organization’s owner, and each is recorded in the security log.</li>
      </ul>
    </>
  )
}

export function MoveFromUptimeRobot() {
  return (
    <>
      <p>
        HawkEye reads your UptimeRobot account and brings across your monitors, alert contacts and integrations, maintenance windows and status pages.
        You see what will move and answer a few questions first; nothing is created until you press Import. It works on every plan.
      </p>

      <h2 id="key">1. Get a read-only API key</h2>
      <p>
        In UptimeRobot, open <strong>Integrations &amp; API</strong>, then <strong>API</strong>, and copy the <strong>Read-only API key</strong>. HawkEye
        refuses a key that can make changes. The key is used once, to read your account, and is not kept.
      </p>

      <h2 id="read">2. Read your account</h2>
      <p>
        On the <strong>Monitors</strong> page choose <strong>Quick Setup</strong>, then <Link to="/monitors/import/uptimerobot">Import from UptimeRobot</Link>, paste the read-only API key and
        choose <strong>Read my account</strong>. The preview lists what moves as is, what moves with a change (and what the change is), and what can’t
        move and why. Untick anything you don’t want. The preview is kept for 24 hours, and its address reopens it in another tab.
      </p>
      <p>
        If you’re on a paid UptimeRobot plan and HawkEye would cost less, the preview also compares prices: UptimeRobot’s monthly list price for your
        plan beside the cheapest HawkEye plan that holds everything being moved, at the same check intervals. It uses list prices because UptimeRobot
        doesn’t share what you pay, so if you pay yearly or are on an older plan, yours may be lower.
      </p>

      <h2 id="questions">3. Answer the questions</h2>
      <p>Where something doesn’t move exactly, HawkEye asks, with the choice it recommends already picked. For example:</p>
      <ul>
        <li><strong>Ping monitors:</strong> HawkEye doesn’t send pings, so it offers a website check of the same address.</li>
        <li><strong>Port monitors on 80 or 443:</strong> checked as websites, which also confirms the server answers.</li>
        <li><strong>Monthly maintenance windows:</strong> repeat weekly on the same weekday, or leave them out.</li>
        <li><strong>Checks faster than your plan allows:</strong> check at your plan’s fastest interval, or leave them out.</li>
        <li><strong>Mattermost:</strong> HawkEye can send its Slack alerts there.</li>
      </ul>

      <h2 id="after">4. Import, then finish the switch</h2>
      <p>
        If your plan doesn’t have room for every monitor, the preview says how many fit: untick some, or upgrade first. Maintenance windows need the Pro or
        Agency plan, and a status page on your own domain needs Agency; on other plans the preview lists them as can’t move, or moves the page to
        HawkEye’s address.
      </p>
      <p>The summary lists what was created, what was already in HawkEye, what was left out, and what’s left for you to do:</p>
      <ul>
        <li><strong>Heartbeat monitors</strong> get a new ping address and arrive paused, so they don’t alert before the job moves. Point each job at it, then resume the monitor.</li>
        <li><strong>Status pages</strong> arrive unpublished, so you can check them first. A custom domain needs its DNS record changed to HawkEye.</li>
        <li><strong>Webhooks</strong> now receive HawkEye’s signed JSON. Each signing secret is shown once in the summary: store it where your receiver can read it.</li>
        <li><strong>Telegram</strong> is connected through HawkEye’s own bot, from the Alerts page.</li>
      </ul>
      <p>
        Only the organization’s owner can add alert destinations, maintenance windows and status pages; a member’s import lists them as not imported,
        and the owner can import again later. Importing again never duplicates what is already in HawkEye.
      </p>

      <h2 id="claude">Or ask Claude</h2>
      <p>
        With HawkEye <Link to="/docs/claude">connected to Claude</Link>, ask “move my monitors from UptimeRobot”. Claude gives you the import page: you paste the
        key there, never in the chat. Claude then reads the preview with you, asks you each question, and asks before applying your answers. It needs a read and
        write connection and a verified email address, and it never sees passwords, webhook addresses or signing secrets: a webhook’s secret isn’t shown
        through Claude, so the summary says how to get a new one.
      </p>

      <h2 id="not-yet">What doesn’t move yet</h2>
      <ul>
        <li>Your uptime history and response times: they stay in UptimeRobot, and uptime in HawkEye starts fresh.</li>
        <li>Status page email subscribers, passwords and logos.</li>
        <li>SMS, voice call and mobile app alerts: your email destinations get the alerts instead.</li>
        <li>UDP, visual comparison and third-party service monitors, and DNS records other than A, AAAA, MX, NS and TXT.</li>
      </ul>
      <p>
        UptimeRobot keeps checking until you turn its monitors off. Run both for a day if you like, then pause them in UptimeRobot.
      </p>

      <h2 id="privacy">Privacy</h2>
      <p>
        HawkEye reads your UptimeRobot account only when you ask, with a key it does not keep, and reads your plan’s name only to compare prices. Passwords and webhook addresses being moved are held
        encrypted until you import (for up to about two days), and afterwards HawkEye keeps only counts of what couldn’t move, for 13 months.
      </p>
    </>
  )
}

export function MoveFromCheckly() {
  return (
    <>
      <p>
        HawkEye reads your Checkly account and brings across your API and URL checks, heartbeats, TCP, DNS and SSL checks, alert channels and maintenance
        windows. You see what will move and answer a few questions first; nothing is created until you press Import, and nothing changes in Checkly. It
        works on every plan.
      </p>
      <p>
        Checks that run a script (browser, Playwright and multi-step checks) can’t move. Keep those in Checkly for now: the preview counts them, and can
        tell you when HawkEye’s browser checks launch.
      </p>

      <h2 id="key">1. Make an API key</h2>
      <p>
        On a paid Checkly plan, open <strong>Account settings</strong>, then <strong>API keys</strong>, and make a service key with the{' '}
        <strong>Read Only</strong> role. The free Hobby plan has only personal keys, which can also make changes. HawkEye accepts either, only ever reads
        with it, uses it once and doesn’t keep it. Delete the key in Checkly when you’re done.
      </p>

      <h2 id="read">2. Read your account</h2>
      <p>
        On the <strong>Monitors</strong> page choose <strong>Quick Setup</strong>, then <Link to="/monitors/import/checkly">Import from Checkly</Link>, paste the key and choose{' '}
        <strong>Read my account</strong>. If the key can see several accounts, HawkEye asks which one. The preview lists what moves as is, what moves with
        a change (and what the change is), and what can’t move and why. Untick anything you don’t want. The preview is kept for 24 hours.
      </p>
      <p>
        If you’re on a paid Checkly plan, HawkEye can take every active check and would cost less, the preview also compares prices: Checkly’s monthly list
        price for your plan, add-ons and check runs beside the cheapest HawkEye plan that holds everything. If you pay yearly or have a discount, you may
        pay Checkly less than that.
      </p>

      <h2 id="questions">3. Answer the questions</h2>
      <p>Where something doesn’t move exactly, HawkEye asks, with the choice it recommends already picked. For example:</p>
      <ul>
        <li><strong>Ping and SSL checks:</strong> HawkEye offers a website check of the same host, which includes certificate warnings.</li>
        <li><strong>Checks faster than your plan allows:</strong> check at your plan’s fastest interval, or leave them out.</li>
        <li><strong>Requests that change data (POST, PUT, PATCH and DELETE):</strong> if they run more often than every 5 minutes, say whether they’re safe to repeat that often. If so,
          they keep their speed, up to every minute; if not, they run every 5 minutes. On HawkEye Free, every 5 minutes is the fastest.</li>
        <li><strong>Checks whose assertions can’t move:</strong> import them to check only that the address answers, or leave them out.</li>
      </ul>

      <h2 id="settings">What happens to each check’s settings</h2>
      <ul>
        <li><strong>Assertions:</strong> status codes, JSON values and text in the body move where HawkEye has the same rule. Every one that doesn’t move is listed on its monitor.</li>
        <li><strong>Groups:</strong> each check keeps the address, headers, sign-in and assertions it gets from its group, and the group’s name becomes a tag.</li>
        <li><strong>Variables:</strong> replaced by their values. Checkly doesn’t share the value of a secret, so a monitor that uses one arrives paused, and the summary says what to enter. A locked value is kept only as the monitor’s credential; used anywhere else, it is left out for you to add.</li>
        <li><strong>Locations:</strong> the nearest HawkEye locations, up to your plan’s number. HawkEye has fewer than Checkly, so several can become one; the preview says when.</li>
      </ul>

      <h2 id="after">4. Import, then finish the switch</h2>
      <p>The summary lists what was created, what was already in HawkEye, what was left out, and what’s left for you to do:</p>
      <ul>
        <li><strong>Heartbeats</strong> get a new ping address and arrive paused. Point each job at it, then resume the monitor.</li>
        <li><strong>Monitors that need a secret</strong> arrive paused. Edit each one, enter the value, then resume it.</li>
        <li><strong>Webhooks</strong> now receive HawkEye’s signed JSON. Each signing secret is shown once in the summary: store it where your receiver can read it.</li>
      </ul>
      <p>
        TCP monitors and maintenance windows need the Pro or Agency plan. HawkEye repeats windows daily or weekly, and offers a monthly one as weekly. Only the organization’s owner can add alert destinations and maintenance windows;
        a member’s import lists them as not imported, and the owner can import again later. Importing again never duplicates what is already in HawkEye.
      </p>

      <h2 id="claude">Or ask Claude</h2>
      <p>
        With HawkEye <Link to="/docs/claude">connected to Claude</Link>, ask “move my checks from Checkly”. Claude gives you the import page: you paste the key
        there, never in the chat. Claude then reads the preview with you, asks you each question, and asks before applying your answers. It needs a read and
        write connection and a verified email address, and it never sees passwords, webhook addresses or signing secrets.
      </p>

      <h2 id="not-yet">What doesn’t move yet</h2>
      <ul>
        <li>Browser, Playwright and multi-step checks, and any check with a setup or teardown script. You can rebuild a multi-step check as a <Link to="/docs/api-workflows">multi-step API check</Link>.</li>
        <li>Checks that run from a private location. HawkEye has its own <Link to="/docs/private-locations">private locations</Link>.</li>
        <li>gRPC and traceroute checks, port and DNS checks that expect to fail, and DNS records other than A, AAAA, MX, NS and TXT.</li>
        <li>Status pages: Checkly’s list services that aren’t linked to checks. Make a new one in HawkEye and choose its monitors.</li>
        <li>SMS, phone, PagerDuty and Opsgenie channels, and Slack through Checkly’s own app. HawkEye alerts Slack and PagerDuty too: add those on the <strong>Alerts</strong> page.</li>
        <li>Your check history, which stays in Checkly.</li>
      </ul>
      <p>Checkly keeps checking until you turn its checks off. Run both for a day if you like, then switch them off in Checkly.</p>

      <h2 id="privacy">Privacy</h2>
      <p>
        HawkEye reads your Checkly account only when you ask, with a key it does not keep, and reads your plan and add-ons only to compare prices. Scripts are
        never kept. Passwords, tokens and webhook addresses being moved are held encrypted until you import (for up to about two days), and afterwards
        HawkEye keeps only counts of what couldn’t move and how often those checks ran, for 13 months.
      </p>
    </>
  )
}

export function PrivateLocations() {
  return (
    <>
      <p>
        HawkEye checks your sites from its own servers on the internet, so it can’t reach what only your network can: an intranet, an internal API, a
        database on a private address, or a host name only your DNS knows.
      </p>
      <p>
        A private location is a small agent you run inside that network. Monitors
        you assign to it are checked from there, with the same checks, alerts and incidents as any other monitor. Private locations are on the Pro (1
        location) and Agency (5 locations) plans, and each monitor can run from up to 5 of them.
      </p>

      <h2 id="how">How it works</h2>
      <ul>
        <li>
          The agent only makes outbound HTTPS connections to HawkEye. It asks for the checks due at its location, runs them, and sends back the
          results, so you open no ports and nothing on the internet can reach it.
        </li>
        <li>
          A monitor runs from HawkEye’s locations or from your private locations, never both. From a private location it can check private
          addresses, internal host names (such as <code>intranet</code>) and any port, for websites, multi-step API checks, TCP ports and DNS
          records. DNS lookups use the resolver of the machine the agent runs on. Heartbeat monitors don’t need a location.
        </li>
        <li>The agent’s key belongs to that one location. It can only fetch that location’s checks and report their results.</li>
      </ul>

      <h2 id="setup">Set up a private location</h2>
      <ol>
        <li>
          As the organization’s owner, open <strong>Private locations</strong> from your account menu, choose <strong>Add a private location</strong>{' '}
          and give it a name, such as the office or the data center it runs in.
        </li>
        <li>
          Copy the agent key. HawkEye shows it once. Then run the agent on a machine inside the network with Docker:
          <CodeBlock>{`docker run -d --name hawkeye-agent --restart unless-stopped \\
  -e HAWKEYE_AGENT_KEY=hka_your_key \\
  -e HAWKEYE_AGENT_ALLOW=10.0.0.0/8,*.internal.example.com \\
  ghcr.io/essenceofchaos/hawkeye-agent:latest`}</CodeBlock>
          Or download it for Linux, macOS or Windows from the <a href="https://github.com/EssenceOfChaos/hawkeye/releases?q=agent&amp;expanded=true">agent releases</a>{' '}
          and run <code>hawkeye-agent</code> with the same settings, for example as a systemd service.
        </li>
        <li>Reload the Private locations page after a few seconds: the location shows as <strong>Online</strong>, with the agent’s host name and version.</li>
        <li>
          Add or edit a monitor and, under <strong>Check from</strong>, choose your location under <strong>Your private locations</strong>.
        </li>
      </ol>
      <p>
        Every release is signed. To check a download, verify <code>SHA256SUMS</code> with cosign, then the file against it:
      </p>
      <CodeBlock>{`cosign verify-blob --bundle SHA256SUMS.bundle \\
  --certificate-identity-regexp 'https://github.com/EssenceOfChaos/hawkeye/.github/workflows/agent-release.yml@refs/tags/agent-v.*' \\
  --certificate-oidc-issuer https://token.actions.githubusercontent.com SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS`}</CodeBlock>
      <p>
        The agent’s source is published so your security team can read it, and you may build it yourself, unmodified, from a release’s source.
        It is licensed under our <Link to="/terms">Terms</Link> (“Agent software”) for use with your HawkEye subscription.
      </p>

      <h2 id="allow">Choose what the agent may reach</h2>
      <p>
        The agent enforces its own rules, on your machine, where HawkEye can’t change them. We recommend setting <code>HAWKEYE_AGENT_ALLOW</code>{' '}
        to the networks and host names you want monitored: then the agent checks only those, whatever monitors are added in HawkEye. Entries are
        separated by commas or spaces, and each is an address (<code>10.1.2.3</code>), a network (<code>10.0.0.0/8</code>), a host name
        (<code>intranet.example.com</code>) or every name under a domain (<code>*.internal.example.com</code>).
      </p>
      <ul>
        <li>Without an allow list, the agent may reach everything its machine can, except the addresses below.</li>
        <li><code>HAWKEYE_AGENT_DENY</code> takes entries in the same form, which are never reached even when allowed.</li>
        <li>Cloud metadata and link-local addresses (<code>169.254.0.0/16</code>) are always refused, so a monitor can’t read the machine’s cloud credentials.</li>
        <li>
          The machine itself (<code>localhost</code>, <code>127.0.0.1</code>) is refused unless the allow list names it. Add it to monitor a service
          running on the agent’s own machine. In Docker, <code>localhost</code> is the container itself.
        </li>
      </ul>

      <h2 id="settings">Settings</h2>
      <ul>
        <li><code>HAWKEYE_AGENT_KEY</code>: the location’s agent key. Required.</li>
        <li><code>HAWKEYE_AGENT_ALLOW</code> and <code>HAWKEYE_AGENT_DENY</code>: what checks may and may not reach, as above.</li>
        <li><code>HAWKEYE_AGENT_CONCURRENCY</code>: how many checks run at once, from 1 to 100. The default is 10.</li>
        <li>
          <code>HAWKEYE_AGENT_HEALTH_ADDR</code>: where the agent serves <code>GET /health</code> for your own orchestrator, such as{' '}
          <code>127.0.0.1:9300</code>. The Docker image turns it on and runs <code>hawkeye-agent healthcheck</code> as its health check.
        </li>
        <li><code>HAWKEYE_URL</code>: HawkEye’s address. Leave it out; it is only for testing.</li>
      </ul>
      <p>
        <code>hawkeye-agent version</code> prints the version, and <code>hawkeye-agent licenses</code> the license and third-party notices.
      </p>

      <h2 id="offline">When the agent stops</h2>
      <p>
        If HawkEye hasn’t heard from the agent for 90 seconds, the location counts as offline. You get one alert, at the destinations of the
        monitors that run from it, and another when it’s back. While it’s offline, its monitors show <strong>Location offline</strong> instead of
        reporting your services as down, no incidents open or close, and the time counts as no data in uptime rather than downtime.
      </p>
      <p>
        A monitor that runs from several private locations is decided by the ones still online. It never falls back to HawkEye’s own locations.
      </p>

      <h2 id="keys">Agent keys</h2>
      <p>
        Agent keys don’t expire unless you set a date, because an expired key stops monitoring. To replace one without a gap, open{' '}
        <strong>Keys</strong> on the location, create a second key, restart the agent with it, check the location is online, then revoke the old key.
      </p>
      <p>
        If you set an expiry date, the organization’s owner is emailed a week before and again when it expires. Key changes, and an agent
        calling in from a new address, are recorded in the security log.
      </p>

      <h2 id="update">Update the agent</h2>
      <p>
        The agent never updates itself, so you decide when it changes. If an agent falls behind the oldest version HawkEye supports, HawkEye
        stops giving it work: the location shows <strong>Update needed</strong>, its monitors show <strong>Agent needs an update</strong>, the
        offline alert says to update it, and the organization’s owner gets one email. To update with Docker, pull the image and start the
        container again with the same key:
      </p>
      <CodeBlock>{`docker pull ghcr.io/essenceofchaos/hawkeye-agent:latest
docker rm -f hawkeye-agent
docker run -d --name hawkeye-agent --restart unless-stopped \\
  -e HAWKEYE_AGENT_KEY=hka_your_key \\
  ghcr.io/essenceofchaos/hawkeye-agent:latest`}</CodeBlock>
      <p>
        Without Docker, download the latest release, check it as above, replace <code>hawkeye-agent</code> and restart it. The agent keeps its
        key, and checks start again as soon as it calls in.
      </p>

      <h2 id="troubleshooting">Troubleshooting</h2>
      <ul>
        <li>
          <strong>Waiting for its agent:</strong> the agent hasn’t connected yet. Read its log (<code>docker logs hawkeye-agent</code>). “HawkEye
          refused the agent key” means the key is wrong, revoked or expired: create a new one under <strong>Keys</strong>. The machine needs outbound HTTPS (port 443) to <code>hawkeye.observer</code>.
        </li>
        <li>
          <strong>A check fails with “Destination is not permitted”:</strong> the target isn’t in <code>HAWKEYE_AGENT_ALLOW</code>, or it is in{' '}
          <code>HAWKEYE_AGENT_DENY</code>. Add it to the allow list and restart the agent.
        </li>
        <li>
          <strong>An internal host name doesn’t resolve:</strong> the agent uses its machine’s resolver. In Docker, start the container on a
          network that can resolve it, or add <code>--dns</code> with your internal DNS server.
        </li>
        <li>
          <strong>Beyond your plan:</strong> after a downgrade, HawkEye keeps the oldest locations your plan includes and stops giving work to the
          rest. Upgrade, or delete a location you no longer need.
        </li>
        <li>
          <strong>Update needed:</strong> HawkEye refuses agents older than the oldest version it supports, and the agent’s log says which
          version to install. <a href="#update">Update the agent</a>.
        </li>
      </ul>
      <p>Only monitor systems you run or are authorized to monitor.</p>
    </>
  )
}

// Checked against internal/notifications (buildWebhook, buildRequest, Sign) and the dispatcher's retries. The example request was made by that code,
// and both signature examples were run against it.
const WEBHOOK_EXAMPLE = `POST /hooks/hawkeye HTTP/1.1
Content-Type: application/json
User-Agent: HawkEye-Alerts/1
X-HawkEye-Event: outage
X-HawkEye-Delivery: 7d3c2b1a-0000-4000-8000-00000000abcd
X-HawkEye-Timestamp: 1797861795
X-HawkEye-Signature: sha256=be099e3dfc4a9d75aab53c5319b9d36cbfb6d7a90c06193b22346224a47cbfaf

{
  "event": "outage",
  "sent_at": "2026-12-21T14:03:15Z",
  "monitor": {
    "id": "0b6f9a52-6c1e-4f43-9d0e-2a7d51c3e8f1",
    "name": "Shop checkout",
    "type": "http",
    "url": "https://shop.example.com/checkout"
  },
  "incident": {
    "started_at": "2026-12-21T14:02:47Z",
    "resolved_at": null,
    "cause": "Received HTTP 503",
    "snapshot": {
      "response": {
        "status_code": 503,
        "content_type": "text/html",
        "size_bytes": 162,
        "server_addr": "203.0.113.10",
        "timings": { "dns_ms": 4, "connect_ms": 21, "tls_ms": 38, "wait_ms": 1204, "redirects": 0 }
      },
      "changes": [{ "field": "status", "before": "200", "after": "503" }],
      "locations": [
        { "region": "eu-central", "name": "Frankfurt", "status": "down", "error": "Received HTTP 503", "checked_at": "2026-12-21T14:02:47Z" }
      ]
    }
  },
  "url": "https://hawkeye.observer/incidents"
}`

const VERIFY_NODE = `import crypto from 'node:crypto'

// rawBody: the request body exactly as it arrived (a Buffer or string), before any JSON parsing.
export function verifyHawkEye(rawBody, headers, secret) {
  const timestamp = headers['x-hawkeye-timestamp'] ?? ''
  const signature = headers['x-hawkeye-signature'] ?? ''
  if (!/^\\d+$/.test(timestamp) || Math.abs(Date.now() / 1000 - Number(timestamp)) > 300) return false // more than 5 minutes off: refuse
  const expected = 'sha256=' + crypto.createHmac('sha256', secret).update(\`\${timestamp}.\`).update(rawBody).digest('hex')
  return signature.length === expected.length && crypto.timingSafeEqual(Buffer.from(signature), Buffer.from(expected))
}`

const VERIFY_PYTHON = `import hashlib
import hmac
import time


def verify_hawkeye(raw_body: bytes, headers, secret: str) -> bool:
    """raw_body: the request body exactly as it arrived, before any JSON parsing."""
    timestamp = headers.get("X-HawkEye-Timestamp", "")
    signature = headers.get("X-HawkEye-Signature", "")
    if not timestamp.isdigit() or abs(time.time() - int(timestamp)) > 300:
        return False  # more than 5 minutes off: refuse
    expected = "sha256=" + hmac.new(secret.encode(), timestamp.encode() + b"." + raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(signature, expected)`

const VERIFY_GO = `import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"
)

// VerifyHawkEye reports whether a request came from HawkEye.
// rawBody is the request body exactly as it arrived, before any JSON parsing.
func VerifyHawkEye(rawBody []byte, header http.Header, secret string) bool {
	timestamp := header.Get("X-HawkEye-Timestamp")
	ts, err := strconv.ParseUint(timestamp, 10, 63)
	if age := time.Now().Unix() - int64(ts); err != nil || age > 300 || age < -300 {
		return false // more than 5 minutes off: refuse
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(rawBody)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(header.Get("X-HawkEye-Signature")), []byte(expected))
}`

const VERIFY_PHP = `<?php
// $rawBody: the request body exactly as it arrived, before any JSON parsing: file_get_contents('php://input').
// $timestamp, $signature: $_SERVER['HTTP_X_HAWKEYE_TIMESTAMP'] ?? '' and $_SERVER['HTTP_X_HAWKEYE_SIGNATURE'] ?? ''.
function verify_hawkeye(string $rawBody, string $timestamp, string $signature, string $secret): bool
{
    if (!ctype_digit($timestamp) || abs(time() - (int) $timestamp) > 300) {
        return false; // more than 5 minutes off: refuse
    }
    $expected = 'sha256=' . hash_hmac('sha256', $timestamp . '.' . $rawBody, $secret);
    return hash_equals($expected, $signature);
}`

const VERIFY_RUBY = `require "openssl"

# raw_body: the request body exactly as it arrived, before any JSON parsing (request.raw_post in Rails).
# timestamp, signature: the X-HawkEye-Timestamp and X-HawkEye-Signature headers.
def verify_hawkeye(raw_body, timestamp, signature, secret)
  timestamp = timestamp.to_s
  return false unless timestamp.match?(/\\A\\d+\\z/) && (Time.now.to_i - timestamp.to_i).abs <= 300 # more than 5 minutes off: refuse

  expected = "sha256=" + OpenSSL::HMAC.hexdigest("SHA256", secret, "#{timestamp}.#{raw_body}")
  OpenSSL.secure_compare(expected, signature.to_s)
end`

export function WebhooksDocs() {
  return (
    <>
      <p>
        A webhook sends each HawkEye alert to your own address as a signed JSON request. Use it to connect HawkEye to anything it doesn’t send to
        directly: your own code, a ticketing system, or an automation tool such as n8n or Zapier that can receive a webhook. For n8n,{' '}
        <Link to="/docs/n8n">Use HawkEye with n8n</Link> goes through it step by step.
      </p>

      <h2 id="add">Add a webhook</h2>
      <ol>
        <li>Open <strong>Alerts</strong> in HawkEye and choose <strong>Webhook</strong> as the channel.</li>
        <li>Enter your endpoint’s address and choose <strong>Add destination</strong>.</li>
        <li>
          HawkEye sends a signed <code>test</code> request first and saves the webhook only if your endpoint answers with a 2xx status. Then it shows the
          webhook’s <strong>signing secret</strong>, which starts with <code>whsec_</code>. Copy it now: it is shown only once.
        </li>
      </ol>
      <p>
        The address must use HTTPS on the standard port (443) and a host name, not an IP address, and it must be reachable from the internet. Only the
        organization’s owner can add destinations, after verifying their email address. Like any destination, a webhook can get alerts for all monitors or
        only for monitors with chosen tags, and <strong>Send test alert</strong> on the Alerts page sends another test request.
      </p>

      <h2 id="request">What HawkEye sends</h2>
      <p>Every alert is a <code>POST</code> with a JSON body and these headers:</p>
      <ul>
        <li><code>X-HawkEye-Event</code>: what happened, such as <code>outage</code> or <code>recovery</code>. It is also the body’s <code>event</code>.</li>
        <li><code>X-HawkEye-Delivery</code>: an ID for this alert that stays the same when HawkEye sends it again. Test requests have none.</li>
        <li><code>X-HawkEye-Timestamp</code>: when this request was sent, in Unix seconds.</li>
        <li><code>X-HawkEye-Signature</code>: <code>sha256=</code> followed by the request’s signature. See <a href="#verify">Verify the signature</a>.</li>
      </ul>
      <p>An outage of a website monitor looks like this:</p>
      <Code>{WEBHOOK_EXAMPLE}</Code>
      <p>
        The body arrives on one line; it is spread out here to read. The signature is for the one-line body, which is why your code must check the
        body exactly as it arrived.
      </p>
      <p>Every body has these fields:</p>
      <ul>
        <li><code>event</code>: the event, as in the table below.</li>
        <li><code>sent_at</code>: when this request was sent.</li>
        <li><code>url</code>: where to look in HawkEye, such as the incidents page or the monitor.</li>
        <li>
          <code>monitor</code>: the monitor’s <code>id</code>, <code>name</code>, <code>type</code> and <code>url</code>. The type is <code>http</code> (websites,
          APIs and multi-step API checks), <code>heartbeat</code> (cron jobs), <code>dns</code> or <code>tcp</code>. A heartbeat has no URL, a DNS or TCP
          monitor gives its host name, and a TCP monitor adds its <code>port</code>. Domain and private location alerts have no monitor.
        </li>
      </ul>
      <p>
        The rest depends on the event. Ignore fields you don’t use, and answer events you don’t handle with a 2xx status too, so HawkEye doesn’t send them
        again.
      </p>

      <h2 id="events">Events</h2>
      <table className="doc-table doc-table-stack">
        <thead><tr><th>Event</th><th>Sent when</th></tr></thead>
        <tbody>
          <tr><td className="nowrap"><code>outage</code></td><td>An outage is confirmed. Details in <code>incident</code>.</td></tr>
          <tr><td className="nowrap"><code>recovery</code></td><td>The monitor is back. Details in <code>incident</code>.</td></tr>
          <tr><td className="nowrap"><code>ssl_expiry</code></td><td>A certificate expires in 30, 14, 7 or 1 days, or has expired. Details in <code>certificate</code>.</td></tr>
          <tr><td className="nowrap"><code>domain_expiry</code></td><td>A domain registration expires in 30, 14, 7 or 1 days, or has expired. Details in <code>domain</code>.</td></tr>
          <tr><td className="nowrap"><code>slow</code><br /><code>slow_recovery</code></td><td>Responses stay slower than the monitor’s limit, and when they are fast again. Details in <code>slowdown</code>.</td></tr>
          <tr><td className="nowrap"><code>dns_change</code><br /><code>dns_change_closed</code></td><td>A DNS record changes, and when the change is accepted or reverted. Details in <code>dns_change</code>.</td></tr>
          <tr><td className="nowrap"><code>flapping</code><br /><code>flapping_ended</code></td><td>A monitor keeps going down and coming back, and when it settles. Details in <code>flapping</code>.</td></tr>
          <tr><td className="nowrap"><code>location_offline</code><br /><code>location_online</code></td><td>A private location’s agent stops calling in, and when it is back. Details in <code>location</code>.</td></tr>
          <tr><td className="nowrap"><code>test</code></td><td>You add the webhook or choose Send test alert. No other fields.</td></tr>
        </tbody>
      </table>
      <ul>
        <li>
          <strong><code>incident</code></strong>: <code>started_at</code>, <code>resolved_at</code> (null until it is over) and <code>cause</code>. An outage of a
          website, API or multi-step check adds a <code>snapshot</code> of what the confirming check saw and what changed since the last good check (never the
          response body). A recovery adds <code>ai_analysis</code> when AI incident analysis is on and wrote one; it may be wrong.
        </li>
        <li><strong><code>certificate</code></strong>: <code>expires_at</code> and <code>warning_days</code> (30, 14, 7, 1, or 0 once expired).</li>
        <li><strong><code>domain</code></strong>: <code>name</code>, <code>expires_at</code> and <code>warning_days</code>.</li>
        <li>
          <strong><code>slowdown</code></strong>: <code>started_at</code>, <code>resolved_at</code>, <code>threshold_ms</code>, <code>peak_ms</code> (the slowest
          response), <code>kind</code> (<code>threshold</code> or <code>usual</code>) and, when known, <code>cause</code>.
        </li>
        <li>
          <strong><code>dns_change</code></strong>: <code>record_type</code>, the answers <code>before</code> and <code>after</code>, <code>status</code>
          (<code>open</code>, <code>accepted</code> or <code>reverted</code>), <code>detected_at</code> and <code>closed_at</code>.
        </li>
        <li>
          <strong><code>flapping</code></strong>: <code>started_at</code>, <code>ended_at</code>, the number of <code>outages</code> and its <code>status</code>.
          An outage or recovery of a monitor that was flapping carries it too.
        </li>
        <li><strong><code>location</code></strong>: the location’s <code>id</code> and <code>name</code>, <code>offline_at</code> and <code>online_at</code>.</li>
      </ul>

      <h2 id="verify">Verify the signature</h2>
      <p>
        Anyone who finds your endpoint’s address can send it requests, so check that each webhook request came from HawkEye before acting on it. The signature is an
        HMAC-SHA256 of the timestamp, a full stop and the raw body, keyed with your signing secret and written in hex:
      </p>
      <ol>
        <li>Read the <code>X-HawkEye-Timestamp</code> header and refuse the request if it is more than 5 minutes from your clock, so an old request can’t be replayed.</li>
        <li>Compute <code>sha256=</code> plus the hex HMAC-SHA256 of <code>{'<timestamp>.<raw body>'}</code> with your signing secret.</li>
        <li>Compare it with <code>X-HawkEye-Signature</code> using a constant-time comparison, and refuse the request if they differ.</li>
      </ol>
      <p>
        Use the body exactly as it arrived, before parsing it as JSON: parsing and writing it again changes the bytes, and the signature no longer matches.
        HawkEye signs every attempt again when it sends it, so retried requests pass the 5-minute check too.
      </p>
      <p>The same check in Node.js, Python, Go, PHP and Ruby:</p>
      <CodeTabs label="Signature check in your language">
        <CodeTab label="Node.js"><Code>{VERIFY_NODE}</Code></CodeTab>
        <CodeTab label="Python">
          <p>
            <code>headers</code> is your framework’s request headers, which look names up without regard to case (for example <code>request.headers</code> in
            Flask or Django).
          </p>
          <Code>{VERIFY_PYTHON}</Code>
        </CodeTab>
        <CodeTab label="Go"><Code>{VERIFY_GO}</Code></CodeTab>
        <CodeTab label="PHP"><Code>{VERIFY_PHP}</Code></CodeTab>
        <CodeTab label="Ruby"><Code>{VERIFY_RUBY}</Code></CodeTab>
      </CodeTabs>

      <h2 id="retries">Answering, retries and duplicates</h2>
      <ul>
        <li>
          Answer with any 2xx status within 10 seconds. Do slow work, such as opening a ticket, after you have answered, or HawkEye counts the request as
          failed and sends it again.
        </li>
        <li>
          A timeout, a network error, <code>408</code>, <code>429</code> or a <code>5xx</code> status is retried after 1 minute, 5 minutes, 15 minutes, 1 hour and
          3 hours, six attempts in all. A <code>Retry-After</code> header in seconds on a <code>429</code> or <code>503</code> is followed when it asks for
          longer, up to 3 hours.
        </li>
        <li>Any other <code>4xx</code> status, such as <code>404</code> or <code>410</code>, stops the retries at once.</li>
        <li>
          An alert can arrive more than once, for example when your endpoint did the work but answered too late. Use <code>X-HawkEye-Delivery</code> to
          skip one you have already handled.
        </li>
        <li>
          A retried alert can arrive after a later one, such as an outage after its recovery. Go by the times in the body, such
          as <code>started_at</code> and <code>resolved_at</code>, not by the order requests arrive in.
        </li>
      </ul>

      <h2 id="good-to-know">Good to know</h2>
      <ul>
        <li>
          Each alert is its own request. Chat channels and email combine alerts that arrive together into one message, but webhooks never do, so your code
          sees every monitor separately.
        </li>
        <li>Alert delays, quiet hours and routing by tags work for webhooks as for every destination. Set them on the monitor and on the Alerts page.</li>
        <li>
          To get a new signing secret, remove the webhook on the Alerts page and add it again. The old secret stops working when you remove it, and no alerts
          go to that address in between.
        </li>
        <li>Requests never contain passwords, API keys, the monitor’s request headers or the content of a failed response.</li>
      </ul>
    </>
  )
}

/** The n8n expressions of the signature check, as the guide's nodes and the workflows in public/n8n use them (n8nTemplates.test.ts). */
export const N8N_CHECK = {
  signed: "{{ $('Webhook').first().json.headers['x-hawkeye-timestamp'] }}.{{ $json.rawBody }}",
  recent:
    "{{ /^\\d+$/.test($('Webhook').first().json.headers['x-hawkeye-timestamp'] ?? '') && Math.abs($now.toSeconds() - Number($('Webhook').first().json.headers['x-hawkeye-timestamp'])) <= 300 }}",
  signature: "{{ $('Webhook').first().json.headers['x-hawkeye-signature'] ?? '' }}",
  expected: 'sha256={{ $json.expectedSignature }}',
  body: "{{ $('Webhook').first().json.body }}",
  delivery: "{{ $('Webhook').first().json.headers['x-hawkeye-delivery'] ?? $execution.id }}",
}

export function N8nDocs() {
  return (
    <>
      <p>
        n8n is a workflow automation tool you can use in the cloud or run yourself. Connect it to HawkEye to run a workflow on every alert (open a
        ticket, post where HawkEye doesn’t, restart a service) or to read and change your monitoring from a workflow. You don’t need a special node:
        n8n’s built-in <strong>Webhook</strong> and <strong>HTTP Request</strong> nodes do it. This guide was tested with n8n 3.8.
      </p>

      <h2 id="templates">Start from a ready-made workflow</h2>
      <p>
        Download one, open a new workflow in n8n, choose <strong>…</strong> next to its name and then <strong>Import JSON</strong>, and pick the file.
        (Pasting the file’s contents onto the canvas works too.) Each opens with a note saying what to set up before you publish it.
      </p>
      <ul>
        <li>
          <a href="/n8n/hawkeye-alerts-starter.json" download>Alerts, checked and sorted by event</a>: every alert with its signature checked and repeats
          skipped, then a branch each for outages, recoveries, expiring certificates and domains, tests and everything else. Start here for a workflow
          of your own.
        </li>
        <li>
          <a href="/n8n/hawkeye-outage-linear-slack.json" download>Outage to Linear and Slack</a>: opens a Linear issue for each outage and posts it to a Slack
          channel, and posts again when the monitor is back.
        </li>
        <li>
          <a href="/n8n/hawkeye-new-client-monitor.json" download>A monitor for each new client</a>: an n8n form that takes a client’s name and website and adds
          a monitor tagged with the client’s name, creating the tag if it’s new. Needs a read and write API key on Pro or Agency.
        </li>
        <li>
          <a href="/n8n/hawkeye-daily-incident-digest.json" download>Weekday digest in Slack</a>: every weekday at 9:00, a Slack message listing the open
          incidents and how long each has been open, or an all-clear.
        </li>
      </ul>
      <p>The rest of this page explains how they work, to change them or build your own.</p>

      <h2 id="alerts">Run a workflow on every alert</h2>
      <ol>
        <li>
          In n8n, create a workflow and add a <strong>Webhook</strong> node. Set <strong>HTTP Method</strong> to <code>POST</code> and leave{' '}
          <strong>Respond</strong> on <strong>Immediately</strong>. Under <strong>Options</strong>, add <strong>Raw Body</strong> and turn it on: the
          signature check below needs the body exactly as it arrived.
        </li>
        <li>
          <strong>Publish</strong> the workflow, then copy the <strong>Production URL</strong> from the Webhook node. Not the Test URL: that one listens
          only for 2 minutes after you choose <strong>Listen for test event</strong>, so later alerts would be refused.
        </li>
        <li>
          In HawkEye, open <strong>Alerts</strong>, choose <strong>Webhook</strong> as the channel, paste the Production URL and choose{' '}
          <strong>Add destination</strong>. HawkEye sends a test request, n8n answers it, and HawkEye shows the webhook’s{' '}
          <strong>signing secret</strong> (it starts with <code>whsec_</code>). Copy it now: it is shown only once.
        </li>
      </ol>
      <p>
        Answering <strong>Immediately</strong> matters twice over. HawkEye waits 10 seconds for an answer and sends the alert again if none comes, and the
        test request has to succeed before you have the secret to check it with.
      </p>
      <p>
        HawkEye sends webhooks only to HTTPS addresses on the standard port (443) with a host name. n8n Cloud addresses already are. A self-hosted n8n
        must be reachable from the internet over HTTPS on port 443, not on n8n’s own port 5678: put it behind a reverse proxy, and set{' '}
        <code>WEBHOOK_URL</code> to its public address so the Webhook node shows the right URL.
      </p>

      <h2 id="verify">Check the alert’s webhook signature</h2>
      <p>
        Your workflow’s address is long and random, but anyone who learns it can send it requests. Check each request’s signature before acting on it:
      </p>
      <ol>
        <li>
          Add an <strong>Extract from File</strong> node after the Webhook node. Set <strong>Operation</strong> to{' '}
          <strong>Extract From Text File</strong>, <strong>Input Binary Field</strong> to <code>data</code> and{' '}
          <strong>Destination Output Field</strong> to <code>rawBody</code>.
        </li>
        <li>
          Add a <strong>Crypto</strong> node. Set <strong>Action</strong> to <strong>Hmac</strong>, <strong>Type</strong> to <strong>SHA256</strong>,{' '}
          <strong>Property Name</strong> to <code>expectedSignature</code> and <strong>Encoding</strong> to <strong>HEX</strong>. Create a credential
          for it with your signing secret as the <strong>Hmac Secret</strong>. Set <strong>Value</strong> to this expression:
          <Code>{N8N_CHECK.signed}</Code>
        </li>
        <li>
          Add an <strong>If</strong> node with two conditions, both required. The first is a <strong>Boolean</strong>, <strong>is true</strong>, and
          checks that the alert is at most 5 minutes old:
          <Code>{N8N_CHECK.recent}</Code>
        </li>
        <li>
          The second is a <strong>String</strong>, <strong>is equal to</strong>. In the first field, put the signature HawkEye sent:
          <Code>{N8N_CHECK.signature}</Code>
          In the second, the one you computed:
          <Code>{N8N_CHECK.expected}</Code>
        </li>
        <li>
          On the If node’s <strong>false</strong> output, add a <strong>Stop and Error</strong> node with a message such as “Not from HawkEye”.
        </li>
        <li>
          On its <strong>true</strong> output, add an <strong>Edit Fields</strong> node with <strong>Mode</strong> set to <strong>JSON</strong> and
          this as the JSON, which passes on the alert itself. Then publish the workflow again.
          <Code>{N8N_CHECK.body}</Code>
        </li>
      </ol>
      <p>
        These are expressions, so switch each field from <strong>Fixed</strong> to <strong>Expression</strong> before you paste. They look for a node
        named <code>Webhook</code>: if yours has another name, change it in each one.
      </p>
      <p>
        A request that isn’t from HawkEye, or is more than 5 minutes old, stops the workflow with an error you can see under{' '}
        <strong>Executions</strong>. After a genuine one, the next nodes can use <code>{'{{ $json.event }}'}</code>,{' '}
        <code>{'{{ $json.monitor.name }}'}</code> and the other fields in <Link to="/docs/webhooks#request">the webhook guide</Link>.
      </p>
      <p>
        In the ready-made workflows, the first test HawkEye sends fails this check, because the signing secret isn’t in the credential yet. Save the
        secret, then choose <strong>Send test alert</strong> in HawkEye to try again. n8n keeps the secret encrypted and out of the workflow, so you can
        export or share the workflow without it.
      </p>

      <h2 id="use">Use the alert</h2>
      <ul>
        <li>
          Branch on what happened with a <strong>Switch</strong> node on <code>{'{{ $json.event }}'}</code>: <code>outage</code> and{' '}
          <code>recovery</code> for incidents, <code>ssl_expiry</code> and <code>domain_expiry</code> for renewals, and{' '}
          <Link to="/docs/webhooks#events">the other events</Link>. Send <code>test</code> nowhere, or somewhere harmless.
        </li>
        <li>
          Choose <strong>Send test alert</strong> on the destination in HawkEye whenever you want a request to try the workflow with. It reaches the
          published workflow, so its run appears under <strong>Executions</strong>.
        </li>
      </ul>
      <p>
        HawkEye can send the same alert twice when n8n didn’t answer in time. If a repeat would matter (a second ticket, a second page), add a{' '}
        <strong>Remove Duplicates</strong> node after the Edit Fields node. Set <strong>Operation</strong> to{' '}
        <strong>Remove Items Processed in Previous Executions</strong>, <strong>Keep Items Where</strong> to <strong>Value Is New</strong>, and{' '}
        <strong>Value to Dedupe On</strong> to:
      </p>
      <Code>{N8N_CHECK.delivery}</Code>
      <p>Test requests have no delivery ID, so each falls back to its own run’s ID and gets through.</p>

      <h2 id="api">Call HawkEye from a workflow</h2>
      <p>
        The other direction works through HawkEye’s API: a morning message listing open incidents, pausing monitors while a workflow does maintenance,
        or adding a monitor whenever a new site goes live.
      </p>
      <ol>
        <li>
          <Link to="/docs/api#keys">Create an API key</Link> in HawkEye. Make it read only unless the workflow changes something. Changes need a read and
          write key: on Free it can only add monitors, on Pro and Agency it can make any change.
        </li>
        <li>
          Add an <strong>HTTP Request</strong> node. Set <strong>Authentication</strong> to <strong>Generic Credential Type</strong> and{' '}
          <strong>Generic Auth Type</strong> to <strong>Bearer Auth</strong>, then create a credential with your key as the{' '}
          <strong>Bearer Token</strong>. n8n keeps it encrypted and out of the workflow.
        </li>
        <li>Set the method and URL. For example:</li>
      </ol>
      <Code>{`GET  https://hawkeye.observer/api/v1/incidents?status=open
GET  https://hawkeye.observer/api/v1/monitors
POST https://hawkeye.observer/api/v1/monitors/<monitor-id>/pause
POST https://hawkeye.observer/api/v1/monitors/<monitor-id>/resume`}</Code>
      <p>
        Responses are JSON, so the next nodes can use their fields directly. <Link to="/docs/api#what">What a key can reach</Link> lists the rest. To
        quiet alerts during a deploy, <Link to="/docs/deploys">Deploys and CI</Link> is made for it.
      </p>

      <h2 id="troubleshooting">If it doesn’t work</h2>
      <ul>
        <li><strong>HawkEye can’t add the webhook</strong>: the workflow isn’t published, the address is the Test URL, or a self-hosted n8n isn’t reachable over HTTPS on port 443.</li>
        <li><strong>The Extract from File node can’t find the body</strong>: turn on <strong>Raw Body</strong> in the Webhook node’s options and publish again.</li>
        <li><strong>Every alert ends at Stop and Error</strong>: open the run and look at the If node. If the signatures differ, the secret in the Crypto credential isn’t this webhook’s. It can’t be shown again: remove the webhook in HawkEye, add it again and save the new one.</li>
        <li><strong>The signatures match but the alert is still refused</strong>: the clock where n8n runs is more than 5 minutes off.</li>
      </ul>
    </>
  )
}
