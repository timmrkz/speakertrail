// Walks Judge against the real Go side, in Chromium: the app's own
// judging asks the invented language model, which answers the questions
// of the brief by the profile text, see judged in
// cmd/speakertrail-app/bridge_language_test.go. Three invented people
// get a profile text first, a maker, a trainer and one whose profile
// tells little, as Exa would have read it, see /bridge/profile-texts.
// A coach has one from the start, for the search on People, see
// inventedTexts in bridge_people_test.go. A
// walk that has to see a step on its way holds the model and lets it go,
// so nothing waits on the clock. The walks build on each other, in
// order. `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge, call, isAnswer, isCall, argsOf } from '../lib/bridge.mjs'
import { drawn } from '../lib/settled.mjs'

// api asks the bridge's own routes, under /bridge/.
async function api(method, path, body) {
  const r = await fetch(`${url}${path}`, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) })
  if (!r.ok) throw new Error(`${method} ${path} answered ${r.status}: ${await r.text()}`)
  return r.status === 204 ? undefined : r.json()
}
const model = (how) => api('POST', `/bridge/language/${how}`)

// The invented people, see inventedPeople in bridge_people_test.go.
const LEA = 1000 // Personal Trainerin, not for the podcast
const TOM = 1001 // connected
const MIA = 1003 // her page is open while she is judged
const PAUL = 1008 // Life Coach with a profile text from the start, not for the podcast
const IDA = 1010 // Keramikerin, worth asking
const BEN = 1011 // the profile tells little, maybe
const text = (name, about) => `# ${name}\n\n${about}\n\n## About\n\n${about}`
await api('POST', '/bridge/profile-texts', {
  [LEA]: text('Lea Probe', 'Personal Trainerin, selbstständig in Köln.'),
  // A post of her own five days ago, so Talks about what they built
  // counts as the model says.
  [IDA]: `${text('Ida Beispiel', 'Keramikerin mit eigener Werkstatt in Köln.')}\n\n## Activity\n\n- [${new Date(Date.now() - 5 * 864e5).toISOString().slice(0, 10)} · Beitrag: Neue Tassen aus der Werkstatt](https://www.linkedin.com/posts/example-1010)`,
  [BEN]: text('Ben Probe', 'Inhaber, Probe Laufladen in Essen.'),
  [TOM]: text('Tom Muster', 'Gründer, Probe Gym in Düsseldorf.'),
})

const button = (page) => page.locator('.list-pane .controls button.judge')
// The page took a judge event that says what want says.
const told = (page, want) => page.waitForFunction((want) => {
  const j = window.__said?.judge
  return j && Object.entries(want).every(([k, v]) => (v === undefined ? j[k] === undefined : j[k] === v))
}, want)
const shows = (page, label) => page.waitForFunction((label) => [...document.querySelectorAll('.list-pane .controls button')].some((x) => x.innerText.trim() === label), label)

async function people(page, path = '/app/people') {
  await page.goto(`${url}${path}`)
  await page.locator('.prow').first().waitFor()
  await page.evaluate(() => window.__listening)
}

const walks = [
  {
    name: 'Judging stops with a click on the button that started it, while the model loads',
    async run(page) {
      await model('unload')
      await model('hold')
      await people(page)
      await button(page).click()
      await page.waitForFunction(() => [...document.querySelectorAll('.list-pane .controls button')].some((x) => x.innerText.trim() === 'Judging' && x.querySelector('.beam')))
      await told(page, { state: 'loading' })
      await button(page).click()
      await told(page, { state: 'cancelled' })
      await shows(page, 'Judge')
      await model('release')
      const judged = await Promise.all([LEA, IDA, BEN].map((id) => call('Person', id).then((p) => p.judgement)))
      if (judged.some(Boolean)) return `the stopped judging judged ${JSON.stringify(judged)}`
      return ''
    },
  },
  {
    // Tim's choice of 5 December 2026: "Only the list I'm on". Since 6
    // December 2026 New is the only list of the open, all of them, so
    // Judge goes down New from any list but Rejected, to whom it found
    // longest ago.
    name: 'Judge goes down New alone, from any list but Rejected, and its title says so',
    async run(page) {
      await model('unload')
      await model('hold')
      await people(page)
      await page.locator('main .filters button', { hasText: 'Connected' }).click()
      await page.waitForFunction(() => document.querySelector('main .filters button[aria-pressed="true"]')?.textContent.startsWith('Connected'))
      await page.waitForFunction(() => document.querySelector('.list-pane .controls button.judge')?.title.includes('4 people, from the top of New down'))
      await button(page).click()
      await told(page, { state: 'loading', total: 4 })
      await button(page).click()
      await told(page, { state: 'cancelled' })
      await model('release')
      return ''
    },
  },
  {
    name: 'Judge judges the open people, the row it judges holds the beam, and each verdict leads its row',
    async run(page) {
      await model('hold')
      await people(page)
      const b = button(page)
      if ((await b.innerText()).trim() !== 'Judge') return `the button reads ${JSON.stringify(await b.innerText())}`
      if (!(await b.getAttribute('title')).includes('from the top of New down, once each')) return `its title says ${await b.getAttribute('title')}`
      const line = (await page.locator(`#person-row-${IDA} .sub`).innerText()).trim()

      // A click shows at once: the button says what it does and holds the
      // beam while the model loads.
      await b.click()
      await page.waitForFunction(() => [...document.querySelectorAll('.list-pane .controls button')].some((x) => x.innerText.trim() === 'Judging' && x.querySelector('.beam')))
      // The model loads, then the first person is asked, and their row
      // holds the beam while the model writes.
      await model('pass')
      await page.waitForFunction(() => window.__said?.judge?.person_id)
      const first = await page.evaluate(() => window.__said.judge.person_id)
      if (![LEA, IDA, BEN, PAUL].includes(first)) return `it judges ${first} first, who has no profile text`
      await page.locator(`#person-row-${first}.reading .beam`).waitFor()
      if (!/^Judging 0 of 4/.test(await b.getAttribute('title'))) return `while it judges the title says ${await b.getAttribute('title')}`
      // How far it is shows on the button too, not only in its title.
      if ((await b.innerText()).trim() !== 'Judging 0 of 4') return `while it judges the button reads ${JSON.stringify(await b.innerText())}`

      // A verdict shows on its row as it comes, before its line, which
      // stays, and why waits in its title. Whom it turns down leaves for
      // Rejected.
      await model('release')
      await told(page, { state: 'done', done: 4 })
      await shows(page, 'Judge')
      const row = page.locator(`#person-row-${IDA} .sub`)
      await page.waitForFunction((id) => document.querySelector(`#person-row-${id} .sub`)?.innerText.startsWith('Worth asking · '), IDA)
      if ((await row.innerText()).trim() !== `Worth asking · ${line}`) return `the row reads ${JSON.stringify(await row.innerText())}, not the verdict before ${JSON.stringify(line)}`
      if (!(await row.locator('.verdict.ask').count())) return 'the verdict is not marked as one to ask'
      if (!(await row.locator('.verdict').getAttribute('title')).includes('Töpfert in der eigenen Werkstatt')) return `the verdict's title says ${await row.locator('.verdict').getAttribute('title')}`
      await page.waitForFunction((id) => document.querySelector(`#person-row-${id} .sub .verdict.maybe`), BEN)
      await page.locator(`#person-row-${LEA}`).waitFor({ state: 'detached' })
      await page.locator(`#person-row-${PAUL}`).waitFor({ state: 'detached' })
      if (await page.locator('.prow.reading').count()) return 'a row still holds the beam'
      // Everyone open is judged, and Judge still works: it judges them
      // once more, and the answers add up (Tim, 5 December 2026).
      await page.waitForFunction(() => {
        const b = document.querySelector('.list-pane .controls button.judge')
        return b && !b.disabled && b.title.includes('once each')
      })
      return ''
    },
  },
  {
    // Tim, 4 December 2026: "Why is then there no label even though the
    // judgment process processed this profile." Whom the model cannot
    // judge, without a profile text, says so on the row.
    name: 'A row without a profile text says Not judged, and why in its title',
    async run(page) {
      await people(page)
      const EMIL = 1006
      const sub = page.locator(`#person-row-${EMIL} .sub`)
      if (!(await sub.innerText()).startsWith('Not judged · ')) return `his row reads ${JSON.stringify(await sub.innerText())}`
      if (!(await sub.locator('.verdict.none').getAttribute('title')).includes('no profile text')) return `its title says ${await sub.locator('.verdict.none').getAttribute('title')}`
      // Judged people say their verdict instead.
      if (await page.locator(`#person-row-${IDA} .verdict.none`).count()) return 'a judged person says Not judged'
      return ''
    },
  },
  {
    // The answers to the questions of the brief are what the verdict and
    // the points come from, so the person lists each (Tim, 3 December
    // 2026: "How does that judging even work?").
    name: 'The person lists the verdict and each answer under Who they are',
    async run(page) {
      await page.goto(`${url}/app/people/${IDA}`)
      // Folded, the part says the verdict and why in its one line.
      const folded = await page.locator('ul.fit > li.part').first().locator('.short').innerText()
      if (folded !== 'Worth asking: Töpfert in der eigenen Werkstatt und erzählt davon.') return `folded, Ida's Who they are says ${JSON.stringify(folded)}`
      // Whole at every width, however many lines it takes, since the
      // verdict is what Tim decides on.
      for (const width of [1440, 1100, 390]) {
        await page.setViewportSize({ width, height: 860 })
        await drawn(page)
        const cut = await page.locator('ul.fit > li.part').first().locator('.short').evaluate((e) => ({ over: e.scrollWidth - e.clientWidth, lines: Math.round(e.offsetHeight / 20) }))
        if (cut.over > 0 || (width === 390 && cut.lines < 2)) return `at ${width} px the verdict is cut: ${JSON.stringify(cut)}`
      }
      await page.setViewportSize({ width: 1440, height: 860 })
      const open = () => page.getByRole('button', { name: /^Fit/ }).click()
      await open()
      // Each answer with its mark: a tick for yes, a cross for no, a dash
      // for not clear.
      const said = (id) => page.locator('ul.fit > li.part').first().locator('ul.why > li').evaluateAll((ls) =>
        ls.map((l) => `${l.classList.contains('against') ? 'x' : l.classList.contains('neither') ? '-' : '+'} ${l.querySelector('.text').innerText}`))
      let lines = await said()
      let want = ['+ Worth asking: Töpfert in der eigenen Werkstatt und erzählt davon.', '+ Runs a business of their own', '+ Makes something real or brings people together', '+ Lives from it', '+ Talks about what they built', '+ Their profile shows what they built']
      if (JSON.stringify(lines) !== JSON.stringify(want)) return `Ida's Who they are lists ${JSON.stringify(lines)}`
      await page.goto(`${url}/app/people/${LEA}`)
      await open()
      lines = await said()
      want = ['x Not for the podcast: Bietet Training an, kein eigenes Produkt.', 'x Among those the brief rules out', '+ Runs a business of their own', 'x Makes something real or brings people together', '- Lives from it, not clear', 'x Talks about what they built', '+ Their profile shows what they built']
      if (JSON.stringify(lines) !== JSON.stringify(want)) return `Lea's Who they are lists ${JSON.stringify(lines)}`
      return ''
    },
  },
  {
    // On the person, the line under the buttons says the model rejected
    // them, and Not this person, pressed, opens them again, which Undo in
    // the Edit menu takes back.
    name: 'A person the model rejected says so, and one click opens them again',
    async run(page) {
      await page.goto(`${url}/app/people/${LEA}`)
      await page.evaluate(() => window.__listening)
      const line = page.locator('p.rejected')
      await line.waitFor()
      if ((await line.innerText()) !== 'Rejected by the language model as not for the podcast.') return `the line says ${JSON.stringify(await line.innerText())}`
      const notThem = page.getByRole('button', { name: 'Not this person' })
      if (!(await notThem.getAttribute('title')).includes('language model')) return `its title says ${await notThem.getAttribute('title')}`
      // The line goes at once, and the app has it once its answer is back.
      const taken = page.waitForResponse((r) => isAnswer(r, 'PatchProfile') && argsOf(r.request())[0] === LEA)
      await notThem.click()
      await line.waitFor({ state: 'detached' })
      await taken
      const p = await call('Person', LEA)
      if (p.profiles[0].review !== 'confirmed' || p.judgement.rejected) return `the app has ${JSON.stringify([p.profiles[0].review, p.judgement])}`
      await api('POST', '/bridge/menu/undo')
      await line.waitFor()
      return ''
    },
  },
  {
    // Whom the model turns down is rejected at once, and Take back in
    // Settings opens them all again with one click, which Undo takes back
    // (Tim, 2 December 2026).
    name: 'Settings says how many the model rejected, and Take back opens them again at once',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      await page.evaluate(() => window.__listening)
      const brief = page.locator('textarea[aria-labelledby="head-judge_brief"]')
      await brief.waitFor()
      if (!(await brief.inputValue()).includes('My First Memory')) return 'the brief is not in its box'
      await page.waitForFunction(() => [...document.querySelectorAll('.agreement .said')].some((x) => x.innerText === 'It turned down 2 people, now under Rejected.'))
      await page.locator('.agreement').getByRole('button', { name: 'Take back' }).click()
      await page.waitForFunction(() => ![...document.querySelectorAll('.agreement .said')].some((x) => x.innerText.startsWith('It turned down')))
      if (await page.getByRole('dialog').count()) return 'Take back asked first, though Undo takes it back'
      const reviews = () => Promise.all([LEA, PAUL].map((id) => call('Person', id).then((p) => p.profiles[0].review)))
      if ((await reviews()).some((r) => r !== 'confirmed')) return `the trainer and the coach are ${JSON.stringify(await reviews())}`
      await api('POST', '/bridge/menu/undo')
      // Undo rejects them again and opens the first person it changed, as
      // every step does, see history.svelte.ts.
      await page.waitForURL(`**/app/people/${LEA}`)
      await page.locator('p.rejected').waitFor()
      if ((await reviews()).some((r) => r !== 'rejected')) return `after Undo the trainer and the coach are ${JSON.stringify(await reviews())}`
      return ''
    },
  },
  {
    name: 'Compare in Settings judges whom Tim decided on, and says how often the model agrees',
    async run(page) {
      await model('hold')
      await page.goto(`${url}/app/settings`)
      await page.evaluate(() => window.__listening)
      await page.waitForFunction(() => document.querySelector('.agreement .said')?.innerText.includes('Not compared with your decisions yet.'))
      const compare = page.locator('.agreement button').first()
      if ((await compare.innerText()).trim() !== 'Compare') return `the button reads ${await compare.innerText()}`
      await compare.click()
      await page.waitForFunction(() => document.querySelector('.agreement button')?.innerText.trim() === 'Comparing' && document.querySelector('.agreement button .beam'))
      await model('release')
      await page.waitForFunction(() => document.querySelector('.agreement .said')?.innerText.includes('Of 1 person you connected with, it would ask 0, maybe 1, not 0.'))
      return ''
    },
  },
  {
    // Tim saw 27 on a person's page and 67 on the row: the model judged
    // them while the page was open, and the page never read again (3
    // December 2026).
    name: 'A person judged while their page is open shows the verdict at once',
    async run(page) {
      await api('POST', '/bridge/profile-texts', { [MIA]: text('Mia Beispiel', 'Keramikkurse und Yoga im eigenen Studio in Bonn.') })
      await page.goto(`${url}/app/people/${MIA}`)
      await page.locator('ul.fit').first().waitFor()
      await page.evaluate(() => window.__listening)
      if (await page.locator('.fit .short', { hasText: 'Töpfert' }).count()) return 'she shows a verdict before she was judged'
      await button(page).click()
      // The model would ask her, but no post of her own is known, so
      // she is a maybe.
      await page.waitForFunction(() => [...document.querySelectorAll('.fit .short')].some((x) => x.innerText.startsWith('Maybe: Töpfert')))
      return ''
    },
  },
  {
    name: 'At 390 px Judge fits beside Run, with nothing to scroll sideways',
    viewport: { width: 390, height: 844 },
    async run(page) {
      await people(page)
      const wide = await page.evaluate(() => [document.scrollingElement.scrollWidth, innerWidth])
      if (wide[0] > wide[1]) return `the page is ${wide[0]} px wide in a window of ${wide[1]}`
      const r = await button(page).boundingBox()
      if (r.x < 0 || r.x + r.width > 390) return `Judge runs from ${r.x} to ${r.x + r.width}`
      const run = await page.locator('.list-pane .controls button.start').first().boundingBox()
      if (Math.abs(run.height - r.height) > 0.5) return `Run is ${run.height} px high, Judge ${r.height}`
      // While it judges, the button says how far it is, and still fits.
      await model('hold')
      await button(page).click()
      await model('pass')
      await page.waitForFunction(() => window.__said?.judge?.person_id)
      await page.waitForFunction(() => /^Judging \d+ of \d+$/.test(document.querySelector('.list-pane .controls button.judge')?.innerText.trim() ?? ''))
      const busy = await button(page).boundingBox()
      const after = await page.evaluate(() => [document.scrollingElement.scrollWidth, innerWidth])
      await button(page).click()
      await told(page, { state: 'cancelled' })
      await model('release')
      if (busy.x + busy.width > 390 || after[0] > after[1]) return `judging, the button runs to ${busy.x + busy.width} and the page is ${after[0]} px wide`
      return ''
    },
  },
  {
    // Tim, 8 December 2026, of Judging 2 of 191 with 92 under New: "where
    // does the one hundred ninety one come from?" He chose "The list I'm
    // on": under New Judge counts and judges New alone, and under
    // Rejected whom the model or the app turned down on an older brief.
    name: 'Judge counts and judges the list it is on, New or Rejected',
    async run(page) {
      const brief = (await call('Settings')).find((x) => x.key === 'judge_brief').value
      await call('PatchSetting', 'judge_brief', `${brief}\n\nMakers only.`)
      try {
        await model('hold')
        await people(page)
        const title = () => button(page).getAttribute('title')
        if ((await title()).includes('under Rejected')) return `under New its title says ${await title()}`
        await page.locator('main .filters button', { hasText: 'Rejected' }).click()
        await page.waitForFunction(() => document.querySelector('.list-pane .controls button.judge')?.title.includes('2 people under Rejected again'))
        if (!(await title()).includes('never whom you rejected yourself')) return `under Rejected its title says ${await title()}`
        const asked = page.waitForRequest((r) => isCall(r, 'Judge'))
        await button(page).click()
        const [filter] = argsOf(await asked)
        if (filter !== 'rejected') return `it asked for ${filter}`
        await told(page, { total: 2, from: 'rejected' })
        // Its title says which list it goes down, whichever list shows.
        await page.locator('main .filters button', { hasText: 'New' }).click()
        await page.waitForFunction(() => / of 2 under Rejected/.test(document.querySelector('.list-pane .controls button.judge')?.title ?? ''))
        await page.locator('main .filters button', { hasText: 'Rejected' }).click()
        await model('release')
        await told(page, { state: 'done', done: 2 })
        const judged = await Promise.all([LEA, PAUL].map((id) => call('Person', id).then((p) => p.judgement?.rejected)))
        if (judged.some((r) => r !== true)) return `the trainer and the coach, judged again, are rejected ${JSON.stringify(judged)}`
        await page.waitForFunction(() => document.querySelector('.list-pane .controls button.judge')?.title.startsWith('Nobody under Rejected waits'))
        return ''
      } finally {
        await call('PatchSetting', 'judge_brief', brief)
      }
    },
  },
  {
    // Tim, 9 December 2026, of whom judging opened again: "I thought,
    // well, yeah, they land right at the top. as if they were just
    // discovered today [...] Where are those people now?" Whom the model
    // no longer turns down comes back under New as if just found, marked.
    name: 'Whom judging opens again is back on top of New, marked Back from Rejected',
    async run(page) {
      // The coach, found 74 hours ago, so on day 3 of New, see
      // inventedPeople, and rejected by the model as not for the podcast.
      const before = await call('Person', PAUL)
      if (!before.judgement?.rejected) return `the coach is not rejected: ${JSON.stringify(before.judgement)}`
      await api('POST', '/bridge/profile-texts', { [PAUL]: text('Paul Muster', 'Keramiker mit eigener Werkstatt in Bonn.') })
      await people(page)
      await page.locator('main .filters button', { hasText: 'Rejected' }).click()
      await page.waitForFunction(() => document.querySelector('.list-pane .controls button.judge')?.title.includes('under Rejected'))
      await button(page).click()
      await told(page, { state: 'done', from: 'rejected' })
      await page.locator('main .filters button', { hasText: 'New' }).click()
      await page.locator(`#person-row-${PAUL} .back`, { hasText: 'Back from Rejected' }).waitFor()
      const { people: shown } = await call('People', { filter: 'new' })
      const paul = shown.find((p) => p.id === PAUL)
      if (!paul?.back_from_rejected || paul.back) return `under New he is ${JSON.stringify(paul && { back: paul.back, back_from_rejected: paul.back_from_rejected })}`
      if (paul.day !== 0) return `found 74 hours ago, he came back on day ${paul.day}, not as if just found`
      return ''
    },
  },
]

const browser = await chromium.launch()
let failed = 0
for (const w of walks.filter((w) => !process.env.ONLY || w.name.includes(process.env.ONLY))) {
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
  await model('release')
  await context.close()
}
await browser.close()
await bridge.close()
process.exit(failed ? 1 : 0)
