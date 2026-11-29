// What every walk starts from: the interface served by Vite against the
// mock in web/mock/, on a port of its own, so several walks can run side
// by side. `import { url, server } from './lib/mock.mjs'` starts it, and
// the walk closes the server when done.
//
// The mock answers at once here. For a person trying the interface in
// `make mock` it waits a little before each answer, the way the app over
// HTTP does, so they see what shows while an answer is on its way. A walk
// never waits on the clock: one that has to see a request on its way
// holds that request itself, with page.route, and lets it go.
//
// The walks launch Chromium headless, which is Playwright's headless
// shell, all CI installs. Without it Playwright says what is missing and
// how to install it. A cloud session has it from scripts/cloud-setup.sh.
//
// Each walk file's server keeps the dependencies it bundles in a folder
// of its own, node_modules/.vite-walks/<file>, never in Vite's shared
// node_modules/.vite. The walks run side by side, and a server that
// starts empties and rebuilds that folder when it finds the Svelte
// plugin's note there missing or changed, which it does on every cold
// start, since every server writes that note as it starts. A walk whose
// page loaded in that moment got 504 for svelte.js, its app never
// started, and the walk waited until WALK_LIMIT, as titlebar.mjs did on
// #133 (#134). A page loaded while a second server started that way did
// not start 6 times of 12 with the shared folder, and 0 of 12 with a
// folder each.
//
// What the page cannot load is said at once on stderr, so a walk whose
// page never started says why rather than only running out of time.
import { createServer } from 'vite'
import { basename } from 'node:path'
import { fileURLToPath } from 'node:url'

const web = fileURLToPath(new URL('../..', import.meta.url))
const walk = basename(process.argv[1] ?? 'walk', '.mjs')
process.env.MOCK = '1'
process.env.MOCK_DELAY_MS = '0'

const unloaded = {
  name: 'walk-unloaded',
  configureServer(s) {
    s.middlewares.use((req, res, next) => {
      res.on('finish', () => {
        if (res.statusCode >= 400 && !req.url.startsWith('/api/')) {
          process.stderr.write(`${walk}: the page could not load ${req.url}, ${res.statusCode} ${res.statusMessage}\n`)
        }
      })
      next()
    })
  },
}

export const server = await createServer({
  root: web,
  configFile: `${web}/vite.config.ts`,
  cacheDir: `${web}/node_modules/.vite-walks/${walk}`,
  plugins: [unloaded],
  logLevel: 'error',
  server: { port: 0, strictPort: false },
})
await server.listen()
export const url = server.resolvedUrls.local[0].replace(/\/$/, '')
