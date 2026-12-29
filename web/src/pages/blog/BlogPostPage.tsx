import { Link } from 'react-router'
import { BLOG_POSTS } from '../../blogPosts'
import { SiteFooter } from '../../components/SiteFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { useCta } from '../compare/compare'
import { DocToc } from '../docs/DocToc'
import { POST_BODIES } from './posts'
import { PostMeta } from './PostMeta'
import { PostTags } from './PostTags'
import { PostTitle } from './PostTitle'

/** The prompt at the end: about jobs after a post on cron jobs, and about websites after the rest. */
const SITE_START = { heading: 'Know when your site breaks.', watches: 'websites, certificates, APIs and cron jobs', to: '/pricing', link: 'See plans and pricing' }
const JOB_START = { heading: 'Know when a job doesn’t run.', watches: 'cron jobs, websites, APIs and DNS records', to: '/cron-job-monitoring', link: 'See cron job monitoring' }

const ARTICLES = BLOG_POSTS.map((post) => ({ ...post, body: POST_BODIES[post.path] }))

/** The two other posts that share the most tags with this one; the newest first when they share as many. */
function related(post: (typeof ARTICLES)[number]) {
  const shared = (p: typeof post) => p.tags.filter((t) => post.tags.includes(t)).length
  return ARTICLES.filter((p) => p !== post).sort((a, b) => shared(b) - shared(a)).slice(0, 2)
}

/** A blog post: laid out like a docs article (its text styles and its "On this page"), with the other posts and a way to start at the end. */
export function BlogPostPage({ path }: { path: string }) {
  const post = ARTICLES.find((p) => p.path === path)!
  const start = post.tags.includes('Cron jobs') ? JOB_START : SITE_START
  const { cta, ctaTo } = useCta()
  return (
    <>
      <SiteHeader />
      <div className="legal docs blog-post">
        <main>
          <article className="docs-article">
            <header>
              <p className="docs-crumbs"><Link to="/blog">Blog</Link></p>
              <h1><PostTitle title={post.title} /></h1>
              <PostMeta post={post} />
              <PostTags post={post} />
            </header>
            <DocToc key={path} doc={post} />
            <div className="docs-body"><post.body /></div>
            <div className="docs-end">
              <section className="card post-start" aria-labelledby="post-start-h">
                <h2 id="post-start-h">{start.heading}</h2>
                <p>HawkEye watches your {start.watches}. The free plan isn’t a trial, and needs no card.</p>
                <div className="row">
                  <Link className="button primary" to={ctaTo}>{cta}</Link>
                  <Link className="button" to={start.to}>{start.link}</Link>
                </div>
              </section>
              <nav className="docs-around" aria-label="More posts">
                {related(post).map((p) => <Link key={p.path} to={p.path}><span>{p.tags[0]}</span><PostTitle title={p.title} /></Link>)}
              </nav>
            </div>
          </article>
        </main>
      </div>
      <SiteFooter />
    </>
  )
}
