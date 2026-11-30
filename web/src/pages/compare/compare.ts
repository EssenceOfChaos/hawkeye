import { useEffect, useRef } from 'react'
import { useAuth } from '../../auth'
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
  const { status } = useAuth()
  const signedIn = status === 'authenticated'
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

