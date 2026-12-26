import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import type { StoredImport } from '../imports'
import { ChecklyImportPage } from './ChecklyImportPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const KEY = 'cu-checkly-test-key'
const LABEL = 'Checkly API key'

const stored: StoredImport = {
  id: 'imp-1', source: 'checkly', created_at: '2026-12-26T10:00:00Z', expires_at: '2099-01-01T00:00:00Z', applied_at: null, result: null,
  preview: { source: 'checkly', questions: [], notes: [],
    items: [
      { ref: 'ck:monitor:1', kind: 'monitor', name: 'Orders API', outcome: 'as_is', changes: [], paused: false },
      { ref: 'ck:monitor:2', kind: 'monitor', name: 'Checkout flow', outcome: 'cant_move', paused: false,
        changes: [{ reason: 'monitor_type_browser', text: 'HawkEye doesn’t have browser checks yet.' }] },
    ] },
}

const twoAccounts = () => json(409, { error: { code: 'CHOOSE_ACCOUNT', message: 'This key can see several accounts. Choose one.',
  details: { accounts: [{ id: 'a1', name: 'Acme' }, { id: 'a2', name: 'Acme staging' }] } } })

function setup(reply: (body: { key: string; account_id?: string }) => Promise<Response> = () => json(201, stored)) {
  document.cookie = 'csrf_token=t; path=/'
  const posts: { url: string; body: { key: string; account_id?: string } }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (url.includes('/auth/me')) {
      return json(200, { user: { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [{ id: 'o', name: 'Acme', role: 'owner' }] })
    }
    if (init?.method === 'POST') {
      const body = JSON.parse(init.body as string)
      posts.push({ url, body })
      return reply(body)
    }
    return json(404, { error: { code: 'NOT_FOUND', message: 'Not found.' } })
  }))
  render(
    <MemoryRouter initialEntries={['/monitors/import/checkly']}>
      <AuthProvider>
        <Routes><Route path="/monitors/import/checkly" element={<ChecklyImportPage pollMs={10} />} /></Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
  return posts
}

async function read() {
  await userEvent.type(await screen.findByLabelText(LABEL), KEY)
  await userEvent.click(screen.getByRole('button', { name: 'Read my account' }))
}

describe('ChecklyImportPage', () => {
  it('reads the account and shows the preview, without keeping the key', async () => {
    const posts = setup()
    expect(await screen.findByRole('heading', { name: 'Import from Checkly' })).toBeInTheDocument()
    await read()
    expect(await screen.findByRole('checkbox', { name: 'Orders API' })).toBeInTheDocument()
    expect(posts).toHaveLength(1)
    expect(posts[0].url).toMatch(/\/imports\/checkly$/)
    expect(posts[0].body).toEqual({ key: KEY })
    expect(document.body.innerHTML).not.toContain(KEY)
    await userEvent.click(screen.getByRole('button', { name: 'Start over' }))
    expect(await screen.findByLabelText(LABEL)).toHaveValue('')
  })

  it('says which key to make and to delete it afterward', async () => {
    setup()
    expect(await screen.findByText('In Checkly: Account settings → API keys. On a paid plan, make a service key with the Read Only role. HawkEye uses it once, only to read, and doesn’t keep it. Delete it in Checkly when you’re done.')).toBeInTheDocument()
  })

  it('asks which account when the key sees several, and reads the one chosen', async () => {
    const posts = setup((b) => (b.account_id ? json(201, stored) : twoAccounts()))
    await read()
    expect(await screen.findByRole('group', { name: 'Which account do you want to move?' })).toBeInTheDocument()
    const go = screen.getByRole('button', { name: 'Read this account' })
    expect(go).toBeDisabled()
    await userEvent.click(screen.getByRole('radio', { name: 'Acme staging' }))
    await userEvent.click(go)
    expect(await screen.findByRole('checkbox', { name: 'Orders API' })).toBeInTheDocument()
    expect(posts.map((p) => p.body)).toEqual([{ key: KEY }, { key: KEY, account_id: 'a2' }])
  })

  it('forgets the key when starting over instead of choosing', async () => {
    setup(twoAccounts)
    await read()
    await userEvent.click(await screen.findByRole('button', { name: 'Start over' }))
    expect(await screen.findByLabelText(LABEL)).toHaveValue('')
  })

  it('shows key errors under the field, and account errors in the choice', async () => {
    setup((b) => (b.account_id
      ? json(400, { error: { code: 'VALIDATION_ERROR', message: 'x', details: { fields: { account_id: 'This key can’t see that account.' } } } })
      : b.key === KEY ? twoAccounts() : json(400, { error: { code: 'VALIDATION_ERROR', message: 'x', details: { fields: { key: 'Checkly didn’t accept this key.' } } } })))
    await userEvent.type(await screen.findByLabelText(LABEL), 'wrong')
    await userEvent.click(screen.getByRole('button', { name: 'Read my account' }))
    expect(await screen.findByText('Checkly didn’t accept this key.')).toBeInTheDocument()
    await userEvent.clear(screen.getByLabelText(LABEL))
    await read()
    await userEvent.click(await screen.findByRole('radio', { name: 'Acme' }))
    await userEvent.click(screen.getByRole('button', { name: 'Read this account' }))
    expect(await screen.findByText('This key can’t see that account.')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('radio', { name: 'Acme' })).toBeChecked())
  })
})
