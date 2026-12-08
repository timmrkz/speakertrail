<script lang="ts">
  // A picture removed from a report, in the tile it had, saying so and
  // offering itself back for ten seconds, in the one fill the app has,
  // running down to nothing, see Busy. Then onend, and the grid closes
  // over it. Ported from FrameFairy's Removed.svelte, which a clip's row
  // wears there too. Nothing vanishes under the pointer.
  import Busy from './Busy.svelte'
  import Icon from './Icon.svelte'

  // busy says Put it back was pressed and the app has not answered yet.
  let { onputback, onend, busy = false }: { onputback?: () => void; onend?: () => void; busy?: boolean } = $props()

  // How long it can be put back, in seconds, FrameFairy's secondThoughts.
  const secondThoughts = 10
</script>

<div class="gone">
  <Icon name="trash" />
  <span class="what">Removed</span>
  <button class="back" type="button" onclick={() => onputback?.()} aria-busy={busy} disabled={busy}>{busy ? 'Putting it back' : 'Put it back'}</button>
  <Busy drain={secondThoughts} {onend} />
</div>

<style>
  /* It fills the tile, the words over each other in its middle, in the
     red of what was taken away. */
  .gone {
    position: absolute; inset: 0; isolation: isolate; overflow: hidden;
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 6px;
    border-radius: 8px; background: var(--bad-soft); color: var(--bad);
    --lit: var(--bad);
    --wash-from: color-mix(in srgb, var(--bad) 12%, transparent);
    --wash-to: color-mix(in srgb, var(--bad) 24%, transparent);
  }
  /* The word is the ink, not the red: the red over the red of the fill
     read at 3.2 to 1, 3.6 with the red before #d11c1c, both under 4.5.
     The tile and its fill still say it in red. */
  .what { font-weight: 600; color: var(--ink); }
  .back {
    border: 0; background: none; padding: 2px 6px; border-radius: 6px; font: inherit; font-size: 13px;
    color: var(--ink); cursor: pointer; text-decoration: underline; text-underline-offset: 3px;
  }
  .back:hover { background: var(--hover); }
  .back:active { background: var(--press); }
</style>
