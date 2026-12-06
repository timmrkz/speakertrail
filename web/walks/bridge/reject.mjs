// Walks what follows Not this person on People against the real Go side,
// in Chromium: once the app took the reject, and the note with it, the
// neighbour the arrow keys pick opens, chosen and scrolled to, beside the
// list and in the sheet at 390 px (Tim, 2 December 2026, #155). Each walk
// takes its rejects back with Undo in the Edit menu, so the next starts
// from the same list. `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'
import { drawn } from '../lib/settled.mjs'

// Short, so the list scrolls beside the person, and the narrowest window.
const WIDE = { width: 1280, height: 500 }
const NARROW = { width: 390, height: 844 }

const rows = (page) => page.locator('main .prow').evaluateAll((rs) => rs.map((r) => Number(r.id.replace('person-row-', ''))))
const review = (page, id) => page.evaluate((id) => fetch(`/api/people/${id}`).then((r) => r.json()).then((p) => p.profiles[0].review), id)
const notesOf = (page, id) => page.evaluate((id) => fetch(`/api/people/${id}`).then((r) => r.json()).then((p) => p.notes), id)
const notThem = (page) => page.getByRole('button', { name: 'Not this person' })

// Opens the person in row at of the list, and scrolls the list back to
// its top, the way Tim scrolls while he reads, so the neighbour has to be
// scrolled to.
async function open(page, at) {
  const ids = await rows(page)
  const id = ids.at(at)
  await page.locator(`#person-row-${id}`).click()
  await page.waitForURL(`**/app/people/${id}`)
  await notThem(page).waitFor()
  await page.locator('.list-pane').evaluate((l) => (l.scrollTop = 0))
  return { ids, id }
}

// Whether the person open is id, their row chosen and in view in the list.
async function chosen(page, id) {
  const wrong = []
  const path = await page.evaluate(() => location.pathname)
  if (path !== `/app/people/${id}`) wrong.push(`${path} is open, not /app/people/${id}`)
  const row = page.locator(`#person-row-${id}`)
  if ((await row.getAttribute('aria-current')) !== 'true') wrong.push(`the row of ${id} is not chosen`)
  const seen = await row.evaluate((r) => {
    const box = r.getBoundingClientRect()
    const pane = document.querySelector('.list-pane').getBoundingClientRect()
    return box.top >= pane.top - 1 && box.bottom <= pane.bottom + 1
  })
  if (!seen) wrong.push(`the row of ${id} is not scrolled into view`)
  const name = await row.locator('b').innerText()
  const shown = page.locator('.detail-top .person-name, .sheet .person-name')
  if ((await shown.innerText()).trim() !== name) wrong.push(`the person reads ${await shown.innerText()}, not ${name}`)
  await notThem(page).waitFor()
  if ((await notThem(page).getAttribute('aria-pressed')) !== 'false') wrong.push('the next person shows as rejected')
  return wrong
}

// Undo in the Edit menu takes the reject back, and the person is back in
// the list.
async function undo(page, id) {
  await bridge.menu(page, 'undo')
  await page.locator(`#person-row-${id}`).waitFor()
  return (await review(page, id)) === 'rejected' ? [`Undo left ${id} rejected`] : []
}

// Opening a person drafts their first message, which may read their
// profile from Exa first and so move them in a list sorted by fit. Here
// the model picked is one not downloaded, so nothing is drafted and the
// list stays as each walk found it.
// New shows everyone the walks invented with 60 days, at least ten.
const days = await fetch(`${url}/api/settings/new_days`, { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ value: 60 }) })
if (!days.ok) throw new Error(`New was not set to 60 days: ${days.status}`)
const picked = await fetch(`${url}/api/language/use`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: 'Qwen3-14B-Q4_K_M.gguf' }) })
if (!picked.ok) throw new Error(`the model was not picked: ${picked.status}`)

const walks = []
for (const [size, viewport] of [['wide', WIDE], ['390 px', NARROW]]) {
  walks.push(
    {
      name: `${size}: rejecting a person in the middle opens whom took their place, chosen and scrolled to, and Undo brings them back`,
      viewport,
      async run(page) {
        await page.goto(`${url}/app/people`)
        await page.locator('main .prow').nth(9).waitFor()
        const { ids, id } = await open(page, -3)
        const next = ids.at(-2)
        await notThem(page).click()
        await page.waitForURL(`**/app/people/${next}`)
        await page.locator(`#person-row-${id}`).waitFor({ state: 'detached' })
        const wrong = await chosen(page, next)
        if ((await review(page, id)) !== 'rejected') wrong.push('the profile was not rejected')
        if ((await review(page, next)) === 'rejected') wrong.push('the next person was rejected too')
        wrong.push(...(await undo(page, id)))
        if (JSON.stringify(await rows(page)) !== JSON.stringify(ids)) wrong.push(`undone, the list is ${await rows(page)}, was ${ids}`)
        return wrong.join('\n\t')
      },
    },
    {
      // Every frame from the click until the next person stands shows
      // either the person as they were, but for the button, or the next
      // person whole: never the person redrawn rejected, never a
      // skeleton, and in a narrow window the same sheet throughout, not
      // a new one sliding in, scrolled to its top with the keys in it
      // (Tim, 4 December 2026). The next person's answer is held over
      // frames, so a skeleton waiting on it would be drawn.
      name: `${size}: from the click to the next person, every frame shows one of the two, whole`,
      viewport: size === 'wide' ? viewport : { width: 390, height: 600 },
      async run(page) {
        await page.goto(`${url}/app/people`)
        await page.locator('main .prow').nth(9).waitFor()
        const { ids, id } = await open(page, -3)
        const next = ids.at(-2)
        await page.locator('article.person .first-message').waitFor()
        let asked
        const askedFor = new Promise((done) => (asked = done))
        let release
        const held = new Promise((done) => (release = done))
        await page.route(`**/api/people/${next}`, async (route) => {
          if (route.request().method() !== 'GET') return route.fallback()
          asked()
          await held
          await route.fallback()
        })
        const wrong = []
        // The sheet is scrolled down, as when Tim read further, and the
        // keys are on the button.
        const scrolled = await page.evaluate(() => {
          const sheet = document.querySelector('.sheet')
          if (!sheet) return null
          sheet.scrollTop = sheet.scrollHeight
          return sheet.scrollTop
        })
        if (scrolled === 0) wrong.push('the sheet does not scroll, so its scroll back to the top is not seen')
        await drawn(page)
        const seen = page.evaluate((next) => new Promise((done) => {
          const sheet = document.querySelector('.sheet')
          const scrim = document.querySelector('.scrim')
          const read = () => {
            const art = document.querySelector('.detail-body article.person, .sheet article.person')
            const sheets = document.querySelectorAll('.sheet')
            return {
              path: location.pathname,
              skeleton: !!document.querySelector('.person[aria-busy="true"]'),
              look: art && JSON.stringify({
                name: art.getAttribute('aria-label'),
                message: !!art.querySelector('.first-message'),
                rejected: !!art.querySelector('.rejected'),
                buttons: [...art.querySelectorAll('.actions > *')].map((b) => b.getAttribute('aria-label') ?? b.textContent.trim()),
                fit: !!art.querySelector('.fit'),
              }),
              sheet: sheets.length === (sheet ? 1 : 0) && document.querySelector('.sheet') === sheet && document.querySelector('.scrim') === scrim,
            }
          }
          const out = []
          const button = document.querySelector('article.person button[aria-label="Not this person"]')
          button.focus()
          button.click()
          let after = -1
          const tick = () => {
            const f = read()
            out.push(f)
            if (after < 0 && f.path.endsWith(`/${next}`) && f.look) after = out.length
            if (after >= 0 && out.length > after + 2) {
              done({ out, top: sheet?.scrollTop ?? 0, keys: !sheet || sheet.contains(document.activeElement) })
            } else requestAnimationFrame(tick)
          }
          tick()
        }), next)
        await askedFor
        await drawn(page)
        await drawn(page)
        release()
        const { out: frames, top, keys } = await seen
        await page.unroute(`**/api/people/${next}`)
        const looks = frames.map((f) => f.look).filter((l, i, all) => l !== all[i - 1])
        if (looks.length !== 2) wrong.push(`the person showed ${looks.length} pictures on the way, not 2:\n\t\t${looks.join('\n\t\t')}`)
        if (frames.some((f) => f.skeleton || !f.look)) wrong.push('a frame showed a skeleton or no person')
        if (frames.some((f) => !f.sheet)) wrong.push('the sheet was drawn again')
        if (top !== 0) wrong.push(`the next person starts ${top} px down the sheet`)
        if (!keys) wrong.push('the keys left the sheet')
        wrong.push(...(await undo(page, id)))
        return wrong.join('\n\t')
      },
    },
    {
      name: `${size}: rejecting the last person opens the one above`,
      viewport,
      async run(page) {
        await page.goto(`${url}/app/people`)
        await page.locator('main .prow').nth(9).waitFor()
        const { ids, id } = await open(page, -1)
        const above = ids.at(-2)
        await notThem(page).click()
        await page.waitForURL(`**/app/people/${above}`)
        await page.locator(`#person-row-${id}`).waitFor({ state: 'detached' })
        const wrong = await chosen(page, above)
        wrong.push(...(await undo(page, id)))
        return wrong.join('\n\t')
      },
    },
    {
      name: `${size}: rejecting the only person closes them, and the list says why it is empty`,
      viewport,
      async run(page) {
        await page.goto(`${url}/app/people`)
        await page.getByLabel('Search people').first().fill('Lea Probe')
        await page.locator('main .prow').first().waitFor()
        await page.waitForFunction(() => document.querySelectorAll('main .prow').length === 1)
        const { id } = await open(page, 0)
        await notThem(page).click()
        await page.waitForURL('**/app/people')
        const wrong = []
        await page.locator('.rows-wrap', { hasText: 'Only under Rejected' }).waitFor()
        // The person shrinks back into the edge, and is gone once it did.
        await page.locator('.detail-pane, .sheet').waitFor({ state: 'detached' })
        wrong.push(...(await undo(page, id)))
        return wrong.join('\n\t')
      },
    },
  )
}

walks.push(
  {
    // Tim writes a note on why, then rejects. The note saves first, so
    // Undo takes back the reject, and the next person opens only once the
    // app took both.
    name: 'The note typed before a reject saves first, and the next person opens only once both are taken',
    viewport: WIDE,
    async run(page) {
      await page.goto(`${url}/app/people`)
      await page.locator('main .prow').nth(9).waitFor()
      const { ids, id } = await open(page, 2)
      const next = ids[3]
      const order = []
      page.on('request', (r) => {
        if (r.method() === 'PATCH') order.push(new URL(r.url()).pathname.split('/')[2])
      })
      // The note is held on its way, so the reject is seen to wait for it.
      let release
      const held = new Promise((done) => (release = done))
      await page.route(`**/api/people/${id}`, async (route) => {
        if (route.request().method() !== 'PATCH') return route.fallback()
        await held
        await route.fallback()
      })
      const note = 'Nicht die Person, die die Suche meinte'
      await page.locator(`#notes-${id}`).fill(note)
      const asked = page.waitForRequest((r) => r.method() === 'PATCH' && r.url().endsWith(`/api/people/${id}`))
      await notThem(page).click()
      await asked
      const wrong = []
      if (order.includes('profiles')) wrong.push('the reject went before the note was saved')
      if ((await page.evaluate(() => location.pathname)) !== `/app/people/${id}`) wrong.push('the next person opened before the note was saved')
      release()
      await page.waitForURL(`**/app/people/${next}`)
      await page.unroute(`**/api/people/${id}`)
      if (order.join(' ') !== 'people profiles') wrong.push(`the app was asked ${order.join(', ')}, not the note and then the reject`)
      if ((await notesOf(page, id)) !== note) wrong.push(`the note reads ${JSON.stringify(await notesOf(page, id))}`)
      wrong.push(...(await chosen(page, next)))
      // Undo takes back the reject, and the note stays.
      wrong.push(...(await undo(page, id)))
      if ((await notesOf(page, id)) !== note) wrong.push('Undo took back the note, not the reject')
      return wrong.join('\n\t')
    },
  },
  {
    // The note is what Tim wrote on why, so a note the app did not save
    // keeps the person open with the words in the field. The reject went
    // through, and Undo takes it back.
    name: 'A note the app does not save keeps the person open with the words still in the field',
    viewport: WIDE,
    async run(page) {
      await page.goto(`${url}/app/people`)
      await page.locator('main .prow').nth(9).waitFor()
      const { id } = await open(page, 5)
      await page.route(`**/api/people/${id}`, (route) => route.request().method() === 'PATCH'
        ? route.fulfill({ status: 500, json: { error: 'The file could not be written.' } })
        : route.fallback())
      const note = 'Eine andere Person mit dem gleichen Namen'
      const field = page.locator(`#notes-${id}`)
      await field.fill(note)
      // The list reads again once the reject is in, and only then could
      // the next person open.
      const read = page.waitForResponse((r) => r.request().method() === 'GET' && new URL(r.url()).pathname === '/api/people')
      await notThem(page).click()
      await read
      await drawn(page)
      await page.locator('.detail-pane button[aria-label="Not this person"][aria-pressed="true"]').waitFor()
      const wrong = []
      if ((await page.evaluate(() => location.pathname)) !== `/app/people/${id}`) wrong.push('another person opened though the note was not saved')
      if ((await field.inputValue()) !== note) wrong.push(`the field reads ${JSON.stringify(await field.inputValue())}`)
      if (!(await page.locator('.note-state', { hasText: 'Not saved' }).count())) wrong.push('the note does not say Not saved')
      if ((await review(page, id)) !== 'rejected') wrong.push('the reject did not go through')
      await page.unroute(`**/api/people/${id}`)
      wrong.push(...(await undo(page, id)))
      return wrong.join('\n\t')
    },
  },
  {
    // A list that could not be read after a reject leaves the person
    // open, and an answer to another search later, and then to the
    // search emptied again, never opens whoever stands in their place
    // there.
    name: 'A list that cannot be read after a reject leaves the person open, and answers to another search too',
    viewport: WIDE,
    async run(page) {
      await page.goto(`${url}/app/people`)
      await page.locator('main .prow').nth(9).waitFor()
      const { ids, id } = await open(page, 1)
      const list = (u) => u.pathname === '/api/people'
      await page.route(list, (route) => route.fulfill({ status: 500, json: { error: 'The file could not be read.' } }))
      const refused = page.waitForResponse((r) => list(new URL(r.url())) && r.status() === 500)
      await notThem(page).click()
      await refused
      await page.locator('.detail-pane button[aria-label="Not this person"][aria-pressed="true"]').waitFor()
      await page.unroute(list)
      const search = page.getByLabel('Search people').first()
      await search.fill('Probe')
      await page.waitForFunction(() => document.querySelectorAll('main .prow').length < 9)
      await search.fill('')
      await page.waitForFunction((n) => document.querySelectorAll('main .prow').length === n, ids.length - 1)
      const wrong = []
      if ((await page.evaluate(() => location.pathname)) !== `/app/people/${id}`) wrong.push(`${await page.evaluate(() => location.pathname)} opened after the list could not be read`)
      // Undo with the caret in the search would take back its words.
      await search.blur()
      wrong.push(...(await undo(page, id)))
      return wrong.join('\n\t')
    },
  },
  {
    // The person handed over after a reject opens once. Where the pane
    // and the sheet trade places at another width, they are read again,
    // with the note saved since (review of #165).
    name: 'After a reject, a note on the next person still shows once the window turns narrow and wide again',
    viewport: WIDE,
    async run(page) {
      await page.goto(`${url}/app/people`)
      await page.locator('main .prow').nth(9).waitFor()
      const { ids, id } = await open(page, -3)
      const next = ids.at(-2)
      await notThem(page).click()
      await page.waitForURL(`**/app/people/${next}`)
      const note = 'Ein Vermerk nach dem Wechsel'
      const saved = page.waitForResponse((r) => r.request().method() === 'PATCH' && r.url().endsWith(`/api/people/${next}`))
      await page.locator(`#notes-${next}`).fill(note)
      await page.locator(`#notes-${next}`).blur()
      await saved
      const wrong = []
      await page.setViewportSize(NARROW)
      const inSheet = page.locator(`.sheet #notes-${next}`)
      await page.locator(`.sheet article.person`).waitFor()
      if ((await inSheet.inputValue()) !== note) wrong.push(`narrow, the note reads ${JSON.stringify(await inSheet.inputValue())}`)
      await page.setViewportSize(WIDE)
      const inPane = page.locator(`.detail-pane #notes-${next}`)
      await page.locator(`.detail-pane article.person`).waitFor()
      if ((await inPane.inputValue()) !== note) wrong.push(`wide again, the note reads ${JSON.stringify(await inPane.inputValue())}`)
      // Undo takes back the note, and then the reject.
      await bridge.menu(page, 'undo')
      await page.waitForFunction(async (next) => (await fetch(`/api/people/${next}`).then((r) => r.json())).notes === '', next)
      wrong.push(...(await undo(page, id)))
      return wrong.join('\n\t')
    },
  },
  {
    name: 'A reject the app refuses keeps the person open with the problem under the buttons',
    viewport: WIDE,
    async run(page) {
      await page.route('**/api/profiles/*', (route) => route.request().method() === 'PATCH'
        ? route.fulfill({ status: 500, json: { error: 'The file could not be written.' } })
        : route.fallback())
      await page.goto(`${url}/app/people`)
      await page.locator('main .prow').nth(9).waitFor()
      const { id } = await open(page, 4)
      await notThem(page).click()
      const line = page.locator('.detail-pane .top .problem')
      await line.waitFor()
      const wrong = []
      if (!(await line.innerText()).includes('The file could not be written.')) wrong.push(`the line says ${await line.innerText()}`)
      if ((await page.evaluate(() => location.pathname)) !== `/app/people/${id}`) wrong.push('another person opened')
      if ((await notThem(page).getAttribute('aria-pressed')) !== 'false') wrong.push('the person shows as rejected')
      if (!(await page.locator(`#person-row-${id}`).count())) wrong.push('the person left the list')
      if ((await review(page, id)) === 'rejected') wrong.push('the profile was rejected')
      return wrong.join('\n\t')
    },
  },
)

const browser = await chromium.launch()
let failed = 0
for (const w of walks.filter((w) => !process.env.ONLY || w.name.includes(process.env.ONLY))) {
  const context = await browser.newContext({ viewport: w.viewport })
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
