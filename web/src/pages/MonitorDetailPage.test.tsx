import { render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { MonitorDetailPage } from './MonitorDetailPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const plan = { code: 'pro', name: 'Pro', monthly_price_cents: 0, max_monitors: 50, minimum_check_interval_seconds: 60, history_retention_days: 30 }
const range = { from: '2026-12-14T12:00:00Z', to: '2026-12-15T12:00:00Z', preset: '24h', clamped_to_retention: false, retention_days: 30 }
const me = { user: { id: 'u', email: 'owner@example.com', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [{ id: 'o', name: 'Org', role: 'owner' }] }
const base = {
  id: 'm1', name: 'Shop', url: 'https://shop.example.com', method: 'GET', expected_status_code: null, check_interval_seconds: 60,
  effective_check_interval_seconds: 60, timeout_seconds: 10, enabled: true, current_status: 'up', last_checked_at: '2026-12-15T11:59:00Z',
  slow_threshold_ms: null, slow_checks: 5, slow_since: null, slow_usual: false,
  usual_response: { status: 'learning', p50_ms: null, p90_ms: null, limit_ms: null, learning_days_left: 1 },
}

const points = [{ t: '2026-12-15T10:00:00Z', avg_ms: 200, max_ms: 260, checks: 15, failed: 0 }, { t: '2026-12-15T10:15:00Z', avg_ms: 210, max_ms: 270, checks: 15, failed: 0 }]
const hourly = { p50_by_hour: Array(24).fill(180), p90_by_hour: Array(24).fill(420) }

function mount(monitor: object, results: object[] = [], regions?: object[], incidents: object[] = []) {
  const calls: string[] = []
  vi.stubGlobal('fetch', vi.fn((url: string) => {
    calls.push(url)
    if (url.includes('/auth/me')) return json(200, me)
    if (regions && url.endsWith('/regions')) return json(200, { regions })
    if (url.includes('/results')) return json(200, { results, total: results.length })
    if (url.includes('/usage')) return json(200, { usage: { plan, monitors_used: 1, monitor_limit: 50, over_limit: false, next_plan: null } })
    if (url.endsWith('/monitors/m1')) return json(200, { monitor })
    if (url.includes('/response-times')) return json(200, { range, bucket_seconds: 900, points })
    if (url.includes('/incidents')) return json(200, { incidents, total: incidents.length })
    return json(404, {})
  }))
  render(<MemoryRouter initialEntries={['/monitors/m1']}><AuthProvider><Routes>
    <Route path="/monitors/:monitorID" element={<MonitorDetailPage />} /></Routes></AuthProvider></MemoryRouter>)
  return calls
}

describe('MonitorDetailPage, offline', () => {
  const outage = { id: 'i1', monitor_id: 'm1', monitor_name: 'Shop', started_at: '2026-12-15T10:00:00Z', resolved_at: null, status: 'open', cause_category: 'http_status', summary: 'Expected status 200, got 503', duration_seconds: 7200 }

  it('says why, and for how long, before the numbers', async () => {
    mount({ ...base, current_status: 'down' }, [], undefined, [outage])
    const banner = await screen.findByText(/^Offline for 2h 0m/)
    expect(banner).toHaveTextContent('Offline for 2h 0m: Expected status 200, got 503.')
    expect(banner.compareDocumentPosition(screen.getByRole('radiogroup', { name: 'Time range' }))).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    expect(within(banner).getByRole('link', { name: 'See the incident' })).toHaveAttribute('href', '#inc-h')
  })

  it('says a cron job is failing, not offline', async () => {
    mount({ ...base, type: 'heartbeat', current_status: 'down', heartbeat: { grace_seconds: 900, last_ping_at: null } }, [], undefined, [{ ...outage, cause_category: 'missed_ping', summary: null }])
    expect(await screen.findByText(/^Failing for 2h 0m/)).toHaveTextContent('Failing for 2h 0m: Missed ping.')
  })

  it('says nothing while it is online or paused, or when the outage is over', async () => {
    mount({ ...base, current_status: 'down', enabled: false }, [], undefined, [outage])
    await screen.findByRole('link', { name: 'All incidents' })
    await screen.findByText(/Expected status 200, got 503/)
    expect(screen.queryByText(/^Offline for/)).not.toBeInTheDocument()
  })
})

describe('MonitorDetailPage, tables on a phone', () => {
  it('turns the locations and the check history into cards, each value with its column’s name', async () => {
    const at = '2026-12-15T11:59:00Z'
    mount(base, [{ id: 'r1', checked_at: at, region: 'ewr', success: true, http_status_code: 200, response_time_ms: 341, error_category: null, error_summary: null }], [
      { region: 'ewr', name: 'New York', status: 'up', last_checked_at: at, last_error: null },
      { region: 'fra', name: 'Frankfurt', status: 'down', last_checked_at: at, last_error: 'Timed out' },
    ])
    const history = await screen.findByRole('table', { name: 'Individual checks, newest first' })
    const locations = await screen.findByRole('table', { name: 'How each location currently sees this monitor' })
    for (const t of [history, locations]) expect(t.parentElement).toHaveClass('stacked-table')
    expect(within(history).getByRole('cell', { name: '200' })).toHaveAttribute('data-label', 'HTTP')
    expect(within(locations).getByRole('cell', { name: 'Timed out' })).toHaveAttribute('data-label', 'Latest problem')
  })
})

describe('MonitorDetailPage, a job that runs once a day', () => {
  it('opens on 30 days, and asks only for those', async () => {
    const calls = mount({ ...base, type: 'heartbeat', check_interval_seconds: 86400, effective_check_interval_seconds: 86400, heartbeat: { grace_seconds: 900, last_ping_at: null } })
    expect(await screen.findByRole('radio', { name: 'Last 30 days' })).toBeChecked()
    await waitFor(() => expect(calls.some((c) => c.includes('/uptime?range=30d'))).toBe(true))
    expect(calls.some((c) => c.includes('/uptime?range=24h'))).toBe(false)
  })

  it('keeps 24 hours for a website', async () => {
    mount(base)
    expect(await screen.findByRole('radio', { name: 'Last 24 hours' })).toBeChecked()
  })
})

describe('MonitorDetailPage, slower than usual', () => {
  it('says what is set, and how long learning has left, only when the alert is on', async () => {
    mount({ ...base, slow_usual: true })
    expect(await screen.findByText(/slow-response alert when slower than usual/)).toBeInTheDocument()
    expect(screen.getByText('Learning what’s usual: about 1 day left.')).toBeInTheDocument()
  })

  it('shows no learning line while the alert is off', async () => {
    mount(base)
    expect(await screen.findByRole('heading', { name: 'Shop' })).toBeInTheDocument()
    expect(screen.queryByText(/Learning what’s usual/)).not.toBeInTheDocument()
  })

  it('counts several days in the plural', async () => {
    mount({ ...base, slow_usual: true, usual_response: { ...base.usual_response, learning_days_left: 3 } })
    expect(await screen.findByText('Learning what’s usual: about 3 days left.')).toBeInTheDocument()
  })

  it('shows an open slowdown against the usual speed, with its cause', async () => {
    mount({ ...base, slow_usual: true, slow_since: '2026-12-15T10:00:00Z', slow_cause: 'The server took longer to answer.',
      usual_response: { status: 'ready', p50_ms: 180, p90_ms: 420, limit_ms: 630 } })
    const banner = await screen.findByText(/^Slower than usual since/)
    expect(banner).toHaveTextContent('The site is online; you will get one alert when response times are back to their usual speed. The server took longer to answer.')
    expect(banner).not.toHaveTextContent(/ms/)
  })

  it('shades the usual range only once the baseline is ready', async () => {
    mount({ ...base, usual_response: { status: 'ready', p50_ms: 180, p90_ms: 420, limit_ms: 630, ...hourly } })
    expect(await screen.findByRole('img', { name: /The shaded band is the usual range for each hour/ })).toBeInTheDocument()
  })

  it('draws no band from a baseline still learning, even when it has values', async () => {
    mount({ ...base, slow_usual: true, usual_response: { ...base.usual_response, p50_ms: 180, p90_ms: 420, limit_ms: 630, ...hourly } })
    expect(await screen.findByRole('img', { name: /Average response time/ })).toBeInTheDocument()
    expect(screen.queryByRole('img', { name: /shaded band/ })).not.toBeInTheDocument()
  })

  it('leads with uptime and response time, then the certificate and badge side by side', async () => {
    mount({ ...base, ssl: { expires_at: '2027-02-01T00:00:00Z', checked_at: '2026-12-15T11:59:00Z', days_remaining: 48, status: 'valid' } })
    const cert = await screen.findByRole('heading', { name: 'SSL certificate' })
    const badge = screen.getByRole('heading', { name: 'Uptime badge' })
    const range = screen.getByRole('radio', { name: 'Last 24 hours' })
    const chart = await screen.findByRole('img', { name: /Average response time/ })
    const before = (a: Element, b: Element) => Boolean(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING)
    expect(before(range, cert)).toBe(true)
    expect(before(chart, cert)).toBe(true)
    expect(cert.closest('.detail-pair')).not.toBeNull()
    expect(cert.closest('.detail-pair')).toBe(badge.closest('.detail-pair'))
    expect(before(badge, screen.getByText(/monthly PDF report/))).toBe(true)
  })
})

describe('MonitorDetailPage, check history', () => {
  const result = { id: 1, checked_at: '2026-12-15T11:59:00Z', success: false, http_status_code: 502, response_time_ms: 300, error_category: 'http_status',
    error_summary: 'Received HTTP 502', in_maintenance: false, region: '', trace_id: '0af7651916cd43dd8448eb211c80319c' }

  it('links a check to its trace when the monitor has a trace link', async () => {
    mount({ ...base, trace_context: true }, [{ ...result, trace_url: 'https://jaeger.example.com/trace/0af7651916cd43dd8448eb211c80319c' }])
    expect(await screen.findByRole('link', { name: 'Open trace' })).toHaveAttribute('href', 'https://jaeger.example.com/trace/0af7651916cd43dd8448eb211c80319c')
  })

  it('shows only the trace ID without one', async () => {
    mount({ ...base, trace_context: true }, [result])
    expect(await screen.findByText('0af7651916cd43dd8448eb211c80319c')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Open trace' })).toBeNull()
  })
})

describe('MonitorDetailPage, private locations', () => {
  it('names each private location and says whether its agent is running', async () => {
    const pl = (name: string, o: object) => ({ region: `pl:${name}`, name, status: 'unknown', last_checked_at: null, last_error: null, private: true, ...o })
    mount({ ...base, private_location_ids: ['a', 'b', 'c'] }, [],
      [pl('Office', { status: 'up' }), pl('Lab', { waiting: true }), pl('Warehouse', { offline: true })])
    const row = async (name: string) => (await screen.findByText(name)).closest('tr')!
    expect(await row('Office')).toHaveTextContent('Online')
    expect(await row('Lab')).toHaveTextContent('Waiting for its agent')
    expect(await row('Lab')).not.toHaveTextContent('Location offline')
    expect(await row('Warehouse')).toHaveTextContent('Location offline')
    expect(screen.getByText(/It runs from your private locations/)).toBeInTheDocument()
  })

  it('says when a location’s agent needs an update, even before it counts as offline', async () => {
    const pl = (name: string, o: object) => ({ region: `pl:${name}`, name, status: 'up', last_checked_at: null, last_error: null, private: true, ...o })
    mount({ ...base, private_location_ids: ['a', 'b'] }, [],
      [pl('Office', { update_needed: true }), pl('Lab', { offline: true, update_needed: true })])
    const row = async (name: string) => (await screen.findByText(name)).closest('tr')!
    for (const name of ['Office', 'Lab']) {
      expect(await row(name)).toHaveTextContent('Agent needs an update')
      expect(await row(name)).not.toHaveTextContent(/Online|Location offline/)
    }
  })
})
