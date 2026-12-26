import type { ImportPreview } from '../../imports'
import { NotifyMe } from '../NotifyMe'

/** Says that browser checks can't move yet, and offers to tell the person when HawkEye has them. Nothing without browser checks in the preview. */
export function BrowserChecksNote({ preview, serviceName }: { preview: ImportPreview; serviceName: string }) {
  const n = preview.items.filter((i) => i.changes.some((c) => c.reason === 'monitor_type_browser')).length
  if (n === 0) return null
  return (
    <section className="card import-browser" aria-labelledby="import-browser-h">
      <h2 id="import-browser-h">{n} browser {n === 1 ? 'check' : 'checks'} can’t move yet.</h2>
      <p>HawkEye doesn’t have browser checks today. Keep {n === 1 ? 'it' : 'these'} in {serviceName} for now.</p>
      <NotifyMe feature="browser_checks" title="browser checks" label="Tell me when they launch" />
    </section>
  )
}
