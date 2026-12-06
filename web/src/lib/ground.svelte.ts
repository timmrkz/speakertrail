// Tells the window the light or dark the page shows, so its own colour,
// which shows wherever the page has not painted yet, is the page's
// ground. That is a strip along an edge while it is dragged, and without
// it what is behind the window showed through, brown in Tim's recording
// of 6 December 2026. See ground.go.
//
// Only the page knows which it shows: the Mac's own, or one picked in
// Settings, see lib/theme.svelte.ts.
import { api } from './api'
import { theme } from './theme.svelte'

// What each window was told last, so the same is never told twice. It
// outlives one follow, which a change of theme ends and starts again.
const told: Record<'app' | 'report', boolean | undefined> = { app: undefined, report: undefined }

// followGround tells the window now and whenever the Mac changes between light
// and dark, and gives what stops it. Called in an $effect, it is called
// again whenever the theme picked in Settings changes, since it reads it.
export function followGround(window: 'app' | 'report' = 'app'): () => void {
  const choice = theme.choice
  const mac = matchMedia('(prefers-color-scheme: dark)')
  const tell = () => {
    const dark = choice === 'dark' || (choice === 'system' && mac.matches)
    if (told[window] === dark) return
    told[window] = dark
    // Told again on the next change if this one did not arrive.
    api.ground(window, dark).catch(() => (told[window] = undefined))
  }
  tell()
  mac.addEventListener('change', tell)
  return () => mac.removeEventListener('change', tell)
}
