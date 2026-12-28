import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import { trackEvent } from '../../analytics'
import { reportHeading, reportItems, type Answers } from '../../tools/securityReport'
import { SAMPLE_GOOD, SAMPLE_HOST, SAMPLE_PROBLEMS } from '../../tools/sampleReport'
import { SecurityReportPage } from './SecurityReportPage'
import { ToolsIndexPage } from './ToolsIndexPage'
import { WebsiteAuditPage } from './WebsiteAuditPage'

vi.mock('../../analytics', () => ({ trackEvent: vi.fn(), trackPageView: vi.fn(), openCookieSettings: vi.fn(), initAnalytics: vi.fn(), analyticsEnabled: () => false, useConsent: () => ({}) }))

beforeEach(() => {
  document.cookie = 'csrf_token=t; path=/'
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})

const reply = (body: unknown, status = 200) => () => Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))
const failure = (status: number, code: string, message: string) => reply({ error: { code, message } }, status)

const finding = (id: string, result: string, value?: string) => ({ id, header: id, result, value, detail: `${id} detail.`, graded: true })
const ssl = {
  host: 'example.com', checked_at: '2026-12-18T12:00:00Z', status: 'valid', days_remaining: 60, trusted: true, hostname_match: true, problems: [],
  certificate: { issuer_name: 'R11', issuer_org: 'Let’s Encrypt' }, chain: [],
}
const headers = {
  host: 'example.com', url: 'https://example.com/', status_code: 200, https: true, checked_at: '2026-12-18T12:00:00Z', grade: 'B', headers: [],
  findings: [finding('hsts', 'pass'), finding('csp', 'fail'), finding('frame', 'pass'), finding('cookies', 'warn'), finding('server_info', 'warn', 'nginx/1.18'), finding('https_redirect', 'pass')],
}
const domain = { domain: 'example.com', checked_at: '2026-12-18T12:00:00Z', source: 'rdap', status: 'valid', expires_at: '2027-08-13T04:00:00Z', days_remaining: 240, registry_status: [], nameservers: [] }
const email = { domain: 'example.com', checked_at: '2026-12-18T12:00:00Z', findings: [{ id: 'dmarc', result: 'fail', code: 'missing' }, { id: 'spf', result: 'pass', code: 'ok', value: 'v=spf1 -all' }] }

const answers = (changes: Record<string, () => Promise<Response>> = {}) => ({
  '/tools/ssl-check': reply(ssl), '/tools/header-check': reply(headers), '/tools/domain-check': reply(domain), '/tools/email-check': reply(email), ...changes,
})

/** Answers the named endpoints; anything else fails as for a signed-out visitor. */
function stub(byPath: Record<string, () => Promise<Response>>) {
  const posts: { url: string; body: Record<string, unknown> }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (init?.method === 'POST') posts.push({ url, body: JSON.parse(init.body as string) })
    const hit = Object.entries(byPath).find(([path]) => url.includes(path))
    return hit ? hit[1]() : failure(401, 'UNAUTHENTICATED', 'x')()
  }))
  return posts
}

function renderPage(page: React.ReactNode = <SecurityReportPage />, path = '/tools/security-report') {
  return render(<MemoryRouter initialEntries={[path]}><AuthProvider>{page}</AuthProvider></MemoryRouter>)
}

async function check(text = 'example.com') {
  const user = userEvent.setup()
  renderPage()
  await user.type(screen.getByLabelText('Website', { exact: true }), text)
  await user.click(screen.getByRole('button', { name: 'Check security' }))
  return user
}

describe('SecurityReportPage', () => {
  it('asks for a website and will not submit an empty one', () => {
    stub({})
    renderPage()
    expect(screen.getByRole('heading', { level: 1, name: 'Website Security Check' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Check security' })).toBeDisabled()
  })

  it('runs the four checks on the host that was typed and lists the problems, what to fix first at the top', async () => {
    const posts = stub(answers())
    await check('http://example.com/account')
    expect(await screen.findByRole('heading', { name: 'example.com: 4 things to fix' })).toBeInTheDocument()
    const groups = screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)
    expect(groups).toEqual(['Fix first', 'Worth fixing', 'Looks good (6)'])
    expect(screen.getAllByRole('heading', { level: 4 }).map((h) => h.textContent)).toEqual([
      'Anyone can send email that looks like it’s from example.com', 'No Content Security Policy', 'Cookies can be sent without encryption', 'The server shows its software version',
    ])
    expect(posts.map((p) => p.url.replace(/.*\/tools\//, '')).sort()).toEqual(['domain-check', 'email-check', 'header-check', 'ssl-check'])
    for (const p of posts) expect(p.body).toEqual({ host: 'example.com' }) // only the host: http:// would have the header check read the site without https
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'security-report' })
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'security-report', status: '4' })
    expect(JSON.stringify(vi.mocked(trackEvent).mock.calls)).not.toContain('example.com') // never the site
  })

  it('shows a report marked as a sample until a check starts', async () => {
    stub(answers())
    renderPage()
    const sample = screen.getByRole('figure', { name: /^Sample report/ })
    expect(within(sample).getByText(`${SAMPLE_HOST}: 3 things to fix`)).toBeInTheDocument()
    const user = userEvent.setup()
    await user.type(screen.getByLabelText('Website', { exact: true }), 'example.com')
    expect(screen.getByRole('figure')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Check security' }))
    expect(screen.queryByRole('figure')).not.toBeInTheDocument()
  })

  it('shows in the sample only what a real report would say', () => {
    const h = { ...headers, findings: [finding('hsts', 'pass'), finding('csp', 'fail'), finding('frame', 'pass'), finding('content_type_options', 'pass'), finding('referrer_policy', 'pass'), finding('permissions_policy', 'pass'), finding('cookies', 'warn'), finding('server_info', 'pass'), finding('https_redirect', 'pass')] }
    const items = reportItems({ ssl: { ok: true, report: ssl }, headers: { ok: true, report: h }, domain: { ok: true, report: domain }, email: { ok: true, report: { ...email, domain: SAMPLE_HOST } } } as unknown as Answers)
    expect(SAMPLE_PROBLEMS.map(({ level, title }) => ({ level, title }))).toEqual(items.filter((i) => i.level !== 'good').map(({ level, title }) => ({ level, title })))
    expect(SAMPLE_GOOD).toBe(items.filter((i) => i.level === 'good').length)
    expect(reportHeading(SAMPLE_HOST, items)).toBe(`${SAMPLE_HOST}: ${SAMPLE_PROBLEMS.length} things to fix`)
  })

  it('ticks off each check as it answers, in a fixed order', async () => {
    let finish = () => {}
    const slow = new Promise<void>((resolve) => { finish = resolve })
    stub(answers({ '/tools/header-check': () => slow.then(reply(headers)) }))
    await check()
    await screen.findByText('3 of 4 checks done.')
    const steps = screen.getByRole('list', { name: 'Checks' })
    expect(within(steps).getAllByRole('listitem').map((li) => li.textContent)).toEqual(['Certificate: done', 'Browser protection: checking', 'Domain registration: done', 'Email spoofing: done'])
    finish()
    await screen.findByRole('heading', { name: 'example.com: 4 things to fix' })
    expect(screen.queryByRole('list', { name: 'Checks' })).not.toBeInTheDocument()
  })

  it('waits for the slowest check before listing anything, so the list doesn’t move while it is read', async () => {
    let finish = () => {}
    const slow = new Promise<void>((resolve) => { finish = resolve })
    stub(answers({ '/tools/domain-check': () => slow.then(reply(domain)) }))
    await check()
    expect(await screen.findByText('3 of 4 checks done.')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Checking example.com…' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { level: 4 })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Checking…' })).toBeDisabled()
    finish()
    expect(await screen.findByRole('heading', { name: 'example.com: 4 things to fix' })).toBeInTheDocument()
    expect(screen.queryByText(/checks done/)).not.toBeInTheDocument()
  })

  it('announces the start and the result to screen readers, and not the whole report or a fix that is opened', async () => {
    let finish = () => {}
    const slow = new Promise<void>((resolve) => { finish = resolve })
    stub(answers({ '/tools/domain-check': () => slow.then(reply(domain)) }))
    const user = await check()
    const status = screen.getByRole('status')
    expect(status).toHaveTextContent(/^Checking example\.com…$/)
    finish()
    const heading = await screen.findByRole('heading', { name: 'example.com: 4 things to fix' })
    expect(screen.getByRole('status')).toBe(status) // the same element: one added with its text already in it may not be read out
    expect(status).toHaveTextContent(/^example\.com: 4 things to fix$/)
    expect(heading.closest('[aria-live], [role="status"], [role="alert"]')).toBeNull()
    await user.click(screen.getByRole('button', { name: 'How to fix: No Content Security Policy' }))
    expect(status).toHaveTextContent(/^example\.com: 4 things to fix$/)
  })

  it('opens and closes how to fix a problem', async () => {
    stub(answers())
    const user = await check()
    const button = await screen.findByRole('button', { name: 'How to fix: Anyone can send email that looks like it’s from example.com' })
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByText(/Add a TXT record at _dmarc\.example\.com/)).not.toBeInTheDocument()
    await user.click(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    const fix = document.getElementById(button.getAttribute('aria-controls')!)!
    expect(within(fix).getByText(/Add a TXT record at _dmarc\.example\.com/)).toBeInTheDocument()
    expect(within(fix).getByText('v=DMARC1; p=none; rua=mailto:you@example.com')).toBeInTheDocument()
    await user.click(button)
    expect(screen.queryByText(/Add a TXT record at _dmarc\.example\.com/)).not.toBeInTheDocument()
  })

  it('keeps what looks good closed until asked', async () => {
    stub(answers())
    const user = await check()
    const button = await screen.findByRole('button', { name: 'Looks good (6)' })
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('heading', { name: 'Certificate' })).not.toBeInTheDocument()
    await user.click(button)
    expect(screen.getByRole('heading', { name: 'Certificate' })).toBeInTheDocument()
  })

  it('lists a check that failed as not checked, and still reports the rest', async () => {
    stub(answers({ '/tools/domain-check': failure(503, 'REGISTRY_UNREACHABLE', 'The registry did not answer.') }))
    await check()
    expect(await screen.findByRole('heading', { name: 'Couldn’t check (1)' })).toBeInTheDocument()
    expect(screen.getByText('The registry did not answer.')).toBeInTheDocument()
  })

  it('says it once when every check fails the same way', async () => {
    const bad = failure(400, 'INVALID_HOST', 'Enter a domain name.')
    stub(answers({ '/tools/ssl-check': bad, '/tools/header-check': bad, '/tools/domain-check': bad, '/tools/email-check': bad }))
    await check('localhost')
    expect(await screen.findByText('Enter a domain name.')).toBeInTheDocument()
    expect(screen.getAllByText('Enter a domain name.')).toHaveLength(1)
    expect(screen.queryByRole('heading', { level: 3 })).not.toBeInTheDocument()
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'security-report', status: 'error' })
  })

  it('says where a redirect led', async () => {
    stub(answers({ '/tools/header-check': reply({ ...headers, final_url: 'https://www.example.com/' }) }))
    await check()
    expect(await screen.findByText('We followed a redirect and checked https://www.example.com/.')).toBeInTheDocument()
  })

  it('says what it can’t see', async () => {
    stub(answers())
    await check()
    expect(await screen.findByText(/It doesn’t check your code, pages behind a sign-in, DKIM/)).toBeInTheDocument()
  })

  it('explains the scan under the headings people search for, and links to the tool for each part', () => {
    stub({})
    renderPage()
    for (const name of ['Check your website’s security', 'What does this website security scan check?', 'Website security checklist', 'How to check if a website is secure', 'Is this a website vulnerability scanner?']) {
      expect(screen.getByRole('heading', { level: 2, name })).toBeInTheDocument()
    }
    for (const [name, to] of [['SSL Certificate Checker', 'ssl-certificate-checker'], ['Security Headers Checker', 'security-headers-checker'], ['TXT Record Lookup', 'txt-record-lookup'], ['Domain Expiry Checker', 'domain-expiry-checker'], ['Website Audit', 'website-audit']]) {
      expect(screen.getByRole('link', { name })).toHaveAttribute('href', `/tools/${to}`)
    }
  })

  it('never passes itself off as a vulnerability or malware scanner', () => {
    stub({})
    renderPage()
    const section = screen.getByRole('region', { name: 'Is this a website vulnerability scanner?' })
    expect(within(section).getByText(/^No\. /)).toHaveTextContent(/doesn’t test for known vulnerabilities or look for malware/)
  })

  it('fills in ?host= but starts nothing by itself', async () => {
    const posts = stub(answers())
    renderPage(<SecurityReportPage />, '/tools/security-report?host=example.com')
    expect(screen.getByLabelText('Website', { exact: true })).toHaveValue('example.com')
    await new Promise((r) => setTimeout(r, 0))
    expect(posts).toEqual([])
  })

  it('offers to say when security monitoring is ready, without passing on the site', async () => {
    const posts = stub({ ...answers(), '/waitlist': reply({ status: 'check_email' }, 202) })
    const user = await check()
    await screen.findByRole('heading', { name: 'example.com: 4 things to fix' })
    expect(screen.getByRole('heading', { name: 'Get told when this changes' })).toBeInTheDocument()
    expect(screen.getByText('Coming soon')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Get notified about security monitoring' }))
    expect(trackEvent).toHaveBeenCalledWith('tool_cta_click', { tool: 'security-report', offer: 'notify' })
    await user.type(screen.getByLabelText('Your email address'), 'me@visitor.test')
    await user.click(screen.getByRole('button', { name: 'Notify me' }))
    expect(await screen.findByText(/Check your inbox/)).toBeInTheDocument()
    expect(posts.find((p) => p.url.includes('/waitlist'))!.body).toEqual({ feature: 'security_monitoring', email: 'me@visitor.test', company: '' })
  })

  it('offers an account for what HawkEye already watches', async () => {
    stub({})
    renderPage()
    const link = await screen.findByRole('link', { name: 'Create free account' })
    expect(link).toHaveAttribute('href', '/register')
    await userEvent.click(link)
    expect(trackEvent).toHaveBeenCalledWith('tool_cta_click', { tool: 'security-report', offer: 'account' })
  })
})

describe('links to the security report', () => {
  it('is among the free tools', () => {
    stub({})
    renderPage(<ToolsIndexPage />, '/tools')
    expect(screen.getByRole('link', { name: 'Website Security Report' })).toHaveAttribute('href', '/tools/security-report')
  })

  it('is on the audit’s security headers line, with the site filled in', async () => {
    stub(answers())
    const user = userEvent.setup()
    renderPage(<WebsiteAuditPage />, '/tools/website-audit')
    await user.type(screen.getByLabelText('Website', { exact: true }), 'example.com')
    await user.click(screen.getByRole('button', { name: 'Run audit' }))
    expect(await screen.findByRole('link', { name: 'Security report' })).toHaveAttribute('href', '/tools/security-report?host=example.com')
    expect(screen.getAllByRole('link', { name: 'Security report' })).toHaveLength(1)
  })
})
