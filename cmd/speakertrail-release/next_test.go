package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// upSHA is the commit of the entries signed makes.
const upSHA = "abc1234def56" + "7890123456789012345678901234"

// entryUp is a channel's signed entry of a build of upSHA, whose run was
// made at.
//
// On the real disk: the entry is signed as a file, see signed.
func entryUp(t *testing.T, key ed25519.PrivateKey, channel string, made time.Time) []byte {
	t.Helper()
	data, err := os.ReadFile(signed(t, channel, channel))
	if err != nil {
		t.Fatal(err)
	}
	var b updates.Build
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	b.Made = made
	b.Order = updates.SignOrder(key, b)
	return mustMarshal(t, b)
}

// built puts a build of commit on a branch, made hours before at.
func (f *fakeHub) built(branch, id, commit string, hours int) {
	made := at.Add(-time.Duration(hours) * time.Hour)
	f.runs[branch] = append(f.runs[branch], buildsRun{id: id, commit: commit, status: "completed", conclusion: "success",
		created: made, started: made, ended: made.Add(5 * time.Minute)})
	f.kept[id] = 1
	f.tree[commit+":"+updates.VersionFile] = []byte("package main\n\nconst appVersion = \"0.3.0\"\n")
}

// Every run publishes each channel's newest finished build that is not
// up, whatever started it, so a build whose own run GitHub dropped is
// published by the next.
//
// On the real disk: the entries are signed as files, see signed.
func TestEveryChannelsNewestFinishedBuildIsPublished(t *testing.T) {
	key := release(t)
	public := key.Public().(ed25519.PublicKey)
	marks := func(states ...string) []mark {
		var all []mark
		for _, s := range states {
			all = append(all, mark{s, at})
		}
		return all
	}
	for _, c := range []struct {
		name  string
		set   func(gh *fakeHub)
		retry bool
		// want is the commit published for pr-58, empty for none.
		want string
		// marked is what is said on a commit.
		marked []string
	}{
		{"no build yet", func(*fakeHub) {}, false, "", nil},
		{"a first build", func(gh *fakeHub) { gh.built("small", "7", headSHA, 1) }, false, headSHA, nil},
		{"the build that is up", func(gh *fakeHub) {
			gh.put("channel-pr-58.json", entryUp(t, key, "pr-58", at.Add(-time.Hour)), at)
			gh.built("small", "7", upSHA, 1)
		}, false, "", nil},
		{"one newer than the build that is up", func(gh *fakeHub) {
			gh.put("channel-pr-58.json", entryUp(t, key, "pr-58", at.Add(-2*time.Hour)), at)
			gh.built("small", "7", headSHA, 1)
			gh.built("small", "6", upSHA, 2)
		}, false, headSHA, nil},
		// The run of the build that is up was started again and is not
		// done, so the newest finished one is an older one.
		{"one older than the build that is up", func(gh *fakeHub) {
			gh.put("channel-pr-58.json", entryUp(t, key, "pr-58", at.Add(-time.Hour)), at)
			gh.built("small", "6", oldSHA, 2)
		}, false, "", nil},
		// Any branch can write the release. An entry nobody signed that
		// names the newest commit must not keep its build away.
		{"an entry that is not signed", func(gh *fakeHub) {
			gh.put("channel-pr-58.json", bytes.Replace(entryUp(t, key, "pr-58", at.Add(9*time.Hour)), []byte(upSHA[:12]), []byte(headSHA[:12]), 1), at)
			gh.built("small", "7", headSHA, 1)
		}, false, headSHA, nil},
		{"an entry with no claim, which says any commit", func(gh *fakeHub) {
			var b updates.Build
			if err := json.Unmarshal(entryUp(t, key, "pr-58", at), &b); err != nil {
				t.Fatal(err)
			}
			b.Commit, b.Claim, b.Order, b.Stored = headSHA[:12], "", "", nil
			gh.put("channel-pr-58.json", mustMarshal(t, b), at)
			gh.built("small", "7", headSHA, 1)
		}, false, headSHA, nil},
		{"a commit that needed no build", func(gh *fakeHub) {
			gh.built("small", "7", headSHA, 1)
			gh.kept["7"] = 0
			gh.built("small", "6", oldSHA, 2)
		}, false, oldSHA, nil},
		// A tag pushed with the branch's name, or a branch rewritten.
		{"a commit the pull request does not hold", func(gh *fakeHub) {
			gh.built("small", "8", "3333333333333333333333333333333333333333", 1)
			gh.built("small", "7", headSHA, 2)
		}, false, headSHA, nil},
		{"one that was refused", func(gh *fakeHub) {
			gh.built("small", "7", headSHA, 1)
			gh.marked[headSHA] = marks("failure")
		}, false, "", nil},
		{"one that was refused, by hand", func(gh *fakeHub) {
			gh.built("small", "7", headSHA, 1)
			gh.marked[headSHA] = marks("failure")
		}, true, headSHA, []string{"ready " + headSHA + " pending Being published again"}},
		{"one GitHub failed twice", func(gh *fakeHub) {
			gh.built("small", "7", headSHA, 1)
			gh.marked[headSHA] = marks("error", "error")
		}, false, headSHA, nil},
		{"one GitHub failed three times", func(gh *fakeHub) {
			gh.built("small", "7", headSHA, 1)
			gh.marked[headSHA] = marks("error", "error", "error")
		}, false, "", nil},
		{"one tried again by hand that never ended", func(gh *fakeHub) {
			gh.built("small", "7", headSHA, 1)
			gh.marked[headSHA] = marks("pending", "failure")
		}, false, headSHA, nil},
		{"one whose zip is gone", func(gh *fakeHub) {
			gh.built("small", "7", headSHA, 80)
			gh.kept["7"], gh.expired["7"] = 0, 1
		}, false, "", []string{"ready " + headSHA + " failure Not published: GitHub no longer keeps the build, run Builds to update to again"}},
		// The app's version at the commit cannot be read.
		{"one GitHub does not answer about", func(gh *fakeHub) {
			gh.built("small", "7", headSHA, 1)
			clear(gh.tree)
		}, false, "", []string{"ready " + headSHA + " error Not published: a step failed, it is tried again by itself"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			gh := newFakeHub(at)
			gh.main = upSHA
			gh.open = []openPull{{number: 58, title: "Small things\r\nand more", head: headSHA, branch: "small"}}
			gh.histories[headSHA] = []string{oldSHA, upSHA}
			c.set(gh)
			waiting, err := publishWaiting(gh, public, c.retry, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			if want := c.want != "" || c.marked != nil; slices.Contains(waiting, "pr-58") != want || len(waiting) > 1 {
				t.Errorf("the channels to publish are %v, want pr-58 %v", waiting, want)
			}
			if got := gh.doneWith(""); len(got) != 0 {
				t.Errorf("asking which channels wait did %q, and its job may write nothing", got)
			}
			next, ok, err := publishNext(gh, public, "pr-58", c.retry, "", io.Discard)
			if (err != nil) != (c.name == "one GitHub does not answer about") {
				t.Fatal(err)
			}
			if ok != (c.want != "") || next.run.commit != c.want {
				t.Errorf("published %v %q, want %q", ok, next.run.commit, c.want)
			}
			if ok && (next.version != "0.3.0-pr58."+c.want[:7] || next.zip != "app-pr-58-"+next.version+".zip" || next.name != "#58 Small things" || next.channel != "pr-58") {
				t.Errorf("published as %+v", next)
			}
			if got := gh.doneWith("ready"); !slices.Equal(got, c.marked) {
				t.Errorf("marked %q, want %q", got, c.marked)
			}
		})
	}
}

// main is published by its own history, whatever a tag with its name
// says, and first. A channel GitHub does not answer for holds up no other,
// and is an error only when nothing else is left to do.
func TestAChannelThatCannotBeReadHoldsUpNoOther(t *testing.T) {
	key := release(t)
	public := key.Public().(ed25519.PublicKey)
	gh := newFakeHub(at)
	gh.main = headSHA
	gh.open = []openPull{{number: 9, title: "Nine", head: oldSHA, branch: "nine"}, {number: 4, title: "Four", head: oldSHA, branch: "four"}}
	gh.built("main", "8", "3333333333333333333333333333333333333333", 1)
	gh.built("main", "7", headSHA, 2)
	gh.built("nine", "6", oldSHA, 1)
	gh.unread["four"] = true
	var log strings.Builder
	got, err := publishWaiting(gh, public, false, &log)
	if err != nil || !slices.Equal(got, []string{"main", "pr-9"}) {
		t.Errorf("the channels to publish are %v, %v", got, err)
	}
	if !strings.Contains(log.String(), "::warning::Whether a build of pr-4 waits cannot be read") {
		t.Errorf("nothing says pr-4 could not be read:\n%s", log.String())
	}
	if next, ok, err := publishNext(gh, public, "main", false, "", io.Discard); err != nil || !ok || next.run.id != "7" || next.name != "main" {
		t.Errorf("main publishes %+v, %v, %v", next, ok, err)
	}
	gh.runs = map[string][]buildsRun{}
	if got, err := publishWaiting(gh, public, false, io.Discard); err == nil {
		t.Errorf("a channel that could not be read left the run saying all is well, %v", got)
	}
}

// A pull request Dependabot opened is never published, by the clock, by
// its own job or by hand: publishing signs the build with Tim's Developer
// ID and offers it on Updates, and nobody has read what is new in it yet.
// Once merged it goes out as main.
func TestABuildOfDependabotsIsNeverPublished(t *testing.T) {
	key := release(t)
	public := key.Public().(ed25519.PublicKey)
	gh := newFakeHub(at)
	gh.open = []openPull{
		{number: 59, title: "Bump the go group", head: headSHA, branch: "dependabot/go", dependabot: true},
		{number: 58, title: "Small things", head: oldSHA, branch: "small"},
	}
	gh.built("dependabot/go", "8", headSHA, 1)
	gh.built("small", "7", oldSHA, 1)
	for _, retry := range []bool{false, true} {
		if got, err := publishWaiting(gh, public, retry, io.Discard); err != nil || !slices.Equal(got, []string{"pr-58"}) {
			t.Errorf("the channels to publish are %v, %v, want pr-58 alone", got, err)
		}
		if next, ok, err := publishNext(gh, public, "pr-59", retry, "", io.Discard); err != nil || ok {
			t.Errorf("published %+v, %v", next, err)
		}
	}
}

// A Mac is scarce, so none is asked for when a job that will publish the
// same build is on its way to one, or began after the build was done.
func TestNoMacIsAskedForWhenOneIsOnItsWay(t *testing.T) {
	key := release(t)
	ended := at.Add(-55 * time.Minute)
	for _, c := range []struct {
		name string
		jobs []publishJob
		want bool
	}{
		{"none under way", nil, true},
		{"one that waits for a Mac", []publishJob{{channel: "pr-58"}}, false},
		{"one that began after the build ended", []publishJob{{"pr-58", ended.Add(time.Second)}}, false},
		{"one that began before the build ended", []publishJob{{"pr-58", ended.Add(-time.Second)}}, true},
		{"one of another channel", []publishJob{{channel: "main"}}, true},
	} {
		gh := newFakeHub(at)
		gh.open = []openPull{{number: 58, title: "Small things", head: headSHA, branch: "small"}}
		gh.built("small", "7", headSHA, 1)
		gh.publishes = c.jobs
		got, err := publishWaiting(gh, key.Public().(ed25519.PublicKey), false, io.Discard)
		if err != nil || (len(got) == 1) != c.want {
			t.Errorf("%s: the channels to publish are %v, %v", c.name, got, err)
		}
	}
}

// The jobs that publish are read from GitHub's runs of publish.yml, one
// for each channel, by the name the workflow gives them. One with no
// runner waits, one that ended is gone, and a run listed under two states
// is read once. What was asked is counted, with what GitHub says is left.
func TestThePublishesUnderWayAreReadFromTheirJobs(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Limit", "1000")
		w.Header().Set("X-RateLimit-Remaining", "988")
		switch r.URL.Path + "?" + r.URL.Query().Get("status") {
		case "/repos/o/r/actions/workflows/publish.yml/runs?queued":
			_, _ = io.WriteString(w, `{"workflow_runs": [{"id": 1}]}`)
		case "/repos/o/r/actions/workflows/publish.yml/runs?in_progress":
			_, _ = io.WriteString(w, `{"workflow_runs": [{"id": 1}, {"id": 2}]}`)
		case "/repos/o/r/actions/workflows/publish.yml/runs?pending":
			_, _ = io.WriteString(w, `{"workflow_runs": []}`)
		case "/repos/o/r/actions/runs/1/jobs?":
			_, _ = io.WriteString(w, `{"jobs": [{"name": "plan", "status": "in_progress", "runner_id": 5, "started_at": "2026-12-02T15:00:00Z"},
				{"name": "Publish main", "status": "queued", "runner_id": 0, "started_at": "2026-12-02T15:00:00Z"},
				{"name": "Publish pr-5", "status": "completed", "runner_id": 6, "started_at": "2026-12-02T15:00:00Z"}]}`)
		case "/repos/o/r/actions/runs/2/jobs?":
			_, _ = io.WriteString(w, `{"jobs": [{"name": "Publish pr-6", "status": "in_progress", "runner_id": 7, "started_at": "2026-12-02T15:21:00Z"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	g := &restGitHub{api: srv.URL, repo: "o/r", client: srv.Client(), release: devBuilds}
	got, err := g.publishing()
	if err != nil {
		t.Fatal(err)
	}
	if want := []publishJob{{channel: "main"}, {"pr-6", time.Date(2026, 12, 2, 15, 21, 0, 0, time.UTC)}}; !slices.Equal(got, want) {
		t.Errorf("under way are %+v, want %+v", got, want)
	}
	var log strings.Builder
	g.sayAsked(&log)
	if want := "Asked GitHub 5 times. 988 of 1000 are left this hour.\n"; log.String() != want {
		t.Errorf("said %q, want %q", log.String(), want)
	}
}

// Who opened a pull request is GitHub's word for it, the login of the
// app Dependabot, which no person can have: a login holds no brackets. A
// branch anybody named dependabot/ is a person's pull request like any
// other.
func TestDependabotIsKnownByWhoOpenedThePullRequest(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[
			{"number": 3, "user": {"login": "dependabot[bot]"}, "head": {"ref": "dependabot/go", "sha": "c", "repo": {"full_name": "o/r"}}},
			{"number": 2, "user": {"login": "somebody"}, "head": {"ref": "dependabot/mine", "sha": "b", "repo": {"full_name": "o/r"}}}]`)
	}))
	defer srv.Close()
	gh := &restGitHub{api: srv.URL, repo: "o/r", client: srv.Client()}
	got, err := gh.openPulls()
	want := []openPull{{number: 3, head: "c", branch: "dependabot/go", dependabot: true}, {number: 2, head: "b", branch: "dependabot/mine"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("the open pull requests are %+v, %v, want %+v", got, err, want)
	}
}
