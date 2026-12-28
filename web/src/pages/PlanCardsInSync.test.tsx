import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { BillingPage } from './BillingPage'
import { LandingPage } from './LandingPage'
import { MonitoringLandingPage } from './MonitoringLandingPage'

// The pricing cards on the landing page, the monitoring landing page and the billing page must always say the same thing about each plan.
// Every optional plan field is switched on for the top plan, so a feature added to one page and forgotten on another fails here.

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const free = { code: 'free', name: 'Free', monthly_price_cents: 0, max_monitors: 5, minimum_check_interval_seconds: 300, history_retention_days: 7, max_domains: 3, max_team_members: 1, max_regions: 1, max_workflows: 1, max_workflow_steps: 3, max_ai_analyses: 25 }
const pro = {
  code: 'pro', name: 'Pro', monthly_price_cents: 1900, annual_price_cents: 19000, max_monitors: 50, minimum_check_interval_seconds: 60, history_retention_days: 90,
  max_domains: 25, max_team_members: 3, max_regions: 3, maintenance_enabled: true, tcp_enabled: true, otlp_export_enabled: true, reports_enabled: true, api_write_enabled: true, ai_drafts_enabled: true, max_ai_analyses: 250,
  max_client_links: 3,
}
// 210 monitors, not the real 200: the public pages first show the plans built into the site (plans.json), so only a number those don't have tells that
// the plans stubbed here have arrived. See stubbedPlansShown.
const agency = {
  code: 'agency', name: 'Agency', monthly_price_cents: 5900, annual_price_cents: 59000, max_monitors: 210, minimum_check_interval_seconds: 60, history_retention_days: 365,
  max_domains: 100, max_team_members: 5, max_regions: 5, maintenance_enabled: true, tcp_enabled: true, otlp_export_enabled: true, reports_enabled: true, branded_reports_enabled: true, api_write_enabled: true, ai_drafts_enabled: true,
  max_workflows: 50, max_workflow_steps: 10, max_status_page_domains: 50, max_ai_analyses: 1000, max_client_links: 50,
}
const plans = [free, pro, agency]

const user = { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' }
const subscription = { billing_enabled: true, plan: free, status: 'active', paid_access: false, cancel_at_period_end: false, current_period_end: null, can_manage: false, has_subscription: false }
const usage = { plan: free, monitors_used: 1, monitor_limit: 5, over_limit: false, next_plan: null }

function stubApi(signedIn: boolean, annual = false) {
  const fetch = vi.fn((url: string, _init?: RequestInit) => {
    if (url.includes('/plans')) return json(200, { plans, billing_enabled: true, annual_billing_enabled: annual })
    if (!signedIn) return json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
    if (url.includes('/auth/me')) return json(200, { user, organizations: [{ id: 'o', name: 'Org', role: 'owner' }] })
    if (url.includes('/billing/subscription')) return json(200, { subscription: { ...subscription, annual_billing_enabled: annual }, usage })
    if (url.includes('/billing/checkout-session')) return json(400, { error: { code: 'VALIDATION_ERROR', message: 'stop here' } })
    return json(404, {})
  })
  vi.stubGlobal('fetch', fetch)
  return fetch
}

/** What a visitor reads on each plan card: the tagline, price and every feature line, in order, by plan name. */
function readCards(): Record<string, string[]> {
  const cards: Record<string, string[]> = {}
  for (const card of document.querySelectorAll<HTMLElement>('.plan')) {
    const name = card.querySelector('h3')?.firstChild?.textContent?.trim() ?? '' // the billing page adds a "Current plan" badge after the name
    cards[name] = [
      card.querySelector('.plan-tagline')?.textContent ?? '',
      card.querySelector('.price')?.textContent ?? '',
      ...[...card.querySelectorAll('ul li')].map((li) => li.textContent ?? ''),
    ]
  }
  return cards
}

/** Waits until the page shows the stubbed plans instead of the ones built into the site. */
const stubbedPlansShown = () => screen.findAllByText('210 monitors')

async function cardsOn(ui: React.ReactElement, signedIn: boolean, yearly = false) {
  stubApi(signedIn, yearly)
  const { unmount } = render(<MemoryRouter><AuthProvider>{ui}</AuthProvider></MemoryRouter>)
  await stubbedPlansShown()
  if (yearly) fireEvent.click(await screen.findByRole('radio', { name: 'Yearly · 2 months free' }))
  const cards = readCards()
  unmount()
  return cards
}

describe('pricing cards stay in sync', () => {
  it('show the same plans, prices and features on the landing page, the monitoring landing page and the billing page', async () => {
    const landing = await cardsOn(<LandingPage />, false)
    const monitoring = await cardsOn(<MonitoringLandingPage />, false)
    const billing = await cardsOn(<BillingPage />, true)

    expect(Object.keys(landing)).toEqual(['Free', 'Pro', 'Agency'])
    expect(monitoring).toEqual(landing)
    expect(billing).toEqual(landing)
  })

  it('show the limits on every card and only what each plan adds over the one before it, on all three pages', async () => {
    for (const [ui, signedIn] of [[<LandingPage key="landing" />, false], [<MonitoringLandingPage key="monitoring" />, false], [<BillingPage key="billing" />, true]] as const) {
      const cards = await cardsOn(ui, signedIn)
      expect(cards.Free.slice(2)).toEqual(['5 monitors', 'Checks every 5 minutes, cron jobs every minute', '7 days of history', 'Checks from 1 HawkEye region', '25 AI root cause analyses a month'])
      expect(cards.Pro.slice(2)).toEqual([
        '50 monitors', 'Checks every 1 minute', '90 days of history', 'Checks from up to 3 HawkEye regions worldwide', '250 AI root cause analyses a month',
        '3 team members, with two-factor sign-in you can require', 'Maintenance windows and quiet deploys from CI', 'TCP port monitors', 'API and Claude can make changes, not just read',
        'Checks sent as spans to your OpenTelemetry tracing',
        'Private pages for 3 clients, no login needed', 'Monthly PDF uptime reports',
        'AI-drafted incident updates',
      ])
      expect(cards.Agency.slice(2)).toEqual([
        '210 monitors', 'Checks every 1 minute', '365 days of history', 'Checks from up to 5 HawkEye regions worldwide', '1,000 AI root cause analyses a month',
        '5 team members', 'Status pages on your clients’ own domains', 'Reports with your name and logo',
      ])
      // Features every plan has are said once, under the cards, not repeated on each.
      for (const card of Object.values(cards)) expect(card).not.toContain('Alerts that show what changed: status, headers and timings')
    }
  })

  it('show the same yearly prices on all three pages when yearly billing is offered', async () => {
    const landing = await cardsOn(<LandingPage />, false, true)
    const monitoring = await cardsOn(<MonitoringLandingPage />, false, true)
    const billing = await cardsOn(<BillingPage />, true, true)
    expect(landing.Pro[1]).toBe('$190 / year')
    expect(landing.Agency[1]).toBe('$590 / year')
    expect(landing.Free[1]).toBe('$0')
    expect(monitoring).toEqual(landing)
    expect(billing).toEqual(landing)
  })

  it('put the button right under the price, above the long lists, and an icon on every line', async () => {
    for (const [ui, signedIn] of [[<LandingPage key="landing" />, false], [<MonitoringLandingPage key="monitoring" />, false], [<BillingPage key="billing" />, true]] as const) {
      stubApi(signedIn)
      const { unmount } = render(<MemoryRouter><AuthProvider>{ui}</AuthProvider></MemoryRouter>)
      await stubbedPlansShown()
      const pro = [...document.querySelectorAll<HTMLElement>('.plan')].find((c) => c.querySelector('h3')?.textContent === 'Pro')!
      const button = pro.querySelector('a.button, button')!
      expect(pro.querySelector('.price')!.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(button.compareDocumentPosition(pro.querySelector('.plan-limits')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      for (const li of pro.querySelectorAll('li')) expect(li.querySelector('svg')).toHaveAttribute('aria-hidden', 'true')
      unmount()
    }
  })

  it('says something under the Free price too when yearly prices show, so the buttons line up', async () => {
    stubApi(false, true)
    const { unmount } = render(<MemoryRouter><AuthProvider><LandingPage /></AuthProvider></MemoryRouter>)
    await stubbedPlansShown()
    fireEvent.click(await screen.findByRole('radio', { name: 'Yearly · 2 months free' }))
    expect([...document.querySelectorAll('.plan')].map((c) => c.querySelector('.price-note')?.textContent)).toEqual([
      'Free for as long as you like', '2 months free · billed once a year instead of $19 a month', '2 months free · billed once a year instead of $59 a month',
    ])
    unmount()
  })

  it('offers no yearly option when the server does not', async () => {
    stubApi(false, false)
    const { unmount } = render(<MemoryRouter><AuthProvider><LandingPage /></AuthProvider></MemoryRouter>)
    await stubbedPlansShown()
    expect(screen.queryByRole('radiogroup', { name: 'Billing period' })).not.toBeInTheDocument()
    unmount()
  })
})

describe('yearly checkout', () => {
  it('asks the server for the yearly price of the chosen plan', async () => {
    const fetch = stubApi(true, true)
    render(<MemoryRouter><AuthProvider><BillingPage /></AuthProvider></MemoryRouter>)
    fireEvent.click(await screen.findByRole('radio', { name: 'Yearly · 2 months free' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Choose Agency' }))
    await waitFor(() => expect(fetch.mock.calls.some(([u]) => String(u).includes('/billing/checkout-session'))).toBe(true))
    const call = fetch.mock.calls.find(([u]) => String(u).includes('/billing/checkout-session'))!
    expect(JSON.parse(String(call[1]?.body))).toEqual({ plan: 'agency', interval: 'year' })
  })
})
