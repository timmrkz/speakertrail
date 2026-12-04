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

// No job asks Ubuntu's mirror for anything. The Linux jobs that need
// system packages, the go job and the walks, run in the CI image, which
// has them, see docker/ci/Dockerfile. A slow mirror held the walks past
// their limit (#163's bridge, 3 December 2026), and a cache of what apt
// fetched still had apt ask the mirror. So no step of any workflow runs
// apt, and the two jobs run in the image ci-image.yml names.
//
// On the real disk: what is read is the repository's own workflows.
func TestNoJobAsksAMirror(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", ".github", "workflows")
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("found no workflows: %v", err)
	}
	type job struct {
		Needs     any `yaml:"needs"`
		Container struct {
			Image string `yaml:"image"`
		} `yaml:"container"`
		Steps []struct {
			Name string            `yaml:"name"`
			Uses string            `yaml:"uses"`
			Run  string            `yaml:"run"`
			With map[string]string `yaml:"with"`
		} `yaml:"steps"`
	}
	var ci map[string]job
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Jobs map[string]job `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &wf); err != nil {
			t.Fatalf("%s: %v", filepath.Base(f), err)
		}
		for name, j := range wf.Jobs {
			for _, s := range j.Steps {
				if aptCall.MatchString(s.Run) || strings.Contains(s.Run, "--with-deps") {
					t.Errorf("the step %q of %s in %s runs apt, which asks Ubuntu's mirror: put the package in docker/ci/Dockerfile", s.Name, name, filepath.Base(f))
				}
			}
		}
		if filepath.Base(f) == "ci.yml" {
			ci = wf.Jobs
		}
	}
	for name, image := range map[string]string{"go": "checkers", "bridge": "walks"} {
		if got, want := ci[name].Container.Image, "${{ needs.image.outputs."+image+" }}"; got != want {
			t.Errorf("ci.yml's job %s runs in %q, not in the CI image %s", name, got, want)
		}
	}
	// make looks for Node before it builds anything, and the image has
	// none, so a job in it that runs make sets Node up first, by
	// .github/actions/prepare with its input node, or itself.
	for name, j := range ci {
		if j.Container.Image == "" {
			continue
		}
		node := false
		for _, s := range j.Steps {
			if strings.HasPrefix(s.Uses, "actions/setup-node@") || s.Uses == "./.github/actions/prepare" && s.With["node"] != "" {
				node = true
			}
			if strings.Contains(s.Run, "make ") && !node {
				t.Errorf("ci.yml's job %s runs make in the CI image, which has no Node, before setup-node", name)
			}
		}
	}
}

// aptCall is a command that runs apt or apt-get, whatever its options.
var aptCall = regexp.MustCompile(`(^|[\s/;&|(])apt(-get)?\s`)

// The CI image brings the Go that go.mod names, so a job in it tests
// with that Go and downloads none. Ported from FrameFairy.
//
// On the real disk: what is read is the repository's own go.mod and CI image.
func TestTheCIImageBringsTheGoOfGoMod(t *testing.T) {
	t.Parallel()
	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	want := "none"
	if m := regexp.MustCompile(`(?m)^go (\d+\.\d+)`).FindSubmatch(mod); m != nil {
		want = string(m[1])
	}
	docker, err := os.ReadFile(filepath.Join("..", "..", "docker", "ci", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	image := "none"
	if m := regexp.MustCompile(`(?m)^FROM golang:(\d+\.\d+)[.-]`).FindSubmatch(docker); m != nil {
		image = string(m[1])
	}
	if image != want {
		t.Errorf("the CI image brings Go %s, and go.mod names %s", image, want)
	}
}

// The CI image carries golangci-lint at the version the Makefile pins,
// and CI refuses to fetch one the image lacks. So a version raised in one
// place and not the other turns this test red on the pull request that
// raises it, rather than the go job after the merge. Ported from
// FrameFairy.
//
// On the real disk: what is read is the repository's own Makefile and CI
// image.
func TestTheCIImageCarriesTheGolangciLintTheMakefilePins(t *testing.T) {
	t.Parallel()
	read := func(name ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, name...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	docker := read("docker", "ci", "Dockerfile")
	if !regexp.MustCompile(`(?m)^ENV SPEAKERTRAIL_CI_TOOLS=/opt/ci-tools$`).MatchString(docker) {
		t.Error("the CI image does not say where golangci-lint is, ENV SPEAKERTRAIL_CI_TOOLS=/opt/ci-tools")
	}
	carries := "none"
	if m := regexp.MustCompile(`/opt/ci-tools/golangci-lint-(\d+\.\d+\.\d+)/golangci-lint`).FindStringSubmatch(docker); m != nil {
		carries = m[1]
	}
	pins := "none"
	if m := regexp.MustCompile(`(?m)^GOLANGCI_LINT_VERSION := (\S+)$`).FindStringSubmatch(read("Makefile")); m != nil {
		pins = m[1]
	}
	if carries != pins {
		t.Errorf("the Makefile pins golangci-lint %s, and the CI image carries %s", pins, carries)
	}
}

// Every job takes Node from .node-version, the full version, and the CI
// image lends the same Node to the build of its walks. A workflow that
// names a Node of its own would test with another. Ported from FrameFairy.
//
// On the real disk: what is read is the repository's own workflows,
// actions, .node-version and CI image.
func TestNodeIsPinnedOnce(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	b, err := os.ReadFile(filepath.Join(root, ".node-version"))
	if err != nil {
		t.Fatal(err)
	}
	node := strings.TrimSpace(string(b))
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(node) {
		t.Errorf(".node-version holds %q, want a full version like 22.23.5", node)
	}
	files, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, name := range []string{"action.yml", "action.yaml"} {
		found, err := filepath.Glob(filepath.Join(root, ".github", "actions", "*", name))
		if err != nil {
			t.Fatal(err)
		}
		actions = append(actions, found...)
	}
	for _, f := range append(files, actions...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if regexp.MustCompile(`(?m)^\s*node-version:`).Match(b) {
			t.Errorf("%s names a Node of its own: take it from node-version-file: .node-version", f)
		}
	}
	docker, err := os.ReadFile(filepath.Join(root, "docker", "ci", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	image := "none"
	if m := regexp.MustCompile(`(?m)^FROM node:([0-9.]+)-`).FindSubmatch(docker); m != nil {
		image = string(m[1])
	}
	if image != node {
		t.Errorf("the CI image lends Node %s, and .node-version says %s", image, node)
	}
}
