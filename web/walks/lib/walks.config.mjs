// Builds the interface for the walks, the same as vite.config.ts but for
// where it goes, node_modules/.walks, which walks/lib/mock.mjs serves.
// Ported from FrameFairy's frontend/preview/bridge.config.ts. `make walks`
// builds it with NODE_ENV=development, so Svelte's checks for
// development stay in, and a walk sees what they throw, as it did from
// Vite's development server. It is not minified, so what the page
// throws reads as the code.
import { defineConfig, mergeConfig } from 'vite'
import { fileURLToPath } from 'node:url'
import app from '../../vite.config.ts'

export const outDir = fileURLToPath(new URL('../../node_modules/.walks', import.meta.url))

export default defineConfig(async (env) =>
  mergeConfig(await app(env), { build: { outDir, emptyOutDir: true, minify: false } }),
)
