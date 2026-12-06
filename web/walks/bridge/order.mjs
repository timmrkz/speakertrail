// Walks what Tim's report of 27 November 2026 found, against the real Go side,
// in Chromium: New follows the order picked, Best fit first like every
// list, rather than always the newest first, adding links shows them
// newest first for a while without losing Tim's order, and a search a run
// made from another says so on Searches, and so does one that paused
// itself. `make bridge-walks` runs it.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'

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

// The rows' fits and names, top to bottom, once the list shows what
// was asked for.
const fits = (page) => page.locator('main .prow .fit').evaluateAll((f) => f.map((x) => Number(x.textContent.replace(/\D/g, ''))))
const names = (page) => page.locator('main .prow b').evaluateAll((b) => b.map((x) => x.textContent.trim()))

await walk('New is the best fit first, and the order picked changes it', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  await page.locator('main .filters button', { hasText: 'New' }).click()
  await page.waitForFunction(() => document.querySelector('main .filters button[aria-pressed="true"]')?.textContent.startsWith('New'))
  await page.waitForFunction(() => document.querySelectorAll('main .prow .fit').length > 2)
  const byFit = await fits(page)
  expect(`New under Best fit was ${byFit}`, byFit.every((f, i) => i === 0 || byFit[i - 1] >= f))
  await page.locator('main .sort button.pick').click()
  await page.locator('.pick-row', { hasText: 'Name' }).click()
  await page.waitForFunction(() => {
    const n = [...document.querySelectorAll('main .prow b')].map((b) => b.textContent.trim())
    return n.length > 2 && n.every((x, i) => i === 0 || n[i - 1].localeCompare(x, 'de') <= 0)
  })
  const byName = await names(page)
  expect(`New by name was ${byName}`, byName.length === byFit.length)
})

await walk('Adding links shows them newest first, without losing Best fit', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  const order = () => page.locator('main .sort button.pick').textContent()
  expect(`the order was ${await order()}`, (await order()).includes('Best fit'))
  await page.locator('main .search input').fill('https://www.linkedin.com/in/ordnung-probe-71')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add')
  await page.locator('main .search input').press('Enter')
  await page.waitForFunction(() => document.querySelector('main .filters button[aria-pressed="true"]')?.textContent.startsWith('Connected'))
  await page.waitForFunction(() => document.querySelector('main .sort button.pick')?.textContent.includes('Newest'))
  // Newest is shown, never kept.
  const kept = await page.evaluate(() => localStorage.getItem('people-sort-fit'))
  expect(`the order kept was ${kept}`, kept !== 'new')
  // Leaving Connected brings Best fit back.
  await page.locator('main .filters button', { hasText: 'All' }).click()
  await page.waitForFunction(() => document.querySelector('main .sort button.pick')?.textContent.includes('Best fit'))
  // And after a reload it is Best fit too.
  await page.reload()
  await page.locator('main .prow').first().waitFor()
  expect(`after a reload the order was ${await order()}`, (await order()).includes('Best fit'))
})

await walk('A search that paused itself says why on its row', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 390, height: 800 } })
  await page.goto(`${url}/app/searches`)
  const row = page.locator('li.search').filter({ has: page.locator('b:text-is("Tanzschule Inhaberin Essen")') })
  await row.waitFor()
  const sub = await row.locator('.sub').textContent()
  expect(`its line said "${sub}"`, sub.includes('Paused itself: 1 of 12 connected for Tanzschule Inhaberin, under half of your 31 %'))
  // It fits the narrow window, without scrolling sideways.
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)
  expect('the page scrolled sideways', !wide)
})

await walk('A search a run made says which search it was made from', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 390, height: 800 } })
  await page.goto(`${url}/app/searches`)
  const row = page.locator('li.search').filter({ has: page.locator('b:text-is("Gründerin direkt nach dem Studium Leverkusen")') })
  await row.waitFor()
  const sub = await row.locator('.sub').textContent()
  expect(`its line said "${sub}"`, sub.includes('Made from Gründerin direkt nach dem Studium Düsseldorf'))
  // One Tim added says nothing of the kind.
  const other = await page.locator('li.search').filter({ has: page.locator('b:text-is("Personal Trainer Köln")') }).locator('.sub').textContent()
  expect(`a search Tim added said "${other}"`, !other.includes('Made from'))
  const sideways = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(`Searches scrolls sideways by ${sideways} px`, sideways <= 0)
})

// Issue #106: Searches drew an order of its own, which put the searches
// that never ran near the bottom while runs take them first. It draws the
// order the Go side sends, the order runs take them in.
await walk('Searches shows the searches in the order runs take them', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
  await page.goto(`${url}/app/searches`)
  await page.locator('li.search').first().waitFor()
  const sent = await page.evaluate(() => fetch('/api/sources?kind=profile_search').then((r) => r.json()))
  const shown = await page.locator('li.search b').evaluateAll((b) => b.map((x) => x.textContent.trim()))
  expect(`Searches showed ${shown.join(', ')}, the Go side sent ${sent.sources.map((s) => s.query).join(', ')}`,
    shown.join('|') === sent.sources.map((s) => s.query).join('|'))
  // The rows a run takes now come first, never one waiting or paused.
  const now = Date.now()
  const due = sent.sources.map((s) => s.status !== 'retired' && (!s.next_check_at || Date.parse(s.next_check_at) <= now))
  expect(`a search due now came after one not due: ${due}`, due.every((d, i) => i === 0 || d <= due[i - 1]))
  expect('the counts are missing', sent.all === sent.sources.length && typeof sent.paused === 'number' && typeof sent.led_to_connections === 'number')
})

await walk('Searches opened on some words shows only the searches that hold them, and the count of every search', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 390, height: 800 } })
  const every = await (await fetch(`${url}/api/sources?kind=profile_search`)).json()
  await page.goto(`${url}/app/searches?q=k%C3%B6ln`)
  await page.locator('li.search').first().waitFor()
  const shown = await page.locator('li.search b').evaluateAll((b) => b.map((x) => x.textContent.trim()))
  expect(`with köln it showed ${shown.join(', ')}`, shown.length > 0 && shown.length < every.all && shown.every((q) => q.toLowerCase().includes('köln')))
  const summary = (await page.locator('p.summary').first().textContent()).trim()
  expect(`the line said "${summary}" of ${every.all} searches`, summary.startsWith(`${every.all} searches`))
  // Typing other words asks the Go side again.
  await page.getByRole('searchbox', { name: 'Find a search' }).fill('düsseldorf')
  await page.waitForFunction(() => [...document.querySelectorAll('li.search b')].every((b) => b.textContent.toLowerCase().includes('düsseldorf')))
})

await bridge.close()
if (failed) {
  console.log(`${failed} walk${failed === 1 ? '' : 's'} failed`)
  process.exit(1)
}
