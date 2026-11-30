import { Suspense, useEffect } from 'react'
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router'
import { trackPageView } from './analytics'
import { AuthProvider } from './AuthProvider'
import { useAuth } from './auth'
import { lazyWithReload } from './chunkReload'
import { PageLoading } from './components/PageLoading'
import { CookieBanner } from './components/CookieBanner'
import { ErrorBoundary } from './components/ErrorBoundary'
import { Layout } from './components/Layout'
import { afterLoginPath } from './navigation'
import { AcceptInvitePage, ConfirmAlertAddressPage, ForgotPasswordPage, LoginPage, RegisterPage, ResetPasswordPage, UnsubscribePage, VerifyEmailPage, WaitlistConfirmPage, WaitlistLeavePage } from './pages/AuthPages'
import { AccountPage } from './pages/AccountPage'
import { ContactPage } from './pages/ContactPage'
import { DocPage, DocsIndexPage } from './pages/docs/DocsPages'
import { ReportsPage } from './pages/ReportsPage'
import { BillingPage } from './pages/BillingPage'
import { IncidentsPage } from './pages/IncidentsPage'
import { LandingPage } from './pages/LandingPage'
import { MonitoringLandingPage } from './pages/MonitoringLandingPage'
import { DomainsPage } from './pages/DomainsPage'
import { MaintenancePage } from './pages/MaintenancePage'
import { NotificationsPage } from './pages/NotificationsPage'
import { MonitorFormPage } from './pages/MonitorFormPage'
import { SetupPage } from './pages/SetupPage'
import { StatusPage } from './pages/StatusPage'
import { TeamPage } from './pages/TeamPage'
import { ApiKeysPage } from './pages/ApiKeysPage'
import { SecurityLogPage } from './pages/SecurityLogPage'
import { ConnectPage } from './pages/ConnectPage'
import { StatusPageEditor, StatusPagesPage } from './pages/StatusPageSettings'
import { PrivacyPage, TermsPage } from './pages/LegalPages'
import { MonitorsPage } from './pages/MonitorsPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { DowntimeCostCalculatorPage } from './pages/tools/DowntimeCostCalculatorPage'
import { SslCheckerPage } from './pages/tools/SslCheckerPage'
import { ToolsIndexPage } from './pages/tools/ToolsIndexPage'
import { UptimeSlaCalculatorPage } from './pages/tools/UptimeSlaCalculatorPage'
import { WebsiteStatusPage } from './pages/tools/WebsiteStatusPage'
import { useScrollToTopOnNavigation } from './scroll'
import { findPage, usePageMeta } from './usePageMeta'

// The chart pages pull in the charting library; load them only when visited so the landing and auth pages stay light.
const DashboardPage = lazyWithReload(() => import('./pages/DashboardPage').then((m) => ({ default: m.DashboardPage })))
// Lazy: it brings a YAML parser that no other page needs.
const OpenApiImportPage = lazyWithReload(() => import('./pages/OpenApiImportPage').then((m) => ({ default: m.OpenApiImportPage })))
// Lazy: a long page of copy that only visitors who open it need.
const AboutPage = lazyWithReload(() => import('./pages/AboutPage').then((m) => ({ default: m.AboutPage })))
const ElixirPage = lazyWithReload(() => import('./pages/ElixirPage').then((m) => ({ default: m.ElixirPage })))
const CompareUptimeRobotPage = lazyWithReload(() => import('./pages/compare/CompareUptimeRobotPage').then((m) => ({ default: m.CompareUptimeRobotPage })))
const CompareStatusCakePage = lazyWithReload(() => import('./pages/compare/CompareStatusCakePage').then((m) => ({ default: m.CompareStatusCakePage })))
const CompareCronitorPage = lazyWithReload(() => import('./pages/compare/CompareCronitorPage').then((m) => ({ default: m.CompareCronitorPage })))
const CompareBetterStackPage = lazyWithReload(() => import('./pages/compare/CompareBetterStackPage').then((m) => ({ default: m.CompareBetterStackPage })))
const CompareIndexPage = lazyWithReload(() => import('./pages/compare/CompareIndexPage').then((m) => ({ default: m.CompareIndexPage })))
const CompareChecklyPage = lazyWithReload(() => import('./pages/compare/CompareChecklyPage').then((m) => ({ default: m.CompareChecklyPage })))
const CronMonitoringPage = lazyWithReload(() => import('./pages/CronMonitoringPage').then((m) => ({ default: m.CronMonitoringPage })))
const MonitorDetailPage = lazyWithReload(() => import('./pages/MonitorDetailPage').then((m) => ({ default: m.MonitorDetailPage })))

function RequireAuth() {
  const { status } = useAuth()
  const location = useLocation()
  if (status === 'loading') return <PageLoading />
  // Remember where they were going (an emailed "add your first website" link, say) so signing in brings them back to it.
  if (status === 'anonymous') return <Navigate to="/login" replace state={{ from: location.pathname }} />
  return <Layout />
}

// The consent page for connecting an app (OAuth): signed in, but shown on its own like the sign-in pages, and the whole address (with the app's
// request in the query) is kept for after signing in.
function RequireAuthStandalone() {
  const { status } = useAuth()
  const location = useLocation()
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
      <Route path="/tools/is-website-down" element={<WebsiteStatusPage />} />
      <Route path="/tools/ssl-certificate-checker" element={<SslCheckerPage />} />
      <Route path="/tools/uptime-sla-calculator" element={<UptimeSlaCalculatorPage />} />
      <Route path="/tools/downtime-cost-calculator" element={<DowntimeCostCalculatorPage />} />
      <Route path="/docs" element={<DocsIndexPage />} />
      <Route path="/docs/getting-started" element={<DocPage path="/docs/getting-started" />} />
      <Route path="/docs/cron-job-monitoring" element={<DocPage path="/docs/cron-job-monitoring" />} />
      <Route path="/docs/api-workflows" element={<DocPage path="/docs/api-workflows" />} />
      <Route path="/docs/dns-monitoring" element={<DocPage path="/docs/dns-monitoring" />} />
      <Route path="/docs/status-page-domains" element={<DocPage path="/docs/status-page-domains" />} />
      <Route path="/docs/alerts" element={<DocPage path="/docs/alerts" />} />
      <Route path="/docs/api" element={<DocPage path="/docs/api" />} />
      <Route path="/docs/claude" element={<DocPage path="/docs/claude" />} />
      <Route path="/docs/codex" element={<DocPage path="/docs/codex" />} />
      <Route path="/docs/deploys" element={<DocPage path="/docs/deploys" />} />
      <Route path="/about" element={<Lazy><AboutPage /></Lazy>} />
      <Route path="/compare" element={<Lazy><CompareIndexPage /></Lazy>} />
      <Route path="/compare/checkly" element={<Lazy><CompareChecklyPage /></Lazy>} />
      <Route path="/compare/uptimerobot" element={<Lazy><CompareUptimeRobotPage /></Lazy>} />
      <Route path="/compare/statuscake" element={<Lazy><CompareStatusCakePage /></Lazy>} />
      <Route path="/compare/cronitor" element={<Lazy><CompareCronitorPage /></Lazy>} />
      <Route path="/compare/betterstack" element={<Lazy><CompareBetterStackPage /></Lazy>} />
      <Route path="/cron-job-monitoring" element={<Lazy><CronMonitoringPage /></Lazy>} />
      <Route path="/elixir" element={<Lazy><ElixirPage /></Lazy>} />
      <Route path="/contact" element={<ContactPage />} />
      <Route path="/privacy" element={<PrivacyPage />} />
      <Route path="/terms" element={<TermsPage />} />
      <Route path="/status/:slug" element={<StatusPage />} />
      <Route path="/reset-password" element={<main className="auth"><ResetPasswordPage /></main>} />
      <Route path="/confirm-alert-address" element={<main className="auth"><ConfirmAlertAddressPage /></main>} />
      <Route path="/unsubscribe" element={<main className="auth"><UnsubscribePage /></main>} />
      <Route path="/waitlist/confirm" element={<main className="auth"><WaitlistConfirmPage /></main>} />
      <Route path="/waitlist/leave" element={<main className="auth"><WaitlistLeavePage /></main>} />
      <Route path="/accept-invite" element={<main className="auth"><AcceptInvitePage /></main>} />
      <Route element={<RequireAuthStandalone />}>
        <Route path="/connect" element={<ConnectPage />} />
      </Route>
      <Route element={<RequireAuth />}>
        <Route path="/verify-email" element={<VerifyEmailPage />} />
        <Route path="/dashboard" element={<Lazy><DashboardPage /></Lazy>} />
        <Route path="/billing" element={<BillingPage />} />
        <Route path="/account" element={<AccountPage />} />
        <Route path="/incidents" element={<IncidentsPage />} />
        <Route path="/team" element={<TeamPage />} />
        <Route path="/api-keys" element={<ApiKeysPage />} />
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
