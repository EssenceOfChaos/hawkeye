import type { Incident } from './api'

const CAUSES: Record<string, string> = {
  dns: 'DNS lookup failed',
  connect: 'Could not connect',
  tls: 'TLS / certificate problem',
  timeout: 'Timed out',
  redirect: 'Too many redirects',
  blocked: 'Address not permitted',
  http_status: 'Unexpected HTTP status',
  assertion: 'Response check failed',
  other: 'Request failed',
  missed_ping: 'Missed ping',
  job_failed: 'Job reported a failure',
  run_too_long: 'Run didn’t finish in time',
}

/** Why an outage happened, in a few words: what the check reported, or its category's name. Null when neither is known. */
export function incidentCause(i: Pick<Incident, 'summary' | 'cause_category'>): string | null {
  if (i.summary) return i.summary
  return i.cause_category ? CAUSES[i.cause_category] ?? i.cause_category : null
}
