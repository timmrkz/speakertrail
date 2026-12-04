# Building with make

Speaker Trail is a Mac app, built the way FrameFairy is: Go with Wails v3
for the window, the Svelte interface built into it, and everything it knows
in one plain file. No Docker, no database, no server.

From the top of the repository:

```
make run
```

The first time, make installs what the Mac is missing with Homebrew, Go,
Node.js and CMake, and the command line tools for the compiler. Then it
builds llama-server, which takes a few minutes, see
[The language model](#the-language-model), the interface and the app,
puts them together as `bin/Speaker Trail.app` and opens it. The app's log
is in `~/Library/Logs/Speaker Trail`, see [LOGGING.md](LOGGING.md). After
the first time a rebuild takes seconds.

To start it like any other app instead, from the Dock or Spotlight:

```
make install
```

That copies the app to `/Applications`. Once is enough: from then on the
app updates itself from its Updates page, to main or to any open pull
request. [UPDATES.md](UPDATES.md) says how, and how to install it the
first time.

## The first start

The app opens on People. Before the first run, paste the Exa key into
Settings. It goes into `exa-key` in the app's folder, a file only your
account can read, and nothing ever asks for a password to read it.
`EXA_API_KEY` in the environment stands in while no key is saved.

Builds before 26 November 2026 kept the key in the keychain, and every
build macOS did not know yet asked for the keychain password to read it.
Typing that password daily risks far more than the Exa key does, so the
key left the keychain (Tim, 26 November 2026). The first run or draft of
a newer build that finds no file reads the keychain item **Speaker
Trail: Exa API key** once, which may ask for the password one last time,
moves the key to the file and deletes the item, whatever macOS answered.
Closing that box leaves the file empty, and Settings takes the key
again. Once the file is there, even empty, the keychain is never read
again, also should macOS refuse to delete the item. Saving the key in
Settings first deletes the item without reading it, so nothing asks at
all.

## Where things are kept

| What | Where |
| --- | --- |
| People, searches, runs, settings | `~/Library/Application Support/Speaker Trail/speakertrail.json` |
| The text of each person's profile, as Exa's index had it | `~/Library/Application Support/Speaker Trail/profile-texts.json` |
| The Exa key | `~/Library/Application Support/Speaker Trail/exa-key`, readable only by your account |
| The channel the app follows | `~/Library/Application Support/Speaker Trail/updates.json` |
| Builds downloaded to update to | `~/Library/Caches/Speaker Trail/builds` |
| The speech models Dictate hears with, and the language model that drafts first messages | `~/Library/Application Support/Speaker Trail/models` |
| llama-server, built once by make | `.build/llama` in the repository, never committed |
| The draft of a report | `~/Library/Application Support/Speaker Trail/report` |

The file is written whole on every change, to a new file that then takes
the old one's place, so a crash in the middle leaves the last good file.
It holds real names, so it stays on this Mac and never goes into the
repository. `SPEAKERTRAIL_DIR` names another folder for the file, for a
try that should not touch the real one.

## Targets

| Command | What it does |
| --- | --- |
| `make run` | installs what is missing, builds the app and opens it |
| `make` | builds the app, `bin/Speaker Trail.app` on a Mac |
| `make llama` | builds llama-server, when it is not built or `scripts/build-llama.sh` changed. `make` does it by itself on a Mac |
| `make install` | the same, copied to `/Applications`, where it updates itself |
| `make update-key` | makes the key builds are signed with, once, see [UPDATES.md](UPDATES.md) |
| `make test` | `lint`, `unit`, `interface` and `bridge-walks` |
| `make lint` | `gofmt`, `go vet` and golangci-lint with the rules in `.golangci.yml` |
| `make unit` | every Go test under the race detector. Go's test cache is on, so what did not change is not tested again |
| `make interface` | a type check of the interface and its tests, with vitest |
| `make bridge-walks` | the walks: the interface driven in Chromium against the real Go side, with invented people, the walks in `web/walks/bridge/` side by side, see The bridge in [INTERFACE.md](INTERFACE.md#the-bridge) |
| `make check` | what this machine has and still needs |
| `make clean` | removes what make built. The app's file stays, and so does llama-server in `.build/llama`, which takes minutes to build again |
| `make help` | this list |

## CI

`.github/workflows/ci.yml` runs the targets above in four jobs. A pull
request starts only the jobs whose code it changed, by the filters of the
job `changes`, which reads the files GitHub lists for the pull request
with `dorny/paths-filter`. As in FrameFairy.

| Changed | Starts |
| --- | --- |
| Go: any file outside `web/`, the docs and `.claude/`, a script, the Makefile and the workflows among them, and the files of `web/` Go reads, its Go files and `web/dist/.keep`, the filter `goread` | `go`, `make lint` and `make unit`, `bridge`, `make bridge-walks`, and `macos`, the app built on a Mac and its Go tests |
| the interface: `web/`, the Makefile and `.github/workflows/` | `web`, `make interface` and the interface built, and `bridge`. Not `macos`, since the build of the pull request in `builds.yml` makes the app with its interface on a Mac already, and a Mac is scarce |
| only the docs, `docs/`, any `.md`, `.claude/` | nothing |

A new push stops the run of CI that the push before started, on a pull
request and on main, since its answer is no longer wanted, as in
FrameFairy. A run stopped that way is not run again: it would stop the
newer run in its turn.

Every job has a limit, five minutes, and `macos` 30 for the time a new
llama-server takes to build. Go's modules are kept in GitHub's cache by
`go.sum`, and what Go built and tested, and what golangci-lint found, by
main's last run that passed: a pull request starts from there and builds
and tests again only the packages it changed, and those with a test that
reads a file of the repository, since Go knows a file by when it changed
and a checkout makes every file new. Only main saves them. `macos` runs
the test that moves the Exa key out of a keychain every time, because
the cache cannot see the Mac's keychain. On a pull request `macos` tests only
the Go packages that build or test differently on a Mac: a file for
darwin, by its name or its `//go:build` line, or a read of
`runtime.GOOS` or `runtime.GOARCH`. `speakertrail-release mac-packages`
finds them. A push to main tests every package there, so what no file
marks is still tried on a Mac after every merge (#81). So does a run
started by hand, Run workflow on the CI workflow's page on GitHub, on a
branch, before it is called ready when it touches what no file marks. The walks need Playwright's
headless shell of Chromium alone. `bridge` needs Go, GTK and WebKit,
which its test program links, and Chromium, so it restores what `go`
keeps and keeps Chromium's packages itself, saved as soon as apt put
them in. It runs as two jobs, each half the walk files, `make
bridge-walks WALK_SHARD=1/2` and `2/2`, since all of them after a fetch
from apt ran past the limit of one.

The system packages the jobs need, GTK and WebKit for `go` and what
Chromium needs for `bridge`, came from Ubuntu's mirror on every run, in 30
s to over three minutes (#97). What apt fetched is now kept in GitHub's
cache as `.deb` files and installed from there, GTK's with `dpkg`,
with no mirror asked. Chromium's go in with apt, which reads the
mirror's lists first and fetches only what the kept files leave out.
Since what apt fetches depends on what the runner's image
has installed, the cache is kept by the image's version, and for
Chromium by `web/package-lock.json` too, which pins Playwright. Only
main saves it. A new image fetches from the mirror once.

A push to main starts every job. No branch rule requires a check, so
a pull request of the docs alone waits on nothing. A Go test that read
a file of `web/` or of the docs would not run on the pull request that
changes it, so none does: a file of `web/` a Go test needs goes in
`goread`, and so does the file that keeps the folder `web/embed.go`
embeds. `internal/workflows` reads every Go test and `web/embed.go` and
holds them to that.

## The speech library

Dictate hears with sherpa-onnx, through `sherpa-onnx-go`, which brings
the library as dylibs in the Go module cache, and cgo points the program
there. That folder exists on no Mac but the one that built it, so a build
from GitHub's Mac would not start on Tim's. `speakertrail-release
carry-libs` copies the dylibs to `bin/lib` and points the program at
`@executable_path/../Frameworks`, and `speakertrail-release bundle` puts
them in the bundle's `Contents/Frameworks` and checks that every one
resolves there. The library is sherpa-onnx's release without speech
synthesis, fetched once into `.build/speech` and pinned by its SHA-256,
since the one with it carries espeak-ng, which is GPL 3, and the bundle
refuses it. A fetch that fails stops the build, so the build workflow
and CI's `macos` job keep `.build/speech` in their cache until the pin in
`carry.go` or `go.sum` changes. GitHub once answered 618 to all three
tries, and main went without a build. Which library it carries, Apple
silicon's or Intel's, `carry-libs` reads from the program, not from the
Mac it runs on, since the build workflow makes the app for Apple silicon
on an Intel Mac. See `carry.go` and
`bundle.go` in `cmd/speakertrail-release`. As in FrameFairy, where these
are still shell scripts.

The bundle's `Info.plist` says why the app wants the microphone, which
macOS asks Tim the first time Dictate is pressed. A build made here is
signed ad hoc, without the hardened runtime, and needs no entitlement for
it. A build Tim updates to is signed again with his Developer ID, the
hardened runtime and the microphone entitlement, see
[UPDATES.md](UPDATES.md#the-developer-id).

## The language model

Draft on a person writes a first message on the Mac with a local
language model, Gemma 4 26B A4B on Tim's, run by llama.cpp's
llama-server. No paid model and no key. The app carries its own
llama-server, beside the program in `Contents/MacOS`, because Tim has no
terminal step to install one.

`scripts/build-llama.sh` builds it from llama.cpp's source, at the
version and commit it pins, the same as FrameFairy's: one static file
with Metal built in, for Apple silicon rather than for the Mac that built
it, and nothing borrowed from that Mac, which the script checks. Its
licence, MIT, travels with it as `LICENSE-llama.cpp` in the bundle's
Resources. make builds it into `.build/llama` once and again only when the
script changed, by the checksum the stamp `.build/llama/built` keeps. The
build workflow and CI's `macos` job keep `.build/llama` in their cache by
the same rule, so a build takes minutes longer only after the script
changed.

On a Mac the app is for Apple silicon wherever it is built. make builds
it with `GOARCH=arm64` and cgo on, and exports
`CMAKE_OSX_ARCHITECTURES=arm64`, which CMake reads for llama-server. On
Tim's M2 Max that is what it would be anyway. The build workflow runs on
GitHub's Intel Mac, `macos-15-intel`, since GitHub's Apple silicon Macs
kept builds waiting 5 to 15 minutes from 30 November 2026, see
[UPDATES.md](UPDATES.md). Nothing in the build runs what it built, except
llama-server's `--version` for the note beside it, which says nothing
there. Its two caches are named by the app's processor, `ARM64`, so CI's
`macos` job on Apple silicon and the build share them.

`speakertrail-release bundle` refuses a bundle without llama-server and signs
it ad hoc with the app. The release check, `cmd/speakertrail-release`,
knows which libraries it links: the system's Metal, MetalKit, Accelerate,
Foundation and CoreFoundation, and nothing else.

The model is downloaded in Settings, Language model, into the models
folder, or linked from FrameFairy's `~/.framefairy/models` when it is
there whole. Before llama-server starts, the model's needs are held
against the memory free now, and a server a crashed app left running is
stopped when the app starts. Every server is noted in `llama-servers` in
the app's folder the moment it starts, before its model has loaded. As in FrameFairy. `SPEAKERTRAIL_LLAMA_SERVER` names another llama-server, for a try
with a build of one's own.

## Elsewhere than on a Mac

Build runners and Claude Code cloud sessions run the same targets. There
make installs nothing, and `CI` in the environment turns installing off
everywhere. On Linux the app's window compiles against GTK 4 and
WebKitGTK 6, `libgtk-4-dev` and `libwebkitgtk-6.0-dev`, which
`scripts/cloud-setup.sh` installs in a cloud session. `make` there builds
`bin/speakertrail-app` and the tests run, but no window can be opened.
