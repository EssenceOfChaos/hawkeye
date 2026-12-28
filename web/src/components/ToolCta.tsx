import type { ReactNode } from 'react'
import { Scout } from './Scout'

/**
 * The card that ends a free tool's page, with Scout waving beside the offer. He belongs here and not beside a result, where a cheerful mascot could be
 * read as "your site is fine" (docs/branding.md).
 */
export function ToolCta({ heading, children }: { heading: string; children: ReactNode }) {
  return (
    <section className="card tool-cta" aria-labelledby="tool-cta-h">
      <div className="tool-cta-copy">
        <h2 id="tool-cta-h">{heading}</h2>
        {children}
      </div>
      <Scout pose="wave" size={150} />
    </section>
  )
}
