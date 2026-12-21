import { Component, createRef, type ReactNode } from 'react'
import type { AutoLayout } from 'animejs/layout'
import { loadOptional } from '../chunkReload'
import { prefersReducedMotion } from '../motion'

interface Props {
  /** The keys of the lines, in the order they are shown. */
  order: string[]
  className?: string
  /** One `li` per key. Give it an opaque background, since lines pass over each other, and `box-sizing: border-box`. */
  children: ReactNode
}

const same = (a: string[], b: string[]) => a.join() === b.join()

/**
 * A list whose lines glide to their new places when their order changes, so people can see what moved. A class because the old places have to be
 * measured just before React moves the lines, and only getSnapshotBeforeUpdate runs then.
 *
 * The layout code is fetched when the list appears, not with the page. Until it arrives, if it never does, and with reduced motion, the lines simply
 * change places.
 */
export class ReorderList extends Component<Props> {
  private list = createRef<HTMLUListElement>()
  private layout: AutoLayout | null = null
  private mounted = false

  componentDidMount() {
    this.mounted = true
    if (!prefersReducedMotion()) void this.prepare()
  }

  private async prepare() {
    const module = await loadOptional(() => import('animejs/layout'))
    const list = this.list.current
    if (!module || !list || !this.mounted || this.layout) return
    try {
      // Everything inside the lines is followed too (the default): given only the lines, it holds back what changed in them until halfway.
      this.layout = module.createLayout(list, { duration: 450 })
    } catch {
      this.layout = null
    }
  }

  getSnapshotBeforeUpdate(prev: Props): boolean {
    const moved = this.layout !== null && !same(prev.order, this.props.order)
    if (moved) this.layout?.record()
    return moved
  }

  componentDidUpdate(_props: Props, _state: unknown, moved: boolean) {
    if (moved) this.layout?.animate()
  }

  componentWillUnmount() {
    this.mounted = false
    this.layout?.revert()
    this.layout = null
  }

  render() {
    return <ul ref={this.list} className={this.props.className}>{this.props.children}</ul>
  }
}
