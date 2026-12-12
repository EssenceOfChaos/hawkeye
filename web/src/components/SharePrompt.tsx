import { useEffect, useState } from 'react'
import { trackEvent } from '../analytics'
import { markSharePromptSeen, shareLinks } from '../share'
import { SOCIAL_ICON_PATHS } from '../socialIcons'

function Icon({ path }: { path: string }) {
  return <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" focusable="false"><path fill="currentColor" d={path} /></svg>
}

/**
 * The one-time invitation to share HawkEye on X or Telegram, shown after an organization's first monitor is added. It counts as seen as soon as
 * it appears, so leaving the page without closing it doesn't bring it back.
 */
export function SharePrompt() {
  const [open, setOpen] = useState(true)
  useEffect(() => {
    markSharePromptSeen()
    trackEvent('share_prompt_shown')
  }, [])
  if (!open) return null

  const links = shareLinks()
  const shared = (network: string) => () => {
    trackEvent('share_first_monitor', { network })
    setOpen(false)
  }
  return (
    <section className="share-prompt" aria-labelledby="share-prompt-h">
      <div>
        <h2 id="share-prompt-h">Your first monitor is live 🎉</h2>
        <p>Know someone who’d like to hear about an outage before their users do? Tell them about HawkEye.</p>
      </div>
      <div className="share-prompt-actions">
        <a className="button share-button" href={links.x} target="_blank" rel="noopener noreferrer" onClick={shared('x')}><Icon path={SOCIAL_ICON_PATHS.X} />Share on X</a>
        <a className="button share-button" href={links.telegram} target="_blank" rel="noopener noreferrer" onClick={shared('telegram')}><Icon path={SOCIAL_ICON_PATHS.Telegram} />Share on Telegram</a>
        <button type="button" className="linklike" onClick={() => setOpen(false)}>Not now</button>
      </div>
    </section>
  )
}
