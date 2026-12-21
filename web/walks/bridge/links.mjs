// Walks adding people from their LinkedIn links on People, against the
// real Go side, in Chromium, with the invented Exa, see
// bridge_exa_test.go. A walk that has to see a read on its way holds Exa
// and lets it go. Tim agreed the way it
// works on 22 November 2026, issue #43, and on 23 November how a profile
// Exa lacks gets in, pasted from Chrome: links pasted into the search, or
// anywhere on People, turn Run into Add, Add 2 or Open, Enter does the
// same, links dropped on the window light all of it and are added too,
// and the people added show under Connected at once, newest on top, each
// row filled while Exa reads its profile, with Connected counting how far
// the run is (29 November 2026: added people are connected, so never
// new). One link that adds one person opens them, with their first
// message drafted (27 November 2026, #115). Every person and link here is invented.
// `make bridge-walks` runs it.
import { chromium } from 'playwright'
import { url, bridge, call, callPath, isCall } from '../lib/bridge.mjs'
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
    // Whatever a walk held, the next starts with Exa and the model free.
    await bridge.releaseExa()
    await bridge.language('release')
  }
}

function expect(what, ok) {
  if (!ok) throw new Error(what)
}

// Undo or Redo from the Edit menu, which the app hands the page as the
// event undo, see menu.go.
const menu = (page, how) => bridge.menu(page, how)
const search = (page) => page.locator('main .search input')
const start = (page) => page.locator('main button.start')
const said = async (page) => (await start(page).textContent()).trim()
const pressed = (page) => page.locator('main .filters button[aria-pressed="true"]')

async function people(browser, width = 1280) {
  const page = await browser.newPage({ viewport: { width, height: 800 } })
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  return page
}

// Enter adds the links in the search, and the walk goes on once the page
// holds the run they started, which Connected counts. A run the page never
// saw going ends with no Run done, #96. The app's answer to the add is not
// enough: the page learns of the run from its next look, see poll in
// src/lib/run.svelte.ts.
async function add(page) {
  await search(page).press('Enter')
  await page.locator('main .filters button[title*="of this run"]').waitFor()
}

// The run the walk started ends, so the next finds the app at rest: Exa
// answers whatever it held.
async function done(page) {
  await bridge.releaseExa()
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Run')
}

await walk('Links in the search turn Run into Add 2, Open, or a greyed Add, and the list answers them', async (browser) => {
  const page = await people(browser)
  await search(page).fill('https://www.linkedin.com/in/greta-probe-71 www.linkedin.com/in/hugo-muster-72/')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add 2')
  const empty = await page.locator('main .rows-wrap').textContent()
  expect(`the list said "${empty}"`, empty.includes('Not in the app yet'))
  // One who is here already opens.
  await search(page).fill('https://www.linkedin.com/in/example-1000')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Open')
  expect('the list does not show the one person the link leads to', (await page.locator('main .prow').count()) === 1)
  // A company page adds nobody.
  await search(page).fill('https://www.linkedin.com/company/probe-gmbh')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add')
  expect('Add is not greyed out for a company page', await start(page).isDisabled())
  const none = await page.locator('main .rows-wrap').textContent()
  expect(`the list said "${none}"`, none.includes("Not a person's profile"))
  // Words again, and it is Run.
  await search(page).fill('Probe')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Run')
})

await walk('Enter adds the people, shows them under Connected on top, fills each row while its profile is read, and Connected counts how far', async (browser) => {
  const page = await people(browser)
  await bridge.holdExa()
  await search(page).fill('https://www.linkedin.com/in/greta-probe-71 https://www.linkedin.com/in/neu-probe-73')
  await add(page)
  await page.waitForFunction(() => document.querySelector('main .filters button[aria-pressed="true"]')?.textContent.startsWith('Connected'))
  expect('the search was not emptied', (await search(page).inputValue()) === '')
  // The two come first, newest on top, named by their handles.
  await page.locator('main .prow b', { hasText: 'greta-probe-71' }).waitFor()
  const first = await page.locator('main .prow b').evaluateAll((b) => b.slice(0, 2).map((x) => x.textContent))
  expect(`the list began with ${first}`, first.includes('greta-probe-71') && first.includes('neu-probe-73'))
  // Each row fills while its profile is read, several at once.
  await page.locator('main .prow.reading .fill i').first().waitFor()
  const reading = await page.locator('main .prow.reading').count()
  expect(`${reading} rows were filled`, reading === 2)
  const line = await page.locator('main .prow.reading .sub').first().textContent()
  expect(`a row being read said "${line}"`, /^Reading the profile from Exa · about \d+ s left$/.test(line))
  const count = await pressed(page).locator('.n').textContent()
  expect(`Connected counted "${count}"`, /^\d+ of 2$/.test(count))
  expect(`Run said "${await said(page)}" while the run went`, (await said(page)) === 'Stop')
  await done(page)
  // Read, the person has their name, and the one Exa has not indexed
  // says so in red.
  await page.locator('main .prow b', { hasText: 'Greta Probe' }).waitFor()
  const missing = page.locator('main .prow', { hasText: 'neu-probe-73' }).locator('.sub')
  expect(`the one not indexed said "${await missing.textContent()}"`, (await missing.textContent()) === 'Paste their LinkedIn page')
  expect('the one not indexed is not in red', await missing.evaluate((e) => e.classList.contains('bad')))
  const settled = await pressed(page).locator('.n').textContent()
  expect(`Connected counted "${settled}" once the run was done`, /^\d+$/.test(settled))
})

await walk('Links added while a search run goes show under Connected, which counts the run', async (browser) => {
  const page = await people(browser)
  // The run's check waits for Exa, so the run goes while the link comes.
  await bridge.holdExa()
  await start(page).click()
  await page.locator('main .filters button[title*="of this run"]', { hasText: 'New' }).waitFor()
  await search(page).fill('https://www.linkedin.com/in/mitlauf-probe-74')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add')
  await search(page).press('Enter')
  await page.waitForFunction(() => document.querySelector('main .filters button[aria-pressed="true"]')?.textContent.startsWith('Connected'))
  await page.locator('main .prow b', { hasText: 'mitlauf-probe-74' }).waitFor()
  // The count moves to Connected, where the list is, once the run reads
  // the profile, and New counts nothing of the run.
  await pressed(page).and(page.locator('[title*="of this run"]')).waitFor()
  const fresh = await page.locator('main .filters button', { hasText: 'New' }).getAttribute('title')
  expect(`New said "${fresh}"`, !fresh.includes('of this run'))
  await done(page)
})

await walk('Enter on a greyed Add adds nobody and marks nobody connected', async (browser) => {
  const page = await people(browser)
  await search(page).fill('https://www.linkedin.com/in/example-1002 https://www.linkedin.com/in/example-1003')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add')
  expect('Add is not greyed out for people here already', await start(page).isDisabled())
  const posts = []
  page.on('request', (r) => isCall(r, 'AddPeople') && posts.push(r.url()))
  await search(page).press('Enter')
  // Whatever Enter sent has gone by the time the search's next answer is in.
  await search(page).fill('Probe')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Run')
  expect(`Enter sent ${posts.length} adds`, posts.length === 0)
  expect(`the filter moved to ${await pressed(page).textContent()}`, (await pressed(page).textContent()).startsWith('New'))
})

await walk('One link opens the person it adds, under Connected, with their first message drafted while Exa reads their profile', async (browser) => {
  const page = await people(browser)
  await bridge.holdExa()
  await search(page).fill('https://www.linkedin.com/in/pia-probe-82')
  await add(page)
  // Open at once, named by the handle until the profile is read, with the
  // list beside them under Connected and the search emptied (Tim, 27 November
  // 2026, #115).
  await page.waitForURL(/\/app\/people\/\d+$/)
  await page.locator('main article.person[aria-label="pia-probe-82"]').waitFor()
  await page.waitForFunction(() => document.querySelector('main .filters button[aria-pressed="true"]')?.textContent.startsWith('Connected'))
  expect('the search was not emptied', (await search(page).inputValue()) === '')
  await page.locator('.toast-region', { hasText: 'Added 1 person' }).waitFor()
  const toast = await page.locator('.toast-region').textContent()
  expect(`the toast said "${toast}"`, toast.includes('Added 1 person, and drafting the first message') && !toast.includes('pia'))
  // The draft waits for the run's read of the profile, and says so.
  const progress = page.locator('main .first-message .draft-progress')
  await progress.locator('.step', { hasText: 'Reading their profile from Exa' }).waitFor()
  // The read ends, then the model loads and writes, and the message
  // greets the name the profile gave.
  await done(page)
  await page.locator('main article.person[aria-label="Pia Probe"]').waitFor()
  await progress.waitFor({ state: 'detached' })
  // The message the app kept comes in once the person is read again.
  await page.waitForFunction(() => document.querySelector('main .first-message textarea')?.value.startsWith('Hallo Pia,'))
})

await walk('One link Exa lacks opens the person, who says once to paste their page', async (browser) => {
  const page = await people(browser)
  await bridge.holdExa()
  await search(page).fill('https://www.linkedin.com/in/neu-probe-83')
  await add(page)
  await page.locator('main article.person[aria-label="neu-probe-83"]').waitFor()
  await page.locator('main .first-message .draft-progress').waitFor()
  await done(page)
  await page.locator('main .paste-hint').waitFor()
  await page.locator('main .first-message .draft-progress').waitFor({ state: 'detached' })
  await drawn(page)
  const said = await page.locator('main article.person').evaluate((a) => a.textContent.split("Exa has no copy of their profile").length - 1)
  expect(`the person says ${said} times that Exa has no copy`, said === 1)
})

await walk('Undo in the Edit menu takes whom one link brought in out again, stops their draft, says so, and Redo puts them back', async (browser) => {
  const page = await people(browser)
  // The draft waits for the read, which Exa holds, so Undo stops it.
  await bridge.holdExa()
  await search(page).fill('https://www.linkedin.com/in/olaf-probe-78')
  await search(page).press('Enter')
  await page.locator('main article.person[aria-label="olaf-probe-78"]').waitFor()
  await page.locator('main .prow b', { hasText: 'olaf-probe-78' }).waitFor()
  await page.locator('.toast-region', { hasText: 'Added 1 person' }).waitFor()
  expect('the toast offers Undo, which the Edit menu has now', !(await page.locator('.toast-region button', { hasText: 'Undo' }).count()))
  const id = Number(page.url().split('/').pop())
  await menu(page, 'undo')
  await page.waitForURL(/\/app\/people$/)
  await page.locator('main .prow b', { hasText: 'olaf-probe-78' }).waitFor({ state: 'detached' })
  await page.locator('.toast-region', { hasText: 'Took out 1 person you added' }).waitFor()
  const jobs = await page.evaluate(() => window.__call('DraftJobs'))
  const state = jobs.find((j) => j.person_id === id)?.state
  expect(`their draft is ${state}`, state === 'cancelled')
  await menu(page, 'redo')
  await page.locator('main .prow b', { hasText: 'olaf-probe-78' }).waitFor()
  await page.locator('.toast-region', { hasText: 'Put back 1 person you added' }).waitFor()
  await done(page)
})

await walk('A run is one step: Undo in the Edit menu takes out whom it found, from any page, and Redo puts them back', async (browser) => {
  const page = await people(browser)
  const found = () => call('People', { filter: 'new' }).then((j) => j.people.length)
  const before = await found()
  // A walk before ran already, and spread the one kind with a connection
  // to every city within 50 km, so a search of its own gives this run
  // someone to find. The invented Exa names whom it finds by the city,
  // and no run asked Bochum yet, so they are new.
  await call('AddSearch', 'Manufaktur Gründerin Bochum')
  await page.locator('main button.start', { hasText: 'Run' }).click()
  await done(page)
  const after = await found()
  expect(`the run found ${after - before} people`, after > before)
  await page.goto(`${url}/app/settings`)
  await page.locator('main').waitFor()
  await menu(page, 'undo')
  await page.waitForURL('**/app/people')
  await page.locator('.toast-region', { hasText: `Took out ${after - before} ${after - before === 1 ? 'person' : 'people'} the run found` }).waitFor()
  expect('Undo left whom the run found', (await found()) === before)
  await menu(page, 'redo')
  await page.locator('.toast-region', { hasText: 'Put back' }).waitFor()
  expect('Redo did not put them back', (await found()) === after)
})

await walk('Links pasted on People, not into a field, go into the search', async (browser) => {
  const page = await people(browser)
  await page.evaluate(() => {
    document.activeElement?.blur()
    const data = new DataTransfer()
    data.setData('text/plain', 'https://www.linkedin.com/in/ida-beispiel-74')
    document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true }))
  })
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add')
  expect('the search does not hold the link', (await search(page).inputValue()) === 'https://www.linkedin.com/in/ida-beispiel-74')
})

await walk('A LinkedIn page pasted on someone Exa lacks becomes their profile and drafts their first message, and one Undo in the Edit menu takes back both', async (browser) => {
  const page = await people(browser)
  // The one person the link adds opens as their profile is read, and
  // their page's answer comes only after the read and the run ended, as
  // a read Exa answered at once did once in CI (#207). Their page asked
  // while the read went on, so it reads them again.
  await bridge.holdExa()
  let letGo
  const held = new Promise((r) => (letGo = r))
  let asked
  const answered = new Promise((r) => (asked = r))
  await page.route(`**${callPath('Person')}`, async (route) => {
    const answer = await route.fetch()
    asked()
    await held
    await route.fulfill({ response: answer })
  })
  await search(page).fill('https://www.linkedin.com/in/neu-probe-79')
  await add(page)
  await answered
  await done(page)
  // The toast of the run's end comes first, so it does not take the place
  // of the paste's.
  await page.locator('.toast-region', { hasText: 'Run done' }).waitFor()
  const row = page.locator('main .prow', { hasText: 'neu-probe-79' })
  await row.locator('.sub', { hasText: 'Paste their LinkedIn page' }).waitFor()
  expect('the row does not say how to give the app the profile', (await row.locator('.sub').getAttribute('title')).includes('⌘V'))
  // Every answer held goes now, and later ones go at once.
  letGo()
  // Open, they say how the app gets their profile, until it has it.
  await page.locator('main article.person[aria-label="neu-probe-79"]').waitFor()
  const hint = page.locator('main .paste-hint')
  expect(`open, they said "${await hint.textContent()}"`, (await hint.textContent()).includes('⌘A and ⌘C'))
  // The page kept starts their first message, which is written to its
  // end, so the one Undo after it takes back the page, not only the
  // draft (#161).
  await page.evaluate(() => {
    document.activeElement?.blur()
    const data = new DataTransfer()
    data.setData('text/plain', 'Startseite\nNeu Probe\nGründerin | Probe Keramik\nDortmund, Nordrhein-Westfalen, Deutschland\nInfo\nIch töpfere.')
    document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true }))
  })
  await page.locator('main .prow b', { hasText: 'Neu Probe' }).waitFor()
  await hint.waitFor({ state: 'detached' })
  const line = await page.locator('main .prow', { hasText: 'Neu Probe' }).locator('.sub').textContent()
  expect(`the row said "${line}"`, line.includes('Gründerin | Probe Keramik') && line.includes('Dortmund'))
  expect('the page went into the search', (await search(page).inputValue()) === '')
  await page.locator('.toast-region', { hasText: 'Kept the page' }).waitFor()
  const said = await page.locator('.toast-region').textContent()
  expect(`the toast said "${said}"`, said.includes('Kept the page as their profile') && !said.includes('Neu Probe'))
  expect('the toast offers Undo, which the Edit menu has now', !(await page.locator('.toast-region button', { hasText: 'Undo' }).count()))
  await page.waitForFunction(() => {
    const t = document.querySelector('main .first-message textarea')
    return t && !t.readOnly && t.value.includes('Neu') && !t.value.includes('…')
  })
  await menu(page, 'undo')
  await page.locator('main .prow b', { hasText: 'neu-probe-79' }).waitFor()
  await hint.waitFor()
  await page.waitForFunction(() => document.querySelector('main .first-message textarea')?.value === '')
})

await walk('A LinkedIn page pasted on People, or into the search, opens whose it is and drafts their first message, and on another page it is left alone', async (browser) => {
  const page = await people(browser)
  await search(page).fill('https://www.linkedin.com/in/eva-s-neu-80')
  await add(page)
  await done(page)
  await page.locator('main .prow', { hasText: 'eva-s-neu-80' }).locator('.sub', { hasText: 'Paste their LinkedIn page' }).waitFor()
  const text = 'Home\nMy Network\n\nEva Neu\n· 1st\n\nGründerin | Probe Keramik\nDortmund, Nordrhein-Westfalen, Deutschland\nAbout\nIch töpfere.'
  const html = '<a href="/in/tim-beobachter/">Me</a><p>Eva Neu</p><a href="https://www.linkedin.com/in/eva-s-neu-80/overlay/contact-info/">Contact info</a><a href="/in/eva-s-neu-80/recent-activity/all/">Activity</a>'
  const paste = () => page.evaluate(([text, html]) => {
    document.activeElement?.blur()
    const data = new DataTransfer()
    data.setData('text/plain', text)
    data.setData('text/html', html)
    document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true }))
  }, [text, html])
  // Pasted on Settings, the page is left alone: pages are read on People
  // only, where the people are (Tim, 29 November 2026).
  await page.goto(`${url}/app/settings`)
  await page.locator('main').waitFor()
  // A paste the window takes is stopped and asks the app in the same
  // turn, so both are read right after it, with no clock to wait on.
  const left = await page.evaluate(([text, html]) => {
    document.activeElement?.blur()
    const asked = []
    const fetched = window.fetch
    window.fetch = (u, o) => (asked.push(String(u)), fetched(u, o))
    const data = new DataTransfer()
    data.setData('text/plain', text)
    data.setData('text/html', html)
    const e = new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true })
    document.dispatchEvent(e)
    window.fetch = fetched
    return { stopped: e.defaultPrevented, asked }
  }, [text, html])
  expect('a page pasted on Settings was taken', !left.stopped)
  expect(`a page pasted on Settings asked the app ${left.asked.join(', ')}`, left.asked.length === 0)
  expect('a page pasted on Settings left it', page.url().endsWith('/app/settings'))
  // Back on People, with the links Chrome copies with it, his own among them.
  // The model waits, so the draft the page starts is seen on its way.
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  await bridge.language('hold')
  await paste()
  await page.waitForURL(/\/app\/people\/\d+$/)
  const opened = page.url()
  await page.locator('main article.person[aria-label="Eva Neu"]').waitFor()
  await page.locator('.toast-region', { hasText: 'Kept the page' }).waitFor()
  const toast = await page.locator('.toast-region').textContent()
  expect(`the toast said "${toast}"`, toast.includes('drafting the first message') && !toast.includes('not the one') && !toast.includes('Eva'))
  // The first message is being written, on the button that started it.
  await page.locator('main .first-message .draft-progress').waitFor()
  expect('the paste went into the search', (await search(page).inputValue()) === '')
  expect('the toast offers Undo, which the Edit menu has now', !(await page.locator('.toast-region button', { hasText: 'Undo' }).count()))
  // Undo in the Edit menu takes the page back and stops the draft it
  // started, as the toast's Undo did.
  await menu(page, 'undo')
  await page.locator('main article.person[aria-label="eva-s-neu-80"]').waitFor()
  await page.locator('main .first-message .draft-progress').waitFor({ state: 'detached' })

  // Pasted again into the search field, by its text alone, with nobody
  // open, the page finds her by the name on it.
  await page.goto(`${url}/app/people`)
  await search(page).focus()
  await page.evaluate((text) => {
    const data = new DataTransfer()
    data.setData('text/plain', text)
    document.activeElement.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  }, text)
  await page.waitForURL(opened)
  expect('the page went into the search', (await search(page).inputValue()) === '')

  // A page of someone the app does not have, with its link in the HTML,
  // adds them and opens them, and Undo takes them out again (Tim, 25
  // November 2026).
  await page.goto(`${url}/app/people`)
  await page.evaluate(() => {
    document.activeElement?.blur()
    const data = new DataTransfer()
    data.setData('text/plain', 'Ida Unbekannt\n· 1st\nCoach\nAbout\nIch coache.')
    data.setData('text/html', '<a href="/in/ida-unbekannt-81/">Ida</a><a href="/in/ida-unbekannt-81/overlay/contact-info/">Contact info</a>')
    document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true }))
  })
  await page.locator('main article.person[aria-label="Ida Unbekannt"]').waitFor()
  await page.locator('.toast-region', { hasText: 'Added them from the page' }).waitFor()
  expect('the toast offers Undo, which the Edit menu has now', !(await page.locator('.toast-region button', { hasText: 'Undo' }).count()))
  await menu(page, 'undo')
  await page.waitForURL(/\/app\/people$/)
  await page.locator('.toast-region', { hasText: 'Took out 1 person you added' }).waitFor()
  const gone = await call('People', { filter: 'connected', q: 'Unbekannt' })
  expect('Undo left her in the app', gone.people.length === 0)

  // As text alone, with no link to add her under, it says what is missing.
  await page.evaluate(() => {
    document.activeElement?.blur()
    const data = new DataTransfer()
    data.setData('text/plain', 'Ida Unbekannt\n· 2nd\nCoach\nAbout\nIch coache.')
    document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true }))
  })
  await page.locator('.toast-region', { hasText: 'without the link to their profile' }).waitFor()
  expect('a person opened', !/\/app\/people\/\d+$/.test(page.url()))
})

await walk('Links dropped on the window light all of it and are added, from any page', async (browser) => {
  const page = await people(browser)
  // The profile is read once the walk saw the row named by its link.
  await bridge.holdExa()
  await page.goto(`${url}/app/searches`)
  await page.locator('main').waitFor()
  await page.evaluate(() => {
    const data = new DataTransfer()
    data.setData('text/uri-list', 'https://www.linkedin.com/in/jule-probe-75')
    const at = document.querySelector('main')
    at.dispatchEvent(new DragEvent('dragenter', { dataTransfer: data, bubbles: true }))
    at.dispatchEvent(new DragEvent('dragover', { dataTransfer: data, bubbles: true, cancelable: true }))
  })
  // It fades in, so it is read once it has.
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => {}))))
  const lit = await page.evaluate(() => getComputedStyle(document.querySelector('.landing')).opacity)
  expect(`the window was lit to ${lit}`, lit === '1')
  await page.evaluate(() => {
    const data = new DataTransfer()
    data.setData('text/uri-list', 'https://www.linkedin.com/in/jule-probe-75')
    document.querySelector('main').dispatchEvent(new DragEvent('drop', { dataTransfer: data, bubbles: true, cancelable: true }))
  })
  // The one person it adds opens, with the list under Connected beside them.
  await page.waitForURL(/\/app\/people\/\d+$/)
  await page.locator('main .prow b', { hasText: 'jule-probe-75' }).waitFor()
  expect('Connected is not chosen', (await pressed(page).textContent()).startsWith('Connected'))
  await page.waitForFunction(() => getComputedStyle(document.querySelector('.landing')).opacity === '0')
  await done(page)
})

await walk('At 390 px the search, Add 2 and the filters fit with no sideways scrolling', async (browser) => {
  const page = await people(browser, 390)
  await search(page).fill('https://www.linkedin.com/in/kai-probe-76 https://www.linkedin.com/in/lou-probe-77')
  await page.waitForFunction(() => document.querySelector('main button.start')?.textContent.trim() === 'Add 2')
  const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(`the page scrolls ${over} px sideways`, over <= 0)
})

await bridge.close()
process.exit(failed ? 1 : 0)
