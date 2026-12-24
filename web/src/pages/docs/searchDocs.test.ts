import { describe, expect, it } from 'vitest'
import { DOCS } from './docs'
import { docSections, markTerms, searchDocs } from './searchDocs'

const top = (q: string) => searchDocs(q).results[0]?.to

describe('docSections', () => {
  it('has an entry for the start of every article and for every heading with an id, each with its text', () => {
    const all = docSections()
    for (const d of DOCS) expect(all.find((s) => s.to === d.path), d.path).toMatchObject({ article: d.title, heading: null })
    expect(all.find((s) => s.to === '/docs/getting-started#two-factor')).toMatchObject({ article: 'Getting started', heading: 'Two-factor sign-in' })
    expect(new Set(all.map((s) => s.to)).size).toBe(all.length)
    expect(all.length).toBeGreaterThan(90)
    for (const s of all) expect(s.text, s.to).not.toBe('')
  })

  it('keeps words apart across paragraphs and whole across inline tags, code included', () => {
    const share = docSections().find((s) => s.to === '/docs/getting-started#share')!
    expect(share.text).toContain('Uptime badges put a live uptime figure on a website')
    const ping = docSections().filter((s) => s.to.startsWith('/docs/cron-job-monitoring'))
    expect(ping.some((s) => s.text.includes('/usr/local/bin/backup.sh; curl'))).toBe(true)
  })
})

describe('searchDocs', () => {
  it.each([
    ['badge', '/docs/getting-started#share'],
    ['two-factor', '/docs/getting-started#two-factor'],
    ['2fa', '/docs/getting-started#two-factor'],
    ['ssl', '/docs/getting-started#certificates'],
    ['quiet hours', '/docs/alerts#timing'],
    ['maintenance window', '/docs/alerts#maintenance'],
    ['Maintenance windows', '/docs/alerts#maintenance'],
    ['ntfy', '/docs/alerts#ntfy'],
    ['github actions', '/docs/deploys#github'],
    ['dns monitoring', '/docs/dns-monitoring'],
    ['graphql', '/docs/graphql-monitoring'],
    ['codex', '/docs/codex'],
    ['oban', '/docs/cron-job-monitoring#elixir'],
    ['webhook signature php', '/docs/webhooks#verify'],
    ['verify webhook ruby', '/docs/webhooks#verify'],
    ['n8n', '/docs/n8n'],
    ['n8n webhook signature', '/docs/n8n#verify'],
  ])('puts the right section first for “%s”', (q, to) => expect(top(q)).toBe(to))

  it('finds a word from its first letters, but not from its middle', () => {
    expect(top('mainten')).toBe('/docs/alerts#maintenance')
    expect(searchDocs('aintenance').results).toEqual([])
  })

  it('understands a question, ignoring the small words', () => {
    expect(searchDocs('how do I get alerts in slack?').results.map((r) => r.to)).toContain('/docs/alerts#channels')
  })

  it('finds nothing for nothing, or for characters that would break a pattern', () => {
    for (const q of ['', '   ', '((', '[a-', '\\', 'zzzzqq']) expect(searchDocs(q).results, q).toEqual([])
  })

  it('returns at most eight, each with a short snippet around the match', () => {
    const { results } = searchDocs('monitor')
    expect(results).toHaveLength(8)
    for (const r of results) expect(r.snippet.length).toBeLessThanOrEqual(150)
    expect(searchDocs('badge').results[0].snippet).toMatch(/badge/i)
  })
})

describe('markTerms', () => {
  it('splits text into matched and unmatched parts without losing any', () => {
    const parts = markTerms('Uptime badges and a badge', searchDocs('badge').terms)
    expect(parts.map((p) => p.text).join('')).toBe('Uptime badges and a badge')
    expect(parts.filter((p) => p.match).map((p) => p.text)).toEqual(['badge', 'badge'])
  })
})
