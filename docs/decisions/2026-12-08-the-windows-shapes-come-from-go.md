Replaced by [The window calls Go through Wails, as FrameFairy does](2026-12-08-the-window-calls-go-through-wails.md).

# The window's shapes come from Go

Built in #201, which closes #109.

## The problem

Issue #109, as the triage of 8 December 2026 left it: "The shapes of
what the app sends are written by hand on both sides.
`web/src/lib/api.ts` declares every shape, an event's fields above all,
with no test between it and Go." Section 4 of the architecture skill
says the API's shapes are written once, on the server, and the client's
types are made from them, and that a test holds every event's name and
fields to the client's, both ways.

Measured on main at `79bdf78`: `api.ts` holds 77 hand-written types for
about 80 endpoints and 15 events. The Go side sends them from about 40
named structs in `internal/api`, `internal/store`, `internal/draft`,
`internal/judge` and `cmd/speakertrail-app`, and from about 35 anonymous
structs and `map[string]any` written where they are sent.
`TestTheWindowHearsWhatTheAppSends` holds the events' names to the
window's, not what they carry. The window's listeners cast `ev.data` to
a type it wrote itself.

## Five simulations

### 1. Who may know about whom: Go writes the window's types

A small package, `internal/shapes`, turns Go types into TypeScript by
reflection, as `encoding/json` writes them: tag names, `omitempty` as
optional, a pointer as `| null`, an embedded struct flattened. Each
Go type the window sees is named once, in a list beside the code that
sends it, `api.Shapes` for `internal/api` and `windowShapes` in the app.
A struct inside a named shape that is not on a list is refused, and the
tests hold every answer they send to a name. The
events list in `events.go` carries each event's Go type, and the window's
`AppEvent` and what each carries are written from it. A Go test writes
`web/src/lib/shapes.ts` and fails while it differs from what is
committed. The window imports every type from there.

Names that cross: every anonymous response struct becomes named, about
35. The window knows Go only through `shapes.ts`. A new field is one Go
line and a commit of the file the test wrote. Cost: one package of about
250 lines with its tests, one pull request, and every endpoint touched
once. No dependency.

### 2. What changes together: keep the hand types, test them both ways

Keep `api.ts` and add a test like the events test: parse each TypeScript
interface with a regular expression, and compare its fields to the Go
type it names, by reflection. Names that cross: the same 77 types, now
written twice and checked. A new field is two lines, one each side. The
parse of TypeScript by pattern breaks on unions, optional fields and
nested objects, which `api.ts` has many of. Cost: about the same work as
1, for a weaker result, since a type still drifts in what the test
cannot read.

### 3. Where state lives: a schema in between

Go writes a JSON Schema of every response with `invopop/jsonschema`, and
`json-schema-to-typescript` makes the types from it in the web build.
Names that cross: the same as 1, plus a schema file. Two dependencies, a
Node step between Go and the window, and the types made at build time,
so a pull request never shows how a shape changed. Cost: more than 1,
and two new parts to keep.

### 4. What runs together: Wails' binding generator

Wails v3 makes TypeScript models for the types its bound services take
and return, and `application.RegisterEvent` types its events. A service
of empty methods returning each shape would have it make them all. Names
that cross: the same as 1. It needs the `wails3` command, which the
build does not use since requests moved to HTTP `/api` (14 November
2026), and it would make bindings the app does not call. Cost: a tool in
the build for a side effect of a feature turned away.

### 5. What a test has to build: tygo from the source

`tygo` reads Go packages and writes their exported types as TypeScript,
with their comments. Names that cross: every exported type of every
package it reads, wanted or not, and none of the unexported ones
`internal/api` sends, like `runJSON`, nor the types of
`cmd/speakertrail-app`, which is a main package. A dependency, and a
configuration per package. Cost: renaming many types to export them, and
the main package's types moved out.

## What converges

Four of five make the window's types from Go, and the fifth (2) is the
one that keeps two copies. Three of five need every anonymous response
named. Only 3 and 4 put a tool between Go and the window, and only 3
makes the types at build time. Only 5 carries Go's comments across, at
the price of a dependency that cannot see the main package.

## The decision

Simulation 1. Reflection over a named list, no dependency, the file
committed so a pull request shows every change to a shape, and a test
that writes it and fails until it is committed.

```
web/src/lib/api.ts        the requests, typed by what shapes.ts says
web/src/lib/shapes.ts     made, never edited: every shape and every event
        ^ written by TestTheWindowsShapesAreMadeFromGo
cmd/speakertrail-app      windowShapes and the events, with their Go types
internal/api              api.Shapes: what the API sends, by name
internal/shapes           Go types to TypeScript, as encoding/json writes them
```

A field's meaning stays in its Go comment. A string that takes only a few
values is a named Go type with constants, and `shapes.Union` gives them
to the window as a union. A `ts` tag on a field names a shape where the
Go type cannot, like the filters People counts by.

Built: the review of #201 asked for a sixth candidate, a table of routes
in which each handler says what it answers, which would also make
`api.ts`'s requests. It is left for a later change: it touches every
route twice, and the answers are held to names by the tests already.

## What follows

It costs one pass over every endpoint and the window's uses of their
types, and a reviewer reads a made file in each pull request that
changes a shape. It buys one writing of each shape, and a drift between
Go and the window that fails `go test` rather than a screen. It would
prove wrong if the made types grew so loose, `unknown` and `string` where
the window needs more, that the window cast them again. Then the fields
want named Go types, not a second copy.
