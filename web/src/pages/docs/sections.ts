import { isValidElement, type ReactNode } from 'react'

/** What a docs article and a blog post have in common. */
export interface Article {
  path: string
  title: string
  summary: string
  body: () => ReactNode
}

/** The start of an article (heading null), or one of its headings with an id, and the text up to the next one. */
export interface DocSection {
  to: string
  article: string
  heading: string | null
  /** The heading's level; 1 for the start of the article. */
  level: 1 | 2 | 3
  text: string
}

// Text inside these runs on in the sentence around it; anything else starts a new one.
const INLINE = new Set<unknown>(['a', 'b', 'code', 'em', 'i', 'span', 'strong'])

/** Calls `visit` for each piece of text and each heading with an id, in reading order. Components are not run: their children are their text. */
function walk(node: ReactNode, visit: (text: string, heading?: { id: string; level: 2 | 3 }) => void): void {
  if (typeof node === 'string' || typeof node === 'number') return visit(String(node))
  if (Array.isArray(node)) return node.forEach((n) => walk(n, visit))
  if (!isValidElement<{ id?: string; children?: ReactNode }>(node)) return
  const { id, children } = node.props
  if ((node.type === 'h2' || node.type === 'h3') && id) return visit(plain(children), { id, level: node.type === 'h2' ? 2 : 3 })
  // A <Link> is an object or a function and sits inside a sentence, unlike a code block, which is only ever given a string on lines of its own.
  const inline = INLINE.has(node.type) || 'to' in node.props
  if (!inline) visit(' ')
  walk(children, visit)
  if (!inline) visit(' ')
}

function plain(node: ReactNode): string {
  let out = ''
  walk(node, (t) => { out += t })
  return tidy(out)
}

const tidy = (s: string) => s.replace(/\s+/g, ' ').trim()

/** The start of an article, then its sections in order: for the search, and for the article's own list of what is on the page. */
export function sectionsOf(doc: Article): DocSection[] {
  const found: DocSection[] = [{ to: doc.path, article: doc.title, heading: null, level: 1, text: `${doc.summary} ` }]
  walk(doc.body(), (text, heading) => {
    if (heading) found.push({ to: `${doc.path}#${heading.id}`, article: doc.title, heading: text, level: heading.level, text: '' })
    else found[found.length - 1].text += text
  })
  // A heading straight above a smaller one has no text of its own: show its name rather than nothing.
  return found.map((s) => ({ ...s, text: tidy(s.text) || s.heading! }))
}
