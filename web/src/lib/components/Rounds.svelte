<script lang="ts">
  import { tick, untrack } from 'svelte'
  import { api, type PointsOf, type Round, type Rounds } from '../api'
  import { dayKey, fmtDateTime, fmtShortDayKey, plural } from '../format'
  import { bringIntoView, undoHistory } from '../history.svelte'
  import { Load } from '../load.svelte'
  import { Problem } from '../problem.svelte'
  import { toast } from '../toast.svelte'
  import Confirm from './Confirm.svelte'
  import Icon from './Icon.svelte'
  import Info from './Info.svelte'
  import ProblemNote from './ProblemNote.svelte'
  import Sheet from './Sheet.svelte'

  // Rounds of tuning the searches with Claude, docs/fit-score.md. Tim
  // pastes the block Claude ends a round with, Apply puts it in place
  // whole, and every round stays with what it changed and the text pasted
  // (Tim, 29 November 2026). The page shows the newest few, one line each,
  // and All rounds opens the whole history in a sheet, so a hundred rounds
  // never take over Settings. A round opens to what it changed, and the
  // newest one in place to Take back. The points the rounds set close the
  // card, with Back to the start once they moved. The app reads and checks
  // the text, the window only shows what it answers.
  const rounds = new Load<Rounds>()
  rounds.run(api.Rounds)
  // Undo and Redo in the Edit menu may change the points, so they read
  // again, and come into view when they were what changed.
  const undoneAt = undoHistory.changed
  $effect(() => {
    if (undoHistory.changed === undoneAt) return
    untrack(() => void rounds.run(api.Rounds, { quiet: true }))
  })
  let pointsRow: HTMLElement | undefined = $state()
  $effect(() => {
    if (undoHistory.reveal((t) => t.kind === 'points')) void tick().then(() => pointsRow && bringIntoView(pointsRow, 'nearest'))
  })

  // How many rounds the page shows. The rest are under All rounds.
  const SHOWN = 3
  const list = $derived(rounds.data?.rounds ?? [])
  let all = $state(false)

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
    if (r.rejected) parts.push(`${plural(r.rejected, 'person', 'people')} rejected`)
    if (r.points.length) parts.push('points changed')
    return parts.join(', ') || 'Nothing to change any more'
  }

  // A part's points are what it gives at most, a signal's what it gives.
  const named = (p: PointsOf) => (p.part ? `${p.label}, at most` : p.label)

  async function apply(e: SubmitEvent) {
    e.preventDefault()
    if (!text.trim()) return
    applying = true
    problem.clear()
    try {
      const r = await api.ApplyRound(text)
      rounds.data = r
      open = r.rounds[0]?.n ?? null
      text = ''
      toast.show(`Applied round ${r.rounds[0].n}: ${said(r.rounds[0])}`)
    } catch (err) {
      problem.say(err)
      field?.focus()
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
      const b = await api.TakeBackRound(r.n)
      rounds.data = b
      const parts = [
        b.Removed && `${plural(b.Removed, 'search', 'searches')} removed`,
        b.Paused && `${b.Paused} paused, since they found people`,
        b.Resumed && `${b.Resumed} running again`,
        b.Unrejected && `${plural(b.Unrejected, 'person', 'people')} open again`,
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
      rounds.data = await api.PointsToStart()
      toast.show('Points back to the start')
    } catch (err) {
      startProblem.failed(err)
    } finally {
      starting = false
    }
  }
</script>

<!-- One round, one line until it is opened, the same on the page and in
     the sheet. -->
{#snippet row(r: Round)}
  <details class="round" class:back={!!r.taken_back} open={open === r.n && !r.taken_back} data-round={r.n}>
    <summary title={fmtDateTime(r.at)}>
      <span class="turn" aria-hidden="true"><Icon name="chevron" size={14} /></span>
      <b class="tab">Round {r.n}</b>
      <span class="said">{r.taken_back ? 'Taken back' : said(r)}</span>
      <span class="when small tab">{fmtShortDayKey(dayKey(r.at))}</span>
    </summary>
    <div class="body">
      {#if r.adds.length}
        <p><span class="label">Added</span> {r.adds.join(', ')}</p>
      {/if}
      {#if r.pauses.length}
        <p><span class="label">Paused</span> {r.pauses.join(', ')}, in every city</p>
      {/if}
      {#if r.rejected}
        <p><span class="label">Rejected</span> {plural(r.rejected, 'person', 'people')}, under Rejected in People</p>
        {#if r.rejected_names.length}
          <p class="names small" data-personal>{r.rejected_names.join(', ')}</p>
        {/if}
      {/if}
      {#each r.points as p (p.key)}
        <p class="pts"><span>{named(p)}</span><span class="tab">{p.before ?? ''} → {p.points}</span></p>
      {/each}
      <pre class="text">{r.text}</pre>
      {#if r.taken_back}
        <p class="small faint">Taken back {fmtDateTime(r.taken_back)}</p>
      {:else if r.newest}
        <div class="end">
          <button class="btn" type="button" disabled={taking} aria-haspopup="dialog" onclick={() => (asking = r)}
            title="Undo this round: the searches it added go, or pause once they found people, the searches it paused run again, the people it rejected are open again, and its points go back">
            {taking ? 'Taking back' : 'Take back'}
          </button>
        </div>
        <ProblemNote of={backProblem} />
      {/if}
    </div>
  </details>
{/snippet}

<section class="group" aria-labelledby="rounds-head">
  <div class="headrow">
    <h2 id="rounds-head">Rounds</h2>
    <span class="ask">
      <Info label="About rounds" side="left">
        A round is a pass of tuning the searches and the points of the fit with Claude, from a report with
        People on. Paste the block Claude ends it with and Apply. The whole round is put in place, or nothing
        when a line is not one the app knows. Open the newest round to take it back.
      </Info>
    </span>
  </div>
  <div class="list">
    <form class="paste" onsubmit={apply} novalidate>
      <label class="sr-only" for="round-text">A round from Claude</label>
      <textarea bind:this={field} bind:value={text} id="round-text" class="textarea" rows={text ? Math.min(14, text.split('\n').length + 1) : 2}
        placeholder="Paste a round from Claude" spellcheck="false" autocomplete="off" maxlength="4000"
        oninput={() => problem.clear()} aria-invalid={problem.text ? 'true' : undefined} aria-describedby={problem.text ? 'round-err' : undefined}></textarea>
      <ProblemNote of={problem} id="round-err" />
      <!-- Apply comes with something to apply. -->
      {#if text.trim()}
        <div class="end">
          <button class="btn primary" type="submit" disabled={applying}>
            {applying ? 'Applying' : n ? `Apply round ${n}` : 'Apply'}
          </button>
        </div>
      {/if}
    </form>
    {#if rounds.error && !rounds.data}
      <p class="field-error pad">{rounds.error}</p>
    {/if}
    {#each list.slice(0, SHOWN) as r (r.n + r.at)}
      {@render row(r)}
    {/each}
    {#if list.length > SHOWN}
      <button class="disclose" type="button" aria-haspopup="dialog" onclick={() => (all = true)}>
        <span>All {list.length} rounds</span>
        <span class="chev" aria-hidden="true"><Icon name="chevron" size={14} /></span>
      </button>
    {/if}
    {#if rounds.data}
      {@const now = rounds.data.points_now}
      <div class="now" bind:this={pointsRow}>
        <span class="what">
          <b>Points</b>
          <span class="small sub tab">{[...now.parts, ...now.signals].map((p) => `${p.label} ${p.points}`).join(' · ')}</span>
        </span>
        {#if !now.start}
          <button class="btn" type="button" disabled={starting} onclick={toStart} title="Set the points where they began, before any round. Undo brings these back">
            {starting ? 'Going back' : 'Back to the start'}
          </button>
        {/if}
        {#if startProblem.text}<div class="full"><ProblemNote of={startProblem} /></div>{/if}
      </div>
    {/if}
  </div>
</section>

{#if all}
  <Sheet label="All rounds" onclose={() => (all = false)}>
    {#snippet head()}<h2 class="sheet-title">All rounds</h2>{/snippet}
    <div class="list">
      {#each list as r (r.n + r.at)}
        {@render row(r)}
      {/each}
    </div>
  </Sheet>
{/if}

{#if asking}
  {@const r = asking}
  <Confirm title={`Take back round ${r.n}?`} oncancel={() => (asking = null)}>
    <p>
      The searches it added go, and so do those made from them in other cities. Those that found people stay,
      paused. The searches it paused run again{r.rejected ? ', the people it rejected are open again' : ''}{r.points.length ? ', and its points go back' : ''}. Undo cannot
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
  .paste { display: grid; gap: var(--gap-control); padding: 12px 16px; min-width: 0; }
  /* Claude's block reads as it was written, line for line. */
  .paste .textarea, .text { font-family: var(--mono); font-size: 13px; line-height: 1.55; }
  .paste .textarea { display: block; width: 100%; resize: vertical; }
  .end { display: flex; justify-content: flex-end; }
  .pad { padding: 12px 16px; margin: 0; }
  .tab { font-variant-numeric: tabular-nums; }
  /* A round is one line: its number, what it did, and the day at the end. */
  .round summary { display: flex; align-items: center; gap: 8px; padding: 10px 16px; cursor: pointer; list-style: none; min-width: 0; }
  .round summary::-webkit-details-marker { display: none; }
  .round summary:hover, .disclose:hover { background: var(--hover); }
  .round summary:active, .disclose:active { background: var(--press); }
  .round summary b { font-weight: 600; white-space: nowrap; }
  .said { flex: 1; min-width: 0; color: var(--ink-2); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .when { color: var(--ink-3); white-space: nowrap; }
  .turn, .chev { display: inline-flex; color: var(--ink-3); transition: transform .15s; }
  .round[open] .turn { transform: rotate(90deg); }
  .back b, .back .said { opacity: .6; }
  .body { display: grid; gap: 8px; padding: 0 16px 14px 38px; min-width: 0; font-size: 14px; }
  .body p { margin: 0; overflow-wrap: anywhere; }
  .body .label { margin-right: 6px; }
  .pts { display: flex; justify-content: space-between; gap: 12px; }
  .pts .tab { color: var(--ink-2); white-space: nowrap; }
  .text { margin: 0; padding: 10px 12px; background: var(--surface-2); border-radius: var(--radius-sm, 8px); white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
  /* All rounds leads on to the sheet, the way a row in the Mac's own
     settings leads on, as Downloaded models does. */
  .disclose { display: flex; align-items: center; justify-content: space-between; gap: 8px; width: 100%; padding: 10px 16px; border: none; border-radius: 0; background: transparent; color: var(--ink-2); font: inherit; text-align: left; cursor: pointer; }
  .now { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 16px; padding: 12px 16px; min-width: 0; }
  .now .what { display: grid; gap: 1px; min-width: 0; flex: 1 1 220px; }
  .now .what b { font-weight: 600; }
  .now .sub { color: var(--ink-2); overflow-wrap: anywhere; }
  .now .full { flex-basis: 100%; }
  .sheet-title { font-size: 15px; margin: 0; }
  @media (prefers-reduced-motion: reduce) { .turn, .chev { transition: none; } }
</style>
