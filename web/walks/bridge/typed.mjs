// Walks what becomes of words typed, dictated or pasted when something
// else happens before they are saved, against the real Go side, in
// Chromium: another person opens, a save is still on its way, the app
// refuses them, Escape, Cmd+Q. The front end audit of 24 December 2026
// lost words in each of them, or saved them on the wrong person. `make
// bridge-walks` runs it, and so does CI.
import { url, bridge, call, callPath, argsOf, isAnswer } from '../lib/bridge.mjs'
import { drawn } from '../lib/settled.mjs'
import { end, walk } from '../lib/walk.mjs'

const lea = 1005
const paul = (await call('People', { q: 'paul' })).people[0].id
const mia = 1003
// Who opens next, a row of New beside them. A link to Paul marks him
// connected, so he leaves New.
const next = 1004
const said = 'The run stopped at the third search.'

const open = async (page, id) => {
  await page.goto(`${url}/app/people/${id}`)
  await page.evaluate(() => window.__listening)
  await page.locator(`#notes-${id}`).waitFor()
}

// saved resolves once the app has answered a save of id that sent text.
const saved = (page, id, text) => page.waitForResponse((r) => isAnswer(r, 'PatchPerson') && argsOf(r.request())[0] === id && Object.values(argsOf(r.request())[1])[0] === text)

// holding keeps the app's next answer to method until let go, so a step
// happens while it is on its way.
async function holding(page, method) {
  let release, hit
  const held = new Promise((r) => (release = r))
  const sent = new Promise((r) => (hit = r))
  let first = true
  await page.route(`**${callPath(method)}`, async (route) => {
    if (!first) return route.continue()
    first = false
    const response = await route.fetch()
    hit()
    await held
    await route.fulfill({ response })
  })
  return { sent, release }
}

const drop = (page, link) =>
  page.evaluate((link) => {
    const data = new DataTransfer()
    data.setData('text/uri-list', link)
    for (const type of ['dragenter', 'dragover', 'drop']) document.body.dispatchEvent(new DragEvent(type, { bubbles: true, cancelable: true, dataTransfer: data }))
  }, link)

// deaf keeps blur from a field that is taken off the page, as WebKit
// does, which the app runs in. Chromium tells it.
const deaf = (page) =>
  page.evaluate(() => addEventListener('blur', (e) => {
    if (e.target instanceof Element && !e.target.checkVisibility()) e.stopImmediatePropagation()
  }, true))

// dictate writes Vorher. into Lea's notes and has the microphone listen
// there.
async function dictate(page) {
  await page.locator(`#notes-${lea}`).fill('Vorher.')
  await page.locator(`#notes-${lea}`).hover()
  const listening = page.waitForResponse((r) => isAnswer(r, 'Listen'))
  await page.locator('.person .mic button.dictate').click()
  await listening
}

const variation = (page, name) => page.locator('details.part').filter({ has: page.locator('summary .name', { hasText: new RegExp(`^${name}$`) }) })

const walks = [
  {
    name: 'A link dropped while a note and a first message are typed opens its person, and the words stay with theirs',
    async run(page) {
      const link = (await call('Person', paul)).profiles[0].url
      for (const [field, key] of [['notes', 'notes'], ['message-text', 'draft']]) {
        await call('PatchPerson', paul, { [key]: 'Pauls eigener Text' })
        for (const engine of ['Chromium', 'WebKit']) {
          await open(page, lea)
          if (engine === 'WebKit') await deaf(page)
          const text = `Getippt in ${engine}`
          const kept = saved(page, lea, text)
          await page.locator(`#${field}-${lea}`).fill(text)
          await drop(page, link)
          await page.locator(`#notes-${paul}`).waitFor()
          await kept
          const [l, p] = [(await call('Person', lea))[key], (await call('Person', paul))[key]]
          if (l !== text) return `as in ${engine}, ${key} of the one typed for is ${JSON.stringify(l)}`
          if (p !== 'Pauls eigener Text') return `as in ${engine}, ${key} of the one opened became ${JSON.stringify(p)}`
        }
      }
      return ''
    },
  },
  {
    name: 'Words typed while a save is on its way stay, and save on the person they are of, though the next one opened',
    async run(page) {
      for (const [field, key] of [['notes', 'notes'], ['message-text', 'draft']]) {
        await call('PatchPerson', next, { [key]: '' })
        await open(page, mia)
        const box = page.locator(`#${field}-${mia}`)
        const first = await holding(page, 'PatchPerson')
        await box.fill('eins')
        await box.blur()
        await first.sent
        await box.fill('eins und zwei')
        await page.locator(`#person-row-${next}`).click()
        await page.locator(`#notes-${next}`).waitFor()
        const second = saved(page, mia, 'eins und zwei')
        first.release()
        await second
        await page.unroute(`**${callPath('PatchPerson')}`)
        if ((await call('Person', mia))[key] !== 'eins und zwei') return `${key} is ${JSON.stringify((await call('Person', mia))[key])}`
        if ((await call('Person', next))[key] !== '') return `${key} landed on the next person`

        // The same with the person still open: the answer to the first
        // save takes nothing away.
        await open(page, mia)
        const again = await holding(page, 'PatchPerson')
        await box.fill('drei')
        await box.blur()
        await again.sent
        await box.pressSequentially(' und vier')
        const answered = saved(page, mia, 'drei')
        again.release()
        await answered
        await drawn(page)
        if ((await box.inputValue()) !== 'drei und vier') return `${key} typed on went back to ${JSON.stringify(await box.inputValue())}`
        const last = saved(page, mia, 'drei und vier')
        await box.blur()
        await last
        await page.unroute(`**${callPath('PatchPerson')}`)
      }
      return ''
    },
  },
  {
    name: 'A note the app could not save once its person was closed says so',
    async run(page) {
      await open(page, mia)
      await page.route(`**${callPath('PatchPerson')}`, (route) => route.fulfill({ status: 500, json: { message: 'the file could not be written', cause: { error: 'the file could not be written' } } }))
      await page.locator(`#notes-${mia}`).fill('nie gespeichert')
      await page.locator(`#person-row-${next}`).click()
      await page.locator('.toast', { hasText: 'A note was not saved' }).waitFor()
      return ''
    },
  },
  {
    // On a Mac Escape also ends Dictation, so it never throws words away.
    name: 'In Settings, words typed stay when the app refuses them, while they save, and on Escape',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const brief = page.locator('textarea[id^="set-"]').first()
      await brief.waitFor()
      const key = (await brief.getAttribute('id')).slice('set-'.length)
      const was = await brief.inputValue()
      const row = page.locator('form.setting').filter({ has: page.locator(`#set-${key}`) })
      const now = async () => (await call('Settings')).find((s) => s.key === key).value
      try {
        await brief.fill(`${was}\nneu\u200b`)
        await brief.blur()
        await row.locator('.field-error').waitFor()
        if ((await brief.inputValue()) !== `${was}\nneu\u200b`) return 'a refusal threw the words away'
        await brief.fill(`${was}\nneu`)
        if (await row.locator('.field-error').count()) return 'the refusal stays once the words are put right'
        const held = await holding(page, 'PatchSetting')
        await page.keyboard.press('Escape')
        if (await brief.evaluate((b) => b === document.activeElement)) return 'Escape left the caret in the brief'
        await held.sent
        await brief.press('ControlOrMeta+End')
        await brief.pressSequentially(' und mehr')
        const first = page.waitForResponse((r) => isAnswer(r, 'PatchSetting'))
        held.release()
        await first
        await drawn(page)
        if ((await brief.inputValue()) !== `${was}\nneu und mehr`) return 'the answer to a save threw away what was typed since'
        const second = page.waitForResponse((r) => isAnswer(r, 'PatchSetting'))
        await brief.blur()
        await second
        if ((await now()) !== `${was}\nneu und mehr`) return 'the app does not hold what was typed'

        // Settings left with a link dropped on it saves too.
        await deaf(page)
        const left = page.waitForResponse((r) => isAnswer(r, 'PatchSetting'))
        await brief.fill(`${was}\nvor dem Link`)
        await drop(page, (await call('Person', paul)).profiles[0].url)
        await left
        if ((await now()) !== `${was}\nvor dem Link`) return 'a link dropped took the brief with it'
      } finally {
        await call('PatchSetting', key, was)
      }
      return ''
    },
  },
  {
    name: 'A variation typed in the template saves on Escape, and with a link dropped on the page',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const part = variation(page, 'greeting')
      await part.locator('summary').click()
      const kept = async () => (await call('Template')).parts.find((p) => p.name === 'greeting').variations
      const put = () => page.waitForResponse((r) => isAnswer(r, 'PutTemplatePart'))
      const first = part.locator('li.variation:not(.add) textarea').first()
      const was = await kept()
      try {
        let answered = put()
        await first.fill('Servus')
        await first.press('Escape')
        await answered
        if ((await kept())[0] !== 'Servus') return `Escape left ${JSON.stringify(await kept())}`
        answered = put()
        await part.locator('li.add textarea').fill('Moin')
        await page.keyboard.press('Escape')
        await answered
        if ((await kept()).at(-1) !== 'Moin') return `Escape in a new variation left ${JSON.stringify(await kept())}`
        await deaf(page)
        answered = put()
        await first.fill('Grüezi')
        await drop(page, (await call('Person', paul)).profiles[0].url)
        await answered
        if ((await kept())[0] !== 'Grüezi') return `a link dropped left ${JSON.stringify(await kept())}`
      } finally {
        await call('PutTemplatePart', 'greeting', was, null)
      }
      return ''
    },
  },
  {
    name: 'The last words of a dictation are kept on their person when another is opened, and show when they are opened again',
    async run(page) {
      await bridge.speech()
      const mic = page.locator('.person .mic button.dictate')
      // Ended with Enter, or still listening, as the next person opens.
      for (const how of ['Enter', 'the next person']) {
        await call('PatchPerson', next, { notes: '' })
        await open(page, lea)
        await dictate(page)
        const stop = await holding(page, 'StopListening')
        const kept = saved(page, lea, `Vorher. ${said}`)
        if (how === 'Enter') await page.keyboard.press('Enter')
        await page.locator(`#person-row-${next}`).click()
        await page.locator(`#notes-${next}`).waitFor()
        await stop.sent
        // Opened again before the words are in, they come once they are.
        await page.locator(`#person-row-${lea}`).click()
        const notes = page.locator(`#notes-${lea}`)
        // Until then the notes take no typing, which would take the place
        // of the words, and say why.
        await notes.click()
        await page.keyboard.type('Zu früh')
        if ((await notes.inputValue()) !== 'Vorher.') return `ended with ${how}, the notes took typing before the words were in`
        if ((await mic.getAttribute('aria-label')) !== 'Writing') return `ended with ${how}, the microphone says ${await mic.getAttribute('aria-label')}`
        // A first message typed meanwhile stays, with the caret.
        const message = page.locator(`#message-text-${lea}`)
        await message.fill('Hallo Lea')
        stop.release()
        await kept
        await page.waitForFunction(([id, said]) => document.getElementById(`notes-${id}`)?.value.endsWith(said), [lea, said])
        await page.keyboard.type(', guten Tag')
        if ((await message.inputValue()) !== 'Hallo Lea, guten Tag') return `ended with ${how}, the message typed meanwhile is ${JSON.stringify(await message.inputValue())}`
        await notes.click()
        await page.keyboard.press('Control+End')
        await page.keyboard.type(' Neu.')
        if (!(await notes.inputValue()).endsWith(`${said} Neu.`)) return `ended with ${how}, the notes take no typing once the words are in`
        await page.unroute(`**${callPath('StopListening')}`)
        const more = saved(page, lea, `Vorher. ${said} Neu.`)
        await notes.blur()
        await more
        const [l, p] = [(await call('Person', lea)).notes, (await call('Person', next)).notes]
        if (l !== `Vorher. ${said} Neu.`) return `ended with ${how}, the notes are ${JSON.stringify(l)}`
        if (p) return `ended with ${how}, the next person got ${JSON.stringify(p)}`
        await call('PatchPerson', lea, { notes: '', draft: '' })
      }
      return ''
    },
  },
  {
    // Last, since the app is on its way out after it.
    name: 'Cmd+Q twice while the notes are dictated and a first message is typed keeps both before the app quits',
    async run(page) {
      await bridge.speech()
      await call('PatchPerson', lea, { notes: '', draft: '' })
      await open(page, lea)
      await dictate(page)
      await page.locator(`#message-text-${lea}`).fill('Getippt vor Cmd+Q')
      const told = page.waitForResponse((r) => isAnswer(r, 'TypedSaved'))
      await bridge.quit(page)
      await bridge.quit(page)
      await told
      const { notes, draft } = await call('Person', lea)
      if (notes !== `Vorher. ${said}`) return `the app quits with the notes ${JSON.stringify(notes)}`
      return draft === 'Getippt vor Cmd+Q' ? '' : `the app quits with the first message ${JSON.stringify(draft)}`
    },
  },
]

for (const w of walks) {
  await bridge.reset()
  await walk(w.name, w.run, { viewport: { width: 1280, height: 900 } })
}
await end()
