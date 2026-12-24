package main

import (
	"bytes"
	"crypto/ed25519"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// Writing the list takes away the entry of a pull request that is not
// open any more, says which open one has a newer commit on its way and
// which no longer merges into main, and leaves out a commit whose build
// already ended without one. It replaces only the older of the list's
// two copies, and removes what no build reaches.
//
// On the real disk: the entries are signed as files, see signed.
func TestWritingTheListSaysWhatIsComingAndTakesAwayWhatEnded(t *testing.T) {
	key := release(t)
	gh := newFakeHub(at)
	for _, channel := range []string{"main", "pr-58", "pr-59", "pr-60"} {
		gh.put("channel-"+channel+".json", entryUp(t, key, channel, at.Add(-time.Hour)), at.Add(-time.Hour))
	}
	gh.put("channels-a.json", []byte("{}"), at.Add(-2*time.Hour))
	gh.put("channels-b.json", []byte("{}"), at.Add(-time.Hour))
	gh.put("app-pr-12-0.1.0-pr12.0000000.zip", []byte("zip"), at.Add(-2*time.Hour))
	gh.main = "abc1234def56"
	built := "abc1234def56"
	gh.open = []openPull{
		{number: 58, head: headSHA, branch: "a"},
		{number: 60, head: oldSHA, branch: "c"},
	}
	gh.conflict[58] = true
	// pr-60's newest commit failed to build, so nothing is coming.
	gh.runs["c"] = []buildsRun{{id: "1", commit: oldSHA, status: "completed", conclusion: "failure"}}
	gh.gone = []endedPull{{59, true}}
	tr := fakeTrees{{built, headSHA}: {"cmd/speakertrail-app/main.go"}, {built, oldSHA}: {"internal/x.go"}}
	var log strings.Builder
	none := func([]string) map[string]updates.Parts { return map[string]updates.Parts{} }
	if err := writeChannels(gh, tr, key.Public().(ed25519.PublicKey), none, at, &log); err != nil {
		t.Fatal(err)
	}
	if _, there := gh.files["channel-pr-59.json"]; there {
		t.Error("the entry of a pull request that was merged stayed")
	}
	l, err := updates.Parse(gh.files["channels-a.json"])
	if err != nil {
		t.Fatalf("the older copy is not a list: %v", err)
	}
	if string(gh.files["channels-b.json"]) != "{}" {
		t.Error("the newer copy was replaced")
	}
	var channels []string
	for _, b := range l.Channels {
		channels = append(channels, b.Channel)
	}
	slices.Sort(channels)
	if strings.Join(channels, " ") != "main pr-58 pr-60" {
		t.Errorf("the list holds %v", channels)
	}
	if b, _ := l.Find("pr-58"); b.Newest != headSHA[:12] || !b.Conflict {
		t.Errorf("pr-58: newest %q, conflict %v", b.Newest, b.Conflict)
	}
	if b, _ := l.Find("pr-60"); b.Newest != "" || b.Unbuilt != oldSHA[:12] {
		t.Errorf("pr-60's build failed, and the list says newest %q, unbuilt %q", b.Newest, b.Unbuilt)
	}
	if b, _ := l.Find("pr-58"); b.Unbuilt != "" {
		t.Errorf("pr-58's newest commit is being built, and the list says it failed, %q", b.Unbuilt)
	}
	if b, _ := l.Find("main"); b.Newest != "" {
		t.Errorf("main is built and has %q coming", b.Newest)
	}
	if l.Ended("pr-59") != "merged" {
		t.Errorf("pr-59 is said to be %q", l.Ended("pr-59"))
	}
	if got := gh.doneWith("upload"); !slices.Equal(got, []string{"upload channels-a.json"}) {
		t.Errorf("put up %v, not the older copy of the list alone", got)
	}
	if !slices.Contains(gh.doneWith("remove"), "remove app-pr-12-0.1.0-pr12.0000000.zip") {
		t.Errorf("a zip no entry points at stayed: %v", gh.doneWith("remove"))
	}
}

// main's newest commit whose build failed is said in the list, so the
// app does not call the build before it up to date. On 1 December 2026
// main's build of 8cb6345 stopped when GitHub answered 618, and the page
// said Up to date. One whose build ended well says since when it waits
// to be signed and published, so the app does not call it being built:
// on 2 December 2026 Tim read twenty minutes of waiting for a Mac as a
// build that slow (#162).
//
// On the real disk: the entry is signed as a file, see signed.
func TestWritingTheListSaysMainsNewestCommitDidNotBuild(t *testing.T) {
	key := release(t)
	ended := at.Add(-15 * time.Minute)
	for _, c := range []struct {
		state          [2]string
		newest, failed string
		built          time.Time
	}{
		{[2]string{"completed", "failure"}, "", headSHA[:12], time.Time{}},
		{[2]string{"completed", "cancelled"}, "", headSHA[:12], time.Time{}},
		{[2]string{"in_progress", ""}, headSHA[:12], "", time.Time{}},
		{[2]string{"completed", "success"}, headSHA[:12], "", ended},
	} {
		gh := newFakeHub(at)
		gh.put("channel-main.json", entryUp(t, key, "main", at.Add(-time.Hour)), at.Add(-time.Hour))
		gh.main = headSHA
		gh.runs["main"] = []buildsRun{{id: "1", commit: headSHA, status: c.state[0], conclusion: c.state[1], ended: ended}}
		none := func([]string) map[string]updates.Parts { return map[string]updates.Parts{} }
		if err := writeChannels(gh, fakeTrees{}, key.Public().(ed25519.PublicKey), none, at, io.Discard); err != nil {
			t.Fatal(err)
		}
		l, err := updates.Parse(gh.files["channels-a.json"])
		if err != nil {
			t.Fatalf("the list is not one: %v", err)
		}
		if b, _ := l.Find("main"); b.Newest != c.newest || b.Unbuilt != c.failed || !b.NewestBuilt.Equal(c.built) {
			t.Errorf("a build %v: newest %q built %v, unbuilt %q, want %q built %v, %q", c.state, b.Newest, b.NewestBuilt, b.Unbuilt, c.newest, c.built, c.failed)
		}
	}
}

// An open pull request with no build is in the list too, by its number and
// title, with the commit its first build is made of, or that this build
// failed, or neither when it only changes the docs and gets none. It was
// missing on the Updates page, and nothing said why. One of a branch that
// is another pull request's already has no build to come, so it is left out.
func TestTheListHoldsOpenPullRequestsWithNoBuild(t *testing.T) {
	key := release(t)
	gh := newFakeHub(at)
	gh.main = "abc1234def56"
	ended := at.Add(-time.Minute)
	commit := func(c string) string { return strings.Repeat(c, 40) }
	gh.open = []openPull{
		{number: 65, title: "Built, not yet signed", head: commit("5"), branch: "e"},
		{number: 64, title: "The same branch again", head: commit("3"), branch: "c"},
		{number: 63, title: "Its build failed", head: commit("3"), branch: "c"},
		{number: 62, title: "Only the docs", head: commit("2"), branch: "b"},
		{number: 61, title: "Being built\nand a second line", head: commit("1"), branch: "a"},
	}
	// GitHub lists the newest first, so the branch is 64's.
	gh.conflict[61] = true
	tr := fakeTrees{}
	for _, p := range gh.open {
		gh.bases[p.head] = "ba5e"
		tr[[2]string{"ba5e", p.head}] = []string{"internal/x.go"}
	}
	tr[[2]string{"ba5e", commit("2")}] = []string{filepath.Join("docs", "a.md")}
	gh.runs["a"] = []buildsRun{{id: "1", commit: commit("1"), status: "in_progress"}}
	gh.runs["c"] = []buildsRun{{id: "3", commit: commit("3"), status: "completed", conclusion: "failure"}}
	gh.runs["e"] = []buildsRun{{id: "5", commit: commit("5"), status: "completed", conclusion: "success", ended: ended}}
	none := func([]string) map[string]updates.Parts { return map[string]updates.Parts{} }
	if err := writeChannels(gh, tr, key.Public().(ed25519.PublicKey), none, at, io.Discard); err != nil {
		t.Fatal(err)
	}
	l, err := updates.Parse(gh.files["channels-a.json"])
	if err != nil {
		t.Fatal(err)
	}
	want := []updates.Waiting{
		{Channel: "pr-65", Name: "#65 Built, not yet signed", Newest: commit("5")[:12], NewestBuilt: ended},
		{Channel: "pr-64", Name: "#64 The same branch again", Unbuilt: commit("3")[:12]},
		{Channel: "pr-62", Name: "#62 Only the docs"},
		{Channel: "pr-61", Name: "#61 Being built", Newest: commit("1")[:12], Conflict: true},
	}
	if !slices.Equal(l.Waiting, want) {
		t.Errorf("the list says\n%+v\nwant\n%+v", l.Waiting, want)
	}
}

// A pull request Dependabot opened is in the list with no build and none
// on its way, however far its build is, since it is never published. An
// entry it has from before that goes, and its signed build with it.
//
// On the real disk: the entry is signed as a file, see signed.
func TestTheListOffersNoBuildOfDependabots(t *testing.T) {
	key := release(t)
	gh := newFakeHub(at)
	gh.main = "abc1234def56"
	gh.put("channel-pr-59.json", entryUp(t, key, "pr-59", at.Add(-time.Hour)), at.Add(-time.Hour))
	gh.open = []openPull{
		{number: 60, title: "Bump two", head: oldSHA, branch: "dependabot/npm", dependabot: true},
		{number: 59, title: "Bump the go group", head: headSHA, branch: "dependabot/go", dependabot: true},
	}
	gh.bases[oldSHA] = "ba5e"
	tr := fakeTrees{{"ba5e", oldSHA}: {"internal/x.go"}}
	gh.runs["dependabot/npm"] = []buildsRun{{id: "1", commit: oldSHA, status: "in_progress"}}
	none := func([]string) map[string]updates.Parts { return map[string]updates.Parts{} }
	if err := writeChannels(gh, tr, key.Public().(ed25519.PublicKey), none, at, io.Discard); err != nil {
		t.Fatal(err)
	}
	l, err := updates.Parse(gh.files["channels-a.json"])
	if err != nil {
		t.Fatal(err)
	}
	want := []updates.Waiting{{Channel: "pr-60", Name: "#60 Bump two"}, {Channel: "pr-59", Name: "#59 Bump the go group"}}
	if len(l.Channels) != 0 || !slices.Equal(l.Waiting, want) {
		t.Errorf("the list offers %+v and says waiting\n%+v\nwant\n%+v", l.Channels, l.Waiting, want)
	}
	if _, there := gh.files["channel-pr-59.json"]; there {
		t.Error("the entry of a build of Dependabot's stayed")
	}
}

// A build whose publish GitHub or Apple failed is still coming, until it
// failed publishTries times. One that was refused is not, and a build run
// again after that is.
func TestAPublishThatIsTriedAgainIsStillComing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		marks []mark
		gone  bool
	}{
		{"nothing said yet", nil, false},
		{"refused", []mark{{"failure", at}}, true},
		{"failed once", []mark{{"error", at}}, false},
		{"failed twice, now going", []mark{{"pending", at}, {"error", at}, {"error", at}}, false},
		{"failed three times", []mark{{"error", at}, {"error", at}, {"error", at}}, true},
		{"three times before the build was run again", []mark{{"error", at.Add(-2 * time.Hour)}, {"error", at.Add(-2 * time.Hour)}, {"error", at.Add(-2 * time.Hour)}}, false},
		{"refused before the build was run again", []mark{{"failure", at.Add(-2 * time.Hour)}}, false},
	} {
		gh := newFakeHub(at)
		gh.runs["main"] = []buildsRun{{id: "1", commit: headSHA, status: "completed", conclusion: "success", started: at.Add(-time.Hour)}}
		gh.marked[headSHA] = c.marks
		if gone, _, why := ended(gh, headSHA); gone != c.gone {
			t.Errorf("%s: gone %v, want %v: %s", c.name, gone, c.gone, why)
		}
	}
}

// A publish that has waited for the environment for half an hour is
// cancelled, and one that waited less is not.
func TestAPublishStuckBeforeTheEnvironmentIsCancelled(t *testing.T) {
	t.Parallel()
	gh := newFakeHub(at)
	gh.waits = []waitingRun{{1, at.Add(-31 * time.Minute)}, {2, at.Add(-5 * time.Minute)}}
	var log strings.Builder
	if err := unstick(gh, at, &log); err != nil {
		t.Fatal(err)
	}
	if got := gh.doneWith("cancel"); !slices.Equal(got, []string{"cancel 1"}) {
		t.Errorf("cancelled %v", got)
	}
}

// GitHub answered an upload with 502 and kept its name with nothing
// behind it, as it did a build's zip on 23 December 2026. That copy of
// the list is the last one put up and no list at all, so the next write
// takes its place and never the whole copy's, however often GitHub
// fails, and a publish reads the whole one.
//
// On the real disk: release-now writes files for the steps after it.
func TestACopyGitHubFailedToTakeNeverCostsTheOther(t *testing.T) {
	t.Parallel()
	gh := newFakeHub(at)
	whole := []byte(`{"channels":[]}`)
	gh.put("channels-a.json", whole, at.Add(-time.Hour))
	gh.put("channels-b.json", []byte("older"), at.Add(-2*time.Hour))
	gh.empty["channels-a.json"], gh.empty["channels-b.json"] = true, true
	for range 3 {
		if err := uploadList(gh, []byte("new"), io.Discard); err != nil {
			t.Fatal(err)
		}
		if got := gh.files["channels-a.json"]; !bytes.Equal(got, whole) {
			t.Fatalf("the whole copy became %q", got)
		}
	}
	out := t.TempDir()
	if err := releaseNow(gh, "main", out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(out, channelsNow)); err != nil || !bytes.Equal(got, whole) {
		t.Errorf("a publish reads the list %q, %v", got, err)
	}
	gh.empty = map[string]bool{}
	if err := uploadList(gh, []byte("new"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if a, b := gh.files["channels-a.json"], gh.files["channels-b.json"]; !bytes.Equal(a, whole) || string(b) != "new" {
		t.Errorf("once GitHub takes files again the copies are %q and %q", a, b)
	}
}
