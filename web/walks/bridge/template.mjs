// Walks the first message template in Settings against the real Go side, in
// Chromium: the example, a variation
// changed, refused and undone from the Edit menu, a part added and
// removed, the first template put back, and 390 px. The app checks
// changes in internal/store/template.go. `make bridge-walks` runs them,
// and so does CI.
import { url, bridge, callPath, argsOf, isAnswer } from '../lib/bridge.mjs'
import { drawn, reads } from '../lib/settled.mjs'
import { end, walk } from '../lib/walk.mjs'

const tpl = (page) => page.locator('section.template')
const part = (page, name) => tpl(page).locator('details.part').filter({ has: page.locator(`summary .name:text-is("${name}")`) })
const toastUndo = (page) => page.locator('.toast button').filter({ hasText: 'Undo' })
// Undo or Redo from the Edit menu, which the app hands the page as the
// event undo, see menu.go.
const menu = (page, how) => bridge.menu(page, how)
const saved = (page, name) => page.evaluate((name) => window.__call('Template').then((t) => t.parts.find((p) => p.name === name)?.variations), name)
const example = (page) => tpl(page).locator('.example-text')

async function settings(page) {
  // Every walk starts from Tim's first template.
  await page.goto(`${url}/app/settings`)
  await page.evaluate(() => window.__call('ResetTemplate'))
  await page.reload()
  await tpl(page).locator('details.part').first().waitFor()
  await page.waitForFunction(() => document.querySelector('section.template .example-text')?.textContent?.includes('[reason]'))
}

const walks = [
  {
    name: 'The template shows every part, origin open and first, the rest by name, and an example of how they fit',
    async run(page) {
      await settings(page)
      const names = await tpl(page).locator('summary .name').allInnerTexts()
      // Origin first, where the message starts, and the rest by name.
      if (names.join(' ') !== 'origin condition ending extra greeting hook_frame intensity invitation invite_verb opener podcast question signoff') return `the parts are ${names.join(' ')}`
      if (!(await part(page, 'origin').evaluate((d) => d.open))) return 'origin is closed'
      if (await part(page, 'opener').evaluate((d) => d.open)) return 'opener is open from the start'
      const text = await example(page).innerText()
      if (!/^Hallo \[first_name\],\n\n/.test(text) || !text.includes('als [portrait] zu erzählen') || !text.includes('Liebe Grüße, Tim')) return `the example reads ${JSON.stringify(text)}`
      const count = await part(page, 'opener').locator('.count').innerText()
      if (count !== '7 variations') return `opener says ${count}`
      return ''
    },
  },
  {
    // Tim, 22 November 2026, #71: Undo and Redo in the Edit menu, in
    // place of the toast's Undo.
    name: 'A variation saves when it is left, shows in the example, and Undo in the Edit menu puts it back',
    async run(page) {
      await settings(page)
      await part(page, 'greeting').locator('summary').click()
      const box = part(page, 'greeting').locator('li.variation:not(.add) textarea').first()
      await box.fill('Servus')
      await box.blur()
      await page.waitForFunction(() => document.querySelector('section.template .example-text')?.textContent?.startsWith('Servus [first_name]'))
      const kept = await saved(page, 'greeting')
      if (JSON.stringify(kept) !== '["Servus"]') return `the app kept ${JSON.stringify(kept)}`
      if (!(await tpl(page).locator('button.reset').count())) return 'nothing offers the first template back'
      if (await toastUndo(page).count()) return 'a toast offers Undo, which the Edit menu has now'
      await menu(page, 'undo')
      await page.waitForFunction(() => document.querySelector('section.template .example-text')?.textContent?.startsWith('Hallo [first_name]'))
      if ((await box.inputValue()) !== 'Hallo') return `after Undo the box reads ${await box.inputValue()}`
      await menu(page, 'redo')
      await page.waitForFunction(() => document.querySelector('section.template .example-text')?.textContent?.startsWith('Servus [first_name]'))
      if ((await box.inputValue()) !== 'Servus') return `after Redo the box reads ${await box.inputValue()}`
      return ''
    },
  },
  {
    name: 'A change shows in the same example, so the example keeps its shape',
    async run(page) {
      await settings(page)
      const before = await example(page).innerText()
      await part(page, 'greeting').locator('summary').click()
      const box = part(page, 'greeting').locator('li.variation:not(.add) textarea').first()
      await box.fill('Servus')
      await box.blur()
      await page.waitForFunction(() => document.querySelector('section.template .example-text')?.textContent?.startsWith('Servus'))
      const after = await example(page).innerText()
      if (after !== before.replace(/^Hallo/, 'Servus')) return `the example became\n${after}\nnot\n${before.replace(/^Hallo/, 'Servus')}`
      return ''
    },
  },
  {
    name: 'One part is open at a time, and every × and + sits in one column of one size',
    async run(page) {
      await settings(page)
      await part(page, 'greeting').locator('summary').click()
      await page.waitForFunction(() => document.querySelectorAll('section.template details.part[open]').length === 1)
      const open = await tpl(page).locator('details.part[open] summary .name').innerText()
      if (open !== 'greeting') return `${open} is open, not greeting`
      const icons = await tpl(page).locator('summary button.remove-part, .variation .btn, .add-part .btn').evaluateAll((bs) =>
        bs.filter((b) => b.offsetParent).map((b) => { const r = b.getBoundingClientRect(); return [Math.round(r.right), Math.round(r.width), Math.round(r.height)].join(' ') }))
      const kinds = [...new Set(icons)]
      if (icons.length < 15 || kinds.length !== 1) return `the icons end at, are wide and high: ${kinds.join(', ')}`
      if (await tpl(page).locator('button', { hasText: 'Remove greeting' }).count()) return 'a second button still removes greeting'
      // The new box has no button, and ends where the boxes above it end.
      const ends = await part(page, 'greeting').locator('li.variation textarea').evaluateAll((ts) => [...new Set(ts.map((t) => Math.round(t.getBoundingClientRect().right)))])
      if (ends.length !== 1) return `the boxes of greeting end at ${ends.join(', ')}`
      return ''
    },
  },
  {
    name: 'A save leaves New example as it is, only its own press makes it wait',
    async run(page) {
      await settings(page)
      await page.evaluate(() => {
        window.flips = 0
        const b = [...document.querySelectorAll('section.template .example button')][0]
        new MutationObserver(() => window.flips++).observe(b, { attributes: true, attributeFilter: ['disabled'] })
      })
      await part(page, 'greeting').locator('summary').click()
      const box = part(page, 'greeting').locator('li.variation:not(.add) textarea').first()
      await box.fill('Servus')
      await box.blur()
      await page.waitForFunction(() => document.querySelector('section.template .example-text')?.textContent?.startsWith('Servus'))
      const flips = await page.evaluate(() => window.flips)
      if (flips) return `New example went grey and back ${flips / 2} times on a save`
      return ''
    },
  },
  {
    name: 'The part clicked stays under the pointer when the one above it closes, in WebKit too',
    viewport: { width: 1100, height: 700 },
    async run(page) {
      for (const anchoring of ['auto', 'none']) {
        await settings(page)
        // WebKit keeps nothing in place when content above it shrinks.
        await page.addStyleTag({ content: `* { overflow-anchor: ${anchoring} !important }` })
        const row = part(page, 'ending').locator('summary')
        await row.scrollIntoViewIfNeeded()
        const was = (await row.boundingBox()).y
        await row.click()
        await page.waitForFunction(() => document.querySelectorAll('section.template details.part[open]').length === 1)
        await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => r())))
        const now = (await row.boundingBox()).y
        if (Math.abs(now - was) > 1) return `with overflow-anchor ${anchoring} the row moved from ${was} to ${now}`
      }
      return ''
    },
  },
  {
    name: 'Tab from one variation to the next keeps what is typed in both',
    async run(page) {
      await settings(page)
      await part(page, 'opener').locator('summary').click()
      const boxes = part(page, 'opener').locator('li.variation:not(.add) textarea')
      await boxes.nth(0).fill('erstens')
      // Tab goes to its ×, then to the next variation, while the first
      // saves.
      await boxes.nth(0).press('Tab')
      await page.keyboard.press('Tab')
      await page.keyboard.press('ControlOrMeta+a')
      await page.keyboard.type('zweitens')
      const focused = await page.evaluate(() => document.activeElement?.getAttribute('aria-label'))
      if (focused !== 'Variation 2 of opener') return `after Tab the focus is on ${focused}`
      await boxes.nth(1).blur()
      await page.waitForFunction(() => window.__call('Template').then((t) => {
        const v = t.parts.find((p) => p.name === 'opener').variations
        return v[0] === 'erstens' && v[1] === 'zweitens'
      }))
      const shown = await boxes.evaluateAll((ts) => ts.slice(0, 2).map((t) => t.value))
      if (shown.join(',') !== 'erstens,zweitens') return `the boxes read ${shown}`
      return ''
    },
  },
  {
    name: 'A variation that uses a part there is not is refused and says why, Escape keeps it, and Cmd+Z puts back the one before',
    async run(page) {
      const answered = await reads(page)
      await settings(page)
      await part(page, 'ending').locator('summary').click()
      const box = part(page, 'ending').locator('li.variation:not(.add) textarea').first()
      const was = await box.inputValue()
      await box.fill('#nope# kennen zu lernen.')
      await box.blur()
      await part(page, 'ending').locator('.field-error').filter({ hasText: 'uses #nope#, and there is no part of that name' }).waitFor()
      // Escape leaves the box, which asks the app again. It answers only
      // after Cmd+Z, and says no to what is no longer in the box.
      const again = Promise.withResolvers()
      const held = Promise.withResolvers()
      await page.route(`**${callPath('PutTemplatePart')}`, async (route) => {
        again.resolve()
        await held.promise
        await route.continue()
      })
      await box.focus()
      await box.press('Escape')
      await again.promise
      if ((await box.inputValue()) !== '#nope# kennen zu lernen.') return `Escape left ${JSON.stringify(await box.inputValue())}`
      await box.focus()
      await bridge.menu(page, 'undo')
      if ((await box.inputValue()) !== was) return `Cmd+Z left ${JSON.stringify(await box.inputValue())}`
      if (await part(page, 'ending').locator('.field-error').count()) return 'the error stayed after Cmd+Z'
      held.resolve()
      await answered(callPath('PutTemplatePart'), 2)
      if (await part(page, 'ending').locator('.field-error').count()) return 'the error came back with a late answer about what Cmd+Z took away'
      return ''
    },
  },
  {
    // Tim, 29 November 2026: a whole message pasted as a second variation
    // of origin, for an A/B test, showed an error toast, because the
    // window read it as a LinkedIn page. It stays the box's, with its
    // line breaks. On 30 November: it is added the moment it is pasted,
    // and an empty box waits for the next, with no + to press.
    name: 'A message pasted as a new variation of origin is added at once, keeps its lines, and a new empty box waits',
    async run(page) {
      await settings(page)
      const p = part(page, 'origin')
      const box = p.locator('li.add textarea')
      const kept = p.locator('li.variation:not(.add) textarea')
      if (await p.locator('li.add button').count()) return 'the new box still has a button'
      await box.focus()
      const message = '#greeting# #first_name#,\n\n#opener#. #hook_frame# #reason#\n\nDeswegen würde ich total gern ein Porträt von dir machen, als Mensch und #portrait#.\n\n#signoff#'
      // A paste the window took would be stopped and ask the app in the
      // same turn, so both are read right after it.
      const left = await page.evaluate((text) => {
        const asked = []
        const fetched = window.fetch
        window.fetch = (u, o) => (asked.push(String(u)), fetched(u, o))
        const data = new DataTransfer()
        data.setData('text/plain', text)
        const e = new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true })
        document.activeElement.dispatchEvent(e)
        window.fetch = fetched
        return { stopped: e.defaultPrevented, asked }
      }, message)
      if (left.stopped) return 'the window took the paste from the box'
      if (left.asked.some((u) => /\/bridge\/call\/(People|Person|PastePage|AddPeople)$/.test(u))) return `the paste asked the app ${left.asked.join(', ')}`
      // A synthetic paste puts no text in, so the text goes in as the
      // browser puts a paste in.
      const put = (text) => page.evaluate((text) => {
        const box = document.activeElement
        box.value = text
        box.dispatchEvent(new InputEvent('input', { inputType: 'insertFromPaste', bubbles: true }))
      }, text)
      await put(message)
      await kept.nth(1).waitFor()
      if (await page.locator('.toast-region .toast', { hasText: 'LinkedIn' }).count()) return 'a toast about a LinkedIn page showed'
      const now = await saved(page, 'origin')
      if (now?.length !== 2 || now[1] !== message) return `the app kept ${JSON.stringify(now)}`
      if ((await p.locator('.count').innerText()) !== '2 variations') return `origin says ${await p.locator('.count').innerText()}`
      if ((await box.inputValue()) !== '') return 'the new box still holds the variation'
      // Empty, it is one line again, as high as a box of one line.
      const high = await box.evaluate((t) => t.offsetHeight)
      const line = await part(page, 'greeting').locator('li.variation:not(.add) textarea').first().evaluate((t) => t.offsetHeight)
      if (high !== line) return `the empty new box is ${high} px high, a box of one line ${line} px`
      // The empty box waits for the next paste, which is a third
      // variation, never more of the second.
      if (!(await box.evaluate((t) => t === document.activeElement))) return 'the new box lost the focus'
      await put('Variante C')
      await kept.nth(2).waitFor()
      const three = await saved(page, 'origin')
      if (three.length !== 3 || three[1] !== message || three[2] !== 'Variante C') return `a second paste left ${JSON.stringify(three)}`

      // Every save of origin from here on is counted.
      let release
      const held = new Promise((r) => (release = r))
      let sent = 0
      let hit
      const asked = new Promise((r) => (hit = r))
      await page.route(`**${callPath('PutTemplatePart')}`, async (route) => {
        if (argsOf(route.request())[0] !== 'origin') return route.continue()
        sent++
        hit()
        await held
        await route.continue()
      })
      // Enter twice while the first is on its way adds it once, or it
      // would come twice as often.
      await box.fill('Zweite Probe')
      await box.press('Enter')
      await asked
      await box.press('Enter')
      release()
      await kept.nth(3).waitFor()
      if (sent !== 1) return `two presses of Enter sent it ${sent} times`

      // Enter in the empty box adds nothing.
      await box.press('Enter')
      // Shift and Enter starts a new line, and adds nothing. Leaving the
      // box adds what it holds.
      await box.fill('Hallo')
      await box.press('Shift+Enter')
      if ((await box.inputValue()) !== 'Hallo\n') return `Shift and Enter left ${JSON.stringify(await box.inputValue())}`
      if (sent !== 1) return `Enter in the empty box or Shift and Enter saved ${sent - 1} times`
      await box.blur()
      await kept.nth(4).waitFor()
      if ((await saved(page, 'origin'))[4] !== 'Hallo\n') return `leaving the box kept ${JSON.stringify((await saved(page, 'origin'))[4])}`
      // An empty box left adds nothing, and asks nothing, which the
      // count of saves says, since a save would be counted before it went.
      await box.focus()
      await box.blur()
      await page.unroute(`**${callPath('PutTemplatePart')}`)
      if (sent !== 2) return `leaving the empty box saved ${sent - 2} times`
      if ((await saved(page, 'origin')).length !== 5) return 'the empty box added a variation'

      // A paste the app refuses stays in the box and says why, and
      // Escape leaves it there. Emptied, the box takes what it said away.
      await box.focus()
      await put('#nope# Hallo')
      await p.locator('.field-error').filter({ hasText: 'uses #nope#' }).waitFor()
      if ((await box.inputValue()) !== '#nope# Hallo') return `the refused paste left ${JSON.stringify(await box.inputValue())}`
      const again = page.waitForResponse((r) => isAnswer(r, 'PutTemplatePart'))
      await box.press('Escape')
      await again
      await drawn(page)
      if ((await box.inputValue()) !== '#nope# Hallo') return `Escape left ${JSON.stringify(await box.inputValue())} of the refused paste`
      await box.fill('')
      if (await p.locator('.field-error').count()) return 'the error stayed once the box was emptied'
      return ''
    },
  },
  {
    name: 'A variation is added and removed, and the last one too, which leaves the part out',
    async run(page) {
      await settings(page)
      await part(page, 'intensity').locator('summary').click()
      const p = part(page, 'intensity')
      await p.locator('li.add textarea').fill('richtig gern')
      await p.locator('li.add textarea').press('Enter')
      await p.locator('li.variation:not(.add) textarea').nth(2).waitFor()
      if ((await p.locator('.count').innerText()) !== '3 variations') return `it says ${await p.locator('.count').innerText()}`
      await p.locator('button[aria-label="Remove variation 1 of intensity"]').click()
      await p.locator('li.variation:not(.add) textarea').nth(2).waitFor({ state: 'detached' })
      const left = await p.locator('li.variation:not(.add) textarea').evaluateAll((ts) => ts.map((t) => t.value))
      if (JSON.stringify(left) !== '["super gern","richtig gern"]') return `left ${JSON.stringify(left)}`
      // The last one goes too, and the part is left out of the message.
      await part(page, 'greeting').locator('summary').click()
      await part(page, 'greeting').locator('button[aria-label="Remove variation 1 of greeting"]').click()
      await part(page, 'greeting').locator('li.variation:not(.add) textarea').first().waitFor({ state: 'detached' })
      if ((await part(page, 'greeting').locator('.count').innerText()) !== '0 variations') return `greeting says ${await part(page, 'greeting').locator('.count').innerText()}`
      await page.waitForFunction(() => document.querySelector('section.template .example-text')?.textContent?.startsWith(' [first_name],'))
      return ''
    },
  },
  {
    // Parts show by name, origin first (Tim, 30 November 2026), so a new
    // part can open far above the box it was named in.
    name: 'A new part opens in view where its name puts it, and Undo brings a removed one back in its place',
    viewport: { width: 390, height: 844 },
    async run(page) {
      await settings(page)
      const field = tpl(page).locator('#new-part')
      await field.scrollIntoViewIfNeeded()
      await field.fill('anrede')
      await field.press('Enter')
      const row = part(page, 'anrede')
      await row.waitFor()
      const names = await tpl(page).locator('summary .name').allInnerTexts()
      if (names.indexOf('anrede') !== 1) return `anrede is part ${names.indexOf('anrede') + 1}: ${names.join(' ')}`
      // It is brought into view in the frames after it shows.
      await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
      const top = await row.locator('summary').evaluate((s) => [Math.round(s.getBoundingClientRect().top), Math.round(s.getBoundingClientRect().bottom), innerHeight])
      if (top[0] < 0 || top[1] > top[2]) return `the new part shows at ${top[0]} to ${top[1]} px of ${top[2]}`
      await row.locator('button.remove-part').click()
      await row.waitFor({ state: 'detached' })
      await menu(page, 'undo')
      await row.waitFor()
      const back = await tpl(page).locator('summary .name').allInnerTexts()
      if (back.join(' ') !== names.join(' ')) return `after Undo the parts are ${back.join(' ')}`
      return ''
    },
  },
  {
    name: 'A part is added, used and removed, and one in use stays',
    async run(page) {
      await settings(page)
      await tpl(page).locator('#new-part').fill('wave')
      await tpl(page).locator('#new-part').press('Enter')
      await part(page, 'wave').waitFor()
      if (!(await part(page, 'wave').evaluate((d) => d.open))) return 'the new part is not open'
      // Origin stays, and its × says why the app keeps it when pressed,
      // closed as it is now that wave is open, without opening it.
      const keepOrigin = part(page, 'origin').locator('button.remove-part')
      if ((await keepOrigin.getAttribute('aria-disabled')) !== 'true' || (await keepOrigin.getAttribute('title')) !== 'Origin is where the message starts, so it stays.') return 'origin can be removed'
      // Playwright holds aria-disabled for not enabled, a person does not.
      await keepOrigin.click({ force: true })
      await page.locator('.toast').filter({ hasText: 'Origin is where the message starts, so it stays.' }).waitFor()
      if (await part(page, 'origin').evaluate((d) => d.open)) return 'the × of origin opened it'
      if (!(await part(page, 'origin').count())) return 'origin went'
      await part(page, 'origin').locator('summary').click()
      // In use by origin, wave cannot go either, and says so.
      const origin = part(page, 'origin').locator('li.variation:not(.add) textarea').first()
      await origin.fill((await origin.inputValue()) + ' #wave#')
      await origin.blur()
      const removeWave = part(page, 'wave').locator('button.remove-part')
      await page.waitForFunction(() => [...document.querySelectorAll('section.template button.remove-part')].some((b) => b.title === 'Origin still uses #wave#. Take it out there first.' && b.getAttribute('aria-disabled') === 'true'))
      // Unused, it goes, and Undo in the Edit menu brings it back.
      await origin.fill((await origin.inputValue()).replace(' #wave#', ''))
      await origin.blur()
      await page.waitForFunction(() => !document.querySelector('section.template details.part textarea')?.value.includes('#wave#'))
      await page.waitForFunction(() => [...document.querySelectorAll('section.template button.remove-part')].some((b) => b.getAttribute('aria-label') === 'Remove wave' && !b.hasAttribute('aria-disabled')))
      await removeWave.click()
      await part(page, 'wave').waitFor({ state: 'detached' })
      if (await toastUndo(page).count()) return 'a toast offers Undo, which the Edit menu has now'
      await menu(page, 'undo')
      await part(page, 'wave').waitFor()
      const names = await tpl(page).locator('summary .name').allInnerTexts()
      if (!names.includes('wave')) return `wave did not come back: ${names.join(' ')}`
      // A name that cannot be is refused.
      await tpl(page).locator('#new-part').fill('Big Part')
      await tpl(page).locator('#new-part').press('Enter')
      await tpl(page).locator('.field-error').filter({ hasText: 'cannot name a part' }).waitFor()
      // A name a part has already is refused, and that part keeps its
      // variations, where adding it gave it one empty variation (#109).
      const parts = () => page.evaluate(async () => JSON.stringify((await window.__call('Template')).parts))
      const before = await parts()
      await tpl(page).locator('#new-part').fill('signoff')
      await tpl(page).locator('#new-part').press('Enter')
      await tpl(page).locator('.field-error').filter({ hasText: 'There is a part named signoff already' }).waitFor()
      if ((await parts()) !== before) return 'adding signoff again changed the template'
      // No name says what it needs, in the app's words.
      await tpl(page).locator('#new-part').fill('  ')
      await tpl(page).locator('#new-part').press('Enter')
      await tpl(page).locator('.field-error').filter({ hasText: 'Name the part, like wave' }).waitFor()
      return ''
    },
  },
  {
    name: 'The first template comes back, and Undo in the Edit menu brings Tim’s own back',
    async run(page) {
      await settings(page)
      if (await tpl(page).locator('button.reset').count()) return 'the first template is offered while it is in place'
      await part(page, 'signoff').locator('summary').click()
      const box = part(page, 'signoff').locator('li.variation:not(.add) textarea').first()
      await box.fill('Bis bald, Tim')
      await box.blur()
      await page.waitForFunction(async () => (await window.__call('Template')).changed)
      await tpl(page).locator('button.reset').click()
      await tpl(page).locator('button.reset').waitFor({ state: 'detached' })
      if ((await box.inputValue()) !== 'Liebe Grüße, Tim') return `after the reset it reads ${await box.inputValue()}`
      if (await toastUndo(page).count()) return 'a toast offers Undo, which the Edit menu has now'
      await menu(page, 'undo')
      await page.waitForFunction(() => [...document.querySelectorAll('section.template textarea')].some((t) => t.value === 'Bis bald, Tim'))
      return ''
    },
  },
  {
    name: 'At 390 px the template fits with nothing to scroll sideways',
    viewport: { width: 390, height: 844 },
    async run(page) {
      await settings(page)
      await part(page, 'invitation').locator('summary').click()
      const wide = await page.evaluate(() => [document.scrollingElement.scrollWidth, innerWidth])
      if (wide[0] > wide[1]) return `the page is ${wide[0]} px wide in a window of ${wide[1]}`
      const boxes = await tpl(page).locator('textarea, input, button').evaluateAll((es) =>
        es.filter((e) => e.offsetParent).map((e) => e.getBoundingClientRect()).filter((r) => r.x < 0 || r.right > 390).length)
      if (boxes) return `${boxes} controls run past the window`
      // Every variation shows whole, with no box to scroll inside.
      const hidden = await tpl(page).locator('details[open] textarea').evaluateAll((ts) => ts.filter((t) => t.scrollHeight > t.clientHeight + 1).length)
      if (hidden) return `${hidden} variations hide some of their text`
      return ''
    },
  },
]

for (const w of walks) await walk(w.name, w.run, { viewport: w.viewport ?? { width: 1440, height: 860 } })
await end()
