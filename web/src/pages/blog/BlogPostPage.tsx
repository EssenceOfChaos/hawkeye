import { Link } from 'react-router'
import { BLOG_POSTS } from '../../blogPosts'
import { SiteFooter } from '../../components/SiteFooter'
import { SiteHeader } from '../../components/SiteHeader'
import { useCta } from '../compare/compare'
import { DocToc } from '../docs/DocToc'
import { POST_BODIES } from './posts'
import { PostMeta } from './PostMeta'

const ARTICLES = BLOG_POSTS.map((post) => ({ ...post, body: POST_BODIES[post.path] }))

/** A blog post: laid out like a docs article (its text styles and its "On this page"), with the other posts and a way to start at the end. */
export function BlogPostPage({ path }: { path: string }) {
  const post = ARTICLES.find((p) => p.path === path)!
  const { cta, ctaTo } = useCta()
  return (
    <>
      <SiteHeader />
      <div className="legal docs blog-post">
        <main>
          <article className="docs-article">
            <header>
              <p className="docs-crumbs"><Link to="/blog">Blog</Link> <span aria-hidden="true">/</span> {post.topic}</p>
              <h1>{post.title}</h1>
              <PostMeta post={post} />
            </header>
            <DocToc key={path} doc={post} />
            <div className="docs-body"><post.body /></div>
            <div className="docs-end">
              <section className="card post-start" aria-labelledby="post-start-h">
                <h2 id="post-start-h">Know when a job doesn’t run.</h2>
                <p>HawkEye watches your cron jobs, websites, APIs and DNS records. The free plan isn’t a trial, and needs no card.</p>
                <div className="row">
                  <Link className="button primary" to={ctaTo}>{cta}</Link>
                  <Link className="button" to="/cron-job-monitoring">See cron job monitoring</Link>
                </div>
              </section>
              <nav className="docs-around" aria-label="More posts">
                {ARTICLES.filter((p) => p !== post).slice(0, 2).map((p) => <Link key={p.path} to={p.path}><span>{p.topic}</span>{p.title}</Link>)}
              </nav>
            </div>
          </article>
        </main>
      </div>
      <SiteFooter />
    </>
  )
}
