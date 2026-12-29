import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { formatDuration } from '../format'
import { IncidentsPage } from './IncidentsPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const incident = (o: object) => ({
  id: 'i1', monitor_id: 'm1', monitor_name: 'Client Site', started_at: '2026-10-12T14:30:00Z', resolved_at: null,
  status: 'open', cause_category: 'timeout', summary: 'Request timed out', duration_seconds: 3700, ...o,
})

type Call = { method: string; url: string; body?: unknown }

function renderPage(list: unknown[], o: { role?: 'owner' | 'member'; pages?: unknown[]; updates?: unknown[]; aiDrafts?: { available: boolean; included: boolean; enabled: boolean }; related?: unknown[] } = {}) {
  const calls: Call[] = []
  let updates = o.updates ?? []
  document.cookie = 'csrf_token=t; path=/'
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    const body = init?.body ? JSON.parse(init.body as string) : undefined
    calls.push({ method, url, body })
    if (url.includes('/auth/me')) {
      return json(200, { user: { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [{ id: 'o', name: 'Org', role: o.role ?? 'owner' }] })
    }
    if (url.endsWith('/ai-drafts')) {
      const state = { model: 'Claude Haiku 5.5 by Anthropic', ...(o.aiDrafts ?? { available: false, included: false, enabled: false }) }
      return json(200, method === 'PUT' ? { ...state, enabled: body.enabled } : state)
    }
    if (url.endsWith('/updates/draft')) return json(200, { message: `Draft for ${body.status}.` })
    if (url.endsWith('/related')) return json(200, { related: o.related ?? [] })
    if (url.includes('/updates')) {
      if (method === 'POST') {
        const u = { id: `u${updates.length + 1}`, incident_id: 'i1', status: body.status, message: body.message, author_email: 'me@example.com', created_at: '2026-10-12T15:00:00Z' }
        updates = [u, ...updates]
        return json(201, { update: u })
      }
      if (method === 'DELETE') return Promise.resolve(new Response(null, { status: 204 }))
      return json(200, { updates, status_pages: o.pages ?? [] })
    }
    return json(200, { incidents: list, total: list.length })
  }))
  render(<MemoryRouter><AuthProvider><IncidentsPage /></AuthProvider></MemoryRouter>)
  return calls
}

describe('IncidentsPage', () => {
  it('leads from an incident to its monitor’s page, not to the form that edits it', async () => {
    renderPage([incident({})])
    expect(await screen.findByRole('link', { name: 'Client Site' })).toHaveAttribute('href', '/monitors/m1')
    // Cron jobs, DNS records and ports have incidents too.
    expect(screen.getByRole('columnheader', { name: 'Monitor' })).toBeInTheDocument()
  })

  it('shows other outages that share a cause, grouped by what they share', async () => {
    const related = [
      { key: 'ip:203.0.113.7', kind: 'server', shared: 'On the same server (203.0.113.7)', incidents: [
        { id: 'i2', monitor_id: 'm2', monitor_name: 'Blog', started_at: '2026-10-12T14:31:00Z', resolved_at: null, status: 'open' }] },
      { key: 'fail:timeout', kind: 'failure', shared: 'Also timing out', incidents: [
        { id: 'i3', monitor_id: 'm3', monitor_name: 'Docs', started_at: '2026-10-12T14:40:00Z', resolved_at: '2026-10-12T14:50:00Z', status: 'resolved' }] },
    ]
    const calls = renderPage([incident({ related_count: 2 })], { related })
    await userEvent.click(await screen.findByRole('button', { name: '2 related' }))
    const section = await screen.findByRole('region', { name: 'Related outages' })
    expect(within(section).getByRole('heading', { name: 'On the same server (203.0.113.7)' })).toBeInTheDocument()
    expect(within(section).getByRole('link', { name: 'Blog' })).toHaveAttribute('href', '/monitors/m2')
    expect(within(section).getByRole('heading', { name: 'Also timing out' })).toBeInTheDocument()
    expect(calls.some((c) => c.url.endsWith('/incidents/i1/related'))).toBe(true)
  })

  it('looks up related outages only for incidents that have some', async () => {
    const calls = renderPage([incident({ related_count: 0 })])
    await userEvent.click(await screen.findByRole('button', { name: 'Add update' }))
    expect(screen.queryByRole('button', { name: /related/ })).not.toBeInTheDocument()
    expect(calls.some((c) => c.url.endsWith('/related'))).toBe(false)
  })

  it('lists ongoing and resolved incidents with text status and duration', async () => {
    renderPage([incident({}), incident({ id: 'i2', status: 'resolved', resolved_at: '2026-10-12T15:00:00Z', duration_seconds: 1800, summary: null, cause_category: 'dns' })])
    const table = await screen.findByRole('table')
    expect(within(table).getByText('Ongoing')).toBeInTheDocument()
    expect(within(table).getByText('Resolved')).toBeInTheDocument()
    expect(within(table).getByText('1h 1m')).toBeInTheDocument() // the Ongoing badge says it isn't over: no "so far"
    expect(screen.queryByText(/so far/)).not.toBeInTheDocument()
    expect(screen.getByText('30m')).toBeInTheDocument()
    expect(screen.getByText('DNS lookup failed')).toBeInTheDocument()
  })

  it('keeps the start time in one piece, so a narrow column never leaves AM or PM on a line of its own', async () => {
    renderPage([incident({})])
    const time = (await screen.findByRole('table')).querySelector('time[datetime="2026-10-12T14:30:00Z"]')!
    const parts = [...time.querySelectorAll('span')]
    expect(parts).toHaveLength(2)
    expect(parts.every((p) => p.classList.contains('nowrap'))).toBe(true)
    expect(parts[0].textContent).toBe(`${new Date('2026-10-12T14:30:00Z').toLocaleDateString()},`)
    expect(parts[1].textContent).toBe(new Date('2026-10-12T14:30:00Z').toLocaleTimeString()) // the whole time, with its AM or PM
  })

  it('lets the owner post an update, says where it appears, and suggests the next status', async () => {
    const calls = renderPage([incident({ update_count: 0 })], { pages: [{ title: 'Acme status', slug: 'acme' }] })
    await userEvent.click(await screen.findByRole('button', { name: 'Add update' }))
    expect(await screen.findByRole('link', { name: 'Acme status' })).toHaveAttribute('href', '/status/acme')
    expect(screen.getByLabelText('Status')).toHaveValue('investigating')
    await userEvent.type(screen.getByLabelText('Update'), 'We are looking into it.')
    await userEvent.click(screen.getByRole('button', { name: 'Post update' }))
    expect(await screen.findByText('We are looking into it.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ status: 'investigating', message: 'We are looking into it.' })
    expect(screen.getByLabelText('Status')).toHaveValue('identified')
    expect(screen.getByRole('button', { name: '1 update' })).toHaveAttribute('aria-expanded', 'true')
  })

  it('fills in a draft for the chosen status, for the owner to edit and post', async () => {
    const calls = renderPage([incident({ update_count: 0 })], { aiDrafts: { available: true, included: true, enabled: true } })
    await userEvent.click(await screen.findByRole('button', { name: 'Add update' }))
    await userEvent.click(await screen.findByRole('button', { name: 'Draft with AI' }))
    expect(screen.getByLabelText('Update')).toHaveValue('Draft for investigating.')
    expect(screen.getByText(/Written by AI from this incident’s details/)).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST' && c.url.endsWith('/updates'))).toBe(false) // nothing posted until the owner posts it
  })

  it('offers drafts only once the owner turns them on, and says what is sent', async () => {
    const calls = renderPage([incident({ update_count: 0 })], { aiDrafts: { available: true, included: true, enabled: false } })
    await userEvent.click(await screen.findByRole('button', { name: 'Add update' }))
    expect(await screen.findByLabelText('Update')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Draft with AI' })).not.toBeInTheDocument()
    expect(screen.getByText(/Never the monitor’s address/)).toBeInTheDocument()
    await userEvent.click(screen.getByLabelText('Draft incident updates with AI'))
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ enabled: true })
    expect(await screen.findByRole('button', { name: 'Draft with AI' })).toBeInTheDocument()
  })

  it('points Free plans at the plans that include drafts', async () => {
    renderPage([incident({})], { aiDrafts: { available: true, included: false, enabled: false } })
    expect(await screen.findByText(/On Pro and Agency, HawkEye can write a first draft/)).toBeInTheDocument()
  })

  it('shows that a details toggle is open and closes it again, from the toggle or from Hide details', async () => {
    renderPage([incident({ update_count: 0 })])
    const toggle = await screen.findByRole('button', { name: 'Add update' })
    expect(toggle.querySelector('svg.disclosure-chevron')).not.toBeNull() // the chevron turns over (CSS) while open
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await userEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    expect(await screen.findByLabelText('Update')).toBeInTheDocument()
    await userEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByLabelText('Update')).not.toBeInTheDocument()

    await userEvent.click(toggle)
    await userEvent.click(await screen.findByRole('button', { name: 'Hide details' }))
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByLabelText('Update')).not.toBeInTheDocument()
  })

  it('says a Resolved update does not close an ongoing incident, which closes when checks confirm it is back', async () => {
    renderPage([incident({ update_count: 0 })])
    await userEvent.click(await screen.findByRole('button', { name: 'Add update' }))
    const status = await screen.findByLabelText('Status')
    expect(screen.queryByText(/This only posts an update/)).not.toBeInTheDocument()
    await userEvent.selectOptions(status, 'resolved')
    expect(status).toHaveAccessibleDescription(/This only posts an update. The incident closes by itself once HawkEye’s checks confirm it’s back./)
  })

  it('has no such note on an incident that is already resolved', async () => {
    renderPage([incident({ status: 'resolved', resolved_at: '2026-10-12T15:00:00Z', update_count: 0 })])
    await userEvent.click(await screen.findByRole('button', { name: 'Add update' }))
    expect(await screen.findByLabelText('Status')).toHaveValue('resolved')
    expect(screen.queryByText(/This only posts an update/)).not.toBeInTheDocument()
  })

  it('warns when no published status page shows the incident', async () => {
    renderPage([incident({})])
    await userEvent.click(await screen.findByRole('button', { name: 'Add update' }))
    expect(await screen.findByText(/only your team sees these updates/)).toBeInTheDocument()
  })

  it('shows a member the updates but not the form', async () => {
    renderPage([incident({ update_count: 1 })], { role: 'member', updates: [{ id: 'u1', incident_id: 'i1', status: 'monitoring', message: 'A fix is out.', author_email: 'owner@example.com', created_at: '2026-10-12T15:00:00Z' }] })
    await userEvent.click(await screen.findByRole('button', { name: '1 update' }))
    expect(await screen.findByText('A fix is out.')).toBeInTheDocument()
    expect(screen.queryByLabelText('Update')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Delete/ })).not.toBeInTheDocument()
    expect(screen.getByText(/Only the organization’s owner can post updates/)).toBeInTheDocument()
  })

  it('has a friendly empty state', async () => {
    renderPage([])
    expect(await screen.findByText(/No incidents to report/)).toBeInTheDocument()
  })
})

describe('formatDuration', () => {
  it('formats compactly', () => {
    expect(formatDuration(5)).toBe('5s')
    expect(formatDuration(300)).toBe('5m')
    expect(formatDuration(7500)).toBe('2h 5m')
    expect(formatDuration(90000)).toBe('1d 1h')
  })

  it('never lets a slow, older response replace the list for a newer filter', async () => {
    let releaseAll: () => void = () => {}
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url.includes('/auth/me')) {
        return json(200, { user: { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [{ id: 'o', name: 'Org', role: 'owner' }] })
      }
      if (url.endsWith('/ai-drafts')) return json(200, { available: false, included: false, enabled: false, model: '' })
      if (url.includes('status=resolved')) return json(200, { incidents: [incident({ id: 'r', status: 'resolved', resolved_at: '2026-10-12T15:00:00Z', summary: 'Resolved one' })], total: 1 })
      // The unfiltered list is slow: it answers only after the filtered one has arrived.
      return new Promise<Response>((resolve) => {
        releaseAll = () => void json(200, { incidents: [incident({ summary: 'Stale unfiltered one' })], total: 1 }).then(resolve)
      })
    }))
    render(<MemoryRouter><AuthProvider><IncidentsPage /></AuthProvider></MemoryRouter>)
    await userEvent.selectOptions(await screen.findByRole('combobox', { name: /Show/ }), 'resolved')
    expect(await screen.findByText('Resolved one')).toBeInTheDocument()
    releaseAll()
    await new Promise((r) => setTimeout(r, 20))
    expect(screen.queryByText('Stale unfiltered one')).toBeNull()
    expect(screen.getByText('Resolved one')).toBeInTheDocument()
  })
})
