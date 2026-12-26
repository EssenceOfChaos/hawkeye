import { Link } from 'react-router'
import { ImportPage } from './ImportPage'

/** "Import from Checkly" (docs/plan-checkly-import.md). */
export function ChecklyImportPage({ pollMs }: { pollMs?: number }) {
  return (
    <ImportPage source="checkly" title="Import from Checkly" pollMs={pollMs}
      intro="HawkEye reads your Checkly checks, alert channels and maintenance windows, shows what will move and asks about anything that doesn’t
        move exactly. Nothing is created until you press Import, and nothing changes in Checkly. Your check history stays there."
      keyLabel="Checkly API key"
      keyHint="In Checkly: Account settings → API keys. On a paid plan, make a service key with the Read Only role. HawkEye uses it once, only to read, and doesn’t keep it. Delete it in Checkly when you’re done."
      footer={<>Moving from UptimeRobot instead? <Link to="/monitors/import/uptimerobot">Import your account</Link>.</>} />
  )
}
