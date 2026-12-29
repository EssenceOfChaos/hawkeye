import { useLayoutEffect, useRef, type ReactNode } from 'react'

/**
 * A table that turns into a stack of cards on a phone, one per row, instead of scrolling sideways with half its columns out of sight. Write the rows as
 * for any table: each cell is given its column's name (`data-label`), which the card shows beside the value, and the first named column (`data-title`)
 * is the card's title. The styles are `.stacked-table` in index.css.
 */
export function StackedTable({ className, children }: { className?: string; children: ReactNode }) {
  const ref = useRef<HTMLTableElement>(null)

  // After every render, because rows and columns come and go. `rows` leaves out tables inside a cell.
  useLayoutEffect(() => {
    const table = ref.current
    if (!table) return
    const heads = [...(table.tHead?.rows[0]?.cells ?? [])]
    const names = heads.map((h) => (h.querySelector('input') ? '' : (h.textContent ?? '').trim()))
    const title = names.findIndex((n) => n !== '')
    // Rows shown as blocks lose their table roles in some browsers, so the roles are written out.
    table.setAttribute('role', 'table')
    for (const part of [table.tHead, ...table.tBodies]) part?.setAttribute('role', 'rowgroup')
    for (const row of table.rows) {
      row.setAttribute('role', 'row')
      const head = row.parentElement === table.tHead
      for (const [i, cell] of [...row.cells].entries()) {
        cell.setAttribute('role', head ? 'columnheader' : 'cell')
        if (head) continue
        const name = cell.colSpan > 1 ? '' : names[i]
        if (name) cell.dataset.label = name
        else delete cell.dataset.label
        cell.toggleAttribute('data-title', name !== '' && i === title)
      }
    }
  })

  return <div className={`table-wrap stacked-table${className ? ` ${className}` : ''}`}><table ref={ref}>{children}</table></div>
}
