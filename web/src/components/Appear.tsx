import { useLayoutEffect, useRef, type ElementType, type ReactNode } from 'react'
import { appear, prefersReducedMotion } from '../motion'

/** Fades its children in when it mounts, to draw the eye to something that just changed. Set `play` to false to show them without motion. */
export function Appear({ as: Tag = 'div', play = true, className, label, children }: { as?: ElementType; play?: boolean; className?: string; label?: string; children: ReactNode }) {
  const root = useRef<HTMLElement>(null)
  const shouldPlay = useRef(play) // decided once, on mount: a later change of `play` must not replay it
  useLayoutEffect(() => {
    if (!root.current || !shouldPlay.current || prefersReducedMotion()) return
    return appear(root.current)
  }, [])
  return <Tag ref={root} className={className} aria-label={label}>{children}</Tag>
}
