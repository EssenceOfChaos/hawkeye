import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { BLOG_POSTS } from '../blogPosts'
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
  it('says what the blog is about, shows Scout, and leads to the posts', () => {
    renderPage()
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('The HawkEye blog: what breaks quietly, and how to catch it.')
    const main = within(screen.getByRole('main'))
    expect(main.getByRole('img', { name: /Scout/ })).toBeInTheDocument()
    expect(main.getByRole('link', { name: 'See the posts' })).toHaveAttribute('href', '#posts-h')
    expect(document.getElementById('posts-h')).not.toBeNull()
    expect(document.body.textContent).not.toMatch(/coming soon/i)
  })

  it('lists every post with its topic, summary, date and reading time', () => {
    renderPage()
    const cards = within(screen.getByRole('list', { name: 'Posts' })).getAllByRole('listitem')
    expect(cards).toHaveLength(BLOG_POSTS.length)
    BLOG_POSTS.forEach((p, i) => {
      expect(within(cards[i]).getByRole('link', { name: p.title })).toHaveAttribute('href', p.path)
      expect(cards[i]).toHaveTextContent(p.topic)
      expect(cards[i]).toHaveTextContent(p.summary)
      expect(cards[i]).toHaveTextContent(`${p.minutes} min read`)
      expect(cards[i].querySelector('time')).toHaveAttribute('datetime', p.published)
    })
  })

  it('is linked from the header and the footer', () => {
    renderPage()
    expect(within(screen.getByRole('banner')).getByRole('link', { name: 'Blog' })).toHaveAttribute('href', '/blog')
    const company = within(screen.getByRole('contentinfo')).getByRole('navigation', { name: 'Company' })
    expect(within(company).getByRole('link', { name: 'Blog' })).toHaveAttribute('href', '/blog')
  })

  it('is open to search engines, with its posts listed in its structured data', () => {
    const page = PAGES.find((p) => p.path === '/blog')!
    expect(page.index).toBe(true)
    expect(page.image).toBe('/share/blog.jpg')
    expect((page.jsonLd!.blogPost as { url: string }[]).map((p) => p.url)).toEqual(BLOG_POSTS.map((p) => `https://hawkeye.observer${p.path}`))
  })
})
