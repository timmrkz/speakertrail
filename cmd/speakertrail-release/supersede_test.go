package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// A newer build of a branch cancels the publish of an older build of it
// that still waits for a Mac, as bf087f8's held PR #151's queue for
// 98cd3b0 on 2 December 2026. The publish of another branch, of a newer
// build, of the build itself, and a run whose title names no build are
// left alone.
func TestANewerBuildCancelsTheOlderPublishStillWaitingForAMac(t *testing.T) {
	t.Parallel()
	gh := newFakeHub(at)
	gh.macWaits = []publishWait{
		{id: 1, title: publishTitle("claude/a", 100)},
		{id: 2, title: publishTitle("claude/b", 90)},
		{id: 3, title: publishTitle("claude/a", 300)},
		{id: 4, title: publishTitle("claude/a", 200)},
		{id: 5, title: "Publish builds"},
		{id: 6, title: publishTitle("claude/a-b", 50)},
		{id: 7, title: publishTitle("claude/a", 150)},
	}
	var log strings.Builder
	if err := supersede(gh, "claude/a", 200, &log); err != nil {
		t.Fatal(err)
	}
	if got := gh.doneWith("cancel"); !slices.Equal(got, []string{"cancel 1", "cancel 7"}) {
		t.Errorf("cancelled %v", got)
	}
	if !strings.Contains(log.String(), "::notice::Publish run 1") {
		t.Errorf("the log says %q", log.String())
	}
}

// A title reads back as the branch and the run it was written with, and
// one that is not such a title reads as none.
func TestAPublishTitleReadsBack(t *testing.T) {
	t.Parallel()
	// publish.yml's run-name writes it so, see internal/workflows.
	if got := publishTitle("b", 3); got != "Publish b from run 3" {
		t.Errorf("the title is %q", got)
	}
	for _, c := range []struct {
		branch string
		run    int64
	}{{"main", 1}, {"claude/project-thread-cnrcj2", 46912708845}, {"dependabot/go_modules/x-1.2", 7}} {
		b, r, ok := readPublishTitle(publishTitle(c.branch, c.run))
		if !ok || b != c.branch || r != c.run {
			t.Errorf("%q read back as %q, %d, %v", publishTitle(c.branch, c.run), b, r, ok)
		}
	}
	for _, title := range []string{"Publish builds", "Publish  from run 3", "Publish a from run", "Publish a from run x",
		"Publish a from run -4", "Publish a b from run 4", "publish a from run 4", ""} {
		if b, r, ok := readPublishTitle(title); ok {
			t.Errorf("%q read as %q, %d", title, b, r)
		}
	}
}

// GitHub's runs of publish.yml, queued, in progress and pending, are read with
// their jobs, and a run whose publish job has no runner and has not
// ended waits, for a Mac or for the branch's queue. A run listed under
// both is read once.
func TestPublishesWaitingAreReadFromTheirJobs(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.Path+"?"+r.URL.Query().Get("status"))
		switch r.URL.Path + "?" + r.URL.Query().Get("status") {
		case "/repos/o/r/actions/workflows/publish.yml/runs?queued":
			_, _ = io.WriteString(w, `{"workflow_runs": [{"id": 1, "display_title": "Publish a from run 9"}]}`)
		case "/repos/o/r/actions/workflows/publish.yml/runs?pending":
			_, _ = io.WriteString(w, `{"workflow_runs": [{"id": 2, "display_title": "Publish b from run 8"}]}`)
		case "/repos/o/r/actions/workflows/publish.yml/runs?in_progress":
			_, _ = io.WriteString(w, `{"workflow_runs": [{"id": 3, "display_title": "Publish c from run 7"},
				{"id": 1, "display_title": "Publish a from run 9"}, {"id": 4, "display_title": "Publish d from run 6"}]}`)
		case "/repos/o/r/actions/runs/1/jobs?":
			_, _ = io.WriteString(w, `{"jobs": [{"name": "built", "status": "completed", "runner_id": 5},
				{"name": "publish", "status": "queued", "runner_id": 0}]}`)
		case "/repos/o/r/actions/runs/2/jobs?":
			// Pending in the branch's queue has no runner either.
			_, _ = io.WriteString(w, `{"jobs": [{"name": "publish", "status": "pending", "runner_id": 0}]}`)
		case "/repos/o/r/actions/runs/3/jobs?":
			_, _ = io.WriteString(w, `{"jobs": [{"name": "publish", "status": "queued", "runner_id": 12}]}`)
		case "/repos/o/r/actions/runs/4/jobs?":
			// Skipped, a run that built nothing, has ended without a runner.
			_, _ = io.WriteString(w, `{"jobs": [{"name": "publish", "status": "completed", "runner_id": 0}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	g := &restGitHub{api: srv.URL, repo: "o/r", token: "token", client: srv.Client(), release: devBuilds}
	got, err := g.publishesWaiting()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []publishWait{{id: 1, title: "Publish a from run 9"}, {id: 2, title: "Publish b from run 8"}}) {
		t.Errorf("waiting for a Mac: %+v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if n := strings.Count(strings.Join(asked, " "), "/actions/runs/1/jobs"); n != 1 {
		t.Errorf("run 1's jobs were read %d times: %v", n, asked)
	}
}
