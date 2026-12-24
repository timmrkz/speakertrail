<script lang="ts">
  import { tick, untrack } from 'svelte'
  import { api, type LinkedinWhere } from '../api'
  import { bringIntoView, undoHistory } from '../history.svelte'
  import { errorText } from '../problem.svelte'
  import Info from './Info.svelte'

  // Where the LinkedIn button opens a profile: the browser profile logged
  // in to LinkedIn, named by its Profile Path, which Tim pastes from the
  // browser's own page chrome://version. The app reads nothing of a
  // browser's, since macOS 27 refuses it. Ported from The Ether Times'
  // Links open in. It saves the moment it is left or Enter is pressed, as
  // SettingRow does, and Undo in the Edit menu puts the one before it back.
  let where = $state<LinkedinWhere | null>(null)
  let path = $state('')
  let status = $state<'idle' | 'saving' | 'saved'>('idle')
  let error = $state('')

  function show(w: LinkedinWhere) {
    where = w
    path = w.path
  }

  // What Undo and Redo took back or did again shows at once. Only a
  // change after Settings opened counts.
  const undoneAt = undoHistory.changed
  $effect(() => {
    if (undoHistory.changed === undoneAt) return
    untrack(() => {
      status = 'idle'
      error = ''
      api.Linkedin().then(show).catch((e) => (error = errorText(e)))
    })
  })
  // Where LinkedIn opens comes into view when Undo or Redo changed it.
  let section: HTMLElement | undefined = $state()
  $effect(() => {
    if (undoHistory.reveal((t) => t.kind === 'setting' && t.key === 'linkedin_opens')) void tick().then(() => section && bringIntoView(section))
  })

  // The LinkedIn button sends here when nothing is chosen, so the field is
  // brought into view and focused, ready for the path.
  let field = $state<HTMLInputElement>()
  api.Linkedin().then((w) => {
    show(w)
    if (location.hash === '#linkedin') {
      requestAnimationFrame(() => {
        field?.scrollIntoView({ block: 'center' })
        field?.focus()
      })
    }
  }).catch((e) => (error = errorText(e)))

  // The app reads the path as it was pasted and says what is wrong with it.
  async function save(e?: Event) {
    e?.preventDefault()
    if (!where || status === 'saving' || path === where.path) return
    status = 'saving'
    error = ''
    try {
      show(await api.SetLinkedin(path))
      status = 'saved'
    } catch (err) {
      status = 'idle'
      path = where.path
      error = errorText(err)
    }
  }

  // Escape puts back what is saved.
  function keydown(e: KeyboardEvent) {
    if (e.key !== 'Escape') return
    path = where?.path ?? ''
    field?.blur()
  }
</script>

<section class="group" id="linkedin" bind:this={section}>
  <h2>LinkedIn</h2>
  <div class="list">
    <form class="setting" onsubmit={save} novalidate>
      <div class="info">
        <span class="name">
          <label for="linkedin-profile" class="desc">LinkedIn opens in</label>
          <Info label="About the browser profile" side="left">The browser profile you are logged in to LinkedIn with. In that profile of Chrome, open chrome://version, copy the path beside Profile Path and paste it here. It works the same in Brave, Edge, Vivaldi and Chromium.</Info>
        </span>
        <span class="state small">
          {#if !where}&nbsp;{:else if where.folder}{where.app} · {where.folder}{:else}Not chosen yet{/if}
        </span>
      </div>
      <div class="editor">
        <input id="linkedin-profile" class="input" type="text" autocomplete="off" spellcheck="false" bind:this={field} bind:value={path}
          disabled={!where} placeholder="Paste the Profile Path from chrome://version" aria-invalid={error ? 'true' : undefined}
          oninput={() => { status = 'idle'; error = '' }} onblur={() => save()} onkeydown={keydown} />
      </div>
      <p class="foot small" aria-live="polite">
        {#if error}<span class="field-error">{error}</span>
        {:else if status === 'saving'}<span class="faint">Saving</span>
        {:else if status === 'saved'}<span class="faint">Saved</span>{/if}
      </p>
    </form>
  </div>
</section>

<style>
  .group { scroll-margin-top: 16px; }
  /* The same row as the Exa key's above it, a field for a long line, see
     KeyRow. */
  .setting {
    display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr); gap: 0 20px; padding: var(--row-top) 0 var(--row-bottom); align-items: start;
  }
  .info { display: grid; gap: 2px; min-width: 0; }
  .name { display: flex; align-items: center; gap: 4px; }
  .desc { font-weight: 500; font-size: 14px; }
  .state { color: var(--ink-3); overflow-wrap: anywhere; }
  .editor { display: flex; min-width: 0; }
  .editor .input { flex: 1; min-width: 0; }
  .foot { grid-column: 2; min-height: 0; margin: 0; }
  /* The room over the words, which an empty line does not take. */
  .foot span { display: block; margin-top: 6px; }
  @media (max-width: 760px) {
    .setting { grid-template-columns: minmax(0, 1fr); }
    .editor { margin-top: 6px; }
    .foot { grid-column: 1; }
  }
</style>
