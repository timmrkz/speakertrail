<script lang="ts">
  import { editing } from '../fieldundo'
  import { bare, pageKey, stepOut } from '../keys'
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
    if (e.key !== '/' || !field || !(e.target === field ? bare(e) : pageKey(e))) return
    e.preventDefault()
    field.focus()
    field.select()
  }

  // Escape takes two steps (Tim, 9 December 2026). With words in the
  // field it empties it and keeps the keyboard there, so the next words
  // can be typed at once, and the list goes back to what it showed
  // before the search, with no wait. On an empty field it gives the
  // keyboard back to the page through stepOut, like every field, so the
  // arrow keys go up and down People again (Tim, testing #139). The
  // words go as a delete the field's own undo keeps, see
  // lib/fieldundo.ts, so Cmd+Z brings them back. An Escape that ends
  // Dictation, or one held with ⌘, Ctrl or Alt, is not for the field.
  function escape(e: KeyboardEvent) {
    if (!field || !bare(e)) return
    if (!field.value) return stepOut(e)
    e.preventDefault()
    field.select()
    editing(field, 'deleteContentBackward')
    if (!document.execCommand('delete')) {
      field.setRangeText('', 0, field.value.length, 'end')
      field.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'deleteContentBackward' }))
    }
    value = field.value
    clearTimeout(timer)
    onsearch?.(value)
  }
</script>

<svelte:window onkeydown={slash} />

<div class="search">
  <Icon name="search" />
  <input class="input" type="search" {placeholder} aria-label={label} title="{title ?? label} (/)" {value} oninput={input} autocomplete="off" spellcheck="false"
    bind:this={field}
    onkeydown={(e) => {
      if (e.key === 'Escape') return escape(e)
      // Enter does what the search holds, see People, at once.
      if (e.key !== 'Enter' || !onenter || e.isComposing) return
      e.preventDefault()
      clearTimeout(timer)
      onsearch?.(value)
      onenter(value)
    }} />
</div>
