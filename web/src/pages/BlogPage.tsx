import { Link } from 'react-router'
import { brand } from '../brand'
import { SiteFooter } from '../components/SiteFooter'
import { SiteHeader } from '../components/SiteHeader'
import { useHeroMotion } from './compare/compare'

// The blog (/blog), before its first posts: it says they are coming and nothing else. It isn't indexed (src/seo.ts) or in the header until there is
// something to read. The first posts go out together; until then the drafts stay out of the repository, which is public (web/CLAUDE.md).

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['backups that fail quietly.', 'cron jobs that never run.', 'alerts worth waking up for.', 'what we learn running HawkEye.']

export function BlogPage() {
  const { rootRef, heroRef, artRef, scrambleRef } = useHeroMotion(PHRASES)

  return (
    <div className="landing mon about blog bleed" data-theme="light" ref={rootRef}>
      <SiteHeader />

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="blog-h1" ref={heroRef}>
          <div className="mon-earth-copy">
            <p className="eyebrow">Blog</p>
            <h1 id="blog-h1">The HawkEye blog is <span className="gold nowrap">coming soon.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">Stories about backups that fail quietly, cron jobs that never run, alerts worth waking up for and what we learn running HawkEye.</span>
              <span aria-hidden="true">
                Stories about <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>Scout is working on the first posts. Until they’re ready, the docs and free tools are open.</p>
            <div className="row">
              <Link className="button primary large" to="/docs">Read the docs</Link>
              <Link className="button large" to="/tools">Try the free tools</Link>
            </div>
          </div>
          <img
            className="blog-scene"
            ref={artRef}
            src={brand.blogScene}
            alt="Scout, the HawkEye mascot, writing in a notebook at a desk in a lamplit office"
            width={1672}
            height={941}
            decoding="async"
          />
        </section>
      </main>

      <SiteFooter />
    </div>
  )
}
