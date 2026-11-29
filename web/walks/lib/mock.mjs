// What every walk starts from: the interface as `make walks` built it,
// walks/lib/walks.config.mjs, served by Vite's preview server with the
// mock in web/mock/, on a port of its own, so several walks can run side
// by side. `import { url, server } from './lib/mock.mjs'` starts it, and
// the walk closes the server when done. Ported from FrameFairy, whose
// walks load its built interface too, served there from Go.
//
// A page of the built interface loads 8 files, where Vite's development
// server handed it about 165 modules one by one and bundled the
// dependencies for each walk file first. `make walks` took 133 s that
// way in a cloud session and about 68 s this way, see #138. The build is
// made in development mode, so Svelte's checks for development still
// throw where a walk sees them. A walk runs against the build make made
// last, so after a change to the interface run `make walks` again, which
// builds it first.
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
// A file the page cannot load ends the walk file at once, saying which,
// since its app may never start and the walk would otherwise wait until
// WALK_LIMIT without a word, as titlebar.mjs did on #133 (#134).
import { preview } from 'vite'
import { existsSync } from 'node:fs'
import { basename, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { outDir } from './built.mjs'

const web = fileURLToPath(new URL('../..', import.meta.url))
const walk = basename(process.argv[1] ?? 'walk', '.mjs')
if (!existsSync(`${outDir}/index.html`)) {
  process.stderr.write(`${walk}: there is no interface built for the walks in ${outDir}. make walks builds it, then runs them\n`)
  process.exit(1)
}
process.env.MOCK = '1'
process.env.MOCK_DELAY_MS = '0'

// The preview server answers a path it has no file for with the page
// itself, index.html, since that is how /app/people loads. For a script
// that is an answer the page cannot run, so a file asked for by its name,
// with an extension, that the build does not hold is one it could not
// load. Only a GET: the Wails runtime asks for /wails/custom.js with
// HEAD first, which only the app serves, and goes without it.
const unloaded = {
  name: 'walk-unloaded',
  configurePreviewServer(s) {
    s.middlewares.use((req, res, next) => {
      const path = decodeURIComponent(new URL(req.url, 'http://walk').pathname)
      if (req.method === 'GET' && !path.startsWith('/api/') && /\.\w+$/.test(path) && !existsSync(join(outDir, path))) {
        process.stderr.write(`${walk}: the page could not load ${path}, the build has no such file, so the walk stops here\n`)
        process.exit(1)
      }
      res.on('finish', () => {
        if (res.statusCode >= 400 && !path.startsWith('/api/')) {
          process.stderr.write(`${walk}: the page could not load ${path}, ${res.statusCode} ${res.statusMessage}, so the walk stops here\n`)
          process.exit(1)
        }
      })
      next()
    })
  },
}

export const server = await preview({
  root: web,
  configFile: `${web}/walks/lib/walks.config.mjs`,
  plugins: [unloaded],
  logLevel: 'error',
  preview: { port: 0, strictPort: false },
})
export const url = server.resolvedUrls.local[0].replace(/\/$/, '')
