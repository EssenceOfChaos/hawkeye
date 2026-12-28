import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '../AuthProvider'
import { ToolsIndexPage } from '../pages/tools/ToolsIndexPage'
import { ToolShell } from './ToolShell'

afterEach(() => vi.unstubAllGlobals())

function show(ui: React.ReactNode) {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: 'UNAUTHENTICATED', message: 'x' } }), { status: 401, headers: { 'Content-Type': 'application/json' } }))))
  return render(<MemoryRouter><AuthProvider>{ui}</AuthProvider></MemoryRouter>)
}
const cta = { heading: 'Keep watching', text: 'x' }

describe('ToolShell', () => {
  it('has the site’s own header, and a way back to the other tools', () => {
    show(<ToolShell tool="t" title="A tool" intro="Does a thing." cta={cta}>help</ToolShell>)
    expect(within(screen.getByRole('banner')).getByRole('link', { name: 'Pricing' })).toBeInTheDocument()
    expect(within(screen.getByRole('main')).getByRole('link', { name: 'All free tools' })).toHaveAttribute('href', '/tools')
  })

  it('puts Scout on the sign-up card as decoration, and nowhere else', () => {
    const { container } = show(<ToolShell tool="t" title="A tool" intro="Does a thing." cta={cta}>help</ToolShell>)
    expect(container.querySelectorAll('.scout')).toHaveLength(1)
    expect(within(screen.getByRole('region', { name: 'Keep watching' })).queryByRole('img')).not.toBeInTheDocument()
    expect(container.querySelector('.tool-cta .scout img')).toHaveAttribute('alt', '')
  })

  it('is matched by the tools index', () => {
    const { container } = show(<ToolsIndexPage />)
    expect(within(screen.getByRole('banner')).getByRole('link', { name: 'Pricing' })).toBeInTheDocument()
    expect(container.querySelector('.tool-cta .scout')).not.toBeNull()
  })
})
