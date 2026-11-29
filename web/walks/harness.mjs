// Walks the harness the other walks start from, walks/lib/mock.mjs, for
// what kept a walk file waiting until WALK_LIMIT on #133 (#134): a page
// that could not load Svelte, because another walk's Vite server had
// emptied the folder both bundled into. `make walks` runs it, and so
// does CI.
import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { server } from './lib/mock.mjs'

const mock = new URL('./lib/mock.mjs', import.meta.url).href
const web = fileURLToPath(new URL('..', import.meta.url))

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
    name: 'Each walk file bundles into a Vite folder of its own, never the one Vite shares',
    async run() {
      const dir = server.config.cacheDir.replaceAll('\\', '/')
      if (!dir.endsWith('/node_modules/.vite-walks/harness')) return `this walk file bundles into ${dir}`
      return ''
    },
  },
  {
    // A dependency asked for at a version the server no longer has is
    // what the page got when the shared folder was emptied: 504.
    name: 'A file the page cannot load ends the walk file at once, saying which',
    async run() {
      const { code, said } = await run('harness-unloaded', `
        const { url, server } = await import(${JSON.stringify(mock)})
        await fetch(url + '/node_modules/.vite-walks/harness-unloaded/deps/svelte.js?v=00000000')
        await server.close()
      `)
      if (code === 0) return 'the walk file went on after its page could not load svelte.js'
      if (!said.includes('could not load /node_modules/.vite-walks/harness-unloaded/deps/svelte.js')) return `it ended without saying which file: ${said.trim() || 'nothing on stderr'}`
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
await server.close()
process.exit(failed ? 1 : 0)
