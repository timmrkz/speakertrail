// Walks through Rounds in Settings against the mock, in Chromium: a round
// from Claude pasted, refused for a line the app does not know, applied,
// shown on Searches and taken back, a round's points shown in Points
// now, set back to the start and undone, and the line on Searches after
// connecting with the best fit (#68). `make walks` runs them,
// and so does CI.
import { chromium } from 'playwright'
import { url, server } from './lib/mock.mjs'

const ROUND = `Speaker Trail round 1
add search: Jungunternehmerin Köln
add search: Gründerin nach dem Master Köln`

// Undo in the Edit menu, which the app sends the window as the Wails
// event undo, see menu.go.
const menu = (page, how) => page.evaluate((how) => window._wails.dispatchWailsEvent({ name: 'undo', data: how }), how)

const walks = [
  {
    name: 'A round is refused whole, applied whole, listed, and taken back',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const field = page.locator('#round-text')
      await field.waitFor()
      const apply = page.locator('form.paste button[type=submit]')
      // The walks of this file share a mock, so rounds from the one before
      // may be listed, taken back.
      const listed = await page.locator('details.round').count()

      // One line the app does not know refuses the round, and says which.
      await field.fill('Speaker Trail round 1\nexclude: Köln')
      if ((await apply.innerText()).trim() !== 'Apply round 1') return `Apply says "${await apply.innerText()}"`
      await apply.click()
      const note = page.locator('#round-err')
      await note.waitFor()
      if (!(await note.innerText()).includes('Line 2: the app does not know this line')) return `refused with "${await note.innerText()}"`
      if ((await page.locator('details.round').count()) !== listed) return 'a refused round is listed'

      await field.fill(ROUND)
      await apply.click()
      const round = page.locator('details.round[data-round="1"]:not(.back)')
      await round.waitFor()
      if (!(await round.getAttribute('open') !== null)) return 'the round just applied is not open'
      const said = await round.locator('.sub').innerText()
      if (!said.includes('2 searches added')) return `the round says "${said}"`
      if (!(await round.locator('pre.text').innerText()).startsWith('Speaker Trail round 1')) return 'the round does not show the text pasted'
      if ((await field.inputValue()) !== '') return 'the field still holds the round'
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      if (wide > 0) return `the page is ${wide} px wider than the window`

      await page.goto(`${url}/app/searches`)
      const row = page.locator('li.search', { hasText: 'Jungunternehmerin Köln' })
      await row.waitFor()
      if (!(await row.innerText()).includes('From round 1')) return `the search says "${await row.innerText()}"`

      await page.goto(`${url}/app/settings`)
      const back = page.locator('details.round[data-round="1"] summary button')
      await back.click()
      // It asks first, since Undo cannot bring the round back.
      await page.locator('dialog[open] button.danger').click()
      await page.locator('details.round[data-round="1"]:not(.back)').waitFor({ state: 'detached' })
      if (await page.locator('details.round summary button').count()) return 'a round taken back still offers Take back'
      const after = await page.evaluate(() => fetch('/api/sources?kind=profile_search').then((r) => r.json()))
      if (after.sources.some((s) => s.query === 'Jungunternehmerin Köln')) return 'a search the round added stayed after Take back'
      return ''
    },
  },
  {
    name: 'A round sets the points, Back to the start puts them back, and Undo takes that back',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const field = page.locator('#round-text')
      await field.waitFor()
      const apply = page.locator('form.paste button[type=submit]')
      const now = page.locator('.now .sub')
      const start = page.locator('.now button')
      await now.waitFor()
      // The walk before may have left points of its own.
      if ((await start.getAttribute('aria-disabled')) !== 'true') {
        await start.click()
        await page.locator('.now button[aria-disabled="true"]').waitFor()
      }
      if (!(await now.innerText()).startsWith('Who they are 40 · Active lately 30 · Near you 20 · Younger 10')) return `Points now says "${await now.innerText()}"`

      await field.fill('Speaker Trail round 7\npoints: Who they are 35')
      await apply.click()
      await page.locator('#round-err').waitFor()
      if (!(await page.locator('#round-err').innerText()).includes('add up to 95, not 100')) return `refused with "${await page.locator('#round-err').innerText()}"`

      await field.fill('Speaker Trail round 7\npoints: Works with people 5\npoints: Who they are 35\npoints: Younger 15')
      await apply.click()
      const round = page.locator('details.round[data-round="7"]:not(.back)')
      await round.waitFor()
      const line = round.locator('.pts', { hasText: 'Works with people' })
      if ((await line.innerText()).replace(/\s+/g, ' ').trim() !== 'Works with people 13 → 5') return `the round says "${await line.innerText()}"`
      if (!(await round.locator('.pts', { hasText: 'Who they are, at most' }).innerText()).includes('40 → 35')) return 'the round does not say Who they are went from 40 to 35'
      if ((await now.innerText()) !== 'Who they are 35 · Active lately 30 · Near you 20 · Younger 15 · Works with people 5') return `Points now says "${await now.innerText()}"`
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      if (wide > 0) return `the page is ${wide} px wider than the window`

      await start.click()
      await page.locator('.now button[aria-disabled="true"]').waitFor()
      if (!(await now.innerText()).startsWith('Who they are 40')) return `after Back to the start, Points now says "${await now.innerText()}"`
      await menu(page, 'undo')
      await page.locator('.now button:not([aria-disabled])').waitFor()
      if (!(await now.innerText()).startsWith('Who they are 35')) return `after Undo, Points now says "${await now.innerText()}"`

      await round.locator('summary button').click()
      await page.locator('dialog[open] button.danger').click()
      await round.waitFor({ state: 'detached' })
      if (!(await now.innerText()).startsWith('Who they are 40')) return `after Take back, Points now says "${await now.innerText()}"`
      return ''
    },
  },
  {
    name: 'Connecting with the best fit in People shows in the line on Searches',
    async run(page) {
      await page.goto(`${url}/app/searches`)
      await page.locator('li.search').first().waitFor()
      // The person at the top of People, connected as the button on them
      // does.
      const best = await page.evaluate(async () => {
        const r = await fetch('/api/people?sort=fit&filter=all').then((r) => r.json())
        const p = r.people[0]
        await fetch(`/api/people/${p.id}`, { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ connected: true }) })
        return p.id
      })
      if (!best) return 'People lists nobody'
      await page.reload()
      const line = page.locator('p.summary.top')
      await line.waitFor()
      const said = await line.innerText()
      // The walks share a mock, so the other width connected one already.
      if (said !== 'Your last connection was in the top 20 by fit' && !/^Of your last (\d+) connections, \1 were in the top 20 by fit$/.test(said)) return `the line says "${said}"`
      return ''
    },
  },
]

const browser = await chromium.launch()
let failed = 0
for (const w of walks) {
  for (const width of [390, 1280]) {
    const page = await browser.newPage({ viewport: { width, height: 860 } })
    const errors = []
    page.on('pageerror', (e) => { if (!e.message.includes('a walk threw this')) errors.push(e.message) })
    let wrong
    try {
      wrong = await w.run(page)
    } catch (e) {
      wrong = String(e).split('\n')[0]
    }
    if (!wrong && errors.length) wrong = `the page threw: ${errors.join(', ')}`
    console.log(`${wrong ? 'FAIL' : 'ok  '}\t${w.name}, ${width} px${wrong ? `\n\t${wrong}` : ''}`)
    if (wrong) failed++
    await page.close()
  }
}
await browser.close()
await server.close()
process.exit(failed ? 1 : 0)
