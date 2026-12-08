// Walks through Settings, Backups against the real Go side, in Chromium:
// Back up now, the folder they go in, Show in Finder and Restore. The
// bridge's home has no iCloud Drive, so the default folder is in
// Documents, and the open box picks Picked in the home folder. See
// docs/backup.md. `make bridge-walks` runs them, and so does CI.
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'

const section = (page) => page.locator('section.group', { has: page.locator('h2', { hasText: /^Backups$/ }) })

const walks = [
  {
    name: 'Back up now makes a backup, and Settings lists it at once',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const s = section(page)
      const desc = s.locator('.desc').first()
      await desc.filter({ hasText: 'No backup yet' }).waitFor()
      const where = (await s.locator('.path').innerText()).trim()
      if (where !== 'Every day to ~/Documents/Speaker Trail Backups') return `the folder is said as "${where}"`
      if ((await s.locator('.kept').count()) !== 0) return 'a backup is listed before one was made'
      await s.getByRole('button', { name: 'Back up now' }).click()
      await s.locator('.kept').first().waitFor()
      if (!/^Last backup \w{3} \d{1,2} \w{3}, \d\d:\d\d$/.test((await desc.innerText()).trim())) return `the row says "${await desc.innerText()}"`
      const kept = (await s.locator('.kept').first().innerText()).replace(/\s+/g, ' ').trim()
      if (!/^\w{3} \d{1,2} \w{3}, \d\d:\d\d \d+ KB Restore$/.test(kept)) return `the backup is listed as "${kept}"`
      // Show in Finder shows the newest backup, in its folder.
      const showing = page.waitForResponse((r) => r.url().endsWith('/api/backups/show'))
      await s.getByRole('button', { name: 'Show the backups in Finder' }).click()
      if ((await showing).status() !== 204) return `Show in Finder answered ${(await showing).status()}`
      const shown = (await bridge.made()).shown
      if (!shown.some((p) => /^\/Documents\/Speaker Trail Backups\/Speaker Trail \d{4}-\d\d-\d\d at \d\d\.\d\d\.\d\d\.zip$/.test(p))) return `Finder was asked to show ${JSON.stringify(shown)}`
      return ''
    },
  },
  {
    name: 'Change picks the folder, and Use default goes back to it',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const s = section(page)
      const path = s.locator('.path')
      await path.filter({ hasText: '~/Documents/Speaker Trail Backups' }).waitFor()
      if (await s.getByRole('button', { name: 'Use default' }).count()) return 'Use default shows while the default is in use'
      await s.getByRole('button', { name: 'Change' }).click()
      await path.filter({ hasText: 'Every day to ~/Picked' }).waitFor()
      // A folder without a backup from today gets one, which Settings
      // hears from the app.
      await s.locator('.kept').first().waitFor()
      await s.getByRole('button', { name: 'Use default' }).click()
      await path.filter({ hasText: 'Every day to ~/Documents/Speaker Trail Backups' }).waitFor()
      await s.getByRole('button', { name: 'Use default' }).waitFor({ state: 'detached' })
      return ''
    },
  },
  {
    name: 'In the narrowest window the backups fit, with nothing to scroll sideways',
    async run(page) {
      await page.setViewportSize({ width: 390, height: 844 })
      await page.goto(`${url}/app/settings`)
      const s = section(page)
      await s.locator('.kept').first().waitFor()
      const wide = await page.evaluate(() => {
        const out = []
        for (const el of document.querySelectorAll('section.group *')) {
          const r = el.getBoundingClientRect()
          if (r.width && r.right > window.innerWidth + 0.5) out.push(`${el.tagName.toLowerCase()}.${el.className}`)
        }
        return out
      })
      if (wide.length) return `past the window's edge: ${wide.slice(0, 3).join(', ')}`
      if (await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)) return 'the page scrolls sideways'
      return ''
    },
  },
  {
    // Last, since the app quits after it.
    name: 'Restore says what the backup holds, then quits into it',
    async run(page) {
      await page.goto(`${url}/app/settings`)
      const s = section(page)
      const first = s.locator('.kept').first()
      await first.waitFor()
      await first.hover()
      await first.getByRole('button', { name: 'Restore' }).click()
      const box = page.locator('dialog[open]')
      await box.getByText(/^It holds \d+ people and \d+ searches\./).waitFor()
      const people = Number(/It holds (\d+) people/.exec(await box.innerText())[1])
      if (!(people > 0)) return `the backup holds ${people} people`
      if ((await page.evaluate(() => document.activeElement?.textContent?.trim())) !== 'Cancel') return 'the keyboard does not start on Cancel'
      const before = (await s.locator('.kept').count())
      const restored = page.waitForResponse((r) => r.url().endsWith('/api/backups/restore'))
      await box.getByRole('button', { name: 'Restore' }).click()
      if ((await restored).status() !== 204) return `Restore answered ${(await restored).status()}`
      if ((await bridge.made()).reopened.length !== 1) return 'the app was not asked to open again'
      if (!(await box.getByRole('button', { name: 'Restoring' }).isVisible())) return 'Restore does not say it is restoring while the app quits'

      // What was here is backed up first, and Settings hears of it.
      await s.locator('.kept').nth(before).waitFor()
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
