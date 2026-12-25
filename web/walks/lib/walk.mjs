// How every walk is run, and what a walk that failed leaves to read. A
// walk file hands each of its walks to walk, or to browserWalk when the
// walk opens its own pages, and ends with end().
//
// Every page a walk opens is recorded in a Playwright trace: each call
// of the walk's with when it began and ended, and what the page logged
// and threw. Every request to the Go side is kept beside it. A walk that
// passed throws them away. One that failed, threw or was stopped keeps
// them in .build/walk-traces, or the folder WALKTRACES names, with a
// picture of each page, and says where, so a walk that failed in CI
// comes with what happened in it (#229). See Finding why a walk failed
// in docs/INTERFACE.md. Ported from FrameFairy's
// frontend/preview/walks/bridge.mjs.
import { mkdirSync, writeFileSync } from 'node:fs'
import { basename, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { stripVTControlCharacters } from 'node:util'
import { chromium } from 'playwright'
import { argsOf, bridge, url } from './bridge.mjs'

const traces = resolve(process.env.WALKTRACES || fileURLToPath(new URL('../../../.build/walk-traces', import.meta.url)))
const file = basename(process.argv[1] ?? 'walk', '.mjs')

// A walk stopped from outside is the walk's own to answer, see below, not
// Playwright's, which would close the browser under the traces.
const browser = await chromium.launch({ handleSIGTERM: false })
const open = browser.newContext.bind(browser)
// browser.newPage makes its context here too.
browser.newContext = async (options) => {
  const context = await open(options)
  await recorded(context)
  return context
}

// What the pages of each open context asked, and what every page of the
// walk running now threw, a page it closed too. strayed is what they
// asked of any other host than the bridge: the window shows what the app
// has, and one that waits on another host stays blank while that does not
// answer, as it did on Google Fonts (#245).
const records = new Map()
let threw = []
let strayed = []

// Neither a film of the screen nor Playwright's snapshots of the page
// before and after every call: in FrameFairy they made its walks 15 % and
// 41 % longer.
async function recorded(context) {
  await context.tracing.start({ screenshots: false, snapshots: false, title: walking })
  context.on('weberror', (e) => threw.push(e.error().message))
  context.on('request', (r) => {
    const { protocol, origin } = new URL(r.url())
    if (protocol.startsWith('http') && origin !== new URL(url).origin) strayed.push(r.url())
  })
  records.set(context, hearRequests(context))
  context.on('close', () => records.delete(context))
}

// Every request the pages of context make, heard in Node, since
// Playwright records the network into a trace only along with the
// snapshots. A line is the milliseconds since the trace began, the
// request's number and what became of it: "ask" with the method and the
// path, and for a call its arguments, "answer" with the status, or
// "failed" with why. The events the Go side sends come on one request to
// /bridge/events that stays open, so they are not in it.
function hearRequests(context) {
  // The clock only stamps the record, nothing waits on it.
  const t0 = Date.now()
  const lines = []
  const ids = new Map()
  const line = (r, what) => lines.push(`${String(Date.now() - t0).padStart(7)}  ${ids.get(r)}  ${what}`)
  context.on('request', (r) => {
    ids.set(r, ids.size + 1)
    const { pathname, search } = new URL(r.url())
    const args = pathname.startsWith('/bridge/call/') ? ` ${JSON.stringify(argsOf(r))}` : ''
    // What the window logged is kept whole, since it says what came of
    // each click.
    line(r, `ask ${r.method()} ${pathname}${search}${pathname.endsWith('/Said') ? args : args.slice(0, 200)}`)
  })
  context.on('response', (r) => line(r.request(), `answer ${r.status()}`))
  context.on('requestfailed', (r) => line(r, `failed ${r.failure()?.errorText ?? ''}`))
  return lines
}

// Keeps the trace, the requests and a picture of every page still open,
// and says where they are. A page a walk closed before it failed is not
// among them.
async function keepTraces() {
  const name = `${file}-${walking}`.replace(/[^\p{L}\p{N}]+/gu, '-').replace(/^-|-$/g, '').slice(0, 150)
  let n = 0
  for (const [context, asked] of [...records]) {
    records.delete(context)
    mkdirSync(traces, { recursive: true })
    const path = join(traces, `${name}${n++ ? `-${n}` : ''}`)
    await context.tracing.stop({ path: `${path}.zip` })
    writeFileSync(`${path}.requests.txt`, `${asked.join('\n')}\n`)
    console.log(`\ttrace: ${path}.zip`)
    let p = 0
    for (const page of context.pages()) {
      // A page that hangs or crashed has no picture to give, and the
      // trace says what led there.
      await page.screenshot({ path: `${path}${p++ ? `-page-${p}` : ''}.png` }).catch((e) => console.log(`\tno picture: ${e.message.split('\n')[0]}`))
    }
  }
}

// The walk running now, and how many failed.
let walking = ''
let failed = 0

// The test runner stops a file that takes longer than WALK_LIMIT with
// SIGTERM and waits for it to end. The walk it hung in is the one a trace
// is wanted for most.
process.once('SIGTERM', async () => {
  console.log(`FAIL\t${walking}\n\tit was stopped before it ended`)
  await keepTraces()
  process.exit(1)
})

// browserWalk walks fn, which opens the pages it needs in the browser it
// is handed. fn gives what went wrong, or throws it, and nothing when all
// is well. What a page threw is wrong too, unless throws says it is meant
// to, and so is asking another host for anything. after runs once the pages are closed, to let go of what the walk
// held. ONLY=words walks only those whose name holds the words.
export async function browserWalk(name, fn, { throws = '', after } = {}) {
  if (process.env.ONLY && !name.includes(process.env.ONLY)) return
  walking = name
  threw = []
  strayed = []
  let wrong
  try {
    wrong = await fn(browser)
  } catch (e) {
    // With what Playwright waited for and the line of the walk, without
    // Playwright's own.
    wrong = stripVTControlCharacters(e.stack ?? String(e)).split('\n').filter((l) => !l.includes('/node_modules/')).join('\n')
  }
  const unmeant = threw.filter((m) => !throws || !m.includes(throws))
  if (!wrong && unmeant.length) wrong = `the page threw: ${unmeant.join(', ')}`
  if (!wrong && strayed.length) wrong = `the page asked another host: ${[...new Set(strayed)].join(', ')}`
  console.log(`${wrong ? 'FAIL' : 'ok  '}\t${name}${wrong ? `\n\t${wrong.split('\n').join('\n\t')}` : ''}`)
  if (wrong) {
    failed++
    await keepTraces()
  }
  for (const context of browser.contexts()) await context.close()
  await after?.()
}

// walk is browserWalk for a walk of one page, opened with options, the
// size of the window among them.
export function walk(name, fn, { throws, after, ...options } = {}) {
  // A context of its own, so a walk can open a second page beside it.
  return browserWalk(name, async (browser) => fn(await (await browser.newContext(options)).newPage()), { throws, after })
}

// end closes the browser and the bridge once every walk has walked, and
// ends the file, failed when one of them did.
export async function end() {
  await browser.close()
  await bridge.close()
  process.exit(failed ? 1 : 0)
}
