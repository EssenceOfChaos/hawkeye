import { useEffect, useRef } from 'react'
import { useSignedIn } from '../../auth'
import { inScope, parallax, prefersReducedMotion, rotateScramble } from '../../motion'
import plans from '../../plans.json'

// What the comparison pages (/compare/...) share, besides their components (CompareParts.tsx): HawkEye's plans from plans.json (which
// internal/plans keeps equal to the plans table), number formatting and the hero's motion. Each page keeps its own copy and its competitor's figures.

export type PlanFacts = (typeof plans)[number]

export function plan(code: string): PlanFacts {
  const p = plans.find((x) => x.code === code)
  if (!p) throw new Error(`plans.json has no ${code} plan`)
  return p
}

export const dollars = (cents: number) => `$${(cents / 100).toLocaleString('en-US', { maximumFractionDigits: 0 })}`
export const count = (n: number) => n.toLocaleString('en-US')
export const every = (seconds: number) => (seconds < 60 ? `every ${seconds} seconds` : seconds === 60 ? 'every minute' : `every ${seconds / 60} minutes`)

/**
 * A competitor's "checked on" date (YYYY-MM-DD), as the page prints it: November 28, 2026. Its spaces are non-breaking, so a narrow screen wraps
 * the line before the date rather than splitting it.
 */
export const checkedDate = (iso: string) =>
  new Date(`${iso}T12:00:00Z`).toLocaleDateString('en-US', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' }).replace(/ /g, ' ')

/** Where the call to action goes: sign-up, or the dashboard for someone already signed in. */
export function useCta() {
  const signedIn = useSignedIn()
  return { signedIn, cta: signedIn ? 'Open dashboard' : 'Create Your Free Account', ctaTo: signedIn ? '/dashboard' : '/register' }
}

/**
 * The hero's motion, as on the other product pages: the rotating line and the artwork drifting slower than the page. Skipped for reduced motion.
 * Sections further down fade in as they scroll into view (Reveal).
 */
export function useHeroMotion(phrases: readonly string[]) {
  const rootRef = useRef<HTMLDivElement>(null)
  const heroRef = useRef<HTMLElement>(null)
  const artRef = useRef<HTMLImageElement>(null)
  const scrambleRef = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    if (prefersReducedMotion() || !rootRef.current) return
    return inScope(rootRef.current, (add) => {
      if (scrambleRef.current) add(rotateScramble(scrambleRef.current, [...phrases]))
      if (artRef.current && heroRef.current) parallax(artRef.current, heroRef.current)
    })
  }, [phrases])
  return { rootRef, heroRef, artRef, scrambleRef }
}


export type Mark = 'yes' | 'extra' | 'no'

// "Not listed" and "Not offered" share a mark: a dash, not a cross, because "not listed" only means that company's pages don't mention it.
const NO = /^(Not listed|Not offered|Not included|Coming soon)/
const EXTRA = /^(Paid plan|From |Separate )| on Superior$|\bin the .*module\b|billed per|per [\d,]+ (checks|minutes)/i
const YES = /^(Included|Every plan|Allowed|Unlimited)/

/**
 * The mark beside each cell of a comparison row: included, costs more, or not there. When any cell in the row has one, the row is about having the
 * feature, so an amount beside it ("25 a month") counts as included. Rows of plain facts (prices, sizes) get none. The words always say the same.
 */
export function marks(cells: readonly string[]): (Mark | undefined)[] {
  const own = cells.map((c): Mark | undefined => (NO.test(c) ? 'no' : EXTRA.test(c) ? 'extra' : YES.test(c) ? 'yes' : undefined))
  return own.some(Boolean) ? own.map((m) => m ?? 'yes') : own
}
