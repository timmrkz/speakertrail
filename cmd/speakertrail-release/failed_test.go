package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeIssues is GitHub as far as telling of a failure asks it, in
// memory, and what was done to it, in order.
type fakeIssues struct {
	jobs   map[int64][]job // a run to its jobs that failed
	lost   map[int64][]job // a run to its jobs that got no machine
	issues map[string]int  // the open issues a workflow opened, by title
	down   bool
	did    []string
	ids    int
}

func (f *fakeIssues) failing() error {
	if f.down {
		return errors.New("GitHub answered 503 Service Unavailable")
	}
	return nil
}

func (f *fakeIssues) failedJobs(run int64) ([]job, error) { return f.jobs[run], f.failing() }

func (f *fakeIssues) noMachine(run int64) ([]job, error) { return f.lost[run], f.failing() }

func (f *fakeIssues) openIssue(title string) (int, error) { return f.issues[title], f.failing() }

func (f *fakeIssues) newIssue(title, body string, labels []string) (int, error) {
	if err := f.failing(); err != nil {
		return 0, err
	}
	f.ids++
	if f.issues == nil {
		f.issues = map[string]int{}
	}
	f.issues[title] = f.ids
	f.did = append(f.did, fmt.Sprintf("open #%d %q %v\n%s", f.ids, title, labels, body))
	return f.ids, nil
}

func (f *fakeIssues) comment(number int, body string) error {
	if err := f.failing(); err != nil {
		return err
	}
	f.did = append(f.did, fmt.Sprintf("comment #%d\n%s", number, body))
	return nil
}

// night is when a scheduled run ran, for the line it adds.
var night = time.Date(2026, 11, 22, 2, 37, 0, 0, time.UTC)

// The first night a workflow fails opens its issue, with the run, the
// commit and the jobs that failed. Each night after it adds a line to
// that issue while it is open, and a run that failed with no job to
// blame still says where to look.
func TestAFailedNightOpensItsIssueAndTheNextAddsToIt(t *testing.T) {
	t.Parallel()
	gh := &fakeIssues{jobs: map[int64][]job{
		101: {{name: "go", url: "https://j/1"}, {name: "npm", url: "https://j/2"}},
	}}
	var log strings.Builder
	if err := failed(gh, "Security", "https://github.com/o/r/actions/runs/101", "0123456789abcdef", night, &log); err != nil {
		t.Fatal(err)
	}
	if err := failed(gh, "Security", "https://github.com/o/r/actions/runs/102", "fedcba9876543210", night.AddDate(0, 0, 1), &log); err != nil {
		t.Fatal(err)
	}
	if len(gh.did) != 2 {
		t.Fatalf("GitHub was asked %d things, want an issue and a comment:\n%s", len(gh.did), strings.Join(gh.did, "\n"))
	}
	opened, again := gh.did[0], gh.did[1]
	for _, want := range []string{
		`open #1 "Security failed on main" [security priority/important size/medium]`,
		"## Seen\n\n- 2026-11-22, [run](https://github.com/o/r/actions/runs/101), commit 0123456: failed [`go`](https://j/1), [`npm`](https://j/2)\n",
		"## Cause\n\nNot known yet.",
	} {
		if !strings.Contains(opened, want) {
			t.Errorf("the issue opened as\n%s\nwhich does not hold\n%s", opened, want)
		}
	}
	if want := "comment #1\nFailed again:\n\n- 2026-11-23, [run](https://github.com/o/r/actions/runs/102), commit fedcba9: no job says it failed, so read the run"; again != want {
		t.Errorf("the second night said\n%s\nwant\n%s", again, want)
	}
	if want := "::error::Security failed, told in issue #1.\n::error::Security failed again, told in issue #1.\n"; log.String() != want {
		t.Errorf("the log said\n%s\nwant\n%s", log.String(), want)
	}
}

// Each workflow has an issue of its own, so a known flaw and a failing
// test are not one thing to fix.
func TestEachWorkflowFailsInAnIssueOfItsOwn(t *testing.T) {
	t.Parallel()
	gh := &fakeIssues{issues: map[string]int{"CI failed on main": 7}}
	if err := failed(gh, "Security", "https://github.com/o/r/actions/runs/5", "c", night, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(gh.did) != 1 || !strings.HasPrefix(gh.did[0], `open #1 "Security failed on main"`) {
		t.Errorf("GitHub was asked %q, want a new issue for Security", gh.did)
	}
}

// After a merge, a run that got no Mac is no failure to fix, so nothing is
// told. One in which a test failed too is told, by what failed.
func TestARunThatGotNoMacIsNotToldAsAFailure(t *testing.T) {
	t.Parallel()
	gh := &fakeIssues{
		jobs: map[int64][]job{6: {{name: "go", url: "https://j/1"}}},
		lost: map[int64][]job{5: {{name: "macos"}}, 6: {{name: "macos"}}},
	}
	for _, run := range []string{"5", "6"} {
		if err := failed(gh, "CI", "https://github.com/o/r/actions/runs/"+run, "c", night, &strings.Builder{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(gh.did) != 1 || !strings.HasPrefix(gh.did[0], `open #1 "CI failed on main" [tests priority/important size/medium]`) ||
		!strings.Contains(gh.did[0], "failed [`go`](https://j/1)\n") {
		t.Errorf("GitHub was asked %q, want one issue, for the run whose test failed", gh.did)
	}
}

// Only CI's Mac job is tried again at night, so any other job that got no
// machine is told: a weekly scan that did not happen is not a clean one.
func TestAnyOtherJobThatGotNoMachineIsTold(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		workflow string
		lost     []job
	}{
		{"Security", []job{{name: "go"}}},
		{"CI", []job{{name: "macos"}, {name: "web"}}},
	} {
		gh := &fakeIssues{lost: map[int64][]job{5: c.lost}}
		if err := failed(gh, c.workflow, "https://github.com/o/r/actions/runs/5", "c", night, &strings.Builder{}); err != nil {
			t.Fatal(err)
		}
		if len(gh.did) != 1 {
			t.Errorf("%s with %v on no machine did %q, want an issue", c.workflow, c.lost, gh.did)
		}
	}
}

// The command fails with GitHub down, so the run stays red and its log
// says why, and refuses an address that names no run.
func TestTellingAFailureFailsLoudly(t *testing.T) {
	t.Parallel()
	err := failed(&fakeIssues{down: true}, "W", "https://github.com/o/r/actions/runs/5", "c", night, &strings.Builder{})
	if err == nil {
		t.Error("with GitHub down, the failure was said to be told")
	}
	if err := failedCommand([]string{"-workflow", "W", "-run", "https://github.com/o/r/actions/runs/", "-commit", "c"}, &fakeIssues{}, night, &strings.Builder{}); err == nil {
		t.Error("an address with no run's number was taken")
	}
	if err := failedCommand([]string{"-workflow", "W"}, &fakeIssues{}, night, &strings.Builder{}); err == nil {
		t.Error("a command with no run and no commit was taken")
	}
}

// Over GitHub's REST API: only an open issue a workflow opened, with the
// very title, is written into, never a pull request or a longer title,
// on whatever page it is, and only the jobs that failed are named.
func TestTheRESTClientTellsAFailure(t *testing.T) {
	t.Parallel()
	page := make([]string, 100)
	for i := range page {
		page[i] = fmt.Sprintf(`{"number": %d, "title": "Security failed on main, once"}`, 100+i)
	}
	page[3] = `{"number": 103, "title": "Security failed on main", "pull_request": {}}`
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		switch {
		case strings.HasPrefix(r.URL.Path, "/repos/o/r/actions/runs/6/jobs"):
			_, _ = io.WriteString(w, `{"jobs": [{"name": "go", "conclusion": "failure", "html_url": "https://j/1"},
				{"name": "npm", "conclusion": "success", "html_url": "https://j/2"}, {"name": "tell", "conclusion": null},
				{"name": "image", "conclusion": "timed_out", "html_url": "https://j/3"},
				{"name": "bridge", "conclusion": "cancelled", "runner_id": 9, "html_url": "https://j/4"},
				{"name": "macos", "conclusion": "cancelled", "runner_id": 0, "html_url": "https://j/5"},
				{"name": "CI passed", "conclusion": "failure", "runner_id": 9, "html_url": "https://j/6"}]}`)
		case r.Method == http.MethodGet && r.URL.Query().Get("page") == "1":
			_, _ = io.WriteString(w, "["+strings.Join(page, ",")+"]")
		case r.Method == http.MethodGet:
			_, _ = io.WriteString(w, `[{"number": 7, "title": "Security failed on main"}]`)
		default:
			_, _ = io.WriteString(w, `{"number": 8}`)
		}
	}))
	defer srv.Close()
	gh := &restGitHub{api: srv.URL, repo: "o/r", token: "token", client: srv.Client()}
	if jobs, err := gh.failedJobs(6); err != nil || fmt.Sprint(jobs) != "[{0 go https://j/1} {0 image https://j/3} {0 bridge https://j/4}]" {
		t.Errorf("the failed jobs are %v, %v", jobs, err)
	}
	if n, err := gh.openIssue("Security failed on main"); err != nil || n != 7 {
		t.Errorf("the open issue is #%d, %v, want #7", n, err)
	}
	if n, err := gh.newIssue("T", "B", []string{"security"}); err != nil || n != 8 {
		t.Errorf("the new issue is #%d, %v, want #8", n, err)
	}
	if err := gh.comment(7, "Again"); err != nil {
		t.Error(err)
	}
	want := []string{
		"GET /repos/o/r/actions/runs/6/jobs?filter=latest&per_page=100",
		"GET /repos/o/r/issues?creator=github-actions%5Bbot%5D&page=1&per_page=100&state=open",
		"GET /repos/o/r/issues?creator=github-actions%5Bbot%5D&page=2&per_page=100&state=open",
		`POST /repos/o/r/issues {"body":"B","labels":["security"],"title":"T"}`,
		`POST /repos/o/r/issues/7/comments {"body":"Again"}`,
	}
	if got := strings.Join(asked, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("GitHub was asked\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}
