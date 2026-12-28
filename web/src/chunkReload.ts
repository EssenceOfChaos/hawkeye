import { lazy, type ComponentType } from 'react'

const KEY = 'hawkeye:reloaded-for-new-build-at'
const COOLDOWN_MS = 30_000

/**
 * Every deploy renames the app's script files (their names contain a content hash) and removes the old ones. A tab opened before a deploy still asks for
 * the old names, gets a 404, and the page it was loading never appears. Reloading fetches the new index.html and so the new names.
 *
 * Reloads at most once per 30 seconds: if the files are still missing after a reload, something else is wrong and looping would only hide it. Returns
 * whether a reload was started. Without session storage there is no way to tell a first failure from a repeat, so it never reloads then.
 */
export function reloadForNewBuild(now: () => number = Date.now): boolean {
  try {
    if (now() - Number(sessionStorage.getItem(KEY) ?? 0) < COOLDOWN_MS) return false
    sessionStorage.setItem(KEY, String(now()))
  } catch {
    return false
  }
  window.location.reload()
  return true
}

let optional = 0

/**
 * Fetches a script the page works without, such as an animation: undefined when it can't be fetched. It never reloads the page for it, which would throw
 * away what the visitor was doing.
 */
export async function loadOptional<M>(factory: () => Promise<M>): Promise<M | undefined> {
  optional++
  try {
    return await factory()
  } catch {
    return undefined
  } finally {
    optional--
  }
}

/**
 * Vite fires `vite:preloadError` when a script the page asked for cannot be fetched (typically: a deploy replaced it). Reload once for the new build instead
 * of erroring, unless the page can do without that script. A page's own script that fails meanwhile still reloads, through lazyWithReload.
 */
export function onPreloadError(event: Event) {
  if (optional === 0 && reloadForNewBuild()) event.preventDefault()
}

/**
 * lazyWithReload for a module's named export: `lazyNamed(() => import('./pages/AboutPage'), 'AboutPage')`. Several pages can share one module (and so
 * one chunk): each names its own export.
 */
export function lazyNamed<M extends Record<K, ComponentType>, K extends keyof M & string>(factory: () => Promise<M>, name: K) {
  return lazyWithReload(() => factory().then((m) => ({ default: m[name] })))
}

/** React.lazy that survives a deploy: if the file cannot be fetched, reload once to pick up the new build; if that does not help, fail loudly (ErrorBoundary). */
export function lazyWithReload<C extends ComponentType<any>>(factory: () => Promise<{ default: C }>) {
  return lazy(async () => {
    try {
      return await factory()
    } catch (err) {
      if (reloadForNewBuild()) return new Promise<never>(() => {}) // the page is reloading; keep showing the loading ring until it does
      throw err
    }
  })
}
