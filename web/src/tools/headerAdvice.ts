import type { HeaderFinding } from '../api'

/** What each finding is for, and a value to start from, for the security headers checker. */
export const HEADER_ADVICE: Record<HeaderFinding['id'], { title: string; example?: string }> = {
  hsts: { title: 'HTTPS only (HSTS)', example: 'Strict-Transport-Security: max-age=31536000; includeSubDomains' },
  csp: { title: 'Content Security Policy', example: "Content-Security-Policy: default-src 'self'; frame-ancestors 'self'" },
  content_type_options: { title: 'No content sniffing', example: 'X-Content-Type-Options: nosniff' },
  frame: { title: 'Clickjacking protection', example: 'X-Frame-Options: SAMEORIGIN' },
  referrer_policy: { title: 'Referrer policy', example: 'Referrer-Policy: strict-origin-when-cross-origin' },
  permissions_policy: { title: 'Browser feature permissions', example: 'Permissions-Policy: camera=(), microphone=(), geolocation=()' },
  https_redirect: { title: 'http:// redirects to https://' },
  coop: { title: 'Cross-origin window isolation', example: 'Cross-Origin-Opener-Policy: same-origin' },
  server_info: { title: 'Software versions shown' },
  xss_protection: { title: 'Old XSS filter header', example: 'X-XSS-Protection: 0' },
  cookies: { title: 'Cookie flags', example: 'Set-Cookie: session=…; Secure; HttpOnly; SameSite=Lax' },
}
