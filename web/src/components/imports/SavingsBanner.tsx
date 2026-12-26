import { useLayoutEffect, useRef } from 'react'
import { animate } from 'animejs'
import { prefersReducedMotion } from '../../motion'
import { dollars, type ImportSavings } from '../../imports'

/**
 * The import preview's price comparison: the headline, the explainer with both prices, and the footnote that they are list prices. The
 * server writes all three, so the page says what Claude says. On arrival the card lifts in, the dollar figure in the headline counts up from
 * $0, and a sheen crosses the card once; with reduced motion it simply shows. Screen readers get the headline as written, not the count.
 */
export function SavingsBanner({ savings }: { savings: ImportSavings }) {
  const card = useRef<HTMLElement>(null)
  const figure = useRef<HTMLSpanElement>(null)
  const sheen = useRef<HTMLSpanElement>(null)

  const saved = savings.their_monthly_cents - savings.hawkeye_monthly_cents
  const amount = dollars(saved)
  const at = savings.hawkeye_monthly_cents > 0 ? savings.title.indexOf(amount) : -1

  useLayoutEffect(() => {
    if (!card.current || prefersReducedMotion()) return
    const runs = [animate(card.current, { opacity: [0, 1], translateY: [14, 0], scale: [0.98, 1], duration: 450, ease: 'outCubic' })]
    const el = figure.current
    if (el) {
      const count = { cents: 0 }
      el.textContent = dollars(0)
      runs.push(animate(count, {
        cents: saved, duration: 1100, delay: 250, ease: 'outExpo',
        onUpdate: () => { el.textContent = `$${Math.round(count.cents / 100)}` },
        onComplete: () => { el.textContent = amount },
      }))
    }
    if (sheen.current) {
      runs.push(animate(sheen.current, { translateX: ['-110%', '110%'], opacity: [{ to: 1, duration: 150 }, { to: 0, delay: 700, duration: 250 }], duration: 1100, delay: 900, ease: 'inOutSine' }))
    }
    return () => {
      runs.forEach((r) => r.revert())
      if (el) el.textContent = amount
    }
  }, [saved, amount])

  return (
    <section ref={card} className="import-savings" aria-labelledby="import-savings-h">
      <span ref={sheen} className="import-savings-sheen" aria-hidden="true" />
      <h2 id="import-savings-h">
        {at < 0 ? savings.title : (
          <>
            <span className="sr-only">{savings.title}</span>
            <span aria-hidden="true">
              {savings.title.slice(0, at)}
              <span ref={figure} className="import-savings-figure">{amount}</span>
              {savings.title.slice(at + amount.length)}
            </span>
          </>
        )}
      </h2>
      <p>{savings.text}</p>
      <p className="hint">{savings.footnote}</p>
    </section>
  )
}
