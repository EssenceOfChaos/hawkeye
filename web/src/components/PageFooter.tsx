import { Fragment } from 'react'
import { Link } from 'react-router'
import { STATUS_URL } from '../brand'
import { CookieSettingsButton } from './CookieBanner'

const LINKS = [['Docs', '/docs'], ['Free tools', '/tools'], ['Contact', '/contact'], ['Status', STATUS_URL], ['Privacy', '/privacy'], ['Terms', '/terms']]

/**
 * The one-line footer of the app and of the smaller public pages (contact, free tools, legal, docs); the marketing pages have SiteFooter. It goes after
 * the page's content, straight in #root's column: the content takes up the spare height, so a short page still has its footer at the bottom.
 */
export function PageFooter({ home = false }: { home?: boolean }) {
  return (
    <footer className="app-footer">
      {/* Each dot is held to the link before it (a no-break space), so a line that wraps on a phone never starts with one. */}
      {(home ? [['Home', '/'], ...LINKS] : LINKS).map(([label, to]) => (
        <Fragment key={to}>{to.startsWith('/') ? <Link to={to}>{label}</Link> : <a href={to}>{label}</a>}{'\u00a0· '}</Fragment>
      ))}
      <CookieSettingsButton />
    </footer>
  )
}
