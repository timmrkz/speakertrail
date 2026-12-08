import { expect, test } from 'vitest'

// Every file of the window, as text.
const sources = import.meta.glob<string>('/src/**/*.{ts,svelte}', { query: '?raw', import: 'default', eager: true })

// Every listener in the window goes through api.ts, where each event is
// heard by its name with what it carries. The Go tests hold those names
// and types to events.go, see TestEveryEventIsHeardAndEveryHeardEventIsSent
// and TestTheInterfaceReadsTheFieldsGoSends in cmd/speakertrail-app, so a
// listener never waits for a name the app does not send, nor reads a
// field it does not send (#109).
test('the window listens for events only through api.ts', () => {
  expect(Object.keys(sources).length).toBeGreaterThan(20)
  const elsewhere: string[] = []
  for (const [path, text] of Object.entries(sources)) {
    if (path === '/src/lib/api.ts' || path.endsWith('.test.ts')) continue
    text.split('\n').forEach((line, i) => {
      if (/Events\.On\(/.test(line)) elsewhere.push(`${path}:${i + 1}`)
    })
  }
  expect(elsewhere).toEqual([])
})
