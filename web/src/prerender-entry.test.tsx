// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { renderPublicPage } from './prerender-entry'

// The build writes this HTML into each public page (build/prerender-plugin.ts). It runs in Node, as the build does: no window, no fetch.

describe('renderPublicPage', () => {
  it('renders the home page’s real content: its heading, features, FAQ and links to the Privacy Policy and Terms', async () => {
    const html = await renderPublicPage('/')
    expect(html).toMatch(/<h1[\s>]/)
    expect(html).toContain('Cron job monitoring')
    expect(html).toContain('Website monitoring questions, answered')
    expect(html).toContain('href="/privacy"')
    expect(html).toContain('href="/terms"')
  })

  it('has the plans in the home page’s pricing section, not a loading skeleton, and the signed-out header', async () => {
    const html = await renderPublicPage('/')
    expect(html).not.toContain('Loading plans')
    expect(html).toContain('class="plans"')
    for (const plan of ['Free', 'Pro', 'Agency']) expect(html).toMatch(new RegExp(`<h3[^>]*>${plan}</h3>`))
    expect(html).toContain('href="/login"')
    expect(html).not.toContain('Open dashboard')
  })

  it('has the whole contact form, not a loading message', async () => {
    const html = await renderPublicPage('/contact')
    expect(html).not.toContain('Loading…')
    expect(html.match(/type="radio"/g)).toHaveLength(7)
    expect(html).toContain('Send message')
  })

  it('waits for a lazy page instead of writing its loading spinner', async () => {
    const html = await renderPublicPage('/about')
    expect(html).toMatch(/<h1[\s>]/)
    expect(html).not.toContain('page-loading')
  })

  it('renders a guide in full', async () => {
    const html = await renderPublicPage('/docs/cron-job-monitoring')
    expect(html.replace(/<[^>]+>/g, ' ').split(/\s+/).length).toBeGreaterThan(500)
  })
})
