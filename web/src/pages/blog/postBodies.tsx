import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { Callout } from '../../components/Callout'
import { CodeBlock } from '../../components/CodeBlock'

// The words of each blog post; its title, date and descriptions are in src/blogPosts.ts. Every h2 and h3 needs an id: "On this page" lists them.
// Facts about cron were checked against Debian 12's cron in a container (December 28, 2026). Don't name the outside service that watches HawkEye.

function Table({ head, rows }: { head: string[]; rows: ReactNode[][] }) {
  return (
    <div className="post-table">
      <table className="doc-table">
        <thead><tr>{head.map((h) => <th key={h} scope="col">{h}</th>)}</tr></thead>
        <tbody>{rows.map((cells, i) => <tr key={i}>{cells.map((c, j) => <td key={j}>{c}</td>)}</tr>)}</tbody>
      </table>
    </div>
  )
}

const code = (text: string) => <code>{text}</code>

export function CronJobNotRunning() {
  return (
    <>
      <p>
        When your crontab isn’t working, ask one question first: did cron start the job? The answer is in the log, and it rules out half the possible
        causes at once.
      </p>

      <h2 id="log">Start with the log</h2>
      <p>Look for your command around the time it should have run. On Debian and Ubuntu:</p>
      <CodeBlock>{'journalctl -u cron --since today'}</CodeBlock>
      <p>
        On Red Hat and Fedora the service is called <code>crond</code>, so use <code>journalctl -u crond</code>. Some systems also write to{' '}
        <code>/var/log/syslog</code> or <code>/var/log/cron</code>.
      </p>
      <Table head={['What you see', 'What it means']} rows={[
        ['A line with your command', <>Cron started it, so the problem is in the command. Go to <a href="#started">Cron started it, but it failed</a>.</>],
        ['Other jobs, but not yours', <>Cron is working, but not for this job. Go to <a href="#not-started">Cron never started it</a>.</>],
        ['Nothing at all', <>Cron itself may be stopped. <a href="#service">Check the service</a> first.</>],
      ]} />

      <h2 id="not-started">Cron never started it</h2>

      <h3 id="service">The cron service isn’t running</h3>
      <CodeBlock>{'systemctl status cron'}</CodeBlock>
      <p>
        If it’s stopped, <code>sudo systemctl enable --now cron</code> starts it now and at every boot. Containers are a common surprise here: most images
        don’t run cron unless you start it.
      </p>

      <h3 id="crontab">You’re looking at the wrong crontab</h3>
      <p>
        Every user has their own. <code>crontab -l</code> lists yours, and <code>sudo crontab -u www-data -l</code> lists another user’s. A job you added
        with <code>sudo crontab -e</code> belongs to root.
      </p>
      <p>Files in <code>/etc/cron.d</code> have two rules of their own:</p>
      <ul>
        <li>Each line needs a user name between the schedule and the command.</li>
        <li>On Debian and Ubuntu, a file with a dot in its name is ignored. <code>backup.sh</code> never runs, but <code>backup</code> does.</li>
      </ul>

      <h3 id="schedule">The schedule isn’t what you meant</h3>
      <p>
        Don’t count on <code>crontab</code> to catch a typo. When we gave Debian 12 a job for hour 30, it saved the line without a word. Paste yours into
        our free <Link to="/tools/cron-expression-explainer">cron expression generator</Link> to see it in plain English with its next five runs. If the
        fields are new to you, start with <Link to="/blog/what-is-a-cron-expression">what a cron expression is</Link>.
      </p>

      <h3 id="time-zone">The server is in another time zone</h3>
      <p>
        Cron follows the server’s clock, which is often set to UTC. Run <code>timedatectl</code> to see it. If the job ran, but hours from when you
        expected, this is why.
      </p>

      <h2 id="started">Cron started it, but it failed</h2>

      <h3 id="output">First, save the output</h3>
      <p>Cron tries to email a job’s output, and on many servers that email goes nowhere. Send it to a file instead:</p>
      <CodeBlock>{'0 2 * * * /home/you/backup.sh >> /home/you/backup.log 2>&1'}</CodeBlock>
      <p>The <code>2&gt;&amp;1</code> part includes the errors. After the next run, the file often names the cause:</p>
      <Table head={['The error', 'The usual fix']} rows={[
        [code('not found'), <>Use the command’s full path. <a href="#path">Cron’s <code>PATH</code> is short</a>.</>],
        [code('Permission denied'), <>Make the script executable with <code>chmod +x</code>, and check who the job runs as.</>],
        [code('No such file or directory'), <>Use full paths for files too. Cron starts jobs in the user’s home folder.</>],
        ['The file stays empty', <>The command may be cut off at a <a href="#percent">percent sign</a>, or it may have worked without printing anything.</>],
      ]} />

      <h3 id="path">Cron can’t find the command</h3>
      <p>
        This is why a script can work when you run it and fail from cron. Your shell loads a long <code>PATH</code> from your profile. Cron doesn’t read
        your profile, and on Debian its <code>PATH</code> is only <code>/usr/bin:/bin</code>.
      </p>
      <p>Run <code>which node</code>, or whichever command it is, and use the full path it prints. Or set <code>PATH</code> at the top of the crontab:</p>
      <CodeBlock>{'PATH=/usr/local/bin:/usr/bin:/bin\n0 2 * * * /home/you/backup.sh'}</CodeBlock>
      <p>The same goes for environment variables such as passwords and API addresses. If they’re set in <code>.bashrc</code>, cron doesn’t have them.</p>

      <h3 id="percent">There’s a percent sign in the command</h3>
      <p>
        In a crontab, <code>%</code> means a new line, so everything after it is cut off. Dates are the usual victim. Put a backslash in front:
      </p>
      <CodeBlock>{'0 2 * * * tar -czf /backups/$(date +\\%F).tar.gz /srv/app'}</CodeBlock>

      <h2 id="reproduce">Try it the way cron does</h2>
      <p>You don’t have to wait for the next run. This starts your script with almost nothing set, much as cron would:</p>
      <CodeBlock>{'cd ~ && env -i HOME="$HOME" PATH=/usr/bin:/bin SHELL=/bin/sh /bin/sh -c \'/home/you/backup.sh\''}</CodeBlock>
      <p>Run it as the same user the job belongs to. If it fails here, you can fix it and try again right away.</p>

      <h2 id="kubernetes">If it’s a Kubernetes CronJob</h2>
      <p>The same question applies, with different commands:</p>
      <CodeBlock>{'kubectl get cronjob backup\nkubectl describe cronjob backup\nkubectl get jobs'}</CodeBlock>
      <p>
        If <code>SUSPEND</code> says <code>True</code>, nothing will start. If there is a job for the run, Kubernetes did its part: read that job’s logs with{' '}
        <code>kubectl logs job/&lt;job-name&gt;</code>.
      </p>

      <h2 id="next-time">Hear about it next time</h2>
      <p>
        The hard part of a cron failure is noticing it. A job that never starts can’t report an error, so have it check in when it succeeds:
      </p>
      <CodeBlock>{'0 2 * * * /home/you/backup.sh && curl -fsS -m 10 --retry 5 -o /dev/null https://hawkeye.observer/ping/<your-token>'}</CodeBlock>
      <p>
        Give HawkEye the same schedule and time zone. If a ping doesn’t arrive on time, you get an alert, whether the script failed, the line was deleted or
        the server was off. <Link to="/blog/the-backup-warning-nobody-saw">We learned this from our own backup</Link>.
      </p>
      <Callout>
        <Link to="/cron-job-monitoring">Cron job monitoring</Link> is on every HawkEye plan, including Free.
      </Callout>
    </>
  )
}

export function WhatIsACronExpression() {
  return (
    <>
      <p>
        A cron expression is a line of five fields that tells a scheduler when to run a job. This one means 8:30 AM, Monday through Friday:
      </p>
      <CodeBlock>{'30 8 * * 1-5'}</CodeBlock>
      <p>
        Cron, the scheduler built into Linux and other Unix systems, made the format popular. Kubernetes CronJobs, GitHub Actions and many hosting
        platforms use it too.
      </p>

      <h2 id="format">The cron format: five fields</h2>
      <p>The fields are separated by spaces and always come in this order:</p>
      <Table head={['Field', 'Allowed values', 'In the example']} rows={[
        ['Minute', '0–59', <>{code('30')}: at 30 minutes past</>],
        ['Hour', '0–23', <>{code('8')}: in the 8 AM hour</>],
        ['Day of month', '1–31', <>{code('*')}: any</>],
        ['Month', '1–12 or JAN–DEC', <>{code('*')}: every month</>],
        ['Day of week', '0–6 or SUN–SAT (0 is Sunday)', <>{code('1-5')}: Monday through Friday</>],
      ]} />
      <p>
        Hours use the 24-hour clock, so 8 PM is <code>20</code>. The minute comes first, which is easy to get backward: <code>8 30 * * *</code> isn’t 8:30.
        It can’t run at all, because there is no hour 30.
      </p>

      <h2 id="symbols">The four symbols</h2>
      <Table head={['Symbol', 'Means', 'Example']} rows={[
        [code('*'), 'Every value', <>{code('0 * * * *')}<br />Every hour, on the hour</>],
        [code(','), 'A list', <>{code('0 9,17 * * *')}<br />9:00 AM and 5:00 PM every day</>],
        [code('-'), 'A range', <>{code('0 9 * * 1-5')}<br />9:00 AM on weekdays</>],
        [code('/'), 'A step', <>{code('*/15 * * * *')}<br />Every 15 minutes</>],
      ]} />
      <p>
        You can combine them. <code>*/15 9-16 * * 1-5</code> runs every 15 minutes from 9:00 AM through 4:45 PM on weekdays.
      </p>

      <h2 id="examples">Common cron expressions</h2>
      <Table head={['Schedule', 'Expression']} rows={[
        ['Every 5 minutes', code('*/5 * * * *')],
        ['Every hour', code('0 * * * *')],
        ['Every day at 2:30 AM', code('30 2 * * *')],
        ['Every Sunday at midnight', code('0 0 * * 0')],
        ['The 1st of each month at midnight', code('0 0 1 * *')],
        ['Every three months, on the 1st at midnight', code('0 0 1 */3 *')],
      ]} />
      <Callout>
        To make your own, pick a schedule in our free{' '}
        <Link to="/tools/cron-expression-explainer?cron=30%208%20*%20*%201-5">cron expression generator</Link>, or paste one you already have. It shows the
        schedule in plain English and the next five runs in your time zone.
      </Callout>

      <h2 id="mistakes">Mistakes that catch people out</h2>
      <p>These are all valid. They just don’t do what they seem to.</p>

      <h3 id="both-days">Setting both day fields</h3>
      <p>
        <code>0 12 13 * 5</code> looks like noon on Friday the 13th. It actually runs on every 13th and on every Friday. When both day fields are set,
        standard cron runs on days that match either one.
      </p>
      <p>If you need both to match, schedule one and have the job check the other before it does any work.</p>

      <h3 id="steps">Steps that don’t divide evenly</h3>
      <p>
        <code>*/45 * * * *</code> doesn’t run every 45 minutes. Steps start again each hour, so it runs at :00 and :45, with gaps of 45 and then 15 minutes.
        In the minute field, only steps that divide 60 evenly, such as 5, 10, 15, 20 and 30, keep a steady gap.
      </p>

      <h3 id="time-zone">Forgetting the time zone</h3>
      <p>
        The expression doesn’t say which time zone it means. The scheduler decides, and many servers run in UTC. On one of those,{' '}
        <code>30 8 * * 1-5</code> runs at 3:30 AM in New York in winter and 4:30 AM in summer.
      </p>
      <p>Some schedulers let you choose. Kubernetes, for example, has a <code>timeZone</code> setting on each CronJob.</p>

      <h3 id="clock-change">Scheduling in the hour the clocks change</h3>
      <p>
        Where daylight saving applies, one hour is skipped in spring and another happens twice in fall. In most of the US, a job set for 2:30 AM falls in the
        skipped hour. Some schedulers skip that run, and others run it just after the change.
      </p>
      <p>If a job must run exactly once a day, schedule it outside those hours or in UTC.</p>

      <h3 id="month-end">Counting on the 31st</h3>
      <p>
        <code>0 0 31 * *</code> isn’t “the last day of the month.” It runs only in the seven months that have a 31st. And <code>0 0 30 2 *</code> never runs
        at all, because February has no 30th.
      </p>

      <h3 id="quartz">Copying from a Quartz example</h3>
      <p>
        Quartz, a scheduler for Java, puts a seconds field first, so its expressions have six or seven fields. It also numbers the days from 1 for Sunday, so{' '}
        <code>1-5</code> means Sunday through Thursday there. Day names such as <code>MON-FRI</code> mean the same thing in both.
      </p>

      <h2 id="did-it-run">The right expression can still fail</h2>
      <p>
        A cron expression says when a job should run. It can’t tell you whether it did. The server might have been off, someone might have removed the line, or
        the script might have failed at the first step. <Link to="/blog/the-backup-warning-nobody-saw">Our own backup had that gap</Link>.
      </p>
      <p>The fix is to have the job report in when it succeeds:</p>
      <CodeBlock>{'30 8 * * 1-5 /usr/local/bin/report.sh && curl -fsS -m 10 --retry 5 -o /dev/null https://hawkeye.observer/ping/<your-token>'}</CodeBlock>
      <p>
        Give HawkEye the same expression and time zone, and it knows when to expect each run. If one is missed, you get an alert. A weekday job is never called
        late on a Saturday. <Link to="/cron-job-monitoring">Cron job monitoring</Link> is on every HawkEye plan, including Free.
      </p>
      <p>Already have a job that isn’t running? <Link to="/blog/cron-job-not-running">Here’s how to find out why</Link>.</p>

      <h2 id="questions">Common questions</h2>
      <h3 id="five-stars">What does <code>* * * * *</code> mean?</h3>
      <p>Every minute of every day. Each field allows every value.</p>
      <h3 id="seconds">Can cron run a job every 30 seconds?</h3>
      <p>
        Not with one line, because the smallest unit is a minute. <Link to="/blog/crontab-every-5-minutes#thirty-seconds">Two lines can do it</Link>, or use a
        scheduler that supports seconds.
      </p>
      <h3 id="expression-or-job">Is a cron expression the same as a cron job?</h3>
      <p>
        No. The expression is the schedule. The cron job is the schedule plus the command it runs. A crontab is the file that lists them.
      </p>
      <h3 id="daily">What does <code>@daily</code> mean?</h3>
      <p>
        It’s a shortcut for <code>0 0 * * *</code>, midnight every day. Many schedulers also accept <code>@hourly</code>, <code>@weekly</code>,{' '}
        <code>@monthly</code> and <code>@yearly</code>.
      </p>
    </>
  )
}

export function BackupWarning() {
  return (
    <>
      <p>
        On December 23, a routine deploy of HawkEye failed. Our deploy script said the secret manager had rejected our credentials, so it stopped and rolled
        back.
      </p>
      <p>
        The credentials were fine. The secret manager sits behind Cloudflare, which had started refusing Python’s default User-Agent. Our script never reached
        the login. We gave it its own User-Agent, and deploys worked again.
      </p>
      <p>Then we asked what else used that script. The answer was our nightly backup.</p>

      <h2 id="failure">The failure nobody would have heard about</h2>
      <p>
        Every night, a cron job dumps our database, encrypts it, uploads it and checks the uploaded size. It then saves an encrypted copy of our server
        settings, which we’d need if we ever lost the secret manager.
      </p>
      <p>
        That second step used the blocked script. When it failed, the job wrote a warning to a log file on the server and carried on. The database backup itself
        had the same gap: if it had failed, that would have gone only to the log too.
      </p>
      <p>
        The database backup still worked, and a deploy on December 22 had logged in normally, so the block was new. But we found the problem because an unrelated
        deploy broke, not because anything told us.
      </p>
      <Callout warn>We build a product that watches cron jobs, and we hadn’t set up a monitor for one of our most important ones.</Callout>

      <h2 id="quiet">Why cron failures stay quiet</h2>
      <p>A broken website gets noticed because people visit it. Nobody visits a backup. You find out it’s broken on the day you need it.</p>
      <p>
        An uptime check won’t help, because the site stays up. Error alerts won’t catch everything either: if the server is off or the crontab entry is gone, the
        job never starts, so there’s no error to report.
      </p>
      <p>The fix is to turn it around. Have the job check in when it succeeds, and raise an alert when it doesn’t.</p>

      <h2 id="one-line">Start with one line</h2>
      <CodeBlock>{'0 2 * * * /usr/local/bin/backup.sh && curl -fsS -m 10 --retry 5 -o /dev/null https://hawkeye.observer/ping/<your-token>'}</CodeBlock>
      <p>
        The <code>&amp;&amp;</code> means the ping is sent only if the backup succeeds. If no ping arrives by the scheduled time plus a grace period, you get an
        alert.
      </p>
      <p>To hear about failures right away, send the exit status instead:</p>
      <CodeBlock>{'0 2 * * * /usr/local/bin/backup.sh; curl -fsS -m 10 --retry 5 -o /dev/null https://hawkeye.observer/ping/<your-token>/$?'}</CodeBlock>
      <p>Zero counts as success. Anything else alerts at once.</p>

      <h2 id="two-results">That line wouldn’t have caught our bug</h2>
      <p>
        Our script treated the settings copy as optional. When it failed, the script printed a warning and still exited with 0. A monitor watching the exit
        status would have stayed green.
      </p>
      <p>
        So we now report two results: one for the database backup, and one for the settings copy. If a job does two things you’d miss separately, give each its
        own monitor.
      </p>
      <p>
        A ping also has limits. It proves the job reported success, not that the backup can be restored. Only a test restore proves that.
      </p>

      <h2 id="outside">Who watches the monitor?</h2>
      <p>
        Our backup reports to a separate service that runs outside our own servers, not to HawkEye. If our server goes down, it can’t be the thing that tells
        us. If you run your own monitoring, have something outside it watch it too.
      </p>

      <h2 id="check-yours">Check yours today</h2>
      <p>
        List your scheduled jobs. For each one, ask: if this stopped tonight, how would I find out? If the answer is “I’d check the log” or “a customer would tell
        us,” add a monitor.
      </p>
      <p>
        Heartbeat monitoring is included in every HawkEye plan, including Free. <Link to="/docs/cron-job-monitoring">The setup guide</Link> has examples for
        cron, systemd, Kubernetes, GitHub Actions and more.
      </p>
    </>
  )
}

// Cloudflare's causes and limits are from its own pages on errors 520, 521, 522 and 524 (read December 28, 2026); the curl commands were tried against nginx.
export function Error520() {
  return (
    <>
      <p>
        Error 520 comes from Cloudflare, the service that sits between many websites and their visitors. It means Cloudflare reached the website’s server, but
        the answer was empty or made no sense. The full message is “Web server is returning an unknown error.”
      </p>
      <p>
        <strong>Just visiting the site?</strong> The problem is almost always on the website’s side. Reload the page after a minute. If only one site does this
        to you, clear your cookies for that site and try again. After that, only its owner can fix it.
      </p>
      <p>
        <strong>Is it your site?</strong> Work through the three checks below. They take a few minutes and tell you where to look.
      </p>

      <h2 id="ask-server">Check 1: ask your server directly</h2>
      <p>
        Skip Cloudflare and send a request straight to your server. Replace <code>203.0.113.10</code> with your server’s own IP address, which is in
        Cloudflare’s DNS settings, and use the address of a page that fails:
      </p>
      <CodeBlock>{'curl -svo /dev/null --resolve example.com:443:203.0.113.10 https://example.com/'}</CodeBlock>
      <p>
        If curl complains about the certificate, add <code>-k</code>. That’s normal when your server uses a certificate made only for Cloudflare.
      </p>
      <Table head={['What you see', 'What it means']} rows={[
        [<><code>Empty reply from server</code>, or the connection closes early</>, <>Your server is dropping the request. Go to <a href="#error-log">check 2</a>.</>],
        [<>A normal answer, such as <code>HTTP/1.1 200 OK</code></>, <>Your server is fine with you but not with Cloudflare. Go to <a href="#only-cloudflare">check 3</a>.</>],
        [<><code>Connection refused</code> or a timeout</>, 'The server is down, or its firewall blocks you too. Start with the server itself.'],
      ]} />
      <p>Try it a few times. A 520 that comes and goes often means the server crashes on some requests and not others.</p>

      <h2 id="error-log">Check 2: read the server’s error log</h2>
      <p>Look at the minute the error happened. For nginx, then Apache:</p>
      <CodeBlock>{'sudo tail -n 50 /var/log/nginx/error.log\nsudo tail -n 50 /var/log/apache2/error.log'}</CodeBlock>
      <p>On Red Hat and Fedora, Apache’s log is <code>/var/log/httpd/error_log</code>.</p>
      <p>These are the usual finds:</p>
      <ul>
        <li>
          <strong>A crash.</strong> In Apache, look for <code>exit signal Segmentation fault</code>. Cloudflare says 520s are common with PHP applications that
          crash the web server. Undo the last thing you changed, such as a plugin, an extension or a PHP upgrade.
        </li>
        <li>
          <strong>Out of memory.</strong> <code>sudo journalctl -k | grep -i "out of memory"</code> shows whether Linux stopped a process to free memory.
        </li>
        <li>
          <strong>Nothing at all.</strong> The request may never have reached the web server. Go to <a href="#only-cloudflare">check 3</a>.
        </li>
      </ul>

      <h2 id="only-cloudflare">Check 3: look for what only Cloudflare sees</h2>

      <h3 id="firewall">Your firewall blocks Cloudflare</h3>
      <p>
        To your server, all visitors seem to come from a small set of Cloudflare addresses. A firewall or security plugin can mistake that for an attack.
        Allow every range on <a href="https://www.cloudflare.com/ips" rel="noopener">Cloudflare’s list</a>, then check that tools such as Fail2ban aren’t
        blocking them again.
      </p>

      <h3 id="headers">The headers are too big</h3>
      <p>
        Cloudflare refuses response headers over 128 KB. Too many cookies are the usual reason. This prints the size in bytes:
      </p>
      <CodeBlock>{'curl -so /dev/null -D - --resolve example.com:443:203.0.113.10 https://example.com/ | wc -c'}</CodeBlock>
      <p>
        A typical page is well under 10,000. If yours is close to 128,000, look for an application or plugin that sets a new cookie on every request. Try it
        signed in as well, since that’s when most cookies are set.
      </p>

      <h3 id="http2">HTTP/2 is set up wrong</h3>
      <p>
        If your server offers HTTP/2 but doesn’t handle it properly, Cloudflare shows a 520. To test this, turn off <strong>HTTP/2 to Origin</strong> in
        Cloudflare, under <strong>Speed</strong>, then <strong>Settings</strong>, then <strong>Protocol Optimization</strong>. If the errors stop, fix HTTP/2
        on your server before you turn it back on.
      </p>

      <h3 id="origin-pulls">Your server expects a certificate from Cloudflare</h3>
      <p>
        If you use Authenticated Origin Pulls, both sides have to be set up. When only Cloudflare’s side is, the result can be a 520.
      </p>

      <h2 id="right-now">Need the site back right now?</h2>
      <p>
        In Cloudflare’s DNS settings, switch the record from <strong>Proxied</strong> to <strong>DNS only</strong>. Visitors then go straight to your server.
        This only helps if check 1 gave you a normal answer.
      </p>
      <Callout warn>
        While it’s off, you lose Cloudflare’s protection, your server’s address is public, and your server needs a certificate that browsers trust. Switch it
        back when you’re done.
      </Callout>

      <h2 id="similar-errors">520, 521, 522 or 524?</h2>
      <p>They look alike, but each one points to a different place:</p>
      <Table head={['Error', 'What happened']} rows={[
        ['520', 'The server answered with something empty or unreadable'],
        [<Link key="521" to="/blog/error-522#error-521">521</Link>, 'The server refused the connection'],
        [<Link key="522" to="/blog/error-522">522</Link>, 'The connection timed out'],
        ['524', 'The server connected, but took more than 125 seconds to answer'],
      ]} />

      <h2 id="still-stuck">Still stuck?</h2>
      <p>
        Send your hosting provider the time of the error, the page’s address, and the <strong>Ray ID</strong> at the bottom of the error page. If they find
        nothing, Cloudflare’s support will ask for the same details.
      </p>

      <h2 id="next-time">Know before your visitors do</h2>
      <p>
        A 520 that comes and goes is easy to miss, because the site works when you look. Our free{' '}
        <Link to="/tools/is-website-down">website down checker</Link> tests your home page from outside right now.
      </p>
      <Callout>
        <Link to="/">HawkEye</Link> keeps checking, alerts you when it fails, and records the status code, headers and timing it got, so you have something to
        show your host. Five monitors are free.
      </Callout>
    </>
  )
}

// Tried December 28, 2026: the error in Chromium on expired.badssl.com; nginx serving the old certificate until a reload; Certbot 5.12's help. The 200-day
// limit is in the CA/Browser Forum's Baseline Requirements, section 6.3.2.
export function ErrCertDateInvalid() {
  return (
    <>
      <p>
        <code>NET::ERR_CERT_DATE_INVALID</code> means your browser checked a website’s security certificate and today’s date falls outside the dates it’s
        valid for. There are two likely reasons: the certificate has expired, or your device’s clock is wrong.
      </p>

      <h2 id="which">Which one is it?</h2>
      <p>Open two or three other websites.</p>
      <Table head={['What happens', 'Likely cause', 'What to do']} rows={[
        ['Only this site fails', 'Its certificate has expired', <a key="check" href="#check">Check the certificate</a>],
        ['Many sites fail', 'Your clock is wrong', <a key="clock" href="#clock">Fix your clock</a>],
      ]} />
      <p>
        Chrome and Edge show this code. Firefox calls it <code>SEC_ERROR_EXPIRED_CERTIFICATE</code>, and Safari says “This Connection Is Not Private.”
      </p>

      <h2 id="visiting">If you’re visiting the site</h2>

      <h3 id="clock">Fix your clock</h3>
      <p>Turn on automatic date and time:</p>
      <ul>
        <li><strong>Windows:</strong> Settings, then Time &amp; language, then Date &amp; time.</li>
        <li><strong>Mac:</strong> System Settings, then General, then Date &amp; Time.</li>
        <li><strong>iPhone:</strong> Settings, then General, then Date &amp; Time.</li>
        <li><strong>Android:</strong> Settings, then System, then Date &amp; time.</li>
      </ul>
      <p>
        Check the year as well as the time. If a computer’s clock keeps going wrong after it’s been off, its small internal battery may need replacing.
      </p>

      <h3 id="clock-right">Your clock is right?</h3>
      <p>
        Then only the site’s owner can fix it. You can tell them, or come back later. Don’t click past the warning on a page where you’d type a password or a
        card number.
      </p>

      <h2 id="your-site">If it’s your site</h2>

      <h3 id="check">Check what visitors get</h3>
      <p>
        Our free <Link to="/tools/ssl-certificate-checker">SSL checker</Link> shows the expiry date and whether browsers trust the certificate. From a
        terminal:
      </p>
      <CodeBlock>{'echo | openssl s_client -connect example.com:443 -servername example.com 2>/dev/null | openssl x509 -noout -dates'}</CodeBlock>
      <p><code>notAfter</code> is the date it expires.</p>

      <h3 id="renew">Expired: renew it</h3>
      <p>With Let’s Encrypt and Certbot, see what you have and when it expires, then renew:</p>
      <CodeBlock>{'sudo certbot certificates\nsudo certbot renew'}</CodeBlock>
      <p>
        If your hosting company or Cloudflare manages the certificate, renew it in their control panel. Then find out why it didn’t renew by itself, or this
        will happen again.
      </p>

      <h3 id="reload">Renewed, but the error is still there</h3>
      <p>
        This one catches a lot of people. A web server reads the certificate when it starts, then keeps using that copy. After a renewal, the new file is on
        the disk while visitors still get the old one. We tried it with nginx: it kept serving the expired certificate until we reloaded it.
      </p>
      <CodeBlock>{'sudo systemctl reload nginx'}</CodeBlock>
      <p>For Apache, use <code>apache2</code> in place of <code>nginx</code>, or <code>httpd</code> on Red Hat and Fedora.</p>
      <p>
        Now <a href="#check">run the check above again</a>. If the date is still old, visitors may be reaching something in front of your server, such as a
        load balancer or a CDN, with a certificate of its own.
      </p>

      <h2 id="next-time">Stop it happening again</h2>

      <h3 id="deploy-hook">Reload after every renewal</h3>
      <p>Give Certbot the command once, and it remembers it for that certificate:</p>
      <CodeBlock>{'sudo certbot reconfigure --cert-name example.com --deploy-hook "systemctl reload nginx"'}</CodeBlock>
      <p><code>sudo certbot certificates</code> shows the name to use. This needs Certbot 2.3 or newer.</p>

      <h3 id="dry-run">Test the renewal</h3>
      <p>This goes through the motions without changing your certificate:</p>
      <CodeBlock>{'sudo certbot renew --dry-run --run-deploy-hooks'}</CodeBlock>
      <p>Without <code>--run-deploy-hooks</code>, a dry run skips the reload, so it can pass while that step is broken.</p>

      <h3 id="watch">Watch the date from outside</h3>
      <p>
        Renewals come around often. Let’s Encrypt certificates last 90 days by default, and since March 2026 no new public certificate can last more than
        200. A check from outside sees what your visitors see, including a renewal that never got loaded.
      </p>
      <Callout>
        <Link to="/">HawkEye</Link> checks the certificate of every HTTPS site it monitors and warns you 30, 14, 7 and 1 days before it expires. Five monitors
        are free.
      </Callout>
    </>
  )
}

export function CrontabIntervals() {
  return (
    <>
      <p>To run a job every 5 minutes, put this in your crontab:</p>
      <CodeBlock>{'*/5 * * * * /path/to/command'}</CodeBlock>
      <p>
        Type <code>crontab -e</code> to open the file, add the line, then save. Cron picks up the change by itself.
      </p>

      <h2 id="schedules">Copy the schedule you need</h2>
      <Table head={['Run it', 'Schedule']} rows={[
        ['Every minute', code('* * * * *')],
        ['Every 5 minutes', code('*/5 * * * *')],
        ['Every 10 minutes', code('*/10 * * * *')],
        ['Every 15 minutes', code('*/15 * * * *')],
        ['Every 30 minutes', code('*/30 * * * *')],
        ['Every hour', code('0 * * * *')],
        ['Every 2 hours', code('0 */2 * * *')],
        ['Every 4 hours', code('0 */4 * * *')],
        ['Every 6 hours', code('0 */6 * * *')],
        ['Every 12 hours', code('0 */12 * * *')],
        ['Every 5 minutes, 9:00 AM to 4:55 PM on weekdays', code('*/5 9-16 * * 1-5')],
      ]} />
      <p>
        <code>*/5</code> runs at :00, :05, :10 and so on. New to the format?{' '}
        <Link to="/blog/what-is-a-cron-expression">Here’s what the five fields mean</Link>.
      </p>
      <Callout>
        Need another one? Pick it in our free <Link to="/tools/cron-expression-explainer?cron=*/5%20*%20*%20*%20*">cron expression generator</Link>. It shows
        the next five runs before you save anything.
      </Callout>

      <h2 id="star">The mistake to avoid: a star in the minute field</h2>
      <p>
        <code>* */2 * * *</code> looks like every 2 hours. It runs every minute of every second hour: 60 times from midnight to 12:59 AM, then 60 more from
        2:00 AM.
      </p>
      <p>
        For any schedule in hours, start with a number. <code>0 */2 * * *</code> runs once every 2 hours, on the hour.
      </p>

      <h2 id="offset">Avoid the top of the hour</h2>
      <p>Many jobs start at :00, and they all compete for the same server. Starting yours a little later is an easy fix:</p>
      <Table head={['Run it', 'Schedule', 'Runs at']} rows={[
        ['Every 5 minutes, from :02', code('2-59/5 * * * *'), ':02, :07, :12…'],
        ['Every hour, at :17', code('17 * * * *'), ':17'],
        ['Every 2 hours, odd hours', code('0 1-23/2 * * *'), '1:00, 3:00, 5:00 AM…'],
      ]} />
      <p>
        This matters on shared schedulers too. GitHub Actions, where 5 minutes is the shortest interval, says scheduled runs can be delayed at busy times,
        including the start of every hour.
      </p>

      <h2 id="uneven">Intervals cron can’t do by itself</h2>
      <p>
        Some intervals don’t fit the five fields, because <Link to="/blog/what-is-a-cron-expression#steps">steps start over each hour</Link>. These lines
        get around that.
      </p>

      <h3 id="ninety-minutes">Every 90 minutes</h3>
      <p>
        <code>*/90 * * * *</code> only runs once an hour. Use two lines that take turns:
      </p>
      <CodeBlock>{'0 0-21/3 * * * /path/to/command\n30 1-22/3 * * * /path/to/command'}</CodeBlock>
      <p>They run at midnight, 1:30, 3:00, 4:30 and so on, always 90 minutes apart.</p>

      <h3 id="thirty-seconds">Every 30 seconds</h3>
      <p>Cron’s smallest step is a minute. Start the job twice, and have the second one wait:</p>
      <CodeBlock>{'* * * * * /path/to/command\n* * * * * sleep 30; /path/to/command'}</CodeBlock>
      <p>If you need it more often than that, use a program that keeps running instead.</p>

      <h3 id="every-other-week">Every other week</h3>
      <p>Cron has no way to say this. Run the line every Monday, and let it check whether this is the right week:</p>
      <CodeBlock>{'0 9 * * 1 [ $(( $(date +\\%s) / 604800 \\% 2 )) -eq 0 ] && /path/to/command'}</CodeBlock>
      <p>
        If it picks the wrong Mondays, change <code>0 ]</code> to <code>1 ]</code>. Keep the backslashes: in a crontab, a plain <code>%</code> ends the
        command.
      </p>

      <h2 id="overlap">When the job takes longer than the interval</h2>
      <p>
        Cron doesn’t check whether the last run has finished. If a job runs every 5 minutes and one run takes 12, you soon have three copies working at once.
      </p>
      <p>
        On Linux, <code>flock</code> lets only one run at a time:
      </p>
      <CodeBlock>{'*/5 * * * * flock -n /tmp/myjob.lock /path/to/command'}</CodeBlock>
      <p>If the last run is still going, the new one is skipped. Give each job its own lock file.</p>
      <p>
        In Kubernetes, set <code>concurrencyPolicy: Forbid</code> on the CronJob. The default allows overlaps.
      </p>

      <h2 id="watch">Know that it’s still running</h2>
      <p>A job that runs 288 times a day is one you stop looking at. If it stops, nothing tells you.</p>
      <p>Have it report in each time it succeeds:</p>
      <CodeBlock>{'*/5 * * * * /path/to/command && curl -fsS -m 10 --retry 5 -o /dev/null https://hawkeye.observer/ping/<your-token>'}</CodeBlock>
      <p>
        Give HawkEye the same schedule, and you get an alert when a run is missed. <Link to="/cron-job-monitoring">Cron job monitoring</Link> is on every
        plan, including Free.
      </p>
      <p>
        Added the line and nothing happens? <Link to="/blog/cron-job-not-running">Here’s how to find out why</Link>.
      </p>
    </>
  )
}

export function Error522() {
  return (
    <>
      <p>
        Error 522 comes from Cloudflare, the service that sits between many websites and their visitors. It means Cloudflare tried to reach the
        website’s server and heard nothing back in time. The full message is “Connection timed out.”
      </p>
      <p>
        <strong>Just visiting the site?</strong> The problem is on the website’s side, not yours. Try again in a few minutes. Only the site’s owner
        can fix it.
      </p>
      <p>
        <strong>Is it your site?</strong> Something is swallowing Cloudflare’s requests. It’s usually a firewall, a server that is off or overloaded,
        or an old address in your DNS settings. Four checks tell you which.
      </p>

      <h2 id="skip-cloudflare">Check 1: skip Cloudflare</h2>
      <p>
        From your own computer, not the server, send a request straight to it. Replace <code>203.0.113.10</code> with your server’s IP address,
        and <code>example.com</code> with your domain:
      </p>
      <CodeBlock>{'curl -svo /dev/null --max-time 20 --resolve example.com:443:203.0.113.10 https://example.com/'}</CodeBlock>
      <p>
        If curl complains about the certificate, add <code>-k</code>. That’s normal when your server uses a certificate made only for Cloudflare. If
        Cloudflare connects to your server without encryption (its <strong>Flexible</strong> mode), use port 80 and <code>http://</code> instead.
      </p>
      <Table head={['What you see', 'What it means']} rows={[
        [<>A normal answer, such as <code>HTTP/1.1 200 OK</code></>, <>The server works, but may be blocking Cloudflare. Go to <a href="#firewall">check 3</a>.</>],
        [<><code>Connection timed out</code> straight after <code>Trying</code></>, <>Nothing answered. Go to <a href="#address">check 2</a>.</>],
        [<><code>Client hello</code>, then a timeout</>, <>The server picked up but never spoke. Go to <a href="#overloaded">check 4</a>.</>],
        [
          <><code>Connection refused</code></>,
          <>The server is on, but nothing is listening. Cloudflare usually shows this as error 521, <a href="#error-521">covered below</a>.</>,
        ],
      ]} />
      <p>
        If your firewall lets in only Cloudflare, a timeout here is what you’d expect. Do
        checks <a href="#address">2</a> and <a href="#firewall">3</a> anyway.
      </p>

      <h2 id="address">Check 2: is it the right address?</h2>
      <p>
        Servers get new addresses when they are rebuilt, moved or, with some hosts, restarted. Cloudflare keeps using the old one until you change it.
      </p>
      <p>If you can sign in to the server, ask it for its public address:</p>
      <CodeBlock>{'curl -s4 https://www.cloudflare.com/cdn-cgi/trace | grep \'^ip=\''}</CodeBlock>
      <p>
        Compare that with the <strong>A</strong> record in Cloudflare’s DNS settings. If they differ, update the record. If your server is behind a
        load balancer, the record should have the load balancer’s address instead.
      </p>
      <p>If you can’t sign in at all, open your host’s control panel. The server may be off, or the host may have suspended it.</p>

      <h2 id="firewall">Check 3: is a firewall blocking Cloudflare?</h2>
      <p>
        Cloudflare says this is the most common cause. To your server, all your visitors seem to come from a small set of Cloudflare addresses. That
        can look like an attack, so a firewall or security plugin blocks them.
      </p>
      <p>Look in each place that can block an address:</p>
      <ul>
        <li>
          <strong>The server’s firewall.</strong> <code>sudo iptables -L INPUT -n -v</code> lists the rules, and the <code>pkts</code> column shows
          which ones are catching traffic. With ufw, use <code>sudo ufw status</code>.
        </li>
        <li><strong>Fail2ban.</strong> <code>sudo fail2ban-client banned</code> lists every address it has blocked.</li>
        <li><strong>Your host’s firewall.</strong> Many hosts have a separate one in their control panel, often called a security group.</li>
        <li>
          <strong>Security plugins</strong> in WordPress or your control panel, and any <code>Deny</code> or <code>Require</code> lines
          in <code>.htaccess</code>.
        </li>
      </ul>
      <p>
        Allow every range on <a href="https://www.cloudflare.com/ips" rel="noopener">Cloudflare’s list</a>, not only the address you found blocked.
        Requests come from all of them.
      </p>
      <Callout warn><strong>Careful:</strong> Unblocking the address without adding the ranges only fixes it until the next busy day.</Callout>

      <h2 id="overloaded">Check 4: is the server overloaded?</h2>
      <p>
        A server that is out of memory or swamped can stop answering new connections. That often shows up as a 522 that comes and goes. While it’s
        happening, run:
      </p>
      <CodeBlock>{'uptime\nfree -h\nss -ltn \'sport = :443\''}</CodeBlock>
      <ul>
        <li>
          <strong><code>uptime</code></strong> ends with three load numbers. If they are well above the number of processor cores
          (<code>nproc</code> prints it), the server can’t keep up.
        </li>
        <li><strong><code>free -h</code></strong> shows memory. Look at the <code>available</code> column: close to zero means trouble.</li>
        <li>
          <strong><code>ss</code></strong> shows the line of connections waiting to be picked up. If <code>Recv-Q</code> has
          reached <code>Send-Q</code>, the line is full and new visitors are being dropped.
        </li>
      </ul>
      <p>
        Restarting the web server gets you breathing room. Then find out what used it up: a traffic spike, a slow database query, or a backup running
        at a busy time.
      </p>

      <h2 id="error-521">Error 521 is the close cousin</h2>
      <p>Error 521, “Web server is down,” means your server said no straight away instead of saying nothing. There are two usual reasons.</p>
      <p><strong>The web server isn’t running.</strong> Check it, using <code>apache2</code> or <code>httpd</code> instead if that’s what you run:</p>
      <CodeBlock>{'sudo systemctl status nginx'}</CodeBlock>
      <p>
        <strong>It isn’t listening where Cloudflare calls.</strong> Cloudflare uses port 443 when your encryption mode
        is <strong>Full</strong> or <strong>Full (strict)</strong>, and port 80 when it’s <strong>Flexible</strong>. This shows what is listening on
        443:
      </p>
      <CodeBlock>{'sudo ss -ltnp \'sport = :443\''}</CodeBlock>
      <p>If you see only the column headings, nothing is. Set up HTTPS on the server. Cloudflare’s free origin certificate is enough.</p>
      <p>A firewall can also cause a 521, if it refuses connections instead of ignoring them. <a href="#firewall">Check 3</a> covers that too.</p>

      <h2 id="pages-and-workers">No server of your own?</h2>
      <ul>
        <li>
          <strong>Cloudflare Pages:</strong> add your domain under the project’s custom domains. A DNS record pointing at the project isn’t enough by
          itself.
        </li>
        <li>
          <strong>Cloudflare Workers:</strong> a Worker on a custom domain gets a 522 when it fetches its own address. Use a route, or fetch a
          different address.
        </li>
      </ul>

      <h2 id="still-stuck">Still stuck?</h2>
      <p>
        Send your hosting provider the time of the error with its time zone, the page’s address, and the full error message. Ask them to check whether
        anything between Cloudflare and your server drops connections. If they find nothing, Cloudflare’s support will want a traceroute from your
        server to one of the Cloudflare addresses in its logs.
      </p>
      <p>Seeing a different number? Read <Link to="/blog/error-520">what error 520 means</Link>, which also compares it with 521, 522 and 524.</p>

      <h2 id="next-time">Know before your visitors do</h2>
      <p>
        A 522 caused by load comes and goes, and it’s often gone by the time you look. Our free <Link to="/tools/is-website-down">website down
        checker</Link> tests your home page from outside right now.
      </p>
      <Callout>
        <Link to="/">HawkEye</Link> keeps checking, alerts you when it fails, and records the status code, headers and timing it got, so you can match
        the outage to what your server was doing. Five monitors are free.
      </Callout>
    </>
  )
}

export function ErrTooManyRedirects() {
  return (
    <>
      <p>
        A redirect tells your browser “this page is over there.” ERR_TOO_MANY_REDIRECTS means the new address sent it on again, and again, until the
        browser gave up. Chrome stops after 20. Firefox says “The page isn’t redirecting properly.”
      </p>
      <p>Almost always, two settings disagree. One sends visitors from A to B, and the other sends them from B back to A.</p>

      <h2 id="visiting">If you’re visiting the site</h2>
      <ol>
        <li>
          <strong>Delete your cookies for that site.</strong> An old or damaged cookie can keep sending you back to a sign-in page. In Chrome, click
          the icon to the left of the address to find the site’s cookies.
        </li>
        <li><strong>Try a private window.</strong> If it works there, it was the cookies.</li>
        <li><strong>Still looping?</strong> The site is broken for everyone, and only its owner can fix it.</li>
      </ol>

      <h2 id="your-site">If it’s your site: look at the loop</h2>
      <p>
        Don’t guess, and don’t test in your browser: it remembers permanent redirects, so it can keep looping after you’ve fixed the problem. Ask with
        curl instead:
      </p>
      <CodeBlock>{'curl -sL --max-redirs 5 -o /dev/null -D - https://example.com/ | grep -iE \'^(HTTP|location)\''}</CodeBlock>
      <p>This prints each stop along the way. Here is a loop between the address with and without <code>www</code>:</p>
      <CodeBlock>{'HTTP/1.1 301 Moved Permanently\nLocation: https://www.example.com/\nHTTP/1.1 301 Moved Permanently\nLocation: https://example.com/\nHTTP/1.1 301 Moved Permanently\nLocation: https://www.example.com/'}</CodeBlock>
      <p>Read the <code>Location</code> lines and find what changes, or doesn’t, from one to the next:</p>
      <Table head={['What the locations do', 'Go to']} rows={[
        [<>The same <code>https://</code> address every time</>, <><a href="#https">HTTPS behind Cloudflare or a proxy</a></>],
        [<>Switch between <code>http://</code> and <code>https://</code></>, <><a href="#https">HTTPS behind Cloudflare or a proxy</a></>],
        [<>Switch between <code>www</code> and no <code>www</code></>, <><a href="#www">Two rules that disagree</a></>],
        ['Keep going to a sign-in page', <><a href="#sign-in">Loops only when signed in</a></>],
      ]} />

      <h2 id="https">HTTPS behind Cloudflare or a proxy</h2>
      <p>This is the classic one, and it often starts right after you add Cloudflare.</p>
      <p>
        In Cloudflare’s <strong>Flexible</strong> mode, visitors reach Cloudflare over HTTPS, but Cloudflare talks to your server over plain HTTP.
        Your server sees HTTP and says “use HTTPS, please.” The visitor already is, so they come back the same way, forever.
      </p>
      <p>
        <strong>The fix:</strong> in Cloudflare, open <strong>SSL/TLS</strong>, then <strong>Overview</strong>, select <strong>Configure</strong>, and
        change the encryption mode to <strong>Full (strict)</strong>. Your server needs a certificate for that. Cloudflare’s free origin certificate
        is enough.
      </p>
      <Callout warn>
        <strong>Careful:</strong> Set up the certificate first. Without one, switching modes swaps the loop for a different error.
      </Callout>
      <p>
        If the server can’t have a certificate, take the HTTPS redirect off the server and turn on <strong>Always Use HTTPS</strong> in Cloudflare
        instead.
      </p>
      <p>
        The opposite happens too. If your server sends HTTPS visitors to HTTP while Cloudflare sends HTTP visitors to HTTPS, remove the redirect on
        your server.
      </p>

      <h3 id="proxy">The same problem without Cloudflare</h3>
      <p>
        Any load balancer or proxy that handles HTTPS for your server can cause this. Most pass along a header, <code>X-Forwarded-Proto</code>, that
        says how the visitor arrived. Make your redirect check that header. In nginx:
      </p>
      <CodeBlock>{'if ($http_x_forwarded_proto != "https") {\n    return 301 https://$host$request_uri;\n}'}</CodeBlock>

      <h2 id="www">Two rules that disagree</h2>
      <p>Pick one address for your site, with <code>www</code> or without, and look for every place that has an opinion about it:</p>
      <ul>
        <li><strong>Cloudflare:</strong> redirect rules and page rules.</li>
        <li><strong>Your host’s control panel:</strong> many have a “force www” or “force HTTPS” switch.</li>
        <li>
          <strong>The server:</strong> <code>return</code> and <code>rewrite</code> lines in nginx,
          or <code>Redirect</code> and <code>RewriteRule</code> lines in Apache and <code>.htaccess</code>.
        </li>
        <li><strong>Your website’s own settings:</strong> WordPress has one, covered next.</li>
      </ul>
      <p>Leave the redirect in one of them and take it out of the rest.</p>

      <h2 id="wordpress">WordPress</h2>
      <p>
        WordPress redirects everyone to the address in its own settings. If that says <code>https://www.example.com</code> and your server
        says <code>https://example.com</code>, you get a loop.
      </p>
      <p>
        You usually can’t open the dashboard to fix it, so set the address in <code>wp-config.php</code>, above the line that says to stop editing:
      </p>
      <CodeBlock>{'define( \'WP_HOME\', \'https://example.com\' );\ndefine( \'WP_SITEURL\', \'https://example.com\' );'}</CodeBlock>
      <p>If WordPress is behind a proxy that handles HTTPS, it also needs to be told when a visitor arrived securely:</p>
      <CodeBlock>{'if ( isset( $_SERVER[\'HTTP_X_FORWARDED_PROTO\'] ) && strpos( $_SERVER[\'HTTP_X_FORWARDED_PROTO\'], \'https\' ) !== false ) {\n    $_SERVER[\'HTTPS\'] = \'on\';\n}'}</CodeBlock>
      <p>
        Still looping? A redirect or HTTPS plugin may be doing it. Rename its folder in <code>wp-content/plugins</code> to switch it off, then try
        again.
      </p>

      <h2 id="sign-in">Loops only when signed in</h2>
      <p>
        If the site works until someone signs in, the sign-in page and the page after it disagree about whether they’re signed in. The usual reason is
        a cookie that never gets saved: it’s set for the wrong domain, or marked <code>Secure</code> on a site that loads over HTTP. Check
        the <code>Set-Cookie</code> header in your browser’s developer tools, under <strong>Network</strong>.
      </p>

      <h2 id="fixed">Check that it’s fixed</h2>
      <p>Run the curl command again. You want one redirect at most, then a <code>200</code>:</p>
      <CodeBlock>{'HTTP/1.1 301 Moved Permanently\nLocation: https://example.com/\nHTTP/1.1 200 OK'}</CodeBlock>
      <p>
        Try all four addresses: <code>http</code> and <code>https</code>, each with and without <code>www</code>. Then test in a private window, so
        your browser doesn’t replay the old redirect.
      </p>
      <p>
        Our free <Link to="/tools/is-website-down">website down checker</Link> recognizes a redirect loop too, and checks from outside your network.
      </p>
      <Callout>
        Redirect loops tend to appear right after a change to DNS, HTTPS or a plugin, when you think you’re done. <Link to="/">HawkEye</Link> keeps
        checking your site and alerts you when it stops loading. Five monitors are free.
      </Callout>
    </>
  )
}

export function WhatIsMttr() {
  return (
    <>
      <p>
        MTTR is the average time it takes to get something working again after it fails. If your website went down four times last month, for
        two hours in total, your MTTR was 30 minutes.
      </p>
      <p>The formula is simple:</p>
      <p><strong>MTTR = total downtime ÷ number of outages</strong></p>
      <p>The confusing part is the letter R. It can stand for four different words, and each one starts or stops the clock somewhere else.</p>

      <h2 id="meanings">The four meanings of MTTR</h2>
      <Table head={['The R', 'The clock starts', 'The clock stops']} rows={[
        [<><strong>Recovery</strong></>, 'The service fails', 'People can use it again'],
        [<><strong>Repair</strong></>, 'Someone starts fixing it', 'The fix is in and working'],
        [<><strong>Respond</strong></>, 'The first alert goes out', 'People can use it again'],
        [<><strong>Resolve</strong></>, 'The service fails', 'The cause is fixed too, so it won’t happen again'],
      ]} />
      <p>These are the common definitions, but companies don’t all agree. PagerDuty, for example, uses MTTR to mean “resolve.”</p>
      <p>
        For a website or an app, <strong>mean time to recovery</strong> is usually the one to use. It measures what your customers felt: how
        long the service was gone. Whichever you pick, write it down next to the number. A 10-minute repair time and a two-hour resolve time
        can describe the same outage.
      </p>

      <h2 id="calculate">How to calculate MTTR</h2>
      <p>Say a booking site had four outages in a 30-day month:</p>
      <Table head={['Outage', 'Down for']} rows={[
        ['1', '6 minutes'],
        ['2', '9 minutes'],
        ['3', '12 minutes'],
        ['4', '93 minutes'],
        [<><strong>Total</strong></>, <><strong>120 minutes</strong></>],
      ]} />
      <p>120 minutes ÷ 4 outages = <strong>an MTTR of 30 minutes</strong>.</p>
      <p>Three rules keep the number honest:</p>
      <ul>
        <li><strong>Start at the failure, not at the first complaint.</strong> If nobody noticed for 40 minutes, those 40 minutes count.</li>
        <li>
          <strong>Stop when customers can use it again.</strong> A rollback or a restart counts as recovery, even if you find the real cause
          next week.
        </li>
        <li><strong>Leave out planned maintenance.</strong> You chose that downtime, so it says nothing about how you handle surprises.</li>
      </ul>

      <h2 id="average">Why the average can mislead you</h2>
      <p>Look at the example again. No outage lasted anywhere near 30 minutes. Three were short, and one was long enough to drag the average up.</p>
      <p>
        Now suppose next month brings three outages, of 8, 10 and 15 minutes. MTTR falls from 30 minutes to 11. It looks as if the team got
        nearly three times faster, but the only real difference is that nothing big broke.
      </p>
      <p>
        Google’s reliability engineers studied this and concluded that averages like MTTR are
        “<a href="https://sre.google/resources/practices-and-processes/incident-metrics-in-sre/" rel="noopener">poorly
        suited for decision making or trend analysis</a>.” Most teams don’t have enough outages for the average to settle down.
      </p>
      <p>That doesn’t make it useless. Put three more numbers beside it:</p>
      <ul>
        <li><strong>The median</strong>, which is the middle outage. In the example it’s 10.5 minutes, much closer to a typical one.</li>
        <li><strong>The longest outage.</strong> The 93-minute one is where the lessons are.</li>
        <li><strong>Total downtime.</strong> This is what customers remember, and what an uptime promise is measured on.</li>
      </ul>

      <h2 id="good-mttr">What is a good MTTR?</h2>
      <p>
        Like most things in life, the answer is “it depends.” An hour of downtime might be little more than an annoyance for a blog, but it
        would cost high-traffic sites like Amazon or Walmart a significant amount of revenue. If you have a service level agreement, you can
        use it to determine the maximum amount of downtime allowed.
      </p>
      <p>
        Work backward from what you’ve promised. A promise of 99.9% uptime leaves about 43 minutes of downtime in a 30-day month. If you
        usually have two outages a month, each one has to be over in about 21 minutes. Our <Link to="/tools/uptime-sla-calculator">uptime
        calculator</Link> does that math for any percentage.
      </p>
      <p>
        If you haven’t promised anything, start with the money. The <Link to="/tools/downtime-cost-calculator">downtime cost calculator</Link>{' '}
        estimates what each hour offline costs you.
      </p>

      <h2 id="reduce">How to reduce MTTR</h2>
      <p>
        An outage has four parts: noticing it, starting on it, finding the cause and fixing it. Find out which one eats the most time, and
        work on that first.
      </p>
      <ul>
        <li>
          <strong>Notice sooner.</strong> Have something outside your own servers check the site every few minutes. Otherwise the first
          alert is a customer’s email.
        </li>
        <li>
          <strong>Reach the right person.</strong> Send alerts somewhere people look at night, and have a second person in case the first
          doesn’t answer.
        </li>
        <li>
          <strong>Undo first, investigate later.</strong> If it broke right after a release, roll the release back. Practice that while
          nothing is wrong.
        </li>
        <li>
          <strong>Write down what worked.</strong> A short note for each kind of failure, with the commands to run, saves the next person
          from starting at zero.
        </li>
        <li>
          <strong>Look hard at the longest outage.</strong> Ask what would have halved it. One good answer there beats shaving a minute off
          the short ones.
        </li>
      </ul>

      <h2 id="related-terms">MTTR, MTTD, MTTA and MTBF</h2>
      <p>They sound alike, but each measures a different stretch of time:</p>
      <Table head={['Short for', 'What it measures']} rows={[
        [<><strong>MTTD</strong>, mean time to detect</>, 'From the failure until you know about it'],
        [<><strong>MTTA</strong>, mean time to acknowledge</>, 'From the alert until someone takes it on'],
        [<><strong>MTTR</strong>, mean time to recovery</>, 'From the failure until it works again'],
        [<><strong>MTBF</strong>, mean time between failures</>, 'How long it runs, on average, before it fails again'],
      ]} />
      <p>
        MTBF is running time divided by the number of failures. The booking site ran for 43,080 of the month’s 43,200 minutes and failed four
        times, so its MTBF is 10,770 minutes, or about seven and a half days.
      </p>
      <p>A low MTTR with a low MTBF means you’re quick at fixing something that keeps breaking.</p>
      <p>
        You may also see <strong>failed deployment recovery time</strong>. In 2023 the DORA research program, known for its software delivery
        metrics, <a href="https://dora.dev/guides/dora-metrics/history/" rel="noopener">gave its version of MTTR
        that name</a>. It counts only failures caused by your own changes, and not, say, a data center losing power.
      </p>

      <h2 id="times">You need the start and end times</h2>
      <p>The math takes a minute. The hard part is knowing when each outage really began, because nobody was looking.</p>
      <Callout>
        <p>
          <Link to="/">HawkEye</Link> checks your site from outside and records each outage from the first failed check to the first good
          one. The Incidents page lists how long each one lasted, so you can add them up and divide. Five monitors are free.
        </p>
      </Callout>
    </>
  )
}

export function PostQuantum() {
  return (
    <>
      <p>AI has cracked encryption. Quantum computers will finish it off. Sell your Bitcoin.</p>
      <p>
        That’s roughly how December sounded online. But how much of it is a legitimate concern, and how much is plain sensationalism?
      </p>
      <p>
        We live in an attention-driven world, where an emotional reaction often matters more than accuracy. Sensational claims spread quickly, while the
        truth struggles to find an audience. Put AI, quantum computing and cryptocurrency in the same headline, and it barely stands a chance.
      </p>
      <p>
        So here’s the boring truth: <strong>no quantum computer can break the encryption that protects your website today.</strong>{' '}
        <a href="https://www.cisa.gov/topics/risk-management/quantum" rel="noopener">CISA</a>, the US cybersecurity agency, says a machine that can do it “does not yet
        exist.”
      </p>
      <p>
        There is a real problem, though, and it gets fewer clicks. Somebody can record your encrypted traffic now, keep it, and read it years later when
        that machine arrives. Post-quantum cryptography is the fix: new encryption that runs on ordinary computers and is designed to hold up against
        quantum ones. You may already be using it.
      </p>

      <h2 id="threat">What quantum computers threaten, and what they don’t</h2>
      <p>Encryption on the web does three jobs, and they aren’t equally at risk.</p>
      <Table head={['The job', 'Used today', 'The risk']} rows={[
        [<strong>Agreeing on a secret key</strong>, 'Elliptic curves, RSA', <>Traffic recorded today could be opened later. <strong>Fix this first.</strong></>],
        [<><strong>Proving who you are</strong> (certificates, signatures)</>, 'RSA, elliptic curves', 'Could be forged once a machine exists. Nobody can go back and forge the past.'],
        [<strong>Scrambling the data itself</strong>, 'AES', <><a href="https://www.ncsc.gov.uk/whitepaper/next-steps-preparing-for-post-quantum-cryptography" rel="noopener">Not significantly affected</a>, says the UK’s National Cyber Security Centre (NCSC).</>],
      ]} />
      <p>
        The first row is called <strong>harvest now, decrypt later</strong>. It’s why there is work to do before the machine exists.
      </p>

      <h2 id="q-day">When is Q-Day? Nobody knows</h2>
      <p>
        Q-Day is the nickname for the day a quantum computer can break today’s encryption. Anyone who gives you the year is guessing. NIST, the US agency
        that sets the new standards, <a href="https://www.nist.gov/cybersecurity/what-post-quantum-cryptography" rel="noopener">admits it doesn’t know</a>, and says
        experts’ estimates run “from a few years to a few decades.”
      </p>
      <p>What has changed is the size of the machine needed, counted in qubits, the basic units of a quantum computer:</p>
      <ul>
        <li><strong>2019:</strong> 20 million qubits to break a common RSA key.</li>
        <li><strong>2025:</strong> the same researcher <a href="https://arxiv.org/abs/2505.15917" rel="noopener">cuts that to under one million</a>.</li>
        <li>
          <strong>March 2026:</strong> Google puts a common elliptic curve key at{' '}
          <a href="https://research.google/blog/safeguarding-cryptocurrency-by-disclosing-quantum-vulnerabilities-responsibly/" rel="noopener">under 500,000</a>.
        </li>
      </ul>
      <p>
        Those are estimates on paper, not demonstrations. But they keep falling, and moving the world to new encryption takes years. That’s the case for
        starting now, and it doesn’t need any exaggeration.
      </p>

      <h2 id="december">Did AI break encryption in December?</h2>
      <p>
        Something happened. On December 2, US agencies said that AI companies had privately reported discoveries affecting “some cryptography currently in
        use.” Read the next line too: the discoveries “<a href="https://www.cisa.gov/news-events/news/joint-statement-recent-advances-cryptographic-and-cybersecurity-capabilities" rel="noopener">do
        not present an immediate and widespread threat</a>.”
      </p>
      <p>
        On December 30 they{' '}
        <a href="https://www.cisa.gov/news-events/news/usg-follow-joint-statement-post-quantum-cryptography" rel="noopener">named the types to replace sooner</a>. They
        credit “mathematical discoveries,” not a quantum computer.
      </p>
      <ul>
        <li>
          <strong>Deal with these immediately:</strong> DSA, old Diffie-Hellman groups that were already being phased out, and pairing-based cryptography.
          Few ordinary websites use any of them.
        </li>
        <li>
          <strong>Move on from these quickly:</strong> most elliptic curves other than P-384 and P-521. The statement names P-256 and Ed25519, and both
          are everywhere.
        </li>
      </ul>
      <p>
        The second group sounds alarming, because a great many website certificates use P-256. Ours does. So do the ones on NIST’s and CISA’s own
        websites.
      </p>
      <p>
        The agencies haven’t published what was found or how practical it is. Anyone who tells you your certificate has been cracked is guessing, or
        selling something. The NCSC says the update “<a href="https://www.ncsc.gov.uk/news/statement-on-algorithms-requiring-post-quantum-cryptography-migration" rel="noopener">does
        not change the calculus</a>”: keep moving to the new standards, and do the important systems first.
      </p>

      <h2 id="bitcoin">Will quantum computers break Bitcoin?</h2>
      <p>
        Not today. But the worry isn’t silly, and Bitcoin has a harder job ahead than your website does.
      </p>
      <p>
        The weak spot is ownership, not mining. You prove that coins are yours with an elliptic curve signature. A big enough quantum computer could
        work out your private key from your public one, and then spend your coins as if it were you.
      </p>
      <ul>
        <li>
          <strong>Some coins are easier targets.</strong> Many addresses hide the public key until you spend from them. The oldest kind doesn’t, and{' '}
          <a href="https://arxiv.org/abs/2603.28846" rel="noopener">Google’s researchers</a> count over 1.7 million bitcoin there. Reusing an address after spending
          from it exposes the key too.
        </li>
        <li>
          <strong>The December list touches it.</strong> The statement doesn’t mention Bitcoin, but Bitcoin’s curve belongs to the broad group it says to
          move on from quickly.
        </li>
        <li>
          <strong>There’s no fix in place yet.</strong> One proposal, <a href="https://github.com/bitcoin/bips/blob/master/bip-0360.mediawiki" rel="noopener">BIP
          360</a>, is still a draft, and it says itself that it covers only part of the problem. A website owner can update a server this afternoon.
          Bitcoin has to get a crowd of strangers to agree.
        </li>
      </ul>
      <p>
        If you hold any, Google’s advice is to stop reusing addresses. And take this line from{' '}
        <a href="https://pq.ethereum.org/" rel="noopener">Ethereum’s own quantum page</a> to heart, whichever coin you own: “Ignore anyone asking you to ‘migrate’ or
        ‘register’ your wallet keys.” That isn’t a security upgrade. It’s a robbery with good manners.
      </p>
      <p>Whether to buy or sell is a different question, and a monitoring company is the wrong place to ask it.</p>

      <h2 id="exposed">Is your business exposed?</h2>
      <p>Ask one question: <strong>would it still hurt if this were read in ten years?</strong></p>
      <ul>
        <li>
          <strong>Probably yes:</strong> health and legal records, identity documents, trade secrets, long-term contracts, anything you promised to keep
          private for good.
        </li>
        <li>
          <strong>Probably no:</strong> a public website, a blog, a session that ends today, a password you’ll have changed by then.
        </li>
      </ul>
      <p>If you’re in the first group, what matters is the traffic crossing the internet today. Stop reading headlines and test it.</p>

      <h2 id="test">How to test your website</h2>
      <h3 id="browser">In your browser</h3>
      <p>
        Open your site in Chrome, open the developer tools, and find the <strong>Security</strong> panel. In the connection details, look for{' '}
        <strong>X25519MLKEM768</strong>. The <strong>MLKEM</strong> part is the new standard. If you see only <strong>X25519</strong> or{' '}
        <strong>P-256</strong>, that connection didn’t use it.
      </p>
      <p>
        Your browser has to support it too. Chrome and Edge have since version 131, Firefox since 132 on desktop, and{' '}
        <a href="https://developers.cloudflare.com/ssl/post-quantum-cryptography/pqc-support/" rel="noopener">Safari since 26</a>.
      </p>
      <h3 id="command-line">From the command line</h3>
      <p>You need OpenSSL 3.5 or newer. The version that comes with a Mac won’t do.</p>
      <CodeBlock>{'openssl s_client -connect example.com:443 -servername example.com </dev/null 2>/dev/null | grep -E "Negotiated TLS|Temp Key"'}</CodeBlock>
      <p>This is a pass:</p>
      <CodeBlock>{'Negotiated TLS1.3 group: X25519MLKEM768'}</CodeBlock>
      <p>This means the connection didn’t use it:</p>
      <CodeBlock>{'Peer Temp Key: X25519, 253 bits'}</CodeBlock>
      <p>We ran this on ten well-known websites while writing this post. Two of them failed, and you’d know both names.</p>
      <h3 id="behind">Don’t stop at the front door</h3>
      <p>
        If your site sits behind a service like Cloudflare, the test covers only the visitor’s half of the trip. In September,{' '}
        <a href="https://blog.cloudflare.com/post-quantum-visibility/" rel="noopener">Cloudflare said</a> about 70% of the browser traffic reaching it was protected this
        way, but only about 15% of the servers behind it were. That’s a steel front door on a house with the back wall missing. Test your own server too.
      </p>
      <p>
        For SSH, connect with OpenSSH 10.1 or newer. It <a href="https://www.openssh.org/pq.html" rel="noopener">warns you</a> when a server is behind: “connection is
        not using a post-quantum key exchange algorithm.”
      </p>

      <h2 id="fix">What to do about it</h2>
      <ol>
        <li>
          <strong>Update your software.</strong> For most small sites this is nearly the whole job. OpenSSL 3.5 and newer turn the new key exchange on by
          default, and the NCSC <a href="https://www.ncsc.gov.uk/guidance/pqc-migration-timelines" rel="noopener">expects the change</a> to reach businesses that use
          everyday software through normal updates.
        </li>
        <li><strong>Turn on TLS 1.3.</strong> The new key exchange needs it.</li>
        <li><strong>Check your settings if the test still fails.</strong> An old line that lists allowed curves can keep the new one switched off.</li>
        <li>
          <strong>Ask your suppliers.</strong> Where does the sensitive data go, and when will that connection be post-quantum? Start with backups,
          payments, email and your VPN. A supplier who can’t answer has told you something.
        </li>
        <li>
          <strong>Leave your certificate alone for now, and keep its renewal automatic.</strong> Let’s Encrypt says “<a href="https://letsencrypt.org/2026/06/03/pq-certs" rel="noopener">nothing
          changes today</a>.” It hopes to offer post-quantum certificates{' '}
          <a href="https://letsencrypt.org/2026/12/03/crypto-algorithms" rel="noopener">in early February 2027</a>, and asks people to keep their renewal software up to
          date.
        </li>
      </ol>

      <h2 id="dates">The dates that matter</h2>
      <ul>
        <li>
          <strong>2029:</strong> when <a href="https://blog.google/innovation-and-ai/technology/safety-security/cryptography-migration-timeline/" rel="noopener">Google</a>{' '}
          and <a href="https://blog.cloudflare.com/post-quantum-roadmap/" rel="noopener">Cloudflare</a> aim to finish their own moves.
        </li>
        <li>
          <strong>After 2030:</strong> NIST will <a href="https://csrc.nist.gov/pubs/ir/8547/final" rel="noopener">officially discourage RSA and elliptic curves</a>. The
          UK wants the most important systems moved by the start of 2031.
        </li>
        <li><strong>After 2035:</strong> NIST’s standards will no longer allow them. The UK’s target for finishing is 2035 too.</li>
      </ul>
      <p>
        These bind governments and large organizations more than a small business. They’re still a good guide to when your suppliers will change.
      </p>

      <h2 id="news">How to tell news from noise</h2>
      <p>
        We’ve been here before. In 2024, stories spread that Chinese scientists had cracked “military-grade encryption” with a quantum computer. The
        security expert Bruce Schneier’s answer was short:
        “<a href="https://www.schneier.com/blog/archives/2024/10/no-the-chinese-have-not-broken-modern-encryption-systems-with-a-quantum-computer.html" rel="noopener">No,
        it’s not true</a>.”
      </p>
      <p>Four questions deal with most claims:</p>
      <ul>
        <li><strong>What exactly was broken?</strong> A real key of the size in use today, or a tiny one made for the test?</li>
        <li><strong>Is it a result or an estimate?</strong> “Could be done with a million qubits” means it hasn’t been.</li>
        <li><strong>Who else says so?</strong> Expect a real break to reach the sites below quickly.</li>
        <li>
          <strong>Are they selling something?</strong> Walk away from “quantum-proof” products that won’t name the standard they use. The ones to look for
          are ML-KEM, ML-DSA and SLH-DSA.
        </li>
      </ul>
      <p>Then check the source yourself:</p>
      <Table head={['Where', 'What it’s good for']} rows={[
        [<a href="https://csrc.nist.gov/projects/post-quantum-cryptography" rel="noopener">NIST’s post-quantum project</a>, 'The standards, and any change to them'],
        [<a href="https://www.cisa.gov/topics/risk-management/quantum" rel="noopener">CISA</a>, 'US advice, including questions to ask your vendors'],
        [<a href="https://www.ncsc.gov.uk/guidance/pqc-migration-timelines" rel="noopener">NCSC</a>, 'Plain-language advice and timelines from the UK'],
        [<a href="https://letsencrypt.org/blog/" rel="noopener">Let’s Encrypt</a>, 'What is changing for website certificates'],
        [<a href="https://radar.cloudflare.com/post-quantum" rel="noopener">Cloudflare Radar</a>, 'How much of the web has moved'],
      ]} />
      <p>If a scary post isn’t backed by at least one of these, give it a day before you act on it. Give it two before you share it.</p>

      <h2 id="verdict">So, should you be worried?</h2>
      <p>
        Worried, no. Busy, yes, for about an afternoon. Run the test. If it passes, your visitors’ connections are already protected against being
        recorded now and read later. If it doesn’t, update your server and run it again. Then keep your certificates renewing on their own, because
        they’re the next thing to change.
      </p>
      <Callout>
        While you’re checking, our free <Link to="/tools/ssl-certificate-checker">SSL certificate checker</Link> shows when your certificate expires and
        whether browsers will trust it. <Link to="/">HawkEye</Link> can watch it for you and warn you before it runs out. Five monitors are free.
      </Callout>
    </>
  )
}
