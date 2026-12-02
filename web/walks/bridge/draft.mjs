// Walks a first message against the real Go side, in Chromium. The draft
// is the app's own: it reads the profile from the invented Exa, loads the
// invented language model and asks it, see bridge_exa_test.go and
// bridge_language_test.go. A walk that has to see a step on its way holds
// Exa or the model and lets it go, so nothing waits on the clock.
// `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'
import { drawn, reads } from '../lib/settled.mjs'

// The template the walks draft with, one variation each, so a message is
// known before it is written. The first is what most walks draft, the
// second what Draft again writes.
const firstOrigin = 'Hallo #first_name#, danke fürs Vernetzen! Du bist mir aufgefallen, weil #reason#. Hättest du als #portrait# Lust auf ein Gespräch? Tim'
const secondOrigin = 'Hallo #first_name#, schön, dass wir jetzt vernetzt sind. Weil #reason#, frage ich dich als #portrait#: Magst du mein Gast sein? Tim'
// What the invented model writes, see inventedPortrait and inventedReason.
const hook = { portrait: 'Gründerin aus Köln', reason: 'du dein eigenes Studio aufgebaut hast' }
// The message the app puts together for first from origin, with the
// model's part, or … where it has none yet.
function message(origin, first, part = hook) {
  return origin.replace('#first_name#', first).replace('#portrait#', part.portrait ?? '…').replace('#reason#', part.reason ?? '…')
}
const writing = { portrait: '…', reason: '…' }

async function api(method, path, body) {
  const r = await fetch(`${url}${path}`, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) })
  if (!r.ok) throw new Error(`${method} ${path} answered ${r.status}: ${await r.text()}`)
  return r.status === 204 ? undefined : r.json()
}
const origin = (text) => api('PUT', '/api/template/parts/origin', { variations: [text] })
const use = (name) => api('POST', '/api/language/use', { name })
const gemma = 'gemma-4-26B_q4_0-it.gguf'
const qwen = 'Qwen3-14B-Q4_K_M.gguf'

const kept = (id) => api('GET', `/api/people/${id}`).then((p) => p.draft)
// The draft of a person as the app has it now.
const job = async (id) => (await api('GET', '/api/drafts')).find((j) => j.person_id === id)

const box = (page) => page.locator('.first-message textarea')
const act = (page) => page.locator('.person button.act').first()
const step = (page) => page.locator('.first-message .step')

async function open(page, id) {
  await page.goto(`${url}/app/people/${id}`)
  await act(page).waitFor()
  await page.evaluate(() => window.__listening)
}

// A draft written from start to end with Draft, the whole message,
// Tim's to change.
async function drafted(page, text) {
  await act(page).click()
  await page.waitForFunction((text) => {
    const t = document.querySelector('.first-message textarea')
    return t && !t.readOnly && t.value === text
  }, text)
}

// The page took the event that the draft of id is in state.
const told = (page, id, state) => page.waitForFunction(([id, state]) => {
  const j = window.__said.draft
  return j && j.person_id === id && j.state === state
}, [id, state])

const walks = [
  {
    name: 'Draft writes the message where it can be read as it is written',
    async run(page) {
      // The profile is read from Exa first, and the model loaded, since
      // the app has just started. Both wait for the walk.
      await bridge.holdExa()
      await bridge.language('hold')
      await bridge.language('unload')
      await open(page, 1003)
      const button = act(page)
      if ((await button.innerText()).trim() !== 'Draft') return `the button reads ${JSON.stringify(await button.innerText())}`
      // The box is there before anything was drafted, empty, so Tim can
      // write one himself (Tim, 22 November 2026).
      if ((await box(page).count()) !== 1 || (await box(page).inputValue()) !== '') return 'no empty box stands ready before anything was drafted'
      await button.click()
      await step(page).filter({ hasText: 'Reading their profile from Exa' }).waitFor()
      if ((await act(page).innerText()).trim() !== 'Cancel') return `while it runs the button reads ${await act(page).innerText()}`
      await bridge.releaseExa()
      await step(page).filter({ hasText: 'Loading Gemma 4 26B A4B' }).waitFor()
      await bridge.language('pass')
      await step(page).filter({ hasText: 'Writing with Gemma 4 26B A4B' }).waitFor()
      // The message is there at once, with … where the model's part goes.
      const want = message(firstOrigin, 'Mia', writing)
      await page.waitForFunction((want) => document.querySelector('.first-message textarea')?.value === want, want)
      if (!(await box(page).evaluate((t) => t.readOnly))) return 'the box can be typed in while the model writes'
      // Earlier drafts say how long one takes, so the time left is known.
      await page.waitForFunction(() => /^\d+ s so far, about \d+ s left$/.test(document.querySelector('.first-message .meta')?.textContent.trim() ?? ''))
      // One progress, the fill in Cancel, and no second bar beside it.
      if (await page.locator('.first-message .progress').count()) return 'a bar of its own shows beside Cancel'
      const fill = await act(page).locator('.fill i').evaluate((i) => i.style.transform)
      const at = /^translateX\(-([\d.]+)%\)$/.exec(fill)
      if (!at || !(Number(at[1]) > 0 && Number(at[1]) < 100)) return `Cancel is filled ${JSON.stringify(fill)}`
      await bridge.language('release')
      await page.waitForFunction((want) => {
        const t = document.querySelector('.first-message textarea')
        return t && !t.readOnly && t.value === want
      }, message(firstOrigin, 'Mia'))
      if ((await kept(1003)) !== message(firstOrigin, 'Mia')) return 'the app did not keep the message'
      return ''
    },
  },
  {
    // While the model writes, the box takes nothing, a paste from a page
    // like LinkedIn's message field neither (review of #84).
    name: 'A paste goes nowhere while the model writes the message',
    async run(page) {
      await page.setContent('<meta charset="utf-8"><style>p { margin: 0 }</style><div contenteditable="true"><p>Hallo,</p><p><br></p><p>bis bald</p></div>')
      await page.locator('[contenteditable]').click()
      await page.keyboard.press('Control+A')
      await page.keyboard.press('Control+C')
      await bridge.language('hold')
      await open(page, 1003)
      await act(page).click()
      const want = message(firstOrigin, 'Mia', writing)
      await page.waitForFunction((want) => document.querySelector('.first-message textarea')?.value === want, want)
      await box(page).click()
      await page.keyboard.press('Control+V')
      const value = await box(page).inputValue()
      await bridge.language('release')
      if (value !== want) return `a paste while the model writes made it ${JSON.stringify(value)}`
      return ''
    },
  },
  {
    name: 'The message is Tim’s to change, and the copy mark copies all of it',
    async run(page) {
      // The app's web view refuses the window's own clipboard, as Tim saw
      // testing #60 on 22 November 2026, so the walk refuses it too.
      await page.addInitScript(() => {
        navigator.clipboard.writeText = () => Promise.reject(new DOMException('The request is not allowed by the user agent or the platform in the current context, possibly because the user denied permission.', 'NotAllowedError'))
      })
      await open(page, 1004)
      const first = message(firstOrigin, 'Jan')
      await drafted(page, first)
      await box(page).fill(`${first} PS`)
      await box(page).blur()
      await page.locator('.first-message .state').filter({ hasText: 'Saved' }).waitFor()
      if ((await kept(1004)) !== `${first} PS`) return 'the change was not saved'
      // The copy mark shows only while the pointer is on the box.
      const mark = page.locator('.first-message button.copy')
      await page.mouse.move(0, 0)
      if ((await mark.evaluate((b) => getComputedStyle(b).opacity)) !== '0') return 'the copy mark shows with the pointer away from the box'
      await box(page).hover()
      if ((await mark.evaluate((b) => getComputedStyle(b).opacity)) !== '1') return 'the copy mark does not show with the pointer on the box'
      const asked = page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === '/api/clipboard')
      await mark.click()
      await page.waitForFunction(() => document.querySelector('.first-message button.copy')?.getAttribute('aria-label') === 'Copied')
      const copied = (await asked).postDataJSON().text
      if (copied !== `${first} PS`) return `Copy copied ${JSON.stringify(copied)}`
      if (await page.locator('.first-message .problem, .toast').count()) return 'a copy that worked says something went wrong'
      // The tick stays while it shows, with the pointer gone.
      await page.mouse.move(0, 0)
      if ((await mark.evaluate((b) => getComputedStyle(b).opacity)) !== '1') return 'the tick hides with the pointer away'
      return ''
    },
  },
  {
    // Tim, 24 November 2026: a double click whose second press is held
    // and dragged picks a phrase word by word, as everywhere on the Mac.
    // And since #112 a plain double click selects one word, not the whole
    // message, as in any other text box.
    name: 'A double click selects a word, and held and dragged selects word by word',
    async run(page) {
      await open(page, 1009)
      await drafted(page, message(firstOrigin, 'Nele'))
      const b = await box(page).boundingBox()
      const [pad, line] = await box(page).evaluate((t) => [parseFloat(getComputedStyle(t).paddingLeft), parseFloat(getComputedStyle(t).lineHeight)])
      if (b.height < 2.5 * line) return `the message fits ${b.height} px, too few lines to drag down a line`
      const x = b.x + pad + 8
      const y = b.y + line / 2 + 4
      // Where "danke" is, a little into it, measured in the box's font.
      const into = await box(page).evaluate((t) => {
        const c = document.createElement('canvas').getContext('2d')
        c.font = getComputedStyle(t).font
        return c.measureText('Hallo Nele, dan').width
      })
      const danke = b.x + pad + into
      // A double click at (from) whose second press is held and moved to
      // (to), and what it selected.
      async function drag(from, to) {
        await page.mouse.move(...from)
        await page.mouse.down({ clickCount: 1 })
        await page.mouse.up({ clickCount: 1 })
        await page.mouse.down({ clickCount: 2 })
        await page.mouse.move(...to, { steps: 8 })
        await page.mouse.up({ clickCount: 2 })
        const [start, end, value] = await box(page).evaluate((t) => [t.selectionStart, t.selectionEnd, t.value])
        return { start, end, value, picked: value.slice(start, end), all: start === 0 && end === value.length }
      }
      // Into "Hallo", the first word, then forward across "Nele," and a
      // little into "danke", on the first line.
      let s = await drag([x, y], [danke, y])
      if (s.all) return 'a double click held and dragged forward selects all of the message'
      if (s.start !== 0) return `the drag from "Hallo" starts its selection at ${s.start}`
      if (!/^Hallo Nele\b/.test(s.picked)) return `a drag forward over three words selects ${JSON.stringify(s.picked)}`
      if (/\w/.test(s.value[s.end] ?? '')) return `the drag forward ends inside a word, at ${JSON.stringify(s.picked)}`
      // From "danke" back to "Hallo": whole words, ending after "danke".
      s = await drag([danke, y], [x, y])
      if (s.all) return 'a double click held and dragged backward selects all of the message'
      if (s.start !== 0 || !/^Hallo Nele, danke$/.test(s.picked)) return `a drag backward from "danke" selects ${JSON.stringify(s.picked)}`
      // From "Hallo" straight down onto the second line.
      s = await drag([x, y], [x, y + line])
      if (s.all) return 'a double click held and dragged down a line selects all of the message'
      if (s.start !== 0 || !s.picked.includes('Vernetzen')) return `a drag down a line selects ${JSON.stringify(s.picked)}`
      if (/\w/.test(s.value[s.end] ?? '')) return `the drag down a line ends inside a word, at ${JSON.stringify(s.picked)}`
      // A plain double click afterwards, on "danke", selects that word
      // and nothing more.
      await page.mouse.dblclick(danke, y)
      const [start, end, value] = await box(page).evaluate((t) => [t.selectionStart, t.selectionEnd, t.value])
      const word = value.slice(start, end)
      if (word.trim() !== 'danke') return `a double click on "danke" selects ${JSON.stringify(word)}`
      return ''
    },
  },
  {
    // Tim saw the box keep its first size while the model wrote and jump
    // once it was done, 22 November 2026. The app shows the message with
    // … for the model's part while it writes, and the box is as tall as
    // that, then as tall as the whole message.
    name: 'The box is as tall as the message while the model writes it and once it is done',
    async run(page) {
      // A long template, so the message takes many lines.
      const long = `${firstOrigin} ${'Ich spreche mit Menschen über ihre erste Erinnerung, und deine würde mich sehr interessieren. '.repeat(4)}`
      await origin(long.trim())
      try {
        await bridge.language('hold')
        await open(page, 1000)
        await act(page).click()
        const fits = (want) => page.waitForFunction((want) => {
          const t = document.querySelector('.first-message textarea')
          return t && t.value === want && { over: t.scrollHeight - t.clientHeight, h: t.clientHeight }
        }, want).then((h) => h.jsonValue())
        const during = await fits(message(long.trim(), 'Lea', writing))
        if (during.over > 0) return `while the model writes the text is ${during.over} px taller than its box`
        await bridge.language('release')
        const after = await fits(message(long.trim(), 'Lea'))
        if (after.over > 0) return `once it is done the text is ${after.over} px taller than its box`
        if (after.h < during.h) return `the box shrank from ${during.h} px to ${after.h} px as the model's part came in`
        return ''
      } finally {
        await bridge.language('release')
        await origin(firstOrigin)
      }
    },
  },
  {
    // An error shows where it happened, over the box, never as a toast
    // over the window, and in words Tim can act on (22 November 2026).
    name: 'A copy the Mac refuses says what to do, over the message, with no toast',
    async run(page) {
      await bridge.clipboardFails()
      await open(page, 1004)
      await box(page).hover()
      await page.locator('.first-message button.copy').click()
      const line = page.locator('.first-message .box .problem')
      await line.waitFor()
      const said = (await line.innerText()).trim()
      if (said !== 'Could not copy the message. Click in it, press Cmd+A, then Cmd+C.') return `the line says ${JSON.stringify(said)}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      const [b, l] = await Promise.all([box(page).boundingBox(), line.boundingBox()])
      if (l.y < b.y || l.y + l.height > b.y + b.height || l.x < b.x || l.x + l.width > b.x + b.width) return 'the line is not over the box'
      return ''
    },
  },
  {
    // A message the app could not save says so over the box, and Draft
    // writes nothing over it. Typing takes the words away, since they
    // cover the first line of the message (the review of #124). The app
    // refuses the save the way it does when it cannot write its file.
    name: 'Draft after a save the app refused says so over the message and starts no draft, and typing takes it away',
    async run(page) {
      await open(page, 1001)
      let started = 0
      await page.route(/\/api\/people\/1001\/draft$/, (route) => { started++; return route.fallback() })
      await page.route('**/api/people/1001', (route) => route.request().method() === 'PATCH'
        ? route.fulfill({ status: 500, json: { error: 'The file could not be written.' } })
        : route.fallback())
      await box(page).fill('Hallo Tom')
      await act(page).click()
      const line = page.locator('.first-message .box .problem')
      await line.waitFor()
      const said = (await line.innerText()).trim()
      if (said !== 'The file could not be written. Report') return `the line says ${JSON.stringify(said)}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      await drawn(page)
      if (started) return 'Draft started over the message it could not save'
      if (await job(1001)) return 'the app has a draft for them'
      await box(page).press('End')
      await page.keyboard.type('!')
      await line.waitFor({ state: 'detached' })
      return ''
    },
  },
  {
    name: 'Draft again writes a new message, and Undo in the Edit menu brings the one before back',
    async run(page) {
      const first = message(firstOrigin, 'Nora')
      const second = message(secondOrigin, 'Nora')
      await open(page, 1005)
      await drafted(page, first)
      if ((await act(page).innerText()).trim() !== 'Draft again') return `after a draft the button reads ${await act(page).innerText()}`
      // Tim changes the template, and drafts again.
      await origin(secondOrigin)
      try {
        await drafted(page, second)
        await page.evaluate(() => document.activeElement?.blur())
        await bridge.menu(page, 'undo')
        await page.waitForFunction((text) => document.querySelector('.first-message textarea')?.value === text, first)
        if ((await kept(1005)) !== first) return 'Undo did not save the message before'
        // Cmd+Y in the box, with nothing typed in it, does again what Cmd+Z
        // took back, and the caret stays in the box.
        await box(page).click()
        await bridge.menu(page, 'redo')
        await page.waitForFunction((text) => document.querySelector('.first-message textarea')?.value === text, second)
        if (!(await page.evaluate(() => document.activeElement?.matches('.first-message textarea')))) return 'Cmd+Y took the caret out of the message'
      } finally {
        await origin(firstOrigin)
      }
      return ''
    },
  },
  {
    name: 'Draft’s answer arriving after the event that the draft failed leaves it failed',
    async run(page) {
      // The app tells that it failed before its answer to Draft reaches
      // the window, as it did on Tim’s Mac on 20 November 2026. The model
      // fails to load, and the walk holds the app's answer until the page
      // took the event.
      await bridge.language('unload')
      await bridge.language('fails', 'The language model stopped answering')
      await open(page, 1008)
      await page.route(/\/api\/people\/1008\/draft$/, async (route) => {
        const answer = await route.fetch()
        await told(page, 1008, 'failed')
        await route.fulfill({ response: answer })
      })
      await act(page).click()
      await page.locator('.first-message .failed').filter({ hasText: 'The language model stopped answering' }).waitFor()
      await page.locator('.person button.act', { hasText: /^Draft$/ }).waitFor()
      if (await step(page).count()) return 'the draft still waits after it failed'
      return ''
    },
  },
  {
    name: 'A draft that failed for want of a copy says nothing once the page is pasted',
    async run(page) {
      // Tim's report of 24 November 2026, #88: Draft said Exa has no
      // copy, he pasted the page, and the line still said so. Exa has no
      // copy of Ben's profile.
      await bridge.exaLacks('example-1011')
      await open(page, 1011)
      await act(page).click()
      const line = page.locator('.first-message .failed')
      await line.filter({ hasText: 'Exa has no copy' }).waitFor()
      await page.evaluate(() => {
        document.activeElement?.blur()
        const data = new DataTransfer()
        data.setData('text/plain', 'Ben Probe\n· 1st\nGründerin\nAbout\nIch töpfere.')
        document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true }))
      })
      await page.locator('.toast-region', { hasText: 'Kept the page' }).waitFor()
      await line.waitFor({ state: 'detached' })
      return ''
    },
  },
  {
    name: 'The drafts read as a person opens leave a newer end alone',
    async run(page) {
      // The window asks for the drafts as a person opens, and the app
      // tells that the draft is done before that answer arrives, an
      // answer that still says it writes. The newer end stays.
      await bridge.language('hold')
      await api('POST', '/api/people/1007/draft', {})
      // The answer the page gets is the one of while it wrote, held until
      // the draft is done.
      let release
      const held = new Promise((r) => (release = r))
      await page.route('**/api/drafts', async (route) => {
        const answer = await route.fetch()
        await held
        await route.fulfill({ response: answer })
      })
      const answered = await reads(page)
      await open(page, 1007)
      await bridge.language('release')
      await told(page, 1007, 'done')
      release()
      await answered('/api/drafts')
      await drawn(page)
      if (await step(page).count()) return 'the draft went back to writing after it was done'
      return ''
    },
  },
  {
    name: 'Settings in the sidebar wears no dot while nothing there stands in the way',
    async run(page) {
      // Both answers in, then the rail is read, rather than a wait on
      // the clock.
      const answered = Promise.all([page.waitForResponse('**/api/keys'), page.waitForResponse('**/api/language')])
      await page.goto(`${url}/app/people/1000`)
      await answered
      await act(page).waitFor()
      if (await page.locator('a.nav[href="/app/settings"] .dot').count()) return 'Settings wears a dot with the key saved and the model here'
      return ''
    },
  },
  {
    name: 'Settings in the sidebar wears a red dot without the Exa key',
    async run(page) {
      await api('DELETE', '/api/keys/exa', {})
      try {
        await page.goto(`${url}/app/people/1000`)
        const settings = page.locator('a.nav[href="/app/settings"]')
        await settings.locator('.dot.err').waitFor()
        const title = await settings.getAttribute('title')
        if (title !== 'Settings. Runs need the Exa key') return `Settings in the sidebar says ${JSON.stringify(title)}`
        return ''
      } finally {
        await api('PUT', '/api/keys/exa', { key: 'invented' })
      }
    },
  },
  {
    name: 'Draft without a language model goes to the model in Settings',
    async run(page) {
      // The model picked is one not downloaded yet.
      await use(qwen)
      try {
        let asked = 0
        await page.route(/\/api\/people\/\d+\/draft$/, (route) => { asked++; return route.fallback() })
        await page.goto(`${url}/app/people/1000`)
        await act(page).waitFor()
        await page.waitForFunction(() => /Download it in Settings/.test(document.querySelector('.person button.act')?.title ?? ''))
        await act(page).click()
        await page.locator('#language').waitFor()
        await page.waitForFunction(() => {
          const r = document.querySelector('#language').getBoundingClientRect()
          return r.top >= 0 && r.bottom <= innerHeight
        })
        if (asked) return 'Draft was asked for with no model'
        // And Settings in the sidebar says why it is the way, the way
        // Updates wears its own dot.
        const settings = page.locator('a.nav[href="/app/settings"]')
        if (!(await settings.locator('.dot.warn').count())) return 'Settings in the sidebar wears no dot without a model'
        const title = await settings.getAttribute('title')
        if (title !== 'Settings. Drafts need Qwen3 14B. Download it in Settings') return `Settings in the sidebar says ${JSON.stringify(title)}`
        return ''
      } finally {
        await use(gemma)
      }
    },
  },
  {
    // The key is at the top of Settings, not at the language model.
    name: 'A draft that failed for want of the Exa key leads to the key in Settings',
    async run(page) {
      await api('DELETE', '/api/keys/exa', {})
      try {
        // Sara's profile was never read, so the draft reads it first.
        await open(page, 1002)
        await act(page).click()
        const link = page.locator('.first-message .failed').getByRole('link', { name: 'Open Settings' })
        await link.click()
        await page.locator('#exa-key').waitFor()
        if (new URL(page.url()).hash) return `the link went to ${new URL(page.url()).hash}, not the top of Settings`
        const top = await page.locator('#exa-key').evaluate((e) => { const r = e.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight })
        if (!top) return 'the key is not in view'
        return ''
      } finally {
        await api('PUT', '/api/keys/exa', { key: 'invented' })
      }
    },
  },
  {
    // A draft waits for the one before it, and the model it was to write
    // with went meanwhile: Tim picked one not downloaded yet.
    name: 'A draft that failed for want of something in Settings leads there',
    async run(page) {
      await bridge.language('hold')
      await api('POST', '/api/people/1005/draft', {})
      await open(page, 1006)
      await act(page).click()
      await step(page).filter({ hasText: 'Waiting for the draft before it' }).waitFor()
      await use(qwen)
      try {
        await bridge.language('release')
        const alert = page.locator('.first-message .failed')
        await alert.waitFor()
        if ((await act(page).innerText()).trim() !== 'Draft') return `after it failed the button reads ${await act(page).innerText()}`
        // Tim saw "Settings.Open Settings", the link stuck to the full stop.
        const said = (await alert.innerText()).trim()
        if (!said.endsWith('Mac. Open Settings')) return `the line reads ${JSON.stringify(said)}`
        await alert.getByRole('link', { name: 'Open Settings' }).click()
        await page.locator('#language').waitFor()
        await page.waitForFunction(() => {
          const r = document.querySelector('#language').getBoundingClientRect()
          return r.top >= 0 && r.bottom <= innerHeight
        })
        return ''
      } finally {
        await bridge.language('release')
        await use(gemma)
      }
    },
  },
  {
    name: 'Settings has the language model and the prompt, and keeps {{profile}} in it',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const line = page.locator('.language .line')
      // Loaded as the app starts and kept, Tim's choice of 21 November 2026.
      await line.filter({ hasText: /^By Google\. Loaded, about 16\.6 GB of memory while the app is open\./ }).waitFor()
      // The model is named in the list to pick it from, see walks/bridge/pick.mjs.
      const title = (await page.locator('.language button.pick .said > span:not(.room)').innerText()).trim()
      if (title !== 'Gemma 4 26B A4B') return `the model reads ${JSON.stringify(title)}`
      // The language model comes before the speech model.
      const order = await page.evaluate(() => {
        const l = document.querySelector('#language'), s = document.querySelector('#speech')
        return l && s ? l.compareDocumentPosition(s) & Node.DOCUMENT_POSITION_FOLLOWING : 0
      })
      if (!order) return 'the speech model comes before the language model'
      const prompt = page.locator('#set-hook_prompt')
      if ((await prompt.evaluate((t) => t.tagName)) !== 'TEXTAREA') return 'the prompt is a field of one line'
      // The box stands on its own: nothing round it draws a line of its own.
      const framed = await prompt.evaluate((t) => {
        for (let e = t.parentElement; e && !e.classList.contains('group'); e = e.parentElement) {
          if (parseFloat(getComputedStyle(e).borderTopWidth) > 0) return e.className
        }
        return ''
      })
      if (framed) return `the prompt sits in a frame, ${framed}`
      if ((await prompt.getAttribute('aria-labelledby')) !== 'head-hook_prompt') return 'the prompt has no name'
      const text = await prompt.inputValue()
      if (!text.includes('{{profile}}')) return 'the prompt has no {{profile}}'
      await prompt.fill(text.replace('{{profile}}', ''))
      await prompt.blur()
      await page.locator('.field-error').filter({ hasText: '{{profile}}' }).waitFor()
      return ''
    },
  },
  {
    name: 'A draft whose hook did not fit has … in its place, and says why until the next',
    async run(page) {
      await bridge.language('misfit')
      await open(page, 1004)
      const text = message(firstOrigin, 'Jan', writing)
      try {
        await act(page).click()
        await page.waitForFunction((text) => {
          const t = document.querySelector('.first-message textarea')
          return t && !t.readOnly && t.value === text
        }, text)
      } finally {
        await bridge.language('fit')
      }
      const line = page.locator('.first-message .failed')
      await line.filter({ hasText: 'it left out portrait' }).waitFor()
      if ((await line.getAttribute('role')) !== 'alert') return 'the line is not read out'
      if (await box(page).evaluate((t) => t.readOnly)) return 'the message cannot be changed'
      // The next draft that fits says nothing of it.
      await drafted(page, message(firstOrigin, 'Jan'))
      if (await line.count()) return `after the next draft it still says ${await line.innerText()}`
      return ''
    },
  },
  {
    name: 'At 390 px the message fits with nothing to scroll sideways',
    viewport: { width: 390, height: 844 },
    async run(page) {
      await open(page, 1010)
      await drafted(page, message(firstOrigin, 'Ida'))
      const wide = await page.evaluate(() => [document.scrollingElement.scrollWidth, innerWidth])
      if (wide[0] > wide[1]) return `the page is ${wide[0]} px wide in a window of ${wide[1]}`
      const r = await box(page).boundingBox()
      if (r.x < 0 || r.x + r.width > 390) return `the box runs from ${r.x} to ${r.x + r.width}`
      return ''
    },
  },
]

// Every draft is written with the first template, one variation of each
// part, so its message is known.
await origin(firstOrigin)
const browser = await chromium.launch()
let failed = 0
for (const w of walks) {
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
  await context.close()
  // Whatever a walk held, the next starts with the model and Exa free.
  await bridge.language('release')
  await bridge.releaseExa()
}
await browser.close()
await bridge.close()
process.exit(failed ? 1 : 0)
