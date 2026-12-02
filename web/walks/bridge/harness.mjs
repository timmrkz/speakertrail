// Walks the harness the other walks start from, walks/lib/bridge.mjs: the
// interface the bridge serves is the one built for development, and a
// file the page cannot load ends a walk file at once, saying which,
// rather than keeping it waiting until WALK_LIMIT, as titlebar.mjs did
// on #133 (#134), and no walk file lies where make never runs it.
// `make bridge-walks` runs it, and so does CI.
import { spawn } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'
import { url, bridge } from '../lib/bridge.mjs'

const lib = new URL('../lib/bridge.mjs', import.meta.url).href
const web = fileURLToPath(new URL('../..', import.meta.url))

// A Node program by its text, started as a walk file called name would
// be, with what it wrote to stderr and how it ended.
function run(name, text) {
  return new Promise((done) => {
    const child = spawn(process.execPath, ['--input-type=module', '-e', text, name], { cwd: web, stdio: ['ignore', 'ignore', 'pipe'] })
    let said = ''
    child.stderr.on('data', (d) => (said += d))
    child.on('close', (code) => done({ code, said }))
  })
}

const walks = [
  {
    // make bridge-walks runs walks/bridge/*.mjs. A walk file beside it,
    // where the walks on the mock were until #152, would never run while
    // CI stayed green.
    name: 'Every walk file is in walks/bridge, where make runs it',
    async run() {
      const stray = readdirSync(new URL('..', import.meta.url), { recursive: true })
        .filter((f) => f.endsWith('.mjs') && !f.startsWith('bridge/') && !f.startsWith('lib/'))
      return stray.length ? `make never runs ${stray.map((f) => `walks/${f}`).join(', ')}: move it to walks/bridge/` : ''
    },
  },
  {
    // Svelte built for development marks every element it made with where
    // in which component it was made, and throws what its checks find,
    // like two rows of a list with one key, which a production build
    // lets pass. The walks see those.
    name: 'The walks load the interface built for development, with Svelte\'s checks in it',
    async run() {
      const browser = await chromium.launch()
      try {
        const page = await browser.newPage()
        await page.goto(`${url}/app/people`)
        const titlebar = page.locator('header.titlebar')
        await titlebar.waitFor()
        const file = await titlebar.evaluate((el) => el.__svelte_meta?.loc?.file ?? '')
        if (!file.endsWith('.svelte')) return 'the title bar has no mark of the component that made it, so the interface was built for production'
        return ''
      } finally {
        await browser.close()
      }
    },
  },
  {
    name: 'A file the page cannot load ends the walk file at once, saying which',
    async run() {
      const { code, said } = await run('harness-unloaded', `
        const { url, bridge } = await import(${JSON.stringify(lib)})
        await fetch(url + '/assets/not-built.js')
        await bridge.close()
      `)
      if (code === 0) return 'the walk file went on after its page could not load a file'
      if (!said.includes('could not load /assets/not-built.js')) return `it ended without saying which file: ${said.trim() || 'nothing on stderr'}`
      return ''
    },
  },
]

let failed = 0
for (const w of walks) {
  let wrong
  try {
    wrong = await w.run()
  } catch (e) {
    wrong = String(e).split('\n')[0]
  }
  console.log(`${wrong ? 'FAIL' : 'ok  '}\t${w.name}${wrong ? `\n\t${wrong}` : ''}`)
  if (wrong) failed++
}
await bridge.close()
process.exit(failed ? 1 : 0)
