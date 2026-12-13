// What the milestone share cards say (docs/plan-share-milestones.md): the card's heading and sentence, the posts for X and Telegram, and their links.
// The server decides which milestone a person sees and records that they saw it; this file only words it.
import type { Milestone } from './api'
import { SITE_URL, X_HANDLE } from './seo'

export type Network = 'x' | 'telegram'

/** A card's words: its heading and sentence in the app, and the post for each network (without the link). */
export interface ShareCopy {
  heading: string
  sentence: string
  posts: Record<Network, string>
}

const lines = (...l: string[]) => l.join('\n\n')

/** An outage's length as a post gives it: "under a minute", "14 minutes", "2 hours", "1 hour and 5 minutes". */
export function outageLength(seconds: number): string {
  const plural = (n: number, unit: string) => `${n} ${unit}${n === 1 ? '' : 's'}`
  if (seconds < 60) return 'under a minute'
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return plural(minutes, 'minute')
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  return m === 0 ? plural(h, 'hour') : `${plural(h, 'hour')} and ${plural(m, 'minute')}`
}

/** An uptime figure as measured (already truncated by the server, never rounded up): 100, 99.99, 99.995. */
export function uptimeFigure(percent: number): string {
  return `${Number(percent.toFixed(3))}%`
}

/**
 * The words for a milestone, or null for a kind this version of the app doesn't know (it then shows no card). X posts stay short and tag
 * HawkEye's account so the post reaches it; Telegram has room for more and names HawkEye instead (an X handle means nothing there).
 */
export function milestoneCopy(m: Milestone): ShareCopy | null {
  switch (m.kind) {
    case 'first_monitor':
      return {
        heading: 'Your first monitor is live 🎉',
        sentence: 'Know someone who’d like to hear about an outage before their users do? Tell them about HawkEye.',
        posts: {
          x: lines('One less thing to worry about. 👀', `I’ve just set up uptime monitoring for my website with ${X_HANDLE}.`,
            'Now I’ll know if something goes down before my users do.', 'What are you using to keep an eye on your projects?'),
          telegram: lines('🚀 Just set up my first monitor with HawkEye!',
            'It now checks my website around the clock, so I’ll catch downtime and errors before they become a problem.',
            'No more relying on customers to tell me something is broken. 👀',
            'If you’re building websites, APIs, or running online services, it’s worth checking out.'),
        },
      }
    case 'days_30':
      return {
        heading: '30 days of monitoring 📅',
        sentence: 'HawkEye has checked your sites around the clock for a month. Know someone who’d find it useful?',
        posts: {
          x: lines(`30 days of uptime monitoring with ${X_HANDLE}. ✅`, 'Every check runs around the clock, so I hear about problems before my users do.',
            'What do you use to keep an eye on your projects?'),
          telegram: lines('📅 One month of monitoring with HawkEye!',
            'It has checked my website around the clock for 30 days, so I know I’ll hear about downtime before my users do.',
            'If you run websites, APIs or online services, it’s worth a look.'),
        },
      }
    case 'days_100':
      return {
        heading: '100 days of monitoring 💯',
        sentence: 'Over three months of checks around the clock. Know someone who’d find HawkEye useful?',
        posts: {
          x: lines(`💯 100 days of monitoring with ${X_HANDLE}.`, 'Still checking around the clock, still the first to know when something breaks.'),
          telegram: lines('💯 100 days with HawkEye!', 'It has watched my website around the clock for over three months. One less thing to worry about.',
            'If you’re building websites, APIs or online services, it’s worth checking out.'),
        },
      }
    case 'uptime': {
      const figure = uptimeFigure(Number(m.detail.percent))
      return {
        heading: `${figure} uptime over 30 days 📈`,
        sentence: 'Measured from the outside, the way your users see it. Worth showing off?',
        posts: {
          x: lines(`📈 ${figure} uptime over the last 30 days, measured from the outside by ${X_HANDLE}.`,
            'Proof beats promises. How do you track your uptime?'),
          telegram: lines(`📈 ${figure} uptime over the last 30 days!`,
            'Measured by HawkEye from outside my own servers, so it’s what my users actually saw.',
            'If you want real numbers for your own sites, it’s worth a look.'),
        },
      }
    }
    case 'first_incident_resolved': {
      const seconds = Number(m.detail.seconds)
      const back = Number.isFinite(seconds) ? `, and it was back up in ${outageLength(seconds)}` : ''
      return {
        heading: 'Outage caught and fixed ⚡',
        sentence: `HawkEye caught your first outage${back}. A good story to share?`,
        posts: {
          x: lines(`My site went down. ${X_HANDLE} caught it and alerted me${back}.`, 'Glad I found out before my users did. 👀'),
          telegram: lines('⚡ My site had its first outage since I started monitoring.',
            `HawkEye caught it and alerted me${back}. That’s why I monitor.`,
            'If you run anything online, don’t wait for customers to tell you it’s down.'),
        },
      }
    }
  }
  return null
}

/** The link a post carries: the home page, tagged so signups from it show up in analytics (src/analytics.ts keeps utm_* tags). */
export function shareURL(kind: string, network: Network): string {
  return `${SITE_URL}/?utm_source=${network}&utm_medium=social&utm_campaign=milestone_${kind}`
}

/** The two share addresses. Both open the network's own compose screen: nothing is posted until the person sends it there. */
export function shareLinks(m: Milestone, copy: ShareCopy): Record<Network, string> {
  return {
    x: `https://x.com/intent/post?text=${encodeURIComponent(`${copy.posts.x}\n\n🔗 ${shareURL(m.kind, 'x')}`)}`,
    telegram: `https://t.me/share/url?url=${encodeURIComponent(shareURL(m.kind, 'telegram'))}&text=${encodeURIComponent(copy.posts.telegram)}`,
  }
}
