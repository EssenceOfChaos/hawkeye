import { useEffect, useState } from 'react'
import { trackEvent } from '../analytics'
import { api, type Milestone } from '../api'
import { milestoneCopy, shareLinks, type Network } from '../share'
import { SOCIAL_ICON_PATHS } from '../socialIcons'

function Icon({ path }: { path: string }) {
  return <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" focusable="false"><path fill="currentColor" d={path} /></svg>
}

type Action = 'shared_x' | 'shared_telegram' | 'dismissed'

// Recording a view is best effort: if it fails, the card may be offered once more, which is better than an error about a card.
const record = (id: string, action?: Action) => api('POST', `/milestones/${id}/view`, action ? { action } : {}).catch(() => undefined)

/**
 * The one-time invitation to share a milestone on X or Telegram (docs/plan-share-milestones.md). It counts as seen as soon as it appears, so leaving
 * the page without closing it doesn't bring it back.
 */
export function SharePrompt({ milestone }: { milestone: Milestone }) {
  const [open, setOpen] = useState(true)
  const copy = milestoneCopy(milestone)
  useEffect(() => {
    void record(milestone.id)
    trackEvent('share_prompt_shown', { kind: milestone.kind })
  }, [milestone.id, milestone.kind])
  if (!open || !copy) return null

  const links = shareLinks(milestone, copy)
  const shared = (network: Network) => () => {
    void record(milestone.id, network === 'x' ? 'shared_x' : 'shared_telegram')
    trackEvent('share_milestone', { kind: milestone.kind, network })
    setOpen(false)
  }
  const later = () => {
    void record(milestone.id, 'dismissed')
    setOpen(false)
  }
  return (
    <section className="share-prompt" aria-labelledby="share-prompt-h">
      <div>
        <h2 id="share-prompt-h">{copy.heading}</h2>
        <p>{copy.sentence}</p>
      </div>
      <div className="share-prompt-actions">
        <a className="button share-button" href={links.x} target="_blank" rel="noopener noreferrer" onClick={shared('x')}><Icon path={SOCIAL_ICON_PATHS.X} />Share on X</a>
        <a className="button share-button" href={links.telegram} target="_blank" rel="noopener noreferrer" onClick={shared('telegram')}><Icon path={SOCIAL_ICON_PATHS.Telegram} />Share on Telegram</a>
        <button type="button" className="linklike" onClick={later}>Not now</button>
      </div>
    </section>
  )
}

/**
 * Asks the server which milestone, if any, the person should be invited to share now, and shows its card. Change `refresh` to ask again (after
 * adding monitors on the same page).
 */
export function MilestoneCard({ refresh = 0 }: { refresh?: number }) {
  const [milestone, setMilestone] = useState<Milestone | null>(null)
  useEffect(() => {
    let live = true
    api<{ milestone: Milestone | null }>('GET', '/milestones/next').then((r) => {
      if (live) setMilestone(r?.milestone ?? null)
    }, () => undefined)
    return () => {
      live = false
    }
  }, [refresh])
  if (!milestone) return null
  return <SharePrompt key={milestone.id} milestone={milestone} />
}
