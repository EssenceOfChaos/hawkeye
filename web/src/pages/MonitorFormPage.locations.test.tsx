import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { MonitorFormPage } from './MonitorFormPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const regions = [{ code: 'ewr', name: 'New York', country: 'US' }, { code: 'fra', name: 'Frankfurt', country: 'DE' }]
const location = (o: Record<string, unknown> = {}) => ({
  id: 'l1', name: 'Office', created_at: '2026-12-01T00:00:00Z', last_seen_at: '2026-12-01T00:00:00Z', agent_version: '1.0.0', agent_hostname: 'probe',
  agent_address: '', capabilities: [], offline_since: null, online: true, over_plan: false, update_needed_since: null, monitors: [], ...o,
})

function setup(locations: ReturnType<typeof location>[]) {
  document.cookie = 'csrf_token=t; path=/'
  const posted: Record<string, unknown>[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 60 } } })
      if (url.endsWith('/regions')) return json(200, { regions, max_regions: 2 })
      if (url.endsWith('/private-locations')) return json(200, { locations, max_locations: 5, max_per_monitor: 5 })
      if (init?.method === 'POST') {
        posted.push(JSON.parse(init.body as string))
        return json(201, { monitor: {} })
      }
      return json(200, {})
    }),
  )
  render(
    <MemoryRouter initialEntries={['/monitors/new']}>
      <Routes>
        <Route path="/monitors/new" element={<MonitorFormPage />} />
        <Route path="/monitors" element={<h1>Monitor list</h1>} />
      </Routes>
    </MemoryRouter>,
  )
  return posted
}

async function fill() {
  await userEvent.type(screen.getByLabelText('Name'), 'Intranet')
  await userEvent.clear(screen.getByLabelText('URL'))
  await userEvent.type(screen.getByLabelText('URL'), 'http://intranet/health')
}

describe('MonitorFormPage private locations', () => {
  it('runs a monitor from private locations instead of regions, and back', async () => {
    const posted = setup([location(), location({ id: 'l2', name: 'Lab', online: false, last_seen_at: null })])
    const office = await screen.findByRole('checkbox', { name: /Office/ })
    expect(screen.getByText('Your private locations')).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: /Lab/ }).closest('label')).toHaveTextContent('Lab (waiting for its agent)')
    expect(screen.getByRole('checkbox', { name: /New York/ })).toBeChecked() // the default, until a private location is chosen

    await userEvent.click(office)
    expect(office).toBeChecked()
    expect(screen.getByRole('checkbox', { name: /New York/ })).not.toBeChecked()

    // Choosing a region clears the private locations again.
    await userEvent.click(screen.getByRole('checkbox', { name: /Frankfurt/ }))
    expect(office).not.toBeChecked()
    expect(screen.getByRole('checkbox', { name: /Frankfurt/ })).toBeChecked()
    await userEvent.click(screen.getByRole('checkbox', { name: /Frankfurt/ }))
    await userEvent.click(office)

    await fill()
    await userEvent.click(screen.getByRole('button', { name: /Add monitor|Start monitoring|Save/ }))
    await screen.findByText('Monitor list')
    expect(posted[0].private_location_ids).toEqual(['l1'])
    expect(posted[0].regions).toBeUndefined()
  })

  it('sends regions, and no private locations, by default', async () => {
    const posted = setup([location()])
    await screen.findByRole('checkbox', { name: /Office/ })
    await fill()
    await userEvent.click(screen.getByRole('button', { name: /Add monitor|Start monitoring|Save/ }))
    await screen.findByText('Monitor list')
    expect(posted[0].private_location_ids).toEqual([])
    expect(posted[0].regions).toEqual([])
  })

  it('shows no private locations group when the organization has none', async () => {
    setup([])
    await screen.findByRole('checkbox', { name: /New York/ })
    expect(screen.queryByText('Your private locations')).not.toBeInTheDocument()
  })
})
