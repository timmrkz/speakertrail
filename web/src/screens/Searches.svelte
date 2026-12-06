<script lang="ts">
  import { tick, untrack } from 'svelte'
  import { api, ApiError, type Searches, type Source, type TopByFit } from '../lib/api'
  import { fmtAgo, fmtDay, plural } from '../lib/format'
  import { bringIntoView, undoHistory } from '../lib/history.svelte'
  import { Load } from '../lib/load.svelte'
  import { Problem } from '../lib/problem.svelte'
  import { toast } from '../lib/toast.svelte'
  import EmptyState from '../lib/components/EmptyState.svelte'
  import Exclusions from '../lib/components/Exclusions.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import ProblemNote from '../lib/components/ProblemNote.svelte'
  import SearchInput from '../lib/components/SearchInput.svelte'
  import Skeleton from '../lib/components/Skeleton.svelte'

  // Profile searches: a kind of person and a place, like "Yogalehrerin
  // Köln". Each is one call to Exa, and a run takes the ten that are due.
  // The server sends them in the order runs take them, with the counts,
  // and this only draws them, issue #106.
  const searches = new Load<Searches>()
  // A person's "Found by" links here with the search's words, so the
  // list opens on that search. q is what the field holds, asked what was
  // asked for once typing paused.
  let q = $state(new URLSearchParams(location.search).get('q') ?? '')
  let asked = $state(untrack(() => q))
  const load = () => api.searches(asked.trim())
  let reload = $state(0)
  $effect(() => {
    void reload
    void asked
    untrack(() => searches.run(load, { quiet: !!searches.data }))
  })
  $effect(() => {
    document.title = 'Searches · Speaker Trail'
  })
  // What Undo and Redo in the Edit menu took back or did again shows at
  // once. Only a change after Searches opened counts.
  const undoneAt = undoHistory.changed
  $effect(() => {
    if (undoHistory.changed === undoneAt) return
    untrack(() => searches.run(load, { quiet: true }))
  })
  // A search Undo or Redo changed comes into view once the list holds it.
  $effect(() => {
    const ids = (searches.data?.sources ?? []).map((s) => s.id)
    const t = undoHistory.reveal((t) => t.kind === 'search' && ids.includes(t.id))
    if (t?.kind !== 'search') return
    void tick().then(() => {
      const row = document.querySelector<HTMLElement>(`li.search[data-id="${t.id}"]`)
      if (row) bringIntoView(row)
    })
  })

  let shown = $derived(searches.data?.sources ?? [])
  let all = $derived(searches.data?.all ?? 0)
  let top = $derived(searches.data?.top)

  let newQuery = $state('')
  // What went wrong adding says so under the field, and pausing or
  // resuming a search on its row, see lib/problem.svelte.ts.
  const addProblem = new Problem()
  let addBusy = $state(false)
  let field: HTMLInputElement | undefined = $state()

  async function add(e: SubmitEvent) {
    e.preventDefault()
    const input = newQuery.trim()
    if (!input) {
      addProblem.needs('Enter a kind of person and a place, like Yogalehrerin Köln')
      field?.focus()
      return
    }
    addBusy = true
    addProblem.clear()
    try {
      const s = await api.addProfileSearch(input)
      newQuery = ''
      toast.show(`Added ${s.query}`)
      // Where the server puts it, in view.
      void searches
        .run(load, { quiet: true })
        .then(tick)
        .then(() => {
          const row = document.querySelector<HTMLElement>(`li.search[data-id="${s.id}"]`)
          if (row) bringIntoView(row)
        })
    } catch (err) {
      // One that is there already is not something that went wrong.
      if (err instanceof ApiError && err.status === 409) addProblem.needs(err.message)
      else addProblem.say(err)
    } finally {
      addBusy = false
    }
  }

  // Pausing is undone with the same button, or Undo in the Edit menu. The
  // row shows the answer at once, and moves to where the server puts it,
  // at the end, once the list is read again.
  let busy = $state<number | null>(null)
  const rowProblem = new Problem()
  let failedOn = $state<number | null>(null)
  async function toggle(s: Source) {
    busy = s.id
    rowProblem.clear()
    failedOn = s.id
    try {
      const n = await api.patchSource(s.id, { paused: s.status !== 'retired' })
      if (searches.data) searches.data = { ...searches.data, sources: shown.map((x) => (x.id === n.id ? n : x)) }
      void searches.run(load, { quiet: true })
    } catch (err) {
      rowProblem.failed(err)
    } finally {
      busy = null
    }
  }

  function line(s: Source): string {
    const parts: string[] = []
    if (s.made_from) parts.push(`Made from ${s.made_from}`)
    if (s.round) parts.push(`From round ${s.round}`)
    if (s.last_checked_at) {
      parts.push(plural(s.people, 'person', 'people'))
      parts.push(`ran ${fmtAgo(s.last_checked_at)}`)
    } else {
      parts.push('Not run yet')
    }
    if (s.status !== 'retired' && s.next_check_at && new Date(s.next_check_at) > new Date()) parts.push(`next ${fmtDay(s.next_check_at)}`)
    if (s.status === 'retired' && s.paused_why) parts.push(s.paused_why)
    return parts.join(' · ')
  }

  // The line of How we know it works in docs/fit-score.md.
  function topLine(t: TopByFit): string {
    if (t.last === 1) return `Your last connection was ${t.top ? '' : 'not '}in the top ${t.of} by fit`
    return `Of your last ${t.last} connections, ${t.top} ${t.top === 1 ? 'was' : 'were'} in the top ${t.of} by fit`
  }
</script>

<div class="page">
  <div class="page-body">

  <form class="add" onsubmit={add} novalidate>
    <label class="sr-only" for="new-search">New search</label>
    <input bind:this={field} bind:value={newQuery} id="new-search" class="input" type="text" placeholder="Yogalehrerin Köln" autocomplete="off"
      maxlength="200" aria-invalid={addProblem.text ? 'true' : undefined} aria-describedby={addProblem.text ? 'search-err' : undefined}
      title="A kind of person and a place. Exa finds their LinkedIn profiles, and only people in NRW who were active lately and run their own business are kept" />
    <button class="btn primary" type="submit" disabled={addBusy}><Icon name="plus" />{addBusy ? 'Adding' : 'Add'}</button>
  </form>
  <ProblemNote of={addProblem} id="search-err" />

  <Exclusions />

  {#if searches.error && !searches.data}
    <EmptyState icon="alert" tone="bad" title="Could not load the searches" text={searches.error}>
      <button class="btn" type="button" onclick={() => reload++}><Icon name="refresh" />Try again</button>
    </EmptyState>
  {:else if !searches.data}
    <Skeleton count={7} />
  {:else if !all}
    <EmptyState icon="search" title="No searches yet" text="Add one above, like Personal Trainer Düsseldorf." />
  {:else}
    <div class="group">
    {#if all > 8 || q}
      <SearchInput bind:value={q} placeholder="Find a search" label="Find a search" onsearch={(v) => (asked = v)} />
    {/if}
    <p class="summary">{plural(all, 'search', 'searches')}{searches.data.led_to_connections ? `, ${searches.data.led_to_connections} led to connections` : ''}{searches.data.paused ? `, ${searches.data.paused} paused` : ''}</p>
    {#if top?.last}
      <p class="summary top" title="How well the fit orders People: where People showed whom you connected with, when you did. At least half is the aim">{topLine(top)}</p>
    {/if}
    {#if !shown.length}
      <EmptyState icon="search" title="No search matches" text="Try another word." />
    {:else}
      <ul class="list">
        {#each shown as s (s.id)}
          <li class="search" class:paused={s.status === 'retired'} data-id={s.id}>
            <span class="what">
              <b class="ellipsis">{s.query}</b>
              <span class="ellipsis sub">{#if s.people_connected}<span class="connected">{s.people_connected} connected</span>{' · '}{/if}{line(s)}</span>
              {#if s.health === 'error' || s.health === 'warning'}
                <span class="ellipsis note" class:bad={s.health === 'error'} title={s.health_note}>{s.health_note}</span>
              {/if}
            </span>
            <button class="btn sm quiet toggle" type="button" onclick={() => toggle(s)} disabled={busy === s.id}
              title={s.status === 'retired' ? 'Runs take this search again' : 'Runs leave this search out until you resume it'}>
              {s.status === 'retired' ? 'Resume' : 'Pause'}
            </button>
            {#if failedOn === s.id && rowProblem.text}<div class="failed"><ProblemNote of={rowProblem} /></div>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    </div>
  {/if}
</div>
</div>

<style>
  .add { display: flex; gap: var(--gap-control); }
  .add .input { flex: 1; min-width: 0; }
  .add .btn { flex: none; }
  .summary { font-size: 13px; color: var(--ink-2); }
  .search {
    display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 12px; align-items: center;
    padding: 12px 16px;
  }
  .what { display: grid; gap: 1px; min-width: 0; }
  .what b { font-weight: 600; }
  .sub { font-size: 13px; color: var(--ink-2); font-variant-numeric: tabular-nums; }
  .connected { color: var(--good); font-weight: 600; }
  .note { font-size: 12px; color: var(--warn); }
  .note.bad { color: var(--bad); }
  .paused .what { opacity: .5; }
  .failed { grid-column: 1 / -1; min-width: 0; }
  /* Room for the longer word, so the button keeps its width. */
  @media (max-width: 520px) { .search { padding: 12px 14px; } }
</style>
