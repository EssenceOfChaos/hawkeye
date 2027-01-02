import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import AdminPage from './AdminPage'
import llms from '../../public/llms.txt?raw'
import robots from '../../public/robots.txt?raw'
import navigation from '../navigation.ts?raw'
import seo from '../seo.ts?raw'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const tally = (helpful: number, not_helpful: number) => ({ helpful, not_helpful })

const shadow = {
  since: '2026-11-20T10:00:00Z', days: 14.5, baselines: { ready: 280, learning: 20 }, monitors: 280, opened: 31, open: 2,
  lasted_half_hour: 9, with_outage: 4, new_normal: 1, under_two_a_month: 0.964, top: [{ org: 'beef0001', kind: 'http', count: 7 }],
}

const imports = {
  last_30_days: { previewed: 5, applied: 3, reasons: [{ source: 'uptimerobot', reason: 'ping', imports: 2, items: 4, moved: 1, left: 3, runs: 0 }] },
  last_90_days: { previewed: 9, applied: 6, reasons: [
    { source: 'uptimerobot', reason: 'ping', imports: 4, items: 7, moved: 2, left: 5, runs: 0 },
    { source: 'checkly', reason: 'monitor_type_browser', imports: 1, items: 2, moved: 0, left: 0, runs: 5040 },
    { source: 'checkly', reason: 'ping', imports: 1, items: 1, moved: 0, left: 1, runs: 0 },
  ] },
}
const noImports = { last_30_days: { previewed: 0, applied: 0, reasons: [] }, last_90_days: { previewed: 0, applied: 0, reasons: [] } }

const overview = (announcement: object | null = null, shadowData: object = shadow, importData: object = imports, advisories: object[] = []) => ({
  shadow: shadowData,
  imports: importData,
  feedback: {
    last_30_days: tally(12, 3), all_time: tally(40, 9),
    by_category: { dns: tally(10, 1), cdn_or_proxy: tally(2, 2) }, by_confidence: { high: tally(9, 0), low: tally(3, 3) },
    misses: [{ at: '2026-12-01T10:00:00Z', org: 'abcd1234', category: 'cdn_or_proxy', confidence: 'low', likely_cause: 'The CDN is failing.',
      evidence: ['502 from the CDN'], next_step: 'Check the CDN.', model: 'claude-haiku-5-5', reason: 'wrong_cause', note: 'It was the origin',
      facts: { monitor_kind: 'website or API', failing_step: { name: 'Log in to billing' } } }],
  },
  glance: { organizations: 57, paying_by_plan: { pro: 8, agency: 2 }, monitors: { http: { active: 300, paused: 12 }, tcp: { active: 4, paused: 1 } },
    incidents_last_7_days: 23, analyses_last_30_days: 41 },
  waitlist: [{ key: 'browser_checks', name: 'browser checks (a real browser clicking through your site)', confirmed: 3, pending: 1, customers: 2, announcement }],
  agent_advisories: advisories,
  account_limits: [{ id: 'cafe0001-0000-4000-8000-000000000000', org: 'cafe0001', plan: 'Big', monitors: 40, checks_per_minute: 900,
    limits: [{ name: 'max_monitors', plan: 1000, own: 2500 }, { name: 'max_team_members', plan: 5, own: null }] }],
})

function renderPage(o: { status?: number; announcement?: object | null; after?: object; shadow?: object; imports?: object; advisories?: object[] } = {}) {
  const calls: { method: string; url: string; body?: unknown }[] = []
  let announced = false
  const own: Record<string, number | null> = {}
  const found = () => ({
    id: 'dead0002-0000-4000-8000-000000000000', org: 'dead0002', plan: 'Agency', monitors: 120, checks_per_minute: 950,
    limits: [['max_monitors', 200], ['max_checks_per_minute', null], ['max_team_members', 5]].map(([name, plan]) => ({ name, plan, own: own[String(name)] ?? null })),
  })
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    calls.push({ method, url, body: init?.body ? JSON.parse(init.body as string) : undefined })
    if (url.endsWith('/admin/overview')) {
      if (o.status && o.status !== 200) return json(o.status, { error: { code: 'NOT_FOUND', message: 'Not found.' } })
      return json(200, overview(announced ? (o.after ?? null) : (o.announcement ?? null), o.shadow, o.imports, o.advisories))
    }
    if (url.endsWith('/announcement') && method === 'GET') return json(200, { recipients: 3, subject: 'Browser checks is now in HawkEye', text: 'It’s ready.' })
    if (url.endsWith('/announcement') && method === 'POST') {
      announced = true
      return json(202, { announced_at: '2026-12-02T10:00:00Z', recipients: 3, sent: 0, failed: 0, finished_at: null })
    }
    if (url.endsWith('/admin/agent-advisories/preview')) {
      const b = JSON.parse(init?.body as string) as { fixed_version: string }
      if (b.fixed_version === 'soon') return json(400, { error: { code: 'VALIDATION_ERROR', message: 'One or more fields are invalid.', details: { fields: { fixed_version: 'must be a version such as 1.0.3' } } } })
      return json(200, { organizations: 2, recipients: 2, subject: 'Security update for the HawkEye agent: Redirect bypass', text: 'Office (example): version 1.0.0' })
    }
    if (url.endsWith('/admin/agent-advisories')) return json(202, { id: 'a1', title: 'Redirect bypass', fixed_version: '1.0.3', created_at: '2026-12-17T10:00:00Z', recipients: 2, sent: 0, failed: 0, finished_at: null })
    if (url.endsWith('/admin/account-limits/lookup')) {
      const { account } = JSON.parse(init?.body as string) as { account: string }
      return json(200, { accounts: account === 'owner@example.com' ? [found()] : [] })
    }
    if (url.endsWith('/admin/account-limits')) {
      const b = JSON.parse(init?.body as string) as { limit: string; value: number | null }
      if (b.value === 999999) return json(400, { error: { code: 'VALIDATION_ERROR', message: 'One or more fields are invalid.', details: { fields: { value: 'must be more than the plan\'s 200, and at most 10000' } } } })
      own[b.limit] = b.value
      return json(200, found())
    }
    return json(404, { error: { code: 'NOT_FOUND', message: 'Not found.' } })
  }))
  render(<MemoryRouter initialEntries={['/admin']}><AdminPage /></MemoryRouter>)
  return calls
}

describe('the staff page', () => {
  it('looks like any missing page to someone who is not staff', async () => {
    renderPage({ status: 404 })
    expect(await screen.findByRole('heading', { name: /page not found/i })).toBeInTheDocument()
    expect(screen.queryByText(/AI analysis feedback/)).not.toBeInTheDocument()
  })

  it('shows the feedback tallies, misses and facts', async () => {
    renderPage()
    expect(await screen.findByRole('heading', { name: 'AI analysis feedback' })).toBeInTheDocument()
    expect(screen.getByText('The CDN is failing.')).toBeInTheDocument()
    expect(screen.getByText(/It was the origin/)).toBeInTheDocument()
    expect(screen.getByText(/"Log in to billing"/)).toBeInTheDocument()
    expect(screen.getByText('abcd1234')).toBeInTheDocument()
    expect(screen.getByText('80%')).toBeInTheDocument() // 12 of 15 helpful in the last 30 days
  })

  it('shows monitors by kind and the waitlist counts', async () => {
    renderPage()
    expect(await screen.findByRole('heading', { name: 'At a glance' })).toBeInTheDocument()
    expect(screen.getByText('57')).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /tcp 4 1/i })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Feature waitlist' })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /browser checks.* 3 1 2/i })).toBeInTheDocument()
  })

  it('shows what imports could not take, by reason', async () => {
    renderPage()
    expect(await screen.findByRole('heading', { name: 'Import gaps' })).toBeInTheDocument()
    expect(screen.getByText(/5 previewed, 3 applied in the last 30 days; 9 previewed, 6 applied in the last 90/)).toBeInTheDocument()
    // The same reason from two services is two rows: each is counted on its own.
    expect(screen.getByRole('row', { name: /^ping UptimeRobot 2 4 1 3 0 4 7 2 5 0$/ })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /^ping Checkly 0 0 0 0 0 1 1 0 1 0$/ })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /^monitor_type_browser Checkly 0 0 0 0 0 1 2 0 0 5,040$/ })).toBeInTheDocument()
  })

  it('filters import gaps by service', async () => {
    renderPage()
    await userEvent.selectOptions(await screen.findByLabelText('Moved from'), 'Checkly')
    expect(screen.getByRole('row', { name: /^monitor_type_browser Checkly/ })).toBeInTheDocument()
    expect(screen.queryByRole('row', { name: /UptimeRobot/ })).not.toBeInTheDocument()
  })

  it('says when there are no imports yet', async () => {
    renderPage({ imports: noImports })
    expect(await screen.findByRole('heading', { name: 'Import gaps' })).toBeInTheDocument()
    expect(screen.getByText('No imports yet.')).toBeInTheDocument()
  })

  it('shows shadow mode against the release bar', async () => {
    renderPage()
    expect(await screen.findByRole('heading', { name: 'Slower than usual (shadow mode)' })).toBeInTheDocument()
    expect(screen.getByText(/96.4% of 280 monitors would get fewer than 2 alerts a month/)).toBeInTheDocument()
    expect(screen.getByText('Meets the release bar.')).toBeInTheDocument()
    expect(screen.getByText(/Baselines: ready 280, learning 20\./)).toBeInTheDocument()
    expect(screen.getByRole('img', { name: '96.4% of monitors are under 2 alerts a month, against a bar of 95%' })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /beef0001 http 7/ })).toBeInTheDocument()
  })

  it('links to each section and reloads on request', async () => {
    const calls = renderPage()
    const nav = await screen.findByRole('navigation', { name: 'Staff page sections' })
    for (const id of ['glance', 'shadow', 'feedback', 'waitlist']) {
      const link = nav.querySelector(`a[href="#${id}"]`)
      expect(link, id).not.toBeNull()
      expect(document.getElementById(id), id).not.toBeNull()
    }
    expect(screen.getByText(/^Loaded at /)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Reload' }))
    await waitFor(() => expect(calls.filter((c) => c.url.endsWith('/admin/overview'))).toHaveLength(2))
  })

  it('says when shadow mode is below the bar, too early, or not started', async () => {
    renderPage({ shadow: { ...shadow, under_two_a_month: 0.9 } })
    expect(await screen.findByText(/Below the release bar/)).toBeInTheDocument()
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
    renderPage({ shadow: { ...shadow, days: 0.3, under_two_a_month: null, top: [] } })
    expect(await screen.findByText(/Too early to tell/)).toBeInTheDocument()
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
    renderPage({ shadow: { ...shadow, since: null, under_two_a_month: null, baselines: {}, top: [] } })
    expect(await screen.findByText(/Shadow mode hasn’t started. Baselines: none./)).toBeInTheDocument()
  })

  it('previews the announcement and sends only after the second confirmation', async () => {
    const calls = renderPage()
    await userEvent.click(await screen.findByRole('button', { name: 'Announce launch' }))
    expect(await screen.findByText('Browser checks is now in HawkEye')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: 'Send to 3 people' }))
    await waitFor(() => expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ recipients: 3 }))
  })

  it('shows progress and then the result, and no button after announcing', async () => {
    renderPage({ announcement: { announced_at: '2026-12-02T10:00:00Z', recipients: 3, sent: 1, failed: 0, finished_at: null } })
    expect(await screen.findByText('Sending: 1 of 3')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Announce launch' })).not.toBeInTheDocument()
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
    renderPage({ announcement: { announced_at: '2026-12-02T10:00:00Z', recipients: 3, sent: 2, failed: 1, finished_at: '2026-12-02T10:01:00Z' } })
    expect(await screen.findByText(/2 sent, 1 failed/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Announce launch' })).not.toBeInTheDocument()
  })

  it('previews an agent security notice and sends it only after confirming', async () => {
    const calls = renderPage()
    await userEvent.type(await screen.findByLabelText('Title'), 'Redirect bypass')
    await userEvent.type(screen.getByLabelText(/^Details/), 'A redirect could reach a denied address.')
    await userEvent.type(screen.getByLabelText('Fixed in version'), 'soon')
    await userEvent.click(screen.getByRole('button', { name: 'Preview' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Fixed in version must be a version such as 1.0.3.')
    await userEvent.clear(screen.getByLabelText('Fixed in version'))
    await userEvent.type(screen.getByLabelText('Fixed in version'), '1.0.3')
    await userEvent.click(screen.getByRole('button', { name: 'Preview' }))
    expect(await screen.findByText('Security update for the HawkEye agent: Redirect bypass')).toBeInTheDocument()
    expect(screen.getByText(/of 2 organizations/)).toBeInTheDocument()
    expect(calls.some((c) => c.url.endsWith('/admin/agent-advisories'))).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: 'Send to 2 owners' }))
    await waitFor(() => expect(calls.find((c) => c.url.endsWith('/admin/agent-advisories'))?.body).toEqual({
      title: 'Redirect bypass', details: 'A redirect could reach a denied address.', fixed_version: '1.0.3', recipients: 2,
    }))
  })

  it('lists the notices sent, and holds the next one while one is sending', async () => {
    renderPage({ advisories: [{ id: 'a1', title: 'Redirect bypass', fixed_version: '1.0.3', created_at: '2026-12-17T10:00:00Z', recipients: 4, sent: 1, failed: 0, finished_at: null }] })
    expect(await screen.findByText('Sending: 1 of 4')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Preview' })).toBeDisabled()
    expect(screen.getByRole('row', { name: /Redirect bypass 1\.0\.3/ })).toBeInTheDocument()
  })

  it('never links to or lists /admin', () => {
    for (const [name, text] of [['llms.txt', llms], ['robots.txt', robots], ['navigation', navigation]] as const) {
      expect(text.includes('/admin'), name).toBe(false)
    }
    expect(seo).toMatch(/path: '\/admin'[^}]*index: false/)
  })
})

describe('AdminPage account limits', () => {
  const findAccount = async (who: string) => {
    await userEvent.type(await screen.findByLabelText('Owner’s email or organization ID'), who)
    await userEvent.click(screen.getByRole('button', { name: 'Find account' }))
  }

  it('lists the limits that are raised, and only those', async () => {
    renderPage()
    const row = (await screen.findByText('cafe0001')).closest('tr')!
    expect(row).toHaveTextContent('cafe0001BigMonitors1,0002,500')
    expect(screen.getAllByText('cafe0001')).toHaveLength(1)
  })

  it('finds an account, raises a limit and puts the plan’s back', async () => {
    const calls = renderPage()
    await findAccount('owner@example.com')
    expect(await screen.findByText(/is on the Agency plan/)).toHaveTextContent('dead0002 is on the Agency plan, with 120 monitors making 950 checks a minute.')
    // A limit the plan doesn't have can't be raised.
    expect(screen.getByRole('row', { name: /Checks a minute None/ })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'Checks a minute' })).not.toBeInTheDocument()

    await userEvent.selectOptions(screen.getByLabelText('Limit to raise'), 'Team members')
    await userEvent.type(screen.getByLabelText('Raise it to'), '20')
    await userEvent.click(screen.getByRole('button', { name: 'Raise limit' }))
    expect(await screen.findByRole('row', { name: /Team members 5 20/ })).toBeInTheDocument()
    const id = 'dead0002-0000-4000-8000-000000000000'
    expect(calls.at(-2)).toMatchObject({ method: 'POST', body: { organization_id: id, limit: 'max_team_members', value: 20 } })
    expect(calls.at(-1)!.url).toMatch(/admin\/overview$/)
    await userEvent.click(screen.getByRole('button', { name: 'Use the plan’s limit: Team members' }))
    expect(await screen.findByRole('row', { name: /Team members 5 –/ })).toBeInTheDocument()
    expect(calls.at(-2)).toMatchObject({ body: { organization_id: id, limit: 'max_team_members', value: null } })
  })

  it('says when nobody is found, and why a value is refused', async () => {
    renderPage()
    await findAccount('nobody@example.com')
    expect(await screen.findByText(/No account found/)).toBeInTheDocument()
    await userEvent.clear(screen.getByLabelText('Owner’s email or organization ID'))
    await findAccount('owner@example.com')
    await userEvent.type(await screen.findByLabelText('Raise it to'), '999999')
    await userEvent.click(screen.getByRole('button', { name: 'Raise limit' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('must be more than the plan\'s 200, and at most 10000')
  })
})
