<script lang="ts">
  import { sheet } from '../sheet'
  import type { Snippet } from 'svelte'
  import { fromAction } from 'svelte/attachments'
  import Icon from './Icon.svelte'

  // A panel that slides in from the right, over the window.
  // Mount it to open it. It closes on Escape, the scrim and the close button.
  let {
    label,
    onclose,
    head,
    children,
    personal = false,
  }: {
    label: string
    onclose: () => void
    head?: Snippet
    children: Snippet
    // The sheet shows a person, so the app's log names nothing in it by
    // what it says, its label neither, see control in lib/said.ts.
    personal?: boolean
  } = $props()

  // What makes it a sheet, the keyboard, Escape and the page under it,
  // is lib/sheet.ts, which the person over the list on People shares.
</script>

<div class="scrim" onclick={onclose} aria-hidden="true"></div>
<div class="sheet" data-personal={personal ? '' : undefined} role="dialog" aria-modal="true" aria-label={label} tabindex="-1" {@attach fromAction(sheet, () => ({ on: true, close: onclose }))}>
  <div class="bar sheet-bar">
    <div class="head-body">{@render head?.()}</div>
    <button class="btn quiet icon close flush-end" type="button" onclick={onclose} aria-label="Close" title="Close (Esc)"><Icon name="close" /></button>
  </div>
  <div class="sheet-body">
    {@render children()}
  </div>
</div>

<style>
  .scrim { position: fixed; inset: 0; background: var(--scrim); z-index: 40; animation: fade .18s ease-out; }
  .sheet {
    position: fixed; top: 0; right: 0; bottom: 0; width: min(560px, 100%); z-index: 41; background: var(--surface);
    border-left: 1px solid var(--line-strong); overflow-y: auto; overscroll-behavior: contain;
    display: flex; flex-direction: column; outline: none;
    animation: slide-in .26s cubic-bezier(.2, .8, .2, 1);
  }
  /* The bar a sheet starts with is every pane's bar: the cross at its end
     stands where the content's right edge is. */
  .sheet-bar { position: sticky; top: 0; z-index: 1; background: var(--surface); border-bottom-color: transparent; }
  .head-body { flex: 1 1 auto; min-width: 0; }
  /* The body stands a --gap-control under the bar, as a person's buttons
     stand under the name in the pane, and its sections --gap-page apart. */
  /* Under the last section the inset of the sides, so what fits never
     scrolls, issue #77. */
  .sheet-body { display: grid; gap: var(--gap-page); min-width: 0; padding: var(--gap-control) var(--pad) calc(var(--gap-page) + env(safe-area-inset-bottom, 0px)); }
  @keyframes fade { from { opacity: 0; } }
  @keyframes slide-in { from { transform: translateX(48px); opacity: 0; } }
</style>
