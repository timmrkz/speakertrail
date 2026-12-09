import { expect, test } from 'vitest'

import * as SpeakerTrail from '../../bindings/github.com/timmrkz/speakertrail/cmd/speakertrail-app/speakertrail'

// Every file of the window, as text.
const sources = import.meta.glob<string>('/src/**/*.{ts,svelte}', { query: '?raw', import: 'default', eager: true })

// Wails binds every exported method of the service, those of the embedded
// api.API among them, and the generator writes each into the bindings.
// One the window never calls is a way in nobody meant, and a method for
// Go's own use belongs unexported. Whether a call names a method that
// exists, with the arguments it takes, the types check, since the window
// calls the generated functions themselves.
test('the window calls every method Go binds', () => {
  const methods = Object.keys(SpeakerTrail)
  expect(methods.length).toBeGreaterThan(20)
  const text = Object.entries(sources)
    .filter(([path]) => !path.endsWith('.test.ts'))
    .map(([, t]) => t)
    .join('\n')
  const uncalled = methods.filter((m) => !new RegExp(`\\bapi\\s*\\.${m}\\b`).test(text))
  expect(uncalled).toEqual([])
})
