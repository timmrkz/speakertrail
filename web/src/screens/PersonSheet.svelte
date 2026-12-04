<script lang="ts">
  // A person in a narrow window: the same detail as the pane beside the
  // list, sliding in over the list, closed with its cross or Escape. The
  // name stands in the bar beside the cross, as it does in the pane.
  // Another person opens in the same sheet, as the next one does after a
  // reject, so it does not slide in again (Tim, 4 December 2026).
  import type { PersonDetail as Detail } from '../lib/api'
  import Sheet from '../lib/components/Sheet.svelte'
  import PersonDetail from './PersonDetail.svelte'

  let { id, initial, name = '', onclose, onupdate, onmoved }: {
    id: number
    initial?: Detail
    name?: string
    onclose: () => void
    onupdate?: (p: Detail) => void
    onmoved?: (next?: boolean) => Promise<boolean> | void
  } = $props()
  // The name from the list holds until the person's own arrives.
  let own = $state<{ id: number; name: string } | null>(null)
  let shown = $derived(own?.id === id ? own.name : name)

  // The next person starts at the top of the sheet, with the keys in
  // it, as a sheet that just opened does.
  let first = true
  function fresh(node: HTMLElement) {
    if (first) {
      first = false
      return
    }
    const sheet = node.closest<HTMLElement>('.sheet')
    sheet?.scrollTo({ top: 0 })
    if (!sheet?.contains(document.activeElement)) sheet?.focus({ preventScroll: true })
  }
</script>

<Sheet label={shown || 'Person'} personal {onclose}>
  {#snippet head()}
    <h2 class="person-name ellipsis" data-personal title={shown}>{shown}</h2>
  {/snippet}
  {#key id}
    <div class="one" use:fresh>
      <PersonDetail {id} {initial} {onupdate} {onmoved} onname={(of, n) => (own = { id: of, name: n })} />
    </div>
  {/key}
</Sheet>

<style>
  /* The person stands in the sheet's body as if nothing were around it. */
  .one { display: contents; }
</style>
