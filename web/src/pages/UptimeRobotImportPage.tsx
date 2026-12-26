import { Link } from 'react-router'
import { ImportPage } from './ImportPage'

/** "Import from UptimeRobot" (docs/plan-uptimerobot-import.md). */
export function UptimeRobotImportPage({ pollMs }: { pollMs?: number }) {
  return (
    <ImportPage source="uptimerobot" title="Import from UptimeRobot" pollMs={pollMs}
      intro="HawkEye reads your UptimeRobot monitors, alert contacts, maintenance windows and status pages, shows what will move and asks about
        anything that doesn’t move exactly. Nothing is created until you press Import. Your uptime history stays in UptimeRobot."
      keyLabel="UptimeRobot read-only API key"
      keyHint="In UptimeRobot: Integrations & API → API → Read-only API key. HawkEye uses it once to read your account and doesn’t keep it."
      footer={<>Moving an API instead? <Link to="/monitors/import">Import from OpenAPI or Postman</Link>.</>} />
  )
}
