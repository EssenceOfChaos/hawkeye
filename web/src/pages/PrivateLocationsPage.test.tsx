import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { PrivateLocationsPage } from './PrivateLocationsPage'
import { dockerRun } from '../privateLocations'
import { answerConfirm } from '../testConfirm'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const loc = (o: Record<string, unknown> = {}) => ({
  id: 'l1', name: 'Office', created_at: '2026-12-01T00:00:00Z', last_seen_at: new Date().toISOString(), agent_version: '1.0.0',
  agent_hostname: 'probe-1', agent_address: '203.0.113.7', capabilities: ['http'], offline_since: null, online: true, over_plan: false, update_needed_since: null,
  monitors: [{ id: 'm1', name: 'Intranet' }], ...o,
})

const agentKey = (o: Record<string, unknown> = {}) => ({
  id: 'k1', prefix: 'hka_abcdefg', created_at: '2026-12-01T00:00:00Z', expires_at: null, last_used_at: null, expired: false, ...o,
})

function setup(opts: { role?: 'owner' | 'member'; locations?: ReturnType<typeof loc>[]; max?: number; deleteInUse?: boolean } = {}) {
  document.cookie = 'csrf_token=t; path=/'
  const calls: { m: string; url: string; body?: string }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      const m = init?.method ?? 'GET'
      calls.push({ m, url, body: init?.body as string | undefined })
      if (url.includes('/auth/me')) {
        return json(200, {
          user: { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' },
          organizations: [{ id: 'o', name: 'Acme', role: opts.role ?? 'owner' }],
        })
      }
      if (url.endsWith('/private-locations') && m === 'POST') {
        return json(201, { location: loc({ id: 'l2', name: 'Lab', last_seen_at: null, online: false, monitors: [] }), key: 'hka_secret-key-value' })
      }
      if (url.endsWith('/private-locations')) return json(200, { locations: opts.locations ?? [], max_locations: opts.max ?? 5, max_per_monitor: 5 })
      if (url.endsWith('/keys') && m === 'POST') return json(201, { key: agentKey({ id: 'k2' }), token: 'hka_second-key-value' })
      if (url.endsWith('/keys')) return json(200, { keys: [agentKey()], max_keys: 2 })
      if (url.includes('/keys/') && m === 'PATCH') return json(200, { key: agentKey() })
      if (m === 'DELETE' && opts.deleteInUse) {
        return json(409, { error: { code: 'LOCATION_IN_USE', message: 'Monitors still run from this location.', details: { monitors: ['Intranet'] } } })
      }
      if (m === 'DELETE') return Promise.resolve(new Response(null, { status: 204 }))
      return json(404, {})
    }),
  )
  render(
    <MemoryRouter>
      <AuthProvider>
        <PrivateLocationsPage />
      </AuthProvider>
    </MemoryRouter>,
  )
  return calls
}

describe('PrivateLocationsPage', () => {
  it('lists each location with its status, agent and monitors', async () => {
    setup({ locations: [loc(), loc({ id: 'l2', name: 'Lab', last_seen_at: null, online: false, monitors: [] }),
      loc({ id: 'l3', name: 'Old site', online: false, last_seen_at: '2026-12-01T00:00:00Z' })] })
    const office = (await screen.findByText('Office')).closest('tr')!
    expect(within(office).getByText('Online')).toBeInTheDocument()
    expect(within(office).getByText('probe-1')).toBeInTheDocument()
    expect(within(office).getByRole('link', { name: 'Intranet' })).toHaveAttribute('href', '/monitors/m1')
    expect(within(screen.getByText('Lab').closest('tr')!).getByText('Waiting for its agent')).toBeInTheDocument()
    expect(within(screen.getByText('Old site').closest('tr')!).getByText('Offline')).toBeInTheDocument()
  })

  it('says which agents need an update and how', async () => {
    setup({ locations: [loc({ agent_version: '0.9.3', online: false, update_needed_since: '2026-12-17T10:00:00Z', min_agent_version: '1.0' }),
      loc({ id: 'l2', name: 'Lab' })] })
    const office = (await screen.findByText('Office')).closest('tr')!
    expect(within(office).getByText('Update needed')).toBeInTheDocument()
    expect(within(office).getByText(/Its agent \(0\.9\.3\) is too old, so nothing runs from it\. Install 1\.0 or later\./)).toBeInTheDocument()
    expect(within(screen.getByText('Lab').closest('tr')!).getByText('Online')).toBeInTheDocument()
    const notice = screen.getByRole('status', { name: '' })
    expect(notice).toHaveTextContent('The agent at Office needs an update.')
    expect(within(notice).getByRole('link', { name: 'download the latest release' })).toHaveAttribute('href', expect.stringContaining('releases'))
    expect(within(notice).getByRole('link', { name: 'How to update' })).toHaveAttribute('href', '/docs/private-locations#update')
  })

  it('shows no update notice while every agent is supported', async () => {
    setup({ locations: [loc()] })
    await screen.findByText('Office')
    expect(screen.queryByText(/needs? an update/)).toBeNull()
  })

  it('adds a location and shows its key once, with the docker run line', async () => {
    const calls = setup()
    await screen.findByText('No private locations yet.')
    await userEvent.type(screen.getByLabelText('Name'), 'Lab')
    await userEvent.click(screen.getByRole('button', { name: 'Add location' }))
    expect(await screen.findByText('Start the agent for “Lab”')).toBeInTheDocument()
    expect(screen.getByDisplayValue('hka_secret-key-value')).toBeInTheDocument()
    expect(screen.getByText(/docker run -d --name hawkeye-agent/)).toHaveTextContent('HAWKEYE_AGENT_KEY=hka_secret-key-value')
    expect(JSON.parse(calls.find((c) => c.m === 'POST')!.body!)).toEqual({ name: 'Lab' })
    await userEvent.click(screen.getByRole('button', { name: 'I’ve copied it' }))
    expect(document.body.textContent).not.toContain('hka_secret')
  })

  it('names the server only when the agent would not reach it by default', () => {
    expect(dockerRun('hka_x', 'https://hawkeye.observer')).not.toContain('HAWKEYE_URL')
    expect(dockerRun('hka_x', 'http://localhost:3000')).toContain('-e HAWKEYE_URL=http://localhost:3000 \\')
  })

  it('keeps a row’s actions in one ⋯ menu with icons, closed by Escape', async () => {
    setup({ locations: [loc()] })
    const toggle = await screen.findByRole('button', { name: 'Actions for Office' })
    expect(screen.queryByRole('button', { name: 'Rename' })).toBeNull()
    await userEvent.click(toggle)
    const panel = screen.getByRole('group', { name: 'Actions for Office' })
    expect(within(panel).getAllByRole('button').map((b) => b.textContent)).toEqual(['Keys', 'Rename', 'Delete'])
    expect(panel.querySelectorAll('svg')).toHaveLength(3)
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('group', { name: 'Actions for Office' })).toBeNull()
    expect(toggle).toHaveFocus()

    await userEvent.click(toggle)
    await userEvent.click(screen.getByRole('button', { name: 'Rename' }))
    expect(screen.getByLabelText('New name for Office')).toHaveValue('Office')
  })

  it('says which monitors keep a location from being deleted', async () => {
    setup({ locations: [loc()], deleteInUse: true })
    await userEvent.click(await screen.findByRole('button', { name: 'Actions for Office' }))
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }))
    await answerConfirm('Delete location')
    expect(await screen.findByText(/Monitors using it: Intranet/)).toBeInTheDocument()
  })

  it('creates a second key and sets an expiry on a key', async () => {
    const calls = setup({ locations: [loc()] })
    await userEvent.click(await screen.findByRole('button', { name: 'Actions for Office' }))
    await userEvent.click(screen.getByRole('button', { name: 'Keys' }))
    expect(await screen.findByText('hka_abcdefg…')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Create a second key' }))
    expect(await screen.findByDisplayValue('hka_second-key-value')).toBeInTheDocument()
    expect(JSON.parse(calls.find((c) => c.m === 'POST')!.body!)).toEqual({ expires_at: null }) // no expiry unless one is chosen

    await userEvent.type(screen.getByLabelText('New expiry date for hka_abcdefg'), '2030-06-01')
    await userEvent.click(screen.getByRole('button', { name: 'Set' }))
    const patch = calls.find((c) => c.m === 'PATCH')!
    expect(patch.url).toContain('/private-locations/l1/keys/k1')
    expect(new Date(JSON.parse(patch.body!).expires_at).getFullYear()).toBe(2030)
  })

  it('shows members the list without the owner’s controls', async () => {
    setup({ role: 'member', locations: [loc()] })
    await screen.findByText('Office')
    expect(screen.queryByRole('button', { name: 'Actions for Office' })).not.toBeInTheDocument()
    expect(screen.queryByText('Add a private location')).not.toBeInTheDocument()
    expect(screen.getByText(/Only the organization’s owner/)).toBeInTheDocument()
  })

  it('points plans without private locations to the plans', async () => {
    setup({ max: 0 })
    expect(await screen.findByText(/part of the Pro and Agency plans/)).toBeInTheDocument()
    expect(screen.queryByText('Add a private location')).not.toBeInTheDocument()
  })
})
