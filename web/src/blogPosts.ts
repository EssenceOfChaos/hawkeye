// The blog's posts, in the order /blog lists them. This is what the list, the post pages (src/pages/blog) and seo.ts share; the words of each post are
// in src/pages/blog/postBodies.tsx. No imports: the build reads this file through seo.ts.
// To publish one: add it here, its body, a route in App.tsx, the @app pattern in deploy/Caddyfile, its preview image (scripts/prepare_share_images.py)
// and llms.txt. The repository is public, so an unpublished post stays in blog-drafts/ (web/CLAUDE.md).

export interface BlogPost {
  path: string
  /** The page's only main heading. */
  title: string
  /** The title in search results, at most 60 characters. */
  searchTitle: string
  /** For search results and link previews, at most 160 characters. */
  description: string
  /** On the blog's list and under the post's heading: one or two short sentences. */
  summary: string
  topic: string
  /** YYYY-MM-DD. */
  published: string
  /** Set it when a published post changes in a way readers should know about. */
  updated?: string
  /** Reading time at 200 words a minute; a test compares it with the post. */
  minutes: number
  image: string
}

export const BLOG_POSTS: readonly BlogPost[] = [
  {
    path: '/blog/error-522',
    title: 'Error 522: what it means and how to fix it',
    searchTitle: 'Error 522: Connection Timed Out, How to Fix It | HawkEye',
    description: 'Error 522 means Cloudflare tried to reach your server and got no reply in time. Find out if it’s the address, the firewall or the load, then fix it.',
    summary: 'Cloudflare tried to reach your server and heard nothing back. Four checks tell you why. Covers error 521 too.',
    topic: 'Website errors',
    published: '2026-12-29',
    minutes: 5,
    image: '/share/blog-error-522.jpg',
  },
  {
    path: '/blog/err-too-many-redirects',
    title: 'ERR_TOO_MANY_REDIRECTS: what it means and how to fix it',
    searchTitle: 'ERR_TOO_MANY_REDIRECTS: How to Fix the Loop | HawkEye',
    description: 'Your browser was sent in circles and gave up. See the loop with one command, then fix the usual causes in Cloudflare, WordPress or your server.',
    summary: 'Two settings disagree, and visitors go in circles. One command shows you the loop, and which one to change.',
    topic: 'Website errors',
    published: '2026-12-29',
    minutes: 4,
    image: '/share/blog-err-too-many-redirects.jpg',
  },
  {
    path: '/blog/crontab-every-5-minutes',
    title: 'Crontab every 5 minutes, every hour and other common intervals',
    searchTitle: 'Crontab Every 5 Minutes, Every Hour and More | HawkEye',
    description: 'Copy the crontab line for every 5, 10, 15 or 30 minutes, every hour or every 2 hours, and see how to write the intervals cron can’t do in one line.',
    summary: 'Copy the line you need, including the ones cron can’t do by itself: every 90 minutes, every 30 seconds and every other week.',
    topic: 'Cron basics',
    published: '2026-12-28',
    minutes: 3,
    image: '/share/blog-crontab-every-5-minutes.jpg',
  },
  {
    path: '/blog/error-520',
    title: 'Error 520: what it means and how to fix it',
    searchTitle: 'Error Code 520: What It Means and How to Fix It | HawkEye',
    description: 'Error 520 means your server answered Cloudflare with nothing, or with something it couldn’t read. Find the cause in three checks, then fix it.',
    summary: 'Cloudflare reached your server but couldn’t use the answer. Three checks tell you where to look.',
    topic: 'Website errors',
    published: '2026-12-28',
    minutes: 4,
    image: '/share/blog-error-520.jpg',
  },
  {
    path: '/blog/err-cert-date-invalid',
    title: 'NET::ERR_CERT_DATE_INVALID: what it means and how to fix it',
    searchTitle: 'NET::ERR_CERT_DATE_INVALID: How to Fix It | HawkEye',
    description: 'This error means a website’s certificate has expired, or your device’s clock is wrong. How to tell which one it is, and how to fix each.',
    summary: 'Either the site’s certificate has expired or your clock is wrong. Here’s how to tell, and how to fix each.',
    topic: 'Website errors',
    published: '2026-12-28',
    minutes: 3,
    image: '/share/blog-err-cert-date-invalid.jpg',
  },
  {
    path: '/blog/cron-job-not-running',
    title: 'Cron job not running? How to find out why',
    searchTitle: 'Cron Job Not Running? How to Find Out Why | HawkEye',
    description: 'Crontab not working? Check the log to see whether cron started your job, then follow the right half of this list to the cause and the fix.',
    summary: 'One look at the log tells you whether cron started your job. That rules out half the possible causes at once.',
    topic: 'Troubleshooting',
    published: '2026-12-28',
    minutes: 4,
    image: '/share/blog-cron-job-not-running.jpg',
  },
  {
    path: '/blog/what-is-a-cron-expression',
    title: 'What is a cron expression? Every field, with a practical example',
    searchTitle: 'What Is a Cron Expression? Format and Examples | HawkEye',
    description: 'A cron expression is five fields that tell a job when to run. Learn to read each one, with a worked example and the mistakes that catch people out.',
    summary: 'Five fields decide when a job runs. Learn to read each one, and avoid the mistakes that look right but aren’t.',
    topic: 'Cron basics',
    published: '2026-12-28',
    minutes: 4,
    image: '/share/blog-what-is-a-cron-expression.jpg',
  },
  {
    path: '/blog/the-backup-warning-nobody-saw',
    title: 'The backup warning nobody saw',
    searchTitle: 'The Backup Warning Nobody Saw | HawkEye Blog',
    description: 'Our nightly backup could fail without telling anyone. How we found out, how we fixed it, and how to check yours.',
    summary: 'Our own nightly backup could fail without telling anyone. How we found out, and how to check yours.',
    topic: 'Running HawkEye',
    published: '2026-12-28',
    minutes: 3,
    image: '/share/blog-the-backup-warning-nobody-saw.jpg',
  },
]
