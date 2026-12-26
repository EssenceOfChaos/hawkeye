import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { ImportItem, ImportPreview } from '../../imports'
import { ImportPreviewPanel } from './ImportPreviewPanel'

const item = (ref: string, name: string, outcome: ImportItem['outcome'], changes: string[] = []): ImportItem => ({
  ref, kind: 'monitor', name, outcome, changes: changes.map((text) => ({ text })), paused: false,
})

const preview: ImportPreview = {
  source: 'uptimerobot',
  items: [
    item('ur:monitor:1', 'Shop', 'as_is'),
    item('ur:monitor:2', 'Blog', 'as_is'),
    item('ur:monitor:3', 'API', 'changed', ['Waits 15 seconds for an answer, HawkEye’s longest for this interval.']),
    item('ur:monitor:4', 'Fast check', 'ask'),
    item('ur:monitor:5', 'Game server', 'cant_move', ['HawkEye can’t check UDP ports.']),
  ],
  questions: [{
    id: 'q1', reason: 'interval_too_short', about: ['ur:monitor:4'], text: '1 monitor checks every 30 seconds. Your plan checks at most every 60 seconds.',
    options: [{ value: 'plan_fastest', label: 'Check them every 60 seconds', recommended: true }, { value: 'skip', label: 'Leave them out', recommended: false }],
  }],
  notes: [{ text: 'HawkEye always checks SSL certificates.' }],
}

function renderPanel(p: ImportPreview = preview, leave: string[] = []) {
  const onAnswer = vi.fn()
  const onLeave = vi.fn()
  render(<ImportPreviewPanel preview={p} answers={{ q1: 'plan_fastest' }} onAnswer={onAnswer} leave={leave} onLeave={onLeave} />)
  return { onAnswer, onLeave }
}

describe('ImportPreviewPanel', () => {
  it('shows the price comparison as a headline, the explainer and the footnote, and nothing about price otherwise', () => {
    const title = 'It looks like you could save $9 a month by switching!'
    const text = 'The listed price for UptimeRobot Solo with 50 monitors is $28 a month. Your 34 monitors fit HawkEye Pro at $19 a month for an estimated savings of $9 a month.'
    const footnote = 'UptimeRobot’s monthly list price on Nov 29, 2026. If you pay yearly or are on an older plan, you may pay less.'
    const { unmount } = render(
      <ImportPreviewPanel preview={{ ...preview, savings: {
        their_plan: 'Solo', their_monitor_limit: 50, their_monthly_cents: 2800, hawkeye_plan: 'pro', hawkeye_plan_name: 'Pro',
        hawkeye_monthly_cents: 1900, monitors: 34, prices_checked_on: '2026-11-29', title, text, footnote,
      } }} answers={{}} onAnswer={vi.fn()} leave={[]} onLeave={vi.fn()} />,
    )
    expect(screen.getByRole('region', { name: title })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: title })).toBeInTheDocument()
    expect(screen.getByText(text)).toBeInTheDocument()
    expect(screen.getByText(footnote)).toBeInTheDocument()
    unmount()
    renderPanel()
    expect(screen.queryByText(/list price/)).not.toBeInTheDocument()
  })

  it('shows the counts, the notes and each question with its options', () => {
    renderPanel()
    expect(screen.getByText('2 move as is, 2 move with a change, 1 can’t move')).toBeInTheDocument()
    expect(screen.getByText('HawkEye always checks SSL certificates.')).toBeInTheDocument()
    const question = screen.getByRole('group', { name: /checks every 30 seconds/ })
    expect(within(question).getByText('Fast check')).toBeInTheDocument()
    expect(within(question).getByRole('radio', { name: 'Check them every 60 seconds (recommended)' })).toBeChecked()
    expect(within(question).getByRole('radio', { name: 'Leave them out' })).not.toBeChecked()
    expect(screen.getByText('Waits 15 seconds for an answer, HawkEye’s longest for this interval.')).toBeInTheDocument()
  })

  it('answers and unticks through its callbacks', async () => {
    const { onAnswer, onLeave } = renderPanel()
    await userEvent.click(screen.getByRole('radio', { name: 'Leave them out' }))
    expect(onAnswer).toHaveBeenCalledWith('q1', 'skip')
    await userEvent.click(screen.getByRole('checkbox', { name: 'Blog' }))
    expect(onLeave).toHaveBeenCalledWith(['ur:monitor:2'])
  })

  it('ticks an item again by taking it off the list left out', async () => {
    const { onLeave } = renderPanel(preview, ['ur:monitor:2', 'ur:monitor:3'])
    const blog = screen.getByRole('checkbox', { name: 'Blog' })
    expect(blog).not.toBeChecked()
    await userEvent.click(blog)
    expect(onLeave).toHaveBeenCalledWith(['ur:monitor:3'])
  })

  it('says why an item can’t move, with nothing to tick', () => {
    renderPanel()
    expect(screen.getByText('HawkEye can’t check UDP ports.')).toBeInTheDocument()
    expect(screen.queryByRole('checkbox', { name: 'Game server' })).not.toBeInTheDocument()
  })

  it('names at most 10 items under a question, folding the rest', () => {
    const many = Array.from({ length: 30 }, (_, i) => item(`ur:monitor:${i}`, `Host ${i}`, 'ask'))
    renderPanel({ ...preview, items: many, questions: [{ ...preview.questions[0], about: many.map((i) => i.ref) }] })
    const group = screen.getByRole('group', { name: /checks every 30 seconds/ })
    expect(within(group).getByText(/Host 0, .*Host 9 and 20 more/)).toBeInTheDocument()
    expect(within(group).queryByText(/Host 10,/)).not.toBeVisible()
  })

  it('folds a long section and still counts it', () => {
    const many = { ...preview, questions: [], items: Array.from({ length: 60 }, (_, i) => item(`ur:monitor:${i}`, `Site ${i}`, 'as_is')) }
    renderPanel(many)
    expect(screen.getByText('60 move as is, 0 move with a change, 0 can’t move')).toBeInTheDocument()
    const fold = screen.getByText('Show all 60').closest('details')
    expect(fold).not.toBeNull()
    expect(fold).not.toHaveAttribute('open')
  })
})
