/** What checking a monitor more or less often changes, matching the server (internal/monitors DefaultTimeout, internal/results recheckDelay). */

/** How long a check waits for an answer unless somebody chose otherwise: 10 seconds, or half the interval when that is shorter. */
export const defaultTimeout = (interval: number) => Math.max(1, Math.min(10, Math.floor(interval / 2)))

/**
 * The timeout to send when a monitor's interval changes, or undefined to leave it. The server refuses one over half the interval, and the form has
 * no field for it, so it is lowered to fit, and the usual 10 seconds come back when a monitor that had them shortened slows down again.
 */
export function timeoutFor(was: { timeout: number; interval: number }, interval: number): number | undefined {
  const most = Math.floor(interval / 2)
  if (was.timeout > most) return most
  const usual = defaultTimeout(interval)
  return was.timeout === defaultTimeout(was.interval) && was.timeout < usual ? usual : undefined
}

/** How many checks a minute a monitor makes: a check counts once from each place it runs. */
export const checksAMinute = (interval: number, places: number) => (60 / interval) * places

/** How long after a failed check it is tried again: 15 seconds, sooner for a monitor checked faster than every 45 seconds. */
export const recheckSeconds = (interval = 60) => Math.max(5, Math.min(15, Math.floor(interval / 3)))
