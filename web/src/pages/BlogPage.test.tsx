import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { BLOG_POSTS, POST_TAGS, tagPath } from '../blogPosts'
import { PAGES } from '../seo'
import { BlogPage } from './BlogPage'

afterEach(() => vi.unstubAllGlobals())

function renderPage(at = '/blog') {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401 }))))
  return render(
    <MemoryRouter initialEntries={[at]}>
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

  it('lists every post with its tags, summary, date and reading time', () => {
    renderPage()
    const cards = [...screen.getByRole('list', { name: 'Posts' }).children] as HTMLElement[]
    expect(cards).toHaveLength(BLOG_POSTS.length)
    BLOG_POSTS.forEach((p, i) => {
      expect(within(cards[i]).getByRole('link', { name: p.title })).toHaveAttribute('href', p.path)
      for (const t of p.tags) expect(within(cards[i]).getByRole('link', { name: t })).toHaveAttribute('href', tagPath(t))
      expect(cards[i]).toHaveTextContent(p.summary)
      expect(cards[i]).toHaveTextContent(`${p.minutes} min read`)
      expect(cards[i].querySelector('time')).toHaveAttribute('datetime', p.published)
    })
  })

  const listed = () => within(screen.getByRole('list', { name: 'Posts' })).getAllByRole('heading', { level: 3 }).map((h) => h.textContent)
  const tagged = (tag: string) => BLOG_POSTS.filter((p) => (p.tags as readonly string[]).includes(tag)).map((p) => p.title)
  const filter = () => within(screen.getByRole('navigation', { name: 'Posts by tag' }))

  it('offers every tag with its number of posts, and shows only the posts that have the chosen one', async () => {
    renderPage()
    expect(filter().getAllByRole('link').map((a) => a.textContent)).toEqual([`All ${BLOG_POSTS.length}`, ...POST_TAGS.map((t) => `${t} ${tagged(t).length}`)])
    expect(filter().getByRole('link', { name: /^All/ })).toHaveAttribute('aria-current', 'true')
    await userEvent.click(filter().getByRole('link', { name: /^Cloudflare/ }))
    expect(listed()).toEqual(tagged('Cloudflare'))
    expect(filter().getByRole('link', { name: /^Cloudflare/ })).toHaveAttribute('aria-current', 'true')
    expect(filter().getByRole('link', { name: /^All/ })).not.toHaveAttribute('aria-current')
    expect(screen.getByRole('status')).toHaveTextContent(`${tagged('Cloudflare').length} posts tagged Cloudflare`)
    await userEvent.click(filter().getByRole('link', { name: /^All/ }))
    expect(listed()).toHaveLength(BLOG_POSTS.length)
  })

  it('opens on a tag from a link, and shows every post for a tag that doesn’t exist', () => {
    const { unmount } = renderPage(tagPath('Uptime and incidents'))
    expect(listed()).toEqual(tagged('Uptime and incidents'))
    unmount()
    renderPage('/blog?tag=nonsense')
    expect(listed()).toHaveLength(BLOG_POSTS.length)
  })

  it('has no tag without a post, and no post without a tag', () => {
    for (const t of POST_TAGS) expect(tagged(t), t).not.toHaveLength(0)
    for (const p of BLOG_POSTS) expect(p.tags.length, p.path).toBeGreaterThan(0)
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

describe('the scene coming into focus', () => {
  const show = (reduced: boolean, loaded = false) => {
    vi.stubGlobal('matchMedia', () => ({ matches: reduced, addEventListener() {}, removeEventListener() {} }))
    vi.spyOn(HTMLImageElement.prototype, 'complete', 'get').mockReturnValue(loaded)
    renderPage()
    return screen.getByRole('img', { name: /Scout, the HawkEye mascot/ })
  }
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

  it('waits for the picture to load, then plays', () => {
    const scene = show(false)
    expect(scene).toHaveClass('focus-wait')
    fireEvent.load(scene)
    expect(scene).not.toHaveClass('focus-wait')
    expect(scene).toHaveClass('focus-in')
  })

  it('plays at once when the picture is already loaded', () => {
    expect(show(false, true)).toHaveClass('focus-in')
  })

  it('never leaves the picture’s description hidden when it can’t load', () => {
    const scene = show(false)
    fireEvent.error(scene)
    expect(scene).not.toHaveClass('focus-wait')
  })

  it('shows the picture plainly with reduced motion', () => {
    expect(show(true).className).toBe('blog-scene')
  })
})
