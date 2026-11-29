<script lang="ts">
  import { tick, untrack } from 'svelte'
  import { api, type PointsOf, type Round, type Rounds } from '../api'
  import { fmtDateTime, plural } from '../format'
  import { bringIntoView, undoHistory } from '../history.svelte'
  import { Load } from '../load.svelte'
  import { Problem } from '../problem.svelte'
  import { toast } from '../toast.svelte'
  import Confirm from './Confirm.svelte'
  import Icon from './Icon.svelte'
  import Info from './Info.svelte'
  import ProblemNote from './ProblemNote.svelte'

  // Rounds of tuning the searches with Claude, docs/fit-score.md. Tim
  // pastes the block Claude ends a round with, Apply puts it in place
  // whole, and every round stays listed with what it changed and the text
  // pasted, so the history of how the searches changed is in one place
  // (Tim, 29 November 2026). Take back undoes the newest. Points now
  // shows the points of the fit the rounds set, and Back to the start
  // puts them where they began, a step of Undo. The app reads and checks
  // the text, the window only shows what it answers.
  const rounds = new Load<Rounds>()
  rounds.run(api.rounds)
  // Undo and Redo in the Edit menu may change the points, so they read
  // again, and come into view when they were what changed.
  const undoneAt = undoHistory.changed
  $effect(() => {
    if (undoHistory.changed === undoneAt) return
    untrack(() => void rounds.run(api.rounds, { quiet: true }))
  })
  let pointsRow: HTMLElement | undefined = $state()
  $effect(() => {
    if (undoHistory.reveal((t) => t.kind === 'points')) void tick().then(() => pointsRow && bringIntoView(pointsRow, 'nearest'))
  })

  let text = $state('')
  // The round shown open: the one just applied.
  let open = $state<number | null>(null)
  const problem = new Problem()
  let applying = $state(false)
  let field: HTMLTextAreaElement | undefined = $state()
  // The number in the first line, so Apply says which round it applies.
  // Only a label: the app reads the round.
  let n = $derived(/^\s*speaker trail round (\d{1,4})\b/i.exec(text)?.[1])

  function said(r: Round): string {
    const parts: string[] = []
    if (r.adds.length) parts.push(`${plural(r.adds.length, 'search', 'searches')} added`)
    if (r.paused) parts.push(`${r.paused} paused`)
    if (r.points.length) parts.push('points changed')
    return parts.join(', ') || 'Nothing to pause any more'
  }

  // A part's points are what it gives at most, a signal's what it gives.
  const named = (p: PointsOf) => (p.part ? `${p.label}, at most` : p.label)

  async function apply(e: SubmitEvent) {
    e.preventDefault()
    if (!text.trim()) {
      problem.needs('Paste a round from Claude, starting with Speaker Trail round')
      field?.focus()
      return
    }
    applying = true
    problem.clear()
    try {
      const r = await api.applyRound(text)
      rounds.data = r
      open = r.rounds[0]?.n ?? null
      text = ''
      toast.show(`Applied round ${r.rounds[0].n}: ${said(r.rounds[0])}`)
    } catch (err) {
      problem.say(err)
    } finally {
      applying = false
    }
  }

  let taking = $state(false)
  // Take back asks first: what it removes is not a step of Undo, and a
  // search it paused because it found people cannot be pasted again.
  let asking = $state<Round | null>(null)
  const backProblem = new Problem()
  async function takeBack(r: Round) {
    asking = null
    taking = true
    backProblem.clear()
    try {
      const b = await api.takeBackRound(r.n)
      rounds.data = b
      const parts = [
        b.Removed && `${plural(b.Removed, 'search', 'searches')} removed`,
        b.Paused && `${b.Paused} paused, since they found people`,
        b.Resumed && `${b.Resumed} running again`,
        b.Points && 'points back as before',
      ].filter(Boolean)
      toast.show(`Took back round ${r.n}${parts.length ? `: ${parts.join(', ')}` : ''}`)
    } catch (err) {
      backProblem.failed(err)
    } finally {
      taking = false
    }
  }

  let starting = $state(false)
  const startProblem = new Problem()
  async function toStart() {
    starting = true
    startProblem.clear()
    try {
      rounds.data = await api.pointsToStart()
      toast.show('Points back to the start')
    } catch (err) {
      startProblem.failed(err)
    } finally {
      starting = false
    }
  }
</script>

<section class="group" aria-labelledby="rounds-head">
  <div class="headrow">
    <h2 id="rounds-head">Rounds</h2>
    <span class="ask">
      <Info label="About rounds" side="left">
        A round is a pass of tuning the searches and the points of the fit with Claude, from a report with
        People on. Paste the block Claude ends it with and Apply. The whole round is put in place, or nothing
        when a line is not one the app knows. Take back undoes the newest round.
      </Info>
    </span>
  </div>
  <div class="list">
    <form class="paste" onsubmit={apply} novalidate>
      <label class="sr-only" for="round-text">A round from Claude</label>
      <textarea bind:this={field} bind:value={text} id="round-text" class="textarea" rows={text ? Math.min(14, text.split('\n').length + 1) : 3}
        placeholder="Paste a round from Claude" spellcheck="false" autocomplete="off" maxlength="4000"
        oninput={() => problem.clear()} aria-invalid={problem.text ? 'true' : undefined} aria-describedby={problem.text ? 'round-err' : undefined}></textarea>
      <ProblemNote of={problem} id="round-err" />
      <div class="end">
        <button class="btn primary" type="submit" disabled={applying} aria-disabled={!text.trim() ? 'true' : undefined}>
          {applying ? 'Applying' : n ? `Apply round ${n}` : 'Apply'}
        </button>
      </div>
    </form>
    {#if rounds.error && !rounds.data}
      <p class="field-error row">{rounds.error}</p>
    {/if}
    {#each rounds.data?.rounds ?? [] as r (r.n + r.at)}
      <details class="round" class:back={!!r.taken_back} open={open === r.n && !r.taken_back} data-round={r.n}>
        <summary>
          <span class="turn" aria-hidden="true"><Icon name="chevron" size={14} /></span>
          <span class="what">
            <b>Round {r.n}</b>
            <span class="small sub">{fmtDateTime(r.at)} · {said(r)}{r.taken_back ? ` · taken back ${fmtDateTime(r.taken_back)}` : ''}</span>
          </span>
          {#if r.newest}
            <button class="btn sm" type="button" disabled={taking} onclick={(e) => { e.preventDefault(); asking = r }}
              title="Undo this round: the searches it added go, or pause once they found people, the searches it paused run again, and its points go back">
              {taking ? 'Taking back' : 'Take back'}
            </button>
          {/if}
        </summary>
        <div class="body">
          {#if r.adds.length}
            <p><span class="label">Added</span> {r.adds.join(', ')}</p>
          {/if}
          {#if r.pauses.length}
            <p><span class="label">Paused</span> {r.pauses.join(', ')}, in every city</p>
          {/if}
          {#each r.points as p (p.key)}
            <p class="pts"><span>{named(p)}</span><span class="num">{p.before ?? ''} → {p.points}</span></p>
          {/each}
          <pre class="text">{r.text}</pre>
        </div>
        {#if r.newest && backProblem.text}<div class="body"><ProblemNote of={backProblem} /></div>{/if}
      </details>
    {/each}
    {#if rounds.data}
      {@const now = rounds.data.points_now}
      <div class="now" bind:this={pointsRow}>
        <span class="what">
          <b>Points now</b>
          <span class="small sub">{[...now.parts, ...now.signals].map((p) => `${p.label} ${p.points}`).join(' · ')}</span>
        </span>
        <button class="btn sm" type="button" disabled={starting} aria-disabled={now.start ? 'true' : undefined}
          onclick={() => !now.start && toStart()} title={now.start ? 'The points are where they began' : 'Set the points where they began, before any round'}>
          {starting ? 'Going back' : 'Back to the start'}
        </button>
        {#if startProblem.text}<div class="full"><ProblemNote of={startProblem} /></div>{/if}
      </div>
    {/if}
  </div>
</section>

{#if asking}
  {@const r = asking}
  <Confirm title={`Take back round ${r.n}?`} oncancel={() => (asking = null)}>
    <p>
      The searches it added go, and so do those made from them in other cities. Those that found people stay,
      paused. The searches it paused run again{r.points.length ? ', and its points go back' : ''}. Undo cannot
      bring the round back, and a round whose searches stay cannot be pasted again.
    </p>
    {#snippet actions()}
      <button class="btn" type="button" onclick={() => (asking = null)}>Cancel</button>
      <button class="btn danger" type="button" onclick={() => takeBack(r)}>Take back</button>
    {/snippet}
  </Confirm>
{/if}

<style>
  .group { display: grid; gap: 10px; }
  .group h2 { font-size: 15px; margin: 0; }
  .headrow { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
  .headrow .ask { align-self: flex-start; margin: 1px 1px 0 0; }
  .paste { display: grid; gap: var(--gap-control); padding: 14px 16px; min-width: 0; }
  /* Claude's block reads as it was written, line for line. */
  .paste .textarea, .text { font-family: var(--mono); font-size: 13px; line-height: 1.55; }
  .paste .textarea { display: block; width: 100%; resize: vertical; }
  .end { display: flex; justify-content: flex-end; }
  .row { padding: 12px 16px; }
  .round summary { display: flex; align-items: center; gap: 8px; padding: 12px 16px; cursor: pointer; list-style: none; min-width: 0; }
  .round summary::-webkit-details-marker { display: none; }
  .turn { display: inline-flex; color: var(--ink-3); transition: transform .15s; }
  .round[open] .turn { transform: rotate(90deg); }
  .what { display: grid; gap: 1px; min-width: 0; flex: 1; }
  .what b { font-weight: 600; }
  .sub { color: var(--ink-2); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .back .what { opacity: .6; }
  .body { display: grid; gap: 8px; padding: 0 16px 14px 38px; min-width: 0; font-size: 14px; }
  .body p { margin: 0; overflow-wrap: anywhere; }
  .body .label { margin-right: 6px; }
  .pts { display: flex; justify-content: space-between; gap: 12px; }
  .pts .num { color: var(--ink-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .now { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 16px; padding: 12px 16px; min-width: 0; }
  .now .full { flex-basis: 100%; }
  .text { margin: 0; padding: 10px 12px; background: var(--surface-2); border-radius: var(--radius-sm, 8px); white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
  @media (prefers-reduced-motion: reduce) { .turn { transition: none; } }
</style>
