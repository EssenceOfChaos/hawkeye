import { isValidElement, type ReactNode } from 'react'
import { DOCS, type Doc } from './docs'

/**
 * Search over the docs, in the browser: the articles are already loaded, so their text is read straight from the components that show them. There is no
 * index to build or keep in step, and what people type is sent nowhere.
 */

/** The start of an article (heading null), or one of its headings with an id, and the text up to the next one. */
export interface DocSection {
  to: string
  article: string
  heading: string | null
  /** The heading's level; 1 for the start of the article. */
  level: 1 | 2 | 3
  text: string
}

export interface DocResult extends DocSection {
  snippet: string
}

/** Tells DocPage that the visitor came from a search result, so it moves them to the section they picked. */
export const FROM_SEARCH = { fromSearch: true }

// Text inside these runs on in the sentence around it; anything else starts a new one.
const INLINE = new Set<unknown>(['a', 'b', 'code', 'em', 'i', 'span', 'strong'])
const MAX_RESULTS = 8
const SNIPPET = 140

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
export function sectionsOf(doc: Doc): DocSection[] {
  const found: DocSection[] = [{ to: doc.path, article: doc.title, heading: null, level: 1, text: `${doc.summary} ` }]
  walk(doc.body(), (text, heading) => {
    if (heading) found.push({ to: `${doc.path}#${heading.id}`, article: doc.title, heading: text, level: heading.level, text: '' })
    else found[found.length - 1].text += text
  })
  // A heading straight above a smaller one has no text of its own: show its name rather than nothing.
  return found.map((s) => ({ ...s, text: tidy(s.text) || s.heading! }))
}

let sections: DocSection[] | undefined

/** Every section of every article. Read once, the first time someone searches. */
export function docSections(): DocSection[] {
  sections ??= DOCS.flatMap(sectionsOf)
  return sections
}

const SMALL_WORDS = new Set('a an and are be can do does for from get how i in is it my of on or set the to up what when where which why with you your'.split(' '))

/** The words to look for: without punctuation around them, single letters, small words (unless there is nothing else) or a plural s. */
function words(query: string): string[] {
  const all = query.toLowerCase().replace(/’/g, "'").split(/\s+/).map((w) => w.replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, '')).filter((w) => w.length > 1)
  const main = all.filter((w) => !SMALL_WORDS.has(w))
  return [...new Set((main.length ? main : all).map((w) => (w.length > 3 && /[^s]s$/.test(w) ? w.slice(0, -1) : w)))]
}

/** Matches the word from its start, so "mainten" finds "maintenance" but "tenance" doesn't. */
const starts = (word: string, flags: string) =>
  new RegExp(`(?<![\\p{L}\\p{N}])${word.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&').replace(/'/g, "['’]")}`, flags)

function score(s: DocSection, terms: string[]): number {
  let total = 0
  let missing = 0
  for (const term of terms) {
    const re = starts(term, 'iu')
    const inHeading = re.test(s.heading ?? s.article)
    const inArticle = re.test(s.article)
    const inText = s.text.match(starts(term, 'giu'))?.length ?? 0
    if (!inHeading && !inArticle && !inText) missing++
    total += (inHeading ? 12 : 0) + (inArticle ? 4 : 0) + Math.min(inText, 4)
  }
  // Every word has to be there; a question of three words or more may miss one.
  if (missing > (terms.length >= 3 ? 1 : 0)) return 0
  // The words side by side, as typed, say more than the same words apart.
  if (terms.length > 1) {
    const phrase = terms.join(' ')
    if (starts(phrase, 'iu').test(s.heading ?? s.article)) total += 10
    else if (starts(phrase, 'iu').test(s.text)) total += 6
  }
  return total - missing * 8
}

function snippet(s: DocSection, terms: string[]): string {
  const at = Math.max(0, Math.min(...terms.map((t) => s.text.search(starts(t, 'iu'))).filter((i) => i >= 0), s.text.length))
  if (s.text.length <= SNIPPET) return s.text
  // Start a few words before the match, or at the beginning when the match is near it (or only in the heading).
  const near = at === s.text.length || at < 50 ? 0 : s.text.indexOf(' ', at - 40) + 1
  let end = near + SNIPPET
  if (end < s.text.length) end = Math.max(s.text.lastIndexOf(' ', end), near + 1)
  return `${near > 0 ? '…' : ''}${s.text.slice(near, end)}${end < s.text.length ? '…' : ''}`
}

/** The best matches first, and the words that were looked for (for markTerms). */
export function searchDocs(query: string): { results: DocResult[]; terms: string[] } {
  const terms = words(query)
  if (terms.length === 0) return { results: [], terms }
  const results = docSections()
    .map((s) => ({ s, points: score(s, terms) }))
    .filter((r) => r.points > 0)
    .sort((a, b) => b.points - a.points)
    .slice(0, MAX_RESULTS)
    .map(({ s }) => ({ ...s, snippet: snippet(s, terms) }))
  return { results, terms }
}

/** Splits text into the parts that match a term and the parts between them. */
export function markTerms(text: string, terms: string[]): { text: string; match: boolean }[] {
  if (terms.length === 0) return [{ text, match: false }]
  const re = new RegExp(`(${terms.map((t) => starts(t, 'iu').source).join('|')})`, 'giu')
  return text.split(re).map((part, i) => ({ text: part, match: i % 2 === 1 })).filter((p) => p.text)
}
