import type { BlogPost } from '../../blogPosts'
import { checkedDate } from '../compare/compare'

/** "December 28, 2026 · 5 min read". */
export function PostMeta({ post }: { post: BlogPost }) {
  return (
    <p className="post-meta">
      <time dateTime={post.published}>{checkedDate(post.published)}</time>
      {post.updated && <> · Updated <time dateTime={post.updated}>{checkedDate(post.updated)}</time></>}
      {' · '}{post.minutes} min read
    </p>
  )
}
