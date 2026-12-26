import { ArrowDownTrayIcon, ArrowPathIcon, ArrowsRightLeftIcon, BellAlertIcon, BoltIcon, UserGroupIcon, ChatBubbleLeftRightIcon, CircleStackIcon, ClockIcon, CodeBracketIcon, CommandLineIcon, GlobeAltIcon, HomeModernIcon, ServerStackIcon, LinkIcon, PuzzlePieceIcon, RocketLaunchIcon, ShareIcon } from '@heroicons/react/24/outline'
import type { ComponentType, ReactNode, SVGProps } from 'react'
import { Alerts, ApiDocs, ApiWorkflows, ClaudeDocs, ClientLinksDocs, CodexDocs, DeploysDocs, DnsMonitoring, GettingStarted, GraphQLMonitoring, HeartbeatMonitoring, JaegerMonitoring, MoveFromCheckly, MoveFromUptimeRobot, N8nDocs, PrivateLocations, StatusPageDomains, TcpMonitoring, WebhooksDocs } from './docsArticles'

/** The menu's headings, in order. */
export const DOC_GROUPS = ['Start here', 'Monitors', 'Alerts and sharing', 'API, AI and tracing'] as const
export type DocGroup = (typeof DOC_GROUPS)[number]

/** A docs article. KEEP IN STEP with the routes in App.tsx, the pages in seo.ts and the @app pattern in deploy/Caddyfile. */
export interface Doc {
  path: string
  /** The heading it is listed under in the menu. */
  group: DocGroup
  title: string
  summary: string
  icon: ComponentType<SVGProps<SVGSVGElement>>
  body: () => ReactNode
}

/** In the menu's order. */
export const DOCS: readonly Doc[] = [
  { path: '/docs/getting-started', group: 'Start here', title: 'Getting started', summary: 'From a new account to your first monitor and alert in a few minutes.', icon: RocketLaunchIcon, body: GettingStarted },
  { path: '/docs/move-from-uptimerobot', group: 'Start here', title: 'Move from UptimeRobot', summary: 'Bring your UptimeRobot monitors, alert contacts, maintenance windows and status pages across with a read-only key.', icon: ArrowDownTrayIcon, body: MoveFromUptimeRobot },
  { path: '/docs/move-from-checkly', group: 'Start here', title: 'Move from Checkly', summary: 'Bring your Checkly API and uptime checks, alert channels and maintenance windows across with an API key.', icon: ArrowDownTrayIcon, body: MoveFromCheckly },
  { path: '/docs/cron-job-monitoring', group: 'Monitors', title: 'Heartbeat (cron job) monitoring', summary: 'Get alerted when a backup, scheduled task or queue worker stops running or fails.', icon: ClockIcon, body: HeartbeatMonitoring },
  { path: '/docs/api-workflows', group: 'Monitors', title: 'Multi-step API checks', summary: 'Check that a sequence of requests works, such as signing in and fetching an account, and see which step failed.', icon: ArrowsRightLeftIcon, body: ApiWorkflows },
  { path: '/docs/graphql-monitoring', group: 'Monitors', title: 'GraphQL monitoring', summary: 'Check a GraphQL API with a query, and get alerted when it answers with errors, even with status 200.', icon: CircleStackIcon, body: GraphQLMonitoring },
  { path: '/docs/dns-monitoring', group: 'Monitors', title: 'DNS monitoring', summary: 'Get alerted when a DNS record disappears or stops matching the value you expect.', icon: GlobeAltIcon, body: DnsMonitoring },
  { path: '/docs/tcp-monitoring', group: 'Monitors', title: 'TCP port monitoring', summary: 'Get alerted when a mail server, database, SSH or game server stops accepting connections.', icon: ServerStackIcon, body: TcpMonitoring },
  { path: '/docs/private-locations', group: 'Monitors', title: 'Private locations', summary: 'Run a small agent inside your network to monitor intranet sites, internal APIs, databases and private DNS.', icon: HomeModernIcon, body: PrivateLocations },
  { path: '/docs/alerts', group: 'Alerts and sharing', title: 'Alerts', summary: 'Alert channels, routing alerts by client, grouped and flapping alerts, alert delays, quiet hours and maintenance windows.', icon: BellAlertIcon, body: Alerts },
  { path: '/docs/webhooks', group: 'Alerts and sharing', title: 'Webhooks', summary: 'Send alerts to your own code or an automation tool as signed JSON: what each request holds, and how to check it came from HawkEye.', icon: BoltIcon, body: WebhooksDocs },
  { path: '/docs/deploys', group: 'Alerts and sharing', title: 'Deploys and CI', summary: 'Quiet alerts while your pipeline deploys, then check your sites and fail the pipeline if one is down.', icon: ArrowPathIcon, body: DeploysDocs },
  { path: '/docs/status-page-domains', group: 'Alerts and sharing', title: 'Status pages on your own domain', summary: 'Serve a status page at an address such as status.yourclient.com: the DNS records to add, and what happens if they change.', icon: LinkIcon, body: StatusPageDomains },
  { path: '/docs/client-links', group: 'Alerts and sharing', title: 'Client links', summary: 'Give each client a private page with their monitors, uptime, incidents and monthly reports, with no login.', icon: UserGroupIcon, body: ClientLinksDocs },
  { path: '/docs/api', group: 'API, AI and tracing', title: 'API and API keys', summary: 'Use HawkEye from your own scripts and tools: create a key, send requests, and keep keys safe.', icon: CodeBracketIcon, body: ApiDocs },
  { path: '/docs/claude', group: 'API, AI and tracing', title: 'Use HawkEye with Claude', summary: 'Connect Claude from its connector directory, or Claude Code with an API key, to check what is down, look at uptime, pause monitors and set up monitoring from your code by asking.', icon: ChatBubbleLeftRightIcon, body: ClaudeDocs },
  { path: '/docs/codex', group: 'API, AI and tracing', title: 'Use HawkEye with Codex', summary: 'Install the Codex plugin to check your monitoring and set up monitors and cron job heartbeats from your code by asking.', icon: CommandLineIcon, body: CodexDocs },
  { path: '/docs/n8n', group: 'API, AI and tracing', title: 'Use HawkEye with n8n', summary: 'Run an n8n workflow on every alert, check it came from HawkEye, and call HawkEye’s API from a workflow.', icon: PuzzlePieceIcon, body: N8nDocs },
  { path: '/docs/jaeger-monitoring', group: 'API, AI and tracing', title: 'Jaeger and tracing', summary: 'Open the trace of a failed check in Jaeger in one click, and get alerted when Jaeger itself stops working.', icon: ShareIcon, body: JaegerMonitoring },
]
