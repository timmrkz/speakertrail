// Walks the search on People against the real Go side, in Chromium: it
// finds a person by a word of their profile or of Tim's notes, also with
// a slip, and the row says where the word was found. Tim asked for it on
// 4 December 2026, after a person he remembered by their profile could
// not be found by it. `make bridge-walks` runs it, and so does CI.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'

const browser = await chromium.launch()
let failed = 0
async function walk(name, fn) {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } })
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

// search types words into the search on People and waits for the list
// they find, which holds only the person named.
async function search(page, words, name) {
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  await page.getByRole('searchbox', { name: 'Search people' }).fill(words)
  // The list of the search has one row, where the whole list has more.
  await page.waitForFunction(() => document.querySelectorAll('main .prow').length === 1 && !document.querySelector('main .rows.stale'))
  const row = page.locator('main .prow')
  const who = await row.locator('b').innerText()
  if (who !== name) throw new Error(`the search found ${who}, want ${name}`)
  return row
}

// The row of Paul Muster, whose profile and notes the bridge starts with,
// see inventedTexts in cmd/speakertrail-app/bridge_people_test.go.
await walk('A word of the profile, with two letters swapped, finds the person, and the row shows where', async (page) => {
  const row = await search(page, 'wandren', 'Paul Muster')
  const line = await row.locator('.sub').innerText()
  if (!line.startsWith('Profile: ') || !line.includes('Wandern im Siebengebirge')) return `the row says ${JSON.stringify(line)}`
  const hit = await row.locator('.sub mark').innerText()
  return hit === 'Wandern' ? '' : `the word marked is ${JSON.stringify(hit)}`
})

await walk('A word of the notes finds the person, and the row says it is in the notes', async (page) => {
  const row = await search(page, 'Bergfuhrer', 'Paul Muster')
  const line = await row.locator('.sub').innerText()
  if (line !== 'Notes: …über seine Zeit als Bergführer.') return `the row says ${JSON.stringify(line)}`
  return ''
})

await walk('A name finds the person, and the row says what they do, as without a search', async (page) => {
  const row = await search(page, 'paul', 'Paul Muster')
  const line = await row.locator('.sub').innerText()
  if (!line.startsWith('Life Coach')) return `the row says ${JSON.stringify(line)}`
  return (await row.locator('.sub mark').count()) ? 'the row marks a word its name already shows' : ''
})

// Tim, 4 December 2026: on All, a search found nobody there, while people
// he connected with had the word in their profile. New words show the
// first filter with someone, a filter he picks stays, and an emptied
// search goes back to the one he had. Since 6 December 2026 New stands
// where All stood.
await walk('A search shows the first filter with someone, and goes back once emptied', async (page) => {
  const pressed = (label) => page.locator('main .filters button[aria-pressed="true"]', { hasText: label })
  const all = await page.request.get(`${url}/api/people?q=paul`)
  const paul = (await all.json()).people[0].id
  await page.request.patch(`${url}/api/people/${paul}`, { data: { connected: true } })
  try {
    await page.goto(`${url}/app/people`)
    await page.locator('main .prow').first().waitFor()
    const field = page.getByRole('searchbox', { name: 'Search people' })
    await field.fill('wandren')
    await pressed('Connected').waitFor()
    await page.locator('main .prow', { hasText: 'Paul Muster' }).waitFor()
    // Emptied, the search goes back to New, with everyone there.
    await field.fill('')
    await pressed('New').waitFor()
    await page.waitForFunction(() => document.querySelectorAll('main .prow').length > 1)
    // Words that New has someone for go back to New.
    await field.fill('wandren')
    await pressed('Connected').waitFor()
    await field.fill('bonn')
    await pressed('New').waitFor()
    // New, picked while searching, stays, though nobody there has it.
    await field.fill('wandren')
    await pressed('Connected').waitFor()
    await page.locator('main .filters button', { hasText: 'New' }).click()
    await page.locator('main .rows-wrap', { hasText: 'Only under Connected' }).waitFor()
    if (!(await pressed('New').count())) return 'New, picked while searching, did not stay'
    // A filter picked while searching is his, so an emptied search stays
    // on it.
    await field.fill('wandern')
    await pressed('Connected').waitFor()
    await page.locator('main .filters button', { hasText: 'Snoozed' }).click()
    await pressed('Snoozed').waitFor()
    const asked = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/people' && !new URL(r.url()).searchParams.get('q'))
    await field.fill('')
    await asked
    await page.locator('main .rows-wrap', { hasText: 'Nobody snoozed' }).waitFor()
    if (!(await pressed('Snoozed').count())) return 'the emptied search left Snoozed, which was picked while searching'
    return ''
  } finally {
    await page.request.patch(`${url}/api/people/${paul}`, { data: { connected: false } })
  }
})

await browser.close()
await bridge.close()
if (failed) {
  console.log(`${failed} walk${failed === 1 ? '' : 's'} failed`)
  process.exit(1)
}
