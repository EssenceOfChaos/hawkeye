import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import type { Monitor } from '../api'
import { PageCheckHint } from './PageCheckHint'

afterEach(() => localStorage.clear())

const monitor = (o: object) => ({ id: 'm1', type: 'http', method: 'GET', assertions: [], ...o }) as unknown as Monitor
const show = (o: object) => render(<MemoryRouter><PageCheckHint monitor={monitor(o)} /></MemoryRouter>)

describe('PageCheckHint', () => {
  it('suggests a page check to a website monitor that has none, linking to the form', () => {
    show({})
    expect(screen.getByRole('note')).toHaveTextContent('This only checks that the server answers.')
    expect(screen.getByRole('link', { name: 'Add a page check' })).toHaveAttribute('href', '/monitors/m1/edit#checks')
  })

  it.each([
    ['a page check', { assertions: [{ type: 'body_contains', value: 'Add to cart' }] }],
    ['a JSON check', { assertions: [{ type: 'json_path', path: 'status', operator: 'equals', value: 'ok' }] }],
    ['a HEAD request (no page to check)', { method: 'HEAD' }],
    ['a cron job', { type: 'heartbeat' }],
    ['a DNS monitor', { type: 'dns' }],
    ['a multi-step check', { type: 'workflow' }],
  ])('stays away from a monitor with %s', (_, o) => {
    show(o)
    expect(screen.queryByRole('note')).not.toBeInTheDocument()
  })

  it('stays dismissed for that monitor only', async () => {
    const { unmount } = show({})
    await userEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByRole('note')).not.toBeInTheDocument()
    unmount()
    show({})
    expect(screen.queryByRole('note')).not.toBeInTheDocument()
    render(<MemoryRouter><PageCheckHint monitor={monitor({ id: 'm2' })} /></MemoryRouter>)
    expect(screen.getByRole('note')).toBeInTheDocument()
  })
})
