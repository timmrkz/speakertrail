<script lang="ts">
  import { pageKey, stepOut } from '../keys'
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
  // Shift is allowed. Issue #117. In the field itself / selects what it
  // holds too, rather than typing a /, since after a pasted link and
  // Enter the keyboard is still there, and Tim presses / to search again
  // (Tim, 7 December 2026). A / still reaches the field by pasting.
  function slash(e: KeyboardEvent) {
    if (e.key !== '/' || !field || !(e.target === field ? own(e) : pageKey(e))) return
    e.preventDefault()
    field.focus()
    field.select()
  }

  // A / typed in the field is the field's to take, unless ⌘, Ctrl or Alt
  // is held or text is being composed, as pageKey asks for the page.
  function own(e: KeyboardEvent): boolean {
    return !(e.defaultPrevented || e.isComposing || e.metaKey || e.ctrlKey || e.altKey)
  }
</script>

<svelte:window onkeydown={slash} />

<div class="search">
  <Icon name="search" />
  <input class="input" type="search" {placeholder} aria-label={label} title="{title ?? label} (/)" {value} oninput={input} autocomplete="off" spellcheck="false"
    bind:this={field}
    onkeydown={(e) => {
      // Escape gives the keyboard back to the page, so the arrow keys go
      // up and down People again, the way Gmail does, through stepOut like
      // every field. The words stay, and so does what they found, rather
      // than the field emptying itself. Tim, testing #139.
      if (e.key === 'Escape') return stepOut(e)
      // Enter does what the search holds, see People, at once.
      if (e.key !== 'Enter' || !onenter || e.isComposing) return
      e.preventDefault()
      clearTimeout(timer)
      onsearch?.(value)
      onenter(value)
    }} />
</div>
