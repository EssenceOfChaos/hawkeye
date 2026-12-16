/** A TTL as people read it: "45 s", "5 min", "1 h 30 min", "1 d". */
export function ttlText(s: number): string {
  if (s < 60) return `${s} s`
  const parts: string[] = []
  for (const [unit, size] of [['d', 86400], ['h', 3600], ['min', 60], ['s', 1]] as const) {
    if (s >= size && parts.length < 2) {
      parts.push(`${Math.floor(s / size)} ${unit}`)
      s %= size
    } else if (parts.length > 0) break
  }
  return parts.join(' ')
}
