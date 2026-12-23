// Where the app's updates stand, read in two places: the Updates page,
// which says it in words, and Updates in the sidebar, which wears a dot
// for it. Both read the one state kept here, so the sidebar never says
// less than the page, or something else. Ported from FrameFairy: the app
// sends where things stand as an event, updates, whenever it changes, and
// the page calls Updates only when it starts and after a click. Where
// things stand, the line, the sidebar's dot and the channel list's names,
// is the app's to say, unlike FrameFairy (Tim, 7 December 2026, #109).
// See docs/UPDATES.md.

import { api, onUpdates, type UpdateMode, type UpdateStanding, type UpdateState } from './api'
import { fmtElapsed, fmtLeft } from './format'

// A check that finds nothing is over in a tenth of a second, which is a
// flash nobody can read. So looking is shown for at least this long.
const LOOK_AT_LEAST = 1400

// A time the app sent, in milliseconds, or NaN for none. Go's zero time
// is the year 1, and is left out of what the app sends.
function instant(time: string | undefined): number {
  const at = time ? Date.parse(time) : NaN
  return isFinite(at) && at >= Date.UTC(2000, 0, 1) ? at : NaN
}

// The hour and minute of at, as the clock on the Mac shows them.
function clock(at: number): string {
  const t = new Date(at)
  return `${String(t.getHours()).padStart(2, '0')}:${String(t.getMinutes()).padStart(2, '0')}`
}

// The line under the build, as the app says it, with the times it gives
// said as long ago as they are now: when the newest commit was built,
// while it waits to be signed, how long a build on this Mac has run and
// about how long is left, and when the app last checked. Where
// things stand, and which times count, is the app's, see
// cmd/speakertrail-app/updatestanding.go. How long ago a time was goes on
// changing, so that alone is said here. working says a run goes, which
// Relaunch waits for.
export function line(st: UpdateStanding | undefined, how: { working?: boolean; now?: number } = {}): { mark: string; head: string; more: string } {
  if (!st) return { mark: '', head: '', more: '' }
  const now = how.now ?? Date.now()
  let more = how.working && st.waiting ? st.waiting : st.more
  const built = instant(st.built)
  if (!isNaN(built)) {
    const minutes = Math.floor((now - built) / 60_000)
    more += minutes < 1 ? ' Built just now.' : ` Built at ${clock(built)}, ${minutes} min ago.`
  }
  const began = instant(st.began)
  if (!isNaN(began)) {
    // Measured from the build before. Past that there is nothing left to
    // say but how long it has run.
    const left = st.took ? (st.took - (now - began)) / 1000 : 0
    const said = !st.took ? ', measuring the time left' : left > 0 ? `, ${fmtLeft(left)}` : ''
    more += ` ${fmtElapsed(now - began)} so far${said}.`
  }
  const checked = instant(st.checked)
  if (!isNaN(checked)) more += now - checked < 60_000 ? ' Checked just now.' : ` Checked at ${clock(checked)}.`
  return { mark: st.mark, head: st.head, more: more.trim() }
}

// How far a build on this Mac is, from how long the one before took, 0 to
// 1, or -1 when none was measured or it takes longer than that one.
export function builtShare(st: UpdateStanding | undefined, now = Date.now()): number {
  const began = instant(st?.began)
  const share = st?.took ? (now - began) / st.took : -1
  return share >= 0 && share < 1 ? share : -1
}

export class Updates {
  // What is on screen, which trails what the app last said while a check
  // is held.
  shown = $state<UpdateState | null>(null)
  #latest: UpdateState | null = null
  #lookingSince = 0
  #held: ReturnType<typeof setTimeout> | undefined
  // Events heard so far, so an answer to an asking that an event came
  // after is known to be the older of the two.
  #told = 0

  // Check pressed, and the channel or the way picked, until the app answers. The
  // answer, where things stand, replaces them (#108).
  checking = $state(false)
  picking = $state('')
  // The way updates come that was picked, until the app answers.
  turning = $state<UpdateMode | null>(null)

  // Takes what the app said, unless something newer was heard already:
  // an answer can come after an event the app sent later.
  heard(u: UpdateState) {
    if (this.#latest && u.seq < this.#latest.seq) return
    this.#latest = u
    if (u.phase === 'checking') {
      if (this.shown?.phase !== 'checking') this.#lookingSince = Date.now()
      clearTimeout(this.#held)
      this.shown = u
      return
    }
    // Only the looking is held. Everything else the answer brings, the
    // channel list above all, is shown at once.
    const left = LOOK_AT_LEAST - (Date.now() - this.#lookingSince)
    if (this.shown?.phase === 'checking' && left > 0) {
      clearTimeout(this.#held)
      this.shown = { ...u, phase: 'checking', standing: this.shown.standing }
      this.#held = setTimeout(() => this.#latest && (this.shown = this.#latest), left)
      return
    }
    this.shown = u
  }

  // Check, answered with where things stand. Says what went wrong, or
  // nothing.
  async check(): Promise<string> {
    this.checking = true
    try {
      this.heard(await api.CheckForUpdates())
      return ''
    } catch (e) {
      return e instanceof Error ? e.message : 'Something went wrong'
    } finally {
      this.checking = false
    }
  }

  // Follows a channel, answered with where things stand for it. Should
  // the app say no, what it follows is asked for again.
  async follow(channel: string): Promise<string> {
    this.picking = channel
    try {
      this.heard(await api.FollowChannel(channel))
      return ''
    } catch (e) {
      this.ask()
      return e instanceof Error ? e.message : 'Something went wrong'
    } finally {
      this.picking = ''
    }
  }

  // Turns to the other way updates come, answered with where things stand.
  async turn(mode: UpdateMode): Promise<string> {
    if (this.turning !== null) return ''
    this.turning = mode
    try {
      this.heard(await api.SetUpdateMode(mode))
      return ''
    } catch (e) {
      return e instanceof Error ? e.message : 'Something went wrong'
    } finally {
      this.turning = null
    }
  }

  // Asks the app where things stand. Asking also reads the channel list,
  // and what that read found is sent as an event, which can arrive before
  // the answer to the asking does. The answer is then the older of the
  // two, so it only counts while no event has come since it was asked.
  ask() {
    const at = this.#told
    api
      .Updates()
      .then((u) => this.#told === at && this.heard(u))
      .catch(() => {})
  }

  // Listens from the start of the workspace until it closes.
  listen(): () => void {
    const off = onUpdates((u) => {
      this.#told++
      this.heard(u)
    })
    this.ask()
    return () => {
      off()
      clearTimeout(this.#held)
    }
  }
}

export const updates = new Updates()
