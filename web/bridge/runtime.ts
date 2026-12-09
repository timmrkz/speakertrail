// Takes the place of the Wails runtime when the interface runs against
// the real Go side through the bridge, see
// cmd/speakertrail-app/bridge_test.go. A call is a POST to
// /bridge/call/<Method>, and what the Go side tells the interface comes as server-sent events on
// /bridge/events. Nothing here knows what any call or event means, that
// is the Go side's, which is the point of it. Ported from FrameFairy's
// frontend/preview/wails-bridge.ts.

// @ts-expect-error: the package keeps the types of create.js apart, in types/
import * as made from '../node_modules/@wailsio/runtime/dist/create.js'
import type * as Made from '../node_modules/@wailsio/runtime/types/create'
import { CancellablePromise } from '@wailsio/runtime/cancellable'

// What the generated bindings take from the runtime besides calls and
// events, the real ones: how an answer and an event's data are made into
// the generator's types, which web/bindings/events registers by event
// name in Create.Events, and the promise a call hands back.
export const Create = made as typeof Made
export { CancellablePromise }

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
  // Made into the generator's type, as the real runtime does.
  const make = (Create.Events as Record<string, (d: unknown) => unknown>)[name]
  const made = make ? make(data) : data
  for (const fn of listeners.get(name) ?? []) fn({ name, data: made })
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

// A call that failed, as Wails' runtime rejects one: the message, and
// what Go's error marshalled to as its cause, see api.Failure.
class RuntimeError extends Error {
  constructor(message: string, cause: unknown) {
    super(message)
    this.name = 'RuntimeError'
    this.cause = cause
  }
}

// The method a call names is in its path too, which FrameFairy's bridge
// does not do, so a walk waits for, holds or counts the calls of one
// method by their path, as it did each request when the window asked
// over HTTP, see walks/lib/settled.mjs.
export const Call = {
  ByName(name: string, ...args: unknown[]): CancellablePromise<unknown> {
    return CancellablePromise.resolve(byName(name, ...args))
  },
}

async function byName(name: string, ...args: unknown[]): Promise<unknown> {
  const answer = await fetch(`/bridge/call/${name.split('.').pop()}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, args }),
  })
  const body = await answer.text()
  if (!answer.ok) {
    let failed: { message?: string; cause?: unknown } = {}
    try {
      failed = JSON.parse(body)
    } catch {
      failed = { message: body.trim() }
    }
    throw new RuntimeError(failed.message ?? body.trim(), failed.cause)
  }
  return body ? JSON.parse(body) : null
}

// window.__call(method, ...args) calls the app's service as the
// interface does, for a walk that reads what the app has without a
// screen, like a person's notes.
;(window as unknown as { __call: (method: string, ...args: unknown[]) => Promise<unknown> }).__call = (method, ...args) =>
  Call.ByName(`main.SpeakerTrail.${method}`, ...args)
