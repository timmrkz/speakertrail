package workflows

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// A pull request is built when it is opened, not only on a push. A
// session pushes its branch first and opens the pull request seconds
// later, so that push finds no pull request and builds nothing. A pull
// request of that one commit then had no build and never showed on the
// Updates page, as #93 did on 24 November 2026. So builds.yml runs when a
// pull request is opened or reopened, and publish.yml publishes what such
// a run built, as it does a push's. A push leaves a pull request opened
// after it to the opening, by the time GitHub says it was pushed, so the
// two never build one commit twice, FrameFairy #642.
//
// On the real disk: what is read is the repository's own workflows.
func TestAPullRequestIsBuiltWhenItOpens(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", ".github", "workflows")

	b, err := os.ReadFile(filepath.Join(dir, "builds.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var builds struct {
		On struct {
			PullRequest struct {
				Types []string `yaml:"types"`
			} `yaml:"pull_request"`
		} `yaml:"on"`
	}
	if err := yaml.Unmarshal(b, &builds); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"opened", "reopened", "closed"} {
		if !slices.Contains(builds.On.PullRequest.Types, want) {
			t.Errorf("builds.yml does not run when a pull request is %s, it runs on %v", want, builds.On.PullRequest.Types)
		}
	}

	var steps struct {
		Jobs map[string]struct {
			Steps []struct {
				ID  string            `yaml:"id"`
				Env map[string]string `yaml:"env"`
				Run string            `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &steps); err != nil {
		t.Fatal(err)
	}
	// What is decided is speakertrail-release build-plan's, with its tests
	// in cmd/speakertrail-release/plan_test.go. Here, that the workflow
	// hands it every fact it decides by, each from where GitHub says it.
	// The pull request's head and not github.sha, which for a pull
	// request is the merge. The branch, or main is no longer built as
	// main. The push's time, or one commit is built twice or not at all.
	wantEnv := map[string]string{
		"GH_TOKEN": "${{ github.token }}",
		"EVENT":    "${{ github.event_name }}",
		"ACTION":   "${{ github.event.action }}",
		"BRANCH":   "${{ github.ref_name }}",
		"NUMBER":   "${{ github.event.pull_request.number }}",
		"SHA":      "${{ github.event.pull_request.head.sha || github.sha }}",
		"PUSHED":   "${{ github.event.repository.pushed_at }}",
	}
	wantRun := `go run ./cmd/speakertrail-release build-plan -event "$EVENT" -action "$ACTION" -branch "$BRANCH" -commit "$SHA" -number "$NUMBER" -pushed "$PUSHED"`
	found := false
	for _, s := range steps.Jobs["which"].Steps {
		if s.ID != "which" {
			continue
		}
		found = true
		if !maps.Equal(s.Env, wantEnv) {
			t.Errorf("builds.yml's which hands build-plan %v, want %v", s.Env, wantEnv)
		}
		if got := strings.Join(strings.Fields(s.Run), " "); got != wantRun {
			t.Errorf("builds.yml's which runs\n%s\nwant\n%s", got, wantRun)
		}
	}
	if !found {
		t.Error("builds.yml has no step which in its job which, so nothing says what a run is a build of")
	}

	b, err = os.ReadFile(filepath.Join(dir, "publish.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var publish struct {
		Jobs map[string]struct {
			If     string `yaml:"if"`
			Needs  any    `yaml:"needs"`
			RunsOn string `yaml:"runs-on"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &publish); err != nil {
		t.Fatal(err)
	}
	// A run that left no zip, as every close now is, starts no Mac: a
	// job on Linux asks first.
	if publish.Jobs["publish"].Needs != "built" || !strings.Contains(publish.Jobs["publish"].If, "needs.built.outputs.zip == 'true'") ||
		!strings.HasPrefix(publish.Jobs["built"].RunsOn, "ubuntu") {
		t.Errorf("publish.yml's publish does not wait for a job on Linux to find a zip, so a run that built nothing starts a Mac")
	}
	cond := publish.Jobs["publish"].If
	if !strings.Contains(cond, "github.event.workflow_run.event == 'pull_request'") {
		t.Errorf("publish.yml publishes no build of a pull request that was opened, its if is %q", cond)
	}
	// What keeps a branch's build from passing as another's stays.
	for _, want := range []string{
		"github.event.workflow_run.path == '.github/workflows/builds.yml'",
		"github.event.workflow_run.head_repository.full_name == github.repository",
	} {
		if !strings.Contains(cond, want) {
			t.Errorf("publish.yml's publish job no longer checks %s", want)
		}
	}
}

// supersede in cmd/speakertrail-release tells which build a run of
// publish.yml publishes by the run's title, so the title is the one it
// reads, publishTitle, and it runs once a build left a zip, on Linux, so
// it starts no Mac and never cancels a publish for a run that built
// nothing.
func TestAPublishRunSaysWhichBuildItPublishes(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "publish.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var publish struct {
		RunName string `yaml:"run-name"`
		Jobs    map[string]struct {
			If     string `yaml:"if"`
			Needs  any    `yaml:"needs"`
			RunsOn string `yaml:"runs-on"`
			Steps  []struct {
				Run string            `yaml:"run"`
				Env map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &publish); err != nil {
		t.Fatal(err)
	}
	if want := "Publish ${{ github.event.workflow_run.head_branch }} from run ${{ github.event.workflow_run.id }}"; publish.RunName != want {
		t.Errorf("publish.yml's run-name is %q, want %q, the title supersede reads", publish.RunName, want)
	}
	job, ok := publish.Jobs["supersede"]
	if !ok {
		t.Fatal("publish.yml has no job supersede")
	}
	if job.Needs != "built" || job.If != "needs.built.outputs.zip == 'true'" || !strings.HasPrefix(job.RunsOn, "ubuntu") {
		t.Errorf("supersede needs %v, if %q, runs on %q", job.Needs, job.If, job.RunsOn)
	}
	found := false
	for _, s := range job.Steps {
		if strings.Contains(s.Run, "speakertrail-release supersede") {
			found = s.Env["BRANCH"] == "${{ github.event.workflow_run.head_branch }}" && s.Env["RUN"] == "${{ github.event.workflow_run.id }}"
		}
	}
	if !found {
		t.Error("supersede does not run speakertrail-release supersede with the build's branch and run")
	}
}

// Every job that puts the release tool on its path finds main's signed
// build of it for its runner, named the way runner.os and runner.arch
// name the runner, so it never builds the tool itself, about 15 s, on
// every publish. publish runs on an Intel Mac since #160, which needs
// one of its own. Every workflow is read, so a new one is too.
func TestTheReleaseToolIsBuiltForEveryRunnerThatRunsIt(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", ".github", "workflows")
	tools, err := os.ReadFile(filepath.Join(dir, "release-tool.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var made struct {
		Jobs map[string]struct {
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(tools, &made); err != nil {
		t.Fatal(err)
	}
	// Each name, by the command that makes it: the Linux build is the
	// build of the job's own runner, copied under its name, and the Macs'
	// are made by self for their system and processor.
	names := map[string]string{
		"ubuntu-24.04":   "speakertrail-release-Linux-X64",
		"macos-15":       "speakertrail-release-macOS-ARM64",
		"macos-26-intel": "speakertrail-release-macOS-X64",
	}
	makes := map[string]string{
		"speakertrail-release-Linux-X64":   `cp "$RUNNER_TEMP/release-tool/built/speakertrail-release" "$RUNNER_TEMP/release-tool/built/speakertrail-release-Linux-X64"`,
		"speakertrail-release-macOS-ARM64": `go run -trimpath ./cmd/speakertrail-release self -goos darwin -goarch arm64 -out "$RUNNER_TEMP/release-tool/built/speakertrail-release-macOS-ARM64"`,
		"speakertrail-release-macOS-X64":   `go run -trimpath ./cmd/speakertrail-release self -goos darwin -goarch amd64 -out "$RUNNER_TEMP/release-tool/built/speakertrail-release-macOS-X64"`,
	}
	for name, command := range makes {
		found := false
		for _, s := range made.Jobs["build"].Steps {
			if strings.TrimSpace(s.Run) == command {
				found = true
			}
		}
		if !found {
			t.Errorf("release-tool.yml's job build does not make %s by %s", name, command)
		}
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows in %s: %v", dir, err)
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			Jobs map[string]struct {
				RunsOn string `yaml:"runs-on"`
				Steps  []struct {
					Uses string            `yaml:"uses"`
					With map[string]string `yaml:"with"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(b, &wf); err != nil {
			t.Fatal(err)
		}
		for id, job := range wf.Jobs {
			for _, s := range job.Steps {
				if s.Uses != "./.github/actions/release-tool" || s.With["download"] == "false" {
					continue
				}
				if _, ok := names[job.RunsOn]; !ok {
					t.Errorf("%s's job %s takes the release tool on %q, for which release-tool.yml builds none", file, id, job.RunsOn)
				}
			}
		}
	}
}

// The steps of publish read what release-now wrote, where it wrote it:
// signed-before and pack the channel list and the release's files, and
// sign the channel's entry, which keeps an older build from replacing a
// newer one. Each step that can refuse a build keeps why in the one file
// not-published reads. publish.yml runs from main, so a path gone wrong
// would show only on main's first publish after the merge, as a warning
// or a build put in a newer one's place. #57.
//
// On the real disk: what is read is the repository's own publish.yml.
func TestThePublishStepsReadWhatTheStepsBeforeWrote(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "publish.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var publish struct {
		Jobs map[string]struct {
			Steps []struct {
				ID   string `yaml:"id"`
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &publish); err != nil {
		t.Fatal(err)
	}
	runs := map[string]string{}
	for _, s := range publish.Jobs["publish"].Steps {
		key := s.ID
		if key == "" {
			key = s.Name
		}
		runs[key] = strings.Join(strings.Fields(s.Run), " ")
	}
	const refusal = `-refusal "$RUNNER_TEMP/refused.txt"`
	for step, wants := range map[string][]string{
		"release": {`speakertrail-release release-now`, `-channel "$CHANNEL"`, `-out "$RUNNER_TEMP/release"`},
		"before":  {`-list "$RUNNER_TEMP/release/channels.json"`, `-assets "$RUNNER_TEMP/release/assets.json"`},
		"pack":    {`-list "$RUNNER_TEMP/release/channels.json"`, `-assets "$RUNNER_TEMP/release/assets.json"`, refusal},
		"sign":    {`-current "$RUNNER_TEMP/release/channel-$CHANNEL.json"`, refusal},
		"check":   {refusal},
		"harden":  {refusal},
		"Say on the commit why it is not published": {`-refusal "$RUNNER_TEMP/refused.txt"`},
	} {
		run, ok := runs[step]
		if !ok {
			t.Errorf("publish.yml's publish job has no step %s", step)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(run, want) {
				t.Errorf("publish.yml's step %s runs %q, without %s", step, run, want)
			}
		}
	}
}
