// Typed client for the Speaker Trail HTTP API. See docs/api.md.
// All times are RFC 3339 strings in UTC.
import { Events } from '@wailsio/runtime'
import { AppEvent } from './events'

export type Fit = 'kept' | 'dropped'
export type PersonFit = 'founder' | 'athlete' | 'maker' | 'creator' | 'other'
// What a lookup saw of a startup: its website changed lately, it shows no
// date, nothing changed for a year, it is being wound up, or it is gone.
export type Activity = 'active' | 'unknown' | 'quiet' | 'dissolved' | 'gone'
export type ProfilePlatform =
  | 'linkedin' | 'instagram' | 'youtube' | 'tiktok' | 'x' | 'website' | 'luma' | 'meetup' | 'podcast' | 'other'
export type Review = 'open' | 'confirmed' | 'rejected'
export type SourceStatus = 'candidate' | 'probation' | 'active' | 'retired' | 'manual'
// The API still calls a search a source, and its only kind is this.
export type SourceKind = 'profile_search'
// What a source's page lists: events, startups for a portfolio, or
// businesses run by people for a directory.
export type SourceLists = 'events' | 'startups' | 'businesses'
export type FetchMode = 'auto' | 'http' | 'browser'
export type Health = 'ok' | 'warning' | 'error' | 'never'
// The lists People shows, each in its own order, see docs/api.md.
export type PeopleFilter = 'new' | 'connected' | 'rejected' | 'snoozed'

export interface SourceRef {
  id: number
  name: string
  url: string
}

// Where the app's updates stand, as cmd/speakertrail-app/updates.go says
// it. See docs/UPDATES.md.
export interface UpdateChannel {
  // main, or pr- and the pull request's number.
  id: string
  name: string
  version: string
  // A pull request that no longer merges into main. Its build is still
  // there to try.
  conflict: boolean
  // How the channel list names it, like PR #46, conflicts.
  label: string
}

// The line under the build on the Updates page, as the app says it, see
// cmd/speakertrail-app/updatestanding.go.
export interface UpdateStanding {
  mark: '' | 'off' | 'look' | 'new' | 'err' | 'warn' | 'ok' | 'idle'
  head: string
  more: string
  // more while a run goes, which Relaunch waits for.
  waiting?: string
  // When the newest commit was built while it waits to be signed, and
  // when the app last checked, said as how long ago.
  built?: string
  checked?: string
  // The dot Updates in the sidebar wears, as app.css's .dot classes.
  dot: string
  // Work under way wears the colour of a warning.
  conflict: boolean
}

// Where macOS put the title bar and its buttons, in whole CSS pixels, as
// cmd/speakertrail-app/chrome.go says. All zeros means the system draws
// its own title bar, which is every other system, and then the
// stylesheet keeps its own numbers.
export interface Chrome {
  // The title bar's height, which is the height of the bar the app draws.
  bar: number
  // The left edge of the first of those buttons and the right edge of the
  // last, so the name of what is on screen starts after them.
  left: number
  right: number
}

export type UpdatePhase = '' | 'checking' | 'current' | 'gone' | 'downloading' | 'ready' | 'failed' | 'unstarted'

export interface UpdateState {
  version: string
  commit: string
  // Where the running build came from, empty for one made on this Mac.
  channel: string
  // Why this build does not update itself, empty when it does.
  off: string
  channels: UpdateChannel[] | null
  picked: string
  follows: string
  gone: string
  // What became of the pull request in gone: merged, closed, or empty
  // when the channel list does not say.
  ended: '' | 'merged' | 'closed'
  building: string
  // When the build of building ended, while a Mac on GitHub still has to
  // sign and publish it. Go's zero time while it is being built.
  built: string
  // The newest commit of the channel followed when its build ended
  // without one, empty when there is none.
  unbuilt: string
  phase: UpdatePhase
  next: string
  nextName: string
  nextCommit: string
  checked: string
  written: number
  total: number
  problem: string
  detail: string
  // Higher for every change than for the one before.
  seq: number
  // The channel followed, its name in the list, and the list's colour.
  following: string
  followingLabel: string
  tone: '' | 'warn' | 'err'
  standing: UpdateStanding
}

export interface SearchUse {
  provider: string
  used: number
  budget: number
  set: boolean
}

export interface Profile {
  id: number
  platform: ProfilePlatform
  url: string
  review: Review
}

export interface NextAppearance {
  event_id: number
  title: string
  starts_at: string
  city: string
  role: string
}

// One reason for or against a fit, by the fit rubric, with the passage
// that shows it. found_in: title, event page, event, imprint, lookup,
// portfolio, about page, model, LinkedIn post or LinkedIn profile.
export interface FitSignal {
  key: string
  label: string
  for: boolean
  passage: string
  found_in: string
}

export interface Person {
  id: number
  name: string
  known_as: string
  headline: string
  city: string
  fit: PersonFit
  first_seen: string
  // The run that brought them in, or 0.
  run_id: number
  // The fit from 0 to 100, as of now. fit_parts on the person say why.
  fit_score: number
  signals: FitSignal[]
  // Whether Tim connected with the person on LinkedIn.
  connected: boolean
  appearances: number
  next_appearance: NextAppearance | null
  profiles: Profile[]
  // For a founder: how their startup looked at its last lookup, the most
  // alive one when there are several. Null when nobody looked.
  activity: { state: Activity; since: string | null; note: string; company: string } | null
  // What the confirmed LinkedIn profile says. Null without one.
  linkedin: LinkedInFacts | null
  // Where the profile of someone added from a link stands: being read now
  // since read_since, a read taking about read_ms, waiting its turn in the
  // run, read by the next run, not in Exa's index yet, or empty once
  // read. See docs/api.md.
  read: '' | 'reading' | 'waiting' | 'next' | 'not_indexed' | 'failed'
  read_since: string | null
  read_ms: number | null
  read_error?: string
  // When someone Tim snoozed comes back to New, null unless they
  // are snoozed now. back says their snooze ended in the last week.
  snoozed_until: string | null
  back: boolean
  // What the language model made of them, null until it judged them. See
  // docs/api.md, Judging.
  judgement: Judgement | null
  // Why the app rejected them, like "Likely 45, over 40" or "A fit of
  // 12, 15 or less", unless Tim took it back.
  rejected_because?: string
  // Open, but the language model cannot judge them, since the app has no
  // profile text of them, so the row says Not judged.
  not_judged: boolean
  // Where the roles, Tim's notes or the profile hold a word of the search
  // on People that name, headline and city do not show, so the row can
  // say why the person is there. Only in the list, and only with words.
  match?: PersonMatch
  // How many whole days of 24 hours ago they came in, 0 for the last 24
  // hours, only under New without words, where a line divides the days.
  day?: number
}

export interface PersonMatch {
  in: 'roles' | 'notes' | 'profile'
  before: string
  hit: string
  after: string
}

// The language model's verdict on a person: ask them onto the podcast,
// maybe, or not for the podcast, with the label the window shows and one
// line on why. The why is the model's, untrusted, and shown as text.
export interface Judgement {
  verdict: 'ask' | 'maybe' | 'no'
  label: string
  why: string
  // Whether the language model or the app rejected them, not taken back
  // by Tim. Why the app did is the person's rejected_because.
  rejected: boolean
  // How many judgements the verdict comes from.
  times: number
}

// The judging under way, or the last, see docs/api.md, Judging. It comes
// as the event judge each time it moves on.
// Whom Judge on People judges on the list People shows, as Go decides:
// list is the list it goes down, Rejected under Rejected and New under any
// other, total how many, first how many of them for the first time on this
// brief and text.
export interface JudgeCount {
  list: 'new' | 'rejected'
  total: number
  first: number
}

export interface JudgeJob {
  state: 'loading' | 'judging' | 'done' | 'failed' | 'cancelled'
  // What started it: Judge on People, a run, or Compare in Settings.
  from: 'open' | 'rejected' | 'run' | 'paste' | 'decided'
  // Whom it judges now, missing between two.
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

// What the model made of the people Tim decided on himself.
export interface Verdicts {
  ask: number
  maybe: number
  no: number
}
export interface Judging {
  job: JudgeJob | null
  agreement: { connected: Verdicts; rejected: Verdicts; unjudged: number }
  // How many people the model's no rejected, not taken back.
  rejected: number
}

export function onJudge(fn: (j: JudgeJob) => void): () => void {
  return Events.On(AppEvent.judge, (ev) => fn(ev.data as JudgeJob))
}

// What a search that holds links would add: profiles new to the app, the
// people here already by id, and other links, like a company page. act
// is what Run turns into, as the app decides: Add, Open the one person
// here, or a greyed Add for links that add nobody.
// The answer to a paste: the person now, whether the page gave their
// name, and whether the paste started their first message, as Draft
// does.
export interface PastedProfile {
  person: PersonDetail
  named: boolean
  drafting: boolean
  // The page added them, someone new.
  added: boolean
}

// What Undo or Redo in the Edit menu did: whether there was anything to
// take, and what it changed, see docs/api.md, Undo.
export interface Undone {
  done: boolean
  shows?: UndoThing
  // What a step that took people out or put them back did, to say.
  said?: string
}

// What one step changed: a person, a search or an exclusion by its id,
// the template, a setting by its key, or the people a run found or links
// or a page added, see store.Thing.
export type UndoThing =
  | { kind: 'person' | 'search' | 'exclusion'; id: number }
  | { kind: 'template' }
  | { kind: 'points' }
  | { kind: 'people' }
  | { kind: 'setting'; key: string }

export interface LinksFound {
  new: number
  here: number[]
  other: number
  act: 'add' | 'open' | 'none'
}

// What came of adding links. wait says why the profiles wait for the
// next run, like a missing Exa key.
export interface Added {
  run: number
  new: number[]
  here: number[]
  // Those here already whom adding marked connected.
  connected: number[]
  other: number
  // The person to open: the one here the links lead to, when they add
  // nobody new, or the one they add, when they lead to nobody else.
  open?: number
  wait?: string
  // Whether the first message to the one person added is being drafted.
  drafting: boolean
}

export interface LinkedInFacts {
  // The profile, gone with the rest once it is rejected. The LinkedIn
  // button takes its link from profiles, so it stays.
  url: string
  // The likely year of birth, and the step on the profile that shows it.
  born_about: number | null
  // About how old they are now, as the fit counts it, null when not known.
  age: number | null
  age_reason: string
  // The roles held now, like "Gründerin, Studio Beispiel".
  roles: string
  // The newest post, comment or reaction.
  last_active: string | null
}

export interface Appearance {
  role: string
  // The passage from the event page that puts the person on stage, when
  // the language model found them. Empty when the rules found them.
  evidence: string
  event: { id: number; title: string; starts_at: string; city: string; venue: string; url: string }
}

export interface PersonDetail extends Omit<Person, 'appearances'> {
  // The list gives a count. The detail replaces it with the list itself.
  appearances: Appearance[]
  notes: string
  // Where an event page says the person founded or runs something.
  fit_evidence: string
  // Each business the person runs or belongs to, with its website and its
  // imprint when a lookup found them. The imprint gives an email address,
  // by law. The app stores the link, never the address.
  affiliations: { organisation: string; role: string; current: boolean; website: string; imprint_url: string }[]
  sightings: { source_id: number; source: string; checked_at: string }[]
  // The first message to them, as the language model wrote it at
  // drafted_at and as it was changed since, empty before the first.
  draft: string
  drafted_at: string | null
  // When Exa's index gave the profile text a draft is written from, null
  // while the app has none and a draft reads it first.
  profile_read_at: string | null
  // What fit_score adds up, in the order Why shows them.
  fit_parts: FitPart[]
}

// One part of the fit, with the points it gave and why: who, younger,
// active or near.
export interface FitPart {
  key: string
  label: string
  points: number
  why: string
  // What the part shows under it, each line with a tick, a cross or
  // neither: the signals of Who they are, or the why of the others.
  lines: FitLine[]
}

export interface FitLine {
  mark: 'for' | 'against' | 'neither'
  text: string
  passage: string
  found_in: string
}

export interface PeopleQuery {
  q?: string
  filter?: PeopleFilter
  // With words, the first filter that has someone when filter has
  // nobody. The answer's filter says which, see docs/api.md.
  first?: boolean
}

export interface LastCheck {
  // The people it kept.
  people_found: number
  http_status: number
  mode: string
  error: string
}

export interface Source {
  id: number
  name: string
  kind: SourceKind
  url: string | null
  query: string | null
  category: string
  city: string
  status: SourceStatus
  fetch_mode: FetchMode
  notes: string
  last_checked_at: string | null
  next_check_at: string | null
  checks: number
  empty_checks_in_row: number
  points: number
  last_check: LastCheck | null
  health: Health
  health_note: string
  discovered_from: string
  // The search a run made this one from, in another city, when a run
  // made it.
  made_from?: string
  // The round from Claude that added it, see Round.
  round?: number
  // Everyone the source ever found, and how many of them Tim connected
  // with.
  people: number
  people_connected: number
  // Why the app paused the search itself, when it did, like "Paused
  // itself: 2 of 12 connected, under half of your 43 %".
  paused_why?: string
}

// An exclusion is a word or phrase, like "Online Marketing". Profile
// searches leave out anyone whose headline or roles contain it, and People
// hides those found before, unless Tim connected with them. people is how
// many it hides now.
export interface Exclusion {
  id: number
  phrase: string
  people: number
}

// A round of tuning from Claude, pasted into Rounds in Settings, see
// docs/api.md. adds and pauses are what its text asks for, paused how
// many searches it paused in all the cities, newest whether Take back
// undoes it.
export interface Round {
  n: number
  at: string
  text: string
  adds: string[]
  pauses: string[]
  paused: number
  // How many people it rejected, and their names, which are personal.
  rejected: number
  rejected_names: string[]
  points: PointsOf[]
  taken_back?: string
  newest: boolean
}

// What Searches shows: the profile searches in the order runs take them,
// see store.Data.InRunOrder, only those that hold the words looked for.
// all, led_to_connections and paused count every search, whatever was
// looked for. top is the line on Searches.
export interface Searches {
  sources: Source[]
  all: number
  led_to_connections: number
  paused: number
  top: TopByFit
}

// Of the last connections Tim made from People, up to 20, how many were
// in its top 20 by fit when he connected, see store.Data.TopByFit.
export interface TopByFit {
  of: number
  last: number
  top: number
}

// The points of a part of the fit or a signal of Who they are, by its
// name as Why shows it. part says it is a part, which gives its points at
// most. before is what a round's points line found.
export interface PointsOf {
  key: string
  label: string
  part: boolean
  points: number
  before?: number
}

// Every round, the newest first, and the points of the fit now: the four
// parts, the signals a round set, and whether they are where they began.
export interface Rounds {
  rounds: Round[]
  points_now: { parts: PointsOf[]; signals: PointsOf[]; start: boolean }
}

// What taking a round back did, with every round after it. Unrejected is
// how many people it rejected are open again. Points says
// the points of the fit are back as they were before the round.
export interface TakenBack extends Rounds {
  Removed: number
  Paused: number
  Resumed: number
  Unrejected: number
  Points: boolean
}

// Every exclusion in the order Go sorts them, and how many people they
// hide together. Adding and removing one answer it too, so the window
// neither sorts nor counts, see docs/api.md.
export interface Exclusions {
  exclusions: Exclusion[]
  hiding: number
}

// lists switches what a source's page is read as.
// paused pauses a profile search, or resumes it.
export type SourcePatch = Partial<Pick<Source, 'fetch_mode' | 'notes' | 'name'>> & { lists?: SourceLists; paused?: boolean }

export interface RunProgress {
  checks: number
  checks_done: number
  reads: number
  reads_done: number
  // The reads the run should end with: those queued, and as many more as
  // checks brought lately for the checks still to come.
  reads_expected: number
  // The searches asked and profiles read, of all the run will do, and
  // the one of the other from 0 to 1, or -1 while there is nothing to
  // count, as the app works them out.
  done: number
  of: number
  fraction: number
  // What runs at this moment: a check of a search or a read of a profile.
  now: { kind: 'check' | 'read'; label: string; since: string }[]
  // Measured from how long earlier checks and reads took. Null until there
  // is anything to measure against.
  seconds_left: number | null
}

// A run's true state. Interrupted: the app stopped under it, and it ended
// when the app started again.
export type RunState = 'going' | 'finished' | 'stopped' | 'interrupted'

export interface Run {
  id: number
  // manual for a run started by hand, add for one that reads the profiles
  // of links Tim added, check for Check now
  kind: 'nightly' | 'manual' | 'add' | 'check'
  state: RunState
  // Profiles this run could not read.
  reads_failed: number
  // How far a going run is. Null once it has ended.
  progress: RunProgress | null
  started_at: string
  finished_at: string | null
  sources_checked: number
  people_new: number
  errors: number
}

// What failed in a run, in plain words. One per search for checks, one
// per reason for reads. action is the one thing that fixes it.
export interface RunFailure {
  what: 'check' | 'read'
  source: (SourceRef & { status: SourceStatus }) | null
  reason: string
  action: '' | 'retire' | 'check'
  count: number
  detail: string
}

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

export type Json = null | boolean | number | string | Json[] | { [key: string]: Json }

export interface Setting {
  key: string
  value: Json
  description: string
  updated_at: string
  // Which field fits it.
  kind: 'number' | 'text'
  // The part of Settings it sits in.
  group: 'searches' | 'drafts' | 'judging'
  // The least a number setting takes, for its field's arrow keys.
  min?: number
}

// Transport

export class ApiError extends Error {
  status: number
  // The app needs a choice in Settings first, like where LinkedIn opens.
  choose: boolean
  constructor(status: number, message: string, choose = false) {
    super(message)
    this.status = status
    this.choose = choose
  }
}

function qs(params: object): string {
  const s = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') s.set(k, String(v))
  }
  const out = s.toString()
  return out ? `?${out}` : ''
}

// Every request to the Go side. One that fails, or takes longer than a
// person waits without noticing, goes to the app's log, and so do the
// requests of a second with more of them than the app makes on its own,
// which is what a loop gone wrong looks like. A request is named by its
// method and path, never its query, which can hold what was typed in a
// search. Ported from FrameFairy's lib/api.ts, see lib/said.ts.
// The speech models in Settings, see docs/api.md, Speech models.
export interface SpeechModel {
  name: string
  title: string
  about: string
  maker: string
  languages: string
  // The archive's size and what it takes once unpacked, in bytes.
  download: number
  unpacked: number
  url: string
  recommended: boolean
  installed: boolean
  // The one Dictate hears with, as the app says.
  inUse: boolean
}

// How far a download has come: what it does now, the share done from 0
// to 1 and the seconds left, -1 where it cannot say.
export interface ModelProgress {
  text: string
  fraction: number
  remaining: number
}

// A download of a model, a speech model or a language model, in the
// shape of FrameFairy's job.
export interface ModelJob {
  id: string
  kind: 'model'
  title: string
  state: 'queued' | 'running' | 'done' | 'failed' | 'cancelled'
  progress?: ModelProgress
  error?: string
}

export interface SpeechState {
  models: SpeechModel[]
  // The models folder, with the home folder as ~.
  folder: string
  job?: ModelJob
}

// The language models in Settings, the way the speech models are, see
// docs/api.md, Language models.
export interface LanguageModel {
  name: string
  title: string
  maker: string
  about: string
  // The file's size, and the memory it takes once loaded, in bytes.
  download: number
  needs: number
  url: string
  recommended: boolean
  installed: boolean
  // The one that drafts, as the app says.
  inUse: boolean
  // What this Mac can do with it.
  fit: 'fits' | 'tight' | 'too big' | 'unknown'
  // Taken from FrameFairy's folder, one file on disk for both apps.
  shared: boolean
  // In memory now, ready to draft at once, being loaded ahead now, and
  // why the last load ahead failed.
  loaded: boolean
  loading: boolean
  notLoaded?: string
}

// Whether a draft can be written now, and what stands in the way when it
// cannot, as the app judges it: ok, warn when a download would do, err
// when this Mac or this build cannot.
export interface LanguageStanding {
  mark: 'ok' | 'warn' | 'err'
  why: string
}

export interface LanguageState {
  standing: LanguageStanding
  models: LanguageModel[]
  folder: string
  // Whether llama-server is in the app, to run a model with.
  server: boolean
  job?: ModelJob
  // Higher for every state than for the one made before it, so the
  // newer of an answer and an event is kept.
  seq: number
}

// A first message being drafted for a person, see docs/api.md, Drafts.
// It comes as the event draft each time it moves on.
export interface DraftJob {
  id: string
  person_id: number
  state: 'queued' | 'reading' | 'loading' | 'writing' | 'done' | 'failed' | 'cancelled'
  model?: string
  // What the model wrote so far. Untrusted, and shown as text.
  text?: string
  started_at: string
  // How far it is from 0 to 1, and about how long is left, from how long
  // earlier drafts took. -1 and null before there was one.
  fraction: number
  seconds_left: number | null
  // Whether it is over: done, failed or cancelled.
  ended: boolean
  // Why it failed, while that still stands.
  error?: string
  // What in Settings fixes the failure, when something there does.
  fix?: 'exa_key' | 'language_model' | 'template'
  // Why a draft that is done lacks the model's part, with … in its place.
  problem?: string
  // Whether it failed because Exa's index has no copy of their profile.
  no_copy?: boolean
  // Higher for every change than for the one before it, of any draft, so
  // an answer that arrives after a newer event is told apart from it.
  seq: number
}

// The template a first message is put together from, see docs/api.md,
// First message template.
export interface TemplatePart {
  name: string
  variations: string[]
  // Why the part cannot be taken out, from the app. Missing when it can.
  kept?: string
}
export interface TemplateField {
  name: string
  by: 'app' | 'model'
  about: string
}
export interface FirstMessageTemplate {
  parts: TemplatePart[]
  fields: TemplateField[]
  changed: boolean
}

export function onDraft(fn: (j: DraftJob) => void): () => void {
  return Events.On(AppEvent.draft, (ev) => fn(ev.data as DraftJob))
}

// What is being written down while somebody dictates: every piece settled
// so far, in order, and what follows them, still being heard. See
// listen.go and docs/api.md, Dictate.
export interface Dictation {
  recording: number
  said: string[]
  hearing: string
  error?: string
  // Why the recording stopped by itself, with said all of it.
  ended?: string
  // Why the microphone hears nothing, while it goes on recording.
  unheard?: string
  // How many settleListening and breakListening calls said holds.
  asked: number
}

// How loud the microphone is while it records, from 0 for a quiet room to
// 1 for a raised voice, ten times a second. See listen.go.
export interface Loudness {
  recording: number
  level: number
}

// A picture attached to a report, which the window shows from
// /api/report/picture?id=.
export interface ReportPicture {
  id: string
  name: string
  width: number
  height: number
  // The ending a screen recording is kept under, like mov, and none for
  // a picture. A recording is kept as it came, with no picture and no
  // size, see cmd/speakertrail-app/recording.go.
  recording?: string
  // Removed by the person and kept, in its place, to be put back.
  removed?: boolean
}

// A report before it is made. error says why pictures just given were
// left out.
export interface ReportDraft {
  text: string
  // In the order they came, the removed ones too, marked, in their place.
  pictures: ReportPicture[]
  // How many of them are not removed.
  attached: number
  // Whether the report takes People along, without names or links.
  people: boolean
  error?: string
}

export function onLoudness(fn: (n: Loudness) => void): () => void {
  return Events.On(AppEvent.loudness, (ev) => fn(ev.data as Loudness))
}

export function onDictation(fn: (d: Dictation) => void): () => void {
  return Events.On(AppEvent.dictation, (ev) => fn(ev.data as Dictation))
}

// The report window opened or closed, for Bugs in the sidebar.
export function onReportWindow(fn: (open: boolean) => void): () => void {
  return Events.On(AppEvent.reportWindow, (ev) => fn(Boolean(ev.data)))
}

// What became of files dropped on the report window.
export function onReportDraft(fn: (d: ReportDraft) => void): () => void {
  return Events.On(AppEvent.reportDraft, (ev) => fn(ev.data as ReportDraft))
}

// Undo or Redo in the Edit menu, see menu.go. The menu takes Cmd+Z
// before the page sees it. The event goes to every window, and only the
// one Tim is in takes it: Cmd+Z typing in Report a Problem must not take
// back a change in the app's window behind it. Ported from FrameFairy.
export function onUndo(fn: (how: 'undo' | 'redo') => void): () => void {
  return Events.On(AppEvent.undo, (ev) => {
    if (document.hasFocus()) fn(ev.data === 'redo' ? 'redo' : 'undo')
  })
}

export function pictureUrl(id: string): string {
  return `/api/report/picture?id=${encodeURIComponent(id)}`
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const call = `${method} ${path.split('?')[0]}`
  const from = performance.now()
  counted(call)
  try {
    const v = await send<T>(method, path, body)
    const ms = performance.now() - from
    if (ms > SLOW) tell(`calls: ${call} took ${Math.round(ms)} ms`)
    return v
  } catch (e) {
    tell(`calls: ${call} failed after ${Math.round(performance.now() - from)} ms: ${e instanceof Error ? e.message : String(e)}`)
    throw e
  }
}

// What the log is told through, set by lib/said.ts, which needs this file
// and so cannot be imported here.
let tell: (line: string) => void = () => {}
export function tellTo(fn: (line: string) => void) {
  tell = fn
}

// A request slower than this is said, in ms. Low enough to catch what a
// person feels as the app taking a moment, see SLOWLY in said.ts.
const SLOW = 150
// More requests than this in a second are said, with which they were.
const MANY = 60
let second = 0
let calls = new Map<string, number>()
function counted(call: string) {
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
  calls.set(call, (calls.get(call) ?? 0) + 1)
}

async function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? { Accept: 'application/json' } : { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'Could not reach the app. Try again.')
  }
  if (!res.ok) {
    let message = `Request failed with status ${res.status}`
    let choose = false
    try {
      const data = await res.json()
      if (data && typeof data.error === 'string') message = data.error
      choose = data?.choose === true
    } catch {
      // Not JSON. Keep the generic message.
    }
    throw new ApiError(res.status, message, choose)
  }
  if (res.status === 204) return undefined as T
  const text = await res.text()
  return (text ? JSON.parse(text) : undefined) as T
}

export interface BrowserProfile {
  folder: string
  name: string
}

export interface LinkedinWhere {
  app: string
  folder: string
  // Whether the chosen profile is still there.
  known: boolean
  browsers: { app: string; profiles: BrowserProfile[] }[]
}

// A line the window says for the app's log, see lib/said.ts and
// cmd/speakertrail-app/applog.go.
export interface SaidLine {
  at: number
  level?: 'error' | 'warn' | 'info' | 'debug' | 'trace'
  act?: string
  toast?: boolean
  text: string
}

// The app's log as Settings shows it, as LogStatus in
// cmd/speakertrail-app/applog.go: the file in use, how many files there
// are with the older ones, their bytes and lines, and the last toasts
// about something that went wrong, newest first.
export interface LogStatus {
  path: string
  files: number
  bytes: number
  lines: number
  toasts: { at: number; text: string }[]
}

// Where the backups stand, as backups.State in internal/backups: the
// folder they go in, as Finder names it, whether Tim picked it, whether
// one is being made, why the last failed, and those in the folder,
// newest first. The app sends it again as it changes, as the event
// backups. See docs/backup.md.
export interface BackupsState {
  folder: string
  shown: string
  chosen: boolean
  busy: boolean
  failed?: string
  backups: Backup[]
  unreadable?: string
}

export interface Backup {
  name: string
  made: string
  bytes: number
}

// What a backup holds, store.About, for Tim to see before he restores it.
export interface BackupAbout {
  app: string
  made: string
  version: number
  people: number
  searches: number
}

// The log's own requests are sent as they are, never timed or said: a
// line about the request that carries lines would be one more line to
// carry, without end.
const quietly = (path: string, body: unknown) =>
  send<void>('POST', path, body)

export const api = {
  said: (lines: SaidLine[]) => quietly('/api/log/said', lines),
  acted: (act: { id: string; at: number; what: string }) => quietly('/api/log/acted', act),
  appLog: () => request<LogStatus>('GET', '/api/log'),
  // Whether Settings is open, so the log is sent to it as lines are
  // written, see onAppLog in lib/applog.svelte.ts.
  watchAppLog: (on: boolean) => request<void>('POST', '/api/log/watch', { on }),
  showAppLog: () => request<void>('POST', '/api/log/show', {}),
  // Every file of the log goes, after Settings asked. It gives the log as
  // it is then: the one line that says so.
  removeAppLog: () => request<LogStatus>('DELETE', '/api/log'),
  backups: () => request<BackupsState>('GET', '/api/backups'),
  backUpNow: () => request<BackupsState>('POST', '/api/backups/now', {}),
  // Asks for a folder in the Mac's open box, or with useDefault goes
  // back to iCloud Drive.
  pickBackupFolder: (useDefault: boolean) => request<BackupsState>('POST', '/api/backups/folder', { default: useDefault }),
  showBackups: () => request<void>('POST', '/api/backups/show', {}),
  lookAtBackup: (name: string) => request<BackupAbout>('GET', `/api/backups/look${qs({ name })}`),
  // The app quits and opens again with the backup in place.
  restoreBackup: (name: string) => request<void>('POST', '/api/backups/restore', { name }),
  people: (q: PeopleQuery) => request<{ people: Person[]; counts: Record<PeopleFilter, number>; links: LinksFound | null; judge: JudgeCount; filter: PeopleFilter }>('GET', `/api/people${qs(q)}`),
  addPeople: (text: string) => request<Added>('POST', '/api/people', { text }),
  person: (id: number) => request<PersonDetail>('GET', `/api/people/${id}`),
  // Keeps a LinkedIn page Tim copied in Chrome as a person's profile.
  pasteProfile: (id: number, text: string) => request<PastedProfile>('PUT', `/api/people/${id}/profile`, { text }),
  pastePage: (body: { text: string; links: string[]; open: number }) => request<PastedProfile>('POST', '/api/people/profile', body),
  // Undo and Redo in the Edit menu, for every change Tim makes.
  undo: () => request<Undone>('POST', '/api/undo', {}),
  redo: () => request<Undone>('POST', '/api/redo', {}),
  patchPerson: (id: number, patch: { notes?: string; connected?: boolean; draft?: string; snooze_months?: number }) => request<PersonDetail>('PATCH', `/api/people/${id}`, patch),
  patchProfile: (id: number, review: Review) => request<void>('PATCH', `/api/profiles/${id}`, { review }),
  sources: (q: { status?: string; q?: string; kind?: SourceKind } = {}) => request<{ sources: Source[] }>('GET', `/api/sources${qs(q)}`).then((r) => r.sources),
  // The profile searches in the order runs take them, those whose words
  // hold q, and the counts and the line on Searches, see Searches.
  searches: (q = '') => request<Searches>('GET', `/api/sources${qs({ kind: 'profile_search', q })}`),
  addProfileSearch: (query: string) => request<Source>('POST', '/api/sources', { query, kind: 'profile_search' }),
  patchSource: (id: number, patch: SourcePatch) => request<Source>('PATCH', `/api/sources/${id}`, patch),
  checkSource: (id: number) => request<void>('POST', `/api/sources/${id}/check`),
  exclusions: () => request<Exclusions>('GET', '/api/exclusions'),
  rounds: () => request<Rounds>('GET', '/api/rounds'),
  applyRound: (text: string) => request<Rounds>('POST', '/api/rounds', { text }),
  takeBackRound: (n: number) => request<TakenBack>('POST', `/api/rounds/${n}/take-back`, {}),
  pointsToStart: () => request<Rounds>('POST', '/api/points/start', {}),
  // Adds one as typed, and says the phrase as the app kept it.
  addExclusion: (phrase: string) => request<Exclusions & { added: string }>('POST', '/api/exclusions', { phrase }),
  deleteExclusion: (id: number) => request<Exclusions>('DELETE', `/api/exclusions/${id}`, {}),
  startRun: () => request<{ run_id: number; started: boolean }>('POST', '/api/runs', {}),
  currentRun: () => request<{ run: Run | null; took_seconds: number | null }>('GET', '/api/runs/current'),
  stopRun: (id: number) => request<{ run: Run | null }>('POST', `/api/runs/${id}/stop`, {}),
  run: (id: number) => request<{ run: Run; checks: Check[]; failures: RunFailure[] }>('GET', `/api/runs/${id}`),
  settings: () => request<{ settings: Setting[] }>('GET', '/api/settings').then((r) => r.settings),
  // Whether the Exa key is saved, and this month's searches. Never the key.
  keys: () => request<{ keys: SearchUse[] }>('GET', '/api/keys').then((r) => r.keys),
  // Saves the Exa key on the Mac. The app refuses an empty one, and
  // removeKey removes it.
  setKey: (key: string) => request<void>('PUT', '/api/keys/exa', { key }),
  removeKey: () => request<void>('DELETE', '/api/keys/exa'),
  // Sends a setting as it was typed. The app reads it by its kind.
  patchSetting: (key: string, text: string) => request<Setting>('PATCH', `/api/settings/${encodeURIComponent(key)}`, { text }),
  // Where LinkedIn opens: the browser and its profile, and what this Mac has.
  linkedin: () => request<LinkedinWhere>('GET', '/api/linkedin'),
  setLinkedin: (app: string, folder: string) => request<LinkedinWhere>('PUT', '/api/linkedin', { app, folder }),
  // Opens a profile link in the chosen browser profile.
  openLinkedin: (id: number) => request<void>('POST', `/api/people/${id}/linkedin`, {}),
  chrome: (window: 'app' | 'report' = 'app') => request<Chrome>('GET', window === 'report' ? '/api/chrome?window=report' : '/api/chrome'),
  // Tells the window whether the page shows dark, for the colour it
  // shows where the page has not painted yet, see lib/ground.svelte.ts.
  ground: (window: 'app' | 'report', dark: boolean) =>
    request<void>('PUT', window === 'report' ? '/api/ground?window=report' : '/api/ground', { dark }),
  // Report a Problem, in a window of its own, see docs/api.md. The report
  // is made on the Desktop and its path, with the home folder as ~, comes
  // back.
  reportProblem: (what: string) => request<{ path: string }>('POST', '/api/report/send', { what }).then((r) => r.path),
  // Whether the report takes People along.
  takePeople: (people: boolean) => request<ReportDraft>('PUT', '/api/report/people', { people }),
  // Opens the report window, or brings it forward, and says how it was
  // asked for: "bugs" from the sidebar.
  openReport: (how: string) => request<void>('POST', '/api/report/open', { how }),
  // The Mac's clipboard, which the app writes, since the web view refuses
  // the window's own. See docs/api.md, Copy.
  copy: (text: string) => request<void>('POST', '/api/clipboard', { text }),
  // Opens it with a toast's words, as a report of its own.
  reportAbout: (text: string) => request<void>('POST', '/api/report/about', { text }),
  reportWindowOpen: () => request<{ open: boolean }>('GET', '/api/report/window').then((r) => r.open),
  // The draft the Go side keeps until Report: what was written and the
  // pictures, so closing the window loses nothing.
  reportDraft: () => request<ReportDraft>('GET', '/api/report'),
  saveReportText: (text: string) => request<void>('PUT', '/api/report/text', { text }),
  // Attach asks in the open box, a paste hands the picture over in
  // base64. Each gives the draft, with why something was left out.
  attachPictures: () => request<ReportDraft>('POST', '/api/report/pick', {}),
  // The name goes in the address too, so a paste too big to be read is
  // still turned away by its name.
  attachPasted: (name: string, data: string) =>
    request<ReportDraft>('POST', `/api/report/pasted?name=${encodeURIComponent(name)}`, { name, data }),
  removePicture: (id: string) => request<ReportDraft>('POST', '/api/report/remove', { id }),
  putBackPicture: (id: string) => request<ReportDraft>('POST', '/api/report/put-back', { id }),
  clearReport: () => request<ReportDraft>('POST', '/api/report/clear', {}),
  // Dictate: listen gives the recording's number once the microphone is
  // open, what is written down comes as the event dictation, and stopping
  // gives every piece of it. Cancelling drops it.
  listen: () => request<{ recording: number }>('POST', '/api/listen', {}).then((r) => r.recording),
  stopListening: () => request<Dictation>('POST', '/api/listen/stop', {}),
  cancelListening: () => request<void>('POST', '/api/listen/cancel', {}),
  // The window took the first pieces of the recording in, the last of
  // them as text, the way the person left it.
  settleListening: (recording: number, pieces: number, text: string) => request<void>('POST', '/api/listen/settle', { recording, pieces, text }),
  // The window took the first pieces in and moved on, a new line.
  breakListening: (recording: number, pieces: number) => request<void>('POST', '/api/listen/break', { recording, pieces }),
  // The speech models, fetched and removed in Settings. Where a download
  // stands comes as the event speech.
  speech: () => request<SpeechState>('GET', '/api/speech'),
  installSpeechModel: (name: string) => request<ModelJob>('POST', '/api/speech/install', { name }),
  cancelSpeechDownload: (id: string) => request<void>('POST', '/api/speech/cancel', { id }),
  removeSpeechModel: (name: string) => request<void>('DELETE', `/api/speech/models/${encodeURIComponent(name)}`, {}),
  // The language models, the same as the speech models. Where a download
  // stands comes as the event language.
  language: () => request<LanguageState>('GET', '/api/language'),
  installLanguageModel: (name: string) => request<ModelJob>('POST', '/api/language/install', { name }),
  // Picks the model that drafts, downloaded or not, and answers how they
  // all stand then.
  useLanguageModel: (name: string) => request<LanguageState>('POST', '/api/language/use', { name }),
  cancelLanguageDownload: (id: string) => request<void>('POST', '/api/language/cancel', { id }),
  removeLanguageModel: (name: string) => request<void>('DELETE', `/api/language/models/${encodeURIComponent(name)}`, {}),
  // First messages: the drafts under way and the latest of each person,
  // one started for a person, and stopped again.
  drafts: () => request<DraftJob[]>('GET', '/api/drafts'),
  judging: () => request<Judging>('GET', '/api/judge'),
  // Judge the open people not judged yet, or everyone Tim decided on.
  // Judge on People works down the list in the order sort gives it.
  judge: (from: 'open' | 'decided', filter?: PeopleFilter) => request<JudgeJob>('POST', '/api/judge', { from, filter }),
  stopJudging: () => request<void>('POST', '/api/judge/cancel', {}),
  // Open again everyone the model rejected. It never rejects them again.
  takeBackJudged: () => request<{ taken_back: number }>('POST', '/api/judge/take-back', {}),
  template: () => request<FirstMessageTemplate>('GET', '/api/template'),
  // Adds a part named as typed, with one empty variation, and says the
  // name it was given.
  addTemplatePart: (name: string) => request<FirstMessageTemplate & { added: string }>('POST', '/api/template/parts', { name }),
  // Gives a part its variations, or adds it at a place.
  putTemplatePart: (name: string, variations: string[], at?: number) =>
    request<FirstMessageTemplate>('PUT', `/api/template/parts/${encodeURIComponent(name)}`, { variations, at }),
  deleteTemplatePart: (name: string) => request<FirstMessageTemplate>('DELETE', `/api/template/parts/${encodeURIComponent(name)}`, {}),
  // Puts Tim's first template back.
  resetTemplate: () => request<FirstMessageTemplate>('DELETE', '/api/template', {}),
  // The same seed makes the same picks.
  templateExample: (seed: number) => request<{ text: string }>('GET', `/api/template/example?seed=${seed}`).then((r) => r.text),
  // Drafts the first message of a person just opened when they have none,
  // and gives the draft under way, or nothing when none is needed.
  cancelDraft: (id: number) => request<void>('POST', `/api/people/${id}/draft/cancel`, {}),
  updates: () => request<UpdateState>('GET', '/api/updates'),
  checkForUpdates: () => request<UpdateState>('POST', '/api/updates/check', {}),
  followChannel: (channel: string) => request<UpdateState>('POST', '/api/updates/follow', { channel }),
  relaunch: () => request<void>('POST', '/api/updates/relaunch', {}),
  openCommit: () => request<void>('POST', '/api/updates/commit', {}),
  // The question Cmd+Q asked taken away, with Escape or a click, so the
  // next Cmd+Q asks again rather than quitting.
  stayOpen: () => request<void>('POST', '/api/quit/stay', {}),
}

// Cmd+Q heard by the Go side: "ask" for the first press, which only asks,
// with how long the question stays, as long as the second press may come,
// and "going" once the app is on its way out. See cmd/speakertrail-app/quit.go.
export interface Quitting {
  what: 'ask' | 'going'
  ms?: number
}

export function onQuit(fn: (q: Quitting) => void): () => void {
  return Events.On(AppEvent.quit, (ev) => fn(ev.data as Quitting))
}

