package workflows

import (
	"cmp"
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
}

// publishing is what the tests below read of publish.yml.
//
// On the real disk: what is read is the repository's own publish.yml.
type publishing struct {
	On struct {
		WorkflowRun struct {
			Types []string `yaml:"types"`
		} `yaml:"workflow_run"`
		Schedule []struct {
			Cron string `yaml:"cron"`
		} `yaml:"schedule"`
	} `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Name        string            `yaml:"name"`
		If          string            `yaml:"if"`
		Needs       any               `yaml:"needs"`
		RunsOn      string            `yaml:"runs-on"`
		Environment string            `yaml:"environment"`
		Permissions map[string]string `yaml:"permissions"`
		Env         map[string]string `yaml:"env"`
		Outputs     map[string]string `yaml:"outputs"`
		Strategy    struct {
			FailFast *bool             `yaml:"fail-fast"`
			Matrix   map[string]string `yaml:"matrix"`
		} `yaml:"strategy"`
		Concurrency struct {
			Group  string `yaml:"group"`
			Cancel bool   `yaml:"cancel-in-progress"`
		} `yaml:"concurrency"`
		Steps []publishStep `yaml:"steps"`
	} `yaml:"jobs"`
}

// publishStep is one step of a job of publish.yml.
type publishStep struct {
	ID   string            `yaml:"id"`
	Name string            `yaml:"name"`
	If   string            `yaml:"if"`
	Uses string            `yaml:"uses"`
	Run  string            `yaml:"run"`
	Env  map[string]string `yaml:"env"`
	With map[string]string `yaml:"with"`
}

// readPublish reads it.
//
// On the real disk: what is read is the repository's own publish.yml.
func readPublish(t *testing.T) publishing {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "publish.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var p publishing
	if err := yaml.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// Every run of publish.yml looks at every channel, on Linux, with nothing
// that can write, and starts a Mac only for a channel with a build to
// publish. It runs by the clock too, since an outage of GitHub sends no
// event for the builds it swallowed. What started it decides nothing of
// what is published: a fork's run, or one of another workflow that took
// the name, is only a reason to look.
func TestEveryPublishRunLooksAtEveryChannel(t *testing.T) {
	t.Parallel()
	p := readPublish(t)
	if !slices.Contains(p.On.WorkflowRun.Types, "completed") || len(p.On.Schedule) != 1 {
		t.Errorf("publish.yml runs on %v and by the clock %v", p.On.WorkflowRun.Types, p.On.Schedule)
	}
	plan := p.Jobs["plan"]
	if !strings.HasPrefix(plan.RunsOn, "ubuntu") || plan.Environment != "" || !strings.HasPrefix(plan.If, "github.event_name != 'workflow_run' ||") {
		t.Errorf("plan runs on %q in the environment %q, if %q", plan.RunsOn, plan.Environment, plan.If)
	}
	for what, may := range plan.Permissions {
		if may != "read" {
			t.Errorf("plan may %s %s", may, what)
		}
	}
	if plan.Outputs["channels"] != "${{ steps.waiting.outputs.channels }}" {
		t.Errorf("plan hands on %v", plan.Outputs)
	}
	publish := p.Jobs["publish"]
	if publish.Needs != "plan" || publish.If != "needs.plan.outputs.channels != '[]'" ||
		publish.Strategy.Matrix["channel"] != "${{ fromJSON(needs.plan.outputs.channels) }}" {
		t.Errorf("publish needs %v, if %q, for %v", publish.Needs, publish.If, publish.Strategy.Matrix)
	}
	if publish.Strategy.FailFast == nil || *publish.Strategy.FailFast {
		t.Error("a channel that fails stops the others half way")
	}
	// Two builds of one channel never go up at once, and none is stopped
	// half way. publishJobName in cmd/speakertrail-release reads the name.
	if publish.Concurrency.Group != "builds-publish-${{ matrix.channel }}" || publish.Concurrency.Cancel || publish.Name != "Publish ${{ matrix.channel }}" {
		t.Errorf("publish queues in %+v as %q", publish.Concurrency, publish.Name)
	}
	if publish.Environment != "updates" {
		t.Errorf("publish runs in the environment %q, not the one only main enters", publish.Environment)
	}
	// A run that published nothing still takes a closed pull request off
	// the list.
	if list := p.Jobs["list"]; list.Needs != "publish" || !strings.HasPrefix(list.If, "always() && (github.event_name != 'workflow_run' ||") {
		t.Errorf("list needs %v, if %q", list.Needs, list.If)
	}
	// Which build it is comes from publish-next alone, never from the
	// event, which may be of another channel's build.
	for _, s := range publish.Steps {
		for _, text := range append(slices.Collect(maps.Values(s.Env)), append(slices.Collect(maps.Values(s.With)), s.Run, s.If)...) {
			if strings.Contains(text, "github.event.workflow_run") {
				t.Errorf("publish's step %q reads the event that started it: %s", cmp.Or(s.ID, s.Name, s.Uses), text)
			}
		}
	}
}

// Only the steps of publish that ask GitHub hold a token that writes, and
// only the two that sign hold a key, so a step that reads the build, a
// branch's code, holds neither.
func TestAStepThatReadsTheBuildHoldsNoTokenAndNoKey(t *testing.T) {
	t.Parallel()
	publish := readPublish(t).Jobs["publish"]
	if len(publish.Env) != 1 || publish.Env["GH_REPO"] == "" {
		t.Errorf("every step of publish holds %v", publish.Env)
	}
	tokens := []string{"which", "release", "upload", "Say on the commit why it is not published"}
	keys := []string{"harden", "sign"}
	for _, s := range publish.Steps {
		step := cmp.Or(s.ID, s.Name, s.Uses)
		for name, value := range s.Env {
			if strings.Contains(value, "github.token") && !slices.Contains(tokens, step) {
				t.Errorf("step %q holds the token", step)
			}
			if strings.Contains(value, "secrets.") && !slices.Contains(keys, step) {
				t.Errorf("step %q holds %s", step, name)
			}
		}
		if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != "false" {
			t.Error("the checkout leaves the token on the disk for the steps after")
		}
	}
	for _, want := range tokens {
		i := slices.IndexFunc(publish.Steps, func(s publishStep) bool { return cmp.Or(s.ID, s.Name) == want })
		if i < 0 || publish.Steps[i].Env["GH_TOKEN"] == "" {
			t.Errorf("step %q asks GitHub and has no token", want)
		}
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
	publish := readPublish(t)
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
		"which":   {`speakertrail-release publish-next -channel "$CHANNEL" -retry="$RETRY"`},
		"release": {`speakertrail-release release-now`, `-channel "$CHANNEL"`, `-out "$RUNNER_TEMP/release"`},
		"before":  {`-list "$RUNNER_TEMP/release/channels.json"`, `-assets "$RUNNER_TEMP/release/assets.json"`},
		"pack":    {`-list "$RUNNER_TEMP/release/channels.json"`, `-assets "$RUNNER_TEMP/release/assets.json"`, refusal},
		"sign":    {`-current "$RUNNER_TEMP/release/channel-$CHANNEL.json"`, refusal},
		"check":   {refusal},
		"harden":  {refusal},
		"Say on the commit why it is not published": {`-refusal "$RUNNER_TEMP/refused.txt"`},
		"upload": {`-channel "$CHANNEL" -commit "$SHA"`},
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
	// What publish-next says is what the steps after it take.
	for step, wants := range map[string]map[string]string{
		"sign":   {"MADE": "made", "ZIP": "zip", "CHANNEL": "channel", "NAME": "name", "VERSION": "version", "COMMIT": "commit"},
		"upload": {"SHA": "sha", "ZIP": "zip", "CHANNEL": "channel"},
		"Say on the commit why it is not published": {"SHA": "sha"},
	} {
		for _, s := range publish.Jobs["publish"].Steps {
			if s.ID != step && s.Name != step {
				continue
			}
			for name, output := range wants {
				if want := "${{ steps.which.outputs." + output + " }}"; s.Env[name] != want {
					t.Errorf("publish.yml's step %s has %s %q, want %s", step, name, s.Env[name], want)
				}
			}
		}
	}
}
