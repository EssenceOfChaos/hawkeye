import { useRef, type ComponentType, type ReactNode, type SVGProps } from 'react'
import { CheckIcon, ChevronDownIcon, MinusIcon } from '@heroicons/react/20/solid'
import {
  ArrowPathIcon, BellAlertIcon, ChartBarIcon, DocumentMagnifyingGlassIcon, KeyIcon, ShieldCheckIcon, SignalIcon, Square3Stack3DIcon,
} from '@heroicons/react/24/outline'
import { type Plan } from '../api'
import { formatMoney, formatPeriod } from '../format'

type Cell = string | number | boolean

/** A row of the comparison table: a label and the value for each plan. true and false are shown as a check mark and a dash, read out as Yes and No. */
interface Row { label: string; value: (p: Plan) => Cell }

/**
 * Every plan's limits and features side by side, from the plans table, so a number can never go stale. A row whose value is the same on every
 * plan says nothing about the difference, so it is left out and that feature belongs in INCLUDED instead. When a plan feature is added, add its
 * row here and, if a card should name it, to ADDITIONS in PlanDetails.tsx.
 */
const GROUPS: { title: string; rows: Row[] }[] = [
  {
    title: 'Price and limits',
    rows: [
      { label: 'Price per month', value: (p) => formatMoney(p.monthly_price_cents) },
      { label: 'Monitors', value: (p) => p.max_monitors },
      { label: 'Fastest check interval', value: (p) => formatPeriod(p.minimum_check_interval_seconds) },
      { label: 'History kept', value: (p) => `${p.history_retention_days} days` },
      { label: 'Check locations per monitor', value: (p) => p.max_regions ?? 1 },
      { label: 'Private locations inside your network', value: (p) => ((p.max_private_locations ?? 0) > 0 ? p.max_private_locations! : false) },
    ],
  },
  {
    title: 'What it checks',
    rows: [
      { label: 'TCP port monitors', value: (p) => !!p.tcp_enabled },
      { label: 'Multi-step API checks', value: (p) => ((p.max_workflows ?? 0) > 0 ? `${p.max_workflows}, up to ${p.max_workflow_steps} steps` : false) },
      { label: 'Domains watched for expiry', value: (p) => p.max_domains ?? 0 },
    ],
  },
  {
    title: 'Status pages',
    rows: [
      { label: 'Public status pages', value: (p) => p.max_status_pages ?? 1 },
      { label: 'Your clients’ logos and colors', value: (p) => !!p.status_page_branding },
      { label: 'No HawkEye branding', value: (p) => !!p.status_page_white_label },
      { label: 'On your clients’ own domains', value: (p) => ((p.max_status_page_domains ?? 0) > 0 ? p.max_status_page_domains! : false) },
      { label: 'Private client links (no login)', value: (p) => ((p.max_client_links ?? 0) > 0 ? p.max_client_links! : false) },
    ],
  },
  {
    title: 'Team, reports and tools',
    rows: [
      { label: 'Team members', value: (p) => p.max_team_members ?? 1 },
      { label: 'Require two-factor sign-in for your team', value: (p) => (p.max_team_members ?? 1) > 1 },
      { label: 'Maintenance windows', value: (p) => !!p.maintenance_enabled },
      { label: 'Monthly PDF uptime reports', value: (p) => !!p.reports_enabled },
      { label: 'Reports with your name and logo', value: (p) => !!p.branded_reports_enabled },
      { label: 'AI-drafted incident updates', value: (p) => !!p.ai_drafts_enabled },
      { label: 'AI root cause analyses per month', value: (p) => ((p.max_ai_analyses ?? 0) > 0 ? p.max_ai_analyses!.toLocaleString('en-US') : false) },
      { label: 'Checks as spans in your tracing (OpenTelemetry)', value: (p) => !!p.otlp_export_enabled },
      { label: 'API and Claude (MCP) access', value: (p) => (p.api_write_enabled ? 'Read and make changes' : 'Read and add monitors') },
    ],
  },
]

/** What every plan has, said once instead of on every card. Only built features, in the words buyers shop for. */
const INCLUDED: { icon: ComponentType<SVGProps<SVGSVGElement>>; text: string }[] = [
  { icon: SignalIcon, text: 'Website, API, cron job and DNS monitoring' },
  { icon: ArrowPathIcon, text: 'Failures re-checked within seconds before alerting' },
  { icon: Square3Stack3DIcon, text: 'One alert, not twenty, when sites fail together or keep flapping' },
  { icon: DocumentMagnifyingGlassIcon, text: 'Alerts that show what changed: status, headers and timings' },
  { icon: ChartBarIcon, text: 'Response times split into DNS, connect, TLS and server time' },
  { icon: ShieldCheckIcon, text: 'SSL certificate and domain expiry warnings' },
  { icon: BellAlertIcon, text: 'Email, Slack, Teams, Discord, Telegram, ntfy, PagerDuty and webhook alerts' },
  { icon: KeyIcon, text: 'Two-factor sign-in' },
]

/** Pro's column is tinted like its card, so the eye can follow it down a long table. */
const featured = (p: Plan) => (p.code === 'pro' ? 'plan-compare-pro' : undefined)

function show(v: Cell): ReactNode {
  if (v === true) return <span className="plan-yes"><CheckIcon aria-hidden="true" /><span className="sr-only">Yes</span></span>
  if (v === false) return <span className="plan-no"><MinusIcon aria-hidden="true" /><span className="sr-only">No</span></span>
  return v
}

/** What every plan includes, always shown: the cards name only what differs. */
export function PlanIncluded() {
  return (
    <div className="plan-included">
      <h3>Every plan includes</h3>
      <ul>{INCLUDED.map(({ icon: Icon, text }) => <li key={text}><Icon aria-hidden="true" /><span>{text}</span></li>)}</ul>
    </div>
  )
}

/** The rows that differ between these plans, by group. */
const differing = (plans: Plan[]) =>
  GROUPS.map((g) => ({ ...g, rows: g.rows.filter((r) => new Set(plans.map((p) => String(r.value(p)))).size > 1) })).filter((g) => g.rows.length > 0)

/** The full comparison table, open on the pricing page and behind "Compare plans" elsewhere (PlanComparison). */
export function PlanTable({ plans }: { plans: Plan[] }) {
  return (
    <div className="table-wrap plan-compare-wrap">
      <table className="plan-compare">
        <caption className="sr-only">Plan comparison</caption>
        <thead>
          <tr>
            <td />
            {plans.map((p) => <th key={p.code} scope="col" className={featured(p)}>{p.name}</th>)}
          </tr>
        </thead>
        {differing(plans).map((g) => (
          <tbody key={g.title}>
            <tr className="plan-compare-group"><th scope="colgroup" colSpan={plans.length + 1}>{g.title}</th></tr>
            {g.rows.map((r) => (
              <tr key={r.label}>
                <th scope="row">{r.label}</th>
                {plans.map((p) => <td key={p.code} className={featured(p)}>{show(r.value(p))}</td>)}
              </tr>
            ))}
          </tbody>
        ))}
      </table>
    </div>
  )
}

/**
 * Under the pricing cards on the monitoring landing page and the billing page: what every plan includes, then the full comparison table behind a
 * "Compare plans" disclosure for the visitors who want every detail. The home page links to /pricing for the table instead.
 */
export function PlanComparison({ plans }: { plans: Plan[] }) {
  const details = useRef<HTMLDetailsElement>(null)
  // The table is long: closing it from the end goes back to where it was opened, instead of leaving people further down the page.
  const close = () => {
    if (!details.current) return
    details.current.open = false
    details.current.querySelector('summary')?.focus()
  }
  return (
    <div className="plan-compare-section">
      <PlanIncluded />
      {differing(plans).length > 0 && (
        <details className="plan-compare-details" ref={details}>
          <summary><span>Compare plans</span><ChevronDownIcon aria-hidden="true" /></summary>
          <PlanTable plans={plans} />
          <button type="button" className="plan-compare-close" onClick={close}>Close the comparison</button>
        </details>
      )}
    </div>
  )
}
