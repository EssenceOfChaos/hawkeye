import { statusUptime } from '../format'

interface Day { date: string; uptime_percent: number | null; status: 'ok' | 'degraded' | 'down' | 'none' }

/**
 * Which edge a day's tooltip lines up with. Centered over a bar near either end of the row, the text would stick out past the page and make a phone
 * scroll sideways, so the first third open toward the right and the last third toward the left.
 */
function tipEdge(i: number, n: number): string {
  if (i < n / 3) return ' tip-start'
  if (i >= (2 * n) / 3) return ' tip-end'
  return ''
}

/** "2026-12-01" as "Dec 1" (90 days at most, so no year). The server's days are UTC, so they are written in UTC too, or some visitors would see the day before. */
const dayName = (date: string) => new Date(`${date}T12:00:00Z`).toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' })

/** One bar a day, oldest first, colored by that day's uptime: on public status pages and client pages. */
export function DailyBars({ days, historyDays }: { days: Day[]; historyDays: number }) {
  const known = days.filter((d) => d.uptime_percent !== null)
  const below = known.filter((d) => d.uptime_percent! < 100).length
  return (
    <>
      <div className="status-bars" role="img"
        aria-label={`Daily uptime for the last ${historyDays} days: ${known.length} days with data, ${below} day${below === 1 ? '' : 's'} below 100%`}>
        {days.map((d, i) => (
          <span key={d.date} className={`d-tooltip${tipEdge(i, days.length)}`} data-tip={`${dayName(d.date)}: ${d.uptime_percent === null ? 'no data' : `${statusUptime(d.uptime_percent)} uptime`}`}>
            <span className={d.status} />
          </span>
        ))}
      </div>
      <div className="scale" aria-hidden="true"><span>{historyDays} days ago</span><span>Today</span></div>
    </>
  )
}
