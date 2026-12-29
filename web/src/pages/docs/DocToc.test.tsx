import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { DocToc } from './DocToc'

const doc = { path: '/x', title: 'X', summary: '', body: () => <><h2 id="one">1. One</h2><h3 id="part">A. Part</h3><h2 id="two">2. Two</h2></> }
const scrolled = vi.fn(function (this: Element) { return this.id })

afterEach(() => {
  window.history.replaceState(null, '', '/')
  scrolled.mockClear()
  Reflect.deleteProperty(Element.prototype, 'scrollIntoView')
  vi.restoreAllMocks()
})

function show(hash = '', numbered = false) {
  window.history.replaceState(null, '', `/x${hash}`)
  Element.prototype.scrollIntoView = scrolled
  return render(<><DocToc doc={doc} numbered={numbered} /><doc.body /></>)
}

describe('DocToc', () => {
  it('lists every heading, or only the main ones when they are numbered', () => {
    const { unmount } = show()
    expect(screen.getAllByRole('link').map((a) => a.textContent)).toEqual(['1. One', 'A. Part', '2. Two'])
    unmount()
    show('', true)
    expect(screen.getAllByRole('link').map((a) => a.textContent)).toEqual(['1. One', '2. Two'])
  })

  it('goes to the section in the address when the page opens at the top, as it does when the text arrives after the browser looked for it', () => {
    show('#two')
    expect(scrolled.mock.results.map((r) => r.value)).toEqual(['two'])
  })

  it('leaves the page alone when there is no section in the address, or when the browser has put the reader back where they were', () => {
    show()
    expect(scrolled).not.toHaveBeenCalled()
    vi.spyOn(window, 'scrollY', 'get').mockReturnValue(500)
    show('#two')
    expect(scrolled).not.toHaveBeenCalled()
  })

  it('scrolls a list taller than the window so the section being read shows', () => {
    vi.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(100)
    vi.spyOn(Element.prototype, 'scrollHeight', 'get').mockReturnValue(1000)
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      if (this.tagName === 'NAV') return new DOMRect(0, 0, 200, 100)
      if (this.tagName === 'A') return new DOMRect(0, 400, 200, 20)
      return new DOMRect(0, this.id === 'two' ? 10 : -50, 200, 20)
    })
    show()
    expect(screen.getByRole('navigation').scrollTop).toBe(360) // its middle, 410, moved to the middle of the list, 50
  })
})
