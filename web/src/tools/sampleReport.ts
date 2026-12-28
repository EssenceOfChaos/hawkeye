import type { Level } from './securityReport'

// What the security report page shows before a check: the report for a made-up site. SecurityReportPage.test.tsx checks that a real report with these
// problems has these titles and counts; the details are the server's own words (internal/headercheck).

export const SAMPLE_HOST = 'yoursite.example'
export const SAMPLE_PROBLEMS: { level: Level; title: string; detail: string }[] = [
  { level: 'first', title: `Anyone can send email that looks like it’s from ${SAMPLE_HOST}`, detail: 'There is no DMARC record, so mail servers aren’t told to reject fakes.' },
  { level: 'worth', title: 'No Content Security Policy', detail: 'Missing. A policy limits where scripts and other content can load from, the main defense against cross-site scripting.' },
  { level: 'worth', title: 'Cookies can be sent without encryption', detail: 'Without Secure, a browser also sends these over plain http: session.' },
]
/** How many of the report's lines look good. */
export const SAMPLE_GOOD = 10
