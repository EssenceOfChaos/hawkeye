import type { Cron } from '../tools/cron'
import { buildCron, MINUTE_STEPS, readSchedule, withMode, type Mode, type Schedule } from '../tools/cronBuilder'

const MODES: { mode: Mode; label: string }[] = [
  { mode: 'minutes', label: 'Minutes' },
  { mode: 'hourly', label: 'Hourly' },
  { mode: 'daily', label: 'Daily' },
  { mode: 'weekly', label: 'Weekly' },
  { mode: 'monthly', label: 'Monthly' },
]

const DAYS = [
  { value: 1, name: 'Monday' },
  { value: 2, name: 'Tuesday' },
  { value: 3, name: 'Wednesday' },
  { value: 4, name: 'Thursday' },
  { value: 5, name: 'Friday' },
  { value: 6, name: 'Saturday' },
  { value: 0, name: 'Sunday' },
]

const upTo = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => from + i)
const two = (n: number) => String(n).padStart(2, '0')

/**
 * Pick a schedule and get its cron expression (docs/plan-cron-builder.md). It holds no state: the choices are read from the expression, and changing one
 * writes a new expression. `cron` is null while the expression is invalid; then nothing is selected.
 */
export function CronBuilder({ cron, onChange }: { cron: Cron | null; onChange: (expr: string) => void }) {
  const schedule = cron ? readSchedule(cron) : null
  const set = (s: Schedule) => onChange(buildCron(s))
  return (
    <div className="cron-builder">
      <fieldset className="field">
        <legend>Runs</legend>
        <div className="filters">
          {MODES.map(({ mode, label }) => (
            <label key={mode} className={`chip${schedule?.mode === mode ? ' selected' : ''}`}>
              <input type="radio" name="cron-mode" checked={schedule?.mode === mode} onChange={() => set(withMode(schedule, mode))} />
              {label}
            </label>
          ))}
          {cron && !schedule && (
            // Only says that the expression was typed: it has no choices of its own, so it can't be picked.
            <label className="chip selected">
              <input type="radio" name="cron-mode" checked disabled readOnly />
              Custom
            </label>
          )}
        </div>
      </fieldset>

      <div className="cron-choices">
        {schedule?.mode === 'minutes' && (
          <Choice id="cron-step" label="Every" value={schedule.step} options={MINUTE_STEPS} text={(n) => (n === 1 ? '1 minute' : `${n} minutes`)}
            onChange={(step) => set({ ...schedule, step })} />
        )}
        {schedule?.mode === 'hourly' && (
          <Choice id="cron-minute" label="Minutes past the hour" value={schedule.minute} options={upTo(0, 59)} text={(n) => `:${two(n)}`}
            onChange={(minute) => set({ ...schedule, minute })} />
        )}
        {schedule?.mode === 'weekly' && (
          <fieldset className="field">
            <legend>On</legend>
            <div className="filters">
              {DAYS.map(({ value, name }) => {
                const on = schedule.days.includes(value)
                const days = on ? schedule.days.filter((d) => d !== value) : [...schedule.days, value].sort((a, b) => a - b)
                return (
                  <label key={value} className={`chip${on ? ' selected' : ''}`}>
                    {/* A weekly schedule needs a day, so the only one left can't be unticked. */}
                    <input type="checkbox" aria-label={name} checked={on} disabled={days.length === 0} onChange={() => set({ ...schedule, days })} />
                    {name.slice(0, 3)}
                  </label>
                )
              })}
            </div>
          </fieldset>
        )}
        {schedule?.mode === 'monthly' && (
          <Choice id="cron-day" label="Day of the month" value={schedule.day} options={upTo(1, 31)} text={String}
            onChange={(day) => set({ ...schedule, day })} />
        )}
        {schedule && 'hour' in schedule && (
          <div className="field">
            <label htmlFor="cron-time">Time</label>
            <input id="cron-time" type="time" value={`${two(schedule.hour)}:${two(schedule.minute)}`}
              onChange={(e) => {
                // Empty while a part of the time is cleared: keep the last whole time.
                const time = /^(\d\d):(\d\d)$/.exec(e.target.value)
                if (time) set({ ...schedule, hour: Number(time[1]), minute: Number(time[2]) })
              }} />
          </div>
        )}
      </div>
    </div>
  )
}

function Choice({ id, label, value, options, text, onChange }: {
  id: string
  label: string
  value: number
  options: readonly number[]
  text: (n: number) => string
  onChange: (n: number) => void
}) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <select id={id} value={value} onChange={(e) => onChange(Number(e.target.value))}>
        {options.map((n) => <option key={n} value={n}>{text(n)}</option>)}
      </select>
    </div>
  )
}
