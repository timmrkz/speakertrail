// Builds the interface for the walks, the same as vite.config.ts but for
// where it goes, node_modules/.walks, see built.mjs, which mock.mjs
// serves. Ported from FrameFairy's frontend/preview/bridge.config.ts,
// with two differences. FrameFairy builds for production and serves the
// build from Go, through its bridge. Here `make walks` builds with
// NODE_ENV=development, so Svelte's checks for development stay in and a
// walk sees what they throw, as it did from Vite's development server,
// and Vite's preview server serves it with the mock, since the walks
// here run against the mock. It is not minified, so what the page throws
// reads as the code. It goes into node_modules rather than beside this
// file, since `eslint walks/` would lint the built files there.
import { defineConfig, mergeConfig } from 'vite'
import app from '../../vite.config.ts'
import { outDir } from './built.mjs'

export default defineConfig(async (env) =>
  mergeConfig(await app(env), { build: { outDir, emptyOutDir: true, minify: false } }),
)
