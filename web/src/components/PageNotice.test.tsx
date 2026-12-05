import { act, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { NOTICE_MS, PageNotice, type NoticeState } from './PageNotice'

afterEach(() => vi.useRealTimers())

function StateProbe() {
  return <p data-testid="state">{JSON.stringify(useLocation().state)}</p>
}

const show = (state: NoticeState) => render(
  <MemoryRouter initialEntries={[{ pathname: '/monitors', state }]}>
    <Routes><Route path="/monitors" element={<><PageNotice /><StateProbe /></>} /></Routes>
  </MemoryRouter>,
)

describe('PageNotice', () => {
  it('shows the notice it was sent for a few seconds, then hides it', () => {
    vi.useFakeTimers()
    show({ notice: { tone: 'success', text: 'Shop has been updated successfully.' } })
    expect(screen.getByRole('status')).toHaveTextContent('Shop has been updated successfully.')
    expect(screen.getByRole('status')).toHaveClass('d-alert-success')
    act(() => vi.advanceTimersByTime(NOTICE_MS - 100))
    expect(screen.getByRole('status')).toBeInTheDocument()
    act(() => vi.advanceTimersByTime(200))
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
  })

  it('clears the notice from the page’s history at once, so reloading or coming back doesn’t repeat it', () => {
    show({ notice: { tone: 'warning', text: 'Shop has been updated, but it’s paused.' } })
    expect(screen.getByRole('status')).toHaveClass('d-alert-warning')
    expect(screen.getByTestId('state')).toHaveTextContent('null')
  })

  it('shows nothing without a notice', () => {
    show(null)
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
  })
})
