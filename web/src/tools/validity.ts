/** The share of a certificate's life that had passed when it was checked, from 0 (just issued, or not valid yet) to 1 (used up). */
export function validityUsed(from: string, until: string, at: string): number {
  const [start, end, now] = [from, until, at].map((d) => Date.parse(d))
  const used = (now - start) / (end - start)
  return end > start && Number.isFinite(used) ? Math.min(1, Math.max(0, used)) : 1
}
