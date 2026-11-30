import { Link } from 'react-router'
import { brand, STATUS_URL } from '../brand'
import { useAuth } from '../auth'
import { CookieSettingsButton } from './CookieBanner'
import { COMPARE_PAGES } from '../seo'

// The copyright year, worked out once when the page loads rather than on every render (render code must not read the clock).
const year = new Date().getFullYear()

// Simple Icons paths (CC0), 24x24. The addresses are also in the home page's structured data (SOCIAL_PROFILES in seo.ts).
const SOCIALS = [
  { name: 'X', href: 'https://x.com/HawkEyeOnX', path: 'M14.234 10.162 22.977 0h-2.072l-7.591 8.824L7.251 0H.258l9.168 13.343L.258 24H2.33l8.016-9.318L16.749 24h6.993zm-2.837 3.299-.929-1.329L3.076 1.56h3.182l5.965 8.532.929 1.329 7.754 11.09h-3.182z' },
  { name: 'Bluesky', href: 'https://bsky.app/profile/hawkeye-observer.bsky.social', path: 'M12 10.8c-1.087-2.114-4.046-6.053-6.798-7.995C2.566.944 1.561 1.266.902 1.565.139 1.908 0 3.08 0 3.768c0 .69.378 5.65.624 6.479.815 2.736 3.713 3.66 6.383 3.364.136-.02.275-.039.415-.056-.138.022-.276.04-.415.056-3.912.58-7.387 2.005-2.83 7.078 5.013 5.19 6.87-1.113 7.823-4.308.953 3.195 2.05 9.271 7.733 4.308 4.267-4.308 1.172-6.498-2.74-7.078a8.741 8.741 0 0 1-.415-.056c.14.017.279.036.415.056 2.67.297 5.568-.628 6.383-3.364.246-.828.624-5.79.624-6.478 0-.69-.139-1.861-.902-2.206-.659-.298-1.664-.62-4.3 1.24C16.046 4.748 13.087 8.687 12 10.8Z' },
  { name: 'Facebook', href: 'https://www.facebook.com/people/HawkEye/61595561066921/', path: 'M9.101 23.691v-7.98H6.627v-3.667h2.474v-1.58c0-4.085 1.848-5.978 5.858-5.978.401 0 .955.042 1.468.103a8.68 8.68 0 0 1 1.141.195v3.325a8.623 8.623 0 0 0-.653-.036 26.805 26.805 0 0 0-.733-.009c-.707 0-1.259.096-1.675.309a1.686 1.686 0 0 0-.679.622c-.258.42-.374.995-.374 1.752v1.297h3.919l-.386 2.103-.287 1.564h-3.246v8.245C19.396 23.238 24 18.179 24 12.044c0-6.627-5.373-12-12-12s-12 5.373-12 12c0 5.628 3.874 10.35 9.101 11.647Z' },
  { name: 'LinkedIn', href: 'https://www.linkedin.com/company/hawkeye-observer/', path: 'M20.447 20.452h-3.554v-5.569c0-1.328-.027-3.037-1.852-3.037-1.853 0-2.136 1.445-2.136 2.939v5.667H9.351V9h3.414v1.561h.046c.477-.9 1.637-1.85 3.37-1.85 3.601 0 4.267 2.37 4.267 5.455v6.286zM5.337 7.433a2.062 2.062 0 0 1-2.063-2.065 2.064 2.064 0 1 1 2.063 2.065zm1.782 13.019H3.555V9h3.564v11.452zM22.225 0H1.771C.792 0 0 .774 0 1.729v20.542C0 23.227.792 24 1.771 24h20.451C23.2 24 24 23.227 24 22.271V1.729C24 .774 23.2 0 22.222 0h.003z' },
  { name: 'Telegram', href: 'https://t.me/hawkeye_community', path: 'M11.944 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.056 0zm4.962 7.224c.1-.002.321.023.465.14a.506.506 0 0 1 .171.325c.016.093.036.306.02.472-.18 1.898-.962 6.502-1.36 8.627-.168.9-.499 1.201-.82 1.23-.696.065-1.225-.46-1.9-.902-1.056-.693-1.653-1.124-2.678-1.8-1.185-.78-.417-1.21.258-1.91.177-.184 3.247-2.977 3.307-3.23.007-.032.014-.15-.056-.212s-.174-.041-.249-.024c-.106.024-1.793 1.14-5.061 3.345-.48.33-.913.49-1.302.48-.428-.008-1.252-.241-1.865-.44-.752-.245-1.349-.374-1.297-.789.027-.216.325-.437.893-.663 3.498-1.524 5.83-2.529 6.998-3.014 3.332-1.386 4.025-1.627 4.476-1.635z' },
]

/**
 * The footer of the public marketing pages (home and About). On the home page the Features and Pricing links jump within the page; elsewhere they
 * open the home page at that section.
 */
export function SiteFooter({ onHome = false }: { onHome?: boolean }) {
  const { status } = useAuth()
  const signedIn = status === 'authenticated'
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
