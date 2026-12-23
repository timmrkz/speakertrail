# Updates reach the app sooner, and safer

On 23 December 2026 `built` and `supersede` below gave way to
`publish-waiting` and `publish-next`, see
[Updates that get round GitHub](2026-12-23-updates-that-get-round-github.md).

Built in #130, all eight issues below, on Tim's go of 27 November
2026. What differs from this design is under Built. Builds on
[2026-11-20-an-update-downloads-only-what-changed.md](2026-11-20-an-update-downloads-only-what-changed.md).

## The problem

Tim, 27 November 2026: "design a faster and safer update mechanism based
on the solution implemented in the FrameFairy repository. In particular,
I would like to understand which aspects are better here in terms of
what we are already doing and what's better in the FrameFairy
repository."

The same day, builds of pull requests stopped reaching Updates, because
the release `dev` held 1,000 files, GitHub's limit. #127 caps the patches
and makes room after a failed publish. #128 says four libraries that did
not change are signed again in every build.

Both apps update the same way at heart. Speaker Trail's updater is
FrameFairy's, ported, with the patches of the record above and Tim's
Developer ID on top. The app's side, `internal/updates`, is the same
code within a few lines, and so are the signatures, the claim, the two
copies of the channel list and the cache. Where they differ is how a
build gets from its build job onto the release, and what the release
holds.

### Speed

Read from GitHub's record of the 25 newest builds of pull requests that
turned Ready to update to, in each repository, 25 to 27 November 2026.
From the moment the build job started to the status Ready to update to,
which the publish sets once the build's entry is up. Updates does not
wait for CI, so this is most of the time from a push to the build on
Updates. It leaves out the job `which` before the build, about 20 s in
both. Median of 25 runs, and the 90th percentile, which is the spread.

| From the build's start (s) | Speaker Trail | FrameFairy | FrameFairy against Speaker Trail |
| --- | ---: | ---: | --- |
| the build | 72 | 167 | 132 % slower |
| the build's end to Ready to update to | 301 | 45 | 85 % faster |
| in all, median | 366 | 211 | 42 % faster |
| in all, 90th percentile | 670 | 256 | 62 % faster |

Three of Speaker Trail's 25 took 1,578 to 2,578 s, on the full release
before #127. They are in the 25 and in the percentile.

Speaker Trail builds faster, because its app is smaller. It publishes six
times slower. The publish job, step by step, median of the 15 newest
publishes that uploaded a build:

| Step (s) | Speaker Trail | FrameFairy | what differs |
| --- | ---: | ---: | --- |
| the release tool | 16 | 7 | built without a cache, against downloaded once, see below |
| check and Developer ID | 5 | 1 | FrameFairy signs ad hoc, so it has nothing to sign |
| pack in parts | 98 | 8 | Speaker Trail makes patches, FrameFairy none |
| upload | 130 | 10 | a `gh` call a file in shell, against Go |
| the whole job | 273 | 41 | |

Since #127 split Speaker Trail's upload in three steps, two publishes
have run. The build went up in 19 and 17 s, the patches in 101 and 76 s,
and the entry in 2 s. The entry waits for every patch, though an app
that finds a patch missing takes the file's piece instead,
`internal/updates/assemble.go`. Both jobs waited about 5 s for a runner, and
Speaker Trail's at most 145 s, since its publish runs on a Mac.

What the pack step spends its 98 s on shows in its log. The publish of
27 November at 19:15 made 60 patches: 12 of the app program, from 120 to
510 KB, and 48 of `llama-server`, `libonnxruntime` and the two
sherpa-onnx libraries, from 1.7 to 3.2 KB each. A patch of 2 KB between
two copies of an 18 MB library is a library whose code did not change and
whose signature did, as #128 suspects. To make each of those 48, the job
downloaded the library from twelve builds and ran bsdiff over it. So most
of the 98 s, most of the patches' upload, and four of the five pieces
each build uploads, are #128. The review of this record took the
`llama-server` of three builds apart: the bytes before the signature and
the code directory are the same, and only the signature's CMS blob
differs.

### Download size

A usual update, for a pull request of a few hundred lines:

| What the app downloads (MB) | Speaker Trail | FrameFairy |
| --- | ---: | ---: |
| a usual update, with a patch | 0.12 to 0.51 | none, the piece instead |
| a usual update, the program's piece | 5.1 | about 7 |
| an app with none of its files | 16.9 | about 33 |

Speaker Trail's from the log above and the parts of #129's build, FrameFairy's from its
UPDATES.md. Here Speaker Trail is ten to forty times smaller, by its
patches and its lean programs.

### Storage

What each release `dev` holds, read on 27 November 2026 at about 19:25 UTC:

| | Speaker Trail | FrameFairy |
| --- | ---: | ---: |
| files | 532 | 46 |
| of them patches | 419 | 0 |
| of them pieces | 80 | 23 |
| MB | 502 | 676 |

GitHub allows 1,000 files a release, each under 2 GB, and no limit on
the total. FrameFairy is nowhere near the limit, because it has no
patches. Speaker Trail's patches are 79 % of its files, and in the publish
above 48 of 60 were the libraries of #128.

### Safety

| | Speaker Trail | FrameFairy |
| --- | --- | --- |
| the zip signed with the update key, checked by Wails before unpacking | yes | yes |
| the claim, so a build is offered only as what it was signed as | yes | yes |
| only main's publish holds the key, a branch's commit checked against its history | yes | yes |
| a branch's zip read for what it could do before the key is there | yes | yes |
| a pull request opened after its push still gets a build | yes, #98 | no |
| Tim's Developer ID and the hardened runtime | yes | no, ad hoc |
| the release tool built on main once, attested, and checked before a job with a write token runs it | no, built in the job, and `go run` with main's Go cache in the list job, #55 | yes |
| every failed publish says why on its commit | only a refusal of check, harden, pack or sign | every failure, `not-published` |
| every decision of the publish in Go, with tests | partly: `build-plan`, `pack`, `sign`, `unreachable`. The rest is shell in `publish.yml` and `scripts/channel-list.sh`, #57 | yes |
| a build that starts but does not work is undone | no | no |
| an older build of the channel followed refused by the app | no | no |
| a download cut off goes on where it stopped | no, starts again | no, starts again |

Neither can undo a broken build. Wails' helper, in `pkg/updater/helper.go`
of the version pinned, puts the old app back only when the new one
cannot be started at all, and removes it the moment the new one runs.
Speaker Trail's own step on quit, `install.go`, keeps nothing either. A
build that opens and then crashes, or whose Updates page is broken,
stays until `make install` is run in a checkout. UPDATES.md says so.

Neither app refuses an older build of the channel it follows. The claim
holds the channel, version, commit, size and SHA-256, but not when the
build was made, and the app takes whatever build its channel has when it
is not the one running. Whoever can write the release can put back an
older, signed entry of main, one with a bug that was fixed since, and
the app takes it. Writing the release takes a token that can write the
repository, which a branch's own copy of `builds.yml` can ask for.

A cut download starts again from nothing in both. At Speaker Trail's
sizes that is seconds, so this design leaves it.

## Five simulations

1. **Who may know about whom.** Each job holds one key and knows only
   what it needs. A job on a Mac checks the zip and signs it with the
   Developer ID, and hands the signed zip on. A job on Linux packs it,
   signs it with the update key and uploads it. Both run the release
   tool main built once and GitHub attested, FrameFairy's
   `release-tool.yml` and its action. The app trusts the order of builds
   only from a signature bound to the claim, over the time the build
   was made.
   Cost: two jobs where there is one, about 10 s to hand the zip on, two
   workflows ported. The Mac is held for about 30 s instead of 270.
2. **What changes together.** A file changes when its code changes, and
   not when it is signed again. `harden` signs as today, then compares
   each library with the same library of the builds on the list, main's
   and the channel's first. Where the bytes up to the signature's CMS
   blob are the same, so the code directory with its code, identifier,
   entitlements and requirements, and the CMS blob's certificate is the
   one `harden` signs with now, it keeps that build's signed bytes. The
   code directory does not cover the certificate, hence the second
   condition, so a renewed or revoked certificate is never carried on.
   The kept file is checked with `codesign --verify --strict` against
   Tim's team like any other, before the app's own seal is made.
   Then a build has one changed program, the app's, one piece and one
   patch a base. Cost: one download of the libraries a publish, about 11
   MB. Fixes #128.
3. **Where state lives.** The release holds one file of patches a build,
   and the app reads the one patch it needs with an HTTP range. Files
   per build fall from up to 60 to 4. And the app keeps the build it
   replaced, about 56 MB, until the new one has said it started, so a
   build that does not start can be undone. Cost: range requests through
   GitHub's redirect to its storage, to prove first, and a format the
   parts must say.
4. **What runs together.** A build goes on Updates as soon as it is
   signed: its pieces, its zips and its parts, then its entry and the
   status, and its patches after. The parts already name the patches. An
   app that updates in that minute finds a patch missing and takes the
   file's piece, 5.1 MB, as `assemble.go` already does. Cost: a reorder
   of two steps in `publish.yml`, and a larger download for an update in
   that minute.
5. **What a test has to build.** Every step of the publish is one
   command of the release tool, as in FrameFairy: `publish` uploads in
   Go, side by side, a piece that is there already stays, `not-published`
   says on the commit why any step failed, and `channels` writes the list
   and leaves out a commit whose build ended without one. Each is tested
   against a fake GitHub, FrameFairy's `github.go`. The step on quit
   gains a test that a build which never says it started is undone.
   Cost: `scripts/channel-list.sh` and the shell in `publish.yml` go,
   part of #57.

## What converges

- **Signed bytes that change only with the code**, in 2, and 1, 3 and 4
  need less once it holds: with one changed program a build, the pack
  bsdiffs about a quarter of what it does today, about 25 s, the release
  holds a fifth of the files, and a Mac is held briefly enough that
  splitting the job buys little.
- **The entry before the patches**, in 4, kept though only one needs it,
  because it is a reorder with no new format and saves about 100 s today.
  It comes first.
- **The publish in Go, FrameFairy's commands**, in 1 and 5. It is
  FrameFairy's upload, ten times quicker than a `gh` call a file, and
  the no-shell rule.
- **The release tool built once and attested**, in 1 and 5. Built in
  the job without a cache, FrameFairy's publish took 52 s, and with the
  tool downloaded it takes 41. It saves about 10 s here. FrameFairy
  reworked it in three records in two days, so it is not small. #55 is
  closed sooner by two lines: the list job builds the tool with
  `cache: false` and `go build`, as the publish job already does.
- **The build before kept, and a build that does not start undone**, in
  3 and 5. Neither app has it.
- **The time of the build, signed with the claim**, in 1. The app never
  steps back within the channel it follows by itself. A pick of another
  channel still goes sideways, as now.

Dropped, each needed by one simulation only:

- The split into a Mac job and a Linux job, of 1. Once #128 is fixed the
  Mac job is about a minute. If the Mac queue still shows in the times,
  it comes back.
- The file of patches read by range, of 3. With one patch a base the
  release holds about 120 files, and the range adds a request the app
  has never made, through a redirect GitHub may change.
- `rcodesign`, a signer that runs on Linux, which would take the Mac out
  of the publish. It is a second program in the path of the Developer ID,
  where Apple's `codesign` is the reference, and the check that every
  program is Tim's team's would still want a Mac.

Kept as it is, because Speaker Trail's is better: the patches, the lean
programs, the Developer ID, the build on a pull request's opening, the
`built` job that starts no Mac for a run with nothing to publish, and
the merged and closed marks.

## The decision

The patches stay, and go up after the entry. Signed bytes change only
when the code does, the publish is FrameFairy's commands in Go with its
attested release tool, the build before guards the new one, and each
entry signs when its build was made.

```
publish.yml             one job on a Mac, every step one command of the tool, the entry
                        and the status before the patches
.github/actions/        release-tool: main's build of the tool, attested, from FrameFairy
cmd/speakertrail-release
                        harden: keeps a library's signed bytes when its bytes up to the CMS
                        blob are a listed build's and its certificate is today's
                        bases: the channel's build before, main's, the other listed builds,
                        the newest three that left the list
                        publish, not-published, channels: from FrameFairy
                        sign: a second signature, over the claim and the time the build
                        run was created
                        publish: refuses to replace an entry of a newer build
cmd/speakertrail-app    install.go: starts the new program once to check it loads, keeps the
                        build it replaces and the app's file, opens the new one, and puts
                        both back when the new one does not say it started within a
                        minute. Relaunch goes through it too, not Wails' helper
internal/updates        refuses, unasked, a build of the channel followed older than the one
                        running
Wails' pkg/updater      downloads, checks the signature, unpacks, as before
```

Each layer uses only the ones under it, as in the record before.

What a build that does not start looks like. Before it swaps, the old
build's step, on Relaunch and on quit alike, starts the new program once
in a mode that loads its libraries and ends. A library macOS refuses
under the hardened runtime ends a program before any Go code runs, so
only a program of the old build can see that. When it fails, the old
app stays. When it passes, the step copies `speakertrail.json` and
`profile-texts.json` aside, moves the old app aside and the new one in.
The new build writes a mark into the app's folder once the window has
loaded the interface and the workspace answered. On Relaunch the old
build's step waits up to a minute for it. Without it, the step ends the
new build, puts the old app and the app's files back, opens it, and
writes down the SHA-256 of the build that failed. The app then does not
install that build by itself again, and Updates says it did not start,
with the build before running. A build put in on quit is opened later,
with nobody waiting. So each start first looks whether the start before
it, of the same build, said it started. When it did not, it puts the
old app and the files back the same way, after the second failed start.
Once the new build said it started, the old app and the copies go.

The app's files go back with the app because an older build drops the
fields it does not know when it writes, and refuses a file of a newer
`store.Version` outright. A build that failed may have written the file
before it failed.

What the time is. A run of an older commit run again, as a cancelled
`macos` job is, is published today as its channel's build, since its
commit is in the channel's history, and replaces the newer entry. So the
time is when the build's run was created, which a run again keeps, not
when it was published. The second signature is over the line
`speakertrail build order 1`, the claim's own lines and that time, so it
cannot be moved to another entry. The publish refuses to replace an
entry whose time is newer, and the app refuses, unasked, an entry of the
channel it follows older than the build it runs.

## What follows

Estimates, read from the steps above, not measured:

| | today | after | change |
| --- | ---: | ---: | --- |
| publish job up to the entry (s) | 273 | about 80 | about 71 % faster |
| build start to Ready to update to, median (s) | 366 | about 165 | about 55 % faster |
| files a build adds to `dev` | about 69 | about 14 | about 80 % fewer |
| files on `dev` | 532 | about 120 | about 77 % fewer |
| a usual update (MB) | 0.12 to 0.51 | the same | 0 % |
| an app with only the libraries of an earlier build (MB) | 16.9 | 5.1 | 70 % smaller |

The pull requests that build it measure each line as these were
measured, from GitHub's record of 25 builds.

- It costs: about 12 MB downloaded by every publish to compare the
  libraries, a 5.1 MB piece for an update in the minute before the
  patches are up, a mark the app writes on each start, a start of the
  new program before each swap, a Relaunch that waits up to a minute,
  about 56 MB of disk for the old app until the new one started, and a
  second signature in each entry. The time goes beside the claim, not into it, so the apps
  from before still check the claim they know. An entry without the
  time is not installed by itself any more, only picked.
- It buys: a build on Updates about three minutes sooner, every 25
  builds about 80 minutes, a release that stays far from its
  limit without a cap doing the work, a broken build undone without a
  terminal, and no way to hand the app an older build of its channel.
- It was wrong if a build that changed no library still uploads a
  library's piece, if a build still takes over two minutes from the end
  of its build to Ready to update to, or if a build that started fine is
  put back.

### For FrameFairy

The undoing and the signed time make Speaker Trail's updater differ
from FrameFairy's, where CLAUDE.md asks a port to copy it. They are
built here first, because only here does a build go out with a
Developer ID that can fail to load, and that is Tim's to agree.
FrameFairy could take them from here later, with the patches, the lean
programs and the build on a pull request's opening, by a briefing for
its sessions once Tim says so.

### Issues, once Tim says go

In this order, the cheapest large gain first:

1. The entry and the status go up before the patches, as in
   simulation 4. Size small.
2. #128, signed bytes that change only with the code, as in simulation 2.
   Size medium.
3. #55 closed in the list job, `cache: false` and `go build`. Size small.
4. The bases: main's and the channel's build before first, the other
   listed ones, and the newest three that left. Size small.
5. A build that does not start is undone, with the app's files, on
   quit and on Relaunch. Size medium.
6. Each entry signs when its build run was made, bound to the claim, the
   publish never replaces a newer entry, and the app does not step back
   within its channel by itself. Size small.
7. The publish in Go, `publish`, `not-published` and `channels` from
   FrameFairy, part of #57. Size medium.
8. The release tool built once on main and attested, from FrameFairy.
   Size medium.

## Built

All eight, in #130, in that order. Where the build differs from the
design above:

- 5. The new build ends its trial the first time the interface asks
  `GET /api/updates`, so a build whose window never loads is undone
  too. Before the swap the step starts the new program once with
  `SPEAKERTRAIL_LOAD_CHECK=1`, which ends it at the start of `main`, so
  a build that cannot load is never put in place. On quit, the third
  start of a build that never said it started undoes it. Updates says
  "The newest build did not start" until a newer one comes, and such a
  build is never taken again, even when Tim picks its channel.
- 6. The app refuses an older build of its channel even when Tim picks
  it on Updates, not only by itself. Going back is a pick of another
  channel, as before.
- 7. `needs-build` runs on Linux, in the job `which` of `builds.yml`, so
  a commit that needs no build of its own starts no Mac. The uploads go
  one after another, as in FrameFairy, not side by side as simulation 5
  says. A new piece or patch goes up without the release read first,
  which FrameFairy's upload does for every file, about a second each
  with `dev` at 756 files.
- The times, measured as the ones above, #132. Read from GitHub's record
  of the 25 newest builds of pull requests that turned Ready to update
  to, 29 November to 1 December 2026, of 54 since the merge. From the
  moment the build job started to the status Ready to update to, median
  of 25, and the 90th percentile, which is the spread.

  | From the build's start (s) | before #130 | after #130 | change |
  | --- | ---: | ---: | --- |
  | the build | 72 | 65 | 10 % faster |
  | the build's end to Ready to update to | 301 | 81 | 73 % faster |
  | in all, median | 366 | 150 | 59 % faster |
  | in all, 90th percentile | 670 | 179 | 73 % faster |

  The build is the same work as before, and its 10 % is the spread of
  the runners. The estimate was about 165 s in all. Two of the 54 took
  more than two minutes from the end of the build to Ready to update to,
  681 s and 380 s, and both because the publish job waited 10 and 5
  minutes for a Mac, not for any step. So by the measure above it was not
  wrong. The publish job, step by step, median of the 15 newest publishes
  that uploaded a build, 29 November to 1 December 2026:

  | Step (s) | before #130 | after #130 | change |
  | --- | ---: | ---: | --- |
  | the release tool | 16 | 6 | 63 % faster |
  | check and Developer ID | 5 | 9 | 80 % slower |
  | pack in parts | 98 | 25 | 74 % faster |
  | upload | 130 | 16 | 88 % faster |
  | the whole job | 273 | 69 | 75 % faster |

  Check and Developer ID now takes the earlier copies of the libraries
  first, about 4 s, which buys their bytes kept, as 2. says. How long a
  Relaunch takes on Tim's Mac, which now also waits for the load check
  and the copies of the app's files, read from the app's log in Tim's
  report of 2 December 2026 at 16:36, from the press of Relaunch to the
  line "started" of the new build and to its "window: shown", #132:

  | Relaunch on Tim's Mac (s) | before #130 | after #130 | change |
  | --- | ---: | ---: | --- |
  | the press to the new build started, median | 0.95 | 0.97 | the same |
  | the press to its window shown, median | 1.30 | 1.48 | 0.18 s slower |
  | the press to its window shown, slowest | 2.61 | 2.10 | |
  | Relaunches read | 55 | 16 | |

  Before #130 is 15 November to 28 November, Wails' helper, after is
  29 November to 2 December. The load check and the copies cost about a
  fifth of a second, and a Relaunch still takes about a second and a half.
- The Mac queue, since 30 November 2026. The record's measure of being
  wrong, over two minutes from the end of a build to Ready to update to,
  held until 29 November and broke after, from the wait for a Mac alone.
  How long the publish job waited for a runner, read from GitHub's
  record of the newest 1,000 runs on 2 December, of each publish job
  that found one:

  | The publish's wait for a Mac (s) | 27 to 29 November | 30 November | 1 December | 2 December |
  | --- | ---: | ---: | ---: | ---: |
  | median | 5 | 569 | 46 | 304 |
  | slowest | 142 | 606 | 707 | 940 |
  | publishes | 86 | 5 | 9 | 19 |

  The builds and CI's `macos` job waited as long, and on 2 December 18
  Mac jobs were cancelled before any runner took them. This repository
  ran at most three Mac jobs at once that day, and from 16:00 to 16:40
  never more than two, with up to twelve waiting, so the limit is
  outside it: the five Mac jobs at a time
  Tim's account shares with FrameFairy, or GitHub's own Macs. A branch
  publishes one build at a time, so a build after one still waiting
  waited for a Mac twice, 98cd3b0 of PR #151 for 20 minutes. #160
  cancels such an older publish once the newer build is there,
  `supersede`, and starts CI's `macos` job only when Go changed, not for
  the interface alone, which the build in `builds.yml` makes on a Mac
  already. The publish itself still waits for a Mac once, 5 to 15
  minutes on 2 December, as long as it signs with Apple's `codesign`.
  The split into a Mac job and a Linux job, dropped above, would not
  change that. Only `rcodesign` on Linux, also dropped above, or a Mac
  that waits less would. Tim chose to try the second first, on 2
  December: #160 runs the publish on GitHub's Intel Mac,
  `macos-15-intel`, which others reported in November gets a runner in
  seconds while the Apple silicon ones queue. It is measured on the
  first publishes after the merge, the publish job's wait for a runner
  and its run, against 2 December's median wait of 304 s and slowest of
  940 s. If the wait stays, the Intel Macs queue too, or the limit is
  the account's five Mac jobs, which count Intel ones as well, and only
  `rcodesign` takes it away. GitHub said in September 2025 that its
  macOS 15 Intel image would be its last, until autumn 2027, but its
  list of images now also holds `macos-26-intel`, generally available
  since February 2026.

  The first three publishes after the merge, on 3 December, found an
  Intel Mac in 16, 85 and 287 s, against 2 December's median of 304 s,
  and signed with the Developer ID there. The first two ran 120 and
  125 s, against about 70 s on Apple silicon, most of it packing, 51
  and 60 s against 20 to 24 s, so an Intel Mac costs about 50 s once it
  is there. Too few to say it comes sooner. If the waits stay, only
  `rcodesign` on Linux takes the publish off the Mac queue. On 3 December Tim
  asked for the newest Intel image, so the publish runs on
  `macos-26-intel` since #163. The build and CI's `macos` job stay on
  `macos-15`, Apple silicon.
- 8. FrameFairy keeps one build of the tool, for Linux. Here publish
  signs on a Mac, so `release-tool.yml` builds and signs one for Linux
  and one for the Mac, since #160 one for the Intel Mac too, and the key is over what the tool is built from
  on either. FrameFairy works out the folders the tool reads with a
  parser of the commit's imports, since its action asks before Go is
  set up. Here `self` asks `go list` and stamps the folders into the
  build beside the key, so `fits` reads them from the tool itself. A
  package the tool comes to import is named by an import line in a
  folder it already reads, so the key changes with it. And
  `release-tool.yml` runs on every push to main by itself, where
  FrameFairy's `builds.yml` calls it, so a tool that fails to build never
  fails the run that publish waits for, and main's build of the app
  still reaches Updates. FrameFairy's
  reasons are its records
  `docs/decisions/2026-11-24-the-release-tool-built-once.md` and
  `2026-11-25-the-release-tool-keys-itself.md`.
