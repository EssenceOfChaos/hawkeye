import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { PrivacyPage, TermsPage } from './LegalPages'

const PAGES = [
  { name: 'privacy', Page: PrivacyPage, title: 'HawkEye Privacy Policy', sections: 14 },
  { name: 'terms', Page: TermsPage, title: 'HawkEye Terms and Conditions', sections: 21 },
]

afterEach(() => vi.unstubAllGlobals())

function show(Page: () => React.ReactNode) {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401 }))))
  return render(<MemoryRouter><AuthProvider><Page /></AuthProvider></MemoryRouter>).container
}

describe.each(PAGES)('$name page', ({ Page, title, sections }) => {
  it('has one title with its dates under it, and the public header', () => {
    const page = show(Page)
    expect(screen.getAllByRole('heading', { level: 1 }).map((h) => h.textContent)).toEqual([title])
    expect(page.querySelector('.docs-article > header')).toHaveTextContent(/Effective date: \w+ \d+, 20\d\dLast updated: \w+ \d+, 20\d\d/)
    expect(page.querySelector('.site-header')).toBeInTheDocument()
  })

  it('lists every numbered section, in order, and each entry leads to it', () => {
    const page = show(Page)
    const links = within(screen.getByRole('navigation', { name: 'On this page' })).getAllByRole('link')
    const headings = [...page.querySelectorAll('.docs-body h2')]
    expect(links).toHaveLength(sections)
    expect(links.map((a) => a.textContent)).toEqual(headings.map((h) => h.textContent))
    expect(links.map((a) => a.getAttribute('href'))).toEqual(headings.map((h) => `#${h.id}`))
    headings.forEach((h, i) => expect(h.textContent).toMatch(new RegExp(`^${i + 1}\\. `)))
  })

  it('gives every heading its own address, without its number, so a link survives renumbering', () => {
    const ids = [...show(Page).querySelectorAll('.docs-body :is(h2, h3)')].map((h) => h.id)
    ids.forEach((id) => expect(id).toMatch(/^[a-z][a-z-]*$/))
    expect(new Set(ids).size).toBe(ids.length)
  })

  it('links each mention of another section to the section with that number', () => {
    const page = show(Page)
    // "2", "2B", "2.C", or a letter alone, which is a part of the section named just before it.
    let section = ''
    const links = [...page.querySelectorAll<HTMLAnchorElement>('.docs-body a[href^="#"]')]
    expect(links.length).toBeGreaterThan(0)
    for (const a of links) {
      const [, number, letter] = /^(?:Sections? )?(\d+)?\.?([A-H])?$/.exec(a.textContent!) ?? []
      section = number ?? section
      const target = page.querySelector(a.getAttribute('href')!)
      expect(target, a.textContent!).not.toBeNull()
      expect(target!.textContent).toMatch(new RegExp(`^${letter ?? number}\\. `))
      let h2: Element | null = target
      while (h2 && h2.tagName !== 'H2') h2 = h2.previousElementSibling
      if (number) expect(h2!.textContent).toMatch(new RegExp(`^${number}\\. `))
    }
    // None is left as plain text.
    page.querySelectorAll('.docs-body a[href^="#"]').forEach((a) => a.remove())
    expect(page.querySelector('.docs-body')!.textContent).not.toMatch(/Sections? (\d|[A-H]\b)/)
  })
})
