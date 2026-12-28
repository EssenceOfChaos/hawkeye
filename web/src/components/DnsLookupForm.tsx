import type { DnsReport } from '../api'
import type { useDnsLookup } from '../tools/useDnsLookup'
import { Alert } from './Alert'
import { Field } from './Field'
import { ToolBusy, ToolResult } from './ToolResult'

type Lookup = ReturnType<typeof useDnsLookup>

/** The form of a DNS tool. */
export function DnsLookupForm({ lookup, id, heading, hint, button }: { lookup: Lookup; id: string; heading: string; hint: string; button: string }) {
  const { host, setHost, busy, lookUp } = lookup
  return (
    <form
      className="card"
      noValidate
      aria-labelledby={id}
      onSubmit={(e) => {
        e.preventDefault()
        void lookUp(host)
      }}
    >
      <h2 id={id}>{heading}</h2>
      <Field
        label="Domain"
        type="text"
        inputMode="url"
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        placeholder="example.com"
        value={host}
        onChange={(e) => setHost(e.target.value)}
        hint={hint}
      />
      <button type="submit" disabled={busy || host.trim() === ''}>{busy ? 'Looking up…' : button}</button>
    </form>
  )
}

/** The place beside the form: the sample, then the progress, then the error or the report. `outcome` is the one line read out when a report arrives. */
export function DnsLookupResult({ lookup, sample, outcome, children }: {
  lookup: Lookup
  sample: React.ReactNode
  outcome: (r: DnsReport) => string
  children: (r: DnsReport) => React.ReactNode
}) {
  const { asked, busy, error, report } = lookup
  let announcement = ''
  if (busy) announcement = `Checking ${asked}…`
  else if (report) announcement = outcome(report)
  return (
    <ToolResult busy={busy} announcement={announcement}>
      {!busy && !error && !report && sample}
      {busy && <ToolBusy host={asked} doing="Asking a public resolver…" />}
      {error && !busy && <Alert>{error.message}</Alert>}
      {report && !busy && children(report)}
    </ToolResult>
  )
}
