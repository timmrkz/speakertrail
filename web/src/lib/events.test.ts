import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test } from 'vitest'

// Every listener in the window goes by a name from events.ts, never one
// written out where it listens, so it is one the app sends.
// TestTheWindowHearsWhatTheAppSends in cmd/speakertrail-app holds that
// list to the app's (#109).
test('the window listens for events by their names in events.ts', () => {
  const written: string[] = []
  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const path = join(dir, name)
      if (statSync(path).isDirectory()) walk(path)
      else if (/\.(ts|svelte)$/.test(name)) {
        readFileSync(path, 'utf8').split('\n').forEach((line, i) => {
          if (/Events\.On\(\s*['"`]/.test(line)) written.push(`${path}:${i + 1}`)
        })
      }
    }
  }
  walk('src')
  expect(written).toEqual([])
})
