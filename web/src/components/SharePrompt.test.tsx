import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Milestone } from '../api'
import { milestoneCopy, outageLength, shareLinks, shareURL, uptimeFigure } from '../share'
import { MilestoneCard, SharePrompt } from './SharePrompt'

afterEach(() => vi.unstubAllGlobals())

const ms = (kind: string, detail: Record<string, unknown> = {}): Milestone => ({ id: `ms-${kind}`, kind, reached_at: '2026-12-13T00:00:00Z', detail })
const ALL = [ms('first_monitor'), ms('days_30'), ms('days_100'), ms('uptime', { percent: 100, checks: 744 }),
  ms('uptime', { percent: 99.995, checks: 43200 }), ms('first_incident_resolved', { incident_id: 'i1', seconds: 14 * 60 })]

// X counts a link as 23 characters and an emoji as 2.
const xLength = (post: string) => [...post].reduce((n, c) => n + ((c.codePointAt(0) ?? 0) > 0x2fff ? 2 : 1), 0) + '\n\n🔗 '.length + 1 + 23

function stubApi() {
  const calls: { method: string; url: string; body: unknown }[] = []
  document.cookie = 'csrf_token=t; path=/'
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    calls.push({ method: init?.method ?? 'GET', url, body: init?.body ? JSON.parse(init.body as string) : undefined })
    if (url.endsWith('/milestones/next')) {
      return Promise.resolve(new Response(JSON.stringify({ milestone: ms('days_30') }), { status: 200, headers: { 'Content-Type': 'application/json' } }))
    }
    return Promise.resolve(new Response(null, { status: 204 }))
  }))
  return calls
}

describe('milestone copy', () => {
  it('words every kind, tags @HawkEyeOnX on X and names HawkEye on Telegram, and keeps X posts under 280', () => {
    for (const m of ALL) {
      const c = milestoneCopy(m)!
      expect(c.heading).not.toBe('')
      expect(c.posts.x).toContain('@HawkEyeOnX')
      expect(c.posts.telegram).toContain('HawkEye')
      expect(c.posts.telegram).not.toContain('@')
      expect(xLength(c.posts.x)).toBeLessThanOrEqual(280)
    }
  })

  it('gives the measured figures and the outage length', () => {
    expect(milestoneCopy(ALL[3])!.posts.x).toContain('100% uptime over the last 30 days')
    expect(milestoneCopy(ALL[4])!.heading).toBe('99.995% uptime over 30 days 📈')
    expect(milestoneCopy(ALL[5])!.posts.x).toContain('back up in 14 minutes')
    // Without a length, the post says nothing about it rather than something wrong.
    expect(milestoneCopy(ms('first_incident_resolved'))!.posts.x).toBe('My site went down. @HawkEyeOnX caught it and alerted me.\n\nGlad I found out before my users did. 👀')
  })

  it('shows nothing for a kind this version doesn’t know', () => {
    expect(milestoneCopy(ms('days_1000'))).toBeNull()
  })

  it('formats lengths and figures without rounding up', () => {
    expect(outageLength(30)).toBe('under a minute')
    expect(outageLength(60)).toBe('1 minute')
    expect(outageLength(14 * 60 + 59)).toBe('14 minutes')
    expect(outageLength(2 * 3600)).toBe('2 hours')
    expect(outageLength(3600 + 5 * 60)).toBe('1 hour and 5 minutes')
    expect(uptimeFigure(100)).toBe('100%')
    expect(uptimeFigure(99.99)).toBe('99.99%')
    expect(uptimeFigure(99.995)).toBe('99.995%')
  })

  it('links to the home page with campaign tags, through each network’s compose screen', () => {
    const m = ALL[1]
    const links = shareLinks(m, milestoneCopy(m)!)
    const x = new URL(links.x)
    expect(x.origin + x.pathname).toBe('https://x.com/intent/post')
    expect(x.searchParams.get('text')).toBe(`${milestoneCopy(m)!.posts.x}\n\n🔗 ${shareURL('days_30', 'x')}`)
    expect(shareURL('days_30', 'x')).toBe('https://hawkeye.observer/?utm_source=x&utm_medium=social&utm_campaign=milestone_days_30')
    const tg = new URL(links.telegram)
    expect(tg.origin + tg.pathname).toBe('https://t.me/share/url')
    expect(tg.searchParams.get('url')).toBe(shareURL('days_30', 'telegram'))
    expect(tg.searchParams.get('text')).toBe(milestoneCopy(m)!.posts.telegram)
  })
})

describe('SharePrompt', () => {
  it('records that it was shown, and then what the person did', async () => {
    const calls = stubApi()
    render(<SharePrompt milestone={ALL[0]} />)
    expect(screen.getByRole('heading', { name: 'Your first monitor is live 🎉' })).toBeInTheDocument()
    await waitFor(() => expect(calls).toContainEqual({ method: 'POST', url: '/api/v1/milestones/ms-first_monitor/view', body: {} }))
    for (const name of ['Share on X', 'Share on Telegram']) {
      expect(screen.getByRole('link', { name })).toHaveAttribute('target', '_blank')
      expect(screen.getByRole('link', { name })).toHaveAttribute('rel', 'noopener noreferrer')
    }
    await userEvent.click(screen.getByRole('button', { name: 'Not now' }))
    expect(screen.queryByRole('heading', { name: /first monitor/ })).not.toBeInTheDocument()
    expect(calls).toContainEqual({ method: 'POST', url: '/api/v1/milestones/ms-first_monitor/view', body: { action: 'dismissed' } })
  })

  it('records a share by network', async () => {
    const calls = stubApi()
    render(<SharePrompt milestone={ALL[0]} />)
    const link = screen.getByRole('link', { name: 'Share on Telegram' })
    link.addEventListener('click', (e) => e.preventDefault()) // jsdom can't open the tab
    await userEvent.click(link)
    expect(calls).toContainEqual({ method: 'POST', url: '/api/v1/milestones/ms-first_monitor/view', body: { action: 'shared_telegram' } })
    expect(screen.queryByRole('heading', { name: /first monitor/ })).not.toBeInTheDocument()
  })
})

describe('MilestoneCard', () => {
  it('shows the milestone the server offers, and nothing when it offers none', async () => {
    stubApi()
    const { unmount } = render(<MilestoneCard />)
    expect(await screen.findByRole('heading', { name: '30 days of monitoring 📅' })).toBeInTheDocument()
    unmount()

    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({ milestone: null }), { status: 200, headers: { 'Content-Type': 'application/json' } }))))
    render(<MilestoneCard />)
    await waitFor(() => expect(fetch).toHaveBeenCalled())
    expect(screen.queryByRole('heading')).not.toBeInTheDocument()
  })
})
