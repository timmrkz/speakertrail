<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { api, onReportDraft, onUndo, pictureUrl, type ReportDraft, type ReportPicture } from '../lib/api'
  import { asking, moveTab, typing } from '../lib/keys'
  import Removed from '../lib/components/Removed.svelte'
  import Busy from '../lib/components/Busy.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Info from '../lib/components/Info.svelte'
  import Confirm from '../lib/components/Confirm.svelte'
  import ProblemNote from '../lib/components/ProblemNote.svelte'
  import { Problem } from '../lib/problem.svelte'
  // A line in the app's log. said is the words being dictated here.
  import { said as log } from '../lib/said'
  import { Dictate } from '../lib/dictate.svelte'
  import DictateButton from '../lib/components/DictateButton.svelte'
  import { Undo } from '../lib/undo'
  import { landing } from '../lib/caret'
  import { afterRest } from '../lib/rest'

  // Report a Problem, in the window Bugs in the sidebar opens: what Tim
  // says happened, the pictures he attaches, and one button that puts it
  // on the Desktop with the app's log, as the one file he sends. The Go
  // side writes it and shows it in Finder, see report.go, bugs.go and
  // docs/LOGGING.md. What is written and attached is a draft the Go side
  // keeps until Report, so closing the window loses nothing. Ported from
  // FrameFairy's screens/Report.svelte, with its screen recordings, issue
  // #49, and the reasons it gives.

  let what = $state('')
  let making = $state(false)
  // Why a report could not be made, or pictures attached, lies over the
  // top of the field, where the report is (Tim, testing #60 on 22
  // November 2026, #72). Beside the buttons it wrapped over three lines
  // and stood where nothing else was about it, and a toast over the
  // window said it far from the report. It goes with the next press.
  const problem = new Problem()
  const oops = (text: string) => problem.say(text)

  // Dictate: the words appear in the field while they are said, where the
  // cursor was, see lib/dictate.svelte.ts. It is the same in the notes on
  // a person.
  let field: HTMLTextAreaElement
  const d = new Dictate({
    field: () => field,
    steps: () => steps,
    changed: () => read(),
    problem: oops,
    pressed: () => unclear(),
    home: () => home(),
  })

  const sentence = (e: unknown) => {
    const said = e instanceof Error ? e.message : String(e)
    return said.charAt(0).toUpperCase() + said.slice(1)
  }

  // The field's text, as it is sent.
  const read = () => {
    what = field.value
    keepText()
  }

  // The field is kept as it changes, a moment after the last change, and
  // at once when the window goes.
  let saving: ReturnType<typeof setTimeout> | null = null
  let loaded = false
  function keepText() {
    if (!loaded) return
    if (saving) clearTimeout(saving)
    saving = afterRest(saveNow, 300)
  }
  function saveNow() {
    if (saving) clearTimeout(saving)
    saving = null
    if (loaded) api.SaveReportText(what).catch(() => {})
  }

  // The pictures as the app says the draft holds them, in their order,
  // the removed ones too, marked, in their place (#108, #109). A picture
  // removed here keeps its place a moment, says so and offers itself
  // back, and then the grid closes over it: offered are those still
  // offering, by id. pressing is the picture whose bin or Put back was
  // pressed, until the app answers.
  let pictures = $state<ReportPicture[]>([])
  let attached = $state(0)
  let offered = $state<Record<string, true>>({})
  let pressing = $state('')
  let attaching = $state(false)
  const tiles = $derived(pictures.filter((p) => !p.removed || offered[p.id]).map((p) => ({ p, gone: !!p.removed })))

  // Whether there is nothing to report: no words and no pictures. Report
  // and Clear are off then. Words still being written down after a
  // dictation may be on their way, so Report waits for them rather than
  // being off.
  const nothing = $derived(!what.trim() && attached === 0 && !d.hearing)
  // People says the report takes People along, as people.json: every
  // person with what the person screen shows and the profile text,
  // without names or links, see store.Shared. A report of People alone
  // is something to report. Clear leaves it as it is, since it empties
  // what was written and attached.
  let people = $state(false)
  // Whether People was pressed since the window opened.
  let pressed = false
  // When each button of the row can do nothing. They stay in the Tab
  // order then, see the row.
  const reportOff = $derived((nothing && !people) || making || d.listening || attaching)
  const clearOff = $derived(nothing || making || d.listening || d.hearing || attaching)
  const dictateOff = $derived(d.hearing || making)
  const attachOff = $derived(attaching || making)

  // Clear empties the report, the words and every picture, once the box
  // over the page has asked.
  let clearing = $state(false)
  // What the last Clear took, while Cmd+Z can still bring it back and
  // Cmd+Y take it again: whether it took words, the pictures, and
  // whether it is undone now. The words go as one step of the field's
  // undo, and the pictures follow that step. Anything done after it ends
  // it, as in any editor.
  let cleared: { text: boolean; pics: ReportPicture[]; undone: boolean } | null = null
  const unclear = () => {
    cleared = null
    problem.clear()
  }
  // The field's undo, which the page keeps, see lib/undo.ts.
  let steps = new Undo()

  async function clearAll() {
    clearing = false
    problem.clear()
    log('report: cleared', { level: 'info' })
    // The box lets go of the focus as it closes, and the field can only
    // take it, and its undo the words, once it has.
    await tick()
    const pics = pictures.filter((p) => !p.removed)
    offered = {}
    field.focus({ preventScroll: true })
    const text = !!field.value
    if (text) {
      steps.did(0, field.value.length, field.value, '', true)
      field.value = ''
    }
    what = ''
    // A save still to come would bring the words back.
    if (saving) clearTimeout(saving)
    saving = null
    cleared = { text, pics, undone: false }
    try {
      tookNewest(await newest(() => api.ClearReport()))
    } catch (e) {
      oops(sentence(e))
    }
  }

  // Undo of Clear puts its pictures back one call at a time, and Redo
  // clears with a call of its own. Each waits for the one before to be
  // answered, or a Redo pressed while Undo was still putting pictures
  // back cleared between them. Every other change to the draft waits its
  // turn here too, see newest.
  let turn: Promise<void> = Promise.resolve()

  // Undo and Redo in the Edit menu, see menu.go, and the field's own
  // Cmd+Z. After Clear they bring everything back and clear it again.
  // Otherwise they go to the field, or Cmd+Z in it would do nothing.
  async function undo(how: 'undo' | 'redo') {
    if (asking()) return
    const c = cleared
    if (!c || c.undone !== (how === 'redo')) {
      if (document.activeElement === field || !typing()) step(how)
      else document.execCommand(how)
      return
    }
    c.undone = how === 'undo'
    log(`report: ${how === 'undo' ? 'Undo brings back' : 'Redo clears again'} the words and ${c.pics.length} pictures`, { level: 'info' })
    field.focus({ preventScroll: true })
    if (c.text) step(how)
    const before = turn
    let done = () => {}
    turn = new Promise((r) => (done = r))
    try {
      if (how === 'redo') {
        if (saving) clearTimeout(saving)
        saving = null
        await before
        try {
          took(await api.ClearReport())
        } catch (e) {
          oops(sentence(e))
        }
        return
      }
      await before
      let last: ReportDraft | null = null
      for (const p of c.pics) {
        try {
          last = await api.PutBackPicture(p.id)
        } catch (e) {
          oops(sentence(e))
        }
      }
      // A Redo pressed meanwhile has taken the pictures away again, and
      // shows what its clear leaves.
      if (last && c.undone) took(last)
    } finally {
      done()
    }
  }

  onMount(() => onUndo(undo))

  // took shows what the Go side says the draft holds now, with why a
  // picture was left out.
  function took(d: ReportDraft) {
    pictures = d.pictures ?? []
    attached = d.attached ?? 0
    people = !!d.people
    // One put back offers nothing any more, and comes back as offering
    // should it be removed again.
    for (const id of Object.keys(offered)) if (!pictures.some((p) => p.id === id && p.removed)) delete offered[id]
    if (d.error) oops(d.error.endsWith('.') ? d.error : d.error + '.')
  }

  // Each change to the pictures is answered with the whole draft as it
  // was then, which the page has already shown. An answer that comes
  // while a later change is on its way would take that change back: a
  // picture put back a moment after it was removed went again until the
  // answer to the put back came, and a Clear pressed meanwhile had nothing
  // to bring back. FrameFairy has this too. So only the answer to the
  // latest change is shown. And each change is asked once the one before
  // is answered, in the turn Undo and Redo keep, since the app answers
  // each request on its own goroutine and two asked at once could be done
  // in the other order, a remove after the put back that came later.
  let draftsAsked = 0
  function newest(ask: () => Promise<ReportDraft>): Promise<ReportDraft | null> {
    const n = ++draftsAsked
    const call = turn.then(ask)
    turn = call.then(
      () => {},
      () => {},
    )
    return call.then((d) => (n === draftsAsked ? d : null))
  }
  const tookNewest = (d: ReportDraft | null) => d && took(d)

  // A drop says what came of it on its own.
  function dropped(d: ReportDraft) {
    unclear()
    took(d)
  }

  async function attach() {
    if (attachOff) return
    unclear()
    attaching = true
    try {
      tookNewest(await newest(() => api.AttachPictures()))
    } catch (e) {
      oops(sentence(e))
    } finally {
      attaching = false
      home()
    }
  }

  // People goes on or off at once, and the next press takes it back. The
  // Go side keeps it with the draft, in the turn every change to the
  // draft waits for.
  function togglePeople() {
    if (making) return
    unclear()
    pressed = true
    people = !people
    const on = people
    newest(() => api.TakePeople(on)).then(tookNewest, (e) => {
      people = !on
      oops(sentence(e))
    })
  }

  // stay keeps the focus in the field when Dictate or Attach is pressed
  // with the mouse. WebKit takes it from the field to nothing and the page
  // gave it back, so the field's mark went out and came back at every
  // press of the microphone. The keyboard still reaches both.
  function stay(e: MouseEvent) {
    if (document.activeElement === field) e.preventDefault()
  }

  // home gives the focus back to the field when nothing has it, the way
  // a Mac app gives it back to where it was when a panel closes.
  function home() {
    const at = document.activeElement
    if (!at || at === document.body) field.focus({ preventScroll: true })
  }

  // The bin and Put back show they are pressed, with the beam, until the
  // app answers where the picture stands, which the grid then shows.
  // Turned away, at ten pictures, a picture stands as removed, as the app
  // says.
  function removePicture(p: ReportPicture) {
    unclear()
    pressing = p.id
    newest(() => api.RemovePicture(p.id)).then(
      (d) => {
        if (d?.pictures.some((q) => q.id === p.id && q.removed)) offered[p.id] = true
        tookNewest(d)
      },
      (e) => oops(sentence(e)),
    ).finally(() => {
      if (pressing === p.id) pressing = ''
    })
  }

  function putBack(id: string) {
    unclear()
    pressing = id
    newest(() => api.PutBackPicture(id)).then(tookNewest, (e) => oops(sentence(e))).finally(() => {
      if (pressing === id) pressing = ''
    })
  }

  // A picture or a recording pasted into the field is attached, the way
  // Mail takes one. Text pastes as text.
  function pasted(e: ClipboardEvent) {
    const files = [...(e.clipboardData?.files ?? [])].filter((f) => f.type.startsWith('image/') || f.type.startsWith('video/'))
    if (files.length === 0) return
    e.preventDefault()
    unclear()
    for (const f of files) {
      const reader = new FileReader()
      reader.onload = () => {
        const data = String(reader.result).replace(/^data:[^,]*,/, '')
        newest(() => api.AttachPasted(f.name || (f.type.startsWith('video/') ? 'Pasted recording' : 'Pasted picture.png'), data)).then(tookNewest, (err) => oops(sentence(err)))
      }
      reader.readAsDataURL(f)
    }
  }

  // Delete or Backspace on a tile removes its picture.
  function tileKey(e: KeyboardEvent, p: ReportPicture) {
    if (e.key === 'Delete' || e.key === 'Backspace') {
      e.preventDefault()
      removePicture(p)
    }
  }

  // editing hears a key in the field before the browser makes the edit.
  // Cmd+Z and Cmd+Y are the field's undo, see undo, and a word typed
  // right after a word that was said gets a space in front of it, see
  // Dictate.spacing.
  function editing(e: InputEvent) {
    held = field.scrollTop
    if (e.inputType === 'historyUndo' || e.inputType === 'historyRedo') {
      e.preventDefault()
      return void undo(e.inputType === 'historyUndo' ? 'undo' : 'redo')
    }
    d.spacing(e)
  }

  // typed follows an edit the person made, which the browser has made in
  // the field. It is a step of the field's undo, and the dictation in
  // hand is told of it.
  function typed() {
    unclear()
    const { was, at, to, put } = d.typed(what)
    steps.did(at, to, was.slice(at, to), put)
    d.reveal(d.head(), held ?? field.scrollTop)
    held = null
    read()
  }

  // Where the field was scrolled to before the edit the browser is about
  // to make, which may scroll it.
  let held: number | null = null

  // moving puts the line an arrow key takes the cursor to in view before
  // the browser moves it there, so the browser has no need to scroll.
  function moving(e: KeyboardEvent) {
    if (e.isComposing || d.composing) return
    const to = landing(field.value, field.selectionStart, field.selectionEnd, field.selectionDirection === 'backward', e)
    if (to) d.reveal(to[0], field.scrollTop, to[1])
  }

  // step takes the field's last step back, or does again the last one
  // taken back, with the cursor after it.
  function step(how: 'undo' | 'redo') {
    const c = how === 'undo' ? steps.undo(field.value) : steps.redo(field.value)
    if (!c) return
    const top = field.scrollTop
    field.setRangeText(c[2], c[0], c[1], 'end')
    d.follow(...c)
    d.scroll(d.place(field.selectionEnd), top)
    read()
  }

  onMount(() => d.follows())

  // Dictate, or Stop while it listens.
  function dictate() {
    if (!dictateOff) void d.press()
  }

  // Enter and Escape keep what was said, and Tab waits, while it listens.
  function key(e: KeyboardEvent) {
    if (d.key(e)) return
    if (e.key === 'Tab' && !e.isComposing && !e.altKey && !e.metaKey && !e.ctrlKey) tab(e)
  }

  // Tab walks the window in the order it is written, see moveTab and
  // the row of buttons. While dictating Tab does nothing, see key.
  let page: HTMLElement
  const named = (e: Element | null) =>
    e === field ? 'the field' : e?.matches('figure') ? 'a picture' : (e?.getAttribute('aria-label') ?? e?.textContent?.trim() ?? 'a button')
  function tab(e: KeyboardEvent) {
    const here = document.activeElement
    if (!page || asking() || (here && here !== document.body && !page.contains(here))) return
    const next = moveTab(page, e)
    if (next && next !== here) log(`report: ${e.shiftKey ? 'Shift+Tab' : 'Tab'} moved the focus from ${named(here)} to ${named(next)}`)
  }

  // The draft from before, the window's last time open or the app's last
  // run, and what a drop on the window attaches.
  onMount(() => {
    api
      .ReportDraft()
      .then((d) => {
        if (d.text && !what) {
          field.value = d.text
          what = d.text
        }
        // People pressed before the draft came keeps what the press
        // said, since its own answer may have come first.
        took({ ...d, error: '', people: pressed ? people : d.people })
      })
      .catch(() => {})
      .finally(() => (loaded = true))
    const noDraft = onReportDraft(dropped)
    const leave = () => saveNow()
    window.addEventListener('pagehide', leave)
    return () => {
      noDraft()
      window.removeEventListener('pagehide', leave)
      saveNow()
    }
  })

  async function make() {
    if (reportOff) return
    making = true
    d.note = ''
    problem.clear()
    // Pressed while the last words of a dictation are written down, it
    // shows it is making the report at once and waits for them, so they
    // are in it.
    if (d.hearing) log('report: Report waits for the last words of the dictation', { level: 'info' })
    await d.writing
    // Nothing was said after all, so there is nothing to report.
    if (!what.trim() && attached === 0 && !people) {
      making = false
      return
    }
    // Nothing is kept from here: the Go side lets go of the draft and
    // closes the window, which would otherwise keep the text again as it
    // went.
    if (saving) clearTimeout(saving)
    saving = null
    loaded = false
    try {
      // Finder shows the report, and the Go side closes this window.
      // People goes along when the draft says so, so a press of People
      // still on its way is waited for.
      await turn
      await api.ReportProblem(what)
      // The report holds it all, and the next one starts empty.
      field.value = ''
      what = ''
      steps = new Undo()
      pictures = []
      attached = 0
      offered = {}
      people = false
    } catch (e) {
      oops(sentence(e))
    } finally {
      making = false
      loaded = true
    }
  }
</script>

<svelte:window onkeydowncapture={key} />

<!-- What Tim writes may name people, so the log names nothing in here
     but the buttons, see control in lib/said.ts. -->
<section class="report" data-personal bind:this={page}>
  <div class="card">
    <!-- A plain textarea: the browser draws the cursor, moves it and
         scrolls, and lib/dictating.ts says what a dictation does to the
         text. -->
    <div class="box">
    <textarea
      class="telling"
      bind:this={field}
      readonly={making}
      aria-label="What happened"
      placeholder={d.listening ? '' : 'What happened, and what were you doing when it did?'}
      spellcheck="true"
      oninput={typed}
      onbeforeinput={editing}
      onkeydown={moving}
      oncompositionstart={d.compose}
      oncompositionend={d.composed}
      onpaste={pasted}></textarea>
      <ProblemNote of={problem} over />
    </div>
    <!-- The row is written in the order Tab takes, Report first, so Enter,
         Tab, Enter ends a dictation and makes the report, and drawn from
         right to left, Dictate and Attach on the left as a toolbar has
         them. Tim set this order testing #46. A button that cannot be
         pressed now says so with aria-disabled rather than disabled, so
         it keeps its place in the order whatever is in the field. -->
    <div class="actions">
      <button
        class="btn primary make"
        type="button"
        onclick={make}
        aria-disabled={reportOff}
        title="Saves the report on the Desktop, shows it in Finder and closes this window">
        {#if making}<Busy />{/if}
        {making ? 'Making…' : 'Report'}
      </button>
      <!-- Clear asks first and Cmd+Z undoes it, so a slip of the hand
           costs nothing. -->
      <button
        class="btn danger clear"
        type="button"
        onclick={() => { if (!clearOff) clearing = true }}
        aria-disabled={clearOff}
        title="Empties this report, what you wrote and everything attached, after asking">
        Clear
      </button>
      <Info label="How a report works" side="right">
        Say what happened with the microphone, or type it. Enter or Escape keeps what you said, and Cmd+Z undoes it. Attach screenshots
        or screen recordings with the paperclip, by dropping them on this window or by pasting them, up to ten of 10 MB each. What you write and attach stays
        here when you close the window, and Clear empties it all after asking, which Cmd+Z undoes. Report saves one zip file on the
        Desktop, shows it in Finder and closes this window. It holds what you wrote, the pictures without what else their files hold,
        like a place or a camera, the recordings as they came, the app's log, which build this is, what Mac it runs on and your settings. With the People button on,
        it holds your People too, with what each person screen shows, the profile texts, your notes and the drafts of first
        messages, your searches and your rounds, with each person's own name written [name] and every link [link]. Other names in
        a profile text go along. Never your keys, and your home folder is written as ~. You can look inside before
        you send it.
      </Info>
      <!-- Only what the microphone hears, and why a recording stopped by
           itself. What the buttons are doing shows on the buttons, how the
           page works is in the info mark, and what went wrong lies over
           the field. -->
      <div class="words">
        {#if d.listening && d.unheard}
          <span class="error">{d.unheard}</span>
        {:else if !d.listening && !d.hearing && d.note}
          <span>{d.note}</span>
        {/if}
      </div>
      <!-- People goes along as people.json, without names or links. On,
           it wears green, as every toggle that is on does. -->
      <button
        class="btn icon good people"
        type="button"
        onmousedown={stay}
        onclick={togglePeople}
        aria-pressed={people}
        aria-disabled={making}
        aria-label="Take People along"
        title={people
          ? 'People go along with this report, with their profile texts, but without their names or profile links. Click to leave them out'
          : 'Take People along: what each person screen shows and the profile texts, without their names or profile links'}>
        <Icon name="people" />
      </button>
      <button
        class="btn icon attach"
        type="button"
        onmousedown={stay}
        onclick={attach}
        aria-disabled={attachOff}
        aria-label="Attach screenshots or recordings"
        title="Attach screenshots or screen recordings. You can also drop them on this window or paste them">
        {#if attaching}<Busy />{/if}
        <Icon name="attach" />
      </button>
      <DictateButton {d} off={dictateOff} what="Say what happened." onpress={dictate} onmousedown={stay} />
    </div>
  </div>
  {#if tiles.length > 0}
    <!-- The pictures attached, in the order they came, each with a bin
         on hover. A removed one keeps its place for a moment, says so and
         offers itself back. -->
    <div class="shots">
      <ul class="pictures" aria-label="Pictures">
        {#each tiles as t (t.p.id)}
          <li class="tile" data-id={t.p.id}>
            {#if t.gone}
              <Removed onputback={() => putBack(t.p.id)} onend={() => delete offered[t.p.id]} busy={pressing === t.p.id} />
            {:else}
              <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
              <figure
                tabindex="0"
                title={t.p.name}
                aria-label={t.p.recording ? `${t.p.name}, a screen recording` : `${t.p.name}, ${t.p.width} by ${t.p.height}`}
                onkeydown={(e) => tileKey(e, t.p)}>
                {#if t.p.recording}
                  <!-- A recording is kept as it came, and the app reads
                       no picture out of it, so its tile shows what it is
                       and its name, the way Finder shows a file it has
                       no preview of. -->
                  <span class="film"><Icon name="film" size={28} line={1.5 * (28 / 16)} /><span class="name">{t.p.name}</span></span>
                {:else}
                  <img src={pictureUrl(t.p.id)} alt={t.p.name} draggable="false" />
                {/if}
              </figure>
              <button class="btn icon quiet bin" type="button" tabindex="-1" title="Remove" aria-label="Remove {t.p.name}" onclick={() => removePicture(t.p)}
                aria-busy={pressing === t.p.id} disabled={pressing === t.p.id}>
                {#if pressing === t.p.id}<Busy />{/if}<Icon name="trash" />
              </button>
            {/if}
          </li>
        {/each}
      </ul>
    </div>
  {/if}
  {#if clearing}
    <Confirm title="Clear the report?" oncancel={() => (clearing = false)}>
      <p>Everything you wrote and attached will be deleted. You can undo it with Cmd+Z.</p>
      {#snippet actions()}
        <button class="btn" type="button" onclick={() => (clearing = false)}>Cancel</button>
        <button class="btn danger" type="button" onclick={clearAll}>Clear</button>
      {/snippet}
    </Confirm>
  {/if}
</section>

<style>
  /* The page in the middle of the window, at a width that reads. The card
     and the pictures keep their own height, and the page scrolls once the
     pictures reach past the window's foot. */
  .report {
    padding: var(--gap); display: flex; flex-direction: column; gap: var(--gap);
    width: 100%; max-width: 880px; margin: 0 auto; min-height: 0;
  }
  .report > :global(*) { flex: none; }

  .card {
    display: grid; gap: var(--gap); padding: var(--gap);
    background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
  }

  .box { position: relative; min-width: 0; }
  /* A field of ten whole lines of 19 px, with the padding of a control
     round them. */
  .telling {
    width: 100%; height: calc(10 * 19px + 2 * 8px + 2px); box-sizing: border-box; overflow-y: auto;
    white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; font-size: 14px; line-height: 19px; color: var(--ink);
    background: var(--surface); border: 1px solid var(--line-strong); border-radius: 8px; padding: 8px 12px; margin: 0; resize: none;
  }
  .telling:hover, .telling:focus { border-color: var(--line-hover); }
  .telling::placeholder { color: var(--ink-3); }

  /* One row of controls of one height: the icons on the left, what the
     microphone hears in the middle, the words on the right. */
  .actions { display: flex; flex-direction: row-reverse; align-items: center; gap: var(--gap-control); min-width: 0; }
  .words { flex: 1; min-width: 0; font-size: 13px; color: var(--ink-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .words .error { color: var(--bad); }

  .btn.icon :global(svg) { width: auto; height: auto; }

  /* The pictures under the card, in tiles of one size with a space
     between them: three across, four once the page is wide enough. Every
     tile has the shape 16 to 10, the picture whole inside it, on whole
     pixels. */
  .shots { container: shots / inline-size; }
  .pictures {
    --cols: 3;
    --tile-w: round(down, calc((100cqw - (var(--cols) - 1) * var(--gap)) / var(--cols)), 1px);
    list-style: none; margin: 0; padding: 0; display: grid;
    grid-template-columns: repeat(var(--cols), var(--tile-w));
    grid-auto-rows: round(down, calc(var(--tile-w) * 10 / 16), 1px);
    gap: var(--gap);
  }
  @container shots (min-width: 636px) { .pictures { --cols: 4; } }
  .tile { position: relative; min-width: 0; }
  .tile figure {
    margin: 0; position: absolute; inset: 0; background: var(--surface);
    border: 1px solid var(--line); border-radius: 8px; overflow: hidden;
  }
  /* The picture is fitted into the tile whole, in its middle. */
  .tile img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; display: block; }
  /* The bin in the tile's top right corner, only while the pointer is on
     the tile or the keyboard is in it. As FrameFairy has it: the quiet
     trash can of every list, 24 px square and 6 px in from the corner,
     with no box of its own, since on a solid square it looked pasted on,
     Tim found there. A shade falls from that corner instead, so it reads
     on any picture, and the tile's edge lifts the way a row's does. */
  .tile .bin {
    position: absolute; top: 6px; right: 6px; width: 24px; height: 24px; opacity: 0; pointer-events: none;
    color: var(--ink);
  }
  .tile figure::after {
    content: ''; position: absolute; inset: 0; opacity: 0; pointer-events: none;
    background: radial-gradient(circle at 100% 0, var(--scrim), transparent calc(3 * var(--control-h)));
  }
  .tile:hover figure, .tile:focus-within figure { border-color: var(--line-strong); }
  .tile:hover figure::after, .tile:focus-within figure::after,
  .tile:hover .bin, .tile:focus-within .bin { opacity: 1; pointer-events: auto; }
  .tile .bin:hover { color: var(--bad); background: var(--bad-soft); }
  /* A recording's tile: the mark of a film in the middle and its name
     under it on one line, cut short at the tile's edge. */
  .tile .film {
    position: absolute; inset: 0; padding: 0 var(--gap-inset);
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--gap-inset);
    color: var(--ink-2);
  }
  .tile .film .name { max-width: 100%; font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
