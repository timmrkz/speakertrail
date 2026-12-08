import { defineConfig, loadEnv, type Plugin, type PluginOption } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// Go embeds dist/ and needs at least one file there, even before a build.
// The build empties dist/, so it writes the empty .keep file again.
function keepFile(): Plugin {
  return {
    name: 'speakertrail-keep-file',
    apply: 'build',
    generateBundle() {
      this.emitFile({ type: 'asset', fileName: '.keep', source: '' })
    },
  }
}

// In the Docker toolbox the dev server listens beyond the container.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', '')
  const plugins: PluginOption[] = [svelte(), keepFile()]
  const host = env.SPEAKERTRAIL_IN_DOCKER === '1' ? '0.0.0.0' : undefined
  return {
    plugins,
    server: { host, port: 5173, strictPort: true },
    build: { outDir: 'dist', emptyOutDir: true, target: 'es2022' },
  }
})
