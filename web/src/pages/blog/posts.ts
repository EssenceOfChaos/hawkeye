import type { ReactNode } from 'react'
import { BackupWarning, CronJobNotRunning, WhatIsACronExpression } from './postBodies'

/** The words of each post, by its path in BLOG_POSTS (src/blogPosts.ts). */
export const POST_BODIES: Readonly<Record<string, () => ReactNode>> = {
  '/blog/cron-job-not-running': CronJobNotRunning,
  '/blog/what-is-a-cron-expression': WhatIsACronExpression,
  '/blog/the-backup-warning-nobody-saw': BackupWarning,
}
