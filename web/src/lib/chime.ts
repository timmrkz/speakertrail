// The two sounds of dictation: one when the microphone is open and what
// is said is written down, one when it stops. Tim asked for them, so a
// person who talks while looking at the app hears that they are
// heard without looking at the report window. Ported from FrameFairy.
//
// Every dictation people know does it this way. macOS Dictation, Siri and
// the Google Assistant play two short notes going up when they start to
// listen and the same two going down when they stop, so the pair is read
// as on and off without having been learnt. These are two soft sine notes
// a fifth apart, short and quiet, made here rather than played from a
// file, so nothing ships with the app for them.

import { said } from './said'

// The notes, in Hz: E5 and B5.
const LOW = 659.26
const HIGH = 987.77
// How long each note sounds, and how long after the first the second
// starts, in seconds.
const NOTE = 0.11
const NEXT = 0.075
// How loud, as a gain: quiet beside a voice, and a tone the speech model
// writes nothing down for if the microphone hears it.
const LOUD = 0.12
// How loud the stop sound is when dictation stopped by itself, about 10
// dB above LOUD. The person did not press Stop and may be talking, and
// on 21 November 2026 Tim did not hear the quiet one over his voice,
// issue #95. The microphone is closed by then, so nothing writes it down.
const ALONE = 0.4
// How long a note takes to reach LOUD, in seconds, and the gain it falls
// to by its end.
const RISE = 0.008
const QUIET = 0.0001

let context: AudioContext | null = null
// Counts every wake and every sound, so the rest after the stop sound is
// skipped when a dictation started meanwhile.
let played = 0
// Whether the start sound played and the stop sound has not.
let on = false

// wake readies the sound while the hand is still on the button: a webview
// lets sound start only from a click or a key, and the microphone opens
// after the click has passed.
export function wake() {
  played++
  try {
    context ??= new AudioContext()
    if (context.state === 'suspended') context.resume().catch(() => {})
  } catch (e) {
    said(`dictation: no sound, ${e}`, { level: 'warn' })
  }
}

// chime plays the notes going up for on and going down for off, and off
// only after an on, so a microphone that never opened makes no sound. Off
// lets the sound rest again once the notes have sounded, so nothing holds
// the speakers between two dictations. alone says dictation stopped by
// itself rather than by the person's hand, and the stop sound is then
// louder, see ALONE.
//
// A sound that rests, suspended, or that WebKit interrupted, plays
// nothing until it runs again, so it is woken first, and the log says
// how it found it. When a long recording stopped by itself the log said
// the stop sound played and Tim heard nothing, and whether the sound
// rested then was not known, issue #95.
//
// The pair is one sound, made whole before it plays and started once, so
// the second note follows the first however late the window gets to it.
// Two notes each started at a moment of their own, a hundredth of a
// second ahead, played nothing in a window that got to them after their
// end, #654, which chime.test.ts holds.
export function chime(how: 'on' | 'off', { alone = false } = {}): Promise<void> | undefined {
  if (!context || (how === 'on') === on) return undefined
  on = how === 'on'
  const c = context
  const state = c.state as string
  alone &&= how === 'off'
  const sound = c.createBufferSource()
  sound.buffer = pair(c, how === 'on' ? [LOW, HIGH] : [HIGH, LOW], alone ? ALONE : LOUD)
  sound.connect(c.destination)
  const was = ++played
  if (how === 'off') sound.onended = () => was === played && c.suspend().catch(() => {})
  sound.start()
  const line = `dictation: the ${how === 'on' ? 'start' : 'stop'} sound played${alone ? ' louder, as dictation stopped by itself' : ''}`
  if (state === 'running') {
    said(line)
    return undefined
  }
  // Said once the sound answered, since WebKit may refuse to wake it
  // without a click. The promise is the line said, for the tests.
  return c.resume().then(
    () => said(`${line}, the sound was ${state} and is ${c.state as string} now`, { level: 'warn' }),
    (e) => said(`${line}, the sound was ${state} and could not be woken, ${e}`, { level: 'warn' }),
  )
}

// pair writes the two notes into one sound, the second NEXT after the
// first, each rising softly to top and falling long, so it rings rather
// than clicks.
function pair(c: AudioContext, notes: number[], top: number): AudioBuffer {
  const rate = c.sampleRate
  const sound = c.createBuffer(1, Math.ceil((NEXT + NOTE) * rate), rate)
  const d = sound.getChannelData(0)
  notes.forEach((f, n) => {
    const from = Math.round(n * NEXT * rate)
    for (let i = 0; i < NOTE * rate && from + i < d.length; i++) {
      const t = i / rate
      const loud = t < RISE ? (top * t) / RISE : top * (QUIET / top) ** ((t - RISE) / (NOTE - RISE))
      d[from + i] += loud * Math.sin(2 * Math.PI * f * t)
    }
  })
  return sound
}
