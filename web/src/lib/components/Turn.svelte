<script lang="ts">
  // The chevron of a button that opens what is under it. It points at the
  // row while that is folded and turns down while it is open, the way the
  // Mac's own settings have it.
  import Icon from './Icon.svelte'

  let { open }: { open: boolean } = $props()
</script>

<span class={['turn', { open }]} aria-hidden="true"><Icon name="chevron" size={14} /></span>

<style>
  .turn { display: flex; color: var(--ink-3); transition: transform .12s ease; }
  .turn.open { transform: rotate(90deg); }
  @media (prefers-reduced-motion: reduce) { .turn { transition: none; } }
</style>
