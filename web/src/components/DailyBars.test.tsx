import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { DailyBars } from './DailyBars'

const days = [
  { date: '2026-12-01', uptime_percent: null, status: 'none' as const },
  { date: '2026-12-02', uptime_percent: 100, status: 'ok' as const },
  { date: '2026-12-03', uptime_percent: 97.2, status: 'degraded' as const },
  { date: '2026-12-04', uptime_percent: 60, status: 'down' as const },
]

describe('DailyBars', () => {
  it('counts every day with downtime, not only the worst ones', () => {
    render(<DailyBars days={days} historyDays={90} />)
    expect(screen.getByRole('img')).toHaveAccessibleName('Daily uptime for the last 90 days: 3 days with data, 2 days below 100%')
  })

  it('writes each day’s date the way people read it, whatever their time zone', () => {
    const { container } = render(<DailyBars days={days} historyDays={90} />)
    expect([...container.querySelectorAll('[data-tip]')].map((e) => e.getAttribute('data-tip'))).toEqual([
      'Dec 1: no data', 'Dec 2: 100.000% uptime', 'Dec 3: 97.200% uptime', 'Dec 4: 60.000% uptime',
    ])
  })
})
