// What the app tells the window unasked, as Wails events, by the names
// cmd/speakertrail-app/events.go gives them. TestTheWindowHearsWhatTheAppSends
// holds this list to the app's, both ways, and every Events.On to it, so
// a listener never waits for a name the app does not send (#109).
export const AppEvent = {
  updates: 'updates',
  appLog: 'applog',
  chrome: 'chrome',
  chromeReport: 'chrome-report',
  speech: 'speech',
  language: 'language',
  draft: 'draft',
  judge: 'judge',
  dictation: 'dictation',
  loudness: 'loudness',
  reportWindow: 'report-window',
  reportDraft: 'report-draft',
  quit: 'quit',
  undo: 'undo',
  backups: 'backups',
} as const
