// How to start a private location's agent (docs/plan-private-locations.md), for the Private locations page.

/** The agent's image and its downloads (.github/workflows/agent-release.yml publishes both, signed). */
export const AGENT_IMAGE = 'ghcr.io/essenceofchaos/hawkeye-agent:latest'
export const AGENT_DOWNLOADS = 'https://github.com/EssenceOfChaos/hawkeye/releases?q=agent&expanded=true'
/** The agent's default HawkEye address: a server elsewhere (development, a staging copy) has to be named. */
const DEFAULT_URL = 'https://hawkeye.observer'

/** The docker run line for a new key, naming this server only when it isn't the agent's default. */
export function dockerRun(key: string, origin: string): string {
  const url = origin === DEFAULT_URL ? '' : `  -e HAWKEYE_URL=${origin} \\\n`
  return `docker run -d --name hawkeye-agent --restart unless-stopped \\\n  -e HAWKEYE_AGENT_KEY=${key} \\\n${url}  ${AGENT_IMAGE}`
}
