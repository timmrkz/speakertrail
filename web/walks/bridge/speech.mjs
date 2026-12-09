// Walks through the speech model in Settings against the real Go side, in
// Chromium. The download is the app's own, from a stand-in that sends a
// little of the archive at a time, see trickle in bridge_test.go. Its
// unpacking is answered by the walk itself: the app unpacks only the
// archive whose checksum it knows, which is 487 MB no test fetches.
// `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge, callPath } from '../lib/bridge.mjs'

// Settings with the speech model's unpacking where the walk puts it.
async function installing(page, progress) {
  await page.route(`**${callPath('Speech')}`, async (route) => {
    const res = await route.fetch()
    const body = await res.json()
    body.models = body.models.map((m) => ({ ...m, installed: false, inUse: false }))
    body.job = { id: 'speech-1', kind: 'model', title: body.models[0].title, state: 'running', progress }
    await route.fulfill({ response: res, json: body })
  })
  await page.goto(`${url}/app/settings`)
  await page.locator('.speech .line').filter({ hasText: /^(Unpacking|Downloading)/ }).waitFor()
}

// How far the fill in a control has come, from 0 to 1, as it is drawn.
const filled = (button) => button.evaluate((b) => {
  const i = b.querySelector('.fill i')
  if (!i) return -1
  return 1 + new DOMMatrix(getComputedStyle(i).transform).m41 / i.getBoundingClientRect().width
})

const walks = [
  {
    // Unpacking takes over a minute on Tim's Mac, so it is told like the
    // download: how far, against what the model takes once unpacked, and
    // the time left, with the fill in Cancel. Tim saw only "Unpacking"
    // testing #24 on 17 November 2026.
    name: 'Unpacking the speech model says how far it has come and how long is left',
    async run(page) {
      await installing(page, { text: 'unpacking', fraction: 0.4, remaining: 45 })
      const line = (await page.locator('.speech .line').innerText()).trim()
      if (!/^Unpacking, 269 MB of 671 MB, about 45 s left$/.test(line)) return `the line reads ${JSON.stringify(line)}`
      const cancel = page.locator('.speech button.act')
      if ((await cancel.innerText()).trim() !== 'Cancel') return `the control reads ${await cancel.innerText()}`
      await page.waitForFunction(() => {
        const i = document.querySelector('.speech button.act .fill i')
        return i && getComputedStyle(i).transform !== 'none' && !i.getAnimations().some((a) => a.playState === 'running' && a.transitionProperty === 'transform')
      })
      const f = await filled(cancel)
      if (Math.abs(f - 0.4) > 0.01) return `the fill is at ${f.toFixed(3)}, want 0.4`
      const title = await cancel.getAttribute('title')
      if (!title.startsWith('Stop unpacking')) return `Cancel says ${JSON.stringify(title)}`
      return ''
    },
  },
  {
    // The download reads as it did, against the archive's size, and
    // Cancel stops it.
    name: 'Downloading the speech model still says how far it has come',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const act = page.locator('.speech button.act')
      await act.filter({ hasText: 'Download' }).click()
      const line = page.locator('.speech .line')
      await line.filter({ hasText: /^Downloading, [\d.]+ MB of 487 MB, about .+ left$/ }).waitFor()
      const title = await act.getAttribute('title')
      if (!title.startsWith('Stop the download')) return `Cancel says ${JSON.stringify(title)}`
      // Cancel is filled as far as it came.
      await page.waitForFunction(() => {
        const i = document.querySelector('.speech button.act .fill i')
        return i && getComputedStyle(i).transform !== 'none'
      })
      await act.filter({ hasText: 'Cancel' }).click()
      await act.filter({ hasText: 'Download' }).waitFor()
      return ''
    },
  },
]

const browser = await chromium.launch()
let failed = 0
for (const w of walks) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 860 } })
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
  await page.close()
}
await browser.close()
await bridge.close()
process.exit(failed ? 1 : 0)
