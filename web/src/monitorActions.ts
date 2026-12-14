import type { Plan } from './api'

/** Whether an action in a monitor's ⋯ menu (components/MonitorActions.tsx) is offered; `reason` says why not, shown under it. */
export interface Allowed { ok: boolean; reason?: string }

/** Who may start maintenance from the menu: the owner, on a plan with maintenance windows (Pro and Agency). */
export function maintenanceAllowed(plan: Plan | undefined, role: string | undefined): Allowed & { upgrade?: boolean } {
  if (role !== 'owner') return { ok: false, reason: 'Only the owner can start maintenance' }
  if (plan && !plan.maintenance_enabled) return { ok: false, upgrade: true }
  return { ok: true }
}

