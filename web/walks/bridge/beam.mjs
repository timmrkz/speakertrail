// Walks over every control that carries the beam of work in hand, against
// the real Go side, in Chromium: Settings, Updates, People, a person and
// Report a Problem. The light runs on the line round
// the control, not a pixel inside it, which Tim saw testing #24 on 17
// November 2026, issue #29. Ported from FrameFairy's beamsOff, its #795.
// Each walk holds the call the control waits on, so nothing waits on the
// clock. `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge, call, ask, callPath } from '../lib/bridge.mjs'

// What is wrong with where the beam of work in hand lies, for every beam
// on screen, said in words, or nothing when every beam is right. The
// light runs on the line round the control, not a pixel inside it: on its
// border, going round its corners. The fill and the motes lie inside that
// line, with corners that are the inside of its corners. And nothing
// round the beam cuts its light off: a control that clips at the inside
// of its line would hide the light on it, which a box in the right place
// says nothing about. FrameFairy's beamsOff, for the controls this app
// has, which are all buttons with a border of their own.
function beamsOff(page) {
  return page.evaluate(() => {
    const off = []
    const px = (v) => parseFloat(v) || 0
    const near = (a, b) => Math.abs(a - b) < 0.05
    for (const beam of document.querySelectorAll('.beam')) {
      const ring = beam.querySelector(':scope > .ring')
      if (!ring) continue
      const host = beam.parentElement
      const h = host.getBoundingClientRect()
      const hs = getComputedStyle(host)
      const name = `${host.tagName.toLowerCase()} "${(host.getAttribute('aria-label') ?? host.textContent).trim().slice(0, 40)}"`
      const line = { left: h.left, right: h.right, top: h.top, bottom: h.bottom }
      const corners = [px(hs.borderTopLeftRadius), px(hs.borderBottomLeftRadius)]
      const width = px(hs.borderLeftWidth)
      const g = ring.getBoundingClientRect()
      const rs = getComputedStyle(ring)
      // Whatever clips what is in it, the control itself and everything
      // round it, clips at the inside of its border, and the line must
      // lie inside that. One that scrolls, like the list on People, hides
      // only what is scrolled out of sight, and scrolling shows it whole
      // (#226). So there the line is cut only when it is longer than the
      // room the scroller shows, or lies further than it can scroll, past
      // its top or its left edge, and further out it is measured where
      // scrolling would bring it into sight. FrameFairy's beamsOff has no
      // list with a beam on its rows, so it counts no scrolling.
      const scrolls = (v) => v === 'auto' || v === 'scroll'
      const seen = { ...line }
      // Moves seen along one axis, from its start to its end, into the
      // room from lo to hi, as far as the scroller can move what it holds,
      // back by up and on by down, and says whether it fits there.
      const into = (start, end, lo, hi, up, down) => {
        if (seen[end] - seen[start] > hi - lo + 0.05) return false
        const by = seen[start] < lo ? lo - seen[start] : seen[end] > hi ? hi - seen[end] : 0
        if (by > up + 0.05 || -by > down + 0.05) return false
        seen[start] += by
        seen[end] += by
        return true
      }
      for (let el = host; el && el !== document.documentElement; el = el.parentElement) {
        const es = getComputedStyle(el)
        if (es.overflowX === 'visible' && es.overflowY === 'visible') continue
        const e = el.getBoundingClientRect()
        const clip = { left: e.left + px(es.borderLeftWidth), right: e.right - px(es.borderRightWidth), top: e.top + px(es.borderTopWidth), bottom: e.bottom - px(es.borderBottomWidth) }
        const fitsX = scrolls(es.overflowX)
          ? into('left', 'right', clip.left, clip.left + el.clientWidth, el.scrollLeft, el.scrollWidth - el.clientWidth - el.scrollLeft)
          : seen.left >= clip.left - 0.05 && seen.right <= clip.right + 0.05
        const fitsY = scrolls(es.overflowY)
          ? into('top', 'bottom', clip.top, clip.top + el.clientHeight, el.scrollTop, el.scrollHeight - el.clientHeight - el.scrollTop)
          : seen.top >= clip.top - 0.05 && seen.bottom <= clip.bottom + 0.05
        if (!fitsX || !fitsY) {
          off.push(`the beam of ${name} is cut off by ${el === host ? 'the control itself' : `${el.tagName.toLowerCase()}.${[...el.classList].join('.')}`}, which clips at the inside of its line`)
          break
        }
      }
      if (!['left', 'right', 'top', 'bottom'].every((k) => near(g[k], line[k]))) {
        off.push(`the beam of ${name} runs at ${['left', 'top', 'right', 'bottom'].map((k) => g[k].toFixed(2)).join(' ')}, where its line is ${['left', 'top', 'right', 'bottom'].map((k) => line[k].toFixed(2)).join(' ')}`)
      } else if (!near(px(rs.borderTopLeftRadius), corners[0]) || !near(px(rs.borderBottomLeftRadius), corners[1])) {
        off.push(`the beam of ${name} turns its corners at ${rs.borderTopLeftRadius} and ${rs.borderBottomLeftRadius}, where its line turns at ${corners[0]}px and ${corners[1]}px`)
      } else if (!near(px(rs.paddingTop), Math.max(1, width))) {
        off.push(`the beam of ${name} is ${rs.paddingTop} thick on a line of ${width}px`)
      }
      // The inside of the line, and its corners, which the browser rounds
      // by the corner less the line.
      const within = { left: line.left + width, right: line.right - width, top: line.top + width, bottom: line.bottom - width }
      const corner = Math.max(0, corners[0] - width)
      for (const inside of beam.querySelectorAll(':scope > .fill, :scope > .motes')) {
        const f = inside.getBoundingClientRect()
        const fs = getComputedStyle(inside)
        const room = { left: f.left + px(fs.borderLeftWidth), right: f.right - px(fs.borderRightWidth), top: f.top + px(fs.borderTopWidth), bottom: f.bottom - px(fs.borderBottomWidth) }
        const turn = Math.max(0, px(fs.borderTopLeftRadius) - px(fs.borderLeftWidth))
        if (!['left', 'right', 'top', 'bottom'].every((k) => near(room[k], within[k])) || !near(turn, corner)) {
          off.push(`the ${inside.classList[0]} of ${name} fills ${['left', 'top', 'right', 'bottom'].map((k) => room[k].toFixed(2)).join(' ')} with corners of ${turn}px, where the inside of its line is ${['left', 'top', 'right', 'bottom'].map((k) => within[k].toFixed(2)).join(' ')} with corners of ${corner}px`)
        }
      }
    }
    return off
  })
}

// One promise and the hand that keeps it.
function later() {
  let keep
  const p = new Promise((r) => (keep = r))
  return [p, keep]
}

// Holds the call to path until the hand it gives back lets it go.
async function hold(page, path) {
  const [held, letGo] = later()
  await page.route(`**${path}`, async (route) => {
    await held
    await route.continue().catch(() => {})
  })
  return letGo
}

// Waits for the beam in the control, then says what is wrong with every
// beam on screen.
async function measured(page, control, what) {
  await control.locator(':scope > .beam > .ring').waitFor()
  const off = await beamsOff(page)
  if (off.length === 0 && (await page.locator('.beam > .ring').count()) === 0) return `${what} shows no beam`
  return off.length ? `while ${what} works, ${off.join(', and ')}` : ''
}

const walks = [
  {
    // The speech model's download carries the beam and the fill in Cancel.
    name: 'Settings: the beam of a speech model downloading runs on the line round Cancel',
    viewport: { width: 1280, height: 900 },
    async run(page) {
      // The app downloads it, from a stand-in that sends a little at a
      // time, see trickle in bridge_test.go.
      await page.goto(`${url}/app/settings`)
      const cancel = page.locator('.speech button.act')
      await cancel.filter({ hasText: 'Download' }).click()
      await cancel.locator(':scope > .beam > .fill').waitFor()
      // Rounds sit above the speech models, so Cancel is further down.
      await cancel.scrollIntoViewIfNeeded()
      try {
        return await measured(page, cancel, 'the speech model downloads')
      } finally {
        await cancel.filter({ hasText: 'Cancel' }).click()
        await cancel.filter({ hasText: 'Download' }).waitFor()
      }
    },
  },
  {
    // Download carries the beam while it waits for the download to start.
    name: 'Settings: the beam of Download starting runs on its line',
    viewport: { width: 1280, height: 900 },
    async run(page) {
      // The speech model is not downloaded, as on a new Mac.
      const letGo = await hold(page, callPath('InstallSpeechModel'))
      await page.goto(`${url}/app/settings`)
      // Found by its place, since its words change to Starting.
      const download = page.locator('.speech button.act')
      await download.filter({ hasText: 'Download' }).waitFor()
      await download.click()
      const wrong = await measured(page, download, 'Download')
      letGo()
      // The download it started is stopped, for the walks after it.
      await download.filter({ hasText: 'Cancel' }).click()
      await download.filter({ hasText: 'Download' }).waitFor()
      return wrong
    },
  },
  {
    name: 'Updates: the beam of Check runs on its line',
    viewport: { width: 1280, height: 900 },
    async run(page) {
      const letGo = await hold(page, callPath('CheckForUpdates'))
      await page.goto(`${url}/app/updates`)
      // Found by its place, since its words change to Checking.
      const check = page.locator('main button.act')
      await check.filter({ hasText: 'Check' }).waitFor()
      await check.click()
      const wrong = await measured(page, check, 'Check')
      letGo()
      return wrong
    },
  },
  {
    // The run carries the beam and its fill in Stop.
    name: 'People: the beam of a run runs on the line round Stop',
    viewport: { width: 390, height: 844 },
    async run(page) {
      await page.goto(`${url}/app/people`)
      const start = page.locator('button.start')
      await start.click()
      await start.locator(':scope > .beam > .fill').waitFor()
      const wrong = await measured(page, start, 'the run')
      await start.click()
      return wrong
    },
  },
  {
    // Stop says Stopping and keeps the run's beam until the app answers
    // with the run as it ended, and the button never shows a stopped run
    // the window made up (#108). The answer waits here until the walk
    // lets it go.
    name: 'People: Stop says Stopping with the beam until the app answers',
    viewport: { width: 1280, height: 900 },
    async run(page) {
      await page.goto(`${url}/app/people`)
      const start = page.locator('button.start')
      await bridge.holdExa()
      await start.click()
      await start.filter({ hasText: 'Stop' }).locator(':scope > .beam').waitFor()
      const letGo = await hold(page, callPath('StopRun'))
      const seen = await start.evaluate((b) => new Promise((done) => {
        b.click()
        requestAnimationFrame(() => done({ says: b.innerText.trim(), beam: !!b.querySelector(':scope > .beam') }))
      }))
      letGo()
      await bridge.releaseExa()
      await start.filter({ hasText: 'Run' }).waitFor()
      await page.unroute(`**${callPath('StopRun')}`)
      if (seen.says !== 'Stopping' || !seen.beam) return `the frame of the click shows ${JSON.stringify(seen)}`
      return ''
    },
  },
  {
    // A row of the list beside carries a beam of its own while it is
    // judged, and here it stands scrolled half out of the list, as judging
    // after a run left one in CI (#226). A row the list scrolls out of
    // sight is not a cut beam, since scrolling shows it whole. The model
    // is held, so the row keeps its beam while LinkedIn is measured.
    name: 'A person: the beam of LinkedIn opening runs on its line, beside a row judged half out of the list',
    viewport: { width: 1280, height: 500 },
    async run(page) {
      await page.goto(`${url}/app/people/1001`)
      await page.locator('.prow').first().waitFor()
      await page.evaluate(() => window.__listening)
      // Judging that a run of a walk before set off may still go on. It
      // stops first, so the judging here is this walk's own.
      const ended = () => ['done', 'failed', 'cancelled'].includes(window.__said?.judge?.state)
      const before = (await call('Judging')).job
      if (before && !['done', 'failed', 'cancelled'].includes(before.state)) {
        await ask('StopJudging')
        await page.waitForFunction(ended)
      }
      await bridge.language('unload')
      await bridge.language('hold')
      try {
        // The model loads on the one pass, then the first person is asked
        // and waits.
        await call('Judge', 'new')
        await bridge.language('pass')
        await page.waitForFunction(() => window.__said?.judge?.state === 'judging' && window.__said.judge.person_id)
        const judged = await page.evaluate(() => window.__said.judge.person_id)
        const row = page.locator(`#person-row-${judged}`)
        await row.locator(':scope > .beam > .ring').waitFor()
        // The list scrolls until the row's middle is at its top edge.
        const half = await row.evaluate((r) => {
          const pane = r.closest('.list-pane')
          const top = pane.getBoundingClientRect().top + pane.clientTop
          const b = r.getBoundingClientRect()
          pane.scrollTop += b.top + b.height / 2 - top
          const a = r.getBoundingClientRect()
          return a.top < top && a.bottom > top
        })
        if (!half) return 'the list could not scroll the judged row half out of sight'

        const letGo = await hold(page, callPath('OpenLinkedin'))
        // Found by its link, since its words change to Opening.
        const open = page.locator('a.btn[href*="linkedin.com"]')
        await open.click()
        const wrong = await measured(page, open, 'LinkedIn')
        letGo()
        if (wrong) return wrong
        if (!(await row.locator(':scope > .beam > .ring').count())) return 'the judged row lost its beam while LinkedIn opened'
        return ''
      } finally {
        // The judging it started stops, for the walks after it.
        await ask('StopJudging')
        await bridge.language('release')
        await page.waitForFunction(ended)
      }
    },
  },
  {
    // Dictate, Attach and Report each carry the beam while they work.
    name: 'Report a Problem: the beams of Dictate, Attach and Report run on their lines',
    viewport: { width: 560, height: 640 },
    async run(page) {
      // The speech model is there, so Dictate hears.
      await bridge.speech()
      await page.goto(`${url}/report`)
      await page.evaluate(() => window.__call('ReportProblem', ''))
      await page.reload()
      await page.locator('textarea.telling').click()
      await page.keyboard.type('It froze.')

      const dictate = page.locator('button.dictate')
      await dictate.click()
      let wrong = await measured(page, dictate, 'Dictate')
      await page.keyboard.press('Escape')
      await page.waitForFunction(() => document.querySelector('button.dictate')?.getAttribute('aria-label') === 'Dictate')
      if (wrong) return wrong

      let letGo = await hold(page, callPath('AttachPictures'))
      const attach = page.locator('button.attach')
      await attach.click()
      wrong = await measured(page, attach, 'Attach')
      letGo()
      await page.locator('.pictures figure').waitFor()
      if (wrong) return wrong

      letGo = await hold(page, callPath('ReportProblem'))
      const make = page.locator('button.make')
      await make.click()
      wrong = await measured(page, make, 'Report')
      letGo()
      return wrong
    },
  },
]

const browser = await chromium.launch()
let failed = 0
for (const w of walks) {
  const page = await browser.newPage({ viewport: w.viewport })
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
