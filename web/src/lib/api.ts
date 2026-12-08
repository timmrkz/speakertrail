// Everything the window asks of the Go side, as calls of the methods of
// the app's one Wails service, SpeakerTrail in
// cmd/speakertrail-app/routes.go, and everything it is told unasked, as
// Wails events, see cmd/speakertrail-app/events.go. Ported from
// FrameFairy's lib/api.ts. See docs/api.md. All times are RFC 3339
// strings in UTC. The types below are written here by hand, each the Go
// type its comment names, and the Go tests hold them to Go field by
// field: TestEveryCallReachesItsMethod, TestTheInterfaceReadsTheFieldsGoSends
// and TestEveryEventIsHeardAndEveryHeardEventIsSent.
import { Call, Events } from '@wailsio/runtime'

// What People asks for, see docs/api.md.
// internal/api.PeopleQuery
export interface PeopleQuery {
  q?: string
  filter?: PeopleFilter
  // With words, the first filter that has someone when filter has
  // nobody. The answer's filter says which, see docs/api.md.
  first?: boolean
}

// What a search takes: paused pauses it, or resumes it, and notes keeps a
// note.
// internal/api.searchPatch
export interface SearchPatch {
  paused?: boolean
  notes?: string
}

// What changes a person. What is left out stays.
// internal/api.personPatch
export interface PersonPatch {
  notes?: string
  connected?: boolean
  draft?: string
  snooze_months?: number
}

// Events

export const onJudge = (fn: (j: JudgeJob) => void): (() => void) => Events.On('judge', (ev) => fn(ev.data as JudgeJob))
// The app sends where runs stand each time the going run moves on.
export const onRun = (fn: (now: RunNow) => void): (() => void) => Events.On('run', (ev) => fn(ev.data as RunNow))
export const onDraft = (fn: (j: DraftJob) => void): (() => void) => Events.On('draft', (ev) => fn(ev.data as DraftJob))
export const onLoudness = (fn: (n: Loudness) => void): (() => void) => Events.On('loudness', (ev) => fn(ev.data as Loudness))
export const onDictation = (fn: (d: Dictation) => void): (() => void) => Events.On('dictation', (ev) => fn(ev.data as Dictation))
// The report window opened or closed, for Bugs in the sidebar.
export const onReportWindow = (fn: (open: boolean) => void): (() => void) => Events.On('report-window', (ev) => fn(Boolean(ev.data)))
// What became of files dropped on the report window.
export const onReportDraft = (fn: (d: ReportDraft) => void): (() => void) => Events.On('report-draft', (ev) => fn(ev.data as ReportDraft))
export const onQuit = (fn: (q: Quitting) => void): (() => void) => Events.On('quit', (ev) => fn(ev.data as Quitting))
// Where updates stand, as it changes, see lib/updates.svelte.ts.
export const onUpdates = (fn: (u: UpdateState) => void): (() => void) => Events.On('updates', (ev) => fn(ev.data as UpdateState))
// The app's log while Settings is open, see watchAppLog.
export const onAppLog = (fn: (st: LogStatus) => void): (() => void) => Events.On('applog', (ev) => fn(ev.data as LogStatus))
// Where a download of a speech or a language model stands.
export const onSpeech = (fn: (st: SpeechState) => void): (() => void) => Events.On('speech', (ev) => fn(ev.data as SpeechState))
export const onLanguage = (fn: (st: LanguageState) => void): (() => void) => Events.On('language', (ev) => fn(ev.data as LanguageState))

// Where macOS put the title bar and its buttons, of the app's window or
// the report window, whenever it changes, see lib/chrome.svelte.ts.
export function onChrome(window: 'app' | 'report', fn: (c: Chrome) => void): () => void {
  if (window === 'report') return Events.On('chrome-report', (ev) => fn(ev.data as Chrome))
  return Events.On('chrome', (ev) => fn(ev.data as Chrome))
}

// Undo or Redo in the Edit menu, see menu.go. The menu takes Cmd+Z
// before the page sees it. The event goes to the window Tim is in, and
// only when it has the focus does it take it: Cmd+Z typing in Report a
// Problem must not take back a change in the app's window behind it.
// Ported from FrameFairy.
export function onUndo(fn: (how: 'undo' | 'redo') => void): () => void {
  return Events.On('undo', (ev) => {
    if (document.hasFocus()) fn(ev.data as 'undo' | 'redo')
  })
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

// The method of the app's service by the name Wails gives it, see
// SpeakerTrail in cmd/speakertrail-app/routes.go.
const BOUND = 'main.SpeakerTrail.'

// Every call into the Go side. One that fails, or takes longer than a
// person waits without noticing, goes to the app's log, and so do the
// calls of a second with more of them than the app makes on its own,
// which is what a loop gone wrong looks like. The log's own calls, Said
// and Acted, are made as they are, never timed or said: a line about
// the call that carries lines would be one more line to carry, without
// end. Ported from FrameFairy's lib/api.ts, see lib/said.ts.
const call = <T>(method: string, ...args: unknown[]): Promise<T> => {
  const p = (Call.ByName(`${BOUND}${method}`, ...args) as Promise<T>).catch((e: unknown) => {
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

export const api = {
  said: (lines: SaidLine[]) => call<void>('Said', lines),
  acted: (act: Act) => call<void>('Acted', act),
  appLog: () => call<LogStatus>('AppLog'),
  // Whether Settings is open, so the log is sent to it as lines are
  // written, see onAppLog.
  watchAppLog: (on: boolean) => call<void>('WatchAppLog', on),
  showAppLog: () => call<void>('ShowAppLog'),
  // Every file of the log goes, after Settings asked. It gives the log as
  // it is then: the one line that says so.
  removeAppLog: () => call<LogStatus>('RemoveAppLog'),
  people: (q: PeopleQuery) => call<PeopleList>('People', q),
  addPeople: (text: string) => call<Added>('AddPeople', text),
  person: (id: number) => call<PersonDetail>('Person', id),
  // Keeps a LinkedIn page Tim copied in Chrome as a person's profile.
  pasteProfile: (id: number, text: string) => call<PastedProfile>('PasteProfile', id, text),
  // Keeps a page Tim copied in Chrome, with the links it held, as the
  // profile of the person it is, open the person People shows.
  pastePage: (text: string, links: string[], open: number) => call<PastedProfile>('PastePage', text, links, open),
  // Undo and Redo in the Edit menu, for every change Tim makes.
  undo: () => call<Undone>('Undo'),
  redo: () => call<Undone>('Redo'),
  patchPerson: (id: number, patch: PersonPatch) => call<PersonDetail>('PatchPerson', id, patch),
  patchProfile: (id: number, review: Review) => call<void>('PatchProfile', id, review),
  // The profile searches in the order runs take them, those whose words
  // hold q, and the counts and the line on Searches, see Searches.
  searches: (q: string) => call<Searches>('Searches', q),
  addSearch: (query: string) => call<Source>('AddSearch', query),
  patchSearch: (id: number, patch: SearchPatch) => call<Source>('PatchSearch', id, patch),
  checkSearch: (id: number) => call<void>('CheckSearch', id),
  exclusions: () => call<Exclusions>('Exclusions'),
  rounds: () => call<Rounds>('Rounds'),
  applyRound: (text: string) => call<Rounds>('ApplyRound', text),
  takeBackRound: (n: number) => call<TakenBack>('TakeBackRound', n),
  pointsToStart: () => call<Rounds>('PointsToStart'),
  // Adds one as typed, and says the phrase as the app kept it.
  addExclusion: (phrase: string) => call<ExclusionAdded>('AddExclusion', phrase),
  deleteExclusion: (id: number) => call<Exclusions>('DeleteExclusion', id),
  startRun: () => call<RunStarted>('StartRun'),
  runNow: () => call<RunNow>('RunNow'),
  stopRun: (id: number) => call<RunStopped>('StopRun', id),
  run: (id: number) => call<RunDetail>('Run', id),
  settings: () => call<Setting[]>('Settings'),
  // Whether the Exa key is saved, and this month's searches. Never the key.
  keys: () => call<SearchUse[]>('Keys'),
  // Saves the Exa key on the Mac. The app refuses an empty one, and
  // removeKey removes it.
  setKey: (key: string) => call<void>('SetKey', key),
  removeKey: () => call<void>('RemoveKey'),
  // Sends a setting as it was typed. The app reads it by its kind.
  patchSetting: (key: string, text: string) => call<Setting>('PatchSetting', key, text),
  // Where LinkedIn opens: the browser and its profile, and what this Mac has.
  linkedin: () => call<LinkedinWhere>('Linkedin'),
  setLinkedin: (app: string, folder: string) => call<LinkedinWhere>('SetLinkedin', app, folder),
  // Opens a profile link in the chosen browser profile.
  openLinkedin: (id: number) => call<void>('OpenLinkedin', id),
  chrome: (window: 'app' | 'report') => call<Chrome>('Chrome', window),
  // Tells the window whether the page shows dark, for the colour it
  // shows where the page has not painted yet, see lib/ground.svelte.ts.
  ground: (window: 'app' | 'report', dark: boolean) => call<void>('Ground', window, dark),
  // Report a Problem, in a window of its own, see docs/api.md. The report
  // is made on the Desktop and its path, with the home folder as ~, comes
  // back.
  reportProblem: (what: string) => call<string>('ReportProblem', what),
  // Whether the report takes People along.
  takePeople: (on: boolean) => call<ReportDraft>('TakePeople', on),
  // Opens the report window, or brings it forward, and says how it was
  // asked for: "bugs" from the sidebar.
  openReport: (how: string) => call<void>('OpenReport', how),
  // The Mac's clipboard, which the app writes, since the web view refuses
  // the window's own. See docs/api.md, Copy.
  copy: (text: string) => call<void>('Copy', text),
  // Opens it with a toast's words, as a report of its own.
  reportAbout: (text: string) => call<void>('ReportAbout', text),
  reportWindowOpen: () => call<boolean>('ReportWindowOpen'),
  // The draft the Go side keeps until Report: what was written and the
  // pictures, so closing the window loses nothing.
  reportDraft: () => call<ReportDraft>('ReportDraft'),
  saveReportText: (text: string) => call<void>('SaveReportText', text),
  // Attach asks in the open box, a paste hands the picture over in
  // base64. Each gives the draft, with why something was left out.
  attachPictures: () => call<ReportDraft>('AttachPictures'),
  attachPasted: (name: string, data: string) => call<ReportDraft>('AttachPasted', name, data),
  removePicture: (id: string) => call<ReportDraft>('RemovePicture', id),
  putBackPicture: (id: string) => call<ReportDraft>('PutBackPicture', id),
  clearReport: () => call<ReportDraft>('ClearReport'),
  // Dictate: listen gives the recording's number once the microphone is
  // open, what is written down comes as the event dictation, and stopping
  // gives every piece of it. Cancelling drops it.
  listen: () => call<number>('Listen'),
  stopListening: () => call<Dictation>('StopListening'),
  cancelListening: () => call<void>('CancelListening'),
  // The window took the first pieces of the recording in, the last of
  // them as text, the way the person left it.
  settleListening: (recording: number, pieces: number, text: string) => call<void>('SettleListening', recording, pieces, text),
  // The window took the first pieces in and moved on, a new line.
  breakListening: (recording: number, pieces: number) => call<void>('BreakListening', recording, pieces),
  // The speech models, fetched and removed in Settings. Where a download
  // stands comes as the event speech.
  speech: () => call<SpeechState>('Speech'),
  installSpeechModel: (name: string) => call<ModelJob>('InstallSpeechModel', name),
  cancelSpeechDownload: (id: string) => call<void>('CancelSpeechDownload', id),
  removeSpeechModel: (name: string) => call<void>('RemoveSpeechModel', name),
  // The language models, the same as the speech models. Where a download
  // stands comes as the event language.
  language: () => call<LanguageState>('Language'),
  installLanguageModel: (name: string) => call<ModelJob>('InstallLanguageModel', name),
  // Picks the model that drafts, downloaded or not, and answers how they
  // all stand then.
  useLanguageModel: (name: string) => call<LanguageState>('UseLanguageModel', name),
  cancelLanguageDownload: (id: string) => call<void>('CancelLanguageDownload', id),
  removeLanguageModel: (name: string) => call<void>('RemoveLanguageModel', name),
  // First messages: the drafts under way and the latest of each person,
  // and one stopped.
  drafts: () => call<DraftJob[]>('DraftJobs'),
  cancelDraft: (id: number) => call<void>('CancelDraft', id),
  judging: () => call<Judging>('Judging'),
  // Judge on People works down the list People shows under filter, in
  // its order. Judge decided judges everyone Tim decided on.
  judge: (filter: PeopleFilter) => call<JudgeJob>('Judge', filter),
  judgeDecided: () => call<JudgeJob>('JudgeDecided'),
  stopJudging: () => call<void>('StopJudging'),
  // Open again everyone the model rejected. It never rejects them again.
  takeBackJudged: () => call<JudgedTakenBack>('TakeBackJudged'),
  template: () => call<FirstMessageTemplate>('Template'),
  // Adds a part named as typed, with one empty variation, and says the
  // name it was given.
  addTemplatePart: (name: string) => call<TemplateAdded>('AddTemplatePart', name),
  // Gives a part its variations, or adds it at a place.
  putTemplatePart: (name: string, variations: string[], at: number | null) => call<FirstMessageTemplate>('PutTemplatePart', name, variations, at),
  deleteTemplatePart: (name: string) => call<FirstMessageTemplate>('DeleteTemplatePart', name),
  // Puts Tim's first template back.
  resetTemplate: () => call<FirstMessageTemplate>('ResetTemplate'),
  // The same seed makes the same picks.
  templateExample: (seed: number) => call<string>('TemplateExample', seed),
  updates: () => call<UpdateState>('Updates'),
  checkForUpdates: () => call<UpdateState>('CheckForUpdates'),
  followChannel: (channel: string) => call<UpdateState>('FollowChannel', channel),
  restartToUpdate: () => call<void>('RestartToUpdate'),
  openCommit: () => call<void>('OpenCommit'),
  // The question Cmd+Q asked taken away, with Escape or a click, so the
  // next Cmd+Q asks again rather than quitting.
  stayOpen: () => call<void>('StayOpen'),
}

// Types

export type Json = null | boolean | number | string | Json[] | { [key: string]: Json }

// cmd/speakertrail-app.Act
export interface Act {
  id: string
  at: number
  what: string
}

// internal/api.addedJSON
export interface Added {
  run: number
  new: number[]
  here: number[]
  connected: number[]
  other: number
  open?: number
  wait?: string
  drafting: boolean
}

// internal/api.agreementJSON
export interface Agreement {
  connected: Verdicts
  rejected: Verdicts
  unjudged: number
}

// internal/api.browserJSON
export interface Browser {
  app: string
  profiles: BrowserProfile[]
}

// internal/browser.Profile
export interface BrowserProfile {
  folder: string
  name: string
}

// cmd/speakertrail-app.channelTone
export type ChannelTone = '' | 'warn' | 'err'

// internal/api.checkJSON
export interface Check {
  id: number
  source: SourceRef
  mode: string
  http_status: number
  people_found: number
  error: string
  duration_ms: number
  checked_at: string
  fetch_id: number | null
}

// cmd/speakertrail-app.Chrome
export interface Chrome {
  bar: number
  left: number
  right: number
}

// cmd/speakertrail-app.Dictation
export interface Dictation {
  recording: number
  said: string[]
  hearing: string
  error?: string
  ended?: string
  unheard?: string
  asked: number
}

// internal/draft.Fix
export type DraftFix = 'exa_key' | 'language_model' | 'template'

// internal/draft.Job
export interface DraftJob {
  id: string
  person_id: number
  state: string
  model?: string
  text?: string
  started_at: string
  fraction: number
  seconds_left: number | null
  ended: boolean
  error?: string
  fix?: DraftFix
  problem?: string
  no_copy?: boolean
  seq: number
}

// internal/api.exclusionJSON
export interface Exclusion {
  id: number
  phrase: string
  people: number
}

// internal/api.exclusionAddedJSON
export interface ExclusionAdded {
  exclusions: Exclusion[]
  hiding: number
  added: string
}

// internal/api.exclusionsJSON
export interface Exclusions {
  exclusions: Exclusion[]
  hiding: number
}

// internal/api.templateJSON
export interface FirstMessageTemplate {
  parts: TemplatePart[]
  fields: TemplateField[]
  changed: boolean
}

// internal/api.fitLineJSON
export interface FitLine {
  mark: string
  text: string
  passage: string
  found_in: string
}

// internal/api.fitPartJSON
export interface FitPart {
  key: string
  label: string
  points: number
  why: string
  lines: FitLine[]
}

// internal/store.Signal
export interface FitSignal {
  key: string
  label: string
  for: boolean
  passage: string
  found_in: string
}

// internal/api.fixAction
export type FixAction = '' | 'retire' | 'check'

// internal/api.judgeJSON
export interface JudgeCount {
  list: PeopleFilter
  total: number
  first: number
}

// internal/judge.Job
export interface JudgeJob {
  state: string
  from: string
  person_id?: number
  done: number
  total: number
  failed: number
  model?: string
  started_at: string
  fraction: number
  seconds_left: number | null
  error?: string
  seq: number
}

// internal/api.takenBackJudgedJSON
export interface JudgedTakenBack {
  taken_back: number
}

// internal/api.judgementJSON
export interface Judgement {
  verdict: string
  label: string
  why: string
  rejected: boolean
  times: number
}

// internal/api.judgingJSON
export interface Judging {
  job: JudgeJob | null
  agreement: Agreement
  rejected: number
}

// cmd/speakertrail-app.LanguageModelView
export interface LanguageModel {
  name: string
  title: string
  maker: string
  about: string
  download: number
  needs: number
  url: string
  installed: boolean
  inUse: boolean
  recommended: boolean
  fit: ModelFit
  shared: boolean
  loaded: boolean
  loading: boolean
  notLoaded?: string
}

// cmd/speakertrail-app.LanguageStanding
export interface LanguageStanding {
  mark: StandingMark
  why: string
}

// cmd/speakertrail-app.LanguageState
export interface LanguageState {
  models: LanguageModel[]
  folder: string
  server: boolean
  job?: ModelJob
  standing: LanguageStanding
  seq: number
}

// internal/api.lastCheckJSON
export interface LastCheck {
  people_found: number
  http_status: number
  mode: string
  error: string
}

// internal/api.linkAct
export type LinkAct = 'add' | 'open' | 'none'

// internal/api.linkedInJSON
export interface LinkedInFacts {
  url: string
  born_about: number | null
  age: number | null
  age_reason: string
  roles: string
  last_active: string | null
}

// internal/api.linkedinJSON
export interface LinkedinWhere {
  app: string
  folder: string
  known: boolean
  browsers: Browser[]
}

// internal/api.linksJSON
export interface LinksFound {
  new: number
  here: number[]
  other: number
  act: LinkAct
}

// cmd/speakertrail-app.LogStatus
export interface LogStatus {
  path: string
  files: number
  bytes: number
  lines: number
  toasts: LoggedToast[]
}

// cmd/speakertrail-app.LoggedToast
export interface LoggedToast {
  at: number
  text: string
}

// cmd/speakertrail-app.Loudness
export interface Loudness {
  recording: number
  level: number
}

// internal/store.MatchIn
export type MatchIn = 'roles' | 'notes' | 'profile'

// internal/language.Fit, what this Mac can do with a model
export type ModelFit = 'fits' | 'tight' | 'too big' | 'unknown'

// cmd/speakertrail-app.ModelJob
export interface ModelJob {
  id: string
  kind: string
  title: string
  state: string
  progress?: ModelProgress
  error?: string
}

// internal/fetch.Progress
export interface ModelProgress {
  text: string
  fraction: number
  remaining: number
}

// internal/api.pastedJSON
export interface PastedProfile {
  person: PersonDetail
  named: boolean
  drafting: boolean
  added: boolean
}

export type PeopleFilter = 'new' | 'connected' | 'rejected' | 'snoozed'

// internal/api.peopleJSON
export interface PeopleList {
  people: Person[]
  counts: Record<PeopleFilter, number>
  links: LinksFound | null
  judge: JudgeCount
  filter: PeopleFilter
}

// internal/api.personJSON
export interface Person {
  id: number
  name: string
  known_as: string
  headline: string
  city: string
  fit: string
  first_seen: string
  run_id: number
  fit_score: number
  connected: boolean
  signals: FitSignal[]
  appearances: number
  next_appearance: unknown
  profiles: Profile[]
  activity: unknown
  linkedin: LinkedInFacts | null
  read: string
  read_since: string | null
  read_ms: number | null
  read_error?: string
  snoozed_until: string | null
  back: boolean
  judgement: Judgement | null
  not_judged: boolean
  rejected_because?: string
  day?: number
  match?: PersonMatch
}

// internal/api.personDetail
export interface PersonDetail {
  id: number
  name: string
  known_as: string
  headline: string
  city: string
  fit: string
  first_seen: string
  run_id: number
  fit_score: number
  connected: boolean
  signals: FitSignal[]
  next_appearance: unknown
  profiles: Profile[]
  activity: unknown
  linkedin: LinkedInFacts | null
  read: string
  read_since: string | null
  read_ms: number | null
  read_error?: string
  snoozed_until: string | null
  back: boolean
  judgement: Judgement | null
  not_judged: boolean
  rejected_because?: string
  day?: number
  match?: PersonMatch
  appearances: unknown[]
  notes: string
  fit_evidence: string
  affiliations: unknown[]
  sightings: Sighting[]
  draft: string
  drafted_at: string | null
  profile_read_at: string | null
  fit_parts: FitPart[]
}

// internal/store.Match
export interface PersonMatch {
  in: MatchIn
  before: string
  hit: string
  after: string
}

// internal/api.pointsNowJSON
export interface PointsNow {
  parts: PointsOf[]
  signals: PointsOf[]
  start: boolean
}

// internal/api.pointsJSON
export interface PointsOf {
  key: string
  label: string
  part: boolean
  points: number
  before?: number
}

// internal/api.profileJSON
export interface Profile {
  id: number
  platform: string
  url: string
  review: Review
}

// cmd/speakertrail-app.quitWord
export type QuitWord = 'ask' | 'going'

// cmd/speakertrail-app.Quitting
export interface Quitting {
  what: QuitWord
  ms?: number
}

// cmd/speakertrail-app.ReportDraft
export interface ReportDraft {
  text: string
  pictures: ReportPicture[]
  attached: number
  people: boolean
  error?: string
}

// cmd/speakertrail-app.ReportPicture
export interface ReportPicture {
  id: string
  name: string
  width: number
  height: number
  recording?: string
  removed?: boolean
}

// internal/api.review
export type Review = 'open' | 'confirmed' | 'rejected'

// internal/api.roundJSON
export interface Round {
  n: number
  at: string
  text: string
  adds: string[]
  pauses: string[]
  paused: number
  rejected: number
  rejected_names: string[]
  points: PointsOf[]
  taken_back?: string
  newest: boolean
}

// internal/api.roundsJSON
export interface Rounds {
  rounds: Round[]
  points_now: PointsNow
}

// internal/api.runJSON
export interface Run {
  id: number
  kind: string
  state: string
  reads_failed: number
  progress: RunProgress | null
  started_at: string
  finished_at: string | null
  sources_checked: number
  people_new: number
  errors: number
}

// internal/api.runDetailJSON
export interface RunDetail {
  run: Run
  checks: Check[]
  failures: RunFailure[]
}

// internal/api.failureJSON
export interface RunFailure {
  what: StepKind
  source: SourceRef | null
  reason: string
  action: FixAction
  count: number
  detail: string
}

// internal/api.RunNow
export interface RunNow {
  run: Run | null
  took_seconds: number | null
  seq: number
}

// internal/api.progressJSON
export interface RunProgress {
  checks: number
  checks_done: number
  reads: number
  reads_done: number
  reads_expected: number
  done: number
  of: number
  fraction: number
  now: RunStep[]
  seconds_left: number | null
}

// internal/api.startedJSON
export interface RunStarted {
  run_id: number
  started: boolean
}

// internal/api.nowJSON
export interface RunStep {
  kind: StepKind
  label: string
  since: string
}

// internal/api.stoppedJSON
export interface RunStopped {
  run: Run | null
}

// cmd/speakertrail-app.SaidLine
export interface SaidLine {
  at: number
  level?: string
  act?: string
  toast?: boolean
  text: string
}

// internal/store.Use
export interface SearchUse {
  provider: string
  used: number
  budget: number
  set: boolean
}

// internal/api.searchesJSON
export interface Searches {
  sources: Source[]
  all: number
  led_to_connections: number
  paused: number
  top: TopByFit
}

// internal/store.Setting
export interface Setting {
  key: string
  value: Json
  description: string
  updated_at?: string
  kind: string
  group: string
  min?: number
}

// internal/api.sightingJSON
export interface Sighting {
  source_id: number
  source: string
  checked_at: string
}

// internal/api.searchJSON
export interface Source {
  id: number
  name: string
  kind: string
  url: string | null
  query: string
  category: string
  city: string
  status: string
  fetch_mode: string
  notes: string
  last_checked_at: string | null
  next_check_at: string | null
  checks: number
  empty_checks_in_row: number
  points: number
  last_check: LastCheck | null
  health: string
  health_note: string
  discovered_from: string
  made_from?: string
  round?: number
  people: number
  people_connected: number
  paused_why?: string
}

// internal/api.sourceRefJSON
export interface SourceRef {
  id: number
  name: string
  url: string
  status: string
}

// cmd/speakertrail-app.SpeechModelView
export interface SpeechModel {
  name: string
  title: string
  about: string
  maker: string
  languages: string
  download: number
  unpacked: number
  url: string
  recommended: boolean
  installed: boolean
  inUse: boolean
}

// cmd/speakertrail-app.SpeechState
export interface SpeechState {
  models: SpeechModel[]
  folder: string
  job?: ModelJob
}

// cmd/speakertrail-app.standingMark
export type StandingMark = 'ok' | 'warn' | 'err'

// internal/api.stepKind
export type StepKind = 'check' | 'read'

// internal/api.takenBackJSON
export interface TakenBack {
  Removed: number
  Paused: number
  Resumed: number
  Unrejected: number
  Points: boolean
  rounds: Round[]
  points_now: PointsNow
}

// internal/api.templateAddedJSON
export interface TemplateAdded {
  parts: TemplatePart[]
  fields: TemplateField[]
  changed: boolean
  added: string
}

// internal/store.Field
export interface TemplateField {
  name: string
  by: string
  about: string
}

// internal/api.partJSON
export interface TemplatePart {
  name: string
  variations: string[]
  kept?: string
}

// internal/store.ThingKind
export type ThingKind = 'person' | 'people' | 'search' | 'exclusion' | 'template' | 'points' | 'setting'

// internal/api.topJSON
export interface TopByFit {
  of: number
  last: number
  top: number
}

// internal/store.Thing
export interface UndoThing {
  kind: ThingKind
  id?: number
  key?: string
}

// internal/store.Undone
export interface Undone {
  done: boolean
  shows?: UndoThing
  said?: string
}

// cmd/speakertrail-app.UpdateChannel
export interface UpdateChannel {
  id: string
  name: string
  version: string
  conflict: boolean
  label: string
}

// cmd/speakertrail-app.UpdateStanding
export interface UpdateStanding {
  mark: string
  head: string
  more: string
  waiting?: string
  built?: string
  checked?: string
  dot: string
  conflict: boolean
}

// cmd/speakertrail-app.UpdateState
export interface UpdateState {
  version: string
  commit: string
  channel: string
  off: string
  channels: UpdateChannel[]
  picked: string
  follows: string
  gone: string
  ended: string
  building: string
  built: string
  unbuilt: string
  phase: string
  next: string
  nextName: string
  nextCommit: string
  checked: string
  written: number
  total: number
  problem: string
  detail: string
  seq: number
  following: string
  followingLabel: string
  tone: ChannelTone
  standing: UpdateStanding
}

// internal/api.verdictsJSON
export interface Verdicts {
  ask: number
  maybe: number
  no: number
}
