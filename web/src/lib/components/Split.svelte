<script lang="ts" module>
  import type { IconName } from './Icon.svelte'

  export type Way = { value: string; label: string; icon: IconName }
</script>

<script lang="ts">
  // A button whose work can be done one of two ways, like a newer build
  // downloaded from GitHub or made on this Mac. Its word half, handed in,
  // does the work. Its icon half wears the icon of the way it is done now,
  // and a click on it turns to the other at once, with no list between: a
  // list of two is one click too many. The icon stands at the right end,
  // so it stays under the pointer when the words change length, and the
  // next click turns it back. Ported from The Ether Times' Split.svelte,
  // which also puts the icon on the left where the row grows to the right.
  // No row here does. The beam of the work runs on the word half, the
  // control that started it, see Busy.svelte.
  //
  // With one way there is no icon half and the word half is a plain
  // button.
  import type { Snippet } from 'svelte'
  import { fly } from 'svelte/transition'
  import Icon from './Icon.svelte'

  let {
    ways,
    value,
    onturn,
    disabled = false,
    children,
  }: {
    // The two ways, or none where there is nothing to turn to.
    ways: Way[]
    // The one it is done now. The caller sets it on onturn, so the icon
    // never says what the button does not do.
    value: string
    onturn: (value: string) => void
    disabled?: boolean
    // The word half, a .btn.
    children: Snippet
  } = $props()

  const now = $derived(ways.find((w) => w.value === value) ?? ways[0])
  const other = $derived(ways.find((w) => w !== now))
  const roll = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 180
</script>

<span class={['split', { whole: !other }]}>
  {@render children()}
  {#if now && other}
    <button class="btn icon flip" type="button" aria-label="{now.label}. Switch to {other.label}" title="{now.label}. A click switches to {other.label}"
      {disabled} onclick={() => onturn(other.value)}>
      {#key now.icon}
        <!-- The icon now rolls up and out, and the other comes after it. -->
        <span in:fly={{ y: 26, opacity: 1, duration: roll }} out:fly={{ y: -26, opacity: 1, duration: roll }}><Icon name={now.icon} /></span>
      {/key}
    </button>
  {/if}
</span>

<style>
  .split { display: flex; flex: none; }
  /* The halves meet with no corners and share one line, drawn where they
     meet since a button has none of its own. */
  .split:not(.whole) > :global(.btn:first-child) { border-top-right-radius: 0; border-bottom-right-radius: 0; }
  .flip { display: grid; margin-left: calc(-1 * var(--line-w)); border-top-left-radius: 0; border-bottom-left-radius: 0; overflow: hidden; }
  .split:not(.whole) > .flip { border-left-color: var(--line-strong); }
  .flip > span { grid-area: 1 / 1; place-self: center; }
  /* The shared line is the primary button's where one half is. */
  .split > :global(.btn.primary) { z-index: 1; }
</style>
