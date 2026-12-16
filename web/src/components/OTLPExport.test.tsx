import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { OTLPExportSetting, OTLPExportState } from '../api'
import { OTLPExport } from './OTLPExport'
import { answerConfirm } from '../testConfirm'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const saved = (o: Partial<OTLPExportSetting> = {}): OTLPExportSetting => ({
  endpoint: 'https://otlp.example.com/v1/traces', headers: [{ name: 'Authorization', set: true }], enabled: true,
  last_success_at: null, last_error: null, last_error_at: null, ...o,
})

type Handler = (body: Record<string, unknown> | undefined) => Promise<Response>

function setup(state: OTLPExportState, opts: { owner?: boolean; put?: Handler; test?: () => Promise<Response> } = {}) {
  document.cookie = 'csrf_token=t; path=/'
  const calls: { m: string; url: string; body?: Record<string, unknown> }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      const m = init?.method ?? 'GET'
      const body = init?.body ? (JSON.parse(init.body as string) as Record<string, unknown>) : undefined
      calls.push({ m, url, body })
      if (url.endsWith('/otlp-export/test')) return opts.test ? opts.test() : json(200, { ok: true, status: 200 })
      if (url.endsWith('/otlp-export') && m === 'PUT') return opts.put ? opts.put(body) : json(200, state)
      if (url.endsWith('/otlp-export') && m === 'DELETE') return Promise.resolve(new Response(null, { status: 204 }))
      if (url.endsWith('/otlp-export')) return json(200, state)
      return json(404, {})
    }),
  )
  render(
    <MemoryRouter>
      <OTLPExport isOwner={opts.owner ?? true} />
    </MemoryRouter>,
  )
  return calls
}

describe('OTLPExport', () => {
  it('points to the plans when the plan does not include it', async () => {
    setup({ included: false, setting: null })
    expect(await screen.findByText(/Included in the Pro and Agency plans/)).toBeInTheDocument()
    expect(screen.queryByLabelText('OTLP endpoint')).not.toBeInTheDocument()
  })

  it('saves a new endpoint with a header', async () => {
    const calls = setup({ included: true, setting: null }, { put: () => json(200, { included: true, setting: saved() }) })
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('OTLP endpoint'), 'https://otlp.example.com')
    await user.click(screen.getByRole('button', { name: 'Add a header' }))
    await user.type(screen.getByLabelText('Header 1 name'), 'Authorization')
    await user.type(screen.getByLabelText('Header 1 value'), 'Bearer s3cret')
    await user.click(screen.getByRole('button', { name: 'Start sending' }))
    const put = calls.find((c) => c.m === 'PUT')
    expect(put?.body).toEqual({ endpoint: 'https://otlp.example.com', headers: [{ name: 'Authorization', value: 'Bearer s3cret' }], enabled: true })
    // Saved: the value is gone from the form, and the field says one is kept.
    expect(await screen.findByLabelText('Header 1 value')).toHaveValue('')
    expect(screen.getByLabelText('Header 1 value')).toHaveAttribute('placeholder', 'Saved')
    expect(screen.getByLabelText('OTLP endpoint')).toHaveValue('https://otlp.example.com/v1/traces')
  })

  it('keeps a saved header value by sending only its name', async () => {
    const calls = setup({ included: true, setting: saved() })
    const user = userEvent.setup()
    const endpoint = await screen.findByLabelText('OTLP endpoint')
    await user.clear(endpoint)
    await user.type(endpoint, 'https://other.example.com')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(calls.find((c) => c.m === 'PUT')?.body).toEqual({ endpoint: 'https://other.example.com', headers: [{ name: 'Authorization' }], enabled: true })
  })

  it('shows field errors from the server', async () => {
    setup({ included: true, setting: null }, {
      put: () => json(400, { error: { code: 'VALIDATION_ERROR', message: 'x', details: { fields: { endpoint: 'must use port 443 (HawkEye sends only to the standard https port)' } } } }),
    })
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('OTLP endpoint'), 'https://otlp.example.com:4318')
    await user.click(screen.getByRole('button', { name: 'Start sending' }))
    expect(await screen.findByText(/must use port 443/)).toBeInTheDocument()
  })

  it('sends a test span and says what the endpoint answered', async () => {
    setup({ included: true, setting: saved() }, { test: () => json(200, { ok: false, status: 401, message: 'the endpoint answered HTTP 401: bad token' }) })
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Send a test span' }))
    expect(await screen.findByText(/The test span was not accepted: the endpoint answered HTTP 401: bad token/)).toBeInTheDocument()
  })

  it('shows the last failure when it came after the last success', async () => {
    setup({ included: true, setting: saved({ last_success_at: '2026-12-01T10:00:00Z', last_error_at: '2026-12-01T11:00:00Z', last_error: 'the endpoint answered HTTP 503' }) })
    expect(await screen.findByText(/Last attempt failed .*: the endpoint answered HTTP 503/)).toBeInTheDocument()
  })

  it('removes the setting after confirming', async () => {
    const calls = setup({ included: true, setting: saved() })
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Remove' }))
    await answerConfirm('Remove')
    expect(calls.some((c) => c.m === 'DELETE')).toBe(true)
    expect(await screen.findByRole('button', { name: 'Start sending' })).toBeInTheDocument()
  })

  it('shows members where spans go, without a form', async () => {
    setup({ included: true, setting: saved() }, { owner: false })
    expect(await screen.findByText('https://otlp.example.com/v1/traces')).toBeInTheDocument()
    expect(screen.queryByLabelText('OTLP endpoint')).not.toBeInTheDocument()
  })
})
