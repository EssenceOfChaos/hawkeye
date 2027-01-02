/** The limits staff can raise for one account (plans.OwnLimits), as the staff page and the security log name them. */
export const ACCOUNT_LIMITS: Record<string, string> = {
  max_monitors: 'Monitors',
  max_checks_per_minute: 'Checks a minute',
  max_team_members: 'Team members',
  max_status_pages: 'Status pages',
  max_status_page_domains: 'Status pages on their own domain',
  max_client_links: 'Client links',
  max_domains: 'Tracked domains',
  max_workflows: 'Multi-step API checks',
  max_private_locations: 'Private locations',
  max_ai_analyses: 'AI analyses a month',
}

export const limitName = (name: string): string => ACCOUNT_LIMITS[name] ?? name
