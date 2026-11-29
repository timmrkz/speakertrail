// Builds the interface against the real Go side, through the bridge in
// cmd/speakertrail-app/bridge_test.go: the same as vite.config.ts but for
// the Wails runtime, which is bridge/runtime.ts here, and where it goes,
// node_modules/.bridge, out of the repository and of walks/. Ported from
// FrameFairy's frontend/preview/bridge.config.ts. See The bridge in
// docs/INTERFACE.md.
import { defineConfig, mergeConfig, type UserConfig } from 'vite'
import { fileURLToPath } from 'node:url'
import app from '../vite.config.ts'

const here = (path: string) => fileURLToPath(new URL(path, import.meta.url))

export default defineConfig(async (env) =>
  mergeConfig(await (app as (e: typeof env) => Promise<UserConfig>)(env), {
    resolve: { alias: { '@wailsio/runtime': here('./runtime.ts') } },
    build: { outDir: here('../node_modules/.bridge'), emptyOutDir: true },
  }),
)
