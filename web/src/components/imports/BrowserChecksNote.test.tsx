import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../../AuthProvider'
import { useAuth } from '../../auth'
import type { ImportItem, ImportPreview } from '../../imports'
import { ImportPreviewPanel } from './ImportPreviewPanel'

afterEach(() => vi.unstubAllGlobals())

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

/** The import page only renders once the person is known. */
function Panel({ preview }: { preview: ImportPreview }) {
  const { user } = useAuth()
  return user && <ImportPreviewPanel preview={preview} answers={{}} onAnswer={() => {}} leave={[]} onLeave={() => {}} />
}

async function show(reasons: string[]) {
  document.cookie = 'csrf_token=t; path=/'
  const posts: { url: string; body: unknown }[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (url.includes('/auth/me')) return json(200, { user: { id: 'u', email: 'me@example.com', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [] })
    posts.push({ url, body: JSON.parse(init?.body as string) })
    return json(202, { status: 'added' })
  }))
  const items = reasons.map((reason, i): ImportItem => ({ ref: `x:${i}`, kind: 'monitor', name: `n${i}`, outcome: 'cant_move', changes: [{ reason, text: 't' }], paused: false }))
  const preview: ImportPreview = { source: 'checkly', items, questions: [], notes: [] }
  render(<AuthProvider><Panel preview={preview} /></AuthProvider>)
  await screen.findByText(/can’t move/, { selector: 'strong' })
  return posts
}

describe('BrowserChecksNote', () => {
  it('counts the browser checks and joins their waitlist in one click', async () => {
    const posts = await show(['monitor_type_browser', 'monitor_type_browser', 'monitor_type_browser', 'monitor_type_multistep'])
    expect(screen.getByText('3 browser checks can’t move yet.')).toBeInTheDocument()
    expect(screen.getByText(/HawkEye doesn’t have browser checks today\. Keep these in Checkly for now\./)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Tell me when they launch' }))
    expect(await screen.findByText(/You’re on the list\./)).toBeInTheDocument()
    expect(posts.at(-1)).toMatchObject({ body: { feature: 'browser_checks' } })
  })

  it('says one browser check in the singular', async () => {
    await show(['monitor_type_browser'])
    expect(screen.getByText('1 browser check can’t move yet.')).toBeInTheDocument()
    expect(screen.getByText(/Keep it in Checkly for now\./)).toBeInTheDocument()
  })

  it('is not shown without browser checks', async () => {
    await show(['ping', 'monitor_type_multistep'])
    expect(screen.queryByText(/browser check/)).not.toBeInTheDocument()
  })
})
