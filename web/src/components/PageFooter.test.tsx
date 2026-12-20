import { cleanup, render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { STATUS_URL } from '../brand'
import { ContactPage } from '../pages/ContactPage'
import { DocPage, DocsIndexPage } from '../pages/docs/DocsPages'
import { PrivacyPage, TermsPage } from '../pages/LegalPages'
import { ToolsIndexPage } from '../pages/tools/ToolsIndexPage'
import { ToolShell } from './ToolShell'

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('{}', { status: 401, headers: { 'Content-Type': 'application/json' } }))))
})
afterEach(() => vi.unstubAllGlobals())

const PAGES: [string, () => React.ReactNode][] = [
  ['contact', () => <ContactPage />],
  ['free tools', () => <ToolsIndexPage />],
  ['a tool', () => <ToolShell tool="t" title="A tool" intro="What it does" cta={{ heading: 'More', text: 'Sign up' }}>Tool</ToolShell>],
  ['privacy', () => <PrivacyPage />],
  ['terms', () => <TermsPage />],
  ['docs home', () => <DocsIndexPage />],
  ['a docs article', () => <DocPage path="/docs/alerts" />],
]

describe('the footer of the smaller public pages', () => {
  it.each(PAGES)('is one footer after the page, not part of its content: %s', (_, page) => {
    const { container } = render(<MemoryRouter><AuthProvider>{page()}</AuthProvider></MemoryRouter>)
    const footer = screen.getByRole('contentinfo')
    expect(footer.parentElement).toBe(container) // straight in the page's column, where the content above it takes up the spare height
    expect(container.lastElementChild).toBe(footer)
    const links = within(footer).getAllByRole('link').map((l) => [l.textContent, l.getAttribute('href')])
    expect(links).toEqual([['Home', '/'], ['Docs', '/docs'], ['Free tools', '/tools'], ['Contact', '/contact'], ['Status', STATUS_URL], ['Privacy', '/privacy'], ['Terms', '/terms']])
    expect(screen.getAllByRole('button', { name: 'Cookie settings' })).toEqual([within(footer).getByRole('button', { name: 'Cookie settings' })])
    cleanup()
  })
})

describe('the privacy policy on a phone', () => {
  it('scrolls its wide cookie table inside its own box, not the whole page', () => {
    render(<MemoryRouter><AuthProvider><PrivacyPage /></AuthProvider></MemoryRouter>)
    for (const table of screen.getAllByRole('table')) expect(table.parentElement).toHaveClass('table-wrap')
  })
})
