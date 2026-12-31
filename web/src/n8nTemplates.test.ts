import { describe, expect, it } from 'vitest'
import guide from './pages/docs/docsArticles.tsx?raw'
import { N8N_CHECK } from './pages/docs/docsArticles'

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
    // The signing secret belongs in an n8n credential, which stays out of the file.
    expect(text(f)).not.toMatch(/whsec_/)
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
    expect(String(overview.parameters.content)).toMatch(/^### How it works$[\s\S]*^### Setup( steps)?$/m)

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

  it('receives alerts as the guide says: raw body, answered at once, signature checked by the Crypto node, repeats skipped', () => {
    const alertTemplates = files.map(load).filter((wf) => wf.nodes.some((n) => n.type === 'n8n-nodes-base.webhook'))
    expect(alertTemplates).toHaveLength(2)
    for (const wf of alertTemplates) {
      const hook = wf.nodes.find((n) => n.type === 'n8n-nodes-base.webhook')!
      const node = (name: string) => wf.nodes.find((n) => n.name === name)!
      const next = (n: TemplateNode, out = 0) => {
        const to = wf.connections[n.name].main[out]
        expect(to, `${n.name} output ${out}`).toHaveLength(1)
        return node(to[0].node)
      }
      // The guide calls its Webhook node "Webhook"; each workflow has its own name for it.
      const own = (expression: string) => '=' + expression.replaceAll("$('Webhook')", `$('${hook.name}')`)
      expect(hook.parameters).toMatchObject({ httpMethod: 'POST', options: { rawBody: true } })
      expect(hook.parameters.responseMode ?? 'onReceived').toBe('onReceived')
      expect(hook.webhookId).toBeTruthy()

      const read = next(hook)
      expect(read).toMatchObject({ type: 'n8n-nodes-base.extractFromFile', parameters: { operation: 'text', binaryPropertyName: 'data', destinationKey: 'rawBody' } })
      const sign = next(read)
      expect(sign).toMatchObject({
        type: 'n8n-nodes-base.crypto', typeVersion: 2,
        parameters: { action: 'hmac', type: 'SHA256', encoding: 'hex', dataPropertyName: 'expectedSignature', value: own(N8N_CHECK.signed) },
      })
      const check = next(sign)
      expect(check).toMatchObject({
        type: 'n8n-nodes-base.if',
        parameters: { conditions: { combinator: 'and', conditions: [
          { leftValue: own(N8N_CHECK.recent), operator: { type: 'boolean', operation: 'true' } },
          { leftValue: own(N8N_CHECK.signature), rightValue: own(N8N_CHECK.expected), operator: { type: 'string', operation: 'equals' } },
        ] } },
      })
      expect(next(check, 1).type).toBe('n8n-nodes-base.stopAndError')
      const keep = next(check, 0)
      expect(keep).toMatchObject({ type: 'n8n-nodes-base.set', parameters: { mode: 'raw', jsonOutput: own(N8N_CHECK.body) } })
      const dedupe = next(keep)
      expect(dedupe).toMatchObject({ type: 'n8n-nodes-base.removeDuplicates', parameters: { dedupeValue: own(N8N_CHECK.delivery) } })
    }
  })

  it('needs no code for the signature check, in the workflows or the guide', () => {
    for (const f of ['hawkeye-alerts-starter.json', 'hawkeye-outage-linear-slack.json']) {
      expect(load(f).nodes.map((n) => n.type), f).not.toContain('n8n-nodes-base.code')
      expect(text(f), f).not.toMatch(/NODE_FUNCTION_ALLOW_BUILTIN|code node/i)
    }
    const n8n = guide.slice(guide.indexOf('export function N8nDocs'))
    expect(n8n).not.toMatch(/NODE_FUNCTION_ALLOW_BUILTIN|<strong>Code<\/strong>|Code node/)
  })
})
