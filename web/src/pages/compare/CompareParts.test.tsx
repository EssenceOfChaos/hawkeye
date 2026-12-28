import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { marks } from './compare'
import { ComparePrices, CompareTable, CompareVerdict } from './CompareParts'

describe('marks', () => {
  it('marks what is included, what costs more and what isn’t there', () => {
    expect(marks(['Included', 'Paid plans'])).toEqual(['yes', 'extra'])
    expect(marks(['Included', 'From Team ($39)'])).toEqual(['yes', 'extra'])
    expect(marks(['Every plan', 'Not listed (text match)'])).toEqual(['yes', 'no'])
    expect(marks(['Coming soon', '$1 per 1,000 checks'])).toEqual(['no', 'extra'])
  })

  it('counts an amount as included when the row is about having the feature', () => {
    expect(marks(['25 a month', 'Not listed'])).toEqual(['yes', 'no'])
    expect(marks(['Not offered', '75 a month'])).toEqual(['no', 'yes'])
  })

  it('is fair to the other side: credits a plan includes aren’t an extra cost, and a paid plan’s name means paid', () => {
    expect(marks(['Not offered', 'With credits'])).toEqual(['no', 'yes'])
    expect(marks(['Not offered', '75 a month on Superior'])).toEqual(['no', 'extra'])
  })

  it('leaves prices, sizes and other plain facts unmarked: neither side “has” them', () => {
    expect(marks(['$19', '$28'])).toEqual([undefined, undefined])
    expect(marks(['Flat price per plan', '$2 per monitor, $5 per user', 'Per module, plus API check runs past the allowance'])).toEqual([undefined, undefined, undefined])
    expect(marks(['Not counted', '25,000 API runs'])).toEqual([undefined, undefined])
  })
})

describe('CompareTable', () => {
  it('groups its rows under headings and keeps each cell’s words, so the marks only repeat them', () => {
    const { container } = render(
      <CompareTable caption="Two plans" head={['Ours', 'Theirs']} groups={[{ title: 'What it checks', rows: [{ feature: 'DNS', hawkeye: 'Included', them: 'Not listed' }] }]} />,
    )
    expect(screen.getByRole('rowheader', { name: 'DNS' })).toBeInTheDocument()
    expect(screen.getByText('What it checks').closest('th')).toHaveAttribute('scope', 'rowgroup')
    expect(screen.getByRole('row', { name: 'DNS Included Not listed' })).toBeInTheDocument()
    expect(container.querySelectorAll('svg:not([aria-hidden="true"])')).toHaveLength(0)
    expect(container.querySelector('.cmp-yes')).toHaveTextContent('Included')
    expect(container.querySelector('.cmp-no')).toHaveTextContent('Not listed')
  })
})

describe('ComparePrices', () => {
  it('draws the two prices to the same scale', () => {
    const { container } = render(<ComparePrices them={{ name: 'Theirs', amount: 38, text: 'x' }} us={{ name: 'Ours', amount: 19, text: 'y' }} />)
    const bars = [...container.querySelectorAll<HTMLElement>('.compare-bar > span')].map((b) => b.style.width)
    expect(bars).toEqual(['100%', '50%'])
    expect(screen.getByText((_, el) => el?.className === 'compare-price' && el.textContent === '$38 a month')).toBeInTheDocument()
  })
})

describe('CompareVerdict', () => {
  it('says who each one is for, then links to the sections', () => {
    render(<MemoryRouter><CompareVerdict them="Acme" ours={['One price']} theirs={['Phone calls']} jump={[['pricing-h', 'Price']]} /></MemoryRouter>)
    expect(screen.getByRole('heading', { level: 2, name: 'HawkEye or Acme: which one fits you?' })).toBeInTheDocument()
    expect(within(screen.getByRole('heading', { name: 'Choose HawkEye for' }).parentElement!).getByText('One price')).toBeInTheDocument()
    expect(within(screen.getByRole('heading', { name: 'Choose Acme for' }).parentElement!).getByText('Phone calls')).toBeInTheDocument()
    expect(within(screen.getByRole('navigation', { name: 'On this page' })).getByRole('link', { name: 'Price' })).toHaveAttribute('href', '#pricing-h')
  })
})
