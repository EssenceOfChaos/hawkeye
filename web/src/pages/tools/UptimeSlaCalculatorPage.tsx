import { useState } from 'react'
import { Link } from 'react-router'
import { Field } from '../../components/Field'
import { ToolShell } from '../../components/ToolShell'
import { allowedDowntimeSeconds, COMMON_TARGETS, formatDuration, parseNumber, PERIODS, SECONDS_PER, uptimeFromDowntime, type Period } from '../../tools/sla'
import { useToolUse } from '../../tools/useToolTracking'

const NINES: Record<number, string> = { 99: 'two nines', 99.9: 'three nines', 99.99: 'four nines', 99.999: 'five nines' }

/** The downtime a target allows, in words: "43 m 48 s a month, or 8 h 45 m 36 s a year". */
const allowed = (percent: number) => `${formatDuration(allowedDowntimeSeconds(percent, 'month'))} a month, or ${formatDuration(allowedDowntimeSeconds(percent, 'year'))} a year`

/** Cuts a percentage to `digits` decimals without rounding up, so a shortfall never shows as a pass (99.99996 is not "100.0000"). */
const truncate = (n: number, digits: number) => (Math.floor(n * 10 ** digits) / 10 ** digits).toFixed(digits)

export function UptimeSlaCalculatorPage() {
  const used = useToolUse('uptime-sla-calculator')
  const [target, setTarget] = useState('99.9')
  const [downtime, setDowntime] = useState('45')
  const [period, setPeriod] = useState<Period>('month')

  const targetValue = parseNumber(target)
  const targetOk = targetValue !== null && targetValue >= 0 && targetValue <= 100

  const downtimeMinutes = parseNumber(downtime)
  const downtimeSeconds = downtimeMinutes === null ? null : downtimeMinutes * 60
  const downtimeError =
    downtimeSeconds === null || downtimeSeconds < 0 ? 'Enter the minutes of downtime, for example 45.' : downtimeSeconds > SECONDS_PER[period] ? 'That is longer than the period.' : undefined
  const achieved = downtimeError || downtimeSeconds === null ? null : uptimeFromDowntime(downtimeSeconds, period)

  return (
    <ToolShell
      tool="uptime-sla-calculator"
      title="Uptime Calculator: How Much Downtime Does Your SLA Allow?"
      intro="Turn an uptime percentage into the downtime it allows per day, week, month, quarter and year, or work out your uptime from the downtime you had."
      cta={{
        heading: 'Know your real uptime',
        text: 'HawkEye checks your website or API on a schedule, alerts you when an outage is confirmed, and reports uptime from the checks it ran, so you are not guessing against your SLA.',
      }}
    >
      <section className="card" aria-labelledby="sla-target-h">
        <h2 id="sla-target-h">Downtime allowed by an uptime SLA</h2>
        <Field
          label="Uptime target (%)"
          inputMode="decimal"
          value={target}
          onChange={(e) => { used(); setTarget(e.target.value) }}
          hint="For example 99.9"
          error={targetOk ? undefined : 'Enter a percentage from 0 to 100.'}
        />
        {targetOk && (
          <dl className="tool-results" aria-live="polite">
            {PERIODS.map((p) => (
              <div key={p.key}>
                <dt>{p.label}</dt>
                <dd className="mono">{formatDuration(allowedDowntimeSeconds(targetValue, p.key))}</dd>
              </div>
            ))}
          </dl>
        )}
      </section>

      <section className="card" aria-labelledby="sla-actual-h">
        <h2 id="sla-actual-h">Calculate your uptime from downtime</h2>
        <div className="tool-grid">
          <Field label="Downtime (minutes)" inputMode="decimal" value={downtime} onChange={(e) => { used(); setDowntime(e.target.value) }} error={downtimeError} />
          <div className="field">
            <label htmlFor="sla-period">Over the</label>
            <select id="sla-period" value={period} onChange={(e) => { used(); setPeriod(e.target.value as Period) }}>
              {PERIODS.map((p) => <option key={p.key} value={p.key}>{p.key}</option>)}
            </select>
          </div>
        </div>
        {achieved !== null && (
          <div aria-live="polite">
            <p className="tool-figure mono">{truncate(achieved, 4)}% uptime</p>
            <p className="hint">
              Meets:{' '}
              {COMMON_TARGETS.map((t, i) => (
                <span key={t}>
                  {i > 0 && ' '}
                  <span className={achieved >= t ? 'tool-pass' : 'tool-fail'}>{t}% {achieved >= t ? '✓' : '✗'}</span>
                </span>
              ))}
            </p>
          </div>
        )}
      </section>

      <section aria-labelledby="sla-table-h">
        <h2 id="sla-table-h">Downtime for three, four and five nines</h2>
        <div className="table-wrap">
          <table className="tool-table sla-table">
            <caption className="sr-only">Downtime allowed by common uptime targets</caption>
            <thead>
              <tr>
                <th scope="col">Uptime</th>
                {PERIODS.map((p) => <th scope="col" key={p.key}>{p.label}</th>)}
              </tr>
            </thead>
            <tbody>
              {COMMON_TARGETS.map((t) => (
                <tr key={t}>
                  <th scope="row">{t}%{NINES[t] && <span className="hint"> {NINES[t]}</span>}</th>
                  {PERIODS.map((p) => <td className="mono" key={p.key}>{formatDuration(allowedDowntimeSeconds(t, p.key))}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p>
          “Nines” is short for how many nines are in the percentage. Each extra nine cuts the allowed downtime to a tenth.
        </p>
        <h3>Three nines (99.9%)</h3>
        <p>Allows {allowed(99.9)}. A common target for websites and online services: one slow repair can use up the month.</p>
        <h3>Four nines (99.99%)</h3>
        <p>Allows {allowed(99.99)}. One outage can use up the whole year, so you need to hear about it within minutes and fix it fast.</p>
        <h3>Five nines (99.999%)</h3>
        <p>Allows {allowed(99.999)}. That is too short for a person to respond, so it takes spare systems that take over by themselves.</p>
      </section>

      <section aria-labelledby="sla-how-h">
        <h2 id="sla-how-h">How to calculate uptime</h2>
        <p className="mono">Uptime % = (total time − downtime) ÷ total time × 100</p>
        <p>
          For example, a month has about 43,800 minutes. With 45 minutes of downtime, uptime is (43,800 − 45) ÷ 43,800 × 100, or about 99.897%: just short of
          99.9%.
        </p>
        <p>To go the other way, from a target to the downtime it allows:</p>
        <p className="mono">Allowed downtime = total time × (100 − uptime %) ÷ 100</p>
        <p>
          This calculator uses a 365-day year and a month of one twelfth of a year (about 30.4 days). Calculators that use a 30-day month or a 365.25-day year give
          slightly different figures, so check which one your contract uses.
        </p>
      </section>

      <section aria-labelledby="sla-what-h">
        <h2 id="sla-what-h">What is an uptime SLA?</h2>
        <p>
          An SLA (service level agreement) is a contract that promises a level of service, such as 99.9% uptime, and often a refund or credit when it is missed.
          The contract decides what counts: the measurement window, whether planned maintenance is excluded, and where the measurement is taken. Treat these
          figures as arithmetic to plan with, not as a reading of anyone’s agreement.
        </p>
        <details className="explain">
          <summary>What is the difference between uptime and availability?</summary>
          <p>
            Uptime is the share of time a system was running. Availability is the share of time people could use it. A server can be up while the website on it
            shows errors, so availability is what customers notice. Many SLAs use the two words for the same thing, so check how yours defines them.
          </p>
        </details>
        <p>
          To put a price on an outage, use the <Link to="/tools/downtime-cost-calculator">Downtime Cost Calculator</Link>.
        </p>
      </section>
    </ToolShell>
  )
}
