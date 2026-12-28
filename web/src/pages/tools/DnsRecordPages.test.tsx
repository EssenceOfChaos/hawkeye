import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import { trackEvent } from '../../analytics'
import { dnsReport } from '../../tools/dnsReportFixture'
import { CnameLookupPage } from './CnameLookupPage'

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

  it('says where an alias points and that it leads to an address', async () => {
    found('www.example.com', { CNAME: ['x.example.net'], A: ['203.0.113.7'] })
    await look('www.example.com')
    expect(await screen.findByRole('heading', { name: 'www.example.com is an alias of x.example.net' })).toBeInTheDocument()
    expect(screen.getByText('The alias leads to an address: 203.0.113.7')).toBeInTheDocument()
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

  it('says to try again, not that there is no CNAME, when nobody answered', async () => {
    found('www.example.com', { CNAME: 'failed', A: ['203.0.113.7'] })
    await look('www.example.com')
    expect(await screen.findByText('The resolvers did not answer. Try again in a moment.')).toBeInTheDocument()
    expect(screen.queryByText(/has no CNAME/)).toBeNull()
  })
})
