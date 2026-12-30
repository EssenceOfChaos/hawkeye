import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import { trackEvent } from '../../analytics'
import { ttlText } from '../../tools/dnsTtl'
import { CronExplainerPage } from './CronExplainerPage'
import { DnsLookupPage } from './DnsLookupPage'
import { DomainExpiryPage } from './DomainExpiryPage'
import { DowntimeCostCalculatorPage } from './DowntimeCostCalculatorPage'
import { SecurityHeadersPage } from './SecurityHeadersPage'
import { SslCheckerPage } from './SslCheckerPage'
import { ToolsIndexPage } from './ToolsIndexPage'
import { UptimeSlaCalculatorPage } from './UptimeSlaCalculatorPage'
import { WebsiteAuditPage } from './WebsiteAuditPage'
import { WebsiteStatusPage } from './WebsiteStatusPage'

vi.mock('../../analytics', () => ({ trackEvent: vi.fn(), trackPageView: vi.fn(), openCookieSettings: vi.fn(), initAnalytics: vi.fn(), analyticsEnabled: () => false, useConsent: () => ({}) }))

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } }))))
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})

function renderPage(page: React.ReactNode, path = '/') {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AuthProvider>{page}</AuthProvider>
    </MemoryRouter>,
  )
}

describe('ToolsIndexPage', () => {
  it('links to each tool', () => {
    renderPage(<ToolsIndexPage />)
    expect(screen.getByRole('link', { name: 'SSL Certificate Checker' })).toHaveAttribute('href', '/tools/ssl-certificate-checker')
    expect(screen.getByRole('link', { name: 'Is My Website Down?' })).toHaveAttribute('href', '/tools/is-website-down')
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Free website monitoring tools')
    expect(screen.getByRole('link', { name: 'Uptime SLA Calculator' })).toHaveAttribute('href', '/tools/uptime-sla-calculator')
    expect(screen.getByRole('link', { name: 'Downtime Cost Calculator' })).toHaveAttribute('href', '/tools/downtime-cost-calculator')
    expect(screen.getByRole('link', { name: 'DNS Lookup' })).toHaveAttribute('href', '/tools/dns-lookup')
    expect(screen.getByRole('link', { name: 'CNAME Lookup' })).toHaveAttribute('href', '/tools/cname-lookup')
    expect(screen.getByRole('link', { name: 'TXT Record Lookup' })).toHaveAttribute('href', '/tools/txt-record-lookup')
    expect(screen.getByRole('link', { name: 'Domain Expiry Checker' })).toHaveAttribute('href', '/tools/domain-expiry-checker')
    expect(screen.getByRole('link', { name: 'Security Headers Checker' })).toHaveAttribute('href', '/tools/security-headers-checker')
    expect(screen.getByRole('link', { name: 'Website Audit' })).toHaveAttribute('href', '/tools/website-audit')
    expect(screen.getByRole('link', { name: 'Cron Expression Generator and Explainer' })).toHaveAttribute('href', '/tools/cron-expression-explainer')
  })

  it('marks the website audit and the security report as new, until the date the marker ends', () => {
    const marked = () => screen.getAllByRole('heading', { level: 3 }).filter((h) => /New$/.test(h.textContent ?? '')).map((h) => h.textContent)
    vi.useFakeTimers({ toFake: ['Date'] })
    try {
      vi.setSystemTime(new Date('2027-03-17T12:00:00Z'))
      const { unmount } = renderPage(<ToolsIndexPage />)
      expect(marked()).toEqual(['Website Audit New', 'Website Security Report New'])
      unmount()
      vi.setSystemTime(new Date('2027-03-19T12:00:00Z'))
      renderPage(<ToolsIndexPage />)
      expect(marked()).toEqual([])
    } finally {
      vi.useRealTimers()
    }
  })

  it('sorts the tools into groups, under one short heading each', () => {
    renderPage(<ToolsIndexPage />)
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Audit your website', 'Check a website', 'Look up a domain', 'Plan and calculate', 'Keep watching, not just checking',
    ])
    const inGroup = (name: string) => within(screen.getByRole('region', { name })).getAllByRole('listitem').length
    expect([inGroup('Check a website'), inGroup('Look up a domain'), inGroup('Plan and calculate')]).toEqual([5, 4, 3])
  })

  it('shows an example answer on every card, matching the sample audit above', () => {
    renderPage(<ToolsIndexPage />)
    const example = (tool: string) => within(screen.getByRole('link', { name: tool }).closest('li')!).getByText('Example').parentElement!.textContent
    expect(example('Website Audit')).toContain('3 of 5 checks look good')
    expect(example('Website Security Report')).toContain('3 things to fix')
    expect(example('Is My Website Down?')).toContain('Up, status 200 in 420 ms')
    expect(example('SSL Certificate Checker')).toContain('Expires in 12 days')
    expect(example('Security Headers Checker')).toContain('Grade C')
    expect(example('DNS Lookup')).toContain('192.0.2.10')
    expect(example('CNAME Lookup')).toContain('points to shops.example.net')
    expect(example('TXT Record Lookup')).toContain('SPF')
    expect(example('Domain Expiry Checker')).toContain('Registered for 243 more days')
    expect(example('Cron Expression Generator and Explainer')).toContain('At 9:00 AM, on weekdays')
    expect(example('Uptime SLA Calculator')).toContain('43m 48s of downtime a month')
    expect(example('Downtime Cost Calculator')).toContain('$313 at risk')
  })

  it('runs the website audit in place, and never from a link', async () => {
    renderPage(<ToolsIndexPage />, '/tools?host=example.com')
    expect(within(screen.getByRole('figure', { name: /^Sample/ })).getByText('yoursite.example: 3 of 5 checks look good')).toBeInTheDocument()
    expect(vi.mocked(fetch).mock.calls.filter(([url]) => String(url).includes('/tools/'))).toHaveLength(0)
    await userEvent.setup().click(screen.getByRole('button', { name: 'Run audit' }))
    expect(vi.mocked(fetch).mock.calls.filter(([url]) => String(url).includes('/tools/'))).toHaveLength(5)
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'tools_index' })
    await waitFor(() => expect(screen.queryByRole('figure')).not.toBeInTheDocument())
  })

  it('ends with a sign-up prompt', () => {
    renderPage(<ToolsIndexPage />)
    expect(screen.getByRole('heading', { name: 'Keep watching, not just checking' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Create free account' })).toHaveAttribute('href', '/register')
  })
})

describe('UptimeSlaCalculatorPage', () => {
  it('shows what 99.9% allows, with no input needed', () => {
    renderPage(<UptimeSlaCalculatorPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'Uptime Calculator: How Much Downtime Does Your SLA Allow?' })).toBeInTheDocument()
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Downtime allowed by an uptime SLA', 'Calculate your uptime from downtime', 'Downtime for three, four and five nines', 'How to calculate uptime', 'What is an uptime SLA?', 'Know your real uptime',
    ])
    expect(screen.getByRole('link', { name: 'MTTR' })).toHaveAttribute('href', '/blog/what-is-mttr')
    const month = screen.getByText('Per month', { selector: 'dt' }).parentElement!
    expect(within(month).getByText('43m 48s')).toBeInTheDocument()
    expect(within(screen.getByText('Per year', { selector: 'dt' }).parentElement!).getByText('8h 45m 36s')).toBeInTheDocument()
  })

  it('says what three, four and five nines allow', () => {
    renderPage(<UptimeSlaCalculatorPage />)
    const text = (name: string) => screen.getByRole('heading', { level: 3, name }).nextElementSibling!.textContent
    expect(text('Three nines (99.9%)')).toMatch(/43m 48s a month, or 8h 45m 36s a year/)
    expect(text('Four nines (99.99%)')).toMatch(/4m 23s a month, or 52m 34s a year/)
    expect(text('Five nines (99.999%)')).toMatch(/26\.3s a month, or 5m 15s a year/)
  })

  it('updates for a new target, and refuses one that is not a percentage', async () => {
    const user = userEvent.setup()
    renderPage(<UptimeSlaCalculatorPage />)
    const target = screen.getByLabelText('Uptime target (%)')
    await user.clear(target)
    await user.type(target, '99.99')
    expect(within(screen.getByText('Per year', { selector: 'dt' }).parentElement!).getByText('52m 34s')).toBeInTheDocument()
    await user.clear(target)
    await user.type(target, '120')
    expect(screen.getByText('Enter a percentage from 0 to 100.')).toBeInTheDocument()
    expect(screen.queryByText('Per year', { selector: 'dt' })).not.toBeInTheDocument()
  })

  it('sets a common target with one click, and says the outcome in words', async () => {
    const user = userEvent.setup()
    renderPage(<UptimeSlaCalculatorPage />)
    expect(screen.getByRole('radio', { name: '99.9%' })).toBeChecked()
    await user.click(screen.getByRole('radio', { name: '99.99%' }))
    expect(screen.getByLabelText('Uptime target (%)')).toHaveValue('99.99')
    expect(screen.getAllByRole('status')[0]).toHaveTextContent('99.99% uptime allows 4m 23s of downtime a month, or 52m 34s a year')
    await user.type(screen.getByLabelText('Uptime target (%)'), '5')
    expect(screen.queryByRole('radio', { checked: true })).not.toBeInTheDocument()
  })

  it('lists the common targets in a table', () => {
    renderPage(<UptimeSlaCalculatorPage />)
    const table = screen.getByRole('table')
    expect(within(table).getByRole('rowheader', { name: /99\.999%/ })).toBeInTheDocument()
    expect(within(table).getAllByRole('row')).toHaveLength(7) // header + six targets
  })

  it('works out the uptime for an outage and which targets it met, without rounding a shortfall up', async () => {
    const user = userEvent.setup()
    renderPage(<UptimeSlaCalculatorPage />)
    expect(screen.getByText('99.8972% uptime')).toBeInTheDocument() // 45 min of a 43m 48s month budget: just short of 99.9
    await user.clear(screen.getByLabelText('Downtime (minutes)'))
    await user.type(screen.getByLabelText('Downtime (minutes)'), '10')
    expect(screen.getByText('99.9771% uptime')).toBeInTheDocument()
    const targets = within(screen.getByRole('list', { name: 'Targets this meets' })).getAllByRole('listitem').map((li) => li.textContent)
    expect(targets).toContain('✔99.9% met33m 48s to spare')
    expect(targets).toContain('✖99.99% missed5m 37s over')
  })

  it('says so when the downtime is longer than the period', async () => {
    const user = userEvent.setup()
    renderPage(<UptimeSlaCalculatorPage />)
    await user.selectOptions(screen.getByLabelText('Over the'), 'day')
    await user.clear(screen.getByLabelText('Downtime (minutes)'))
    await user.type(screen.getByLabelText('Downtime (minutes)'), '2000')
    expect(screen.getByText('That is longer than the period.')).toBeInTheDocument()
    expect(screen.queryByText(/% uptime$/)).not.toBeInTheDocument()
  })

  it('records one tool_use however many inputs change, and a click on the sign-up button', async () => {
    const user = userEvent.setup()
    renderPage(<UptimeSlaCalculatorPage />)
    await user.type(screen.getByLabelText('Uptime target (%)'), '9')
    await user.type(screen.getByLabelText('Uptime target (%)'), '9')
    expect(trackEvent).toHaveBeenCalledTimes(1)
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'uptime-sla-calculator' })
    const cta = screen.getByRole('link', { name: 'Create free account' })
    expect(cta).toHaveAttribute('href', '/register')
    await user.click(cta)
    expect(trackEvent).toHaveBeenLastCalledWith('tool_cta_click', { tool: 'uptime-sla-calculator' })
  })
})

describe('DowntimeCostCalculatorPage', () => {
  it('estimates from the example values: $5,000 a day, 24 hours, 1.5 hour outage = $313', () => {
    renderPage(<DowntimeCostCalculatorPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'Downtime Cost Calculator: Estimate the Cost of Downtime' })).toBeInTheDocument()
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Your business', 'The outage', 'Estimated cost of this outage', 'How to calculate the cost of downtime', 'What is the average cost of downtime?', 'What does downtime cost a business?', 'How to reduce the cost of downtime',
      'Hear about an outage in minutes, not from customers',
    ])
    expect(screen.getAllByText('$313')).toHaveLength(2) // 5000 / 24 × 1.5 = 312.5, shown as the total and as revenue at risk
    expect(screen.getByText('$625')).toBeInTheDocument() // two such outages a year: 2 × 312.50
  })

  it('splits the estimate between revenue and other costs once there are some', async () => {
    const user = userEvent.setup()
    renderPage(<DowntimeCostCalculatorPage />)
    expect(document.querySelector('.cost-split')).toBeNull()
    await user.type(screen.getByLabelText('Other cost per hour of outage ($)'), '{backspace}100')
    expect([...document.querySelectorAll<HTMLElement>('.cost-split span')].map((e) => Math.round(parseFloat(e.style.width)))).toEqual([68, 32]) // 312.50 and 150
    expect(screen.getByRole('status')).toHaveTextContent('Estimated cost of this outage: $463')
  })

  it('shows what an outage costs at several revenues', () => {
    renderPage(<DowntimeCostCalculatorPage />)
    const row = (name: string) => within(screen.getByRole('row', { name: new RegExp(`^\\${name} `) })).getAllByRole('cell').map((c) => c.textContent)
    expect(row('$1,000')).toEqual(['$6.94', '$41.67', '$1,000'])
    expect(row('$50,000')).toEqual(['$347', '$2,083', '$50,000'])
  })

  it('recalculates when an input changes', async () => {
    const user = userEvent.setup()
    renderPage(<DowntimeCostCalculatorPage />)
    await user.clear(screen.getByLabelText('Average revenue per day ($)'))
    await user.type(screen.getByLabelText('Average revenue per day ($)'), '2400')
    await user.clear(screen.getByLabelText('Hours'))
    await user.type(screen.getByLabelText('Hours'), '2')
    await user.clear(screen.getByLabelText('Minutes'))
    await user.type(screen.getByLabelText('Minutes'), '0')
    expect(screen.getAllByText('$200').length).toBeGreaterThan(0)
  })

  it('explains an input it cannot use instead of showing a result', async () => {
    const user = userEvent.setup()
    renderPage(<DowntimeCostCalculatorPage />)
    await user.clear(screen.getByLabelText('Hours per day you take orders'))
    await user.type(screen.getByLabelText('Hours per day you take orders'), '0')
    expect(screen.getByText('Enter hours from 1 to 24.')).toBeInTheDocument()
    expect(screen.getByText('Fix the highlighted fields to see the estimate.')).toBeInTheDocument()
  })

  it('sends a signed-in visitor to the dashboard instead of sign-up', async () => {
    const user = { id: 'u', email: 'a@example.com', email_verified_at: '2026-01-01T00:00:00Z' }
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({ user, organizations: [] }), { status: 200, headers: { 'Content-Type': 'application/json' } }))))
    renderPage(<DowntimeCostCalculatorPage />)
    const card = document.querySelector<HTMLElement>('.tool-cta')! // the header has one too
    expect(await within(card).findByRole('link', { name: 'Open dashboard' })).toHaveAttribute('href', '/dashboard')
  })
})

const report = {
  host: 'example.com',
  checked_at: '2026-06-01T12:00:00Z',
  status: 'valid',
  days_remaining: 60,
  trusted: true,
  hostname_match: true,
  tls_version: 'TLS 1.3',
  cipher_suite: 'TLS_AES_128_GCM_SHA256',
  problems: [],
  certificate: {
    subject_name: 'example.com', subject_org: 'Example Org', issuer_name: 'Test Root CA', issuer_org: 'Test Trust',
    not_before: '2026-05-02T12:00:00Z', not_after: '2026-07-31T12:00:00Z', dns_names: ['example.com', 'www.example.com'],
    serial_number: '1a2b', signature_algorithm: 'ECDSA-SHA256', key_algorithm: 'ECDSA', key_bits: 256, sha256_fingerprint: 'abcd'.repeat(16),
  },
  chain: [{ subject_name: 'example.com', issuer_name: 'Test Root CA', not_after: '2026-07-31T12:00:00Z' }],
}

function stubChecker(answer: () => Promise<Response>) {
  const calls: { url: string; init?: RequestInit }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    if (url.includes('/tools/ssl-check')) return answer()
    return Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } }))
  }))
  return calls
}
const ok = (body: unknown, status = 200) => () => Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))
const failure = (status: number, code: string, message: string) => ok({ error: { code, message } }, status)

describe('SslCheckerPage', () => {
  it('shows how to test for a certificate that expires soon, a mail server’s, and several sites at once', () => {
    renderPage(<SslCheckerPage />)
    const manual = within(screen.getByRole('region', { name: 'How to check an SSL certificate yourself' }))
    expect(manual.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual(['In Chrome', 'On the command line', 'Does it expire soon?', 'On a mail server', 'Check all your sites with one script'])
    const code = [...document.querySelectorAll('.doc-code')].map((c) => c.textContent).join('\n')
    expect(code).toContain('-checkend 1209600')
    expect(code).toMatch(/-starttls smtp \\\s+-connect mail\.example\.com:587/)
    expect(code).toContain('for host in')
  })

  it('points an expired certificate to the guide that fixes it', () => {
    renderPage(<SslCheckerPage />)
    expect(screen.getByRole('link', { name: 'NET::ERR_CERT_DATE_INVALID' })).toHaveAttribute('href', '/blog/err-cert-date-invalid')
  })

  it('asks for a domain and will not submit an empty one', () => {
    renderPage(<SslCheckerPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'SSL Checker: Check Any Website’s SSL Certificate' })).toBeInTheDocument()
    for (const name of ['Check an SSL certificate', 'What this SSL checker tests', 'What is an SSL certificate?', 'What is an SSL certificate chain?', 'How to check an SSL certificate yourself']) {
      expect(screen.getByRole('heading', { level: 2, name })).toBeInTheDocument()
    }
    expect(screen.getByText(/openssl s_client -connect example\.com:443 \\ -servername example\.com.*-subject -issuer -enddate/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Check certificate' })).toBeDisabled()
  })

  it('sends the domain the visitor typed and shows the certificate', async () => {
    const user = userEvent.setup()
    const calls = stubChecker(ok(report))
    renderPage(<SslCheckerPage />)
    await user.type(screen.getByLabelText('Domain name'), 'https://Example.com/path')
    await user.click(screen.getByRole('button', { name: 'Check certificate' }))

    expect(await screen.findByRole('heading', { name: 'Certificate is valid' })).toBeInTheDocument()
    const post = calls.find((c) => c.url.includes('/tools/ssl-check'))!
    expect(post.init?.method).toBe('POST')
    expect(JSON.parse(post.init?.body as string)).toEqual({ host: 'https://Example.com/path' })
    expect(screen.getByText(/60 days left/)).toBeInTheDocument()
    expect(screen.getByText('Test Root CA', { selector: 'dd' })).toBeInTheDocument()
    expect(screen.getByText('example.com, www.example.com')).toBeInTheDocument()
    expect(screen.getByText('July 31, 2026')).toBeInTheDocument()
    expect(screen.getByText(/TLS 1\.3/)).toBeInTheDocument()
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'ssl-certificate-checker' })
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'ssl-certificate-checker', status: 'valid' }) // never the domain itself
  })

  it('shows a report marked as a sample until a check answers', async () => {
    const user = userEvent.setup()
    stubChecker(ok(report))
    renderPage(<SslCheckerPage />)
    const sample = screen.getByRole('figure', { name: /^Sample/ })
    expect(within(sample).getByText('Certificate is valid')).toBeInTheDocument()
    expect(within(sample).queryByRole('heading')).not.toBeInTheDocument() // nothing in it is a result
    await user.type(screen.getByLabelText('Domain name'), 'example.com')
    await user.click(screen.getByRole('button', { name: 'Check certificate' }))
    await screen.findByRole('heading', { name: 'Certificate is valid' })
    expect(screen.queryByRole('figure')).not.toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent(/^example\.com: Certificate is valid$/)
  })

  it('says how each of the three things a browser checks turned out', async () => {
    const user = userEvent.setup()
    let answer = ok(report)
    stubChecker(() => answer())
    renderPage(<SslCheckerPage />)
    await user.type(screen.getByLabelText('Domain name'), 'example.com')
    const lines = async () => {
      await user.click(screen.getByRole('button', { name: 'Check certificate' }))
      const list = await screen.findByRole('list', { name: 'What browsers check' })
      return within(list).getAllByRole('listitem').map((li) => li.querySelector('strong')!.textContent)
    }
    expect(await lines()).toEqual(['In date', 'Issued for this name', 'Trusted by browsers'])
    answer = ok({ ...report, status: 'expiring', days_remaining: 9 })
    expect(await lines()).toEqual(['Expires soon', 'Issued for this name', 'Trusted by browsers'])
    answer = ok({ ...report, status: 'expired', days_remaining: -10, trusted: false })
    expect(await lines()).toEqual(['Out of date', 'Issued for this name', 'Not trusted by browsers'])
    answer = ok({ ...report, status: 'invalid', hostname_match: false, certificate: { ...report.certificate, not_before: '2026-06-09T00:00:00Z' } })
    expect(await lines()).toEqual(['Not valid yet', 'Issued for another name', 'Trusted by browsers'])
  })

  it('shows no connection details for a certificate that did not verify', async () => {
    const user = userEvent.setup()
    const { tls_version: _v, cipher_suite: _c, ...unverified } = report
    stubChecker(ok({ ...unverified, status: 'invalid', trusted: false, problems: [{ code: 'self_signed', severity: 'error', message: 'The certificate is self-signed.' }] }))
    renderPage(<SslCheckerPage />)
    await user.type(screen.getByLabelText('Domain name'), 'example.com')
    await user.click(screen.getByRole('button', { name: 'Check certificate' }))
    expect(await screen.findByRole('heading', { name: 'Certificate has a problem' })).toBeInTheDocument()
    expect(screen.queryByText('Connection')).not.toBeInTheDocument()
    expect(screen.getByText('Issued to')).toBeInTheDocument()
  })

  it('lists what is wrong, errors before warnings, for an expired certificate', async () => {
    const user = userEvent.setup()
    stubChecker(ok({
      ...report, status: 'expired', days_remaining: -11,
      problems: [
        { code: 'weak_key', severity: 'warning', message: 'The certificate uses a 1024-bit RSA key.' },
        { code: 'expired', severity: 'error', message: 'The certificate expired on May 22, 2026 (10 days ago).' },
      ],
    }))
    renderPage(<SslCheckerPage />)
    await user.type(screen.getByLabelText('Domain name'), 'example.com')
    await user.click(screen.getByRole('button', { name: 'Check certificate' }))

    expect(await screen.findByRole('heading', { name: 'Certificate has expired' })).toBeInTheDocument()
    expect(screen.getByText(/Expired 10 days ago/)).toBeInTheDocument()
    const items = screen.getAllByRole('listitem').filter((li) => /expired on|1024-bit/.test(li.textContent ?? ''))
    expect(items.map((li) => li.textContent)).toEqual([expect.stringContaining('expired on May 22'), expect.stringContaining('1024-bit')])
    expect(screen.getByRole('heading', { name: 'Do not be caught out by the next expiry' })).toBeInTheDocument()
  })

  it('shows the server’s explanation when the domain cannot be checked, and clears an earlier result', async () => {
    const user = userEvent.setup()
    let answer = ok(report)
    stubChecker(() => answer())
    renderPage(<SslCheckerPage />)
    await user.type(screen.getByLabelText('Domain name'), 'example.com')
    await user.click(screen.getByRole('button', { name: 'Check certificate' }))
    await screen.findByRole('heading', { name: 'Certificate is valid' })

    answer = failure(422, 'HOST_NOT_FOUND', 'We could not find that domain. Check the spelling and try again.')
    await user.click(screen.getByRole('button', { name: 'Check certificate' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('We could not find that domain.')
    expect(screen.queryByRole('heading', { name: 'Certificate is valid' })).not.toBeInTheDocument()
  })

  it('shows the wait message for a rate limit, and a plain message when the network fails', async () => {
    const user = userEvent.setup()
    let answer = failure(429, 'HOST_RATE_LIMITED', 'That domain has been checked several times recently. Please try again in 8 minutes.')
    stubChecker(() => answer())
    renderPage(<SslCheckerPage />)
    await user.type(screen.getByLabelText('Domain name'), 'example.com')
    await user.click(screen.getByRole('button', { name: 'Check certificate' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('try again in 8 minutes')

    answer = () => Promise.reject(new TypeError('network down'))
    await user.click(screen.getByRole('button', { name: 'Check certificate' }))
    expect(await screen.findByText(/could not reach the checker/)).toBeInTheDocument()
  })
})

const site = {
  host: 'example.com', url: 'https://example.com/', checked_at: '2026-06-01T12:00:00Z', verdict: 'up', reason: 'ok',
  status_code: 200, response_time_ms: 1234, speed: 'moderate',
}

function stubSite(answer: () => Promise<Response>) {
  const calls: { url: string; init?: RequestInit }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    if (url.includes('/tools/site-check')) return answer()
    return Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } }))
  }))
  return calls
}

async function checkSite(text = 'example.com') {
  const user = userEvent.setup()
  renderPage(<WebsiteStatusPage />)
  await user.type(screen.getByLabelText('Website'), text)
  await user.click(screen.getByRole('button', { name: 'Check website' }))
  return user
}

describe('WebsiteStatusPage', () => {
  it('points Cloudflare’s 520 and 522 to the guides that explain them', () => {
    renderPage(<WebsiteStatusPage />)
    expect(screen.getByRole('link', { name: '520' })).toHaveAttribute('href', '/blog/error-520')
    expect(screen.getByRole('link', { name: '522' })).toHaveAttribute('href', '/blog/error-522')
  })

  it('points a redirect loop to the guide that fixes it', async () => {
    stubSite(ok({ host: 'example.com', url: 'https://example.com/', checked_at: site.checked_at, verdict: 'down', reason: 'redirect' }))
    await checkSite()
    expect(await screen.findByRole('link', { name: 'How to find and fix the loop' })).toHaveAttribute('href', '/blog/err-too-many-redirects')
  })

  it('asks for a website and will not submit an empty one', () => {
    renderPage(<WebsiteStatusPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'Is My Website Down for Everyone or Just Me?' })).toBeInTheDocument()
    for (const name of ['Check if a website is down', 'Is it down for everyone or just me?', 'Why is my website down?', 'What the HTTP status codes mean']) {
      expect(screen.getByRole('heading', { level: 2, name })).toBeInTheDocument()
    }
    expect(screen.getByRole('link', { name: 'when the domain expires' })).toHaveAttribute('href', '/tools/domain-expiry-checker')
    expect(screen.getByRole('link', { name: 'its DNS records' })).toHaveAttribute('href', '/tools/dns-lookup')
    expect(screen.getByRole('link', { name: 'the certificate' })).toHaveAttribute('href', '/tools/ssl-certificate-checker')
    expect(screen.getByRole('button', { name: 'Check website' })).toBeDisabled()
  })

  it('says a site is up, with its status code, response time and speed, and sends what was typed', async () => {
    const calls = stubSite(ok(site))
    await checkSite('https://Example.com/pricing')
    expect(await screen.findByRole('heading', { name: 'example.com is up' })).toBeInTheDocument()
    expect(screen.getByText(/answered with HTTP 200 OK in 1,234 ms/)).toBeInTheDocument()
    expect(screen.getByText('200 OK', { selector: 'dd' })).toBeInTheDocument()
    expect(screen.getByText(/Moderate/)).toBeInTheDocument()
    expect(screen.getByText('https://example.com/')).toBeInTheDocument()
    const post = calls.find((c) => c.url.includes('/tools/site-check'))!
    expect(post.init?.method).toBe('POST')
    expect(JSON.parse(post.init?.body as string)).toEqual({ host: 'https://Example.com/pricing' })
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'is-website-down' })
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'is-website-down', status: 'up' }) // never the domain
  })

  it('shows a result marked as a sample until a check starts', () => {
    renderPage(<WebsiteStatusPage />)
    const sample = screen.getByRole('figure', { name: /^Sample/ })
    expect(within(sample).getByText('yoursite.example is up')).toBeInTheDocument()
    expect(within(sample).queryByRole('heading')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('link')).not.toBeInTheDocument()
  })

  it('lists how far the request got, and reads out only the outcome', async () => {
    stubSite(ok({ host: 'example.com', url: 'https://example.com/', checked_at: site.checked_at, verdict: 'down', reason: 'connect' }))
    await checkSite()
    const steps = within(await screen.findByRole('list', { name: 'How far the request got' })).getAllByRole('listitem').map((li) => li.textContent)
    expect(steps).toEqual(['✔Name found · Good', '✖Connected · Problem', '•Secure connection · Not reached', '•Page answered · Not reached'])
    expect(screen.getByRole('status')).toHaveTextContent(/^example\.com is not accepting connections$/)
    expect(screen.queryByRole('figure')).not.toBeInTheDocument()
  })

  it('shows where a redirect ended', async () => {
    stubSite(ok({ ...site, final_url: 'https://www.example.com/home' }))
    await checkSite()
    expect(await screen.findByText('https://www.example.com/home')).toBeInTheDocument()
  })

  it('distinguishes a reachable site that refused the request from one that is down', async () => {
    stubSite(ok({ ...site, verdict: 'error_response', reason: 'http_4xx', status_code: 403, speed: 'fast', response_time_ms: 90 }))
    await checkSite()
    expect(await screen.findByRole('heading', { name: 'example.com is reachable, but it returned an error' })).toBeInTheDocument()
    expect(screen.getByText(/refuse automated requests/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Be the first to know next time' })).toBeInTheDocument()
  })

  it.each([
    ['http_5xx', { status_code: 503, response_time_ms: 300, speed: 'fast' }, 'example.com is down', /HTTP 503 Service Unavailable/],
    ['dns', {}, 'We could not find example.com', /did not resolve/],
    ['connect', {}, 'example.com is not accepting connections', /did not accept a connection/],
    ['timeout', {}, 'example.com did not answer in time', /about six seconds/],
    ['redirect', {}, 'example.com redirects in a loop', /too many times/],
    ['tls', {}, 'example.com has a problem with its secure connection', /certificate problem/],
  ])('explains a %s failure', async (reason, extra, headline, detail) => {
    stubSite(ok({ host: 'example.com', url: 'https://example.com/', checked_at: site.checked_at, verdict: 'down', reason, ...extra }))
    await checkSite()
    expect(await screen.findByRole('heading', { name: headline as string })).toBeInTheDocument()
    expect(screen.getByText(detail as RegExp)).toBeInTheDocument()
  })

  it('points a certificate failure to the SSL checker, and warns when only plain HTTP works', async () => {
    stubSite(ok({ ...site, url: 'http://example.com/', https_error: 'tls' }))
    await checkSite()
    expect(await screen.findByText(/secure \(HTTPS\) version could not be reached/)).toBeInTheDocument()
  })

  it('shows no response time or status for a site that never answered', async () => {
    stubSite(ok({ host: 'example.com', url: 'https://example.com/', checked_at: site.checked_at, verdict: 'down', reason: 'connect' }))
    await checkSite()
    await screen.findByRole('heading', { name: /not accepting connections/ })
    expect(screen.queryByText('Status code')).not.toBeInTheDocument()
    expect(screen.queryByText('Response time')).not.toBeInTheDocument()
  })

  it('shows the server’s explanation for a refused domain or a limit, and a plain message when the network fails', async () => {
    let answer = failure(422, 'HOST_NOT_ALLOWED', 'We can only check publicly reachable websites.')
    stubSite(() => answer())
    const user = await checkSite('internal.example.com')
    expect(await screen.findByRole('alert')).toHaveTextContent('publicly reachable')
    answer = failure(429, 'HOST_RATE_LIMITED', 'That domain has been checked several times recently. Please try again in 8 minutes.')
    await user.click(screen.getByRole('button', { name: 'Check website' }))
    expect(await screen.findByText(/try again in 8 minutes/)).toBeInTheDocument()
    answer = () => Promise.reject(new TypeError('network down'))
    await user.click(screen.getByRole('button', { name: 'Check website' }))
    expect(await screen.findByText(/could not reach the checker/)).toBeInTheDocument()
  })
})

const dns = {
  host: 'www.example.com', checked_at: '2026-06-01T12:00:00Z', resolvers: ['Cloudflare (1.1.1.1)'], dnssec: true,
  sections: [
    { type: 'A', records: [{ value: '10.0.0.5', ttl: 300, private: true }, { value: '93.184.216.34', ttl: 300 }] },
    { type: 'AAAA', records: [] },
    { type: 'CNAME', records: [{ value: 'edge.cdn.example.net', ttl: 3600 }] },
    { type: 'MX', records: [{ value: '10 mail.example.com', ttl: 5400 }], more: 3 },
    { type: 'NS', records: [] },
    { type: 'TXT', records: [], failed: true },
    { type: 'SOA', records: [] },
    { type: 'CAA', records: [] },
  ],
}

function stubDns(answer: () => Promise<Response>) {
  const calls: { url: string; init?: RequestInit }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    if (url.includes('/tools/dns-lookup')) return answer()
    return Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } }))
  }))
  return calls
}

async function lookUp(text = 'www.example.com') {
  const user = userEvent.setup()
  renderPage(<DnsLookupPage />)
  await user.type(screen.getByLabelText('Domain'), text)
  await user.click(screen.getByRole('button', { name: 'Look up records' }))
  return user
}

describe('DnsLookupPage', () => {
  it('asks for a domain and will not submit an empty one', () => {
    renderPage(<DnsLookupPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'DNS Lookup: Check Any Domain’s DNS Records' })).toBeInTheDocument()
    for (const name of ['What is a DNS lookup?', 'DNS record types and what they mean', 'DNS lookup or domain registration lookup?']) {
      expect(screen.getByRole('heading', { level: 2, name })).toBeInTheDocument()
    }
    expect(screen.getByRole('heading', { level: 3, name: 'MX record lookup' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'CNAME lookup' })).toHaveAttribute('href', '/tools/cname-lookup')
    expect(screen.getByRole('link', { name: 'TXT record lookup' })).toHaveAttribute('href', '/tools/txt-record-lookup')
    expect(screen.getByRole('link', { name: 'domain registration lookup' })).toHaveAttribute('href', '/tools/domain-expiry-checker')
    expect(screen.getByRole('button', { name: 'Look up records' })).toBeDisabled()
    expect(screen.getByRole('heading', { name: 'Get an alert when a record changes' })).toBeInTheDocument()
  })

  it('shows a result marked as a sample until a lookup starts', () => {
    renderPage(<DnsLookupPage />)
    const sample = screen.getByRole('figure', { name: /^Sample/ })
    expect(within(sample).getByText('DNS records for yoursite.example')).toBeInTheDocument()
    expect(within(sample).queryByRole('heading')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('link')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('button')).not.toBeInTheDocument()
  })

  it('lists the records found, with TTLs, and says what was empty, what failed and who answered', async () => {
    const calls = stubDns(ok(dns))
    await lookUp('https://WWW.example.com/x')
    expect(await screen.findByRole('heading', { name: 'DNS records for www.example.com' })).toBeInTheDocument()
    const table = screen.getByRole('table')
    expect(within(table).getByText('93.184.216.34')).toBeInTheDocument()
    expect(within(table).getByText('10 mail.example.com')).toBeInTheDocument()
    expect(within(table).getAllByRole('rowheader').map((h) => h.textContent)).toEqual(['Website', 'A', 'A', 'CNAME', 'Email', 'MX', 'MX'])
    expect(screen.getByRole('status')).toHaveTextContent(/^DNS records for www\.example\.com$/)
    expect(within(table).getByText('1 h 30 min')).toBeInTheDocument()
    expect(within(table).getByText('and 3 more')).toBeInTheDocument()
    expect(within(table).getByText('private address')).toBeInTheDocument()
    expect(screen.getByText(/only devices inside that network can reach it/)).toBeInTheDocument()
    expect(screen.getByText(/is an alias \(CNAME\) of/)).toBeInTheDocument()
    expect(screen.getByText('No records: AAAA, NS, SOA, CAA.')).toBeInTheDocument()
    expect(screen.getByText(/did not answer for TXT/)).toBeInTheDocument()
    expect(screen.getByText(/Answered by Cloudflare \(1.1.1.1\)/)).toBeInTheDocument()
    expect(screen.getByText('DNSSEC signed and validated')).toBeInTheDocument()
    const post = calls.find((c) => c.url.includes('/tools/dns-lookup'))!
    expect(post.init?.method).toBe('POST')
    expect(JSON.parse(post.init?.body as string)).toEqual({ host: 'https://WWW.example.com/x' })
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'dns-lookup' })
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'dns-lookup', status: 'found' }) // never the domain
  })

  it('says when a name exists but has none of the record types', async () => {
    stubDns(ok({ ...dns, dnssec: false, sections: dns.sections.map((s) => ({ type: s.type, records: [] })) }))
    await lookUp()
    expect(await screen.findByText('The domain exists, but it has none of these record types.')).toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(screen.getByText(/Not validated with DNSSEC/)).toBeInTheDocument()
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'dns-lookup', status: 'empty' })
  })

  it('shows the server’s explanation when the lookup fails, and a fallback when it cannot be reached', async () => {
    let answer = failure(422, 'HOST_NOT_FOUND', 'That domain does not exist in DNS.')
    stubDns(() => answer())
    const user = await lookUp()
    expect(await screen.findByText('That domain does not exist in DNS.')).toBeInTheDocument()
    answer = () => Promise.reject(new TypeError('network down'))
    await user.click(screen.getByRole('button', { name: 'Look up records' }))
    expect(await screen.findByText(/could not reach the lookup/)).toBeInTheDocument()
  })
})

describe('ttlText', () => {
  it.each([[0, '0 s'], [45, '45 s'], [60, '1 min'], [300, '5 min'], [3600, '1 h'], [5400, '1 h 30 min'], [86400, '1 d'], [90061, '1 d 1 h'], [125, '2 min 5 s']])('%i seconds is %s', (s, text) => {
    expect(ttlText(s)).toBe(text)
  })
})

const domainReport = {
  domain: 'example.co.uk', host: 'www.example.co.uk', checked_at: '2026-12-15T12:00:00Z', source: 'rdap', status: 'valid',
  expires_at: '2027-08-13T04:00:00Z', days_remaining: 240, created_at: '1995-08-14T04:00:00Z', updated_at: '2026-08-14T07:01:44Z',
  registrar: 'Example Registrar, Inc.', registry_status: ['client transfer prohibited', 'some new code'], nameservers: ['ns1.example.net', 'ns2.example.net'], dnssec: true,
}

function stubDomain(answer: () => Promise<Response>) {
  const calls: { url: string; init?: RequestInit }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    if (url.includes('/tools/domain-check')) return answer()
    return Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } }))
  }))
  return calls
}

async function checkDomain(text = 'www.example.co.uk') {
  const user = userEvent.setup()
  renderPage(<DomainExpiryPage />)
  await user.type(screen.getByLabelText('Domain'), text)
  await user.click(screen.getByRole('button', { name: 'Check domain' }))
  return user
}

describe('DomainExpiryPage', () => {
  it('asks for a domain and will not submit an empty one', () => {
    renderPage(<DomainExpiryPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'Domain Expiry Checker and Registration Lookup' })).toBeInTheDocument()
    for (const name of ['Look up a domain’s expiration date', 'What a domain registration lookup shows', 'What happens when a domain expires?']) {
      expect(screen.getByRole('heading', { level: 2, name })).toBeInTheDocument()
    }
    expect(screen.getByRole('button', { name: 'Check domain' })).toBeDisabled()
    expect(screen.getByRole('heading', { name: 'Get warned before a domain expires' })).toBeInTheDocument()
  })

  it('shows a result marked as a sample until a check starts', () => {
    renderPage(<DomainExpiryPage />)
    const sample = screen.getByRole('figure', { name: /^Sample/ })
    expect(within(sample).getByText('243 days left.')).toBeInTheDocument()
    expect(within(sample).getByText('Example Registrar')).toBeInTheDocument()
    expect(within(sample).getByText('ns1.yoursite.example')).toBeInTheDocument()
    expect(within(sample).queryByRole('heading')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('link')).not.toBeInTheDocument()
  })

  it('shows the registration, explains status codes and says which domain a subdomain belongs to', async () => {
    const calls = stubDomain(ok(domainReport))
    await checkDomain()
    expect(await screen.findByRole('heading', { name: /^example\.co\.uk is registered until / })).toBeInTheDocument()
    expect(screen.getByText('240 days left.')).toBeInTheDocument()
    expect(screen.getByText(/so this is example\.co\.uk’s registration/)).toBeInTheDocument()
    expect(screen.getByText('Example Registrar, Inc.')).toBeInTheDocument()
    const dates = within(screen.getByRole('list', { name: 'Dates' })).getAllByRole('listitem').map((li) => li.textContent)
    expect(dates).toEqual(['RegisteredAug 14, 1995', 'Last changedAug 14, 2026', 'CheckedDec 15, 2026', 'ExpiresAug 13, 2027'])
    expect(screen.getByRole('status')).toHaveTextContent(/^example\.co\.uk is registered until August 13, 2027$/)
    expect(screen.getByText('ns2.example.net')).toBeInTheDocument()
    expect(screen.getByText('Signed')).toBeInTheDocument()
    expect(screen.getByText(/Transfer lock: the domain cannot be moved/)).toBeInTheDocument()
    expect(screen.getByText('some new code')).toBeInTheDocument() // a code without an explanation is still listed
    const post = calls.find((c) => c.url.includes('/tools/domain-check'))!
    expect(JSON.parse(post.init?.body as string)).toEqual({ host: 'www.example.co.uk' })
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'domain-expiry-checker' })
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'domain-expiry-checker', status: 'valid' }) // never the domain
  })

  it.each([
    [{ status: 'expiring', days_remaining: 12 }, 'example.co.uk expires in 12 days'],
    [{ status: 'expiring', days_remaining: 0 }, 'example.co.uk expires today'],
    [{ status: 'expired', days_remaining: -4 }, 'example.co.uk expired 3 days ago'],
    [{ status: 'unknown', expires_at: undefined, days_remaining: undefined }, 'example.co.uk is registered, but its registry does not publish an expiry date'],
  ])('says when a domain is %o', async (extra, title) => {
    stubDomain(ok({ ...domainReport, host: undefined, ...extra }))
    await checkDomain('example.co.uk')
    expect(await screen.findByRole('heading', { name: title })).toBeInTheDocument()
  })

  it('warns about status codes that mean trouble', async () => {
    stubDomain(ok({ ...domainReport, status: 'expired', days_remaining: -40, registry_status: ['redemption period'] }))
    await checkDomain()
    expect(await screen.findByText(/in the redemption period/)).toHaveClass('tool-fail')
    expect(screen.getByRole('heading', { name: 'Never lose a domain to a missed renewal' })).toBeInTheDocument()
  })

  it('shows the server’s explanation when the check fails', async () => {
    stubDomain(failure(422, 'EXPIRY_UNAVAILABLE', 'The registry for .de domains does not publish expiry dates.'))
    await checkDomain('denic.de')
    expect(await screen.findByText('The registry for .de domains does not publish expiry dates.')).toBeInTheDocument()
  })
})

const headerReport = {
  host: 'example.com', url: 'https://example.com/', status_code: 200, https: true, checked_at: '2026-12-15T12:00:00Z', grade: 'C',
  findings: [
    { id: 'hsts', header: 'Strict-Transport-Security', result: 'pass', value: 'max-age=31536000', detail: 'Browsers will only use HTTPS for this site for 1 year.', graded: true },
    { id: 'csp', header: 'Content-Security-Policy', result: 'fail', detail: 'Missing. A policy limits where scripts load from.', graded: true },
    { id: 'content_type_options', header: 'X-Content-Type-Options', result: 'pass', value: 'nosniff', detail: 'Browsers won’t guess file types.', graded: true },
    { id: 'frame', header: 'X-Frame-Options', result: 'pass', value: 'DENY', detail: 'Other sites can’t embed this one.', graded: true },
    { id: 'referrer_policy', header: 'Referrer-Policy', result: 'warn', detail: 'Missing. Browsers default to strict-origin-when-cross-origin.', graded: true },
    { id: 'permissions_policy', header: 'Permissions-Policy', result: 'warn', detail: 'Missing.', graded: true },
    { id: 'https_redirect', header: 'http:// → https://', result: 'pass', value: '301 → https://example.com/', detail: 'Plain http redirects to https.', graded: false },
    { id: 'coop', header: 'Cross-Origin-Opener-Policy', result: 'info', detail: 'Not set.', graded: false },
    { id: 'server_info', header: 'Server, X-Powered-By', result: 'warn', value: 'Server: nginx/1.18.0', detail: 'These announce software versions.', graded: false },
  ],
  cookies: [{ name: 'session', secure: true, http_only: true, same_site: 'Lax' }, { name: 'prefs', secure: false, http_only: false }],
  headers: [{ name: 'Server', value: 'nginx/1.18.0' }, { name: 'Set-Cookie', value: 'session=(value hidden)' }],
}

function stubHeaders(answer: () => Promise<Response>) {
  const calls: { url: string; init?: RequestInit }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    if (url.includes('/tools/header-check')) return answer()
    return Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } }))
  }))
  return calls
}

async function checkHeaders(text = 'https://example.com/account') {
  const user = userEvent.setup()
  renderPage(<SecurityHeadersPage />)
  await user.type(screen.getByLabelText('Website', { exact: true }), text)
  await user.click(screen.getByRole('button', { name: 'Check headers' }))
  return user
}

describe('SecurityHeadersPage', () => {
  it('asks for a website and will not submit an empty one', () => {
    renderPage(<SecurityHeadersPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'Security Headers Checker: Check Any Website’s HTTP Headers' })).toBeInTheDocument()
    for (const name of ['Check a website’s security headers', 'What are HTTP security headers?', 'What each security header does', 'How to add missing security headers']) {
      expect(screen.getByRole('heading', { level: 2, name })).toBeInTheDocument()
    }
    expect(screen.getByRole('button', { name: 'Check headers' })).toBeDisabled()
    expect(screen.getByRole('heading', { name: 'Keep watching your site, not just its headers' })).toBeInTheDocument()
  })

  it('explains each graded header, and its examples for nginx and Apache set all of them', () => {
    renderPage(<SecurityHeadersPage />)
    const explained = screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)
    expect(explained).toEqual(['HSTS (Strict-Transport-Security)', 'Content-Security-Policy (CSP)', 'X-Frame-Options', 'X-Content-Type-Options', 'Referrer-Policy', 'Permissions-Policy'])
    expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual(['nginx', 'Apache'])
    for (const panel of screen.getAllByRole('tabpanel', { hidden: true })) {
      const code = panel.querySelector('code')!.textContent
      for (const name of ['Strict-Transport-Security', 'X-Content-Type-Options', 'X-Frame-Options', 'Referrer-Policy', 'Permissions-Policy', 'Content-Security-Policy-Report-Only']) {
        expect(code).toContain(` ${name} "`)
      }
    }
  })

  it('doesn’t promise a check every minute, which the Free plan doesn’t have', () => {
    renderPage(<SecurityHeadersPage />)
    renderPage(<WebsiteAuditPage />)
    expect(screen.queryByText(/every minute/)).toBeNull()
  })

  it('shows the grade, each header with what to add, the cookies and the raw headers', async () => {
    const calls = stubHeaders(ok(headerReport))
    await checkHeaders()
    expect(await screen.findByRole('heading', { name: 'example.com scores C' })).toBeInTheDocument()
    expect(screen.getByText('3 of 6 security headers set well.')).toBeInTheDocument()
    expect(screen.getByText('Missing. A policy limits where scripts load from.')).toBeInTheDocument()
    // What to add is suggested only where something is missing or weak.
    expect(screen.getByText("Content-Security-Policy: default-src 'self'; frame-ancestors 'self'")).toBeInTheDocument()
    expect(screen.queryByText('Strict-Transport-Security: max-age=31536000; includeSubDomains')).not.toBeInTheDocument()
    expect(screen.getByText('Server: nginx/1.18.0')).toBeInTheDocument()
    const cookies = screen.getByRole('table')
    const prefs = within(cookies).getByRole('row', { name: /prefs/ })
    expect(within(prefs).getAllByRole('cell')[0]).toHaveTextContent('No')
    expect(within(prefs).getAllByRole('cell')[0].firstChild).toHaveClass('tool-fail')
    expect(screen.getByText('session=(value hidden)')).toBeInTheDocument()
    const post = calls.find((c) => c.url.includes('/tools/header-check'))!
    expect(JSON.parse(post.init?.body as string)).toEqual({ host: 'https://example.com/account' })
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'security-headers-checker' })
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'security-headers-checker', status: 'C' }) // never the site
  })

  it('shows a report marked as a sample until a check answers', async () => {
    stubHeaders(ok(headerReport))
    renderPage(<SecurityHeadersPage />)
    const sample = screen.getByRole('figure', { name: /^Sample/ })
    expect(within(sample).getByText('yoursite.example scores C')).toBeInTheDocument()
    expect(within(sample).getByText('4 of 6 security headers set well.')).toBeInTheDocument() // four points: a C, as the page explains the grade
    expect(within(sample).queryByRole('heading')).not.toBeInTheDocument()
  })

  it('lists the headers that need work first, and puts nothing but the outcome in the announcement', async () => {
    stubHeaders(ok(headerReport))
    await checkHeaders()
    await screen.findByRole('heading', { name: 'example.com scores C' })
    const results = [...document.querySelectorAll('[data-graded] li')].map((li) => /audit-(\w+)/.exec(li.className.replace('audit-part', ''))![1])
    expect(results).toHaveLength(6)
    const order = ['bad', 'warn', 'good']
    expect(results).toEqual([...results].sort((a, b) => order.indexOf(a) - order.indexOf(b)))
    expect(screen.getByRole('status')).toHaveTextContent(/^example\.com scores C$/)
    expect(screen.queryByRole('figure')).not.toBeInTheDocument()
  })

  it('explains a site read over plain http, a redirect and an error page', async () => {
    stubHeaders(ok({ ...headerReport, https: false, https_error: 'connect', grade: 'F', final_url: 'http://www.example.com/', status_code: 403 }))
    await checkHeaders('example.com')
    expect(await screen.findByText(/doesn’t answer over HTTPS/)).toBeInTheDocument()
    expect(screen.getByText(/these are its headers/)).toBeInTheDocument()
    expect(screen.getByText(/answered with status 403/)).toBeInTheDocument()
  })

  it('shows the server’s explanation when the check fails', async () => {
    stubHeaders(failure(422, 'SITE_UNREACHABLE', 'We could not connect to that website.'))
    await checkHeaders('example.com')
    expect(await screen.findByText('We could not connect to that website.')).toBeInTheDocument()
  })
})

describe('a tool opened with ?host=', () => {
  it('fills in the field but does not run the check by itself', async () => {
    const calls = stubHeaders(ok(headerReport))
    renderPage(<SecurityHeadersPage />, '/tools/security-headers-checker?host=example.com')
    expect(screen.getByLabelText('Website', { exact: true })).toHaveValue('example.com')
    expect(screen.getByRole('button', { name: 'Check headers' })).toBeEnabled()
    await new Promise((r) => setTimeout(r, 0))
    expect(calls.some((c) => c.url.includes('/tools/header-check'))).toBe(false)
  })
})

/** Answers each of the audit's five endpoints; a missing one fails as if the check had failed. */
function stubAudit(answers: Record<string, () => Promise<Response>>) {
  const calls: { url: string; init?: RequestInit }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ url, init })
    const hit = Object.entries(answers).find(([path]) => url.includes(path))
    if (hit) return hit[1]()
    return Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } }))
  }))
  return calls
}

async function runAudit(text = 'example.com') {
  const user = userEvent.setup()
  renderPage(<WebsiteAuditPage />)
  await user.type(screen.getByLabelText('Website', { exact: true }), text)
  await user.click(screen.getByRole('button', { name: 'Run audit' }))
  return user
}

describe('WebsiteAuditPage', () => {
  it('asks for a website and will not submit an empty one', () => {
    renderPage(<WebsiteAuditPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'Website Audit' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Run audit' })).toBeDisabled()
    expect(screen.getByRole('heading', { name: 'Get told when any of this changes' })).toBeInTheDocument()
  })

  it('shows a result marked as a sample until a check starts', () => {
    renderPage(<WebsiteAuditPage />)
    const sample = screen.getByRole('figure', { name: /^Sample/ })
    expect(within(sample).getByText('yoursite.example: 3 of 5 checks look good')).toBeInTheDocument()
    expect(within(sample).queryByRole('heading')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('link')).not.toBeInTheDocument()
  })

  it('runs all five checks, sums each up and links to its full report', async () => {
    const calls = stubAudit({
      '/tools/site-check': ok(site),
      '/tools/ssl-check': ok({ ...report, status: 'expiring', days_remaining: 12 }),
      '/tools/domain-check': ok({ ...domainReport, domain: 'example.com', host: undefined }),
      '/tools/dns-lookup': ok({ ...dns, host: 'example.com', sections: [{ type: 'A', records: [{ value: '93.184.216.34', ttl: 300 }] }, { type: 'AAAA', records: [] }] }),
      '/tools/header-check': ok(headerReport),
    })
    await runAudit('https://example.com/account')
    expect(await screen.findByRole('heading', { name: 'example.com: 3 of 5 checks look good' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /^Website status: Up/ })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /^SSL certificate: Expires in 12 days/ })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /^Domain registration: Registered for 240 more days/ })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /^DNS: Resolves/ })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /^Security headers: Grade C/ })).toBeInTheDocument()
    expect(screen.getByText('IPv4 addresses, no IPv6. DNSSEC signed.')).toBeInTheDocument()
    const parts = [...document.querySelectorAll('.audit-parts h3')].map((h) => /^[^:]+/.exec(h.textContent!)![0])
    expect(parts).toEqual(['SSL certificate', 'Security headers', 'Website status', 'Domain registration', 'DNS']) // what needs attention first
    expect([...document.querySelectorAll('.score-bar span')].map((e) => e.className)).toEqual(['score-warn', 'score-warn', 'score-good', 'score-good', 'score-good']) // the same order
    expect(screen.getByRole('status')).toHaveTextContent(/^example\.com: 3 of 5 checks look good$/)
    expect(screen.getByRole('link', { name: 'Full report: SSL certificate' }))
      .toHaveAttribute('href', '/tools/ssl-certificate-checker?host=https%3A%2F%2Fexample.com%2Faccount')
    for (const path of ['site-check', 'ssl-check', 'domain-check', 'dns-lookup', 'header-check']) {
      const post = calls.find((c) => c.url.includes(`/tools/${path}`))!
      expect(JSON.parse(post.init?.body as string)).toEqual({ host: 'https://example.com/account' })
    }
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'website-audit' })
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'website-audit', status: '3/5' }) // never the site
  })

  it('shows a check that failed on its own line and still sums up the rest', async () => {
    stubAudit({
      '/tools/site-check': ok(site),
      '/tools/ssl-check': failure(422, 'TLS_FAILED', 'The server did not complete a TLS handshake.'),
      '/tools/domain-check': ok({ ...domainReport, domain: 'example.com', host: undefined }),
      '/tools/dns-lookup': ok({ ...dns, host: 'example.com', sections: [{ type: 'A', records: [{ value: '93.184.216.34', ttl: 300 }] }, { type: 'AAAA', records: [] }] }),
      '/tools/header-check': ok({ ...headerReport, grade: 'A' }),
    })
    await runAudit()
    expect(await screen.findByRole('heading', { name: 'example.com: 4 of 4 checks look good' })).toBeInTheDocument()
    expect(screen.getByText('The server did not complete a TLS handshake.')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /^SSL certificate\s*· Not checked/ })).toBeInTheDocument()
  })

  it('says it once when every check fails the same way', async () => {
    const bad = failure(422, 'HOST_NOT_FOUND', 'We could not find that domain.')
    stubAudit({ '/tools/site-check': bad, '/tools/ssl-check': bad, '/tools/domain-check': bad, '/tools/dns-lookup': bad, '/tools/header-check': bad })
    await runAudit('nope.invalid')
    expect(await screen.findByText('We could not find that domain.')).toBeInTheDocument()
    expect(screen.getAllByText('We could not find that domain.')).toHaveLength(1)
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'website-audit', status: 'error' })
  })

  it('says once that a name doesn’t exist, and whether it is registered', async () => {
    stubAudit({
      '/tools/site-check': ok({ ...site, host: 'nope.example', verdict: 'down', reason: 'dns', status_code: undefined, response_time_ms: undefined, speed: undefined }),
      '/tools/ssl-check': failure(422, 'HOST_NOT_FOUND', 'We could not find that domain. Check the spelling and try again.'),
      '/tools/domain-check': failure(422, 'DOMAIN_NOT_REGISTERED', 'The registry has no record of that domain, so it is probably not registered.'),
      '/tools/dns-lookup': failure(422, 'HOST_NOT_FOUND', 'That domain does not exist in DNS.'),
      '/tools/header-check': failure(422, 'HOST_NOT_FOUND', 'We could not find that domain. Check the spelling and try again.'),
    })
    await runAudit('nope.example')
    expect(await screen.findByText('We couldn’t find nope.example. The registry has no record of that domain, so it is probably not registered.')).toBeInTheDocument()
    expect(document.querySelector('.audit-parts')).toBeNull()
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'website-audit', status: 'error' })
  })
})

describe('CronExplainerPage', () => {
  it('explains the example straight away, field by field, and lists the next runs once in a browser', async () => {
    renderPage(<CronExplainerPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'Cron Expression Generator and Explainer' })).toBeInTheDocument()
    expect(screen.getByText('At 9:00 AM, on weekdays')).toBeInTheDocument()
    const fields = screen.getByRole('table', { name: 'Each field of the expression' })
    expect(within(within(fields).getByRole('row', { name: /Day of week/ })).getByText('Monday through Friday')).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: /^Next runs/ })).toBeInTheDocument()
    const runs = within(screen.getByRole('list', { name: /^Next runs/ })).getAllByRole('listitem')
    expect(runs).toHaveLength(5)
    expect(runs[0]).toHaveTextContent(/in (under a minute|\d+)/)
    expect(screen.getByRole('status')).toHaveTextContent('Runs: At 9:00 AM, on weekdays')
    expect(screen.getByRole('heading', { name: 'Know when a cron job doesn’t run' })).toBeInTheDocument()
    expect(trackEvent).not.toHaveBeenCalledWith('tool_use', expect.anything()) // the example isn't a use
  })

  it('explains as you type, says what is wrong, and never sends the expression anywhere', async () => {
    const fetchMock = vi.fn((_url: string) => Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } })))
    vi.stubGlobal('fetch', fetchMock)
    const user = userEvent.setup()
    renderPage(<CronExplainerPage />)
    const input = screen.getByLabelText('Cron expression')
    await user.clear(input)
    await user.type(input, '0 9 * * 7')
    expect(screen.getByRole('alert')).toHaveTextContent('Use 0 (or SUN) for Sunday.')
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByText('Fix the expression to see what it means and when it runs.')).toBeInTheDocument()
    expect(screen.queryByRole('table', { name: 'Each field of the expression' })).not.toBeInTheDocument()
    await user.clear(input)
    await user.type(input, '0 12 13 * 5')
    expect(screen.getByText('At noon, on the 13th of the month, and on Fridays')).toBeInTheDocument()
    expect(screen.getByText(/a day matching either one counts/)).toBeInTheDocument()
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'cron-expression-explainer' })
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'cron-expression-explainer', status: 'valid' }) // never the expression
    expect(fetchMock.mock.calls.filter(([url]) => String(url).includes('/tools/'))).toHaveLength(0)
  })

  it('fills in an example, says a schedule that never runs, and reads ?cron= from a shared link', async () => {
    const user = userEvent.setup()
    renderPage(<CronExplainerPage />, '/tools/cron-expression-explainer?cron=0%200%2030%202%20*')
    expect(screen.getByLabelText('Cron expression')).toHaveValue('0 0 30 2 *')
    expect(await screen.findByRole('alert')).toHaveTextContent('This never runs in the next year.')
    await user.click(screen.getByRole('button', { name: 'Every 5 minutes' }))
    expect(screen.getByLabelText('Cron expression')).toHaveValue('*/5 * * * *')
    expect(screen.getByText('Every 5 minutes', { selector: '.cron-sentence' })).toBeInTheDocument()
  })

  it('builds an expression from choices', async () => {
    const user = userEvent.setup()
    renderPage(<CronExplainerPage />)
    const input = screen.getByLabelText('Cron expression')
    expect(screen.getByRole('radio', { name: 'Weekly' })).toBeChecked() // the example, 0 9 * * 1-5
    fireEvent.change(screen.getByLabelText('Time'), { target: { value: '08:30' } })
    expect(input).toHaveValue('30 8 * * 1-5')
    await user.click(screen.getByRole('checkbox', { name: 'Friday' }))
    expect(input).toHaveValue('30 8 * * 1-4')
    await user.click(screen.getByRole('radio', { name: 'Monthly' }))
    await user.selectOptions(screen.getByLabelText('Day of the month'), '31')
    expect(input).toHaveValue('30 8 31 * *')
    expect(screen.getByText(/Months without the 31st skip that run/)).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: 'Minutes' }))
    await user.selectOptions(screen.getByLabelText('Every'), '15')
    expect(input).toHaveValue('*/15 * * * *')
    await user.click(screen.getByRole('radio', { name: 'Hourly' }))
    await user.selectOptions(screen.getByLabelText('Minutes past the hour'), '20')
    expect(input).toHaveValue('20 * * * *')
    expect(trackEvent).toHaveBeenCalledWith('tool_use', { tool: 'cron-expression-explainer' })
  })

  it('follows what is typed, and leaves an expression it can’t show alone', async () => {
    const user = userEvent.setup()
    renderPage(<CronExplainerPage />, '/tools/cron-expression-explainer?cron=*/15%209-17%20*%20*%201-5')
    const input = screen.getByLabelText('Cron expression')
    expect(input).toHaveValue('*/15 9-17 * * 1-5')
    expect(screen.getByRole('radio', { name: 'Custom' })).toBeChecked()
    await user.clear(input)
    await user.type(input, '0 9 *')
    expect(screen.queryByRole('radio', { checked: true })).toBeNull()
    await user.type(input, ' * *')
    expect(screen.getByRole('radio', { name: 'Daily' })).toBeChecked()
    expect(screen.queryByRole('radio', { name: 'Custom' })).toBeNull()
  })

  it('keeps a day and a time a weekly schedule needs', () => {
    renderPage(<CronExplainerPage />, '/tools/cron-expression-explainer?cron=0%209%20*%20*%201')
    expect(screen.getByRole('checkbox', { name: 'Monday' })).toBeDisabled() // the only day ticked
    fireEvent.change(screen.getByLabelText('Time'), { target: { value: '' } })
    expect(screen.getByLabelText('Cron expression')).toHaveValue('0 9 * * 1')
  })

  it('copies the expression, and doesn’t say so when it can’t', async () => {
    const user = userEvent.setup()
    const writeText = vi.fn().mockRejectedValueOnce(new Error('denied')).mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
    renderPage(<CronExplainerPage />)
    const copy = screen.getByRole('button', { name: 'Copy expression' })
    await user.click(copy)
    expect(screen.queryByText('Copied to the clipboard')).toBeNull()
    await user.click(copy)
    expect(writeText).toHaveBeenLastCalledWith('0 9 * * 1-5')
    expect(await screen.findByText('Copied to the clipboard')).toBeInTheDocument()
    await user.clear(screen.getByLabelText('Cron expression'))
    expect(screen.getByRole('button', { name: /Cop(y|ied)/ })).toBeDisabled()
  })

  it('shows a shortcut’s five fields', () => {
    renderPage(<CronExplainerPage />, '/tools/cron-expression-explainer?cron=@weekly')
    expect(screen.getByText('At midnight, on Sundays')).toBeInTheDocument()
    expect(screen.getByText('0 0 * * 0')).toBeInTheDocument()
  })
})
