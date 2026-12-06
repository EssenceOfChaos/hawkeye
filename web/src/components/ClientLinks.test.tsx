import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { ClientLinks } from './ClientLinks'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const URL_ONCE = 'https://hawkeye.observer/client#AbCdEfGhIjKlMnOpQrStUv'

const link = (o: Record<string, unknown> = {}) => ({
  id: 'l1', name: 'Acme Corp', tag_id: 't1', tag_name: 'Acme', monitors: 3, token_hint: 'AbCdEf', show_causes: false, show_reports: true,
  expires_at: null, created_by: 'me@example.com', created_at: '2026-12-01T10:00:00Z', replaced_at: null, last_viewed_at: null, ...o,
})

function renderLinks({ role = 'owner', links = [link()], limit = 3, at = '/status-pages' }: { role?: string; links?: unknown[]; limit?: number; at?: string } = {}) {
  document.cookie = 'csrf_token=t; path=/'
  const calls: { m: string; url: string; body?: string }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const m = init?.method ?? 'GET'
    calls.push({ m, url, body: init?.body as string | undefined })
    if (url.includes('/auth/me')) return json(200, { user: { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [{ id: 'o', name: 'Org', role }] })
    if (url.endsWith('/tags')) return json(200, { tags: [{ id: 't1', name: 'Acme', color: null, monitor_count: 3 }, { id: 't2', name: 'Globex', color: null, monitor_count: 1 }] })
    if (url.endsWith('/client-links') && m === 'POST') return json(201, { client_link: link({ id: 'l2', name: 'Globex' }), url: URL_ONCE })
    if (url.endsWith('/replace')) return json(200, { client_link: link(), url: URL_ONCE })
    if (m === 'DELETE') return Promise.resolve(new Response(null, { status: 204 }))
    if (url.endsWith('/client-links')) return json(200, { client_links: links, limit })
    return json(404, {})
  }))
  render(
    <MemoryRouter initialEntries={[at]}>
      <AuthProvider>
        <Routes><Route path="/status-pages" element={<ClientLinks />} /></Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
  return calls
}

describe('ClientLinks', () => {
  it('lists links with a hint of the address, never the address itself', async () => {
    renderLinks()
    expect(await screen.findByText('Acme Corp')).toBeInTheDocument()
    expect(screen.getByText('…/client#AbCdEf…')).toBeInTheDocument()
    expect(screen.getByText('Not yet')).toBeInTheDocument()
    expect(screen.getByText(/1 of 3 client links used/)).toBeInTheDocument()
    expect(screen.queryByText(URL_ONCE)).not.toBeInTheDocument()
  })

  it('makes a link for a tag and shows its address once, with what sharing it means', async () => {
    const calls = renderLinks()
    await userEvent.click(await screen.findByRole('button', { name: 'New client link' }))
    await userEvent.type(screen.getByLabelText('Client’s name'), 'Globex')
    await screen.findByRole('option', { name: 'Globex (1 monitor)' })
    await userEvent.selectOptions(screen.getByLabelText('Monitors with the tag'), 't2')
    await userEvent.click(screen.getByRole('button', { name: 'Make the link' }))
    expect(await screen.findByRole('textbox', { name: 'Client link address' })).toHaveValue(URL_ONCE)
    expect(screen.getByText(/can’t be shown again/)).toBeInTheDocument()
    const post = calls.find((c) => c.m === 'POST' && c.url.endsWith('/client-links'))!
    expect(JSON.parse(post.body!)).toEqual({ name: 'Globex', tag_id: 't2', show_causes: false, show_reports: true, expires_at: null })
    await userEvent.click(screen.getByRole('button', { name: 'I’ve copied it' }))
    expect(screen.queryByRole('textbox', { name: 'Client link address' })).not.toBeInTheDocument()
  })

  it('replaces and revokes only after confirming', async () => {
    const calls = renderLinks()
    // The confirm dialog's button has the same name as the row's: the last one is the dialog's.
    await userEvent.click(await screen.findByRole('button', { name: 'Make a new link' }))
    await userEvent.click(screen.getAllByRole('button', { name: 'Make a new link' }).at(-1)!)
    expect(await screen.findByRole('textbox', { name: 'Client link address' })).toHaveValue(URL_ONCE)
    await userEvent.click(screen.getByRole('button', { name: 'Revoke' }))
    await userEvent.click(screen.getAllByRole('button', { name: 'Revoke' }).at(-1)!)
    await waitFor(() => expect(calls.some((c) => c.m === 'DELETE' && c.url.endsWith('/client-links/l1'))).toBe(true))
  })

  it('opens the form with the tag chosen when a tag was shared from the Monitors page', async () => {
    renderLinks({ at: '/status-pages?share=t2' })
    await screen.findByRole('option', { name: 'Globex (1 monitor)' })
    expect(screen.getByLabelText('Monitors with the tag')).toHaveValue('t2')
  })

  it('lets members see links but change nothing', async () => {
    renderLinks({ role: 'member' })
    expect(await screen.findByText('Acme Corp')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'New client link' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Revoke' })).not.toBeInTheDocument()
  })

  it('says which plans include client links when this one doesn’t', async () => {
    renderLinks({ links: [], limit: 0 })
    expect(await screen.findByText(/included in the Pro and Agency plans/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'New client link' })).not.toBeInTheDocument()
  })
})
