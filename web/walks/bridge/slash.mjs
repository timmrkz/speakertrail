// Walks / against the real Go side, in Chromium: it puts the cursor in the search
// field of the page on screen, the way GitHub and Gmail do, with what the
// field holds selected, and a / typed in a field stays in the field.
// Tim asked for it on 27 November 2026, issue #117. `make bridge-walks` runs
// it, and so does CI.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'

const browser = await chromium.launch()
let failed = 0
async function walk(name, fn) {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  let wrong
  try {
    wrong = await fn(page)
    if (!wrong && errors.length) wrong = `the page threw: ${errors[0]}`
  } catch (e) {
    wrong = String(e).split('\n')[0]
  } finally {
    await page.close()
  }
  console.log(`${wrong ? 'FAIL' : 'ok  '}\t${name}${wrong ? `\n\t${wrong}` : ''}`)
  if (wrong) failed++
}

// The label of the field that has the keyboard, and what of it is
// selected.
const focused = (page) => page.evaluate(() => {
  const f = document.activeElement
  return { label: f?.getAttribute('aria-label') ?? f?.tagName ?? '', value: f?.value ?? '', selected: f?.value?.slice(f.selectionStart, f.selectionEnd) ?? '' }
})

// Each page with a search field, where to wait for it, and its label.
const pages = [
  { path: '/app/people', label: 'Search people' },
  { path: '/app/searches', label: 'Find a search' },
  { path: '/app/settings', label: 'Search settings' },
]

for (const p of pages) {
  await walk(`/ puts the cursor in ${p.label} and selects what it holds`, async (page) => {
    await page.goto(`${url}${p.path}`)
    const field = page.getByRole('searchbox', { name: p.label })
    await field.waitFor()
    // A word in the field, and the keyboard on the page, not the field.
    await field.fill('ab')
    await field.blur()
    await page.keyboard.press('/')
    let f = await focused(page)
    if (f.label !== p.label) return `the keyboard went to ${f.label || 'nothing'}`
    if (f.value !== 'ab' || f.selected !== 'ab') return `the field held ${JSON.stringify(f.value)} with ${JSON.stringify(f.selected)} selected, so / was typed or nothing was selected`
    // Typing replaces what was there.
    await page.keyboard.type('cd')
    f = await focused(page)
    if (f.value !== 'cd') return `typing after / left ${JSON.stringify(f.value)}`
    // A / with the keyboard still in the field selects what it holds
    // again, rather than typing a / (Tim, 7 December 2026).
    await page.keyboard.press('/')
    f = await focused(page)
    if (f.label !== p.label) return `a / in the field took the keyboard to ${f.label || 'nothing'}`
    if (f.value !== 'cd' || f.selected !== 'cd') return `a / in the field left ${JSON.stringify(f.value)} with ${JSON.stringify(f.selected)} selected`
    return ''
  })
}

// Tim's way: / to the search, paste a profile link, Enter, look at the
// person with the pointer, and / again to search for the next one. The
// keyboard never left the field, and the second / selects the link so
// the next paste replaces it (Tim, 7 December 2026).
// A link of someone new is added, one of someone kept opens them.
for (const [who, id] of [['someone new', null], ['someone already kept', 1003]]) {
  await walk(`/ after a pasted link of ${who} and Enter selects the link instead of typing a /`, async (page) => {
    await page.goto(`${url}/app/people`)
    await page.locator('main .prow').first().waitFor()
    const link = id ? await page.evaluate(async (id) => (await (await fetch(`/api/people/${id}`)).json()).linkedin?.url ?? '', id) : 'https://www.linkedin.com/in/someone-invented'
    if (!link) return `person ${id} has no profile link`
    await page.keyboard.press('/')
    await page.keyboard.insertText(link)
    await page.keyboard.press('Enter')
    if (id) await page.waitForURL(new RegExp(`/app/people/${id}$`))
    await page.keyboard.press('/')
    const f = await focused(page)
    if (f.label !== 'Search people') return `the keyboard went to ${f.label || 'nothing'}`
    if (f.value !== link || f.selected !== link) return `the field held ${JSON.stringify(f.value)} with ${JSON.stringify(f.selected)} selected`
    return ''
  })
}

await walk('/ with ⌘, Ctrl or Alt held in the search field is left to the field', async (page) => {
  await page.goto(`${url}/app/people`)
  const field = page.getByRole('searchbox', { name: 'Search people' })
  await field.waitFor()
  await field.fill('ab')
  for (const how of [{ metaKey: true }, { ctrlKey: true }, { altKey: true }, { isComposing: true }]) {
    const taken = await field.evaluate((el, how) => {
      el.setSelectionRange(2, 2)
      const e = new KeyboardEvent('keydown', { key: '/', bubbles: true, cancelable: true, ...how })
      el.dispatchEvent(e)
      return e.defaultPrevented || el.selectionStart !== 2
    }, how)
    if (taken) return `/ with ${Object.keys(how)[0]} in the field was taken`
  }
  return ''
})

// Escape takes two steps (Tim, 9 December 2026). With words in the
// search field it empties it, keeps the keyboard there and shows People
// as before the search at once. On the empty field the next Escape gives
// the keyboard back to the page, so the arrow keys go up and down People
// again (Tim, testing #139). Cmd+Z brings the words back.
await walk('Escape empties the search field first, then gives the keyboard back', async (page) => {
  // The page's clock stands still, and moves only when the walk moves it,
  // so the list can come back after Escape only without the pause typing
  // waits for.
  await page.clock.install()
  await page.goto(`${url}/app/people`)
  const rows = page.locator('main .prow')
  await rows.first().waitFor()
  const all = await rows.count()
  await page.clock.pauseAt(await page.evaluate(() => Date.now() + 1000))
  await page.keyboard.press('/')
  await page.keyboard.type('zzzz')
  await page.clock.runFor(250)
  await rows.first().waitFor({ state: 'detached' })
  await page.keyboard.press('Escape')
  let f = await focused(page)
  if (f.label !== 'Search people') return `the first Escape took the keyboard to ${f.label || 'nothing'}`
  if (f.value !== '') return `the first Escape left ${JSON.stringify(f.value)} in the field`
  await rows.nth(all - 1).waitFor()
  await page.clock.resume()
  // The words come back with Cmd+Z, and go again with Escape.
  await page.keyboard.press('ControlOrMeta+z')
  f = await focused(page)
  if (f.value !== 'zzzz') return `Cmd+Z after Escape left ${JSON.stringify(f.value)}`
  await page.keyboard.press('Escape')
  f = await focused(page)
  if (f.value !== '' || f.label !== 'Search people') return `Escape after Cmd+Z left ${JSON.stringify(f.value)} with the keyboard on ${f.label || 'nothing'}`
  await page.keyboard.press('Escape')
  f = await focused(page)
  if (f.label === 'Search people') return 'the second Escape left the keyboard in the empty field'
  await page.keyboard.press('ArrowDown')
  await page.waitForURL(/\/app\/people\/\d+$/)
  return ''
})

// Words the page put in come back with Cmd+Z too, like a link pasted on
// People, which the page writes into the search. Cmd+Z never takes back
// Tim's last change in the app instead.
await walk('Cmd+Z after Escape brings back a link pasted on People', async (page) => {
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  const link = 'https://www.linkedin.com/in/someone-invented'
  await page.evaluate((link) => {
    const data = new DataTransfer()
    data.setData('text/plain', link)
    document.body.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  }, link)
  const field = page.getByRole('searchbox', { name: 'Search people' })
  if ((await field.inputValue()) !== link) return `the paste left ${JSON.stringify(await field.inputValue())} in the search`
  await field.focus()
  await page.keyboard.press('Escape')
  if ((await field.inputValue()) !== '') return `Escape left ${JSON.stringify(await field.inputValue())} in the search`
  await page.keyboard.press('ControlOrMeta+z')
  const back = await field.inputValue()
  return back === link ? '' : `Cmd+Z after Escape left ${JSON.stringify(back)} in the search`
})

// Searches and Settings take the same two steps.
for (const p of pages.slice(1)) {
  await walk(`Escape empties ${p.label} first, then gives the keyboard back`, async (page) => {
    await page.goto(`${url}${p.path}`)
    const field = page.getByRole('searchbox', { name: p.label })
    await field.waitFor()
    await page.keyboard.press('/')
    await page.keyboard.type('ab')
    await page.keyboard.press('Escape')
    let f = await focused(page)
    if (f.label !== p.label || f.value !== '') return `the first Escape left ${JSON.stringify(f.value)} with the keyboard on ${f.label || 'nothing'}`
    await page.keyboard.press('Escape')
    f = await focused(page)
    return f.label === p.label ? 'the second Escape left the keyboard in the empty field' : ''
  })
}

// An Escape that ends Dictation, or one held with ⌘, is not for the field.
await walk('Escape while text is composed, or with ⌘ held, leaves the search field and its words alone', async (page) => {
  await page.goto(`${url}/app/people`)
  const field = page.getByRole('searchbox', { name: 'Search people' })
  await field.waitFor()
  await field.fill('ab')
  for (const how of [{ isComposing: true }, { metaKey: true }]) {
    await field.focus()
    await field.dispatchEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true, ...how })
    const f = await focused(page)
    if (f.label !== 'Search people') return `Escape with ${Object.keys(how)[0]} took the keyboard out of the field`
    if (f.value !== 'ab') return `Escape with ${Object.keys(how)[0]} left ${JSON.stringify(f.value)} in the field`
  }
  return ''
})

// On a German keyboard / is Shift-7, so the key comes with Shift held.
await walk('/ with Shift held, as on a German keyboard, puts the cursor in the search field', async (page) => {
  await page.goto(`${url}/app/people`)
  await page.getByRole('searchbox', { name: 'Search people' }).waitFor()
  await page.evaluate(() => document.body.dispatchEvent(new KeyboardEvent('keydown', { key: '/', code: 'Digit7', shiftKey: true, bubbles: true, cancelable: true })))
  const f = await focused(page)
  return f.label === 'Search people' ? '' : `the keyboard went to ${f.label || 'nothing'}`
})

await walk('/ with ⌘, Ctrl or Alt held leaves the search field alone', async (page) => {
  await page.goto(`${url}/app/people`)
  await page.getByRole('searchbox', { name: 'Search people' }).waitFor()
  for (const mod of ['metaKey', 'ctrlKey', 'altKey']) {
    const taken = await page.evaluate((mod) => {
      const e = new KeyboardEvent('keydown', { key: '/', [mod]: true, bubbles: true, cancelable: true })
      document.body.dispatchEvent(e)
      return e.defaultPrevented
    }, mod)
    const f = await focused(page)
    if (taken || f.label === 'Search people') return `/ with ${mod} went to the search field`
  }
  return ''
})

// With a link in the search, as after Tim's paste, a / in a note or in
// the first message is still a / there.
for (const [what, id] of [['a note', '#notes-1003'], ['the first message', '#message-text-1003']]) {
  await walk(`A / typed in ${what} stays there, with a link in the search`, async (page) => {
    await page.goto(`${url}/app/people/1003`)
    const box = page.locator(id)
    await box.waitFor()
    await page.getByRole('searchbox', { name: 'Search people' }).fill('https://www.linkedin.com/in/someone-invented')
    await box.click()
    // End only reaches the end of the line clicked, so the caret goes to
    // the end of the whole text.
    await box.evaluate((el) => el.setSelectionRange(el.value.length, el.value.length))
    const before = await box.inputValue()
    await page.keyboard.type('a/b')
    const f = await focused(page)
    if (f.label === 'Search people') return 'the / went to the search field'
    const after = await box.inputValue()
    return after === `${before}a/b` ? '' : `it went from ${JSON.stringify(before)} to ${JSON.stringify(after)}`
  })
}

// At 390 px a person opens in a sheet over the list, and the search
// field under it is not the page's to give the keyboard to.
await walk('/ leaves the search field alone while a person is open in a sheet over it', async (page) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(`${url}/app/people/1003`)
  const sheet = page.locator('.sheet[role="dialog"]')
  await sheet.waitFor()
  // The keyboard on nothing, where it falls when what had it goes away.
  await page.evaluate(() => document.activeElement?.blur())
  await page.keyboard.press('/')
  const f = await focused(page)
  return f.label === 'Search people' ? 'the keyboard went to the search field under the sheet' : ''
})

// People's arrow keys ask the same pageKey, so they leave the list under
// a sheet alone too.
await walk('The arrow keys leave People alone while a person is open in a sheet over it', async (page) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  await page.goto(`${url}/app/people/1003`)
  await page.locator('.sheet[role="dialog"]').waitFor()
  await page.evaluate(() => document.activeElement?.blur())
  await page.keyboard.press('ArrowDown')
  const at = new URL(page.url()).pathname
  return at === '/app/people/1003' ? '' : `ArrowDown under the sheet went to ${at}`
})

await browser.close()
await bridge.close()
if (failed) {
  console.log(`${failed} walk${failed === 1 ? '' : 's'} failed`)
  process.exit(1)
}
