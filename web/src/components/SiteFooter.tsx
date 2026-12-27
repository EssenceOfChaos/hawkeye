import { Link } from 'react-router'
import { brand, STATUS_URL } from '../brand'
import { useSignedIn } from '../auth'
import { CookieSettingsButton } from './CookieBanner'
import { COMPARE_PAGES } from '../seo'
import { SOCIAL_ICON_PATHS } from '../socialIcons'

// The copyright year, worked out once when the page loads rather than on every render (render code must not read the clock).
const year = new Date().getFullYear()

// Icons from src/socialIcons.ts. The addresses are also in the home page's structured data (SOCIAL_PROFILES in seo.ts).
const SOCIALS = [
  { name: 'X', href: 'https://x.com/HawkEyeOnX', path: SOCIAL_ICON_PATHS.X },
  { name: 'Bluesky', href: 'https://bsky.app/profile/hawkeye-observer.bsky.social', path: SOCIAL_ICON_PATHS.Bluesky },
  { name: 'Facebook', href: 'https://www.facebook.com/people/HawkEye/61595561066921/', path: SOCIAL_ICON_PATHS.Facebook },
  { name: 'LinkedIn', href: 'https://www.linkedin.com/company/hawkeye-observer/', path: SOCIAL_ICON_PATHS.LinkedIn },
  { name: 'Telegram', href: 'https://t.me/hawkeye_community', path: SOCIAL_ICON_PATHS.Telegram },
]

/**
 * The footer of the public marketing pages (home and About). On the home page the Features and Pricing links jump within the page; elsewhere they
 * open the home page at that section.
 */
export function SiteFooter({ onHome = false }: { onHome?: boolean }) {
  const signedIn = useSignedIn()
  return (
    <>
      <footer className="landing-footer d-footer">
        <aside>
          <img src={brand.logoWhite} alt="HawkEye" width={160} height={32} />
          <p>
            Your websites. Always in sight.
            <br />
            Website monitoring for people who need to know when something changes.
          </p>
        </aside>
        <nav aria-label="Product">
          <h6 className="d-footer-title">Product</h6>
          {onHome ? (
            <>
              <a className="d-link d-link-hover" href="#features-h">Features</a>
              <a className="d-link d-link-hover" href="#pricing-h">Pricing</a>
            </>
          ) : (
            <>
              <Link className="d-link d-link-hover" to="/#features-h">Features</Link>
              <Link className="d-link d-link-hover" to="/#pricing-h">Pricing</Link>
            </>
          )}
          <Link className="d-link d-link-hover" to="/docs">Docs</Link>
          <Link className="d-link d-link-hover" to="/tools">Free tools</Link>
          <Link className="d-link d-link-hover" to="/cron-job-monitoring">Cron job monitoring</Link>
          <Link className="d-link d-link-hover" to="/elixir">Elixir and Oban</Link>
          {signedIn ? (
            <Link className="d-link d-link-hover" to="/dashboard">Dashboard</Link>
          ) : (
            <>
              <Link className="d-link d-link-hover" to="/register">Sign up</Link>
              <Link className="d-link d-link-hover" to="/login">Sign in</Link>
            </>
          )}
        </nav>
        <nav aria-label="Compare">
          <h6 className="d-footer-title">Compare</h6>
          <Link className="d-link d-link-hover" to="/compare">All comparisons</Link>
          {COMPARE_PAGES.map((p) => (
            <Link key={p.path} className="d-link d-link-hover" to={p.path}>vs {p.competitor}</Link>
          ))}
        </nav>
        <nav aria-label="Company">
          <h6 className="d-footer-title">Company</h6>
          <Link className="d-link d-link-hover" to="/about">About us</Link>
          <Link className="d-link d-link-hover" to="/blog">Blog</Link>
          <Link className="d-link d-link-hover" to="/contact">Contact us</Link>
          <a className="d-link d-link-hover" href={STATUS_URL}>HawkEye status</a>
          <Link className="d-link d-link-hover" to="/privacy">Privacy policy</Link>
          <Link className="d-link d-link-hover" to="/terms">Terms of service</Link>
          <CookieSettingsButton className="d-link d-link-hover" />
        </nav>
        <nav aria-label="Social media">
          <h6 className="d-footer-title">Follow</h6>
          <div className="social">
            {SOCIALS.map((s) => (
              <a key={s.name} href={s.href} target="_blank" rel="noopener noreferrer" className="d-btn d-btn-circle d-btn-ghost" aria-label={`HawkEye on ${s.name}`}>
                <svg viewBox="0 0 24 24" width="20" height="20" fill="currentColor" aria-hidden="true"><path d={s.path} /></svg>
              </a>
            ))}
          </div>
        </nav>
      </footer>
      <p className="copyright">© {year} HawkEye Observer. All rights reserved.</p>
    </>
  )
}
