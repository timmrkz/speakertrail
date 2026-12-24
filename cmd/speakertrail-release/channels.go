package main

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// The channel list, written again from every channel's entry, by
// speakertrail-release channels. It was scripts/channel-list.sh with gh
// and jq, and is FrameFairy's channels.go, with what Speaker Trail adds:
// the pull requests that ended, merged or closed, and the removal of what
// no build reaches by the rules of release.go, #57.

// ended says whether the build of a commit ended without a build to
// update to, and why: it failed, it was cancelled, or its publishing
// failed for good and marked the commit, see verdict. Then no build is
// coming until the next push, and the list must not say one is. Every
// doubt answers that one is still coming. built is when a build that
// ended well ended, while it waits for a Mac to sign and publish it, zero
// before. Updates said such a commit was being built, and Tim read twenty
// minutes of waiting for a Mac as a build that slow (#162).
func ended(gh releaseHub, commit string) (gone bool, built time.Time, why string) {
	r, err := gh.buildRun(commit)
	switch {
	case err != nil:
		return false, time.Time{}, fmt.Sprintf("the builds of %s cannot be read: %v", commit, err)
	case r.status == "":
		return false, time.Time{}, "the build of " + commit + " is not there yet"
	case r.status != "completed":
		return false, time.Time{}, "the build of " + commit + " is " + strings.ReplaceAll(r.status, "_", " ")
	case r.conclusion != "success":
		return true, time.Time{}, "the build of " + commit + " ended as " + strings.ReplaceAll(r.conclusion, "_", " ")
	}
	marks, err := gh.marks(commit)
	if err != nil {
		return false, time.Time{}, fmt.Sprintf("the statuses of %s cannot be read: %v", commit, err)
	}
	if verdictOf(marks, r.started).over() {
		return true, time.Time{}, commit + " was not published, see its " + readyContext
	}
	return false, r.ended, "the build of " + commit + " ended well at " + r.ended.UTC().Format(time.RFC3339) + " and is being signed and published"
}

// goodEntry reads a channel's entry with the same rules as the app reads
// the list, and checks it against the public key.
func goodEntry(public ed25519.PublicKey, data []byte) (updates.Build, error) {
	var b updates.Build
	if err := json.Unmarshal(data, &b); err != nil {
		return b, err
	}
	if err := b.Check(); err != nil {
		return b, err
	}
	if err := errors.Join(updates.Verify(public, b), updates.VerifyClaim(public, b), updates.VerifyOrder(public, b)); err != nil {
		return b, err
	}
	// The stored zip is what an app that knows parts installs, so its
	// signature and claim are held the same way.
	if st, ok := b.AsStored(); ok {
		if err := errors.Join(updates.Verify(public, st), updates.VerifyClaim(public, st)); err != nil {
			return b, err
		}
	}
	return b, nil
}

// makeList is the channel list from every channel's entry. Each entry is
// held to what the app holds it to, see goodEntry, so the list never
// promises a build no app will take.
// newest holds each channel's commit still to be built, built when the
// build of each that ended well ended, unbuilt each
// channel's newest commit whose build ended without one, conflict the pull
// requests that no longer merge into main, and gone the pull requests
// that are not open any more, and waiting the open ones that have no
// build yet: the workflow knows them when it writes the
// list, and the entry, written when the build was made, cannot. It says
// what it left out, and why, in log.
func makeList(entries map[string][]byte, newest, unbuilt map[string]string, built map[string]time.Time, conflict map[string]bool, gone []endedPull, waiting []updates.Waiting,
	public ed25519.PublicKey, now time.Time, log io.Writer) (updates.List, error) {
	names := make([]string, 0, len(entries))
	for n := range entries {
		names = append(names, n)
	}
	slices.Sort(names)
	var l updates.List
	for _, name := range names {
		b, err := goodEntry(public, entries[name])
		if err != nil {
			fmt.Fprintf(log, "left out %s: %v\n", name, err)
			continue
		}
		if n := newest[b.Channel]; n != "" {
			// Twelve characters, the way the app keeps a commit.
			b.Newest = n[:min(len(n), 12)]
			b.NewestBuilt = built[b.Channel].UTC()
		}
		if n := unbuilt[b.Channel]; n != "" {
			b.Unbuilt = n[:min(len(n), 12)]
		}
		b.Conflict = conflict[b.Channel]
		l.Channels = append(l.Channels, b)
	}
	// When it was written, so the app can tell the newer of the list's
	// two copies, see updates.ListCopies.
	l.Written = now.UTC().Truncate(time.Second)
	l.Merged, l.Closed = endedChannels(gone)
	l.Waiting = waiting
	data, err := json.Marshal(l)
	if err != nil {
		return l, err
	}
	// The same reading the app does, so what is written is what it keeps,
	// and a newest commit that is not one is not written.
	return updates.Parse(data)
}

// endedChannels are the channels of the pull requests that are not open
// any more, merged and closed without a merge, newest first, so the app
// can say whether the one it followed was merged or closed, and not call
// a merged one closed, as it did PR #46.
func endedChannels(gone []endedPull) (merged, closed []string) {
	gone = slices.Clone(gone)
	slices.SortStableFunc(gone, func(a, b endedPull) int { return b.number - a.number })
	seen := map[int]bool{}
	for _, p := range gone {
		channel := "pr-" + strconv.Itoa(p.number)
		if seen[p.number] || !updates.ValidChannel(channel) {
			continue
		}
		seen[p.number] = true
		if p.merged {
			merged = append(merged, channel)
		} else {
			closed = append(closed, channel)
		}
	}
	return merged, closed
}

// writeChannels writes the channel list again from every channel's entry
// in the release dev, and uploads it. publish.yml runs it the moment a
// build starts, so the list says a newer commit is on its way for the
// whole of its build, and whenever a build ends, however it ended. It
// also takes away the entry of a pull request that is not open any more,
// and then what no build reaches, see unreachable in release.go. parts
// reads the parts files of the builds patched against.
func writeChannels(gh releaseHub, t trees, public ed25519.PublicKey, parts func(names []string) map[string]updates.Parts,
	now time.Time, log io.Writer) error {
	all, err := gh.assets()
	if err != nil {
		return err
	}
	entries := map[string][]byte{}
	for _, a := range all {
		if strings.HasPrefix(a.name, "channel-") && strings.HasSuffix(a.name, ".json") {
			data, err := gh.download(a)
			if err != nil {
				return err
			}
			entries[a.name] = data
		}
	}
	builtFrom := func(name string) string {
		var b updates.Build
		_ = json.Unmarshal(entries[name], &b)
		return b.Commit
	}
	newest, unbuilt, built := map[string]string{}, map[string]string{}, map[string]time.Time{}
	conflict := map[string]bool{}
	var waiting []updates.Waiting
	// Only when the open pull requests could be read, or a failure to read
	// them would take every entry away.
	if open, err := gh.openPulls(); err != nil {
		fmt.Fprintf(log, "the open pull requests cannot be read, so every entry stays: %v\n", err)
	} else {
		heads := map[string]openPull{}
		for _, p := range open {
			heads["pr-"+strconv.Itoa(p.number)] = p
		}
		for _, c := range channelsOf(open, log) {
			if _, up := entries["channel-"+c.channel+".json"]; c.channel != "main" && (!up || c.dependabot) {
				waiting = append(waiting, waitingFor(gh, t, c, log))
			}
		}
		for _, a := range all {
			channel, ok := strings.CutPrefix(strings.TrimSuffix(a.name, ".json"), "channel-")
			if !ok || !strings.HasPrefix(channel, "pr-") || !strings.HasSuffix(a.name, ".json") {
				continue
			}
			p, open := heads[channel]
			// The entry of a pull request that is not open any more goes.
			// The close takes it away by itself, but GitHub runs nothing
			// for a pull request closed while it no longer merges into
			// main, so it kept its entry for good, and the app went on
			// offering it, FrameFairy #24.
			// So does one of Dependabot's, from before those were no
			// longer published.
			if !open || p.dependabot {
				fmt.Fprintf(log, "taking away the entry of %s, which is not open or is Dependabot's\n", channel)
				if err := gh.remove(a); err != nil {
					return err
				}
				delete(entries, a.name)
				continue
			}
			// One that no longer merges into main is still listed, because
			// its build is of the branch as it is, and the app says it
			// conflicts.
			if c, err := gh.conflicts(p.number); err == nil && c {
				fmt.Fprintf(log, "%s no longer merges into main\n", channel)
				conflict[channel] = true
			}
			// A newer commit than the one built, with a build to come, by
			// the same rule the build goes by, unless its build already
			// ended without one.
			if answer, _ := needsBuild(t, builtFrom(a.name), p.head); answer == needed {
				if gone, at, why := ended(gh, p.head); gone {
					fmt.Fprintf(log, "%s: %s\n", channel, why)
					unbuilt[channel] = p.head
				} else {
					fmt.Fprintf(log, "%s has %s still to come: %s\n", channel, p.head, why)
					newest[channel], built[channel] = p.head, at
				}
			}
		}
	}
	// main's newest commit, when it is not the one built. Every push to
	// main is built, docs too, so any other commit is one still to come,
	// unless its build ended without one, and then the list says that.
	// Without this the page said main was up to date for three days while
	// every publish of main waited behind one that never started, and
	// again on 1 December 2026 after main's build of 8cb6345 failed.
	if _, ok := entries["channel-main.json"]; ok {
		if head, err := gh.mainCommit(); err == nil {
			if from := builtFrom("channel-main.json"); from == "" || !strings.HasPrefix(head, from) {
				if gone, at, why := ended(gh, head); gone {
					fmt.Fprintf(log, "main: %s\n", why)
					unbuilt["main"] = head
				} else {
					fmt.Fprintf(log, "main has %s still to come: %s\n", head, why)
					newest["main"], built["main"] = head, at
				}
			}
		}
	}
	// When they cannot be read the list says neither, and the app says
	// only that the pull request is not open any more.
	gone, err := gh.endedPulls()
	if err != nil {
		fmt.Fprintf(log, "the pull requests that ended cannot be read: %v\n", err)
	}
	l, err := makeList(entries, newest, unbuilt, built, conflict, gone, waiting, public, now, log)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	fmt.Fprintf(log, "%s", data)
	if err := uploadList(gh, data, log); err != nil {
		return err
	}
	return removeUnreachable(gh, l, parts, now, log)
}

// waitingFor is what the list says of an open pull request with no build:
// the commit its first build is made of, that this build ended without
// one, or neither, when it changes nothing of the app and gets no build,
// or is Dependabot's and gets none that is offered.
// It was not in the list at all, so a pull request just opened was missing
// on the Updates page, and nothing said why.
func waitingFor(gh releaseHub, t trees, c channelOf, log io.Writer) updates.Waiting {
	w := updates.Waiting{Channel: c.channel, Name: c.name}
	if conflict, err := gh.conflicts(c.number); err == nil {
		w.Conflict = conflict
	}
	if c.dependabot {
		fmt.Fprintf(log, "%s has no build and gets none: Dependabot opened it\n", c.channel)
		return w
	}
	short := c.head[:min(len(c.head), 12)]
	// By the rule the build goes by, see decideBuild.
	if base, err := gh.mainBase(c.head); err == nil {
		if answer, why := needsBuild(t, base, c.head); answer != needed {
			fmt.Fprintf(log, "%s has no build and gets none: %s\n", c.channel, why)
			return w
		}
	}
	gone, at, why := ended(gh, c.head)
	fmt.Fprintf(log, "%s has no build yet: %s\n", c.channel, why)
	if gone {
		w.Unbuilt = short
	} else {
		w.Newest, w.NewestBuilt = short, at.UTC()
	}
	return w
}

// uploadList puts the list where the apps read it. GitHub cannot replace
// a release file in one step: the old one is deleted before the new one
// is up, and every app that checked then was answered 404. So the apps
// read two copies, channels-a.json and channels-b.json, and keep the one
// written last, see ListCopies in updates/updates.go. Only the older copy
// is replaced, so the newer one stays where it is the whole time. The
// workflow writes the list once at a time, and every writing takes half
// a minute, so the copy left alone is never one GitHub is still catching
// up on.
func uploadList(gh releaseHub, data []byte, log io.Writer) error {
	all, err := gh.assets()
	if err != nil {
		return err
	}
	_, older := listCopies(all)
	fmt.Fprintf(log, "replacing %s, the older copy of the list\n", older)
	return gh.upload(older, data)
}

// listCopies says which of the two copies of the channel list among the
// release's files was put up last, and which before it or not at all. A
// copy GitHub failed to take keeps its name with nothing behind it, and
// counts as not there. By its time it is the newer one, so the next list
// would take the place of the only whole one.
func listCopies(all []hubAsset) (newer, older string) {
	copies := map[string]time.Time{}
	for _, a := range all {
		if a.size > 0 && (a.name == "channels-a.json" || a.name == "channels-b.json") {
			copies[a.name] = a.updated
		}
	}
	if copies["channels-b.json"].Before(copies["channels-a.json"]) {
		return "channels-a.json", "channels-b.json"
	}
	return "channels-b.json", "channels-a.json"
}

// removeUnreachable takes away what no build an app may run reaches,
// by the rules of unreachable in release.go: a zip no entry points at,
// with its packed zip, the parts of every build no new build is patched
// against, every piece no remaining parts name, and every patch no listed
// build's parts name. Not at once: a publish that runs beside this may
// have uploaded files whose entry the list has not seen yet. A piece that
// goes all the same, because a publish found it there and did not upload
// it again, costs the app the packed zip of that one build, never the
// update.
func removeUnreachable(gh releaseHub, l updates.List, parts func([]string) map[string]updates.Parts, now time.Time, log io.Writer) error {
	all, err := gh.assets()
	if err != nil {
		return err
	}
	r := dev{list: l}
	byName := map[string]hubAsset{}
	for _, a := range all {
		r.assets = append(r.assets, asset{Name: a.name, CreatedAt: a.created})
		byName[a.name] = a
	}
	for _, name := range r.unreachable(parts(r.bases()), now) {
		fmt.Fprintf(log, "removing %s\n", name)
		if err := gh.remove(byName[name]); err != nil {
			fmt.Fprintf(log, "removing %s failed: %v\n", name, err)
		}
	}
	return nil
}

// unstick cancels any publish that has waited to enter the environment
// for half an hour. The channels the same run publishes beside it are
// long done by then, or still wait for a Mac, and the next run takes
// them. updates has no reviewers and no wait timer, so a
// publish waits there for seconds, but on 7 October one of FrameFairy's
// main waited for good. publish never stops half way, so it holds its
// channel's queue while it waits, and every publish of main after it
// waited behind it and was replaced by the next: main stayed on that
// day's build for three days while the page said it was up to date. A
// wait is not a running job, so timeout-minutes does not end it.
func unstick(gh releaseHub, now time.Time, log io.Writer) error {
	runs, err := gh.waiting()
	if err != nil {
		return err
	}
	for _, r := range runs {
		if now.Sub(r.created) > 30*time.Minute {
			fmt.Fprintf(log, "::warning::Publish run %d has waited for the environment since %s, so it is cancelled.\n",
				r.id, r.created.Format(time.RFC3339))
			if err := gh.cancel(r.id); err != nil {
				fmt.Fprintf(log, "cancelling %d failed: %v\n", r.id, err)
			}
		}
	}
	return nil
}

// publicKey is the public half in the checkout of main the tool runs in,
// nil until the key is made.
func publicKey() (ed25519.PublicKey, error) {
	text, err := os.ReadFile(publicKeyFile)
	if err != nil {
		return nil, err
	}
	return updates.PublicKey(string(text))
}

// channelsCommand writes the list with the public half in the checkout of
// main it runs in. Until the key is made there is no list to write, since
// a list without it cannot be checked.
func channelsCommand() error {
	public, err := publicKey()
	if err != nil {
		return err
	}
	if public == nil {
		fmt.Println("::notice::No update key yet, so there is no list to write.")
		return nil
	}
	gh := gitHubFromEnv()
	defer gh.sayAsked(os.Stdout)
	b := bases{from: updates.EntriesURL, client: &http.Client{}}
	parts := func(names []string) map[string]updates.Parts { return b.readParts(names, os.Stdout) }
	return writeChannels(gh, gitTrees{gh: gh}, public, parts, time.Now(), os.Stdout)
}
