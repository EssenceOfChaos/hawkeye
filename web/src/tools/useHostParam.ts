import { useSearchParams } from 'react-router'

/**
 * The `?host=` a free tool page was opened with (the website audit links to each tool this way), to fill in its field. It only fills the
 * field: the visitor still presses the button, so a shared or crawled link never starts a check by itself.
 */
export function useHostParam(): string {
  const [params] = useSearchParams()
  return (params.get('host') ?? '').trim().slice(0, 300)
}

/** A tool page's address with the host filled in. */
export function toolLink(path: string, host: string): string {
  return host ? `${path}?host=${encodeURIComponent(host)}` : path
}
