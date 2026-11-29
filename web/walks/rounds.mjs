// Walks through Rounds in Settings against the mock, in Chromium: a round
// from Claude pasted, refused for a line the app does not know, applied,
// shown on Searches and taken back (#68). `make walks` runs them, and so
// does CI.
import { chromium } from 'playwright'
import { url, server } from './lib/mock.mjs'

const ROUND = `Speaker Trail round 1
add search: Jungunternehmerin Köln
add search: Gründerin nach dem Master Köln`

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
      await page.locator('details.round[data-round="1"]:not(.back)').waitFor({ state: 'detached' })
      if (await page.locator('details.round summary button').count()) return 'a round taken back still offers Take back'
      const after = await page.evaluate(() => fetch('/api/sources?kind=profile_search').then((r) => r.json()))
      if (after.sources.some((s) => s.query === 'Jungunternehmerin Köln')) return 'a search the round added stayed after Take back'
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
