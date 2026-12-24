// Walks through Rounds in Settings against the real Go side, in Chromium: a round
// from Claude pasted, refused for a line the app does not know, applied,
// shown on Searches and taken back, a round's points shown in Points,
// set back to the start and undone, the newest three on the page and the
// whole history in All rounds, and the line on Searches after connecting
// with the best fit (#68), and a round that rejects people by their id.
// `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge, call } from '../lib/bridge.mjs'

const ROUND = `Speaker Trail round 1
add search: Jungunternehmerin Köln
add search: Gründerin nach dem Master Köln`

// Undo in the Edit menu, which the app sends the window as the Wails
// event undo, see menu.go.
const menu = (page, how) => bridge.menu(page, how)

// Someone under New, whose id a round cut short would name.
const paulId = (await call('People', { q: 'paul' })).people[0].id

const walks = [
  {
    name: 'A round is refused whole, applied whole, listed, and taken back',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const field = page.locator('#round-text')
      await field.waitFor()
      const apply = page.locator('form.paste button[type=submit]')
      // The walks of this file share a bridge, so rounds from the one before
      // may be listed, taken back.
      const listed = await page.locator('details.round').count()
      // Apply comes with something to apply.
      if (await apply.count()) return 'Apply shows with nothing pasted'

      // One line the app does not know refuses the round, and says which.
      await field.fill('Speaker Trail round 1\nexclude: Köln')
      if ((await apply.innerText()).trim() !== 'Apply round 1') return `Apply says "${await apply.innerText()}"`
      await apply.click()
      const note = page.locator('#round-err')
      await note.waitFor()
      if (!(await note.innerText()).includes('Line 2: the app does not know this line')) return `refused with "${await note.innerText()}"`
      if ((await page.locator('details.round').count()) !== listed) return 'a refused round is listed'

      // One too long is refused whole too, and the field keeps all of it.
      // The field once cut a round at 4000 characters without a word, in
      // the middle of an id, and the app rejected whoever had the id left.
      const long = `Speaker Trail round 1\n${'reject: 90001 90002 90003\n'.repeat(400)}reject: ${paulId}7`
      await field.fill(long)
      if ((await field.inputValue()) !== long) return `the field holds ${(await field.inputValue()).length} of the ${long.length} characters pasted`
      await apply.click()
      await note.filter({ hasText: 'at most' }).waitFor()

      await field.fill(ROUND)
      await apply.click()
      const round = page.locator('details.round[data-round="1"]:not(.back)')
      await round.waitFor()
      if (!(await round.getAttribute('open') !== null)) return 'the round just applied is not open'
      const said = await round.locator('.said').innerText()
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
      // Take back is in the newest round, opened.
      const opened = page.locator('details.round[data-round="1"]:not(.back)')
      if ((await opened.getAttribute('open')) === null) await opened.locator('summary').click()
      await opened.getByRole('button', { name: 'Take back' }).click()
      // It asks first, since Undo cannot bring the round back.
      await page.locator('dialog[open] button.danger').click()
      await page.locator('details.round[data-round="1"]:not(.back)').waitFor({ state: 'detached' })
      if (await page.locator('details.round.back[data-round="1"]').first().getByRole('button', { name: 'Take back' }).count()) return 'a round taken back still offers Take back'
      const after = await call('Searches', '')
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
      // Back to the start shows once the points moved.
      const start = page.locator('.now button')
      await now.waitFor()
      // The walk before may have left points of its own.
      if (await start.count()) {
        await start.click()
        await start.waitFor({ state: 'detached' })
      }
      if (!(await now.innerText()).startsWith('Who they are 40 · Active lately 30 · Near you 20 · Younger 10')) return `Points says "${await now.innerText()}"`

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
      if ((await now.innerText()) !== 'Who they are 35 · Active lately 30 · Near you 20 · Younger 15 · Works with people 5') return `Points says "${await now.innerText()}"`
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      if (wide > 0) return `the page is ${wide} px wider than the window`

      await start.click()
      await start.waitFor({ state: 'detached' })
      if (!(await now.innerText()).startsWith('Who they are 40')) return `after Back to the start, Points says "${await now.innerText()}"`
      await menu(page, 'undo')
      await start.waitFor()
      if (!(await now.innerText()).startsWith('Who they are 35')) return `after Undo, Points says "${await now.innerText()}"`

      if ((await round.getAttribute('open')) === null) await round.locator('summary').click()
      await round.getByRole('button', { name: 'Take back' }).click()
      await page.locator('dialog[open] button.danger').click()
      await round.waitFor({ state: 'detached' })
      if (!(await now.innerText()).startsWith('Who they are 40')) return `after Take back, Points says "${await now.innerText()}"`
      return ''
    },
  },
  {
    name: 'The page shows the newest three rounds, and All rounds the whole history',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      await page.locator('#round-text').waitFor()
      // Four rounds, put in place and taken back as the app would, so
      // the history holds at least four whatever the walks before left.
      const total = await page.evaluate(async () => {
        for (let n = 41; n <= 44; n++) {
          try {
            await window.__call('ApplyRound', `Speaker Trail round ${n}\nadd search: Tanzschule Inhaberin ${n} Köln`)
          } catch (e) {
            return `round ${n}: ${e.message}`
          }
        }
        // Round 41 stays in place, the newest in place, under All rounds.
        for (let n = 44; n >= 42; n--) await window.__call('TakeBackRound', n)
        return (await window.__call('Rounds')).rounds.length
      })
      if (typeof total === 'string') return total
      await page.reload()
      const card = page.locator('section[aria-labelledby="rounds-head"]')
      await card.locator('details.round').first().waitFor()
      const shown = await card.locator('details.round').count()
      if (shown !== 3) return `the page shows ${shown} rounds, not 3`
      const more = card.getByRole('button', { name: `All ${total} rounds` })
      await more.click()
      const sheet = page.getByRole('dialog', { name: 'All rounds' })
      await sheet.locator('details.round').first().waitFor()
      const all = await sheet.locator('details.round').count()
      if (all !== total) return `All rounds lists ${all} of ${total}`
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      if (wide > 0) return `the page is ${wide} px wider than the window`
      // Take back from the sheet asks first, and Escape answers the
      // question, not the sheet under it.
      const kept = sheet.locator('details.round[data-round="41"]:not(.back)')
      await kept.locator('summary').click()
      await kept.getByRole('button', { name: 'Take back' }).click()
      const ask = page.locator('dialog[open]')
      await ask.waitFor()
      await page.keyboard.press('Escape')
      await ask.waitFor({ state: 'detached' })
      if (!(await sheet.isVisible())) return 'Escape on the question closed the sheet'
      await kept.getByRole('button', { name: 'Take back' }).click()
      await page.locator('dialog[open] button.danger').click()
      await kept.waitFor({ state: 'detached' })
      await page.keyboard.press('Escape')
      await sheet.waitFor({ state: 'detached' })
      return ''
    },
  },
  {
    name: 'Connecting with the best fit in People shows in the line on Searches',
    async run(page) {
      await page.goto(`${url}/app/searches`)
      await page.locator('li.search').first().waitFor()
      // The person at the top of New, connected as the button on them
      // does. The fit puts them in the top 20 of the few open people.
      const best = await page.evaluate(async () => {
        const r = await window.__call('People', { filter: 'new' })
        const p = r.people[0]
        await window.__call('PatchPerson', p.id, { connected: true })
        return p.id
      })
      if (!best) return 'People lists nobody'
      await page.reload()
      const line = page.locator('p.summary.top')
      await line.waitFor()
      const said = await line.innerText()
      // The walks share a bridge, so the other width connected one already.
      if (said !== 'Your last connection was in the top 20 by fit' && !/^Of your last (\d+) connections, \1 were in the top 20 by fit$/.test(said)) return `the line says "${said}"`
      return ''
    },
  },
  {
    name: 'A round rejects people by their id, and Take back opens them again',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const field = page.locator('#round-text')
      await field.waitFor()
      const people = (filter) => call('People', { filter }).then((j) => j.people)
      const open = (await people('new')).slice(0, 2)
      if (open.length < 2) return 'the mock has fewer than 2 open people'
      const before = (await people('rejected')).length
      // An id nobody has is left out, not refused.
      await field.fill(`Speaker Trail round 7\nreject: ${open[0].id}, ${open[1].id} 999999`)
      await page.locator('form.paste button[type=submit]').click()
      const round = page.locator('details.round[data-round="7"]:not(.back)')
      await round.waitFor()
      const said = await round.locator('.said').innerText()
      if (!said.includes('2 people rejected')) return `the round says "${said}"`
      if (!(await round.textContent()).includes('Rejected 2 people')) return 'the round does not say how many it rejected'
      const names = await round.locator('.names[data-personal]').innerText()
      if (!open.every((p) => names.includes(p.name))) return `the round names "${names}", not whom it rejected`
      const rejected = await people('rejected')
      if (rejected.length !== before + 2 || !open.every((p) => rejected.some((r) => r.id === p.id))) return `${rejected.length - before} more rejected, want the 2`
      await round.getByRole('button', { name: 'Take back' }).click()
      const ask = page.locator('dialog[open]')
      if (!(await ask.innerText()).includes('the people it rejected are open again')) return 'Take back does not say the people come back'
      await ask.locator('button.danger').click()
      await page.locator('details.round[data-round="7"]:not(.back)').waitFor({ state: 'detached' })
      if ((await people('rejected')).length !== before) return 'Take back left people rejected'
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
await bridge.close()
process.exit(failed ? 1 : 0)
