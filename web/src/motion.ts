import { animate, createScope, createTimeline, onScroll, scrambleText, stagger, svg } from 'animejs'

/** True when animation should be skipped: the user asked for reduced motion, or the environment cannot report it (tests, very old browsers). */
export function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return true
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

/**
 * Rotates the text of `el` through `phrases`, scrambling each change. Call inside a scope; returns a cleanup function.
 * The caller keeps a static, accessible version of the content; this only changes what sighted users see.
 */
export function rotateScramble(el: HTMLElement, phrases: string[], { hold = 2600 }: { hold?: number } = {}): () => void {
  let i = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let stopped = false
  const next = () => {
    if (stopped) return
    i = (i + 1) % phrases.length
    animate(el, {
      innerHTML: scrambleText({ text: phrases[i], chars: 'a-z0-9_#%', cursor: '_', revealRate: 45, settleDuration: 260 }),
      duration: 1100,
    }).then(() => {
      if (!stopped) timer = setTimeout(next, hold)
    })
  }
  timer = setTimeout(next, hold)
  return () => {
    stopped = true
    if (timer) clearTimeout(timer)
  }
}

/** Shakes `el` briefly, to show that a change did not stick. Pair it with a message: with reduced motion the shake is skipped. */
export function shake(el: HTMLElement) {
  if (prefersReducedMotion()) return
  animate(el, { translateX: [{ to: -5 }, { to: 5 }, { to: -3 }, { to: 3 }, { to: 0 }], duration: 320, ease: 'inOutSine' })
}

/** Fades and lifts the children of `el` in a quick stagger, all shown within about half a second however many there are. Returns a cleanup that puts them back. */
export function appear(el: HTMLElement): () => void {
  const items = Array.from(el.children) as HTMLElement[]
  if (items.length === 0) return () => {}
  const fade = animate(items, { opacity: [0, 1], translateY: [10, 0], duration: 320, ease: 'outCubic', delay: stagger(Math.min(45, 220 / items.length)) })
  return () => {
    fade.revert()
  }
}

/** A quick pop, for a mark that has just changed, such as a check that finished. */
export function pop(el: HTMLElement) {
  if (prefersReducedMotion()) return
  animate(el, { scale: [0.4, 1], duration: 380, ease: 'outBack(2)' })
}

/** Draws a bar from its left edge to its full width. */
export function grow(el: HTMLElement) {
  if (prefersReducedMotion()) return
  animate(el, { scaleX: [0, 1], duration: 500, ease: 'outCubic' })
}

/**
 * Brings a hero picture into focus once it has loaded, instead of it popping in: `.focus-wait` hides it until then and `.focus-in` plays (index.css).
 * CSS properties of their own (scale, filter), so it can run together with `parallax`, which uses transform. Call it in a layout effect, before the
 * first paint; returns its cleanup. A picture that can't load is not hidden, so its description still shows.
 */
export function focusIn(img: HTMLImageElement): () => void {
  if (prefersReducedMotion()) return () => {}
  const show = () => {
    img.classList.remove('focus-wait')
    img.classList.add('focus-in')
  }
  const giveUp = () => img.classList.remove('focus-wait')
  if (img.complete) show()
  else {
    img.classList.add('focus-wait')
    img.addEventListener('load', show, { once: true })
    img.addEventListener('error', giveUp, { once: true })
  }
  return () => {
    img.removeEventListener('load', show)
    img.removeEventListener('error', giveUp)
    img.classList.remove('focus-wait', 'focus-in')
  }
}

/** Moves `el` slightly slower than the page while `trigger` is on screen. */
export function parallax(el: HTMLElement, trigger: HTMLElement) {
  animate(el, {
    translateY: [0, 48],
    ease: 'linear',
    // Each pair is 'container target': from the trigger's top reaching the top of the screen until its bottom does.
    autoplay: onScroll({ target: trigger, enter: 'top top', leave: 'top bottom', sync: true }),
  })
}

/** Fades and lifts the `[data-reveal]` children of `group` in a stagger when the group scrolls into view. Call inside a scope. */
export function revealOnScroll(group: HTMLElement) {
  const items = Array.from(group.querySelectorAll<HTMLElement>('[data-reveal]'))
  if (items.length === 0) return
  animate(items, {
    opacity: [0, 1],
    translateY: [28, 0],
    duration: 700,
    ease: 'outCubic',
    delay: stagger(90),
    // 'play' (not the default 'play pause') so a fast scroll past the group never freezes it half-visible.
    autoplay: onScroll({ target: group, enter: 'bottom-=15% top', sync: 'play', repeat: false }),
  })
}

/**
 * Runs `setup` in an anime.js scope rooted at `root` (the pattern from the anime.js React guide): everything it creates is reverted by the
 * returned cleanup, so React effects and StrictMode double-mounts cannot leak animations. If setup throws, the page is left un-animated.
 */
export function inScope(root: HTMLElement, setup: (add: (cleanup: () => void) => void) => void): () => void {
  const cleanups: Array<() => void> = []
  const scope = createScope({ root })
  try {
    scope.add(() => setup((c) => cleanups.push(c)))
  } catch {
    scope.revert()
    return () => {}
  }
  return () => {
    cleanups.forEach((c) => c())
    scope.revert()
  }
}

/**
 * Tilts `frame` a few degrees toward the pointer while it hovers, and settles it back on leave. Mouse-like pointers only: on touch screens there is no hover,
 * and a tilt that sticks after a tap would look broken. Returns its cleanup.
 */
export function tiltOnHover(frame: HTMLElement, maxDeg = 3): () => void {
  if (typeof window.matchMedia !== 'function' || !window.matchMedia('(hover: hover) and (pointer: fine)').matches) return () => {}
  let raf = 0
  const onMove = (e: PointerEvent) => {
    cancelAnimationFrame(raf)
    raf = requestAnimationFrame(() => {
      const r = frame.getBoundingClientRect()
      const x = (e.clientX - r.left) / r.width - 0.5
      const y = (e.clientY - r.top) / r.height - 0.5
      animate(frame, { rotateY: x * maxDeg * 2, rotateX: -y * maxDeg * 2, translateY: -4, duration: 240, ease: 'outQuad' })
    })
  }
  const onLeave = () => {
    cancelAnimationFrame(raf)
    animate(frame, { rotateX: 0, rotateY: 0, translateY: 0, duration: 600, ease: 'outElastic(1, .6)' })
  }
  frame.addEventListener('pointermove', onMove)
  frame.addEventListener('pointerleave', onLeave)
  return () => {
    cancelAnimationFrame(raf)
    frame.removeEventListener('pointermove', onMove)
    frame.removeEventListener('pointerleave', onLeave)
  }
}

/** A looping pulse (expanding rings) that only runs while `host` is on screen, so it costs nothing off-screen. Returns its cleanup. */
export function pingWhileVisible(host: HTMLElement): () => void {
  const rings = Array.from(host.querySelectorAll<HTMLElement>('.ring'))
  if (rings.length === 0 || typeof IntersectionObserver === 'undefined') return () => {}
  const pulse = animate(rings, {
    scale: [1, 3],
    opacity: [0.55, 0],
    duration: 2000,
    ease: 'outCubic',
    delay: stagger(700),
    loop: true,
    autoplay: false,
  })
  const io = new IntersectionObserver((entries) => entries.forEach((e) => (e.isIntersecting ? pulse.play() : pulse.pause())), { threshold: 0.3 })
  io.observe(host)
  return () => {
    io.disconnect()
    pulse.revert()
  }
}

/**
 * The motion for the product screenshots, run inside a scope: each `[data-reveal]` figure fades up in a stagger as the group scrolls into view, a gold sheen
 * sweeps once across every screenshot after it appears, screenshots tilt toward the pointer on hover, and the alert email's dot pings while visible.
 */
export function animateShots(group: HTMLElement, add: (cleanup: () => void) => void) {
  revealOnScroll(group)
  const sheens = Array.from(group.querySelectorAll<HTMLElement>('.shot-sheen'))
  if (sheens.length > 0) {
    animate(sheens, {
      translateX: ['-130%', '260%'],
      duration: 1600,
      ease: 'inOutSine',
      delay: stagger(280, { start: 900 }), // after the figures have faded in
      autoplay: onScroll({ target: group, enter: 'bottom-=15% top', sync: 'play', repeat: false }),
    })
  }
  group.querySelectorAll<HTMLElement>('.shot-frame').forEach((f) => add(tiltOnHover(f)))
  group.querySelectorAll<HTMLElement>('.shot-ping').forEach((p) => add(pingWhileVisible(p)))
}

/**
 * The landing page's art panels (LandingShowcases), run inside a scope once the panel scrolls into view: the copy fades up, then the mockup plays
 * out in order. `[data-step]` marks each part: copy, card (the glass cards), draw (an SVG line drawn from start to end), item (shown one after another),
 * and turn (a chat exchange: its `[data-ask]`, then its `[data-answer]`). The glass cards tilt toward the pointer, and `.live-dot` dots ping while visible. The parts start
 * hidden by `.showcase-armed`, which the caller adds and removes.
 */
export function animateShowcase(panel: HTMLElement, add: (cleanup: () => void) => void) {
  const q = (step: string) => Array.from(panel.querySelectorAll<HTMLElement>(`[data-step="${step}"]`))
  const tl = createTimeline({
    defaults: { ease: 'outCubic' },
    autoplay: onScroll({ target: panel, enter: 'bottom-=20% top', sync: 'play', repeat: false }),
  })
  const copy = q('copy')
  if (copy.length) tl.add(copy, { opacity: [0, 1], translateY: [24, 0], duration: 600, delay: stagger(90) })
  const cards = q('card')
  if (cards.length) tl.add(cards, { opacity: [0, 1], translateY: [32, 0], scale: [0.97, 1], duration: 700, delay: stagger(220) }, '-=350')
  const lines = q('draw')
  if (lines.length) tl.add(svg.createDrawable(lines), { opacity: [1, 1], draw: ['0 0', '0 1'], duration: 900, ease: 'inOutSine' }, '-=200')
  const items = q('item')
  if (items.length) tl.add(items, { opacity: [0, 1], translateX: [-14, 0], duration: 450, delay: stagger(170) })
  q('turn').forEach((turn, i) => {
    const ask = turn.querySelector<HTMLElement>('[data-ask]')
    const answer = turn.querySelector<HTMLElement>('[data-answer]')
    if (ask) tl.add(ask, { opacity: [0, 1], translateX: [24, 0], scale: [0.94, 1], duration: 420, ease: 'outBack(1.4)' }, i === 0 ? '-=300' : '+=350')
    if (answer) tl.add(answer, { opacity: [0, 1], translateY: [10, 0], duration: 450 }, '+=280')
  })
  panel.querySelectorAll<HTMLElement>('.glass').forEach((g) => add(tiltOnHover(g, 2)))
  panel.querySelectorAll<HTMLElement>('.live-dot').forEach((d) => add(pingWhileVisible(d)))
}
