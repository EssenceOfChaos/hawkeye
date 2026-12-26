// Imports from other monitoring services (docs/plan-uptimerobot-import.md): the shapes the API returns for a stored import, and small helpers
// the import page uses to show them. Credentials never appear in these shapes: the server keeps them apart from the preview.

const SERVICE_NAMES: Record<string, string> = { uptimerobot: 'UptimeRobot', checkly: 'Checkly' }

/** A service's name from its ID in an import (internal/imports/sources.go). */
export const serviceName = (source: string): string => SERVICE_NAMES[source] ?? source

export type ImportOutcome = 'as_is' | 'changed' | 'ask' | 'cant_move'
export type ImportKind = 'monitor' | 'destination' | 'maintenance_window' | 'status_page'

export interface ImportChange {
  reason?: string
  text: string
}

export interface ImportItem {
  ref: string
  kind: ImportKind
  name: string
  outcome: ImportOutcome
  changes: ImportChange[]
  paused: boolean
}

export interface ImportOption {
  value: string
  label: string
  recommended: boolean
}

export interface ImportQuestion {
  id: string
  reason: string
  about: string[]
  text: string
  options: ImportOption[]
}

export interface ImportNote {
  reason?: string
  text: string
  about?: string[]
}

/**
 * The other service's monthly list price for the person's plan beside the cheapest HawkEye plan that holds the import. The server sets it only
 * when HawkEye costs less, and writes the words (title, text, footnote), so the page and Claude say the same thing.
 */
export interface ImportSavings {
  their_plan: string
  their_monitor_limit: number
  their_monthly_cents: number
  hawkeye_plan: string
  hawkeye_plan_name: string
  hawkeye_monthly_cents: number
  monitors: number
  prices_checked_on: string
  title: string
  text: string
  footnote: string
}

/** Cents as the server writes them in a price comparison: whole dollars when whole ("$9"), with cents otherwise. */
export function dollars(cents: number): string {
  return cents % 100 === 0 ? `$${cents / 100}` : `$${(cents / 100).toFixed(2)}`
}

export interface ImportPreview {
  source: string
  items: ImportItem[]
  questions: ImportQuestion[]
  notes: ImportNote[]
  savings?: ImportSavings
}

export interface ImportResultItem {
  ref: string
  kind: ImportKind
  name: string
  id?: string
  reason?: string
  text?: string
}

export interface ImportResult {
  created: ImportResultItem[]
  existing: ImportResultItem[]
  skipped: ImportResultItem[]
  failed: ImportResultItem[]
  to_do: string[]
  /** Signing secrets of webhook destinations made by this apply, by ref: in the apply's response only, never stored. */
  webhook_secrets?: Record<string, string>
}

export interface StoredImport {
  id: string
  source: string
  preview: ImportPreview
  created_at: string
  expires_at: string
  applied_at: string | null
  result: ImportResult | null
}

const KIND_NAMES: Record<ImportKind, [string, string]> = {
  monitor: ['monitor', 'monitors'],
  destination: ['alert destination', 'alert destinations'],
  maintenance_window: ['maintenance window', 'maintenance windows'],
  status_page: ['status page', 'status pages'],
}

/** The kind's name for n of them ("1 monitor", "2 alert destinations"). */
export function kindLabel(kind: ImportKind, n: number): string {
  const [one, many] = KIND_NAMES[kind] ?? [kind, kind]
  return n === 1 ? one : many
}

/** The preview's items by what happens to them. Items that ask a question are listed with the changed ones: the answer decides them. */
export function sections(p: ImportPreview): { asIs: ImportItem[]; changed: ImportItem[]; cantMove: ImportItem[] } {
  return {
    asIs: p.items.filter((i) => i.outcome === 'as_is'),
    changed: p.items.filter((i) => i.outcome === 'changed' || i.outcome === 'ask'),
    cantMove: p.items.filter((i) => i.outcome === 'cant_move'),
  }
}

/** Each question answered with its recommended option, or its first. */
export function defaultAnswers(p: ImportPreview): Record<string, string> {
  const out: Record<string, string> = {}
  for (const q of p.questions) {
    const pick = q.options.find((o) => o.recommended) ?? q.options[0]
    if (pick) out[q.id] = pick.value
  }
  return out
}

/** Whether a preview can no longer be applied. */
export function expired(st: StoredImport, now: Date): boolean {
  return now.getTime() >= new Date(st.expires_at).getTime()
}

/** The names of the items with these refs, in the preview's order. */
export function namesFor(p: ImportPreview, refs: string[]): string[] {
  const wanted = new Set(refs)
  return p.items.filter((i) => wanted.has(i.ref)).map((i) => i.name)
}
