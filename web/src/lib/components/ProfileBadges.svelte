<script lang="ts">
  import type { Profile, Review } from '../api'
  import { PLATFORM_LABEL, PLATFORM_SHORT } from '../format'

  // Small platform tags. Confirmed ones are green, rejected ones struck out.
  let { profiles }: { profiles: Profile[] } = $props()
  // Go never sends a profile without a review. The generator's type
  // names the empty one all the same.
  const REVIEW: Record<Review, string> = { '': '', open: 'not checked yet', confirmed: 'confirmed', rejected: 'rejected' }
</script>

{#if profiles.length}
  <span class="badges">
    {#each profiles as p (p.id)}
      <span class="plat" class:ok={p.review === 'confirmed'} class:no={p.review === 'rejected'} title="{PLATFORM_LABEL[p.platform]}, {REVIEW[p.review]}">
        {PLATFORM_SHORT[p.platform]}<span class="sr-only">, {PLATFORM_LABEL[p.platform]} {REVIEW[p.review]}</span>
      </span>
    {/each}
  </span>
{/if}

<style>
  .badges { display: inline-flex; gap: 4px; flex-wrap: nowrap; }
</style>
