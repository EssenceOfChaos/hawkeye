import { CheckIcon, XMarkIcon } from '@heroicons/react/24/outline'
import type { ReactNode } from 'react'

const COVERS: Record<string, ReactNode> = {
  '/blog/cron-job-not-running': (
    <span className="cover-log">
      <span><i>01:00</i> cleanup.sh <CheckIcon /></span>
      <span className="cover-missing"><i>02:00</i> backup.sh <XMarkIcon /></span>
      <span><i>03:00</i> report.sh <CheckIcon /></span>
    </span>
  ),
  '/blog/what-is-a-cron-expression': (
    <span className="cover-cron">
      {[['30', 'minute'], ['8', 'hour'], ['*', 'day'], ['*', 'month'], ['1-5', 'weekday']].map(([value, name]) => <span key={name}><b>{value}</b>{name}</span>)}
    </span>
  ),
  '/blog/the-backup-warning-nobody-saw': (
    <span className="cover-nights">
      {['M', 'T', 'W', 'T', 'F', 'S', 'S'].map((day, i) => <span key={i} className={i === 5 ? 'cover-missing' : undefined}>{i === 5 ? <XMarkIcon /> : <CheckIcon />}{day}</span>)}
    </span>
  ),
}

/** A post's picture on the blog's list: a small drawing of its subject. The title beside it says the same, so screen readers skip it. */
export function PostCover({ path }: { path: string }) {
  return <div className="post-cover" aria-hidden="true">{COVERS[path]}</div>
}
