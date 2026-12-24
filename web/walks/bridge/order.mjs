// Walks the order of People and of Searches against the real Go side, in
// Chromium: New is the newest day first and the best fit within it, with
// a line between the days, and no order to pick (Tim, 6 December 2026),
// adding links shows them on top of Connected, and a search a run made
// from another says so on Searches, and so does one that paused itself.
// `make bridge-walks` runs it.
import { chromium } from 'playwright'
import { url, bridge, call, callPath, isAnswer } from '../lib/bridge.mjs'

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

// What People shows under New: each day's separator, if any, and the
// fits of its rows, top to bottom.
const days = (page) => page.locator('main .rows-wrap').evaluate((wrap) => {
  const out = []
  for (const el of wrap.children) {
    if (el.matches('.day')) out.push({ day: el.textContent.trim(), fits: [] })
    else if (el.matches('ul.rows')) {
      if (!out.length || out.at(-1).fits.length) out.push({ day: '', fits: [] })
      out.at(-1).fits = [...el.querySelectorAll('.prow .fit')].map((x) => Number(x.textContent.replace(/\D/g, '')))
    }
  }
  return out
})

// Tim, 6 December 2026: no order to pick and no All. New is the newest
// day first, the best fit first within a day, and a line between the
// days says how many days ago the list below it came in.
for (const width of [1280, 390]) {
  await walk(`At ${width} px, New comes first, with no order to pick, a day at a time, the best fit first in each`, async (browser) => {
    const page = await browser.newPage({ viewport: { width, height: 800 } })
    const answer = page.waitForResponse((r) => isAnswer(r, 'People'))
    await page.goto(`${url}/app/people`)
    const body = await (await answer).json()
    await page.locator('main .prow').first().waitFor()
    const filters = await page.locator('main .filters button').evaluateAll((b) => b.map((x) => x.firstChild.textContent.trim()))
    expect(`the filters read ${filters}`, filters.join(',') === 'New,Connected,Rejected,Snoozed')
    const pressed = await page.locator('main .filters button[aria-pressed="true"]').textContent()
    expect(`People opened on ${pressed}`, pressed.startsWith('New'))
    expect('People still has a choice of order', !(await page.locator('main .pick, main .sort').count()))
    // The app gives each person's day, and the page draws a line where
    // the day changes, saying the day of the list under it.
    const want = []
    for (const p of body.people) {
      if (!want.length || want.at(-1).n !== p.day) want.push({ n: p.day, day: p.day ? `${p.day} day${p.day === 1 ? '' : 's'}` : '', fits: [] })
      want.at(-1).fits.push(p.fit_score)
    }
    const shown = await days(page)
    expect(`New showed ${JSON.stringify(shown)}, the app sent ${JSON.stringify(want)}`,
      JSON.stringify(shown) === JSON.stringify(want.map(({ day, fits }) => ({ day, fits }))))
    expect(`only ${want.length} days, too few to walk`, want.length > 2 && want[0].n === 0)
    const ordered = want.every((g, i) => (i === 0 || want[i - 1].n < g.n) && g.fits.every((f, j) => j === 0 || g.fits[j - 1] >= f))
    expect(`the days or the fits in them are out of order: ${JSON.stringify(want)}`, ordered)
    const sideways = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(`People scrolls sideways by ${sideways} px`, sideways <= 0)
    // The arrow keys go on across a line, from the last of one day to
    // the first of the next, where the person opens beside the list.
    if (width < 1000) return
    const firstOfSecond = body.people.findIndex((p) => p.day === want[1].n)
    await page.locator(`#person-row-${body.people[firstOfSecond - 1].id}`).click()
    await page.waitForURL(`**/app/people/${body.people[firstOfSecond - 1].id}`)
    await page.locator('main .prow[aria-current="true"]').focus()
    await page.keyboard.press('ArrowDown')
    await page.waitForURL(`**/app/people/${body.people[firstOfSecond].id}`)
  })
}

// The space over and under each line between days, from the filters or the
// words of the last row over it to its box, and from its box to the first
// name under it. A row has no box a person sees, so its words count.
const spaces = (page) => page.locator('main .rows-wrap').evaluate((wrap) => {
  const filters = document.querySelector('main .controls').lastElementChild.getBoundingClientRect()
  return [...wrap.querySelectorAll(':scope > .day')].map((day) => {
    const r = day.getBoundingClientRect()
    const last = [...(day.previousElementSibling?.querySelectorAll('.prow .sub') ?? [])].at(-1)
    const over = last?.getBoundingClientRect() ?? filters
    return { day: day.textContent.trim(), over: r.top - over.bottom, under: day.nextElementSibling.querySelector('.prow .who').getBoundingClientRect().top - r.bottom }
  })
})
const gapPage = (page) => page.evaluate(() => {
  const probe = document.createElement('i')
  probe.style.cssText = 'position: absolute; width: var(--gap-page)'
  document.body.append(probe)
  const w = probe.getBoundingClientRect().width
  probe.remove()
  return w
})

// Tim, 7 December 2026: the line between two days had 20 px over it and
// 8 under it. Every line stands --gap-page from the words over it, or the
// filters when it comes first, and from the name under it.
for (const width of [1280, 390]) {
  await walk(`At ${width} px, every line between days has the same space over and under it, the first under the filters too`, async (browser) => {
    const page = await browser.newPage({ viewport: { width, height: 800 } })
    await page.goto(`${url}/app/people`)
    await page.locator('main .day').first().waitFor()
    const gap = await gapPage(page)
    const off = (m) => m.filter((s) => Math.abs(s.over - gap) > 0.5 || Math.abs(s.under - gap) > 0.5)
    const between = await spaces(page)
    expect(`only ${between.length} lines, too few to walk`, between.length > 1)
    expect(`want ${gap} px over and under each line, got ${JSON.stringify(off(between))}`, !off(between).length)
    // On a day nobody came in, the first list has a line over it too,
    // right under the filters. The app's own answer without its last 24
    // hours shows it.
    await page.route(`**${callPath('People')}`, async (route) => {
      const answer = await route.fetch()
      const body = await answer.json()
      await route.fulfill({ response: answer, json: { ...body, people: body.people.filter((p) => p.day) } })
    })
    await page.reload()
    await page.locator('main .rows-wrap > .day:first-child').waitFor()
    const first = await spaces(page)
    expect(`want ${gap} px over and under each line under the filters, got ${JSON.stringify(off(first))}`, !off(first).length)
  })
}

await walk('Adding links shows them on top of Connected, the last connected first', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  await page.locator('main .search input').fill('https://www.linkedin.com/in/ordnung-probe-71')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add')
  await page.locator('main .search input').press('Enter')
  await page.waitForFunction(() => document.querySelector('main .filters button[aria-pressed="true"]')?.textContent.startsWith('Connected'))
  // Named by the link until the run read the profile, then by the name
  // in it.
  await page.waitForFunction(() => /ordnung/i.test(document.querySelector('main .prow b')?.textContent ?? ''))
  expect('Connected draws lines between days', !(await page.locator('main .day').count()))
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
  const sent = await call('Searches', '')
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
  const every = await call('Searches', '')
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
