<script lang="ts">
  import { pageKey } from '../keys'
  import Icon from './Icon.svelte'

  // A search field that reports its value after a short pause in typing.
  let {
    value = $bindable(''),
    placeholder = 'Search',
    label = 'Search',
    onsearch,
    onenter,
    title,
  }: { value?: string; placeholder?: string; label?: string; onsearch?: (v: string) => void; onenter?: (v: string) => void; title?: string } = $props()

  let timer: ReturnType<typeof setTimeout> | undefined
  let field: HTMLInputElement | undefined = $state()

  function input(e: Event) {
    value = (e.currentTarget as HTMLInputElement).value
    clearTimeout(timer)
    timer = setTimeout(() => onsearch?.(value), 250)
  }

  // / puts the cursor in the search field of the page, the way GitHub and
  // Gmail do, with what it holds selected, so typing replaces it. On a
  // German keyboard / is Shift-7, so the key is read, never its code, and
  // Shift is allowed. Issue #117.
  function slash(e: KeyboardEvent) {
    if (e.key !== '/' || !field || !pageKey(e)) return
    e.preventDefault()
    field.focus()
    field.select()
  }
</script>

<svelte:window onkeydown={slash} />

<div class="search">
  <Icon name="search" />
  <input class="input" type="search" {placeholder} aria-label={label} title="{title ?? label} (/)" {value} oninput={input} autocomplete="off" spellcheck="false"
    bind:this={field}
    onkeydown={(e) => {
      // Escape gives the keyboard back to the page, so the arrow keys go
      // up and down People again, the way Gmail does. The words stay,
      // and so does what they found. Not while text is being composed,
      // since on a Mac Escape also ends Dictation. Tim, testing #139.
      if (e.key === 'Escape' && !e.isComposing && !e.defaultPrevented) {
        e.preventDefault()
        field?.blur()
        return
      }
      // Enter does what the search holds, see People, at once.
      if (e.key !== 'Enter' || !onenter || e.isComposing) return
      e.preventDefault()
      clearTimeout(timer)
      onsearch?.(value)
      onenter(value)
    }} />
</div>
