<script lang="ts">
  import { tick } from 'svelte'
  import { api, type Json, type Setting } from '../api'
  import { fmtAgo } from '../format'
  import { bringIntoView, undoHistory } from '../history.svelte'
  import { stepOut } from '../keys'
  import { errorText } from '../problem.svelte'
  import { Typed } from '../typed.svelte'

  // One setting with the field its kind takes, as the app says. Bare, it is the
  // editor alone, named by the heading above it, labelledby, with no row
  // round it: the prompt in Settings.
  let { setting, onsaved, bare = false, labelledby }: {
    setting: Setting
    onsaved: (s: Setting) => void
    bare?: boolean
    labelledby?: string
  } = $props()

  // What the field holds: the value as it reads, a number or the text.
  const toText = (v: Json) => String(v)

  let error = $state('')
  // A setting saves the moment it is left or Enter is pressed, the way
  // System Settings does, and Undo in the Edit menu puts the value before
  // it back. See lib/typed.svelte.ts.
  // svelte-ignore state_referenced_locally
  const key = setting.key
  // svelte-ignore state_referenced_locally
  const field = new Typed(toText(setting.value), {
    write: async (text) => {
      const updated = await api.PatchSetting(key, text)
      shown = JSON.stringify(updated.value)
      onsaved(updated)
      return toText(updated.value)
    },
    refused: (e) => (error = errorText(e)),
    clear: () => (error = ''),
    what: () => 'A setting',
  })
  let id = $derived(`set-${setting.key}`)
  // Text of several lines, a prompt above all, gets a box across the whole
  // row, tall enough to read it, rather than a field of one line.
  // svelte-ignore state_referenced_locally
  const long = setting.kind === 'text' && (setting.value as string).includes('\n')

  let lines = $derived(Math.min(18, Math.max(3, field.text.split('\n').length + 1)))

  // Enter saves too. What was typed goes to the app as it is, which reads
  // it by the setting's kind and says what is wrong with it (#109), and
  // stays, so it can be put right.
  function save(e: Event) {
    e.preventDefault()
    void field.save()
  }

  // A value the app holds now that this row did not save, put back by
  // Undo or done again by Redo, shows at once.
  // svelte-ignore state_referenced_locally
  let shown = JSON.stringify(setting.value)
  $effect(() => {
    const now = JSON.stringify(setting.value)
    if (now === shown) return
    shown = now
    field.hold(toText(setting.value))
    if (field.text === field.saved) error = ''
  })
  // A setting Undo or Redo changed comes into view, however far down
  // Settings it is.
  let row: HTMLFormElement | undefined = $state()
  $effect(() => {
    if (undoHistory.reveal((t) => t.kind === 'setting' && t.key === setting.key)) void tick().then(() => row && bringIntoView(row))
  })
</script>

<form class="setting" class:long class:bare onsubmit={save} novalidate bind:this={row}>
  {#if !bare}
    <div class="info">
      <label for={id} class="desc">{setting.description || setting.key}</label>
      <span class="key num" title="Changed {fmtAgo(setting.updated_at)}">{setting.key}</span>
    </div>
  {/if}
  <div class="editor">
    {#if setting.kind === 'number'}
      <!-- A number field, so Up and Down step it, never below the least
           the app takes. It saves when left, as the others do. -->
      <input {id} class="input num-input" type="number" step="1" min={setting.min} value={field.text}
        oninput={(e) => { field.text = e.currentTarget.value; field.typed() }}
        onblur={field.save} onkeydown={stepOut} />
    {:else if long}
      <textarea {id} class="textarea" rows={lines} bind:value={field.text} oninput={() => field.typed()}
        onblur={field.save} onkeydown={stepOut} aria-labelledby={labelledby}></textarea>
    {:else}
      <input {id} class="input" type="text" bind:value={field.text} oninput={() => field.typed()} onblur={field.save} onkeydown={stepOut} />
    {/if}
  </div>
  <!-- What the app said is wrong stays under the field, which keeps what
       was typed, until something else is typed. -->
  <p class="foot small" aria-live="polite">
    {#if error}
      <span class="field-error">{error}</span>
    {:else if field.state === 'saving'}
      <span class="faint">Saving</span>
    {:else if field.state === 'saved'}
      <span class="faint">Saved</span>
    {/if}
  </p>
</form>

<style>
  .setting {
    display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px 24px; padding: var(--row-top) 0 var(--row-bottom); align-items: center;
  }
  .info { display: grid; gap: 2px; min-width: 0; }
  .desc { font-weight: 500; font-size: 14px; }
  .key { font-size: 12px; color: var(--ink-3); overflow-wrap: anywhere; }
  .editor { display: flex; gap: var(--gap-control); align-items: center; justify-content: flex-end; min-width: 0; }
  .editor .textarea { width: min(340px, 100%); }
  .long { grid-template-columns: minmax(0, 1fr); }
  .long .editor { justify-content: stretch; }
  .long .editor .textarea { width: 100%; }
  .long .foot { justify-content: flex-start; }
  .bare { padding: 0; }
  .editor .input { width: 220px; }
  .num-input { width: 96px !important; text-align: right; font-variant-numeric: tabular-nums; appearance: textfield; }
  /* The arrow keys step the number, WebKit's little arrows are left out,
     so the field looks as it did. */
  .num-input::-webkit-inner-spin-button, .num-input::-webkit-outer-spin-button { appearance: none; margin: 0; }
  .foot { grid-column: 1 / -1; display: flex; gap: var(--gap-control); justify-content: flex-end; }
  .foot:empty { display: none; }
  @media (max-width: 760px) {
    .setting { grid-template-columns: minmax(0, 1fr); }
    .editor { justify-content: flex-start; }
    .foot { justify-content: flex-start; }
  }
</style>
