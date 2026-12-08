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

## The types, asked again

Tim, 8 December 2026, once the calls went through Wails: "About the
testing of types and not generating those types. What are the
trade-offs here? […] Maybe FrameFairy is doing something wrong here as
well, and I would like to just make this right."

Measured on this branch, and by running Wails' own generator, `wails3
generate bindings` of v3.1.0, over `cmd/speakertrail-app`:

- `api.ts` writes 89 types and the calls by hand, 1087 lines. Five Go
  test files hold it to Go, 1605 lines: `bindings_test.go` the names and
  number of arguments, `channel_test.go` every field of every answer,
  argument and event, both ways, with its kind and whether it may be
  missing or null, `tstypes_test.go` a reader of TypeScript for them,
  349 lines, `events_test.go` the events, and `windowlists_test.go` 42
  lists made empty by hand where their type is built, so the window
  never reads one as null.
- The reader of TypeScript took four rules of its own in the port:
  single quotes, aliases that end at a line, the Go kind `any`, and
  null for `any`. FrameFairy's record named this as the sign to take its
  simulation 2 up again.
- No test holds the values of a union, like `'new' | 'connected'`, to
  the Go constants. A value Go adds is a string the window does not
  know, and no test says so.
- The generator found 1 service, 85 methods, 77 types and 9 Go types
  with constants. It wrote 23 files in folders named by Go import path,
  5523 lines in class mode, 2722 with interfaces. It took 14 seconds the
  first time and 1.2 after.
- With interfaces every Go list is `T[] | null`, 88 fields. In class
  mode each answer goes through `$Create`, which turns a null list into
  `[]`, so the lists need no care by hand.
- The types keep Go's names, unexported ones too, `peopleJSON`,
  `personJSON`. A Go type with constants becomes a TypeScript `enum`,
  and a plain string like `'new'` cannot stand where one is expected.
- Events get types only once each is registered with
  `application.RegisterEvent[T]`. None is today, so it wrote none.
- The generator is in Wails' `internal/generator`, which no package of
  ours may import. It runs only as the `wails3` command. Pinned as a
  `tool` in `go.mod`, it takes the indirect modules from 11 to 135 and
  `go.sum` from 50 lines to 391, a task runner, an MCP SDK and a DMG
  builder among them.

### 1. Who may know about whom: written by hand, held by tests

As built, and as in FrameFairy. The window names its own types and
writes unions as strings. Go knows nothing of TypeScript but in tests.
A drift fails `make unit` in seconds. Cost to keep: the reader of
TypeScript, a rule for each new kind of type, and the list of lists made
empty by hand. The values of a union go unchecked.

### 2. What changes together: Wails' generator, its files committed

The Go type is the only source. `web/bindings/` holds 23 files the
generator wrote, and a test fails while they differ from what it writes
now. The window imports its calls and types from there, and `api.ts`
keeps only events and what the window adds. Lists are never null, the
values of a union are Go's, a wrong argument fails `svelte-check`. Every
Go type the window reads keeps its Go name, so the 51 of them that are
unexported, like `peopleJSON`, are renamed and exported. Cost: the files Tim
asked to be rid of, 124 more modules in the build, and every helper in
the window rewritten around the made names and enums.

### 3. Where state lives: the generator at build time, nothing committed

As 2, but `make` writes the bindings into a folder git ignores, before
`svelte-check`, vitest, the bridge's build and Vite. No made file in the
repository, and a pull request shows no change of a type, only the Go
change that made it. Every job and every cloud session runs the
generator first, and an editor knows no type until a build. Cost: as 2
in modules, plus a step that must run before anything reads the window.

### 4. What runs together: TypeScript as the judge

The types stay written by hand, but no reader of our own checks them. A
test runs the generator into a temporary folder and has `tsc` check
that each type in `api.ts` and the one made from Go fit each other. It
drops the 349 lines of the reader and checks the values of a union. But
`'new' | 'connected'` and a made `enum` never fit each other, so every
union needs a rule after all, and the test needs the generator, with its
124 modules, in CI. Cost: the same tool as 2 for less than 2 gives.

### 5. What a test has to build: our own generator

As #201 had it: 347 lines of our own that write `shapes.ts`, 865 lines,
from two lists of Go types, and a test that fails until it is
committed. No new module, names and unions as the window wants them.
Cost: a generator to keep beside the one Wails already ships, and the
made file Tim asked to be rid of. It is what this record replaces.

### What converges

- Go is the one source of truth in 2, 3 and 5, and the test makes it so
  in 1 and 4. All five catch a drift before the merge.
- A file written by a program sits in the repository in 2 and 5. Tim
  asked for none.
- Wails' generator is in 2, 3 and 4, and with it 124 modules, Go's
  names, and `enum` where the window writes a union.
- Only 1 needs no tool and no made file. Its weak part is a reader of
  TypeScript of our own, and the values of a union it does not check.

### What the types decide

1 stays: types written by hand and held by Go tests, as FrameFairy has
them. FrameFairy is not wrong. It made the same trade, for the same
reasons, and wrote down when to make it again. What Speaker Trail adds
to it is the sign, made measurable:

- Take up 3 in both apps when Wails makes its generator a package a
  test can import, or a command that brings no more than its own code,
  so the tool costs no modules.
- Take it up too when the reader of TypeScript needs one more rule
  beyond the four of the port, or a drift reaches Tim that the tests
  let through.
- A wrong value of a union was the one drift the tests let through.
  `channel_test.go` now reads the string constants of each Go type from
  its source and holds the union in `api.ts` to exactly them. It found
  one at once: `LanguageModel.fit` was read as any string. This is the
  check simulation 4 would have bought, without the generator.
