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
| A copy of the language model's judgements and how long the last took, by profile link, from which the app brings back what another build dropped | `~/Library/Application Support/Speaker Trail/judgements.json` |
| The Exa key | `~/Library/Application Support/Speaker Trail/exa-key`, readable only by your account |
| The channel the app follows, and where its builds come from | `~/Library/Application Support/Speaker Trail/updates.json` |
| The folder backups go in, and the last backup made | `~/Library/Application Support/Speaker Trail/backups.json` |
| The backups, once a day | `~/Documents/Speaker Trail Backups`, or the folder picked in Settings, see [backup.md](backup.md) |
| A backup waiting to be restored, and the files before the last restore | `~/Library/Application Support/Speaker Trail/restore` and `before-restore` |
| Builds downloaded to update to | `~/Library/Caches/Speaker Trail/builds` |
| The copy of the code the app builds from, see [Built on this Mac](UPDATES.md#built-on-this-mac) | `~/Library/Caches/Speaker Trail/source` |
| The speech models Dictate hears with, and the language model that drafts first messages | `~/Library/Application Support/Speaker Trail/models` |
| llama-server, built once by make | `.build/llama` in the repository, never committed |
| The draft of a report | `~/Library/Application Support/Speaker Trail/report` |

The file is written whole on every change, to a new file that then takes
the old one's place, so a crash in the middle leaves the last good file.
It holds real names, so it never goes into the repository. It leaves
this Mac only in Tim's own backups, see [backup.md](backup.md). `SPEAKERTRAIL_DIR` names another folder for the file, for a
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

`.github/workflows/ci.yml` runs the targets above in four jobs, two of them in the CI image, which a fifth job, `image`, finds or builds, see [The CI image](#the-ci-image). A pull
request starts only the jobs whose code it changed, by the filters of the
job `changes`, which reads the files GitHub lists for the pull request
with `dorny/paths-filter`. As in FrameFairy.

| Changed | Starts |
| --- | --- |
| Go: any file outside `web/`, the docs and `.claude/`, a script, the Makefile and the workflows among them, and the files of `web/` Go reads, its Go files, `web/dist/.keep`, `web/.npmrc`, `web/package.json` and `web/bindings/`, which a Go test holds to what Wails makes of the Go, the filter `goread` | `go`, `make lint` and `make unit`, `bridge`, `make bridge-walks`, and `macos`, the app built on a Mac and its Go tests |
| the interface: `web/`, the Makefile and `.github/workflows/` | `web`, `make interface` and the interface built, and `bridge`. Not `macos`, since the build of the pull request in `builds.yml` makes the app with its interface on a Mac already, and a Mac is scarce |
| only the docs, `docs/`, any `.md`, `.claude/` | nothing |

A new push stops the run of CI that the push before started, on a pull
request and on main, since its answer is no longer wanted, as in
FrameFairy. A run stopped that way is not run again: it would stop the
newer run in its turn.

Every job has a limit, five minutes, and `macos` 30 for the time a new
llama-server takes to build. Every job of CI that builds Go sets up through
`.github/actions/prepare`, ported from FrameFairy: Go, from the CI image
when it is the one `go.mod` names and otherwise the version the image
pins, kept in GitHub's cache on a Mac, Node at the version
`.node-version` names, from the CI image or kept in GitHub's cache by
that version, the modules Go downloaded, kept by `go.sum`, and what the job built, kept by
main's last run of that job that passed. A pull request starts from
there and builds and tests again only the packages it changed, and those
with a test that reads a file of the repository, since Go knows a file
by when it changed and a checkout makes every file new. At its end
`.github/actions/save` trims the build cache to what the job used and,
on main, saves it. `builds.yml` sets up the build Tim installs through
`prepare` too, so it is made with the Go and Node CI tested with, and
saves its own build cache on main, as in FrameFairy. `web` builds no Go
and sets Node up itself, the same way, since pulling the image would
take longer than the whole job. `go` keeps what golangci-lint found beside it, from
main's last run, untrimmed. `macos` runs
the test that moves the Exa key out of a keychain every time, because
the cache cannot see the Mac's keychain. On a pull request `macos` tests only
the Go packages that build or test differently on a Mac: a file for
darwin, by its name or its `//go:build` line, or a read of
`runtime.GOOS` or `runtime.GOARCH`. `speakertrail-release mac-packages`
finds them. A push to main tests every package there, so what no file
marks is still tried on a Mac after every merge (#81). So does a run
started by hand, Run workflow on the CI workflow's page on GitHub, on a
branch, before it is called ready when it touches what no file marks. `bridge`
runs as two jobs, each half the walk files, `make bridge-walks
WALK_SHARD=1/2` and `2/2`, since all of them ran past the limit of one.
One whose walks failed keeps their traces with the run, see
[Finding why a walk failed](INTERFACE.md#finding-why-a-walk-failed).

### The CI image

`go` and `bridge` run in a container, the CI image, ported from
FrameFairy: Ubuntu 24.04, the runners' own system, with GTK and WebKit,
which the app's window links on Linux, Go at the version `go.mod`
names, Node at the version `.node-version` names, and for `go` golangci-lint, for `bridge` Playwright's headless
shell of Chromium with its libraries and fonts. So neither job asks
Ubuntu's mirror for anything or downloads a browser. The mirror took 30
s to over three minutes to hand the packages over (#97), and on 3
December 2026 held `bridge` past its limit (#163), even with what apt
fetched kept in GitHub's cache, since apt still fetched it all again.
`internal/workflows` fails on any workflow step that runs apt, or
Playwright's `--with-deps`, which runs apt.

`docker/ci/Dockerfile` is the recipe, two images of one file on one
base: `checkers` with golangci-lint for `go` and osv-scanner for
`security.yml`, see [Keeping up](#keeping-up), and `walks` with Chromium
for `bridge`. `.github/workflows/ci-image.yml` keeps them in GitHub's
container registry, `ghcr.io/timmrkz/speakertrail-ci`, tagged by a sum
of the Dockerfile and the Playwright version `web/package-lock.json`
pins. The job `image` in `ci.yml` asks the registry whether the images
for that sum are there, in seconds, and builds and pushes them only when
one of the two changed. It runs only when `go` or `bridge` will, so it waits for `changes`, a
few seconds, where FrameFairy's waits for nothing: a change to the docs
alone still starts no job. A job
pulls its image from the registry, in one piece, from GitHub's own
network. The images it starts from are pinned by digest. Dependabot
moves Ubuntu's and Go's once a week, `.github/dependabot.yml`, which
builds the image again with that day's security fixes. Go's image names
the very Go of `go.mod` and `scripts/cloud-setup.sh`, so a pull request
that moves Go to a new patch fails `internal/workflows` until a session
moves the other two with it, and holds Ubuntu's back while it waits.
Node's moves by hand, with `.node-version`, since Dependabot cannot
change that file in the same pull request. `make lint` takes golangci-lint
from the image, `SPEAKERTRAIL_CI_TOOLS`, and in CI fails rather than
fetch a version the image lacks. Elsewhere it fetches it and checks it
against the SHA-256 the Makefile keeps for each machine, never against
the checksums file of the same release. `internal/workflows` fails when the
Makefile's golangci-lint, `go.mod`'s Go or `.node-version`'s Node and
the image's part. Node is in the image where FrameFairy's jobs take it
from the runner's tool cache: that holds only the newest Node 22, so
once a runner image moved past `.node-version`, every job would download
Node again. Elsewhere `prepare` keeps it in GitHub's cache by its
version, and `internal/workflows` fails on a setup of Node that does
not. Go's own caches stay caches,
since they change with every commit. The image is public, like the
repository, so the jobs pass no credentials for it and need no
permission to read packages.

Only the job `image` writes packages, and `internal/workflows` holds
every other job to that. It writes them on a pull request too, from
the branch's own copy of `ci-image.yml`, so that a pull request that
changes the image can build and test it. So any branch could push
another image under main's tag. Main does not run in it (Tim, 4
December 2026): on main the
job attests every image it builds, as `release-tool.yml` attests the
release tool, checks an image it finds for an attestation that says
main's `ci-image.yml` made it, and builds it again when none does. The
jobs pull the image by its digest, which a branch cannot move after the
check. A pull request takes whatever image is there, since only main's
results and caches count. So a pull request that changed the image has
main build it once more after the merge. `speakertrail-release
ci-image`, as main built and signed it, decides all this, with its tests
in `ciimage_test.go`, where FrameFairy's `ci-image.yml` takes any image
under its tag and works out the rest in shell. It costs the image job,
which `go` and `bridge` wait for, about 7 s a run to fetch and check the
release tool, about 23 s once after a change to the tool, which is then
built from the checkout, and on main about 10 s more for the two
attestations it checks. A check that fails for any reason, gh's own
failure too, has main build the image again, about two minutes, rather
than run in one it could not check. The attestation names the
image without its tag, and gh checks only the digest, so main would take
an image main built earlier under another tag. That is still main's own
content, at worst older tools, and is left so.
`macos` runs on GitHub's own Mac image, which no image of ours can
replace.

A push to main starts every job. Its last job, `CI passed`, says for all
of them but `macos` whether a pull request may go in, so main's branch
rule can require that one name, see Guarding main in
[UPDATES.md](UPDATES.md#guarding-main). It is skipped when nothing
failed, which GitHub counts as passed, so it costs no runner then and a
pull request of the docs alone waits on nothing. It runs, and fails, when
a job before it failed or was stopped. `macos` is left out because a Mac
is scarce, and a pull request that got none in 15 minutes would be held
up with nothing wrong in it. `internal/workflows` fails when it leaves
out any other job.

After a merge nobody waits on main's run. So one that fails opens an
issue, `CI failed on main`, through `tell.yml`, see [Keeping
up](#keeping-up). Two pull requests, each green alone, left main with a
test that did not compile on 9 December 2026, and nothing said so for
three days.

When GitHub has no Mac for main's `macos` in 15 minutes, it cancels the
job and calls the run failed. 8 of main's 15 red runs of December 2026
were that. No issue is opened for one, since there is nothing to fix.
`night.yml` asks twice a night whether main's newest run got its Mac, and
runs the job again when it did not, `speakertrail-release mac-again`. At
night, because a shortage lasts hours: of the 6 tries again in December
2026, the five within ten hours got none, and the one after 22 hours did.
When the tests then fail, that run opens the issue.

A Go test that read
a file of `web/` or of the docs would not run on the pull request that
changes it, so none does: a file of `web/` a Go test needs goes in
`goread`, and so does the file that keeps the folder `web/embed.go`
embeds. `internal/workflows` reads every Go test and `web/embed.go` and
holds them to that.

## Keeping up

What the app is made of and did not write is watched, ported from
FrameFairy's Keeping up (Tim, 4 December 2026).

- **Dependabot**, `.github/dependabot.yml`, opens a pull request once a
  week when a Go module, a package of the interface, an action, ours in
  `.github/actions/` included, or an image the CI image starts from has
  a newer version, all but Node's, which moves with `.node-version` by
  hand. Ubuntu stays on 24.04, the runners' own system, and
  takes only its newer builds. A new version waits seven days before
  Dependabot takes it, `cooldown` on every ecosystem, so a hijacked
  release is usually found and pulled by then. GitHub's own wait is
  three days. Dependabot alerts are on in the repository's settings, so
  GitHub tells Tim of a known flaw in a dependency, and Dependabot
  security updates are off, where FrameFairy has both on: the app runs
  only on Tim's Mac, so a fix can wait the week like any other update,
  and a security update would skip the week, and with it the wait that
  catches a hijacked release (Tim, 4 December 2026). Minor and patch versions
  come together, one pull request for the Go modules and one for the
  interface, and a new major version comes in a pull request of its own,
  so a major that breaks the build holds back nothing else. The Go
  modules include the ones `go.mod` marks indirect, `allow:
  dependency-type: all`, because Dependabot leaves those alone
  otherwise. The actions come in one pull request, majors included.
  Every action is pinned to a commit, because a tag can be moved to
  other code and a commit cannot, and the comment beside it names the
  full version that commit is, `# v7.0.2` and never `# v7`. Dependabot
  moves the comment with the commit. Wails comes in a pull request of
  its own, the Go module and `@wailsio/runtime` together, through one
  group that spans Go and npm, because the two must be the same
  version, and only the window on the Mac would show it when they are
  not. `internal/workflows` fails when they differ. A new Wails may
  write `web/bindings` differently, so its pull request fails
  `TestTheBindingsAreWhatWailsMakes` in CI until a session runs `make
  unit`, which writes them anew, and pushes them to it. The tool's own
  modules, which `go.mod` lists for `wails3`, move with the other Go
  modules. The speech library's Go module is left out, because it moves
  with the checksums `carry.go` pins. TypeScript stays below 7 until
  svelte-check accepts 7. Playwright moves by hand, with
  `scripts/cloud-setup.sh`, once cloud sessions carry the Chromium it
  wants, since they cannot download one and the walks stop without it.
  Nothing it moves but the actions lies under
  `.github/`, because GitHub refuses its pull request for a file there
  from any other ecosystem. `internal/workflows` fails when an ecosystem waits less
  than a week, an action is not pinned so, an action of ours is not
  read, the indirect modules or one half of Wails are left out, or a
  directory under `.github/` is. CI tests and builds what Dependabot
  opens like any pull request, but its build is neither signed nor
  offered on Updates, because it brings in code of strangers nobody has
  read yet, see What happens on a push in
  [UPDATES.md](UPDATES.md#what-happens-on-a-push).
- **No install scripts.** `web/.npmrc` says `ignore-scripts=true`, so no
  package of the interface runs code of its own while it is installed,
  in make, in CI or by hand. A hijacked release that runs on install is
  how the npm worms of 2026 spread, and it would run on Tim's Mac and in
  a session that can push before anybody had read it. None of our
  packages needs its script. `npm run` still runs the scripts in
  `package.json`, only their `pre` and `post` steps are skipped.
  `internal/workflows` fails when the setting is gone.
- **govulncheck**, **npm audit** and **osv-scanner**,
  `.github/workflows/security.yml`, ported from FrameFairy, on every pull
  request that changes the Go modules, the interface's packages or the CI
  image, whose Go they are scanned with, and on main every Monday, since a
  scan made once is out of date the week after. Any of them failing is a
  red check. govulncheck reports only what the code really calls, so a
  module that is listed and never compiled in, of which Wails brings
  several, is not a finding. It reads the Linux build, so what only a Mac
  builds, our `_darwin.go` files and Wails' Mac window among it, is not
  scanned yet, #240, and Dependabot's alerts, which go by `go.mod` alone,
  are what tells of a flaw there. npm audit runs through audit-ci, one of the
  interface's own packages, so `web/package-lock.json` locks it with
  everything it brings and Dependabot keeps it current like the rest. It
  fails on every warning, low ones too, in what ships and in the build
  tools, but for those `web/audit-ci.jsonc` lets through by number and by
  the path they come in on, each with why. That is for a warning with no
  fix yet in a tool that never ships, and Tim's yes. A warning that has a
  fix the package bringing it does not accept yet is fixed instead, by
  pinning the fixed version in `overrides` in `web/package.json`, and the
  pin is taken out once that package accepts the fix. osv-scanner reads
  both lock files, and `speakertrail-release malicious` fails only on a
  package known to be malicious, a MAL entry in OSV's database, which the
  other two do not read. It fails too when a lock file was not read, so a
  scan that did not happen never passes as clean. osv-scanner's version is
  pinned in the CI image with the sha256 of its release, and
  `internal/workflows` fails when the image and `security.yml` name two.
- **A run on main that fails tells of itself,** the weekly scan, the
  night's and CI's after a merge. No pull request waits on
  it, so `.github/workflows/tell.yml` has `speakertrail-release failed`
  open an issue, like `Security failed on main`, with the run and the jobs that
  failed, or add the run to the one that is open. Only the fix closes it.
  `internal/workflows` fails on `ci.yml` or a workflow with a schedule and no such
  job, but for `publish.yml`, which marks the commit it could not publish
  and tries again half an hour later.
- **Not ported yet** from FrameFairy, #240: its watcher for what
  Dependabot cannot move, Node, the speech library, llama.cpp and the
  checkers CI fetches, and zizmor, which checks the workflows, in `make
  lint`.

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

Dictate records the microphone itself, with an audio queue of Apple's
AudioToolbox, in `microphone.go`, `microphone_darwin.go` and
`microphone_darwin.c` in `cmd/speakertrail-app`, about 450 lines with
their comments, mono 32-bit floats at the speech model's 16 kHz. Its
start and stop sounds play through audio queues of their own, once the
microphone hears the room, see `chime.go`, as FrameFairy plays them
through miniaudio. The queue says for the log the rate the microphone
runs at, 48 kHz for the Mac's own and 16 or 24 kHz for headphones, never
its name. A framework the app links is allowed by main's release tool,
which signs every build, so a new one, like CoreAudio, needs a pull
request of its own first. It
replaced malgo and the 96,000 lines of miniaudio under it, which nobody
here had read, issue #177. What it does in Go alone is tested on Linux.
On CI's Mac the tests make real queues and never start one, so they
record nothing, and skip when the runner came up without its virtual
input device, actions/runner-images #13668. Starting one and recording
are tried by hand. Away from a Mac nothing records, and the tests put in
a microphone of their own.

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
GitHub's Intel Mac, `macos-26-intel`, since GitHub's Apple silicon Macs
kept builds waiting 5 to 15 minutes from 30 November 2026, see
[UPDATES.md](UPDATES.md). Nothing in the build runs what it built, except
llama-server's `--version` for the note beside it, which says nothing
there. Its Xcode 26 links the app against the macOS 26 SDK, so on macOS
26 the window takes macOS 26's look, its title bar, corners, menus and
panels, which an app linked against an older SDK does not get. The
page's own controls are drawn by the page and do not change. Until #178
the build ran on `macos-15-intel`, whose Xcode 16 linked it against the
macOS 15 SDK. CI's `macos` job runs on `macos-26`, Apple silicon, with
Xcode 26 too, so it builds against the SDK the app ships with. A
llama-server is built by whichever of the two misses the cache first,
with Xcode 26 on either.
`speakertrail-release bundle` refuses a program, llama-server
or library in the bundle that is not for Apple silicon alone. The two
caches are named by the app's processor, `ARM64`, so CI's `macos` job on
Apple silicon and the build share them.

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
