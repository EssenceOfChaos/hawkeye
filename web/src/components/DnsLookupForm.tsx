import type { useDnsLookup } from '../tools/useDnsLookup'
import { Alert } from './Alert'
import { Field } from './Field'

/** The form of a DNS tool, and below it the progress line, the error or (as children) the result. */
export function DnsLookupForm({ lookup, id, heading, hint, button, children }: {
  lookup: ReturnType<typeof useDnsLookup>
  id: string
  heading: string
  hint: string
  button: string
  children?: React.ReactNode
}) {
  const { host, setHost, busy, error, lookUp } = lookup
  return (
    <>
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

      <div aria-live="polite">
        {busy && <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Asking a public resolver…</p>}
        {error && <Alert>{error.message}</Alert>}
        {!busy && children}
      </div>
    </>
  )
}
