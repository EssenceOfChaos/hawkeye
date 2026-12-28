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
        Not with five fields, because the smallest unit is a minute. Use a scheduler that supports seconds, or a program that keeps running and does its own
        timing.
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
