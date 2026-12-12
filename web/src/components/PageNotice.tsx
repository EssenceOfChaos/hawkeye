import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { Alert } from './Alert'
import { SharePrompt } from './SharePrompt'
import { sharePromptSeen } from '../share'

/** A message for the page a save leads to, such as "Shop has been updated successfully." */
export type Notice = { tone: 'success' | 'warning' | 'info' | 'error'; text: string }

/**
 * Navigation state that carries a Notice: `navigate(path, { state: { notice } satisfies NoticeState })`. `firstMonitor` marks the save that added
 * the organization's first monitor, which also brings up the one-time SharePrompt.
 */
export type NoticeState = { notice?: Notice; firstMonitor?: boolean } | null

/** How long a notice stays on the page. */
export const NOTICE_MS = 5000

/**
 * Shows the notice the previous page sent (in the navigation state) at the top of this one, as a daisyUI alert, for NOTICE_MS. The state is
 * cleared at once, so reloading the page or coming back to it doesn't show the notice again.
 */
export function PageNotice() {
  const location = useLocation()
  const navigate = useNavigate()
  const incoming = (location.state as NoticeState)?.notice ?? null
  const [shown, setShown] = useState<Notice | null>(incoming)
  // Read once, before the state is cleared below; the prompt then stays until it is closed or the person leaves the page.
  const [share] = useState(() => !!(location.state as NoticeState)?.firstMonitor && !sharePromptSeen())

  useEffect(() => {
    if (!incoming) return
    // oxlint-disable-next-line react/set-state-in-effect -- a new notice arrived with this navigation
    setShown(incoming)
    navigate(location.pathname + location.search + location.hash, { replace: true, state: null })
  }, [location.key]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!shown) return
    const t = setTimeout(() => setShown(null), NOTICE_MS)
    return () => clearTimeout(t)
  }, [shown])

  return (
    <>
      {shown && <div className="page-notice"><Alert tone={shown.tone} role={shown.tone === 'error' ? 'alert' : 'status'}>{shown.text}</Alert></div>}
      {share && <SharePrompt />}
    </>
  )
}
