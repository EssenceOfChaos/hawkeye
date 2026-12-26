import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { useSearchParams } from 'react-router'
import { api, ApiError } from '../api'
import { trackEvent } from '../analytics'
import { useAuth } from '../auth'
import { brand } from '../brand'
import { Alert } from '../components/Alert'
import { PageIcon } from '../components/Brand'
import { Field } from '../components/Field'
import { ImportPreviewPanel } from '../components/imports/ImportPreviewPanel'
import { ImportSummary } from '../components/imports/ImportSummary'
import { defaultAnswers, expired, sections, type ImportResult, type StoredImport } from '../imports'

/** How long the page keeps checking on an apply whose response it didn't get: as long as the server lets one run. */
const WAIT_LIMIT_MS = 10 * 60 * 1000

type Phase = 'loading' | 'key' | 'choose' | 'reading' | 'preview' | 'applying' | 'waiting' | 'summary'

const errorMessage = (e: unknown) => (e instanceof ApiError ? e.message : 'Something went wrong. Try again.')

const TOO_LONG = 'It’s taking longer than expected. Reload this page to check again.'

/** One of the accounts a key can see. */
interface AccountChoice {
  id: string
  name: string
}

export interface ImportPageProps {
  /** The service's ID in the API ("uptimerobot"): where the key is posted. */
  source: string
  title: string
  intro: ReactNode
  keyLabel: string
  keyHint: string
  /** Shown under the key form. */
  footer: ReactNode
  /** How often to check on an apply whose response was lost. */
  pollMs?: number
}

/**
 * Importing from another monitoring service (docs/plan-uptimerobot-import.md, docs/plan-checkly-import.md): the person pastes an API key,
 * chooses an account if the key sees several, HawkEye reads it and stores a preview (the key isn't kept), the person answers its questions and
 * unticks what they don't want, and applies it once. The import's ID is kept in the address, so a reload, a second tab or a link from Claude
 * reopens it. If an apply's response is lost, the page reads the import and waits for its result rather than saying it failed: the server
 * finishes an apply that has started.
 */
export function ImportPage({ source, title, intro, keyLabel, keyHint, footer, pollMs = 3000 }: ImportPageProps) {
  const { user, organization } = useAuth()
  const isOwner = organization?.role === 'owner'
  const verified = Boolean(user?.email_verified_at)
  const [params, setParams] = useSearchParams()
  const initialID = useRef(params.get('import'))

  const [phase, setPhase] = useState<Phase>(initialID.current ? 'loading' : 'key')
  const [key, setKey] = useState('')
  const [keyError, setKeyError] = useState<string | undefined>()
  const [accounts, setAccounts] = useState<AccountChoice[]>([])
  const [account, setAccount] = useState('')
  const chosen = accounts.length > 0
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [stored, setStored] = useState<StoredImport | null>(null)
  const [answers, setAnswers] = useState<Record<string, string>>({})
  const [leave, setLeave] = useState<string[]>([])
  const [result, setResult] = useState<ImportResult | null>(null)

  // Shows a stored import as it stands: its summary once applied, a wait while an apply runs, or its preview.
  const show = (st: StoredImport) => {
    setStored(st)
    if (st.result) {
      setResult(st.result)
      setPhase('summary')
    } else if (st.applied_at) {
      setPhase('waiting')
    } else if (expired(st, new Date())) {
      startOver('This preview has expired. Read your account again.')
    } else {
      setAnswers(defaultAnswers(st.preview))
      setLeave([])
      setPhase('preview')
    }
  }

  const startOver = (message: string | null) => {
    setStored(null)
    setKey('')
    setAccounts([])
    setAccount('')
    setError(null)
    setNotice(message)
    setPhase('key')
    setParams({}, { replace: true })
  }

  useEffect(() => {
    const id = initialID.current
    if (!id) return
    api<StoredImport>('GET', `/imports/${encodeURIComponent(id)}`).then(show, (e) => {
      startOver(e instanceof ApiError && e.status === 404 ? 'This import wasn’t found.' : errorMessage(e))
    })
    // The address is read once, on arrival; later changes to it are the page's own.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // While an apply runs without the page having its response, check on it until it has a result.
  useEffect(() => {
    if (phase !== 'waiting' || !stored) return
    const until = Date.now() + WAIT_LIMIT_MS
    let timer: ReturnType<typeof setTimeout>
    let stopped = false
    const check = () => {
      api<StoredImport>('GET', `/imports/${stored.id}`).then(
        (st) => {
          if (stopped) return
          // A result, or an apply that stopped partway and can run again (the server reads it as not applied): show it as it stands.
          if (st.result || !st.applied_at) return show(st)
          if (Date.now() >= until) return setError(TOO_LONG)
          timer = setTimeout(check, pollMs)
        },
        (err) => {
          if (stopped) return
          if (err instanceof ApiError && err.status === 401) return setError('Your session has ended. Sign in again, then reopen this page to see the import.')
          if (Date.now() >= until) return setError(TOO_LONG)
          timer = setTimeout(check, pollMs)
        },
      )
    }
    timer = setTimeout(check, pollMs)
    return () => {
      stopped = true
      clearTimeout(timer)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [phase, stored?.id, pollMs])

  const read = async (e: FormEvent) => {
    e.preventDefault()
    setKeyError(undefined)
    setError(null)
    setNotice(null)
    setPhase('reading')
    try {
      const st = await api<StoredImport>('POST', `/imports/${source}`, { key: key.trim(), account_id: account || undefined })
      setKey('')
      setAccounts([])
      setAccount('')
      setParams({ import: st.id }, { replace: true })
      const s = sections(st.preview)
      trackEvent(`import_${source}_read`, { items: String(st.preview.items.length), questions: String(st.preview.questions.length),
        cant_move: String(s.cantMove.length) })
      show(st)
    } catch (err) {
      if (err instanceof ApiError && err.code === 'CHOOSE_ACCOUNT') {
        setAccounts((err.details.accounts as AccountChoice[] | undefined) ?? [])
        setPhase('choose')
        return
      }
      setPhase(chosen ? 'choose' : 'key')
      if (err instanceof ApiError && err.fields.account_id) setError(err.fields.account_id)
      else if (err instanceof ApiError && err.fields.key) {
        setAccounts([])
        setAccount('')
        setPhase('key')
        setKeyError(err.fields.key)
      }
      else setError(errorMessage(err))
    }
  }

  // After a lost or refused apply, the import itself says what happened.
  const recheck = async (fallback: string) => {
    if (!stored) return
    try {
      const st = await api<StoredImport>('GET', `/imports/${stored.id}`)
      if (st.result || st.applied_at) return show(st)
      setError(fallback)
      setPhase('preview')
    } catch {
      setError(fallback)
      setPhase('preview')
    }
  }

  const apply = async () => {
    if (!stored) return
    setError(null)
    setPhase('applying')
    try {
      const res = await api<ImportResult>('POST', `/imports/${stored.id}/apply`, { answers, leave })
      trackEvent(`import_${source}`, { created: String(res.created.length), existing: String(res.existing.length), failed: String(res.failed.length) })
      setResult(res)
      setPhase('summary')
    } catch (err) {
      if (err instanceof ApiError && (err.code === 'READ_AGAIN' || err.status === 410)) return startOver(err.message)
      if (err instanceof ApiError && err.status === 400) {
        const fields = Object.values(err.fields)
        setError(fields.length > 0 ? fields.join(' ') : err.message)
        setPhase('preview')
        return
      }
      await recheck(errorMessage(err))
    }
  }

  const moving = (() => {
    if (!stored) return 0
    const skipped = new Set(stored.preview.questions.filter((q) => answers[q.id] === 'skip').flatMap((q) => q.about))
    const s = sections(stored.preview)
    // A member's destinations, maintenance windows and status pages are refused (they need the owner), so only monitors count.
    return [...s.asIs, ...s.changed].filter((i) => !leave.includes(i.ref) && !skipped.has(i.ref) && (isOwner || i.kind === 'monitor')).length
  })()

  return (
    <>
      <div className="row">
        <PageIcon src={brand.icons.monitors} />
        <h1>{title}</h1>
      </div>

      {(phase === 'key' || (phase === 'reading' && !chosen)) && (
        <>
          <p>{intro}</p>
          {notice && <Alert tone="info">{notice}</Alert>}
          {/* A plain field, not a password one: browsers and password managers would offer to save the key as the HawkEye password. */}
          <form className="card narrow-left" onSubmit={(e) => void read(e)}>
            <Field label={keyLabel} type="text" autoComplete="off" spellCheck={false} autoCapitalize="off"
              data-1p-ignore="" data-lpignore="true" data-bwignore="" data-form-type="other" required value={key}
              onChange={(e) => setKey(e.target.value)} error={keyError}
              hint={keyHint} />
            {error && <Alert>{error}</Alert>}
            <button className="primary" type="submit" disabled={phase === 'reading' || key.trim() === ''}>
              {phase === 'reading' ? 'Reading your account…' : 'Read my account'}
            </button>
          </form>
          <p className="hint">{footer}</p>
        </>
      )}

      {(phase === 'choose' || (phase === 'reading' && chosen)) && (
        <form className="card narrow-left" onSubmit={(e) => void read(e)}>
          <fieldset className="import-question import-accounts">
            <legend>Which account do you want to move?</legend>
            {accounts.map((a) => (
              <label key={a.id} className="import-option">
                <input type="radio" name="import-account" value={a.id} checked={account === a.id} onChange={() => setAccount(a.id)} /> {a.name}
              </label>
            ))}
          </fieldset>
          {error && <Alert>{error}</Alert>}
          <div className="row">
            <button className="primary" type="submit" disabled={phase === 'reading' || account === ''}>
              {phase === 'reading' ? 'Reading your account…' : 'Read this account'}
            </button>
            <button type="button" onClick={() => startOver(null)} disabled={phase === 'reading'}>Start over</button>
          </div>
        </form>
      )}

      {phase === 'loading' && <p className="hint">Loading the import…</p>}

      {(phase === 'preview' || phase === 'applying') && stored && (
        <>
          <p className="hint">This preview is kept until {new Date(stored.expires_at).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}.</p>
          {!isOwner && (
            <Alert tone="info">
              Only the organization’s owner can add alert destinations, maintenance windows and status pages. Yours will be listed as not imported.
            </Alert>
          )}
          <ImportPreviewPanel preview={stored.preview} answers={answers} onAnswer={(id, v) => setAnswers((a) => ({ ...a, [id]: v }))}
            leave={leave} onLeave={setLeave} />
          {error && <Alert>{error}</Alert>}
          <div className="row">
            <button className="primary" type="button" onClick={() => void apply()} disabled={!verified || phase === 'applying' || moving === 0}
              aria-describedby={!verified ? 'import-verify' : undefined}>
              {phase === 'applying' ? 'Importing…' : `Import ${moving} ${moving === 1 ? 'item' : 'items'}`}
            </button>
            <button type="button" onClick={() => startOver(null)} disabled={phase === 'applying'}>Start over</button>
          </div>
          {!verified && <p id="import-verify" className="hint">Verify your email address to import.</p>}
        </>
      )}

      {phase === 'waiting' && (
        <>
          <Alert tone="info">Still importing. This can take a few minutes for a large account; you can leave this page and come back.</Alert>
          {error && <Alert>{error}</Alert>}
        </>
      )}

      {phase === 'summary' && result && <ImportSummary result={result} />}
    </>
  )
}
