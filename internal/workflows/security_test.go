package workflows

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// calling is what the tests below read of a workflow: when it runs, and
// what each job needs, may do, calls and runs.
type calling struct {
	On          any               `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Name        string            `yaml:"name"`
		Needs       any               `yaml:"needs"`
		If          string            `yaml:"if"`
		Uses        string            `yaml:"uses"`
		Permissions map[string]string `yaml:"permissions"`
		Timeout     int               `yaml:"timeout-minutes"`
		Forgiven    any               `yaml:"continue-on-error"`
		Steps       []step            `yaml:"steps"`
	} `yaml:"jobs"`
}

// readCalling reads a workflow by its file.
//
// On the real disk: what is read is the repository's own workflow.
func readCalling(t *testing.T, path string) calling {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var wf calling
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatalf("%s: %v", filepath.Base(path), err)
	}
	return wf
}

// words are the names under a key of YAML that takes one or a list.
func words(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		var all []string
		for _, x := range v {
			all = append(all, fmt.Sprint(x))
		}
		return all
	}
	return nil
}

// tellsItself are the workflows on a schedule with no job tell, each with
// how it tells of a failure instead.
var tellsItself = map[string]string{
	"publish.yml": "marks the commit it could not publish, and the next run, half an hour later, tries again, see next.go",
}

// A workflow that runs on a schedule runs where nobody waits on it, so
// when it fails on main it tells of itself: its last job, tell, needs
// every other job, runs only when one of them failed on main in a run
// nobody stopped, and calls
// tell.yml, the one place that has speakertrail-release open the
// workflow's issue or add the run to it. A run by hand on a branch is its
// session's to read, and a run that was stopped is no failure. See
// failed.go in cmd/speakertrail-release. Ported from FrameFairy, but for
// tellsItself: publish.yml runs twice an hour here and tells of a publish
// that failed itself.
//
// ci.yml tells of itself the same way, though it runs on every push:
// after a merge nobody waits on main's run either. On 9 December 2026 two
// pull requests, each green alone, left main with a test that did not
// compile, and it stayed so for three days.
func TestARunOnMainThatFailsTellsOfItself(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", ".github", "workflows")
	tellYML := readCalling(t, filepath.Join(root, "tell.yml"))
	told := false
	for _, j := range tellYML.Jobs {
		for _, s := range j.Steps {
			told = told || strings.HasPrefix(s.Run, "speakertrail-release failed ")
		}
	}
	on, _ := tellYML.On.(map[string]any)
	if _, called := on["workflow_call"]; !called || !told {
		t.Error("tell.yml is not a workflow to call that runs speakertrail-release failed")
	}
	files, err := filepath.Glob(filepath.Join(root, "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	scheduled, exempt := 0, 0
	for _, f := range files {
		wf := readCalling(t, f)
		on, _ := wf.On.(map[string]any)
		name := filepath.Base(f)
		if _, ok := on["schedule"]; !ok && name != "ci.yml" {
			continue
		}
		scheduled++
		tell, ok := wf.Jobs["tell"]
		if tellsItself[name] != "" {
			if ok {
				t.Errorf("%s has a job tell, so take it out of tellsItself", name)
			}
			exempt++
			continue
		}
		if !ok {
			t.Errorf("%s runs on main where nobody waits on it and has no job tell, so a failure on main reaches nobody", name)
			continue
		}
		needs := words(tell.Needs)
		for job := range wf.Jobs {
			if job != "tell" && !slices.Contains(needs, job) {
				t.Errorf("%s: tell does not need %s, so its failure is told by nobody", name, job)
			}
		}
		if want := "!cancelled() && failure() && github.ref == 'refs/heads/main'"; tell.If != want {
			t.Errorf("%s: tell runs if %q, want %q", name, tell.If, want)
		}
		if tell.Uses != "./.github/workflows/tell.yml" {
			t.Errorf("%s: tell uses %q, not tell.yml", name, tell.Uses)
		}
		// A called workflow may ask for no more than its caller grants,
		// or the run fails before any job starts and tells nobody.
		for what, may := range tellYML.Permissions {
			if tell.Permissions[what] != may {
				t.Errorf("%s: tell grants %s %q, tell.yml asks for %q", name, what, tell.Permissions[what], may)
			}
		}
	}
	if exempt != len(tellsItself) {
		t.Errorf("tellsItself names %d workflows, and %d of them run on a schedule", len(tellsItself), exempt)
	}
	if scheduled == exempt {
		t.Error("found no workflow that tells of itself, and security.yml is one")
	}
}

// What we depend on is scanned when it changes and every week: the lock
// files of Go and of the interface each start security.yml on a pull
// request, and so does the CI image, whose Go and osv-scanner it runs.
// All three scanners run, over both lock files where a scanner is told
// which, and no failure of one is passed over: none is switched off or
// forgiven, and each is stopped by a limit of its own before its job's.
// GitHub calls a job over its limit cancelled, which is no failure to the
// job tell, and a step over its limit failed. Ours, FrameFairy has no
// such test.
func TestWhatWeDependOnIsScanned(t *testing.T) {
	t.Parallel()
	wf := readCalling(t, filepath.Join("..", "..", ".github", "workflows", "security.yml"))
	on, _ := wf.On.(map[string]any)
	if _, ok := on["schedule"]; !ok {
		t.Error("security.yml does not run every week, so a flaw found in what we already have reaches nobody")
	}
	pr, _ := on["pull_request"].(map[string]any)
	paths := words(pr["paths"])
	// The interface's files by their folder: this test names them and
	// reads none, so none belongs in ci.yml's filter goread, which starts
	// a Mac, see TestWhatAGoTestReadsStartsIt.
	for folder, files := range map[string][]string{
		"":                          {"go.mod", "go.sum"},
		"web/":                      {"package.json", "package-lock.json", "audit-ci.jsonc"},
		"docker/ci/":                {"Dockerfile"},
		".github/workflows/":        {"security.yml"},
		"cmd/speakertrail-release/": {"malicious.go"},
	} {
		for _, file := range files {
			if !slices.Contains(paths, folder+file) {
				t.Errorf("a pull request that changes %s does not start security.yml", folder+file)
			}
		}
	}
	limits := map[string]int{}
	for _, scan := range []struct{ job, name, when, run string }{
		{"go", "govulncheck", "", "go run golang.org/x/vuln/cmd/govulncheck@v"},
		// After govulncheck even when that failed.
		{"go", "osv-scanner", "${{ !cancelled() }}", "go run ./cmd/speakertrail-release malicious -scanner "},
		{"npm", "npm audit", "", "npx --no-install audit-ci --config audit-ci.jsonc"},
	} {
		i := slices.IndexFunc(wf.Jobs[scan.job].Steps, func(s step) bool { return s.Name == scan.name })
		if i < 0 {
			t.Errorf("the job %s of security.yml has no step %s", scan.job, scan.name)
			continue
		}
		job, s := wf.Jobs[scan.job], wf.Jobs[scan.job].Steps[i]
		if job.If != "" || s.If != scan.when || job.Forgiven != nil || s.Forgiven != nil {
			t.Errorf("%s in security.yml may be left out or fail unheard: its job runs if %q, its step if %q, and continue-on-error is %v and %v", scan.name, job.If, s.If, job.Forgiven, s.Forgiven)
		}
		if limits[scan.job] += s.Timeout; s.Timeout == 0 || limits[scan.job] >= job.Timeout {
			t.Errorf("%s in security.yml may take %d minutes of its job's %d with the scans before it, so its job can end first, as cancelled, and tell nobody", scan.name, limits[scan.job], job.Timeout)
		}
		run := s.Run
		if !strings.Contains(run, scan.run) || strings.Contains(run, "||") {
			t.Errorf("the step %s of security.yml does not run %q and fail with it: %s", scan.name, scan.run, run)
		}
		if scan.name == "osv-scanner" && !strings.HasSuffix(run, " go.mod web/package-lock.json") {
			t.Errorf("osv-scanner does not read both lock files: %s", run)
		}
	}
}
