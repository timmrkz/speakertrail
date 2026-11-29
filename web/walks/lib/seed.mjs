// Bundles the interface's dependencies once, into
// node_modules/.vite-walks/seed, before the walks start side by side.
// Each walk file's server then starts from a copy, see mock.mjs, rather
// than bundling them itself. `make walks` runs it first. It opens the app
// once in Chromium, the way a walk does, since Vite bundles what the
// page asks for.
import { chromium } from 'playwright'
import { url, server } from './mock.mjs'

const browser = await chromium.launch()
const page = await browser.newPage()
await page.goto(`${url}/app/people`)
await page.locator('header.titlebar').waitFor()
await browser.close()
await server.close()
