// The paid plan someone picked on a pricing card before they had an account ("Start with Pro"). It travels through sign-up in the address of the billing
// page (afterLoginPath). Paying needs a verified email address, and the link in that email opens a new tab, so until then the billing page also keeps
// the choice here: the verification page then leads back to it. It follows no one around: it is forgotten once the address is verified, or after a week.
import type { BillingInterval } from './api'

const KEY = 'hawkeye_plan_choice'
const KEEP_MS = 7 * 24 * 60 * 60 * 1000

/** The billing page with this plan ready to pay for. */
export const billingPath = (plan: string, interval: BillingInterval) => `/billing?plan=${encodeURIComponent(plan)}${interval === 'year' ? '&interval=year' : ''}`

// Browser storage can be missing or refuse writes (private windows, blocked site data): the choice is then simply not remembered.
export function rememberPlanChoice(plan: string, interval: BillingInterval) {
  try {
    window.localStorage.setItem(KEY, JSON.stringify({ plan, interval, at: Date.now() }))
  } catch {
    // not remembered
  }
}

/** Where to go on to pay for the remembered plan, or null when there is none. */
export function planChoicePath(): string | null {
  try {
    const c = JSON.parse(window.localStorage.getItem(KEY) ?? 'null') as { plan?: unknown; interval?: unknown; at?: unknown } | null
    if (!c || typeof c.plan !== 'string' || !/^[a-z0-9_-]+$/.test(c.plan) || typeof c.at !== 'number' || Date.now() - c.at > KEEP_MS) return null
    return billingPath(c.plan, c.interval === 'year' ? 'year' : 'month')
  } catch {
    return null
  }
}

export function forgetPlanChoice() {
  try {
    window.localStorage.removeItem(KEY)
  } catch {
    // nothing was remembered
  }
}
