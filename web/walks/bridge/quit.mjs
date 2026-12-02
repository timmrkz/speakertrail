// Walks the question Cmd+Q asks against the real Go side, through the
// bridge, in Chromium, the way bridge/titlebar.mjs does. `make
// bridge-walks` runs it, and so does CI. The walk presses Cmd+Q through
// the bridge, which asks the app's own leaving in
// cmd/speakertrail-app/quit.go, and that tells the page through the
// event called quit. FrameFairy has stub hooks for this and no walk that
// uses them, issue #17.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'

// How long the question stays, which the Go side says with it, quitAgain
// in quit.go. The second press here comes at once, well within it.
const quitAgain = 3000

// The app's window on Tim's Mac, so the key reads ⌘Q.
const mac = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)'

// The page open on People, with the clock the walk moves itself, and every
// POST /api/quit/stay counted.
async function open(page, path = '/app/people') {
  // The question the walk before asked is gone, so the next press asks.
  await bridge.reset()
  const stays = { n: 0 }
  page.on('request', (r) => {
    if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/quit/stay') stays.n++
  })
  await page.clock.install()
  await page.goto(`${url}${path}`)
  await page.waitForSelector('header.titlebar')
  // The clock stands still from here and moves only when the walk moves
  // it, so the real time a step takes never counts towards the question's.
  // A second on, since the page's clock runs on while it is asked.
  await page.clock.pauseAt(await page.evaluate(() => Date.now() + 1000))
  return stays
}

// Cmd+Q, and what the app answers on the page: the question, and on the
// second press Quitting, see Quitting in quit.go.
async function press(page, words) {
  await bridge.quit(page)
  await page.locator('.leaving p', { hasText: words }).waitFor()
}

// What the layer shows, or null when there is none.
const shown = (page) =>
  page.evaluate(() => {
    const layer = document.querySelector('.leaving')
    if (!layer) return null
    const box = layer.getBoundingClientRect()
    const p = layer.querySelector('p')
    const text = document.createRange()
    text.selectNodeContents(p)
    return {
      words: p.textContent,
      role: layer.getAttribute('role'),
      covers: box.left === 0 && box.top === 0 && box.width === innerWidth && box.height === innerHeight,
      oneLine: text.getClientRects().length === 1,
      wide: document.documentElement.scrollWidth > innerWidth,
    }
  })

// Waits for what the stay request needs to leave the page, so a count of
// none is not read before it was sent.
const settled = (page) => page.evaluate(() => fetch('/api/chrome').then(() => {}))

const walks = [
  {
    name: 'The first Cmd+Q asks over the whole app, and Escape takes the question away',
    async run(page) {
      const stays = await open(page)
      await press(page, 'Press ⌘Q again')
      const s = await shown(page)
      if (!s) return 'Cmd+Q heard and nothing on screen'
      if (s.words !== 'Press ⌘Q again to quit') return `the question reads "${s.words}"`
      if (s.role !== 'status') return `the layer has role ${s.role}, not status`
      if (!s.covers) return 'the layer does not cover the whole app'
      await page.keyboard.press('Escape')
      if (await shown(page)) return 'Escape left the question on screen'
      await settled(page)
      if (stays.n !== 1) return `Escape asked POST /api/quit/stay ${stays.n} times, not once`
      return ''
    },
  },
  {
    name: 'A click takes the question away and tells the app',
    async run(page) {
      const stays = await open(page)
      await press(page, 'Press ⌘Q again')
      await page.mouse.click(20, 400)
      if (await shown(page)) return 'a click left the question on screen'
      await settled(page)
      if (stays.n !== 1) return `the click asked POST /api/quit/stay ${stays.n} times, not once`
      return ''
    },
  },
  {
    name: 'The question goes by itself when the second press may no longer come',
    async run(page) {
      const stays = await open(page)
      await press(page, 'Press ⌘Q again')
      await page.clock.runFor(quitAgain - 1)
      if (!(await shown(page))) return `the question went after ${quitAgain - 1} ms, before the second press may no longer come`
      await page.clock.runFor(1)
      if (await shown(page)) return `the question is still there after ${quitAgain} ms`
      await settled(page)
      if (stays.n !== 0) return 'the question going by itself asked POST /api/quit/stay'
      return ''
    },
  },
  {
    // The question over an open person: Escape takes the question away,
    // and the person goes only on the next press. One Escape did both.
    name: 'Escape takes the question away and leaves the person open',
    async run(page) {
      await open(page, '/app/people/1001')
      await page.locator('.actions a.btn').waitFor()
      await press(page, 'Press ⌘Q again')
      // The app moves to a page as it handles the key, so where it is is
      // read from the page, not from a wait for an address that might still
      // come. Not once it has drawn: the page's clock is held here, and with
      // it the frames.
      const at = () => page.evaluate(() => location.pathname)
      await page.keyboard.press('Escape')
      if (await shown(page)) return 'Escape left the question on screen'
      if ((await at()) !== '/app/people/1001') return `the same Escape put the person away, the app is at ${await at()}`
      await page.keyboard.press('Escape')
      if ((await at()) !== '/app/people') return `the next Escape left the person open, the app is at ${await at()}`
      return ''
    },
  },
  {
    // The question over the sidebar the pointer opened: Escape takes the
    // question away, and the sidebar shuts only on the next press.
    name: 'Escape takes the question away and leaves the sidebar open',
    async run(page) {
      await open(page)
      const isOpen = () => page.evaluate(() => document.querySelector('aside').classList.contains('open'))
      await page.mouse.move(750, 400)
      await page.mouse.move(20, 500)
      if (!(await isOpen())) return 'the pointer on the rail did not open the sidebar'
      await press(page, 'Press ⌘Q again')
      await page.keyboard.press('Escape')
      if (await shown(page)) return 'Escape left the question on screen'
      if (!(await isOpen())) return 'the same Escape shut the sidebar'
      await page.keyboard.press('Escape')
      if (await isOpen()) return 'the next Escape left the sidebar open'
      return ''
    },
  },
  {
    name: 'The question fits on one line in the narrowest window',
    viewport: { width: 390, height: 844 },
    async run(page) {
      await open(page)
      await press(page, 'Press ⌘Q again')
      const s = await shown(page)
      if (!s) return 'Cmd+Q heard and nothing on screen'
      if (!s.oneLine) return 'the question wraps'
      if (s.wide) return 'the page scrolls sideways'
      return ''
    },
  },
  {
    // Last, since the app is on its way out after it, and asks no more.
    name: 'The second Cmd+Q says Quitting, and nothing takes it away',
    async run(page) {
      const stays = await open(page)
      await press(page, 'Press ⌘Q again')
      await page.clock.runFor(quitAgain - 1)
      await press(page, 'Quitting')
      let s = await shown(page)
      if (s?.words !== 'Quitting') return `the second press shows ${s ? `"${s.words}"` : 'nothing'}`
      // The question's own time ran out here, had it been left to run.
      await page.clock.runFor(quitAgain)
      await page.keyboard.press('Escape')
      await page.mouse.click(20, 400)
      s = await shown(page)
      if (s?.words !== 'Quitting') return `Quitting went from the screen, it shows ${s ? `"${s.words}"` : 'nothing'}`
      await settled(page)
      if (stays.n !== 0) return `Quitting asked POST /api/quit/stay ${stays.n} times`
      return ''
    },
  },
]

const browser = await chromium.launch()
let failed = 0
for (const w of walks) {
  const page = await browser.newPage({ viewport: w.viewport ?? { width: 1280, height: 900 }, userAgent: mac })
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  let wrong
  try {
    wrong = await w.run(page)
  } catch (e) {
    wrong = String(e).split('\n')[0]
  }
  if (!wrong && errors.length) wrong = `the page threw: ${errors.join(', ')}`
  console.log(`${wrong ? 'FAIL' : 'ok  '}\t${w.name}${wrong ? `\n\t${wrong}` : ''}`)
  if (wrong) failed++
  await page.close()
}
await browser.close()
await bridge.close()
process.exit(failed ? 1 : 0)
