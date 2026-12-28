import { ExclamationTriangleIcon, InformationCircleIcon } from '@heroicons/react/24/outline'
import type { ReactNode } from 'react'

/** A paragraph of a docs article set apart, so that people who skim still see it. `warn` is for something that costs them if they miss it. Use sparingly. */
export function Callout({ warn = false, children }: { warn?: boolean; children: ReactNode }) {
  const Icon = warn ? ExclamationTriangleIcon : InformationCircleIcon
  return (
    <div className={warn ? 'docs-callout docs-callout-warn' : 'docs-callout'} role="note">
      <Icon aria-hidden="true" />
      <p>{children}</p>
    </div>
  )
}
