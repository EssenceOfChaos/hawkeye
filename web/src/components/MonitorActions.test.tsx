import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Monitor } from '../api'
import type { NoticeState } from './PageNotice'
import { MonitorActions } from './MonitorActions'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const base = {
  id: 'm1', name: 'Shop front', enabled: true, in_maintenance: false, maintenance_until: null, maintenance_endable: false,
  stats_since: null, tags: [{ id: 't1', name: 'Acme', color: null }],
} as unknown as Monitor

type Call = { method: string; url: string; body: unknown }

function mount(props: Partial<Parameters<typeof MonitorActions>[0]> = {}, handler: (c: Call) => Promise<Response> = () => json(200, { monitor: base })) {
  const calls: Call[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const c = { method: init?.method ?? 'GET', url, body: init?.body ? JSON.parse(String(init.body)) : undefined }
    calls.push(c)
    return handler(c)
  }))
  const onChanged = vi.fn()
  function Edit() {
    const notice = (useLocation().state as NoticeState)?.notice
    return <p>Edit page{notice && `: ${notice.text}`}</p>
  }
  render(
    <MemoryRouter initialEntries={['/monitors']}>
      <Routes>
        <Route path="/monitors" element={<MonitorActions monitor={base} canAdd={{ ok: true }} maintenance={{ ok: true }} onChanged={onChanged} {...props} />} />
        <Route path="/monitors/:id/edit" element={<Edit />} />
      </Routes>
    </MemoryRouter>,
  )
  return { calls, onChanged }
}

const open = () => userEvent.click(screen.getByRole('button', { name: 'Actions for Shop front' }))
const items = () => [...screen.getByRole('group', { name: 'Actions for Shop front' }).querySelectorAll('a, button')]

describe('MonitorActions', () => {
  it('lists the actions in order and closes on Escape, back to the button', async () => {
    mount()
    await open()
    expect(items().map((el) => el.textContent)).toEqual(['Edit', 'Tags…', 'Maintenance…', 'Clone', 'Pause', 'Reset stats', 'Delete'])
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('group', { name: 'Actions for Shop front' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Actions for Shop front' })).toHaveFocus()
  })

  it('offers Resume for a paused monitor', async () => {
    mount({ monitor: { ...base, enabled: false } })
    await open()
    expect(screen.getByRole('button', { name: 'Resume' })).toBeInTheDocument()
  })

  it('clones and opens the copy to edit, with a notice', async () => {
    const { calls } = mount({}, () => json(201, { monitor: { ...base, id: 'm2', name: 'Shop front (copy)' } }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: 'Clone' }))
    expect(await screen.findByText('Edit page: Copied as paused. Change what you need, then resume it.')).toBeInTheDocument()
    expect(calls.at(-1)).toMatchObject({ method: 'POST', url: '/api/v1/monitors/m1/clone' })
  })

  it('disables Clone with the reason when no monitor can be added', async () => {
    mount({ canAdd: { ok: false, reason: 'Your plan has no monitors left' } })
    await open()
    expect(screen.getByRole('button', { name: 'Clone' })).toBeDisabled()
    expect(screen.getByText('Your plan has no monitors left')).toBeInTheDocument()
  })

  it('asks before resetting stats, then resets them', async () => {
    const { calls, onChanged } = mount()
    await open()
    await userEvent.click(screen.getByRole('button', { name: 'Reset stats' }))
    // The menu closes first, so the only "Reset stats" button left is the dialog's.
    expect(screen.getByText("Start this monitor's stats fresh?")).toBeInTheDocument()
    expect(screen.getByText('Uptime, charts, reports, badges, status pages and client links will count from now. Nothing is deleted, and you can restore the earlier history from this monitor\'s page.')).toBeInTheDocument()
    expect(calls).toHaveLength(0)
    await userEvent.click(screen.getByRole('button', { name: 'Reset stats', hidden: true }))
    await waitFor(() => expect(calls).toContainEqual(expect.objectContaining({ method: 'POST', url: '/api/v1/monitors/m1/reset-stats' })))
    await waitFor(() => expect(onChanged).toHaveBeenCalled())
  })

  it('starts maintenance for a chosen time', async () => {
    const { calls, onChanged } = mount({}, () => json(201, { maintenance_window: { id: 'w1' } }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: 'Maintenance…' }))
    expect(screen.getByText('Start maintenance now for')).toBeInTheDocument()
    expect(['15 minutes', '30 minutes', '1 hour', '2 hours', '4 hours'].map((n) => screen.getByRole('button', { name: n }))).toHaveLength(5)
    await userEvent.click(screen.getByRole('button', { name: '1 hour' }))
    await waitFor(() => expect(calls).toContainEqual(expect.objectContaining({ method: 'POST', url: '/api/v1/monitors/m1/maintenance', body: { duration_minutes: 60 } })))
    await waitFor(() => expect(onChanged).toHaveBeenCalled())
  })

  it('ends its own maintenance', async () => {
    const until = '2026-12-13T18:00:00Z'
    const { calls } = mount({ monitor: { ...base, in_maintenance: true, maintenance_until: until, maintenance_endable: true } }, () => json(200, { ended: 1 }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: 'End maintenance' }))
    await waitFor(() => expect(calls).toContainEqual(expect.objectContaining({ method: 'DELETE', url: '/api/v1/monitors/m1/maintenance' })))
  })

  it('links to the Maintenance page when the window covers other monitors too', async () => {
    mount({ monitor: { ...base, in_maintenance: true, maintenance_until: '2026-12-13T18:00:00Z', maintenance_endable: false } })
    await open()
    expect(screen.getByRole('link', { name: /^In maintenance until / })).toHaveAttribute('href', '/maintenance')
  })

  it('points to the plans when maintenance needs an upgrade', async () => {
    mount({ maintenance: { ok: false, upgrade: true } })
    await open()
    await userEvent.click(screen.getByRole('button', { name: 'Maintenance…' }))
    expect(screen.getByText(/Maintenance windows are included in Pro and Agency/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'See plans' })).toHaveAttribute('href', '/billing')
  })

  it('tells a member only the owner can start maintenance', async () => {
    mount({ maintenance: { ok: false, reason: 'Only the owner can start maintenance' } })
    await open()
    expect(screen.getByRole('button', { name: 'Maintenance…' })).toBeDisabled()
    expect(screen.getByText('Only the owner can start maintenance')).toBeInTheDocument()
  })

  it('adds and removes tags one change at a time', async () => {
    const { calls, onChanged } = mount({}, (c) => c.url.endsWith('/tags')
      ? json(200, { tags: [{ id: 't1', name: 'Acme', color: null, monitor_count: 1 }, { id: 't2', name: 'Beta', color: null, monitor_count: 0 }] })
      : json(200, { updated: 1 }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: 'Tags…' }))
    const acme = await screen.findByRole('checkbox', { name: 'Acme' })
    expect(acme).toBeChecked()
    await userEvent.click(screen.getByRole('checkbox', { name: 'Beta' }))
    await waitFor(() => expect(calls).toContainEqual(expect.objectContaining({ method: 'POST', url: '/api/v1/monitors/bulk', body: { monitor_ids: ['m1'], action: 'add_tags', tag_ids: ['t2'] } })))
    await userEvent.click(acme)
    await waitFor(() => expect(calls).toContainEqual(expect.objectContaining({ body: { monitor_ids: ['m1'], action: 'remove_tags', tag_ids: ['t1'] } })))
    expect(onChanged).toHaveBeenCalled()
  })
})
