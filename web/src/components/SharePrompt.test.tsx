import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import { PageNotice, type NoticeState } from './PageNotice'
import { SharePrompt } from './SharePrompt'
import { sharePromptSeen, shareLinks, shareText, X_HANDLE } from '../share'

afterEach(() => localStorage.clear())

const arrive = (state: NoticeState) => render(
  <MemoryRouter initialEntries={[{ pathname: '/monitors', state }]}>
    <Routes><Route path="/monitors" element={<PageNotice />} /></Routes>
  </MemoryRouter>,
)

describe('SharePrompt', () => {
  it('tags HawkEye’s X account (the one the footer links to) on X, and names HawkEye on Telegram', () => {
    expect(X_HANDLE).toBe('HawkEyeOnX')
    expect(shareText('x')).toContain('with @HawkEyeOnX.')
    expect(shareText('telegram')).toContain('first monitor with HawkEye!')
    expect(shareText('telegram')).not.toContain('@')

    const x = new URL(shareLinks().x)
    expect(x.origin + x.pathname).toBe('https://x.com/intent/post')
    expect(x.searchParams.get('text')).toBe(`${shareText('x')}\n\n🔗 https://hawkeye.observer`)
    const tg = new URL(shareLinks().telegram)
    expect(tg.origin + tg.pathname).toBe('https://t.me/share/url')
    expect(tg.searchParams.get('url')).toBe('https://hawkeye.observer')
    expect(tg.searchParams.get('text')).toBe(shareText('telegram'))
  })

  it('opens each network in a new tab and counts as seen as soon as it appears', async () => {
    expect(sharePromptSeen()).toBe(false)
    render(<SharePrompt />)
    expect(sharePromptSeen()).toBe(true)
    for (const name of ['Share on X', 'Share on Telegram']) {
      const link = screen.getByRole('link', { name })
      expect(link).toHaveAttribute('target', '_blank')
      expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    }
    await userEvent.click(screen.getByRole('button', { name: 'Not now' }))
    expect(screen.queryByRole('heading', { name: /first monitor/ })).not.toBeInTheDocument()
  })

  it('comes with the notice for a first monitor, and only once per browser', () => {
    const first = arrive({ notice: { tone: 'success', text: 'Home has been added.' }, firstMonitor: true })
    expect(screen.getByRole('heading', { name: 'Your first monitor is live 🎉' })).toBeInTheDocument()
    first.unmount()
    arrive({ notice: { tone: 'success', text: 'Home has been added.' }, firstMonitor: true })
    expect(screen.queryByRole('heading', { name: /first monitor/ })).not.toBeInTheDocument()
  })

  it('stays away for other saves', () => {
    arrive({ notice: { tone: 'success', text: 'Home has been added.' } })
    expect(screen.queryByRole('heading', { name: /first monitor/ })).not.toBeInTheDocument()
  })
})
