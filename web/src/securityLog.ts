/**
 * The security log (internal/audit): what each event means, in words. The Go test TestEveryActionHasASentence keeps `sentences` in step with the
 * actions the server records (internal/audit/actions.go).
 */

import { limitName } from './accountLimits'
import { serviceName } from './imports'

export interface LogEvent {
  id: number
  occurred_at: string
  action: string
  actor: { type: 'user' | 'api_key' | 'oauth_app' | 'anonymous' | 'system'; email: string | null; credential_name: string | null }
  target: { type: string; id: string | null; name: string | null } | null
  details: Record<string, unknown>
  ip: string | null
  user_agent: string | null
  request_id: string | null
}

export interface LogPage {
  events: LogEvent[]
  next_before: number | null
  categories: string[]
  retention_days: number
}

/** Names for the categories the log can be filtered by (the part of an action before the dot). */
export const categoryNames: Record<string, string> = {
  account: 'Sign-in and account',
  organization: 'Organization',
  billing: 'Billing',
  member: 'Team',
  api_key: 'API keys',
  connected_app: 'Connected apps',
  alert_destination: 'Alert recipients',
  monitor: 'Monitors',
  client_link: 'Client links',
  status_page: 'Status pages',
  maintenance: 'Maintenance',
  deploy: 'Deploys',
  incident_update: 'Incident updates',
  domain: 'Domains',
  import: 'Imports',
  private_location: 'Private locations',
  agent_key: 'Agent keys',
}

const quoted = (s: string | null | undefined) => (s ? `“${s}”` : '')
const name = (e: LogEvent) => quoted(e.target?.name) || '(name not recorded)'
const plain = (e: LogEvent) => e.target?.name ?? 'someone'
const host = (e: LogEvent) => (typeof e.details.hostname === 'string' ? e.details.hostname : 'its domain')
const access = (scope: unknown) => (scope === 'write' ? 'read and write' : scope === 'deploy' ? 'deploys only' : 'read only')
const limit = (n: unknown) => (typeof n === 'number' ? n.toLocaleString('en-US') : 'the plan’s limit')
const limitChange = (e: LogEvent) => {
  const label = limitName(String(e.details.limit ?? 'something'))
  return `${/^AI/.test(label) ? label : label.toLowerCase()} from ${limit(e.details.from)} to ${limit(e.details.to)}`
}
const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

function changedFields(e: LogEvent): string {
  const f = e.details.fields
  if (Array.isArray(f) && f.length > 0) return ` (${f.map((x) => String(x).replaceAll('_', ' ')).join(', ')})`
  const bulk = e.details.bulk
  if (typeof bulk === 'string') return ` (${bulk.replaceAll('_', ' ')}, for several monitors at once)`
  return ''
}

const PROVIDERS: Record<string, string> = { google: 'Google', github: 'GitHub', x: 'X' }
const providerName = (p: string) => PROVIDERS[p] ?? p

/** One sentence per action, about what was done (who did it is shown next to it). */
export const sentences: Record<string, (e: LogEvent) => string> = {
  'account.signed_up': (e) => (e.details.method ? `Created the account with ${providerName(String(e.details.method))}` : 'Created the account'),
  'account.signed_in': (e) => {
    const via = e.details.via ? `${providerName(String(e.details.via))} and ` : ''
    if (e.details.method === 'recovery_code') return `Signed in with ${via}a recovery code`
    if (e.details.method === 'authenticator') return `Signed in with ${via}an authenticator code`
    if (typeof e.details.method === 'string' && e.details.method in PROVIDERS) return `Signed in with ${providerName(e.details.method)}`
    return 'Signed in'
  },
  'account.sign_in_failed': (e) => (e.details.reason === 'code' ? 'Failed sign-in: wrong two-factor code' : 'Failed sign-in: wrong password'),
  'account.signed_out': () => 'Signed out',
  'account.sign_in_method_connected': (e) =>
    `Connected ${providerName(String(e.details.provider))} for signing in${e.details.unverified_account_reset ? ' (and removed the password and sessions set up before the address was confirmed)' : ''}`,
  'account.sign_in_method_disconnected': (e) => `Disconnected ${providerName(String(e.details.provider))} from signing in`,
  'account.password_changed': (e) => {
    if (e.details.first_password) return 'Set a password'
    const n = Number(e.details.other_sessions_ended ?? 0)
    return n > 0 ? `Changed the password and signed out ${plural(n, 'other session')}` : 'Changed the password'
  },
  'account.password_reset': (e) => {
    if (e.details.api_access_kept) return 'Reset the password with an emailed link (and kept API keys and connected apps)'
    const keys = Number(e.details.api_keys_revoked ?? 0)
    const apps = Number(e.details.connected_apps_revoked ?? 0)
    const revoked = [keys > 0 && plural(keys, 'API key'), apps > 0 && plural(apps, 'connected app')].filter(Boolean).join(' and ')
    return `Reset the password with an emailed link${revoked && ` (and revoked ${revoked})`}`
  },
  'account.email_verified': () => 'Confirmed the email address',
  'account.two_factor_enabled': () => 'Turned on two-factor sign-in',
  'account.two_factor_disabled': () => 'Turned off two-factor sign-in',
  'account.recovery_codes_regenerated': () => 'Made new recovery codes (the old ones stopped working)',
  'account.data_exported': () => 'Downloaded a copy of the account’s data',
  'account.staff_page_viewed': () => 'Opened the staff page',
  'account.waitlist_launch_announced': (e) => `Announced the launch of ${String(e.details.feature ?? 'a feature')} to ${String(e.details.recipients ?? 0)} people on its waitlist`,
  'account.agent_advisory_sent': (e) => `Sent the agent security notice ${quoted(String(e.details.title ?? ''))} (fixed in ${String(e.details.fixed_version ?? '?')}) to ${String(e.details.recipients ?? 0)} owners`,
  'account.limit_changed': (e) => `Changed a limit of organization ${String(e.details.organization ?? '?')}: ${limitChange(e)}`,

  'organization.renamed': (e) => `Renamed the organization from ${quoted(String(e.details.from ?? ''))} to ${quoted(String(e.details.to ?? ''))}`,
  'organization.ownership_transferred': (e) => `Made ${plain(e)} the owner`,
  'organization.two_factor_requirement_changed': (e) =>
    e.details.required ? 'Required two-factor sign-in for everyone in the organization' : 'Stopped requiring two-factor sign-in',
  'organization.ai_drafts_changed': (e) => (e.details.enabled ? 'Turned on AI-drafted incident updates' : 'Turned off AI-drafted incident updates'),
  'organization.ai_analysis_changed': (e) => (e.details.enabled ? 'Turned on AI incident analysis' : 'Turned off AI incident analysis'),
  'organization.alert_grouping_changed': (e) =>
    e.details.enabled ? 'Turned on grouping of alerts that arrive together' : 'Turned off grouping of alerts that arrive together',
  'organization.otlp_export_changed': (e) =>
    e.details.enabled
      ? `Set HawkEye to send its spans to ${String(e.details.endpoint ?? 'an OpenTelemetry endpoint')}`
      : `Turned off sending spans to ${String(e.details.endpoint ?? 'an OpenTelemetry endpoint')}`,
  'organization.otlp_export_removed': (e) => `Stopped sending spans to ${String(e.details.endpoint ?? 'an OpenTelemetry endpoint')}`,
  'organization.limit_changed': (e) => `Changed a limit of the organization: ${limitChange(e)}`,
  'billing.subscription_canceled': () => 'Canceled the subscription',
  'member.invited': (e) => `Invited ${plain(e)} to the team`,
  'member.invitation_resent': (e) => `Sent the invitation to ${plain(e)} again`,
  'member.invitation_revoked': (e) => `Canceled the invitation to ${plain(e)}`,
  'member.joined': () => 'Joined the team',
  'member.removed': (e) => `Removed ${plain(e)} from the team`,
  'member.left': (e) => (e.details.account_deleted ? 'Left the team by deleting their account' : 'Left the team'),
  'api_key.created': (e) => {
    const exp = typeof e.details.expires_at === 'string' ? `, expires ${new Date(e.details.expires_at).toLocaleDateString([], { dateStyle: 'medium' })}` : ', never expires'
    return `Created API key ${name(e)} (${access(e.details.scope)}${exp})`
  },
  'api_key.revoked': (e) => `Revoked API key ${name(e)}`,
  'connected_app.connected': (e) => `Connected ${plain(e)} (${access(e.details.scope)})`,
  'connected_app.disconnected': (e) => `Disconnected ${plain(e)}`,
  'alert_destination.added': (e) =>
    e.details.via === 'hawkeye_bot' ? `Connected the Telegram chat ${name(e)} for alerts` : `Added the alert recipient ${name(e)}`,
  'alert_destination.changed': (e) => {
    if (e.details.enabled === true) return `Turned on alerts to ${name(e)}`
    if (e.details.enabled === false) return `Turned off alerts to ${name(e)}`
    return `Changed which monitors send alerts to ${name(e)}`
  },
  'alert_destination.removed': (e) =>
    e.details.via === 'hawkeye_bot' ? `The Telegram chat ${name(e)} stopped receiving alerts (from Telegram)` : `Removed the alert recipient ${name(e)}`,
  'monitor.created': (e) => `Created the monitor ${name(e)}`,
  'monitor.changed': (e) => `Changed the monitor ${name(e)}${changedFields(e)}`,
  'monitor.deleted': (e) => `Deleted the monitor ${name(e)}`,
  'monitor.paused': (e) => `Paused the monitor ${name(e)}`,
  'monitor.resumed': (e) => `Resumed the monitor ${name(e)}`,
  'monitor.stats_reset': (e) => `Reset the stats of the monitor ${name(e)}`,
  'monitor.stats_restored': (e) => `Restored the earlier stats of the monitor ${name(e)}`,
  'monitor.badge_enabled': (e) => `Turned on the public uptime badge for ${name(e)}`,
  'monitor.badge_disabled': (e) => `Turned off the public uptime badge for ${name(e)}`,
  'monitor.ping_address_rotated': (e) => `Made a new ping address for ${name(e)} (the old one stopped working)`,
  'monitor.dns_change_accepted': (e) => `Marked the DNS change of ${name(e)} as intended`,
  'client_link.created': (e) => `Made a client link for ${name(e)}`,
  'client_link.changed': (e) => `Changed the client link for ${name(e)}`,
  'client_link.replaced': (e) => `Replaced the address of the client link for ${name(e)} (the old one stopped working)`,
  'client_link.revoked': (e) => `Revoked the client link for ${name(e)}`,
  'status_page.created': (e) => `Created the status page ${name(e)}`,
  'status_page.changed': (e) =>
    e.details.logo === 'uploaded' ? `Uploaded a logo for the status page ${name(e)}`
      : e.details.logo === 'removed' ? `Removed the logo from the status page ${name(e)}`
        : `Changed the status page ${name(e)}${e.details.published === true ? ' (published)' : e.details.published === false ? ' (not published)' : ''}`,
  'status_page.deleted': (e) => `Deleted the status page ${name(e)}`,
  'status_page.domain_set': (e) => `Set the custom domain ${host(e)} for the status page ${name(e)}`,
  'status_page.domain_removed': (e) => `Removed the custom domain ${host(e)} from the status page ${name(e)}`,
  'status_page.domain_verified': (e) => `Verified the custom domain ${host(e)}: the status page ${name(e)} is served there`,
  'status_page.domain_failing': (e) => `Found a problem with the DNS records of ${host(e)}${e.details.problem ? `: ${String(e.details.problem)}` : ''}`,
  'status_page.domain_disabled': (e) => `Stopped serving the status page ${name(e)} on ${host(e)}, whose DNS records stayed wrong for 7 days`,
  'maintenance.scheduled': (e) => `Scheduled the maintenance window ${name(e)}`,
  'maintenance.deleted': (e) => `Deleted the maintenance window ${name(e)}`,
  'maintenance.ended': (e) => `Ended the maintenance window ${name(e)} early`,
  'deploy.started': (e) => `${e.details.extended ? 'Extended' : 'Started'} a deploy${e.details.tag ? ` for ${quoted(String(e.details.tag))}` : ''}: alerts quiet for up to ${String(e.details.minutes ?? '')} minutes${e.details.note ? ` (${quoted(String(e.details.note))})` : ''}`,
  'deploy.finished': (e) => `Finished a deploy${e.details.verified === true ? ': every monitor passed its check' : e.details.verified === false ? `: ${String(e.details.failed ?? 'some')} monitor${e.details.failed === 1 ? '' : 's'} failed the check` : ''}`,
  'deploy.checked': (e) => e.details.passed ? 'Checked monitors after a deploy: every one passed' : `Checked monitors after a deploy: ${String(e.details.failed ?? 'some')} failed`,
  'incident_update.posted': (e) => `Posted a public incident update (${String(e.details.status ?? 'update')})${e.details.message ? `: ${quoted(String(e.details.message))}` : ''}`,
  'incident_update.deleted': () => 'Deleted a public incident update',
  'domain.added': (e) => `Added the domain ${plain(e)}`,
  'domain.removed': (e) => `Removed the domain ${plain(e)}`,
  'import.applied': (e) =>
    `Imported from ${serviceName(String(e.details.source ?? 'uptimerobot'))}: ${plural(Number(e.details.created ?? 0), 'item')} created, ${String(e.details.existing ?? 0)} already here, ${String(e.details.skipped ?? 0)} skipped, ${String(e.details.failed ?? 0)} failed`,
  'private_location.created': (e) => `Added the private location ${name(e)}`,
  'private_location.renamed': (e) => `Renamed the private location ${quoted(String(e.details.from ?? ''))} to ${quoted(String(e.details.to ?? ''))}`,
  'private_location.deleted': (e) => `Deleted the private location ${name(e)}`,
  'private_location.agent_new_address': (e) =>
    `The agent at ${name(e)} called in from a new address, ${String(e.details.address ?? 'unknown')}${e.details.previous ? ` (it was ${String(e.details.previous)})` : ''}${e.details.hostname ? `, on ${quoted(String(e.details.hostname))}` : ''}`,
  'agent_key.created': (e) => {
    const exp = typeof e.details.expires_at === 'string' ? `, expires ${new Date(e.details.expires_at).toLocaleDateString([], { dateStyle: 'medium' })}` : ', never expires'
    return `Created an agent key for ${name(e)} (${String(e.details.prefix ?? '')}…${exp})`
  },
  'agent_key.expiry_changed': (e) =>
    typeof e.details.expires_at === 'string'
      ? `Set an agent key for ${name(e)} (${String(e.details.prefix ?? '')}…) to expire ${new Date(e.details.expires_at).toLocaleDateString([], { dateStyle: 'medium' })}`
      : `Set an agent key for ${name(e)} (${String(e.details.prefix ?? '')}…) to never expire`,
  'agent_key.expired': (e) => `An agent key for ${name(e)} (${String(e.details.prefix ?? '')}…) expired, so HawkEye stopped accepting it`,
  'agent_key.revoked': (e) => `Revoked an agent key for ${name(e)} (${String(e.details.prefix ?? '')}…)`,
}

export function describe(e: LogEvent): string {
  return sentences[e.action]?.(e) ?? e.action
}

/** Who did it: a person, a person's API key, a connected app acting for a person, someone not signed in, or HawkEye itself. */
export function who(e: LogEvent): { label: string; note: string | null } {
  const a = e.actor
  switch (a.type) {
    case 'api_key':
      return { label: a.email ?? 'An API key', note: `with the API key ${quoted(a.credential_name) || '(name not recorded)'}` }
    case 'oauth_app':
      return { label: a.email ?? 'A connected app', note: `through ${a.credential_name ?? 'a connected app'}` }
    case 'anonymous':
      return { label: 'Someone not signed in', note: null }
    case 'system':
      return { label: e.details.via === 'hawkeye_bot' ? 'Telegram' : 'HawkEye', note: null }
    default:
      return { label: a.email ?? 'A former member', note: null }
  }
}

/** A short name for the browser or tool a request came from, read from its User-Agent. */
export function device(ua: string | null): string | null {
  if (!ua) return null
  const browser = /Edg\//.test(ua) ? 'Edge' : /OPR\//.test(ua) ? 'Opera' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : null
  const os = /iPhone|iPad/.test(ua) ? 'iOS' : /Android/.test(ua) ? 'Android' : /Mac OS X/.test(ua) ? 'macOS' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : null
  if (browser) return os ? `${browser} on ${os}` : browser
  return ua.split(/\s/)[0].slice(0, 40) // a tool: curl/8.5.0, python-requests/2.32, Claude-User...
}
