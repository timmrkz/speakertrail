# The window calls Go through Wails, as FrameFairy does

Replaces [The window's shapes come from Go](2026-12-08-the-windows-shapes-come-from-go.md),
and the standing exception of 14 November 2026 that had the window ask
over HTTP `/api` instead of through Wails.

## The problem

Tim, 8 December 2026: "move Speaker Trail to fully use the Wails
bindings, just like the FrameFairy app is doing it. The purpose here is
to just improve the design and not have like weird data type files
written out and put somewhere arbitrarily. Let's make the communication
between the front end and the back end as smooth as possible using the
natively supported options that we have. […] We actually had that at
some point, but we moved off it, which was not the right thing to do."

Measured on main at `f9c79f6`:

- The window makes 87 calls in `web/src/lib/api.ts`, each a `fetch` to
  a path under `/api/`, with a method, a path with ids and a query in
  it, and a JSON body. 45 are answered by `internal/api`, behind its own
  `http.ServeMux`, and 42 by ten handlers in `cmd/speakertrail-app`,
  each with a `switch` on method and path.
- What a call failed with is an HTTP status. The window reads two of
  them: 400 or 409 is a refusal it shows by the field, and `choose`
  in the body says a choice in Settings is needed.
- The app tells the window 15 events through Wails' `app.Event.Emit`,
  named once in `events.go`.
- `internal/shapes` writes `web/src/lib/shapes.ts`, 865 lines, from
  two lists of Go types, `api.Shapes` and `windowShapes`, and a test
  fails until the file is committed.
- FrameFairy's main, `85c6926`, binds one service, `FrameFairy`, and
  its `lib/api.ts` calls each method with `Call.ByName` by the name
  Wails gives it, `main.FrameFairy.<Method>`. Its types are written in
  `api.ts` and held to Go by `bindings_test.go`, `events_test.go` and
  `channel_test.go`. Its record of 13 November,
  `docs/decisions/2026-11-13-the-channel-between-go-and-the-window.md`,
  turned Wails' binding generator down.

## Five simulations

### 1. Who may know about whom: one bound service, as FrameFairy

One type, `SpeakerTrail` in `cmd/speakertrail-app`, is bound with
`application.NewService`. Its methods are what the window calls,
`main.SpeakerTrail.<Method>`. What `internal/api` answers today becomes
exported methods of `api.API` that take arguments and give an answer and
an error, and `SpeakerTrail` embeds it, so they are the service's own.
The rest are methods in the app's files beside what they use, as in
FrameFairy. The window calls through one helper, `call<T>(method,
...args)`. Crossing: 87 methods, each a Go signature, and 15 events.
Nothing knows HTTP any more but the pictures of a report, served as
FrameFairy serves them, at `/report-picture`. Cost: every handler
touched once, its tests called as methods.

### 2. What changes together: Wails' binding generator

`wails3 generate bindings` writes a TypeScript file for every bound
method and model. The window imports them, and the names and types
follow Go by construction. It puts the `wails3` command in the build and
in CI, and writes a folder of files a program made into the repository,
or makes them at build time, so a pull request does not show them.
That is the kind of file Tim asked to be rid of, and the reason
FrameFairy turned it down on 13 November. Cost: a tool, a build step,
a folder of made files.

### 3. Where state lives: several services

Each part binds its own service: `api.API`, the report, Dictate, the
models, the updates, the log. Wails names each by its package and type,
`github.com/timmrkz/speakertrail/internal/api.API.People`. The window
would know as many prefixes as there are parts, the bridge as many
receivers. Cost: as 1, with names that say where the code lives rather
than what the app is, and unlike FrameFairy.

### 4. What runs together: keep HTTP, call it Wails

Keep `/api` and only send it through Wails' asset server, as now.
Nothing changes. It is what Tim asked to undo.

### 5. What a test has to build: the channel tested alone

Whatever carries the calls, the names, the number of arguments and
every field of every type that crosses are held both ways by Go tests
that read `api.ts`, and the bridge calls the service by the name Wails
gives it, so a wrong name fails in a walk as it fails in the app.
FrameFairy has these as `bindings_test.go`, `channel_test.go` with
`tstypes_test.go`, and `events_test.go`. Cost: those files, ported.

## What converges

- One name per call, the Go method's, said once in `api.ts`. 1, 2 and 3
  have it, 4 does not.
- The types are written once in `api.ts` and held by a test, or made by
  a program. 1 and 5 hold, 2 makes, and the record this one replaces
  made. Tim asked for no made files, so a test holds them.
- One service, one prefix. 1 and 2 have it, 3 does not.
- Only 2 needs a tool in the build. Only 4 keeps HTTP.

## The decision

1 with 5: FrameFairy's design as it is.

```
web/src/lib/api.ts             the window: call<T>(Method, ...args), Events.On
   ^            ^
Wails' Call     the bridge's /call       a call by main.SpeakerTrail.<Method>
Wails' events   the bridge's /bridge/events
   ^            ^
cmd/speakertrail-app           SpeakerTrail, the bound service, its events
   ^
internal/api                   API: people, searches, runs, settings, as methods
   ^
internal/store, engine, draft, judge
```

What differs from FrameFairy, each because Speaker Trail has it so:

- `SpeakerTrail` embeds `*api.API`, whose methods live in
  `internal/api`, with their tests, rather than in the main package.
- An error the window shows by the field, or one that needs a choice in
  Settings, is `api.Failure`, which Wails hands the window as the
  error's `cause`: `refused` and `choose`. FrameFairy's window reads
  only the message.
- The bridge carries that `cause` too, so a walk sees it as the app's
  window does.

## What follows

- The window no longer knows a path, a method or a status. A call named
  wrong, with the wrong number of arguments, or a field on one side and
  not the other, fails `go test` on Linux in seconds.
- `api.ts` holds its types by hand again. The test is what keeps them
  true. That is FrameFairy's trade too.
- Wails' calls carry no limit on their size where the HTTP API took
  1 MB. What could be large, a pasted picture, is refused by its size in
  Go, as before.
- It would prove wrong if the test grew rules of its own for every new
  kind of type. Then simulation 2 is taken up again, in both apps.
