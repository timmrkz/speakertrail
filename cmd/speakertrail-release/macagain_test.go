package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// fakeMacs is GitHub as far as running the Mac tests again asks it.
type fakeMacs struct {
	run  int64
	over bool
	lost []job
	err  error
	ran  []int64
}

func (f *fakeMacs) mainRun() (int64, bool, error)      { return f.run, f.over, f.err }
func (f *fakeMacs) noMachine(run int64) ([]job, error) { return f.lost, nil }
func (f *fakeMacs) again(id int64) error {
	f.ran = append(f.ran, id)
	return nil
}

// Main's Mac tests run again when they got no Mac, and only then: not
// while the run goes, which GitHub refuses, and not another job that got
// no machine.
func TestMainsMacTestsRunAgainWhenTheyGotNoMac(t *testing.T) {
	t.Parallel()
	mac, other := job{id: 7, name: "macos"}, job{id: 8, name: "web"}
	for _, c := range []struct {
		name string
		gh   fakeMacs
		want []int64
		fail bool
	}{
		{"got no Mac", fakeMacs{run: 5, over: true, lost: []job{other, mac}}, []int64{7}, false},
		{"got its Mac", fakeMacs{run: 5, over: true}, nil, false},
		{"another job got no machine", fakeMacs{run: 5, over: true, lost: []job{other}}, nil, false},
		{"still running", fakeMacs{run: 5, lost: []job{mac}}, nil, false},
		{"no run at all", fakeMacs{}, nil, true},
		{"GitHub is down", fakeMacs{run: 5, over: true, lost: []job{mac}, err: errors.New("503")}, nil, true},
	} {
		err := macAgain(&c.gh, io.Discard)
		if !slices.Equal(c.gh.ran, c.want) || (err != nil) != c.fail {
			t.Errorf("%s: ran %v again, %v, want %v", c.name, c.gh.ran, err, c.want)
		}
	}
}

// Over GitHub's REST API: main's newest run by a push, and of its jobs
// only one that was cancelled with no runner got no machine. One that was
// stopped while it ran had one, and GitHub gives a job that waits runner 0
// too.
func TestTheRESTClientRunsTheMacTestsAgain(t *testing.T) {
	t.Parallel()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.RequestURI())
		switch {
		case strings.HasSuffix(r.URL.Path, "/runs"):
			_, _ = io.WriteString(w, `{"workflow_runs": [{"id": 5, "status": "completed"}]}`)
		case strings.HasSuffix(r.URL.Path, "/jobs"):
			_, _ = io.WriteString(w, `{"jobs": [
				{"id": 1, "name": "go", "conclusion": "failure", "runner_id": 3},
				{"id": 2, "name": "web", "conclusion": "cancelled", "runner_id": 4},
				{"id": 3, "name": "tell", "conclusion": "skipped", "runner_id": 0},
				{"id": 4, "name": "bridge", "conclusion": null, "runner_id": 0},
				{"id": 7, "name": "macos", "conclusion": "cancelled", "runner_id": 0, "html_url": "https://j/7"}]}`)
		default:
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	defer srv.Close()
	gh := &restGitHub{api: srv.URL, repo: "o/r", token: "token", client: srv.Client()}
	if jobs, err := gh.noMachine(5); err != nil || fmt.Sprint(jobs) != "[{7 macos https://j/7}]" {
		t.Errorf("the jobs that got no machine are %v, %v", jobs, err)
	}
	asked = nil
	if err := macAgain(gh, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /repos/o/r/actions/workflows/ci.yml/runs?branch=main&event=push&per_page=1",
		"GET /repos/o/r/actions/runs/5/jobs?filter=latest&per_page=100",
		"POST /repos/o/r/actions/jobs/7/rerun",
	}
	if !slices.Equal(asked, want) {
		t.Errorf("GitHub was asked\n%s\nwant\n%s", strings.Join(asked, "\n"), strings.Join(want, "\n"))
	}
}
