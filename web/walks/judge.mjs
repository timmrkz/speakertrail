// Walks Judge against the mock, in Chromium: the language model judges
// the open people one after another, the button and the row it judges
// hold the beam, each verdict leads its row as it comes, and Settings
// holds the brief and how often the model agrees with Tim. The app
// tells the window how judging stands through the Wails event judge, and
// the walk sends it the way the app does, so nothing waits on the clock.
// `make walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, server } from './lib/mock.mjs'

// Each change numbered higher than the one before, as Seq in
// internal/judge is.
let seq = 0
function job(more) {
  return { state: 'judging', from: 'open', done: 0, total: 3, failed: 0, model: 'Gemma 4 26B A4B', started_at: new Date(Date.now() - 4000).toISOString(), fraction: 0.1, seconds_left: 12, seq: ++seq, ...more }
}

// What the Go side says, the way it says it, see Job in internal/judge.
const say = (page, data) => page.evaluate((data) => window._wails.dispatchWailsEvent({ name: 'judge', data }), data)

const button = (page) => page.locator('.list-pane .controls button.judge')

const walks = [
  {
    name: 'Judge judges the open people, the row it judges holds the beam, and each verdict leads its row',
    async run(page) {
      // The verdicts the app keeps, given to the list once judged.
      const verdicts = {}
      await page.route('**/api/people?*', async (route) => {
        const r = await route.fetch()
        const body = await r.json()
        for (const p of body.people) if (verdicts[p.id]) p.judgement = verdicts[p.id]
        await route.fulfill({ response: r, json: body })
      })
      await page.route('**/api/judge', (route) =>
        route.request().method() === 'POST'
          ? route.fulfill({ json: job({ state: 'loading', fraction: -1, seconds_left: null }) })
          : route.fulfill({ json: { job: null, agreement: { connected: { ask: 0, maybe: 0, no: 0 }, rejected: { ask: 0, maybe: 0, no: 0 }, unjudged: 0 } } }))
      await page.route('**/api/judge/cancel', (route) => route.fulfill({ status: 204 }))
      await page.goto(`${url}/app/people`)
      await page.locator('.prow').first().waitFor()
      const b = button(page)
      if ((await b.innerText()).trim() !== 'Judge') return `the button reads ${JSON.stringify(await b.innerText())}`
      if (!(await b.getAttribute('title')).includes('not judged yet')) return `its title says ${await b.getAttribute('title')}`
      const ids = await page.locator('.prow').evaluateAll((rows) => rows.slice(0, 2).map((r) => Number(r.id.replace('person-row-', ''))))
      const line = (await page.locator(`#person-row-${ids[0]} .sub`).innerText()).trim()

      // A click shows at once: the button says what it does and holds the
      // beam while the model loads.
      await b.click()
      await page.waitForFunction(() => [...document.querySelectorAll('.list-pane .controls button')].some((x) => x.innerText.trim() === 'Judging' && x.querySelector('.beam')))
      // The row it judges holds the beam too.
      await say(page, job({ person_id: ids[0] }))
      await page.locator(`#person-row-${ids[0]}.reading .beam`).waitFor()
      if (!(await b.getAttribute('title')).startsWith('Judging 0 of 3')) return `while it judges the title says ${await b.getAttribute('title')}`

      // A verdict shows on its row as it comes, before its line, which
      // stays, and why waits in its title.
      verdicts[ids[0]] = { verdict: 'ask', label: 'Worth asking', why: 'Runs a ceramics studio and posts about her workshops.' }
      await say(page, job({ person_id: ids[1], done: 1, fraction: 0.4 }))
      const row = page.locator(`#person-row-${ids[0]} .sub`)
      await page.waitForFunction((id) => document.querySelector(`#person-row-${id} .sub`)?.innerText.startsWith('Worth asking · '), ids[0])
      if ((await row.innerText()).trim() !== `Worth asking · ${line}`) return `the row reads ${JSON.stringify(await row.innerText())}, not the verdict before ${JSON.stringify(line)}`
      if (!(await row.locator('.verdict.ask').count())) return 'the verdict is not marked as one to ask'
      if (!(await row.locator('.verdict').getAttribute('title')).includes('Runs a ceramics studio')) return `the verdict's title says ${await row.locator('.verdict').getAttribute('title')}`
      if (await page.locator(`#person-row-${ids[0]}.reading`).count()) return 'the row judged still holds the beam'
      verdicts[ids[1]] = { verdict: 'no', label: 'Not for the podcast', why: 'Personal training, no product of their own.' }
      await say(page, job({ state: 'done', done: 3, fraction: 1, seconds_left: 0 }))
      await page.waitForFunction((id) => document.querySelector(`#person-row-${id} .sub .verdict.no`), ids[1])
      await page.waitForFunction(() => [...document.querySelectorAll('.list-pane .controls button')].some((x) => x.innerText.trim() === 'Judge' && !x.querySelector('.beam')))
      return ''
    },
  },
  {
    name: 'Judging stops with a click on the button that started it',
    async run(page) {
      let stopped = 0
      await page.route('**/api/judge', (route) =>
        route.request().method() === 'POST'
          ? route.fulfill({ json: job({}) })
          : route.fulfill({ json: { job: null, agreement: { connected: { ask: 0, maybe: 0, no: 0 }, rejected: { ask: 0, maybe: 0, no: 0 }, unjudged: 0 } } }))
      await page.route('**/api/judge/cancel', (route) => {
        stopped++
        return route.fulfill({ status: 204 })
      })
      await page.goto(`${url}/app/people`)
      await page.locator('.prow').first().waitFor()
      await button(page).click()
      await page.waitForFunction(() => [...document.querySelectorAll('.list-pane .controls button')].some((x) => x.innerText.trim() === 'Judging'))
      await button(page).click()
      await say(page, job({ state: 'cancelled', fraction: -1, seconds_left: null, done: 1 }))
      await page.waitForFunction(() => [...document.querySelectorAll('.list-pane .controls button')].some((x) => x.innerText.trim() === 'Judge'))
      if (stopped !== 1) return `Stop was asked ${stopped} times`
      return ''
    },
  },
  {
    name: 'Settings holds the brief and how often the model agrees with Tim, and Compare judges whom he decided on',
    async run(page) {
      let compared = 0
      await page.route('**/api/judge', (route) => {
        if (route.request().method() === 'POST') {
          compared++
          return route.fulfill({ json: job({ from: 'decided', total: 5 }) })
        }
        return route.fulfill({ json: { job: null, agreement: { connected: { ask: 12, maybe: 3, no: 1 }, rejected: { ask: 1, maybe: 2, no: 9 }, unjudged: 5 } } })
      })
      await page.goto(`${url}/app/settings`)
      const brief = page.locator('textarea[aria-labelledby="head-judge_brief"]')
      await brief.waitFor()
      if (!(await brief.inputValue()).includes('My First Memory')) return 'the brief is not in its box'
      const said = page.locator('.agreement .said')
      await page.waitForFunction(() => document.querySelector('.agreement .said')?.innerText.includes('16 people you connected with'))
      const text = await said.innerText()
      if (!text.includes('it would ask 12, maybe 3, not 1') || !text.includes('Of 12 people you rejected yourself, it turns down 9')) return `it says ${JSON.stringify(text)}`
      const compare = page.locator('.agreement button')
      if ((await compare.innerText()).trim() !== 'Compare') return `the button reads ${await compare.innerText()}`
      await compare.click()
      await page.waitForFunction(() => document.querySelector('.agreement button')?.innerText.trim() === 'Comparing' && document.querySelector('.agreement button .beam'))
      if (compared !== 1) return `Compare asked ${compared} times`
      return ''
    },
  },
  {
    // Whom the model turns down is rejected at once, and Take back in
    // Settings opens them all again with one click, which Undo takes back
    // (Tim, 2 December 2026).
    name: 'Settings says how many the model rejected, and Take back opens them again at once',
    async run(page) {
      let rejected = 3
      let took = 0
      await page.route('**/api/judge', (route) =>
        route.fulfill({ json: { job: null, agreement: { connected: { ask: 0, maybe: 0, no: 0 }, rejected: { ask: 0, maybe: 0, no: 0 }, unjudged: 0 }, rejected } }))
      await page.route('**/api/judge/take-back', (route) => {
        took++
        const n = rejected
        rejected = 0
        return route.fulfill({ json: { taken_back: n } })
      })
      await page.goto(`${url}/app/settings`)
      await page.waitForFunction(() => [...document.querySelectorAll('.agreement .said')].some((x) => x.innerText === 'It turned down 3 people, now under Rejected.'))
      await page.locator('.agreement').getByRole('button', { name: 'Take back' }).click()
      await page.waitForFunction(() => ![...document.querySelectorAll('.agreement .said')].some((x) => x.innerText.startsWith('It turned down')))
      if (await page.getByRole('dialog').count()) return 'Take back asked first, though Undo takes it back'
      if (took !== 1) return `Take back was asked ${took} times`
      return ''
    },
  },
  {
    // On the person, the line under the buttons says the model rejected
    // them, and Not this person, pressed, opens them again.
    name: 'A person the model rejected says so, and one click opens them again',
    async run(page) {
      let rejected = true
      let sent = null
      await page.route('**/api/people/1001', async (route) => {
        if (route.request().method() !== 'GET') return route.fallback()
        const r = await route.fetch()
        const body = await r.json()
        if (rejected) {
          body.profiles = body.profiles.map((x) => (x.platform === 'linkedin' ? { ...x, review: 'rejected' } : x))
          body.judgement = { verdict: 'no', label: 'Not for the podcast', why: 'Sells coaching, no product of their own.', rejected: true }
        }
        return route.fulfill({ response: r, json: body })
      })
      await page.route('**/api/profiles/*', (route) => {
        sent = route.request().postDataJSON()
        rejected = false
        return route.fulfill({ status: 204 })
      })
      await page.goto(`${url}/app/people/1001`)
      const line = page.locator('p.rejected')
      await line.waitFor()
      if ((await line.innerText()) !== 'Rejected by the language model as not for the podcast.') return `the line says ${JSON.stringify(await line.innerText())}`
      const notThem = page.getByRole('button', { name: 'Not this person' })
      if (!(await notThem.getAttribute('title')).includes('language model')) return `its title says ${await notThem.getAttribute('title')}`
      await notThem.click()
      await line.waitFor({ state: 'detached' })
      if (sent?.review !== 'confirmed') return `it sent ${JSON.stringify(sent)}`
      return ''
    },
  },
  {
    // Tim saw 27 on a person's page and 67 on the row: the model judged
    // them while the page was open, and the page never read again (3
    // December 2026).
    name: 'A person judged while their page is open shows the verdict at once',
    async run(page) {
      let judged = false
      await page.route('**/api/people/1001', async (route) => {
        if (route.request().method() !== 'GET') return route.fallback()
        const r = await route.fetch()
        const body = await r.json()
        if (judged) {
          body.judgement = { verdict: 'ask', label: 'Worth asking', why: 'Töpfert und verkauft eigene Keramik.', rejected: false }
          body.fit_parts = body.fit_parts.map((f) => (f.key === 'who' ? { ...f, points: 40, lines: [{ mark: 'for', text: 'Worth asking: Töpfert und verkauft eigene Keramik.', passage: '', found_in: '' }] } : f))
        }
        return route.fulfill({ response: r, json: body })
      })
      await page.route('**/api/judge', (route) =>
        route.fulfill({ json: { job: null, agreement: { connected: { ask: 0, maybe: 0, no: 0 }, rejected: { ask: 0, maybe: 0, no: 0 }, unjudged: 0 }, rejected: 0 } }))
      await page.goto(`${url}/app/people/1001`)
      await page.locator('ul.fit').first().waitFor()
      await say(page, job({ person_id: 1001 }))
      judged = true
      await say(page, job({ done: 1, fraction: 0.4 }))
      await page.waitForFunction(() => [...document.querySelectorAll('.fit .text')].some((x) => x.innerText.startsWith('Worth asking: Töpfert')))
      return ''
    },
  },
  {
    name: 'At 390 px Judge fits beside Run, with nothing to scroll sideways',
    viewport: { width: 390, height: 844 },
    async run(page) {
      await page.goto(`${url}/app/people`)
      await page.locator('.prow').first().waitFor()
      const wide = await page.evaluate(() => [document.scrollingElement.scrollWidth, innerWidth])
      if (wide[0] > wide[1]) return `the page is ${wide[0]} px wide in a window of ${wide[1]}`
      const r = await button(page).boundingBox()
      if (r.x < 0 || r.x + r.width > 390) return `Judge runs from ${r.x} to ${r.x + r.width}`
      const run = await page.locator('.list-pane .controls button.start').first().boundingBox()
      if (Math.abs(run.height - r.height) > 0.5) return `Run is ${run.height} px high, Judge ${r.height}`
      return ''
    },
  },
]

const browser = await chromium.launch()
let failed = 0
for (const w of walks) {
  const context = await browser.newContext({ viewport: w.viewport ?? { width: 1440, height: 860 } })
  const page = await context.newPage()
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
  // A request still on its way when a walk ends finds the page gone, so
  // the routes that read answers go first.
  await page.unrouteAll({ behavior: 'ignoreErrors' })
  await context.close()
}
await browser.close()
await server.close()
process.exit(failed ? 1 : 0)
