import { useState } from 'react'
import { EllipsisHorizontalIcon, PauseIcon, SignalIcon, SignalSlashIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import type { DashboardSummary, Incident, RangeInfo, SeriesPoint, Usage } from '../api'
import { Alert } from '../components/Alert'
import { brand } from '../brand'
import { PageIcon } from '../components/Brand'
import { CertificatesPanel } from '../components/Certificate'
import { DomainsPanel } from '../components/Domains'
import { RangePicker } from '../components/RangePicker'
import { ResponseChart } from '../components/ResponseChart'
import { AvgResponseTile, StatTile, UptimeHero } from '../components/Uptime'
import { availableRanges, formatDuration, RANGE_LABELS } from '../format'
import { useApi } from '../hooks'
import { incidentCause } from '../incidentCause'
import { IncidentStatus } from './IncidentsPage'
import { MilestoneCard } from '../components/SharePrompt'

/** How many ongoing incidents the alert at the top names. */
const NAMED = 3

export function DashboardPage() {
  const [range, setRange] = useState('24h')
  const usage = useApi<{ usage: Usage }>('/usage')
  const summary = useApi<{ summary: DashboardSummary; range: RangeInfo }>(`/dashboard/summary?range=${range}`)
  const series = useApi<{ points: SeriesPoint[]; bucket_seconds: number; range: RangeInfo }>(`/dashboard/response-times?range=${range}`)
  const incidents = useApi<{ incidents: Incident[] }>('/dashboard/recent-incidents?limit=5')

  const options = availableRanges(usage.data?.usage.plan.history_retention_days ?? 7)
  const s = summary.data?.summary
  // What is down, by name: the newest few, with a link to the rest.
  const ongoing = useApi<{ incidents: Incident[] }>(s && s.open_incidents > 0 ? `/incidents?status=open&limit=${NAMED}` : null)
  const loading = summary.loading || series.loading

  return (
    <>
      <MilestoneCard />
      <div className="row">
        <PageIcon src={brand.icons.dashboard} />
        <h1>Dashboard</h1>
      </div>

      {(summary.error || series.error) && <Alert>Could not load the dashboard. Try again in a moment.</Alert>}
      {!s && !summary.error && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading dashboard…</p>}

      {s && s.monitors.total === 0 && (
        <section className="card empty">
          <h2>Add your first website</h2>
          <p>Your watch starts here. Enter your domain and HawkEye will suggest what to monitor, or add a website yourself.</p>
          <div className="empty-actions">
            <Link className="button primary" to="/monitors/setup">Set up from your domain</Link>
            <div className="d-divider sm:d-divider-horizontal">OR</div>
            <Link to="/monitors/new">Add a website yourself</Link>
          </div>
        </section>
      )}

      {s && s.monitors.total > 0 && (
        <>
          {s.open_incidents > 0 && (
            <Alert>
              <span aria-hidden="true">✖</span> {s.open_incidents} ongoing incident{s.open_incidents === 1 ? '' : 's'}.{' '}
              <Link to="/incidents">{s.open_incidents > NAMED ? `See all ${s.open_incidents}` : 'See incidents'}</Link>
              {ongoing.data && ongoing.data.incidents.length > 0 && (
                <ul className="ongoing-list">
                  {ongoing.data.incidents.map((i) => (
                    <li key={i.id}>
                      <Link to={`/monitors/${i.monitor_id}`}>{i.monitor_name}</Link>: {incidentCause(i) ?? 'Offline'}, for {formatDuration(i.duration_seconds)}
                    </li>
                  ))}
                </ul>
              )}
            </Alert>
          )}

          {/* Side by side on wide screens, stacked on narrow ones; one panel alone takes the full width. */}
          <div className="expiry-panels">
            <CertificatesPanel certificates={s.certificates ?? []} tracked={s.certificates_tracked ?? 0} />
            <DomainsPanel domains={s.domains ?? []} tracked={s.domains_tracked ?? 0} />
          </div>

          <RangePicker value={range} options={options} onChange={setRange} />

          <div style={{ opacity: loading ? 0.55 : 1 }}>
            <UptimeHero uptime={s.uptime} label={RANGE_LABELS[range] ?? range} />

            <h2 className="sr-only">Right now</h2>
            <div className="stats">
              <StatTile label="Online" value={<><SignalIcon className="stat-icon up" aria-hidden="true" />{s.monitors.up}</>} hint="monitors responding" />
              <StatTile label="Offline" value={<><SignalSlashIcon className="stat-icon down" aria-hidden="true" />{s.monitors.down}</>} hint="confirmed outages" />
              <StatTile label="Waiting" value={<><EllipsisHorizontalIcon className="stat-icon" aria-hidden="true" />{s.monitors.pending}</>} hint="no confirmed state yet" />
              <StatTile label="Paused" value={<><PauseIcon className="stat-icon" aria-hidden="true" />{s.monitors.paused}</>} hint="not being checked" />
              <AvgResponseTile uptime={s.uptime} />
            </div>
          </div>

          {series.data && (
            <ResponseChart
              title="Average response time, all monitors"
              points={series.data.points}
              bucketSeconds={series.data.bucket_seconds}
              range={series.data.range}
              loading={series.loading}
            />
          )}

          <section aria-labelledby="recent-h" className="card">
            <div className="row">
              <h2 id="recent-h">Recent incidents</h2>
              <span className="spacer" />
              <Link to="/incidents">All incidents</Link>
            </div>
            {incidents.data?.incidents.length === 0 && <p>No incidents to report. HawkEye will continue checking your configured websites.</p>}
            {incidents.data && incidents.data.incidents.length > 0 && (
              <ul className="plain-list">
                {incidents.data.incidents.map((i) => (
                  <li key={i.id}>
                    <IncidentStatus status={i.status} />{' '}
                    <Link to={`/monitors/${i.monitor_id}`}>{i.monitor_name}</Link>
                    <span className="hint">
                      {' '}· {new Date(i.started_at).toLocaleString()} · {formatDuration(i.duration_seconds)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </>
  )
}
