// Temporary, taken out again before the review: proves in CI that a walk
// that fails, and one that hangs, leave their traces (#229).
import { url } from '../lib/bridge.mjs'
import { end, walk } from '../lib/walk.mjs'
await walk('It hangs on purpose', async (page) => {
  await page.goto(`${url}/app/people`)
  await page.locator('main .prow').first().waitFor()
  await page.evaluate(() => new Promise(() => {}))
})
await end()
