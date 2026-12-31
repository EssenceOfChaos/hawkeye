import type { ReactNode } from 'react'
import { BackupWarning, CronJobNotRunning, CrontabIntervals, ErrCertDateInvalid, Error520, Error522, ErrTooManyRedirects, PostQuantum, WhatIsACronExpression, WhatIsMttr } from './postBodies'

/** The words of each post, by its path in BLOG_POSTS (src/blogPosts.ts). */
export const POST_BODIES: Readonly<Record<string, () => ReactNode>> = {
  '/blog/post-quantum-cryptography': PostQuantum,
  '/blog/what-is-mttr': WhatIsMttr,
  '/blog/error-522': Error522,
  '/blog/err-too-many-redirects': ErrTooManyRedirects,
  '/blog/crontab-every-5-minutes': CrontabIntervals,
  '/blog/error-520': Error520,
  '/blog/err-cert-date-invalid': ErrCertDateInvalid,
  '/blog/cron-job-not-running': CronJobNotRunning,
  '/blog/what-is-a-cron-expression': WhatIsACronExpression,
  '/blog/the-backup-warning-nobody-saw': BackupWarning,
}
