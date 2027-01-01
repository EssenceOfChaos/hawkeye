import type { Usage } from '../api'

/** The account's checks a minute, on a plan that limits them. */
export function CheckRateLine({ usage: { checks_per_minute: used = 0, checks_per_minute_limit: limit } }: { usage: Usage }) {
  if (!limit) return null
  return (
    <p>
      <strong>{used.toLocaleString('en-US')}</strong> of <strong>{limit.toLocaleString('en-US')}</strong> checks a minute, counting each location
    </p>
  )
}
