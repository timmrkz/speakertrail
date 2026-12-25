// Walks the harness the other walks start from, walks/lib/bridge.mjs: the
// interface the bridge serves is the one built for development, and a
// file the page cannot load ends a walk file at once, saying which,
// rather than keeping it waiting until WALK_LIMIT, as titlebar.mjs did
// on #133 (#134), no walk file lies where make never runs it, and a walk
// that fails or is stopped leaves what happened in it to read (#229).
// `make bridge-walks` runs it, and so does CI.
import { spawn } from 'node:child_process'
import { mkdtempSync, readFileSync, readdirSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { url } from '../lib/bridge.mjs'
import { browserWalk, end } from '../lib/walk.mjs'

const lib = new URL('../lib/bridge.mjs', import.meta.url).href
const walkLib = new URL('../lib/walk.mjs', import.meta.url).href
const web = fileURLToPath(new URL('../..', import.meta.url))

// A Node program by its text, started as a walk file called name would
// be, with what it wrote and how it ended. It is stopped, as the test
// runner stops a file that hangs, once it wrote the words stopAt.
function run(name, text, { stopAt, traces } = {}) {
  return new Promise((done) => {
    const child = spawn(process.execPath, ['--input-type=module', '-e', text, name], { cwd: web, env: { ...process.env, WALKTRACES: traces ?? '', ONLY: '' }, stdio: ['ignore', 'pipe', 'pipe'] })
    let said = ''
    const hear = (d) => {
      said += d
      if (stopAt && said.includes(stopAt)) {
        stopAt = ''
        child.kill()
      }
    }
    child.stdout.on('data', hear)
    child.stderr.on('data', hear)
    child.on('close', (code) => done({ code, said }))
  })
}

// Runs text as a walk file with a traces folder of its own, and gives
// what it wrote, how it ended and the files it kept there, by name.
async function kept(name, text, how) {
  const traces = mkdtempSync(join(tmpdir(), 'walk-traces-'))
  try {
    const ran = await run(name, text, { ...how, traces })
    return { ...ran, files: Object.fromEntries(readdirSync(traces).sort().map((f) => [f, readFileSync(join(traces, f))])) }
  } finally {
    rmSync(traces, { recursive: true })
  }
}

// What is wrong with files, which should be the trace, the requests and
// the picture of one walk, filed under name, whose page asked for asked.
function wrongKept(files, name, asked) {
  const names = Object.keys(files).join(', ')
  if (names !== `${name}.png, ${name}.requests.txt, ${name}.zip`) return `it kept ${names || 'nothing'}`
  // A zip names its files in plain bytes.
  if (!files[`${name}.zip`].includes('trace.trace')) return 'the zip holds no trace'
  if (files[`${name}.png`].readUInt32BE(0) !== 0x89504e47) return 'the picture is no PNG'
  const requests = files[`${name}.requests.txt`].toString()
  return requests.includes(asked) ? '' : `the requests lack "${asked}":\n${requests}`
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
    async run(browser) {
      const page = await browser.newPage()
      await page.goto(`${url}/app/people`)
      const titlebar = page.locator('header.titlebar')
      await titlebar.waitFor()
      const file = await titlebar.evaluate((el) => el.__svelte_meta?.loc?.file ?? '')
      if (!file.endsWith('.svelte')) return 'the title bar has no mark of the component that made it, so the interface was built for production'
      return ''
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
  {
    name: 'A walk that fails, as one whose page throws or asks another host does, says why and keeps its trace, its requests and a picture, and one that passes keeps nothing',
    async run() {
      const { code, said, files } = await kept('harness-fails', `
        const { url } = await import(${JSON.stringify(lib)})
        const { walk, end } = await import(${JSON.stringify(walkLib)})
        const people = async (page) => {
          await page.goto(url + '/app/people')
          await page.locator('main .prow').first().waitFor()
        }
        await walk('It passes', people)
        await walk('Its page throws', async (page) => {
          await people(page)
          const thrown = page.waitForEvent('pageerror')
          await page.evaluate(() => setTimeout(() => { throw new Error('thrown in the page') }))
          await thrown
          await page.context().close()
        })
        await walk('Its page asks another host', async (page) => {
          await people(page)
          await page.evaluate(() => fetch('https://fonts.invalid/css').catch(() => {}))
          await page.context().close()
        })
        await walk('It fails, at 390 px', async (page) => {
          await people(page)
          return 'the walk went wrong'
        })
        await end()
      `)
      if (code !== 1) return `the walk file ended with ${code}`
      if (!said.includes('the walk went wrong') || !said.includes('harness-fails-It-fails-at-390-px.zip')) return `it did not say what went wrong and where the trace is: ${said}`
      if (!said.includes('FAIL\tIts page throws\n\tthe page threw: thrown in the page')) return `it did not say what the page threw: ${said}`
      if (!said.includes('FAIL\tIts page asks another host\n\tthe page asked another host: https://fonts.invalid/css')) return `it did not say which other host the page asked: ${said}`
      return wrongKept(files, 'harness-fails-It-fails-at-390-px', 'ask POST /bridge/call/People [{')
    },
  },
  {
    // A page that never answers has no wait that ends, so only the test
    // runner's limit does, and it stops the file with SIGTERM.
    name: 'A walk stopped as it hangs keeps the same, and says which it was',
    async run() {
      const { code, said, files } = await kept('harness-hangs', `
        const { url } = await import(${JSON.stringify(lib)})
        const { walk } = await import(${JSON.stringify(walkLib)})
        await walk('It hangs', async (page) => {
          await page.goto(url + '/app/people')
          await page.locator('main .prow').first().waitFor()
          console.log('now it hangs')
          await page.evaluate(() => new Promise(() => {}))
        })
      `, { stopAt: 'now it hangs' })
      if (code !== 1) return `the walk file ended with ${code}`
      if (!said.includes('FAIL\tIt hangs')) return `it did not say which walk was stopped: ${said}`
      return wrongKept(files, 'harness-hangs-It-hangs', 'ask GET /app/people')
    },
  },
]

for (const w of walks) await browserWalk(w.name, w.run)
await end()
