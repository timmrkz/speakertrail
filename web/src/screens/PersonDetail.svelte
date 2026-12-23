<script lang="ts">
  // One person: Connect and LinkedIn in one row, and Tim's notes, which
  // he can dictate, right under them. The two stay in sight while the
  // rest scrolls under them, the first message, why they fit and which
  // search found them, since he went up and down between the notes and
  // the buttons for every person (Tim, 22 December 2026). The pane beside
  // the list in a wide window and the sheet in a narrow one both show
  // this, so the two never drift apart. The name stands in the row of the
  // cross above it, which the pane and the sheet draw, so onname tells
  // them the name.
  import { tick, untrack } from 'svelte'
  import { api, ApiError, Review, type PersonDetail } from '../lib/api'
  import { Load } from '../lib/load.svelte'
  import { PASTE_HINT, pasting } from '../lib/paste.svelte'
  import { undoHistory } from '../lib/history.svelte'
  import { pasteAsShown } from '../lib/pastedlines'
  import { errorText, Problem } from '../lib/problem.svelte'
  import { runWatch } from '../lib/run.svelte'
  import { draftWatch, underWay } from '../lib/drafts.svelte'
  import { judgeWatch } from '../lib/judging.svelte'
  import { stepOut } from '../lib/keys'
  import { Dictate } from '../lib/dictate.svelte'
  import { dictated } from '../lib/fieldundo'
  import { fit, fitNow } from '../lib/fit'
  import DictateButton from '../lib/components/DictateButton.svelte'
  import Busy from '../lib/components/Busy.svelte'
  import EmptyState from '../lib/components/EmptyState.svelte'
  import FirstMessage from '../lib/components/FirstMessage.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Pick from '../lib/components/Pick.svelte'
  import { fmtUntil } from '../lib/format'
  import ProblemNote from '../lib/components/ProblemNote.svelte'
  import Turn from '../lib/components/Turn.svelte'

  // onmoved follows once the app took a change that moves the person to
  // another list, connected or the profile rejected, or turned it down,
  // so a list can read again what it shows. next says the app took a
  // reject and the note with it, so the list opens whom it shows next,
  // and the answer says whether it did. initial is the person as the
  // list already read them, so they open drawn, with no skeleton first.
  let { id, initial, onmoved, onname }: {
    id: number
    initial?: PersonDetail
    onmoved?: (next?: boolean) => Promise<boolean> | void
    onname?: (id: number, name: string) => void
  } = $props()

  const person = new Load<PersonDetail>()
  let notes = $state('')
  let savedNotes = $state('')
  let noteState = $state<'idle' | 'saving' | 'saved' | 'error'>('idle')
  // What went wrong with the row of buttons says so under it, and with
  // the notes over them, see lib/problem.svelte.ts.
  const rowProblem = new Problem()
  const noteProblem = new Problem()

  // The parent keys this by id, so the id never changes here.
  function load() {
    person.run(() => api.Person(id)).then(shown)
  }
  function shown() {
    notes = savedNotes = person.data?.notes ?? ''
    // The person's own id goes with the name, so an answer that comes
    // after another person opened is told apart.
    if (person.data) onname?.(person.data.id, person.data.name)
  }
  // svelte-ignore state_referenced_locally
  if (initial?.id === id) {
    person.data = initial
    shown()
  } else load()

  // A LinkedIn page pasted as their profile shows at once, with the
  // name, headline and city the page gave. Only a change after it opened
  // counts.
  const pastedAt = pasting.changed
  $effect(() => {
    if (pasting.changed === pastedAt) return
    untrack(() => reread())
  })
  // Judged while open, the page shows the verdict and the fit it gives
  // at once, like the row. Tim saw 27 here and 67 on the row, 3 December
  // 2026.
  let judgedAt = judgeWatch.judged
  $effect(() => {
    if (judgeWatch.judged === judgedAt) return
    judgedAt = judgeWatch.judged
    if (untrack(() => judgeWatch.lastJudged) === id) untrack(() => reread())
  })
  function reread() {
    return person.run(() => api.Person(id), { quiet: true }).then(() => {
      if (person.data) onname?.(person.data.id, person.data.name)
    })
  }

  // Someone whose profile the run reads now, or has still to read, like
  // the one person a link just added and opened, shows what the read
  // found once it is in: their name, headline, city and fit, or that Exa
  // has no copy (#115). The run's every answer is a look, and only while
  // the read is under way. Before their first answer is in, the read may
  // have ended after it was asked for, so they are asked again. Their
  // page said they were read forever when a read Exa answered at once
  // ended while the page opened (#207).
  const tickAt = runWatch.tick
  $effect(() => {
    if (runWatch.tick === tickAt) return
    untrack(() => {
      if (!person.data) return load()
      const read = person.data.read
      if (read === 'reading' || read === 'waiting') void reread()
    })
  })

  // Undo and Redo in the Edit menu may have changed anything about them,
  // so the notes are read again as well, and the first message starts
  // again from what the app holds now, once it is read.
  const undoneAt = undoHistory.changed
  let undone = $state(0)
  $effect(() => {
    if (undoHistory.changed === undoneAt) return
    untrack(() => reread().then(async () => {
      // A field the caret was in keeps it where it was, the first message
      // too, which starts again.
      const on = document.activeElement
      const held = on?.id
      const [from, to] = on instanceof HTMLTextAreaElement ? [on.selectionStart, on.selectionEnd] : [0, 0]
      notes = savedNotes = person.data?.notes ?? ''
      noteState = 'idle'
      undone++
      await tick()
      const back = held ? document.getElementById(held) : null
      if (back instanceof HTMLTextAreaElement && document.activeElement !== back) {
        back.focus()
        back.setSelectionRange(Math.min(from, back.value.length), Math.min(to, back.value.length))
      }
    }))
  })

  // The LinkedIn profile the search found, and whether it is theirs, as
  // it is until Tim says it is not them. Only theirs gets a draft. The
  // button still opens a rejected profile, so Tim can look at it again
  // (Tim, 4 December 2026).
  let profile = $derived(person.data?.profiles.find((x) => x.platform === 'linkedin'))
  let link = $derived(profile?.url ?? '')
  let theirs = $derived(!!link && profile?.review !== 'rejected')

  // A search can find the wrong person's profile. Not this person rejects
  // it, so the person moves to Rejected and gets no draft. LinkedIn
  // still opens it.
  // The note Tim typed saves first, so Undo in the Edit menu takes back
  // the reject, and once the app took both the list opens the next
  // person (Tim, 2 December 2026, #155). Where the person stays, as
  // under Rejected, the same button again takes it back (Tim, testing
  // #67 on 22 November 2026). The button says at once that it is under
  // way, with the beam, and shows what the app answers, never a reject
  // the window made up (#108). The rest of the person keeps its look until
  // the list said whether they stay, so one who leaves is never first
  // drawn rejected, a flicker Tim saw on 4 December 2026.
  let reviewing = $state(false)
  let pressing = $state<Review | null>(null)
  async function toggleRejected() {
    if (!profile || reviewing) return
    const of = profile
    const next = of.review === Review.reviewRejected ? Review.reviewConfirmed : Review.reviewRejected
    reviewing = true
    pressing = next
    rowProblem.clear()
    needsChoice = false
    try {
      const noted = await saveNotes()
      await api.PatchProfile(of.id, next)
      // The app says what follows from it, the link and the facts.
      const fresh = await api.Person(id)
      if (await onmoved?.(next === 'rejected' && noted)) return
      person.data = fresh
    } catch (e) {
      rowProblem.failed(e)
    } finally {
      pressing = null
      reviewing = false
    }
  }

  // Someone too far out of reach for now is snoozed for 3 months, 6 or a
  // year, and waits under Snoozed until then (Tim, 29 November 2026). The
  // same list brings them back early, or snoozes them again from today.
  // While the app takes it the list says so, and then shows the date
  // the app answers.
  let snoozing = $state<'' | 'Snoozing' | 'Bringing back'>('')
  let snoozeOptions = $derived([
    ...(person.data?.snoozed_until ? [{ value: 'until', label: `Until ${fmtUntil(person.data.snoozed_until)}` }, { value: '0', label: 'Bring back now' }] : []),
    { value: '3', label: 'For 3 months' },
    { value: '6', label: 'For 6 months' },
    { value: '12', label: 'For a year' },
  ])
  async function snooze(months: number) {
    if (!person.data || snoozing) return
    snoozing = months ? 'Snoozing' : 'Bringing back'
    rowProblem.clear()
    needsChoice = false
    try {
      person.data = await api.PatchPerson(id, { snooze_months: months })
      onmoved?.()
    } catch (e) {
      rowProblem.failed(e)
    } finally {
      snoozing = ''
    }
  }

  // The notes can be dictated, as Report a Problem is, with the
  // microphone in the corner of their field (Tim, 4 December 2026). What
  // was said is saved once the dictation ends, see lib/dictate.svelte.ts.
  let notesField = $state<HTMLTextAreaElement>()
  // The notes are as tall as what is in them, up to a share of the window,
  // see .notes, and fitted again with every change, see lib/fit.ts.
  $effect(() => {
    void notes
    if (notesField) fitNow(notesField)
  })
  const heard = new Problem()
  $effect(() => {
    heard.text = dictate.listening ? dictate.unheard : !dictate.hearing ? dictate.note : ''
    heard.report = false
  })
  const dictate = new Dictate({
    field: () => notesField!,
    steps: () => dictated(notesField!),
    changed: () => {
      notes = notesField!.value
      noteState = 'idle'
    },
    ended: () => void saveNotes(),
    problem: (text) => noteProblem.say(text),
    pressed: () => noteProblem.clear(),
    home: () => {
      const at = document.activeElement
      if (!at || at === document.body) notesField?.focus({ preventScroll: true })
    },
  })
  $effect(() => dictate.follows())
  // Dictate keeps the focus in the field when pressed with the mouse,
  // as in Report a Problem.
  function stay(e: MouseEvent) {
    if (document.activeElement === notesField) e.preventDefault()
  }
  // A key in the notes, which a dictation in hand hears of, see
  // Dictate.typed.
  function notesTyped() {
    noteState = 'idle'
    noteProblem.clear()
    dictate.typed(notes)
  }

  // The notes save when the field lets go of the caret, and before a
  // reject. A save on its way is waited for, so the two never cross, and
  // the answer says whether what the field holds is saved.
  let noteSave: Promise<boolean> | null = null
  async function saveNotes(): Promise<boolean> {
    while (noteSave) await noteSave
    if (!person.data || notes === savedNotes) return true
    noteSave = writeNotes(notes)
    try {
      return await noteSave
    } finally {
      noteSave = null
    }
  }
  async function writeNotes(text: string): Promise<boolean> {
    noteState = 'saving'
    noteProblem.clear()
    try {
      const updated = await api.PatchPerson(id, { notes: text })
      savedNotes = updated.notes
      if (person.data) person.data = { ...person.data, notes: updated.notes }
      noteState = 'saved'
      return true
    } catch (e) {
      noteState = 'error'
      noteProblem.failed(e)
      return false
    }
  }

  // LinkedIn opens in the browser profile chosen in Settings, the one
  // logged in to LinkedIn, see internal/browser. The click shows at once.
  // Without a choice the app does not guess, and the line beside the
  // button leads to Settings.
  let opening = $state(false)
  let needsChoice = $state(false)
  async function openLinkedin(e: MouseEvent) {
    e.preventDefault()
    if (opening) return
    opening = true
    rowProblem.clear()
    needsChoice = false
    try {
      await api.OpenLinkedin(id)
    } catch (err) {
      // A choice still to make in Settings is not something that went
      // wrong, so it stays out of Settings, Logs.
      needsChoice = err instanceof ApiError && err.choose
      if (needsChoice) rowProblem.needs(errorText(err))
      else rowProblem.say(err)
    } finally {
      opening = false
    }
  }

  // Connected on LinkedIn, or not. The same button again undoes it. It
  // says at once that it is under way, Connecting or Taking back, and
  // shows what the app answers, never a connected the window made up
  // (#108). Connecting drafts
  // the first message, see draft.Drafter.Due, and while the draft is
  // written Connect carries its beam and fill, the way a download's
  // button does, and a click stops the draft and leaves them connected.
  // Once it is written, a click takes the Connect back as before (Tim, 4
  // December 2026: no Cancel of its own under the box, which moved the
  // page as it came and went).
  $effect(() => draftWatch.watch())
  const draftJob = $derived(draftWatch.of(id))
  // Only for someone connected: a pasted page drafts for anyone, and
  // Connect on someone not connected still connects them.
  const drafting = $derived(!!person.data?.connected && underWay(draftJob))
  const draftFraction = $derived(drafting && draftJob!.fraction >= 0 ? draftJob!.fraction : -1)
  let stopping = $state(false)
  $effect(() => {
    if (!drafting) stopping = false
  })
  async function stopDraft() {
    if (stopping) return
    stopping = true
    rowProblem.clear()
    try {
      await api.CancelDraft(id)
    } catch (e) {
      stopping = false
      rowProblem.say(e)
      // The app knows better how the draft stands.
      draftWatch.read()
    }
  }

  // Folded, the fit says why in one line for each part, cut where it runs
  // out of room, and only Who they are is whole, since its verdict is what
  // Tim decides on. Opened, every part is whole with its ticks and crosses.
  // The next person starts with it folded (Tim, 22 December 2026).
  let fitOpen = $state(false)

  // What Connect asked for, connected or not, until the app answers.
  let connecting = $state<boolean | null>(null)
  async function toggleConnected() {
    if (drafting) return stopDraft()
    if (!person.data || connecting !== null) return
    connecting = !person.data.connected
    rowProblem.clear()
    needsChoice = false
    try {
      person.data = await api.PatchPerson(id, { connected: connecting })
      // Connecting drafts their first message, and taking it back stops
      // the draft, so the box shows it at once, before the event.
      draftWatch.read()
    } catch (e) {
      rowProblem.failed(e)
    } finally {
      connecting = null
      onmoved?.()
    }
  }
</script>

<!-- Enter and Escape keep what was said while the notes are dictated, and
     Tab waits, see Dictate.key. -->
<svelte:window onkeydowncapture={(e) => dictate.key(e)} />

{#if person.error && !person.data}
  <div class="rest">
    <EmptyState icon="alert" tone="bad" title="Could not load this person" text={person.error}>
      <button class="btn" type="button" onclick={load}>Try again</button>
    </EmptyState>
  </div>
{:else if person.data}
  {@const p = person.data}
  <article class="person" data-personal aria-label={p.name}>
    <!-- One row of what Tim does with a person, in the order he does it:
         connect, then open LinkedIn to send the first message. -->
    {#snippet row()}
      <div class="top">
        <div class="actions">
          <button class="btn connect good" class:primary={!p.connected} type="button"
            aria-pressed={p.connected} aria-busy={drafting || connecting !== null} disabled={connecting !== null || stopping} onclick={toggleConnected}
            title={drafting
              ? stopping ? 'Stopping the draft' : 'Writing their first message. Click to stop it. They stay connected'
              : connecting !== null ? (connecting ? 'Marking them connected' : 'Taking back that you connected')
              : p.connected ? 'Connected on LinkedIn. Click again to take it back' : 'Mark as connected once you connected on LinkedIn. It drafts the first message and counts for the search that found them'}>
            {#if drafting}<Busy fraction={draftFraction} />{:else if connecting !== null}<Busy />{/if}<Icon name={p.connected ? 'check' : 'connect'} />{connecting === true ? 'Connecting' : connecting === false ? 'Taking back' : p.connected ? 'Connected' : 'Connect'}
          </button>
          {#if link}
            <a class="btn" href={link} target="_blank" rel="noopener noreferrer" aria-busy={opening} onclick={openLinkedin}
              title="Open the LinkedIn profile in the browser profile chosen in Settings">
              {#if opening}<Busy />{/if}<Icon name="external" />{opening ? 'Opening' : 'LinkedIn'}
            </a>
          {/if}
          {#if !p.connected && profile?.review !== 'rejected'}
            <!-- Snooze is said in the ink of every button, not the grey of a
                 list where nothing is picked yet, and Snoozing while the app
                 takes it, a value the list holds no row for. -->
            <Pick label="Snooze" value={snoozing || (p.snoozed_until ? 'until' : 'Snooze')} options={snoozeOptions}
              refuse={() => !!snoozing} onpick={(v) => { if (/^\d+$/.test(v)) void snooze(Number(v)) }}
              title={p.snoozed_until ? `Snoozed until ${fmtUntil(p.snoozed_until, true)}, then back under New. Bring them back sooner here` : 'Out of reach for now? Snooze them until later. They wait under Snoozed and come back to New on their day'} />
          {/if}
          {#if profile}
            {@const rejected = profile.review === 'rejected'}
            <button class="btn icon bad" type="button" aria-pressed={rejected} aria-busy={pressing !== null} disabled={reviewing} onclick={toggleRejected}
              title={pressing ? (pressing === 'rejected' ? 'Rejecting this profile as not this person' : 'Taking back the reject') : rejected ? (p.rejected_because || p.judgement?.rejected ? `${p.rejected_because ? `Rejected automatically: ${p.rejected_because}` : 'Rejected by the language model as not for the podcast'}. Click to take it back, and the app never rejects them again` : 'Rejected as not this person. Click again to take it back') : "Not this person. The LinkedIn profile the search found is someone else's"}
              aria-label="Not this person">
              {#if pressing}<Busy />{/if}<Icon name="not-them" />
            </button>
          {/if}
        </div>
        {#if profile?.review === 'rejected' && p.rejected_because}
          <!-- The long tail the app cuts, for an age over 40 or a fit of
               15 or less, and the same button opens them again (Tim, 5
               December 2026). -->
          <p class="rejected small">Rejected automatically: {p.rejected_because}.</p>
        {:else if profile?.review === 'rejected' && p.judgement?.rejected}
          <!-- Whom the language model turns down is rejected at once, and
               the same button opens them again (Tim, 2 December 2026). -->
          <p class="rejected small">Rejected by the language model as not for the podcast.</p>
        {:else if profile?.review === 'rejected'}
          <p class="rejected small">LinkedIn profile rejected as not this person.</p>
        {/if}
        {#if p.read === 'not_indexed'}
          <!-- Exa has no copy of their profile, so it says how the app
               gets one, until it has (Tim, 23 November 2026). -->
          <p class="paste-hint small">{PASTE_HINT}</p>
        {/if}
        {#if needsChoice}
          <ProblemNote of={rowProblem}>Choose where LinkedIn opens in <a href="/app/settings#linkedin">Settings</a>.</ProblemNote>
        {:else}
          <ProblemNote of={rowProblem} />
        {/if}
      </div>
    {/snippet}

    <div class="pinned">
      {@render row()}
      <section class="section">
        <div class="field-head">
          <label class="label" for="notes-{p.id}">Notes</label>
          <span class="small note-state" aria-live="polite">{noteState === 'saving' ? 'Saving' : noteState === 'saved' ? 'Saved' : noteState === 'error' ? 'Not saved' : ''}</span>
        </div>
        <div class="box">
          <textarea id="notes-{p.id}" class="textarea notes" rows="2" bind:this={notesField} bind:value={notes} use:fit use:pasteAsShown
            oninput={notesTyped} onbeforeinput={(e) => dictate.spacing(e)} onblur={saveNotes}
            oncompositionstart={dictate.compose} oncompositionend={dictate.composed}
            onkeydown={(e) => stepOut(e, `person-row-${p.id}`)}
            placeholder={dictate.listening ? '' : 'Where you met, what to ask'}></textarea>
          <span class="mic" class:on={dictate.listening || dictate.hearing}>
            <DictateButton d={dictate} off={dictate.hearing} what="Say your notes." onpress={() => { if (!dictate.hearing) void dictate.press() }} onmousedown={stay} />
          </span>
          <!-- What the microphone does not hear, and why a dictation
               stopped by itself, as in Report a Problem, said whole over
               the top of the notes, so nothing moves as it comes and
               goes. -->
          <ProblemNote of={noteProblem.text ? noteProblem : heard} over />
        </div>
      </section>
    </div>
    <div class="rest">
      {#if theirs}
        <!-- Started again after Undo or Redo in the Edit menu, which may
             have changed the message it holds. -->
        {#key undone}<FirstMessage person={p} onsaved={(u) => { if (person.data) person.data = { ...person.data, draft: u.draft, drafted_at: u.drafted_at, profile_read_at: u.profile_read_at } }} />{/key}
      {/if}

      {#if p.fit_parts?.length}
        <!-- One list of what the fit adds up: each part with its points and
             its why. Opened, it has a tick or a cross for each thing it
             read, the signals with their passages under Who they are,
             docs/fit-score.md. -->
        <section class="section fit-section" aria-labelledby="fit-{p.id}">
          <div class="fit-head">
            <h3 id="fit-{p.id}">
              <button class="disclose label" type="button" aria-expanded={fitOpen} aria-controls="fit-parts-{p.id}" onclick={() => (fitOpen = !fitOpen)}
                title={fitOpen ? 'Show only why for each part' : 'Show every reason and every search'}>Fit <span class="num">{p.fit_score}</span><span class="sr-only"> of 100</span><Turn open={fitOpen} /></button>
            </h3>
            {#if p.sightings.length}
              <!-- The searches that found them, as links alone, with no
                   words before them on screen, and one line while folded
                   (Tim, 23 December 2026). The keyboard brings a link past
                   the cut into view, a half cut one too, which the browser
                   leaves as it is, and leaving it brings the first back. -->
              <ul class="found" class:ellipsis={!fitOpen} aria-label="Found by"
                onfocusin={(e) => { const link = e.target as HTMLElement; if (link.matches(':focus-visible')) link.scrollIntoView({ block: 'nearest', inline: 'nearest' }) }}
                onfocusout={(e) => (e.currentTarget.scrollLeft = 0)}>
                {#each p.sightings as s (s.source_id)}
                  <li><a href="/app/searches?q={encodeURIComponent(s.source)}" title="{s.source}, a search that found them">{s.source}</a></li>
                {/each}
              </ul>
            {/if}
          </div>
          <ul class="fit" id="fit-parts-{p.id}">
            {#each p.fit_parts as f (f.key)}
              <li class="part">
                <span class="pts num" aria-hidden="true">{f.points < 0 ? '−' : '+'}{Math.abs(f.points)}</span>
                <b class="part-label">{f.label}<span class="sr-only">, {f.points} points</span></b>
                {#if fitOpen}
                  <ul class="why">
                    {#each f.lines as l, i (i)}
                      <li class:against={l.mark === 'against'} class:neither={l.mark === 'neither'}>
                        <span class="mark" aria-hidden="true"><Icon name={l.mark === 'for' ? 'check' : l.mark === 'against' ? 'x' : 'neither'} size={14} /></span>
                        <span class="what"><span class="text">{l.text}</span><span class="sr-only">{l.mark === 'for' ? ', speaks for' : l.mark === 'against' ? ', speaks against' : ''}</span>
                          {#if l.passage}<q title={l.found_in}>{l.passage}</q>{/if}</span>
                      </li>
                    {/each}
                  </ul>
                {:else}
                  <span class="short" class:ellipsis={f.key !== 'who'} title={f.key === 'who' ? undefined : f.why}>{f.why}</span>
                {/if}
              </li>
            {/each}
          </ul>
        </section>
      {/if}
    </div>
  </article>
{:else}
  <div class="person" aria-busy="true">
    <div class="pinned"><div class="actions"><span class="skel" style:width="110px" style:height="var(--control-h)"></span><span class="skel" style:width="96px" style:height="var(--control-h)"></span></div></div>
  </div>
{/if}

<style>
  /* The buttons and the notes stand still, and what is under them
     scrolls, in the room the window leaves it. The two are apart rather
     than one stuck over the other, so the keyboard never brings a line
     into view behind the notes. */
  .person { display: flex; flex-direction: column; flex: 1 1 auto; min-height: 0; min-width: 0; }
  .pinned { flex: none; display: grid; gap: var(--gap-page); padding: 0 var(--dx) var(--gap-control); min-width: 0; }
  /* It holds what is placed absolutely in it, like the words for a screen
     reader, issue #77. Under the last section the same inset as round the
     rest, and over the first the gap between two sections, of which the
     notes keep a part as it scrolls. */
  .rest {
    flex: 1 1 auto; min-height: 0; overflow-y: auto; overscroll-behavior: contain; position: relative;
    display: grid; align-content: start; gap: var(--gap-page); min-width: 0;
    padding: calc(var(--gap-page) - var(--gap-control)) var(--dx) var(--gap-page);
  }
  /* The line over a field or the fit belongs to it, a --gap-control over
     it, as a field and its button stand. */
  .person .section { gap: var(--gap-control); }
  .top { display: grid; gap: var(--gap-group); min-width: 0; }
  .actions { display: flex; flex-wrap: wrap; gap: var(--gap-control); }
  /* The line over the fit and its parts share three columns, the points,
     the names and the why, so the searches start where every why does.
     They stand still as the fit opens. */
  .person .fit-section { grid-template-columns: max-content max-content minmax(0, 1fr); column-gap: 8px; }
  .fit-head, .fit, .fit .part { display: grid; grid-template-columns: subgrid; grid-column: 1 / -1; }
  .fit-head { align-items: baseline; line-height: 20px; }
  .fit-head h3 { grid-column: 1 / 3; line-height: inherit; }
  /* The words of the line over the fit, with a chevron that turns, as the
     row of a model in Settings has it. */
  .disclose { display: flex; align-items: center; gap: 4px; margin: 0 -6px; padding: 0 6px; border: 0; background: none; line-height: inherit; cursor: pointer; border-radius: 6px; }
  .disclose:hover { background: var(--hover); }
  .disclose:active { background: var(--press); }
  /* The room round it is for the ring of a link in focus, which the cut
     would take. */
  .found { grid-column: 3; font-size: 13px; color: var(--ink-3); min-width: 0; margin: -4px; padding: 4px; overflow-wrap: anywhere; }
  /* An ellipsis takes the words of a link scrolled into view with it, so
     there is none while the keyboard is in the line. */
  .found:focus-within { text-overflow: clip; }
  .found li { display: inline; }
  .found li:not(:last-child)::after { content: ", "; }
  .fit { row-gap: var(--gap-inset); }
  .fit .part { align-items: start; font-size: 13px; line-height: 20px; }
  /* The figures' own font stands a pixel higher in its line than the
     words beside it. */
  .fit .pts { color: var(--ink-2); text-align: end; position: relative; top: 1px; }
  .fit .part-label { font-weight: 600; }
  .short { color: var(--ink-2); overflow-wrap: anywhere; }
  .why { display: grid; gap: var(--gap-inset); padding-bottom: var(--gap-inset); }
  .why li { display: grid; grid-template-columns: 20px minmax(0, 1fr); gap: 8px; align-items: start; }
  .why .mark {
    width: 20px; height: 20px; border-radius: 50%; display: grid; place-items: center;
    background: var(--good-soft); color: var(--good);
  }
  .why .against .mark { background: var(--bad-soft); color: var(--bad); }
  .why .neither .mark { background: var(--surface-2); color: var(--ink-3); }
  .why .what { display: grid; min-width: 0; }
  .why q { color: var(--ink-2); overflow-wrap: anywhere; }
  .box { position: relative; min-width: 0; }
  .box .textarea { display: block; width: 100%; }
  /* Dictate sits in the field's top right corner, where the message's
     copy mark sits, on the field's ground, and the words keep clear of
     it (Tim, 4 December 2026). It shows as the copy mark does, while the
     pointer is on the notes or the keyboard on it, and the whole time it
     listens and writes (Tim, 6 December 2026, #185). The words keep
     their room, so nothing moves as it comes and goes. What went wrong
     lies over the top of the field beside it. */
  .box .notes { padding-right: calc(30px + 8px); }
  /* As tall as what is in them, two lines at least, and never so tall
     that nothing is left to scroll under them. Longer notes scroll in
     themselves. */
  .box .notes { min-height: 0; max-height: round(down, 30vh, 1px); resize: none; overflow-y: auto; }
  .box:has(.notes) { --problem-end: 38px; }
  .mic { position: absolute; right: 4px; top: 4px; opacity: 0; pointer-events: none; }
  .box:hover .mic, .mic:has(:global(:focus-visible)), .mic.on { opacity: 1; pointer-events: auto; }
  .mic :global(.dictate) { width: 30px; height: 30px; border-color: transparent; color: var(--ink-2); }
  .mic :global(.dictate.listening) { color: var(--accent); }
  .rejected { color: var(--ink-3); }
  .paste-hint { color: var(--bad); }
  .note-state { color: var(--ink-3); }
</style>
