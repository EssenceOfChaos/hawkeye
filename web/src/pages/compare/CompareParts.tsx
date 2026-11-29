import { Link } from 'react-router'
import { brand } from '../../brand'
import { Reveal } from '../../components/Reveal'
import { useCta } from './compare'

// The pieces every comparison page (/compare/...) shows the same way: the header, the FAQ, the closing call to action and the side-by-side table.

export function CompareHeader() {
  const { signedIn, ctaTo } = useCta()
  return (
    <header className="landing-header">
      <Link to="/" aria-label="HawkEye home"><img className="landing-logo" src={brand.logoWhite} alt="HawkEye" width={220} height={43} /></Link>
      <span className="spacer" />
      {!signedIn && <Link to="/login">Sign in</Link>}
      <Link className="button primary" to={ctaTo}>{signedIn ? 'Open dashboard' : 'Sign up free'}</Link>
    </header>
  )
}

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

export function CompareFinal({ id }: { id: string }) {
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
          <Link className="button large" to="/#pricing-h">Explore Pricing</Link>
        </div>
        <p className="hint">No credit card required · Set up in seconds</p>
      </div>
    </section>
  )
}

/** A table whose rows fade in as it scrolls into view: a label column, then HawkEye's column and the competitor's. */
export function CompareTable({ caption, head, rows }: { caption: string; head: [string, string]; rows: readonly { feature: string; hawkeye: string; them: string }[] }) {
  return (
    <div className="table-wrap about-panel">
      <table className="compare-table">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr><th></th><th>{head[0]}</th><th>{head[1]}</th></tr>
        </thead>
        <Reveal as="tbody">
          {rows.map((r) => (
            <tr key={r.feature} data-reveal><th scope="row">{r.feature}</th><td>{r.hawkeye}</td><td>{r.them}</td></tr>
          ))}
        </Reveal>
      </table>
    </div>
  )
}
