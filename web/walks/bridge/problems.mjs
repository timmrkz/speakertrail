// Walks what goes wrong against the real Go side, in Chromium: each control that
// fails says so at itself, in words that say what to do, never in a toast
// over the window (Tim, testing #60 on 22 November 2026, #72). The app
// refuses with page.route, as it does when it cannot write its file. A
// person's row of buttons is walked in person.mjs beside it, the first
// message in walks/bridge/draft.mjs. `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'

const refuse = (page, glob, method, error = 'The file could not be written.') =>
  page.route(glob, (route) => route.request().method() === method
    ? route.fulfill({ status: 500, json: { error } })
    : route.fallback())

// What a line says, the Report beside it included.
const words = async (line) => (await line.innerText()).trim()

const walks0 = [
  {
    name: 'Pausing a search the app refuses says so on its row, with Report and no toast, and goes with the next click',
    async run(page) {
      await refuse(page, '**/api/sources/*', 'PATCH')
      await page.goto(`${url}/app/searches`)
      await page.locator('li.search').first().waitFor()
      // The row by its words, since a paused search moves down the list.
      const query = await page.locator('li.search').first().locator('b').innerText()
      const first = page.locator('li.search').filter({ has: page.locator(`b:text-is("${query}")`) })
      await first.locator('button.toggle').click()
      const line = first.locator('.problem')
      await line.waitFor()
      if ((await words(line)) !== 'The file could not be written. Report') return `the row says ${JSON.stringify(await words(line))}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      if ((await first.locator('button.toggle').innerText()) !== 'Pause') return 'the search shows as paused'
      if ((await page.locator('.problem').count()) !== 1) return 'it shows somewhere else too'
      await page.unroute('**/api/sources/*')
      await first.locator('button.toggle').click()
      await first.locator('button.toggle', { hasText: 'Resume' }).waitFor()
      if (await line.count()) return 'the line stays after pausing worked'
      // Put back as it was, for the walks after.
      await first.locator('button.toggle').click()
      await first.locator('button.toggle', { hasText: 'Pause' }).waitFor()
      return ''
    },
  },
  {
    name: 'Removing an exclusion the app refuses says so under its field, and a search typed with no words says what it needs there',
    async run(page) {
      await refuse(page, '**/api/exclusions/*', 'DELETE')
      await page.goto(`${url}/app/searches`)
      await page.locator('details.exclusions summary').click()
      const chip = page.locator('li.phrase').first()
      await chip.waitFor()
      await chip.locator('button.remove').click()
      const line = page.locator('details.exclusions .problem')
      await line.waitFor()
      if ((await words(line)) !== 'The file could not be written. Report') return `the line says ${JSON.stringify(await words(line))}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      if (!(await chip.isVisible())) return 'the exclusion went'
      await page.locator('form.add button[type="submit"]').first().click()
      const needs = page.locator('#search-err')
      await needs.waitFor()
      if ((await words(needs)) !== 'Enter a kind of person and a place, like Yogalehrerin Köln') return `the search says ${JSON.stringify(await words(needs))}`
      // A search there already is not something that went wrong, so it
      // offers no Report.
      const query = await page.locator('li.search b').first().innerText()
      await page.locator('#new-search').fill(query)
      await page.locator('form.add button[type="submit"]').first().click()
      await needs.filter({ hasText: 'there already' }).waitFor()
      if (await needs.getByRole('button', { name: 'Report' }).count()) return 'a search there already offers Report'
      return ''
    },
  },
  {
    name: 'Run the app refuses says why under Run, with no toast, and goes once a run starts',
    async run(page) {
      await page.route('**/api/runs', (route) => route.request().method() === 'POST'
        ? route.fulfill({ status: 409, json: { error: 'Paste the Exa key in Settings first.' } })
        : route.fallback())
      await page.goto(`${url}/app/people`)
      const run = page.locator('.controls button.start', { hasText: 'Run' })
      await run.click()
      const line = page.locator('.controls .problem')
      await line.waitFor()
      // Theirs to put right, so no Report.
      if ((await words(line)) !== 'Paste the Exa key in Settings first.') return `the line says ${JSON.stringify(await words(line))}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      if ((await run.innerText()).trim() !== 'Run') return `the button says ${await run.innerText()}`
      await page.unroute('**/api/runs')
      await run.click()
      await line.waitFor({ state: 'detached' })
      await page.locator('.controls button.start', { hasText: 'Stop' }).click()
      await page.locator('.controls button.start', { hasText: 'Run' }).waitFor()
      return ''
    },
  },
  {
    // Links added whose profiles wait for the Exa key say so under Run,
    // where they went in, not in a toast.
    name: 'Links added that wait for the Exa key say so under Run, with no toast',
    async run(page) {
      await page.route('**/api/people', (route) => route.request().method() === 'POST'
        ? route.fulfill({ json: { run: 0, new: [], here: [], connected: [], other: 0, drafting: false, wait: 'Add the Exa key in Settings first, runs ask Exa for the profiles' } })
        : route.fallback())
      await page.goto(`${url}/app/people`)
      const field = page.locator('main .search input')
      await field.fill('https://www.linkedin.com/in/example-nobody-here')
      await field.press('Enter')
      const line = page.locator('.controls .problem')
      await line.waitFor()
      if ((await words(line)) !== 'Added. Add the Exa key in Settings first, runs ask Exa for the profiles') return `the line says ${JSON.stringify(await words(line))}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      return ''
    },
  },
  {
    // The app decides what a key of nothing is, and only Remove removes
    // the key (#107).
    name: 'Saving an Exa key of only spaces says what it needs under the field and keeps the key, Remove removes it',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const state = page.locator('#exa-key').locator('xpath=ancestor::form').locator('.key')
      await state.filter({ hasText: 'Saved' }).waitFor()
      await page.locator('#exa-key').fill('   ')
      await page.getByRole('button', { name: 'Save', exact: true }).click()
      const line = page.locator('#exa-key').locator('xpath=ancestor::form').locator('.field-error')
      await line.waitFor()
      if ((await words(line)) !== 'Paste the key from dashboard.exa.ai') return `the line says ${JSON.stringify(await words(line))}`
      if (!(await state.innerText()).startsWith('Saved')) return `the key says ${JSON.stringify(await state.innerText())}`
      await page.getByRole('button', { name: 'Remove', exact: true }).click()
      await state.filter({ hasText: 'Not saved yet' }).waitFor()
      // Put back as it was, for the walks after.
      await page.locator('#exa-key').fill('invented')
      await page.getByRole('button', { name: 'Save', exact: true }).click()
      await state.filter({ hasText: 'Saved' }).waitFor()
      return ''
    },
  },
  {
    // Undo in the Edit menu has no control of its own, so what went wrong
    // with it is a toast, as Tim chose on 27 November 2026.
    name: 'Undo in the Edit menu the app refuses says so in a toast',
    async run(page) {
      await page.route('**/api/undo', (route) => route.fulfill({ status: 500, json: { error: 'The file could not be written.' } }))
      await page.goto(`${url}/app/searches`)
      await page.locator('li.search').first().waitFor()
      await bridge.menu(page, 'undo')
      await page.locator('.toast.bad', { hasText: 'The file could not be written.' }).waitFor()
      if (await page.locator('.problem').count()) return 'it shows at a control too'
      return ''
    },
  },  {
    // CI on #189, 6 December 2026: Enter on a link added nobody, now and
    // then. A list read again quietly while the search was being asked,
    // after a run or, here, a verdict, said it was no longer loading, and
    // Enter went by the answer before, which held no links. Enter waits
    // for the answer to its own words. It comes last, since judging
    // changes the people.
    name: 'Enter on a link waits for the answer to the link, though the list reads again meanwhile',
    async run(page) {
      await fetch(`${url}/bridge/profile-texts`, { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ 1000: '# Lea Probe\n\nPersonal Trainerin, selbstständig in Köln.' }) })
      await page.route('**/api/people', (route) => route.request().method() === 'POST'
        ? route.fulfill({ json: { run: 0, new: [], here: [], connected: [], other: 0, drafting: false, wait: 'Add the Exa key in Settings first, runs ask Exa for the profiles' } })
        : route.fallback())
      // The first answer to the link waits until let go.
      let letGo
      const held = new Promise((r) => (letGo = r))
      let asked
      const seen = new Promise((r) => (asked = r))
      let first = true
      await page.route('**/api/people?*', async (route) => {
        if (!first || !route.request().url().includes('linkedin')) return route.fallback()
        first = false
        asked()
        await held
        return route.fallback()
      })
      await page.goto(`${url}/app/people`)
      await page.locator('main .prow').first().waitFor()
      await page.evaluate(() => window.__listening)
      const field = page.locator('main .search input')
      await field.fill('https://www.linkedin.com/in/example-nobody-here')
      await field.press('Enter')
      await seen
      // The model judges Lea, and the list reads again, quietly.
      const started = await fetch(`${url}/api/judge`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ from: 'open' }) })
      if (!started.ok) return `Judge answered ${started.status}`
      await page.waitForFunction(() => window.__said?.judge?.state === 'done')
      letGo()
      const line = page.locator('.controls .problem')
      await line.waitFor()
      if ((await words(line)) !== 'Added. Add the Exa key in Settings first, runs ask Exa for the profiles') return `the line says ${JSON.stringify(await words(line))}`
      return ''
    },
  },  {
    // An Enter whose link the app could not read is over: the same link
    // pasted again later is only a search until Enter is pressed again.
    name: 'Enter on a link the app could not read adds nobody later by itself',
    async run(page) {
      const posts = []
      await page.route('**/api/people', (route) => {
        if (route.request().method() !== 'POST') return route.fallback()
        posts.push(route.request().postData())
        return route.fulfill({ json: { run: 0, new: [], here: [], connected: [], other: 0, drafting: false, wait: '' } })
      })
      let first = true
      await page.route('**/api/people?*', (route) => {
        if (!first || !route.request().url().includes('linkedin')) return route.fallback()
        first = false
        return route.fulfill({ status: 500, json: { error: 'The file could not be read.' } })
      })
      await page.goto(`${url}/app/people`)
      await page.locator('main .prow').first().waitFor()
      const field = page.locator('main .search input')
      const link = 'https://www.linkedin.com/in/example-nobody-here'
      const answer = (q) => page.waitForResponse((r) => new URL(r.url()).searchParams.get('q') === q)
      let asked = answer(link)
      await field.fill(link)
      await field.press('Enter')
      if ((await asked).status() !== 500) return 'the link was read the first time'
      asked = answer('yoga')
      await field.fill('yoga')
      await asked
      asked = answer(link)
      await field.fill(link)
      await asked
      await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add')
      if (posts.length) return `the link was added without Enter, ${posts.length} times`
      return ''
    },
  },
]

const walks = walks0.filter((w) => !process.env.ONLY || w.name.includes(process.env.ONLY))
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
  await context.close()
}
await browser.close()
await bridge.close()
process.exit(failed ? 1 : 0)
