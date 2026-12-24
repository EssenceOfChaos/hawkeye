import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { MonitorFormPage } from '../pages/MonitorFormPage'
import { WorkflowRun } from './WorkflowRun'
import { draftsFrom, secretsInput, stepsInput, usesWriteMethod } from '../workflowDrafts'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function setup(onPost: (url: string, body: Record<string, unknown>) => Promise<Response>) {
  document.cookie = 'csrf_token=t; path=/'
  const posts: { url: string; body: Record<string, unknown> }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 60, max_workflow_steps: 3 } } })
      if (init?.method === 'POST') {
        const body = JSON.parse(init.body as string)
        posts.push({ url, body })
        return onPost(url, body)
      }
      return json(200, {})
    }),
  )
  render(
    <MemoryRouter initialEntries={['/monitors/new?type=workflow']}>
      <Routes>
        <Route path="/monitors/new" element={<MonitorFormPage />} />
        <Route path="/monitors/:id" element={<h1>Monitor page</h1>} />
      </Routes>
    </MemoryRouter>,
  )
  return posts
}

async function buildTwoSteps() {
  const names = () => screen.getAllByLabelText('Name', { exact: true })
  await userEvent.type(names()[0], 'Checkout')
  await userEvent.clear(screen.getAllByLabelText('URL')[0])
  await userEvent.type(screen.getAllByLabelText('URL')[0], 'https://api.example.com/login')
  await userEvent.click(screen.getByRole('button', { name: 'Save a value' }))
  await userEvent.type(screen.getByLabelText('Step 1, value 1: JSON path'), 'data.token')
  await userEvent.type(screen.getByLabelText('Step 1, value 1: name'), 'token')
  await userEvent.click(screen.getByRole('button', { name: 'Add secret' }))
  await userEvent.type(screen.getByLabelText('Secret 1 name'), 'password')
  await userEvent.type(screen.getByLabelText('Secret password value'), 'hunter22')
  await userEvent.click(screen.getByRole('button', { name: 'Add step' }))
  await userEvent.clear(names()[2])
  await userEvent.type(names()[2], 'Orders')
  await userEvent.clear(screen.getAllByLabelText('URL')[1])
  await userEvent.type(screen.getAllByLabelText('URL')[1], 'https://api.example.com/orders')
}

// These type a whole workflow, which takes several seconds when the full suite runs in parallel.
describe('the multi-step API check editor', { timeout: 20_000 }, () => {
  it('offers later steps the values earlier steps save, and the secrets', async () => {
    setup(() => json(500, {}))
    await buildTwoSteps()
    const step2 = screen.getAllByRole('group').find((g) => g.querySelector('legend')?.textContent?.includes('Step 2'))!
    expect(within(step2).getByRole('button', { name: 'Copy {{token}}' })).toBeInTheDocument()
    expect(within(step2).getByRole('button', { name: 'Copy {{secret.password}}' })).toBeInTheDocument()
    const step1 = screen.getAllByRole('group').find((g) => g.querySelector('legend')?.textContent?.includes('Step 1'))!
    expect(within(step1).queryByRole('button', { name: 'Copy {{token}}' })).not.toBeInTheDocument() // a step can't use what it saves itself
  })

  it('sends a step as a GraphQL request, as a read', async () => {
    const posts = setup(() => json(200, { result: { success: true, status_code: 200, response_time_ms: 50, error_category: null, error_summary: null, steps: [] } }))
    await userEvent.selectOptions(await screen.findByLabelText('Method'), 'POST')
    await userEvent.click(screen.getByText('More options: headers, body, authentication and response checks'))
    expect(screen.getByText(/checks that change data run at most every/i)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('radio', { name: 'GraphQL' }))
    await userEvent.click(screen.getByLabelText('GraphQL query'))
    await userEvent.paste('{ viewer { id } }')
    expect(screen.queryByText(/checks that change data run at most every/i)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Run test' }))
    await waitFor(() => expect(posts).toHaveLength(1))
    expect((posts[0].body.steps as unknown[])[0]).toMatchObject({
      method: 'POST', body: null, graphql: { query: '{ viewer { id } }' }, assertions: [{ type: 'json_path', path: 'errors[0]', operator: 'not_exists' }],
    })
  })

  it('runs a test without saving and shows each step', async () => {
    const posts = setup((url) => url.endsWith('/test-workflow')
      ? json(200, { result: { success: false, status_code: 401, response_time_ms: 90, error_category: 'http_status', error_summary: 'Step 2 (Orders): Received HTTP 401',
        steps: [{ name: 'Sign in', success: true, status_code: 200, response_time_ms: 60 }, { name: 'Orders', success: false, status_code: 401, response_time_ms: 30, error_summary: 'Received HTTP 401' }] } })
      : json(500, {}))
    await buildTwoSteps()
    await userEvent.click(screen.getByRole('button', { name: 'Add step' }))
    await userEvent.click(screen.getByRole('button', { name: 'Run test' }))
    const run = await screen.findByRole('list', { name: 'Test run' })
    const items = within(run).getAllByRole('listitem')
    expect(items[0]).toHaveTextContent('Sign in: passed')
    expect(items[1]).toHaveTextContent('Orders: failed')
    expect(items[1]).toHaveTextContent('Received HTTP 401')
    expect(items[2]).toHaveTextContent('Not run')
    expect(screen.getByText('The check would fail: Step 2 (Orders): Received HTTP 401')).toBeInTheDocument()
    expect(posts).toHaveLength(1)
    expect(posts[0].body.secrets).toEqual({ password: 'hunter22' })
  })

  it('adds checks and saved values from a step\'s response, to the step that sent it', async () => {
    const posts = setup((url) => url.endsWith('/test-workflow')
      ? json(200, {
        result: { success: true, status_code: 200, response_time_ms: 90, error_category: null, error_summary: null,
          steps: [{ name: 'Sign in', success: true, status_code: 200, response_time_ms: 60 }, { name: 'Orders', success: true, status_code: 200, response_time_ms: 30 }] },
        responses: [
          { body: '{"data":{"token":"[hidden]","expires":3600}}', truncated: false, binary: false, checks: [] },
          { body: '{"orders":[{"id":"ord_1","status":"paid"}],"count":1}', truncated: false, binary: false, checks: [] },
        ],
      })
      : json(201, { monitor: { id: 'm1' } }))
    await buildTwoSteps()
    await userEvent.click(screen.getByRole('button', { name: 'Run test' }))

    // A hidden value can only be checked to exist, and it is already saved.
    await userEvent.click(await screen.findByText('Step 1 response: Sign in'))
    const login = screen.getByRole('list', { name: 'Step 1 response fields' })
    await userEvent.click(within(login).getByRole('button', { name: /token/ }))
    expect(screen.getAllByRole('button', { name: 'exists' })).toHaveLength(1)
    expect(screen.queryByRole('button', { name: /^equals/ })).not.toBeInTheDocument()
    expect(screen.getByText('Saved as {{token}}')).toBeInTheDocument()

    // Additions go to the step that sent the response, even after the steps are moved.
    await userEvent.click(screen.getByRole('button', { name: 'Move Orders up' }))
    await userEvent.click(screen.getByText('Step 2 response: Orders'))
    const orders = screen.getByRole('list', { name: 'Step 2 response fields' })
    await userEvent.click(within(orders).getByRole('button', { name: /status/ }))
    await userEvent.click(screen.getByRole('button', { name: 'equals "paid"' }))
    expect(screen.getByText('Added to step 1: orders[0].status equals "paid".')).toHaveAttribute('role', 'status')
    await userEvent.click(within(orders).getByRole('button', { name: /^\s*id/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Save as {{id}}' }))
    expect(screen.getByText('Step 1 saves orders[0].id as {{id}}. Later steps can use it.')).toHaveAttribute('role', 'status')

    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await screen.findByRole('heading', { name: 'Monitor page' })
    const body = posts.at(-1)!.body as { steps: { assertions: unknown[]; extractions: unknown[] }[] }
    expect(body.steps[0].assertions).toEqual([{ type: 'json_path', path: 'orders[0].status', operator: 'equals', value: 'paid' }])
    expect(body.steps[0].extractions).toEqual([{ name: 'id', from: 'json_path', path: 'orders[0].id' }])
    expect(body.steps[1].assertions).toEqual([])
  })

  it('saves the steps, secrets and cookies setting', async () => {
    const posts = setup(() => json(201, { monitor: { id: 'm1' } }))
    await buildTwoSteps()
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await screen.findByRole('heading', { name: 'Monitor page' })
    const body = posts[0].body as { type: string; steps: { name: string; extractions: unknown[] }[]; secrets: unknown; cookies: boolean }
    expect(body.type).toBe('workflow')
    expect(body.steps.map((s) => s.name)).toEqual(['Sign in', 'Orders'])
    expect(body.steps[0].extractions).toEqual([{ name: 'token', from: 'json_path', path: 'data.token' }])
    expect(body.secrets).toEqual({ password: 'hunter22' })
    expect(body.cookies).toBe(false)
  })

  it('lets a step\'s text check ignore capital letters, and drops the setting from a JSON check', async () => {
    const posts = setup(() => json(201, { monitor: { id: 'm1' } }))
    await buildTwoSteps()
    const addCheck = () => userEvent.click(screen.getAllByRole('button', { name: 'Add check' })[0])
    await addCheck()
    await userEvent.selectOptions(screen.getByLabelText('Step 1, check 1: type'), 'body_contains')
    await userEvent.type(screen.getByLabelText('Step 1, check 1: value'), 'welcome')
    await userEvent.click(screen.getByRole('checkbox', { name: 'Step 1, check 1: ignore capital letters' }))
    await addCheck()
    await userEvent.selectOptions(screen.getByLabelText('Step 1, check 2: type'), 'body_not_contains')
    await userEvent.click(screen.getByRole('checkbox', { name: 'Step 1, check 2: ignore capital letters' }))
    await userEvent.selectOptions(screen.getByLabelText('Step 1, check 2: type'), 'json_path') // no box for JSON, and the setting goes
    expect(screen.queryByRole('checkbox', { name: 'Step 1, check 2: ignore capital letters' })).not.toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Step 1, check 2: path'), 'ok')
    await userEvent.type(screen.getByLabelText('Step 1, check 2: value'), 'true')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await screen.findByRole('heading', { name: 'Monitor page' })
    const body = posts[0].body as { steps: { assertions: Record<string, unknown>[] }[] }
    expect(body.steps[0].assertions[0]).toMatchObject({ type: 'body_contains', value: 'welcome', ignore_case: true })
    expect(body.steps[0].assertions[1]).toMatchObject({ type: 'json_path', path: 'ok', value: 'true' })
    expect(body.steps[0].assertions[1].ignore_case).toBeUndefined()
  })

  it('stops adding steps at the plan limit', async () => {
    setup(() => json(500, {}))
    await userEvent.click(screen.getByRole('button', { name: 'Add step' }))
    await userEvent.click(screen.getByRole('button', { name: 'Add step' }))
    expect(screen.getByRole('button', { name: 'Add step' })).toBeDisabled()
    expect(screen.getByText('Your plan allows up to 3 steps.')).toBeInTheDocument()
  })
})

describe('workflow drafts', () => {
  it('keep stored secrets unless changed or removed', () => {
    const d = draftsFrom({
      cookies: true, secrets: [{ name: 'password', set: true }, { name: 'old', set: true }],
      steps: [{ name: 'A', method: 'GET', url: 'https://a.example.com/', headers: [], body: null, auth: { type: 'bearer', secret_set: true },
        expected_status_code: null, expected_status_codes: [], assertions: [], extractions: [], timeout_seconds: 10 }],
    })
    d.secrets[1].removed = true
    expect(secretsInput(d.secrets)).toEqual({ old: null }) // password untouched: not sent, so it is kept
    expect(stepsInput(d.steps)[0].auth).toEqual({ type: 'bearer' }) // no secret sent: the stored one is kept
    expect(stepsInput(d.steps)[0].expected_status_codes).toBeNull()
  })

  it('keep a step’s accepted status codes', () => {
    const d = draftsFrom({
      cookies: false, secrets: [],
      steps: [{ name: 'Login', method: 'POST', url: 'https://a.example.com/login', headers: [], body: null, auth: { type: 'none', secret_set: false },
        expected_status_code: null, expected_status_codes: ['2xx', '401'], assertions: [], extractions: [], timeout_seconds: 10 }],
    })
    expect(d.steps[0].expected).toBe('2xx, 401')
    expect(stepsInput(d.steps)[0].expected_status_codes).toEqual(['2xx', '401'])
  })
})

describe('GraphQL steps', () => {
  const graphqlStep = (query: string, operation: 'query' | 'mutation') => draftsFrom({
    cookies: false, secrets: [],
    steps: [{ name: 'Orders', method: 'POST', url: 'https://api.example.com/graphql', headers: [], body: null, body_format: 'graphql',
      graphql: { query, variables: { token: '{{token}}' }, operation_name: null, operation }, auth: { type: 'none', secret_set: false },
      expected_status_code: null, expected_status_codes: [], assertions: [], extractions: [], timeout_seconds: 10 }],
  })

  it('load and save as GraphQL, and only a mutation is a write', () => {
    const q = graphqlStep('query { orders { id } }', 'query')
    expect(q.steps[0]).toMatchObject({ bodyFormat: 'graphql', gql: { query: 'query { orders { id } }', variables: '{\n  "token": "{{token}}"\n}' } })
    expect(stepsInput(q.steps)[0]).toMatchObject({ body: null, graphql: { query: 'query { orders { id } }', variables: { token: '{{token}}' } } })
    expect(usesWriteMethod(q.steps)).toBe(false)
    expect(usesWriteMethod(graphqlStep('mutation { cancel }', 'mutation').steps)).toBe(true)
    // Another method sends the body as text again, and POST without GraphQL chosen is a write.
    expect(stepsInput([{ ...q.steps[0], method: 'PUT', body: 'x' }])[0]).toMatchObject({ body: 'x' })
    expect(stepsInput([{ ...q.steps[0], method: 'PUT' }])[0]).not.toHaveProperty('graphql')
    expect(usesWriteMethod([{ ...q.steps[0], bodyFormat: 'text' }])).toBe(true)
  })
})

describe('secrets an assistant named', () => {
  it('show as not entered, are sent once typed, and can be removed', () => {
    const d = draftsFrom({ cookies: false, secrets: [{ name: 'password', set: false }, { name: 'key', set: false }], steps: [] })
    expect(d.secrets.every((s) => s.pending && !s.stored)).toBe(true)
    d.secrets[0].value = 'typed-by-a-person'
    d.secrets[1].removed = true
    expect(secretsInput(d.secrets)).toEqual({ password: 'typed-by-a-person', key: null })
  })
})

describe('WorkflowRun', () => {
  it('marks passed, failed and skipped steps', () => {
    render(<WorkflowRun label="Run" names={['A', 'B', 'C']} outcomes={[{ name: 'A', success: true, status_code: 200, response_time_ms: 5 },
      { name: 'B', success: false, status_code: null, response_time_ms: null, error_summary: 'DNS lookup failed' }]} />)
    const items = screen.getAllByRole('listitem')
    expect(items[0]).toHaveClass('d-step-success')
    expect(items[1]).toHaveClass('d-step-error')
    expect(items[1]).toHaveTextContent('DNS lookup failed')
    expect(items[2]).not.toHaveClass('d-step-success')
    expect(items[2]).toHaveTextContent('Not run')
  })
})
