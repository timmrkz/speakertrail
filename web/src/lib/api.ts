// Typed client for the Speaker Trail HTTP API. See docs/api.md.
// All times are RFC 3339 strings in UTC. Every shape the app sends, and
// every event with what it carries, is made from Go in shapes.ts, never
// written here (#109).
import { Call, Events } from '@wailsio/runtime'
import { AppEvent, type AppEventData, type Added, type Chrome, type Dictation, type DraftJob, type ExclusionAdded, type Exclusions, type FirstMessageTemplate, type JudgeJob, type JudgedTakenBack, type Judging, type Keys, type LanguageState, type LinkedinWhere, type Listening, type LogStatus, type Loudness, type ModelJob, type PastedProfile, type PeopleFilter, type PeopleList, type PersonDetail, type Quitting, type ReportDraft, type ReportMade, type ReportWindow, type Review, type Rounds, type RunDetail, type RunNow, type RunStarted, type RunStopped, type SaidLine, type Searches, type Setting, type Settings, type Source, type SpeechState, type TakenBack, type TemplateAdded, type TemplateExample, type UndoAsked, type Undone, type UpdateState } from './shapes'

export type * from './shapes'
export { AppEvent } from './shapes'

// What People asks for, see docs/api.md.
export interface PeopleQuery {
  q?: string
  filter?: PeopleFilter
  // With words, the first filter that has someone when filter has
  // nobody. The answer's filter says which, see docs/api.md.
  first?: boolean
}

// What a search takes: paused pauses it, or resumes it, and notes keeps a
// note.
export interface SourcePatch {
  paused?: boolean
  notes?: string
}

// Listens to an event of the app, with what Go says it carries, see
// AppEventData, and returns what stops listening. Every listener in the
// window goes through here, see events.test.ts.
export function on<K extends keyof AppEventData>(name: K, fn: (data: AppEventData[K]) => void): () => void {
  return Events.On(name, (ev) => fn(ev.data as AppEventData[K]))
}

export const onJudge = (fn: (j: JudgeJob) => void) => on(AppEvent.judge, fn)
// The app sends where runs stand each time the going run moves on.
export const onRun = (fn: (now: RunNow) => void) => on(AppEvent.run, fn)
export const onDraft = (fn: (j: DraftJob) => void) => on(AppEvent.draft, fn)
export const onLoudness = (fn: (n: Loudness) => void) => on(AppEvent.loudness, fn)
export const onDictation = (fn: (d: Dictation) => void) => on(AppEvent.dictation, fn)
// The report window opened or closed, for Bugs in the sidebar.
export const onReportWindow = (fn: (open: boolean) => void) => on(AppEvent.reportWindow, fn)
// What became of files dropped on the report window.
export const onReportDraft = (fn: (d: ReportDraft) => void) => on(AppEvent.reportDraft, fn)
export const onQuit = (fn: (q: Quitting) => void) => on(AppEvent.quit, fn)

// Undo or Redo in the Edit menu, see menu.go. The menu takes Cmd+Z
// before the page sees it. The event goes to every window, and only the
// one Tim is in takes it: Cmd+Z typing in Report a Problem must not take
// back a change in the app's window behind it. Ported from FrameFairy.
export function onUndo(fn: (how: UndoAsked) => void): () => void {
  return on(AppEvent.undo, (how) => {
    if (document.hasFocus()) fn(how)
  })
}

// Transport

// What a call that failed says: why, in words the window shows, whether
// it was refused, asking for what cannot be, which the window says beside
// what was typed, and whether a choice in Settings is what the app needs
// first, like where LinkedIn opens. Go's api.Failure, which Wails hands
// over as the error's cause.
export class ApiError extends Error {
  // A request still sent over HTTP says its status, until every call
  // goes through Wails.
  status: number
  refused: boolean
  choose: boolean
  constructor(message: string, refused = false, choose = false, status = 0) {
    super(message)
    this.refused = refused
    this.choose = choose
    this.status = status
  }
}

// The method of the app's service by the name Wails gives it, see
// SpeakerTrail in cmd/speakertrail-app/routes.go.
const BOUND = 'main.SpeakerTrail.'

// Every call into the Go side. One that fails, or takes longer than a
// person waits without noticing, goes to the app's log, and so do the
// calls of a second with more of them than the app makes on its own,
// which is what a loop gone wrong looks like. Ported from FrameFairy's
// lib/api.ts, see lib/said.ts.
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

function qs(params: object): string {
  const s = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') s.set(k, String(v))
  }
  const out = s.toString()
  return out ? `?${out}` : ''
}

export function pictureUrl(id: string): string {
  return `/api/report/picture?id=${encodeURIComponent(id)}`
}

// Every request to the Go side. One that fails, or takes longer than a
// person waits without noticing, goes to the app's log, and so do the
// requests of a second with more of them than the app makes on its own,
// which is what a loop gone wrong looks like. A request is named by its
// method and path, never its query, which can hold what was typed in a
// search. Ported from FrameFairy's lib/api.ts, see lib/said.ts.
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
    throw new ApiError('Could not reach the app. Try again.')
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
    throw new ApiError(message, res.status === 400 || res.status === 409, choose, res.status)
  }
  if (res.status === 204) return undefined as T
  const text = await res.text()
  return (text ? JSON.parse(text) : undefined) as T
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
  people: (q: PeopleQuery) => request<PeopleList>('GET', `/api/people${qs(q)}`),
  addPeople: (text: string) => request<Added>('POST', '/api/people', { text }),
  person: (id: number) => request<PersonDetail>('GET', `/api/people/${id}`),
  // Keeps a LinkedIn page Tim copied in Chrome as a person's profile.
  pasteProfile: (id: number, text: string) => request<PastedProfile>('PUT', `/api/people/${id}/profile`, { text }),
  pastePage: (body: { text: string; links: string[]; open: number }) => request<PastedProfile>('POST', '/api/people/profile', body),
  // Undo and Redo in the Edit menu, for every change Tim makes.
  undo: () => call<Undone>('Undo'),
  redo: () => call<Undone>('Redo'),
  patchPerson: (id: number, patch: { notes?: string; connected?: boolean; draft?: string; snooze_months?: number }) => request<PersonDetail>('PATCH', `/api/people/${id}`, patch),
  patchProfile: (id: number, review: Review) => request<void>('PATCH', `/api/profiles/${id}`, { review }),
  sources: (q: { status?: string; q?: string; kind?: string } = {}) => request<Searches>('GET', `/api/sources${qs(q)}`).then((r) => r.sources),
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
  addExclusion: (phrase: string) => request<ExclusionAdded>('POST', '/api/exclusions', { phrase }),
  deleteExclusion: (id: number) => request<Exclusions>('DELETE', `/api/exclusions/${id}`, {}),
  startRun: () => request<RunStarted>('POST', '/api/runs', {}),
  currentRun: () => request<RunNow>('GET', '/api/runs/current'),
  stopRun: (id: number) => request<RunStopped>('POST', `/api/runs/${id}/stop`, {}),
  run: (id: number) => request<RunDetail>('GET', `/api/runs/${id}`),
  settings: () => request<Settings>('GET', '/api/settings').then((r) => r.settings),
  // Whether the Exa key is saved, and this month's searches. Never the key.
  keys: () => request<Keys>('GET', '/api/keys').then((r) => r.keys),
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
  reportProblem: (what: string) => request<ReportMade>('POST', '/api/report/send', { what }).then((r) => r.path),
  // Whether the report takes People along.
  takePeople: (people: boolean) => request<ReportDraft>('PUT', '/api/report/people', { people }),
  // Opens the report window, or brings it forward, and says how it was
  // asked for: "bugs" from the sidebar.
  openReport: (how: string) => request<void>('POST', '/api/report/open', { how }),
  // The Mac's clipboard, which the app writes, since the web view refuses
  // the window's own. See docs/api.md, Copy.
  copy: (text: string) => call<void>('Copy', text),
  // Opens it with a toast's words, as a report of its own.
  reportAbout: (text: string) => request<void>('POST', '/api/report/about', { text }),
  reportWindowOpen: () => request<ReportWindow>('GET', '/api/report/window').then((r) => r.open),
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
  listen: () => request<Listening>('POST', '/api/listen', {}).then((r) => r.recording),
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
  takeBackJudged: () => request<JudgedTakenBack>('POST', '/api/judge/take-back', {}),
  template: () => request<FirstMessageTemplate>('GET', '/api/template'),
  // Adds a part named as typed, with one empty variation, and says the
  // name it was given.
  addTemplatePart: (name: string) => request<TemplateAdded>('POST', '/api/template/parts', { name }),
  // Gives a part its variations, or adds it at a place.
  putTemplatePart: (name: string, variations: string[], at?: number) =>
    request<FirstMessageTemplate>('PUT', `/api/template/parts/${encodeURIComponent(name)}`, { variations, at }),
  deleteTemplatePart: (name: string) => request<FirstMessageTemplate>('DELETE', `/api/template/parts/${encodeURIComponent(name)}`, {}),
  // Puts Tim's first template back.
  resetTemplate: () => request<FirstMessageTemplate>('DELETE', '/api/template', {}),
  // The same seed makes the same picks.
  templateExample: (seed: number) => request<TemplateExample>('GET', `/api/template/example?seed=${seed}`).then((r) => r.text),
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


