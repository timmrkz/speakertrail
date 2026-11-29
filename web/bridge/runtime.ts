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

// How many times the interface has been told something of each name, and
// the last thing of each name, for a walk to read.
const heard: Record<string, number> = {}
const last: Record<string, unknown> = {}
const walk = window as unknown as {
  __heard: Record<string, number>
  __last: Record<string, unknown>
  __listening: Promise<void>
}
walk.__heard = heard
walk.__last = last
// Settled once the page hears the Go side, so a walk acts only once
// nothing the Go side tells it can be missed.
let opened = () => {}
walk.__listening = new Promise<void>((done) => (opened = done))

const source = new EventSource('/bridge/events')
source.onopen = () => opened()
source.onmessage = (message) => {
  const { name, data } = JSON.parse(message.data) as { name: string; data: unknown }
  heard[name] = (heard[name] ?? 0) + 1
  last[name] = data
  for (const fn of listeners.get(name) ?? []) fn({ name, data })
  dispatchEvent(new CustomEvent('bridge-heard', { detail: name }))
}

export const Events = {
  On(name: string, fn: Listener): () => void {
    let set = listeners.get(name)
    if (!set) listeners.set(name, (set = new Set()))
    set.add(fn)
    return () => set.delete(fn)
  },
}
