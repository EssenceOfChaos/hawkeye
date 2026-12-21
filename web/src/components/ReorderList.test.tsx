import { render, waitFor } from '@testing-library/react'
import { StrictMode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ReorderList } from './ReorderList'

const layouts = vi.hoisted(() => ({ calls: [] as string[], broken: false, still: false }))
vi.mock('../motion', () => ({ prefersReducedMotion: () => layouts.still }))
vi.mock('animejs/layout', () => ({
  // Notes what the list looked like at each call: the old order has to be recorded before React moves the lines, and animated after.
  createLayout: (list: HTMLElement) => {
    if (layouts.broken) throw new Error('no layout here')
    const note = (what: string) => () => void layouts.calls.push(`${what} ${list.textContent}`)
    note('create')()
    return { record: note('record'), animate: note('animate'), revert: note('revert') }
  },
}))

beforeEach(() => Object.assign(layouts, { calls: [], broken: false, still: false }))
afterEach(() => vi.clearAllMocks())

const list = (order: string[], extra = '') => (
  <ReorderList order={order} className="lines">
    {order.map((k) => <li key={k}>{k}{extra}</li>)}
  </ReorderList>
)
const settle = () => new Promise((r) => setTimeout(r, 20))

describe('ReorderList', () => {
  it('records the lines where they were and animates them to where they are now', async () => {
    const { rerender, container } = render(list(['a', 'b', 'c']))
    await waitFor(() => expect(layouts.calls).toEqual(['create abc']))
    rerender(list(['c', 'a', 'b']))
    expect(layouts.calls).toEqual(['create abc', 'record abc', 'animate cab'])
    expect(container.querySelector('ul.lines')).toHaveTextContent('cab')
  })

  it('does nothing when a line changes but the order doesn’t', async () => {
    const { rerender } = render(list(['a', 'b']))
    await waitFor(() => expect(layouts.calls).toHaveLength(1))
    rerender(list(['a', 'b'], '!'))
    expect(layouts.calls).toEqual(['create ab'])
  })

  it('puts the lines back when it unmounts, and sets up once under StrictMode', async () => {
    const { unmount } = render(<StrictMode>{list(['a', 'b'])}</StrictMode>)
    await waitFor(() => expect(layouts.calls).toHaveLength(1))
    await settle()
    unmount()
    expect(layouts.calls).toEqual(['create ab', 'revert ab'])
  })

  it('sets nothing up when it unmounts before the animation code arrives', async () => {
    render(list(['a', 'b'])).unmount()
    await settle()
    expect(layouts.calls).toEqual([])
  })

  it('just reorders for people who prefer reduced motion', async () => {
    layouts.still = true
    const { rerender, container } = render(list(['a', 'b']))
    await settle()
    rerender(list(['b', 'a']))
    expect(container).toHaveTextContent('ba')
    expect(layouts.calls).toEqual([])
  })

  it('just reorders when the animation can’t be set up', async () => {
    layouts.broken = true
    const { rerender, container } = render(list(['a', 'b']))
    await settle()
    rerender(list(['b', 'a']))
    expect(container).toHaveTextContent('ba')
  })
})
