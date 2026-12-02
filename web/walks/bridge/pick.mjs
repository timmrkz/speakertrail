// Walks the list the language model is picked from in Settings, against
// the real Go side, in Chromium, with the invented language model, see
// bridge_language_test.go. The list is the
// app's own, Pick.svelte, ported from FrameFairy's, so what it promises is
// walked here: the models largest first with whether each is downloaded,
// a pick that names the model at once, here or not, a trigger as wide as
// what is picked, a list that lets go of the keyboard as it closes, and a row
// that still fits a window 390 px wide. `make bridge-walks` runs it.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'
import { drawn } from '../lib/settled.mjs'

let failed = 0
async function walk(name, fn) {
  const browser = await chromium.launch()
  try {
    await fn(browser)
    console.log(`ok    ${name}`)
  } catch (err) {
    failed++
    console.log(`FAIL  ${name}\n      ${err.message.split('\n').join('\n      ')}`)
  } finally {
    await browser.close()
  }
}

function expect(what, ok) {
  if (!ok) throw new Error(what)
}

const trigger = (page) => page.locator('#language button.pick')
const shown = (page) => page.locator('#language button.pick .said > span:not(.room)').textContent()

// says waits until the line under the language model reads like re, and
// says what it read when it never does.
async function says(page, re) {
  try {
    await page.waitForFunction((re) => new RegExp(re).test(document.querySelector('#language .line')?.textContent ?? ''), re.source)
  } catch {
    throw new Error(`the line never read like ${re}, it reads ${JSON.stringify(await page.locator('#language .line').first().textContent())}`)
  }
}

async function settings(browser, width) {
  const page = await browser.newPage({ viewport: { width, height: 800 } })
  await page.goto(`${url}/app/settings#language`)
  // Until the app has said how the models stand, the list has nothing in it.
  await page.waitForFunction(() => !!document.querySelector('#language button.pick .said > span:not(.room)')?.textContent)
  return page
}

await walk('The list names every model, largest first, with whether it is downloaded', async (browser) => {
  const page = await settings(browser, 900)
  await trigger(page).click()
  await page.locator('.pick-list').waitFor()
  const rows = await page.locator('.pick-row').evaluateAll((rows) => rows.map((r) => ({
    name: r.querySelector('.what').textContent,
    size: r.querySelector('.detail').textContent,
    mark: r.querySelector('.tick').getAttribute('title'),
    chosen: r.hasAttribute('data-chosen'),
  })))
  expect(`the rows were ${JSON.stringify(rows)}`, JSON.stringify(rows.map((r) => r.name)) === JSON.stringify(['Gemma 4 26B A4B', 'Qwen3 14B', 'Gemma 4 12B', 'Ministral 3 8B']))
  expect(`the sizes were ${rows.map((r) => r.size)}`, rows[0].size === '14.4 GB' && rows[3].size === '5.2 GB')
  expect(`the marks were ${rows.map((r) => r.mark)}`, rows[0].mark === 'Downloaded' && rows.slice(1).every((r) => r.mark === 'Not downloaded yet'))
  expect('the one that drafts is not the one chosen', rows[0].chosen && rows.slice(1).every((r) => !r.chosen))
})

await walk('A model picked is named at once, and Download fetches it', async (browser) => {
  const page = await settings(browser, 900)
  const before = (await trigger(page).boundingBox()).width
  await trigger(page).click()
  await page.locator('.pick-row', { hasText: 'Qwen3 14B' }).click()
  await page.locator('.pick-list').waitFor({ state: 'detached' })
  await page.waitForFunction(() => document.querySelector('#language button.pick .said > span:not(.room)')?.textContent === 'Qwen3 14B')
  const line = await page.locator('#language .line').first().textContent()
  expect(`the line said "${line}"`, line === 'Not downloaded yet. 9.0 GB.')
  expect('Download is not there to fetch it', await page.locator('#language button.act', { hasText: 'Download' }).isVisible())
  expect('the list does not warn that it cannot draft yet', await trigger(page).evaluate((b) => b.classList.contains('warn')))
  // As wide as what is picked, so the shorter name makes it narrower,
  // as Tim asked testing #46.
  const after = (await trigger(page).boundingBox()).width
  expect(`the list kept ${before} px for a shorter name, ${after} px now`, after < before - 0.5)
  // Picked again, it is the one Settings shows after a reload, because the
  // app keeps it.
  await page.reload()
  await page.waitForFunction(() => document.querySelector('#language button.pick .said > span:not(.room)')?.textContent === 'Qwen3 14B')
  // Back to the one downloaded, for the walks after this one.
  await trigger(page).click()
  await page.locator('.pick-row', { hasText: 'Gemma 4 26B A4B' }).click()
  await page.waitForFunction(() => document.querySelector('#language button.pick .said > span:not(.room)')?.textContent === 'Gemma 4 26B A4B')
  expect('Download stayed for a model that is here', !(await page.locator('#language button.act', { hasText: 'Download' }).count()))
})

await walk('The list lets go of the keyboard as Escape closes it', async (browser) => {
  const page = await settings(browser, 900)
  await trigger(page).focus()
  await page.keyboard.press('Enter')
  await page.locator('.pick-list').waitFor()
  await page.keyboard.press('Escape')
  await page.locator('.pick-list').waitFor({ state: 'detached' })
  await drawn(page)
  const focused = await page.evaluate(() => document.activeElement?.className ?? '')
  expect(`the keyboard stayed on "${focused}"`, !String(focused).includes('pick'))
  expect('Escape picked something', (await shown(page)) === 'Gemma 4 26B A4B')
})

await walk('Checking FrameFairy’s copy says how far it is, on Cancel', async (browser) => {
  // FrameFairy has Qwen3 14B, which Download reads through before it
  // takes it.
  await bridge.frameFairy('Qwen3 14B')
  const page = await settings(browser, 900)
  await trigger(page).click()
  await page.locator('.pick-row', { hasText: 'Qwen3 14B' }).click()
  await page.locator('#language button.act', { hasText: 'Download' }).click()
  await says(page, /^Checking FrameFairy’s copy, [\d.]+ (MB|GB) of 9\.0 GB/)
  const fill = await page.locator('#language button.act .fill i').evaluate((i) => getComputedStyle(i).transform)
  expect(`Cancel is not filled: ${fill}`, fill !== 'none')
  // And Settings in the sidebar pulses, as work in hand does.
  expect('Settings in the sidebar does not pulse while the model comes', await page.locator('a.nav[href="/app/settings"] .dot.busy').count() === 1)
  // Cancel stops it, and the one downloaded is picked again for the walks
  // after this one.
  await page.locator('#language button.act', { hasText: 'Cancel' }).click()
  await page.locator('#language button.act', { hasText: 'Download' }).waitFor()
  await trigger(page).click()
  await page.locator('.pick-row', { hasText: 'Gemma 4 26B A4B' }).click()
  await page.waitForFunction(() => document.querySelector('#language button.pick .said > span:not(.room)')?.textContent === 'Gemma 4 26B A4B')
})

await walk('The model loading ahead, and one that could not, say so in Settings', async (browser) => {
  // Picking a model loads it ahead, which waits while the model is held.
  await bridge.language('hold')
  await bridge.language('unload')
  const page = await settings(browser, 900)
  await trigger(page).click()
  await page.locator('.pick-row', { hasText: 'Ministral 3 8B' }).click()
  await page.waitForFunction(() => document.querySelector('#language button.pick .said > span:not(.room)')?.textContent === 'Ministral 3 8B')
  await trigger(page).click()
  await page.locator('.pick-row', { hasText: 'Gemma 4 26B A4B' }).click()
  await says(page, /^Loading into memory/)
  const busy = await page.locator('#language .mark.busy .dot.busy').count()
  expect('the mark does not pulse while it loads', busy === 1)
  // The load fails, as on a Mac short of memory.
  await bridge.language('fails', 'Not enough free memory')
  await bridge.language('pass')
  await says(page, /^Not loaded yet: Not enough free memory\. Draft loads it\.$/)
  await page.reload()
  await says(page, /^Not loaded yet: Not enough free memory\. Draft loads it\.$/)
  await bridge.language('release')
})

await walk('At 390 px the row fits, with the list under the words', async (browser) => {
  const page = await settings(browser, 390)
  const sideways = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(`the page scrolls sideways by ${sideways} px`, sideways <= 0)
  const words = await page.locator('#language .info').first().boundingBox()
  const list = await trigger(page).boundingBox()
  expect(`the list ${JSON.stringify(list)} lies over the words ${JSON.stringify(words)}`, list.y >= words.y + words.height)
  await trigger(page).click()
  const open = await page.locator('.pick-list').boundingBox()
  expect(`the open list runs off the window: ${JSON.stringify(open)}`, open.x >= 0 && open.x + open.width <= 390)
})

await bridge.close()
if (failed) {
  console.log(`${failed} walk${failed === 1 ? '' : 's'} failed`)
  process.exit(1)
}
