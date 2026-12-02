// Walks through Report a Problem against the real Go side, through the
// bridge, in Chromium: the report window at /report, Dictate, the
// pictures, Clear and its undo, and Report on what went wrong in the app's
// window. The draft, its pictures, the zip and the log are the app's own,
// see cmd/speakertrail-app/bridge_test.go. Only the microphone and the
// speech model stand in: whatever is said is heard as one invented
// sentence. `make bridge-walks` runs them, and so does CI. Issue #11.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'
import { asking, drawn } from '../lib/settled.mjs'

// The report window, at its own size, opened from Bugs the way the app
// opens it, after the bridge closed the last walk's window and let go of
// its draft, so every walk starts from an empty report. It waits until
// the page hears the Go side, so no event of the walk is missed.
async function openReport(page) {
  await page.setViewportSize({ width: 560, height: 640 })
  await bridge.reset()
  await page.request.post(`${url}/api/report/open`, { data: { how: 'bugs' } })
  await page.goto(`${url}/report`)
  await page.locator('textarea.telling').waitFor()
  await page.evaluate(() => window.__listening)
}

// One promise and the hand that keeps it.
function later() {
  let keep
  const p = new Promise((r) => (keep = r))
  return [p, keep]
}

// The speech model is there, as Tim's Mac has it, so Dictate hears.
await bridge.speech()

const walks = [
  {
    // What is said goes where the cursor is, after what was typed, and
    // Enter keeps it, the way the button does.
    name: 'Dictate writes what was said into the field and Enter keeps it',
    async run(page) {
      await openReport(page)
      const field = page.locator('textarea.telling')
      await field.click()
      await page.keyboard.type('It froze.')
      const dictate = page.locator('button.dictate')
      const listening = page.waitForResponse((r) => r.url().endsWith('/api/listen'))
      await dictate.click()
      if ((await dictate.getAttribute('aria-label')) !== 'Stop') return `Dictate says ${await dictate.getAttribute('aria-label')} while it listens`
      await listening
      const stopped = page.waitForResponse((r) => r.url().endsWith('/api/listen/stop'))
      await page.keyboard.press('Enter')
      await stopped
      await page.waitForFunction(() => document.querySelector('button.dictate')?.getAttribute('aria-label') === 'Dictate')
      const text = await field.inputValue()
      if (text !== 'It froze. The run stopped at the third search.') return `the field reads ${JSON.stringify(text)}`
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      if (wide > 0) return `the page is ${wide} px wider than the window`
      return ''
    },
  },
  {
    // A picture put back a moment after it was removed stays, even when
    // the answer to the remove comes after the put back was shown, and
    // Clear after it takes it, and Cmd+Z brings the words and the
    // picture back. The answer to the remove once took the picture away
    // again, and Clear then had nothing to bring back. The put back is
    // asked only once the remove is answered, so the app does the two in
    // the order they were pressed.
    name: 'A picture put back stays, and Undo after Clear brings it back',
    async run(page) {
      const sent = await asking(page)
      await openReport(page)
      await page.locator('textarea.telling').click()
      await page.keyboard.type('It froze.')
      await page.locator('button.attach').click()
      await page.locator('.pictures figure').waitFor()
      // The remove's answer is held until Put it back is pressed, and the
      // put back's until the page was looked at in between.
      const [pressed, press] = later()
      const [looked, look] = later()
      await page.route('**/api/report/remove', async (route) => {
        const answer = await route.fetch()
        await pressed
        await route.fulfill({ response: answer })
      })
      await page.route('**/api/report/put-back', async (route) => {
        const answer = await route.fetch()
        await looked
        await route.fulfill({ response: answer })
      })
      await page.locator('.tile').hover()
      // The bin is FrameFairy's: 24 px, with no box of its own until the
      // pointer is on it.
      const bin = await page.locator('.tile .bin').evaluate((b) => ({ w: b.offsetWidth, h: b.offsetHeight, bg: getComputedStyle(b).backgroundColor }))
      if (bin.w !== 24 || bin.h !== 24 || bin.bg !== 'rgba(0, 0, 0, 0)') return `the bin is ${bin.w} by ${bin.h} px on ${bin.bg}`
      const removed = page.waitForResponse((r) => r.url().endsWith('/api/report/remove'))
      await page.locator('.tile .bin').click()
      await page.getByRole('button', { name: 'Put it back' }).click()
      await drawn(page)
      if ((await sent()).includes('/api/report/put-back')) return 'the put back was asked before the remove was answered'
      const asked = page.waitForRequest((r) => r.url().endsWith('/api/report/put-back'))
      press()
      await removed
      await asked
      const between = await page.locator('.pictures figure').count()
      const putBack = page.waitForResponse((r) => r.url().endsWith('/api/report/put-back'))
      look()
      await putBack
      await page.unroute('**/api/report/remove')
      await page.unroute('**/api/report/put-back')
      if (between !== 1) return `the answer to the remove left ${between} pictures while the put back was on its way`
      if ((await page.locator('.pictures figure').count()) !== 1) return 'the picture put back is gone'
      await page.locator('button.clear').click()
      const cleared = page.waitForResponse((r) => r.url().endsWith('/api/report/clear'))
      await page.locator('dialog[open] button.danger').click()
      await cleared
      if ((await page.locator('.pictures figure').count()) !== 0) return 'Clear left a picture'
      const back = page.waitForResponse((r) => r.url().endsWith('/api/report/put-back'))
      await page.keyboard.press('ControlOrMeta+z')
      await back
      const text = await page.locator('textarea.telling').inputValue()
      const pictures = await page.locator('.pictures figure').count()
      if (text !== 'It froze.' || pictures !== 1) return `after Undo the field reads ${JSON.stringify(text)} with ${pictures} pictures, want the words and 1`
      const draft = await page.evaluate(() => fetch('/api/report').then((r) => r.json()))
      if (draft.pictures.length !== 1) return `the draft holds ${draft.pictures.length} pictures after Undo`
      return ''
    },
  },
  {
    // A screen recording pasted into the field is attached like a
    // picture, and its tile shows the mark of a film and its name, since
    // the app reads no picture out of it. Issue #49.
    name: 'A recording pasted shows as a tile with its name',
    async run(page) {
      await openReport(page)
      await page.locator('textarea.telling').click()
      const pasted = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/report/pasted')
      await page.evaluate(() => {
        const box = new DataTransfer()
        box.items.add(new File([new Uint8Array([0, 0, 0, 24, 102, 116, 121, 112, 113, 116, 32, 32])], 'Screen Recording.mov', { type: 'video/quicktime' }))
        document.querySelector('textarea.telling').dispatchEvent(new ClipboardEvent('paste', { clipboardData: box, bubbles: true, cancelable: true }))
      })
      const sent = JSON.parse((await pasted).request().postData() ?? '{}')
      if (sent.name !== 'Screen Recording.mov') return `the paste sent ${JSON.stringify(sent.name)}`
      const figure = page.locator('.pictures figure')
      await figure.locator('.film svg').waitFor()
      const tile = await figure.evaluate((f) => ({
        name: f.querySelector('.film .name').textContent.trim(),
        label: f.getAttribute('aria-label'),
        pictures: f.querySelectorAll('img').length,
        inside: f.querySelector('.film .name').getBoundingClientRect().right <= f.getBoundingClientRect().right,
      }))
      if (tile.pictures !== 0) return 'the recording\'s tile asks for a picture the app has none of'
      if (tile.name !== 'Screen Recording.mov') return `the recording's tile says ${JSON.stringify(tile.name)}`
      if (!tile.inside) return 'the name on the recording\'s tile runs past its edge'
      if (tile.label !== 'Screen Recording.mov, a screen recording') return `the recording's tile is read out as ${JSON.stringify(tile.label)}`
      if ((await page.locator('textarea.telling').inputValue()) !== '') return 'the paste wrote into the field'
      return ''
    },
  },
  {
    // Report says Making while it makes the report, as wide as those
    // words, and then the field is empty for the next one. A button is as
    // wide as what it says now, Tim asked testing #46. The report is a
    // zip on the Desktop, shown in Finder.
    name: 'Report says Making while it makes the report, a zip on the Desktop',
    async run(page) {
      await openReport(page)
      const before = (await bridge.made()).reports.length
      await page.locator('textarea.telling').click()
      await page.keyboard.type('It froze.')
      const button = page.locator('button.make')
      const [made, make] = later()
      await page.route('**/api/report/send', async (route) => {
        await made
        await route.continue()
      })
      await button.click()
      await page.locator('button.make .beam').waitFor()
      const during = (await button.textContent()).trim()
      const sent = page.waitForResponse((r) => r.url().endsWith('/api/report/send'))
      make()
      await sent
      await page.waitForFunction(() => document.querySelector('textarea.telling').value === '')
      if (during !== 'Making…') return `Report says ${JSON.stringify(during)} while making`
      const after = await bridge.made()
      if (after.reports.length !== before + 1) return `the Desktop holds ${after.reports.length} reports, want ${before + 1}`
      const shown = after.shown.at(-1) ?? ''
      if (!shown.startsWith('/Desktop/Speaker Trail report ') || !shown.endsWith('.zip')) return `Finder showed ${JSON.stringify(shown)}, not the report`
      return ''
    },
  },
  {
    // Tab takes the same way whatever is in the field: from the field to
    // Report, so Enter, Tab, Enter still reports after dictating, then
    // the buttons from right to left, greyed out or not, past the info
    // mark, which is help and not a control, then the pictures, and back
    // round to the field. Tim set this order testing
    // #46, and found it changed with an empty field, because greyed out
    // buttons dropped out of it.
    name: 'Tab takes the same way through Report a Problem, empty, filled and after dictating',
    async run(page) {
      const where = () => page.evaluate(() => {
        const e = document.activeElement
        if (e?.matches('textarea.telling')) return 'the field'
        if (e?.matches('figure')) return 'a picture'
        return e?.getAttribute('aria-label') ?? e?.textContent?.trim() ?? 'nothing'
      })
      const walk = async (key, n) => {
        const went = []
        for (let i = 0; i < n; i++) {
          await page.keyboard.press(key)
          went.push(await where())
        }
        return went.join(', ')
      }
      const row = ['Report', 'Clear', 'Take People along', 'Attach screenshots or recordings', 'Dictate']
      await openReport(page)
      const field = page.locator('textarea.telling')
      await field.click()
      let want = [...row, 'the field'].join(', ')
      let went = await walk('Tab', row.length + 1)
      if (went !== want) return `with an empty field Tab went ${went}, want ${want}`
      // The way back is the same way.
      want = [...row].reverse().concat('the field').join(', ')
      went = await walk('Shift+Tab', row.length + 1)
      if (went !== want) return `with an empty field Shift+Tab went ${went}, want ${want}`
      await field.click()
      await page.keyboard.type('It froze.')
      await page.locator('button.attach').click()
      await page.locator('.pictures figure').waitFor()
      await field.click()
      want = [...row, 'a picture', 'the field'].join(', ')
      went = await walk('Tab', row.length + 2)
      if (went !== want) return `with words and a picture Tab went ${went}, want ${want}`
      // Dictate, Enter keeps what was said, Tab goes to Report.
      const listening = page.waitForResponse((r) => r.url().endsWith('/api/listen'))
      await page.locator('button.dictate').click()
      await listening
      const stopped = page.waitForResponse((r) => r.url().endsWith('/api/listen/stop'))
      await page.keyboard.press('Enter')
      await stopped
      await page.waitForFunction(() => document.querySelector('button.dictate')?.getAttribute('aria-label') === 'Dictate')
      await page.keyboard.press('Tab')
      if ((await where()) !== 'Report') return `after dictating Tab went to ${await where()}, want Report`
      return ''
    },
  },
  {
    // People goes on with one click and off with the next, kept with the
    // draft, and a report of People alone can be made. Report waits for
    // the last press, and the next report starts with People off. Tim asked for a way
    // to hand Claude his People on 22 November 2026, issue #73.
    name: 'People goes along with a report only when it is on',
    async run(page) {
      await openReport(page)
      const people = page.locator('button.people')
      if ((await people.getAttribute('aria-pressed')) !== 'false') return 'People is on in a new report'
      if ((await page.locator('button.make').getAttribute('aria-disabled')) !== 'true') return 'Report can be pressed with nothing to report'
      const kept = page.waitForResponse((r) => r.url().endsWith('/api/report/people'))
      await people.click()
      if ((await people.getAttribute('aria-pressed')) !== 'true') return 'People did not show on at once'
      await kept
      const draft = await page.evaluate(() => fetch('/api/report').then((r) => r.json()))
      if (draft.people !== true) return `the draft holds People ${draft.people}`
      await page.reload()
      await page.waitForFunction(() => document.querySelector('button.people')?.getAttribute('aria-pressed') === 'true')
      if ((await page.locator('button.make').getAttribute('aria-disabled')) !== 'false') return 'Report cannot be pressed with People on'
      const off = page.waitForResponse((r) => r.url().endsWith('/api/report/people'))
      await people.click()
      if (JSON.parse((await off).request().postData() ?? '{}').people !== false) return 'a second click did not take People off'
      // The draft says whether People goes, so Report waits for a press
      // of People still on its way, held here until Report is making.
      const [held, hold] = later()
      await page.route('**/api/report/people', async (route) => {
        await held
        await route.continue()
      })
      const order = []
      page.on('request', (r) => { if (r.url().endsWith('/api/report/send')) order.push('send') })
      page.on('response', (r) => { if (r.url().endsWith('/api/report/people')) order.push('kept') })
      await people.click()
      await page.locator('button.make').click()
      await page.locator('button.make .beam').waitFor()
      const sent = page.waitForResponse((r) => r.url().endsWith('/api/report/send'))
      hold()
      await sent
      if (order.join(',') !== 'kept,send') return `Report did not wait for People: ${order.join(',')}`
      await page.waitForFunction(() => document.querySelector('button.people')?.getAttribute('aria-pressed') === 'false')
      return ''
    },
  },
  {
    // Report and Clear stay greyed out and do nothing with nothing to
    // report, though Tab reaches them.
    name: 'Report and Clear do nothing with nothing to report, though Tab reaches them',
    async run(page) {
      const asked = await asking(page)
      await openReport(page)
      await page.locator('button.make').click({ force: true })
      await page.locator('button.clear').click({ force: true })
      await drawn(page)
      if ((await asked()).includes('/api/report/send')) return 'Report made a report of nothing'
      if (await page.locator('dialog[open]').count()) return 'Clear asked to clear nothing'
      const greyed = await page.locator('button.make').evaluate((b) => getComputedStyle(b).backgroundColor === getComputedStyle(document.querySelector('button.clear')).backgroundColor)
      if (!greyed) return 'Report and Clear are not the same grey'
      return ''
    },
  },
  {
    // What went wrong in the app's window says so at the control that
    // failed, with Report, which opens Report a Problem with its words in
    // it (#72). Here Finder cannot show the log.
    name: 'What went wrong at a control offers Report',
    async run(page) {
      // While the report window is open its Report buttons are greyed
      // out, so it is closed first.
      await bridge.reset()
      await page.setViewportSize({ width: 390, height: 844 })
      // Finder fails, and what the app answers is its own.
      await page.request.post(`${url}/bridge/show-fails`, { data: { why: 'The log could not be shown' } })
      await page.goto(`${url}/app/settings`)
      await page.getByRole('button', { name: "Show the app's log in folder" }).click()
      const report = page.locator('section.group:has(h2:text-is("Logs")) .problem button', { hasText: 'Report' })
      await report.waitFor()
      const about = page.waitForRequest((r) => r.url().endsWith('/api/report/about'))
      await report.click()
      const body = JSON.parse((await about).postData() ?? '{}')
      if (!String(body.text).includes('The log could not be shown')) return `Report sent ${JSON.stringify(body)}`
      return ''
    },
  },
  {
    // Pictures that could not be attached say so over the top of the
    // field, where the report is, never in a toast over the window, and
    // with no Report of their own, since this is the report (#72). The
    // next press takes it away.
    name: 'Attach the app refuses says why over the field, with no toast',
    async run(page) {
      await openReport(page)
      await page.route('**/api/report/pick', (route) => route.fulfill({ status: 409, json: { error: 'the picture is larger than 10 MB' } }))
      await page.locator('button.attach').click()
      const line = page.locator('.card .box .problem')
      await line.waitFor()
      const said = (await line.innerText()).trim()
      if (said !== 'The picture is larger than 10 MB') return `the line says ${JSON.stringify(said)}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      const [f, l] = await Promise.all([page.locator('textarea.telling').boundingBox(), line.boundingBox()])
      if (l.y < f.y || l.y + l.height > f.y + f.height || l.x < f.x || l.x + l.width > f.x + f.width) return 'the line is not over the field'
      await page.unroute('**/api/report/pick')
      await page.locator('button.people').click()
      await line.waitFor({ state: 'detached' })
      await page.locator('button.people').click()
      return ''
    },
  },
  {
    // A toast that ran out unread is in Settings, Logs, and Report beside
    // it opens Report a Problem with its words, as the toast's own does.
    // The toast is told to the app's log the way the window tells it of
    // one it showed.
    name: 'A toast in Settings, Logs offers Report',
    async run(page) {
      await bridge.reset()
      const told = await page.request.post(`${url}/api/log/said`, { data: [{ at: Date.now(), level: 'warn', toast: true, text: 'Could not reach the app. Try again.' }] })
      if (!told.ok()) return `the log was not told of the toast: ${told.status()}`
      await page.setViewportSize({ width: 390, height: 844 })
      await page.goto(`${url}/app/settings`)
      const row = page.locator('.logged').first()
      await row.waitFor()
      await row.hover()
      const report = row.getByRole('button', { name: 'Report' })
      if ((await report.evaluate((b) => getComputedStyle(b).opacity)) !== '1') return 'Report does not show on the toast in hand'
      const about = page.waitForRequest((r) => r.url().endsWith('/api/report/about'))
      await report.click()
      const body = JSON.parse((await about).postData() ?? '{}')
      if (body.text !== 'Could not reach the app. Try again.') return `Report sent ${JSON.stringify(body)}`
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      if (wide > 0) return `the page is ${wide} px wider than the window`
      return ''
    },
  },
  {
    // While Report a Problem is open, Bugs in the sidebar is lit and the
    // Report button of every toast is greyed out, since there is one
    // report at a time. The app's window hears the report window open and
    // close only from the Go side, as the event report-window, so this is
    // the walk that proves the events reach the page.
    name: 'The app window hears Report a Problem open and close',
    async run(page) {
      await bridge.reset()
      await page.request.post(`${url}/api/log/said`, { data: [{ at: Date.now(), level: 'warn', toast: true, text: 'Could not reach the app. Try again.' }] })
      await page.setViewportSize({ width: 1280, height: 900 })
      await page.goto(`${url}/app/settings`)
      await page.evaluate(() => window.__listening)
      const bugs = page.locator('button.nav[title="Report a problem"]')
      const report = page.locator('.logged').first().getByRole('button', { name: 'Report' })
      await report.waitFor()
      if ((await bugs.getAttribute('aria-pressed')) !== 'false' || (await report.isDisabled())) return 'Bugs is lit or Report greyed out with no report window open'
      // The window opens as another window would open it, not from this
      // page, so only the event can tell the page.
      await page.request.post(`${url}/api/report/open`, { data: { how: 'bugs' } })
      await page.waitForFunction(() => document.querySelector('button.nav[title="Report a problem"]')?.getAttribute('aria-pressed') === 'true')
      if (!(await report.isDisabled())) return 'Report on the toast can be pressed while Report a Problem is open'
      await bridge.reset()
      await page.waitForFunction(() => document.querySelector('button.nav[title="Report a problem"]')?.getAttribute('aria-pressed') === 'false')
      if (await report.isDisabled()) return 'Report on the toast stays greyed out once Report a Problem closed'
      return ''
    },
  },
]

const browser = await chromium.launch()
let failed = 0
for (const w of walks) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 860 } })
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
