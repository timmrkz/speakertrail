# The app's log

How the app keeps a record of what it did, so that a fault on Tim's Mac is
found by reading what happened, not by asking him to try again. Ported
from FrameFairy's log, which works the same way, and tracked in issue #16.
Report a Problem takes it along, see below.

## Where it is

`~/Library/Logs/Speaker Trail/app.log`, the place Mac apps keep their
logs, which the Console app shows. Elsewhere, in a cloud session or on a
build runner, it is in the user's cache folder,
`~/.cache/SpeakerTrail/logs/app.log` on Linux.

Every line, the steps included, is always written, and what keeps the
disk free is a cap, not a switch. The log is at most 10 MB of lines in
use and three older files compressed beside it, a few MB more. That holds
many hours of work. It is never more, whatever happens.

The detail has to be there already when the fault happens. A log that
writes errors only, with the steps behind a switch, would have to be
switched on, the fault made to happen again and the log sent, which is
the round trip this log is there to save. FrameFairy had a Detailed Log
switch once, and Tim took it out: a switch that changes nothing on screen
is one nobody can judge, and the one moment it is needed is the moment it
is too late to tick it.

## The library

[zerolog](https://github.com/rs/zerolog) writes the lines, and
[lumberjack](https://github.com/natefinch/lumberjack) keeps the file to
its size. Both are MIT licensed and widely used. Nothing of our own does
either job.

| | zerolog | zap | log/slog |
| --- | --- | --- | --- |
| Speed and allocations | fastest, none per line | close behind, few | slower, some per line |
| Fields on every line of a part | `With()` | `With()` | `With()` |
| Levels | trace to panic | debug to fatal | debug to error |
| Takes lines from code that speaks slog | `zerolog.NewSlogHandler` | `zapslog` | is it |

zerolog it is, as in FrameFairy. It allocates nothing per line, has a
trace level below debug, and takes slog's lines. Wails, which runs the
app's window, logs through slog, and so do the engine and the API. Their
lines go into the same file that way: Wails's from `info` up, since its
debug lines are one for every call and file the window asks for, and
a call's carries its arguments and answer, which name people, and the engine's
and the API's from `trace` up.

A panic Wails catches, in a call of the window among them, is an
`error` line from `wails` with its `stack`, and the app goes on. A panic
in what the window loads, which Wails does not recover, fails that load
and is an `error` line from `app` with its `path` and `stack`. A call
that fails, a refusal or "Not found" too, is an `error` line from
`wails` with what the window is told, beside the window's own `calls: …
failed` line. What the window is told never names a person.

What a library or net/http says through Go's standard log is a `warn`
line from `app`, since nobody reads the standard error of a Mac app
opened from Finder. Our own code never writes there, which the rule in
`.golangci.yml` holds and `make lint` checks.

## What a line holds

Each line is one JSON object, so it can be filtered by any field rather
than read with the eye:

```json
{"level":"info","start":"9f3a01","from":"engine","run":12,"searches":10,"time":"2026-11-14T18:41:07.512+01:00","msg":"a run started"}
```

| Field | What it is |
| --- | --- |
| `time` | the moment, to the millisecond, with the Mac's offset from UTC |
| `level` | `error`, `warn`, `info`, `debug` or `trace` |
| `start` | one start of the app, so a restart is seen and two starts never mix |
| `from` | the part that wrote it: `app`, `api`, `engine`, `keys`, `updates`, `wails`, `window` |
| `msg` | what happened, in words |

Other fields come where they mean something: `act` for what the person
did that led to it, see Acts below, `toast` for a toast about something
that went wrong, `run` and `search` for the
run and the search a line is about, by id, `ms` for how long a check
took, `profiles`, `found` and `new` for what it found, counted and never
named, `characters` for how long the text of a profile Exa gave was, and
`longest` the longest a search got, `path` for what the window loads,
`error`, `stack`, and `build`, `channel`, `commit`, `os` and `arch` when
the app starts.

FrameFairy calls the start of the app `run`. Here a run is a run of
searches, so the start is `start`, and `run` is the run's id.

No line holds a person's name, headline, profile link or notes, nor the
Exa key. A person is named by id.

The Exa key lives in its own file, and reading it logs nothing. Moving a
key an older build kept in the keychain is a line from `keys`, `the Exa
key was read from the keychain, to move it to its file`, with `ms`,
whether it was `found` and the keychain's `status`, `0` when it was and
`-128` when the password box was closed. `ms` shows how long the box was
on screen. Then `the Exa key was moved from the keychain to its file`,
or a warning that macOS kept it back. A delete macOS refuses is a
warning with its `status`. This happens once, and the keychain is never
read again.

### Acts

What the person did is the thread a fault is followed by. Each act is a
line at `info` from `window` with a short id of its own, `a1`, `a2` and
on: every click, and every key that is not typing. It is named by the
control it was on, by its `aria-label`, its tooltip or its words, as in
FrameFairy: `pressed button.btn "Run"`, `⌘F on input.input "Search settings"`.
Run in People is named by its own words, Run, Stop or Add, and not by
its tooltip, which names the person a run reads (#104). Everything that act sets off carries its id, in the window and
on the Go side: the calls it makes, Wails's, the engine's and the
API's lines. The window tells the Go side of each act the moment it
happens, before the calls it makes for it, and the Go side's lines
carry the act it was told of last. A run keeps the act that started it
on every line it writes, however long it goes and however many acts
follow, the way a job does in FrameFairy.

An act never names a person. Whatever shows a person's words is marked
`data-personal`: the rows of People, the person's view and the sheet it
slides in on, the first message among them. A draft is logged by the
person's id and its counts, how long it took and how much the model read
and wrote, never by the profile, the prompt or the message. An answer of
the model that did not fit the schema is logged with what did not fit
and which of the two asks it was, never with the answer. The counts of
a draft add up both asks. A control
there is named by its kind, `pressed a.prow`, or,
for a button, by its own words, which are ours, `pressed button.btn
"Connect"`. FrameFairy names a word clicked in its caption box as the
caption box the same way.

The Go side holds the rule as well, since a tooltip outside that mark
once named the person a run read, issue #104. Before an act or a line of
the window is written, every word of a person's name of two letters or
more, in any case, with its umlauts written out, and every profile's
handle, are written `[name]`. Exa may give a name as "lea probe" or "Bo
Li", so this takes more than a report does. "von", "der" and the like
stay. A word that is also someone's name, like "will" for a Will, is
lost from the log too, since a name left in is worse than a word lost.
That is `Store.Unnamed`, which reads the names afresh for each act and
each batch of lines, about half a millisecond for a thousand people,
outside the store's lock. Names written into the log before 27 November
2026 stay there until the log is removed in Settings, or rotates out.

### What the window says

`web/src/lib/said.ts`, as in FrameFairy, gathers the window's lines and
sends them within a quarter of a second, at most 400 at a time, with
the call `Said`. A line said again straight after itself is counted,
`(said 3 more times)`. The Go side takes at most 400 lines of at most
2000 characters from one call, and keeps the window's moment for each
unless the window's clock is more than a minute off.

- Errors and warnings of the console, what is thrown and not caught, and
  promises rejected with nobody listening, at `error` or `warn`.
- `window: started`, with the browser engine, the pixel ratio and the
  window's size, and `window: hidden` and `shown`.
- A call to the Go side slower than 150 ms, `calls: People took 212
  ms`, one that failed with why, and more than 60 in one second, which
  is a loop gone wrong. A call is named by its method alone, never its
  arguments, which hold what was typed in a search.
- An act that took over 150 ms from the hand to the first frame drawn
  after it, at `warn`, with how much of that time the window was still
  busy with something else before it heard the act.
- Everything the window says went wrong, at the control that failed or
  in a toast where there is none, see `lib/problem.svelte.ts`. It is a
  `warn` line marked `"toast":true`, a name kept from when every one was
  a toast. What the person has to do first, a field typed wrong, a
  search there already or a choice to make in Settings, is an `info`
  line, since nothing went wrong. The Exa key, a setting, where LinkedIn
  opens, the template and Updates still say theirs without a line in the
  log, issue #126. A toast that says what was done
  is an `info` line, and one that ran out, was replaced or acted on says
  so at `info`.

### Settings, Logs

Settings shows the log in an area of its own, Logs: where it is, how many
files with the older ones, their size and their lines. While Settings is
open the app sends it again as lines are written, as the Wails event
`applog`, at most once a second. Each file is read once, and the file in
use from where it was read last, so keeping up costs the lines written
since. The folder button, Show in folder, shows the log in Finder. The
trash can removes every file of it after asking, and the next line starts
a new log that says how many files, bytes and lines went.

Under it are the last five things the window said went wrong, read back
from the lines marked `"toast":true`, newest first, one said again once,
where it was said last, so one gone unread is not lost. Each has Report
beside it, as in FrameFairy, which opens Report a Problem with its words
in it. So does what went wrong on screen, at a control or in a toast,
when Tim cannot put it right himself, such as a person that could not be
saved, as FrameFairy marks one. A missing key or a spent budget is his to
put right and offers none.

### Levels

| Level | What it is for |
| --- | --- |
| `error` | something failed: a run that could not be saved, a call that failed, a panic, an error in the window |
| `warn` | something went wrong and the app carried on: a search that failed, a check for updates that failed, a call slower than 150 ms, an act slower than 150 ms to reach the screen, what the window said went wrong |
| `info` | the acts, the app starting, a run starting and ending, a channel picked, a toast that said what was done |
| `debug` | the steps between: every check of a run, a search stopped, the title bar measured |
| `trace` | lines that come with every step of something that repeats |

Everything from `debug` up is always written. `trace` lines go to memory
instead of the file, the last 8000, a few MB at most, for the report to
take along.

### The judgements

Each start says what `judgements.json`, the copy of the language
model's judgements, held, `judgements`, and how many it brought back
that a build without judgements had dropped, `restored`, with `times`
when the times of the last judgements came back too. When any came
back, a warning lists them by person id, `people`, never by name. A
copy that cannot be read is set aside as `judgements.json.unreadable`,
with a warning, and the app opens without it. When a build without a
round's list of whom it rejected dropped it, a warning lists by id whom
the app gave back to that round, read from its reject lines, once.
Each judgement itself is a line of its own, "a person was judged", with
the id, the verdict and whether it rejected them.

## Reading it

The log is JSON lines, read with [jq](https://jqlang.org). For example:

```sh
# every error and warning
jq -c 'select(.level == "error" or .level == "warn")' app.log
# everything one run of searches did
jq -c 'select(.run == 12)' app.log
# everything one act set off
jq -c 'select(.act == "a41")' app.log
# what took long enough to be felt
jq -c 'select(.msg | test("reach the screen|took [0-9]+ ms"))' app.log
# what the copy of the judgements held at each start, and whom it brought back
jq -c 'select(.msg | test("judgements"))' app.log
# the lines of the last start of the app
jq -c --arg s "$(tail -n 1 app.log | jq -r .start)" 'select(.start == $s)' app.log
```

## Report a Problem

Bugs in the sidebar opens Report a Problem in a window of its own. Tim
writes or dictates what happened and attaches screenshots and screen
recordings, and Report
puts one zip on the Desktop, `Speaker Trail report 2026-11-16 10.15.zip`,
and shows it in Finder. In it:

| File | What it is |
| --- | --- |
| `what-happened.txt` | what Tim wrote, when he wrote anything |
| `about.json` | when it was made, the build, `start`, macOS, the chip and the memory |
| `settings.json` | the settings Settings shows, but for Where you are, which says where Tim lives. Never the people, the searches, the notes or a key |
| `first-message-template.json` | the first message template as Settings has it, in the shape of `internal/store/first_message_template.json` |
| `people.json` | only with People on, see below |
| `logs/` | every file of the log, the older ones unpacked, and `recent.log`, the `trace` lines kept in memory |
| `pictures/` | the screenshots, as PNG |
| `recordings/` | the screen recordings, `1.mov` and on, byte for byte as they were attached, so with whatever their files say about themselves, a place or a device too |

Paths under the home folder are written as `~` in every file but the
pictures and recordings, so the Mac's user name does not travel. Google
Drive's folder is written without the account's email address in its
name. The report never holds
the app's file.

### People

The People button beside Attach takes People along, so Claude can read
the data behind what People shows without screenshots, and score a
profile again from its text. Tim asked for it on 22 November 2026, issue
#73, and chose what goes: `people.json` holds every person by id, with
what the person screen shows and the profile text. That is the headline,
the city, the roles, the age guess and why, when they were last active,
the rubric's signals with their passages, the language model's verdict
as it gave it, not as People counts it now,
why, whether it rejected them and its answers to the five questions as
it gave them, `checks`, with `no_post_lately` when Talks about what
they built counts as no for want of a post, the fit as People orders by it
on the day of the report with each part's points and why, the newest
post of their own the profile text shows, whether Tim connected with
them, and their fit and place in People when he did, whether the
profile is confirmed or rejected, the exclusion that leaves them out,
when they were found and by which searches, whether a first message was
drafted, Tim's notes on them, which say in his words why someone is not
right, and the draft of the first message, which with the message he
sent and keeps in his notes tunes the template and the language model
(29 November 2026, #68). Never the name, the profile link or the
handle. Inside every text that goes,
each word of the person's own name of three letters or more that starts
with a capital, also with an s after it and with its umlauts written
out, and the handle are written `[name]`, and every link `[link]`. "von"
and "der" stay. Other people's names in a profile text go along, which
Tim accepted. The names are taken out after the store's lock is let go,
since that reads every profile text, see `Store.Share`. `store.Shared` lists what
goes, so a field added to a person goes only once it is added there.
With People on, `searches.json` and `rounds.json` go too, every search
with what it found and every round with the points of the fit now, so
Claude writes the next round from what is in place, see
`Store.ShareTuning`. Neither names a person, and a search's notes stay.

People is off in every new draft and goes off again once a report is
made, so it goes only in a report it was switched on for. The draft on
the Go side says whether it goes, and Report waits for a press of People
still on its way. Clear leaves it as it is. The draft is kept in `~/Library/Application
Support/Speaker Trail/report` until Report is pressed, so closing the
window or the app loses nothing.

Dictate writes what Tim says into the field, on this Mac, with the speech
model from Settings, Speech models. The notes on a person have the same
Dictate. macOS asks for the microphone the
first time. A recording goes on for as long as Tim talks, and stops by
itself after two minutes without a word, issue #58. The log of each
recording says the rate the microphone runs at, 48 kHz for the Mac's own
and 16 or 24 kHz for headphones, and its channels, never its name, when the microphone
handed over its first sound, `first`, and its first that is not silence,
`sounding`, and when each of the two sounds played. Bluetooth headphones
hand over silence for about a second while they change over, and the
start sound waits for it.

## The steps

1. Done in #21. zerolog and lumberjack in place of slog on the standard
   error: the place, the cap, JSON lines, the levels, `start` and `from`,
   and Wails's, the engine's and the API's lines in the same file.
   Panics, the standard log, the rule in `.golangci.yml`, and every check
   of a run.
2. Done. The window's lines and acts, `web/src/lib/said.ts`, with the
   calls `Said` and `Acted`, as FrameFairy has them, see
   [api.md](api.md).
3. Done. Settings, Logs.
4. Done in #24. Report a Problem takes the log along.
