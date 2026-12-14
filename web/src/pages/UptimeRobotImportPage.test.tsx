import { useEffect } from 'react'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import type { ImportResult, StoredImport } from '../imports'
import { UptimeRobotImportPage } from './UptimeRobotImportPage'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const KEY = 'ur-read-only-test-key'

const stored = (over: Partial<StoredImport> = {}): StoredImport => ({
  id: 'imp-1', source: 'uptimerobot', created_at: '2026-12-14T10:00:00Z', expires_at: '2099-01-01T00:00:00Z', applied_at: null, result: null,
  preview: {
    source: 'uptimerobot',
    items: [
      { ref: 'ur:monitor:1', kind: 'monitor', name: 'Shop', outcome: 'as_is', changes: [], paused: false },
      { ref: 'ur:monitor:2', kind: 'monitor', name: 'Blog', outcome: 'as_is', changes: [], paused: false },
      { ref: 'ur:monitor:3', kind: 'monitor', name: 'Fast check', outcome: 'ask', changes: [], paused: false },
    ],
    questions: [{ id: 'q1', reason: 'interval_too_short', about: ['ur:monitor:3'], text: '1 monitor checks every 30 seconds.',
      options: [{ value: 'plan_fastest', label: 'Check them every 60 seconds', recommended: true }, { value: 'skip', label: 'Leave them out', recommended: false }] }],
    notes: [],
  },
  ...over,
})

const result: ImportResult = {
  created: [{ ref: 'ur:monitor:1', kind: 'monitor', name: 'Shop', id: 'm-1' }], existing: [], skipped: [], failed: [], to_do: [],
}

type Handler = (url: string, init?: RequestInit) => Promise<Response> | undefined

const where = { current: '' }
function Where() {
  const loc = useLocation()
  useEffect(() => {
    where.current = loc.pathname + loc.search
  }, [loc])
  return null
}

function setup(opts: { role?: 'owner' | 'member'; verified?: boolean; at?: string; handle?: Handler } = {}) {
  document.cookie = 'csrf_token=t; path=/'
  const calls: { m: string; url: string; body?: unknown }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    const m = init?.method ?? 'GET'
    calls.push({ m, url, body: init?.body ? JSON.parse(init.body as string) : undefined })
    if (url.includes('/auth/me')) {
      return json(200, {
        user: { id: 'u', email: 'me@example.com', email_verified_at: opts.verified === false ? null : '2026-01-01T00:00:00Z' },
        organizations: [{ id: 'o', name: 'Acme', role: opts.role ?? 'owner' }],
      })
    }
    const custom = opts.handle?.(url, init)
    if (custom) return custom
    if (url.endsWith('/imports/uptimerobot') && m === 'POST') return json(201, stored())
    if (url.endsWith('/imports/imp-1/apply') && m === 'POST') return json(200, result)
    if (url.endsWith('/imports/imp-1')) return json(200, stored())
    return json(404, { error: { code: 'NOT_FOUND', message: 'Not found.' } })
  }))
  render(
    <MemoryRouter initialEntries={[opts.at ?? '/monitors/import/uptimerobot']}>
      <AuthProvider>
        <Routes>
          <Route path="/monitors/import/uptimerobot" element={<><UptimeRobotImportPage pollMs={10} /><Where /></>} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
  return calls
}

async function readAccount() {
  await userEvent.type(await screen.findByLabelText('UptimeRobot read-only API key'), KEY)
  await userEvent.click(screen.getByRole('button', { name: 'Read my account' }))
  await screen.findByText('1 monitor checks every 30 seconds.')
}

describe('UptimeRobotImportPage', () => {
  it('reads the account and shows the preview, without keeping the key', async () => {
    const calls = setup()
    await readAccount()
    expect(calls.find((c) => c.url.endsWith('/imports/uptimerobot'))?.body).toEqual({ key: KEY })
    await waitFor(() => expect(where.current).toBe('/monitors/import/uptimerobot?import=imp-1'))
    expect(document.body.innerHTML).not.toContain(KEY)
  })

  it('says uptime history does not move', async () => {
    setup()
    expect(await screen.findByText(/uptime history stays in UptimeRobot/i)).toBeInTheDocument()
  })

  it('keeps password managers away from the key: a plain field they are told to ignore', async () => {
    setup()
    const field = await screen.findByLabelText('UptimeRobot read-only API key')
    expect(field).toHaveAttribute('type', 'text')
    expect(field).toHaveAttribute('autocomplete', 'off')
    for (const a of ['data-1p-ignore', 'data-lpignore', 'data-bwignore']) expect(field).toHaveAttribute(a)
    expect(field).toHaveAttribute('data-form-type', 'other')
  })

  it('shows key errors under the field', async () => {
    setup({ handle: (url) => url.endsWith('/imports/uptimerobot')
      ? json(400, { error: { code: 'VALIDATION_ERROR', message: 'One or more fields are invalid.', details: { fields: { key: 'UptimeRobot didn’t accept this key.' } } } })
      : undefined })
    await userEvent.type(await screen.findByLabelText('UptimeRobot read-only API key'), KEY)
    await userEvent.click(screen.getByRole('button', { name: 'Read my account' }))
    expect(await screen.findByText('UptimeRobot didn’t accept this key.')).toBeInTheDocument()
  })

  it('applies with the answers and the unticked items, then shows the summary', async () => {
    const calls = setup()
    await readAccount()
    await userEvent.click(screen.getByRole('checkbox', { name: 'Blog' }))
    await userEvent.click(screen.getByRole('button', { name: 'Import 2 items' }))
    expect(await screen.findByRole('heading', { name: /Imported 1 item/ })).toBeInTheDocument()
    expect(calls.find((c) => c.url.endsWith('/apply'))?.body).toEqual({ answers: { q1: 'plan_fastest' }, leave: ['ur:monitor:2'] })
  })

  it('shows the summary when the apply response is lost', async () => {
    setup({ handle: (url, init) => {
      if (url.endsWith('/apply')) return Promise.reject(new TypeError('Failed to fetch'))
      if (url.endsWith('/imports/imp-1') && (init?.method ?? 'GET') === 'GET') return json(200, stored({ applied_at: '2026-12-14T10:05:00Z', result }))
      return undefined
    } })
    await readAccount()
    await userEvent.click(screen.getByRole('button', { name: /Import/ }))
    expect(await screen.findByRole('heading', { name: /Imported 1 item/ })).toBeInTheDocument()
  })

  it('waits while an apply is still running', async () => {
    let gets = 0
    setup({ handle: (url, init) => {
      if (url.endsWith('/apply')) return json(503, { error: { code: 'BUSY', message: 'busy' } })
      if (url.endsWith('/imports/imp-1') && (init?.method ?? 'GET') === 'GET') {
        gets++
        return json(200, gets < 3 ? stored({ applied_at: '2026-12-14T10:05:00Z' }) : stored({ applied_at: '2026-12-14T10:05:00Z', result }))
      }
      return undefined
    } })
    await readAccount()
    await userEvent.click(screen.getByRole('button', { name: /Import/ }))
    expect(await screen.findByText(/Still importing/)).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: /Imported 1 item/ })).toBeInTheDocument()
  })

  it('stops waiting and says to sign in when the session ends', async () => {
    let gets = 0
    setup({ handle: (url, init) => {
      if (url.endsWith('/apply')) return json(503, { error: { code: 'BUSY', message: 'busy' } })
      if (url.endsWith('/imports/imp-1') && (init?.method ?? 'GET') === 'GET') {
        gets++
        return gets === 1 ? json(200, stored({ applied_at: '2026-12-14T10:05:00Z' })) : json(401, { error: { code: 'UNAUTHENTICATED', message: 'Sign in.' } })
      }
      return undefined
    } })
    await readAccount()
    await userEvent.click(screen.getByRole('button', { name: /Import/ }))
    expect(await screen.findByText(/Your session has ended/)).toBeInTheDocument()
    const seen = gets
    await new Promise((r) => setTimeout(r, 60))
    expect(gets).toBe(seen)
  })

  it('goes back to the preview when an apply that stopped can run again', async () => {
    let gets = 0
    setup({ handle: (url, init) => {
      if (url.endsWith('/apply')) return json(503, { error: { code: 'BUSY', message: 'busy' } })
      if (url.endsWith('/imports/imp-1') && (init?.method ?? 'GET') === 'GET') {
        gets++
        return json(200, gets === 1 ? stored({ applied_at: '2026-12-14T10:05:00Z' }) : stored())
      }
      return undefined
    } })
    await readAccount()
    await userEvent.click(screen.getByRole('button', { name: /Import/ }))
    expect(await screen.findByText(/Still importing/)).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Import 3 items' })).toBeEnabled()
    expect(screen.queryByText(/Still importing/)).not.toBeInTheDocument()
  })

  it('reopens an import from the address', async () => {
    setup({ at: '/monitors/import/uptimerobot?import=imp-1' })
    expect(await screen.findByText('1 monitor checks every 30 seconds.')).toBeInTheDocument()
  })

  it('shows the summary of an import already applied', async () => {
    setup({ at: '/monitors/import/uptimerobot?import=imp-1', handle: (url) => url.endsWith('/imports/imp-1') ? json(200, stored({ applied_at: '2026-12-14T10:05:00Z', result })) : undefined })
    expect(await screen.findByRole('heading', { name: /Imported 1 item/ })).toBeInTheDocument()
  })

  it('says an expired or unknown import must be read again', async () => {
    setup({ at: '/monitors/import/uptimerobot?import=imp-1', handle: (url) => url.endsWith('/imports/imp-1') ? json(200, stored({ expires_at: '2020-01-01T00:00:00Z' })) : undefined })
    expect(await screen.findByText('This preview has expired. Read your account again.')).toBeInTheDocument()
    expect(screen.getByLabelText('UptimeRobot read-only API key')).toBeInTheDocument()
  })

  it('says an unknown import was not found', async () => {
    setup({ at: '/monitors/import/uptimerobot?import=nope' })
    expect(await screen.findByText('This import wasn’t found.')).toBeInTheDocument()
    expect(screen.getByLabelText('UptimeRobot read-only API key')).toBeInTheDocument()
  })

  it('tells a member what only the owner can import', async () => {
    setup({ role: 'member' })
    await readAccount()
    expect(screen.getByText(/Only the organization’s owner can add alert destinations, maintenance windows and status pages/)).toBeInTheDocument()
  })

  it('counts only monitors on a member’s Import button, as the rest needs the owner', async () => {
    const withPage = stored()
    withPage.preview.items.push({ ref: 'ur:psp:1', kind: 'status_page', name: 'Status', outcome: 'as_is', changes: [], paused: false })
    const handle = (url: string) => (url.endsWith('/imports/uptimerobot') ? json(201, withPage) : undefined)
    setup({ role: 'member', handle })
    await readAccount()
    expect(screen.getByRole('button', { name: 'Import 3 items' })).toBeInTheDocument()
  })

  it('needs a verified address to import', async () => {
    setup({ verified: false })
    await readAccount()
    expect(screen.getByRole('button', { name: /Import/ })).toBeDisabled()
    expect(screen.getByText('Verify your email address to import.')).toBeInTheDocument()
  })

  it('goes back to the key form when the credentials must be read again', async () => {
    setup({ handle: (url) => url.endsWith('/apply')
      ? json(409, { error: { code: 'READ_AGAIN', message: 'The passwords and addresses read from UptimeRobot couldn’t be opened, so nothing was imported. Read your UptimeRobot account again.' } })
      : undefined })
    await readAccount()
    await userEvent.click(screen.getByRole('button', { name: /Import/ }))
    expect(await screen.findByText(/couldn’t be opened, so nothing was imported/)).toBeInTheDocument()
    await waitFor(() => expect(screen.getByLabelText('UptimeRobot read-only API key')).toBeInTheDocument())
  })
})
