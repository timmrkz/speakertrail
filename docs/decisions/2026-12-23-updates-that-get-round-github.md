# Updates that get round GitHub

Decided on 23 December 2026. Tim, after reading how The Ether Times
updates itself: "I want you to do all of those changes here in one pull
request, plus the build on this Mac feature, because the point of it is
exactly to circumvent the GitHub API in case it's down."

The Ether Times was forked from the same update mechanism and went on
from there. This takes what it learned, by name, and leaves the rest.

## The problem

Measured on the 102 publishes of 8 to 23 December 2026:

| From, to | median (s) | 9 of 10 under (s) | longest (s) |
| --- | ---: | ---: | ---: |
| the push, the build ended | 216 | 429 | 687 |
| waiting for a Mac to sign on | 6 | 131 | 504 |
| signing and publishing | 112 | 149 | 187 |
| the push, the build on Updates | 370 | 651 | 1124 |
| published, the app saw it | 17 | 249 | 441 |

Three weak places came out of it:

- **One lost event, one lost build.** A publish was for the build whose
  end started it. GitHub drops events in an outage, and a publish that
  met a 502 marked the commit as failed, the same as a build that was
  refused. Nothing tried either again. The entry was deleted before the
  new one went up, so a 502 in between left the channel with no build.
- **A pull request with no build yet was not in the list,** so nothing
  said that it was being built, or that its build had failed.
- **Everything goes through GitHub's Actions.** With them down there was
  no newer build at all, though the Mac the app runs on can build it.

## What we do

**Every publish run looks at every channel.** `publish-waiting` names
those whose newest finished build is not up, and each gets a job, which
asks again with `publish-next` once it holds the channel's queue and a
Mac. From The Ether Times, with these differences:

- Trouble and refusal are two things. A refused build says `failure` on
  its commit, which stands until the next push. A step that failed says
  `error`, and the next runs try it again, three times in all. A build
  run again counts from nothing.
- A build whose zip GitHub no longer keeps, after three days, says so.
  There it is taken for a commit that needed no build.
- A channel GitHub does not answer for holds up no other.
- An entry counts only when it is signed. Any branch can write the
  release, and one that names the newest commit would keep its build away.
- No Mac is asked for when a job on its way to one will take the same
  build. That replaces `supersede`. The Ether Times signs on Linux, where
  a runner is always there.
- The channel list stays, written as before. The Ether Times gave it up
  because writing it used up its limit of requests to GitHub. Here a run
  that looks asks about 15 of the 1000 an hour allows, each job says how
  many it took, and an app that reads one file does not depend on the API.

**It runs twice an hour by itself.** The ci skill says no workflow on a
timer to fill a gap in events, and this is the exception, for a reason:
an outage sends no event for what it swallowed, and the retry of a failed
publish has no event either. A run by the clock that fails is not opened
as an issue. What it failed to publish is said on the commit and in the
channel list, where Tim looks, and the next one comes half an hour later.

**A file takes another's place only once it is up whole,** the entries
too. A name GitHub kept of an upload it failed is replaced.

**The list holds every open pull request,** those without a build as
`waiting`.

**Build on this Mac.** The app fetches the channel's newest commit with
git and builds it with make, in a copy of its own. It asks git's own
server, never the API. One of ours is a pull request whose newest commit
a branch of the repository is at, where The Ether Times asks the API whose
it is, which is what may be down.

Such a build has not been through `check`, and carries neither the update
key's signature nor the Developer ID. That is less safe than a build from
GitHub, and it is what Tim asked for. What stands in their place is that
this Mac made it, from a commit fetched over HTTPS that only who may push
to the repository can put there. It runs the build scripts of a pull
request on the Mac, one of Dependabot's too, as `make run` in a checkout
does, with nothing of the app's environment, but as Tim, with his home
folder in reach. So it is off until picked, and the version says
`-here`.

Go may fetch another Go for it, which `make` by hand never lets it. The
Ether Times has no need to: its `go.mod` says `go 1.27`, ours names the
patch, and Tim's first build stopped because his Mac had 1.27.1 and the
commit wanted 1.27.5. Raising it with Homebrew from the app was the other
way. It would change the Mac for everything else that uses Go, and only
for commits whose `scripts/tools.sh` knows to do it.

## What we left

- **Signing on Linux with rcodesign.** It would end the wait for a Mac,
  6 s in the middle and 504 s at worst. It would also hand the Developer
  ID to a program not Apple's. Worth its own decision.
- **No build for a commit that only changes tests.** It would save a few
  builds a week and needs a rule for what the app is built from, which
  Speaker Trail does not have.
- **Reading the pull requests from GitHub's API in the app,** in place of
  the channel list. It is one more thing that is down when the API is.

## What it costs

Every publish waits about 9 s longer before it asks for a Mac, some 3 % of
the 370 s from a push to Updates. The job that asks which channels wait
checks out main and fetches the release tool. One with the same setup took
12 s, where the job it replaces, `built`, took 3 s, in the middle of the
runs of December 2026.

A Mac does a little more: a build that finishes while another of its
channel is being published may start a job that finds nothing to do. A
publish run with nothing to do takes a minute of a Linux runner, 48 times
a day. A build on this Mac takes some hundred MB in the caches for the
copy and what make built.
