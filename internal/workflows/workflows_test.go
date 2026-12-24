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
				// A folder and all in it, which path.Match does not know.
				if dir, all := strings.CutSuffix(glob, "/**"); all && (file == dir || strings.HasPrefix(file, dir+"/")) {
					return true
				}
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
// fetched still had apt ask the mirror. So no step of any workflow or of
// any action of our own runs apt, and the two jobs run in the image
// ci-image.yml names.
//
// On the real disk: what is read is the repository's own workflows and
// actions.
func TestNoJobAsksAMirror(t *testing.T) {
	t.Parallel()
	steps := allSteps(t)
	if len(steps) == 0 {
		t.Fatal("found no workflows")
	}
	for _, s := range steps {
		if aptCall.MatchString(s.Run) || strings.Contains(s.Run, "--with-deps") {
			t.Errorf("the step %q of %s runs apt, which asks Ubuntu's mirror: put the package in docker/ci/Dockerfile", s.Name, s.Where)
		}
	}
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var ci struct {
		Jobs map[string]struct {
			Container struct {
				Image string `yaml:"image"`
			} `yaml:"container"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &ci); err != nil {
		t.Fatalf("ci.yml: %v", err)
	}
	for name, image := range map[string]string{"go": "checkers", "bridge": "walks"} {
		if got, want := ci.Jobs[name].Container.Image, "${{ needs.image.outputs."+image+" }}"; got != want {
			t.Errorf("ci.yml's job %s runs in %q, not in the CI image %s", name, got, want)
		}
	}
}

// step is one step of a workflow's job or of a composite action, and
// where it is, for a message.
type step struct {
	Where string
	Name  string            `yaml:"name"`
	Uses  string            `yaml:"uses"`
	Run   string            `yaml:"run"`
	With  map[string]string `yaml:"with"`
	Env   map[string]string `yaml:"env"`
	If    string            `yaml:"if"`
	// Timeout is the step's own limit in minutes, 0 for none.
	Timeout int `yaml:"timeout-minutes"`
	// Forgiven is continue-on-error, nil when the step does not say it.
	Forgiven any `yaml:"continue-on-error"`
}

// allSteps reads every step of the workflows and of the actions of our
// own, .yml and .yaml alike.
func allSteps(t *testing.T) []step {
	t.Helper()
	root := filepath.Join("..", "..", ".github")
	var files []string
	for _, pattern := range []string{"workflows/*.yml", "workflows/*.yaml", "actions/*/action.yml", "actions/*/action.yaml"} {
		found, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	var all []step
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Jobs map[string]struct {
				Steps []step `yaml:"steps"`
			} `yaml:"jobs"`
			Runs struct {
				Steps []step `yaml:"steps"`
			} `yaml:"runs"`
		}
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		rel, _ := filepath.Rel(root, f)
		for name, j := range doc.Jobs {
			for _, s := range j.Steps {
				s.Where = rel + "'s job " + name
				all = append(all, s)
			}
		}
		for _, s := range doc.Runs.Steps {
			s.Where = rel
			all = append(all, s)
		}
	}
	return all
}

// aptCall is a command that runs apt or apt-get, whatever its options.
var aptCall = regexp.MustCompile(`(^|[\s/;&|(])apt(-get)?\s`)

// The CI image and the cloud sessions' setup script bring the very Go
// that go.mod names, its patch release too, so a job in the image tests
// with that Go and downloads none, and make in a cloud session has
// the Go it needs and fetches none. Go moves in all
// three together (Tim, 12 December 2026). Ported from FrameFairy, which holds the image to the minor version.
//
// On the real disk: what is read is the repository's own go.mod, CI image
// and setup script.
func TestTheCIImageAndCloudSessionsBringTheGoOfGoMod(t *testing.T) {
	t.Parallel()
	find := func(file, pattern string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		if m := regexp.MustCompile(pattern).FindSubmatch(b); m != nil {
			return string(m[1])
		}
		return "none"
	}
	want := find("go.mod", `(?m)^go (\d+\.\d+(?:\.\d+)?)$`)
	if image := find(filepath.Join("docker", "ci", "Dockerfile"), `(?m)^FROM golang:(\d+\.\d+(?:\.\d+)?)-`); image != want {
		t.Errorf("the CI image brings Go %s, and go.mod names %s", image, want)
	}
	if setup := find(filepath.Join("scripts", "cloud-setup.sh"), `(?m)^GO_VERSION=(\S+)$`); setup != want {
		t.Errorf("scripts/cloud-setup.sh installs Go %s, and go.mod names %s", setup, want)
	}
}

// The CI image carries the checkers at the versions the Makefile and
// security.yml need, and CI refuses to fetch one the image lacks. So a
// version raised in one place and not the other turns this test red on
// the pull request that raises it, rather than the go job or the weekly
// scan after the merge. Ported from FrameFairy.
//
// On the real disk: what is read is the repository's own Makefile, CI
// image and workflow.
func TestTheCIImageCarriesTheCheckersCIRuns(t *testing.T) {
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
		t.Error("the CI image does not say where its checkers are, ENV SPEAKERTRAIL_CI_TOOLS=/opt/ci-tools")
	}
	carries := map[string]string{}
	for _, m := range regexp.MustCompile(`/opt/ci-tools/([a-z-]+)-(\d+\.\d+\.\d+)/`).FindAllStringSubmatch(docker, -1) {
		carries[m[1]] = m[2]
	}
	for _, need := range []struct{ tool, where, text, pin string }{
		{"golangci-lint", "the Makefile", read("Makefile"), `(?m)^GOLANGCI_LINT_VERSION := (\S+)$`},
		{"osv-scanner", "security.yml", read(".github", "workflows", "security.yml"), `\$SPEAKERTRAIL_CI_TOOLS/osv-scanner-(\d+\.\d+\.\d+)/osv-scanner`},
	} {
		m := regexp.MustCompile(need.pin).FindStringSubmatch(need.text)
		if m == nil {
			t.Errorf("%s pins no %s, so this test reads it wrong", need.where, need.tool)
			continue
		}
		if carries[need.tool] != m[1] {
			t.Errorf("%s needs %s %s, and the CI image carries %q", need.where, need.tool, m[1], carries[need.tool])
		}
	}
}

// make lint fetches golangci-lint on a Mac or in a cloud session and
// checks it against a SHA-256 the Makefile keeps, one for each machine,
// never against the checksums file of the same release, which a release
// swapped on github.com would swap too. Every one names the version the
// Makefile pins, so raising it without them fails here and not on Tim's
// Mac, and Linux on Intel is the one the CI image checks.
func TestTheMakefilePinsGolangciLintBySum(t *testing.T) {
	t.Parallel()
	read := func(name ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, name...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	makefile := read("Makefile")
	version := regexp.MustCompile(`(?m)^GOLANGCI_LINT_VERSION := (\S+)$`).FindStringSubmatch(makefile)
	if version == nil {
		t.Fatal("the Makefile pins no golangci-lint")
	}
	if strings.Contains(makefile, "checksums.txt") {
		t.Error("the Makefile checks golangci-lint against the checksums file of its own release")
	}
	sums := map[string]string{}
	for _, m := range regexp.MustCompile(`\b([0-9a-f]{64})=golangci-lint-(\S+)-(\w+-\w+)\.tar\.gz\b`).FindAllStringSubmatch(makefile, -1) {
		if m[2] != version[1] {
			t.Errorf("the Makefile keeps a sum of golangci-lint %s for %s, and pins %s", m[2], m[3], version[1])
		}
		sums[m[3]] = m[1]
	}
	for _, machine := range []string{"darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64"} {
		if sums[machine] == "" {
			t.Errorf("the Makefile keeps no sum of golangci-lint for %s", machine)
		}
	}
	docker := regexp.MustCompile(`golangci-lint-\S+-linux-amd64\.tar\.gz\s*\\\s*\n\s*([0-9a-f]{64})`).FindStringSubmatch(read("docker", "ci", "Dockerfile"))
	if docker == nil || docker[1] != sums["linux-amd64"] {
		t.Errorf("the CI image checks golangci-lint for linux-amd64 by another sum than the Makefile keeps")
	}
}

// Every job takes Node from .node-version, the full version, and the CI
// image brings the same Node. A workflow that names a Node of its own
// would test with another. Ported from FrameFairy. And every job that
// sets Node up outside the image keeps it in the Actions cache by its
// version, since the runner's tool cache holds only the newest Node 22,
// and a job would download it again once a runner image moved past
// .node-version. A difference from FrameFairy, whose jobs download it
// then.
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
	kept := map[string]bool{}
	steps := allSteps(t)
	for _, s := range steps {
		if strings.HasPrefix(s.With["key"], "node-toolchain-") {
			kept[s.Where] = true
		}
	}
	for _, s := range steps {
		if !strings.HasPrefix(s.Uses, "actions/setup-node@") {
			continue
		}
		if s.With["node-version"] != "" || s.With["node-version-file"] != ".node-version" {
			t.Errorf("%s sets up a Node of its own: take it from node-version-file: .node-version", s.Where)
		}
		if !kept[s.Where] {
			t.Errorf("%s sets Node up without keeping it in the Actions cache by its version, key node-toolchain-", s.Where)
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
		t.Errorf("the CI image brings Node %s, and .node-version says %s", image, node)
	}
}

// Every image the CI image starts from is pinned to a digest, so the same
// Dockerfile always builds the same image, and only a change to the file
// moves one. Ported from FrameFairy.
//
// On the real disk: what is read is the repository's own CI image.
func TestTheCIImageStartsFromDigests(t *testing.T) {
	t.Parallel()
	docker, err := os.ReadFile(filepath.Join("..", "..", "docker", "ci", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	from := regexp.MustCompile(`(?m)^FROM\s+(\S+)`).FindAllSubmatch(docker, -1)
	if len(from) == 0 {
		t.Fatal("the CI image starts from nothing")
	}
	stages := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^FROM\s+\S+\s+AS\s+(\S+)`).FindAllSubmatch(docker, -1) {
		stages[string(m[1])] = true
	}
	for _, m := range from {
		image := string(m[1])
		if stages[image] {
			continue
		}
		if !regexp.MustCompile(`@sha256:[0-9a-f]{64}$`).MatchString(image) {
			t.Errorf("the CI image starts from %s, which is not pinned to a digest", image)
		}
	}
}

// Only the job that builds the CI image may write packages, the
// registry it keeps the image in. A job that runs in the image only reads
// it, and the runner pulls the public image with no credentials of the
// job's. No workflow hands out every permission at once.
//
// On the real disk: what is read is the repository's own workflows.
func TestOnlyTheImageJobWritesPackages(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.y*ml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("found no workflows: %v", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Permissions any `yaml:"permissions"`
			Jobs        map[string]struct {
				Permissions any `yaml:"permissions"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		name := filepath.Base(f)
		check := func(where string, p any, may bool) {
			switch p := p.(type) {
			case string:
				if p == "write-all" {
					t.Errorf("%s hands out every permission, write-all", where)
				}
			case map[string]any:
				if p["packages"] == "write" && !may {
					t.Errorf("%s writes packages, which only the job that builds the CI image may", where)
				}
			}
		}
		check(name, wf.Permissions, name == "ci-image.yml")
		for job, j := range wf.Jobs {
			check(name+"'s job "+job, j.Permissions, name == "ci-image.yml" || (name == "ci.yml" || name == "security.yml") && job == "image")
		}
	}
}

// Main runs only in a CI image main built. Any branch can push an image
// under main's tag, since a pull request runs the branch's ci-image.yml
// with packages write. So the image job hands the decision to
// speakertrail-release ci-image, as main built and signed it, which on
// main takes only an image main's ci-image.yml attested, and gives each
// image by its digest, see its tests in ciimage_test.go. Here: that the
// job calls it so, and attests on main what it built (Tim, 4 December
// 2026).
//
// On the real disk: what is read is the repository's own ci-image.yml.
func TestMainRunsOnlyInAnImageItAttested(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci-image.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Permissions map[string]string `yaml:"permissions"`
		Jobs        map[string]struct {
			Outputs map[string]string `yaml:"outputs"`
			Steps   []step            `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	j := wf.Jobs["image"]
	for _, image := range []string{"checkers", "walks"} {
		if got, want := j.Outputs[image], "${{ steps.image.outputs."+image+" }}"; got != want {
			t.Errorf("ci-image.yml hands on %s as %q, not as speakertrail-release ci-image found it, by digest", image, got)
		}
	}
	tool, found := false, false
	attested := map[string]bool{}
	for _, s := range j.Steps {
		if s.Uses == "./.github/actions/release-tool" {
			tool = true
		}
		if s.Name == "The image, unless it is there" {
			found = true
			if !tool {
				t.Error("ci-image.yml runs speakertrail-release ci-image before .github/actions/release-tool puts main's build of it on the path")
			}
			if !strings.Contains(s.Run, `speakertrail-release ci-image -repo "$GITHUB_REPOSITORY" -main="$MAIN" -signer "$SIGNER" >> "$GITHUB_OUTPUT"`) {
				t.Errorf("ci-image.yml's step image does not run speakertrail-release ci-image as main must: %s", s.Run)
			}
			if got, want := s.Env["MAIN"], "${{ github.ref == 'refs/heads/main' }}"; got != want {
				t.Errorf("ci-image.yml says it is on main by %q, want %q", got, want)
			}
			if got, want := s.Env["SIGNER"], "${{ github.server_url }}/${{ github.repository }}/.github/workflows/ci-image.yml@refs/heads/main"; got != want {
				t.Errorf("ci-image.yml takes an image attested by %q, want main's ci-image.yml, %q", got, want)
			}
		}
		if strings.HasPrefix(s.Uses, "actions/attest-build-provenance@") {
			for _, image := range []string{"checkers", "walks"} {
				built := "${{ steps.image.outputs." + image + "-built }}"
				if s.With["subject-digest"] == built && s.If == "github.ref == 'refs/heads/main' && steps.image.outputs."+image+"-built != ''" {
					attested[image] = true
				}
			}
		}
	}
	if !found {
		t.Error("ci-image.yml has no step The image, unless it is there")
	}
	for _, image := range []string{"checkers", "walks"} {
		if !attested[image] {
			t.Errorf("ci-image.yml does not attest on main the %s image it built", image)
		}
	}
	for _, p := range []string{"id-token", "attestations"} {
		if wf.Permissions[p] != "write" {
			t.Errorf("ci-image.yml cannot attest without %s: write", p)
		}
	}
}
