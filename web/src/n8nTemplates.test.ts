import { describe, expect, it } from 'vitest'
import guide from './pages/docs/docsArticles.tsx?raw'
import { N8N_VERIFY } from './pages/docs/docsArticles'

// The n8n workflows served at /n8n/*.json and offered on /docs/n8n: they must import into n8n, check signatures exactly as the guide shows, and
// carry no credentials or secrets of anyone's.
const raw = import.meta.glob<string>('../public/n8n/*', { eager: true, query: '?raw', import: 'default' })
const text = (f: string) => raw[`../public/n8n/${f}`]
const files = Object.keys(raw).map((p) => p.replace('../public/n8n/', '')).sort()
type TemplateNode = { name: string; type: string; typeVersion: number; position: [number, number]; parameters: Record<string, unknown>; credentials?: unknown; webhookId?: string }
type Workflow = { name: string; nodes: TemplateNode[]; connections: Record<string, { main: { node: string }[][] }>; settings: { executionOrder: string } }
const load = (f: string) => JSON.parse(text(f)) as Workflow

describe('n8n workflow templates', () => {
  it('are the four the n8n guide links, and the guide links each one', () => {
    expect(files).toEqual(['hawkeye-alerts-starter.json', 'hawkeye-daily-incident-digest.json', 'hawkeye-new-client-monitor.json', 'hawkeye-outage-linear-slack.json'])
    for (const f of files) expect(guide, f).toContain(`href="/n8n/${f}" download`)
  })

  it.each(files)('%s has sound connections and unique node names', (f) => {
    const wf = load(f)
    expect(wf.name).toMatch(/HawkEye/)
    expect(wf.settings.executionOrder).toBe('v1')
    const names = wf.nodes.map((n) => n.name)
    expect(new Set(names).size).toBe(names.length)
    for (const [from, c] of Object.entries(wf.connections)) {
      expect(names, from).toContain(from)
      for (const out of c.main) for (const to of out) expect(names, `${from} → ${to.node}`).toContain(to.node)
    }
  })

  it.each(files)('%s carries no credentials, keys or secrets', (f) => {
    for (const n of load(f).nodes) expect(n.credentials, n.name).toBeUndefined()
    expect(text(f)).not.toMatch(/hk_[A-Za-z0-9]/)
    // The only signing secret in a template is the placeholder people replace with their own.
    for (const secret of text(f).match(/whsec_\w+/g) ?? []) expect(secret).toBe('whsec_paste_your_signing_secret_here')
  })

  it.each(files)('%s calls only HawkEye’s API, with a Bearer Auth credential to choose', (f) => {
    for (const n of load(f).nodes.filter((n) => n.type === 'n8n-nodes-base.httpRequest')) {
      expect(n.parameters.url, n.name).toMatch(/^https:\/\/hawkeye\.observer\/api\/v1\//)
      expect(n.parameters).toMatchObject({ authentication: 'genericCredentialType', genericAuthType: 'httpBearerAuth' })
    }
  })

  // n8n's template library (https://docs.n8n.io/contribute/create-templates/sticky-note-guidelines) rejects a template without these notes.
  it.each(files)('%s has the notes n8n’s template library asks for', (f) => {
    const nodes = load(f).nodes
    const notes = nodes.filter((n) => n.type === 'n8n-nodes-base.stickyNote')
    const work = nodes.filter((n) => n.type !== 'n8n-nodes-base.stickyNote')
    const box = (n: TemplateNode) => {
      const p = n.parameters as { width: number; height: number }
      return { left: n.position[0], top: n.position[1], right: n.position[0] + p.width, bottom: n.position[1] + p.height }
    }
    const words = (n: TemplateNode) => String(n.parameters.content).split(/\s+/).filter(Boolean).length

    // One yellow overview note, in the top-left corner, 100 to 300 words, with the headings the guidelines name.
    const yellow = notes.filter((n) => (n.parameters.color ?? 1) === 1)
    expect(yellow).toHaveLength(1)
    const [overview] = yellow
    for (const n of nodes) {
      expect(overview.position[0], n.name).toBeLessThanOrEqual(n.position[0])
      expect(overview.position[1], n.name).toBeLessThanOrEqual(n.position[1])
    }
    expect(words(overview)).toBeGreaterThanOrEqual(100)
    expect(words(overview)).toBeLessThanOrEqual(300)
    expect(String(overview.parameters.content)).toMatch(/^### How it works$[\s\S]*^### Setup$/m)

    // White section notes (color 7), under 50 words with a heading, that don't overlap and together cover every node once.
    const sections = notes.filter((n) => n !== overview)
    for (const s of sections) {
      expect(s.parameters.color, s.name).toBe(7)
      expect(String(s.parameters.content), s.name).toMatch(/^## \S/)
      expect(words(s), s.name).toBeLessThan(50)
    }
    for (const n of work) {
      const inside = sections.filter((s) => {
        const b = box(s)
        return n.position[0] >= b.left && n.position[0] + 100 <= b.right && n.position[1] >= b.top && n.position[1] + 100 <= b.bottom
      })
      expect(inside.map((s) => s.name), n.name).toHaveLength(1)
    }
    for (const a of notes) for (const b of notes) {
      if (a === b) continue
      const [p, q] = [box(a), box(b)]
      expect(p.right <= q.left || q.right <= p.left || p.bottom <= q.top || q.bottom <= p.top, `${a.name} overlaps ${b.name}`).toBe(true)
    }
  })

  it('receives alerts as the guide says: raw body, answered at once, checked with the guide’s code, repeats skipped', () => {
    const alertTemplates = files.map(load).filter((wf) => wf.nodes.some((n) => n.type === 'n8n-nodes-base.webhook'))
    expect(alertTemplates).toHaveLength(2)
    for (const wf of alertTemplates) {
      const hook = wf.nodes.find((n) => n.type === 'n8n-nodes-base.webhook')!
      expect(hook.parameters).toMatchObject({ httpMethod: 'POST', options: { rawBody: true } })
      expect(hook.parameters.responseMode ?? 'onReceived').toBe('onReceived')
      expect(hook.webhookId).toBeTruthy()
      const verify = wf.nodes.find((n) => n.name === 'Verify HawkEye')!
      expect(verify.parameters.jsCode).toBe(N8N_VERIFY)
      expect(wf.connections[hook.name].main[0].map((t) => t.node)).toEqual(['Verify HawkEye'])
      const dedupe = wf.nodes.find((n) => n.type === 'n8n-nodes-base.removeDuplicates')!
      expect(wf.connections['Verify HawkEye'].main[0].map((t) => t.node)).toEqual([dedupe.name])
      expect(dedupe.parameters.dedupeValue).toBe(`={{ $('${hook.name}').first().json.headers['x-hawkeye-delivery'] ?? $execution.id }}`)
    }
  })
})
