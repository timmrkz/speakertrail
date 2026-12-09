# The window calls Go through Wails, with the bindings Wails makes

Decided in two steps. On 8 December the transport, Wails' calls and
events as FrameFairy has them, below. On 9 December the types: Tim
chose Wails' generator over FrameFairy's types written by hand, see
[What the types decide](#what-the-types-decide). The first part is kept
as it was argued. Where it says the types stay written by hand, the
next day overruled it.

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
That was read as the kind of file Tim asked to be rid of, a reading he
corrected the next day, and it is why FrameFairy turned it down on 13
November. Cost: a tool, a build step,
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
  made. Tim's words were read as no made files, so a test holds them,
  until he chose 2 for the types the next day.
- One service, one prefix. 1 and 2 have it, 3 does not.
- Only 2 needs a tool in the build. Only 4 keeps HTTP.

## The decision

1 with 5: FrameFairy's design as it is, for the transport. For the
types, 2, Tim's choice of 9 December.

```
web/src/lib/api.ts             the window: api.<Method>(...args), on<Event>
web/bindings                   the calls, types and events Wails writes from Go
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

- The calls, the types and the events are made by Wails' generator into
  `web/bindings`, where FrameFairy writes them by hand in `api.ts`, by
  Tim's choice of 9 December.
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
  not the other, fails a check in seconds, before the merge.
- `api.ts` held its types by hand again, held by tests, FrameFairy's
  trade, until Tim chose the generator, see What the types decide below.
- Wails' calls carry no limit on their size where the HTTP API took
  1 MB. What could be large, a pasted picture, is refused by its size in
  Go, as before.
- Types written by hand would prove wrong if the test grew rules of its
  own for every new kind of type. That sign was met, and Tim chose 2.

## The types, asked again

Tim, 8 December 2026, when he asked for this: "not have like weird data
type files written out and put somewhere arbitrarily […] using the
natively supported options that we have." Later the same evening:
"About the testing of types and not generating those types. What are
the trade-offs here? […] Maybe FrameFairy is doing something wrong here
as well, and I would like to just make this right."

Measured on this branch, and by running Wails' own generator, `wails3
generate bindings` of v3.1.0, over `cmd/speakertrail-app`:

- `api.ts` writes 89 types and the calls by hand, about 1090 lines.
  Five Go test files hold it to Go, about 1700 lines: `bindings_test.go`
  the names and number of arguments both ways, `channel_test.go` every
  field of every answer, argument and event, both ways, with its kind
  and whether it may be missing or null, `tstypes_test.go` a reader of
  TypeScript for them, `events_test.go` the events, and
  `windowlists_test.go` 42 lists made empty by hand where their type is
  built, so the window never reads one as null.
- The architecture skill, section 4, says the client's types "are made
  from them, never written by hand beside them". FrameFairy, whose skill
  it is, writes them by hand. So on this point FrameFairy does not do
  what its own skill says.
- FrameFairy's record of 13 November says to take its generator up
  again "if the test grows rules of its own for every new kind of type".
  In this pull request the reader of TypeScript took four rules in the
  port, single quotes, aliases that end at a line, the Go kind `any` and
  null for `any`, and then a fifth, the values of a string, with a
  reader of Go constants beside it. By its own words that sign is met.
- The generator found 1 service, 85 methods, 77 types and 9 Go types
  with constants. It wrote 23 files in folders named by Go import path,
  5523 lines in class mode, 2722 with interfaces. It took 14 seconds the
  first time and 1.2 after.
- With interfaces every Go list is `T[] | null`, 88 fields. In class
  mode each answer goes through `$Create`, which turns a null list into
  `[]`, so the lists need no care by hand.
- The types keep Go's names, unexported ones too, 51 of them, like
  `peopleJSON`. A Go type with constants becomes a TypeScript `enum`,
  and a plain string like `'new'` cannot stand where one is expected.
- Events get types only once each is registered with
  `application.RegisterEvent[T]`. None is today, so it wrote none.
- The generator is in Wails' `internal/generator`, which no package of
  ours may import. It runs only as the `wails3` command. Run as `go run
  github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` it leaves our `go.mod`
  as it is, but fetches and runs about 135 modules on every machine that
  builds, a task runner, an MCP SDK and a DMG builder among them. Pinned
  as a `tool` in `go.mod`, the same modules take `go.sum` from 50 lines
  to 391.

### 1. Who may know about whom: written by hand, held by tests

As built, and as in FrameFairy. The window names its own types and
writes unions as strings. Go knows nothing of TypeScript but in tests.
A drift fails `make unit` in seconds, a union's values included. Cost
to keep: a reader of TypeScript of our own, a rule for each new kind of
type, and the list of lists made empty by hand. It departs from section
4 of the architecture skill, as FrameFairy does.

### 2. What changes together: Wails' generator, its files committed

The Go type is the only source. `web/bindings/` holds 23 files the
generator wrote, and a test fails while they differ from what it writes
now. The window imports its calls and types from there, and `api.ts`
keeps only events and what the window adds. Lists are never null, the
values of a union are Go's, a wrong argument fails `svelte-check`. The
51 unexported Go types are renamed and exported. Cost: 23 made files in
the repository, the 135 modules on every machine that builds, and every
helper in the window rewritten around the made names and enums.

### 3. Where state lives: Wails' generator at build time

As 2, but `make` writes the bindings into a folder git ignores, before
`svelte-check`, vitest, the bridge's build and Vite. No made file in the
repository, and a pull request shows no change of a type, only the Go
change that made it. Every job and every cloud session runs the
generator first, and an editor knows no type until a build. Cost: as 2
in modules and renames, plus a step that must run before anything reads
the window.

### 4. What runs together: TypeScript as the judge

The types stay written by hand, but no reader of our own checks them. A
test runs the generator into a temporary folder and has `tsc` check
that each type in `api.ts` and the one made from Go fit each other. It
drops the reader of TypeScript. But `'new' | 'connected'` and a made
`enum` never fit each other, so every union needs a rule after all, and
the test needs the generator, with its 135 modules, in CI. Cost: the
same tool as 2 for less than 2 gives.

### 5. What a test has to build: our own generator

As #201 had it: 347 lines of our own that write the types from two lists
of Go types. No new module, names and unions as the window wants them.
Committed, as #201 did, it is a made file of 865 lines. Run by `make`
into a folder git ignores, as 3 runs Wails', there is no made file in
the repository and no module, but a generator of our own beside the one
Wails ships, a step before anything reads the window, and no app of
Tim's that has it.

### What converges

- Go is the one source of truth in 2, 3 and 5, as the architecture skill
  asks, and the tests make it so in 1 and 4. All five catch a drift
  before the merge.
- A made file sits in the repository in 2, and in 5 as #201 had it. 3
  and 5 at build time keep it out.
- Wails' generator is in 2, 3 and 4, and with it 135 modules on every
  machine that builds, 51 renames, and `enum` where the window writes a
  union.
- Only 1 needs no tool and no step before the window builds. Its cost is
  a reader of TypeScript of our own that grows a rule with each new kind
  of type, and it is not what the architecture skill says.

### What the types decide

Asked of Tim with 1 recommended, as FrameFairy has it. Tim, 9 December
2026, chose 2: Wails' generator, its files committed. So the types are
made from Go, as section 4 of the architecture skill says, and
Speaker Trail no longer copies FrameFairy on this point.

How it is built, measured once it was:

- `go tool wails3 generate bindings -ts -names -d web/bindings
  ./cmd/speakertrail-app`, with `wails3` pinned as a `tool` in `go.mod`.
  It writes 22 files, 5855 lines: 84 methods, 78 types, 14 enums and the
  15 events. `go.sum` went from 50 lines to 391. The tool's modules are
  not built into the app, which imports none of them, but two the app
  uses moved up with them, `golang.org/x/crypto` and `golang.org/x/net`.
- It takes 1.5 seconds with Go's build cache, and about 70 seconds with
  an empty one, where Go builds `wails3` first.
- The Go types the window reads are exported under the names the window
  gave them, like `Person` for `personJSON`. Where a Go name says less
  without its package, like `draft.Job`, `api.ts` re-exports it under the
  window's name, `DraftJob`. A field Go leaves out when empty is
  `omitempty`, so the window may leave it out too.
- Every event is registered with `application.RegisterEvent[T]` in
  `events.go`, so its type is written too, Wails refuses data of
  another type, and `api.ts` must hear every one or its types fail.
- The window calls the generated functions through `api` in `api.ts`,
  which times each for the app's log, makes a failure `ApiError` and
  copies each answer and event into plain objects with
  `structuredClone`. Svelte follows plain objects and lists, never an
  instance of a class, and the generator answers with classes.
- The window writes an enum member wherever it hands Go a value, like
  `PeopleFilter.FilterNew`. Comparing with `'new'` still works. Each
  enum also has `$zero`, the empty string, which Go never sends, so a
  table by value names it too.
- The bridge's runtime hands the bindings the real runtime's `Create`
  and `CancellablePromise`, and makes each event's data as the real
  runtime does.
- Gone: `bindings_test.go` as it was, `channel_test.go`,
  `tstypes_test.go` and `windowlists_test.go`, 1426 lines less. In
  their place `TestTheBindingsAreWhatWailsMakes`, which runs the
  generator and fails while `web/bindings` differs, writing it anew
  outside CI, `TestEveryEventIsRegisteredAsItIsDeclared`, and
  `calls.test.ts`, which fails on a method Go binds and the window never
  calls. That found two bound since before this change, `CheckSearch`,
  now gone, and `PasteProfile`, now `pasteProfile`, for the tests alone.
- `ci.yml`'s filter `goread` takes `web/bindings/**` in place of
  `web/src/lib/api.ts`, since no Go test reads `api.ts` now.

It would prove wrong if Wails' generator changed its output with each
release in ways the window has to follow by hand, or if the 70 seconds
of a cold build cache became the time of every CI run. FrameFairy keeps
1 until Tim asks for the same change there.
