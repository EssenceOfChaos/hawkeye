import { useEffect, useMemo, useState } from 'react'
import { api, ApiError, type SchedulePreview } from '../api'
import { allZones, formatInZone, SCHEDULE_PRESETS, zoneName } from '../heartbeatSchedule'
import { DurationField } from './Heartbeat'

export type TimingMode = 'every' | 'schedule'

type Props = {
  mode: TimingMode
  onMode: (m: TimingMode) => void
  period: number
  onPeriod: (seconds: number) => void
  schedule: string
  onSchedule: (expr: string) => void
  timezone: string
  onTimezone: (tz: string) => void
  errors: Record<string, string | undefined>
}

/**
 * When a heartbeat expects its pings: every so often, or on a cron schedule in a time zone (docs/plan-heartbeat-schedules.md). A schedule's next runs
 * come from the server as it is typed, so the form shows exactly what saving will mean.
 */
export function HeartbeatTiming({ mode, onMode, period, onPeriod, schedule, onSchedule, timezone, onTimezone, errors }: Props) {
  const zones = useMemo(() => allZones(), [])
  // The last answer, with the schedule and time zone it was for: shown only while they are still what's typed.
  const [answer, setAnswer] = useState<{ key: string; preview?: SchedulePreview; error?: string }>({ key: '' })
  const key = `${schedule.trim()}|${timezone}`
  const wanted = mode === 'schedule' && schedule.trim() !== ''

  useEffect(() => {
    if (!wanted) return
    let live = true
    const t = setTimeout(() => {
      api<SchedulePreview>('POST', '/monitors/heartbeat-schedule/preview', { schedule, timezone })
        .then((p) => { if (live) setAnswer({ key, preview: p }) })
        .catch((e) => {
          if (live) setAnswer({ key, error: e instanceof ApiError ? (e.fields.schedule ?? e.fields.timezone ?? e.message) : undefined })
        })
    }, 350)
    return () => { live = false; clearTimeout(t) }
  }, [wanted, key, schedule, timezone])

  const current = wanted && answer.key === key ? answer : { key }
  const preview = current.preview ?? null
  const scheduleError = errors.schedule ?? current.error
  return (
    <>
      <fieldset className="field heartbeat-timing">
        <legend>The job runs</legend>
        <div className="filters" role="radiogroup" aria-label="The job runs">
          {(['every', 'schedule'] as const).map((m) => (
            <label key={m} className={`chip${mode === m ? ' selected' : ''}`}>
              <input type="radio" name="heartbeat-timing" value={m} checked={mode === m} onChange={() => onMode(m)} />
              {m === 'every' ? 'Every so often' : 'On a schedule'}
            </label>
          ))}
        </div>
      </fieldset>
      {mode === 'every' ? (
        <DurationField id="period" label="Expect a ping every" seconds={period} onChange={onPeriod} error={errors.check_interval_seconds}
          hint="How often the job runs: 1 day for a nightly job, 1 hour for an hourly one (1 minute to 30 days)." />
      ) : (
        <>
          <div className="field">
            <label htmlFor="schedule">Cron schedule</label>
            <input id="schedule" required maxLength={100} spellCheck={false} autoCapitalize="off" autoComplete="off" className="mono" value={schedule}
              placeholder="0 9 * * 1-5" aria-invalid={scheduleError ? true : undefined} aria-describedby="schedule-hint"
              onChange={(e) => onSchedule(e.target.value)} />
            <div className="schedule-presets" aria-label="Common schedules">
              {SCHEDULE_PRESETS.map((p) => (
                <button key={p.expr} type="button" className="linklike" onClick={() => onSchedule(p.expr)}>{p.label}</button>
              ))}
            </div>
            {scheduleError && <small className="error">{scheduleError}</small>}
            <small id="schedule-hint" className="hint">
              The same five fields as your crontab or Kubernetes CronJob: minute, hour, day of month, month, day of week. <code>@daily</code> and{' '}
              <code>@hourly</code> work too.
            </small>
          </div>
          <div className="field">
            <label htmlFor="schedule-tz">Time zone</label>
            <select id="schedule-tz" value={timezone} aria-invalid={errors.timezone ? true : undefined} onChange={(e) => onTimezone(e.target.value)}>
              {!zones.includes(timezone) && <option value={timezone}>{timezone}</option>}
              {zones.map((z) => <option key={z} value={z}>{z.replace(/_/g, ' ')}</option>)}
            </select>
            {errors.timezone && <small className="error">{errors.timezone}</small>}
            <small className="hint">The time zone the job’s scheduler uses. Daylight saving is followed.</small>
          </div>
          {preview && !scheduleError && (
            <div className="schedule-preview" aria-live="polite">
              <span className="hint">Next runs ({zoneName(preview.timezone)} time):</span>
              <ul>
                {preview.next_runs.map((r) => <li key={r}>{formatInZone(r, preview.timezone)}</li>)}
              </ul>
            </div>
          )}
        </>
      )}
    </>
  )
}
