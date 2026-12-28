import type { ComponentType, ReactNode, SVGProps } from 'react'
import { CheckIcon, MinusIcon, PlusIcon } from '@heroicons/react/20/solid'
import { Link } from 'react-router'
import { brand } from '../../brand'
import { Reveal } from '../../components/Reveal'
import { marks, useCta, type Mark } from './compare'

// The pieces every comparison page (/compare/...) shows the same way: who each product is for, the two prices,
// the points with icons, the grouped side-by-side table, the FAQ and the closing call to action.

export function CompareFaq({ id, title, faq }: { id: string; title: string; faq: readonly { q: string; a: string }[] }) {
  return (
    <section className="section" aria-labelledby={id}>
      <h2 id={id} className="centered">{title}</h2>
      <Reveal className="faq">
        {faq.map((f) => (
          <details key={f.q} className="d-collapse d-collapse-arrow border border-base-300 bg-base-100" data-reveal>
            <summary className="d-collapse-title font-semibold">{f.q}</summary>
            <div className="d-collapse-content">
              <p>{f.a}</p>
            </div>
          </details>
        ))}
      </Reveal>
    </section>
  )
}

/** The closing call to action. `second` replaces the pricing link, for the pricing page itself. */
export function CompareFinal({ id, second = { to: '/pricing', text: 'Explore Pricing' } }: { id: string; second?: { to: string; text: string } }) {
  const { cta, ctaTo } = useCta()
  return (
    <section className="mon-final" aria-labelledby={id}>
      <img className="mon-hero-bg" src={brand.art.hawkEye} alt="" width={1672} height={941} loading="lazy" decoding="async" />
      <div className="mon-final-inner">
        <h2 id={id}>
          <span className="line">Try it on your own sites.</span>
          <span className="line gold">The free plan isn’t a trial.</span>
        </h2>
        <p>Enter your domain and HawkEye suggests the monitors. Upgrade only when you need more.</p>
        <div className="row">
          <Link className="button primary large" to={ctaTo}>{cta}</Link>
          <Link className="button large" to={second.to}>{second.text}</Link>
        </div>
        <p className="hint">No credit card required · Set up in seconds</p>
      </div>
    </section>
  )
}

/** The short answer under the hero: who each product is for, then links to the sections. `jump` is [section heading's id, link text]. */
export function CompareVerdict({ them, ours, theirs, jump }: { them: string; ours: readonly string[]; theirs: readonly string[]; jump: readonly (readonly [string, string])[] }) {
  return (
    <section className="section" aria-labelledby="verdict-h">
      <h2 id="verdict-h">HawkEye or {them}: which one fits you?</h2>
      <Reveal className="compare-cost">
        {[{ name: 'HawkEye', points: ours }, { name: them, points: theirs }].map((side, i) => (
          <div key={side.name} className={i === 0 ? 'about-panel compare-us' : 'about-panel'} data-reveal>
            <h3>Choose {side.name} for</h3>
            <ul className="compare-picks">
              {side.points.map((p) => <li key={p}><CheckIcon aria-hidden="true" /><span>{p}</span></li>)}
            </ul>
          </div>
        ))}
      </Reveal>
      <nav className="compare-jump" aria-label="On this page">
        <ul className="docs-jump">
          {jump.map(([id, text]) => <li key={id}><a href={`#${id}`}>{text}</a></li>)}
        </ul>
      </nav>
    </section>
  )
}

/** One side of ComparePrices: `amount` in dollars a month draws the bar, and `price` replaces it as printed ("About $111"). */
interface Price { name: string; amount: number; price?: string; text: ReactNode }

/** What each one costs, side by side, with a bar under each price drawn to the same scale. */
export function ComparePrices({ them, us }: { them: Price; us: Price }) {
  const most = Math.max(them.amount, us.amount)
  return (
    <Reveal className="compare-cost">
      {[them, us].map((side) => (
        <div key={side.name} className={side === us ? 'about-panel compare-us' : 'about-panel'} data-reveal>
          <h3>{side.name}</h3>
          <p className="compare-price">{side.price ?? `$${side.amount}`}<small> a month</small></p>
          <div className="compare-bar" aria-hidden="true"><span style={{ width: `${Math.round((side.amount / most) * 100)}%` }} /></div>
          <p>{side.text}</p>
        </div>
      ))}
    </Reveal>
  )
}

export interface Point { icon: ComponentType<SVGProps<SVGSVGElement>>; title: string; text: string }

/** What HawkEye adds, as cards; or, with `plain`, where the other product is the better fit: one panel, so the two lists don't look alike. */
export function ComparePoints({ points, plain }: { points: readonly Point[]; plain?: boolean }) {
  return (
    <Reveal as="ul" className={plain ? 'about-panel compare-points' : 'features about-three compare-cards'}>
      {points.map(({ icon: Icon, title, text }) => (
        <li key={title} className={plain ? undefined : 'feature'} data-reveal>
          <Icon aria-hidden="true" />
          <div>
            <h3>{title}</h3>
            <p>{text}</p>
          </div>
        </li>
      ))}
    </Reveal>
  )
}

const MARK_ICON = { yes: CheckIcon, extra: PlusIcon, no: MinusIcon }

/** A cell's words with its mark in front. The icon repeats the words, so screen readers skip it. */
export function MarkedCell({ mark, text }: { mark?: Mark; text: string }) {
  if (!mark) return <>{text}</>
  const Icon = MARK_ICON[mark]
  return <span className={`cmp-mark cmp-${mark}`}><Icon aria-hidden="true" /><span>{text}</span></span>
}

/** What the marks mean, under a table that uses them. */
export function CompareKey() {
  return (
    <ul className="compare-key">
      <li><MarkedCell mark="yes" text="Included" /></li>
      <li><MarkedCell mark="extra" text="Costs more, or needs a paid plan" /></li>
      <li><MarkedCell mark="no" text="Not available, or not listed" /></li>
    </ul>
  )
}

export interface CompareRow { feature: string; hawkeye: string; them: string }
export interface CompareGroup { title?: string; rows: readonly CompareRow[] }

/**
 * A table whose rows fade in as it scrolls into view: a label column, then HawkEye's column and the competitor's. Rows come in groups, each under
 * its heading. On a phone each row's label sits above its two cells.
 */
export function CompareTable({ caption, head, groups }: { caption: string; head: [string, string]; groups: readonly CompareGroup[] }) {
  const marked = groups.some((g) => g.rows.some((r) => marks([r.hawkeye, r.them]).some(Boolean)))
  return (
    <>
      <div className="table-wrap about-panel">
        <table className="compare-table compare-two">
          <caption className="sr-only">{caption}</caption>
          <thead>
            <tr><th></th><th scope="col" className="compare-us-col">{head[0]}</th><th scope="col">{head[1]}</th></tr>
          </thead>
          {groups.map((g, i) => (
            <Reveal as="tbody" key={g.title ?? i}>
              {g.title && <tr className="compare-group" data-reveal><th scope="rowgroup" colSpan={3}>{g.title}</th></tr>}
              {g.rows.map((r) => {
                const [ours, theirs] = marks([r.hawkeye, r.them])
                return (
                  <tr key={r.feature} data-reveal>
                    <th scope="row">{r.feature}</th>
                    <td className="compare-us-col"><MarkedCell mark={ours} text={r.hawkeye} /></td>
                    <td><MarkedCell mark={theirs} text={r.them} /></td>
                  </tr>
                )
              })}
            </Reveal>
          ))}
        </table>
      </div>
      {marked && <CompareKey />}
    </>
  )
}
