# Updates

Speaker Trail lives in `/Applications` and updates itself. Every push to
main and to an open pull request builds the app on GitHub. The app's
Updates page lists main and the open pull requests, by what they are,
Branch main and PR #44, as FrameFairy's does. Pick one, and the app
downloads its newest build by itself. How updates work is behind the
info mark beside the list. **Relaunch** restarts the app into
it, and if the app is quit instead, the build goes in on the way out,
except when Restore quits it, see [backup.md](backup.md#restore). No
terminal, no `git pull`, no `make run`.

The sidebar names the channel the app runs, Branch main or PR #44, and
its version waits in the title and on the Updates page.

It is FrameFairy's update mechanism, ported, with what The Ether Times
made of it since, see
[the decision record](decisions/2026-12-23-updates-that-get-round-github.md). FrameFairy's
`docs/UPDATES.md` has the history of every decision behind it.

## Installing it the first time

Once, on the Mac, in a checkout of this repository:

1. `make update-key`. It makes the key builds are signed with. The
   private half goes on the clipboard, the public half into
   `cmd/speakertrail-app/update-key.txt`, and both are printed.
2. On GitHub, in the repository's **Settings, Environments**, make an
   environment called `updates`. Under **Deployment branches and tags**
   choose **Selected branches and tags** and add `main`, so no other
   branch can enter it. Add an **environment secret** called
   `SPEAKERTRAIL_UPDATE_KEY` and paste the private half. Paste it into the
   password manager too. Nowhere else, never into a chat.
3. Give the public half to Claude, who commits it. It is not a secret.
4. Once that is merged: `git pull && make install`. The app is now in
   `/Applications` and opens from Spotlight.
5. Open **Updates** in the app and pick main or a pull request.

A build made on the Mac with `make` follows nothing until a channel is
picked. From then on every build comes from GitHub, or from this Mac once
the icon beside Check is turned, see [Built on this
Mac](#built-on-this-mac).

## What happens on a push

1. `.github/workflows/builds.yml` builds the app on a macOS runner, for
   the push's channel: `main`, or `pr-9` for the open pull request of the
   branch pushed. A branch with no open pull request builds nothing, so
   opening or reopening a pull request builds it too: its branch is
   pushed before it is opened, and a pull request of that one push had
   no build and was not on the Updates page, as #93 was. A push builds
   only for a pull request open before it, and one opened at or after
   the push is built by its opening, so a commit is built once,
   `speakertrail-release build-plan`, which also names the build by its
   version, read from GitHub at the commit built. A pull request opened in conflict with
   main, and a second commit pushed in the same second as the opening,
   wait for the next push. A
   commit that only changes the docs against the build there is gets no
   build of its own and starts no Mac, `speakertrail-release
   needs-build`, asked on Linux. A pull request with no build yet is
   compared with main where it leaves it, whose app main's builds carry,
   so one that only changes the docs gets no build, and Updates says
   there is none. The build leaves a zip
   and nothing else. It gets no secret, because a branch runs its own
   copy of this file.
2. `.github/workflows/publish.yml` runs from main whenever a build starts
   or ends, whatever branch was built, and twice an hour by itself. Every
   step is one command of `cmd/speakertrail-release`, which makes each
   decision in Go, with tests, and asks GitHub's REST API itself, as
   FrameFairy's does.

   A pull request Dependabot opened is built and never published. What it
   brings in is a stranger's new code, and publishing would sign it with
   Tim's Developer ID and offer it on Updates before anybody has read it.
   Updates lists it as having no build. It goes out as main once it is
   merged, and can be tried before that [built on this
   Mac](#built-on-this-mac).

   Each run looks at every other channel, main and each open pull request, and
   publishes the newest finished build of each that is not up yet,
   whatever started the run. So a build whose event GitHub dropped, or
   whose publish failed half way, is published by the next one.
   `publish-waiting` names the channels, on Linux, so a run with nothing
   to do starts no Mac, and each channel gets a job of its own. That job
   asks once more, `publish-next`, once it has the channel's queue and a
   Mac, and takes the newest build there is then. A channel whose job
   still waits for a Mac is given no second one. It works out the
   channel, commit and version from GitHub's own record of the runs of
   `builds.yml`, by a push or a pull request of this repository, and
   leaves out a commit that is not in the history of main or of the pull
   request it is for. main's builds are only those of a push: a pull
   request opened from main into another branch runs that branch's
   `builds.yml`, and GitHub still says the run is of main.

   The job checks
   what the app links and asks for with `cmd/speakertrail-release check`,
   in a step that has no key and no token, reads what the release holds now with
   `release-now`, and signs the app again with Tim's
   Developer ID and the hardened runtime, see
   [The Developer ID](#the-developer-id). A library whose code did not
   change keeps the bytes it was signed with in an earlier build, so it
   is the same file and needs no new piece or patch, see
   [Signed once](#signed-once). `speakertrail-release pack`
   writes the build again in parts, see What an update downloads below.
   `sign` signs the zip and the stored zip with the key from the
   environment `updates`, and signs when the build was made, see
   [No step back](#no-step-back). An entry already there that was made
   later stays, and this build is not published. `publish` uploads the
   pieces the release does not hold yet to the pre-release `dev`, then
   the zip, the stored zip packed and its parts, then its entry, which
   takes the old one's place only once it is up whole. The
   commit that was built gets the status **Ready to update to** on the
   pull request, and only then do the patches it lacks go up. An app that
   updates before they are there takes the piece of each file whose
   patch is missing.

   A build that is not published says why in that status,
   `not-published`. What `check`, `harden`, `pack` or `sign` refused is a
   **failure**, by the reason they kept with `-refusal`, and stands until
   the next push. Any other step that failed, a request GitHub answered
   502 or a time stamp Apple did not give, is an **error**, and a later
   run tries it again by itself, three times in all. A build run again on
   GitHub counts from nothing. When what failed came after the entry, the
   build is up and the status says so. To try a build again that was left alone,
   on GitHub choose **Actions, Publish builds, Run workflow** and tick
   the box.

   The publish waits for a Mac on GitHub, 5 to 15 minutes on
   GitHub's Apple silicon Macs since 30 November 2026. So the publish
   runs on an Intel Mac, `macos-26-intel`, GitHub's newest. The first
   three publishes on an Intel Mac waited 16, 85 and 287 s for one, see
   the record of #130, and 47 of 48 on 4 December under 2 minutes.
   Nothing in it runs the app, and Apple's tools sign and check programs
   for Apple silicon on either. The build runs on an Intel Mac too,
   `macos-26-intel`, and makes the app for Apple silicon, see
   [BUILD.md](BUILD.md#the-language-model). CI's `macos` job stays on
   Apple silicon, since it runs the tests it builds.
3. `speakertrail-release channels` writes the channel list again from every
   entry, to the older of its two copies in `dev`, `channels-a.json` and
   `channels-b.json`, so the newer one is there the whole time. An entry
   without its claim or its signed time is left out. A pull
   request that closed leaves the list. Of the newest two hundred that are
   not open any more, the list names those merged as `merged` and those
   closed without a merge as `closed`. A newer commit whose build failed
   or was cancelled is not said to be on its way, `newest`, but as
   `unbuilt`, and Updates says **The newest commit did not build**, with
   a warning dot in the sidebar, rather than Up to date. The next push,
   or running the build again on GitHub, takes it away. A newer commit
   whose build ended well and waits for a Mac to sign and publish it
   carries when its build ended, `newestBuilt`, and Updates says **A
   newer commit is being signed**, built at 16:21, 15 min ago, rather
   than being built (#162). The list is written for that once a build
   waits, by the job `signing` beside `publish`. An open pull request
   with no build is in the list as `waiting`, with the same two, so
   Updates shows it as being built or as not built. One that only changes
   the docs, or that Dependabot opened, has neither, and Updates says it
   gets no build. It then removes, half an hour after
   they went up, the zips and
   packed zips no entry points at, the parts of every build that is
   neither listed nor one of the newest three that left the list, the
   pieces no remaining parts name, and the patches no listed build's
   parts name. A build that left the list is patched from, never updated
   to, so its pieces stay and its patches go. The list job runs after
   every build, also one whose publish failed, so a full release always
   makes room again. It and the job that writes the list as a build
   starts both cancel a publish that has waited half an hour to enter
   the environment, `unstick`.

GitHub lets a release hold 1,000 files, and refuses an upload past them.
A build has at most sixty patches, fewer once `dev` holds more than 740
files and none from 800. The patches go up after
the entry, which may fail: a patch that cannot be uploaded costs the app
that file's piece, never the build its place on Updates.

A build takes a few minutes after the push. A version reads like
`0.1.0-pr9.e808a87`: the app's version, the channel and the commit.

## What an update downloads

Only what changed, and of a file that changed, only the difference.

- **The programs ship lean.** The app program is built without its
  debug information and without the commit Go stamps in, `-s -w
  -buildvcs=false`, and the speech libraries lose their local symbols,
  `strip -x` in `speakertrail-release carry-libs`. A build whose code did not
  change then has the same bytes as the one before.
- **Each file is a piece.** `pack` writes the build again as a zip that
  stores its files as they are, and beside it its parts: that zip in
  order, as its few bytes of headers and each file named by its SHA-256.
  Each file is published once, packed with zstd, as a piece named by its
  SHA-256, whichever build holds it.
- **A changed file is a patch.** For each file that changed, `pack` also
  makes a patch, with bsdiff, against the same file of the builds an app
  may run, picked in `cmd/speakertrail-release/release.go`: every build
  the channel list holds, and the
  newest three that left it, such as the last build of a pull request
  just merged. The parts name each patch by the SHA-256 of the file it
  starts from. A patch is kept only where it weighs less than the piece.
  A build has at most sixty: first from the channel's build before it,
  then from main's, then from the newest of the rest, since the app
  that updates most likely runs one of those. No patch is begun after 90
  seconds, and none is made of a file over 64 MB, so a build that changes
  everything is not held up by them. A build older than the one running was published before it, so
  picking it takes the piece.
- **The app puts the build together.** It writes the stored zip from the
  files it already has with the same bytes, a file made from its own and
  a patch where there is a patch from it, and a downloaded piece for the
  rest, `internal/updates/assemble.go`. It applies a patch with code of
  its own, `patch.go`, and checks what it makes against the file's
  SHA-256. Wails' updater then checks the whole zip against its signature
  as it checks any.
- **The parts say what the release holds.** The same file packed by a
  newer zstd is another size, and the app refuses a piece of another size
  than the parts say. So `publish` writes the size of the piece that is
  there into them, not of the one it made.
- **What can go wrong costs time, never the update.** A patch that cannot
  make its file costs that file's piece. When the parts do not work, a
  piece is gone, or what the app lacks weighs more than the stored zip
  packed with zstd, as for an app built on the Mac, the app downloads
  that packed zip instead, `whole.go`. The deflated zip stays at its
  address, signed as before, for the apps from before parts.

What that weighs, measured once on the cloud machine: on main's build of
20 November and #38's, their programs stripped with `llvm-strip` the way
the build now strips them, and for the 605 lines, on Linux builds made at
both commits, because `dev` keeps only the newest Mac build of each
channel. A size packed the same way is the same every time.

| What changed | today (MB) | after (MB) | change |
| --- | ---: | ---: | --- |
| nothing in the app, a docs or release tool change | 19.9 | 0.002 | 100 % smaller |
| a pull request of 605 lines of Go and interface | 19.9 | 0.24 | 99 % smaller |
| a new feature of thousands of lines | 19.9 | 0.79 | 96 % smaller |
| a build no patch starts from: the app program's piece | 19.9 | 4.7 | 76 % smaller |
| an app built on the Mac: the packed zip | 19.9 | 11.5 | 42 % smaller |

The kept build in `~/Library/Caches/Speaker Trail/builds` is the stored
zip, about 34 MB. The first update after this arrived is still the whole
zip, and the first build published after it has no patches yet, since no
build on `dev` had parts to patch against. See
[the decision record](decisions/2026-11-20-an-update-downloads-only-what-changed.md).

## Built on this Mac

The button on Updates has two halves. The words do the work, **Check**,
and the icon at its end turns where a newer build comes from: a download
from GitHub, or a build made on this Mac. A click turns it, another turns
it back, and the app keeps the choice. It is there for when GitHub's
Actions or its API are down or slow, or when a build is wanted sooner
than GitHub makes it.

Turned to this Mac, all else stays as it is. The app looks every minute,
gets the channel's newest commit by itself, holds the build ready and
offers Relaunch. What differs, `cmd/speakertrail-app/building.go` and
`internal/updates/build`:

- **It asks git, never GitHub's API.** `git ls-remote` names the newest
  commit of every branch and every pull request. The channel list is read
  beside it, for the titles and for which pull requests ended. With the
  list gone, a pull request is listed by its number.
- **Only our own pull requests are built:** those whose newest commit a
  branch of the repository is at. Only who may push there can put one
  there, so a fork's is never built. It is asked on every look.
- **The build is `make app`,** as GitHub's is, in a copy of the code in
  `~/Library/Caches/Speaker Trail/source`, on low priority. The first one
  builds llama-server too and takes minutes. Later ones build what
  changed. The page says which step it is at, how long it has run and,
  from the second on, about how long is left. Turning back to GitHub or
  picking another channel stops it.
- **The Mac has to have the tools:** Xcode's command line tools, Go,
  Node.js and CMake, which `make` installed for the first build. Without
  them the icon is not there.
- **Go brings the version the commit names.** `go.mod` names Go to the
  patch, and the Go on the Mac may be older. Go then fetches that one
  from its own server, checks it against Go's public checksums and keeps
  it with the modules, `GOTOOLCHAIN=auto`, some 76 MB to fetch and 250 MB
  on the disk for each. The Go from Homebrew stays as it is. Node.js has
  to be 22.12 or newer, and the page says so when it is not.
- **Turn it on once while GitHub is well.** The first build gets
  llama.cpp, the speech library and the packages from the internet, most
  of them from GitHub. They stay in the copy and the caches, so later
  builds need only git's own server, unless a commit raises one of them.
- **A commit that does not arrive is tried again** on the next look, and
  the page says so until it does. One
  that arrives and does not build is built again only by Check.
- **Its version ends in `-here`,** and Updates says it was built on this
  Mac.

A build made here does not pass through the update key, the check of what
a build may reach or the Developer ID. It is trusted because this Mac
made it, from a commit that only who may push to the repository can put
there. It runs that commit's build scripts on the Mac, as `make run` in a
checkout does, with none of the app's environment but what names the home
folder and the language. It is signed ad hoc, so macOS may ask for the
microphone again after it, and once more for the next build from GitHub.

Turned back to GitHub, the app takes GitHub's build of the same commit,
which carries the Developer ID, or of the channel's newest. When GitHub
builds nothing of the newest, because it changes only the docs, the app
takes its newest build all the same, when the signed time says that one
was made after the build here. It never takes an older one: what the
channel list leaves out is no answer, since GitHub may not have said it. A build made here goes through the same
trial as any other, see [A build that does not
start](#a-build-that-does-not-start), and one that did not start is not
made again by itself. See
[the decision record](decisions/2026-12-23-updates-that-get-round-github.md).

## What the app does

`cmd/speakertrail-app/updates.go` and `internal/updates`:

- It reads the channel list when it starts, when a channel is picked and
  every minute, every twenty seconds while a newer commit is being
  built or signed.
- When the channel followed has a build that is not the one running, it
  puts it together from its own files, patches and pieces into
  `~/Library/Caches/Speaker Trail/builds`, see What an update downloads,
  checks the signature against the public half built into it, and has it
  ready. The app's log says what each update kept, patched and fetched.
- Since Wails v3.1.0, Wails unpacks the build that is ready into a
  folder `wails-update-…` beside the app, in `/Applications`, so putting
  it in place is a rename on one disk. FrameFairy does the same. The
  folder stays until the build goes in on Relaunch or quit, or a newer
  build takes its place. One the app left behind, because it ended
  before the build went in, it removes when it next starts, once it is a
  day old, as it does in the temporary folder, where Wails unpacked
  before.
- **Relaunch** waits while a run goes, so a run is never stopped half
  way. The engine refuses a new run while the app relaunches.
- **Relaunch** and quitting with a build ready start the app's own
  program once more, as a step of its own: it waits for the app to quit,
  checks the new build loads, keeps the build before, puts the new one
  in place, and on Relaunch opens it. Started so, `main` does that step
  before anything of the app: it opens no log and no app's file and
  loads no language model. Wails' own helper is not used, see
  [A build that does not start](#a-build-that-does-not-start).
- A pull request that was merged shows as merged, in amber, and one
  closed without a merge as closed, in red. One the list says neither of
  shows as not open, in amber. Nothing downloads until another channel is
  picked.
- What it picked is in `updates.json`, in the app's folder beside
  `speakertrail.json`.

### A build that does not start

`cmd/speakertrail-app/trial.go`. Before the step moves anything, it
starts the new build's program once, told only to be loaded and to end.
A library macOS refuses ends a program before any of our code runs, so
only the build before can see it. When it does not load, the app stays
as it was.

Then the step keeps the build before and a copy of `speakertrail.json`,
`profile-texts.json` and `judgements.json` in `update-before` in the
app's folder, with `kept-files.json`, the list of the files it looked
for, and
the new build is on trial, in `update-before/trial.json`. It says it
started the first time the interface asks where updates stand, and the
build before and the copies go.

- On **Relaunch** the step opens the new build and waits a minute for
  it. When it does not say it started, the step ends it, puts the build
  before and the app's files back as they were, and opens it.
- A build put in **on quit** is opened later, with nobody waiting, so
  each of its starts counts itself. Its third start, after two that did
  not say they started, puts the build before and the files back the
  same way, and opens it.

The files go back with the build, because a build without
`internal/unknown` (#243) drops the fields it does not know when it
writes, and any build refuses a file of a newer `store.Version`. A build
that has it writes them back as they are, so trying a pull request that
lacks a field of main's loses nothing. A pull request is built as its
branch is, not merged with main, so an open one has it only once main is
merged into it. Only the files on that list go back, and one it had none
of is removed. A build before without the list looked for the
first two alone, so `judgements.json` stays as the build on trial left
it, rather than lose every judgement. A build that did not start is written down in
`update-failed.json`, and the app never takes it again by itself. Check
and a pick of its channel do, since they ask for it.
Updates says **The newest build did not start**, with the build before
running, and the next build of the channel goes in as usual.

### No step back

Each entry carries `made`, when the run that built it was started, and
`order`, an Ed25519 signature over that time with what the claim says.
A run started again keeps the time of its first start, so a rerun of an
old commit is never newer than what came after it. The app keeps the
newest time it took of each channel in `update-order.json` beside
`updates.json`, and refuses a build of that channel made before it, and
any build without a signed time. So whoever can write
the release cannot put back an older entry, signed as it was then, with
a bug fixed since. Going back is picking main or another pull request,
never an older build of the same channel.

Where things stand reaches the interface the way it does in FrameFairy:
the app sends it as the Wails event `updates` every time it changes, and
the Updates page and the sidebar's dot show what it last sent. The
interface calls `Updates` only when the workspace starts, when the
Updates page opens, and after a pick the app refused. Unlike FrameFairy,
the app also says what that means (Tim, 7 December 2026, #109):
`UpdateState` carries `standing`, the line under the build with its
`mark`, `head` and `more`, `waiting` for `more` while a run goes, and the
sidebar's `dot`, and names the channels, `label` on each, `following`
with `followingLabel`, and `tone`, the colour of the list. Only how long
ago `standing.built` and `standing.checked` were is said by the window,
since it goes on changing, see `cmd/speakertrail-app/updatestanding.go`.
A click is sent as a call, and Check and a pick are answered with
where things stand, looking or, for a pull request gone, gone. Check
says Checking with its beam until that answer. Every state carries
`seq`, higher than the one before, so the window keeps the newer of an
answer and an event:

| Call | What it does |
| --- | --- |
| `Updates()` | where things stand, see `UpdateState` |
| `CheckForUpdates()` | looks for a newer build now, and answers where things stand |
| `FollowChannel('pr-9')` | follows a channel |
| `SetUpdateMode('build')` | gets newer builds by building them on this Mac, `''` by downloading them, and looks at once |
| `RestartToUpdate()` | quits into the build that is ready, refused while a run goes |
| `OpenCommit()` | opens the running build's commit on GitHub |

## The key

An Ed25519 pair, made once with `make update-key`. The private half lives
only in the GitHub environment `updates`, which only main can enter, and in
the password manager. The public half is in the repository and built into
the app, which is how the app checks a download without asking anybody.

Losing the private half costs a new pair and one `make install` by hand.
`make update-key` refuses to replace a key that is there, because every
build made with the old one trusts only the old one.

## The Developer ID

Every build Tim updates to is signed with his Developer ID and Apple's
hardened runtime, by `speakertrail-release harden` in `publish.yml`,
see `cmd/speakertrail-release/devid.go`. The
hardened runtime keeps other programs from putting their own code into
the app: macOS ignores the `DYLD_` settings it is started with, refuses
debuggers, and loads only libraries signed by Apple or by the same
developer. The app is signed as entitled to the microphone and nothing
else, `build/entitlements.plist`, because under the hardened runtime an
app without it hears only silence. macOS still asks Tim the first time.

A Developer ID also makes every build the same app to macOS. A build
signed ad hoc looks like a new app after each update, so macOS may ask
for the microphone again. The Exa key is no longer in the keychain, so
no update asks for it, see The first start in [BUILD.md](BUILD.md).

Builds made on the Mac with `make run` stay signed ad hoc, without the
hardened runtime, like Xcode's Sign to Run Locally. Under it an app signed
ad hoc may load no library but Apple's, and Dictate's speech library is
not Apple's.

Until `build/team-id.txt` names Tim's team, builds go out signed ad hoc,
as they are made, and the run says so. Once it does, a build is published
only when it is signed with that team's Developer ID, and a missing secret
fails the run on main and on the commit, never quietly. To set it up once:

1. Join the [Apple Developer Program](https://developer.apple.com/programs/enroll/)
   as an individual. It costs 99 € a year, and Apple may take a day or
   two to confirm it.
2. On the Mac, in **Keychain Access**, choose **Keychain Access,
   Certificate Assistant, Request a Certificate From a Certificate
   Authority**. Enter your email address, choose **Saved to disk**, and
   save the file.
3. In [Certificates](https://developer.apple.com/account/resources/certificates/add),
   choose **Developer ID Application**, upload that file, download the
   certificate and double-click it. It shows in Keychain Access under
   **My Certificates**, with the private key made in step 2 under it.
   Keychain Access may call it not trusted, since a Mac without Xcode
   lacks Apple's certificate between it and Apple's root. That changes
   nothing here, because `harden` fetches that one from Apple. Make it
   for Speaker Trail alone, and FrameFairy its own later, so either can
   be revoked without the other. Apple allows five. Both are still the
   same team to macOS, which trusts code by its team and what it is
   signed as, not by its certificate, see below.
4. In Keychain Access, right-click the certificate, **Export**, and save
   it as `developer-id.p12` on the Desktop with a new password. The file
   holds the private key too, which Apple cannot give out again, so it is
   the backup. Put it and its password in the password manager.
5. In Terminal, `base64 -i ~/Desktop/developer-id.p12 | pbcopy` puts the
   certificate on the clipboard as text.
6. On GitHub, in the environment `updates`, add two **environment
   secrets**: `SPEAKERTRAIL_DEVELOPER_ID` with the clipboard, and
   `SPEAKERTRAIL_DEVELOPER_ID_PASSWORD` with the password. Then delete
   `developer-id.p12` from the Desktop.
7. Give Claude the team ID, ten letters and digits under **Membership
   details** in the [account](https://developer.apple.com/account). Claude
   commits it in `build/team-id.txt`. It is not a secret: every app the
   team signs carries it.

The next build after that is signed with it. From then on
`speakertrail-release sign -team` refuses a build in which any program is
signed ad hoc, without the hardened runtime, or by another team, or
whose app is signed as anything but `com.speakertrail.app`, or any other
program or library as anything but its part of it.

Every build of a pull request, but for Dependabot's, is signed with the
Developer ID too, so Tim can try it. Its zip comes from the pull request's branch and is
unpacked on the Mac that holds the certificate, so `harden` trusts
nothing in it:

- It unpacks the zip itself, after `check` read it, and only files and
  folders inside `Speaker Trail.app`. A link, or a name that leads out of
  the .app, stops it before anything is written.
- It runs only `security`, `codesign` and `ditto`, from `/usr/bin`,
  never a program found through `PATH`.
- It reads both secrets once and takes them out of its environment, so
  no program it starts sees them. The release tool is put on the path
  once, in a step before, without them, by
  `.github/actions/release-tool`. It is main's build of the tool, made by
  `.github/workflows/release-tool.yml` without the Go cache, which builds
  of third-party code write too, and signed there with a build
  attestation. The action runs it only when the attestation says main's
  `release-tool.yml` made it on GitHub's own runner, and only when the
  key the tool carries, a hash over what it is built from, is the key of
  the checkout's code, see `cmd/speakertrail-release/self.go`. Otherwise,
  right after a change to the tool, it builds the tool there without the
  cache, as every such job did before. `release-tool.yml` asks on each
  push to main and builds and signs a new one when it no longer fits. It
  is a workflow of its own, so a tool that fails to build never holds
  back main's build of the app. Every step that holds a key runs that one program, so
  `go` and its compiler never see either key. The key goes
  into a keychain made for the run, marked so it cannot be exported
  again, and the keychain is deleted at the end, also when signing
  fails.
- It takes Apple's certificate between the Developer ID and Apple's root
  only when it is signed by the Apple Root CA that macOS itself ships.
- It signs the app as `com.speakertrail.app`, whatever its `Info.plist`
  says, and each program and library in it as a part of it, by its
  file name, like `com.speakertrail.app.llama-server`, whatever an
  `Info.plist` built into it says. macOS gives code of the team the
  microphone and the keychain items of the app it is signed as, so no
  build, and nothing in one, can be signed as another of Tim's apps.
- It refuses a build with a program anywhere but `Contents/MacOS` and
  the libraries of `Contents/Frameworks`, which it signs itself. Such a
  program would keep the signature the branch gave it.
- A part for which Apple's time-stamp server gave no time stamp is signed
  once more. Missed twice, the build is published again by a later run.
- Once signed, codesign checks every program and the app against
  Apple's certificate of Tim's team, not only the team the signature
  names, which is a string.

If a build signed this way does not load, it never goes in, and one
that loads and then does not start is undone, see
[A build that does not start](#a-build-that-does-not-start). If both
fail, `make install` in a checkout puts a build made on the Mac back in
`/Applications`, and Updates works again from there. Removing
`build/team-id.txt` on main sends builds out signed ad hoc again.

The certificate runs out on the date Keychain Access shows, Tim's first
on 21 December 2027. A new one is made with steps 2 to 6. Every signature
carries Apple's time stamp, so a build signed before then stays good
after.

### Signed once

codesign puts the time of signing and Apple's time stamp into every
signature, so a library signed again is a new file, though its code is
the same. Until 27 November 2026 four of the five files of every build
were new for that alone, #128. So `speakertrail-release signed-before`,
in a step without any secret, downloads each library and program of the
builds the release holds, main's first, two of each at most. `harden`
signs every one afresh as before, then puts an earlier copy in its
place when the two are the same signed code: the same bytes up to the
signature, the same code directory, requirements and entitlements, and
the same certificates in the CMS. The code directory does not cover
the certificate, so a library signed before the certificate was renewed
or revoked is never kept. The app is sealed after that, around what was
kept, and codesign checks every file against Tim's team as it does any.
A copy that is not the same in every way is not kept, see
`cmd/speakertrail-release/kept.go`. The app's own program is always
signed afresh: its signature binds the `Info.plist`, which names the
version.

The builds are not notarised. Notarising is what lets a downloaded app
open past Gatekeeper on any Mac. The app downloads its updates itself,
and macOS asks Gatekeeper only of files a browser or mail marks as
downloaded, so nothing here needs it.

## Guarding main

The key is only as safe as main, because whatever reaches main runs with
it. Two settings guard main, in the repository's **Settings, Rules,
Rulesets**. Tim sets them once:

- A branch ruleset for `main`: **Restrict deletions**, **Block force
  pushes**, **Require a pull request before merging** and **Require
  status checks to pass** with the check `CI passed`, see CI in
  [BUILD.md](BUILD.md#ci). **Require branches to be up to date before
  merging** stays off: 38 of the 69 merges from 1 to 24 December 2026
  were behind main and would have needed main merged in, CI and a build
  again, and one pair clashed. A clash is told by an issue instead.
- A tag ruleset for every tag, `~ALL`: **Restrict creations**, with Tim
  as the only one allowed past it, in **Bypass list**.

publish.yml already refuses a build whose commit is not in main's
history or its pull request's, so these are a second wall, not the
first.

## What is never signed

`speakertrail-release check` reads every file in the zip, and `sign`
reads it all again before it signs, see
`cmd/speakertrail-release/inputs.go`. They refuse a build that links a
library not on its list, in any of the ways a program can link one, has
a program that sets where macOS's loader looks, or that looks for the
libraries it links as `@rpath` anywhere but inside the .app, holds a
link, has a file that names what taps keys, in any of the ways AppKit
and Carbon offer too, records the screen, opens
the camera or asks for administrator rights, has a file that looks like
a program and cannot be read as one, unpacks to more than 1 GB, has a
file outside `Speaker Trail.app`, has an `Info.plist` that names
another app than `com.speakertrail.app`, or has an `Info-macos.plist` or
any other `Info-….plist`, which macOS would read in its place. The
stored zip `pack` wrote is signed only when it holds the same files, byte
for byte, as the zip `check` read. It may ask for the microphone, for
Dictate on Report a Problem, and be entitled to it, and to nothing else,
and it may carry sherpa-onnx's speech library in `Contents/Frameworks`
and llama-server, which drafts a first message, in `Contents/MacOS`, each
linking only what the list names. A
refused build says why on the commit, as a failed **Ready to update to**.
