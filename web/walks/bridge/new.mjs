// Walks the setting new_days against the real Go side, in Chromium: it sits under
// People in Settings, and New on People holds and says as many days as it
// gives. Tim asked for it on 27 November 2026. `make bridge-walks` runs it, and
// so does CI.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'

const newButton = (page) => page.locator('main .filters button').filter({ hasText: /^New/ })

// Types a number of days into the setting and leaves it, which saves it.
async function setDays(page, days) {
  await page.goto(`${url}/app/settings`)
  const field = page.locator('#set-new_days')
  await field.fill(String(days))
  await field.blur()
  await page.locator('.setting').filter({ has: field }).locator('.foot', { hasText: 'Saved' }).waitFor()
}

// What New shows on People, and what the app says it holds.
async function shown(page) {
  const answer = page.waitForResponse((r) => r.url().includes('/api/people?'))
  await page.goto(`${url}/app/people`)
  const body = await (await answer).json()
  await page.locator('main .prow').first().waitFor()
  const button = newButton(page)
  await button.locator('.n').filter({ hasText: String(body.counts.new) }).waitFor()
  return { title: await button.getAttribute('title'), count: body.counts.new }
}

const walks0 = [
  {
    name: 'How long someone stays under New is a setting under People in Settings, a week until it is changed',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const group = page.locator('section.group').filter({ has: page.locator('h2', { hasText: /^People$/ }) })
      await group.locator('#set-new_days').waitFor()
      const value = await group.locator('#set-new_days').inputValue()
      if (value !== '7') return `the setting starts at ${value}, not 7`
      if (await page.locator('section.group').filter({ has: page.locator('h2', { hasText: /^Searches$/ }) }).locator('#set-new_days').count()) {
        return 'the setting is under Searches too'
      }
      return ''
    },
  },
  {
    name: 'New holds and says as many days as the setting gives',
    async run(page) {
      const week = await shown(page)
      if (week.title !== 'Found in the last 7 days or back from a snooze, not yet connected or rejected') return `with a week New says "${week.title}"`
      try {
        await setDays(page, 1)
        const day = await shown(page)
        if (day.title !== 'Found in the last day or back from a snooze, not yet connected or rejected') return `with one day New says "${day.title}"`
        if (day.count >= week.count) return `New holds ${day.count} with one day and ${week.count} with 7`
        await setDays(page, 60)
        const longer = await shown(page)
        if (longer.title !== 'Found in the last 60 days or back from a snooze, not yet connected or rejected') return `with 60 days New says "${longer.title}"`
        if (longer.count < week.count) return `New holds ${longer.count} with 60 days and ${week.count} with 7`
      } finally {
        // Put back as it was, for the walk after.
        await setDays(page, 7)
      }
      return ''
    },
  },
  {
    // Tim asked on 27 November 2026 that every number field step with the
    // arrow keys (#122). Up and Down step it, never below the least the
    // app takes, and leaving it saves what it says.
    name: 'Up and Down step the days, never below one, and leaving the field saves them',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const field = page.locator('#set-new_days')
      const foot = page.locator('.setting').filter({ has: field }).locator('.foot')
      try {
        await field.focus()
        await page.keyboard.press('ArrowUp')
        if ((await field.inputValue()) !== '8') return `after Up the field says ${await field.inputValue()}`
        await field.blur()
        await foot.filter({ hasText: 'Saved' }).waitFor()
        for (let i = 0; i < 9; i++) await field.press('ArrowDown')
        if ((await field.inputValue()) !== '1') return `after Down nine times from 8 the field says ${await field.inputValue()}`
        await field.blur()
        await foot.filter({ hasText: 'Saved' }).waitFor()
        const saved = await page.evaluate(async () => (await (await fetch('/api/settings')).json()).settings.find((s) => s.key === 'new_days').value)
        if (saved !== 1) return `the app holds ${saved} days`
      } finally {
        // Put back as it was, for the walk after, when it changed.
        await page.goto(`${url}/app/settings`)
        if ((await page.locator('#set-new_days').inputValue()) !== '7') await setDays(page, 7)
      }
      return ''
    },
  },
  {
    name: 'No day and a part of a day are refused, and the setting keeps what it had',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const field = page.locator('#set-new_days')
      await field.fill('2.5')
      await field.blur()
      await page.locator('.setting').filter({ has: field }).locator('.field-error', { hasText: 'whole number' }).waitFor()
      if ((await field.inputValue()) !== '7') return `after 2.5 the field says ${await field.inputValue()}`
      await field.fill('0')
      await field.blur()
      await page.locator('.setting').filter({ has: field }).locator('.field-error', { hasText: '1 day or more' }).waitFor()
      if ((await field.inputValue()) !== '7') return `after 0 the field says ${await field.inputValue()}`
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
        // Taken back, they are new again.
        if (what === 'connected') await button.click()
        else await bridge.menu(page, 'undo')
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
