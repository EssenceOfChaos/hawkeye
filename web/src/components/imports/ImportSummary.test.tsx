import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import type { ImportResult } from '../../imports'
import { ImportSummary } from './ImportSummary'

const result = (over: Partial<ImportResult> = {}): ImportResult => ({
  created: [
    { ref: 'ur:monitor:1', kind: 'monitor', name: 'Shop', id: 'm-1' },
    { ref: 'ur:integration:3005', kind: 'destination', name: 'Webhook alerts', id: 'd-1' },
  ],
  existing: [{ ref: 'ur:monitor:2', kind: 'monitor', name: 'Blog', id: 'm-2' }],
  skipped: [{ ref: 'ur:maintenance:7', kind: 'maintenance_window', name: 'Nightly', text: 'None of its monitors moved.' }],
  failed: [{ ref: 'ur:monitor:3', kind: 'monitor', name: 'Old API', reason: 'over_monitor_limit', text: 'Your plan’s monitor limit is reached.' }],
  to_do: ['Backups: point the job at https://hawkeye.observer/ping/abc'],
  ...over,
})

const renderSummary = (r: ImportResult) => render(<MemoryRouter><ImportSummary result={r} /></MemoryRouter>)

describe('ImportSummary', () => {
  it('lists the to-do lines first, then what was made', () => {
    renderSummary(result())
    expect(screen.getByRole('heading', { level: 2, name: /Imported 2 items/ })).toBeInTheDocument()
    const todo = screen.getByRole('heading', { name: 'What’s left for you to do' })
    const created = screen.getByRole('heading', { name: /Created/ })
    expect(todo.compareDocumentPosition(created) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(screen.getByText('Backups: point the job at https://hawkeye.observer/ping/abc')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Shop' })).toHaveAttribute('href', '/monitors/m-1')
    expect(screen.getByRole('link', { name: 'Go to your monitors' })).toHaveAttribute('href', '/monitors')
  })

  it('shows webhook secrets once with the warning', () => {
    renderSummary(result({ webhook_secrets: { 'ur:integration:3005': 'whsec_x' } }))
    expect(screen.getByRole('heading', { name: 'Webhook signing secrets' })).toBeInTheDocument()
    expect(screen.getByText('whsec_x')).toBeInTheDocument()
    expect(screen.getByText(/Shown only now, and never again: store each secret where its webhook receiver can read it\./)).toBeInTheDocument()
    expect(screen.getAllByText('Webhook alerts').length).toBeGreaterThan(1)
  })

  it('has no secrets section without secrets, and none for an empty to-do list', () => {
    renderSummary(result({ to_do: [] }))
    expect(screen.queryByRole('heading', { name: 'Webhook signing secrets' })).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'What’s left for you to do' })).not.toBeInTheDocument()
  })

  it('explains each failure and each item left out', () => {
    renderSummary(result())
    expect(screen.getByText('Your plan’s monitor limit is reached.')).toBeInTheDocument()
    expect(screen.getByText('None of its monitors moved.')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: /Already in HawkEye/ })).toBeInTheDocument()
  })
})
