// Helpers for heartbeats on a cron schedule (docs/plan-heartbeat-schedules.md). What an expression means is the server's job
// (POST /monitors/heartbeat-schedule/preview), so the monitor form doesn't parse cron. (The free explainer, tools/cron.ts, does, to explain as
// you type, and a test holds it to the server's answers.)

/** Common schedules, to fill the expression field. */
export const SCHEDULE_PRESETS: { label: string; expr: string }[] = [
  { label: 'Every hour', expr: '0 * * * *' },
  { label: 'Every day at 9:00', expr: '0 9 * * *' },
  { label: 'Weekdays at 9:00', expr: '0 9 * * 1-5' },
  { label: 'Every Monday at 9:00', expr: '0 9 * * 1' },
  { label: 'The 1st of each month at 9:00', expr: '0 9 1 * *' },
]

/** The browser's IANA time zone, or UTC when it can't be read. */
export function browserZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  } catch {
    return 'UTC'
  }
}

/** Every IANA time zone the browser knows, UTC first; a short fallback list where the browser can't list them. */
export function allZones(): string[] {
  let zones: string[] = []
  try {
    zones = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') ?? []
  } catch {
    zones = []
  }
  if (zones.length === 0) zones = ['America/New_York', 'America/Chicago', 'America/Denver', 'America/Los_Angeles', 'Europe/London', 'Europe/Berlin', 'Asia/Tokyo', 'Australia/Sydney']
  return ['UTC', ...zones.filter((z) => z !== 'UTC')]
}

/** A zone's place name for people: "America/New_York" → "New York". */
export function zoneName(tz: string | null | undefined): string {
  if (!tz || tz === 'UTC') return 'UTC'
  const last = tz.split('/').pop() ?? tz
  return last.replace(/_/g, ' ')
}

/** A run time as people in that zone read it: "Mon, Dec 7, 9:00 AM". */
export function formatInZone(iso: string, tz: string | null | undefined): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  try {
    return new Intl.DateTimeFormat('en-US', { timeZone: tz || 'UTC', weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }).format(d)
  } catch {
    return d.toUTCString()
  }
}
