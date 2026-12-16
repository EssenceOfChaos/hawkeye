import { useCallback, useEffect, useState, type SubmitEvent } from 'react'
import { Link } from 'react-router'
import { api, ApiError, type OTLPExportSetting, type OTLPExportState, type OTLPTestOutcome } from '../api'
import { Alert } from './Alert'
import { Field } from './Field'
import { Toggle } from './Toggle'
import { useConfirm } from './useConfirm'

const MAX_HEADERS = 5
const when = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })

/** A header row in the form. value '' on a saved header keeps the saved value. */
interface HeaderRow {
  key: number
  name: string
  value: string
  saved: boolean
}

let nextKey = 0
const rowsOf = (s: OTLPExportSetting | null): HeaderRow[] => (s?.headers ?? []).map((h) => ({ key: nextKey++, name: h.name, value: '', saved: h.set }))

/**
 * Sending HawkEye's own spans to the organization's tracing (OTLP/HTTP): one endpoint, set by the owner. Everyone else sees where spans go.
 * Left out when the setting can't load (the server has no secrets key, or the request failed).
 */
export function OTLPExport({ isOwner }: { isOwner: boolean }) {
  const [state, setState] = useState<OTLPExportState | null>(null)

  const load = useCallback(async () => {
    try {
      setState(await api<OTLPExportState>('GET', '/otlp-export'))
    } catch {
      setState(null)
    }
  }, [])

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- load() sets state only after its request returns, never synchronously
    void load()
  }, [load])

  if (state === null) return null
  return (
    <section id="otlp-export" aria-labelledby="otlp-h">
      <h2 id="otlp-h">Send spans to your tracing</h2>
      <p className="hint">
        Each check of a monitor with trace context turned on is sent to your OpenTelemetry endpoint (OTLP over HTTP) as spans: the check, each
        request, and its DNS, connect, TLS and server time. Only the method, host and path are sent: never query strings, headers, bodies or
        credentials. <Link to="/docs/jaeger-monitoring#send-hawkeye-spans">How to set it up</Link>
      </p>
      {!state.included && !state.setting ? (
        <p className="hint">
          Included in the Pro and Agency plans. <Link to="/billing">See plans</Link>
        </p>
      ) : isOwner ? (
        <ExportForm state={state} onChange={setState} />
      ) : (
        <ExportSummary setting={state.setting} />
      )}
    </section>
  )
}

function Status({ setting }: { setting: OTLPExportSetting }) {
  const failedLast = setting.last_error_at && (!setting.last_success_at || setting.last_error_at > setting.last_success_at)
  return (
    <>
      {setting.last_success_at && <p className="hint">Last sent {when(setting.last_success_at)}.</p>}
      {failedLast && setting.last_error && (
        <p className="error" role="status">
          Last attempt failed {when(setting.last_error_at!)}: {setting.last_error}
        </p>
      )}
    </>
  )
}

function ExportSummary({ setting }: { setting: OTLPExportSetting | null }) {
  if (!setting) return <p className="hint">Not set up. The organization’s owner can set an endpoint here.</p>
  return (
    <>
      <p>
        {setting.enabled ? 'Sending to' : 'Turned off. Set to send to'} <code>{setting.endpoint}</code>
      </p>
      <Status setting={setting} />
    </>
  )
}

function ExportForm({ state, onChange }: { state: OTLPExportState; onChange: (s: OTLPExportState) => void }) {
  const { confirm, dialog } = useConfirm()
  const setting = state.setting
  const [endpoint, setEndpoint] = useState(setting?.endpoint ?? '')
  const [rows, setRows] = useState<HeaderRow[]>(() => rowsOf(setting))
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [test, setTest] = useState<OTLPTestOutcome | null>(null)

  function fail(e: unknown) {
    if (e instanceof ApiError) {
      setFields(e.fields)
      setError(Object.keys(e.fields).length ? null : e.message)
    } else {
      setError('That did not work. Try again.')
    }
  }

  async function save(enabled: boolean) {
    setBusy(true)
    setError(null)
    setFields({})
    setTest(null)
    try {
      const headers = rows.map((r) => (r.saved && r.value === '' ? { name: r.name } : { name: r.name, value: r.value }))
      const next = await api<OTLPExportState>('PUT', '/otlp-export', { endpoint, headers, enabled })
      onChange(next)
      setEndpoint(next.setting?.endpoint ?? endpoint)
      setRows(rowsOf(next.setting))
      return true
    } catch (e) {
      fail(e)
      return false
    } finally {
      setBusy(false)
    }
  }

  async function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault()
    await save(setting?.enabled ?? true)
  }

  async function sendTest() {
    setBusy(true)
    setError(null)
    setTest(null)
    try {
      setTest(await api<OTLPTestOutcome>('POST', '/otlp-export/test'))
      onChange(await api<OTLPExportState>('GET', '/otlp-export'))
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }

  async function remove() {
    if (!(await confirm({ title: 'Stop sending spans?', message: 'The endpoint and its headers are removed, and spans waiting to be sent are dropped.', confirmLabel: 'Remove', danger: true }))) return
    setBusy(true)
    try {
      await api('DELETE', '/otlp-export')
      onChange({ ...state, setting: null })
      setEndpoint('')
      setRows([])
      setTest(null)
      setError(null)
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }

  const setRow = (key: number, change: Partial<HeaderRow>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...change } : r)))
  const changed =
    endpoint !== (setting?.endpoint ?? '') ||
    rows.length !== (setting?.headers.length ?? 0) ||
    rows.some((r, i) => r.value !== '' || r.name !== setting?.headers[i]?.name)

  return (
    <div className="card narrow-left otlp-form">
      {!state.included && <Alert>Your plan no longer includes this, so nothing is sent. <Link to="/billing">See plans</Link></Alert>}
      {setting && state.included && (
        <Toggle className="otlp-switch" checked={setting.enabled} busy={busy} onToggle={(on) => save(on)}>
          Send spans to this endpoint
        </Toggle>
      )}
      <form onSubmit={(e) => void submit(e)} noValidate>
        <Field
          label="OTLP endpoint"
          type="url"
          inputMode="url"
          placeholder="https://otlp.example.com"
          value={endpoint}
          onChange={(e) => setEndpoint(e.target.value)}
          error={fields.endpoint}
          hint="The address of your collector or tracing service’s OTLP/HTTP receiver, on https port 443. HawkEye adds /v1/traces."
          required
        />
        <fieldset className="group">
          <legend>Headers</legend>
          <small className="hint">For an API key or token your endpoint asks for. Values are stored encrypted and never shown again.</small>
          {rows.map((r, i) => (
            <div className="row otlp-header" key={r.key}>
              <Field label={`Header ${i + 1} name`} value={r.name} onChange={(e) => setRow(r.key, { name: e.target.value })} error={fields[`headers[${i}].name`]} placeholder="Authorization" />
              <Field
                label={`Header ${i + 1} value`}
                type="password"
                autoComplete="off"
                value={r.value}
                onChange={(e) => setRow(r.key, { value: e.target.value })}
                error={fields[`headers[${i}].value`]}
                placeholder={r.saved ? 'Saved' : ''}
                hint={r.saved ? 'Leave blank to keep it.' : undefined}
              />
              <button type="button" className="secondary" onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))} aria-label={`Remove header ${i + 1}`}>
                Remove
              </button>
            </div>
          ))}
          {fields.headers && <small className="error">{fields.headers}</small>}
          {rows.length < MAX_HEADERS && (
            <button type="button" className="secondary" onClick={() => setRows((rs) => [...rs, { key: nextKey++, name: '', value: '', saved: false }])}>
              Add a header
            </button>
          )}
        </fieldset>
        {error && <Alert>{error}</Alert>}
        <div className="row">
          <button type="submit" disabled={busy || !changed}>{setting ? 'Save' : 'Start sending'}</button>
          {setting && (
            <button type="button" className="secondary" disabled={busy || changed} onClick={() => void sendTest()}>
              Send a test span
            </button>
          )}
          {setting && (
            <button type="button" className="danger" disabled={busy} onClick={() => void remove()}>
              Remove
            </button>
          )}
        </div>
      </form>
      {test && (
        <p className={test.ok ? 'ok' : 'error'} role="status">
          {test.ok ? `Your endpoint accepted the test span (HTTP ${test.status}). Look for the service “hawkeye”.` : `The test span was not accepted: ${test.message ?? `HTTP ${test.status}`}`}
        </p>
      )}
      {setting && !test && <Status setting={setting} />}
      {dialog}
    </div>
  )
}
