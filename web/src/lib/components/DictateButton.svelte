<script lang="ts">
  import { onDestroy } from 'svelte'
  import type { Dictate } from '../dictate.svelte'
  import { Spring } from '../spring'
  import Busy from './Busy.svelte'
  import Icon from './Icon.svelte'

  // Dictate's microphone, the one of Report a Problem and of the notes on
  // a person, see lib/dictate.svelte.ts. Square, the microphone alone,
  // the way a toolbar shows it: what it does is in its title. Its name
  // says what a press does now, Dictate, Stop or Writing, for the
  // keyboard and a screen reader. what is what to say, for its title.
  let { d, off = false, what, onpress, onmousedown }: {
    d: Dictate
    off?: boolean
    what: string
    onpress: () => void
    onmousedown?: (e: MouseEvent) => void
  } = $props()

  // How far the microphone has grown, from 0 at rest to 1 for a raised
  // voice. It hangs on a spring that each reading, ten a second, pulls to
  // the loudness: it swells with a word, goes a little past it and
  // settles, and falls back between words with a small bounce, see
  // lib/spring.ts. Worked out every frame and written straight to the
  // icon as a scale: no layout, no transition, nothing else moves.
  let mic = $state<HTMLSpanElement>()
  const grown = new Spring(0.25, 0.5)
  let frame = 0
  let then = 0
  const still = matchMedia('(prefers-reduced-motion: reduce)')
  function grow(now: number) {
    const target = d.listening && !still.matches ? d.loud : 0
    const rests = grown.step(target, then ? Math.min(now - then, 100) : 16)
    if (mic) mic.style.transform = `scale(${(16 + 8 * grown.at) / 28})`
    then = now
    frame = rests ? 0 : requestAnimationFrame(grow)
    if (!frame) then = 0
  }
  $effect(() => {
    void [d.loud, d.listening, mic]
    if (!frame) frame = requestAnimationFrame(grow)
  })
  onDestroy(() => cancelAnimationFrame(frame))
</script>

<button
  class="btn icon dictate"
  type="button"
  {onmousedown}
  class:listening={d.listening}
  onclick={onpress}
  aria-disabled={off}
  aria-label={d.listening ? 'Stop' : d.hearing ? 'Writing' : 'Dictate'}
  title={d.listening
    ? 'Stop. Keeps what you said, and Enter or Escape does the same. Cmd+Z undoes it'
    : d.hearing
      ? 'Writing down what you said'
      : `Dictate. ${what} The speech model on this Mac writes it into the field as you talk, and you can correct it while it does`}>
  {#if d.listening || d.hearing}<Busy />{/if}
  <span class="grows" bind:this={mic}><Icon name="mic" size={28} line={1.5 * (28 / 16)} /></span>
</button>

<style>
  /* The microphone moves with the voice it hears. It grows from 16 px to
     24 px about its middle, in a box of 28 px that never changes, so
     nothing in the row moves. It is drawn at 28 px and scaled down to
     rest, with a line as much thicker, so at rest it is the icon every
     other button has, and grown it is never a small picture blown up,
     which WebKit draws blurred. */
  .dictate .grows {
    display: block; flex: none; width: 28px; height: 28px;
    transform: scale(calc(16 / 28)); transform-origin: 50% 50%;
  }
  .dictate :global(svg) { width: auto; height: auto; }
  .dictate.listening { color: var(--accent); }
</style>
