const MINUTE = 60_000

/** How long until something happens, for a list of coming times: "in 5m", "in 14h 5m", "in 1 day 3h", "in 3 days". To the nearest minute. */
export function untilText(ms: number): string {
  const minutes = Math.round(ms / MINUTE)
  if (minutes < 1) return 'in under a minute'
  const days = Math.floor(minutes / 1440)
  const hours = Math.floor((minutes % 1440) / 60)
  if (days >= 2) return `in ${days} days`
  if (days === 1) return hours > 0 ? `in 1 day ${hours}h` : 'in 1 day'
  return `in ${[hours && `${hours}h`, minutes % 60 && `${minutes % 60}m`].filter(Boolean).join(' ')}`
}
