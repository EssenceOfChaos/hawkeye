import { useCallback, useRef, useState } from 'react'
import { Link, NavLink } from 'react-router'
import { useSignedIn } from '../auth'
import { brand } from '../brand'
import { useDismiss } from '../hooks'

/**
 * The header of the public site (home, docs, compare, contact, about and the free tools). On the home page Features and Pricing jump within the page; elsewhere they
 * open the home page at that section, as in SiteFooter. On narrow screens the links are behind the Menu button, which CSS hides on wide ones.
 */
export function SiteHeader({ onHome = false }: { onHome?: boolean }) {
  const signedIn = useSignedIn()
  const [open, setOpen] = useState(false)
  const header = useRef<HTMLElement>(null)
  const menuButton = useRef<HTMLButtonElement>(null)
  const close = useCallback((viaKeyboard: boolean) => {
    setOpen(false)
    if (viaKeyboard) menuButton.current?.focus()
  }, [])
  useDismiss(header, open, close)
  // A section link on the home page leaves this header in place, so choosing any link closes the menu itself.
  const chosen = () => setOpen(false)

  return (
    <header className="site-header" ref={header}>
      <div className="site-header-bar">
        <Link to="/" className="site-header-logo" aria-label="HawkEye home">
          <img src={brand.logoWhite} alt="HawkEye" width={190} height={37} />
        </Link>
        <button ref={menuButton} type="button" className="site-menu-button" aria-expanded={open} aria-controls="site-menu" onClick={() => setOpen(!open)}>
          {open ? 'Close' : 'Menu'}
        </button>
        <div id="site-menu" className={open ? 'site-menu open' : 'site-menu'}>
          <nav aria-label="Main">
            {onHome ? (
              <>
                <a href="#features-h" onClick={chosen}>Features</a>
                <a href="#pricing-h" onClick={chosen}>Pricing</a>
              </>
            ) : (
              <>
                <Link to="/#features-h" onClick={chosen}>Features</Link>
                <Link to="/#pricing-h" onClick={chosen}>Pricing</Link>
              </>
            )}
            <NavLink to="/docs" onClick={chosen}>Docs</NavLink>
            <NavLink to="/compare" onClick={chosen}>Compare</NavLink>
          </nav>
          <div className="site-header-account">
            {signedIn ? (
              <Link className="button" to="/dashboard">Open dashboard</Link>
            ) : (
              <>
                <Link to="/login" onClick={chosen}>Sign in</Link>
                <Link className="button" to="/register" onClick={chosen}>Sign up free</Link>
              </>
            )}
          </div>
        </div>
      </div>
    </header>
  )
}
