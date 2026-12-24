// What a walk on the real Go side starts from: the bridge, TestBridge in
// cmd/speakertrail-app/bridge_test.go, serving the app's routes and the
// interface built for it, on a port of its own, so several walk files can
// run side by side. `import { url, bridge } from '../lib/bridge.mjs'`
// starts it, and the walk closes it with bridge.close() when done.
//
// `make bridge-walks` builds the interface for the bridge and the test
// program once, and hands them over in SPEAKERTRAIL_BRIDGE_DIST and
// SPEAKERTRAIL_BRIDGE_TEST. A walk file run alone, `node
// walks/bridge/report.mjs`, builds both itself.
import { execFileSync, spawn } from 'node:child_process'
import { basename, resolve } from 'node:path'
import { createInterface } from 'node:readline'
import { fileURLToPath } from 'node:url'

const web = fileURLToPath(new URL('../..', import.meta.url))
const root = fileURLToPath(new URL('../../..', import.meta.url))

let dist = process.env.SPEAKERTRAIL_BRIDGE_DIST && resolve(process.env.SPEAKERTRAIL_BRIDGE_DIST)
let test = process.env.SPEAKERTRAIL_BRIDGE_TEST && resolve(process.env.SPEAKERTRAIL_BRIDGE_TEST)
if (!dist) {
  dist = `${web}node_modules/.bridge`
  execFileSync('npx', ['vite', 'build', '--config', 'bridge/vite.config.ts', '--logLevel', 'error'], { cwd: web, stdio: 'inherit', env: { ...process.env, NODE_ENV: 'development' } })
}
if (!test) {
  test = `${root}bin/bridge.test`
  execFileSync('go', ['test', '-c', '-race', '-o', test, './cmd/speakertrail-app'], { cwd: root, stdio: 'inherit' })
}

// The bridge runs until its standard input closes, which is also what
// happens when the walk ends without closing it, so none is left behind.
const child = spawn(test, ['-test.run', '^TestBridge$', '-test.count', '1', '-test.timeout', '0'], {
  cwd: `${root}cmd/speakertrail-app`,
  env: { ...process.env, SPEAKERTRAIL_BRIDGE: '127.0.0.1:0', SPEAKERTRAIL_BRIDGE_DIST: dist },
  stdio: ['pipe', 'pipe', 'inherit'],
})
// close rather than exit, so every line the bridge wrote was read first.
const ended = new Promise((done) => child.on('close', (code, signal) => done({ code, signal })))
const lines = createInterface({ input: child.stdout })
const said = []
export const url = await new Promise((found, failed) => {
  lines.on('line', (line) => {
    const at = /^bridge on (http:\/\/\S+)/.exec(line)
    if (at) found(at[1])
    else said.push(line)
  })
  ended.then(({ code, signal }) => failed(new Error(`the bridge ended with ${signal ?? code} before it answered:\n${said.join('\n')}`)))
})

// What the bridge says after it started goes where the walk's own words
// go, so a failure shows what the Go side said about it. A file of the
// interface the page could not load ends the walk file at once, saying
// which, rather than keeping it waiting for a page that cannot run, as
// titlebar.mjs did on #133 (#134), see unloaded in bridge_test.go.
const walk = basename(process.argv[1] ?? 'walk', '.mjs')
lines.on('line', (line) => {
  const unloaded = /^unloaded (\S+) (\d+)$/.exec(line)
  if (!unloaded) {
    process.stderr.write(`bridge: ${line}\n`)
    return
  }
  process.stderr.write(`${walk}: the page could not load ${unloaded[1]}, ${unloaded[2]}, so the walk stops here\n`)
  child.kill()
  process.exit(1)
})

// told asks the bridge at path for what makes the app send the page the
// event called name, once the page hears the Go side, and waits until
// the page took it, see __heard in web/bridge/runtime.ts. So a walk goes
// on as it did when it handed the page the event itself.
async function told(page, name, path) {
  const before = await page.evaluate(async (name) => {
    await window.__listening
    return window.__heard[name] ?? 0
  }, name)
  const r = await fetch(`${url}${path}`, { method: 'POST' })
  if (!r.ok) throw new Error(`the bridge did not answer ${path}: ${r.status}`)
  await page.waitForFunction(([name, before]) => (window.__heard[name] ?? 0) > before, [name, before])
}

export const bridge = {
  // close stops the bridge, and says how it ended when it failed.
  async close() {
    child.stdin.end()
    const { code, signal } = await ended
    if (code !== 0) throw new Error(`the bridge ended with ${signal ?? code}:\n${said.join('\n')}`)
  },
  // reset starts the next walk from an empty report, with the report
  // window closed, see reset in bridge_test.go.
  async reset() {
    const r = await fetch(`${url}/bridge/reset`, { method: 'POST' })
    if (!r.ok) throw new Error(`the bridge did not reset: ${r.status}`)
  },
  // holdExa makes the invented Exa hold every request until releaseExa,
  // so a walk sees a read or a check on its way, see
  // bridge_exa_test.go.
  async holdExa() {
    const r = await fetch(`${url}/bridge/exa/hold`, { method: 'POST' })
    if (!r.ok) throw new Error(`the bridge did not hold Exa: ${r.status}`)
  },
  async releaseExa() {
    const r = await fetch(`${url}/bridge/exa/release`, { method: 'POST' })
    if (!r.ok) throw new Error(`the bridge did not release Exa: ${r.status}`)
  },
  // exaLacks takes the profile of handle out of the invented Exa's index.
  async exaLacks(handle) {
    const r = await fetch(`${url}/bridge/exa/lacks`, { method: 'POST', body: JSON.stringify({ handle }) })
    if (!r.ok) throw new Error(`the bridge did not take ${handle} out of Exa: ${r.status}`)
  },
  // language holds the invented language model, how being hold, pass,
  // release, fails or unload, see bridge_language_test.go. While it is
  // held every load and ask waits, and each pass lets the next one go.
  // fails makes the next load fail for why, and unload lets go of the
  // model in memory, as when the app has just started.
  async language(how, why) {
    const r = await fetch(`${url}/bridge/language/${how}`, { method: 'POST', body: why ? JSON.stringify({ why }) : undefined })
    if (!r.ok) throw new Error(`the bridge did not ${how} the language model: ${r.status}`)
  },
  // frameFairy puts a copy of the language model called name in
  // FrameFairy's folder, which Download reads through before it takes it.
  async frameFairy(name) {
    const r = await fetch(`${url}/bridge/framefairy`, { method: 'POST', body: JSON.stringify({ name }) })
    if (!r.ok) throw new Error(`the bridge did not put FrameFairy's copy of ${name} in place: ${r.status}`)
  },
  // chrome says whether the app may read Chrome's profiles, how being
  // hide, as macOS 27 does until it is allowed, or show.
  async chrome(how) {
    const r = await fetch(`${url}/bridge/chrome/${how}`, { method: 'POST' })
    if (!r.ok) throw new Error(`the bridge did not ${how} Chrome's profiles: ${r.status}`)
  },
  // clipboardFails makes the Mac take nothing on the clipboard next time.
  async clipboardFails() {
    const r = await fetch(`${url}/bridge/clipboard-fails`, { method: 'POST' })
    if (!r.ok) throw new Error(`the bridge did not make the clipboard fail: ${r.status}`)
  },
  // menu is Undo or Redo in the Edit menu, how being undo or redo. It
  // returns once the page took the event the app sent it.
  async menu(page, how) {
    await told(page, 'undo', `/bridge/menu/${how}`)
  },
  // quit is Cmd+Q, and returns once the page took what the app answered.
  async quit(page) {
    await told(page, 'quit', '/bridge/quit')
  },
  // speech puts the speech model where a download leaves it, for
  // Dictate. The bridge starts without it, as a new Mac does.
  async speech() {
    const r = await fetch(`${url}/bridge/speech`, { method: 'POST' })
    if (!r.ok) throw new Error(`the bridge did not put the speech model in place: ${r.status}`)
  },
  // channels makes the channel list say how, failed, unbuilt, signing,
  // merged, closed or as-first, and has the app read it at once, see
  // changeChannels in bridge_updates_test.go.
  async channels(how) {
    const r = await fetch(`${url}/bridge/updates/${how}`, { method: 'POST' })
    if (!r.ok) throw new Error(`the bridge did not make the list say ${how}: ${r.status}`)
  },
  // log is every line of the app's log, as the objects it writes.
  async log() {
    return (await fetch(`${url}/bridge/log`)).json()
  },
  // made is what the app made: the reports on the Desktop, what it
  // showed in Finder, the links it opened in Chrome and the colours it
  // gave its windows, see ground.go.
  async made() {
    return (await fetch(`${url}/bridge/made`)).json()
  },
}

// The interface calls the app's service as a POST to
// /bridge/call/<Method>, with {name, args} in its body, see Call in
// web/bridge/runtime.ts. A walk holds, fails or waits for the calls of
// one method by that path, `**/bridge/call/Undo`.
export const callPath = (method) => `/bridge/call/${method}`

// argsOf is what a request of the page's handed its method.
export const argsOf = (request) => request.postDataJSON()?.args ?? []

// isCall says request is the page's call of method.
export const isCall = (request, method) => request.method() === 'POST' && new URL(request.url()).pathname === callPath(method)

// isAnswer says response answers the page's call of method.
export const isAnswer = (response, method) => isCall(response.request(), method)

// asksPeople says response answers the page's call of People for the
// filter, as People asks when a filter is clicked.
export const asksPeople = (response, filter) => isAnswer(response, 'People') && argsOf(response.request())[0]?.filter === filter

// failCall answers a call held with page.route as one that failed in
// Wails does: why as its message, and Go's api.Failure as its cause, with
// what else the failure says, like refused or choose.
export const failCall = (route, why, cause = {}) => route.fulfill({ status: 500, json: { message: why, cause: { error: why, ...cause } } })

// call calls the app's service from the walk, as the interface does, and
// gives the answer. A call that fails throws with its message.
export async function call(method, ...args) {
  const { ok, body } = await ask(method, ...args)
  if (!ok) throw new Error(`${method}: ${body.message}`)
  return body
}

// ask calls the app's service from the walk and gives whether the call
// went through, and its answer or, when it failed, what Wails says, its
// message and Go's api.Failure as its cause.
export async function ask(method, ...args) {
  const r = await fetch(`${url}${callPath(method)}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: `main.SpeakerTrail.${method}`, args }) })
  const text = await r.text()
  return { ok: r.ok, body: text ? JSON.parse(text) : null }
}
