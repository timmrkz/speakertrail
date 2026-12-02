<script lang="ts">
  // How often the language model agrees with Tim: what it made of the
  // people he connected with and of those whose profile he rejected
  // himself, and Compare, which judges those of them it has not judged yet.
  // Counted, never promised. See internal/judge and docs/fit-score.md.
  import { judging, judgeWatch } from '../judging.svelte'
  import { fmtLeft, plural } from '../format'
  import Busy from './Busy.svelte'
  import Icon from './Icon.svelte'
  import ProblemNote from './ProblemNote.svelte'

  $effect(() => judgeWatch.watch())
  let a = $derived(judgeWatch.agreement)
  let job = $derived(judging(judgeWatch.job) && judgeWatch.job.from === 'decided' ? judgeWatch.job : null)
  // Another judging under way, Judge on People or a run's, which the
  // comparing waits for.
  let other = $derived(judging(judgeWatch.job) && !job)
  let connected = $derived(a ? a.connected.ask + a.connected.maybe + a.connected.no : 0)
  let rejected = $derived(a ? a.rejected.ask + a.rejected.maybe + a.rejected.no : 0)
  let label = $derived(job ? 'Comparing' : 'Compare')
  let title = $derived.by(() => {
    if (job) return `Judging ${job.done} of ${job.total}${job.seconds_left !== null ? `, ${fmtLeft(job.seconds_left)}` : ''}. Click to stop`
    if (other) return 'The language model is judging other people now. Compare once it is done'
    if (!a?.unjudged) return 'Every person you decided on is judged'
    return `Have the language model judge the ${plural(a.unjudged, 'person', 'people')} you connected with or rejected that it has not judged yet, to see how often it agrees with you`
  })
</script>

<div class="agreement">
  <p class="said">
    {#if !a}
      &nbsp;
    {:else if !connected && !rejected}
      Not compared with your decisions yet.
    {:else}
      {#if connected}Of {plural(connected, 'person', 'people')} you connected with, it would ask <b class="num">{a.connected.ask}</b>, maybe {a.connected.maybe}, not {a.connected.no}.{/if}
      {#if rejected}Of {plural(rejected, 'person', 'people')} you rejected yourself, it turns down <b class="num">{a.rejected.no}</b>, maybe {a.rejected.maybe}, would ask {a.rejected.ask}.{/if}
    {/if}
  </p>
  <button class="btn" type="button" {title} aria-label={label} disabled={judgeWatch.busy || other || (!job && !a?.unjudged)}
    onclick={() => void (job ? judgeWatch.stop() : judgeWatch.start('decided'))}>
    {#if job}<Busy fraction={job.fraction} />{/if}
    <Icon name="judge" />{label}
  </button>
</div>
<ProblemNote of={judgeWatch.problem} />

<style>
  .agreement { display: flex; align-items: center; justify-content: space-between; gap: var(--gap-control); }
  .said { margin: 0; font-size: 13px; color: var(--ink-2); font-variant-numeric: tabular-nums; }
  .said b { color: var(--ink); }
  .agreement .btn { flex: none; }
</style>
