import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { api, ApiError, type RelatedOutageGroup } from '../api'
import { IncidentStatus } from '../pages/IncidentsPage'

const time = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })

/**
 * The organization's other outages that share a cause with an incident and started within 30 minutes of it (docs/plan-shared-cause-grouping.md),
 * grouped by what they share: the same server, network or domain, the same CDN or host, or the same way of failing. Monitor names are the
 * organization's own.
 */
export function RelatedOutages({ incidentID }: { incidentID: string }) {
  const [groups, setGroups] = useState<RelatedOutageGroup[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let live = true
    api<{ related: RelatedOutageGroup[] }>('GET', `/incidents/${incidentID}/related`)
      .then((r) => { if (live) setGroups(r.related) })
      .catch((e: unknown) => { if (live) setError(e instanceof ApiError ? e.message : 'Could not load related outages.') })
    return () => { live = false }
  }, [incidentID])

  if (error) return <section className="related-outages"><p className="error">{error}</p></section>
  if (!groups) return <section className="related-outages"><p className="hint" role="status">Loading related outages…</p></section>
  if (groups.length === 0) return null
  return (
    <section className="related-outages" aria-labelledby={`related-${incidentID}`}>
      <h3 id={`related-${incidentID}`}>Related outages</h3>
      <p className="hint">Other outages within 30 minutes that share something with this one. Check what they share first.</p>
      {groups.map((g) => (
        <div key={g.key} className="related-group">
          <h4>{g.shared}</h4>
          <ul>
            {g.incidents.map((i) => (
              <li key={i.id}>
                <Link to={`/monitors/${i.monitor_id}/edit`}>{i.monitor_name}</Link>{' '}
                <IncidentStatus status={i.status} />{' '}
                <span className="hint">from {time(i.started_at)}{i.resolved_at && <> to {time(i.resolved_at)}</>}</span>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </section>
  )
}
