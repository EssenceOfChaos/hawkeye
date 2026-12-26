import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { dollars, type ImportSavings } from '../../imports'
import { SavingsBanner } from './SavingsBanner'

const savings = (over: Partial<ImportSavings> = {}): ImportSavings => ({
  their_plan: 'Solo', their_monitor_limit: 50, their_monthly_cents: 2800, hawkeye_plan: 'pro', hawkeye_plan_name: 'Pro',
  hawkeye_monthly_cents: 1900, monitors: 9, prices_checked_on: '2026-11-29',
  title: 'It looks like you could save $9 a month by switching!',
  text: 'The listed price for UptimeRobot Solo with 50 monitors is $28 a month.',
  footnote: 'UptimeRobot’s monthly list price on Nov 29, 2026.', ...over,
})

describe('SavingsBanner', () => {
  it('writes dollars the way the server does', () => {
    expect([dollars(900), dollars(2000), dollars(950), dollars(0)]).toEqual(['$9', '$20', '$9.50', '$0'])
  })

  it('marks the savings figure in the headline, and gives screen readers the headline as written', () => {
    const { container } = render(<SavingsBanner savings={savings()} />)
    expect(container.querySelector('.import-savings-figure')?.textContent).toBe('$9')
    expect(screen.getByRole('heading', { name: 'It looks like you could save $9 a month by switching!' })).toBeInTheDocument()
  })

  it('has no figure to count when the import fits HawkEye Free', () => {
    const { container } = render(<SavingsBanner savings={savings({ hawkeye_plan: 'free', hawkeye_plan_name: 'Free', hawkeye_monthly_cents: 0,
      their_monthly_cents: 1300, title: 'It looks like HawkEye Free could cover your monitors!' })} />)
    expect(container.querySelector('.import-savings-figure')).toBeNull()
    expect(screen.getByRole('heading', { name: 'It looks like HawkEye Free could cover your monitors!' })).toBeInTheDocument()
  })
})
