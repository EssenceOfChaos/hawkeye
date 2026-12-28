import { ChevronDownIcon } from '@heroicons/react/24/outline'
import { useEffect, useState, type ReactNode } from 'react'
import { Link, NavLink, useLocation } from 'react-router'
import { PageFooter } from '../../components/PageFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { DOC_GROUPS, DOCS, type Doc, type DocGroup } from './docs'
import { DocToc } from './DocToc'
import { DocsSearch } from './DocsSearch'

/** The menu: the search box, then the articles by group. On phones the articles are behind a button, so the page itself starts near the top. */
function DocsNav() {
  const [open, setOpen] = useState(false)
  return (
    <div className="docs-nav">
      <DocsSearch />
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

/** Straight to the sections people come for, under the search box. DocsPages.test.tsx checks that each exists. */
const JUMP_TO = [
  { to: '/docs/alerts#channels', text: 'Slack, Teams and other channels' },
  { to: '/docs/getting-started#certificates', text: 'SSL certificates' },
  { to: '/docs/cron-job-monitoring#schedules', text: 'Cron schedules' },
  { to: '/docs/alerts#timing', text: 'Quiet hours' },
  { to: '/docs/alerts#maintenance', text: 'Maintenance windows' },
  { to: '/docs/deploys#github', text: 'GitHub Actions' },
  { to: '/docs/webhooks#verify', text: 'Webhook signatures' },
]

/** The numbered headings of the Getting started article. */
const SETUP_STEPS = [
  { id: 'account', text: 'Create your account' },
  { id: 'monitor', text: 'Add a monitor' },
  { id: 'alerts', text: 'Decide who hears about it' },
  { id: 'share', text: 'Share the status (optional)' },
]

const [START, ...TOPICS] = DOC_GROUPS
const GROUP_TEXT: Record<Exclude<DocGroup, typeof START>, string> = {
  Monitors: 'What HawkEye can watch, and how to set each kind up.',
  'Alerts and sharing': 'Who hears about a problem, when, and what your clients see.',
  'API, AI and tracing': 'Use HawkEye from your code, your assistant and your other tools.',
}

/** An article as a row: its heading's link covers the whole row. */
function DocRow({ doc, children }: { doc: Doc; children?: ReactNode }) {
  return (
    <li className="docs-row">
      <doc.icon aria-hidden="true" />
      <div>
        <h3><Link to={doc.path}>{doc.title}</Link></h3>
        <p>{doc.summary}</p>
        {children}
      </div>
    </li>
  )
}

/** The docs home page. It has no side menu: the page lists every article itself, by the menu's groups. */
export function DocsIndexPage() {
  const inGroup = (group: DocGroup) => DOCS.filter((d) => d.group === group)
  return (
    <>
      <SiteHeader />
      <div className="legal tool tool-wide docs-home">
        <main>
          <div className="tool-hero">
            <div>
              <h1>HawkEye documentation</h1>
              <p className="tool-intro">How to monitor websites, APIs, scheduled jobs and DNS records with HawkEye, and how to get the right alerts to the right people.</p>
              <DocsSearch className="docs-search-large" />
              <p className="docs-jump-title" id="docs-jump-h">Jump to</p>
              <ul className="docs-jump" aria-labelledby="docs-jump-h">
                {JUMP_TO.map(({ to, text }) => <li key={to}><Link to={to}>{text}</Link></li>)}
              </ul>
            </div>
            <section className="tool-hero-result" aria-labelledby="docs-start-h">
              <div className="card">
                <h2 id="docs-start-h">{START}</h2>
                <ul className="docs-rows">
                  {inGroup(START).map((d) => (
                    <DocRow key={d.path} doc={d}>
                      {d.path === '/docs/getting-started' && (
                        <ol className="docs-steps" aria-label="Setup steps">
                          {SETUP_STEPS.map(({ id, text }) => <li key={id}><Link to={`${d.path}#${id}`}>{text}</Link></li>)}
                        </ol>
                      )}
                    </DocRow>
                  ))}
                </ul>
              </div>
            </section>
          </div>
          {TOPICS.map((group, i) => (
            <section key={group} className="docs-group" aria-labelledby={`docs-topic-${i}`}>
              <div>
                <h2 id={`docs-topic-${i}`}>{group}</h2>
                <p>{GROUP_TEXT[group]}</p>
              </div>
              <ul className="docs-rows">{inGroup(group).map((d) => <DocRow key={d.path} doc={d} />)}</ul>
            </section>
          ))}
          <section className="docs-group" aria-labelledby="docs-ask-h">
            <h2 id="docs-ask-h">Can’t find an answer?</h2>
            <p><Link to="/contact">Ask us</Link> and we’ll help.</p>
          </section>
        </main>
      </div>
      <PageFooter home />
    </>
  )
}

export function DocPage({ path }: { path: string }) {
  const at = DOCS.findIndex((d) => d.path === path)
  const [before, doc, after] = [DOCS[at - 1], DOCS[at], DOCS[at + 1]] as [Doc | undefined, Doc, Doc | undefined]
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
    <>
      <SiteHeader />
      <div className="legal docs">
        <div className="docs-layout">
          <DocsNav />
          <main>
            <article className="docs-article">
              <header>
                <p className="docs-crumbs"><Link to="/docs">Docs</Link> <span aria-hidden="true">/</span> {doc.group}</p>
                <h1>{doc.title}</h1>
              </header>
              <DocToc key={path} doc={doc} />
              <div className="docs-body"><doc.body /></div>
              <div className="docs-end">
                <p>Questions or something missing? <Link to="/contact">Tell us</Link>.</p>
                <nav className="docs-around" aria-label="More articles">
                  {before && <Link to={before.path}><span>Previous</span>{before.title}</Link>}
                  {after && <Link className="docs-next" to={after.path}><span>Next</span>{after.title}</Link>}
                </nav>
              </div>
            </article>
          </main>
        </div>
      </div>
      <PageFooter home />
    </>
  )
}
