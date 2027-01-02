import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { api, ApiError, type Monitor } from './api'

/** The most monitors GET /monitors returns at once. */
const PAGE = 100

/** Every monitor of the organization, newest first: an account can have a thousand, and a page that stopped at the first hundred would hide the rest. */
export async function allMonitors(): Promise<Monitor[]> {
  const load = (offset: number) => api<{ monitors: Monitor[]; total?: number }>('GET', `/monitors?limit=${PAGE}${offset > 0 ? `&offset=${offset}` : ''}`)
  const first = await load(0)
  const offsets: number[] = []
  for (let at = PAGE; at < (first.total ?? 0); at += PAGE) offsets.push(at)
  const rest = await Promise.all(offsets.map(load))
  // A monitor added meanwhile moves the others along, so one can be on two pages.
  return [...new Map([first, ...rest].flatMap((p) => p.monitors).map((m) => [m.id, m])).values()]
}

/** allMonitors for a page that only reads them. */
export function useAllMonitors(): { data: Monitor[] | null; error: ApiError | null } {
  const [state, setState] = useState<{ data: Monitor[] | null; error: ApiError | null }>({ data: null, error: null })
  useEffect(() => {
    let left = false
    allMonitors()
      .then((data) => { if (!left) setState({ data, error: null }) })
      .catch((e: unknown) => { if (!left) setState({ data: null, error: e instanceof ApiError ? e : new ApiError(0, 'NETWORK', 'Could not reach the server.') }) })
    return () => { left = true }
  }, [])
  return state
}

/** More monitors than this, and a list of them gets a box to find one by name. */
const FILTER_FROM = 20

/** The monitors to list and, for a long list, the box that narrows them by name. */
export function useMonitorFilter(monitors: Monitor[]): { shown: Monitor[]; box: ReactNode } {
  const [query, setQuery] = useState('')
  const q = query.trim().toLowerCase()
  const shown = useMemo(() => (q ? monitors.filter((m) => m.name.toLowerCase().includes(q)) : monitors), [monitors, q])
  if (monitors.length <= FILTER_FROM) return { shown: monitors, box: null }
  return {
    shown,
    box: (
      <div className="monitor-find">
        <input type="search" aria-label="Find a monitor by name" placeholder={`Find one of ${monitors.length.toLocaleString('en-US')} monitors`} value={query}
          onChange={(e) => setQuery(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') e.preventDefault() }} />
        {q && <small className="hint" role="status">{shown.length === 0 ? 'No monitor has that in its name.' : `${shown.length.toLocaleString('en-US')} found`}</small>}
      </div>
    ),
  }
}
