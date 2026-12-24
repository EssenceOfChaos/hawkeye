import type { AuthType, QuietHours, RecheckSetting } from './api'
import { parseStatusCodes, statusCodesWords } from './statusCodes'

/**
 * One-line summaries of the monitor form's collapsed sections (docs/plan-monitor-form-redesign.md): what the settings inside are now, so someone can
 * check the defaults without opening anything. Plain text, read by screen readers with the section's name.
 */

const AUTH: Record<AuthType, string> = { none: 'no authentication', basic: 'basic authentication', bearer: 'bearer token', header: 'API key header' }

const count = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

/** The Request section: "GET, no authentication", "POST, 2 headers, a body, bearer token". */
export function requestSummary(r: { method: string; headers: number; body: boolean; graphql?: boolean; auth: AuthType }): string {
  const parts = [r.method]
  if (r.headers > 0) parts.push(count(r.headers, 'header'))
  if (r.graphql) parts.push('a GraphQL request')
  else if (r.body) parts.push('a body')
  parts.push(AUTH[r.auth])
  return parts.join(', ')
}

/** The invitation to add a content check, shown while a website monitor has none. */
export const CONTENT_INVITATION = 'Also check the page shows the right content'

/** The What counts as up section: "Any response below 400 · Also check the page shows the right content", "Status 200 · 2 page checks · 1 JSON check". */
export function checksSummary(c: { expected: string; pageChecks: number; jsonChecks: number }): string {
  const codes = parseStatusCodes(c.expected)
  const parts = [codes.length > 0 ? `Status ${statusCodesWords(codes)}` : 'Any response below 400']
  if (c.pageChecks > 0) parts.push(count(c.pageChecks, 'page check'))
  if (c.jsonChecks > 0) parts.push(count(c.jsonChecks, 'JSON check'))
  if (c.pageChecks + c.jsonChecks === 0) parts.push(CONTENT_INVITATION)
  return parts.join(' · ')
}

/**
 * The Alerts section: "Re-checked before alerting, alerts at once, no slow-response alert". recheck and slowMs are undefined for monitor types that
 * don't have them (heartbeats have no re-check; only websites have slow-response alerts).
 */
export function alertsSummary(a: {
  dnsChange?: { on: boolean; strict: boolean } // DNS monitors' change alerts
  recheck?: RecheckSetting
  delay: number
  slowMs?: number | null
  slowUsual?: boolean // the other slow-response mode; wins over slowMs
  quiet: QuietHours | null
  flap: boolean
}): string {
  const parts: string[] = []
  if (a.dnsChange) parts.push(!a.dnsChange.on ? 'change alerts off' : a.dnsChange.strict ? 'change alerts on for any address' : 'change alerts on')
  if (a.recheck !== undefined) parts.push(a.recheck === 'off' ? 'not re-checked before alerting' : 're-checked before alerting')
  parts.push(a.delay > 0 ? `alerts after ${count(a.delay, 'minute')}` : 'alerts at once')
  if (a.slowUsual) parts.push('alert when slower than usual')
  else if (a.slowMs !== undefined) parts.push(a.slowMs != null ? `slow above ${a.slowMs.toLocaleString()} ms` : 'no slow-response alert')
  if (a.quiet) parts.push(`quiet ${a.quiet.start}–${a.quiet.end}`)
  if (!a.flap) parts.push('every outage alerted while flapping')
  const s = parts.join(', ')
  return s.charAt(0).toUpperCase() + s.slice(1)
}

/** The Advanced section: "Tracing off · Failure details not kept". trace is undefined for monitor types without tracing. */
export function advancedSummary(a: { trace?: boolean; captureBody: boolean }): string {
  const parts: string[] = []
  if (a.trace !== undefined) parts.push(a.trace ? 'Tracing on' : 'Tracing off')
  parts.push(a.captureBody ? 'Failure details kept' : 'Failure details not kept')
  return parts.join(' · ')
}
