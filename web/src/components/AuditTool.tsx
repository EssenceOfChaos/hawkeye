import { useState } from 'react'
import { Link } from 'react-router'
import { SAMPLE_AUDIT } from '../tools/sampleChecks'
import { siteHost } from '../tools/securityReport'
import { toolLink, useHostParam } from '../tools/useHostParam'
import { attentionFirst, AUDIT_PARTS, type Outcomes, type SiteAudit } from '../tools/useSiteAudit'
import { useToolUse } from '../tools/useToolTracking'
import { Alert } from './Alert'
import { AuditPart } from './AuditPart'
import { Field } from './Field'
import { ReorderList } from './ReorderList'
import { ToolResult, ToolSample } from './ToolResult'

/** One segment for each check, filled in as it answers, in the order of the lines below it. */
function Progress({ parts, outcomes }: { parts: readonly (typeof AUDIT_PARTS)[number][]; outcomes: Outcomes }) {
  return (
    <div className="score-bar" aria-hidden="true">
      {parts.map(({ key }) => {
        const o = outcomes[key]
        return <span key={key} className={`score-${o?.state === 'done' ? o.verdict.tone : 'none'}`} />
      })}
    </div>
  )
}

const goodOf = (host: string, good: number, results: number) => `${host}: ${good} of ${results} checks look good`

function Sample() {
  const { host, outcomes } = SAMPLE_AUDIT
  const parts = attentionFirst(outcomes)
  const good = AUDIT_PARTS.filter(({ key }) => { const o = outcomes[key]; return o?.state === 'done' && o.verdict.tone === 'good' }).length
  return (
    <ToolSample caption="Sample audit for a made-up site. Each line of yours links to its full report.">
      <div className="card tool-report">
        <p className="tool-sample-title">{goodOf(host, good, AUDIT_PARTS.length)}</p>
        <Progress parts={parts} outcomes={outcomes} />
        <ul className="audit-parts">{parts.map((p) => <AuditPart key={p.key} name={p.name} outcome={outcomes[p.key]!} sample />)}</ul>
      </div>
    </ToolSample>
  )
}

/** The field that starts the website audit, on its own page and on the tools index. `tool` names the page in analytics. */
export function AuditForm({ tool, heading, audit }: { tool: string; heading: string; audit: SiteAudit }) {
  const used = useToolUse(tool)
  const [host, setHost] = useState(useHostParam())
  const { busy } = audit

  function onSubmit(e: React.SubmitEvent) {
    e.preventDefault()
    if (busy) return
    used()
    void audit.start(host.trim())
  }

  return (
    <form className="card" onSubmit={onSubmit} noValidate aria-labelledby="audit-form-h">
      <h2 id="audit-form-h">{heading}</h2>
      <Field
        label="Website"
        type="text"
        inputMode="url"
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        placeholder="example.com"
        value={host}
        onChange={(e) => setHost(e.target.value)}
        hint="A domain such as example.com. We check its home page; anything after the domain is ignored."
      />
      <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Checking…' : 'Run audit'}</button>
    </form>
  )
}

/** The audit's answer: a sample until it starts, then one line for each check. */
export function AuditResult({ audit }: { audit: SiteAudit }) {
  const { started, busy, checked, outcomes, results, good } = audit
  const shownHost = audit.host ?? siteHost(checked)
  let heading = ''
  if (busy) heading = `Checking ${shownHost}…`
  else if (results === 0) heading = `We couldn’t check ${shownHost}`
  else if (good === AUDIT_PARTS.length) heading = `${shownHost}: everything looks good`
  else heading = goodOf(shownHost, good, results)
  // The order holds while the checks run; then the lines that need attention glide to the top.
  const parts = busy ? AUDIT_PARTS : attentionFirst(outcomes)
  const announcement = started && !audit.failure ? heading : ''

  return (
    <ToolResult busy={busy} announcement={announcement}>
      {!started && <Sample />}
      {audit.failure && <Alert>{audit.failure}</Alert>}
      {started && !audit.failure && (
        <section className="card tool-report audit-live" aria-labelledby="audit-result-h">
          <h2 id="audit-result-h">{heading}</h2>
          <Progress parts={parts} outcomes={outcomes} />
          {busy && <p className="hint">{audit.answered} of {AUDIT_PARTS.length} checks done.</p>}
          <ReorderList className="audit-parts" order={parts.map((p) => p.key)}>
            {parts.map((p) => {
              const o = outcomes[p.key] ?? { state: 'loading' as const }
              const also = p.key === 'headers' && <p>What else is exposed? <Link to={toolLink('/tools/security-report', checked)}>Security report</Link></p>
              return <AuditPart key={p.key} name={p.name} outcome={o} href={toolLink(p.path, checked)} also={also} />
            })}
          </ReorderList>
        </section>
      )}
    </ToolResult>
  )
}
