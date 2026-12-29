import { useCallback, useEffect, useMemo, useState, type SubmitEvent } from 'react'
import { Link, useLocation } from 'react-router'
import { api, ApiError } from '../api'
import { useAuth } from '../auth'
import { Alert } from '../components/Alert'
import { BrandMark } from '../components/Brand'
import { CodeInput } from '../components/CodeInput'
import { leave } from '../navigation'

interface ConsentOrganization {
  id: string
  name: string
  role: 'owner' | 'member'
  can_write: boolean
  blocked: boolean
}

interface ConsentInfo {
  client: { name: string }
  requests_write: boolean
  organizations: ConsentOrganization[]
  two_factor_code_needed: boolean
  deny_redirect: string
  error_redirect?: string
  /** Where the browser goes back to afterward, so the person can see it is the app they expect. */
  redirect_host?: string
  /** That address is on this computer only: any program could be listening there. */
  redirect_loopback?: boolean
}

/**
 * What write access lets an app do in an organization, which must match what the server lets it (access and check in internal/mcpserver): adding and
 * importing work on every plan, pausing and testing need a plan with API changes, and updates and maintenance also need the owner.
 */
function changes(org: ConsentOrganization): string[] {
  const list = ['Add monitors, or import a setup from UptimeRobot or Checkly']
  if (org.can_write) list.push('Pause and resume monitors, and test multi-step API checks')
  if (org.can_write && org.role === 'owner') list.push('Post and delete incident updates on your public status pages', 'Schedule and delete maintenance')
  return list
}

/** What write access leaves out in this organization, and why; null when it leaves out nothing. */
function leftOut(org: ConsentOrganization, app: string): string | null {
  if (!org.can_write) return `Making other changes through an app needs Pro or Agency. ${org.name} is on a plan without them.`
  if (org.role !== 'owner') return `Only ${org.name}’s owner can post updates and schedule maintenance, so ${app} can’t do that for you.`
  return null
}

/**
 * The consent page for connecting an app (such as Claude) through OAuth: /oauth/authorize sends people here with the request's parameters. They see
 * which app is asking, choose the organization and the access it gets, confirm with a two-factor code if they use it, and are sent back to the app.
 */
export function ConnectPage() {
  const { search } = useLocation()
  const params = useMemo(() => Object.fromEntries(new URLSearchParams(search)), [search])
  const [info, setInfo] = useState<ConsentInfo | null>(null)
  const { user, logout } = useAuth()
  const [error, setError] = useState<string | null>(null)
  const [failed, setFailed] = useState<{ invalid: boolean; message: string } | null>(null)
  const [orgID, setOrgID] = useState('')
  const [access, setAccess] = useState<'read' | 'write'>('read')
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)

  const load = useCallback(() =>
    api<ConsentInfo>('GET', `/oauth/authorize${search}`).then(
      (r) => {
        if (r.error_redirect) {
          leave.to(r.error_redirect)
          return
        }
        setInfo(r)
        const first = r.organizations.find((o) => !o.blocked)
        if (first) setOrgID(first.id)
      },
      (e: unknown) => setFailed(e instanceof ApiError
        ? { invalid: e.code === 'INVALID_AUTHORIZATION_REQUEST', message: e.message }
        : { invalid: false, message: 'The connection request could not be loaded. Check your connection, then try again.' }),
    ), [search])

  useEffect(() => void load(), [load])

  const org = info?.organizations.find((o) => o.id === orgID)
  // Write access can be granted on every plan; `changes` says what it means there.
  const canWrite = Boolean(info?.requests_write)

  async function allow(e: SubmitEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const r = await api<{ redirect: string }>('POST', '/oauth/authorize', {
        ...params, organization_id: orgID, access: canWrite ? access : 'read', two_factor_code: code || undefined,
      })
      leave.to(r.redirect)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'That did not work. Try again.')
      setBusy(false)
    }
  }

  if (failed) {
    return (
      <section className="card narrow">
        <BrandMark />
        <h1>{failed.invalid ? 'This connection can’t go ahead' : 'That didn’t load'}</h1>
        <Alert>{failed.message}</Alert>
        {failed.invalid
          ? <p>Nothing was connected. Go back to the app and start again.</p>
          : <button type="button" className="primary auth-action" onClick={() => { setFailed(null); void load() }}>Try again</button>}
      </section>
    )
  }
  if (!info) {
    return (
      <section className="card narrow">
        <BrandMark />
        <p role="status"><span className="d-loading d-loading-spinner d-loading-sm" aria-hidden="true" /> Loading…</p>
      </section>
    )
  }
  const name = info.client.name
  const account = user && (
    <p className="connect-account">
      Signed in as <strong>{user.email}</strong>.{' '}
      <button type="button" className="linklike" disabled={busy} onClick={() => void logout().catch(() => setError('That did not work. Try again.'))}>
        Use a different account
      </button>
    </p>
  )
  if (!org) {
    return (
      <section className="card narrow">
        <BrandMark />
        <h1>Connect {name} to HawkEye</h1>
        {account}
        <Alert>Your {info.organizations.length === 1 ? 'organization requires' : 'organizations require'} two-factor sign-in, and you haven’t set it up yet.</Alert>
        <p>Set it up, then connect again from {name}.</p>
        {error && <Alert>{error}</Alert>}
        <div className="auth-actions">
          <Link className="button primary auth-action" to="/account#two-factor">Set up two-factor sign-in</Link>
          <button type="button" className="auth-action" onClick={() => leave.to(info.deny_redirect)}>Back to {name}</button>
        </div>
      </section>
    )
  }
  const limits = leftOut(org, name)
  return (
    <section className="card narrow">
      <BrandMark />
      <h1>Connect {name} to HawkEye</h1>
      {account}
      <p>{name} will act as you in the organization you choose. It can’t see your password, billing, team or alert settings.</p>
      <form onSubmit={allow}>
        {info.organizations.length === 1 ? (
          <p className="connect-org">Organization: <strong>{org.name}</strong></p>
        ) : (
          <div className="field">
            <label htmlFor="org">Organization</label>
            <select id="org" value={orgID} onChange={(e) => setOrgID(e.target.value)}>
              {info.organizations.map((o) => (
                <option key={o.id} value={o.id} disabled={o.blocked}>
                  {o.name}{o.role === 'member' ? ' (member)' : ''}{o.blocked ? ' (needs two-factor sign-in)' : ''}
                </option>
              ))}
            </select>
          </div>
        )}
        <fieldset className="field connect-access">
          <legend>What {name} can do</legend>
          <div className="connect-option">
            <label><input type="radio" name="access" aria-describedby="access-read" checked={!canWrite || access === 'read'} onChange={() => setAccess('read')} /> Read only</label>
            <p id="access-read">See your monitors, uptime, incidents, status pages, maintenance windows and private locations.</p>
          </div>
          {canWrite && (
            <div className="connect-option">
              <label><input type="radio" name="access" aria-describedby="access-write" checked={access === 'write'} onChange={() => setAccess('write')} /> Read and write</label>
              <div id="access-write">
                <p>See all of that, and:</p>
                <ul>{changes(org).map((c) => <li key={c}>{c}</li>)}</ul>
              </div>
              {limits && <p className="hint">{limits}</p>}
            </div>
          )}
        </fieldset>
        {info.two_factor_code_needed && (
          <CodeInput label="Code from your authenticator app" value={code} onChange={setCode} hint="To confirm it’s you connecting this app." />
        )}
        {info.redirect_loopback && (
          <Alert tone="warning" role="status">
            This app runs on your own computer. Only allow it if you just started connecting {name} yourself.
          </Alert>
        )}
        {error && <Alert>{error}</Alert>}
        <div className="connect-buttons">
          <button type="submit" className="primary" disabled={busy}>Allow</button>
          <button type="button" className="auth-action" disabled={busy} onClick={() => leave.to(info.deny_redirect)}>Deny</button>
        </div>
        {info.redirect_host && (
          <p className="hint">After you choose, you’ll go back to <strong>{info.redirect_host}</strong>.</p>
        )}
        <p className="hint">You can disconnect {name} at any time on the API keys page. HawkEye emails you when an app is connected.</p>
      </form>
    </section>
  )
}
