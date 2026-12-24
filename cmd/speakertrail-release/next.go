package main

import (
	"cmp"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// Which builds are still to be published. Every run of publish.yml looks
// at every channel, main and each open pull request, and publishes the
// newest finished build of each that is not up yet, whatever started the
// run. It once published the one build whose end started it, so a build
// whose run GitHub dropped, or whose publish failed on a request GitHub
// answered 502, was never published, and nothing tried it again. The Ether
// Times works this way, and this is its next.go, with four things added:
// a publish that failed for no fault of the build is tried again by
// itself, a build whose zip is gone says so, one channel that cannot be
// read holds up no other, and no Mac is asked for when one that will
// publish the same build is on its way. See
// docs/decisions/2026-12-23-updates-that-get-round-github.md.

// publishTries is how often a build is published before it is left alone,
// when what failed was GitHub or Apple and not the build.
const publishTries = 3

// channelOf is a channel to publish for: main, or an open pull request.
type channelOf struct {
	channel, branch string
	// name is what the list calls it.
	name string
	// head is the newest commit of a pull request, empty for main.
	head   string
	number int
	// dependabot says it is a pull request of Dependabot's, which is
	// never published, see openPull.
	dependabot bool
}

// channelsOf are main and the open pull requests, main first. A branch's
// builds are those of the first pull request GitHub lists for it, as
// build-plan has it. A second one of the same branch has no build of its
// own, and taking it for one would publish the first's again on every run.
func channelsOf(open []openPull, log io.Writer) []channelOf {
	channels := []channelOf{{channel: "main", branch: "main", name: "main"}}
	seen := map[string]bool{"main": true}
	for _, p := range open {
		if seen[p.branch] {
			fmt.Fprintf(log, "pr-%d: its branch %s is another channel's, whose builds it is\n", p.number, p.branch)
			continue
		}
		seen[p.branch] = true
		channels = append(channels, channelOf{channel: "pr-" + strconv.Itoa(p.number), branch: p.branch, head: p.head, number: p.number,
			name: p.name(), dependabot: p.dependabot})
	}
	slices.SortStableFunc(channels, func(a, b channelOf) int { return cmp.Compare(a.number, b.number) })
	return channels
}

// name is what the list calls the pull request: its number and the first
// line of its title, which a step's outputs hold on one line.
func (p openPull) name() string {
	title := p.title
	if i := strings.IndexAny(title, "\r\n"); i >= 0 {
		title = title[:i]
	}
	return fmt.Sprintf("#%d %s", p.number, strings.TrimSpace(title))
}

// mark is one Ready to update to of a commit, and when it was set.
type mark struct {
	state string
	at    time.Time
}

// verdict is what became of the publishing of a build.
type verdict struct {
	// state is the newest mark, empty when nothing was said.
	state string
	// failed is how often in a row it failed for no fault of the build.
	failed int
}

// verdictOf reads a commit's marks, the newest first, since started, when
// the build they are about was started last. A mark from before is about
// an earlier build of the commit, so a build run again starts afresh.
func verdictOf(marks []mark, started time.Time) verdict {
	var v verdict
	for i, m := range marks {
		if m.at.Before(started) {
			break
		}
		if i == 0 {
			v.state = m.state
		}
		if m.state == "failure" || m.state == "success" {
			break
		}
		if m.state == "error" {
			v.failed++
		}
	}
	return v
}

// over says whether the build is left alone: it was refused, which ends
// the same way every time, or GitHub or Apple failed it publishTries times.
func (v verdict) over() bool {
	return v.state == "failure" || v.state == "error" && v.failed >= publishTries
}

// waitingBuild is a channel's newest finished build that is not up yet.
type waitingBuild struct {
	channelOf
	run buildsRun
	// gone says its zip is no longer kept, so it cannot be published.
	gone bool
	// again says it was left alone and is tried again by hand, so its
	// commit still carries why.
	again bool
}

// waitingBuildOf is the newest finished build of a channel, when that is
// not up. up is the channel's entry, empty when it has none. A run that
// left no zip is a commit that needed no build, and the build before it is
// the channel's newest.
func waitingBuildOf(gh releaseHub, c channelOf, up updates.Build, retry bool, log io.Writer) (waitingBuild, bool, error) {
	no := func(format string, args ...any) (waitingBuild, bool, error) {
		fmt.Fprintf(log, c.channel+": "+format+"\n", args...)
		return waitingBuild{}, false, nil
	}
	runs, err := gh.finished(c.branch)
	if err != nil {
		return waitingBuild{}, false, err
	}
	for _, r := range runs {
		if up.Commit != "" && strings.HasPrefix(r.commit, up.Commit) {
			return no("%s is up", up.Commit)
		}
		// One made before the build that is up never takes its place, see
		// orderEntry.
		if !up.Made.IsZero() && !r.created.After(up.Made) {
			return no("%s is up, which was made after %s", up.Commit, r.commit)
		}
		kept, gone, err := gh.builds(r.id)
		if err != nil {
			return waitingBuild{}, false, err
		}
		if kept+gone == 0 {
			continue
		}
		// GitHub reports a tag pushed with the name of a branch as a push
		// to that branch, at any commit, and a branch can be rewritten.
		ours, err := held(gh, c, r.commit)
		if err != nil {
			return waitingBuild{}, false, err
		}
		if !ours {
			fmt.Fprintf(log, "%s: %s is not in its history, so it is not its build\n", c.channel, r.commit)
			continue
		}
		marks, err := gh.marks(r.commit)
		if err != nil {
			return waitingBuild{}, false, err
		}
		v := verdictOf(marks, r.started)
		if v.over() && !retry {
			return no("the publish of %s failed, see its %s. Start publish.yml by hand with retry to try it again", r.commit, readyContext)
		}
		fmt.Fprintf(log, "%s: the build of %s, run %s, is not up yet\n", c.channel, r.commit, r.id)
		return waitingBuild{channelOf: c, run: r, gone: kept == 0, again: v.over()}, true, nil
	}
	return no("it has no finished build that is not up")
}

// held says whether a build of commit belongs to its channel: main's
// history holds it, or the history of the pull request's newest commit.
func held(gh releaseHub, c channelOf, commit string) (bool, error) {
	head := c.head
	if c.channel == "main" {
		var err error
		if head, err = gh.mainCommit(); err != nil {
			return false, fmt.Errorf("main's commit cannot be read: %w", err)
		}
	}
	if head == "" {
		return false, fmt.Errorf("the newest commit of %s is not known", c.channel)
	}
	if head == commit {
		return true, nil
	}
	status, err := gh.compare(commit, head)
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%s cannot be compared with the newest commit of %s: %w", commit, c.channel, err)
	}
	return status == "identical" || status == "ahead", nil
}

// entryOf is a channel's entry among the release's files, empty when it
// has none, or one no app would take, which a publish replaces. Any branch
// can write the release, so an entry says nothing unless it is signed.
func entryOf(gh releaseHub, public ed25519.PublicKey, all []hubAsset, channel string) (updates.Build, error) {
	i := slices.IndexFunc(all, func(a hubAsset) bool { return a.name == "channel-"+channel+".json" })
	if i < 0 {
		return updates.Build{}, nil
	}
	data, err := gh.download(all[i])
	if err != nil {
		return updates.Build{}, err
	}
	b, err := goodEntry(public, data)
	if err != nil || b.Channel != channel {
		return updates.Build{}, nil
	}
	return b, nil
}

// waitingBuilds are the newest finished builds of the channels that are
// not up yet, main first, or of the one channel only. A pull request of
// Dependabot's has none. A channel that
// cannot be read is said and left to the next run, and holds up no other.
// When none waits and one could not be read, that is an error, so the run
// does not say all is well.
func waitingBuilds(gh releaseHub, public ed25519.PublicKey, only string, retry bool, log io.Writer) ([]waitingBuild, error) {
	open, err := gh.openPulls()
	if err != nil {
		return nil, err
	}
	all, err := gh.assets()
	if err != nil {
		return nil, err
	}
	var waiting []waitingBuild
	var failed error
	for _, c := range channelsOf(open, log) {
		if only != "" && c.channel != only {
			continue
		}
		// Publishing signs a build with Tim's Developer ID and offers it on
		// Updates, and what Dependabot brings in is a stranger's new code
		// that nobody has read. Merged, it goes out as main.
		if c.dependabot {
			fmt.Fprintf(log, "%s: Dependabot opened it, so it is never published\n", c.channel)
			continue
		}
		up, err := entryOf(gh, public, all, c.channel)
		if err == nil {
			var w waitingBuild
			var ok bool
			if w, ok, err = waitingBuildOf(gh, c, up, retry, log); ok {
				waiting = append(waiting, w)
			}
		}
		if err != nil {
			fmt.Fprintf(log, "::warning::Whether a build of %s waits cannot be read: %v\n", c.channel, err)
			failed = errors.Join(failed, fmt.Errorf("%s: %w", c.channel, err))
		}
	}
	if len(waiting) > 0 {
		return waiting, nil
	}
	return nil, failed
}

// publishWaiting names the channels to publish, for a job of each. It
// reads and writes nothing else, so the job it runs in holds no key and
// no token that can write.
//
// A channel whose publish job has not found a Mac yet is left out: that
// job asks what to publish once it has one, so it takes the newest build
// by itself. So is one whose job began after this build ended, which has
// seen it. On 2 December 2026 a build waited for a Mac twice, once for the
// build before it and once for itself, and Tim saw it "being built" for
// twenty minutes, PR #151. Should such a job never finish, the next run
// looks again.
func publishWaiting(gh releaseHub, public ed25519.PublicKey, retry bool, log io.Writer) ([]string, error) {
	waiting, err := waitingBuilds(gh, public, "", retry, log)
	if err != nil || len(waiting) == 0 {
		return nil, err
	}
	jobs, err := gh.publishing()
	if err != nil {
		// A Mac too many, never a build too few.
		fmt.Fprintf(log, "::warning::The publishes under way cannot be read: %v\n", err)
	}
	var channels []string
	for _, w := range waiting {
		if slices.ContainsFunc(jobs, func(j publishJob) bool {
			return j.channel == w.channel && (j.began.IsZero() || w.run.ended.Before(j.began))
		}) {
			fmt.Fprintf(log, "%s: a publish of it is under way and takes this build\n", w.channel)
			continue
		}
		channels = append(channels, w.channel)
	}
	return channels, nil
}

// toPublish is a build to publish: which channel, which version, which
// commit, from GitHub's record of the run and nothing the build wrote.
type toPublish struct {
	waitingBuild
	version, zip string
}

// publishNext says which build of a channel to publish now, once a job
// holds the channel's queue and a Mac, or none. An earlier job may have
// put it up since publishWaiting looked, or a newer build may have
// finished, and the job then publishes that one. A build that cannot be
// published says why on its commit.
func publishNext(gh releaseHub, public ed25519.PublicKey, channel string, retry bool, run string, log io.Writer) (toPublish, bool, error) {
	waiting, err := waitingBuilds(gh, public, channel, retry, log)
	if err != nil || len(waiting) == 0 {
		return toPublish{}, false, err
	}
	w := waiting[0]
	if w.gone {
		return toPublish{}, false, gh.setReady(w.run.commit, "failure",
			"Not published: GitHub no longer keeps the build, run Builds to update to again", run)
	}
	// The version build-plan named the build by, by the same rule.
	version, err := buildVersion(gh, w.channel, w.run.commit)
	if err != nil {
		return toPublish{}, false, errors.Join(err, notPublished(gh, public, w.channel, w.run.commit, nil, run))
	}
	if w.again {
		// The commit still says it failed, and so would every list
		// written meanwhile. A pending one that never ends, cancelled say,
		// is simply taken again by the next run.
		if err := gh.setReady(w.run.commit, "pending", "Being published again", run); err != nil {
			fmt.Fprintf(log, "saying on %s that it is published again failed: %v\n", w.run.commit, err)
		}
	}
	return toPublish{waitingBuild: w, version: version, zip: "app-" + w.channel + "-" + version + ".zip"}, true, nil
}

// outputs says key=value lines to the workflow's next steps, in order.
func outputs(kvs ...[2]string) error {
	if os.Getenv("GITHUB_OUTPUT") == "" {
		return errors.New("GITHUB_OUTPUT is not set, so the steps after this one cannot be told")
	}
	for _, kv := range kvs {
		if err := output(kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

func publishWaitingCommand(args []string) error {
	fs := flag.NewFlagSet("publish-waiting", flag.ExitOnError)
	retry := fs.Bool("retry", false, "also the builds left alone because their publish failed")
	_ = fs.Parse(args)
	public, err := publicKey()
	if err != nil {
		return err
	}
	if public == nil {
		fmt.Println("::notice::No update key yet, so nothing is published.")
		return outputs([2]string{"channels", "[]"})
	}
	gh := gitHubFromEnv()
	defer gh.sayAsked(os.Stdout)
	channels, err := publishWaiting(gh, public, *retry, os.Stdout)
	if err != nil {
		return err
	}
	if len(channels) == 0 {
		channels = []string{}
		fmt.Println("::notice::Nothing waits to be published.")
	}
	list, err := json.Marshal(channels)
	if err != nil {
		return err
	}
	return outputs([2]string{"channels", string(list)})
}

func publishNextCommand(args []string) error {
	fs := flag.NewFlagSet("publish-next", flag.ExitOnError)
	channel := fs.String("channel", "", "main, or pr- and the pull request's number")
	retry := fs.Bool("retry", false, "also a build left alone because its publish failed")
	run := fs.String("run", "", "the address of the run, which a mark links to")
	_ = fs.Parse(args)
	if !updates.ValidChannel(*channel) {
		return errors.New("publish-next needs -channel")
	}
	public, err := publicKey()
	if err != nil {
		return err
	}
	if public == nil {
		return outputs([2]string{"run", "false"})
	}
	gh := gitHubFromEnv()
	defer gh.sayAsked(os.Stdout)
	next, ok, err := publishNext(gh, public, *channel, *retry, *run, os.Stdout)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Printf("::notice::Nothing of %s waits to be published any more.\n", *channel)
		return outputs([2]string{"run", "false"})
	}
	sha := next.run.commit
	fmt.Printf("%s is %s, for %s\n", sha, next.version, next.channel)
	return outputs(
		[2]string{"run", "true"},
		[2]string{"channel", next.channel},
		[2]string{"name", next.name},
		[2]string{"version", next.version},
		[2]string{"commit", sha[:min(len(sha), 12)]},
		[2]string{"sha", sha},
		[2]string{"zip", next.zip},
		// The run whose zip it is, and when that run was made, which a
		// run made again keeps, signed as the build's order.
		[2]string{"from", next.run.id},
		[2]string{"made", next.run.created.UTC().Format(time.RFC3339)},
	)
}
