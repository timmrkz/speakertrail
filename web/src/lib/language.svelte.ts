// The language models, as the app says they stand: which are here, which
// drafts, and the latest download with how far it has come. The app sends
// the event language whenever that changes, and this is asked once when a
// screen that shows it opens and after each press. The same as the speech
// models, see speech.svelte.ts and cmd/speakertrail-app/languagemodels.go.
import { Events } from '@wailsio/runtime'
import { api, type LanguageModel, type LanguageState } from './api'
import { AppEvent } from './events'

class LanguageWatch {
  state = $state<LanguageState>({ models: [], folder: '', server: false, standing: { mark: 'ok', why: '' }, seq: 0 })
  // Whether the app has answered once, so nothing is said about the
  // models before it is known.
  loaded = $state(false)
  // The model that drafts, as the app marks it.
  readonly inUse = $derived<LanguageModel | undefined>(this.state.models.find((m) => m.inUse))
  private users = 0
  private off: (() => void) | undefined

  // take keeps what the app said, unless the window already holds a newer
  // state: an answer can arrive after an event made later, as the answer
  // to a pick does after the event that the model loads ahead.
  take(st: LanguageState) {
    if (st.seq >= this.state.seq) this.state = st
    this.loaded = true
  }

  async read() {
    try {
      this.take(await api.language())
    } catch {
      // Settings says what went wrong when it asks itself.
    }
  }

  // Follows the event while a screen that shows it is open. Returns what
  // stops following, for the screen's effect to call.
  watch(): () => void {
    if (this.users++ === 0) {
      this.off = Events.On(AppEvent.language, (ev) => this.take(ev.data as LanguageState))
    }
    this.read()
    return () => {
      if (--this.users === 0) {
        this.off?.()
        this.off = undefined
      }
    }
  }
}

export const languageWatch = new LanguageWatch()
