import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { trackEvent } from '../../analytics'
import { CronBuilder } from '../../components/CronBuilder'
import { ToolShell } from '../../components/ToolShell'
import { allZones, browserZone, formatInZone, zoneName } from '../../heartbeatSchedule'
import { explain, FIELDS, fieldText, firstRunWithin, MAX_LENGTH, nextRuns, parseCron } from '../../tools/cron'
import { useToolUse } from '../../tools/useToolTracking'

const DEFAULT = '0 9 * * 1-5'

const EXAMPLES: { label: string; expr: string }[] = [
  { label: 'Every 5 minutes', expr: '*/5 * * * *' },
  { label: 'Every hour', expr: '0 * * * *' },
  { label: 'Every day at 2:30 AM', expr: '30 2 * * *' },
  { label: 'Weekdays at 9:00 AM', expr: '0 9 * * 1-5' },
  { label: 'Every Sunday at midnight', expr: '0 0 * * 0' },
  { label: 'The 1st of each month', expr: '0 0 1 * *' },
  { label: 'Every 15 minutes, 9 to 5', expr: '*/15 9-17 * * 1-5' },
]

/** The current time, once the page is in a browser (never while prerendering, so no stale run times are written into the HTML). */
function useNow(): number | null {
  const [now, setNow] = useState<number | null>(null)
  useEffect(() => {
    const tick = () => setNow(Date.now())
    const first = setTimeout(tick, 0)
    const id = setInterval(tick, 30_000)
    return () => {
      clearTimeout(first)
      clearInterval(id)
    }
  }, [])
  return now
}

export function CronExplainerPage() {
  const used = useToolUse('cron-expression-explainer')
  const [params, setParams] = useSearchParams()
  const [expr, setExpr] = useState(() => (params.get('cron') ?? DEFAULT).slice(0, MAX_LENGTH * 2))
  const [zone, setZone] = useState(() => browserZone())
  const zones = useMemo(() => allZones(), [])
  const now = useNow()
  const reported = useRef(false)

  const parsed = useMemo(() => parseCron(expr), [expr])
  const runs = useMemo(() => {
    if (!parsed.ok || now === null) return null
    return firstRunWithin(parsed.cron, now, zone) === null ? [] : nextRuns(parsed.cron, now, zone, 5)
  }, [parsed, now, zone])
  const error = !parsed.ok ? parsed.error : runs && runs.length === 0 ? 'This never runs in the next year. Check the day and month: February 30th, for example, doesn’t exist.' : null
  const explanation = parsed.ok && !error ? explain(parsed.cron) : null

  function change(next: string) {
    used()
    setExpr(next)
    setParams(next.trim() && next.trim() !== DEFAULT ? { cron: next.trim() } : {}, { replace: true })
    if (!reported.current && parseCron(next).ok) {
      reported.current = true
      trackEvent('tool_result', { tool: 'cron-expression-explainer', status: 'valid' }) // never the expression
    }
  }

  return (
    <ToolShell
      tool="cron-expression-explainer"
      title="Cron Expression Generator and Explainer"
      intro="Pick a schedule to build its cron expression, or paste one to see what it means in plain English and when it runs next."
      cta={{
        heading: 'Know when a cron job doesn’t run',
        text: 'Paste the same expression into a HawkEye heartbeat monitor. Your job pings us when it runs, and we alert you when a run is missed or late, on every plan.',
      }}
    >
      <section className="card" aria-labelledby="cron-form-h">
        <h2 id="cron-form-h">Cron expression builder</h2>
        <CronBuilder cron={parsed.ok ? parsed.cron : null} onChange={change} />
        <div className="field">
          <label htmlFor="cron-expr">Cron expression</label>
          <div className="cron-expr-row">
            <input
              id="cron-expr"
              className="mono cron-input"
              value={expr}
              maxLength={MAX_LENGTH * 2}
              spellCheck={false}
              autoCapitalize="off"
              autoComplete="off"
              placeholder={DEFAULT}
              aria-invalid={error ? true : undefined}
              aria-describedby={error ? 'cron-error cron-hint' : 'cron-hint'}
              onChange={(e) => change(e.target.value)}
            />
            <CopyExpression text={expr.trim()} disabled={error !== null} />
          </div>
          <div className="schedule-presets" aria-label="Examples">
            {EXAMPLES.map((p) => (
              <button key={p.expr} type="button" className="linklike" onClick={() => change(p.expr)}>{p.label}</button>
            ))}
          </div>
          <small id="cron-hint" className="hint">
            Five fields: minute, hour, day of month, month and day of week. <code>@daily</code>, <code>@hourly</code> and the other shortcuts work too.
          </small>
        </div>
        <div className="field">
          <label htmlFor="cron-tz">Time zone</label>
          <select id="cron-tz" value={zone} onChange={(e) => setZone(e.target.value)}>
            {!zones.includes(zone) && <option value={zone}>{zone}</option>}
            {zones.map((z) => <option key={z} value={z}>{z.replace(/_/g, ' ')}</option>)}
          </select>
          <small className="hint">The time zone the job’s scheduler uses. Many servers run in UTC.</small>
        </div>

        <div aria-live="polite" className="cron-answer">
          {error && <p id="cron-error" className="error" role="alert">{error}</p>}
          {explanation && parsed.ok && (
            <>
              <p className="cron-sentence">{explanation.sentence}{parsed.cron.shortcut && <span className="hint"> ({parsed.cron.shortcut} is <span className="mono">{fieldsOf(parsed.cron)}</span>)</span>}</p>
              {explanation.notes.map((n) => <p key={n} className="tool-warn">{n}</p>)}
            </>
          )}
        </div>

        {explanation && parsed.ok && (
          <>
            <div className="table-wrap">
              <table className="tool-table cron-fields">
                <caption className="sr-only">Each field of the expression</caption>
                <thead>
                  <tr><th scope="col">Field</th><th scope="col">Written</th><th scope="col">Means</th></tr>
                </thead>
                <tbody>
                  {FIELDS.map((f) => (
                    <tr key={f.key}>
                      <th scope="row">{f.label}</th>
                      <td className="mono">{parsed.cron.fields[f.key].text}</td>
                      <td>{fieldText(f.key, parsed.cron.fields[f.key])}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {runs && runs.length > 0 && (
              <div className="schedule-preview">
                <h3>Next runs ({zoneName(zone)} time)</h3>
                <ul>{runs.map((r) => <li key={r}>{formatInZone(new Date(r).toISOString(), zone)}</li>)}</ul>
              </div>
            )}
          </>
        )}
      </section>

      <section aria-labelledby="cron-help-h">
        <h2 id="cron-help-h">How to read a cron expression</h2>
        <p>
          A cron expression is five fields separated by spaces: <strong>minute</strong> (0–59), <strong>hour</strong> (0–23), <strong>day of
          month</strong> (1–31), <strong>month</strong> (1–12 or JAN–DEC) and <strong>day of week</strong> (0–6 or SUN–SAT, where 0 is Sunday). The job
          runs whenever all of them match.
        </p>
        <div className="table-wrap">
          <table className="tool-table">
            <caption className="sr-only">Cron syntax</caption>
            <thead>
              <tr><th scope="col">Write</th><th scope="col">Means</th><th scope="col">Example</th></tr>
            </thead>
            <tbody>
              <tr><th scope="row" className="mono">*</th><td>every value</td><td><span className="mono">* * * * *</span>: every minute</td></tr>
              <tr><th scope="row" className="mono">,</th><td>a list</td><td><span className="mono">0 9,17 * * *</span>: 9:00 AM and 5:00 PM</td></tr>
              <tr><th scope="row" className="mono">-</th><td>a range</td><td><span className="mono">0 9 * * 1-5</span>: weekdays</td></tr>
              <tr><th scope="row" className="mono">/</th><td>a step</td><td><span className="mono">*/15 * * * *</span>: every 15 minutes</td></tr>
              <tr><th scope="row" className="mono">@daily</th><td>a shortcut</td><td>also <span className="mono">@hourly</span>, <span className="mono">@weekly</span>, <span className="mono">@monthly</span>, <span className="mono">@yearly</span></td></tr>
            </tbody>
          </table>
        </div>
        <details className="explain">
          <summary>Why does my job run on more days than I expected?</summary>
          <p>
            When both the day of month and the day of week are set (<span className="mono">0 12 13 * 5</span>), cron runs on days matching either one: every
            13th and every Friday, not only Friday the 13th. Leave one of them as <span className="mono">*</span> to use just the other.
          </p>
        </details>
        <details className="explain">
          <summary>What happens when the clocks change?</summary>
          <p>
            Cron programs differ here. This explainer, like HawkEye’s heartbeat monitors, skips a run in the hour that clocks jump over
            (2:30 AM in most of the US, in March); some crontabs run it just after the change instead. When clocks go back, a job at a fixed hour runs once,
            at the first of the two times, and a job that runs every hour runs in both. Choose your time zone above to see it in the next runs.
          </p>
        </details>
        <details className="explain">
          <summary>Which cron does this follow?</summary>
          <p>
            Standard five-field cron, as Kubernetes CronJobs and most Linux crontabs read it, and as HawkEye’s heartbeat monitors do. Quartz and Spring
            add a seconds field and <span className="mono">L</span>, <span className="mono">W</span> and <span className="mono">#</span>, which aren’t part
            of it, and some crontabs accept 7 for Sunday where this takes 0. Your expression stays in your browser: nothing is sent to us.
          </p>
        </details>
        <p>
          Watching scheduled jobs? See <Link to="/cron-job-monitoring">cron job monitoring</Link> and the{' '}
          <Link to="/docs/cron-job-monitoring">setup guide</Link>.
        </p>
      </section>
    </ToolShell>
  )
}

/** Copies the expression, and says so until it changes or two seconds pass. */
function CopyExpression({ text, disabled }: { text: string; disabled: boolean }) {
  const [copiedText, setCopiedText] = useState<string | null>(null)
  useEffect(() => {
    if (copiedText === null) return
    const t = setTimeout(() => setCopiedText(null), 2000)
    return () => clearTimeout(t)
  }, [copiedText])
  const copied = copiedText === text
  // The clipboard is missing on plain http and in some embedded browsers: then the button does nothing, and the expression can still be selected.
  const copy = () => void navigator.clipboard?.writeText(text).then(() => setCopiedText(text), () => undefined)
  return (
    <>
      <button type="button" disabled={disabled} onClick={copy} aria-label={copied ? 'Copied' : 'Copy expression'}>{copied ? 'Copied' : 'Copy'}</button>
      <span className="sr-only" aria-live="polite">{copied ? 'Copied to the clipboard' : ''}</span>
    </>
  )
}

function fieldsOf(c: { fields: Record<string, { text: string }> }): string {
  return FIELDS.map((f) => c.fields[f.key].text).join(' ')
}
