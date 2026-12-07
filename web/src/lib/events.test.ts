import { expect, test } from 'vitest'

// Every file of the window, as text.
const sources = import.meta.glob<string>('/src/**/*.{ts,svelte}', { query: '?raw', import: 'default', eager: true })

// Every listener in the window goes by a name from events.ts, never one
// written out where it listens, so it is one the app sends.
// TestTheWindowHearsWhatTheAppSends in cmd/speakertrail-app holds that
// list to the app's (#109).
test('the window listens for events by their names in events.ts', () => {
  expect(Object.keys(sources).length).toBeGreaterThan(20)
  const written: string[] = []
  for (const [path, text] of Object.entries(sources)) {
    text.split('\n').forEach((line, i) => {
      if (/Events\.On\(\s*['"`]/.test(line)) written.push(`${path}:${i + 1}`)
    })
  }
  expect(written).toEqual([])
})
