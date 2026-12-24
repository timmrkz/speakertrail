// Walks New against the real Go side, in Chromium: it holds everyone
// open, however long ago they came in, with no setting of days, since
// every profile has to be found there (Tim, 6 December 2026), and it
// shrinks as Tim connects with people or rejects them. It walks the
// number fields of Settings too. `make bridge-walks` runs it, and so
// does CI.
import { chromium } from 'playwright'
import { url, bridge, call, isAnswer } from '../lib/bridge.mjs'

const newButton = (page) => page.locator('main .filters button').filter({ hasText: /^New/ })

const walks0 = [
  {
    name: 'New holds everyone open, found long ago too, and Settings has no days for it',
    async run(page) {
      const answer = page.waitForResponse((r) => isAnswer(r, 'People'))
      await page.goto(`${url}/app/people`)
      const body = await (await answer).json()
      await page.locator('main .prow').first().waitFor()
      if (body.filter !== 'new') return `People opened on ${body.filter}`
      const oldest = Math.max(...body.people.map((p) => p.day ?? 0))
      if (oldest < 8) return `the oldest under New came in ${oldest} days ago, none over a week`
      if (body.people.length !== body.counts.new) return `New lists ${body.people.length} of ${body.counts.new}`
      const title = await newButton(page).getAttribute('title')
      if (title !== 'Everyone not yet connected, rejected or snoozed, the newest first') return `New says "${title}"`
      // The line above the oldest day says it.
      const line = page.locator('main .day', { hasText: new RegExp(`^${oldest} days$`) })
      await line.waitFor()
      await page.goto(`${url}/app/settings`)
      await page.locator('#set-profile_search_check_days').waitFor()
      if (await page.locator('#set-new_days').count()) return 'Settings still has the days of New'
      if (await page.locator('section.group h2', { hasText: /^People$/ }).count()) return 'Settings still has a group People'
      return ''
    },
  },
  {
    // Tim asked on 27 November 2026 that every number field step with the
    // arrow keys (#122). Up and Down step it, never below the least the
    // app takes, and leaving it saves what it says.
    name: 'Up and Down step a number, never below 0, and leaving the field saves it',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const field = page.locator('#set-profile_search_check_days')
      const foot = page.locator('.setting').filter({ has: field }).locator('.foot')
      const was = await field.inputValue()
      try {
        await field.focus()
        await page.keyboard.press('ArrowUp')
        if ((await field.inputValue()) !== String(Number(was) + 1)) return `after Up from ${was} the field says ${await field.inputValue()}`
        await field.blur()
        await foot.filter({ hasText: 'Saved' }).waitFor()
        for (let i = 0; i < Number(was) + 3; i++) await field.press('ArrowDown')
        if ((await field.inputValue()) !== '0') return `after Down past 0 the field says ${await field.inputValue()}`
        await field.blur()
        await foot.filter({ hasText: 'Saved' }).waitFor()
        const saved = (await call('Settings')).find((s) => s.key === 'profile_search_check_days').value
        if (saved !== 0) return `the app holds ${saved} days`
      } finally {
        // Put back as it was, for the walk after.
        await call('PatchSetting', 'profile_search_check_days', String(Number(was)))
      }
      return ''
    },
  },
  {
    name: 'A part of a day is refused, and the setting keeps what it had',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const field = page.locator('#set-profile_search_check_days')
      const was = await field.inputValue()
      await field.fill('2.5')
      await field.blur()
      await page.locator('.setting').filter({ has: field }).locator('.field-error', { hasText: 'whole number' }).waitFor()
      if ((await field.inputValue()) !== was) return `after 2.5 the field says ${await field.inputValue()}`
      return ''
    },
  },
  {
    // Tim, 29 November 2026: when I connect with somebody, they are not
    // new anymore, so New should shrink as I go through it. Connected or
    // rejected, a person leaves New, its count follows, and taking it
    // back brings them back. Connected, the person stays open and the same
    // button takes it back. Rejected, the next person opens, #155, and
    // Undo in the Edit menu takes it back.
    name: 'Connecting or rejecting a person under New takes them out of New, and taking it back brings them back',
    async run(page) {
      const count = () => newButton(page).locator('.n').innerText().then(Number)
      await page.goto(`${url}/app/people`)
      await page.locator('main .prow').first().waitFor()
      await newButton(page).click()
      await page.locator('main .filters button[aria-pressed="true"]').filter({ hasText: /^New/ }).waitFor()
      await page.locator('main .prow').nth(1).waitFor()
      await page.evaluate(() => window.__listening)
      const before = await count()
      const pane = page.locator('.detail-pane')
      for (const [what, button] of [['connected', pane.locator('button.connect')], ['rejected', pane.getByRole('button', { name: 'Not this person' })]]) {
        const row = page.locator('main .prow').first()
        const id = await row.getAttribute('id')
        await row.click()
        await button.click()
        await page.locator(`#${id}`).waitFor({ state: 'detached' })
        await newButton(page).locator('.n').filter({ hasText: new RegExp(`^${before - 1}$`) }).waitFor()
        if (!(await pane.isVisible())) return `${what}, the person closed`
        // Taken back, they are new again. Connect drafts their first
        // message, and pressed while it is written it stops the draft and
        // leaves them connected, which draft.mjs walks. So it is pressed
        // again once the page took the event that the draft is over (#236).
        if (what === 'connected') {
          await page.waitForFunction((id) => {
            const draft = window.__said.draft
            return draft && `person-row-${draft.person_id}` === id && draft.ended
          }, id)
          await button.click()
        } else {
          await bridge.menu(page, 'undo')
        }
        await page.locator(`#${id}`).waitFor()
        await newButton(page).locator('.n').filter({ hasText: new RegExp(`^${before}$`) }).waitFor()
        await page.keyboard.press('Escape')
      }
      return (await count()) === before ? '' : `New counts ${await count()} at the end, want ${before}`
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
