<script lang="ts">
  // The first message to a person: connecting with someone who has none
  // drafts it on this Mac, from the template with the language model's
  // hook, in the background, and it grows here as it is written. Opening
  // a person drafts nothing. There is no button to draft or draft again:
  // Tim needs the template filled in once and finishes the message in
  // LinkedIn (Tim, 4 December 2026). Then it is Tim's to change, saved the
  // moment he leaves it. The box is always there, empty too, so he can
  // write a message himself, and as tall as the message, so it never
  // scrolls. The copy mark in its corner, there while the pointer is on
  // the box, copies it in one press. While a draft is written, what it
  // does now stands on the message's line, and Connect carries its beam
  // and fill and stops it, so nothing on the page moves as a draft
  // starts and ends (Tim, 4 December 2026). See internal/draft and
  // docs/api.md, Drafts.
  import { fromAction } from 'svelte/attachments'
  import { fit, fitNow } from '../fit'
  import { api, type DraftJob, type PersonDetail } from '../api'
  import { draftWatch, underWay } from '../drafts.svelte'
  import { fmtAgo, fmtElapsed, fmtLeft } from '../format'
  import { languageWatch } from '../language.svelte'
  import { pasteAsShown } from '../pastedlines'
  import { said } from '../said'
  import { stepOut } from '../keys'
  import { errorText, Problem } from '../problem.svelte'
  import { Typed } from '../typed.svelte'
  import Icon from './Icon.svelte'
  import ProblemNote from './ProblemNote.svelte'

  let { person, onsaved }: {
    person: PersonDetail
    onsaved?: (p: PersonDetail) => void
  } = $props()

  $effect(() => draftWatch.watch())
  $effect(() => languageWatch.watch())
  // Without a model here, or llama-server to run it, nothing is drafted,
  // and the box says why and leads to the model in Settings.
  const noModel = $derived(languageWatch.loaded && languageWatch.state.standing.mark !== 'ok')
  // The parent keys this by the person, so it stays theirs. The prop may
  // say somebody else by the time an answer comes, see PersonDetail.
  // svelte-ignore state_referenced_locally
  const id = person.id
  const job = $derived(draftWatch.of(id))
  const running = $derived(underWay(job) ? job : undefined)
  const busy = $derived(!!running)

  // svelte-ignore state_referenced_locally
  let draftedAt = $state(person.drafted_at)

  // What went wrong with the message, a save or a copy, says so over the
  // top of the box, where the click was (Tim, testing #60 on 22 November
  // 2026, #72).
  const boxProblem = new Problem()
  // The message, which saves by itself, see lib/typed.svelte.ts.
  // svelte-ignore state_referenced_locally
  const box = new Typed(person.draft, {
    write: async (text) => {
      const updated = await api.PatchPerson(id, { draft: text })
      // An emptied message was drafted at no time, as the app says.
      draftedAt = updated.drafted_at
      onsaved?.(updated)
      return updated.draft
    },
    refused: (e) => boxProblem.failed(e),
    clear: () => boxProblem.clear(),
    what: () => 'A first message',
    of: `person-${id}`,
  })

  // hold takes the message as the app holds it now, after Undo above all,
  // see afresh in PersonDetail.
  export function hold(p: PersonDetail) {
    box.hold(p.draft)
    draftedAt = p.drafted_at
  }

  // A draft that ends done is kept by the app: take it from there, the
  // way it was saved.
  // Before the page is drawn, so the box takes the message in the same
  // pass as the end and is fitted to it, see lib/fit.ts.
  let seen = ''
  $effect.pre(() => {
    const now = job ? `${job.id}:${job.state}` : ''
    if (now === seen) return
    seen = now
    if (job?.state === 'done') take(job.text ?? '')
  })

  // The message the draft wrote shows in the same frame it ends, so the
  // box never stands empty in between, and what the app kept with it, when
  // it was drafted, follows. Typed in meanwhile, the box keeps what was
  // typed.
  async function take(written: string) {
    if (written) box.put(written)
    try {
      const p = await api.Person(id)
      if (box.text === written) box.put(p.draft)
      draftedAt = p.drafted_at
      onsaved?.(p)
    } catch (e) {
      boxProblem.failed(e)
    }
  }

  // The copy mark copies through the app, since the web view refuses the
  // window's own clipboard, see docs/api.md, Copy. It turns into a tick
  // in the same frame as the click and back a moment later, as Copy on
  // the Updates page does. A copy that fails says so over the box, where
  // the click was, in words that say what to do, and the web view's own
  // words go to the app's log.
  let copied = $state(false)
  let copiedTimer: ReturnType<typeof setTimeout> | undefined
  let refusedTimer: ReturnType<typeof setTimeout> | undefined
  $effect(() => () => {
    clearTimeout(copiedTimer)
    clearTimeout(refusedTimer)
  })
  async function copy() {
    copied = true
    boxProblem.clear()
    clearTimeout(copiedTimer)
    clearTimeout(refusedTimer)
    copiedTimer = setTimeout(() => (copied = false), 1500)
    try {
      await api.Copy(box.text)
    } catch (e) {
      clearTimeout(copiedTimer)
      copied = false
      said(`copy: ${errorText(e)}`, { level: 'warn' })
      const refused = 'Could not copy the message. Click in it, press Cmd+A, then Cmd+C.'
      boxProblem.say(refused)
      refusedTimer = setTimeout(() => {
        if (boxProblem.text === refused) boxProblem.clear()
      }, 8000)
    }
  }

  // The clock ticks here, between the app's tells, and the time left
  // counts down from the last one, as a run does on its Stop button.
  let now = $state(Date.now())
  let toldAt = $state(Date.now())
  $effect(() => {
    void job?.seconds_left
    toldAt = Date.now()
  })
  $effect(() => {
    if (!busy) return
    const t = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(t)
  })

  function stepOf(j: DraftJob): string {
    switch (j.state) {
      case 'queued':
        return 'Waiting for the draft before it'
      case 'reading':
        return 'Reading their profile from Exa'
      case 'loading':
        return `Loading ${j.model ?? 'the language model'}`
      default:
        return `Writing with ${j.model ?? 'the language model'}`
    }
  }
  const elapsed = $derived(running ? fmtElapsed(now - new Date(running.started_at).getTime()) : '')
  const left = $derived(
    running?.seconds_left == null ? 'measuring the time left' : fmtLeft(running.seconds_left - (now - toldAt) / 1000),
  )
  // While the model writes, the box shows what it wrote so far.
  const shown = $derived(running ? (running.text ?? '').trimStart() : box.text)
  // The box grows with every piece the model writes and every key Tim
  // types, measured once the text is in it, see lib/fit.ts.
  let field = $state<HTMLTextAreaElement>()
  $effect(() => {
    void shown
    void rows
    if (field) fitNow(field)
  })
  // A failed draft says why while the app says that still stands, see
  // docs/api.md, Drafts. Not when the person says it above already, that
  // Exa has no copy of their profile, which a draft started by adding
  // their link often ends with (#115).
  const told = $derived(person.read === 'not_indexed' && !!job?.no_copy)
  const failed = $derived(job?.state === 'failed' && !told ? (job.error ?? '') : '')
  // Where in Settings the failure is fixed, when it is.
  const fixAt = { exa_key: '/app/settings', language_model: '/app/settings#language', template: '/app/settings' } as const
  const fix = $derived(job?.state === 'failed' && job.fix ? fixAt[job.fix] : '')
  // A draft the model's answer did not fit has … where its part goes, and
  // says why until the next draft.
  const problem = $derived(job?.state === 'done' ? (job.problem ?? '') : '')
  // How a draft ended badly, or why none can be written, lies over the
  // top of the box, as a save that failed does, so nothing under it moves
  // as it comes and goes (Tim, 4 December 2026). Typing in the box puts a
  // hook that did not fit away: the message is Tim's to finish.
  let putAway = $state('')
  const noDraft = $derived(noModel && person.connected && !box.text && !busy && !failed)
  const says = new Problem()
  $effect(() => {
    says.text = failed || (problem && putAway !== job?.id ? problem : '') || (noDraft ? languageWatch.state.standing.why : '')
    says.report = false
  })
  // The box is one line while it is empty and nothing is to come, so what
  // is under it stays in view. For someone connected, whose message is to
  // come, and for a draft and what came of it, it has room for that. A
  // save that failed lies over the box as it is, so nothing moves.
  const rows = $derived(person.connected || busy || says.text ? 3 : 1)
  const stateText = $derived(
    box.state === 'saving' ? 'Saving' : box.state === 'saved' ? 'Saved' : box.state === 'error' ? 'Not saved'
      : draftedAt && !busy ? `Drafted ${fmtAgo(draftedAt)}` : '',
  )
</script>

<section class="section first-message" aria-labelledby="message-{person.id}">
  <!-- How long the draft ran, about how long is left and what it does
       now stand on the message's own line, where Saved does, so nothing
       moves as a draft starts and ends. The times come first, so the
       narrow window cuts the step, whose words are in the title. They
       say "12 s in" rather than "so far", so they fit beside the label in
       the narrowest window, 346 px of person beside the rail. The beam
       and the fill are on Connect, which started it and stops it (Tim, 4
       December 2026). -->
  <div class="field-head">
    <label class="label" id="message-{person.id}" for="message-text-{person.id}">First message</label>
    {#if running}
      <span class="small state draft-progress" aria-live="polite" title="{elapsed} so far, {left}. {stepOf(running)}"><span class="meta num">{elapsed} in, {left}</span> · <span class="step">{stepOf(running)}</span></span>
    {:else}
      <span class="small state" aria-live="polite">{stateText}</span>
    {/if}
  </div>
  <div class="box">
    <textarea id="message-text-{person.id}" class="textarea" {rows} value={shown} readonly={busy}
      bind:this={field} {@attach fromAction(fit)} {@attach fromAction(pasteAsShown)} aria-busy={busy} oninput={(e) => { box.text = e.currentTarget.value; box.typed(); if (problem && job) putAway = job.id }} onblur={box.save}
      onkeydown={(e) => stepOut(e, `person-row-${person.id}`)}></textarea>
    {#if box.text && !busy}
      <button class={['btn icon copy', { copied }]} type="button" onclick={copy} aria-label={copied ? 'Copied' : 'Copy'}
        title={copied ? 'Copied' : 'Copy the whole message'}>
        <Icon name={copied ? 'check' : 'copy'} />
      </button>
    {/if}
    {#if boxProblem.text}
      <ProblemNote of={boxProblem} over />
    {:else}
      <ProblemNote of={says} over>
        {#if failed}
          <!-- A failure something in Settings fixes leads there, as the
               app says. -->
          <span class="failed">{failed}{#if fix}{' '}<a href={fix}>Open Settings</a>{/if}</span>
        {:else if says.text === problem}
          <span class="failed">{problem}</span>
        {:else}
          <!-- Nothing is drafted without the model, and this says why
               where the message would be. -->
          <span class="why">{languageWatch.state.standing.why}. <a href="/app/settings#language">Open Settings</a></span>
        {/if}
      </ProblemNote>
    {/if}
  </div>
</section>

<style>
  .first-message { display: grid; gap: var(--gap-control); }
  .state { color: var(--ink-3); font-variant-numeric: tabular-nums; }
  /* The box is as tall as the message, see lib/fit.ts, so it never
     scrolls and needs no handle to pull it longer. */
  .box { position: relative; min-width: 0; }
  .box .textarea { display: block; width: 100%; min-height: 0; resize: none; overflow-y: hidden; }
  /* The copy mark sits in the box's top right corner, there while the
     pointer is on the box or the keyboard is on the mark, the way a code
     block on GitHub shows its copy button. Its ground is the box's, so
     it never sits on the words under it unseen, and its states are every
     plain button's. */
  .box .copy {
    position: absolute; top: 4px; right: 4px; width: 30px; height: 30px; --btn: var(--field); color: var(--ink-2);
    opacity: 0; pointer-events: none;
  }
  .box:hover .copy, .copy:focus-visible, .box .copy.copied { opacity: 1; pointer-events: auto; }
  .box .copy.copied { color: var(--good); }
  /* What went wrong lies over the top of the box, beside the mark. */
  .box { --problem-end: 38px; }
  .step { color: var(--ink); }
</style>
