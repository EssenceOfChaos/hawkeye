import { COMING_SOON } from '../comingSoon'
import { NotifyMe } from './NotifyMe'
import { Reveal } from './Reveal'

/** The landing page's "Coming soon" section. */
export function ComingSoon() {
  return (
    <section aria-labelledby="soon-h" className="section">
      <h2 id="soon-h">Coming soon</h2>
      <p>What we’re building next. Tell us which you want, and we’ll let you know the moment it’s ready.</p>
      <Reveal as="ul" className="features coming-soon">
        {COMING_SOON.map((f) => (
          <li key={f.key} className="feature" data-reveal>
            <span className="d-badge d-badge-soft d-badge-warning">Coming soon</span>
            <h3>{f.title}</h3>
            <p>{f.text}</p>
            <NotifyMe feature={f.key} title={f.title} />
          </li>
        ))}
      </Reveal>
    </section>
  )
}
