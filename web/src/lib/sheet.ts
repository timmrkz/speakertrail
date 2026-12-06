import { moveTab } from './keys'

// What makes a panel a sheet over the page, for Sheet.svelte and for a
// person over the list on People, which is a sheet only while the window
// is narrower than 1000 px. While on, the sheet holds the keyboard: it
// takes it as it turns on if it does not have it yet, Tab and Shift+Tab
// stay inside it through moveTab, Escape closes it from anywhere, and the
// page under it does not scroll. Turned off, or closed, the keyboard goes
// back where it was before, or else to home, like the person's row in
// the list, so it is never left on nothing.
export interface SheetOptions {
  // Whether the panel is a sheet now.
  on: boolean
  // Closes it, on Escape.
  close: () => void
  // Where the keyboard goes when nothing it had before is left, the id of
  // an element. The last one given is kept, so it holds once the panel
  // that named it has closed.
  home?: string
}

export function sheet(node: HTMLElement, options: SheetOptions) {
  let o = options
  let home = options.home
  let on = false
  let before: HTMLElement | null = null
  let overflow = ''
  let added = false

  // Escape closes from anywhere, even when focus left the sheet, but not
  // while text is being composed: on a Mac Escape also ends Dictation,
  // and closing then would lose what was said, as Report.svelte knows.
  // A question asked over the sheet, like Take back in All rounds, is a
  // dialog of its own, and Escape answers it, not the sheet.
  function windowKey(e: KeyboardEvent) {
    if (e.target instanceof Element && e.target.closest('dialog')) return
    if (e.key === 'Escape' && !e.defaultPrevented && !e.isComposing) {
      e.preventDefault()
      o.close()
    }
  }
  function key(e: KeyboardEvent) {
    if (e.key !== 'Tab' || e.defaultPrevented) return
    moveTab(node, e)
  }

  function start() {
    on = true
    const was = document.activeElement as HTMLElement | null
    before = was && was !== document.body && !node.contains(was) ? was : null
    // The panel takes the keyboard itself, so it can have it when it has
    // nothing in it that would, the moment it becomes a sheet.
    added = !node.hasAttribute('tabindex')
    if (added) node.tabIndex = -1
    if (!node.contains(document.activeElement)) node.focus({ preventScroll: true })
    const html = document.documentElement
    overflow = html.style.overflow
    html.style.overflow = 'hidden'
    window.addEventListener('keydown', windowKey)
    node.addEventListener('keydown', key)
  }

  // Closed, the keyboard always goes back. Turned off while still drawn,
  // it stays on whatever it was on inside the panel, like the notes, and
  // only leaves the panel itself, which no longer takes it.
  function stop(closed: boolean) {
    on = false
    document.documentElement.style.overflow = overflow
    window.removeEventListener('keydown', windowKey)
    node.removeEventListener('keydown', key)
    const to = before
    before = null
    const lost = closed ? node.contains(document.activeElement) || document.activeElement === document.body : document.activeElement === node
    if (added) node.removeAttribute('tabindex')
    added = false
    if (!lost) return
    const back = to && document.contains(to) ? to : home ? document.getElementById(home) : null
    back?.focus({ preventScroll: true })
  }

  if (o.on) start()
  return {
    update(next: SheetOptions) {
      o = next
      if (next.home) home = next.home
      if (next.on && !on) start()
      else if (!next.on && on) stop(false)
    },
    destroy() {
      if (on) stop(true)
    },
  }
}
