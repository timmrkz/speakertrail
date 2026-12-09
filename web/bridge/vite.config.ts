// Builds the interface against the real Go side, through the bridge in
// cmd/speakertrail-app/bridge_test.go: the same as vite.config.ts but for
// the Wails runtime, which is bridge/runtime.ts here, and where it goes,
// node_modules/.bridge, out of the repository and of walks/. Ported from
// FrameFairy's frontend/preview/bridge.config.ts, with one difference:
// FrameFairy builds for production, and here `make bridge-walks` and
// walks/lib/bridge.mjs build with NODE_ENV=development, so Svelte's checks
// for development stay in and a walk sees what they throw, see
// walks/bridge/harness.mjs. It is not minified, so what the page throws reads as
// the code. See The bridge in docs/INTERFACE.md.
import { defineConfig, mergeConfig, type UserConfig } from 'vite'
import { fileURLToPath } from 'node:url'
import app from '../vite.config.ts'

const here = (path: string) => fileURLToPath(new URL(path, import.meta.url))

export default defineConfig((env) =>
  mergeConfig((app as (e: typeof env) => UserConfig)(env), {
    // Only the runtime itself: what it exports by a path of its own, like
    // @wailsio/runtime/cancellable, is the real one.
    resolve: { alias: [{ find: /^@wailsio\/runtime$/, replacement: here('./runtime.ts') }] },
    build: { outDir: here('../node_modules/.bridge'), emptyOutDir: true, minify: false },
  }),
)
