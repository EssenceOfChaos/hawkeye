import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { MonitorFormPage } from './MonitorFormPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function setup(path = '/monitors/new', monitor?: unknown) {
  document.cookie = 'csrf_token=t; path=/'
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 60 } } })
      if (url.endsWith('/regions')) return json(200, {})
      if (init?.method === 'POST' || init?.method === 'PATCH') return json(201, { monitor: {} })
      if (url.includes('/uptime')) return json(200, { uptime: { avg_response_ms: null } })
      if (monitor && url.endsWith('/monitors/m1')) return json(200, { monitor })
      return json(200, {})
    }),
  )
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/monitors/new" element={<MonitorFormPage />} />
        <Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} />
        <Route path="/monitors" element={<h1>Monitor list</h1>} />
        <Route path="/monitors/:id" element={<h1>Monitor page</h1>} />
      </Routes>
    </MemoryRouter>,
  )
}

async function paste(label: string, text: string) {
  await userEvent.click(screen.getByLabelText(label))
  await userEvent.paste(text)
}

const sent = () => {
  const call = vi.mocked(globalThis.fetch).mock.calls.find(([, init]) => init?.method === 'POST' || init?.method === 'PATCH')!
  return JSON.parse(call[1]!.body as string)
}

// These fill in the form, which takes several seconds when the full suite runs in parallel.
describe('GraphQL requests on the monitor form', { timeout: 20_000 }, () => {
  it('offers GraphQL only for POST, and sends a query as a read with the errors check', async () => {
    setup()
    await paste('Name', 'Shop API')
    await userEvent.clear(screen.getByLabelText('URL'))
    await paste('URL', 'https://api.example.com/graphql')
    await userEvent.click(screen.getByText('Request'))
    expect(screen.queryByRole('radio', { name: 'GraphQL' })).not.toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'POST')
    expect(screen.getByText(/This request is repeated on every check/)).toBeInTheDocument()

    await userEvent.click(screen.getByRole('radio', { name: 'GraphQL' }))
    expect(screen.queryByLabelText('Request body (optional)')).not.toBeInTheDocument()
    await paste('GraphQL query', 'query Products($first: Int) { products(first: $first) { id } }')
    await paste('Variables (optional)', '{"first": 3}')
    // A query only reads: no warning, the plan's interval, and re-checked before alerting.
    expect(screen.getByText('A query only reads, so it can run as often as your plan allows.')).toBeInTheDocument()
    expect(screen.queryByText(/This request is repeated on every check/)).not.toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: 'Re-check right away before alerting' })).toBeChecked()
    expect(document.querySelector('#request summary')).toHaveTextContent('POST, a GraphQL request')

    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    expect(sent()).toMatchObject({
      method: 'POST',
      body: null,
      graphql: { query: 'query Products($first: Int) { products(first: $first) { id } }', variables: { first: 3 } },
      assertions: [{ type: 'json_path', path: 'errors[0]', operator: 'not_exists' }],
    })
  })

  it('treats a mutation as a write, and asks which operation to run when there are several', async () => {
    setup()
    await userEvent.click(screen.getByText('Request'))
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'POST')
    await userEvent.click(screen.getByRole('radio', { name: 'GraphQL' }))
    await paste('GraphQL query', 'query Read { a } mutation Touch { touch }')
    expect(screen.getByText(/holds several operations/)).toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Operation to run'), 'Touch')
    expect(screen.getByText(/A mutation changes data on every check/)).toBeInTheDocument()
    expect(screen.getByText(/Use a mutation only on an endpoint/)).toBeInTheDocument()
    expect(screen.getByText(/GraphQL mutations run at most every 5 minutes/)).toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Operation to run'), 'Read')
    expect(screen.queryByText(/Use a mutation only on an endpoint/)).not.toBeInTheDocument()

    // An operation chosen earlier and then deleted from the query stays shown, so it can be cleared.
    await userEvent.selectOptions(screen.getByLabelText('Operation to run'), 'Touch')
    await userEvent.clear(screen.getByLabelText('GraphQL query'))
    await paste('GraphQL query', 'query Read { a }')
    expect(screen.getByText('This query has no operation named Touch.')).toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Operation to run'), '')
    expect(screen.getByText('A query only reads, so it can run as often as your plan allows.')).toBeInTheDocument()
    expect(screen.queryByLabelText('Operation to run')).not.toBeInTheDocument()
  })

  it('keeps what was typed when switching between text and GraphQL, and back to text for another method', async () => {
    setup()
    await userEvent.click(screen.getByText('Request'))
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'POST')
    await paste('Request body (optional)', '{"query":"{ me { id } }","variables":{"x":1}}')
    await userEvent.click(screen.getByRole('radio', { name: 'GraphQL' }))
    expect(screen.getByLabelText('GraphQL query')).toHaveValue('{ me { id } }')
    expect(screen.getByLabelText('Variables (optional)')).toHaveValue('{\n  "x": 1\n}')
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'PUT')
    expect(screen.queryByRole('radio', { name: 'GraphQL' })).not.toBeInTheDocument()
    expect(screen.getByLabelText('Request body (optional)')).toHaveValue('{"query":"{ me { id } }","variables":{"x":1}}')
  })

  it('fills in GraphQL from a pasted cURL command', async () => {
    setup()
    await userEvent.click(screen.getByRole('button', { name: 'Paste a cURL command' }))
    await paste('cURL command', `curl https://api.example.com/graphql -H 'Content-Type: application/json' --data-raw '{"query":"query { status }"}'`)
    await userEvent.click(screen.getByRole('button', { name: 'Fill in the form' }))
    await waitFor(() => expect(screen.getByRole('radio', { name: 'GraphQL' })).toBeChecked())
    expect(screen.getByLabelText('GraphQL query')).toHaveValue('query { status }')
    expect(screen.getByText(/A GraphQL request, so it’s filled in as one/)).toBeInTheDocument()
  })

  it('opens a saved GraphQL monitor with its query, and saves it again as GraphQL', async () => {
    setup('/monitors/m1/edit', {
      id: 'm1', type: 'http', name: 'Shop API', url: 'https://api.example.com/graphql', method: 'POST', headers: [], body: null, body_format: 'graphql',
      graphql: { query: 'query { status }', variables: null, operation_name: null, operation: 'query' },
      auth: { type: 'none', secret_set: false }, assertions: [{ type: 'json_path', path: 'errors[0]', operator: 'not_exists' }],
      expected_status_codes: [], check_interval_seconds: 60, effective_check_interval_seconds: 60, regions: [], recheck: 'auto', flap_suppression: true,
    })
    expect(await screen.findByLabelText('GraphQL query')).toHaveValue('query { status }')
    expect(screen.getByRole('radio', { name: 'GraphQL' })).toBeChecked()
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() => expect(sent()).toMatchObject({ body: null, graphql: { query: 'query { status }' } }))
  })
})
