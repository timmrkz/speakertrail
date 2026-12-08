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
// second what a message emptied is drafted from the next time.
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
// Connect while a draft is written: it carries the beam and the fill, and
// a click stops the draft. There is no button to draft, and no Cancel of
// its own (Tim, 4 December 2026).
const act = (page) => page.locator('.person button.connect[aria-busy="true"]')
// Where everything above and at the top of the message stands: each
// button of the row, the line over the message, and the box's top.
// Whether what the message says lies over its box, moving nothing, as
// a save that failed does (Tim, 4 December 2026).
const overBox = (page) => page.evaluate(() => {
  const note = document.querySelector('.first-message .box .problem')?.getBoundingClientRect()
  const box = document.querySelector('.first-message .box')?.getBoundingClientRect()
  return !!note && !!box && note.top >= box.top && note.bottom <= box.bottom
})
const places = (page) => page.evaluate(() => {
  const r = (e) => { const b = e.getBoundingClientRect(); return [Math.round(b.x), Math.round(b.y), Math.round(b.width), Math.round(b.height)].join(' ') }
  return [...document.querySelectorAll('.person .actions > *'), document.querySelector('.first-message .field-head'), document.querySelector('.first-message textarea')]
    .map((e) => (e === document.querySelector('.first-message textarea') ? r(e).split(' ').slice(0, 3).join(' ') : r(e))).join(' | ')
})
const step = (page) => page.locator('.first-message .step')
// Empties their message, so the next time they open it is drafted anew.
const fresh = (id) => api('PATCH', `/api/people/${id}`, { draft: '' })
// Connects with them from the app's side, which drafts their message
// when they have none, as the Connect button does.
const connect = (id) => api('PATCH', `/api/people/${id}`, { connected: true })

// Opens a person and connects with them, as Tim does once he connected
// on LinkedIn, which drafts their message when they have none. Opening
// alone drafts nothing (Tim, 4 December 2026). Someone connected already
// with no message is taken back and connected again, as Tim can.
async function open(page, id) {
  await page.goto(`${url}/app/people/${id}`)
  await box(page).waitFor()
  await page.evaluate(() => window.__listening)
  const connect = page.locator('.person button.connect')
  if ((await connect.getAttribute('aria-pressed')) === 'true') {
    if (await box(page).inputValue()) return
    await connect.click()
    await page.locator('.person button.connect[aria-pressed="false"]:not([disabled])').waitFor()
  }
  await connect.click()
  // Connecting until the app answers, then connected (#108).
  await page.locator('.person button.connect[aria-pressed="true"]').waitFor()
}

// A draft written from start to end, the whole message, Tim's to change.
async function drafted(page, text) {
  await page.waitForFunction((text) => {
    const t = document.querySelector('.first-message textarea')
    return t && !t.readOnly && t.value === text
  }, text)
  // The pane slides in as the person opens, and the model may be quicker,
  // so the walk goes on once it stands where it stays.
  await page.waitForFunction(() => !document.querySelector('.detail-pane')?.getAnimations({ subtree: true }).length)
}

// The page took the event that the draft of id is in state.
const told = (page, id, state) => page.waitForFunction(([id, state]) => {
  const j = window.__said.draft
  return j && j.person_id === id && j.state === state
}, [id, state])

const walks = [
  {
    // Tim, 4 December 2026: connecting with someone who has no message
    // drafts it, with no button to press.
    name: 'Connecting with a person drafts the message where it can be read as it is written',
    async run(page) {
      // The profile is read from Exa first, and the model loaded, since
      // the app has just started. Both wait for the walk.
      await bridge.holdExa()
      await bridge.language('hold')
      await bridge.language('unload')
      await open(page, 1003)
      await step(page).filter({ hasText: 'Reading their profile from Exa' }).waitFor()
      if (await page.locator('.person button', { hasText: /^Draft/ }).count()) return 'a Draft button stands in the row'
      if ((await act(page).count()) !== 1) return 'Connect carries no beam while the draft is written'
      if ((await act(page).innerText()).trim() !== 'Connected') return `while it runs Connect reads ${await act(page).innerText()}`
      if (await page.locator('.person button.act').count()) return 'a Cancel of its own shows'
      // Nothing moves as the draft starts, goes on and ends: what it does
      // stands on the message's line, and the beam is on Connect. Measured
      // once the pane stands where it stays, as it slides in when the
      // person opens.
      await page.waitForFunction(() => !document.querySelector('.detail-pane')?.getAnimations().length)
      const where = await places(page)
      await bridge.releaseExa()
      await step(page).filter({ hasText: 'Loading Gemma 4 26B A4B' }).waitFor()
      await bridge.language('pass')
      await step(page).filter({ hasText: 'Writing with Gemma 4 26B A4B' }).waitFor()
      // The message is there at once, with … where the model's part goes.
      const want = message(firstOrigin, 'Mia', writing)
      await page.waitForFunction((want) => document.querySelector('.first-message textarea')?.value === want, want)
      if (!(await box(page).evaluate((t) => t.readOnly))) return 'the box can be typed in while the model writes'
      // Earlier drafts say how long one takes, so the time left is known.
      await page.waitForFunction(() => /^\d+ s in, about \d+ s left$/.test(document.querySelector('.first-message .meta')?.textContent.trim() ?? ''))
      // One progress, the fill in Connect, and no second bar.
      if (await page.locator('.first-message .progress').count()) return 'a bar of its own shows'
      const fill = await act(page).locator('.fill i').evaluate((i) => i.style.transform)
      const at = /^translateX\(-([\d.]+)%\)$/.exec(fill)
      if (!at || !(Number(at[1]) > 0 && Number(at[1]) < 100)) return `Connect is filled ${JSON.stringify(fill)}`
      if ((await places(page)) !== where) return `while it writes the page moved:\n\t${await places(page)}\n\twas ${where}`
      await bridge.language('release')
      await page.waitForFunction((want) => {
        const t = document.querySelector('.first-message textarea')
        return t && !t.readOnly && t.value === want
      }, message(firstOrigin, 'Mia'))
      if ((await kept(1003)) !== message(firstOrigin, 'Mia')) return 'the app did not keep the message'
      await drawn(page)
      if ((await places(page)) !== where) return `as the draft ended the page moved:\n\t${await places(page)}\n\twas ${where}`
      return ''
    },
  },
  {
    // Tim, 4 December 2026: Connect started the draft, so while it is
    // written a click on it stops the draft, and they stay connected.
    // Once it is written, a click takes the Connect back.
    name: 'Connect pressed while the message is written stops the draft, and they stay connected',
    async run(page) {
      await bridge.language('hold')
      try {
        await fresh(1009)
        await open(page, 1009)
        await step(page).waitFor()
        const title = await act(page).getAttribute('title')
        if (!/stop/i.test(title ?? '')) return `while it writes Connect says ${JSON.stringify(title)}`
        await act(page).click()
        await told(page, 1009, 'cancelled')
        await page.locator('.person button.connect[aria-busy="false"]').waitFor()
        if (!(await api('GET', '/api/people/1009')).connected) return 'stopping the draft took the Connect back'
        if (await step(page).count()) return 'the message still says it is written'
        return ''
      } finally {
        await bridge.language('release')
      }
    },
  },
  {
    // Review of #167, round 3: a pasted page drafts for someone not
    // connected too, and Connect then still connects them, rather than
    // stop that draft.
    name: 'Connect on someone not connected whose pasted page drafts connects them',
    async run(page) {
      await bridge.language('hold')
      try {
        // Emil, not connected, with no message and no draft so far.
        await page.goto(`${url}/app/people/1006`)
        await box(page).waitFor()
        await page.evaluate(() => window.__listening)
        if ((await page.locator('.person button.connect').getAttribute('aria-pressed')) === 'true') return 'Emil is connected already'
        await page.evaluate(() => {
          document.activeElement?.blur()
          const data = new DataTransfer()
          data.setData('text/plain', 'Emil Beispiel\n· 1st\nInhaber\nAbout\nIch unterrichte Kampfsport.')
          document.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true }))
        })
        await step(page).waitFor()
        if (await act(page).count()) return 'Connect carries the beam of a draft for someone not connected'
        await page.locator('.person button.connect').click()
        await page.locator('.person button.connect[aria-pressed="true"]').waitFor()
        if (!(await api('GET', '/api/people/1006')).connected) return 'Connect did not connect them'
        if (['cancelled', 'failed'].includes((await job(1006))?.state)) return `Connect stopped the draft, ${(await job(1006))?.state}`
        return ''
      } finally {
        await bridge.language('release')
      }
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
      await fresh(1003)
      await open(page, 1003)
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
        await fresh(1000)
        await open(page, 1000)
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
    // A message the app could not save says so over the box. Typing
    // takes the words away, since they cover the first line of the
    // message (the review of #124). The app refuses the save the way it
    // does when it cannot write its file.
    name: 'A message the app refused to save says so over it, and typing takes it away',
    async run(page) {
      await open(page, 1001)
      await drafted(page, message(firstOrigin, 'Tom'))
      await page.route('**/api/people/1001', (route) => route.request().method() === 'PATCH'
        ? route.fulfill({ status: 500, json: { error: 'The file could not be written.' } })
        : route.fallback())
      await box(page).fill('Hallo Tom')
      await box(page).blur()
      const line = page.locator('.first-message .box .problem')
      await line.waitFor()
      const said = (await line.innerText()).trim()
      if (said !== 'The file could not be written. Report') return `the line says ${JSON.stringify(said)}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      await box(page).press('End')
      await page.keyboard.type('!')
      await line.waitFor({ state: 'detached' })
      return ''
    },
  },
  {
    // Tim needs no Draft again: a message he empties stays empty, also
    // when he opens them again, since opening drafts nothing. Connect
    // taken back and pressed again drafts it anew, from the template as
    // it is then.
    name: 'A message emptied stays empty when the person opens again, and Connect again drafts it anew',
    async run(page) {
      const first = message(firstOrigin, 'Nora')
      const second = message(secondOrigin, 'Nora')
      await open(page, 1005)
      await drafted(page, first)
      if (await act(page).count()) return `once drafted the row holds ${await act(page).innerText()}`
      await origin(secondOrigin)
      try {
        await box(page).fill('')
        await box(page).blur()
        await page.locator('.first-message .state').filter({ hasText: 'Saved' }).waitFor()
        await page.reload()
        await box(page).waitFor()
        await drawn(page)
        if ((await box(page).inputValue()) !== '' || (await job(1005))?.state !== 'done') return `opened again, the emptied message was drafted again: ${(await job(1005))?.state}`
        await open(page, 1005)
        await drafted(page, second)
        if ((await kept(1005)) !== second) return 'the app did not keep the new message'
      } finally {
        await origin(firstOrigin)
      }
      return ''
    },
  },
  {
    // Review of #167, round 2: leaving a person stopped the draft Connect
    // started, so Connect and then the next person left no message. The
    // draft goes on, and its message is there when Tim comes back.
    name: 'Leaving a person lets the draft Connect started finish',
    async run(page) {
      await bridge.language('hold')
      await fresh(1001)
      await open(page, 1001)
      await step(page).waitFor()
      await page.locator('.detail-top button[aria-label="Close"]').click()
      await page.locator('.first-message').waitFor({ state: 'detached' })
      await bridge.language('release')
      // The app tells how it ended, whoever looks.
      await page.waitForFunction(() => {
        const j = window.__said.draft
        return j && j.person_id === 1001 && ['done', 'failed', 'cancelled'].includes(j.state)
      })
      const state = await page.evaluate(() => window.__said.draft.state)
      if (state !== 'done') return `the draft of the one left is ${state}`
      if (!(await kept(1001))) return 'the one left has no message'
      return ''
    },
  },
  {
    name: 'The drafts read after Connect arriving after the event that the draft failed leave it failed',
    async run(page) {
      // The app tells that it failed before its answer to reading the
      // drafts reaches the window, as an answer did on Tim’s Mac on 20
      // November 2026. The model fails to load, and the walk holds the
      // app's answers until the page took the event.
      await bridge.language('unload')
      await bridge.language('fails', 'The language model stopped answering')
      await page.route(/\/api\/drafts$/, async (route) => {
        const answer = await route.fetch()
        await told(page, 1008, 'failed')
        await route.fulfill({ response: answer })
      })
      await open(page, 1008)
      await page.locator('.first-message .failed').filter({ hasText: 'The language model stopped answering' }).waitFor()
      await drawn(page)
      if (!(await overBox(page))) return 'the failure does not lie over the message box'
      if (await act(page).count()) return 'Connect still carries the beam after it failed'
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
      await fresh(1007)
      await connect(1007)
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
      await box(page).waitFor()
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
    name: 'Without a language model connecting drafts nothing, and says so with the way to the model in Settings',
    async run(page) {
      // The model picked is one not downloaded yet.
      await use(qwen)
      try {
        await fresh(1000)
        await open(page, 1000)
        const why = page.locator('.first-message .why')
        await why.waitFor()
        if (!(await overBox(page))) return 'why no draft is written does not lie over the message box'
        const was = await job(1000)
        if (was && !['done', 'failed', 'cancelled'].includes(was.state)) return 'the app started a draft with no model'
        const said = (await why.innerText()).trim()
        if (said !== 'Drafts need Qwen3 14B. Download it in Settings. Open Settings') return `the box says ${JSON.stringify(said)}`
        if (await act(page).count()) return 'a button stands in the row with no draft to stop'
        // And Settings in the sidebar says why it is the way, the way
        // Updates wears its own dot.
        const settings = page.locator('a.nav[href="/app/settings"]')
        if (!(await settings.locator('.dot.warn').count())) return 'Settings in the sidebar wears no dot without a model'
        const title = await settings.getAttribute('title')
        if (title !== 'Settings. Drafts need Qwen3 14B. Download it in Settings') return `Settings in the sidebar says ${JSON.stringify(title)}`
        await why.getByRole('link', { name: 'Open Settings' }).click()
        await page.locator('#language').waitFor()
        await page.waitForFunction(() => {
          const r = document.querySelector('#language').getBoundingClientRect()
          return r.top >= 0 && r.bottom <= innerHeight
        })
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
      await fresh(1005)
      await connect(1005)
      // Emil has the message his pasted page drafted, walk above.
      await fresh(1006)
      await open(page, 1006)
      await step(page).filter({ hasText: 'Waiting for the draft before it' }).waitFor()
      await use(qwen)
      try {
        await bridge.language('release')
        const alert = page.locator('.first-message .failed')
        await alert.waitFor()
        await drawn(page)
        if (await act(page).count()) return `after it failed the row holds ${await act(page).innerText()}`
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
      await fresh(1004)
      const text = message(firstOrigin, 'Jan', writing)
      try {
        await open(page, 1004)
        await page.waitForFunction((text) => {
          const t = document.querySelector('.first-message textarea')
          return t && !t.readOnly && t.value === text
        }, text)
      } finally {
        await bridge.language('fit')
      }
      const line = page.locator('.first-message .failed')
      await line.filter({ hasText: 'it left out portrait' }).waitFor()
      if ((await line.locator('xpath=ancestor::p[1]').getAttribute('role')) !== 'alert') return 'the line is not read out'
      if (!(await overBox(page))) return 'the line does not lie over the message box'
      if (await box(page).evaluate((t) => t.readOnly)) return 'the message cannot be changed'
      // The next draft that fits says nothing of it: the message emptied
      // and the person opened again.
      await box(page).fill('')
      await box(page).blur()
      await page.locator('.first-message .state').filter({ hasText: 'Saved' }).waitFor()
      await open(page, 1004)
      await drafted(page, message(firstOrigin, 'Jan'))
      if (await line.count()) return `after the next draft it still says ${await line.innerText()}`
      return ''
    },
  },
  {
    name: 'At 390 px the message fits with nothing to scroll sideways',
    viewport: { width: 390, height: 844 },
    async run(page) {
      // While it is written, the times stand whole on the message's line,
      // and only the step may be cut.
      await bridge.language('hold')
      try {
        await open(page, 1010)
        await page.locator('.first-message .meta').waitFor()
        await drawn(page)
        const cut = await page.evaluate(() => {
          const line = document.querySelector('.first-message .draft-progress').getBoundingClientRect()
          const meta = document.querySelector('.first-message .meta').getBoundingClientRect()
          return meta.left >= line.left && meta.right <= line.right ? '' : `the times run from ${meta.left} to ${meta.right} on a line from ${line.left} to ${line.right}`
        })
        if (cut) return cut
      } finally {
        await bridge.language('release')
      }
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
