# Changing the interface of this app

The interface is TypeScript and Svelte 5 in `web/`, run in the app's
window by Wails: WebKit on a Mac and WebKitGTK on Linux. A cloud session
has no screen, and the window cannot open there. Tim is the only one who
looks at the app, on his Mac. Without care a session guesses, reports a
fix, and Tim finds the same bug still there, a round of his testing
lost. This page is where the
[interface skill](../.claude/skills/interface/SKILL.md), written for any
project, meets this repository: the harness, work in hand, the look, and
what went wrong here. What goes on screen at all is the
[interface-design skill](../.claude/skills/interface-design/SKILL.md)
and Interface rules in `CLAUDE.md`.

## The interface skill in this project

| The skill says | Here it is |
| --- | --- |
| a harness that renders the real interface | the bridge, for the walks and for a look by hand, see [The harness](#the-harness) |
| the real back end, where it can be reached | the bridge, the app's own calls answered in Chromium, `make bridge-walks`, see [The bridge](#the-bridge) |
| the stub and its modes | none: the bridge answers the app's own calls, and only what the app takes from the world around it is a stand-in, which a walk can hold or make fail, see [The bridge](#the-bridge) |
| test data that says what it is | invented people in `cmd/speakertrail-app/bridge_people_test.go`, never a real name |
| the end-to-end tests | the walks in `web/walks/bridge/`, `make bridge-walks`, against the real Go side, in Chromium |
| the shipped engine | WebKit on a Mac. A session has WebKitGTK's MiniBrowser under `xvfb-run` |
| one component for work in hand | `Busy.svelte`, its beam and fill, and the pulsing dot in `app.css`, see [Work in hand](#work-in-hand) |
| one list to pick from | `Pick.svelte` |
| the type check and the unit tests | `make interface` |
| the rules of the layout | Interface rules in `CLAUDE.md`, and [The look](#the-look) |
| what goes in the reply | [What to report](#what-to-report) |

## The harness

The interface runs in Chromium against the real Go side, through the
bridge, see [The bridge](#the-bridge): it answers the app's own calls
over an app's folder of its own, with invented people. A probe opens it
the way a walk does, through `web/walks/lib/bridge.mjs`, with Playwright,
which is installed globally, and Chromium from `/opt/pw-browsers/chromium`.
Never run `playwright install`. To see how WebKit draws something, run
WebKitGTK's MiniBrowser under `xvfb-run`. Never real names, not even in a
scratch file.

There was a mock in `web/mock/` once, the API written again in
TypeScript. It drifted from the app, a walk passed against it while the
app broke, and it is gone since #152.

What has to keep working is a walk in `web/walks/bridge/`, run by `make
bridge-walks` and by CI: it starts a bridge itself, drives Chromium,
plays what macOS and WebKit hand the app, and checks what the interface
did, never waiting on the clock. The sidebar's walks are ported from
FrameFairy's `frontend/preview/walks`. A walk is proven by making it fail
on the code before the fix.

The app answers at once where it can, and the stand-ins around it too. A
walk that has to see work on its way holds what the work waits on: Exa
with `bridge.holdExa()`, the language model with `bridge.language('hold')`
and a `pass` for each load or answer it lets go. One that waits for an
answer starts listening before the step that asks. Where the interface
sends no event for a step, `web/walks/lib/settled.mjs` has the page's
own: a frame drawn, the calls the page made, and the answers it has
read and acted on. A walk never sleeps, never waits for the network to be
quiet and gives no wait a deadline of its own, and
`web/eslint.config.mjs`, in `make interface`, refuses each. Time left is
measured from earlier work, which the app's file starts with, an earlier
run and earlier drafts, so a walk sees it without waiting for any.

`make bridge-walks` builds the interface for the bridge first, into
`web/node_modules/.bridge`, see `web/bridge/vite.config.ts`, and the test
program once, under the race detector. A page loads 8 files from the
build, where Vite's development server handed it about 165 modules one
by one, #138. FrameFairy's walks load a build too, with one difference:
FrameFairy builds for production, and here it is built for development,
so Svelte's checks still throw where a walk sees them. A walk run alone
with `node` builds both itself.

The files run side by side, each with a bridge of its own, as many at
once as the machine has cores but one. More at once was slower, since
the walks keep every core busy. The walks of one file share a bridge and
leave it as the next one expects. A file the page cannot load ends the
walk file at once, saying which, see `walks/bridge/harness.mjs`. Run one
file with `make bridge-walks WALKS=walks/bridge/look.mjs`, and of its
walks only those whose name holds some words with `ONLY="Snoozed for"`
before it. A walk may build on what those before it in its file left, so
one that fails alone is run again with its whole file.

A walk file hands each of its walks to `walk` in `web/walks/lib/walk.mjs`,
or to `browserWalk` when the walk opens its own pages, and ends with
`end()`. That one place opens the browser, says how each walk went, fails
one whose page threw or asked another host, and keeps what a failed one leaves, so ESLint
refuses a walk file that takes Playwright itself.

Look at every change at 390 by 844, the narrowest window, and at 1280 by 900, in
light and in dark. Probes and screenshots go in the scratchpad, not in the
repository.

### Finding why a walk failed

A walk that failed says what it waited for and at which of its lines,
and keeps three files, named after its file and itself. Read them before
running anything, as section 7 of the [testing
skill](../.claude/skills/testing/SKILL.md) says: a walk that fails now
and then met an order of events it did not expect, and they show the
order.

- **`.requests.txt`**, first: every request the page made, a line each
  with the milliseconds since the walk began, `667  25  ask POST
  /bridge/call/PatchPerson [1000,{"connected":true}]`, then `676  25
  answer 200`, or `failed` with why. The window logs every click through
  the same calls, as `Acted`, and what it says as `Said`, so clicks and
  calls read in the order they happened. #236 reads straight from it: a
  second press on Connected, then `CancelDraft` where the walk wanted
  `PatchPerson`. The events the Go side sends come on one request that
  stays open, so they are not in it.
- **`.png`**: the page as the walk left it.
- **`.zip`**: Playwright's trace, every call of the walk with when it
  began and ended, and what the page logged and threw. A person opens it
  at [trace.playwright.dev](https://trace.playwright.dev), which reads
  it in the browser and sends it nowhere. A session unpacks it and reads
  `trace.trace`, one JSON object a line. It has no film and no snapshots
  of the page, which made FrameFairy's walks 15 % and 41 % longer, so
  `trace.network` is empty.

They lie in `.build/walk-traces`, or the folder `WALKTRACES` names, and
the walk says where. A walk that passed keeps nothing. One that hangs
until `WALK_LIMIT` keeps them too, since the test runner stops its file
with SIGTERM and waits for it. What the file says then is lost, so the
log names only the file, and the files it kept the walk. In CI a
`bridge` job whose walks failed keeps the folder with the run, as
`walk-traces-1` or `walk-traces-2`, one for each half, for 14 days. It
is at the foot of the run's page. The zip lies on a host of GitHub's
under `blob.core.windows.net`, which a cloud session reaches only when
its environment's network allows it. So the job's log ends with the last
40 lines of each walk's requests, under the walk's name, which a session
reads with `gh api repos/timmrkz/speakertrail/actions/jobs/JOB/logs`.
For more it says so to Tim, who can download the zip.

Ported from FrameFairy, with these differences: each walk is a trace of
its own, since the walks here have no named steps, a picture is kept
beside it, CI's log has the last requests, a walk that hangs is stopped
with SIGTERM, as Node's test runner does, not with an interrupt, it is
always on, and there is no list of walks to film. Add FrameFairy's
`filmed.mjs` once a failure needs a film to be explained.

## The bridge

Every walk runs against the real Go side, through the bridge, ported
from FrameFairy for Report a Problem (#11), and since #152 for every
walk.

- **The Go side** is `TestBridge` in `cmd/speakertrail-app/bridge_test.go`.
  It binds the service the app binds, `SpeakerTrail`, made by `wire` in
  `routes.go` for both, and answers each call the page makes as a POST
  to `/bridge/call/<Method>`, by the method's name, with its arguments
  as Wails hands them over, over an app's folder, home and log of its own in a temporary
  folder. The app's file starts with invented searches and people,
  written before the app reads it, see `bridge_people_test.go`, so the
  rubric scores them as it scores Tim's. Only what `wire` takes from
  the window around it is a stand-in: the open box hands over a
  screenshot it made, the report window is the page the walk opens at
  `/report`, Finder only counts what it was asked to show, the folder
  picked for backups is `Picked` in the home folder, opening the app
  again after Restore is only counted, the title bar
  is where macOS put it on Tim's Mac, Chrome only counts the
  links it is asked to open, and the microphone and the speech model hear
  whatever is said as one invented sentence. The speech model is not
  downloaded at first, as on a new Mac. The clipboard takes what it is
  given, unless a walk makes it fail. Cmd+Q is timed by a clock that
  stands still, so a second press quits however slow the walk.
- **Updates** are the app's own, as main sets them up, over a channel
  list and builds on a server of the test's, `bridge_updates_test.go`.
  The app is the build of pull request #9, the newest, so Updates is at
  rest until a walk picks another channel or changes the list. A build on
  this Mac is made by a stand-in for git and make: a walk can put a pull
  request with no build in the list, `waiting`, or a newer commit in git
  whose build waits until it is let go, `pushed`.
- **No network.** The bridge reaches this machine and nothing beyond
  it. A request further away waits until it is cancelled, so it shows
  as on its way. A model's download is the one exception: it trickles
  zeros at about 2.6 MB a second, so a walk sees it fill and its time left,
  and it never ends, since zeros are not the model.
- **The language model** is llama-server invented, `bridge_language_test.go`,
  which the app starts in place of the real one and asks over HTTP, the
  way it asks the real one. Gemma 4 26B A4B is in the models folder as a
  download leaves it, checked, so drafts and Settings take it for the real
  one. It writes an invented portrait and reason, streamed a few words a
  piece. A walk holds it, lets one load or answer go at a time, makes
  the next load fail, makes its answers leave out the portrait, or lets
  go of the model in memory.
- **Exa** is an invented one, `bridge_exa_test.go`, which the app's own
  Exa client asks over HTTP. The real Exa is never asked, whatever key
  the machine has. A search finds two people in its city, a link is
  read as the person its handle names, the invented people's links as
  those people, and a handle with `neu` or `unbekannt` in it is not in
  the index. It answers only while the app has an Exa key, as the real
  one does.
- **The calls and events.** `web/bridge/runtime.ts` sends each
  `Call.ByName` to `/bridge/call/<Method>`, and the events the app sends
  its windows, Wails's `Events`, reach the page as server-sent events on
  `/bridge/events`. It takes the place of `@wailsio/runtime` in a build of the interface for
  the bridge, `web/bridge/vite.config.ts`, into `web/node_modules/.bridge`.
  What the generated bindings in `web/bindings` take from the runtime
  besides, `Create` and `CancellablePromise`, are the real runtime's, so
  an answer and an event's data are made into the generator's types as
  in the app, an event by `Create.Events`, which the bindings fill.
  FrameFairy's bridge has no need of them, since it writes its types by
  hand.
  It is built with `NODE_ENV=development` and not minified, so
  Svelte's checks for development stay in.
  The page's `window.__listening` settles once it hears the Go side.
  "The app window hears Report a Problem open and close" is the walk
  that needs the events: it fails when the bridge sends none.
- **A walk asks the bridge** under `/bridge/`: `POST /bridge/reset`
  closes the report window and lets go of the draft, so the next walk
  starts from an empty report, `POST /bridge/show-fails`, `{"why": "…"}`,
  makes Finder fail once, so what the app answers then is its own,
  `GET /bridge/made` gives the reports on the Desktop and what was shown
  in Finder and the links opened in Chrome, and each time Restore asked
  to open the app again, `POST /bridge/exa/hold`
  holds every request to Exa until `POST /bridge/exa/release`, so a walk
  sees a read on its way without waiting on the clock, `POST
  /bridge/speech` puts the speech model in place for Dictate, `POST
  /bridge/menu/undo` and `redo` are Undo and Redo in the Edit menu,
  `POST /bridge/quit` is Cmd+Q, and `POST /bridge/updates/failed`,
  `unbuilt`, `signing`, `waiting`, `pushed`, `merged`, `closed` and `as-first` make the channel list
  answer with an error, say the newest commit of #9 did not build or
  is built and waits to be signed, hold a pull request with no build, have
  git name a newer commit of #9, have
  the app follow PR #46 once merged or closed, or put it back, and have
  the app read it at once. `POST /bridge/exa/lacks`, `{"handle": "…"}`,
  takes a profile out of Exa's index, `POST /bridge/language/hold`,
  `pass`, `release`, `fails` with `{"why": "…"}`, `misfit`, `fit` and
  `unload` steer the language model, `POST /bridge/framefairy`,
  `{"name": "…"}`, puts a copy of a language model in FrameFairy's
  folder, as large as the real one and not it, `POST
  /bridge/clipboard-fails` makes the clipboard take nothing once, and
  `GET /bridge/log` gives every line of the app's log. `web/walks/lib/bridge.mjs` has a helper
  for each. Those that make the app send the page an event return once
  the page took it, which `window.__heard` counts, so a walk goes on as
  it did when it handed the page the event itself. A walk calls the app
  as the page does, with `call` and `ask` in `bridge.mjs`, or with
  `window.__call(method, ...args)` in the page.
- **Each walk file starts a bridge of its own**, through
  `web/walks/lib/bridge.mjs`, on a free port. `make bridge-walks` builds
  the interface and the test program, under the race detector, once
  first. Run one file alone with `cd web && node walks/bridge/report.mjs`,
  which builds both itself.

A walk on the bridge waits on no clock, and is proven by making it fail
on the code before the fix, here the Go code too. With the pictures no
longer removed by `ClearReport` in `bugs.go`, "A picture put back stays,
and Undo after Clear brings it back" fails with "Clear left a picture",
which the same walk on the mock never saw. With the language model's
states unnumbered, the answer to a pick in Settings overtook "Loading
into memory" and the row never said it, which the mock never did either
(#152).

## Work in hand

Tim wants to see at every moment what the engine does. Adopted from
FrameFairy's rules, without its styling:

- **Say what happens now.** "Reading the profile from Exa", "Checking
  Yogalehrerin Köln". Not "Working". On the row of what is worked on,
  or in the `title` of the control that started it, never in a line of
  its own that pushes the page down (Tim, 22 November 2026, #43).
- **Show how far, where the work is.** The fill of `Busy.svelte`, with a
  band travelling over what is done: in the control that started the
  work, like Stop for a whole run, and across the row of each thing the
  work is on, like a person whose profile is read, several rows at once,
  the way FrameFairy fills a clip's card. A row holding it sets
  `position: relative`, `isolation: isolate` and `--beam-edge`, and its
  words read over the fill, `walks/bridge/look.mjs`. Work that cannot say how
  far it is shows the beam alone, never a fill stuck at a number it does
  not have. The fill never jumps back: count what the work will add, like
  links that join a run, before they are queued. A count says the same
  in figures, like New's 3 of 12 while a run goes, or Connected's while
  a run reads the profiles of people added from links.
- **Show time so far and about how long is left.** Time left is measured
  from how long the same kind of work took before, like the app's
  `seconds_left`, never guessed. It moves in steps of five seconds and in
  whole minutes from a minute on, and it counts down between answers.
  Until there is anything to measure against, it says so.
- **Work out of sight pulses.** `.dot.busy` on the place that leads to it,
  like People on the sidebar's rail.
- **One watch, one state.** The going run comes from `runWatch` in
  `lib/run.svelte.ts`, for every screen and the dot alike, so no screen
  shows a state another has left. A screen that shows the run calls
  `runWatch.watch()` in an effect, which asks where runs stand once and
  then follows the event `run` the app sends each time the run moves on,
  never asking again on a timer (#109). Start and Stop go through it and say
  at once that they are under way, Starting and Stopping with the beam,
  until the app's answer replaces it. The run shown is always one the
  app sent, never one made up in the window (#108). A run that ended says what it
  brought in a toast, from `runWatch` too.
- **The beam runs on the line round the control**, not a pixel inside
  it, with the fill and the motes inside that line. A control holding a
  beam says how far out its line lies in `--beam-edge`, which is
  `--line-w` for a `.btn`, and never clips with `overflow`, since that
  cuts the light off at the inside of its border. `walks/bridge/beam.mjs`
  measures every control that carries one. Tim saw the beam a pixel
  inside the border testing #24, issue #29, and FrameFairy fixed the same
  in its #795.
- **It can be stopped**, in the same place it was started. A first
  message Connect started carries its beam and fill on Connect, and a
  click on Connect while it is written stops it and leaves the person
  connected. What it does now stands on the message's own line, where
  Saved does, `.field-head` in `app.css`, a line of one height whether
  it holds words or not, so nothing moves as the draft starts and ends
  (Tim, 4 December 2026). `walks/bridge/draft.mjs` measures it.
- **One component per kind of work.** Work in hand shows itself through
  `Busy.svelte`, on a control and on a row alike. A new kind of work gets
  the same beam, fill and pulse, never a new animation.

Check it on the bridge: hold Exa and a run waits on every check and
read, release it and they finish. `walks/bridge/links.mjs` adds people
from links and watches the rows fill and Connected count. Probe the fill
width and the time left over the whole run and see that the fill only
grows and the time left only shrinks.

## The look

Tim asked on 24 December 2026 for a look that is fresh, professional and
lean, and picked Today, polished from four directions, and Graphite and
amber as its dark theme from five palettes. The light theme keeps the
teal it had since 14 November 2026, on a cleaner ground. Both are the
tokens at the top of `app.css`.

- **No box where none is needed.** The rows of a list lie straight on the
  page, with a hairline between two and no frame round them. A button and
  a field are a fill with no line round it. A field gets its edge under
  the pointer and in use. `--field` is its fill, white on the page in
  light and a pale grey on the white of a person, a sheet or a dialog, so
  it stands out from either. A row that can be pressed as a whole, like
  Downloaded models in Settings, reaches `--row-in` out past its words
  with the class `out`, so its ground under the pointer stands clear of
  them and the words still line up with the page.
- **One solid accent button in a place.** The one thing done there, like
  Connect on a person, Add on Searches, Relaunch on Updates or Report.
  Run stands beside a person with Connect in it, so it wears `soft`, the
  accent's quiet sibling. The other buttons are plain.
- **The fit is a badge.** At the right end of a row on People the number
  stands in the accent when the fit is strong, in `--soft` when it is
  fair, and plain below, so the ones worth opening are seen before a
  number is read. The app says which it is, `fit_level`, see
  [api.md](api.md#people), and the window only colours it. It stands in
  the middle of the row's two lines, and in a phone-wide window on the
  name's line alone, so the line under it keeps its width.
- **Dark has one warm colour.** Its greys have no colour of their own, and
  what is chosen is a grey too, since a tint of the amber over a dark
  ground turns brown. A warning is a yellow well away from the amber.
- **One font.** Figures are Instrument Sans with every digit as wide as the
  next, `.num`. JetBrains Mono is for code, a round pasted from Claude and
  what the system said on Updates. Both come with the app, in
  `web/public/fonts/`, each with its licence, so the window never waits
  on the network to draw (#245). It asks no other host for anything, and
  a walk whose page does fails, see `walks/lib/walk.mjs`. A label over a field, `.label`, is
  written like any other word, never in capitals.
- **Flat, in solid colours.** Tim asked for it on 21 November 2026,
  issue #45: no shadows, no frosted glass, no mist behind the window and
  no bright edge on what is chosen. He disliked the 3D look of the chosen
  page in the sidebar. A pane, a list, a panel and a control lie on the
  page in solid colours, set apart by colour or a line.
  A layer over the page, a list to pick from, a bubble, a dialog, a sheet,
  has a `--line-strong` edge instead of a shadow. A toast needs none: it
  is the ink with the page's colour for words, the other way round from
  the page under it. Where a line must take no room it is an inset
  box-shadow one pixel wide with no blur in `--line` or `--line-strong`,
  which the walk counts as a line. The light of work in hand, the beam,
  glows on purpose and is the one exception. `walks/bridge/look.mjs` looks for a
  shadow, a blur or a filter on People, Searches, Settings, Updates and
  Report, with a person open, in a sheet, a list open, a toast, an info
  bubble, the question before removing and a download running.
- **Every control takes its states from the same tokens.** Under the
  pointer `--hover`, pressed `--press`, both a little of the ink over what
  is there, `--hover-mix` and `--press-mix` of it, or `--btn-hover` and
  `--btn-press` for a button, which has a ground, so the two look alike
  side by side. A control on another ground mixes the same two shares
  into it, as `--soft-hover` and `--soft-press` do. The primary button moves toward the ink, `--accent-hover`
  and `--accent-press`, darker in light and lighter in dark. A control in
  the colour of what it says, a toggle that is on or a button that
  removes, takes `--tone-hover` and `--tone-press`, a wash of its own
  words. A field's edge under the pointer is `--line-hover`. A button that
  cannot be pressed is `--disabled` with `--disabled-ink`, the same grey
  in every kind, never a paler copy of itself, except one with the beam,
  which works at full strength. A new control uses these tokens and never
  a number of its own. The one exception is the action on a toast, which
  greys out as its own words at less strength, since the grey would not
  read on the toast's dark ground.
- **What is chosen is one flat tint.** The page in the sidebar, the
  filter shown, the theme chosen, a pressed chip and the open person all
  wear `--chosen`, a pale teal in light and a grey in dark, deeper under
  the pointer and pressed, with their words in `--chosen-ink`, which read
  at 4.5 to 1 in every state. A list to pick from marks its choice the way
  a Mac menu does, with a tick and the words in `--chosen-ink`, since a
  tint there would read as the row under the pointer.
- **A failure is a clear red.** `--bad` marks what went wrong, the
  triangle on Updates and the dot in the sidebar among them. In the light
  theme it is `#d11c1c`, bright enough to read as wrong by its colour
  alone and still 4.5 to 1 on `--bg`, `--surface`, `--surface-2`,
  `--side` and `--bad-soft`. Tim found `#b3261e` too dark to tell on 1
  December 2026. Over a red fill it would not read, so the word Removed
  on a picture in Report is in the ink, on its red tile. On a row of
  People, which takes tints it does not read on, red words are
  `--bad-ink`, a shade toward the ink.
- **A button in focus wears a ring, a field its edge.** A button, a
  chip or a switch reached with the keyboard wears FrameFairy's ring,
  2 px wide and 1 px out from its edge, in the button's own colour,
  never one colour for all: `currentColor`, the colour of its words, so
  a plain button's ring is its ink, one that removes is red and a toggle
  that is on is green. A primary button and a switch that is on set
  `--ring` to the accent they are filled with, and a button greyed out
  with `aria-disabled` wears its grey. Tim asked for it testing #46 on
  21 November 2026, twice: Clear and the plain buttons beside Report
  wore Report's accent. A list to pick from wears the same ring 1 px
  inside its edge, as in FrameFairy, and none while it is open. A field
  in use keeps the grey edge it has under the pointer, `--line-hover`,
  and nothing more, since the caret says where typing goes. Tim found
  the accent edge lighting up only once the pointer left a field he
  was typing in, and asked for it gone from every field on 21 November
  2026. A row, a
  page in the sidebar and a segment of a choice show their own colour
  2 px inside their edge with a faint wash, since a ring would be cut
  off by the list or pane round them. The wash alone was too faint to
  find, Tim said on 17 November 2026. `walks/bridge/look.mjs` checks every
  ring's colour against its button's, and `walks/bridge/focus.mjs` measures
  that the ring or the edge changes by 3 to 1 in both themes, see
  `:focus-visible` in `app.css`.
  What is selected already, like the open person's row, shows nothing
  more.
- **One inset round a page and between its sections.** The space over
  the first control, at the sides, under the last section, and between
  the controls and the list or the next section is `--gap-page`, which
  is `--pad`, on every page, in a pane and in a sheet. More room under
  the last section scrolls a page whose content fits, which Tim found
  on the person on 22 November 2026, issue #77, and `walks/bridge/person.mjs`
  measures it.
  The person beside the list mirrors it: the name and the cross on the
  row of the search field, the person's buttons on the row of the filter,
  and the first section on the line the first name starts on. A row has
  no box, so what counts as its edge is its words: what stands over a
  list of people takes `--row-pad`, the row's own room over its name, off
  its `--gap-page`. In a list with hairlines the first row has no room
  over its words and the last none under them, see `--row-y`, so every
  space on a page runs from words to words, as the walk measures it. Tim marked each
  place it was off on a screenshot testing #60 on 21 November 2026, and
  `walks/bridge/look.mjs` measures them at 1280 and 390 px.
- **Every list looks the same, but for the people.** People,
  Searches and Settings read in one centred column, `--col-w`, with the
  controls above a `.list` of rows, each a name over one line of what is
  known, with what is connected in green at its start. A person's row is a link as a whole,
  so it has a tint with round corners in place of the hairline, and the
  rows stand `--gap-inset` apart, so the one under the pointer never
  touches the one open. Tim asked for one look for all lists on 14
  November 2026, and picked the mock-up with this one difference on 24
  December.
- **New comes a day at a time.** People opens on New, the newest day
  first and the best fit first within it, with no order to pick. Each
  day is a `.list` of its own, under a line that says how many days ago
  it came in, "1 day", "2 days", centred on a hairline, with
  `--gap-page` from the words over it and the name under it, and from the
  filters where it comes first (Tim, 7 December 2026). The last 24
  hours have no line above them.
  New holds everyone open, with no cutoff in days, so every profile can
  be found there. The app gives each person's `day`, see
  [api.md](api.md#people), and `walks/bridge/order.mjs` measures it at
  1280 and 390 px (Tim, 6 December 2026).
- **A control is as wide as what it shows now.** A button fits what it
  says this moment, never a width guessed in `em` and never room kept
  for words it may say later: Check grows to Checking while it checks,
  as in FrameFairy. A list to pick from is as wide as what is picked, up
  to `--pick-max`, and cuts the rest with an ellipsis. At 390 px the
  controls that share a line stay as wide as their words too. Tim found
  Run, Add, Check and the LinkedIn profile list too wide twice testing
  #46, and `walks/bridge/look.mjs` adds up what each button and list on every
  page shows, at 1280 and 390 px, and fails one that is wider.
- **Two gaps between controls, and no others.** Two controls side by
  side or one over the other, the buttons of a row, a field and its
  button, the search, the order and Run, stand `--gap-control` apart.
  The items that belong to one choice, its segments, the pages in the
  sidebar and the rows of People, stand `--gap-inset` apart, so the one under the pointer never touches the
  one chosen. Tim found them touching, and buttons 6, 8 or 10 px apart,
  testing #46, issue #63. Two rows of controls, like the search, the
  order and Run over the filter on People, stand `--gap-control` apart
  too. `walks/bridge/look.mjs` measures every two neighbouring controls and
  rows of controls on People, Searches with its exclusions open,
  Settings with the question before removing, Updates and Report, at
  1280 and 390 px. A person open is not measured yet. The sidebar's
  4 px differs from FrameFairy's 2 px on purpose.
- **Tab goes the way the page is written.** macOS only tabs between
  buttons when full keyboard access is on, so a window, a sheet and a
  question move the focus themselves, all through `moveTab` in
  `lib/keys.ts`, never through a list of their own. Where Tab should
  take another way than the eye, the page is written in Tab's order and
  drawn in the other with CSS: Report a Problem's row is written Report,
  Clear, the info mark, Attach, Dictate and drawn with `row-reverse`, so
  Enter, Tab, Enter ends a dictation and makes the report (Tim, testing
  #46). An info mark is help, not a control, and Tab passes it by with
  `tabindex="-1"`, as Tim asked. A button that cannot be pressed now, in a row Tab walks, is
  greyed out with `aria-disabled` and keeps its place, and its handler
  does nothing. One with `disabled` drops out of the order, and Tim
  found the order changing with an empty field.
- **A key the page takes for itself waits for the keyboard to be free.**
  / puts the cursor in the page's search field, `SearchInput.svelte`,
  with what it holds selected, the way GitHub and Gmail do (Tim, #117).
  It does so in the search field too, rather than typing a /, so after
  a pasted link and Enter the next / selects the link (Tim, 7 December
  2026). A / still goes into a note, a first message or any other field.
  Escape there takes two steps (Tim, 9 December 2026). With words in
  the field it empties it, keeps the keyboard there and shows the list
  as before the search at once, and Cmd+Z brings the words back. On the
  empty field it gives the keyboard back to the page through `stepOut`,
  like every field, so the arrow keys go up and down People again (Tim,
  testing #139).
  The arrow keys go up and down People, and Escape puts the person away.
  Each asks `pageKey` in `lib/keys.ts` first, which lets the key through
  to a field, a list to pick from or a dialog, and while ⌘, Ctrl or Alt
  is held, so a / typed in a note stays in the note. A sheet or a
  question over the page, `covered`, keeps every such key from the page
  under it, even with the keyboard on nothing. On a German
  keyboard / is Shift-7, so the key is read, never its code.
  `walks/bridge/slash.mjs` walks it on People, Searches and Settings.
- **There is one list to pick from, `Pick.svelte`.** It is FrameFairy's,
  built on bits-ui, so a list looks the same in the window on a Mac as it
  does in the harness, and a row can say more than a name: a size, a
  group, whether a model is downloaded. Never a native `<select>`, which
  the Mac draws in its own box. The People order,
  the Updates channel and the language model all use it, and
  `walks/bridge/pick.mjs` walks it.
- **A button whose work is done one of two ways is a `Split.svelte`.** Its
  words do the work, and its icon, at the right end, wears the way it is
  done now and turns to the other with one click, no list between. It
  stays under the pointer when the words change. Check on Updates is the
  one there is. From The Ether Times.
- **The sidebar names the channel, not the version.** At the end of the
  Updates row stands Branch main or PR #44, and the version is in its title. The whole
  version was cut off there and said nothing (Tim, 23 December 2026).
- **The sidebar wears a dot where something needs a look.** Updates, from
  where its updates stand, and Settings, from the Exa key and the
  language model's `standing`: red when runs or drafts cannot work, amber
  when a download would do, pulsing while the model comes. The app judges
  it, the window only draws it. Tim asked for the one on Settings on 21
  November 2026. `walks/bridge/draft.mjs` and `walks/bridge/pick.mjs` walk its states.
- **On a person the buttons and the notes stand still, and the rest
  scrolls under them.** Tim went up and down between the two for every
  person (22 December 2026). So the notes come right under the buttons, as
  tall as what is in them, from two lines up to 30 % of the window, after
  which they scroll in themselves. The first message is one line while it
  is empty and none is to come. The fit is folded to the points and the
  why of each part, the verdict under Who they are whole and the others
  in one line, cut with an ellipsis. Fit opens every reason. The name of
  a part is green where it speaks for them, red where against and plain
  between, and no mark stands before a reason, so all of them start in
  one column (Tim, 23 December 2026). The next person starts with it folded. The searches
  that found the person stand beside Fit as links, with no words before
  them. They start where the why of each part starts, in one line cut with
  an ellipsis, and Fit shows them all (Tim, 23 December 2026). In the
  window the app opens with, someone new then fits whole, and of someone with a first
  message at most the last lines of the fit are left to scroll.
  `walks/bridge/person.mjs` walks it.
- **What was typed always stays.** A field that saves by itself, the
  notes, the first message, a setting and where LinkedIn opens, keeps
  its text in a `Typed`, `lib/typed.svelte.ts`, and saves when the caret
  leaves it, when it goes with its page, and before the app quits. A
  refusal leaves the words in the field with the reason beside it, and
  Escape leaves the field through `stepOut` and saves, since on a Mac it
  also ends Dictation. Cmd+Z takes the words back. WebKit tells a field
  taken off the page nothing, no `blur`, so never save on `blur` alone.
  The template saves each part whole, by its own queue in
  `Template.svelte`, to the same rules (Tim, 24 December 2026).
- **What went wrong says so at the control that failed.** Each place
  that can fail keeps a `Problem`, `lib/problem.svelte.ts`, and
  `ProblemNote.svelte` draws it there: a line of red words under a row of
  buttons, a row or a field, the way a field typed wrong says so, or over
  the top of a text box on the box's own ground with an edge in red, as
  the first message and Report a Problem have it. Tim asked for it
  testing #60 on 22 November 2026, issue #72: an error over the whole
  window is far from what failed. It stays until the place is used
  again, and a failure Tim cannot put right offers Report. Only what has
  no control of its own, Undo or Redo in the Edit menu and a page pasted
  anywhere on People, is a red toast (Tim, 27 November 2026), and so
  is a run that ended with failures, which says how the whole run went.
  Links added whose profiles wait for something, like the Exa key, say
  so under Run. A field typed wrong, a search or exclusion there already
  and a choice still to make in Settings say so the same way, with
  `needs`, and stay out of Settings, Logs, since nothing went wrong. The
  Exa key, a
  setting, where LinkedIn opens, the template and Updates still keep a
  line of their own at the control, issue #126. `walks/bridge/problems.mjs`
  refuses requests on each kind of place and finds the words there and
  no toast.
- **After a reject the next person opens.** Once the app took Not this
  person, and the note Tim typed with it, whoever took the person's
  place in the list opens, or the one above when they were last, the
  same neighbour the arrow keys pick. Their row is chosen and scrolled
  into view, beside the list and in the sheet alike. With nobody left
  the person closes and the list says why it is empty. A reject the app
  turned down keeps the person open with the problem under the buttons.
  Undo in the Edit menu takes the reject back and the person returns to
  the list. A note the app did not save keeps the person open with the
  words still in the field, though the reject went through. A rejected
  person still in the list, as under Connected, stays open, and so does
  one whose reject was taken back, connected or snoozed (Tim, 2 December
  2026, #155). Until the list said whether the person stays, only the
  button shows the reject, so one who leaves is never first drawn
  rejected. The next person is read before they open, so they open
  whole, with no skeleton between the two, and in a narrow window in
  the sheet already open, which does not slide in again (Tim, 4
  December 2026). `walks/bridge/reject.mjs` walks it, every frame from
  the click to the next person.
- **Opening something never relays out what is beside it.** A row has the
  same lines at any width, so a person opening only narrows the list. A
  container query on a pane that another pane squeezes brings the shuffle
  back. `web/walks/bridge/person.mjs` checks it.
- **Every colour has a light and a dark value.** Check both, and check that
  small text keeps a contrast of at least 4.5 to 1 on `--bg` and `--surface`,
  in every state. `walks/bridge/look.mjs` measures the words of the controls
  and everything on a row of People, open or not, at rest, under the
  pointer and pressed, that a run's fill stands out from
  its track by 3 to 1, and that the band travelling over it, `--sheen`,
  shows on the fill by 1.5 to 1 and stays on it.

## Resizing the window

WebKit on the Mac draws the page a frame behind the window while an
edge is dragged, and pins that late frame to the window's top left. So
whatever the stylesheet holds to the far edge from the one being
dragged moves by however far the edge went in that frame, then lands
back. Dragging the top edge, the foot of the sidebar, Settings, Bugs and
Updates, shook by up to 18 px, and always by one frame of the edge's
movement, in Tim's recording of 6 December 2026, and never at rest. That
is every WKWebView, FrameFairy's and Tauri's apps too, WebKit bug
323132, with a fix not merged in WebKit's pull request 72971. Nothing in
the page can make the frame come sooner. Measure a shake against one
frame of the edge's movement before looking for its cause in the page.

The strip along the edge that the page has not painted yet shows the
colour of the window and of the web view in it, which are both the
page's ground, `--bg`, in the light or dark the page shows, so it blends
in. With neither coloured it showed what was behind the window, brown in
Tim's recording of 6 December 2026, and with only the window coloured
the web view's own dark grey, the Mac's controlBackgroundColor. See `cmd/speakertrail-app/ground.go`.

A window that jumps as a whole while its top edge is dragged is another
thing, Wails moving it beside the resize, see `macWindow` in
`cmd/speakertrail-app/window.go` (#168).

Resizing never opens, closes or animates anything. Where a screen lays
out differently at another width, what is open stays the same element
and only changes place, in one frame, keeping the caret, what was typed
and how far it was scrolled. Only a click or a key moves it in or out.
A person on People stands beside the list from 1000 px and over it below
that, in the same place under the title bar, with the same look and
width it had beside the list. Only the list goes under it, the rail
stays beside it and the sidebar opens over both. Where People is
narrower than the person, the person takes all of it, and only then
holds the keyboard as a sheet does. Crossing 1000 px used to close the
pane and slide in a sheet over the whole window, title bar and all, and
back (Tim, 6 December 2026). `web/walks/bridge/person.mjs` crosses it
both ways with a person open, and checks the person stands where it did.

## What to report

What changed, the screenshots before and after, the measurement that proves
it, and exactly what Tim should look at in the app and what he should see.
