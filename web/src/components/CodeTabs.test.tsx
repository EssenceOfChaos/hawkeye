import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { CodeTab, CodeTabs } from './CodeTabs'

const tabs = () => (
  <CodeTabs label="Signature check">
    <CodeTab label="Node.js"><pre>node code</pre></CodeTab>
    <CodeTab label="Python"><p>a note</p><pre>python code</pre></CodeTab>
    <CodeTab label="Go"><pre>go code</pre></CodeTab>
  </CodeTabs>
)
const shown = () => screen.getAllByRole('tabpanel').map((p) => p.textContent)

describe('CodeTabs', () => {
  it('shows the first language and keeps the others in the page, hidden', () => {
    const { container } = render(tabs())
    expect(screen.getByRole('tablist', { name: 'Signature check' })).toBeTruthy()
    expect(screen.getByRole('tab', { name: 'Node.js' }).getAttribute('aria-selected')).toBe('true')
    expect(shown()).toEqual(['node code'])
    // Prerendering and the docs search need every language in the HTML.
    expect(container.textContent).toContain('python code')
    expect(container.textContent).toContain('go code')
    const panel = screen.getByRole('tabpanel')
    expect(panel.getAttribute('aria-labelledby')).toBe(screen.getByRole('tab', { name: 'Node.js' }).id)
  })

  it('switches language on a click, with the panel’s note', async () => {
    render(tabs())
    await userEvent.click(screen.getByRole('tab', { name: 'Python' }))
    expect(shown()).toEqual(['a notepython code'])
    expect(screen.getByRole('tab', { name: 'Python' }).getAttribute('aria-selected')).toBe('true')
    expect(screen.getByRole('tab', { name: 'Node.js' }).getAttribute('aria-selected')).toBe('false')
  })

  it('is one stop for Tab, and moves with the arrow keys, Home and End', async () => {
    render(tabs())
    const tab = (name: string) => screen.getByRole('tab', { name })
    expect(screen.getAllByRole('tab').map((t) => t.tabIndex)).toEqual([0, -1, -1])
    await userEvent.tab()
    expect(document.activeElement).toBe(tab('Node.js'))
    await userEvent.keyboard('{ArrowRight}')
    expect(document.activeElement).toBe(tab('Python'))
    expect(shown()).toEqual(['a notepython code'])
    await userEvent.keyboard('{End}')
    expect(document.activeElement).toBe(tab('Go'))
    await userEvent.keyboard('{ArrowRight}')
    expect(document.activeElement).toBe(tab('Node.js'))
    await userEvent.keyboard('{ArrowLeft}')
    expect(shown()).toEqual(['go code'])
    await userEvent.keyboard('{Home}')
    expect(shown()).toEqual(['node code'])
    expect(screen.getAllByRole('tab').map((t) => t.tabIndex)).toEqual([0, -1, -1])
  })
})
