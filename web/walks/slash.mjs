// Walks / against the mock, in Chromium: it puts the cursor in the search
// field of the page on screen, the way GitHub and Gmail do, with what the
// field holds selected, and a / typed in a field stays in the field.
// Tim asked for it on 27 November 2026, issue #117. `make walks` runs
// it, and so does CI.
import { chromium } from 'playwright'
import { url, server } from './lib/mock.mjs'
import { sideBySide } from './lib/side.mjs'

const browser = await chromium.launch()
let failed = 0
async function run(name, fn) {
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

// The walks below, run side by side once all are named, see side.mjs.
const queued = []
const walk = (name, fn) => queued.push([name, fn])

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
  walk(`/ puts the cursor in ${p.label} and selects what it holds`, async (page) => {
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
    // Typing replaces what was there, and a / in the field is a /.
    await page.keyboard.type('c/d')
    f = await focused(page)
    if (f.value !== 'c/d') return `typing after / left ${JSON.stringify(f.value)}`
    return ''
  })
}

// Escape gives the keyboard back to the page, with the words kept, so
// the arrow keys go up and down People again. Tim, testing #139 on 29
// November 2026.
walk('Escape in the search field gives the keyboard back, keeping its words', async (page) => {
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  await page.keyboard.press('/')
  await page.keyboard.type('e')
  await page.keyboard.press('Escape')
  const f = await focused(page)
  if (f.label === 'Search people') return 'the search field kept the keyboard'
  const kept = await page.getByRole('searchbox', { name: 'Search people' }).inputValue()
  if (kept !== 'e') return `the field held ${JSON.stringify(kept)} after Escape`
  await page.keyboard.press('ArrowDown')
  await page.waitForURL(/\/app\/people\/\d+$/)
  return ''
})

// An Escape that ends Dictation, or one held with ⌘, is not for the field.
walk('Escape while text is composed, or with ⌘ held, leaves the keyboard in the search field', async (page) => {
  await page.goto(`${url}/app/people`)
  const field = page.getByRole('searchbox', { name: 'Search people' })
  await field.waitFor()
  for (const how of [{ isComposing: true }, { metaKey: true }]) {
    await field.focus()
    await field.dispatchEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true, ...how })
    const f = await focused(page)
    if (f.label !== 'Search people') return `Escape with ${Object.keys(how)[0]} took the keyboard out of the field`
  }
  return ''
})

// On a German keyboard / is Shift-7, so the key comes with Shift held.
walk('/ with Shift held, as on a German keyboard, puts the cursor in the search field', async (page) => {
  await page.goto(`${url}/app/people`)
  await page.getByRole('searchbox', { name: 'Search people' }).waitFor()
  await page.evaluate(() => document.body.dispatchEvent(new KeyboardEvent('keydown', { key: '/', code: 'Digit7', shiftKey: true, bubbles: true, cancelable: true })))
  const f = await focused(page)
  return f.label === 'Search people' ? '' : `the keyboard went to ${f.label || 'nothing'}`
})

walk('/ with ⌘, Ctrl or Alt held leaves the search field alone', async (page) => {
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

walk('A / typed in a note stays in the note', async (page) => {
  await page.goto(`${url}/app/people/1003`)
  const notes = page.locator('#notes-1003')
  await notes.waitFor()
  await notes.click()
  await page.keyboard.press('End')
  const before = await notes.inputValue()
  await page.keyboard.type('a/b')
  const f = await focused(page)
  if (f.label === 'Search people') return 'the / went to the search field'
  const after = await notes.inputValue()
  return after === `${before}a/b` ? '' : `the note went from ${JSON.stringify(before)} to ${JSON.stringify(after)}`
})

// At 390 px a person opens in a sheet over the list, and the search
// field under it is not the page's to give the keyboard to.
walk('/ leaves the search field alone while a person is open in a sheet over it', async (page) => {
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
walk('The arrow keys leave People alone while a person is open in a sheet over it', async (page) => {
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

await sideBySide(queued, ([name, fn]) => run(name, fn))
await browser.close()
await server.close()
if (failed) {
  console.log(`${failed} walk${failed === 1 ? '' : 's'} failed`)
  process.exit(1)
}
