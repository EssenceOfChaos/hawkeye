import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactElement } from 'react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from './AuthProvider'
import { allMonitors } from './allMonitors'
import { MaintenancePage } from './pages/MaintenancePage'
import { ReportsPage } from './pages/ReportsPage'
import { StatusPageEditor } from './pages/StatusPageSettings'

afterEach(() => vi.unstubAllGlobals())
beforeEach(() => {
  document.cookie = 'csrf_token=t; path=/'
})

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

/** An account with `total` monitors, m1 (the newest) onward, served a page at a time as the API does. */
function account(total: number) {
  const calls: { m: string; url: string; body?: string }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ m: init?.method ?? 'GET', url, body: init?.body as string | undefined })
    const at = new URL(url, 'http://app.test')
    if (at.pathname.endsWith('/auth/me')) return json(200, { user: { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [{ id: 'o', name: 'Org', role: 'owner' }] })
    if (at.pathname.endsWith('/monitors')) {
      const limit = Number(at.searchParams.get('limit') ?? 25)
      const offset = Number(at.searchParams.get('offset') ?? 0)
      const all = Array.from({ length: total }, (_, i) => ({ id: `m${i + 1}`, name: `Site ${i + 1}` }))
      return json(200, { monitors: all.slice(offset, offset + Math.min(limit, 100)), total, limit, offset })
    }
    if (at.pathname.endsWith('/usage')) return json(200, { usage: { plan: { maintenance_enabled: true, history_retention_days: 365 }, monitors_used: total, monitor_limit: 1000 } })
    if (at.pathname.endsWith('/branding')) return json(200, { can_report: true, can_brand: true, branding: { display_name: '', has_logo: false, logo_width: 0, logo_height: 0, monthly_report_email: false } })
    if (at.pathname.endsWith('/maintenance-windows')) return json(200, { maintenance_windows: [], max: 50 })
    if (at.pathname.endsWith('/status-pages/p1')) return json(200, { status_page: { id: 'p1', slug: 'acme', title: 'Acme', description: '', published: true, monitors: [{ monitor_id: 'm2', display_name: '' }, { monitor_id: 'm230', display_name: 'The old shop' }] } })
    return json(404, {})
  }))
  return calls
}

const show = (page: ReactElement, path = '/') => render(
  <MemoryRouter initialEntries={[path]}>
    <AuthProvider>
      <Routes>
        <Route path="/status-pages/:pageID" element={page} />
        <Route path="*" element={page} />
      </Routes>
    </AuthProvider>
  </MemoryRouter>,
)

describe('an account with more monitors than one page of the API', () => {
  it('loads them all, in order', async () => {
    account(230)
    const all = await allMonitors()
    expect(all).toHaveLength(230)
    expect(all[229].id).toBe('m230')
    account(3)
    expect(await allMonitors()).toHaveLength(3)
  })

  it('keeps a monitor past the first hundred on a status page that is saved', async () => {
    const calls = account(230)
    show(<StatusPageEditor />, '/status-pages/p1')
    await userEvent.click(await screen.findByRole('button', { name: /^Save/ }))
    await waitFor(() => expect(calls.some((c) => c.m === 'PUT')).toBe(true))
    expect(JSON.parse(calls.find((c) => c.m === 'PUT')!.body!).monitors).toEqual([
      { monitor_id: 'm2', display_name: '' }, { monitor_id: 'm230', display_name: 'The old shop' },
    ])
  })

  it('finds one by name for a maintenance window', async () => {
    account(230)
    show(<MaintenancePage />)
    await userEvent.click(await screen.findByLabelText(/All monitors/))
    await userEvent.type(await screen.findByLabelText('Find a monitor by name'), 'site 230')
    expect(await screen.findByLabelText('Site 230')).toBeInTheDocument()
    expect(screen.queryByLabelText('Site 1')).not.toBeInTheDocument()
    expect(screen.getByText('1 found')).toBeInTheDocument()
  })

  it('offers a report for every one of them', async () => {
    account(230)
    show(<ReportsPage />)
    expect(await screen.findByRole('link', { name: 'Download PDF for Site 230' })).toBeInTheDocument()
  })

  it('shows no search box for a few monitors', async () => {
    account(3)
    show(<ReportsPage />)
    expect(await screen.findByRole('link', { name: 'Download PDF for Site 3' })).toBeInTheDocument()
    expect(screen.queryByLabelText('Find a monitor by name')).not.toBeInTheDocument()
  })
})
