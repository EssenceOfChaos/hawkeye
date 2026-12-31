import { lazy, Suspense, useEffect } from 'react'
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router'
import { trackPageView } from './analytics'
import { AuthProvider } from './AuthProvider'
import { useAuth } from './auth'
import { lazyNamed, lazyWithReload } from './chunkReload'
import { PageLoading } from './components/PageLoading'
import { CookieBanner } from './components/CookieBanner'
import { ErrorBoundary } from './components/ErrorBoundary'
import { Layout } from './components/Layout'
import { afterLoginPath } from './navigation'
import { AcceptInvitePage, ConfirmAlertAddressPage, ForgotPasswordPage, LoginPage, RegisterPage, ResetPasswordPage, UnsubscribePage, VerifyEmailPage, WaitlistConfirmPage, WaitlistLeavePage } from './pages/AuthPages'
import { ContactPage } from './pages/ContactPage'
import { DocPage, DocsIndexPage } from './pages/docs/DocsPages'
import { LandingPage } from './pages/LandingPage'
import { MonitoringLandingPage } from './pages/MonitoringLandingPage'
import { PrivacyPage, TermsPage } from './pages/LegalPages'
import { NotFoundPage } from './pages/NotFoundPage'
import { DowntimeCostCalculatorPage } from './pages/tools/DowntimeCostCalculatorPage'
import { SslCheckerPage } from './pages/tools/SslCheckerPage'
import { ToolsIndexPage } from './pages/tools/ToolsIndexPage'
import { UptimeSlaCalculatorPage } from './pages/tools/UptimeSlaCalculatorPage'
import { WebsiteStatusPage } from './pages/tools/WebsiteStatusPage'
import { CnameLookupPage } from './pages/tools/CnameLookupPage'
import { DnsLookupPage } from './pages/tools/DnsLookupPage'
import { TxtLookupPage } from './pages/tools/TxtLookupPage'
import { DomainExpiryPage } from './pages/tools/DomainExpiryPage'
import { SecurityHeadersPage } from './pages/tools/SecurityHeadersPage'
import { WebsiteAuditPage } from './pages/tools/WebsiteAuditPage'
import { SecurityReportPage } from './pages/tools/SecurityReportPage'
import { CronExplainerPage } from './pages/tools/CronExplainerPage'
import { useScrollToTopOnNavigation } from './scroll'
import { findPage, usePageMeta } from './usePageMeta'

// Public pages with a fixed address are prerendered (build/prerender-plugin.ts). Loading one of them lazily would replace its prerendered content with
// a loading ring until its file arrives, so only the long ones that few visitors open are lazy.

// The signed-in app, in one chunk (pages/signedIn.ts): the public site never loads it, and RequireAuth starts fetching it while the session is checked.
const loadSignedIn = () => import('./pages/signedIn')
const AccountPage = lazyNamed(loadSignedIn, 'AccountPage')
// The staff page: its own chunk, so its code isn't in what every visitor downloads. Outside RequireAuth, so a signed-out visitor sees the
// ordinary not-found page rather than a sign-in prompt that would show the page exists.
const AdminPage = lazy(() => import('./pages/AdminPage'))
const ApiKeysPage = lazyNamed(loadSignedIn, 'ApiKeysPage')
const PrivateLocationsPage = lazyNamed(loadSignedIn, 'PrivateLocationsPage')
const BillingPage = lazyNamed(loadSignedIn, 'BillingPage')
const ConnectPage = lazyNamed(loadSignedIn, 'ConnectPage')
const DomainsPage = lazyNamed(loadSignedIn, 'DomainsPage')
const IncidentsPage = lazyNamed(loadSignedIn, 'IncidentsPage')
const MaintenancePage = lazyNamed(loadSignedIn, 'MaintenancePage')
const MonitorFormPage = lazyNamed(loadSignedIn, 'MonitorFormPage')
const MonitorsPage = lazyNamed(loadSignedIn, 'MonitorsPage')
const NotificationsPage = lazyNamed(loadSignedIn, 'NotificationsPage')
const ReportsPage = lazyNamed(loadSignedIn, 'ReportsPage')
const SecurityLogPage = lazyNamed(loadSignedIn, 'SecurityLogPage')
const SetupPage = lazyNamed(loadSignedIn, 'SetupPage')
const StatusPageEditor = lazyNamed(loadSignedIn, 'StatusPageEditor')
const StatusPagesPage = lazyNamed(loadSignedIn, 'StatusPagesPage')
const TeamPage = lazyNamed(loadSignedIn, 'TeamPage')
// The chart pages pull in the charting library; load them only when visited so the landing and auth pages stay light.
const DashboardPage = lazyNamed(() => import('./pages/DashboardPage'), 'DashboardPage')
const MonitorDetailPage = lazyNamed(() => import('./pages/MonitorDetailPage'), 'MonitorDetailPage')
// Lazy: it brings a YAML parser that no other page needs.
const OpenApiImportPage = lazyNamed(() => import('./pages/OpenApiImportPage'), 'OpenApiImportPage')
const ChecklyImportPage = lazyNamed(() => import('./pages/ChecklyImportPage'), 'ChecklyImportPage')
const UptimeRobotImportPage = lazyNamed(() => import('./pages/UptimeRobotImportPage'), 'UptimeRobotImportPage')
// A customer's public status page: never prerendered (its address has the page's slug), and it brings the status page view, which nothing else needs.
const StatusPage = lazyNamed(() => import('./pages/StatusPage'), 'StatusPage')
const ClientLinkPage = lazyNamed(() => import('./pages/ClientLinkPage'), 'ClientLinkPage')
// Lazy: long pages of copy that only visitors who open them need.
const BlogPage = lazyNamed(() => import('./pages/BlogPage'), 'BlogPage')
const BlogPostPage = lazyWithReload(() => import('./pages/blog/BlogPostPage').then((m) => ({ default: m.BlogPostPage })))
const AboutPage = lazyNamed(() => import('./pages/AboutPage'), 'AboutPage')
const ElixirPage = lazyNamed(() => import('./pages/ElixirPage'), 'ElixirPage')
const CronMonitoringPage = lazyNamed(() => import('./pages/CronMonitoringPage'), 'CronMonitoringPage')
const PricingPage = lazyNamed(() => import('./pages/PricingPage'), 'PricingPage')
const CompareIndexPage = lazyNamed(() => import('./pages/compare/CompareIndexPage'), 'CompareIndexPage')
const CompareUptimeRobotPage = lazyNamed(() => import('./pages/compare/CompareUptimeRobotPage'), 'CompareUptimeRobotPage')
const CompareStatusCakePage = lazyNamed(() => import('./pages/compare/CompareStatusCakePage'), 'CompareStatusCakePage')
const CompareCronitorPage = lazyNamed(() => import('./pages/compare/CompareCronitorPage'), 'CompareCronitorPage')
const CompareBetterStackPage = lazyNamed(() => import('./pages/compare/CompareBetterStackPage'), 'CompareBetterStackPage')
const CompareChecklyPage = lazyNamed(() => import('./pages/compare/CompareChecklyPage'), 'CompareChecklyPage')

// Starts downloading the signed-in pages while the session is being checked, so the first page appears as soon as it is confirmed. A failed fetch is
// left to the page itself, which retries it and reloads for a new build if need be (lazyWithReload).
function usePreloadSignedIn() {
  useEffect(() => {
    loadSignedIn().catch(() => {})
  }, [])
}

function RequireAuth() {
  const { status } = useAuth()
  const location = useLocation()
  usePreloadSignedIn()
  if (status === 'loading') return <PageLoading />
  // Remember where they were going (an emailed "add your first website" link, say) so signing in brings them back to it. The query goes along: it has the
  // token of a "verify your email address" link or the plan to pay for. Router state keeps it out of the sign-in page's address.
  if (status === 'anonymous') return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />
  return <Layout />
}

// The email verification page, and the consent page for connecting an app (OAuth): signed in, but shown on their own like the sign-in pages, and the whole address (with the app's
// request in the query) is kept for after signing in.
function RequireAuthStandalone() {
  const { status } = useAuth()
  const location = useLocation()
  usePreloadSignedIn()
  if (status === 'loading') return <PageLoading />
  if (status === 'anonymous') return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />
  return (
    <main className="auth">
      <Outlet />
    </main>
  )
}

function Lazy({ children }: { children: React.ReactNode }) {
  return <Suspense fallback={<PageLoading />}>{children}</Suspense>
}

function PublicOnly() {
  const { status } = useAuth()
  const location = useLocation()
  if (status === 'loading') return <PageLoading />
  if (status === 'authenticated') return <Navigate to={afterLoginPath(location.state)} replace />
  return (
    <main className="auth">
      <Outlet />
    </main>
  )
}

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<PublicOnly />}>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route path="/forgot-password" element={<ForgotPasswordPage />} />
      </Route>
      <Route path="/" element={<LandingPage />} />
      <Route path="/monitoring" element={<MonitoringLandingPage />} />
      <Route path="/tools" element={<ToolsIndexPage />} />
      <Route path="/tools/cron-expression-explainer" element={<CronExplainerPage />} />
      <Route path="/tools/website-audit" element={<WebsiteAuditPage />} />
      <Route path="/tools/security-report" element={<SecurityReportPage />} />
      <Route path="/tools/is-website-down" element={<WebsiteStatusPage />} />
      <Route path="/tools/dns-lookup" element={<DnsLookupPage />} />
      <Route path="/tools/cname-lookup" element={<CnameLookupPage />} />
      <Route path="/tools/txt-record-lookup" element={<TxtLookupPage />} />
      <Route path="/tools/domain-expiry-checker" element={<DomainExpiryPage />} />
      <Route path="/tools/security-headers-checker" element={<SecurityHeadersPage />} />
      <Route path="/tools/ssl-certificate-checker" element={<SslCheckerPage />} />
      <Route path="/tools/uptime-sla-calculator" element={<UptimeSlaCalculatorPage />} />
      <Route path="/tools/downtime-cost-calculator" element={<DowntimeCostCalculatorPage />} />
      <Route path="/docs" element={<DocsIndexPage />} />
      <Route path="/docs/getting-started" element={<DocPage path="/docs/getting-started" />} />
      <Route path="/docs/move-from-uptimerobot" element={<DocPage path="/docs/move-from-uptimerobot" />} />
      <Route path="/docs/move-from-checkly" element={<DocPage path="/docs/move-from-checkly" />} />
      <Route path="/docs/cron-job-monitoring" element={<DocPage path="/docs/cron-job-monitoring" />} />
      <Route path="/docs/api-workflows" element={<DocPage path="/docs/api-workflows" />} />
      <Route path="/docs/graphql-monitoring" element={<DocPage path="/docs/graphql-monitoring" />} />
      <Route path="/docs/dns-monitoring" element={<DocPage path="/docs/dns-monitoring" />} />
      <Route path="/docs/tcp-monitoring" element={<DocPage path="/docs/tcp-monitoring" />} />
      <Route path="/docs/private-locations" element={<DocPage path="/docs/private-locations" />} />
      <Route path="/docs/jaeger-monitoring" element={<DocPage path="/docs/jaeger-monitoring" />} />
      <Route path="/docs/status-page-domains" element={<DocPage path="/docs/status-page-domains" />} />
      <Route path="/docs/client-links" element={<DocPage path="/docs/client-links" />} />
      <Route path="/docs/alerts" element={<DocPage path="/docs/alerts" />} />
      <Route path="/docs/api" element={<DocPage path="/docs/api" />} />
      <Route path="/docs/webhooks" element={<DocPage path="/docs/webhooks" />} />
      <Route path="/docs/claude" element={<DocPage path="/docs/claude" />} />
      <Route path="/docs/codex" element={<DocPage path="/docs/codex" />} />
      <Route path="/docs/n8n" element={<DocPage path="/docs/n8n" />} />
      <Route path="/docs/deploys" element={<DocPage path="/docs/deploys" />} />
      <Route path="/blog" element={<Lazy><BlogPage /></Lazy>} />
      <Route path="/blog/post-quantum-cryptography" element={<Lazy><BlogPostPage path="/blog/post-quantum-cryptography" /></Lazy>} />
      <Route path="/blog/what-is-mttr" element={<Lazy><BlogPostPage path="/blog/what-is-mttr" /></Lazy>} />
      <Route path="/blog/error-522" element={<Lazy><BlogPostPage path="/blog/error-522" /></Lazy>} />
      <Route path="/blog/err-too-many-redirects" element={<Lazy><BlogPostPage path="/blog/err-too-many-redirects" /></Lazy>} />
      <Route path="/blog/crontab-every-5-minutes" element={<Lazy><BlogPostPage path="/blog/crontab-every-5-minutes" /></Lazy>} />
      <Route path="/blog/error-520" element={<Lazy><BlogPostPage path="/blog/error-520" /></Lazy>} />
      <Route path="/blog/err-cert-date-invalid" element={<Lazy><BlogPostPage path="/blog/err-cert-date-invalid" /></Lazy>} />
      <Route path="/blog/cron-job-not-running" element={<Lazy><BlogPostPage path="/blog/cron-job-not-running" /></Lazy>} />
      <Route path="/blog/what-is-a-cron-expression" element={<Lazy><BlogPostPage path="/blog/what-is-a-cron-expression" /></Lazy>} />
      <Route path="/blog/the-backup-warning-nobody-saw" element={<Lazy><BlogPostPage path="/blog/the-backup-warning-nobody-saw" /></Lazy>} />
      <Route path="/about" element={<Lazy><AboutPage /></Lazy>} />
      <Route path="/compare" element={<Lazy><CompareIndexPage /></Lazy>} />
      <Route path="/compare/checkly" element={<Lazy><CompareChecklyPage /></Lazy>} />
      <Route path="/compare/uptimerobot" element={<Lazy><CompareUptimeRobotPage /></Lazy>} />
      <Route path="/compare/statuscake" element={<Lazy><CompareStatusCakePage /></Lazy>} />
      <Route path="/compare/cronitor" element={<Lazy><CompareCronitorPage /></Lazy>} />
      <Route path="/compare/betterstack" element={<Lazy><CompareBetterStackPage /></Lazy>} />
      <Route path="/pricing" element={<Lazy><PricingPage /></Lazy>} />
      <Route path="/cron-job-monitoring" element={<Lazy><CronMonitoringPage /></Lazy>} />
      <Route path="/elixir" element={<Lazy><ElixirPage /></Lazy>} />
      <Route path="/contact" element={<ContactPage />} />
      <Route path="/privacy" element={<PrivacyPage />} />
      <Route path="/terms" element={<TermsPage />} />
      <Route path="/status/:slug" element={<Lazy><StatusPage /></Lazy>} />
      <Route path="/client" element={<Lazy><ClientLinkPage /></Lazy>} />
      <Route path="/reset-password" element={<main className="auth"><ResetPasswordPage /></main>} />
      <Route path="/confirm-alert-address" element={<main className="auth"><ConfirmAlertAddressPage /></main>} />
      <Route path="/unsubscribe" element={<main className="auth"><UnsubscribePage /></main>} />
      <Route path="/waitlist/confirm" element={<main className="auth"><WaitlistConfirmPage /></main>} />
      <Route path="/waitlist/leave" element={<main className="auth"><WaitlistLeavePage /></main>} />
      <Route path="/accept-invite" element={<main className="auth"><AcceptInvitePage /></main>} />
      <Route path="/admin" element={<Lazy><AdminPage /></Lazy>} />
      <Route element={<RequireAuthStandalone />}>
        <Route path="/connect" element={<Lazy><ConnectPage /></Lazy>} />
        <Route path="/verify-email" element={<VerifyEmailPage />} />
      </Route>
      <Route element={<RequireAuth />}>
        <Route path="/dashboard" element={<Lazy><DashboardPage /></Lazy>} />
        <Route path="/billing" element={<BillingPage />} />
        <Route path="/account" element={<AccountPage />} />
        <Route path="/incidents" element={<IncidentsPage />} />
        <Route path="/team" element={<TeamPage />} />
        <Route path="/api-keys" element={<ApiKeysPage />} />
        <Route path="/private-locations" element={<PrivateLocationsPage />} />
        <Route path="/security-log" element={<SecurityLogPage />} />
        <Route path="/notifications" element={<NotificationsPage />} />
        <Route path="/domains" element={<DomainsPage />} />
        <Route path="/maintenance" element={<MaintenancePage />} />
        <Route path="/reports" element={<ReportsPage />} />
        <Route path="/status-page" element={<Navigate to="/status-pages" replace />} />
        <Route path="/status-pages" element={<StatusPagesPage />} />
        <Route path="/status-pages/new" element={<StatusPageEditor />} />
        <Route path="/status-pages/:pageID" element={<StatusPageEditor />} />
        <Route path="/monitors" element={<MonitorsPage />} />
        <Route path="/monitors/new" element={<MonitorFormPage />} />
        <Route path="/monitors/setup" element={<SetupPage />} />
        <Route path="/monitors/import" element={<Lazy><OpenApiImportPage /></Lazy>} />
        <Route path="/monitors/import/checkly" element={<Lazy><ChecklyImportPage /></Lazy>} />
        <Route path="/monitors/import/uptimerobot" element={<Lazy><UptimeRobotImportPage /></Lazy>} />
        <Route path="/monitors/:monitorID" element={<Lazy><MonitorDetailPage /></Lazy>} />
        <Route path="/monitors/:monitorID/edit" element={<MonitorFormPage />} />
      </Route>
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}

/** Routes inside an error boundary that resets when the page changes. */
function GuardedRoutes() {
  const { pathname } = useLocation()
  usePageMeta(findPage(pathname)) // before the page view below, which reads the title
  useScrollToTopOnNavigation()
  useEffect(() => trackPageView(pathname), [pathname])
  return (
    <ErrorBoundary resetKey={pathname}>
      <AppRoutes />
    </ErrorBoundary>
  )
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <GuardedRoutes />
        <CookieBanner />
      </AuthProvider>
    </BrowserRouter>
  )
}
