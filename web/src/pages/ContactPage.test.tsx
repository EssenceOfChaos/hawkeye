import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { STATUS_URL } from '../brand'
import { ContactPage } from './ContactPage'

afterEach(() => vi.unstubAllGlobals())
beforeEach(() => {
  document.cookie = 'csrf_token=t; path=/'
})

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

function mount(opts: { user?: boolean; submit?: () => Promise<Response> } = {}) {
  const posts: any[] = []
  vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => {
    if (url.includes('/auth/me')) {
      return opts.user
        ? json(200, { user: { id: 'u', email: 'me@example.org', email_verified_at: '2026-01-01T00:00:00Z' }, organizations: [] })
        : json(401, { error: { code: 'UNAUTHENTICATED', message: 'x' } })
    }
    if (url.endsWith('/contact') && init?.method === 'POST') {
      posts.push(JSON.parse(init.body as string))
      return opts.submit ? opts.submit() : json(202, { reference: 'HK-ABC123' })
    }
    return json(404, {})
  }))
  render(
    <MemoryRouter>
      <AuthProvider>
        <ContactPage />
      </AuthProvider>
    </MemoryRouter>,
  )
  return posts
}

async function fillIn() {
  await userEvent.click(await screen.findByLabelText(/Billing or subscription/))
  await userEvent.type(screen.getByLabelText('Your name'), 'Ada')
  await userEvent.type(screen.getByLabelText('Email address'), 'ada@example.org')
  await userEvent.type(screen.getByLabelText('Subject'), 'Charged twice')
  await userEvent.type(screen.getByLabelText('Message'), 'I was charged twice this month.')
}

describe('ContactPage', () => {
  it('gives each topic card its own icon, hidden from screen readers', async () => {
    mount()
    await screen.findByLabelText(/Billing or subscription/)
    const icons = [...document.querySelectorAll('.topic svg')]
    expect(icons.map((i) => i.getAttribute('data-topic-icon'))).toEqual(['technical', 'billing', 'account', 'sales', 'bug', 'feature', 'other'])
    for (const i of icons) expect(i).toHaveAttribute('aria-hidden', 'true')
    expect(new Set(icons.map((i) => i.innerHTML)).size).toBe(7)
  })

  it('has the whole form on its first render, without waiting for the server, so the prerendered page and crawlers get it too', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {})))
    render(
      <MemoryRouter>
        <AuthProvider>
          <ContactPage />
        </AuthProvider>
      </MemoryRouter>,
    )
    expect(screen.getAllByRole('radio')).toHaveLength(7)
    expect(screen.getByLabelText(/Billing or subscription/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Send message' })).toBeInTheDocument()
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument()
  })

  it('offers the support topics and sends the chosen one', async () => {
    const posts = mount()
    await fillIn()
    await userEvent.click(screen.getByRole('button', { name: 'Send message' }))
    expect(await screen.findByText('HK-ABC123')).toBeInTheDocument()
    expect(posts[0]).toMatchObject({ category: 'billing', name: 'Ada', email: 'ada@example.org', subject: 'Charged twice', company: '' })
    expect(screen.getByText(/confirmation to/)).toHaveTextContent('ada@example.org')
    expect(screen.getByText(/Estimated response time/)).toHaveTextContent('Estimated response time: less than 24 hours')
  })

  it('shows field errors from the server next to the fields', async () => {
    mount({ submit: () => json(400, { error: { code: 'VALIDATION_ERROR', message: 'x', details: { fields: { email: 'Enter a valid email address so we can reply.' } } } }) })
    await fillIn()
    await userEvent.click(screen.getByRole('button', { name: 'Send message' }))
    expect(await screen.findByText('Enter a valid email address so we can reply.')).toBeInTheDocument()
    expect(screen.queryByText('HK-ABC123')).not.toBeInTheDocument()
  })

  it('tells the visitor when delivery fails instead of pretending it worked', async () => {
    mount({ submit: () => json(503, { error: { code: 'CONTACT_UNAVAILABLE', message: "We couldn't send your message just now. Please try again in a few minutes." } }) })
    await fillIn()
    await userEvent.click(screen.getByRole('button', { name: 'Send message' }))
    expect(await screen.findByRole('alert')).toHaveTextContent("couldn't send your message")
  })

  it('asks for the website only for topics where it helps', async () => {
    mount()
    await userEvent.click(await screen.findByLabelText(/Something isn't working/))
    expect(screen.getByLabelText(/Website concerned/)).toBeInTheDocument()
    await userEvent.click(screen.getByLabelText(/Suggest a feature/))
    expect(screen.queryByLabelText(/Website concerned/)).not.toBeInTheDocument()
  })

  it('prefills the address of a signed-in visitor', async () => {
    mount({ user: true })
    await screen.findByLabelText(/Billing or subscription/)
    expect(await screen.findByDisplayValue('me@example.org')).toBeInTheDocument()
  })

  it('hides the spam trap from people and assistive technology', async () => {
    mount()
    await screen.findByLabelText(/Billing or subscription/)
    const trap = document.querySelector('.hp')!
    expect(trap).toHaveAttribute('aria-hidden', 'true')
    expect(trap.querySelector('input')).toHaveAttribute('tabindex', '-1')
  })

  it('says when a reply comes and what happens next before anything is sent', async () => {
    mount()
    expect(screen.getByRole('heading', { level: 1, name: 'Contact HawkEye' })).toBeInTheDocument()
    const next = screen.getByRole('heading', { name: 'What happens next' }).closest('section')!
    expect(next).toHaveTextContent('less than 24 hours')
    expect(next).toHaveTextContent(/confirmation/)
    expect(within(next).getAllByRole('listitem')).toHaveLength(3)
  })

  it('points to the places that answer common questions at once', () => {
    mount()
    const quick = screen.getByRole('heading', { name: 'Find an answer now' }).closest('section')!
    expect(within(quick).getAllByRole('link').map((l) => l.getAttribute('href'))).toEqual(['/docs', STATUS_URL, '/pricing', '/account'])
  })

  it('says what to include for the chosen topic, tied to the message box', async () => {
    mount()
    const message = screen.getByLabelText('Message')
    await userEvent.click(screen.getByLabelText(/Report a bug/))
    expect(message).toHaveAccessibleDescription(/what you expected/)
    await userEvent.click(screen.getByLabelText(/Suggest a feature/))
    expect(message).toHaveAccessibleDescription(/what you’re trying to do/)
    expect(message).not.toHaveAccessibleDescription(/what you expected/)
  })

  it('moves to the first field that needs fixing, the topic included', async () => {
    let fields: Record<string, string> = { category: 'Choose what your message is about.', email: 'Enter a valid email address so we can reply.' }
    mount({ submit: () => json(400, { error: { code: 'VALIDATION_ERROR', message: 'x', details: { fields } } }) })
    await userEvent.click(screen.getByRole('button', { name: 'Send message' }))
    await waitFor(() => expect(screen.getAllByRole('radio')[0]).toHaveFocus())
    // Above the cards: below seven of them it would be off the screen on a phone.
    expect(screen.getByText('Choose what your message is about.').compareDocumentPosition(screen.getAllByRole('radio')[0]!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    fields = { email: 'Enter a valid email address so we can reply.' }
    await userEvent.click(screen.getByRole('button', { name: 'Send message' }))
    await waitFor(() => expect(screen.getByLabelText('Email address')).toHaveFocus())
  })

  it('moves to the thank-you message once sent, which replaces a much longer page', async () => {
    mount()
    await fillIn()
    await userEvent.click(screen.getByRole('button', { name: 'Send message' }))
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Thanks, your message is on its way' })).toHaveFocus())
    expect(screen.queryByRole('heading', { name: 'What happens next' })).not.toBeInTheDocument()
  })
})
