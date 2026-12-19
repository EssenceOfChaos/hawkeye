import { MagnifyingGlassIcon } from '@heroicons/react/24/outline'
import { useCallback, useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { useDismiss } from '../../hooks'
import { FROM_SEARCH, markTerms, searchDocs } from './searchDocs'

function Marked({ text, terms }: { text: string; terms: string[] }) {
  return <>{markTerms(text, terms).map((p, i) => (p.match ? <mark key={i}>{p.text}</mark> : p.text))}</>
}

/** The docs' search box (searchDocs.ts finds the sections). "/" jumps to it from anywhere on the page; arrows, Enter and Escape work the list. */
export function DocsSearch({ className = '' }: { className?: string }) {
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const root = useRef<HTMLDivElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const navigate = useNavigate()
  const id = useId()
  const { results, terms } = useMemo(() => searchDocs(query), [query])
  const showing = open && terms.length > 0
  const listed = showing && results.length > 0
  useDismiss(root, showing, useCallback(() => setOpen(false), []))

  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      const at = e.target as HTMLElement
      if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey || at.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(at.tagName)) return
      e.preventDefault()
      input.current?.focus()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    if (listed) list.current?.children[active]?.scrollIntoView?.({ block: 'nearest' })
  }, [listed, active])

  function chosen() {
    setQuery('')
    setOpen(false)
  }

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (!showing) return setOpen(true)
      if (results.length) setActive((active + (e.key === 'ArrowDown' ? 1 : results.length - 1)) % results.length)
    } else if (e.key === 'Enter' && listed) {
      e.preventDefault()
      void navigate(results[active].to, { state: FROM_SEARCH })
      chosen()
    }
  }

  let found = ''
  if (showing) found = results.length ? `${results.length} result${results.length === 1 ? '' : 's'}` : 'Nothing found'
  return (
    <div className={`docs-search ${className}`.trim()} role="search" ref={root}
      onBlur={(e) => { if (e.relatedTarget && !root.current?.contains(e.relatedTarget)) setOpen(false) }}>
      <div className="docs-search-box">
        <MagnifyingGlassIcon aria-hidden="true" />
        <input ref={input} type="text" role="combobox" aria-label="Search the docs" aria-expanded={listed} aria-controls={`${id}-list`} aria-autocomplete="list"
          aria-activedescendant={listed ? `${id}-${active}` : undefined} placeholder="Search docs" autoComplete="off" autoCapitalize="none" spellCheck={false}
          enterKeyHint="search" maxLength={100} value={query} onFocus={() => setOpen(true)} onKeyDown={onKeyDown}
          onChange={(e) => {
            setQuery(e.target.value)
            setActive(0)
            setOpen(true)
          }} />
        {!query && <kbd aria-hidden="true">/</kbd>}
      </div>
      <p role="status" className="sr-only">{found}</p>
      {listed && (
        <div className="docs-results" role="listbox" id={`${id}-list`} aria-label="Search results" ref={list}>
          {results.map((r, i) => (
            <Link key={r.to} id={`${id}-${i}`} role="option" aria-selected={i === active} tabIndex={-1} to={r.to} state={FROM_SEARCH}
              onMouseMove={() => setActive(i)} onClick={(e) => { if (!e.metaKey && !e.ctrlKey && !e.shiftKey) chosen() }}>
              <span className="docs-result-title"><Marked text={r.heading ?? r.article} terms={terms} /></span>
              {r.heading && <span className="docs-result-article">{r.article}</span>}
              <span className="docs-result-text"><Marked text={r.snippet} terms={terms} /></span>
            </Link>
          ))}
        </div>
      )}
      {showing && !listed && (
        <p className="docs-results docs-no-results">Nothing found for “{query.trim()}”. <Link to="/contact">Ask us</Link> and we’ll help.</p>
      )}
    </div>
  )
}
