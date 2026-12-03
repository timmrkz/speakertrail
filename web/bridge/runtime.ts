// Takes the place of the Wails runtime when the interface runs against
// the real Go side through the bridge, see
// cmd/speakertrail-app/bridge_test.go. The interface asks the Go side over
// HTTP as it does in the app, so only what the Go side tells it comes
// another way: as server-sent events on /bridge/events. Nothing here knows
// what any event means, that is the Go side's, which is the point of it.
// Ported from FrameFairy's frontend/preview/wails-bridge.ts, which also
// carries its calls, since FrameFairy's interface calls Go through Wails.

type Listener = (ev: { name: string; data: unknown }) => void
const listeners = new Map<string, Set<Listener>>()

const walk = window as unknown as { __listening: Promise<void>; __heard: Record<string, number>; __said: Record<string, unknown> }
// Settled once the page hears the Go side, so a walk acts only once
// nothing the Go side tells it can be missed.
let opened = () => {}
walk.__listening = new Promise<void>((done) => (opened = done))

const source = new EventSource('/bridge/events')
source.onopen = () => opened()
// How many events of each name the page has heard and handed on, so a
// walk that has the Go side send one waits until the page took it.
// And what the last of each said, so a walk waits until the page took
// the one that says what it waits for, like a draft that failed.
walk.__heard = {}
walk.__said = {}
source.onmessage = (message) => {
  const { name, data } = JSON.parse(message.data) as { name: string; data: unknown }
  for (const fn of listeners.get(name) ?? []) fn({ name, data })
  walk.__heard[name] = (walk.__heard[name] ?? 0) + 1
  walk.__said[name] = data
}

export const Events = {
  On(name: string, fn: Listener): () => void {
    let set = listeners.get(name)
    if (!set) listeners.set(name, (set = new Set()))
    set.add(fn)
    return () => set.delete(fn)
  },
}
