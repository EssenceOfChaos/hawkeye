import type { Tone, Verdict } from './audit'
import { readCname } from './cnameReport'
import { explain, parseCron } from './cron'
import { estimateDowntimeCost } from './downtimeCost'
import { SAMPLE_AUDIT, SAMPLE_CNAME, SAMPLE_DNS, SAMPLE_SITE } from './sampleChecks'
import { SAMPLE_PROBLEMS } from './sampleReport'
import { allowedDowntimeSeconds, formatDuration } from './sla'
import { txtPurpose } from './txtRecords'
import type { Outcome } from './useSiteAudit'

/** What a tool answers, in a few words: how it came out (`tone`) or what was asked (`input`), then the answer. */
export interface ToolExample {
  tone?: Tone
  input?: string
  answer: string
}

// The tools index shows one on each card. They are worked out by the tools' own code from the made-up site in sampleChecks.ts, the one the sample audit
// at the top of the page is about, so an example can't say something the tool wouldn't.

const outcomes = Object.values(SAMPLE_AUDIT.outcomes)
const verdict = (o?: Outcome): Verdict => {
  if (o?.state !== 'done') throw new Error('The sample audit has every check answered.')
  return o.verdict
}
const headline = (o?: Outcome): ToolExample => ({ tone: verdict(o).tone, answer: verdict(o).headline })
const first = (type: string) => SAMPLE_DNS.sections.find((s) => s.type === type)!.records[0].value

function alias(): ToolExample {
  const c = readCname(SAMPLE_CNAME)
  return { input: SAMPLE_CNAME.host, answer: c.kind === 'alias' ? `points to ${c.target}` : '' }
}

function schedule(input: string): ToolExample {
  const parsed = parseCron(input)
  return { input, answer: parsed.ok ? explain(parsed.cron).sentence : '' }
}

function cost(): ToolExample {
  const { total } = estimateDowntimeCost({ dailyRevenue: 5000, businessHours: 24, outageHours: 1.5, percentAffected: 100, otherCostPerHour: 0, outagesPerYear: 1 })
  return { input: '90 minutes', answer: `$${Math.round(total).toLocaleString('en-US')} at risk` }
}

export const TOOL_EXAMPLES = {
  audit: { tone: 'warn', answer: `${outcomes.filter((o) => verdict(o).tone === 'good').length} of ${outcomes.length} checks look good` },
  security: { tone: 'bad', answer: `${SAMPLE_PROBLEMS.length} things to fix` },
  site: { tone: verdict(SAMPLE_AUDIT.outcomes.site).tone, answer: `Up, status ${SAMPLE_SITE.status_code} in ${SAMPLE_SITE.response_time_ms} ms` },
  ssl: headline(SAMPLE_AUDIT.outcomes.ssl),
  headers: headline(SAMPLE_AUDIT.outcomes.headers),
  dns: { input: 'A record', answer: first('A') },
  cname: alias(),
  txt: { input: 'v=spf1 …', answer: `${txtPurpose(first('TXT'), SAMPLE_DNS.host).label}: who may send its email` },
  domain: headline(SAMPLE_AUDIT.outcomes.domain),
  cron: schedule('0 9 * * 1-5'),
  sla: { input: '99.9%', answer: `${formatDuration(allowedDowntimeSeconds(99.9, 'month'))} of downtime a month` },
  cost: cost(),
} satisfies Record<string, ToolExample>
