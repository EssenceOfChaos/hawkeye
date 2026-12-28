import { useState } from 'react'
import { Link } from 'react-router'
import { brand } from '../../brand'
import { Reveal } from '../../components/Reveal'
import { SiteFooter } from '../../components/SiteFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { COMPARE_PAGES } from '../../seo'
import { checkedDate, marks, useCta, useHeroMotion } from './compare'
import { CompareFinal, CompareKey, MarkedCell } from './CompareParts'
import { COMPETITORS, GROUPS, HAWKEYE, ROWS } from './overview'

// All the comparisons (/compare): one table of HawkEye against every competitor with a comparison page, a column each in COMPARE_PAGES order,
// and a card for each page. A phone shows one competitor's column at a time, picked above the table. The cells live in overview.ts; a new comparison page needs its column there.

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['has one flat price per plan.', 'includes status pages and AI.', 'checks cron jobs on every plan.', 'watches DNS and domains on Free.']

const columns = COMPARE_PAGES.map((p) => ({ ...p, ...COMPETITORS[p.competitor] }))
const dates = columns.map((c) => c.checkedOn).sort()
const checked = dates[0] === dates[dates.length - 1] ? checkedDate(dates[0]) : `between ${checkedDate(dates[0])} and ${checkedDate(dates[dates.length - 1])}`

export function CompareIndexPage() {
  const { cta, ctaTo } = useCta()
  const [picked, setPicked] = useState<string>(columns[0].competitor)
  const pickedClass = (name: string) => (name === picked ? 'picked' : 'unpicked')
  const { rootRef, heroRef, artRef, scrambleRef } = useHeroMotion(PHRASES)

  return (
    <div className="landing mon about compare bleed" data-theme="light" ref={rootRef}>
      <SiteHeader />

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="compare-h1" ref={heroRef}>
          <img className="mon-earth-bg" ref={artRef} src={brand.art.earth} alt="" width={1774} height={887} decoding="async" />
          <div className="mon-earth-copy">
            <p className="eyebrow">Compare</p>
            <h1 id="compare-h1">HawkEye and the alternatives, <span className="gold">side by side.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">HawkEye has one flat price per plan, includes status pages and AI, checks cron jobs on every plan and watches DNS and domains on Free.</span>
              <span aria-hidden="true">
                HawkEye <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>
              How HawkEye lines up with {columns.map((c) => c.competitor).join(', ').replace(/, ([^,]*)$/, ' and $1')}: what each costs, what the
              free plans include, and where each one is the better fit.
            </p>
            <div className="row">
              <Link className="button primary large" to={ctaTo}>{cta}</Link>
              <a className="button large" href="#overview-h">See the table</a>
            </div>
            <p className="hint">Competitor figures from their own pages, checked {checked}</p>
          </div>
        </section>

        <section className="section" aria-labelledby="pages-h">
          <p className="eyebrow">Start here</p>
          <h2 id="pages-h">Read a full comparison.</h2>
          <Reveal as="ul" className="tool-cards tool-cards-2-3 compare-pages">
            {columns.map((c) => (
              <li key={c.path} className="feature" data-reveal>
                <h3><Link to={c.path}>HawkEye vs {c.competitor}</Link></h3>
                <p><strong>Choose {c.competitor} for:</strong> {c.theirs}</p>
                <p><strong className="gold">Choose HawkEye for:</strong> {c.ours}</p>
              </li>
            ))}
          </Reveal>
        </section>

        <section className="section" aria-labelledby="overview-h">
          <p className="eyebrow">At a glance</p>
          <h2 id="overview-h">What each one includes.</h2>
          <p className="compare-picker">
            <label htmlFor="compare-with">Compare HawkEye with</label>
            <select id="compare-with" value={picked} onChange={(e) => setPicked(e.target.value)}>
              {columns.map((c) => <option key={c.path}>{c.competitor}</option>)}
            </select>
          </p>
          <div className="table-wrap about-panel">
            <table className="compare-table compare-overview">
              <caption className="sr-only">HawkEye compared with {columns.map((c) => c.competitor).join(', ')}</caption>
              <thead>
                <tr>
                  <th></th>
                  <th scope="col" className="compare-us-col">HawkEye</th>
                  {columns.map((c) => (
                    <th key={c.path} scope="col" className={pickedClass(c.competitor)}><Link to={c.path}>{c.competitor}</Link></th>
                  ))}
                </tr>
              </thead>
              {GROUPS.map((group) => (
                <Reveal as="tbody" key={group}>
                  <tr className="compare-group" data-reveal><th scope="rowgroup" colSpan={columns.length + 2}>{group}</th></tr>
                  {ROWS.filter((r) => r.group === group).map((r) => {
                    const [ours, ...theirs] = marks([HAWKEYE[r.key], ...columns.map((c) => c.cells[r.key])])
                    return (
                      <tr key={r.key} data-reveal>
                        <th scope="row">{r.feature}</th>
                        <td className="compare-us-col"><MarkedCell mark={ours} text={HAWKEYE[r.key]} /></td>
                        {columns.map((c, i) => (
                          <td key={c.path} className={pickedClass(c.competitor)}><MarkedCell mark={theirs[i]} text={c.cells[r.key]} /></td>
                        ))}
                      </tr>
                    )
                  })}
                </Reveal>
              ))}
            </table>
          </div>
          <CompareKey />
          <p className="about-note">
            Billed monthly. “Not listed” means that company’s pricing page and docs don’t mention it. Each comparison links its sources. Prices and
            limits change, so check theirs before you decide.
          </p>
        </section>

        <CompareFinal id="compare-final-h" />
      </main>

      <SiteFooter />
    </div>
  )
}
