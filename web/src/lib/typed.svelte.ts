// The text of a field that saves by itself: a person's notes, their first
// message, a setting, where LinkedIn opens. It saves when the field lets
// go of the caret, when the field goes away, and before the app quits.
//
// What was typed always stays. A save puts nothing in the field but what
// it sent, a refusal leaves what was typed with the reason beside it,
// and what the app holds by then never takes the place of words not
// saved yet. Each field had its own way before, and each lost words in
// another: a first message typed on while it saved went back to what was
// sent, a setting the app refused went back to the old one, and a note
// was saved on whoever was open by the time it was sent.
//
// write sends the text and gives what the app holds then. It is made
// where the field is, so it names the person or the setting the field was
// for, not the one on screen when it runs.

import { onDestroy } from 'svelte'

import { errorText } from './problem.svelte'
import { toast } from './toast.svelte'

export type TypedField = {
  write: (text: string) => Promise<string>
  // The app did not take it, in its words.
  refused: (e: unknown) => void
  // What it said before goes away, as something is typed or saved.
  clear?: () => void
  // What the field is, for a save that failed once the field was gone,
  // like "The note on Lea".
  what: () => string
  // What it is part of, for whoever opens that again, see settled.
  of?: string
}

export class Typed {
  // What the field holds, and what the app does.
  text = $state('')
  saved = $state('')
  state = $state<'idle' | 'saving' | 'saved' | 'error'>('idle')
  private sending: Promise<boolean> | null = null
  private gone = false

  constructor(saved: string, private on: TypedField) {
    this.text = this.saved = saved
    // The field going saves it: WebKit tells a field that is taken off
    // the page nothing, so a link dropped on the window while Tim typed
    // took the note with it.
    onDestroy(() => {
      this.gone = true
      void this.save()
    })
  }

  // hold takes what the app holds now, an Undo above all. Words not
  // saved yet stay.
  hold(text: string) {
    if (this.text === this.saved) this.text = text
    this.saved = text
    if (this.state !== 'saving') this.state = 'idle'
  }

  // put is hold for text that takes the place of what is there, like a
  // draft the app wrote.
  put(text: string) {
    this.text = this.saved = text
    this.state = 'idle'
  }

  // typed hears of every change in the field.
  typed() {
    this.state = 'idle'
    this.on.clear?.()
  }

  // save sends what the field holds, after a save on its way, so two
  // never cross. It says whether the app holds it.
  save = (): Promise<boolean> => {
    if (!this.sending && this.text === this.saved) return Promise.resolve(true)
    const all = this.next()
    underWay(all, this.on.of)
    return all
  }

  private async next(): Promise<boolean> {
    while (this.sending) await this.sending
    if (this.text === this.saved) return true
    this.sending = this.send(this.text)
    const kept = await this.sending
    this.sending = null
    return kept
  }

  private async send(text: string): Promise<boolean> {
    this.state = 'saving'
    this.on.clear?.()
    try {
      this.saved = await this.on.write(text)
      // Typed on meanwhile, the field keeps it, and it saves next.
      if (this.text === text) {
        this.text = this.saved
        this.state = 'saved'
      }
      return true
    } catch (e) {
      this.state = 'error'
      this.on.refused(e)
      // With the field gone there is nowhere else to say it.
      if (this.gone) toast.show(`${this.on.what()} was not saved. ${errorText(e)}`, 'bad', null, true)
      return false
    }
  }
}

// What is being saved, or written down after a dictation, by what it is
// part of.
const going = new Map<Promise<unknown>, string | undefined>()

export function underWay(work: Promise<unknown>, of?: string) {
  going.set(work, of)
  const done = () => void going.delete(work)
  work.then(done, done)
}

// settled waits until nothing of what is given is under way, or nothing
// at all, and is null when nothing is. A person closed while their last
// words were still being written down, and opened again, is read once
// they are in.
export function settled(of?: string): Promise<void> | null {
  const left = () => [...going].filter(([, o]) => of === undefined || o === of).map(([work]) => work)
  if (!left().length) return null
  return (async () => {
    for (let works = left(); works.length; works = left()) await Promise.allSettled(works)
  })()
}

// What has to end before the app quits, a dictation above all.
const enders = new Set<() => void>()

export function endsOnQuit(end: () => void): () => void {
  enders.add(end)
  return () => enders.delete(end)
}

// letGo ends what is typed and dictated on the page and waits until the
// app has it, before it quits, see App.svelte.
export async function letGo(): Promise<void> {
  for (const end of [...enders]) end()
  const on = document.activeElement
  if (on instanceof HTMLElement) on.blur()
  await settled()
}
