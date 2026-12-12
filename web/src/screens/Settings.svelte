<script lang="ts">
  import { untrack } from 'svelte'
  import { api, type Setting } from '../lib/api'
  import { undoHistory } from '../lib/history.svelte'
  import { Load } from '../lib/load.svelte'
  import { toast } from '../lib/toast.svelte'
  import EmptyState from '../lib/components/EmptyState.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Info from '../lib/components/Info.svelte'
  import SearchInput from '../lib/components/SearchInput.svelte'
  import KeyRow from '../lib/components/KeyRow.svelte'
  import LinkedinRow from '../lib/components/LinkedinRow.svelte'
  import LogsRow from '../lib/components/LogsRow.svelte'
  import BackupsRow from '../lib/components/BackupsRow.svelte'
  import SettingRow from '../lib/components/SettingRow.svelte'
  import SpeechRow from '../lib/components/SpeechRow.svelte'
  import LanguageRow from '../lib/components/LanguageRow.svelte'
  import Skeleton from '../lib/components/Skeleton.svelte'
  import Template from '../lib/components/Template.svelte'
  import Rounds from '../lib/components/Rounds.svelte'
  import Agreement from '../lib/components/Agreement.svelte'
  import ThemeRow from '../lib/components/ThemeRow.svelte'

  const settings = new Load<Setting[]>()
  settings.run(api.Settings)
  // What Undo and Redo in the Edit menu took back or did again shows at
  // once. Only a change after Settings opened counts.
  const undoneAt = undoHistory.changed
  $effect(() => {
    if (undoHistory.changed === undoneAt) return
    untrack(() => settings.run(api.Settings, { quiet: true }))
  })

  let q = $state('')

  $effect(() => {
    document.title = 'Settings · Speaker Trail'
  })

  let matches = $derived(
    (settings.data ?? []).filter((s) => !q || `${s.key} ${s.description}`.toLowerCase().includes(q.toLowerCase())),
  )
  // Each setting sits in the part of Settings the app says: the prompt a
  // first message is written from with the language model that writes
  // it, the brief the model judges people by with how often it agrees
  // with Tim under it, and the rest under searches.
  let forDrafts = $derived(matches.filter((s) => s.group === 'drafts'))
  let forJudging = $derived(matches.filter((s) => s.group === 'judging'))
  let forSearches = $derived(matches.filter((s) => s.group === 'searches'))

  function saved(s: Setting) {
    if (settings.data) settings.data = settings.data.map((x) => (x.key === s.key ? s : x))
    toast.show(`Saved ${s.key}`)
  }
</script>

<div class="page">
  <div class="page-body">

  <SearchInput bind:value={q} placeholder="Search settings" label="Search settings" />

  <!-- Rounds with Claude first, where Tim pastes them, issue #68. -->
  {#if !q || 'rounds claude searches points'.includes(q.toLowerCase())}
    <Rounds />
  {/if}

  <KeyRow />

  <LinkedinRow />

  <ThemeRow />

  <!-- The model that drafts first, the one Tim uses most, then the one
       Dictate hears with, as Tim asked on 20 November 2026. -->
  <LanguageRow />

  <SpeechRow />

  <!-- The daily backups and Restore, see docs/backup.md. -->
  <BackupsRow />

  <LogsRow />

  {#if settings.error && !settings.data}
    <EmptyState icon="alert" tone="bad" title="Could not load the settings" text={settings.error}>
      <button class="btn" type="button" onclick={() => settings.run(api.Settings)}><Icon name="refresh" />Try again</button>
    </EmptyState>
  {:else if !settings.data}
    <Skeleton count={6} />
  {:else if !matches.length}
    <EmptyState icon="settings" title="No setting matches" text="Try another word." />
  {:else}
    {#if forDrafts.length}
      <!-- The prompt is a box on its own under the heading, with no card
           round it, because a box in a frame read as one thing wrapped in
           another, Tim, 20 November 2026. What it is for waits behind the
           info mark. -->
      <section class="group prompt">
        {#each forDrafts as s (s.key)}
          <div class="headrow">
            <h2 id="head-{s.key}">First message prompt</h2>
            <span class="ask"><Info label="About the prompt" side="left">{s.description}</Info></span>
          </div>
          <SettingRow setting={s} onsaved={saved} bare labelledby="head-{s.key}" />
        {/each}
      </section>
    {/if}
    {#if !q || 'template first message variation part'.includes(q.toLowerCase())}
      <!-- The rest of a first message, picked at random from Tim's
           variations, beside the prompt for the model's part. -->
      <Template />
    {/if}
    {#if forJudging.length}
      <!-- The brief is a box on its own under its heading, as the prompt
           is, and under it how often the model agrees with Tim. -->
      <section class="group prompt">
        {#each forJudging as s (s.key)}
          <div class="headrow">
            <h2 id="head-{s.key}">Judging brief</h2>
            <span class="ask"><Info label="About the brief" side="left">{s.description}</Info></span>
          </div>
          <SettingRow setting={s} onsaved={saved} bare labelledby="head-{s.key}" />
        {/each}
        <Agreement />
      </section>
    {/if}
    {#if forSearches.length}
      <section class="group">
        <h2>Searches</h2>
        <div class="list">
          {#each forSearches as s (s.key)}
            <SettingRow setting={s} onsaved={saved} />
          {/each}
        </div>
      </section>
    {/if}
  {/if}

</div>
</div>

<style>
  .group h2 { font-size: 15px; margin: 0; }
  /* The heading with its info mark at the far end, as on the model rows. */
  .headrow { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
  .headrow .ask { align-self: flex-start; margin: 1px 1px 0 0; }
</style>
