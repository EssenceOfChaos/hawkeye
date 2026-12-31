import { ArrowPathIcon, BookOpenIcon, ClockIcon } from '@heroicons/react/24/outline'
import { useEffect, useLayoutEffect, useRef } from 'react'
import { Link, useSearchParams } from 'react-router'
import { BLOG_POSTS, POST_TAGS, tagPath, tagSlug, type PostTag } from '../blogPosts'
import { brand } from '../brand'
import { Reveal } from '../components/Reveal'
import { SiteFooter } from '../components/SiteFooter'
import { SiteHeader } from '../components/SiteHeader'
import { focusIn } from '../motion'
import { PostCover } from './blog/PostCover'
import { PostMeta } from './blog/PostMeta'
import { PostTags } from './blog/PostTags'
import { PostTitle } from './blog/PostTitle'
import { useHeroMotion } from './compare/compare'

// The blog (/blog): Scout at his desk, then every post as a card. The posts are in src/blogPosts.ts and src/pages/blog.

// The hero's rotating line. Screen readers get all of them at once instead (the sr-only sentence beside it).
const PHRASES = ['backups that fail quietly.', 'cron jobs that never run.', 'alerts worth waking up for.', 'what we learn running HawkEye.']

const NEXT = [
  { icon: ArrowPathIcon, title: 'Cron expression generator', to: '/tools/cron-expression-explainer', text: 'Pick a schedule or paste one, and see its next five runs. Free, no account.' },
  { icon: ClockIcon, title: 'Cron job monitoring', to: '/cron-job-monitoring', text: 'Get an alert when a backup or scheduled task fails, or never starts.' },
  { icon: BookOpenIcon, title: 'Documentation', to: '/docs', text: 'Set up monitors, alerts and status pages, one step at a time.' },
]

const withTag = (tag: PostTag) => BLOG_POSTS.filter((p) => p.tags.includes(tag))

export function BlogPage() {
  const slug = useSearchParams()[0].get('tag')
  const tag = POST_TAGS.find((t) => tagSlug(t) === slug)
  const posts = tag ? withTag(tag) : BLOG_POSTS
  const postsRef = useRef<HTMLHeadingElement>(null)
  // A tag on a post opens this page, which may still be loading when the router looks for #posts-h.
  useEffect(() => {
    if (window.location.hash === '#posts-h') postsRef.current?.scrollIntoView?.()
  }, [])
  const { rootRef, heroRef, artRef, scrambleRef } = useHeroMotion(PHRASES)
  useLayoutEffect(() => (artRef.current ? focusIn(artRef.current) : undefined), [artRef])

  return (
    <div className="landing mon about blog bleed" data-theme="light" ref={rootRef}>
      <SiteHeader />

      <main>
        <section className="mon-earth hero-bleed about-hero" aria-labelledby="blog-h1" ref={heroRef}>
          <div className="mon-earth-copy">
            <p className="eyebrow">Blog</p>
            <h1 id="blog-h1">The HawkEye blog: <span className="gold">what breaks quietly, and how to catch it.</span></h1>
            <p className="scramble-line">
              <span className="sr-only">Stories about backups that fail quietly, cron jobs that never run, alerts worth waking up for and what we learn running HawkEye.</span>
              <span aria-hidden="true">
                Stories about <span className="scramble" ref={scrambleRef}>{PHRASES[0]}</span>
              </span>
            </p>
            <p>Practical guides to website errors, scheduled jobs and monitoring, and honest accounts of what went wrong on our own servers.</p>
            <div className="row">
              <a className="button primary large" href="#posts-h">See the posts</a>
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

        <section className="section" aria-labelledby="posts-h">
          <h2 id="posts-h" ref={postsRef}>Posts</h2>
          <nav className="tag-filter" aria-label="Posts by tag">
            <Link to="/blog#posts-h" aria-current={tag ? undefined : 'true'}>All <span>{BLOG_POSTS.length}</span></Link>
            {POST_TAGS.map((t) => <Link key={t} to={tagPath(t)} aria-current={t === tag ? 'true' : undefined}>{t} <span>{withTag(t).length}</span></Link>)}
          </nav>
          <p className="sr-only" role="status">{tag ? `${posts.length} ${posts.length === 1 ? 'post' : 'posts'} tagged ${tag}` : ''}</p>
          {/* A new list for each tag: Reveal sets up its fade-in only when the number of cards changes. */}
          <Reveal key={tag}>
            <ul className="post-cards" aria-labelledby="posts-h">
              {posts.map((p) => (
                <li key={p.path} className="feature post-card" data-reveal>
                  <PostCover path={p.path} />
                  <div>
                    <h3><Link to={p.path}><PostTitle title={p.title} /></Link></h3>
                    <p>{p.summary}</p>
                    <PostMeta post={p} />
                    <PostTags post={p} />
                  </div>
                </li>
              ))}
            </ul>
          </Reveal>
        </section>

        <section className="section" aria-labelledby="next-h">
          <h2 id="next-h">Put it to work.</h2>
          <Reveal as="ul" className="tool-cards tool-cards-3 blog-next">
            {NEXT.map(({ icon: Icon, title, to, text }) => (
              <li key={to} className="feature" data-reveal>
                <Icon aria-hidden="true" />
                <h3><Link to={to}>{title}</Link></h3>
                <p>{text}</p>
              </li>
            ))}
          </Reveal>
        </section>
      </main>

      <SiteFooter />
    </div>
  )
}
