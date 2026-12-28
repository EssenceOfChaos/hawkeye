import type { ComponentType, ReactNode, SVGProps } from 'react'
import { CheckIcon } from '@heroicons/react/20/solid'
import { CalendarDaysIcon, ClockIcon, GlobeAltIcon, LockClosedIcon, SignalIcon, SparklesIcon } from '@heroicons/react/24/outline'
import { type BillingInterval, type Plan } from '../api'
import { formatMoney, formatPeriod } from '../format'
import { monthsFree, planTagline } from '../planCopy'

/**
 * Monthly or yearly prices on the pricing cards. Only shown when the server offers yearly billing. The saving named on the yearly option is the
 * smallest any paid plan gives, so it never promises more than every plan delivers.
 */
export function IntervalToggle({ value, onChange, plans }: { value: BillingInterval; onChange: (v: BillingInterval) => void; plans: Plan[] }) {
  const savings = plans.filter((p) => p.monthly_price_cents > 0 && p.annual_price_cents != null).map(monthsFree)
  const least = savings.length ? Math.min(...savings) : 0
  return (
    <div className="filters interval-toggle" role="radiogroup" aria-label="Billing period">
      {(['month', 'year'] as const).map((v) => (
        <label key={v} className={`chip${value === v ? ' selected' : ''}`}>
          <input type="radio" name="billing-interval" value={v} checked={value === v} onChange={() => onChange(v)} />
          {v === 'month' ? 'Monthly' : least > 0 ? `Yearly · ${least} month${least === 1 ? '' : 's'} free` : 'Yearly'}
        </label>
      ))}
    </div>
  )
}

const seats = (p: Plan) => p.max_team_members ?? 1
const regions = (p: Plan) => p.max_regions ?? 1

/**
 * The plan features a card can name in its "Everything in <previous plan>, plus" list: each is on or off per plan. A card lists only the ones its
 * plan has and the plan before it does not, so the cards show what differs between plans. Everything else (limits that every plan has, and the
 * features all plans share) is in the comparison table, PlanComparison.tsx. `more` is for a number that keeps growing: it lists the line again
 * on a plan that has more of it than the one before.
 */
const ADDITIONS: { has: (p: Plan) => boolean; more?: (p: Plan, previous: Plan) => boolean; label: (p: Plan, previous: Plan) => string }[] = [
  {
    has: (p) => seats(p) > 1,
    more: (p, previous) => seats(p) > seats(previous),
    label: (p, previous) => `${seats(p)} team members${seats(previous) > 1 ? '' : ', with two-factor sign-in you can require'}`,
  },
  { has: (p) => !!p.maintenance_enabled, label: () => 'Maintenance windows and quiet deploys from CI' },
  { has: (p) => !!p.tcp_enabled, label: () => 'TCP port monitors' },
  { has: (p) => !!p.api_write_enabled, label: () => 'API and Claude can make changes, not just read' },
  { has: (p) => !!p.otlp_export_enabled, label: () => 'Checks sent as spans to your OpenTelemetry tracing' },
  { has: (p) => !!p.status_page_branding, label: () => 'Status pages with your clients’ logos and colors' },
  { has: (p) => !!p.status_page_white_label, label: () => 'White-label status pages, no HawkEye branding' },
  { has: (p) => (p.max_status_page_domains ?? 0) > 0, label: () => 'Status pages on your clients’ own domains' },
  { has: (p) => (p.max_client_links ?? 0) > 0, label: (p) => `Private pages for ${p.max_client_links} clients, no login needed` },
  { has: (p) => !!p.reports_enabled, label: () => 'Monthly PDF uptime reports' },
  { has: (p) => !!p.branded_reports_enabled, label: () => 'Reports with your name and logo' },
  { has: (p) => !!p.ai_drafts_enabled, label: () => 'AI-drafted incident updates' },
]

/** A line of a card's lists: an icon to scan by, then the words. */
function Line({ icon: Icon, children }: { icon: ComponentType<SVGProps<SVGSVGElement>>; children: ReactNode }) {
  return <li><Icon aria-hidden="true" /><span>{children}</span></li>
}

/**
 * Everything on a pricing card below the plan's name: the tagline, the price, the limits that differ on every plan (with the AI root cause analyses a month), and what the plan adds
 * over the one before it. The landing page, the monitoring landing page and the billing page all render this, so a plan change is made in one place
 * and the three can never disagree (PlanCardsInSync.test.tsx guards it). `previous` is the next cheaper plan, or none for the cheapest.
 * `action` is the page's own button, shown right under the price so nobody has to scroll past the lists to choose.
 */
export function PlanDetails({ plan, previous, interval = 'month', action }: { plan: Plan; previous?: Plan; interval?: BillingInterval; action?: ReactNode }) {
  const tagline = planTagline(plan.code)
  const yearly = interval === 'year' && plan.annual_price_cents != null && plan.monthly_price_cents > 0
  const free = monthsFree(plan)
  const added = previous ? ADDITIONS.filter((a) => a.has(plan) && (a.more ? a.more(plan, previous) : !a.has(previous))).map((a) => a.label(plan, previous)) : []
  return (
    <>
      {tagline && <p className="plan-tagline">{tagline}</p>}
      {yearly ? (
        <>
          <p className="price">
            <strong>{formatMoney(plan.annual_price_cents!)}</strong>
            <span> / year</span>
          </p>
          <p className="hint price-note">
            {free > 0 ? `${free} month${free === 1 ? '' : 's'} free · ` : ''}billed once a year instead of {formatMoney(plan.monthly_price_cents)} a month
          </p>
        </>
      ) : (
        <>
          <p className="price">
            <strong>{formatMoney(plan.monthly_price_cents)}</strong>
            {plan.monthly_price_cents > 0 && <span> / month</span>}
          </p>
          {/* Beside yearly prices, which carry a note, Free gets one too: it keeps the buttons in line. */}
          {interval === 'year' && plan.monthly_price_cents === 0 && <p className="hint price-note">Free for as long as you like</p>}
        </>
      )}
      {action}
      <ul className="plan-limits">
        <Line icon={SignalIcon}>{plan.max_monitors} monitors</Line>
        <Line icon={ClockIcon}>
          Checks every {formatPeriod(plan.minimum_check_interval_seconds)}
          {plan.minimum_check_interval_seconds > 60 && ', cron jobs every minute'}
        </Line>
        <Line icon={CalendarDaysIcon}>{plan.history_retention_days} days of history</Line>
        {/* "HawkEye regions", so this line isn't read as the private locations on the next one. */}
        <Line icon={GlobeAltIcon}>{regions(plan) > 1 ? `Checks from up to ${regions(plan)} HawkEye regions worldwide` : 'Checks from 1 HawkEye region'}</Line>
        {(plan.max_private_locations ?? 0) > 0 && (
          <Line icon={LockClosedIcon}>{plan.max_private_locations === 1 ? '1 private location' : `${plan.max_private_locations} private locations`} inside your network</Line>
        )}
        {(plan.max_ai_analyses ?? 0) > 0 && <Line icon={SparklesIcon}>{plan.max_ai_analyses!.toLocaleString('en-US')} AI root cause analyses a month</Line>}
      </ul>
      {added.length > 0 && (
        <>
          <p className="plan-plus">Everything in {previous!.name}, plus:</p>
          <ul className="plan-adds">
            {added.map((label) => <Line key={label} icon={CheckIcon}>{label}</Line>)}
          </ul>
        </>
      )}
    </>
  )
}
