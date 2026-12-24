<script lang="ts">
  import { navigate, router } from './lib/router.svelte'
  import { api, onQuit } from './lib/api'
  import { letGo } from './lib/typed.svelte'
  import Toast from './lib/components/Toast.svelte'
  import PrivateApp from './screens/PrivateApp.svelte'
  import ReportWindow from './screens/ReportWindow.svelte'

  // The app is the workspace and nothing else. It opens on People. The
  // report window shows the same page at /report, see bugs.go.
  const reportWindow = router.path === '/report'
  $effect(() => {
    if (!reportWindow && !router.under('/app')) navigate('/app/people', { replace: true })
  })

  // Cmd+Q heard: the app dims at once and says what happens next. The
  // first press always asks, see cmd/speakertrail-app/quit.go. Ported from
  // FrameFairy's App.svelte, issue #17.
  let leaving = $state<'ask' | 'going' | null>(null)
  const quitKey = /Mac/.test(navigator.userAgent) ? '⌘Q' : 'Ctrl+Q'
  // The question taken away, with Escape or a click. The Go side hears it
  // too, so the next Cmd+Q asks again: the question went from the screen
  // and the press still counted, so the next one quit on what looked like
  // the first press. It says whether there was a question to take away.
  function stayOpen(): boolean {
    if (leaving !== 'ask') return false
    leaving = null
    api.StayOpen().catch(() => {})
    return true
  }

  // Escape closes one thing at a time: the question goes, and what is
  // under it, an open person, a sheet or the sidebar, only on the next
  // press. Heard before the page hears it, on the window ahead of the
  // sidebar's own, and kept from the rest. FrameFairy let the same press
  // close what was under the question too.
  function dismiss(e: KeyboardEvent) {
    if (e.key === 'Escape' && stayOpen()) {
      e.preventDefault()
      e.stopPropagation()
    }
  }

  $effect(() => {
    // Asked in the app's window only, see the markup below.
    if (reportWindow) return
    // The question lasts as long as the Go side waits for the second
    // press, quitAgain in quit.go, which it says with the question.
    let asked: ReturnType<typeof setTimeout> | undefined
    const noQuit = onQuit((q) => {
      clearTimeout(asked)
      leaving = q.what || null
      if (q.what === 'ask') asked = setTimeout(() => (leaving = null), q.ms)
      // On its way out, the app waits until what was being typed is
      // saved, see lib/typed.svelte.ts.
      if (q.what === 'going') void letGo().finally(() => api.TypedSaved().catch(() => {}))
    })
    return () => {
      clearTimeout(asked)
      noQuit()
    }
  })
</script>

<svelte:window onkeydowncapture={dismiss} />

<a class="skip-link" href="#main">Skip to content</a>

{#if reportWindow}
  <ReportWindow />
{:else}
  {#if router.under('/app')}
    <PrivateApp />
  {/if}
  <Toast />
{/if}

{#if leaving && !reportWindow}
  <!-- Over everything in the app's window, the moment the key is heard.
       A click or Escape takes the question away, the same as waiting
       does. The report window shows none, as in FrameFairy, where it is
       a page of its own. -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="leaving"
    role="status"
    onpointerdown={stayOpen}
  >
    <p>{leaving === 'ask' ? `Press ${quitKey} again to quit` : 'Quitting'}</p>
  </div>
{/if}

<style>
  /* Cmd+Q heard. The dim is the one a sheet over the app brings,
     Sheet.svelte, so the app looks the same whenever it is waiting on an
     answer. FrameFairy's is the dim of its box, and the same as --scrim
     in dark. The words are FrameFairy's, the size of its box's title. */
  .leaving {
    position: fixed;
    inset: 0;
    z-index: 1000;
    display: grid;
    place-items: center;
    background: var(--scrim);
  }

  /* The words on a dark ground of their own, the way macOS shows the
     volume, in both themes, because the dim alone leaves them over
     whatever is under them. No line round it and nothing to press. */
  .leaving p {
    margin: 0;
    padding: 12px 20px;
    border-radius: var(--radius-m);
    background: var(--ink-0);
    color: var(--on-ink-0);
    font-size: var(--size-l);
    font-weight: 600;
  }
</style>
