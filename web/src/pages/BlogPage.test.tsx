import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { PAGES } from '../seo'
import { BlogPage } from './BlogPage'

afterEach(() => vi.unstubAllGlobals())

function renderPage() {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401 }))))
  return render(
    <MemoryRouter initialEntries={['/blog']}>
      <AuthProvider>
        <BlogPage />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('BlogPage', () => {
  it('says the blog is coming soon, shows Scout, and leads somewhere useful meanwhile', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('The HawkEye blog is coming soon.')
    const main = within(screen.getByRole('main'))
    expect(main.getByRole('img', { name: /Scout/ })).toBeInTheDocument()
    expect(main.getByRole('link', { name: 'Read the docs' })).toHaveAttribute('href', '/docs')
    expect(main.getByRole('link', { name: 'Try the free tools' })).toHaveAttribute('href', '/tools')
  })

  it('is linked from the site footer', () => {
    renderPage()
    const company = within(screen.getByRole('contentinfo')).getByRole('navigation', { name: 'Company' })
    expect(within(company).getByRole('link', { name: 'Blog' })).toHaveAttribute('href', '/blog')
  })

  it('stays out of search engines while there is nothing to read', () => {
    expect(PAGES.find((p) => p.path === '/blog')?.index).toBe(false)
  })
})
