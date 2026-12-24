// Dictate in a field of text: the words appear in the field while they
// are said, where the cursor was, and the last of them change as more is
// heard until a pause settles them. They can be corrected while the
// person talks on. Enter, Escape or the button keeps all of it, written
// in as one step Cmd+Z takes back. Escape removed it once, on claude.ai,
// and Tim lost a long report in FrameFairy to an Escape meant for the
// app, with no Cmd+Z to bring it back. On a Mac, Escape ends Dictation
// and keeps what was said. The Go side records, plays the start and the
// stop sound and writes down, see listen.go and chime.go.
//
// Report a Problem had it alone, and the notes on a person have it too
// since Tim asked to dictate them (4 December 2026), so it is one piece
// both use, with DictateButton.svelte for its microphone. The field is a
// textarea, and the browser draws its cursor, moves it and scrolls it, as
// in every text field. What the dictation does to the text is worked out
// in lib/dictating.ts, in letters and numbers, and written into the field
// where it changed.
import { api, onDictation, onLoudness, type Dictation } from './api'
import { caretBox } from './caret'
import { changed, Dictating, edit, type Ask, type Span } from './dictating'
import { revealed } from './reveal'
import { endsOnQuit, underWay } from './typed.svelte'

// The field's undo, which keeps a dictation as one step, see lib/undo.ts.
// wrote hears of text the dictation put in, which is no step.
export type DictateSteps = {
  begin(): void
  moved(at: number, to: number, length: number): void
  end(before: string, now: string): void
  wrote?(): void
}

export type DictateField = {
  // The field, or nothing once it is off the page. The last words of a
  // dictation are still written into it then, so whoever is told of the
  // text is given the field.
  field: () => HTMLTextAreaElement | null | undefined
  steps: (field: HTMLTextAreaElement) => DictateSteps
  // The field's text changed, by what was said or by Undo.
  changed: (field: HTMLTextAreaElement) => void
  // A dictation ended, with every word in the field.
  ended?: () => void
  // What went wrong, in a sentence.
  problem: (text: string) => void
  // A press of Dictate, before it listens.
  pressed?: () => void
  // Gives the focus back to the field when nothing has it.
  home: () => void
  // What the field is part of, for whoever opens that again, see settled
  // in lib/typed.svelte.ts.
  of?: string
}

const sentence = (e: unknown) => {
  const said = e instanceof Error ? e.message : String(e)
  return said.charAt(0).toUpperCase() + said.slice(1)
}

export class Dictate {
  listening = $state(false)
  // The last words are being written down after Stop.
  hearing = $state(false)
  // How loud the microphone is, which the button moves with, why the last
  // recording stopped by itself, and why the microphone hears nothing,
  // while it records.
  loud = $state(0)
  note = $state('')
  unheard = $state('')

  // The last words of a dictation being written down, which Report
  // waits for, so Tab and Enter right after Enter make a report with
  // them in it.
  writing: Promise<void> = Promise.resolve()
  // The recording in hand, and how many times the Go side was told to
  // settle or cut what it is hearing, see tell.
  private recording = 0
  private asked = 0
  // Which press of Dictate is the latest, and the last recording this
  // page finished with. While the Mac asks for the microphone, Stop
  // answers before Listen does, so a press of Dictate can still be
  // waiting when the next one is made. Only the latest press takes
  // Listen's answer, and nothing from a finished recording is taken
  // while the next one has no number yet, whoever's field it was in: the
  // next person's notes can be dictated while the last one's words are
  // still written down.
  private presses = 0
  private static past = 0
  // The asks to settle or cut go to the Go side one at a time, in the
  // order they were made, and stopping waits for them. Each request runs
  // on a goroutine of its own there, so two Shift+Enters in quick
  // succession could arrive the other way round.
  private told: Promise<unknown> = Promise.resolve()
  // The dictation in the field, while there is one, and the pieces the
  // Go side last said it has written down.
  private dictation: Dictating | null = null
  private pieces: string[] = []
  // A letter being put together from more than one key, like ä on a
  // German keyboard. What the Go side says meanwhile waits for it, since
  // a change to the text would end it.
  composing = false
  private waited: Dictation | null = null
  // The text as it was when the dictation in hand began.
  private began = ''
  private redrawing = false

  constructor(private on: DictateField) {}

  // The field a dictation is in stays its field once it is off the page.
  // Opening the next person while the last words were written down took
  // it away, and those words with it.
  private held: HTMLTextAreaElement | undefined
  private get field(): HTMLTextAreaElement {
    return this.on.field() ?? this.held!
  }

  private ask(call: () => Promise<unknown>) {
    this.told = this.told.then(call).catch(() => {})
  }

  // The selection in the field, from where it starts to where it ends.
  selection = (): Span => [this.field.selectionStart, this.field.selectionEnd]

  // The end of the selection that moves, where the cursor is drawn.
  head = () => (this.field.selectionDirection === 'backward' ? this.field.selectionStart : this.field.selectionEnd)

  // reveal scrolls the field the least that shows the line of letter at,
  // or lines lines under it, with the padding round it, from where the
  // field was at top, see lib/reveal.ts. The page does it before the
  // browser would, so the browser finds the cursor in view and scrolls
  // nothing itself: WebKit on a Mac puts a cursor out of view in the
  // middle of the field.
  reveal(at: number, top = this.field.scrollTop, lines = 0) {
    this.scroll(this.place(at, top, lines), top)
  }

  // place is where reveal would put the field's top, and top itself when
  // that line is in view already.
  place(at: number, top = this.field.scrollTop, lines = 0): number {
    const field = this.field
    const cs = getComputedStyle(field)
    const line = parseFloat(cs.lineHeight)
    const [over, under] = caretBox(field, at)
    const f = { top, height: field.clientHeight, end: field.scrollHeight, pad: parseFloat(cs.paddingTop), foot: parseFloat(cs.paddingBottom), line }
    return revealed(f, over + lines * line, under + lines * line)
  }

  // scroll puts the field's top at top, and has WebKit draw the cursor
  // again. WebKit draws it again only where its place on the screen
  // changed, so a cursor that moved a line while the field scrolled by
  // the same line stayed drawn on the line it left. The cursor's colour
  // said another way has the field drawn again, once a frame.
  scroll(top: number, from = this.field.scrollTop) {
    const field = this.field
    if (top !== field.scrollTop) field.scrollTop = top
    if (top === from || this.redrawing) return
    this.redrawing = true
    field.style.caretColor = field.style.caretColor ? '' : 'currentcolor'
    requestAnimationFrame(() => (this.redrawing = false))
  }

  // show writes the dictation's text into the field where it changed, and
  // puts the selection where it is now. The field follows the words at
  // its end the way a terminal follows its output: while its last line
  // is in view, it keeps it in view as the words come. Scrolled up, it
  // stays where it was put. setRangeText forgets which way a selection
  // runs, so it is read first.
  private show(d: Dictating, sel: Span) {
    const field = this.field
    if (!field.isConnected) {
      field.value = d.text
      return
    }
    const cs = getComputedStyle(field)
    const follow = field.scrollHeight - field.clientHeight - field.scrollTop <= parseFloat(cs.paddingBottom) + parseFloat(cs.lineHeight) / 2
    const top = field.scrollTop
    const seen = this.place(this.head()) === top
    const dir = field.selectionDirection
    if (field.value !== d.text) {
      const [a, b, put] = changed(field.value, d.text)
      field.setRangeText(put, a, b)
      this.on.steps(field).wrote?.()
    }
    if (field.selectionStart !== sel[0] || field.selectionEnd !== sel[1] || field.selectionDirection !== dir) field.setSelectionRange(sel[0], sel[1], dir)
    if (follow && d.end === d.text.length) this.scroll(this.place(d.end), top)
    else if (seen && sel[0] === d.end && sel[1] === d.end) this.reveal(d.end, top)
  }

  // tell passes on to the Go side what the person did to the words still
  // being heard, and what it says until it has taken that in is passed
  // over, since it would show those words a second time.
  private tell(a: Ask | null) {
    if (!a || !this.recording) return
    const r = this.recording
    this.asked++
    if ('cut' in a) this.ask(() => api.BreakListening(r, a.cut))
    else this.ask(() => api.SettleListening(r, a.settle, a.words))
  }

  // take shows what the Go side says: what it has written down and what it
  // is still hearing. A cursor put in the words being heard, by a click or
  // a key, settles them first, so they are not changed under it.
  private take(m: Dictation) {
    const d = this.dictation
    if (!d) return
    if (this.composing) return void (this.waited = m)
    this.pieces = m.said ?? []
    const before = this.selection()
    if (d.inside(before)) return this.tell(d.settle())
    const sel = d.hear(this.pieces, m.hearing, before)
    const steps = this.on.steps(this.field)
    for (const [a, b, n] of d.moves.splice(0)) steps.moved(a, b, n)
    this.show(d, sel)
    this.on.changed(this.field)
  }

  // compose is the start of a letter put together from more than one
  // key, and composed its end, which shows what the Go side said
  // meanwhile.
  compose = () => {
    this.composing = true
  }
  composed = () => {
    this.composing = false
    const m = this.waited
    this.waited = null
    if (m) this.take(m)
  }

  // spacing hears a key in the field before the browser makes the edit:
  // a word typed right after a word that was said gets a space in front
  // of it, as the letter is typed, so the two are one step.
  spacing(e: InputEvent) {
    if (!this.dictation || e.isComposing || e.inputType !== 'insertText' || !e.data) return
    const put = this.dictation.typing(this.selection(), e.data)
    if (put === e.data) return
    e.preventDefault()
    document.execCommand('insertText', false, put)
  }

  // typed follows an edit the browser made in the field, by a key or by
  // Undo, and tells the dictation in hand of it. It gives the edit, from
  // was, the text before it: the dictation's, or else the one given.
  typed(fallback: string): { was: string; at: number; to: number; put: string } {
    const was = this.dictation?.text ?? fallback
    const [at, to, put] = edit(was, this.field.value, this.field.selectionEnd)
    this.follow(at, to, put)
    return { was, at, to, put }
  }

  // follow tells the dictation in hand of a change in the field, made by
  // a key or by Undo, and the Go side what it means for the words still
  // being heard, see edited in lib/dictating.ts.
  follow(a: number, b: number, put: string) {
    if (!this.dictation) return
    for (const x of this.dictation.edited(a, b, put, this.listening)) this.tell(x)
    this.dictation.moves.length = 0
  }

  // finish ends the dictation with every piece the speech model wrote
  // down, and the selection stays where the person has it. What was said,
  // with whatever was typed and corrected meanwhile, is one step Cmd+Z
  // takes back.
  private finish(said: string[]) {
    const d = this.dictation
    this.dictation = null
    this.waited = null
    if (!d) return this.on.changed(this.field)
    this.show(d, d.hear(said, '', this.selection(), true))
    const steps = this.on.steps(this.field)
    steps.end(this.began, d.text)
    steps.wrote?.()
    if (this.field.isConnected) this.on.home()
    this.on.changed(this.field)
    this.on.ended?.()
  }

  // follows hears the Go side while the page is open, and gives what
  // stops it.
  follows(): () => void {
    const loudness = onLoudness((n) => {
      if (this.listening && n.recording > Dictate.past && (!this.recording || n.recording === this.recording)) this.loud = n.level
    })
    const dictation = onDictation((d) => {
      if (!this.listening || d.recording <= Dictate.past || (this.recording && d.recording !== this.recording)) return
      if (d.error || d.ended) {
        if (d.error) this.on.problem(sentence(d.error))
        if (d.ended) this.note = sentence(d.ended) + '.'
        this.listening = false
        this.loud = 0
        this.finish(d.said ?? this.pieces)
        return
      }
      this.unheard = d.unheard ? sentence(d.unheard) : ''
      if ((d.asked ?? 0) < this.asked) return
      this.take(d)
    })
    // Quitting ends it with what was said, as Enter does.
    const quitting = endsOnQuit(() => void this.keep())
    return () => {
      loudness()
      dictation()
      quitting()
      // A recording is not left running behind another page. What was said
      // stays in the field it was said into, as after Enter.
      void this.keep()
    }
  }

  // press starts a dictation, or ends the one in hand, keeping what was
  // said.
  async press() {
    if (this.listening) return this.keep()
    this.on.pressed?.()
    this.note = ''
    this.unheard = ''
    this.listening = true
    this.recording = 0
    this.asked = 0
    this.pieces = []
    this.told = Promise.resolve()
    // What is said goes where the cursor is, or where it was when the
    // button was pressed, which a textarea keeps.
    const field = (this.held = this.field)
    const at = field.selectionEnd
    this.dictation = new Dictating(field.value, at)
    this.began = field.value
    this.on.steps(field).begin()
    field.focus({ preventScroll: true })
    field.setSelectionRange(at, at)
    const press = ++this.presses
    try {
      const r = await api.Listen()
      if (press !== this.presses) return
      // The microphone is open. The app plays the start sound once it
      // hears the room, see chime.go.
      this.recording = r
    } catch (e) {
      if (press !== this.presses) return
      this.listening = false
      this.finish([])
      this.on.problem(sentence(e))
    }
  }

  // keep stops listening and keeps everything that was said, the rest
  // written in once the speech model has it.
  async keep() {
    if (!this.listening) return
    this.listening = false
    this.loud = 0
    this.hearing = true
    Dictate.past = Math.max(Dictate.past, this.recording)
    let written = () => {}
    this.writing = new Promise((done) => (written = done))
    underWay(this.writing, this.on.of)
    try {
      await this.told
      // It may have stopped by itself just before, and then says why.
      const d = await api.StopListening()
      Dictate.past = Math.max(Dictate.past, d.recording)
      if (d.recording === this.recording) {
        this.pieces = d.said ?? this.pieces
        if (d.ended) this.note = sentence(d.ended) + '.'
      }
    } catch (e) {
      this.on.problem(sentence(e))
    } finally {
      this.finish(this.pieces)
      this.hearing = false
      written()
    }
  }

  // key hears every key while the page is open. Enter and Escape keep
  // what was said, the way the button does. Removing it is Cmd+Z after,
  // one step, so no key throws words away for good. While dictating Tab
  // does nothing: only Enter, Escape and the button end a dictation. It
  // says whether it took the key.
  key(e: KeyboardEvent): boolean {
    if (!this.listening) return false
    if (e.key === 'Tab' && !e.isComposing && !e.altKey && !e.metaKey && !e.ctrlKey) {
      e.preventDefault()
      return true
    }
    if (e.key === 'Enter' && !e.isComposing && !e.shiftKey && !e.altKey && !e.metaKey && !e.ctrlKey) {
      e.preventDefault()
      void this.keep()
      return true
    }
    if (e.key === 'Escape' && !e.isComposing) {
      e.preventDefault()
      e.stopPropagation()
      void this.keep()
      return true
    }
    return false
  }
}
