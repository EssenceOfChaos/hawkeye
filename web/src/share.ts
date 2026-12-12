// The one-time invitation to share HawkEye after an organization's first monitor: its text, its links, and whether this browser has seen it.
import { SITE_URL, SOCIAL_PROFILES } from './seo'

/** Set once the prompt has been shown, so a browser sees it only once, even if the organization deletes its monitors and starts again. */
const SEEN_KEY = 'hawkeye_share_prompt_seen'

/** HawkEye's handle on X, taken from the profile the site footer links to so the two can't drift apart. */
export const X_HANDLE = (SOCIAL_PROFILES.find((p) => p.startsWith('https://x.com/')) ?? 'https://x.com/HawkEyeOnX').slice('https://x.com/'.length)

const LINK = SITE_URL

/**
 * The post, without the link. X keeps to a short post and tags HawkEye's account so the post reaches it. Telegram has room for more and names
 * HawkEye instead (an X handle means nothing there); Telegram adds the link itself.
 */
export function shareText(network: 'x' | 'telegram'): string {
  if (network === 'telegram') {
    return [
      '🚀 Just set up my first monitor with HawkEye!',
      'It now checks my website around the clock, so I’ll catch downtime and errors before they become a problem.',
      'No more relying on customers to tell me something is broken. 👀',
      'If you’re building websites, APIs, or running online services, it’s worth checking out.',
    ].join('\n\n')
  }
  return [
    'One less thing to worry about. 👀',
    `I’ve just set up uptime monitoring for my website with @${X_HANDLE}.`,
    'Now I’ll know if something goes down before my users do.',
    'What are you using to keep an eye on your projects?',
  ].join('\n\n')
}

/** The two share addresses. Both open the network's own compose screen: nothing is posted until the person sends it there. */
export function shareLinks() {
  return {
    x: `https://x.com/intent/post?text=${encodeURIComponent(`${shareText('x')}\n\n🔗 ${LINK}`)}`,
    telegram: `https://t.me/share/url?url=${encodeURIComponent(LINK)}&text=${encodeURIComponent(shareText('telegram'))}`,
  }
}

function storage(): Storage | null {
  try {
    return window.localStorage
  } catch {
    return null
  }
}

/** Whether this browser has already been shown the prompt (true when storage is blocked, so it never nags on every visit). */
export function sharePromptSeen(): boolean {
  const s = storage()
  if (!s) return true
  try {
    return s.getItem(SEEN_KEY) === '1'
  } catch {
    return true
  }
}

export function markSharePromptSeen() {
  try {
    storage()?.setItem(SEEN_KEY, '1')
  } catch {
    // Storage full or blocked: at worst the prompt could show once more.
  }
}
