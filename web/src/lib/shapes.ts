// Made by internal/shapes from the Go types the app sends, never by
// hand. TestTheWindowsShapesAreMadeFromGo in cmd/speakertrail-app writes
// it anew when Go changed, and fails until it is committed. What a field
// means is said on the Go type each names.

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

// internal/backups.Entry
export interface Backup {
  name: string
  made: string
  bytes: number
}

// internal/store.About
export interface BackupAbout {
  app: string
  made: string
  version: number
  people: number
  searches: number
  sum?: string
}

// internal/backups.State
export interface BackupsState {
  folder: string
  shown: string
  chosen: boolean
  busy: boolean
  failed?: string
  backups: Backup[]
  unreadable?: string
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

// internal/api.Failure
export interface Failure {
  error: string
  choose?: boolean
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
  list: string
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

// internal/api.keysJSON
export interface Keys {
  keys: SearchUse[]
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
  fit: string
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

// cmd/speakertrail-app.Listening
export interface Listening {
  recording: number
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

// internal/api.meJSON
export interface Me {
  logged_in: boolean
}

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

// cmd/speakertrail-app.ReportMade
export interface ReportMade {
  path: string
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

// cmd/speakertrail-app.ReportWindow
export interface ReportWindow {
  open: boolean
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

// internal/api.runsJSON
export interface Runs {
  runs: Run[]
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

// internal/api.settingsJSON
export interface Settings {
  settings: Setting[]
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

// internal/api.exampleJSON
export interface TemplateExample {
  text: string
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

// cmd/speakertrail-app.UndoAsked
export type UndoAsked = 'undo' | 'redo'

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

// What the app tells the window unasked, by the names cmd/speakertrail-app/events.go gives them.
export const AppEvent = {
  updates: 'updates',
  appLog: 'applog',
  chrome: 'chrome',
  chromeReport: 'chrome-report',
  speech: 'speech',
  language: 'language',
  draft: 'draft',
  judge: 'judge',
  run: 'run',
  dictation: 'dictation',
  loudness: 'loudness',
  reportWindow: 'report-window',
  reportDraft: 'report-draft',
  quit: 'quit',
  undo: 'undo',
  backups: 'backups',
} as const

// What each event carries.
export interface AppEventData {
  updates: UpdateState
  applog: LogStatus
  chrome: Chrome
  'chrome-report': Chrome
  speech: SpeechState
  language: LanguageState
  draft: DraftJob
  judge: JudgeJob
  run: RunNow
  dictation: Dictation
  loudness: Loudness
  'report-window': boolean
  'report-draft': ReportDraft
  quit: Quitting
  undo: UndoAsked
  backups: BackupsState
}
