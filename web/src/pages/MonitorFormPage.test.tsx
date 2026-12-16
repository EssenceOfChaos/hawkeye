import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { PageNotice } from '../components/PageNotice'
import { MonitorFormPage } from './MonitorFormPage'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function setup(postResponse: () => Promise<Response>, regionsResponse: () => Promise<Response> = () => json(200, {})) {
  document.cookie = 'csrf_token=t; path=/'
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
      if (url.endsWith('/regions')) return regionsResponse()
      if (init?.method === 'POST') return postResponse()
      return json(200, {})
    }),
  )
  render(
    <MemoryRouter initialEntries={['/monitors/new']}>
      <Routes>
        <Route path="/monitors/new" element={<MonitorFormPage />} />
        <Route path="/monitors" element={<h1>Monitor list</h1>} />
      </Routes>
    </MemoryRouter>,
  )
}

async function fill(name: string) {
  await userEvent.type(screen.getByLabelText('Name'), name)
  await userEvent.clear(screen.getByLabelText('URL'))
  await userEvent.type(screen.getByLabelText('URL'), 'https://example.com')
}

describe('MonitorFormPage', () => {
  it('shows the essentials and four collapsed sections that say what is set', async () => {
    setup(() => json(201, { monitor: {} }))
    await screen.findByLabelText('Name')
    expect(screen.getByLabelText('URL')).toBeInTheDocument()
    expect(screen.getByLabelText('Check every (minutes)')).toBeInTheDocument()
    expect(screen.getByText('HawkEye requests the address on a schedule and alerts you when it fails.')).toBeInTheDocument()
    const sections = [...document.querySelectorAll<HTMLDetailsElement>('details.form-section')]
    expect(sections.map((d) => d.querySelector('summary')!.textContent)).toEqual([
      'RequestGET, no authentication',
      'What counts as upAny response below 400 · Also check the page shows the right content',
      'AlertsRe-checked before alerting, alerts at once, no slow-response alert',
      'AdvancedTracing off · Failure details not kept',
    ])
    expect(sections.every((d) => !d.open)).toBe(true)

    // Opening one shows what is inside, and a change shows in its summary.
    await userEvent.click(screen.getByText('Request'))
    expect(sections[0].open).toBe(true)
    await userEvent.selectOptions(screen.getByLabelText('Authentication'), 'bearer')
    expect(sections[0].querySelector('summary')).toHaveTextContent('GET, bearer token')

    // The common problems come first in What counts as up: one click each, before the lists that need typing.
    const checks = sections[1].querySelector('.form-section-body')!.textContent!
    expect(checks.indexOf('Common problems to watch for')).toBeLessThan(checks.indexOf('The page must contain'))
  })

  // Sections open by themselves when something inside needs to be seen: a setting a saved monitor uses, an error, or a pasted command.
  const isOpen = (id: string) => (document.getElementById(id) as HTMLDetailsElement).open

  function renderEdit(monitor: object, at: string | { pathname: string; state: unknown } = '/monitors/m1/edit') {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
      if (url.includes('/uptime')) return json(200, { uptime: { avg_response_ms: null } })
      return json(200, { monitor: { id: 'm1', name: 'Shop', url: 'https://shop.example.com', method: 'GET', expected_status_code: null,
        check_interval_seconds: 300, effective_check_interval_seconds: 300, timeout_seconds: 10, enabled: true, current_status: 'up', last_checked_at: null,
        headers: [], body: null, auth: { type: 'none', secret_set: false }, assertions: [], slow_threshold_ms: null, ...monitor } })
    }))
    render(
      <MemoryRouter initialEntries={[at]}>
        <Routes><Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} /></Routes>
      </MemoryRouter>,
    )
  }

  it('opens the sections a monitor being edited uses, and only those', async () => {
    renderEdit({ auth: { type: 'bearer', secret_set: true }, quiet_hours: { start: '22:00', end: '07:00', timezone: 'UTC' } })
    await screen.findByRole('button', { name: 'Save changes' })
    expect([isOpen('request'), isOpen('checks'), isOpen('alerts'), isOpen('advanced')]).toEqual([true, false, true, false])
  })

  it('shows a monitor’s accepted status codes and opens What counts as up for them', async () => {
    renderEdit({ expected_status_codes: ['2xx', '401'] })
    expect(await screen.findByLabelText('Accepted status codes (optional)')).toHaveValue('2xx, 401')
    expect(isOpen('checks')).toBe(true)
  })

  it('loads a trace link, shows it only while tracing is on, and saves it', async () => {
    renderEdit({ trace_context: true, trace_url: 'https://jaeger.example.com/trace/{trace_id}' })
    expect(await screen.findByLabelText('Trace link (optional)')).toHaveValue('https://jaeger.example.com/trace/{trace_id}')
    expect(isOpen('advanced')).toBe(true)
    const toggle = screen.getByLabelText('Send a trace context header with each check')
    await userEvent.click(toggle)
    expect(screen.queryByLabelText('Trace link (optional)')).toBeNull()
    await userEvent.click(toggle)
    const link = screen.getByLabelText('Trace link (optional)')
    expect(link).toHaveValue('https://jaeger.example.com/trace/{trace_id}') // kept while hidden
    fireEvent.change(link, { target: { value: ' http://localhost:16686/trace/{trace_id} ' } })
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() => expect(vi.mocked(globalThis.fetch).mock.calls.some(([, init]) => init?.method === 'PATCH')).toBe(true))
    const patch = vi.mocked(globalThis.fetch).mock.calls.find(([, init]) => init?.method === 'PATCH')!
    const sent = JSON.parse(patch[1]!.body as string)
    expect([sent.trace_context, sent.trace_url]).toEqual([true, 'http://localhost:16686/trace/{trace_id}'])
  })

  it('shows the notice it was sent with, such as the one after a clone', async () => {
    renderEdit({ name: 'Shop (copy)', enabled: false }, { pathname: '/monitors/m1/edit', state: { notice: { tone: 'success', text: 'Copied as paused. Change what you need, then resume it.' } } })
    expect(await screen.findByText('Copied as paused. Change what you need, then resume it.')).toBeInTheDocument()
  })

  it('opens a section named in the address', async () => {
    renderEdit({}, '/monitors/m1/edit#checks')
    await screen.findByRole('button', { name: 'Save changes' })
    await waitFor(() => expect(isOpen('checks')).toBe(true))
    expect(isOpen('request')).toBe(false)
  })

  it('opens the section of a field the server rejected', async () => {
    setup(() => json(400, { error: { code: 'VALIDATION_ERROR', message: 'bad', details: { fields: { 'auth.secret': 'is required' } } } }))
    await fill('Home')
    expect(isOpen('request')).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(isOpen('request')).toBe(true))
    expect(isOpen('alerts')).toBe(false)
  })

  it('opens a closed section when the browser finds a field inside it invalid', async () => {
    setup(() => json(201, { monitor: {} }))
    await fill('Home')
    await userEvent.click(screen.getByText('Alerts'))
    await userEvent.click(screen.getByLabelText('When slower than'))
    await userEvent.click(screen.getByText('Alerts')) // closed again, with the threshold inside
    expect(isOpen('alerts')).toBe(false)
    fireEvent.invalid(screen.getByLabelText('Slower than (milliseconds)'))
    await waitFor(() => expect(isOpen('alerts')).toBe(true))
  })

  it('opens Request when a pasted cURL command sets it', async () => {
    setup(() => json(201, { monitor: {} }))
    await screen.findByLabelText('Name')
    await userEvent.click(screen.getByRole('button', { name: 'Paste a cURL command' }))
    await userEvent.click(screen.getByLabelText('cURL command'))
    await userEvent.paste("curl -X POST https://api.example.com/v1/ping -H 'Authorization: Bearer abc123'")
    await userEvent.click(screen.getByRole('button', { name: 'Fill in the form' }))
    await waitFor(() => expect(isOpen('request')).toBe(true))
    expect(screen.getByText('Request').closest('details')!.querySelector('summary')).toHaveTextContent('POST, bearer token')
  })

  // Every type keeps its essentials visible and puts its other options in the sections that apply.
  it.each([
    ['heartbeat', 'Expect a ping every', ['AlertsAlerts at once', 'AdvancedA started run may take up to the grace time']],
    ['dns', 'Record type', ['AlertsChange alerts on, re-checked before alerting, alerts at once']],
    ['tcp', 'Port', ['AlertsRe-checked before alerting, alerts at once']],
    ['workflow', 'Check every (minutes)', ['AlertsRe-checked before alerting, alerts at once', 'AdvancedTracing off · Failure details not kept']],
  ])('puts a %s monitor’s other options in sections', async (type, essential, summaries) => {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300, tcp_enabled: true, max_workflow_steps: 3 } } })
      if (url.endsWith('/tcp-ports')) return json(200, { ports: [{ port: 5432, label: 'PostgreSQL', group: 'Databases' }] })
      return json(200, {})
    }))
    render(
      <MemoryRouter initialEntries={[`/monitors/new?type=${type}`]}>
        <Routes><Route path="/monitors/new" element={<MonitorFormPage />} /></Routes>
      </MemoryRouter>,
    )
    expect(await screen.findByLabelText(essential)).toBeInTheDocument()
    const sections = [...document.querySelectorAll<HTMLDetailsElement>('details.form-section')]
    expect(sections.map((d) => d.querySelector('summary')!.textContent)).toEqual(summaries)
    expect(sections.every((d) => !d.open)).toBe(true)
    expect(screen.getByText('Tags')).toBeInTheDocument() // tags stay visible on every type
    if (type === 'dns') expect(sections[0].querySelector('.form-section-body')).toHaveTextContent('Alert me when this record changes')
  })

  it('shows the chosen type’s sentence', async () => {
    setup(() => json(201, { monitor: {} }))
    await userEvent.click(await screen.findByRole('radio', { name: 'DNS record' }))
    expect(screen.getByText(/HawkEye looks it up on a schedule/)).toBeInTheDocument()
    expect(screen.queryByText(/HawkEye requests the address on a schedule/)).not.toBeInTheDocument()
  })

  it('shows server-side field errors next to the field', async () => {
    setup(() => json(400, { error: { code: 'VALIDATION_ERROR', message: 'bad', details: { fields: { url: 'must be a publicly reachable address' } } } }))
    await fill('Home')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByText('must be a publicly reachable address')).toBeInTheDocument()
    expect(screen.getByLabelText('URL')).toHaveAttribute('aria-invalid', 'true')
  })

  it('explains a plan limit with the next plan', async () => {
    setup(() => json(403, { error: { code: 'PLAN_LIMIT_REACHED', message: 'Your Free plan includes up to 5 monitors and all of them are in use.', details: { next_plan: { name: 'Pro', max_monitors: 50 } } } }))
    await fill('Sixth')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(/Pro includes 50 monitors/)
  })

  it('sends several accepted status codes, and shows the server’s error for them', async () => {
    setup(() => json(400, { error: { code: 'VALIDATION_ERROR', message: 'bad', details: { fields: { expected_status_codes: 'must be a status code from 100 to 599, or a class such as 2xx' } } } }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('API')
    await userEvent.click(screen.getByText('What counts as up'))
    await userEvent.type(screen.getByLabelText('Accepted status codes (optional)'), '2XX, 401')
    expect(document.querySelector('#checks summary')).toHaveTextContent('Status 2xx or 401')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByText('must be a status code from 100 to 599, or a class such as 2xx')).toBeInTheDocument()
    const sent = JSON.parse(fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')![1]!.body as string)
    expect(sent.expected_status_codes).toEqual(['2xx', '401'])
    expect(sent).not.toHaveProperty('expected_status_code')
  })

  it('sends headers, body, auth and assertions for an API check', async () => {
    setup(() => json(201, { monitor: {} }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('API')
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'POST')
    await userEvent.click(screen.getByRole('button', { name: 'Add header' }))
    await userEvent.type(screen.getByLabelText('Header 1 name'), 'X-Env')
    await userEvent.type(screen.getByLabelText('Header 1 value'), 'prod')
    await userEvent.type(screen.getByLabelText('Request body (optional)'), 'ping')
    await userEvent.selectOptions(screen.getByLabelText('Authentication'), 'bearer')
    await userEvent.type(screen.getByLabelText('Token'), 'tok')
    await userEvent.click(screen.getByRole('button', { name: 'Add JSON check' }))
    await userEvent.type(screen.getByLabelText('JSON check 1 path'), 'data.status')
    await userEvent.type(screen.getByLabelText('JSON check 1 value'), 'ok')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    const sent = JSON.parse(post[1]!.body as string)
    expect(sent).toMatchObject({
      method: 'POST',
      headers: [{ name: 'X-Env', value: 'prod' }],
      body: 'ping',
      auth: { type: 'bearer', secret: 'tok' },
      assertions: [{ type: 'json_path', path: 'data.status', operator: 'equals', value: 'ok' }],
    })
  })

  it('sends trace context only when it is turned on', async () => {
    setup(() => json(201, { monitor: {} }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('API')
    await userEvent.click(screen.getByRole('checkbox', { name: 'Send a trace context header with each check' }))
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toMatchObject({ trace_context: true })
  })

  it('re-checks GET monitors by default, and POST monitors only when turned on', async () => {
    setup(() => json(201, { monitor: {} }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('API')
    const toggle = () => screen.getByRole('checkbox', { name: 'Re-check right away before alerting' })
    expect(toggle()).toBeChecked()
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'POST')
    expect(toggle()).not.toBeChecked()
    expect(screen.getByText(/a re-check would send it again/)).toBeInTheDocument()
    await userEvent.click(toggle())
    expect(toggle()).toBeChecked()
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toMatchObject({ method: 'POST', recheck: 'always' })
  })

  it('turns the re-check off', async () => {
    setup(() => json(201, { monitor: {} }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('Site')
    await userEvent.click(screen.getByRole('checkbox', { name: 'Re-check right away before alerting' }))
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toMatchObject({ recheck: 'off' })
  })

  it('does not offer the re-check for heartbeats', async () => {
    setup(() => json(201, { monitor: {} }))
    await userEvent.click(screen.getByRole('radio', { name: 'Cron job' }))
    expect(await screen.findByLabelText('Name')).toBeInTheDocument()
    expect(screen.queryByRole('checkbox', { name: 'Re-check right away before alerting' })).not.toBeInTheDocument()
  })

  it('does not send a body for GET and hides assertions for HEAD', async () => {
    setup(() => json(201, { monitor: {} }))
    await fill('Site')
    expect(screen.queryByLabelText('Request body (optional)')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Add JSON check' })).toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'HEAD')
    expect(screen.queryByRole('button', { name: 'Add JSON check' })).not.toBeInTheDocument()
    expect(screen.getByText(/HEAD responses have no body/)).toBeInTheDocument()
    expect(screen.getByText(/HEAD requests have no page content/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Watch for/ })).not.toBeInTheDocument()
  })

  it('shows errors for a header row', async () => {
    setup(() => json(400, { error: { code: 'VALIDATION_ERROR', message: 'bad', details: { fields: { 'headers[0].name': 'use authentication instead, so the credentials stay hidden' } } } }))
    await fill('Home')
    await userEvent.click(screen.getByRole('button', { name: 'Add header' }))
    await userEvent.type(screen.getByLabelText('Header 1 name'), 'Authorization')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByText(/use authentication instead/)).toBeInTheDocument()
    expect(screen.getByLabelText('Header 1 name')).toHaveAttribute('aria-invalid', 'true')
  })

  it('returns to the list after success', async () => {
    setup(() => json(201, { monitor: {} }))
    await fill('Home')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
  })
})

describe('MonitorFormPage editing', () => {
  it('sends no slow-response alert unless it is turned on, then the chosen threshold and streak', async () => {
    setup(() => json(201, { monitor: {} }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('Shop')
    expect(screen.getByLabelText('Off')).toBeChecked()
    await userEvent.click(screen.getByLabelText('When slower than'))
    expect(screen.getByLabelText('For this many checks in a row')).toHaveValue('3')
    const threshold = screen.getByLabelText('Slower than (milliseconds)')
    expect(threshold).toHaveValue(2000)
    expect(screen.getByText(/One slow response never alerts/)).toBeInTheDocument()
    await userEvent.clear(threshold)
    await userEvent.type(threshold, '1500')
    await userEvent.selectOptions(screen.getByLabelText('For this many checks in a row'), '5')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    const sent = JSON.parse(post[1]!.body as string)
    expect(sent.slow_threshold_ms).toBe(1500)
    expect(sent.slow_checks).toBe(5)
    expect(sent.slow_usual).toBe(false)
  })

  it('sends "slower than usual" with no threshold and five checks in a row', async () => {
    setup(() => json(201, { monitor: {} }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('Shop')
    await userEvent.click(screen.getByLabelText('When slower than usual'))
    expect(screen.getByText(/No setup: HawkEye learns how fast this site usually responds at each hour/)).toBeInTheDocument()
    expect(screen.getByLabelText('For this many checks in a row')).toHaveValue('5')
    expect(screen.getByText(/alerts at once, alert when slower than usual/)).toBeInTheDocument() // the Alerts summary
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    const sent = JSON.parse(post[1]!.body as string)
    expect(sent).toMatchObject({ slow_usual: true, slow_threshold_ms: null, slow_checks: 5 })
  })

  it('keeps the millisecond box out of the way unless a threshold is chosen, so tabbing past it changes nothing', async () => {
    setup(() => json(201, { monitor: {} }))
    await fill('Shop')
    const box = screen.getByLabelText('Slower than (milliseconds)')
    expect(box).toBeDisabled()
    // The fieldset's legend names the choice once; no second label for screen readers to repeat.
    expect(screen.getByRole('group', { name: 'Alert on slow responses' })).toBeInTheDocument()
    expect(screen.queryByRole('radiogroup', { name: 'Alert on slow responses' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByLabelText('When slower than usual'))
    expect(box).toBeDisabled()
    await userEvent.tab()
    expect(screen.getByLabelText('When slower than usual')).toBeChecked()
    await userEvent.click(screen.getByLabelText('When slower than'))
    expect(box).toBeEnabled()
  })

  it('loads a monitor that alerts when slower than usual with that choice made', async () => {
    document.cookie = 'csrf_token=t; path=/'
    const monitor = {
      id: 'm1', name: 'Shop', url: 'https://shop.example.com', method: 'GET', expected_status_code: null,
      check_interval_seconds: 300, effective_check_interval_seconds: 300, timeout_seconds: 10, enabled: true,
      current_status: 'up', last_checked_at: null, headers: [], body: null, auth: { type: 'none', secret_set: false }, assertions: [],
      slow_threshold_ms: null, slow_checks: 6, slow_since: null, slow_usual: true,
    }
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
      return json(200, { monitor })
    }))
    render(
      <MemoryRouter initialEntries={['/monitors/m1/edit']}>
        <Routes><Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} /></Routes>
      </MemoryRouter>,
    )
    expect(await screen.findByLabelText('When slower than usual')).toBeChecked()
    expect(screen.getByLabelText('For this many checks in a row')).toHaveValue('6')
  })

  it('shows a monitor’s slow-response alert with its usual response time, and turns it off with null', async () => {
    document.cookie = 'csrf_token=t; path=/'
    const monitor = {
      id: 'm1', name: 'Shop', url: 'https://shop.example.com', method: 'GET', expected_status_code: null,
      check_interval_seconds: 300, effective_check_interval_seconds: 300, timeout_seconds: 10, enabled: true,
      current_status: 'up', last_checked_at: null, headers: [], body: null, auth: { type: 'none', secret_set: false }, assertions: [],
      slow_threshold_ms: 2500, slow_checks: 4, slow_since: null,
    }
    const fetchMock = vi.fn((url: string, _init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
      if (url.includes('/uptime')) return json(200, { uptime: { avg_response_ms: 420.4 } })
      return json(200, { monitor })
    })
    vi.stubGlobal('fetch', fetchMock)
    render(
      <MemoryRouter initialEntries={['/monitors/m1/edit']}>
        <Routes>
          <Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} />
          <Route path="/monitors" element={<h1>Monitor list</h1>} />
        </Routes>
      </MemoryRouter>,
    )
    expect(await screen.findByLabelText('Slower than (milliseconds)')).toHaveValue(2500)
    expect(screen.getByLabelText('For this many checks in a row')).toHaveValue('4')
    expect(await screen.findByText(/averaged 420 ms/)).toBeInTheDocument()
    expect(screen.getByLabelText('When slower than')).toBeChecked()
    await userEvent.click(screen.getByLabelText('Off'))
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const patch = fetchMock.mock.calls.find(([, init]) => init?.method === 'PATCH')!
    expect(JSON.parse(patch[1]!.body as string).slow_threshold_ms).toBeNull()
  })

  it('watches for text with one-click presets and sends text checks before JSON checks', async () => {
    setup(() => json(201, { monitor: {} }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('Shop')
    await userEvent.click(screen.getAllByRole('button', { name: 'Add text' })[0])
    await userEvent.type(screen.getByLabelText('The page must contain: text 1'), 'Add to cart')
    await userEvent.click(screen.getByRole('button', { name: /Watch for “Error establishing a database connection”/ }))
    expect(screen.getByLabelText('The page must not contain: text 1')).toHaveValue('Error establishing a database connection')
    expect(screen.getByRole('button', { name: /already watched for/ })).toBeDisabled() // added once only
    await userEvent.click(screen.getByRole('button', { name: /Watch for “Account Suspended”/ }))
    await userEvent.click(screen.getAllByRole('button', { name: 'Add text' })[1]) // an empty row is dropped, not sent
    await userEvent.click(screen.getByRole('button', { name: 'Add JSON check' }))
    await userEvent.type(screen.getByLabelText('JSON check 1 path'), 'status')
    await userEvent.type(screen.getByLabelText('JSON check 1 value'), 'ok')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string).assertions).toEqual([
      { type: 'body_contains', value: 'Add to cart' },
      { type: 'body_not_contains', value: 'Error establishing a database connection' },
      { type: 'body_not_contains', value: 'Account Suspended' },
      { type: 'json_path', path: 'status', operator: 'equals', value: 'ok' },
    ])
  }, 15_000) // types a lot into a long form; near the default 5 s when the whole suite runs in parallel

  it('ignores capital letters only for the text checks that ask, and says so in the form', async () => {
    setup(() => json(201, { monitor: {} }))
    const fetchMock = vi.mocked(globalThis.fetch)
    await fill('Shop')
    expect(screen.getByText(/unless you tick “Ignore case” beside it/)).toBeInTheDocument()
    await userEvent.click(screen.getAllByRole('button', { name: 'Add text' })[0])
    await userEvent.type(screen.getByLabelText('The page must contain: text 1'), 'add to cart')
    const box = screen.getByRole('checkbox', { name: 'Ignore capital letters in “add to cart”' })
    expect(box).not.toBeChecked() // exact, as before, until ticked
    await userEvent.click(box)
    await userEvent.click(screen.getByRole('button', { name: /Watch for “Account Suspended”/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string).assertions).toEqual([
      { type: 'body_contains', value: 'add to cart', ignore_case: true },
      { type: 'body_not_contains', value: 'Account Suspended' },
    ])
  }, 15_000)

  it('shows a server error for a text check on that row', async () => {
    setup(() => json(400, { error: { code: 'VALIDATION_ERROR', message: 'bad', details: { fields: { 'assertions[1].value': 'must be at most 1000 characters' } } } }))
    await fill('Shop')
    await userEvent.click(screen.getAllByRole('button', { name: 'Add text' })[0])
    await userEvent.type(screen.getByLabelText('The page must contain: text 1'), 'Welcome')
    await userEvent.click(screen.getByRole('button', { name: /Watch for “Fatal error”/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByText('must be at most 1000 characters')).toBeInTheDocument()
    expect(screen.getByLabelText('The page must not contain: text 1')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('The page must contain: text 1')).not.toHaveAttribute('aria-invalid')
  }, 15_000) // types into a long form; slow when the whole suite runs in parallel

  it('keeps the stored secret unless a new one is entered', async () => {
    document.cookie = 'csrf_token=t; path=/'
    const monitor = {
      id: 'm1', name: 'API', url: 'https://api.example.com', method: 'GET', expected_status_code: null,
      check_interval_seconds: 300, effective_check_interval_seconds: 300, timeout_seconds: 10, enabled: true,
      current_status: 'up', last_checked_at: null, headers: [], body: null,
      auth: { type: 'basic', username: 'svc', secret_set: true },
      assertions: [{ type: 'body_contains', value: 'ok' }, { type: 'body_not_contains', value: 'error', ignore_case: true }],
    }
    const fetchMock = vi.fn((url: string, init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
      if (init?.method === 'PATCH') return json(200, { monitor })
      return json(200, { monitor })
    })
    vi.stubGlobal('fetch', fetchMock)
    render(
      <MemoryRouter initialEntries={['/monitors/m1/edit']}>
        <Routes>
          <Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} />
          <Route path="/monitors" element={<h1>Monitor list</h1>} />
        </Routes>
      </MemoryRouter>,
    )
    expect(await screen.findByLabelText('Username')).toHaveValue('svc')
    expect(screen.getByText(/Leave empty to keep it/)).toBeInTheDocument()
    expect(screen.getByLabelText('The page must contain: text 1')).toHaveValue('ok') // a text check opens in the page content section
    expect(screen.getByRole('checkbox', { name: 'Ignore capital letters in “ok”' })).not.toBeChecked()
    expect(screen.getByRole('checkbox', { name: 'Ignore capital letters in “error”' })).toBeChecked() // the stored setting opens as it was
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Monitor list' })).toBeInTheDocument())
    const patch = fetchMock.mock.calls.find(([, init]) => init?.method === 'PATCH')!
    const sent = JSON.parse(patch[1]!.body as string)
    expect(sent.auth).toEqual({ type: 'basic', username: 'svc' })
    expect(sent.assertions).toEqual([{ type: 'body_contains', value: 'ok' }, { type: 'body_not_contains', value: 'error', ignore_case: true }])
    expect(sent.body).toBeNull()
  })

  it('warns that state-changing methods repeat on every check, and raises the minimum interval', async () => {
    setup(() => json(201, { monitor: {} }))
    expect(screen.queryByRole('note')).not.toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'DELETE')
    expect(screen.getByRole('note')).toHaveTextContent(/repeated on every check/)
    expect(screen.getByRole('note')).toHaveTextContent(/verified email/)
    expect(screen.getByLabelText('Check every (minutes)')).toHaveAttribute('min', '5')
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'OPTIONS')
    expect(screen.queryByRole('note')).not.toBeInTheDocument()
  })

  it('shows the server message when a write method needs a verified email', async () => {
    setup(() => json(403, { error: { code: 'EMAIL_NOT_VERIFIED', message: 'Verify your email address to monitor with POST, PUT, PATCH or DELETE requests.' } }))
    await fill('Writer')
    await userEvent.selectOptions(screen.getByLabelText('Request method'), 'POST')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(/Verify your email address/)
  })

  it('offers locations only when the installation has several, limited by the plan', async () => {
    let sent: { regions?: string[] } = {}
    setup(
      () => json(201, { monitor: {} }),
      () => json(200, { regions: [{ code: 'us', name: 'US East' }, { code: 'eu', name: 'Europe' }, { code: 'ap', name: 'Asia' }], primary: 'us', max_regions: 2 }),
    )
    const post = (fetch as unknown as { mock: { calls: [string, RequestInit][] } }).mock
    await fill('Home')
    expect(await screen.findByLabelText('US East')).toBeChecked() // the primary is the default
    await userEvent.click(screen.getByLabelText('Europe'))
    expect(screen.getByLabelText('Asia')).toBeDisabled() // the plan allows two
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await waitFor(() => expect(post.calls.some(([, init]) => init?.method === 'POST')).toBe(true))
    sent = JSON.parse(post.calls.find(([, init]) => init?.method === 'POST')![1].body as string)
    expect(sent.regions).toEqual(['us', 'eu'])
  })

  // The default location is ticked without being chosen, so on a one-location plan (Free) every other box is disabled from the start.
  it('lets a one-location plan keep only its default location', async () => {
    setup(
      () => json(201, { monitor: {} }),
      () => json(200, { regions: [{ code: 'us', name: 'New York' }, { code: 'eu', name: 'Amsterdam' }], primary: 'us', max_regions: 1 }),
    )
    await fill('Home')
    expect(await screen.findByLabelText('New York')).toBeChecked()
    expect(screen.getByLabelText('Amsterdam')).toBeDisabled()
    expect(screen.getByText(/available on paid plans/)).toBeInTheDocument()
  })

  it('hides the locations picker on a single-location installation', async () => {
    setup(() => json(201, { monitor: {} }), () => json(200, { regions: [{ code: 'primary', name: 'Primary' }], primary: 'primary', max_regions: 1 }))
    await fill('Home')
    expect(screen.queryByText('Check from')).not.toBeInTheDocument()
  })
})

describe('MonitorFormPage: heartbeat (cron job) monitors', () => {
  it('creates a heartbeat with its period and grace time, then opens its page to show the ping address', async () => {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) => {
        if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
        if (init?.method === 'POST') return json(201, { monitor: { id: 'hb1' } })
        return json(200, {})
      }),
    )
    render(
      <MemoryRouter initialEntries={['/monitors/new?type=heartbeat']}>
        <Routes>
          <Route path="/monitors/new" element={<MonitorFormPage />} />
          <Route path="/monitors/:id" element={<h1>Monitor page</h1>} />
        </Routes>
      </MemoryRouter>,
    )
    expect(screen.getByRole('radio', { name: 'Cron job' })).toBeChecked()
    expect(screen.queryByLabelText('URL')).not.toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Name'), 'Nightly backup')
    await userEvent.clear(screen.getByLabelText('Expect a ping every'))
    await userEvent.type(screen.getByLabelText('Expect a ping every'), '6')
    await userEvent.selectOptions(screen.getByLabelText('Expect a ping every: unit'), 'hours')
    await userEvent.clear(screen.getByLabelText('Grace time'))
    await userEvent.type(screen.getByLabelText('Grace time'), '30')
    await userEvent.selectOptions(screen.getByLabelText('Grace time: unit'), 'minutes')
    await userEvent.click(screen.getByRole('button', { name: 'Create and show the ping address' }))
    expect(await screen.findByRole('heading', { name: 'Monitor page' })).toBeInTheDocument()

    const post = vi.mocked(globalThis.fetch).mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toEqual({
      type: 'heartbeat', name: 'Nightly backup', check_interval_seconds: 21600, grace_seconds: 1800, max_run_seconds: null, tag_ids: [], alert_delay_minutes: 0,
      quiet_hours: null, flap_suppression: true,
    })
  })

  const scheduleFetch = (monitor?: object) => vi.fn((url: string, init?: RequestInit) => {
    if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
    if (url.endsWith('/monitors/heartbeat-schedule/preview')) {
      const { schedule, timezone } = JSON.parse(init!.body as string)
      if (schedule === '0 9 * *') return json(400, { error: { code: 'VALIDATION_ERROR', message: 'One or more fields are invalid.',
        details: { fields: { schedule: 'needs five fields: minute, hour, day of month, month and day of week' } } } })
      return json(200, { next_runs: ['2027-01-11T09:00:00Z', '2027-01-12T09:00:00Z'], shortest_gap_seconds: 86400, timezone })
    }
    if (init?.method === 'POST' || init?.method === 'PATCH') return json(init.method === 'POST' ? 201 : 200, { monitor: { id: 'hb1' } })
    if (monitor && url.endsWith('/monitors/hb1')) return json(200, { monitor })
    return json(200, {})
  })
  // What was saved: the create or update call, not the schedule preview (also a POST).
  const sent = (method: string) => JSON.parse(vi.mocked(globalThis.fetch).mock.calls
    .find(([url, init]) => init?.method === method && !String(url).endsWith('/preview'))![1]!.body as string)

  it('creates a heartbeat on a cron schedule in a time zone, showing the next runs from the server', async () => {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal('fetch', scheduleFetch())
    render(
      <MemoryRouter initialEntries={['/monitors/new?type=heartbeat']}>
        <Routes>
          <Route path="/monitors/new" element={<MonitorFormPage />} />
          <Route path="/monitors/:id" element={<h1>Monitor page</h1>} />
        </Routes>
      </MemoryRouter>,
    )
    await userEvent.type(screen.getByLabelText('Name'), 'Weekday report')
    await userEvent.click(screen.getByRole('radio', { name: 'On a schedule' }))
    expect(screen.queryByLabelText('Expect a ping every')).not.toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Cron schedule'), '0 9 * *')
    expect(await screen.findByText(/needs five fields/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Weekdays at 9:00' }))
    expect(screen.getByLabelText('Cron schedule')).toHaveValue('0 9 * * 1-5')
    await userEvent.selectOptions(screen.getByLabelText('Time zone'), 'Europe/London')
    expect(await screen.findByText('Next runs (London time):')).toBeInTheDocument()
    expect(screen.getByText('Mon, Jan 11, 9:00 AM')).toBeInTheDocument()
    expect(screen.queryByText(/needs five fields/)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Create and show the ping address' }))
    expect(await screen.findByRole('heading', { name: 'Monitor page' })).toBeInTheDocument()
    expect(sent('POST')).toEqual({
      type: 'heartbeat', name: 'Weekday report', schedule: '0 9 * * 1-5', timezone: 'Europe/London', grace_seconds: 3600, max_run_seconds: null, tag_ids: [],
      alert_delay_minutes: 0, quiet_hours: null, flap_suppression: true,
    })
  })

  it('loads a scheduled heartbeat, and going back to a period clears the schedule', async () => {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal('fetch', scheduleFetch({ id: 'hb1', type: 'heartbeat', name: 'Report', enabled: true, check_interval_seconds: 86400, tags: [],
      alert_delay_minutes: 0, quiet_hours: null, flap_suppression: true,
      heartbeat: { ping_token: 't', grace_seconds: 600, last_ping_at: null, due_by: null, schedule: '0 9 * * 1-5', timezone: 'America/New_York', next_expected_at: null } }))
    render(
      <MemoryRouter initialEntries={['/monitors/hb1/edit']}>
        <Routes>
          <Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} />
          <Route path="/monitors/:monitorID" element={<h1>Monitor page</h1>} />
        </Routes>
      </MemoryRouter>,
    )
    expect(await screen.findByLabelText('Cron schedule')).toHaveValue('0 9 * * 1-5')
    expect(screen.getByLabelText('Time zone')).toHaveValue('America/New_York')
    await userEvent.click(screen.getByRole('radio', { name: 'Every so often' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(await screen.findByRole('heading', { name: 'Monitor page' })).toBeInTheDocument()
    expect(sent('PATCH')).toMatchObject({ check_interval_seconds: 86400, schedule: null })
    expect(sent('PATCH')).not.toHaveProperty('timezone')
  })

  it('sets how long a started run may take, and clears it again', async () => {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal('fetch', scheduleFetch({ id: 'hb1', type: 'heartbeat', name: 'Backup', enabled: true, check_interval_seconds: 86400, tags: [],
      alert_delay_minutes: 0, quiet_hours: null, flap_suppression: true,
      heartbeat: { ping_token: 't', grace_seconds: 600, last_ping_at: null, due_by: null, schedule: null, timezone: null, next_expected_at: null,
        max_run_seconds: 5400, running_since: null } }))
    render(
      <MemoryRouter initialEntries={['/monitors/hb1/edit']}>
        <Routes>
          <Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} />
          <Route path="/monitors/:monitorID" element={<h1>Monitor page</h1>} />
        </Routes>
      </MemoryRouter>,
    )
    // A saved limit opens Advanced and fills the field.
    expect(await screen.findByLabelText('Alert if a run takes longer than')).toHaveValue(90)
    expect(screen.getByText('Advanced').closest('details')!.open).toBe(true)
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(await screen.findByRole('heading', { name: 'Monitor page' })).toBeInTheDocument()
    expect(sent('PATCH')).toMatchObject({ max_run_seconds: 5400 })
  })

  it('switches between a website and a cron job', async () => {
    setup(() => json(201, { monitor: {} }))
    expect(screen.getByLabelText('URL')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('radio', { name: 'Cron job' }))
    expect(screen.queryByLabelText('URL')).not.toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Monitor a cron job or scheduled task' })).toBeInTheDocument()
  })
})

describe('MonitorFormPage: DNS monitors', () => {
  const newDns = () => render(
    <MemoryRouter initialEntries={['/monitors/new?type=dns']}>
      <Routes>
        <Route path="/monitors/new" element={<MonitorFormPage />} />
        <Route path="/monitors" element={<h1>Monitor list</h1>} />
      </Routes>
    </MemoryRouter>,
  )
  const stub = (post: () => Promise<Response>) => {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
      if (init?.method === 'POST') return post()
      return json(200, {})
    }))
  }

  it('creates a DNS monitor with its record type and expected value', async () => {
    stub(() => json(201, { monitor: { id: 'd1' } }))
    newDns()
    expect(screen.getByRole('radio', { name: /DNS record/ })).toBeChecked()
    expect(screen.queryByLabelText('URL')).not.toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Name'), 'Mail')
    await userEvent.type(screen.getByLabelText('Host name'), 'example.com')
    await userEvent.selectOptions(screen.getByLabelText('Record type'), 'MX')
    await userEvent.type(screen.getByLabelText('Expected mail server (optional)'), 'mail.example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByRole('heading', { name: 'Monitor list' })).toBeInTheDocument()

    const post = vi.mocked(globalThis.fetch).mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toEqual({
      type: 'dns', name: 'Mail', url: 'example.com', dns_record_type: 'MX', dns_expected: 'mail.example.com', tag_ids: [], alert_delay_minutes: 0, quiet_hours: null,
      recheck: 'auto', dns_change_alerts: true, dns_change_strict: false, flap_suppression: true,
    })
  })

  it('alerts on changes by default, with the strict option only for addresses', async () => {
    stub(() => json(201, { monitor: { id: 'd1' } }))
    newDns()
    await userEvent.type(screen.getByLabelText('Name'), 'Site')
    await userEvent.type(screen.getByLabelText('Host name'), 'example.com')
    expect(screen.getByRole('checkbox', { name: 'Alert me when this record changes' })).toBeChecked()
    await userEvent.click(screen.getByRole('checkbox', { name: 'Alert on any address change' })) // A records: offered
    await userEvent.selectOptions(screen.getByLabelText('Record type'), 'NS')
    expect(screen.queryByRole('checkbox', { name: 'Alert on any address change' })).not.toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Record type'), 'AAAA')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByRole('heading', { name: 'Monitor list' })).toBeInTheDocument()
    const post = vi.mocked(globalThis.fetch).mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toMatchObject({ dns_record_type: 'AAAA', dns_change_alerts: true, dns_change_strict: true })
  })

  it('sends no expected value when it is left empty, and clears it when the record type changes', async () => {
    stub(() => json(201, { monitor: { id: 'd1' } }))
    newDns()
    await userEvent.type(screen.getByLabelText('Name'), 'Site')
    await userEvent.type(screen.getByLabelText('Host name'), 'example.com')
    await userEvent.type(screen.getByLabelText('Expected IPv4 address (optional)'), '93.184.216.34')
    await userEvent.selectOptions(screen.getByLabelText('Record type'), 'TXT')
    expect(screen.getByLabelText('Expected text (optional)')).toHaveValue('')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    await screen.findByRole('heading', { name: 'Monitor list' })
    const post = vi.mocked(globalThis.fetch).mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toMatchObject({ dns_record_type: 'TXT', dns_expected: null })
  })

  it('shows a refused host name next to its field', async () => {
    stub(() => json(400, { error: { code: 'VALIDATION_ERROR', message: 'x', details: { fields: { url: 'Enter a domain name, not an IP address.' } } } }))
    newDns()
    await userEvent.type(screen.getByLabelText('Name'), 'Site')
    await userEvent.type(screen.getByLabelText('Host name'), '8.8.8.8')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByText('Enter a domain name, not an IP address.')).toBeInTheDocument()
  })
})

describe('MonitorFormPage TCP monitors', () => {
  const PORTS = [
    { port: 22, label: 'SSH', group: 'Remote access' },
    { port: 3389, label: 'Remote Desktop (RDP)', group: 'Remote access', warning: 'Remote Desktop open to the internet is a common way in for attackers. Consider putting it behind a VPN. HawkEye only checks that the port accepts connections.' },
    { port: 143, label: 'IMAP', group: 'Email' },
    { port: 1433, label: 'SQL Server', group: 'Databases' },
    { port: 5432, label: 'PostgreSQL', group: 'Databases' },
  ]
  function newTcp(tcpEnabled: boolean) {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 60, tcp_enabled: tcpEnabled } } })
      if (url.endsWith('/tcp-ports')) return json(200, { ports: PORTS })
      if (init?.method === 'POST') return json(201, { monitor: { id: 't1' } })
      return json(200, {})
    }))
    render(
      <MemoryRouter initialEntries={['/monitors/new?type=tcp']}>
        <Routes>
          <Route path="/monitors/new" element={<MonitorFormPage />} />
          <Route path="/monitors" element={<h1>Monitor list</h1>} />
        </Routes>
      </MemoryRouter>,
    )
  }

  it('creates a TCP monitor with only the TCP fields', async () => {
    newTcp(true)
    expect(screen.getByRole('heading', { name: 'Monitor a TCP port' })).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Name'), 'Database')
    await userEvent.type(screen.getByLabelText('Host'), 'db.example.com')
    await screen.findByRole('option', { name: '5432 · PostgreSQL' })
    await userEvent.selectOptions(screen.getByLabelText('Port'), '5432')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByRole('heading', { name: 'Monitor list' })).toBeInTheDocument()
    const post = vi.mocked(globalThis.fetch).mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toEqual({
      type: 'tcp', name: 'Database', url: 'db.example.com', tcp_port: 5432, tag_ids: [], alert_delay_minutes: 0, quiet_hours: null,
      recheck: 'auto', flap_suppression: true,
    })
  })

  it('splits a pasted host:port', async () => {
    newTcp(true)
    await screen.findByRole('option', { name: '5432 · PostgreSQL' })
    await userEvent.click(screen.getByLabelText('Host'))
    await userEvent.paste('db.example.com:5432')
    expect(screen.getByLabelText('Host')).toHaveValue('db.example.com')
    expect(screen.getByLabelText('Port')).toHaveValue('5432')
  })

  it('does not split a typed host:port until the field is left', async () => {
    newTcp(true)
    await screen.findByRole('option', { name: '1433 · SQL Server' })
    await userEvent.type(screen.getByLabelText('Host'), 'db.example.com:1433')
    expect(screen.getByLabelText('Host')).toHaveValue('db.example.com:1433')
    expect(screen.getByLabelText('Port')).toHaveValue('')
    await userEvent.tab()
    expect(screen.getByLabelText('Host')).toHaveValue('db.example.com')
    expect(screen.getByLabelText('Port')).toHaveValue('1433')
  })

  it('shows the RDP warning only for 3389', async () => {
    newTcp(true)
    await screen.findByRole('option', { name: '22 · SSH' })
    await userEvent.selectOptions(screen.getByLabelText('Port'), '22')
    expect(screen.queryByText(/common way in for attackers/)).not.toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Port'), '3389')
    expect(screen.getByText(/common way in for attackers/)).toBeInTheDocument()
  })

  it('shows the upgrade note on a plan without TCP monitors', async () => {
    newTcp(false)
    expect(await screen.findByText(/TCP port monitors are included in the Pro and Agency plans/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'See plans' })).toHaveAttribute('href', '/billing')
    expect(screen.queryByLabelText('Port')).not.toBeInTheDocument()
  })
})

describe('MonitorFormPage: after saving', () => {
  const saved = { id: 'm1', name: 'Shop', url: 'https://shop.example.com', method: 'GET', expected_status_code: null, check_interval_seconds: 300,
    effective_check_interval_seconds: 300, timeout_seconds: 10, enabled: true, current_status: 'up', last_checked_at: null, headers: [], body: null,
    auth: { type: 'none', secret_set: false }, assertions: [], slow_threshold_ms: null }

  function renderSave(at: string, write: (method: string) => Promise<Response>) {
    document.cookie = 'csrf_token=t; path=/'
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
      if (url.endsWith('/usage')) return json(200, { usage: { plan: { minimum_check_interval_seconds: 300 } } })
      if (url.includes('/uptime')) return json(200, { uptime: { avg_response_ms: null } })
      if (init?.method === 'PATCH' || init?.method === 'POST') return write(init.method)
      if (url.endsWith('/monitors/m1')) return json(200, { monitor: saved })
      return json(200, {})
    }))
    render(
      <MemoryRouter initialEntries={[at]}>
        <Routes>
          <Route path="/monitors/new" element={<MonitorFormPage />} />
          <Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} />
          <Route path="/monitors" element={<><PageNotice /><h1>Monitor list</h1></>} />
        </Routes>
      </MemoryRouter>,
    )
  }

  it('says the monitor was updated', async () => {
    renderSave('/monitors/m1/edit', () => json(200, { monitor: saved }))
    await userEvent.click(await screen.findByRole('button', { name: 'Save changes' }))
    expect(await screen.findByRole('heading', { name: 'Monitor list' })).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Shop has been updated successfully.')
  })

  it('warns when the monitor saved but is paused', async () => {
    renderSave('/monitors/m1/edit', () => json(200, { monitor: { ...saved, enabled: false } }))
    await userEvent.click(await screen.findByRole('button', { name: 'Save changes' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Shop has been updated, but it’s paused, so it isn’t being checked.')
    expect(screen.getByRole('status')).toHaveClass('d-alert-warning')
  })

  it('says a new monitor was added', async () => {
    renderSave('/monitors/new', () => json(201, { monitor: { ...saved, name: 'Home' } }))
    await fill('Home')
    await userEvent.click(screen.getByRole('button', { name: 'Add monitor' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Home has been added.')
  })

  it('shows a failed save above the save button and stays on the form', async () => {
    renderSave('/monitors/m1/edit', () => json(400, { error: { code: 'VALIDATION_ERROR', message: 'bad', details: { fields: { url: 'must be public' } } } }))
    const save = await screen.findByRole('button', { name: 'Save changes' })
    await userEvent.click(save)
    const alert = await screen.findByText('Your changes weren’t saved. Fix the highlighted fields above.')
    expect(alert.closest('[role="alert"]')).toBeInTheDocument()
    // Just above the button, where the person is looking.
    expect(alert.compareDocumentPosition(save) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(screen.queryByRole('heading', { name: 'Monitor list' })).not.toBeInTheDocument()
  })

  it('shows a server problem above the save button too', async () => {
    renderSave('/monitors/m1/edit', () => json(500, { error: { code: 'INTERNAL', message: 'Something went wrong on our side. Try again.' } }))
    await userEvent.click(await screen.findByRole('button', { name: 'Save changes' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong on our side. Try again.')
    expect(screen.getAllByRole('alert')).toHaveLength(1) // not repeated at the top of the form
  })
})
