// Walks through the person view against the real Go side, in Chromium.
// `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge, ask, call, callPath, argsOf, isAnswer, isCall, failCall } from '../lib/bridge.mjs'
import { drawn, quiet } from '../lib/settled.mjs'

const review = (page, id) => page.evaluate((id) => window.__call('Person', id).then((p) => p.profiles[0].review), id)

// Undo or Redo from the Edit menu, which the app hands the page as the
// event undo, see menu.go.
const menu = (page, how) => bridge.menu(page, how)
const person = (page, id) => page.evaluate((id) => window.__call('Person', id), id)
// The message connecting with a person drafted, in once the draft is over.
const drafted = (page) => page.waitForFunction(() => {
  const t = document.querySelector('.first-message textarea')
  return t && !t.readOnly && t.value.startsWith('Hallo') && !document.querySelector('.person button.connect[aria-busy="true"]')
})
const keepDraft = (page, id, draft) =>
  page.evaluate(([id, draft]) => window.__call('PatchPerson', id, { draft }), [id, draft])
// A first message as long as the ones the app drafts, invented.
const message = 'Hallo Mara,\n\nschön mit dir vernetzt zu sein. Du bist mir aufgefallen, weil du ein Keramikstudio neben dem Studium aufgebaut hast.\n\nDaher würde ich dich gern in meinen Podcast einladen, um deine Geschichte als Gründerin zu erzählen. Die erste Frage ist immer: was ist deine erste Erinnerung?\n\nWenn du Lust hast, lass uns die Tage einen kurzen Video Call machen.\n\nLiebe Grüße, Tim'


// Whether a scroller scrolls only when what is in it and one inset under
// it do not fit, issue #77. The window is made just 10 px taller than
// that, where it must not scroll, then 60 px shorter, where it must, and
// scrolled to the end the last content stands one inset above the bottom.
// Only the height changes, so nothing wraps anew.
async function scrollsOnlyWhenNeeded(page, where, scroller, content) {
  const measure = () => page.evaluate(([scroller, content]) => {
    const s = document.querySelector(scroller)
    const c = [...document.querySelectorAll(content)].at(-1)
    const inset = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--pad'))
    const end = c.getBoundingClientRect().bottom - s.getBoundingClientRect().top + s.scrollTop
    return { need: end + inset, room: s.clientHeight, over: s.scrollHeight - s.clientHeight, inset, height: innerHeight, width: innerWidth }
  }, [scroller, content])
  const m = await measure()
  await page.setViewportSize({ width: m.width, height: Math.round(m.height + m.need + 10 - m.room) })
  const fits = await measure()
  if (fits.over > 0) return `${where} fits with ${Math.round(fits.room - fits.need)} px to spare and still scrolls by ${fits.over} px`
  await page.setViewportSize({ width: m.width, height: Math.round(m.height + m.need - 60 - m.room) })
  const short = await measure()
  if (short.over <= 0) return `${where} does not fit and cannot be scrolled`
  await page.evaluate((scroller) => { const s = document.querySelector(scroller); s.scrollTop = s.scrollHeight }, scroller)
  const end = await page.evaluate(([scroller, content]) => {
    const s = document.querySelector(scroller)
    return s.getBoundingClientRect().top + s.clientHeight - [...document.querySelectorAll(content)].at(-1).getBoundingClientRect().bottom
  }, [scroller, content])
  if (Math.abs(end - short.inset) > 1) return `${where} scrolled to the end leaves ${Math.round(end)} px under the last section, not ${short.inset}`
  return ''
}

const walks = [
  {
    // Tim, 21 November 2026: no empty avatar, the name on the row of the
    // cross, and then one row of what he does. Draft went on 4 December
    // 2026: connecting with the person drafts the message.
    name: 'A person starts with the name beside the cross, then Connect, LinkedIn and Snooze in one row',
    async run(page) {
      await page.goto(`${url}/app/people/1003`)
      const name = page.locator('.detail-top .person-name')
      await page.locator('.person .actions a.btn').waitFor()
      const want = (await person(page, 1003)).name
      if (!(await name.count())) return 'no name stands beside the cross'
      if ((await name.innerText()).trim() !== want) return `the name beside the cross reads ${await name.innerText()}`
      const [n, x] = await Promise.all([name.boundingBox(), page.locator('.detail-top button[aria-label="Close"]').boundingBox()])
      if (Math.abs(n.y + n.height / 2 - (x.y + x.height / 2)) > 3) return 'the name and the cross are not on one row'
      if (await page.locator('.person .avatar').count()) return 'the avatar is still there'
      const row = await page.locator('.person .actions > *').evaluateAll((all) => all.map((e) => [e.getAttribute('aria-label') ?? e.textContent.trim(), Math.round(e.getBoundingClientRect().top)]))
      const order = row.map(([what]) => what).join(', ')
      if (order !== 'Connect, LinkedIn, Snooze, Not this person') return `the row reads ${order}`
      if (new Set(row.map(([, top]) => top)).size !== 1) return 'the buttons are not in one row'
      return ''
    },
  },
  {
    // People of about 50 stood at 31 to 38, by the last jobs they list
    // (#208).
    name: 'An age that only later jobs show says at least, in the list and in the fit, and any other says about',
    async run(page) {
      await page.goto(`${url}/app/people/1001`)
      await page.locator('.person .actions a.btn').waitFor()
      const line = (id) => page.locator(`#person-row-${id} .sub`)
      const facts = async (id) => (await person(page, id)).linkedin
      await page.locator('main .filters button', { hasText: 'Connected' }).click()
      await line(1001).waitFor()
      const older = await facts(1001)
      if (!(await line(1001).innerText()).endsWith(` · at least ${older.age}`)) return `the row reads ${await line(1001).innerText()}`
      if (!/may well be older/.test(await line(1001).getAttribute('title'))) return `its title reads ${await line(1001).getAttribute('title')}`
      const why = (await person(page, 1001)).fit_parts.find((p) => p.key === 'younger')
      if (!why.why.endsWith(`so at least ${older.age}`) || why.points > 0) return `Younger says ${why.points}, ${why.why}`
      await page.locator('main .filters button', { hasText: 'New' }).click()
      await line(1003).waitFor()
      if (!(await line(1003).innerText()).endsWith(` · about ${(await facts(1003)).age}`)) return `another row reads ${await line(1003).innerText()}`
      return ''
    },
  },
  {
    // Tim never wants to scroll inside the first message, 21 November
    // 2026. The box grows with what is typed and fits again when the
    // window narrows and the lines wrap anew.
    name: 'The first message is as tall as its text, when typed in and at any width',
    async run(page) {
      await page.goto(`${url}/app/people/1003`)
      await page.locator('.person .actions a.btn').waitFor()
      await keepDraft(page, 1003, message)
      await page.reload()
      const box = page.locator('.first-message textarea')
      await box.waitFor()
      const fits = () => box.evaluate((t) => ({ over: t.scrollHeight - t.clientHeight, resize: getComputedStyle(t).resize, h: t.clientHeight }))
      let m = await fits()
      if (m.over > 0) return `the message is ${m.over} px taller than its box`
      if (m.resize !== 'none') return `the box can still be pulled longer, resize is ${m.resize}`
      const before = m.h
      await box.click()
      await page.keyboard.press('Control+End')
      await page.keyboard.type('\n\nPS: Eine Zeile mehr.\nUnd noch eine.')
      m = await fits()
      if (m.over > 0) return `after typing, the message is ${m.over} px taller than its box`
      if (m.h <= before) return 'the box did not grow with what was typed'
      await page.setViewportSize({ width: 1100, height: 860 })
      await page.waitForFunction(() => { const t = document.querySelector('.first-message textarea'); return t && t.scrollHeight <= t.clientHeight })
      return ''
    },
  },
  {
    // Tim, 22 November 2026: an emptied message took its box with it, and
    // only Draft brought it back, with a new message he did not want. The
    // box stays, for a person with no message too, so he can write one
    // himself.
    name: 'The first message box stays when it is emptied, and what is written in it is kept',
    async run(page) {
      // The walk before wrote a message of its own.
      await call('PatchPerson', 1003, { draft: '' })
      await page.goto(`${url}/app/people/1003`)
      await page.locator('.person .actions a.btn').waitFor()
      // Opening them drafts nothing, only Connect does.
      const none = await page.evaluate(() => window.__call('DraftJobs').then((all) => !all.some((j) => j.person_id === 1003)))
      if (!none) return 'opening them started a draft'
      // Connecting drafts the message with the language model, see
      // bridge_language_test.go.
      await page.locator('.person button.connect').click()
      const box = page.locator('.first-message textarea')
      await drafted(page)
      await page.locator('.first-message .state').filter({ hasText: 'Drafted' }).waitFor()
      await box.fill('')
      if (!(await box.count())) return 'the box went away once it was emptied'
      await box.blur()
      await page.waitForFunction(() => document.querySelector('.first-message .state')?.textContent === 'Saved')
      if ((await person(page, 1003)).draft !== '') return 'the emptied message was not kept'
      await box.click()
      await page.keyboard.type('H')
      const said = await page.locator('.first-message .state').innerText()
      if (said.startsWith('Drafted')) return `over a message Tim writes himself it says ${said}`
      await page.keyboard.type('allo Mara, ich schreibe selbst.')
      await box.blur()
      await page.waitForFunction(() => document.querySelector('.first-message .state')?.textContent === 'Saved')
      if ((await person(page, 1003)).draft !== 'Hallo Mara, ich schreibe selbst.') return 'what was written in the empty box was not kept'
      await keepDraft(page, 1003, '')
      await page.evaluate(() => window.__call('PatchPerson', 1003, { connected: false }))
      await page.goto(`${url}/app/people/1002`)
      await page.locator('.person .actions a.btn').waitFor()
      await keepDraft(page, 1002, '')
      await page.reload()
      await page.locator('.person .actions a.btn').waitFor()
      if (!(await page.locator('.first-message textarea').count())) return 'a person with no message has no box to write one in'
      return ''
    },
  },
  {
    // Tim, 23 November 2026, #83: the message he sent, copied from
    // LinkedIn's message field in Chrome, came into Notes with three
    // empty lines where it had one. That field writes a line as a
    // paragraph and an empty line as an empty paragraph, and Chrome's
    // plain text ends each paragraph with an empty line. The copy here is
    // Chromium's own, from a field built the same way.
    name: 'A message copied from a web page pastes into Notes and the first message with its empty lines as they were',
    async run(page) {
      const sent = 'Hallo Mara,\n\nschön mit dir vernetzt zu sein.\nDu bist mir aufgefallen.\n\nLiebe Grüße, Tim'
      const site = await page.context().newPage()
      await site.setContent(`<meta charset="utf-8"><style>p { margin: 0 }</style><div contenteditable="true" role="textbox">${sent.split('\n').map((l) => `<p>${l || '<br>'}</p>`).join('')}</div>`)
      await site.locator('[contenteditable]').click()
      await site.keyboard.press('Control+A')
      await site.keyboard.press('Control+C')
      await site.close()
      await page.goto(`${url}/app/people/1003`)
      await page.locator('.person .actions a.btn').waitFor()
      await keepDraft(page, 1003, '')
      await page.reload()
      const notes = page.locator('#notes-1003')
      await notes.click()
      await page.keyboard.press('Control+V')
      let got = await notes.inputValue()
      if (got !== sent) return `Notes took ${JSON.stringify(got)}, want ${JSON.stringify(sent)}`
      await notes.blur()
      await page.locator('.note-state').filter({ hasText: 'Saved' }).waitFor()
      if ((await person(page, 1003)).notes !== sent) return `Notes kept ${JSON.stringify((await person(page, 1003)).notes)}`
      // A paste is undone as one, as every paste on a Mac is.
      await notes.click()
      await page.keyboard.press('Control+End')
      await page.keyboard.press('Control+V')
      await page.keyboard.press('Control+Z')
      got = await notes.inputValue()
      if (got !== sent) return `Cmd+Z after a paste left ${JSON.stringify(got)}`
      const box = page.locator('.first-message textarea')
      await box.click()
      await page.keyboard.press('Control+V')
      got = await box.inputValue()
      if (got !== sent) return `the first message took ${JSON.stringify(got)}, want ${JSON.stringify(sent)}`
      await box.blur()
      await page.waitForFunction(() => document.querySelector('.first-message .state')?.textContent === 'Saved')
      if ((await person(page, 1003)).draft !== sent) return 'the pasted first message was not kept as it was'
      await keepDraft(page, 1003, '')
      await page.evaluate(() => window.__call('PatchPerson', 1003, { notes: '' }))
      return ''
    },
  },
  {
    // Text with no page around it, copied from a field or another app,
    // goes in as it was copied, empty lines and all.
    name: 'Text copied from a text field pastes into Notes as it was',
    async run(page) {
      const copied = 'Erste Zeile\n\n\nnach drei Umbrüchen\n  eingerückt'
      const site = await page.context().newPage()
      await site.setContent('<textarea></textarea>')
      await site.locator('textarea').fill(copied)
      await site.locator('textarea').press('Control+A')
      await site.locator('textarea').press('Control+C')
      await site.close()
      await page.goto(`${url}/app/people/1003`)
      await page.evaluate(() => window.__call('PatchPerson', 1003, { notes: '' }))
      await page.reload()
      const notes = page.locator('#notes-1003')
      await notes.click()
      await page.keyboard.press('Control+V')
      const got = await notes.inputValue()
      if (got !== copied) return `Notes took ${JSON.stringify(got)}, want ${JSON.stringify(copied)}`
      return ''
    },
  },
  {
    // Every other page pastes as before, as Chrome's plain text has it:
    // paragraphs with a gap under or over them, a page built like a
    // document editor's, a heading, a list, a table, a line break inside
    // a paragraph, and text kept as it is written. Only a page that
    // writes empty lines as empty paragraphs is read anew (review of #84).
    name: 'A paste from any other page goes into Notes as a plain text field takes it',
    async run(page) {
      const pages = {
        'paragraphs with a gap under them': '<p>Erster Absatz.</p><p>Zweiter Absatz.</p>',
        'paragraphs with a gap over them': '<style>p { margin: 0 } p + p { margin-top: 1em }</style><p>Erster Absatz.</p><p>Zweiter Absatz.</p>',
        'a document editor': '<b style="font-weight: normal"><p dir="ltr" style="margin: 0 0 12pt"><span>A</span></p><p dir="ltr" style="margin: 0"><span>B</span></p><p dir="ltr" style="margin: 0"><span>C</span></p></b>',
        'a heading': '<h2>Überschrift</h2><p>Text darunter.</p>',
        'a list and a table': '<ul><li>eins</li><li>zwei</li></ul><table><tr><td>a</td><td>b</td></tr></table>',
        'a line break inside a paragraph': '<p>Zeile eins<br>Zeile zwei</p><p>Danach.</p>',
        'text kept as written': '<pre>  eingerückt\n\n\n  drei Umbrüche</pre>',
      }
      const site = await page.context().newPage()
      await page.goto(`${url}/app/people/1003`)
      const notes = page.locator('#notes-1003')
      for (const [what, html] of Object.entries(pages)) {
        await site.setContent(`<meta charset="utf-8">${html}`)
        await site.keyboard.press('Control+A')
        await site.keyboard.press('Control+C')
        await site.setContent('<textarea></textarea>')
        await site.locator('textarea').click()
        await site.keyboard.press('Control+V')
        const want = await site.locator('textarea').inputValue()
        await notes.fill('')
        await notes.click()
        await page.keyboard.press('Control+V')
        const got = await notes.inputValue()
        if (got !== want) return `from ${what} Notes took ${JSON.stringify(got)}, a plain field ${JSON.stringify(want)}`
      }
      await site.close()
      await notes.fill('')
      await notes.blur()
      return ''
    },
  },
  {
    // The review of 22 November 2026: a person opened before answered
    // late and put their name over the one opened after. Holding an arrow
    // key through the list does that.
    name: 'A person answering late never puts their name over the one open now',
    async run(page) {
      let release
      const held = new Promise((r) => (release = r))
      await page.route(`**${callPath('Person')}`, async (route) => {
        if (argsOf(route.request())[0] === 1004) await held
        return route.continue()
      })
      await page.goto(`${url}/app/people`)
      await page.locator('#person-row-1004').waitFor()
      const want = (await person(page, 1000)).name
      await page.locator('#person-row-1004').click()
      await page.locator('#person-row-1000').click()
      const name = page.locator('.detail-top .person-name')
      await page.waitForFunction((n) => document.querySelector('.detail-top .person-name')?.textContent === n, want)
      const late = page.waitForResponse((r) => isAnswer(r, 'Person') && argsOf(r.request())[0] === 1004)
      release()
      await late
      await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
      const shown = await name.innerText()
      if (shown !== want) return `person 1000 is open under the name ${shown}`
      return ''
    },
  },
  {
    // Tim saw the list reshuffle as a person came in: rows went from one
    // line to two, the toolbar broke into lines and the list jumped.
    name: 'Opening a person narrows the list and moves nothing in it',
    async run(page) {
      const look = () => page.evaluate(() => {
        const rows = [...document.querySelectorAll('.prow')]
        return JSON.stringify({
          rows: rows.map((r) => Math.round(r.getBoundingClientRect().top)),
          controls: [...document.querySelectorAll('.controls > *, .controls .toolbar > *')].map((c) => Math.round(c.getBoundingClientRect().top)),
        })
      })
      await page.goto(`${url}/app/people`)
      await page.locator('.prow').first().waitFor()
      const closed = await look()
      await page.locator('.prow').nth(2).click()
      await page.locator('.detail-pane').waitFor()
      await drawn(page)
      await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => {}))))
      const open = await look()
      if (open !== closed) return `the list changed: closed ${closed}, open ${open}`
      return ''
    },
  },
  {
    // Tim saw the pane slide in while the list jumped to its new width at
    // once. An animation goes the full way, so the list narrows over the
    // frames the pane slides in on, and widens again as it leaves, with
    // every row as tall as before on every frame.
    name: 'The list narrows and widens with the person, frame by frame',
    async run(page) {
      // Reads the list's width and the rows' heights on every frame,
      // starting before the click, until the given time has passed.
      const frames = (ms) => page.evaluate((ms) => new Promise((done) => {
        const out = []
        const end = performance.now() + ms
        const read = () => {
          const list = document.querySelector('.list-pane')
          out.push({
            w: Math.round(list.getBoundingClientRect().width),
            h: [...document.querySelectorAll('.prow')].map((r) => Math.round(r.getBoundingClientRect().height)).join(),
          })
          if (performance.now() < end) requestAnimationFrame(read)
          else done(out)
        }
        requestAnimationFrame(read)
      }), ms)
      const judge = (what, fs, narrower) => {
        const first = fs[0].w
        const last = fs[fs.length - 1].w
        if (narrower ? last >= first : last <= first) return `the list did not ${narrower ? 'narrow' : 'widen'}: ${first} to ${last}`
        const between = new Set(fs.map((f) => f.w).filter((w) => w !== first && w !== last))
        if (between.size < 3) return `the list ${what} in ${between.size} steps between ${first} and ${last}, it jumps`
        for (let i = 1; i < fs.length; i++) {
          if (narrower ? fs[i].w > fs[i - 1].w : fs[i].w < fs[i - 1].w) return `the list ${what} and then went back, ${fs.map((f) => f.w).join(' ')}`
        }
        const heights = new Set(fs.map((f) => f.h))
        if (heights.size !== 1) return `rows changed height while the list ${what}: ${[...heights].join(' | ')}`
        return ''
      }
      await page.goto(`${url}/app/people`)
      await page.locator('.prow').first().waitFor()
      const opening = frames(600)
      await page.locator('.prow').nth(2).click()
      const opened = judge('narrowed', await opening, true)
      if (opened) return opened
      const closing = frames(600)
      await page.keyboard.press('Escape')
      return judge('widened', await closing, false)
    },
  },
  {
    // Tim, 6 December 2026, in a recording: with a person open, the
    // window crossing 1000 px closed the person and opened them again,
    // the pane shrinking away as the sheet slid in, and back. Resizing
    // never opens, closes or animates the person. The same person moves
    // from beside the list to over it in one frame, and back, with the
    // caret where it was and scrolled as far as before.
    name: 'An open person stays open, the same and where it was scrolled, as the window crosses 1000 px',
    async run(page) {
      const wrong = []
      await page.setViewportSize({ width: 1100, height: 520 })
      await page.goto(`${url}/app/people/1003`)
      const was = await person(page, 1003)
      await page.locator('.detail-pane .person .actions a.btn').waitFor()
      await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => {}))))
      // The fit opened, so there is something to scroll. The caret in the
      // notes, after what is typed there, and the person scrolled down a
      // little.
      await page.getByRole('button', { name: /^Fit/ }).click()
      await page.locator('#notes-1003').click()
      await page.keyboard.type('Kept as the window narrows')
      await page.evaluate(() => {
        document.querySelector('article.person').__kept = true
        document.querySelector('#notes-1003').setSelectionRange(2, 2)
        document.querySelector('.person .rest').scrollTop = 60
      })
      await drawn(page)
      if ((await page.evaluate(() => document.querySelector('.person .rest').scrollTop)) < 30) wrong.push('at 1100 by 520 px the person scrolls too little to tell')
      // Where the person's name, its cross and its edge stand, down from
      // the top of People, and how tall: the same at every width, never
      // up over the title bar (Tim, 6 December 2026, in a recording).
      const placed = () => page.evaluate(() => {
        const top = document.querySelector('.people').getBoundingClientRect().top
        return ['.detail-pane', '.detail-top .person-name', '.detail-top button[aria-label="Close"]', '.detail-body']
          .map((q) => { const r = document.querySelector(q).getBoundingClientRect(); return `${Math.round(r.top - top)}+${Math.round(r.height)}` }).join(' ')
      })
      const place = await placed()
      for (const w of [900, 1100, 390, 1280]) {
        await page.setViewportSize({ width: w, height: 520 })
        await drawn(page)
        const now = await page.evaluate(() => {
          const pane = document.querySelector('.detail-pane')
          const moving = document.getAnimations()
            .filter((a) => a.effect?.getComputedTiming().endTime !== Infinity && a.effect?.target?.closest?.('.detail-pane, .scrim'))
            .map((a) => a.effect.target.className || a.effect.target.tagName)
          const on = document.activeElement
          return {
            path: location.pathname,
            panes: document.querySelectorAll('.detail-pane').length,
            over: !!pane?.matches('.over'),
            same: !!document.querySelector('article.person')?.__kept,
            moving,
            caret: on?.id === 'notes-1003' ? on.selectionStart : null,
            typed: document.querySelector('#notes-1003')?.value.endsWith('Kept as the window narrows'),
            top: document.querySelector('.person .rest')?.scrollTop ?? -1,
          }
        })
        const where = await placed()
        if (where !== place) wrong.push(`at ${w} px the person stands at ${where}, not ${place} as at 1100`)
        const at = `at ${w} px`
        if (now.path !== '/app/people/1003') wrong.push(`${at} the person closed`)
        if (now.panes !== 1) wrong.push(`${at} the person is drawn ${now.panes} times`)
        if (now.over !== (w < 1000)) wrong.push(`${at} the person is ${now.over ? 'over' : 'beside'} the list`)
        if (!now.same) wrong.push(`${at} the person was drawn anew`)
        if (now.moving.length) wrong.push(`${at} the person animates: ${now.moving.join(', ')}`)
        if (now.caret !== 2) wrong.push(`${at} the caret is ${now.caret === null ? 'no longer in the notes' : `at ${now.caret}`}`)
        if (!now.typed) wrong.push(`${at} what was typed in the notes is gone`)
        // The browser keeps what was at the top in view as lines wrap
        // anew, so how far down that is changes with the width. Back at
        // the top it would have been drawn anew.
        if (now.top < 30) wrong.push(`${at} the person is back at the top`)
      }
      // Leaving the field saves what was typed, which then goes again.
      const saving = page.waitForResponse((r) => isCall(r.request(), 'PatchPerson') && argsOf(r.request())[0] === 1003)
      await page.evaluate(() => document.activeElement?.blur())
      await saving
      await page.evaluate((notes) => window.__call('PatchPerson', 1003, { notes }), was.notes)
      return wrong.join('\n\t')
    },
  },
  {
    // Covering the whole list the person is a sheet that holds the
    // keyboard, as Sheet.svelte is, lib/sheet.ts: it has it from the
    // start, Tab stays in it, the page under it does not scroll, and
    // Escape gives the keyboard back to the person's row. The same once
    // the window narrowed under a person open beside the list, and a
    // person that was a sheet hands the keyboard to its row as the window
    // widens. Where the list shows, the keys are the list's. Reviews of
    // #168: the keyboard ended on nothing after a resize, and the arrow
    // keys did nothing beside a list that showed.
    name: 'Covering the list the person holds the keyboard and gives it back to its row, also after the window crossed 1000 px',
    async run(page) {
      const wrong = []
      const state = () => page.evaluate(() => {
        const on = document.activeElement
        return {
          path: location.pathname,
          on: on === document.body ? 'nothing' : on?.closest('.sheet') ? 'the sheet' : on?.id || on?.tagName.toLowerCase(),
          locked: document.documentElement.style.overflow === 'hidden',
        }
      })
      const open = async (w) => {
        await page.setViewportSize({ width: w, height: 800 })
        await page.goto(`${url}/app/people`)
        const row = page.locator('.prow').nth(1)
        await row.waitFor()
        const id = await row.getAttribute('id')
        await row.click()
        await page.locator('article.person .actions a.btn').waitFor()
        await drawn(page)
        return id
      }
      const want = async (at, on, locked) => {
        const s = await state()
        if (s.on !== on) wrong.push(`${at}: the keyboard is on ${s.on}, not ${on}`)
        if (s.locked !== locked) wrong.push(`${at}: the page under it ${s.locked ? 'cannot' : 'can'} scroll`)
        return s
      }
      // Opened over the list.
      let row = await open(390)
      await want('opened at 390 px', 'the sheet', true)
      for (let i = 0; i < 30; i++) {
        await page.keyboard.press(i % 7 === 6 ? 'Shift+Tab' : 'Tab')
        if ((await state()).on !== 'the sheet') {
          wrong.push(`at 390 px Tab ${i + 1} took the keyboard out of the sheet`)
          break
        }
      }
      await page.locator('.sheet').focus()
      await page.keyboard.press('Escape')
      await drawn(page)
      if ((await want('closed at 390 px', row, false)).path !== '/app/people') wrong.push('at 390 px Escape did not close the person')
      // Opened beside the list, then the window narrows.
      row = await open(1280)
      await want('opened at 1280 px', row, false)
      await page.setViewportSize({ width: 390, height: 800 })
      await drawn(page)
      await want('narrowed to 390 px', 'the sheet', true)
      await page.keyboard.press('Escape')
      await drawn(page)
      await want('narrowed and closed', row, false)
      // Where the list still shows beside the person over it, the keys
      // are the list's, as beside it.
      row = await open(800)
      await want('opened at 800 px', row, false)
      await page.keyboard.press('ArrowDown')
      await drawn(page)
      if ((await state()).path === `/app/people/${row.replace('person-row-', '')}`) wrong.push('at 800 px ArrowDown did not open the next person')
      // Covering the list, then the window widens.
      row = await open(390)
      await page.setViewportSize({ width: 1280, height: 800 })
      await drawn(page)
      await want('widened to 1280 px', row, false)
      await page.keyboard.press('ArrowDown')
      await drawn(page)
      if ((await state()).path === `/app/people/${row.replace('person-row-', '')}`) wrong.push('widened, ArrowDown did not open the next person')
      return wrong.join('\n\t')
    },
  },
  {
    // Below 1000 px the person stands over the list under the title bar,
    // and the sidebar's rail stays beside it at every width. The sidebar
    // opens over the person, and kept open it is a column, never under
    // the person. Review of #168.
    name: 'In a narrow window the rail stays beside a person over the list, and the sidebar opens over it',
    async run(page) {
      const wrong = []
      const at = (x, y) => page.evaluate(([x, y]) => {
        const el = document.elementFromPoint(x, y)
        return el?.closest('aside') ? 'the sidebar' : el?.closest('.detail-pane') ? 'the person' : el?.tagName.toLowerCase() ?? 'nothing'
      }, [x, y])
      const settled = () => page.evaluate(() => Promise.all(document.getAnimations().filter((a) => a.effect?.getComputedTiming().endTime !== Infinity).map((a) => a.finished.catch(() => {}))))
      for (const w of [700, 560, 390]) {
        await page.setViewportSize({ width: w, height: 800 })
        await page.goto(`${url}/app/people/1003`)
        await page.locator('.detail-pane .person .actions a.btn').waitFor()
        await settled()
        if ((await at(22, 400)) !== 'the sidebar') wrong.push(`at ${w} px the rail is under ${await at(22, 400)}`)
        await page.mouse.move(22, 400)
        await page.locator('aside.open').waitFor()
        await settled()
        if ((await at(200, 400)) !== 'the sidebar') wrong.push(`at ${w} px the sidebar opened under ${await at(200, 400)}`)
        await page.mouse.move(w - 10, 400)
        await page.locator('aside:not(.open)').waitFor()
      }
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 23 November 2026, issue #85: with the caret in the notes,
    // Escape did nothing beside the list, so he had to click to put the
    // person away, and in the narrow sheet it closed the person at once.
    // Escape now steps out one level at a time, the same in both: the
    // first leaves the field and saves it, the keyboard on the person's
    // row or the sheet, the next puts the person away. One Escape never
    // closes, since on a Mac Escape also ends Dictation.
    name: 'Escape in the notes or the first message saves and leaves the field, and the next Escape puts the person away, beside the list and in the sheet',
    async run(page) {
      const wrong = []
      await page.goto(`${url}/app/people`)
      const was = await person(page, 1003)
      for (const [w, h] of [[1280, 900], [390, 844]]) {
        await page.setViewportSize({ width: w, height: h })
        for (const [field, key] of [['#notes-1003', 'notes'], ['#message-text-1003', 'draft']]) {
          const where = `${field.slice(1).replace('-1003', '')} at ${w} px`
          await page.goto(`${url}/app/people/1003`)
          const box = page.locator(field)
          await box.waitFor()
          await box.click()
          await page.keyboard.press('ControlOrMeta+End')
          const typed = ' Escape keeps this'
          await page.keyboard.type(typed)
          const saving = page.waitForResponse((r) => isCall(r.request(), 'PatchPerson') && argsOf(r.request())[0] === 1003)
          await page.keyboard.press('Escape')
          await drawn(page)
          const after = await page.evaluate(() => {
            const on = document.activeElement
            return { path: location.pathname, on: on?.matches('[role="dialog"]') ? 'the sheet' : on?.id || on?.tagName.toLowerCase() }
          })
          const stuck = after.path !== '/app/people/1003' ? 'the first Escape put the person away'
            : after.on === field.slice(1) ? 'Escape left the caret in the field' : ''
          if (stuck) {
            wrong.push(`${where}: ${stuck}`)
            await page.evaluate(() => document.activeElement?.blur())
            await drawn(page)
            await page.evaluate(([key, value]) => window.__call('PatchPerson', 1003, { [key]: value }), [key, was[key]])
            continue
          }
          await saving
          if (!(await person(page, 1003))[key].endsWith(typed)) wrong.push(`${where}: the first Escape did not save what was typed`)
          const want = w < 1000 ? 'the sheet' : 'person-row-1003'
          if (after.on !== want) wrong.push(`${where}: after the first Escape the keyboard is on ${after.on}, not ${want}`)
          await page.keyboard.press('Escape')
          await page.waitForFunction(() => location.pathname === '/app/people')
          await page.evaluate(([key, value]) => window.__call('PatchPerson', 1003, { [key]: value }), [key, was[key]])
        }
      }
      // Beside the list the keyboard is on the person's row, so the arrow
      // keys go on to the next person straight away.
      await page.setViewportSize({ width: 1280, height: 900 })
      await page.goto(`${url}/app/people/1003`)
      await page.locator('#notes-1003').click()
      await page.keyboard.press('Escape')
      await page.keyboard.press('ArrowDown')
      await drawn(page)
      const next = await page.evaluate(() => ({ path: location.pathname, on: document.activeElement?.id }))
      if (next.path === '/app/people/1003') wrong.push('ArrowDown after Escape did not open the next person')
      else if (next.on !== `person-row-${next.path.split('/').pop()}`) wrong.push(`ArrowDown after Escape opened ${next.path} with the keyboard on ${next.on || 'nothing'}`)
      // An Escape while text is being composed, as when Dictation ends on
      // a Mac, is the input method's. It never closes the sheet, which
      // would lose what was said. Review of #123.
      await page.setViewportSize({ width: 390, height: 844 })
      await page.goto(`${url}/app/people/1003`)
      const notes = page.locator('#notes-1003')
      await notes.click()
      await notes.dispatchEvent('keydown', { key: 'Escape', isComposing: true, bubbles: true, cancelable: true })
      await drawn(page)
      if (await page.evaluate(() => location.pathname) !== '/app/people/1003') wrong.push('at 390 px an Escape while composing closed the sheet')
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 4 December 2026: Saved came in a line of another height and
    // moved the page as it came and went. The line over a field is one
    // height, empty or not.
    name: 'Saved over the notes and the first message moves nothing',
    async run(page) {
      await page.goto(`${url}/app/people/1008`)
      await page.locator('#notes-1008').waitFor()
      await page.waitForFunction(() => !document.querySelector('.detail-pane')?.getAnimations().length)
      const tops = () => page.evaluate(() => ['#notes-1008', '#message-text-1008', '.first-message > div:first-of-type', '.section:has(#notes-1008) > div:first-of-type']
        .map((q) => {
          // Where it sits on the page, not on screen: a click in a field
          // low in the window scrolls it into view, which is no move.
          const el = document.querySelector(q)
          const r = el.getBoundingClientRect()
          let y = r.y
          for (let a = el.parentElement; a; a = a.parentElement) y += a.scrollTop
          return `${Math.round(y)} ${Math.round(r.height)}`
        }).join(' | '))
      const before = await tops()
      const was = await person(page, 1008)
      const wrong = []
      for (const [field, state] of [['#notes-1008', '.section:has(#notes-1008) .note-state'], ['#message-text-1008', '.first-message .state']]) {
        await page.locator(field).click()
        await page.keyboard.press('ControlOrMeta+End')
        await page.keyboard.type(' x')
        await page.locator(field).blur()
        await page.locator(state).filter({ hasText: /^Saved$/ }).waitFor()
        if ((await tops()) !== before) wrong.push(`with Saved over ${field} the page moved:\n\t${await tops()}\n\twas ${before}`)
      }
      await page.evaluate(([notes, draft]) => window.__call('PatchPerson', 1008, { notes, draft }), [was.notes, was.draft])
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 4 December 2026: the notes take Dictate, as Report a Problem
    // does. What is said goes where the caret is, Enter or Escape keeps
    // it and saves it, and Cmd+Z takes it back as one step. Escape in
    // the narrow sheet keeps the words and leaves the sheet open.
    name: 'Dictate in the notes writes what was said, keeps and saves it, and Cmd+Z takes it back as one',
    async run(page) {
      await bridge.speech()
      const wrong = []
      const said = 'The run stopped at the third search.'
      for (const [w, h, key] of [[1280, 900, 'Enter'], [390, 844, 'Escape']]) {
        await page.setViewportSize({ width: w, height: h })
        await page.goto(`${url}/app/people/1006`)
        await page.evaluate(() => window.__listening)
        const notes = page.locator('#notes-1006')
        const was = (await person(page, 1006)).notes
        // The microphone shows only with the pointer on the notes, the
        // keyboard on it, or while it dictates (Tim, 6 December 2026, #185).
        const shown = () => page.locator('.person .mic').evaluate((m) => getComputedStyle(m).opacity === '1' && getComputedStyle(m).pointerEvents !== 'none')
        const away = () => page.locator('label[for="notes-1006"]').hover()
        await away()
        if (await shown()) wrong.push(`at ${w} px the microphone shows with the pointer away from the notes`)
        await notes.focus()
        await page.keyboard.press('Tab')
        if (!(await page.evaluate(() => document.activeElement?.matches('.person .mic button.dictate'))) || !(await shown())) wrong.push(`at ${w} px Tab from the notes does not show the microphone`)
        await notes.click()
        // A hidden microphone cannot be pressed, so the walk stops here.
        if (!(await shown())) return [...wrong, `at ${w} px the microphone does not show with the pointer on the notes`].join('\n\t')
        await page.keyboard.press('ControlOrMeta+End')
        await page.keyboard.type(' Met at the fair.')
        const typed = await notes.inputValue()
        const mic = page.locator('.person .mic button.dictate')
        // The microphone sits inside the field, and the words keep clear of it.
        const [f, m] = await Promise.all([notes.boundingBox(), mic.boundingBox()])
        if (m.x < f.x || m.x + m.width > f.x + f.width || m.y < f.y || m.y + m.height > f.y + f.height) wrong.push(`at ${w} px the microphone is not inside the notes`)
        const pad = await notes.evaluate((t) => parseFloat(getComputedStyle(t).paddingRight))
        if (f.x + f.width - pad > m.x) wrong.push(`at ${w} px the words run under the microphone`)
        const listening = page.waitForResponse((r) => r.url().endsWith(callPath('Listen')))
        await mic.click()
        if ((await mic.getAttribute('aria-label')) !== 'Stop') wrong.push(`at ${w} px Dictate says ${await mic.getAttribute('aria-label')} while it listens`)
        await listening
        await away()
        if (!(await shown())) wrong.push(`at ${w} px the microphone hides while it listens`)
        const saved = page.waitForResponse((r) => isCall(r.request(), 'PatchPerson') && argsOf(r.request())[0] === 1006)
        await page.keyboard.press(key)
        await page.waitForFunction(() => document.querySelector('.person .mic button.dictate')?.getAttribute('aria-label') === 'Dictate')
        if (await shown()) wrong.push(`at ${w} px the microphone stays with the pointer away once the dictation ended`)
        const text = await notes.inputValue()
        if (text !== `${typed} ${said}`) wrong.push(`at ${w} px after ${key} the notes read ${JSON.stringify(text)}`)
        await saved
        if ((await person(page, 1006)).notes !== `${typed} ${said}`) wrong.push(`at ${w} px what was said was not saved`)
        if (await page.evaluate(() => location.pathname) !== '/app/people/1006') wrong.push(`at ${w} px ${key} put the person away`)
        if (!(await page.evaluate(() => document.activeElement?.id === 'notes-1006'))) wrong.push(`at ${w} px the caret left the notes`)
        await bridge.menu(page, 'undo')
        await page.waitForFunction((typed) => document.querySelector('#notes-1006')?.value === typed, typed).catch(() => wrong.push(`at ${w} px Cmd+Z did not take back what was said as one`))
        const wide = await page.evaluate(() => document.scrollingElement.scrollWidth - innerWidth)
        if (wide > 0) wrong.push(`at ${w} px the page is ${wide} px wider than the window`)
        await page.evaluate(() => document.activeElement?.blur())
        await page.evaluate((notes) => window.__call('PatchPerson', 1006, { notes }), was)
      }
      return wrong.join('\n\t')
    },
  },
  {
    // A search can find someone else's LinkedIn profile. Not this person
    // rejects it, and Undo in the Edit menu brings it back as it was. A
    // person who is not in the list shown, like this one, connected and so
    // not under New, stays open after it, and the button stays, pressed,
    // and the same button again takes it back. Tim found it gone once
    // pressed, testing #67 on 22 November 2026, and could not get anyone
    // out of Rejected. Whom the list shows, the next person follows, see
    // reject.mjs. LinkedIn stays too, and still opens the profile, so Tim
    // can look at it again (Tim, 4 December 2026).
    name: 'Not this person rejects the LinkedIn profile, stays, keeps LinkedIn, and takes it back',
    async run(page) {
      await page.goto(`${url}/app/people/1001`)
      const linkedin = page.locator('.actions a.btn')
      const notThem = page.getByRole('button', { name: 'Not this person' })
      const pressed = (yes) => page.locator(`button[aria-label="Not this person"][aria-pressed="${yes}"]`).waitFor()
      await linkedin.waitFor()
      const link = await linkedin.getAttribute('href')
      const before = await review(page, 1001)
      if ((await notThem.getAttribute('aria-pressed')) !== 'false') return 'Not this person is pressed before it was pressed'
      await notThem.click()
      await pressed(true)
      if ((await review(page, 1001)) !== 'rejected') return 'the profile was not rejected'
      if (!(await notThem.isVisible())) return 'Not this person is gone once the profile is rejected'
      if (await page.locator('.toast').getByRole('button', { name: 'Undo' }).count()) return 'a toast offers Undo, which the Edit menu has now'
      // Rejected, LinkedIn still opens the profile. Nothing is chosen in
      // Settings yet, so the app asks for a choice rather than refusing.
      await drawn(page)
      if (!(await linkedin.isVisible())) return 'LinkedIn is gone once the profile is rejected'
      if ((await linkedin.getAttribute('href')) !== link) return `rejected, LinkedIn leads to ${await linkedin.getAttribute('href')}, not ${link}`
      await linkedin.click()
      const line = page.locator('.top .problem')
      await line.waitFor()
      if ((await line.getByRole('link', { name: 'Settings' }).count()) !== 1) return `rejected, LinkedIn says ${await line.innerText()}`
      await menu(page, 'undo')
      await pressed(false)
      const after = await review(page, 1001)
      if (after !== before) return `Undo left the profile ${after}, it was ${before}`
      // The same button takes it back too.
      await notThem.click()
      await pressed(true)
      await notThem.click()
      await pressed(false)
      if ((await review(page, 1001)) === 'rejected') return 'pressed again, the profile is still rejected'
      if (!(await linkedin.isVisible())) return 'pressed again, LinkedIn is gone'
      return ''
    },
  },
  {
    // Not this person says at once that it is under way, with the beam,
    // and the button is pressed only once the app answered, never a
    // reject the window made up (#108). The app's answer waits here until
    // the walk lets it go.
    name: 'Not this person says it is under way until the app answers',
    async run(page) {
      let answer
      const answered = new Promise((done) => (answer = done))
      await page.route(`**${callPath('PatchProfile')}`, async (route) => {
        await answered
        return route.fallback()
      })
      await page.goto(`${url}/app/people/1001`)
      const notThem = page.getByRole('button', { name: 'Not this person' })
      await notThem.waitFor()
      const seen = await notThem.evaluate((b) => new Promise((done) => {
        b.click()
        requestAnimationFrame(() => done({ pressed: b.getAttribute('aria-pressed'), busy: b.getAttribute('aria-busy'), beam: !!b.querySelector(':scope > .beam'), title: b.title }))
      }))
      const wrong = []
      if (seen.pressed !== 'false' || seen.busy !== 'true' || !seen.beam || !seen.title.startsWith('Rejecting')) wrong.push(`the frame of the click shows ${JSON.stringify(seen)}`)
      answer()
      await page.locator('button[aria-label="Not this person"][aria-pressed="true"]').waitFor()
      await page.unroute(`**${callPath('PatchProfile')}`)
      // Left as the walks after it expect, not rejected.
      await notThem.click()
      await page.locator('button[aria-label="Not this person"][aria-pressed="false"]').waitFor()
      return wrong.join(', ')
    },
  },
  {
    // Without a choice of where LinkedIn opens, the app says so with a
    // field, and the line leads to Settings. The button is itself again
    // as soon as the answer is in.
    name: 'LinkedIn with nothing chosen leads to Settings',
    async run(page) {
      await page.goto(`${url}/app/people/1002`)
      const linkedin = page.locator('.actions a.btn')
      await linkedin.click()
      const line = page.locator('.top .problem')
      await line.waitFor()
      if ((await line.getByRole('link', { name: 'Settings' }).count()) !== 1) return `the line says ${await line.innerText()}`
      const text = (await linkedin.innerText()).trim()
      if (text !== 'LinkedIn') return `the button says ${text} once the answer is in`
      // What goes wrong next says its own words, not LinkedIn's (the
      // review of #124).
      await page.route(`**${callPath('PatchPerson')}`, (route) => argsOf(route.request())[0] === 1002
        ? failCall(route, 'The file could not be written.')
        : route.fallback())
      await page.locator('.actions button.connect').click()
      await line.filter({ hasText: 'The file could not be written.' }).waitFor()
      if (await line.getByRole('link', { name: 'Settings' }).count()) return 'Connect refused still says to choose where LinkedIn opens'
      return ''
    },
  },
  {
    // Notes the app could not save say so over the notes, and typing
    // takes it away, since it covers their first line (the review of
    // #124).
    name: 'Notes the app could not save say so over them, and typing takes it away',
    async run(page) {
      await page.route(`**${callPath('PatchPerson')}`, (route) => argsOf(route.request())[0] === 1004
        ? failCall(route, 'The file could not be written.')
        : route.fallback())
      await page.goto(`${url}/app/people/1004`)
      const notes = page.locator('#notes-1004')
      await notes.fill('Met at a meetup')
      await notes.blur()
      const line = page.locator('.person .box .problem')
      await line.waitFor()
      if ((await line.innerText()).trim() !== 'The file could not be written. Report') return `the line says ${await line.innerText()}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      const [b, l] = await Promise.all([notes.boundingBox(), line.boundingBox()])
      if (l.y < b.y || l.y + l.height > b.y + b.height) return 'the line is not over the notes'
      await notes.press('End')
      await page.keyboard.type('.')
      await line.waitFor({ state: 'detached' })
      await page.unroute(`**${callPath('PatchPerson')}`)
      await notes.fill('')
      await notes.blur()
      return ''
    },
  },
  {
    // What went wrong says so where the click was, under the row of
    // buttons, never in a toast over the window (Tim, testing #60 on 22
    // November 2026, #72). The app could not save it, which Tim cannot
    // put right, so it offers Report. The next click takes it away.
    name: 'Connect the app refuses says so under the row of buttons, with Report and no toast',
    async run(page) {
      await page.route(`**${callPath('PatchPerson')}`, (route) => argsOf(route.request())[0] === 1003
        ? failCall(route, 'The file could not be written.')
        : route.fallback())
      await page.goto(`${url}/app/people/1003`)
      const connect = page.locator('.actions button.connect')
      await connect.click()
      const line = page.locator('.top .problem')
      await line.waitFor()
      const said = (await line.innerText()).trim()
      if (said !== 'The file could not be written. Report') return `the line says ${JSON.stringify(said)}`
      if (await page.locator('.toast').count()) return 'a toast shows too'
      if ((await connect.innerText()).trim() !== 'Connect') return 'Connect did not go back'
      const about = page.waitForRequest((r) => r.url().endsWith(callPath('ReportAbout')))
      await line.getByRole('button', { name: 'Report' }).click()
      const [text] = argsOf(await about)
      if (text !== 'The file could not be written.') return `Report sent ${JSON.stringify(text)}`
      await page.unroute(`**${callPath('PatchPerson')}`)
      await connect.click()
      await page.locator('.actions button.connect[aria-pressed="true"]').waitFor()
      if (await line.count()) return 'the line stays after Connect worked'
      await connect.click()
      return ''
    },
  },
  {
    // A click says at once that it is under way, and what the person is
    // stays as the app last said until its answer replaces it, never a
    // connected the window made up (#108). The app's answer waits here
    // until the walk lets it go.
    name: 'Connect says Connecting until the app answers, then shows what the app says',
    async run(page) {
      let answer
      const answered = new Promise((done) => (answer = done))
      await page.route(`**${callPath('PatchPerson')}`, async (route) => {
        if (argsOf(route.request())[0] !== 1003) return route.fallback()
        await answered
        return route.fallback()
      })
      await page.goto(`${url}/app/people/1003`)
      const connect = page.locator('.actions button.connect')
      await connect.waitFor()
      const seen = await connect.evaluate((b) => new Promise((done) => {
        b.click()
        requestAnimationFrame(() => done({ says: b.innerText.trim(), pressed: b.getAttribute('aria-pressed'), busy: b.getAttribute('aria-busy') }))
      }))
      const wrong = []
      if (seen.says !== 'Connecting' || seen.pressed !== 'false' || seen.busy !== 'true') wrong.push(`the frame of the click shows ${JSON.stringify(seen)}`)
      answer()
      await page.locator('.actions button.connect[aria-pressed="true"]').waitFor()
      await page.unroute(`**${callPath('PatchPerson')}`)
      if (!(await person(page, 1003)).connected) wrong.push('the app did not take it')
      // Left as the walks after it expect, not connected.
      await page.evaluate(() => window.__call('PatchPerson', 1003, { connected: false }))
      return wrong.join(', ')
    },
  },
  {
    // Someone connected is only under Connected, so a search for their
    // name under New finds nobody there. The search shows Connected, the
    // first filter with someone, with the search kept (Tim, 4 December
    // 2026, where the empty list said where they are and led there).
    name: 'Searching New for someone connected shows them under Connected',
    async run(page) {
      await page.goto(`${url}/app/people`)
      await page.locator('main .filters button', { hasText: 'Connected' }).click()
      // The list under Connected, not the one under New still shown
      // until it is in.
      const name = await page.locator('.prow', { has: page.locator('.connected') }).first().locator('b').innerText()
      await page.locator('main .filters button', { hasText: 'New' }).click()
      await page.getByRole('searchbox', { name: 'Search people' }).or(page.getByLabel('Search people')).first().fill(name)
      await page.locator('main .filters button[aria-pressed="true"]', { hasText: 'Connected' }).waitFor()
      await page.locator('.prow', { hasText: name }).waitFor()
      const pressed = await page.locator('main .filters button[aria-pressed="true"]').innerText()
      if (!pressed.startsWith('Connected')) return `the filter shown is ${pressed}`
      return ''
    },
  },
  {
    // Tim, 21 November 2026: people he connected with stayed in All and
    // Under 30, now New, so he scrolled past them to find someone open. Connected,
    // a person leaves New for Connected, the counts follow, the person
    // stays open, and Down goes to whom took their place.
    name: 'Connecting a person moves them from New to Connected, and taking it back brings them back',
    async run(page) {
      const count = (label) => page.locator('main .filters button', { hasText: label }).locator('.n').innerText().then(Number)
      const rows = () => page.locator('.prow').evaluateAll((rs) => rs.map((r) => r.id))
      await page.goto(`${url}/app/people`)
      await page.locator('.prow').first().waitFor()
      await page.locator('main .filters button', { hasText: 'Connected' }).locator('.n').waitFor()
      const before = await rows()
      if (await page.locator('.prow', { hasText: 'Connected' }).count()) return 'someone connected is listed under New'
      const all = await count('New')
      const connected = await count('Connected')
      // Connecting drafts their message, which reads their profile from
      // Exa and so may change their fit. Exa waits, and Connect pressed
      // again stops the draft before it read anything.
      await bridge.holdExa()
      // The second row whose first message no walk before drafted, as
      // they did Mia's, so Connect drafts it now.
      const row = page.locator('.prow:not(#person-row-1003)').nth(1)
      const id = await row.getAttribute('id')
      const next = before[before.indexOf(id) + 1]
      await row.click()
      await page.locator('.detail-pane button.connect[aria-pressed="false"]').click()
      await page.locator('.detail-pane button.connect[aria-pressed="true"]').waitFor()
      await page.locator(`#${id}`).waitFor({ state: 'detached' })
      const wrong = []
      if ((await count('New')) !== all - 1) wrong.push(`New counts ${await count('New')}, want ${all - 1}`)
      if ((await count('Connected')) !== connected + 1) wrong.push(`Connected counts ${await count('Connected')}, want ${connected + 1}`)
      if (!(await page.locator('.detail-pane').isVisible())) wrong.push('the person closed')
      await page.keyboard.press('ArrowDown')
      await page.waitForURL(`**/app/people/${next.replace('person-row-', '')}`)
      await page.goBack()
      await page.locator('main .filters button', { hasText: 'Connected' }).click()
      await page.locator(`#${id}`).waitFor()
      await page.locator(`#${id}`).click()
      // The first click stops the draft Connect started, and the next
      // takes the Connect back.
      await page.locator('.detail-pane button.connect[aria-busy="true"]').click()
      await page.locator('.detail-pane button.connect[aria-busy="false"]:not([disabled])').waitFor()
      await page.locator('.detail-pane button.connect[aria-pressed="true"]').click()
      await page.locator(`#${id}`).waitFor({ state: 'detached' })
      await page.locator('main .filters button', { hasText: 'New' }).click()
      await page.locator(`#${id}`).waitFor()
      // The emptied search is asked a moment after the last key, so the
      // list of the search can show first. The whole list is back once
      // it has as many rows as before.
      await page.locator('.prow').nth(before.length - 1).waitFor()
      if (JSON.stringify(await rows()) !== JSON.stringify(before)) wrong.push(`taken back, the list is ${await rows()}, was ${before}`)
      if ((await count('New')) !== all) wrong.push(`taken back, New counts ${await count('New')}, want ${all}`)
      await bridge.releaseExa()
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 22 November 2026, #71: every change undone and redone from the
    // Edit menu, the way FrameFairy does. Taking it back opens whom it
    // changed, and a field being typed in keeps its own undo.
    name: 'Undo and Redo in the Edit menu take back Connect and open the person, and a field being typed in undoes its own text',
    async run(page) {
      const connected = () => person(page, 1002).then((p) => p.connected)
      await page.goto(`${url}/app/people/1002`)
      const connect = page.locator('.detail-pane button.connect')
      await connect.waitFor()
      const was = await connected()
      await connect.click()
      await page.waitForFunction(async (was) => (await window.__call('Person', 1002)).connected !== was, was)
      await page.goto(`${url}/app/searches`)
      await page.locator('main').waitFor()
      await menu(page, 'undo')
      await page.waitForURL('**/app/people/1002')
      await page.locator(`.detail-pane button.connect[aria-pressed="${was}"]`).waitFor()
      if ((await connected()) !== was) return 'Undo did not take Connect back'
      await menu(page, 'redo')
      await page.locator(`.detail-pane button.connect[aria-pressed="${!was}"]`).waitFor()
      if ((await connected()) === was) return 'Redo did not connect again'
      // Only the window Tim is in takes it: Report a Problem gets the
      // same event, and Cmd+Z there takes nothing back here.
      await page.evaluate(() => { window.hadFocus = document.hasFocus; document.hasFocus = () => false })
      await quiet(page)
      await menu(page, 'undo')
      if ((await quiet(page)).includes(callPath('Undo'))) return 'Undo in a window without the focus asked the app'
      if ((await connected()) === was) return 'Undo in a window without the focus took Connect back'
      await page.evaluate(() => { document.hasFocus = window.hadFocus })
      // Typing in the notes, Undo is the field's.
      const notes = page.locator('.detail-pane textarea.notes')
      await notes.click()
      await page.keyboard.type('abc')
      await menu(page, 'undo')
      await page.waitForFunction(() => document.activeElement?.value !== undefined && !document.activeElement.value.endsWith('abc'))
      if ((await connected()) === was) return 'Undo while typing took Connect back'
      return ''
    },
  },
  {
    // Tim, testing #87 on 25 November 2026: he typed notes, clicked out
    // and took them back with Cmd+Z, then clicked into the notes and
    // pressed Cmd+Y, which did nothing, and Cmd+Z and Cmd+Y in the field
    // put his words in two and three times. The field's undo knew
    // nothing of the notes the app put back.
    name: 'Cmd+Z and Cmd+Y in the notes after an undo from the menu never double the words, and with nothing of its own the field passes them on',
    async run(page) {
      const notesOf = () => person(page, 1003).then((p) => p.notes)
      await page.goto(`${url}/app/people/1003`)
      const notes = page.locator('.detail-pane textarea.notes')
      await notes.waitFor()
      const was = await notesOf()
      // The browser's own undo is never asked: in WebKit it knows nothing
      // of what the app puts in, and doubles the words.
      await page.evaluate(() => {
        const exec = document.execCommand.bind(document)
        window.asked = []
        document.execCommand = (c, ...rest) => {
          if (c === 'undo' || c === 'redo') window.asked.push(c)
          return exec(c, ...rest)
        }
      })
      await notes.click()
      await page.keyboard.press('End')
      await page.keyboard.type(' woeifh weknd')
      const typed = await notes.inputValue()
      // Out of the field, onto the page, as a click beside it does.
      await page.evaluate(() => document.activeElement.blur())
      await page.waitForFunction(async (typed) => (await window.__call('Person', 1003)).notes === typed, typed)
        .catch(() => { throw new Error('the notes were not saved on leaving the field') })
      await menu(page, 'undo')
      await page.waitForFunction((was) => document.querySelector('.detail-pane textarea.notes').value === was, was)
        .catch(async () => { throw new Error(`Undo from the menu did not take the notes back`) })
      await notes.click()
      await quiet(page)
      await menu(page, 'redo')
      await quiet(page)
      if ((await notes.inputValue()) !== typed) return `Cmd+Y in the notes left them ${JSON.stringify(await notes.inputValue())}, want the words back`
      for (const how of ['undo', 'redo', 'undo', 'undo', 'redo', 'undo', 'redo', 'redo']) {
        await menu(page, how)
        await quiet(page)
        const v = await notes.inputValue()
        if (v.split('woeifh').length > 2) return `after ${how} the notes read ${JSON.stringify(v)}`
      }
      if ((await notesOf()).split('woeifh').length > 2) return 'the doubled words were saved'
      const asked = await page.evaluate(() => window.asked)
      if (asked.length) return `the browser's own undo was asked: ${asked.join(', ')}`
      // Words typed and not saved yet stay, whatever the app's redo holds.
      await notes.click()
      await page.keyboard.press('End')
      await page.keyboard.type(' saved')
      await page.evaluate(() => document.activeElement.blur())
      await page.waitForFunction(async () => (await window.__call('Person', 1003)).notes.endsWith(' saved'))
      await menu(page, 'undo')
      await page.waitForFunction(() => !document.querySelector('.detail-pane textarea.notes').value.endsWith(' saved'))
      await notes.click()
      await page.keyboard.press('End')
      await page.keyboard.type(' unsaved')
      const unsaved = await notes.inputValue()
      await quiet(page)
      await menu(page, 'redo')
      if ((await quiet(page)).includes(callPath('Redo'))) return 'Cmd+Y with words not saved yet in the notes went to the app'
      if ((await notes.inputValue()) !== unsaved) return `Cmd+Y wrote over words not saved yet: ${JSON.stringify(await notes.inputValue())}`
      return ''
    },
  },
  {
    // One order across the field's steps and the app's: Cmd+Z in the
    // notes takes the typing back, then Connect, and Cmd+Y brings Connect
    // back first, then the typing (review of #87, 25 November 2026).
    name: 'Cmd+Z twice in the notes takes back the typing and then Connect, and Cmd+Y twice brings both back in order',
    async run(page) {
      const connected = () => person(page, 1006).then((p) => p.connected)
      await page.goto(`${url}/app/people/1006`)
      const connect = page.locator('.detail-pane button.connect')
      await connect.waitFor()
      const was = await connected()
      await connect.click()
      await page.waitForFunction(async (was) => (await window.__call('Person', 1006)).connected !== was, was)
      const notes = page.locator('.detail-pane textarea.notes')
      await notes.click()
      const before = await notes.inputValue()
      await page.keyboard.press('End')
      await page.keyboard.type(' met at the fair')
      const typed = await notes.inputValue()
      const pressed = (state) => page.locator(`.detail-pane button.connect[aria-pressed="${state}"]`).waitFor()
      await menu(page, 'undo')
      if ((await notes.inputValue()) !== before) return `the first Cmd+Z left the notes ${JSON.stringify(await notes.inputValue())}`
      await menu(page, 'undo')
      await pressed(was).catch(() => { throw new Error('the second Cmd+Z did not take Connect back') })
      await menu(page, 'redo')
      await pressed(!was).catch(() => { throw new Error('the first Cmd+Y did not bring Connect back') })
      if ((await notes.inputValue()) !== before) return `the first Cmd+Y changed the notes to ${JSON.stringify(await notes.inputValue())}`
      await menu(page, 'redo')
      if ((await notes.inputValue()) !== typed) return `the second Cmd+Y left the notes ${JSON.stringify(await notes.inputValue())}, want the typing back`
      if ((await connected()) === was) return 'Connect did not stay'
      return ''
    },
  },
  {
    // Tim, 21 November 2026: he picks the best fit from the top, and every
    // point of the fit has a reason he can read, docs/fit-score.md. Since
    // 6 December 2026 the best fit comes first within each day of New.
    name: 'New puts the best fit first in each day, and a person says what their fit adds up to',
    async run(page) {
      await page.goto(`${url}/app/people`)
      const set = (v) => ask('PatchSetting', 'home_city', v)
      if (!(await set('Cologne')).ok) return 'Where you are did not take Cologne'
      try {
        await page.reload()
        await page.locator('.prow').first().waitFor()
        const days = await page.$$eval('ul.rows', (uls) => uls.map((ul) => [...ul.querySelectorAll('.prow .fit')].map((e) => Number(e.textContent.replace(/\D/g, '')))))
        const fits = days.flat()
        if (fits.length < 3) return `only ${fits.length} rows show a fit`
        if (days.some((d) => d.some((f, i) => i && f > d[i - 1]))) return `the fits are not best first in each day: ${JSON.stringify(days)}`
        await page.locator('.prow').first().click()
        await page.locator('.fit .part').first().waitFor()
        const parts = await page.$$eval('.fit li .pts', (els) => els.map((e) => Number(e.textContent.replace(/\D/g, ''))))
        const head = Number((await page.locator('h3:has-text("Fit") .num').innerText()).trim())
        if (parts.length !== 4) return `${parts.length} parts, want 4`
        if (parts.reduce((a, b) => a + b, 0) !== head || head !== fits[0]) return `the parts ${parts.join(' + ')} are not the fit ${head}, the row says ${fits[0]}`
        const near = await page.locator('.fit .part').nth(2).innerText()
        if (!/where you are|km/.test(near)) return `Near you says ${near}`
        return ''
      } finally {
        await set('')
      }
    },
  },
  {
    // Tim, 22 November 2026: people who founded something but work as an
    // employee elsewhere stood high. Who they are takes points away for
    // that, shown with a minus, and the parts still add up to the fit.
    name: 'Fit is one list: someone employed elsewhere loses points under Who they are, with a minus and its name in red',
    async run(page) {
      await page.goto(`${url}/app/people/1009`)
      await page.locator('.fit .part').first().waitFor()
      // Folded, each part is one line, its points, its name and its why.
      const folded = await page.locator('.fit .part').first().innerText()
      if (!/^−\d+/.test(folded.trim()) || !folded.includes('Employed elsewhere')) return `folded, Who they are says ${folded}`
      if (await page.locator('.fit li li').count()) return 'the reasons show before the fit is opened'
      await page.getByRole('button', { name: /^Fit/ }).click()
      const who = await page.locator('.fit .part').first().innerText()
      if (!/^−\d+/.test(who.trim()) || !who.includes('Employed elsewhere')) return `Who they are says ${who}`
      // Tim, 22 November 2026: one list, not Fit and Why saying the same
      // twice. Every signal sits under the part it counts in.
      // What counts against says so, now that no cross does.
      const signals = await page.locator('.fit .part').first().locator('.why .text').allInnerTexts()
      if (JSON.stringify(signals.sort()) !== JSON.stringify(['Employed elsewhere, against', 'Runs their own business'])) return `Who they are lists ${signals.join(' | ')}`
      if (await page.locator('h3', { hasText: /^Why$/ }).count()) return 'Why is still a list of its own'
      if (await page.locator('.fit .part').nth(1).locator('li').count() !== 1) return 'Active lately shows more than its why'
      const parts = await page.$$eval('.fit li .pts', (els) => els.map((e) => Number(e.textContent.replace('−', '-').replace('+', ''))))
      const head = Number((await page.locator('h3:has-text("Fit") .num').innerText()).trim())
      if (parts.reduce((a, b) => a + b, 0) !== head) return `the parts ${parts.join(' ')} are not the fit ${head}`
      return ''
    },
  },
  {
    // Tim, 21 November 2026, issue #66: people whose profile he rejected
    // stayed among those he still has to go through. Rejected, a person
    // leaves New for Rejected, the counts follow and the next person
    // opens, #155. A search by name under New leads there, and the same
    // button, where they stay open, brings them back where they stood.
    name: 'Not this person moves a person from New to Rejected, and pressed again brings them back',
    async run(page) {
      const count = (label) => page.locator('main .filters button', { hasText: label }).locator('.n').innerText().then(Number)
      const rows = () => page.locator('.prow').evaluateAll((rs) => rs.map((r) => r.id))
      await page.goto(`${url}/app/people`)
      await page.locator('.prow').first().waitFor()
      const before = await rows()
      const all = await count('New')
      const rejected = await count('Rejected')
      const row = page.locator('.prow').nth(1)
      const id = await row.getAttribute('id')
      const name = await row.locator('b').innerText()
      await row.click()
      await page.locator('.detail-pane').getByRole('button', { name: 'Not this person' }).click()
      await page.locator(`#${id}`).waitFor({ state: 'detached' })
      const wrong = []
      if ((await count('New')) !== all - 1) wrong.push(`New counts ${await count('New')}, want ${all - 1}`)
      if ((await count('Rejected')) !== rejected + 1) wrong.push(`Rejected counts ${await count('Rejected')}, want ${rejected + 1}`)
      const next = before[2].replace('person-row-', '')
      await page.waitForURL(`**/app/people/${next}`)
      await page.keyboard.press('Escape')
      // The search shows Rejected, the first filter with them.
      await page.getByLabel('Search people').first().fill(name)
      await page.locator('main .filters button[aria-pressed="true"]', { hasText: 'Rejected' }).waitFor()
      await page.locator(`#${id}`).click()
      await page.locator('.detail-pane').getByRole('button', { name: 'Not this person' }).click()
      await page.locator(`#${id}`).waitFor({ state: 'detached' })
      await page.keyboard.press('Escape')
      await page.getByLabel('Search people').first().fill('')
      await page.locator('main .filters button', { hasText: 'New' }).click()
      await page.locator(`#${id}`).waitFor()
      // The emptied search is asked a moment after the last key, so the
      // list of the search can show first. The whole list is back once
      // it has as many rows as before.
      await page.locator('.prow').nth(before.length - 1).waitFor()
      if (JSON.stringify(await rows()) !== JSON.stringify(before)) wrong.push(`undone, the list is ${await rows()}, was ${before}`)
      if ((await count('Rejected')) !== rejected) wrong.push(`undone, Rejected counts ${await count('Rejected')}, want ${rejected}`)
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 22 November 2026, issue #77: everything on the person fitted,
    // and the page still scrolled. Under the last section stood more room
    // than the window had left.
    name: 'A person who fits does not scroll, beside the list and in the narrow sheet, nor do the People list and Searches',
    async run(page) {
      const wrong = []
      await page.goto(`${url}/app/people/1003`)
      await page.locator('.detail-body .person .actions a.btn').waitFor()
      wrong.push(await scrollsOnlyWhenNeeded(page, 'the person beside the list', '.detail-body .rest', '.detail-body .rest > *'))
      await page.setViewportSize({ width: 390, height: 844 })
      await page.goto(`${url}/app/people/1003`)
      await page.locator('.sheet .person .actions a.btn').waitFor()
      wrong.push(await scrollsOnlyWhenNeeded(page, 'the person in the sheet', '.sheet .rest', '.sheet .rest > *'))
      await page.setViewportSize({ width: 1280, height: 900 })
      await page.goto(`${url}/app/people`)
      await page.locator('.list-pane .prow').first().waitFor()
      wrong.push(await scrollsOnlyWhenNeeded(page, 'the People list', '.list-pane', '.list-pane .rows'))
      await page.setViewportSize({ width: 1280, height: 900 })
      await page.goto(`${url}/app/searches`)
      await page.locator('main button.toggle').first().waitFor()
      wrong.push(await scrollsOnlyWhenNeeded(page, 'Searches', 'main', 'main .page-body > *'))
      return wrong.filter(Boolean).join('\n\t')
    },
  },
  {
    // Tim, 22 November 2026, issue #77, in a recording: with 75 people
    // the whole People page scrolled away and left an empty window. What
    // is placed absolutely in a row, like its words for a screen reader,
    // belonged to the window's main area, not to the list that scrolls,
    // and stretched that area to the list's whole length.
    name: 'With a long list, only the list and the person scroll, never the page round them',
    async run(page) {
      await page.route(`**${callPath('People')}`, async (route) => {
        const r = await route.fetch()
        const body = await r.json()
        if (!body.people.length) return route.fulfill({ response: r, json: body })
        const people = Array.from({ length: 75 }, (_, i) => ({ ...body.people[i % body.people.length], id: 5000 + i }))
        return route.fulfill({ response: r, json: { ...body, people } })
      })
      const wrong = []
      for (const [w, h] of [[1280, 900], [390, 844]]) {
        await page.setViewportSize({ width: w, height: h })
        for (const path of ['/app/people', '/app/people/1003']) {
          await page.goto(`${url}${path}`)
          await page.locator('#person-row-5074').waitFor({ state: 'attached' })
          if (path.endsWith('1003')) await page.locator('.person .actions a.btn').first().waitFor()
          const over = await page.evaluate(() => {
            const out = []
            for (const el of [document.scrollingElement, document.querySelector('main')]) {
              if (el.scrollHeight > el.clientHeight) out.push(`${el.tagName.toLowerCase()} scrolls by ${el.scrollHeight - el.clientHeight} px`)
            }
            return out
          })
          if (over.length) wrong.push(`${path} at ${w} px: ${over.join(', ')}`)
        }
        const list = await page.evaluate(() => { const l = document.querySelector('.list-pane'); return l.scrollHeight > l.clientHeight })
        if (!list) wrong.push(`at ${w} px the list of 75 people cannot be scrolled`)
      }
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 22 December 2026: "I'm always going up and down for the notes
    // and then for the buttons". Both stand still at the top, whatever is
    // in them and however far the rest is scrolled, at the size the app
    // opens in, in the lowest window and at 390 px, and there is always
    // room left to read the rest.
    name: 'The buttons and the notes stay in sight while the first message and the fit scroll',
    async run(page) {
      const wrong = []
      const was = await call('Person', 1005)
      const sizes = [[1100, 820], [1100, 560], [390, 844], [390, 560]]
      try {
        for (const [what, notes] of [['short notes', 'Met at the market.'], ['long notes', 'Another line of what to ask.\n'.repeat(40)]]) {
          await call('PatchPerson', 1005, { notes, draft: message })
          for (const [width, height] of sizes) {
            const at = `at ${width} by ${height} px with ${what}`
            await page.setViewportSize({ width, height })
            await page.goto(`${url}/app/people/1005`)
            await page.locator('.person .actions a.btn').waitFor()
            await page.getByRole('button', { name: /^Fit/ }).click()
            await drawn(page)
            const read = () => page.evaluate(() => {
              const box = (q) => { const r = document.querySelector(q).getBoundingClientRect(); return { top: r.top, bottom: r.bottom } }
              const rest = document.querySelector('.person .rest')
              return { actions: box('.person .actions'), notes: box('#notes-1005'), rest: box('.person .rest'), fit: box('.person .fit'), top: rest.scrollTop, height: innerHeight }
            })
            const before = await read()
            await page.evaluate(() => { const r = document.querySelector('.person .rest'); r.scrollTop = r.scrollHeight })
            await drawn(page)
            const after = await read()
            if (after.top === 0) wrong.push(`${at} nothing scrolls, so nothing is shown`)
            for (const q of ['actions', 'notes']) {
              if (after[q].top !== before[q].top || after[q].bottom !== before[q].bottom) wrong.push(`${at} the ${q} moved by ${after[q].top - before[q].top} px`)
              if (after[q].top < 0 || after[q].bottom > after.rest.top) wrong.push(`${at} the ${q} end at ${after[q].bottom}, under what scrolls from ${after.rest.top}`)
            }
            if (after.rest.bottom > after.height || after.rest.bottom - after.rest.top < 150) wrong.push(`${at} what scrolls has ${Math.round(after.rest.bottom - after.rest.top)} px, too little to read in`)
            if (after.fit.bottom > after.rest.bottom) wrong.push(`${at} the end of the fit cannot be reached`)
          }
        }
      } finally {
        await call('PatchPerson', 1005, { notes: was.notes, draft: was.draft })
      }
      return wrong.join('\n\t')
    },
  },
  {
    // The other half of it: at the size the app opens in, someone new and
    // someone connected, their message whole, are seen without scrolling.
    name: 'In the window the app opens with, a person fits whole, new or with a first message',
    async run(page) {
      const wrong = []
      await page.setViewportSize({ width: 1100, height: 820 })
      const was = await call('Person', 1005)
      try {
        for (const [what, draft] of [['someone new', ''], ['someone with a first message', message]]) {
          await call('PatchPerson', 1005, { draft })
          await page.goto(`${url}/app/people/1005`)
          await page.locator('.person .actions a.btn').waitFor()
          await drawn(page)
          const over = await page.evaluate(() => { const r = document.querySelector('.person .rest'); return r.scrollHeight - r.clientHeight })
          if (over > 0) wrong.push(`${what} scrolls by ${over} px`)
        }
      } finally {
        await call('PatchPerson', 1005, { draft: was.draft })
      }
      return wrong.join('\n\t')
    },
  },
  {
    // The notes had a fixed height and a handle to pull. They are as tall
    // as what is typed, two lines at least, so they take no more room than
    // they need.
    name: 'The notes grow with what is typed and shrink again',
    async run(page) {
      const was = await call('Person', 1005)
      await page.goto(`${url}/app/people/1005`)
      const notes = page.locator('#notes-1005')
      await notes.waitFor()
      const read = () => notes.evaluate((e) => ({ h: e.offsetHeight, over: e.scrollHeight - e.clientHeight }))
      const wrong = []
      try {
        await notes.fill('')
        const empty = await read()
        await notes.fill('one\ntwo')
        const two = await read()
        await notes.fill('one\ntwo\nthree\nfour\nfive')
        const five = await read()
        await notes.fill('one')
        const one = await read()
        if (two.h !== empty.h) wrong.push(`two lines take ${two.h} px and none ${empty.h}`)
        if (five.h - two.h < 60) wrong.push(`five lines take ${five.h} px, two ${two.h}`)
        if (five.over > 0) wrong.push(`five lines scroll by ${five.over} px`)
        if (one.h !== empty.h) wrong.push(`back at one line they are ${one.h} px tall, not ${empty.h}`)
        await notes.blur()
        await page.locator('.note-state').filter({ hasText: /^Saved$/ }).waitFor()
      } finally {
        await call('PatchPerson', 1005, { notes: was.notes })
      }
      return wrong.join('\n\t')
    },
  },
  {
    // The first message of someone new is one line, so the fit stands high
    // on the page. A save of it that failed lies over the box and moves
    // nothing under it, nor does the next key (review of #230).
    name: 'An empty first message is one line, and a save that failed moves nothing under it',
    async run(page) {
      const wrong = []
      const was = await call('Person', 1005)
      try {
        await call('PatchPerson', 1005, { draft: '' })
        await page.goto(`${url}/app/people/1005`)
        const box = page.locator('.first-message textarea')
        await box.waitFor()
        const read = () => page.evaluate(() => ({ box: document.querySelector('.first-message textarea').offsetHeight, fit: document.querySelector('ul.fit').getBoundingClientRect().top }))
        const before = await read()
        if (before.box > 45) wrong.push(`the empty box is ${before.box} px tall, more than a line`)
        await page.route(`**${callPath('PatchPerson')}`, (r) => failCall(r, 'The file could not be written'))
        await box.fill('Hallo')
        await box.blur()
        await page.locator('.first-message .problem').waitFor()
        const failed = await read()
        if (JSON.stringify(failed) !== JSON.stringify(before)) wrong.push(`with the save failed ${JSON.stringify(failed)}, before ${JSON.stringify(before)}`)
        await box.press('End')
        await box.pressSequentially('!')
        await page.locator('.first-message .problem').waitFor({ state: 'detached' })
        const typed = await read()
        if (JSON.stringify(typed) !== JSON.stringify(before)) wrong.push(`with the next key ${JSON.stringify(typed)}, before ${JSON.stringify(before)}`)
      } finally {
        await call('PatchPerson', 1005, { draft: was.draft })
      }
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 23 December 2026, of a person eight searches found, whose names
    // took six lines: "make sure that this is maybe abbreviated so that
    // there is just one line", and "left aligned with the column of the
    // elements below". No words come before them, and a comma has its
    // space, which his picture lacked. What the cut hides stays in reach,
    // by the keyboard and by opening the fit (review of #230).
    name: 'The searches that found a person take one line beside the folded fit, start where every why starts, and are whole once it opens',
    async run(page) {
      const wrong = []
      const read = () => page.evaluate(() => {
        const list = document.querySelector('.found')
        const room = list.getBoundingClientRect()
        const links = [...list.querySelectorAll('a')].map((a) => [...a.getClientRects()].map((r) => ({ left: r.left, right: r.right, top: Math.round(r.top) })))
        const starts = new Map()
        for (const r of links.flat()) starts.set(r.top, Math.min(starts.get(r.top) ?? Infinity, r.left))
        return {
          starts: [...starts.values()], links, room: { left: room.left, right: room.right }, scrolled: list.scrollLeft,
          whys: [...document.querySelectorAll('.part > :last-child')].map((w) => w.getBoundingClientRect().left),
          head: document.querySelector('.fit-head').offsetHeight, says: document.querySelector('.fit-head').innerText,
        }
      })
      const aligned = (seen, how) => {
        if ([...seen.starts, ...seen.whys].some((x) => Math.abs(x - seen.whys[0]) > 0.5)) wrong.push(`${how} the lines start at ${seen.starts.join(', ')}, the whys at ${seen.whys.join(', ')}`)
        if (/found by/i.test(seen.says)) wrong.push(`${how} it still says ${JSON.stringify(seen.says)}`)
      }
      for (const width of [1100, 390]) {
        await page.setViewportSize({ width, height: 820 })
        await page.goto(`${url}/app/people/1011`)
        const links = page.getByRole('list', { name: 'Found by' }).getByRole('link')
        await links.first().waitFor()
        await drawn(page)
        const folded = await read()
        aligned(folded, `folded at ${width} px`)
        if (folded.links.length !== 4) wrong.push(`at ${width} px it names ${folded.links.length} searches, want 4`)
        if (folded.starts.length !== 1) wrong.push(`folded at ${width} px the searches take ${folded.starts.length} lines`)
        const gap = folded.links[1][0].left - folded.links[0][0].right
        if (gap < 5 || gap > 12) wrong.push(`at ${width} px ${gap} px stand between two searches, not a comma and a space`)

        // The second is half cut at 1100 px, and longer than the line at 390.
        if (width === 1100) {
          const half = folded.links[1][0]
          if (half.left > folded.room.right || half.right < folded.room.right) wrong.push('the second search is not half cut, so this shows nothing')
          await page.getByRole('button', { name: /^Fit/ }).focus()
          await page.keyboard.press('Tab')
          await page.keyboard.press('Tab')
          const seen = await read()
          const second = seen.links[1][0]
          // The line scrolls in whole pixels.
          if (second.left < seen.room.left - 1 || second.right > seen.room.right + 1) wrong.push(`the second search has the focus and is half cut: ${JSON.stringify(second)} in ${JSON.stringify(seen.room)}`)
        }
        await links.last().focus()
        const reached = await read()
        const last = reached.links.at(-1)[0]
        if (last.left < reached.room.left || last.left > reached.room.right - 20) wrong.push(`at ${width} px the last search has the focus out of sight: ${JSON.stringify(last)} in ${JSON.stringify(reached.room)}`)
        // The words themselves, since an ellipsis can hide those of a link
        // whose box is in view. Drawn, they leave a mark on the picture
        // that goes when they are made see-through.
        const clip = { x: last.left, y: last.top, width: 20, height: 16 }
        const drawnWords = await page.screenshot({ clip })
        await links.last().evaluate((a) => a.style.setProperty('-webkit-text-fill-color', 'transparent'))
        if (drawnWords.equals(await page.screenshot({ clip }))) wrong.push(`at ${width} px the last search has the focus and its words are hidden`)
        await links.last().blur()
        if ((await read()).scrolled !== 0) wrong.push(`at ${width} px the first search does not come back once the focus leaves`)

        await page.getByRole('button', { name: /^Fit/ }).click()
        const open = await read()
        aligned(open, `opened at ${width} px`)
        if (open.starts.length < 2) wrong.push(`opened at ${width} px the searches still take one line`)
        if (open.links.flat().some((r) => r.left < open.room.left || r.right > open.room.right)) wrong.push(`opened at ${width} px a search is cut: ${JSON.stringify(open)}`)
      }
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 23 December 2026: "remove the check marks and icons that shift
    // the text, and instead maybe color code the bold headings". Green
    // where a part speaks for them, red where against, plain between, the
    // same folded and opened, and every reason starts where the why did.
    name: 'The names of the parts are green, red or plain by what they say, and no mark shifts a reason',
    async run(page) {
      const wrong = []
      const seen = new Set()
      for (const id of [1009, 1011]) {
        const parts = (await call('Person', id)).fit_parts
        await page.goto(`${url}/app/people/${id}`)
        await page.locator('.fit .part').first().waitFor()
        await drawn(page)
        const read = () => page.evaluate(() => {
          const colour = (token) => {
            const probe = document.body.appendChild(document.createElement('i'))
            probe.style.color = `var(${token})`
            const is = getComputedStyle(probe).color
            probe.remove()
            return is
          }
          const names = { [colour('--good')]: 'for', [colour('--bad')]: 'against', [colour('--ink')]: 'neither' }
          return [...document.querySelectorAll('.fit > .part')].map((p) => ({
            says: names[getComputedStyle(p.querySelector('.part-label')).color],
            starts: [...p.querySelectorAll('.short, .why .text, .why q')].map((e) => e.getClientRects()[0].left), icons: p.querySelectorAll('svg').length,
          }))
        })
        const folded = await read()
        await page.getByRole('button', { name: /^Fit/ }).click()
        const open = await read()
        const column = folded[0].starts[0]
        for (const [how, now] of [['folded', folded], ['opened', open]]) {
          now.forEach((p, i) => {
            if (p.says !== parts[i].mark) wrong.push(`${how}, ${parts[i].label} of ${id} is coloured ${p.says}, not ${parts[i].mark}`)
            if (p.icons || p.starts.some((x) => Math.abs(x - column) > 0.5)) wrong.push(`${how}, ${parts[i].label} of ${id} has ${p.icons} icons and starts at ${p.starts.join(', ')}, not ${column}`)
            seen.add(p.says)
          })
        }
      }
      if (seen.size !== 3) wrong.push(`the two people show only ${[...seen].join(' and ')}`)
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 22 December 2026: "just the most important things show at once,
    // and then if I want to detail, I expand one thing and then it's
    // there".
    name: 'The fit is one line for each part, one click opens every reason and one folds it, and the next person starts folded',
    async run(page) {
      const wrong = []
      await page.goto(`${url}/app/people/1009`)
      const toggle = page.getByRole('button', { name: /^Fit/ })
      await toggle.waitFor()
      const read = () => page.locator('.fit > .part').evaluateAll((ps) => ps.map((p) => ({
        h: p.offsetHeight, points: Math.round(p.querySelector('.pts').getBoundingClientRect().left), name: Math.round(p.querySelector('.part-label').getBoundingClientRect().left), reasons: p.querySelectorAll('.why li').length,
      })))
      const folded = await read()
      if (folded.length !== 4 || folded.some((p) => p.h !== 20 || p.reasons)) wrong.push(`folded, the parts are ${JSON.stringify(folded)}`)
      if ((await toggle.getAttribute('aria-expanded')) !== 'false') wrong.push('folded, the button says it is open')
      await toggle.click()
      const open = await read()
      if (open.some((p) => !p.reasons)) wrong.push(`opened, a part gives no reason: ${JSON.stringify(open)}`)
      if (open.some((p, i) => p.points !== folded[i].points || p.name !== folded[i].name)) wrong.push('the points or the names moved sideways as the fit opened')
      if ((await toggle.getAttribute('aria-expanded')) !== 'true') wrong.push('opened, the button says it is folded')
      await toggle.click()
      if (JSON.stringify(await read()) !== JSON.stringify(folded)) wrong.push('folded again, the parts are not as before')
      await toggle.click()
      await page.locator('#person-row-1003').click()
      await page.locator('#notes-1003').waitFor()
      if (await page.locator('.fit .why').count()) wrong.push('the next person starts with the fit open')
      return wrong.join('\n\t')
    },
  },
  {
    // Tim, 24 December 2026: after macOS 27, which keeps apps out of each
    // other's folders, LinkedIn opened no more and Settings said the
    // profile chosen was gone. Last of the walks, since it chooses one.
    name: 'LinkedIn opens in the profile chosen while macOS hides Chrome\'s profiles, and Settings says how to choose another',
    async run(page) {
      const wrong = []
      const state = page.locator('#linkedin .state').first()
      const allow = page.locator('#linkedin .allow')
      const trigger = page.locator('#linkedin-profile')
      // Hidden with nothing chosen, Settings says so and asks for one.
      await bridge.chrome('hide')
      await page.goto(`${url}/app/settings`)
      await allow.waitFor()
      if ((await state.innerText()) !== 'macOS keeps the profiles from the app') wrong.push(`with nothing chosen, Settings says ${await state.innerText()}`)
      if (!(await allow.innerText()).startsWith('To choose one, turn on Google Chrome under Speaker Trail in System Settings')) wrong.push(`with nothing chosen, how to allow it is ${await allow.innerText()}`)
      if ((await trigger.innerText()).trim() !== 'Blocked by macOS') wrong.push(`with nothing chosen, the list says ${await trigger.innerText()}`)
      // Chosen before macOS hid them, it still opens there.
      await bridge.chrome('show')
      await call('SetLinkedin', 'Google Chrome', 'Profile 1')
      await bridge.chrome('hide')
      await page.goto(`${url}/app/people/1002`)
      const before = (await bridge.made()).opened.length
      const linkedin = page.locator('.actions a.btn')
      const answered = page.waitForResponse((r) => isAnswer(r, 'OpenLinkedin'))
      await linkedin.click()
      await answered
      await drawn(page)
      const opened = (await bridge.made()).opened.slice(before)
      if (opened.length !== 1 || !opened[0].startsWith('Google Chrome Profile 1 https://')) wrong.push(`LinkedIn opened ${JSON.stringify(opened)}`)
      if (await page.locator('.top .problem').count()) wrong.push(`the person says ${await page.locator('.top .problem').innerText()}`)
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 860 })
        await page.goto(`${url}/app/settings`)
        await state.filter({ hasText: /\S/ }).waitFor()
        if ((await state.innerText()).trim() !== 'Google Chrome · Profile 1') wrong.push(`at ${width} px Settings says ${await state.innerText()}`)
        // LinkedIn opens, so how to choose another waits behind the mark.
        if (await allow.count()) wrong.push(`at ${width} px Settings keeps saying ${await allow.innerText()}`)
        await state.getByRole('button', { name: 'About the browser profile' }).click()
        const bubble = page.locator('.bubble.placed')
        await bubble.waitFor()
        if (!(await bubble.innerText()).includes('To choose another, turn on Google Chrome under Speaker Trail in System Settings')) wrong.push(`at ${width} px the mark says ${await bubble.innerText()}`)
        if ((await trigger.innerText()).trim() !== 'Profile 1') wrong.push(`at ${width} px the list says ${await trigger.innerText()}`)
        const over = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
        if (over > 0) wrong.push(`at ${width} px Settings scrolls sideways by ${over} px`)
        if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-${width}.png` })
      }
      // Allowed, the name is back and nothing asks to allow it.
      await bridge.chrome('show')
      await page.reload()
      await state.filter({ hasText: 'Google Chrome · Arbeit' }).waitFor()
      if (await state.getByRole('button').count()) wrong.push('allowed, Settings still explains what macOS hides')
      return wrong.join('\n\t')
    },
  },
]

const browser = await chromium.launch()
let failed = 0
for (const w of walks) {
  // A context of its own, so a walk can open a second page beside it to
  // copy from.
  const context = await browser.newContext({ viewport: { width: 1440, height: 860 } })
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
