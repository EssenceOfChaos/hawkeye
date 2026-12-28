import type { SiteReport } from '../api'
import type { Tone } from './audit'

export interface SiteStep {
  title: string
  tone: Tone
  /** Said in place of a verdict when the step has none. */
  note?: string
}

/**
 * How far a request for the home page got. Empty when the failure doesn't say: a timeout can come while looking up the name, connecting or waiting for the
 * page, and an unclassified failure could be anything.
 */
export function siteSteps(r: SiteReport): SiteStep[] {
  if (r.reason === 'timeout' || r.reason === 'other') return []
  const skipped = { tone: 'none', note: 'Not reached' } as const
  const good = { tone: 'good' } as const
  const bad = { tone: 'bad' } as const
  const failedAt = { dns: 0, connect: 1, tls: 2 }[r.reason as string] ?? 3
  const step = (i: number) => (i < failedAt ? good : i === failedAt ? bad : skipped)
  let secure: Omit<SiteStep, 'title'> = step(2)
  if (failedAt === 3 && !r.url.startsWith('https:')) secure = r.https_error ? bad : { tone: 'none', note: 'Checked over plain http' }
  const page = r.reason === 'ok' ? good : r.reason === 'http_4xx' ? { tone: 'warn' as const } : step(3)
  return [{ title: 'Name found', ...step(0) }, { title: 'Connected', ...step(1) }, { title: 'Secure connection', ...secure }, { title: 'Page answered', ...page }]
}

/** Where a response time sits on a scale in thirds: fast (up to 0.8 s), moderate (up to 1.8 s) and slow, which ends at 5 s. From 0 to 1. */
export function speedPosition(ms: number): number {
  if (ms <= 800) return Math.max(0, ms) / 800 / 3
  if (ms <= 1800) return (1 + (ms - 800) / 1000) / 3
  return Math.min(1, (2 + (ms - 1800) / 3200) / 3)
}
