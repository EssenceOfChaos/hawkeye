import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { renderPage as renderHead } from '../../../build/render'
import { AuthProvider } from '../../AuthProvider'
import { BLOG_POSTS, tagPath } from '../../blogPosts'
import { PAGES } from '../../seo'
import { sectionsOf } from '../docs/sections'
import { BlogPostPage } from './BlogPostPage'
import { POST_BODIES } from './posts'

afterEach(() => vi.unstubAllGlobals())

function show(path: string) {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401 }))))
  return render(<MemoryRouter initialEntries={[path]}><AuthProvider><BlogPostPage path={path} /></AuthProvider></MemoryRouter>)
}
const wordsIn = (path: string) => {
  const post = BLOG_POSTS.find((p) => p.path === path)!
  return sectionsOf({ ...post, body: POST_BODIES[path] }).flatMap((s) => [s.heading ?? '', s.text]).join(' ').split(/\s+/).length
}

describe.each(BLOG_POSTS.map((p) => [p.path, p] as const))('%s', (path, post) => {
  it('has its title as the only main heading, with its tags, date and reading time', () => {
    show(path)
    expect(screen.getAllByRole('heading', { level: 1 }).map((h) => h.textContent)).toEqual([post.title])
    const header = document.querySelector('.docs-article > header')!
    const tags = within(within(header as HTMLElement).getByRole('list', { name: 'Tags' })).getAllByRole('link')
    expect(tags.map((a) => [a.textContent, a.getAttribute('href')])).toEqual(post.tags.map((t) => [t, tagPath(t)]))
    expect(header).toHaveTextContent(`${post.minutes} min read`)
    expect(header.querySelector('time')).toHaveAttribute('datetime', post.published)
    expect(within(header as HTMLElement).getByRole('link', { name: 'Blog' })).toHaveAttribute('href', '/blog')
  })

  it('lists its sections, and every link within the page leads somewhere', () => {
    show(path)
    const toc = within(screen.getByRole('navigation', { name: 'On this page' })).getAllByRole('link', { hidden: true })
    expect(toc.length).toBeGreaterThan(3)
    for (const a of document.querySelectorAll('main a[href^="#"]')) expect(document.querySelector(a.getAttribute('href')!), a.textContent!).not.toBeNull()
  })

  it('links only to pages that exist on this site', () => {
    show(path)
    for (const a of document.querySelectorAll('.docs-body a[href^="/"]')) {
      const to = a.getAttribute('href')!.split(/[?#]/)[0]
      expect(PAGES.some((p) => p.path === to), to).toBe(true)
    }
    expect(document.querySelector('.docs-body a[href^="https://hawkeye.observer"]')).toBeNull()
  })

  it('offers the other posts and a way to start at the end', () => {
    show(path)
    const more = within(screen.getByRole('navigation', { name: 'More posts' }))
    const links = more.getAllByRole('link').map((a) => a.getAttribute('href'))
    expect(links).toHaveLength(2)
    expect(links).not.toContain(path)
    expect(screen.getByRole('link', { name: 'Create Your Free Account' })).toHaveAttribute('href', '/register')
  })

  it('ends with a prompt that fits its subject', () => {
    show(path)
    const site = !post.tags.includes('Cron jobs')
    const start = within(screen.getByRole('region', { name: site ? 'Know when your site breaks.' : 'Know when a job doesn’t run.' }))
    expect(start.getByRole('link', { name: site ? 'See plans and pricing' : 'See cron job monitoring' })).toHaveAttribute('href', site ? '/pricing' : '/cron-job-monitoring')
  })

  it('lets a long error code in its title wrap after each underscore', () => {
    show(path)
    expect(document.querySelectorAll('h1 wbr')).toHaveLength(post.title.split('_').length - 1)
  })

  it('states a reading time that matches its length (about 200 words a minute)', () => {
    expect(post.minutes).toBe(Math.max(1, Math.round(wordsIn(path) / 200)))
  })

  it('never carries a draft’s notes or names the outside service we use', () => {
    show(path)
    expect(document.body.textContent).not.toMatch(/not for publication|status: draft|healthchecks/i)
  })

  it('tells search engines and link previews it is an article, with its own image', () => {
    const page = PAGES.find((p) => p.path === path)!
    expect(page).toMatchObject({ index: true, title: post.searchTitle, description: post.description, image: post.image })
    expect(page.jsonLd).toMatchObject({ '@type': 'BlogPosting', headline: post.title, datePublished: post.published, dateModified: post.updated ?? post.published })
    const html = renderHead('<html><head><title>x</title><meta name="description" content="x" /></head><body><div id="root"></div></body></html>', page, '<h1>x</h1>')
    expect(html).toContain('<meta property="og:type" content="article" />')
    for (const t of post.tags) expect(html).toContain(`<meta property="article:tag" content="${t}" />`)
    expect(page.jsonLd!.keywords).toBe(post.tags.join(', '))
    expect(html).toContain(`<meta property="article:published_time" content="${post.published}" />`)
  })
})

it('the error 520 post links to the one on 521 and 522', () => {
  show('/blog/error-520')
  expect(within(document.querySelector<HTMLElement>('.docs-body')!).getByRole('link', { name: '522' })).toHaveAttribute('href', '/blog/error-522')
})

it('suggests the posts that share the most tags, not only the newest', () => {
  show('/blog/what-is-a-cron-expression')
  const more = within(screen.getByRole('navigation', { name: 'More posts' })).getAllByRole('link').map((a) => a.getAttribute('href'))
  expect(more).toEqual(['/blog/crontab-every-5-minutes', '/blog/cron-job-not-running'])
})

it('the MTTR post’s example adds up', () => {
  show('/blog/what-is-mttr')
  const down = [6, 9, 12, 93]
  const total = down.reduce((a, b) => a + b)
  const text = document.querySelector('.docs-body')!.textContent!
  for (const d of down) expect(text).toContain(`${d} minutes`)
  expect(text).toContain(`${total} minutes ÷ ${down.length} outages = an MTTR of ${total / down.length} minutes`)
  expect(text).toContain(`${((9 + 12) / 2).toString()} minutes, much closer`)
  expect(text).toContain(`${(30 * 1440 - total).toLocaleString('en-US')} of the month’s ${(30 * 1440).toLocaleString('en-US')} minutes`)
  expect(text).toContain(`${((30 * 1440 - total) / down.length).toLocaleString('en-US')} minutes`)
})
