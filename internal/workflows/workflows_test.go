package workflows

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// read is a path a Go test names to read a file of the interface or the
// docs, relative to the repository's root however many ../ lead there.
var read = regexp.MustCompile(`"(?:\.\./)*((?:web|docs)/[^"]+)"`)

// A pull request starts the Go tests only when it changes Go, by the
// filters of the job changes in ci.yml, and Go is no file of web/ and
// none of the docs. So a Go test that reads one would not run on the pull
// request that changes it, and main would find out after the merge.
// Every file of web/ a Go test reads or web/embed.go embeds is in the
// filter goread, beside go, and no Go test reads the docs.
//
// On the real disk: what is read is the repository's own tests and CI.
func TestWhatAGoTestReadsStartsIt(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	b, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var ci struct {
		Jobs map[string]struct {
			Steps []struct {
				ID   string            `yaml:"id"`
				With map[string]string `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &ci); err != nil {
		t.Fatal(err)
	}
	var filters map[string][]string
	for _, s := range ci.Jobs["changes"].Steps {
		if s.ID == "filter" {
			if err := yaml.Unmarshal([]byte(s.With["filters"]), &filters); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(filters["goread"]) == 0 {
		t.Fatal("ci.yml's job changes has no filter goread, so this test reads it wrong")
	}
	starts := func(file string) bool {
		for _, p := range filters["goread"] {
			for _, glob := range braces(p) {
				if ok, _ := path.Match(glob, file); ok {
					return true
				}
			}
		}
		return false
	}
	// The Go of web/ embeds a folder that only make fills, and the go job
	// does not run make: the file committed there, .keep, is what Go reads.
	// Each folder embedded is also what this test checks itself on, since
	// no Go test reads a file of web/ yet.
	src, err := os.ReadFile(filepath.Join(root, "web", "embed.go"))
	if err != nil {
		t.Fatal(err)
	}
	embeds := regexp.MustCompile(`(?m)^//go:embed (.+)$`).FindAllStringSubmatch(string(src), -1)
	if len(embeds) == 0 {
		t.Fatal("web/embed.go embeds nothing, so this test reads it wrong")
	}
	for _, e := range embeds {
		for _, p := range strings.Fields(e[1]) {
			file := "web/" + strings.TrimPrefix(p, "all:") + "/.keep"
			if !starts(file) {
				t.Errorf("web/embed.go embeds %s, and ci.yml's filter goread leaves out %s: a pull request that removes it starts no Go test. Add it there", p, file)
			}
		}
	}
	if m := read.FindStringSubmatch(`os.ReadFile("../../web/embed.go")`); m == nil || !starts(m[1]) {
		t.Fatalf("this test does not see that a Go test reading web/embed.go is started by goread, %q", m)
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) && p != root {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if filepath.ToSlash(rel) == "internal/workflows/workflows_test.go" {
			return nil
		}
		for _, m := range read.FindAllStringSubmatch(string(src), -1) {
			file := m[1]
			switch {
			case strings.HasPrefix(file, "docs/"):
				t.Errorf("%s reads %s, and a pull request of the docs starts no Go test", rel, file)
			case !starts(file):
				t.Errorf("%s reads %s, which ci.yml's filter goread leaves out: a pull request that changes it starts no Go test. Add it there", rel, file)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// braces spells out a glob's one {a,b} the way the filter reads it.
func braces(glob string) []string {
	i, j := strings.Index(glob, "{"), strings.Index(glob, "}")
	if i < 0 || j < i {
		return []string{glob}
	}
	var out []string
	for _, alt := range strings.Split(glob[i+1:j], ",") {
		out = append(out, glob[:i]+alt+glob[j+1:])
	}
	return out
}

// Every job of every workflow has a limit of its own, so a test that
// hangs is stopped in minutes rather than holding its runner for
// GitHub's six hours. A job that calls another workflow takes the limits
// of that one's jobs. See the ci skill and #81.
//
// On the real disk: what is read is the repository's own workflows.
func TestEveryJobHasALimit(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", ".github", "workflows")
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	yamls, err2 := filepath.Glob(filepath.Join(dir, "*.yaml"))
	files = append(files, yamls...)
	if err != nil || err2 != nil || len(files) == 0 {
		t.Fatalf("found no workflows: %v %v", err, err2)
	}
	jobs := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Jobs map[string]struct {
				Uses    string `yaml:"uses"`
				Timeout any    `yaml:"timeout-minutes"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &wf); err != nil {
			t.Fatalf("%s: %v", filepath.Base(f), err)
		}
		for name, job := range wf.Jobs {
			jobs++
			if job.Uses == "" && job.Timeout == nil {
				t.Errorf("the job %s of %s has no timeout-minutes, so a hang holds its runner for six hours", name, filepath.Base(f))
			}
		}
	}
	if jobs == 0 {
		t.Error("found no jobs in the workflows")
	}
}

// The macos job of ci.yml runs on a scarce Mac, so it starts on a pull
// request only when Go changed, and tests only the packages that differ
// there, by the rule of
// speakertrail-release mac-packages, never a list written into the job
// and never every package, ./..., by hand (#81).
//
// On the real disk: what is read is the repository's own CI.
func TestTheMacJobTestsWhatDiffersOnAMac(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			If    string `yaml:"if"`
			Steps []struct {
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	job, ok := wf.Jobs["macos"]
	if !ok {
		t.Fatal("ci.yml has no job macos")
	}
	// A change to the interface alone starts no Mac: builds.yml makes the
	// app with it on a Mac already, and the publish waits for a Mac that
	// this job would hold.
	if job.If != "needs.changes.outputs.go == 'true'" {
		t.Errorf("macos starts on %q, not on Go alone", job.If)
	}
	asked := false
	for _, s := range job.Steps {
		if strings.Contains(s.Run, "mac-packages") {
			asked = true
		}
		if strings.Contains(s.Run, "go test") && strings.Contains(s.Run, "./...") {
			t.Errorf("the step %q of macos tests every package itself, instead of what mac-packages gives", s.Name)
		}
	}
	if !asked {
		t.Error("no step of macos asks speakertrail-release mac-packages which packages to test")
	}
}

// What a job of ci.yml found kept in GitHub's cache it puts in without
// asking a mirror, since a slow mirror stopped a job at its limit
// (#163's bridge, 3 December 2026). A step that runs on a cache hit
// updates no package lists and gives apt no source but the kept files:
// given a mirror as well, apt fetched from it every kept file whose
// version the mirror also had. And Playwright's headless shell, which the
// walks run, is kept too, so it is not downloaded on every run.
//
// On the real disk: what is read is the repository's own CI.
func TestWhatIsKeptIsPutInWithoutAMirror(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string            `yaml:"name"`
				If   string            `yaml:"if"`
				Uses string            `yaml:"uses"`
				Run  string            `yaml:"run"`
				With map[string]string `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	hits := 0
	for name, job := range wf.Jobs {
		for _, s := range job.Steps {
			if !strings.Contains(s.If, "cache-hit == 'true'") {
				continue
			}
			hits++
			if strings.Contains(s.Run, "apt-get update") || strings.Contains(s.Run, "apt update") {
				t.Errorf("the step %q of %s reads the package lists from a mirror though its packages were kept", s.Name, name)
			}
			for _, cmd := range strings.Split(s.Run, "&&") {
				if !aptCall.MatchString(cmd) {
					continue
				}
				if !strings.Contains(cmd, "-o Dir::Etc::SourceList=/dev/null") || !strings.Contains(cmd, "-o Dir::Etc::SourceParts=/dev/null") {
					t.Errorf("the step %q of %s lets apt reach a mirror for what was kept: %s", s.Name, name, strings.TrimSpace(cmd))
				}
			}
		}
	}
	if hits == 0 {
		t.Error("no step of ci.yml runs on a cache hit, so this test reads it wrong")
	}
	// The shell is restored, and saved by main under the same key, or
	// the restore would never find it.
	var restored, saved string
	for _, s := range wf.Jobs["bridge"].Steps {
		if !strings.Contains(s.With["path"], ".cache/ms-playwright") {
			continue
		}
		switch {
		case strings.HasPrefix(s.Uses, "actions/cache/restore@"):
			restored = s.With["key"]
		case strings.HasPrefix(s.Uses, "actions/cache/save@") && strings.Contains(s.If, "github.ref == 'refs/heads/main'"):
			saved = s.With["key"]
		}
	}
	if restored == "" {
		t.Error("the bridge job downloads Playwright's headless shell on every run instead of restoring it from the cache")
	}
	if saved != restored {
		t.Errorf("main saves Playwright's headless shell as %q but the bridge job restores %q", saved, restored)
	}
}

// aptCall is a command that runs apt or apt-get, whatever its options.
var aptCall = regexp.MustCompile(`(^|[\s/])apt(-get)?\s`)
