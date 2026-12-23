// Everything the window asks of the Go side, and everything it is told
// unasked. The calls and their types are Wails' own, made from Go by its
// binding generator into web/bindings, never written by hand, see
// docs/api.md and TestTheBindingsAreWhatWailsMakes in
// cmd/speakertrail-app/bindings_test.go. Here are only what the window
// adds: the calls timed for the app's log, their failures as ApiError,
// the events by name, and the Go types under the names the window gives
// them. The service is SpeakerTrail in cmd/speakertrail-app/routes.go,
// the events are in cmd/speakertrail-app/events.go. All times are RFC
// 3339 strings in UTC.
import { Events } from '@wailsio/runtime'
// The events' types, and how their data is made, as the generator wrote
// them for every event Go registers.
import '../../bindings/events'
import * as SpeakerTrail from '../../bindings/github.com/timmrkz/speakertrail/cmd/speakertrail-app/speakertrail'
import { WindowName, type Chrome } from '../../bindings/github.com/timmrkz/speakertrail/cmd/speakertrail-app/models'

// What Wails hands the window is made of the generator's classes, so a
// list Go sent as null is an empty one. Svelte makes only plain objects
// and lists reactive, never an instance of a class, so each answer and
// each event is copied into plain ones before the window keeps it.
const plain = <T>(v: T): T => (v === null || typeof v !== 'object' ? v : structuredClone(v))

// Events

type Told = Events.CustomEvents
const on =
  <E extends keyof Told>(name: E) =>
  (fn: (data: Told[E]) => void): (() => void) =>
    Events.On(name, (ev) => fn(plain(ev.data as Told[E])))

// Undo or Redo in the Edit menu, see menu.go. The menu takes Cmd+Z
// before the page sees it. The event goes to the window Tim is in, and
// only when it has the focus does it take it: Cmd+Z typing in Report a
// Problem must not take back a change in the app's window behind it.
// Ported from FrameFairy.
const onUndoHow = (fn: (how: 'undo' | 'redo') => void): (() => void) =>
  on('undo')((how) => {
    if (how && document.hasFocus()) fn(how)
  })

// Every event Go registers is heard here, by its name, each once: the
// generator wrote them all into Told, and satisfies refuses a name
// missing here or one Go never registered.
const heard = {
  judge: on('judge'),
  // The app sends where runs stand each time the going run moves on.
  run: on('run'),
  draft: on('draft'),
  loudness: on('loudness'),
  dictation: on('dictation'),
  // The report window opened or closed, for Bugs in the sidebar.
  'report-window': on('report-window'),
  // What became of files dropped on the report window.
  'report-draft': on('report-draft'),
  quit: on('quit'),
  // Where updates stand, as it changes, see lib/updates.svelte.ts.
  updates: on('updates'),
  // The app's log while Settings is open, see WatchAppLog.
  applog: on('applog'),
  // Where a download of a speech or a language model stands.
  speech: on('speech'),
  language: on('language'),
  // Where macOS put the title bar and its buttons, of the app's window
  // or the report window, whenever it changes, see lib/chrome.svelte.ts.
  chrome: on('chrome'),
  'chrome-report': on('chrome-report'),
  // Where backups stand, whenever a backup is made or fails, see
  // components/BackupsRow.svelte.
  backups: on('backups'),
  undo: onUndoHow,
} satisfies { [E in keyof Told]: unknown }

export const onJudge = heard.judge
export const onRun = heard.run
export const onDraft = heard.draft
export const onLoudness = heard.loudness
export const onDictation = heard.dictation
export const onReportWindow = heard['report-window']
export const onReportDraft = heard['report-draft']
export const onQuit = heard.quit
export const onUpdates = heard.updates
export const onAppLog = heard.applog
export const onSpeech = heard.speech
export const onLanguage = heard.language
export const onUndo = heard.undo
export const onBackups = heard.backups

export function onChrome(window: WindowName, fn: (c: Chrome) => void): () => void {
  return (window === WindowName.windowReport ? heard['chrome-report'] : heard.chrome)(fn)
}

// Calls

// What a call that failed says: why, in words the window shows, whether
// it was refused, asking for what cannot be, which the window says beside
// what was typed, and whether a choice in Settings is what the app needs
// first, like where LinkedIn opens. Go's api.Failure, which Wails hands
// over as the error's cause.
export class ApiError extends Error {
  refused: boolean
  choose: boolean
  constructor(message: string, refused = false, choose = false) {
    super(message)
    this.refused = refused
    this.choose = choose
  }
}

// Every call of the service, as the generator wrote it, timed. One that
// fails, or takes longer than a person waits without noticing, goes to
// the app's log, and so do the calls of a second with more of them than
// the app makes on its own, which is what a loop gone wrong looks like.
// The log's own calls, Said and Acted, are made as they are, never timed
// or said: a line about the call that carries lines would be one more
// line to carry, without end. Ported from FrameFairy's lib/api.ts, see
// lib/said.ts.
type Service = typeof SpeakerTrail
type Calls = {
  [M in keyof Service]: Service[M] extends (...args: infer A) => PromiseLike<infer R> ? (...args: A) => Promise<R> : never
}

function timed(method: string, fn: (...args: unknown[]) => PromiseLike<unknown>) {
  return (...args: unknown[]): Promise<unknown> => {
    const p = Promise.resolve(fn(...args)).then(plain, (e: unknown) => {
      throw failure(e)
    })
    if (method === 'Said' || method === 'Acted') return p
    const from = performance.now()
    counted(method)
    return p.then(
      (v) => {
        const ms = performance.now() - from
        if (ms > SLOW) tell(`calls: ${method} took ${Math.round(ms)} ms`)
        return v
      },
      (e: unknown) => {
        tell(`calls: ${method} failed after ${Math.round(performance.now() - from)} ms: ${e instanceof Error ? e.message : String(e)}`)
        throw e
      },
    )
  }
}

export const api = Object.fromEntries(
  Object.entries(SpeakerTrail).map(([method, fn]) => [method, timed(method, fn as (...args: unknown[]) => PromiseLike<unknown>)]),
) as Calls

// failure is the ApiError a failed call is, with what Go's api.Failure
// said in its cause.
function failure(e: unknown): ApiError {
  const message = e instanceof Error ? e.message : String(e)
  const cause = (e as { cause?: { error?: unknown; refused?: unknown; choose?: unknown } } | null)?.cause
  const why = typeof cause?.error === 'string' && cause.error ? cause.error : message
  return new ApiError(why, cause?.refused === true, cause?.choose === true)
}

// A picture of the report's draft, served beside the interface, see
// handler in cmd/speakertrail-app/main.go.
export function pictureUrl(id: string): string {
  return `/report-picture?id=${encodeURIComponent(id)}`
}

// What the log is told through, set by lib/said.ts, which needs this file
// and so cannot be imported here.
let tell: (line: string) => void = () => {}
export function tellTo(fn: (line: string) => void) {
  tell = fn
}

// A call slower than this is said, in ms. Low enough to catch what a
// person feels as the app taking a moment, see SLOWLY in said.ts.
const SLOW = 150
// More calls than this in a second are said, with which they were.
const MANY = 60
let second = 0
let calls = new Map<string, number>()
function counted(method: string) {
  const now = Math.floor(performance.now() / 1000)
  if (now !== second) {
    const n = [...calls.values()].reduce((a, b) => a + b, 0)
    if (n > MANY) {
      const most = [...calls].sort((a, b) => b[1] - a[1]).slice(0, 5)
      tell(`calls: ${n} in one second, ${most.map(([m, k]) => `${m} ${k}`).join(', ')}`)
    }
    second = now
    calls = new Map()
  }
  calls.set(method, (calls.get(method) ?? 0) + 1)
}

// Types

// A setting's value, as Go keeps it, JSON of the setting's kind.
export type Json = null | boolean | number | string | Json[] | { [key: string]: Json }

// The Go types the window reads, under the names it gives them. Where
// Go's name says less without its package, like draft.Job, the window
// names it here.
export {
  Act,
  ChannelTone,
  Chrome,
  Dictation,
  LanguageModelView as LanguageModel,
  LanguageStanding,
  LanguageState,
  LogStatus,
  LoggedToast,
  Loudness,
  ModelJob,
  QuitWord,
  Quitting,
  ReportDraft,
  ReportPicture,
  SaidLine,
  SpeechModelView as SpeechModel,
  SpeechState,
  StandingMark,
  UndoHow,
  UpdateChannel,
  UpdateStanding,
  UpdateMode,
  UpdateState,
  WindowName,
} from '../../bindings/github.com/timmrkz/speakertrail/cmd/speakertrail-app/models'

export {
  Added,
  Agreement,
  Browser,
  Check,
  Exclusion,
  ExclusionAdded,
  Exclusions,
  FirstMessageTemplate,
  FitLine,
  FitPart,
  FixAction,
  JudgeCount,
  JudgedTakenBack,
  Judgement,
  Judging,
  LastCheck,
  LinkAct,
  LinkedInFacts,
  LinkedinWhere,
  LinksFound,
  PastedProfile,
  PeopleList,
  PeopleQuery,
  Person,
  PersonDetail,
  PersonPatch,
  PointsNow,
  PointsOf,
  Profile,
  Review,
  Round,
  Rounds,
  Run,
  RunDetail,
  RunFailure,
  RunNow,
  RunProgress,
  RunStarted,
  RunStep,
  RunStopped,
  SearchPatch,
  Searches,
  Sighting,
  Source,
  SourceRef,
  StepKind,
  TakenBack,
  TemplateAdded,
  TemplatePart,
  TopByFit,
  Verdicts,
} from '../../bindings/github.com/timmrkz/speakertrail/internal/api/models'

export {
  Entry as BackupEntry,
  State as BackupsState,
} from '../../bindings/github.com/timmrkz/speakertrail/internal/backups/models'

export {
  Profile as BrowserProfile,
} from '../../bindings/github.com/timmrkz/speakertrail/internal/browser/models'

export {
  Fix as DraftFix,
  Job as DraftJob,
} from '../../bindings/github.com/timmrkz/speakertrail/internal/draft/models'

export {
  Progress as ModelProgress,
} from '../../bindings/github.com/timmrkz/speakertrail/internal/fetch/models'

export {
  Job as JudgeJob,
} from '../../bindings/github.com/timmrkz/speakertrail/internal/judge/models'

export {
  Fit as ModelFit,
} from '../../bindings/github.com/timmrkz/speakertrail/internal/language/models'

export {
  About as BackupAbout,
  Signal as FitSignal,
  MatchIn,
  Filter as PeopleFilter,
  Match as PersonMatch,
  Use as SearchUse,
  Setting,
  Field as TemplateField,
  ThingKind,
  Thing as UndoThing,
  Undone,
} from '../../bindings/github.com/timmrkz/speakertrail/internal/store/models'
