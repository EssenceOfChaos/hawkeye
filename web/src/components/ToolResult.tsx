import { useEffect, useRef, type ReactNode } from 'react'

/**
 * The place beside a free tool's form where its sample, its progress and then its result appear (ToolShell's `result`). Only `announcement` is read out as
 * it changes, not the whole report. On a phone the place is below the form: it is brought into view when a check starts, and nothing moves when it is
 * already visible.
 */
export function ToolResult({ busy, announcement, children }: { busy: boolean; announcement: string; children: ReactNode }) {
  const place = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (busy) place.current?.scrollIntoView?.({ block: 'nearest' })
  }, [busy])
  return (
    <>
      <p role="status" className="sr-only">{announcement}</p>
      <div ref={place}>{children}</div>
    </>
  )
}

/** What a result looks like, for a made-up site, until a check starts. It has no headings, so nothing in it reads as the page's own content. */
export function ToolSample({ caption, children }: { caption: string; children: ReactNode }) {
  return (
    <figure className="tool-sample" aria-labelledby="tool-sample-h">
      {children}
      <figcaption id="tool-sample-h">{caption}</figcaption>
    </figure>
  )
}

/** While a tool makes its one request. */
export function ToolBusy({ host, doing }: { host: string; doing: string }) {
  return (
    <section className="card tool-report" aria-labelledby="tool-busy-h">
      <h2 id="tool-busy-h">Checking {host}…</h2>
      <ul className="scan-steps">
        <li className="scan-step"><span className="scan-mark" aria-hidden="true" /><span>{doing}</span></li>
      </ul>
    </section>
  )
}
