import { render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ClientLinkPage } from './ClientLinkPage'

afterEach(() => {
  vi.unstubAllGlobals()
  window.location.hash = ''
})

const TOKEN = 'AbCdEfGhIjKlMnOpQrStUv'

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const days = (n: number) => Array.from({ length: n }, (_, i) => ({ date: `2026-11-${String(i + 1).padStart(2, '0')}`, uptime_percent: 100, status: 'ok' }))

const page = (o: Record<string, unknown> = {}) => ({
  name: 'Acme Corp', organization: 'Northwind Agency', powered_by: false, overall: 'operational', history_days: 30, generated_at: '2026-12-06T12:00:00Z',
  reports: ['2026-11', '2026-10'],
  monitors: [
    { id: 'm1', name: 'Acme shop', kind: 'website', state: 'up', uptime: { '24h': 100, '7d': 99.95, '30d': 99.9 }, avg_ms: 240, days: days(30) },
    { id: 'm2', name: 'Nightly backup', kind: 'heartbeat', state: 'up', uptime: { '24h': null, '7d': 100, '30d': 100 }, avg_ms: 95_000, days: days(30) },
  ],
  incidents: [{ monitor_id: 'm1', monitor: 'Acme shop', started_at: '2026-12-01T10:00:00Z', resolved_at: '2026-12-01T10:12:00Z', updates: [] }],
  ...o,
})

function open(res: (url: string) => Promise<Response>, hash = `#${TOKEN}`) {
  window.location.hash = hash
  const fetchMock = vi.fn(res)
  vi.stubGlobal('fetch', fetchMock)
  render(<ClientLinkPage />)
  return fetchMock
}

describe('ClientLinkPage', () => {
  it('asks for the page with the token from the address’s fragment, as a query parameter', async () => {
    const fetchMock = open(() => json(200, { client_link: page() }))
    expect(await screen.findByRole('heading', { name: 'Acme Corp' })).toBeInTheDocument()
    expect(String(fetchMock.mock.calls[0][0])).toContain(`/public/client?token=${TOKEN}`)
    expect(screen.getByText('Monitoring by Northwind Agency')).toBeInTheDocument()
    // The title is set in an effect that runs just after the heading appears, so wait for it rather than reading it at once.
    await waitFor(() => expect(document.title).toBe('Acme Corp: monitoring'))
  })

  it('shows each monitor’s kind, state, uptime per period and average time in its own unit', async () => {
    open(() => json(200, { client_link: page() }))
    expect(await screen.findByText(/Everything is up/)).toBeInTheDocument()
    expect(screen.getByText(/Website or API/)).toBeInTheDocument()
    expect(screen.getByText(/Scheduled job/)).toBeInTheDocument()
    expect(screen.getAllByText('24 hours')).toHaveLength(2)
    expect(screen.queryByText('90 days')).not.toBeInTheDocument() // a period the plan doesn't keep isn't shown
    expect(screen.getByText('Average response time 240 ms over the last 30 days')).toBeInTheDocument()
    expect(screen.getByText('Average run time 1m 35s over the last 30 days')).toBeInTheDocument()
    expect(screen.getByText(/to .* \(12m\)/)).toBeInTheDocument()
    expect(screen.queryByText(/Powered by/)).not.toBeInTheDocument()
  })

  it('links each monitor’s reports by month, with the token, and shows causes only when shared', async () => {
    open(() => json(200, { client_link: page({ incidents: [{ monitor_id: 'm1', monitor: 'Acme shop', started_at: '2026-12-01T10:00:00Z', resolved_at: null, cause: 'Server error (503)', updates: [] }] }) }))
    expect(await screen.findByText('Nov 2026')).toBeInTheDocument()
    const link = screen.getByRole('link', { name: 'PDF, Acme shop, November 2026' })
    expect(link).toHaveAttribute('href', `/api/v1/public/client/reports/m1/2026-11?token=${TOKEN}`)
    expect(screen.getByText(/Server error \(503\)/)).toBeInTheDocument()
    expect(screen.getByText(/\(ongoing\)/)).toBeInTheDocument()
    expect(screen.getByText(/1 ongoing incident/)).toBeInTheDocument()
  })

  it('says plainly when a link isn’t available: no token, or one the server doesn’t know', async () => {
    const fetchMock = open(() => json(200, {}), '')
    expect(screen.getByRole('heading', { name: 'This link isn’t available' })).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('says the link isn’t available on a 404', async () => {
    open(() => json(404, { error: { code: 'NOT_FOUND', message: 'This link isn’t available.' } }))
    expect(await screen.findByRole('heading', { name: 'This link isn’t available' })).toBeInTheDocument()
  })

  it('has an empty state when no monitors carry the tag yet', async () => {
    open(() => json(200, { client_link: page({ monitors: [], incidents: [], reports: [], powered_by: true }) }))
    expect(await screen.findByText(/Nothing is being monitored here yet/)).toBeInTheDocument()
    expect(screen.queryByText('Monthly reports')).not.toBeInTheDocument()
    expect(screen.getByText(/Powered by/)).toBeInTheDocument()
  })
})
