import type { DomainReport } from '../api'

/** The dates of a domain's registration that its registry publishes, in order, with the check itself among them. Empty when there are none. */
export function registrationDates(r: DomainReport): { label: string; at: string }[] {
  const published = [
    { label: 'Registered', at: r.created_at },
    { label: 'Last changed', at: r.updated_at },
    { label: r.status === 'expired' ? 'Expired' : 'Expires', at: r.expires_at },
  ].filter((d): d is { label: string; at: string } => d.at !== undefined)
  if (published.length === 0) return []
  return [...published, { label: 'Checked', at: r.checked_at }].sort((a, b) => Date.parse(a.at) - Date.parse(b.at))
}
