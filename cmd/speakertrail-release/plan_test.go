package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Every way a run of builds.yml can come in, and what it builds. Above
// all, a commit pushed before its pull request was opened is built by the
// opening and not by the push, and one pushed to a pull request open
// before it by the push, so no commit is built twice and none is left out,
// #93 and FrameFairy #642. The pull request of #93 was opened at 12:49:11,
// seven seconds after its push.
func TestEachCommitIsBuiltByItsPushOrItsOpening(t *testing.T) {
	t.Parallel()
	opened := time.Date(2026, 11, 24, 12, 49, 11, 0, time.UTC)
	at := func(d time.Duration) string { return strconv.FormatInt(opened.Add(d).Unix(), 10) }
	ours := []branchPull{{Number: 93, Created: opened}}
	cases := []struct {
		name  string
		run   run
		pulls []branchPull
		want  buildOf
	}{
		{"a push to main builds main",
			run{event: "push", branch: "main", sha: "a1", pushed: at(0)}, nil,
			buildOf{build: true, channel: "main", sha: "a1"}},
		{"a push before its pull request was opened is left to the opening",
			run{event: "push", branch: "work", sha: "b2", pushed: at(-7 * time.Second)}, ours,
			buildOf{}},
		{"a push in the same second as the opening is left to the opening",
			run{event: "push", branch: "work", sha: "b2", pushed: at(0)}, ours,
			buildOf{}},
		{"a push to a pull request open before it builds",
			run{event: "push", branch: "work", sha: "c3", pushed: at(time.Second)}, ours,
			buildOf{build: true, channel: "pr-93", number: "93", sha: "c3"}},
		{"a push time that is no number builds",
			run{event: "push", branch: "work", sha: "c3", pushed: "soon"}, ours,
			buildOf{build: true, channel: "pr-93", number: "93", sha: "c3"}},
		{"a push with no push time builds",
			run{event: "push", branch: "work", sha: "c3"}, ours,
			buildOf{build: true, channel: "pr-93", number: "93", sha: "c3"}},
		{"a push to a branch with no pull request builds nothing",
			run{event: "push", branch: "work", sha: "d4", pushed: at(0)}, nil,
			buildOf{}},
		{"a fork's pull request of the same branch name is not ours",
			run{event: "push", branch: "work", sha: "d4", pushed: at(time.Hour)}, []branchPull{{Number: 7, Fork: true}},
			buildOf{}},
		{"ours is found beside a fork's",
			run{event: "push", branch: "work", sha: "d4", pushed: at(time.Hour)}, []branchPull{{Number: 7, Fork: true}, {Number: 93, Created: opened}},
			buildOf{build: true, channel: "pr-93", number: "93", sha: "d4"}},
		{"an opening builds its head",
			run{event: "pull_request", action: "opened", sha: "e5", number: "93"}, nil,
			buildOf{build: true, channel: "pr-93", number: "93", sha: "e5"}},
		{"a reopening builds its head",
			run{event: "pull_request", action: "reopened", sha: "e5", number: "93"}, nil,
			buildOf{build: true, channel: "pr-93", number: "93", sha: "e5"}},
		{"a close builds nothing",
			run{event: "pull_request", action: "closed", sha: "e5", number: "93"}, nil,
			buildOf{channel: "pr-93", number: "93", sha: "e5"}},
		{"any other event builds nothing",
			run{event: "workflow_dispatch", branch: "main", sha: "f6"}, nil,
			buildOf{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			asked := false
			got, err := buildPlan(c.run, func(branch string) ([]branchPull, error) {
				asked = true
				if branch != c.run.branch {
					t.Errorf("asked for the pull requests of %q, not of %q", branch, c.run.branch)
				}
				return c.pulls, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			got.notice = ""
			if got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
			if asked != (c.run.event == "push" && c.run.branch != "main") {
				t.Errorf("asked GitHub for the branch's pull requests: %v", asked)
			}
		})
	}
}

// A run that cannot tell what it is a build of fails, rather than
// building nothing and leaving the pull request without a build.
func TestTheBuildPlanFailsWhenItCannotSay(t *testing.T) {
	t.Parallel()
	_, err := buildPlan(run{event: "push", branch: "work", sha: "a1", pushed: "1"}, func(string) ([]branchPull, error) {
		return nil, errors.New("gh: no answer")
	})
	if err == nil {
		t.Fatal("a branch whose pull requests could not be listed was decided anyway")
	}
	if _, err := buildPlan(run{event: "pull_request", action: "opened", sha: "a1"}, nil); err == nil {
		t.Fatal("a pull request's run with no number was decided anyway")
	}
	// With no branch, main would be no longer built as main.
	if _, err := buildPlan(run{event: "push", sha: "a1", pushed: "1"}, func(string) ([]branchPull, error) { return nil, nil }); err == nil {
		t.Fatal("a push that names no branch was decided anyway")
	}
}

// What builds.yml reads: every output on a line of its own, build false
// when nothing is built, and the notice where the run shows it.
func TestTheBuildPlanWritesWhatTheWorkflowReads(t *testing.T) {
	t.Parallel()
	outputs := filepath.Join(t.TempDir(), "outputs")
	var log bytes.Buffer
	b := buildOf{build: true, channel: "pr-93", number: "93", sha: "b2bbfe1", version: "0.4.0-pr93.b2bbfe1", commit: "b2bbfe1"}
	if err := b.write(&log, outputs); err != nil {
		t.Fatal(err)
	}
	if err := (buildOf{notice: "nothing to build"}).write(&log, outputs); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outputs)
	if err != nil {
		t.Fatal(err)
	}
	want := "channel=pr-93\nnumber=93\nsha=b2bbfe1\nbuild=true\nversion=0.4.0-pr93.b2bbfe1\ncommit=b2bbfe1\n" +
		"channel=\nnumber=\nsha=\nbuild=false\nversion=\ncommit=\n"
	if string(got) != want {
		t.Errorf("the outputs are\n%s\nwant\n%s", got, want)
	}
	if !strings.Contains(log.String(), "b2bbfe1 is a build of pr-93") || !strings.Contains(log.String(), "::notice::nothing to build") {
		t.Errorf("the log says %q", log.String())
	}
	if err := b.write(&log, ""); err == nil {
		t.Error("a run with no GITHUB_OUTPUT was told nothing went wrong")
	}
}

// A build is named by the app's version at the commit built, its channel
// and the commit, as the app shows it on Updates and as publish-next
// names it again. The version is read at the commit, so a pull request
// that raises it builds with its own. It was shell in builds.yml, #57.
func TestABuildIsNamedByTheVersionAtItsCommit(t *testing.T) {
	t.Parallel()
	gh := newFakeHub(at)
	const main, pull = "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", "f0e1d2c3b4a5968778695a4b3c2d1e0f12345678"
	gh.tree[main+":cmd/speakertrail-app/appfiles.go"] = []byte("package main\n\nconst appVersion = \"0.4.0\"\n")
	gh.tree[pull+":cmd/speakertrail-app/appfiles.go"] = []byte("package main\n\nconst appVersion = \"0.5.0\"\n")
	cases := []struct {
		name string
		b    buildOf
		want buildOf
	}{
		{"main", buildOf{build: true, channel: "main", sha: main},
			buildOf{build: true, channel: "main", sha: main, version: "0.4.0-main.a1b2c3d", commit: "a1b2c3d4e5f6"}},
		{"a pull request, with a version of its own", buildOf{build: true, channel: "pr-93", number: "93", sha: pull},
			buildOf{build: true, channel: "pr-93", number: "93", sha: pull, version: "0.5.0-pr93.f0e1d2c", commit: "f0e1d2c3b4a5"}},
		{"nothing", buildOf{notice: "nothing to build"}, buildOf{notice: "nothing to build"}},
	}
	for _, c := range cases {
		got, err := c.b.named(gh)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s: named %+v, want %+v", c.name, got, c.want)
		}
	}
	if _, err := (buildOf{build: true, channel: "main", sha: "0000000000"}).named(gh); err == nil {
		t.Error("a commit whose version cannot be read was named all the same")
	}
}
