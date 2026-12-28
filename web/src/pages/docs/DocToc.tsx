import { ChevronDownIcon } from '@heroicons/react/24/outline'
import { useEffect, useMemo, useState } from 'react'
import type { Doc } from './docs'
import { sectionsOf } from './searchDocs'

/** How far below the top of the window a heading counts as reached: a little more than where a link to it stops. */
const REACHED = 96

/** The section being read: the last one whose heading has passed the top. At the very end of the page, the one linked to if it shows, else the last. */
function current(ids: string[]): string | null {
  const top = (id: string) => document.getElementById(id)?.getBoundingClientRect().top ?? Infinity
  const page = document.documentElement
  if (window.scrollY > 0 && window.innerHeight + window.scrollY >= page.scrollHeight - 2) {
    const linked = window.location.hash.slice(1)
    return ids.includes(linked) && top(linked) >= 0 ? linked : ids[ids.length - 1]
  }
  return ids.findLast((id) => top(id) <= REACHED) ?? null
}

/** "On this page": an article's sections. It stays beside the text on a wide screen and is behind a button above it on others. */
export function DocToc({ doc }: { doc: Doc }) {
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState<string | null>(null)
  const sections = useMemo(() => sectionsOf(doc).slice(1).map((s) => ({ id: s.to.split('#')[1], text: s.heading!, level: s.level })), [doc])

  useEffect(() => {
    const ids = sections.map((s) => s.id)
    const update = () => setActive(current(ids))
    update()
    window.addEventListener('scroll', update, { passive: true })
    window.addEventListener('resize', update)
    window.addEventListener('hashchange', update) // at the end of the page, a link may have nothing left to scroll
    return () => {
      window.removeEventListener('scroll', update)
      window.removeEventListener('resize', update)
      window.removeEventListener('hashchange', update)
    }
  }, [sections])

  return (
    <nav className="docs-toc" aria-label="On this page">
      <button type="button" className="docs-browse disclosure" aria-expanded={open} aria-controls="docs-toc-list" onClick={() => setOpen(!open)}>
        On this page <ChevronDownIcon className="disclosure-chevron" aria-hidden="true" />
      </button>
      <p className="docs-toc-title" aria-hidden="true">On this page</p>
      <ul id="docs-toc-list" className={open ? 'open' : undefined}>
        {sections.map((s) => (
          <li key={s.id} className={s.level === 3 ? 'docs-toc-sub' : undefined}>
            <a href={`#${s.id}`} aria-current={active === s.id ? 'location' : undefined} onClick={() => setOpen(false)}>{s.text}</a>
          </li>
        ))}
      </ul>
    </nav>
  )
}
