import { useCallback, useEffect, useRef, useState, type RefObject } from 'react'
import { api, ApiError, type Plan } from './api'
import plansJson from './plans.json'

const BUILT_IN_PLANS: Plan[] = plansJson

/**
 * For a load that can start again before the last one finishes (a filter, search or page changes while a request is in flight). Call the returned
 * function at the start of each load, and check what it gives back after every await: only the newest load may set state, so a slow, older response
 * never replaces a newer one.
 */
export function useLatestRequest(): () => () => boolean {
  const seq = useRef(0)
  return useCallback(() => {
    const id = ++seq.current
    return () => id === seq.current
  }, [])
}

/**
 * Closes a menu or popover: calls `onClose` when the person presses Escape (`viaKeyboard` is true, so the caller can return focus to the button that opened
 * it) or clicks or taps anywhere outside `ref`. Does nothing while it is closed.
 */
export function useDismiss(ref: RefObject<HTMLElement | null>, open: boolean, onClose: (viaKeyboard: boolean) => void): void {
  useEffect(() => {
    if (!open) return
    const outside = (e: MouseEvent | TouchEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) onClose(false)
    }
    const escape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose(true)
    }
    document.addEventListener('mousedown', outside)
    document.addEventListener('touchstart', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('mousedown', outside)
      document.removeEventListener('touchstart', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [ref, open, onClose])
}

interface State<T> {
  data: T | null
  loading: boolean
  error: ApiError | null
}

/**
 * GETs `path` whenever it changes. The previous data stays in place while the next request is in flight
 * (`loading` is true), so charts dim instead of flashing to a skeleton. Pass null to skip.
 */
export function useApi<T>(path: string | null): State<T> {
  const [state, setState] = useState<State<T>>({ data: null, loading: path !== null, error: null })
  const seq = useRef(0)

  useEffect(() => {
    if (path === null) return
    const id = ++seq.current
    // oxlint-disable-next-line react/set-state-in-effect -- deliberate: marks the previous data as loading the moment the path changes, so charts dim instead of flashing
    setState((s) => ({ ...s, loading: true }))
    api<T>('GET', path)
      .then((data) => {
        if (id === seq.current) setState({ data, loading: false, error: null })
      })
      .catch((e: unknown) => {
        if (id !== seq.current) return
        const error = e instanceof ApiError ? e : new ApiError(0, 'NETWORK', 'Could not reach the server.')
        setState((s) => ({ data: s.data, loading: false, error }))
      })
  }, [path])

  return state
}

/**
 * The public plan list and whether paid checkout (and yearly billing) is switched on. Shared by the landing pages.
 *
 * It starts from plans.json, the copy of the plans table built into the site (internal/plans keeps them equal), with checkout on as in production, so
 * the first render, and the prerendered HTML crawlers read, already has the real plans instead of a loading skeleton. GET /plans then replaces it with
 * what this installation sells (a self-hosted one without Stripe switches checkout off); if it can't be reached, the built-in list stays.
 */
export function usePlans() {
  const [plans, setPlans] = useState<Plan[]>(BUILT_IN_PLANS)
  const [billingEnabled, setBillingEnabled] = useState(true)
  const [annualEnabled, setAnnualEnabled] = useState(() => BUILT_IN_PLANS.some((p) => p.annual_price_cents))
  useEffect(() => {
    let canceled = false
    api<{ plans: Plan[]; billing_enabled?: boolean; annual_billing_enabled?: boolean }>('GET', '/plans')
      .then((r) => {
        if (canceled || !Array.isArray(r.plans) || r.plans.length === 0) return
        setPlans(r.plans)
        setBillingEnabled(Boolean(r.billing_enabled))
        setAnnualEnabled(Boolean(r.annual_billing_enabled))
      })
      .catch(() => {}) // the built-in plans stay
    return () => {
      canceled = true
    }
  }, [])
  return { plans, billingEnabled, annualEnabled }
}
