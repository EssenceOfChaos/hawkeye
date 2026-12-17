import type { Monitor } from '../api'

type Kind = 'up' | 'slow' | 'changed' | 'flapping' | 'down' | 'paused' | 'maintenance' | 'unknown' | 'unreached'

const LOOK: Record<Kind, { text: string; tip: string; dot: string }> = {
  up: { text: 'Online', tip: 'Active · Online', dot: 'd-status-success' },
  slow: { text: 'Slow', tip: 'Active · Online, but responding slower than its alert threshold', dot: 'd-status-warning' },
  changed: { text: 'Changed', tip: 'Active · The DNS record changed: review it on the monitor’s page', dot: 'd-status-warning' },
  flapping: { text: 'Flapping', tip: 'Active · Keeps going offline and coming back: one alert, not one per outage', dot: 'd-status-warning' },
  down: { text: 'Offline', tip: 'Active · Offline', dot: 'd-status-error' },
  paused: { text: 'Paused', tip: 'Inactive · Paused', dot: 'd-status-warning' },
  maintenance: { text: 'Maintenance', tip: 'Active · In a maintenance window, no alerts', dot: 'd-status-info' },
  unknown: { text: 'Pending first check', tip: 'Active · Waiting for the first check', dot: 'd-status-neutral' },
  unreached: { text: 'Location offline', tip: 'Active · None of the private locations it runs from is online (or started yet), so it isn’t being checked', dot: 'd-status-warning' },
}

/** A heartbeat (cron job) has no website to be online or offline: it is on time, or late or failing. */
const HEARTBEAT: Partial<Record<Kind, { text: string; tip: string }>> = {
  up: { text: 'On time', tip: 'Active · The job is pinging on schedule' },
  down: { text: 'Failing', tip: 'Active · A ping was missed, or the job reported a failure' },
  unknown: { text: 'Waiting for first ping', tip: 'Active · Add the ping to your job; no alerts until the first ping' },
}

/** A host name can answer perfectly well with the wrong record, so a DNS monitor says what it found rather than online or offline. */
const DNS: Partial<Record<Kind, { text: string; tip: string }>> = {
  up: { text: 'Resolving', tip: 'Active · The record resolves as expected' },
  down: { text: 'Failing', tip: 'Active · The record is missing or does not match' },
}

/**
 * A daisyUI status dot (green = online, yellow = paused/inactive, red = offline and pulsing) with a hover tooltip.
 * The text beside the dot always carries the meaning, so color and motion are never the only signal.
 */
export function StatusBadge({ monitor }: {
  monitor: Pick<Monitor, 'enabled' | 'current_status'> & { in_maintenance?: boolean; slow_since?: string | null; type?: Monitor['type'] }
    & { dns?: Monitor['dns']; tcp?: Monitor['tcp']; flapping_since?: string | null; locations_offline?: boolean }
}) {
  // A TCP monitor the plan no longer covers shows exactly like one the customer paused.
  const kind: Kind = !monitor.enabled || monitor.tcp?.paused_for_plan
    ? 'paused'
    : monitor.in_maintenance
      ? 'maintenance'
      : monitor.locations_offline
      ? 'unreached'
      : monitor.flapping_since
        ? 'flapping'
        : monitor.current_status === 'up'
        ? monitor.slow_since ? 'slow' : monitor.dns?.changed_since ? 'changed' : 'up'
        : monitor.current_status === 'down' ? 'down' : 'unknown'
  const look = { ...LOOK[kind], ...(monitor.type === 'heartbeat' ? HEARTBEAT[kind] : monitor.type === 'dns' ? DNS[kind] : undefined) }
  return (
    <span className={`badge ${kind}`}>
      <span className="d-tooltip" data-tip={look.tip}>
        <span className="status-stack" aria-hidden="true">
          {kind === 'down' && <span className={`d-status d-status-xl ${look.dot} animate-ping`} />}
          <span className={`d-status d-status-xl ${look.dot}`} />
        </span>
      </span>{' '}
      {look.text}
    </span>
  )
}
