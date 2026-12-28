import { useState } from 'react'
import { CalendarDaysIcon, ClockIcon, HandThumbDownIcon, ReceiptRefundIcon, ShoppingCartIcon, UserGroupIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { Field } from '../../components/Field'
import { ToolResult } from '../../components/ToolResult'
import { ToolShell } from '../../components/ToolShell'
import { estimateDowntimeCost, inRange, LIMITS, type CostInput } from '../../tools/downtimeCost'
import { parseNumber } from '../../tools/sla'
import { useToolUse } from '../../tools/useToolTracking'

type Fields = Record<'dailyRevenue' | 'businessHours' | 'outageHours' | 'outageMinutes' | 'percentAffected' | 'otherCostPerHour' | 'outagesPerYear', string>

const money = (n: number) => new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: n === 0 || n >= 100 ? 0 : 2 }).format(n)

/** Examples for the table: a site that sells around the clock and is fully down, with no other costs. */
const EXAMPLE_REVENUES = [1_000, 5_000, 10_000, 50_000]
const EXAMPLE_OUTAGES = [{ label: '10 minutes', hours: 1 / 6 }, { label: '1 hour', hours: 1 }, { label: '1 day', hours: 24 }]
const exampleCost = (dailyRevenue: number, outageHours: number) =>
  estimateDowntimeCost({ dailyRevenue, businessHours: 24, outageHours, percentAffected: 100, otherCostPerHour: 0, outagesPerYear: 1 }).total

export function DowntimeCostCalculatorPage() {
  const used = useToolUse('downtime-cost-calculator')
  const [f, setF] = useState<Fields>({ dailyRevenue: '5000', businessHours: '24', outageHours: '1', outageMinutes: '30', percentAffected: '100', otherCostPerHour: '0', outagesPerYear: '2' })
  const set = (name: keyof Fields) => (e: React.ChangeEvent<HTMLInputElement>) => {
    used()
    setF((prev) => ({ ...prev, [name]: e.target.value }))
  }

  const n = {
    dailyRevenue: parseNumber(f.dailyRevenue),
    businessHours: parseNumber(f.businessHours),
    outageHours: parseNumber(f.outageHours),
    outageMinutes: parseNumber(f.outageMinutes),
    percentAffected: parseNumber(f.percentAffected),
    otherCostPerHour: parseNumber(f.otherCostPerHour),
    outagesPerYear: parseNumber(f.outagesPerYear),
  }
  const outage = n.outageHours === null || n.outageMinutes === null ? null : n.outageHours + n.outageMinutes / 60
  const errors: Partial<Record<keyof Fields, string>> = {
    dailyRevenue: n.dailyRevenue !== null && inRange(n.dailyRevenue, LIMITS.dailyRevenue) ? undefined : 'Enter an amount in dollars, for example 5000.',
    businessHours: n.businessHours !== null && inRange(n.businessHours, LIMITS.businessHours) ? undefined : 'Enter hours from 1 to 24.',
    outageHours: n.outageHours !== null && n.outageHours >= 0 ? undefined : 'Enter whole or part hours, for example 2.',
    outageMinutes: n.outageMinutes !== null && n.outageMinutes >= 0 ? undefined : 'Enter minutes, for example 30.',
    percentAffected: n.percentAffected !== null && inRange(n.percentAffected, LIMITS.percentAffected) ? undefined : 'Enter a percentage from 0 to 100.',
    otherCostPerHour: n.otherCostPerHour !== null && inRange(n.otherCostPerHour, LIMITS.otherCostPerHour) ? undefined : 'Enter an amount in dollars, or 0.',
    outagesPerYear: n.outagesPerYear !== null && inRange(n.outagesPerYear, LIMITS.outagesPerYear) ? undefined : 'Enter a number of outages, or 0.',
  }
  const outageError = outage !== null && !inRange(outage, LIMITS.outageHours) ? 'The outage cannot be longer than a year.' : undefined
  const valid = Object.values(errors).every((e) => e === undefined) && outage !== null && !outageError

  const result = valid
    ? estimateDowntimeCost({
        dailyRevenue: n.dailyRevenue!,
        businessHours: n.businessHours!,
        outageHours: outage,
        percentAffected: n.percentAffected!,
        otherCostPerHour: n.otherCostPerHour!,
        outagesPerYear: n.outagesPerYear!,
      } satisfies CostInput)
    : null

  return (
    <ToolShell
      tool="downtime-cost-calculator"
      title="Downtime Cost Calculator: Estimate the Cost of Downtime"
      intro="See what an outage costs you, from your daily revenue, your business hours and how long your website is down."
      cta={{
        heading: 'Hear about an outage in minutes, not from customers',
        text: 'HawkEye checks your website or API on a schedule and alerts you by email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty or webhook when an outage is confirmed, so you can start fixing it sooner.',
      }}
      form={(
        <section className="card" aria-labelledby="cost-inputs-h">
          <h2 id="cost-inputs-h">Your business</h2>
          <div className="tool-grid">
            <Field label="Average revenue per day ($)" inputMode="decimal" value={f.dailyRevenue} onChange={set('dailyRevenue')} error={errors.dailyRevenue} hint="Revenue that depends on your website." />
            <Field label="Hours per day you take orders" inputMode="decimal" value={f.businessHours} onChange={set('businessHours')} error={errors.businessHours} hint="24 for a store that is always open." />
            <Field label="Revenue the outage stops (%)" inputMode="decimal" value={f.percentAffected} onChange={set('percentAffected')} error={errors.percentAffected} hint="100 if nobody can buy; less if only part is down." />
            <Field label="Other cost per hour of outage ($)" inputMode="decimal" value={f.otherCostPerHour} onChange={set('otherCostPerHour')} error={errors.otherCostPerHour} hint="Optional: staff time, support, SLA credits." />
          </div>
          <h2>The outage</h2>
          <div className="tool-grid">
            <Field label="Hours" inputMode="decimal" value={f.outageHours} onChange={set('outageHours')} error={errors.outageHours} />
            <Field label="Minutes" inputMode="decimal" value={f.outageMinutes} onChange={set('outageMinutes')} error={errors.outageMinutes ?? outageError} />
            <Field label="Outages like this per year" inputMode="decimal" value={f.outagesPerYear} onChange={set('outagesPerYear')} error={errors.outagesPerYear} hint="To project a yearly figure." />
          </div>
        </section>
      )}
      result={(
        <ToolResult busy={false} announcement={result ? `Estimated cost of this outage: ${money(result.total)}` : ''}>
          <section className="card tool-report calc-result" aria-labelledby="cost-result-h">
            <h2 id="cost-result-h">Estimated cost of this outage</h2>
            {result ? (
              <>
                <p className="tool-figure mono">{money(result.total)}</p>
                {result.otherCost > 0 && (
                  <div className="cost-split" aria-hidden="true">
                    <span style={{ width: `${(result.revenueLost / result.total) * 100}%` }} />
                    <span style={{ width: `${(result.otherCost / result.total) * 100}%` }} />
                  </div>
                )}
                <dl className="cost-lines">
                  <div><dt><ShoppingCartIcon aria-hidden="true" />Revenue at risk</dt><dd className="mono">{money(result.revenueLost)}</dd></div>
                  <div className="is-other"><dt><UserGroupIcon aria-hidden="true" />Other costs</dt><dd className="mono">{money(result.otherCost)}</dd></div>
                  <div><dt><ClockIcon aria-hidden="true" />Revenue at risk per minute</dt><dd className="mono">{money(result.revenueLostPerMinute)}</dd></div>
                  <div><dt><CalendarDaysIcon aria-hidden="true" />Per year, at {n.outagesPerYear} outage{n.outagesPerYear === 1 ? '' : 's'} like this</dt><dd className="mono">{money(result.annualExposure)}</dd></div>
                </dl>
              </>
            ) : (
              <p className="hint">Fix the highlighted fields to see the estimate.</p>
            )}
          </section>
        </ToolResult>
      )}
    >
      <section aria-labelledby="cost-how-h">
        <h2 id="cost-how-h">How to calculate the cost of downtime</h2>
        <p className="tool-formula mono">Cost of downtime = (revenue per hour × share lost + other costs per hour) × hours down</p>
        <p>
          Revenue per hour is your daily revenue divided by the hours a day you take orders. For example, a store that makes $5,000 a day around the clock earns
          about $208 an hour, so 90 minutes down puts about $313 at risk.
        </p>
        <p>
          This is an estimate, not an accounting figure. It spreads revenue evenly across your business hours, so an outage at your busiest hour costs more and one
          overnight costs less. Some customers come back and buy later, which it doesn’t count.
        </p>
        <details className="explain">
          <summary>Where do I find my daily revenue?</summary>
          <p>
            Take the revenue your website generated over a recent period, for example the last 90 days, and divide by the number of days. Use only the revenue that
            depends on the site being up: orders, bookings, subscriptions. If your sales are seasonal, run the calculator for a busy day as well as an average one.
          </p>
        </details>
      </section>

      <section aria-labelledby="cost-average-h">
        <h2 id="cost-average-h">What is the average cost of downtime?</h2>
        <p>
          The averages people quote, often thousands of dollars a minute, come from surveys that include large companies. They say little about a smaller business,
          so start from your own revenue. This is the revenue at risk for a site that sells around the clock and is completely down:
        </p>
        <div className="table-wrap">
          <table className="tool-table">
            <caption className="sr-only">Revenue at risk by daily revenue and length of the outage</caption>
            <thead>
              <tr>
                <th scope="col">Revenue a day</th>
                {EXAMPLE_OUTAGES.map((o) => <th scope="col" key={o.label}>{o.label}</th>)}
              </tr>
            </thead>
            <tbody>
              {EXAMPLE_REVENUES.map((revenue) => (
                <tr key={revenue}>
                  <th scope="row">{money(revenue)}</th>
                  {EXAMPLE_OUTAGES.map((o) => <td className="mono" key={o.label}>{money(exampleCost(revenue, o.hours))}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section aria-labelledby="cost-what-h">
        <h2 id="cost-what-h">What does downtime cost a business?</h2>
        <ul className="tool-points tool-points-pairs">
          <li>
            <ShoppingCartIcon aria-hidden="true" />
            <div>
              <strong>Lost sales:</strong> orders, bookings and sign-ups that people couldn’t finish.
            </div>
          </li>
          <li>
            <UserGroupIcon aria-hidden="true" />
            <div>
              <strong>Staff time:</strong> the people fixing the problem, and anyone who can’t work until it is fixed.
            </div>
          </li>
          <li>
            <ReceiptRefundIcon aria-hidden="true" />
            <div>
              <strong>Refunds and credits:</strong> what you owe customers if you promised them a level of uptime.
            </div>
          </li>
          <li>
            <HandThumbDownIcon aria-hidden="true" />
            <div>
              <strong>Trust:</strong> customers who try a competitor and stay there. This is real, but hard to put a number on, so the calculator leaves it out.
            </div>
          </li>
        </ul>
      </section>

      <section aria-labelledby="cost-reduce-h">
        <h2 id="cost-reduce-h">How to reduce the cost of downtime</h2>
        <p>
          The cost grows with every minute, so the quickest savings come from a shorter outage:
        </p>
        <ol className="tool-steps">
          <li><strong>Hear about it sooner.</strong> With an alert, you don’t have to wait for a customer to tell you.</li>
          <li><strong>Know who fixes what.</strong> Write it down before you need it, with how to reach them.</li>
          <li><strong>Keep a tested backup.</strong> One you have restored before is one you can count on.</li>
        </ol>
        <p>
          To see how much downtime a target such as 99.9% allows, use the <Link to="/tools/uptime-sla-calculator">Uptime Calculator</Link>.
        </p>
      </section>
    </ToolShell>
  )
}
