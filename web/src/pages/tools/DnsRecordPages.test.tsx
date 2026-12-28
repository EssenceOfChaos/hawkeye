import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import { trackEvent } from '../../analytics'
import { dnsReport } from '../../tools/dnsReportFixture'
import { CnameLookupPage } from './CnameLookupPage'
import { TxtLookupPage } from './TxtLookupPage'

vi.mock('../../analytics', () => ({ trackEvent: vi.fn(), trackPageView: vi.fn(), openCookieSettings: vi.fn(), initAnalytics: vi.fn(), analyticsEnabled: () => false, useConsent: () => ({}) }))

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const notFound = () => json(422, { error: { code: 'HOST_NOT_FOUND', message: 'That domain does not exist in DNS.' } })

/** What the lookup answers, by the name asked for. A name that isn't listed doesn't exist. */
let answers: Record<string, () => Response | Promise<Response>>
let asked: string[]

beforeEach(() => {
  answers = {}
  asked = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (!String(url).includes('/tools/dns-lookup')) return Promise.resolve(json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } }))
    const { host } = JSON.parse(init?.body as string) as { host: string }
    asked.push(host)
    return Promise.resolve((answers[host] ?? notFound)())
  }))
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})

const found = (host: string, records: Parameters<typeof dnsReport>[1]) => { answers[host] = () => json(200, dnsReport(host, records)) }

async function lookUp(page: React.ReactNode, host: string, button: string) {
  const user = userEvent.setup()
  render(<MemoryRouter><AuthProvider>{page}</AuthProvider></MemoryRouter>)
  await user.type(screen.getByLabelText('Domain'), host)
  await user.click(screen.getByRole('button', { name: button }))
  return user
}

const headings = (level: number) => screen.getAllByRole('heading', { level }).map((h) => h.textContent)

describe('CnameLookupPage', () => {
  const look = (host: string) => lookUp(<CnameLookupPage />, host, 'Look up CNAME')

  it('asks for a name, explains CNAME records and doesn’t claim to monitor them', () => {
    render(<MemoryRouter><AuthProvider><CnameLookupPage /></AuthProvider></MemoryRouter>)
    expect(headings(1)).toEqual(['CNAME Lookup: See Where a CNAME Record Points'])
    expect(headings(2)).toEqual(['Look up a CNAME record', 'What is a CNAME record?', 'Why doesn’t my CNAME record show?', 'Know when a name stops leading anywhere'])
    expect(screen.getByRole('button', { name: 'Look up CNAME' })).toBeDisabled()
    expect(asked).toEqual([])
  })

  it('shows a result marked as a sample until a lookup starts', () => {
    render(<MemoryRouter><AuthProvider><CnameLookupPage /></AuthProvider></MemoryRouter>)
    const sample = screen.getByRole('figure', { name: /^Sample/ })
    expect(within(sample).getByText('www.yoursite.example is an alias of shops.example.net')).toBeInTheDocument()
    expect(within(sample).queryByRole('heading')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('link')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('button')).not.toBeInTheDocument()
  })

  it('says where an alias points and that it leads to an address', async () => {
    found('www.example.com', { CNAME: ['x.example.net'], A: ['203.0.113.7'] })
    await look('www.example.com')
    expect(await screen.findByRole('heading', { name: 'www.example.com is an alias of x.example.net' })).toBeInTheDocument()
    const path = within(screen.getByRole('list', { name: 'Where the alias leads' })).getAllByRole('listitem').map((li) => li.textContent)
    expect(path).toEqual([
      'www.example.comThe name you looked up.',
      'x.example.netThe name it is an alias of. Resolvers may keep this answer for up to 5 min (its TTL).',
      '203.0.113.7The alias leads to an address.',
    ])
    expect(screen.getByRole('status')).toHaveTextContent(/^www\.example\.com is an alias of x\.example\.net$/)
    expect(screen.queryByRole('figure')).not.toBeInTheDocument()
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'cname-lookup', status: 'found' })
    expect(JSON.stringify(vi.mocked(trackEvent).mock.calls)).not.toContain('example')
  })

  it('warns about an alias that leads to no address, but not for a name that isn’t a website', async () => {
    found('www.example.com', { CNAME: ['gone.example.net'] })
    found('s1._domainkey.example.com', { CNAME: ['s1.example.net'] })
    const user = await look('www.example.com')
    expect(await screen.findByText(/This alias leads to no address/)).toBeInTheDocument()
    await user.clear(screen.getByLabelText('Domain'))
    await user.type(screen.getByLabelText('Domain'), 's1._domainkey.example.com')
    await user.click(screen.getByRole('button', { name: 'Look up CNAME' }))
    expect(await screen.findByRole('heading', { name: 's1._domainkey.example.com is an alias of s1.example.net' })).toBeInTheDocument()
    expect(screen.queryByText(/leads to no address/)).toBeNull()
  })

  it('offers to check www when a main domain has no CNAME', async () => {
    found('example.com', { SOA: ['ns1 h 1 2 3 4 5'], A: ['203.0.113.7'] })
    found('www.example.com', { CNAME: ['x.example.net'], A: ['203.0.113.7'] })
    const user = await look('example.com')
    expect(await screen.findByRole('heading', { name: 'example.com has no CNAME record' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Check www.example.com' }))
    expect(await screen.findByRole('heading', { name: 'www.example.com is an alias of x.example.net' })).toBeInTheDocument()
    expect(asked).toEqual(['example.com', 'www.example.com'])
    expect(screen.getByLabelText('Domain')).toHaveValue('www.example.com')
  })

  it('doesn’t say a name has no address when nobody answered for its addresses', async () => {
    found('shop.example.com', { A: 'failed' })
    await look('shop.example.com')
    expect(await screen.findByRole('heading', { name: 'shop.example.com has no CNAME record' })).toBeInTheDocument()
    expect(screen.getByText(/could not check whether it has an address/)).toBeInTheDocument()
    expect(screen.queryByText(/has no address of its own/)).toBeNull()
  })

  it('says that www doesn’t exist, not that the domain may have expired, after its button', async () => {
    found('example.com', { SOA: ['ns1 h 1 2 3 4 5'], A: ['203.0.113.7'] })
    const user = await look('example.com')
    await user.click(await screen.findByRole('button', { name: 'Check www.example.com' }))
    expect(await screen.findByText('www.example.com does not exist in DNS, so it has no CNAME record.')).toBeInTheDocument()
    expect(screen.queryByText(/That domain does not exist/)).toBeNull()
  })

  it('says to try again, not that there is no CNAME, when nobody answered', async () => {
    found('www.example.com', { CNAME: 'failed', A: ['203.0.113.7'] })
    await look('www.example.com')
    expect(await screen.findByText('The resolvers did not answer. Try again in a moment.')).toBeInTheDocument()
    expect(screen.queryByText(/has no CNAME/)).toBeNull()
  })
})

describe('TxtLookupPage', () => {
  const look = (host: string) => lookUp(<TxtLookupPage />, host, 'Look up TXT records')
  const checkDmarc = (user: ReturnType<typeof userEvent.setup>) => user.click(screen.getByRole('button', { name: 'Check DMARC' }))
  const spf = 'v=spf1 include:_spf.google.com ~all'

  it('asks for a domain and says where the email records are', () => {
    render(<MemoryRouter><AuthProvider><TxtLookupPage /></AuthProvider></MemoryRouter>)
    expect(headings(1)).toEqual(['TXT Record Lookup: Check a Domain’s DNS TXT Records'])
    expect(headings(2)).toEqual(['Look up TXT records', 'What is a TXT record?', 'Where to find SPF, DKIM and DMARC records', 'Get an alert when a TXT record changes'])
    expect(asked).toEqual([])
  })

  it('shows a result marked as a sample until a lookup starts', () => {
    render(<MemoryRouter><AuthProvider><TxtLookupPage /></AuthProvider></MemoryRouter>)
    const sample = screen.getByRole('figure', { name: /^Sample/ })
    expect(within(sample).getByText('TXT records for yoursite.example')).toBeInTheDocument()
    expect(within(sample).queryByRole('heading')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('link')).not.toBeInTheDocument()
    expect(within(sample).queryByRole('button')).not.toBeInTheDocument()
  })

  it('lists each record with what it is for', async () => {
    found('example.com', { SOA: ['ns1 h 1 2 3 4 5'], TXT: [spf, 'MS=ms12345678'] })
    await look('example.com')
    expect(await screen.findByRole('heading', { name: 'TXT records for example.com' })).toBeInTheDocument()
    expect(screen.getAllByRole('columnheader').map((h) => h.textContent)).toEqual(['What it’s for', 'Value', 'TTL'])
    expect(screen.getByRole('rowheader', { name: /^SPF/ })).toBeInTheDocument()
    expect(screen.getByRole('rowheader', { name: /^Microsoft verification/ })).toBeInTheDocument()
    expect(screen.getByText(spf)).toBeInTheDocument()
    expect(screen.queryByText(/more than one SPF record/)).toBeNull()
    expect(screen.queryByText(/Long records are cut/)).toBeNull()
    expect(trackEvent).toHaveBeenCalledWith('tool_result', { tool: 'txt-record-lookup', status: 'found' })
  })

  it('warns about two SPF records', async () => {
    found('example.com', { TXT: [spf, 'v=spf1 -all'] })
    await look('example.com')
    expect(await screen.findByText(/more than one SPF record/)).toBeInTheDocument()
  })

  it('says when there are none, but not when the resolvers didn’t answer', async () => {
    found('example.com', {})
    found('example.org', { TXT: 'failed' })
    const user = await look('example.com')
    expect(await screen.findByRole('heading', { name: 'example.com has no TXT records' })).toBeInTheDocument()
    await user.clear(screen.getByLabelText('Domain'))
    await user.type(screen.getByLabelText('Domain'), 'example.org')
    await user.click(screen.getByRole('button', { name: 'Look up TXT records' }))
    expect(await screen.findByText('The resolvers did not answer. Try again in a moment.')).toBeInTheDocument()
    expect(screen.queryByText(/has no TXT records/)).toBeNull()
  })

  it('says when a long record is cut', async () => {
    found('example.com', { TXT: ['x'.repeat(1024) + '…'] })
    await look('example.com')
    expect(await screen.findByText('Long records are cut to 1,024 characters here.')).toBeInTheDocument()
  })

  it('says an SPF record may be hidden when there are too many records to show', async () => {
    const report = dnsReport('example.com', { TXT: ['hello world'] })
    report.sections.find((s) => s.type === 'TXT')!.more = 3
    answers['example.com'] = () => json(200, report)
    await look('example.com')
    expect(await screen.findByText('and 3 more')).toBeInTheDocument()
    expect(screen.getByText(/SPF record may be among the ones not shown/)).toBeInTheDocument()
  })

  it('warns that mail servers ignore a DMARC record written in lowercase', async () => {
    found('example.com', { SOA: ['ns1 h 1 2 3 4 5'], TXT: [spf] })
    found('_dmarc.example.com', { TXT: ['v=dmarc1; p=reject'] })
    const user = await look('example.com')
    await screen.findByText(spf)
    expect(screen.queryByText(/Mail servers ignore/)).toBeNull()
    expect(screen.queryByText(/among the ones not shown/)).toBeNull()
    await checkDmarc(user)
    expect(await screen.findByText(/Mail servers ignore this DMARC record/)).toBeInTheDocument()
  })

  it('checks DMARC beside the first result', async () => {
    found('example.com', { SOA: ['ns1 h 1 2 3 4 5'], TXT: [spf] })
    found('_dmarc.example.com', { TXT: ['v=DMARC1; p=reject'] })
    const user = await look('example.com')
    await screen.findByText(spf)
    await checkDmarc(user)
    expect(await screen.findByText('v=DMARC1; p=reject')).toBeInTheDocument()
    expect(asked).toEqual(['example.com', '_dmarc.example.com'])
    expect(screen.getByText(spf)).toBeInTheDocument()
    expect(screen.getByLabelText('Domain')).toHaveValue('example.com')
    expect(vi.mocked(trackEvent).mock.calls.filter(([name]) => name === 'tool_result')).toHaveLength(1)
  })

  it.each([
    ['the name doesn’t exist', () => {}],
    ['a wildcard answers with something else', () => found('_dmarc.example.com', { TXT: ['hello world'] })],
  ])('says there is no DMARC record when %s', async (_, prepare) => {
    found('example.com', { SOA: ['ns1 h 1 2 3 4 5'], TXT: [spf] })
    prepare()
    const user = await look('example.com')
    await screen.findByText(spf)
    await checkDmarc(user)
    expect(await screen.findByText(/No DMARC record at _dmarc\.example\.com/)).toBeInTheDocument()
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.queryByText(/main domain’s DMARC policy/)).toBeNull()
  })

  it.each([
    ['its own records', { TXT: [spf] }],
    ['an alias, whose target’s SOA record shows', { CNAME: ['example.net'], SOA: ['ns1 h 1 2 3 4 5'], TXT: [spf] }],
  ])('says a subdomain with %s may be covered by its main domain', async (_, records) => {
    found('shop.example.com', records)
    const user = await look('shop.example.com')
    await screen.findByText(spf)
    await checkDmarc(user)
    expect(await screen.findByText(/main domain’s DMARC policy may still apply/)).toBeInTheDocument()
  })

  it('doesn’t say there is no DMARC record when the check failed', async () => {
    found('example.com', { TXT: [spf] })
    answers['_dmarc.example.com'] = () => Promise.reject(new TypeError('offline'))
    const user = await look('example.com')
    await screen.findByText(spf)
    await checkDmarc(user)
    expect(await screen.findByText(/could not reach the lookup/)).toBeInTheDocument()
    expect(screen.queryByText(/No DMARC record/)).toBeNull()
    found('_dmarc.example.com', { TXT: 'failed' })
    await checkDmarc(user)
    expect(await screen.findByText('The resolvers did not answer. Try again in a moment.')).toBeInTheDocument()
    expect(screen.queryByText(/No DMARC record/)).toBeNull()
  })

  it('doesn’t offer the DMARC check for a name that isn’t a website', async () => {
    found('_dmarc.example.com', { TXT: ['v=DMARC1; p=reject'] })
    await look('_dmarc.example.com')
    expect(await screen.findByText('v=DMARC1; p=reject')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Check DMARC' })).toBeNull()
  })
})
