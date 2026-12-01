// Walks snoozing against the mock, in Chromium: someone out of Tim's
// reach for now is snoozed from the person for 3 months, 6 or a year,
// leaves All and New for Snoozed, says there when they come back, and
// comes back under New as if just found when brought back early. Tim
// asked for it on 29 November 2026. `make walks` runs it, and so does CI.
import { chromium } from 'playwright'
import { url, server } from './lib/mock.mjs'
import { sideBySide } from './lib/side.mjs'

let failed = 0
async function run(name, fn) {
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

// The walks below, run side by side once all are named, see side.mjs.
const queued = []
const walk = (name, fn) => queued.push([name, fn])

function expect(what, ok) {
  if (!ok) throw new Error(what)
}

const filter = (page, name) => page.locator('main .filters button').filter({ hasText: new RegExp(`^${name}`) })
const count = async (page, name) => Number(await filter(page, name).locator('.n').textContent())
const snooze = (page) => page.locator('.person button.pick[aria-label="Snooze"]')

// People at the width given, with the first person under All open.
async function open(browser, width) {
  const page = await browser.newPage({ viewport: { width, height: 900 } })
  await page.goto(`${url}/app/people`)
  const row = page.locator('main .prow').first()
  await row.waitFor()
  const name = (await row.locator('.who b').textContent()).trim()
  await row.click()
  await snooze(page).waitFor()
  return { page, name }
}

async function pick(page, label) {
  await snooze(page).click()
  await page.locator('.pick-row', { hasText: label }).click()
}

walk('Snoozed for 6 months, a person leaves All and New and waits under Snoozed, saying when they come back', async (browser) => {
  const { page, name } = await open(browser, 1280)
  const all = await count(page, 'All')
  const before = await count(page, 'Snoozed')
  expect(`the list says "${await snooze(page).textContent()}" before a snooze`, (await snooze(page).textContent()).trim() === 'Snooze')
  await pick(page, 'For 6 months')
  const until = new Date()
  until.setMonth(until.getMonth() + 6)
  const day = until.toLocaleDateString('en-US', { timeZone: 'Europe/Berlin', month: 'short', year: 'numeric' })
  await page.waitForFunction((d) => document.querySelector('.person button.pick[aria-label="Snooze"]')?.textContent.trim() === `Until ${d}`, day)
  await page.waitForFunction(([n, a]) => {
    const f = [...document.querySelectorAll('main .filters button')]
    return f.find((b) => b.textContent.startsWith('Snoozed'))?.querySelector('.n')?.textContent === String(n) &&
      f.find((b) => b.textContent.startsWith('All'))?.querySelector('.n')?.textContent === String(a)
  }, [before + 1, all - 1])
  expect(`${name} is still under All`, !(await page.locator('main .prow .who b', { hasText: name }).count()))
  await filter(page, 'Snoozed').click()
  const row = page.locator('main .prow', { hasText: name }).filter({ has: page.locator('.snoozed') })
  await row.waitFor()
  const line = (await row.locator('.sub').textContent()).trim()
  expect(`the row under Snoozed says "${line}"`, line.startsWith(`Until ${day} · `))
  const answer = page.waitForResponse((r) => r.url().includes('/api/people?') && r.url().includes('filter=new'))
  await filter(page, 'New').click()
  const shown = (await (await answer).json()).people.map((p) => p.name)
  expect(`${name} is in New's answer while snoozed`, !shown.includes(name))
  await page.locator('main .prow .who b', { hasText: shown[0] }).waitFor()
  expect(`${name} is under New while snoozed`, !(await page.locator('main .prow .who b', { hasText: name }).count()))
})

walk('Brought back early, a person is under New on top of the newest, marked back from a snooze', async (browser) => {
  // Every walk starts from a mock of its own, so this one snoozes
  // someone itself first.
  const { page } = await open(browser, 1280)
  await pick(page, 'For 3 months')
  await page.waitForFunction(() => document.querySelector('.person button.pick[aria-label="Snooze"]')?.textContent.trim().startsWith('Until '))
  // Whom Snoozed holds, as the app answers, rather than the rows of the
  // list shown before it, which stay until the answer is in.
  const answer = page.waitForResponse((r) => r.url().includes('/api/people?') && r.url().includes('filter=snoozed'))
  await filter(page, 'Snoozed').click()
  const snoozed = (await (await answer).json()).people
  expect('nobody is snoozed', snoozed.length > 0)
  const { name, id } = snoozed[0]
  await page.locator(`#person-row-${id}`).click()
  await snooze(page).filter({ hasText: /^Until / }).waitFor()
  await pick(page, 'Bring back now')
  await page.waitForFunction(() => document.querySelector('.person button.pick[aria-label="Snooze"]')?.textContent.trim() === 'Snooze')
  const fresh = page.waitForResponse((r) => r.url().includes('/api/people?') && r.url().includes('filter=new'))
  await filter(page, 'New').click()
  const shown = (await (await fresh).json()).people
  expect(`${name} is not under New, or not marked back`, shown.some((p) => p.id === id && p.back))
  await page.locator(`#person-row-${id} .back`, { hasText: 'Back from snooze' }).waitFor()
  expect('Snoozed still counts them', (await count(page, 'Snoozed')) === 0)
  // As if just found: the newest of all.
  const sorted = await page.request.get(`${url}/api/people?filter=new&sort=new`)
  const first = (await sorted.json()).people[0]
  expect(`the newest under New is ${first.name}, not ${name}`, first.id === id && first.back)
})

walk('Someone connected has no Snooze, and a snooze outside 3, 6 and 12 months is refused', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  await page.goto(`${url}/app/people`)
  await filter(page, 'Connected').click()
  const row = page.locator('main .prow').first()
  await row.waitFor()
  await row.click()
  await page.locator('.person .connect').waitFor()
  expect('someone connected can be snoozed', !(await snooze(page).count()))
  const id = Number((await row.getAttribute('href')).split('/').pop())
  const refused = await page.request.patch(`${url}/api/people/${id}`, { data: { snooze_months: 5 } })
  expect(`a snooze of 5 months was answered ${refused.status()}`, refused.status() === 400)
})

// Tim, 29 November 2026: Snoozed at the right end, the filters in one
// even row, and where it runs out of room the row scrolls sideways and
// Snoozed goes out of sight first, never a second line.
walk('At 390 px the filters stand in one row that scrolls sideways inside itself, Snoozed last', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } })
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  const bar = () => page.evaluate(() => {
    const f = document.querySelector('main .filters')
    const all = [...f.querySelectorAll('button')]
    const box = f.getBoundingClientRect()
    return {
      names: all.map((b) => b.textContent.replace(/\d+$/, '').trim()),
      lines: new Set(all.map((b) => Math.round(b.getBoundingClientRect().top))).size,
      cut: all.filter((b) => b.scrollWidth > b.clientWidth).map((b) => b.textContent),
      scrolls: f.scrollWidth > f.clientWidth,
      page: document.documentElement.scrollWidth > window.innerWidth,
      right: box.right,
      snoozedIn: all.at(-1).getBoundingClientRect().right <= box.right + 1,
    }
  })
  const at = await bar()
  expect(`the filters read ${at.names}`, at.names.join(',') === 'All,New,Connected,Rejected,Snoozed')
  expect(`the filters ${JSON.stringify(at)}`, at.lines === 1 && !at.cut.length && at.scrolls && !at.page && at.right <= 390 && !at.snoozedIn)
  await filter(page, 'Snoozed').scrollIntoViewIfNeeded()
  const after = await bar()
  expect('Snoozed cannot be scrolled into sight', after.snoozedIn && !after.page)
})

walk('With room the filters stand even in one row, with no scrolling', async (browser) => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  const row = await page.evaluate(() => {
    const f = document.querySelector('main .filters')
    return { scrolls: f.scrollWidth > f.clientWidth, widths: [...f.querySelectorAll('button')].map((b) => Math.round(b.getBoundingClientRect().width)) }
  })
  expect(`the filters ${JSON.stringify(row)}`, !row.scrolls && Math.max(...row.widths) - Math.min(...row.widths) <= 1)
})

await sideBySide(queued, ([name, fn]) => run(name, fn))
await server.close()
if (failed) {
  console.log(`${failed} walk${failed === 1 ? '' : 's'} failed`)
  process.exit(1)
}
