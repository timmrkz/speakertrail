<script lang="ts">
  import { api, ApiError, onBackups, type BackupAbout, type BackupsState } from '../api'
  import { fmtDateTime, plural, size } from '../format'
  import { Problem } from '../problem.svelte'
  import Busy from './Busy.svelte'
  import Confirm from './Confirm.svelte'
  import Icon from './Icon.svelte'
  import ProblemNote from './ProblemNote.svelte'

  // The daily backups of what Tim made, in Documents or the folder he
  // picked, and Restore, which puts one back and opens the app again. The
  // app makes them and says where they stand, as the event backups, so
  // a backup made by the hourly look shows here at once. See
  // docs/backup.md.
  let st = $state<BackupsState | null>(null)
  // What went wrong under the row of buttons, and in the question.
  const problem = new Problem()
  const restoreProblem = new Problem()
  let pressing = $state<'' | 'now' | 'folder'>('')
  // The backup Restore asks about, what it holds once read, and whether
  // Restore was pressed in the question.
  let asking = $state<string | null>(null)
  let about = $state<BackupAbout | null>(null)
  let restoring = $state(false)
  // The newest few show, the rest behind Show all.
  const FEW = 5
  let all = $state(false)

  const backing = $derived(pressing === 'now' || !!st?.busy)

  // What the app refused, like a backup while one is being made, is said
  // as it is, and Tim can put it right himself. What failed on the Mac
  // has Report beside it.
  function said(p: Problem, err: unknown) {
    if (err instanceof ApiError && err.refused) p.say(err)
    else p.failed(err)
  }
  const shown = $derived(st ? (all ? st.backups : st.backups.slice(0, FEW)) : [])

  async function read() {
    try {
      st = await api.Backups()
    } catch (err) {
      problem.failed(err)
    }
  }

  async function now() {
    problem.clear()
    pressing = 'now'
    try {
      st = await api.BackUpNow()
    } catch (err) {
      said(problem, err)
    } finally {
      pressing = ''
    }
  }

  async function folder(useDefault: boolean) {
    problem.clear()
    pressing = 'folder'
    try {
      st = await api.ChooseBackupFolder(useDefault)
    } catch (err) {
      said(problem, err)
    } finally {
      pressing = ''
    }
  }

  async function show() {
    problem.clear()
    try {
      await api.ShowBackups()
    } catch (err) {
      said(problem, err)
    }
  }

  async function ask(name: string) {
    asking = name
    about = null
    restoreProblem.clear()
    try {
      about = await api.LookAtBackup(name)
    } catch (err) {
      said(restoreProblem, err)
    }
  }

  function cancel() {
    if (restoring) return
    asking = null
    about = null
  }

  async function restore() {
    if (!asking) return
    restoreProblem.clear()
    restoring = true
    try {
      // The app quits from here and opens again with the backup.
      await api.RestoreBackup(asking)
    } catch (err) {
      said(restoreProblem, err)
      restoring = false
    }
  }

  $effect(() => {
    const off = onBackups((data) => (st = data))
    read()
    return off
  })
</script>

<section class="group">
  <h2>Backups</h2>
  <div class="list">
    <div class="setting">
      <div class="info">
        <span class="desc">
          {#if !st}&nbsp;{:else if st.backups.length}Last backup <span class="count">{fmtDateTime(st.backups[0].made)}</span>{:else}No backup yet{/if}
        </span>
        <span class="path small" title="A backup is made once a day while the app is open, when something changed">Every day to {st?.shown ?? ''}</span>
      </div>
      <div class="actions">
        <button class="btn quiet icon" type="button" title="Show in Finder" aria-label="Show the backups in Finder" disabled={!st} onclick={show}>
          <Icon name="folder" />
        </button>
        {#if st?.chosen}
          <button class="btn" type="button" disabled={pressing !== ''} title="Back up to the folder in Documents again"
            onclick={() => folder(true)}>Use default</button>
        {/if}
        <button class="btn" type="button" disabled={pressing !== ''} title="Choose the folder the backups go in, like one in Google Drive" onclick={() => folder(false)}>Change</button>
        <button class="btn" type="button" disabled={!st || backing} onclick={now}>
          {#if backing}<Busy />{/if}{backing ? 'Backing up' : 'Back up now'}
        </button>
      </div>
      {#if problem.text}
        <div class="failed"><ProblemNote of={problem} /></div>
      {:else if st?.failed}
        <div class="failed"><span class="field-error">The last backup failed: {st.failed}</span></div>
      {:else if st?.unreadable}
        <div class="failed"><span class="field-error">The folder cannot be read: {st.unreadable}</span></div>
      {/if}
    </div>
    {#each shown as b (b.name)}
      <div class="setting kept">
        <div class="info">
          <span class="text count">{fmtDateTime(b.made)}</span>
          <span class="small muted count">{size(b.bytes)}</span>
        </div>
        <button class="btn quiet restore" type="button" disabled={!!st?.busy} aria-haspopup="dialog"
          title="Puts this backup in place of what is here now. The people here now are backed up first" onclick={() => ask(b.name)}>Restore</button>
      </div>
    {/each}
    {#if st && st.backups.length > FEW}
      <div class="setting">
        <button class="btn quiet more" type="button" onclick={() => (all = !all)}>
          {all ? 'Show fewer' : `Show all ${st.backups.length}`}
        </button>
      </div>
    {/if}
  </div>
</section>

{#if asking}
  {const made = $derived(st?.backups.find((b) => b.name === asking)?.made)}
  <Confirm title={made ? `Restore the backup of ${fmtDateTime(made)}?` : 'Restore this backup?'} oncancel={cancel}>
    <p>
      {#if about}
        It holds <b class="count">{plural(about.people, 'person', 'people')}</b> and <b class="count">{plural(about.searches, 'search', 'searches')}</b>.
      {:else if !restoreProblem.text}
        Reading the backup…
      {/if}
      The people here now are backed up first, so you can go back to them. Speaker Trail quits and opens again with the backup.
    </p>
    {#if restoreProblem.text}<ProblemNote of={restoreProblem} />{/if}
    {#snippet actions()}
      <button class="btn" type="button" disabled={restoring} onclick={cancel}>Cancel</button>
      <button class="btn primary" type="button" disabled={!about || restoring || backing} title={backing && !restoring ? 'A backup is being made. Restore once it is done' : undefined} onclick={restore}>
        {#if restoring}<Busy />{/if}{restoring ? 'Restoring' : 'Restore'}
      </button>
    {/snippet}
  </Confirm>
{/if}

<style>
  /* The same row as every other setting, see LogsRow. */
  .setting {
    display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px 24px; padding: var(--row-top) 0 var(--row-bottom); align-items: center;
  }
  .info { display: grid; gap: 2px; min-width: 0; }
  .desc { font-weight: 500; font-size: 14px; }
  .path, .muted { color: var(--ink-3); overflow-wrap: anywhere; }
  .actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--gap-control); }
  .count { font-variant-numeric: tabular-nums; }
  .failed { grid-column: 1 / -1; min-width: 0; }
  .text { font-size: 14px; }
  /* Restore shows on the backup in hand, as Report does on a toast in
     Logs. */
  .kept .restore { opacity: 0; }
  .kept:hover .restore, .kept .restore:focus-visible { opacity: 1; }
  /* Its words, not its box, start where the rows' words do. */
  .more { justify-self: start; margin-left: calc(-14px - var(--line-w)); }
  @media (max-width: 760px) {
    .setting { grid-template-columns: minmax(0, 1fr); }
    .actions { justify-content: flex-start; }
    .kept { grid-template-columns: minmax(0, 1fr) auto; }
  }
</style>
