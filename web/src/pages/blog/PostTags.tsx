import { Link } from 'react-router'
import { tagPath, type BlogPost } from '../../blogPosts'

/** A post's tags, each leading to the blog's list with only that tag's posts. */
export function PostTags({ post }: { post: BlogPost }) {
  return (
    <ul className="post-tags" aria-label="Tags">
      {post.tags.map((t) => <li key={t}><Link to={tagPath(t)}>{t}</Link></li>)}
    </ul>
  )
}
