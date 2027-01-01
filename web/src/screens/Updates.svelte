<script lang="ts">
  // Which build of the app this is, and what is happening about the next
  // one, in one list: the build and the channel it follows on top, and
  // under it one line that says where things stand, with the one thing to
  // do about it at its end. A newer build downloads by itself, so that
  // thing is Relaunch once it is here, and Check the rest of the time a
  // channel is followed. A build made on the Mac follows nothing until a
  // channel is chosen, and with nothing to look for there is no Check.
  // FrameFairy's Updates page, ported as it is, except that the app says
  // where things stand and names the channels (Tim, 7 December 2026,
  // #109). See docs/UPDATES.md.
  import { api, UpdateMode } from '../lib/api'
  import { runWatch } from '../lib/run.svelte'
  import { said } from '../lib/said'
  import { errorText } from '../lib/problem.svelte'
  import Busy from '../lib/components/Busy.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Info from '../lib/components/Info.svelte'
  import Pick from '../lib/components/Pick.svelte'
  import Skeleton from '../lib/components/Skeleton.svelte'
  import Split, { type Way } from '../lib/components/Split.svelte'
  import { builtShare, line, updates } from '../lib/updates.svelte'

  const update = $derived(updates.shown)
  let restarting = $state(false)
  let problem = $state('')
  // Now, a few times a minute, so "just now" becomes a time by itself.
  let now = $state(Date.now())

  $effect(() => {
    document.title = 'Updates · Speaker Trail'
  })

  // What the app says comes as it changes, see updates.svelte.ts. The
  // run is watched so Relaunch knows to wait for it.
  $effect(() => runWatch.watch())
  // The workspace listens from its start, see PrivateApp.svelte. Opening
  // the page asks again, so what it shows is never older than the opening.
  $effect(() => {
    updates.ask()
    const tick = setInterval(() => (now = Date.now()), 15_000)
    return () => clearInterval(tick)
  })
  // Every second while a build is made here, which says how long it runs.
  $effect(() => {
    if (!building) return
    now = Date.now()
    const tick = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(tick)
  })

  // A click shows at once: Check says Checking with its beam, and a
  // pick shows the channel in the list, until the app answers with where
  // things stand, see updates.svelte.ts (#108).
  async function check() {
    if (!update) return
    problem = ''
    problem = await updates.check()
  }

  async function follow(channel: string) {
    if (!update || !channel) return
    problem = ''
    problem = await updates.follow(channel)
  }

  // How a newer build comes, downloaded from GitHub or built here, turned
  // over by the icon beside Check. It takes a click while a build is
  // looked for, downloaded or built too, which ends that work, so a slow
  // one is never waited out.
  const WAYS: Way[] = [
    { value: UpdateMode.modeGitHub, label: 'Update from GitHub', icon: 'update-github' },
    { value: UpdateMode.modeBuild, label: 'Build on this Mac', icon: 'update-here' },
  ]
  async function turn(way: string) {
    problem = ''
    problem = await updates.turn(way as UpdateMode)
  }

  async function relaunch() {
    problem = ''
    restarting = true
    try {
      await api.RestartToUpdate()
    } catch (e) {
      restarting = false
      problem = errorText(e)
    }
  }

  // What the system said copies with one click, for a report. The button
  // says it copied in the same frame as the click, and goes back a moment
  // later.
  let copied = $state(false)
  let copyRefused = $state('')
  let copiedTimer: ReturnType<typeof setTimeout> | undefined
  $effect(() => () => clearTimeout(copiedTimer))
  async function copyDetail(text: string) {
    copied = true
    copyRefused = ''
    clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => (copied = false), 1500)
    // Through the app, since the web view refuses the window's own
    // clipboard, see docs/api.md, Copy.
    try {
      await api.Copy(text)
    } catch (e) {
      copied = false
      copyRefused = 'Could not copy it. Select the text and press Cmd+C.'
      said(`copy: ${errorText(e)}`, { level: 'warn' })
    }
  }

  // The channel list as the app names it. A pull request followed that
  // has gone stays in the list while it is followed, so the list never
  // names nothing, and says what became of it.
  const following = $derived(updates.picking || update?.following || '')
  const options = $derived.by(() => {
    const listed = (update?.channels ?? []).map((c) => ({ value: c.id, label: c.label }))
    if (update?.following && !listed.some((o) => o.value === update.following)) {
      listed.push({ value: update.following, label: update.followingLabel })
    }
    return listed
  })

  // A run going, which Relaunch waits for: quitting into the new build
  // would stop it half way. The app refuses a Relaunch pressed all the
  // same.
  const working = $derived(runWatch.run ? 'the run' : '')
  const standing = $derived(line(update?.standing, { working: !!working, now }))
  // What the system said when a check did not get through.
  const detail = $derived(update?.phase === 'failed' ? update.detail : '')
  const looking = $derived(updates.checking || !!updates.picking || updates.turning !== null || update?.phase === 'checking')
  const downloading = $derived(update?.phase === 'downloading')
  const building = $derived(update?.phase === 'building')
  // Only a Mac that has what a build needs, and a build that follows a
  // channel, has the two ways.
  const ways = $derived(update?.canBuild && !update.off && following ? WAYS : [])
  const short = (commit: string) => commit.slice(0, 7)
</script>

<div class="page">
  <div class="page-body">

  {#if problem}<p class="field-error" role="alert">{problem}</p>{/if}

  {#if !update}
    <Skeleton count={2} />
  {:else}
    <div class="list">
      <!-- The build, and where the next one comes from. -->
      <div class="item build">
        <div class="words">
          <span class="version">{update.version}</span>
          <span class="faint small">
            {#if update.commit}Commit <button class="link" type="button" title="Opens this commit on GitHub"
                onclick={() => api.OpenCommit().catch((e) => (problem = errorText(e)))}>{short(update.commit)}</button>{#if update.here}, built on this Mac{/if}
            {:else}Built on this Mac{/if}
          </span>
        </div>
        <!-- How updates work is behind the mark beside the list, a word in
             front of it said nothing the list does not say. -->
        {#if !update.off}
          <span class="channel">
            <span class="ask">
              <Info label="How updates work" side="right">
                The list says where this app updates from: main, or one pull request. Every push to it makes a new build. The app looks
                when it starts, when you choose a channel and every minute, every twenty seconds while a newer commit is being built or signed,
                and downloads the newest build by itself. <b>Relaunch</b> restarts the app into it, and if you quit instead, it goes in on
                the way out. A build made on this Mac follows nothing until you choose a channel. The commit under the version opens on
                GitHub.{#if update.canBuild} The icon beside <b>Check</b> says how a newer build comes, and a click turns it over: the arrow
                downloads GitHub's build, the laptop builds the newest commit on this Mac instead, which also works while GitHub's builds
                are down or slow.{/if}
              </Info>
            </span>
            <Pick label="Channel" id="channel" value={following} {options} align="right" placeholder="Choose a channel"
              tone={update.tone || undefined} disabled={options.length === 0}
              title="Where this app updates from: main, or one pull request. It downloads the newest build by itself"
              onpick={(v) => follow(v)} />
          </span>
        {/if}
      </div>

      <!-- Where things stand, and the one thing to do about it. -->
      {#snippet act()}
        {const ready = $derived(update.phase === 'ready' && updates.turning === null)}
        {#if ready || (!update.off && following)}
          <Split {ways} value={updates.turning ?? update.mode} onturn={turn} disabled={restarting}>
            {#if ready}
              <button class="btn primary act" type="button" onclick={relaunch} disabled={restarting || !!working}
                title={working ? `Waits until ${working} is done` : 'Quits and comes back as the new build'}>
                {#if restarting}<Busy />{/if}{restarting ? 'Relaunching' : 'Relaunch'}
              </button>
            {:else}
              <button class="btn act" type="button" onclick={check} disabled={looking || downloading || building}
                title={update.mode === UpdateMode.modeBuild ? 'Build the newest commit of the channel now' : 'Look for a newer build of the channel now'}>
                {#if looking}<Busy />{:else if downloading}<Busy fraction={update.total > 0 ? update.written / update.total : -1} />{:else if building}<Busy fraction={builtShare(update.standing, now)} />{/if}
                {looking ? 'Checking' : downloading ? 'Downloading' : building ? 'Building' : update.phase === 'failed' ? 'Try again' : 'Check'}
              </button>
            {/if}
          </Split>
        {/if}
      {/snippet}
      <div class={['item status', { told: detail }]} aria-live="polite">
        <!-- A dot is work, running or waiting to be picked up, and grey
             while nothing happens. Something that needs a look is the
             triangle. Work on a pull request in conflict keeps its dot, in
             the colour of a warning. -->
        <span class="mark {standing.mark}" aria-hidden="true">
          {#if standing.mark === 'ok'}
            <Icon name="check" />
          {:else if standing.mark === 'warn' || standing.mark === 'err'}
            <Icon name="alert" />
          {:else}
            <span class={['dot', {
              busy: standing.mark === 'look',
              ready: standing.mark === 'new',
              warn: update.standing.conflict && (standing.mark === 'look' || standing.mark === 'new'),
            }]}></span>
          {/if}
        </span>
        <div class="words">
          <b>{standing.head}</b>
          <span class="faint small">{standing.more}</span>
        </div>
        {#if detail}
          <!-- What the system said, apart from the words above it, on one
               line that scrolls sideways, so a long address never wraps
               the row into a wall of text, and Try again on the same row
               as it, the way a field and its button sit in the settings. -->
          <div class="said">
            <div class="detail">
              <code title="What the system said">{detail}</code>
              <button class={['btn quiet copy', { copied }]} type="button" title={copied ? 'Copied' : 'Copy what the system said, for a report'}
                aria-label={copied ? 'Copied' : 'Copy what the system said'} onclick={() => copyDetail(detail)}>
                <Icon name={copied ? 'check' : 'copy'} size={14} />
              </button>
            </div>
            {@render act()}
          </div>
          {#if copyRefused}<span class="small field-error refused">{copyRefused}</span>{/if}
        {:else}
          {@render act()}
        {/if}
      </div>
    </div>
  {/if}
</div>
</div>

<style>
  .item { display: flex; align-items: center; gap: 12px; padding: var(--row-top) 0 var(--row-bottom); min-width: 0; }
  .words { display: grid; gap: 3px; min-width: 0; flex: 1; }
  /* The build is the head of the page, so its version is set larger. */
  .version { font-size: 19px; font-weight: 600; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  /* The version starts at the card's edge, as nothing marks it, as in The
     Ether Times. The words take the room they need. In a window too narrow
     for the version and the list on one line, the info mark and the list
     go under it, still at the right. */
  .build { flex-wrap: wrap; row-gap: 8px; }
  .build .words { flex: 0 1 auto; }
  /* The list is as wide as the channel it names and no wider, up to
     --pick-max, see Pick. It hangs from its right edge. */
  .channel { display: flex; align-items: center; gap: 12px; flex: none; margin-left: auto; }
  .link { border: 0; padding: 0; background: none; color: var(--link); cursor: pointer; font: inherit; font-variant-numeric: tabular-nums; }
  .link:hover { text-decoration: underline; }
  .ask { display: flex; align-items: center; height: 20px; flex: none; }
  /* The mark before the words of the line. */
  .mark { display: flex; align-items: center; justify-content: center; width: 24px; flex: none; }
  .mark.ok { color: var(--good); }
  .mark.warn { color: var(--warn); }
  .mark.err { color: var(--bad); }
  /* As wide as what it says now, as in FrameFairy. */
  .act { flex: none; }
  /* In a narrow window the words take more lines or fewer as a build goes
     on, so the button keeps its place at the top of the row, under the
     pointer. */
  @media (max-width: 760px) { .status { align-items: flex-start; } .status > .mark { height: 23px; } }

  /* A row that says what the system said wraps: the mark and the words on
     its first line, as in every other row, and under them the field and
     Try again on a line of their own, starting where the words start,
     past the mark's 24 px and the row's 12 px gap. */
  .item.told { flex-wrap: wrap; row-gap: 12px; }
  .told > .said,
  .told > .refused { flex-basis: calc(100% - 24px - 12px); margin-left: calc(24px + 12px); }
  .said { display: flex; align-items: center; gap: var(--gap-control); min-width: 0; }

  /* What the system said: a field at the height of every control, its
     words at one width the way code is, on one line that scrolls, and the
     button that copies them at its end. */
  .detail {
    display: flex; align-items: center; flex: 1; height: var(--control-h); min-width: 0; box-sizing: border-box;
    border: var(--line-w) solid var(--field); border-radius: var(--radius-m); background: var(--field);
  }
  .detail code {
    flex: 1; min-width: 0; overflow-x: auto; white-space: pre; padding: 0 12px; user-select: text;
    font-family: var(--mono); font-size: 12px; line-height: calc(var(--control-h) - 2px); color: var(--ink-2);
    /* No scroll bar: WebKit draws one inside the line and pushes the words
       up. It scrolls with the trackpad, and Copy takes the whole of it. */
    scrollbar-width: none;
  }
  .detail code::-webkit-scrollbar { display: none; }
  /* Square, inside the field's own line. */
  .detail .copy { flex: none; width: calc(var(--control-h) - 2px); height: calc(var(--control-h) - 2px); padding: 0; }
  .detail .copy.copied { color: var(--good); }
</style>
