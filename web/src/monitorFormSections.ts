import type { Monitor } from './api'

/**
 * Which of the monitor form's collapsed sections open by themselves (docs/plan-monitor-form-redesign.md): the sections a saved monitor uses, and
 * the section a field error belongs to, so nothing that needs attention is hidden.
 */

export type SectionID = 'request' | 'checks' | 'alerts' | 'advanced'

export const SECTION_IDS: SectionID[] = ['request', 'checks', 'alerts', 'advanced']

/** The section a server field error belongs to (keys as the API sends them: "auth.secret", "headers[0].name"), or null for a field that is always shown. */
export function sectionForField(key: string): SectionID | null {
  const base = key.replace(/\[\d+\].*$/, '').replace(/\..*$/, '')
  switch (base) {
    case 'method':
    case 'headers':
    case 'body':
    case 'graphql':
    case 'auth':
      return 'request'
    case 'expected_status_code':
    case 'expected_status_codes':
    case 'assertions':
      return 'checks'
    case 'slow_threshold_ms':
    case 'slow_usual':
    case 'slow_checks':
    case 'alert_delay_minutes':
    case 'quiet_hours':
    case 'recheck':
    case 'flap_suppression':
    case 'dns_change_alerts':
    case 'dns_change_strict':
      return 'alerts'
    case 'trace_context':
    case 'trace_url':
    case 'capture_failure_body':
      return 'advanced'
  }
  return null
}

/** The sections a set of field errors belongs to. */
export function sectionsForErrors(fields: Record<string, string>): SectionID[] {
  return [...new Set(Object.keys(fields).map(sectionForField).filter((s): s is SectionID => s !== null))]
}

/** The sections where a saved monitor has something other than the defaults, so editing it shows them open. */
export function sectionsInUse(m: Monitor): SectionID[] {
  const out: SectionID[] = []
  const auth = m.auth?.type ?? 'none'
  if ((m.method && m.method !== 'GET') || (m.headers?.length ?? 0) > 0 || (m.body ?? '') !== '' || auth !== 'none') out.push('request')
  if (m.expected_status_code != null || (m.expected_status_codes?.length ?? 0) > 0 || (m.assertions?.length ?? 0) > 0) out.push('checks')
  // Heartbeats have no re-check (pings aren't checked), so their stored setting says nothing.
  const recheck = m.type === 'heartbeat' ? 'auto' : (m.recheck ?? 'auto')
  if (m.slow_threshold_ms != null || m.slow_usual || (m.alert_delay_minutes ?? 0) > 0 || m.quiet_hours || recheck !== 'auto' ||
    m.flap_suppression === false || m.dns?.change_alerts === false || Boolean(m.dns?.change_strict)) out.push('alerts')
  if (m.trace_context || m.capture_failure_body) out.push('advanced')
  return out
}

/** Whether a pasted cURL command set anything in the Request section beyond the defaults. */
export function requestIsSet(r: { method: string; headers: unknown[]; body: string; auth: { type: string } }): boolean {
  return r.method !== 'GET' || r.headers.length > 0 || r.body !== '' || r.auth.type !== 'none'
}
