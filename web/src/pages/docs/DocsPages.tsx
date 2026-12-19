import { ChevronDownIcon } from '@heroicons/react/24/outline'
import { useEffect, useState, type ReactNode } from 'react'
import { Link, NavLink, useLocation } from 'react-router'
import { STATUS_URL } from '../../brand'
import { CookieSettingsButton } from '../../components/CookieBanner'
import { SiteHeader } from '../../components/SiteHeader'
import { DOC_GROUPS, DOCS } from './docs'
import { DocsSearch } from './DocsSearch'

/** The menu: the search box, then the articles by group. On phones the articles are behind a button, so the page itself starts near the top. */
function DocsNav({ search }: { search: boolean }) {
  const [open, setOpen] = useState(false)
  return (
    <div className={search ? 'docs-nav' : 'docs-nav docs-nav-home'}>
      {search && <DocsSearch />}
      <button type="button" className="docs-browse disclosure" aria-expanded={open} aria-controls="docs-menu" onClick={() => setOpen(!open)}>
        Browse docs <ChevronDownIcon className="disclosure-chevron" aria-hidden="true" />
      </button>
      <nav id="docs-menu" aria-label="Documentation" className={open ? 'docs-menu open' : 'docs-menu'}>
        {DOC_GROUPS.map((group, i) => (
          <div key={group}>
            <p className="docs-menu-title" id={`docs-group-${i}`}>{group}</p>
            <ul className="d-menu" aria-labelledby={`docs-group-${i}`}>
              {DOCS.filter((d) => d.group === group).map((d) => (
                <li key={d.path}>
                  <NavLink to={d.path} className={({ isActive }) => (isActive ? 'd-menu-active' : undefined)} onClick={() => setOpen(false)}>
                    <d.icon />
                    {d.title}
                  </NavLink>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </nav>
    </div>
  )
}

/** `home`: the docs home page, which has the search box in the page instead of the menu. */
function DocsShell({ home = false, children }: { home?: boolean; children: ReactNode }) {
  return (
    <>
      <SiteHeader />
      <div className="legal docs">
        <div className="docs-layout">
          <DocsNav search={!home} />
          <main>{children}</main>
        </div>
        <p className="hint">
          <Link to="/">Home</Link> · <Link to="/tools">Free tools</Link> · <Link to="/contact">Contact us</Link> · <a href={STATUS_URL}>HawkEye status</a> ·{' '}
          <Link to="/privacy">Privacy policy</Link> ·{' '}
          <Link to="/terms">Terms of service</Link> · <CookieSettingsButton />
        </p>
      </div>
    </>
  )
}

export function DocsIndexPage() {
  return (
    <DocsShell home>
      <h1>HawkEye documentation</h1>
      <p className="tool-intro">How to monitor websites, APIs, scheduled jobs and DNS records with HawkEye, and how to get the right alerts to the right people.</p>
      <DocsSearch className="docs-search-large" />
      <ul className="tool-list">
        {DOCS.map((d) => (
          <li key={d.path} className="card">
            <h2><Link to={d.path}>{d.title}</Link></h2>
            <p>{d.summary}</p>
          </li>
        ))}
      </ul>
      <p>Can’t find an answer? <Link to="/contact">Ask us</Link>.</p>
    </DocsShell>
  )
}

export function DocPage({ path }: { path: string }) {
  const doc = DOCS.find((d) => d.path === path)!
  const { hash, key, state } = useLocation()
  const fromSearch = Boolean((state as { fromSearch?: boolean } | null)?.fromSearch)
  // A search result moves the keyboard and screen readers to the section as well as the view, even when it is the section already in the address.
  useEffect(() => {
    if (!fromSearch) return
    const heading = hash ? document.getElementById(hash.slice(1)) : document.querySelector<HTMLElement>('.docs h1')
    if (!heading) return
    heading.tabIndex = -1
    heading.focus({ preventScroll: true })
    if (hash) heading.scrollIntoView?.()
    else window.scrollTo(0, 0)
  }, [fromSearch, hash, key])
  return (
    <DocsShell>
      <article>
        <h1>{doc.title}</h1>
        <doc.body />
        <p className="hint">Questions or something missing? <Link to="/contact">Tell us</Link>.</p>
      </article>
    </DocsShell>
  )
}
