package main

import (
	"crypto/ed25519"
	"io"
	"os"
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
		data, err := os.ReadFile(signed(t, channel, channel))
		if err != nil {
			t.Fatal(err)
		}
		gh.put("channel-"+channel+".json", data, at.Add(-time.Hour))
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
	gh.runs[oldSHA] = [2]string{"completed", "failure"}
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
	if !slices.Contains(gh.doneWith("rename"), "rename channels.next.json channels.json") {
		t.Errorf("channels.json was not renamed into place: %v", gh.doneWith(""))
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
		data, err := os.ReadFile(signed(t, "main", "main"))
		if err != nil {
			t.Fatal(err)
		}
		gh.put("channel-main.json", data, at.Add(-time.Hour))
		gh.main = headSHA
		gh.runs[headSHA], gh.ran[headSHA] = c.state, ended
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
