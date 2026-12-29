import { render, screen, within } from '@testing-library/react'
import { useState } from 'react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { StackedTable } from './StackedTable'

function People({ owner = true }: { owner?: boolean }) {
  const [rows, setRows] = useState(['Ada'])
  return (
    <>
      <button onClick={() => setRows(['Ada', 'Grace'])}>More</button>
      <StackedTable className="people">
        <thead><tr><th><input type="checkbox" aria-label="All" /></th><th>Name</th><th>Role</th>{owner && <th>Actions</th>}</tr></thead>
        <tbody>
          {rows.map((r) => <tr key={r}><td><input type="checkbox" aria-label={r} /></td><td>{r}</td><td>Member</td>{owner && <td><button>Remove</button></td>}</tr>)}
          <tr><td colSpan={4}><table><tbody><tr><td>Inner</td></tr></tbody></table></td></tr>
        </tbody>
      </StackedTable>
    </>
  )
}

describe('StackedTable', () => {
  it('gives each cell its column’s name, which a phone shows beside the value, also in rows added later', async () => {
    render(<People />)
    expect(screen.getAllByText('Member')[0]).toHaveAttribute('data-label', 'Role')
    await userEvent.click(screen.getByRole('button', { name: 'More' }))
    expect(screen.getAllByText('Member')[1]).toHaveAttribute('data-label', 'Role')
    // Nothing to show for a column without a name, or a cell that spans the row.
    expect(screen.getByRole('checkbox', { name: 'Ada' }).closest('td')).not.toHaveAttribute('data-label')
    expect(screen.getByText('Inner').closest('td[colspan]')).not.toHaveAttribute('data-label')
    expect(screen.getByText('Inner')).not.toHaveAttribute('data-label')
  })

  it('stays a table to screen readers: rows shown as blocks lose that role in some browsers, so it is written out', () => {
    const { container } = render(<People />)
    const table = container.querySelector('.people > table')!
    expect(table).toHaveAttribute('role', 'table')
    expect(table.querySelector('thead')).toHaveAttribute('role', 'rowgroup')
    expect(within(table as HTMLElement).getByText('Name')).toHaveAttribute('role', 'columnheader')
    expect(screen.getByText('Ada').closest('tr')).toHaveAttribute('role', 'row')
    expect(screen.getByText('Ada')).toHaveAttribute('role', 'cell')
  })
})
