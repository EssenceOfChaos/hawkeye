import { describe, expect, it } from 'vitest'
import type { SiteReport } from '../api'
import { siteSteps, speedPosition } from './siteSteps'

const r = (reason: SiteReport['reason'], extra: Partial<SiteReport> = {}): SiteReport => ({ host: 'example.com', url: 'https://example.com/', checked_at: '', verdict: 'down', reason, ...extra })
const tones = (x: SiteReport) => siteSteps(x).map((s) => s.tone)

describe('siteSteps', () => {
  it('says how far the request got', () => {
    expect(siteSteps(r('ok')).map((s) => s.title)).toEqual(['Name found', 'Connected', 'Secure connection', 'Page answered'])
    expect(tones(r('ok'))).toEqual(['good', 'good', 'good', 'good'])
    expect(tones(r('http_4xx'))).toEqual(['good', 'good', 'good', 'warn'])
    expect(tones(r('http_5xx'))).toEqual(['good', 'good', 'good', 'bad'])
    expect(tones(r('redirect'))).toEqual(['good', 'good', 'good', 'bad'])
    expect(tones(r('tls'))).toEqual(['good', 'good', 'bad', 'none'])
    expect(tones(r('connect'))).toEqual(['good', 'bad', 'none', 'none'])
    expect(tones(r('dns'))).toEqual(['bad', 'none', 'none', 'none'])
  })
  it('claims no step it can’t know about', () => {
    // A timeout can come at any point, and an unclassified failure says nothing.
    expect(siteSteps(r('timeout'))).toEqual([])
    expect(siteSteps(r('other'))).toEqual([])
  })
  it('doesn’t call plain http secure', () => {
    expect(tones(r('ok', { url: 'http://example.com/', https_error: 'tls' }))).toEqual(['good', 'good', 'bad', 'good'])
    expect(tones(r('ok', { url: 'http://example.com/' }))).toEqual(['good', 'good', 'none', 'good'])
  })
})

describe('speedPosition', () => {
  it('puts a time in its third of the scale: fast to 0.8 s, moderate to 1.8 s, then slow', () => {
    expect(speedPosition(0)).toBe(0)
    expect(speedPosition(800)).toBeCloseTo(1 / 3)
    expect(speedPosition(1300)).toBeCloseTo(0.5)
    expect(speedPosition(1800)).toBeCloseTo(2 / 3)
    expect(speedPosition(60_000)).toBe(1)
  })
})
