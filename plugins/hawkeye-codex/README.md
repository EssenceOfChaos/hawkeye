# HawkEye plugin for Codex

Set up [HawkEye](https://hawkeye.observer) monitoring from your codebase. Ask Codex to "set up monitoring for this project" and it:

1. reads the repository for your production domain, your cron jobs and scheduled tasks (crontab, GitHub Actions schedules, Kubernetes CronJobs,
   platform crons, in-app schedulers) and your health endpoints;
2. asks HawkEye to look at your live site and suggest monitors (home page, health endpoint, API subdomain, email records);
3. shows you one plan and waits for your approval;
4. creates the monitors, including a heartbeat for each job;
5. adds a ping to the end of each job, reading the private ping address from an environment variable or CI secret (never committed), and tells you
   which ones to set.

Nothing is created and no file is changed before you approve. Your code stays on your machine: HawkEye only receives the monitors you approve.

## Install

```bash
codex plugin marketplace add EssenceOfChaos/hawkeye
codex plugin add hawkeye@hawkeye
codex mcp login hawkeye
```

The last command opens HawkEye's sign-in page in your browser. Choose the organization and **Read and make changes** (read and write access can add
monitors on every plan, including Free), and confirm with your two-factor code if you use one. Then start a new Codex session. `codex mcp list` shows
whether you're signed in. You can disconnect Codex at any time from your HawkEye account.

Signing in uses port 47831 on your machine for the browser to hand the sign-in back to Codex, so it must be free while you sign in.

### With an API key instead

To connect without signing in (for example on a server), add HawkEye's MCP server to `~/.codex/config.toml` with a key from
https://hawkeye.observer/api-keys in an environment variable:

```toml
[mcp_servers.hawkeye]
url = "https://hawkeye.observer/mcp"
bearer_token_env_var = "HAWKEYE_API_KEY"
```

## What's included

- **MCP server:** HawkEye's tools, described below. What a key can change depends on its access and your plan; see
  https://hawkeye.observer/docs/codex.

## What the MCP server's tools can do

Reading (no changes): account overview, monitors, uptime, incidents, status pages, maintenance windows, suggesting monitors for a domain
(HawkEye looks at that site from outside to suggest them), and the page and preview of an import from UptimeRobot or Checkly (`start_import`, `get_import_preview`).

Changing things, with a **Read and write** key:

- **Create monitors** (`create_monitor`, `create_workflow`): HawkEye starts sending requests to the addresses you give, on a schedule, and
  alerts your team's alert recipients when they fail. Every plan.
- **Send test requests** (`test_workflow`): runs a multi-step API check once, now, against your API. Steps that use POST, PUT, PATCH or DELETE
  can change data there, so check them first. Paid plans.
- **Pause and resume monitors** (`pause_monitors`, `resume_monitors`): stops or restarts checks and alerts. Paid plans.
- **Publish incident updates** (`post_incident_update`): posts text that anyone can read on your public status pages. The organization's owner,
  on paid plans.
- **Delete incident updates** (`delete_incident_update`): removes them from the status pages. The owner, on paid plans.
- **Schedule and delete maintenance windows** (`schedule_maintenance`, `delete_maintenance_window`): quiets alerts for a time and shows the
  maintenance on status pages. The owner, on paid plans.
- **Apply an import from UptimeRobot or Checkly** (`apply_import`): creates the monitors, alert destinations, maintenance windows and status pages (unpublished)
  in a preview read on HawkEye's import page, with the answers you give to its questions. New alert destinations get HawkEye's usual test
  message, and new email addresses a confirmation link. Every plan; the parts other than monitors need the organization's owner.

Apart from those test messages and confirmation links, no tool sends email or messages of its own, makes payments, or changes billing, API keys, team members or who has access. A **Read only** key
can only read.

## License

This plugin (the files in this folder) is available under the [MIT License](LICENSE). The license covers the plugin only, not the HawkEye
application or the rest of this repository, and it does not cover the HawkEye name or logo.
