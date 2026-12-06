package workflows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The tests of how dependencies come in, ported from FrameFairy's
// internal/workflows, Tim, 4 December 2026, in a file of their own here.
// Two are ours: every ecosystem waits a week for a new version, and
// Dependabot reads every action of our own. TestEveryActionIsPinned
// lists the files it reads itself, where FrameFairy's shares a helper.

// dependabotConfig is what the tests below read of .github/dependabot.yml.
type dependabotConfig struct {
	Groups  map[string]any `yaml:"multi-ecosystem-groups"`
	Updates []struct {
		Ecosystem   string   `yaml:"package-ecosystem"`
		Directory   string   `yaml:"directory"`
		Directories []string `yaml:"directories"`
		Group       string   `yaml:"multi-ecosystem-group"`
		Patterns    []string `yaml:"patterns"`
		Cooldown    struct {
			Days  int  `yaml:"default-days"`
			Major *int `yaml:"semver-major-days"`
			Minor *int `yaml:"semver-minor-days"`
			Patch *int `yaml:"semver-patch-days"`
		} `yaml:"cooldown"`
		Allow []struct {
			Type string `yaml:"dependency-type"`
		} `yaml:"allow"`
		Ignore []struct {
			Name string `yaml:"dependency-name"`
		} `yaml:"ignore"`
	} `yaml:"updates"`
}

// readDependabot reads the repository's Dependabot settings.
//
// On the real disk: what is read is the repository's own Dependabot settings.
func readDependabot(t *testing.T) dependabotConfig {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "dependabot.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var config dependabotConfig
	if err := yaml.Unmarshal(b, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Updates) == 0 {
		t.Fatal("dependabot.yml has no updates, so the tests read it wrong")
	}
	return config
}

// Every ecosystem waits a week before it takes a new version, so a
// hijacked release is found by the people who watch for that before it
// reaches a pull request here. Tim, 4 December 2026. A security update
// never waits, Dependabot does not hold it back.
//
// On the real disk: what is read is the repository's own Dependabot settings.
func TestEveryEcosystemWaitsAWeek(t *testing.T) {
	t.Parallel()
	for _, u := range readDependabot(t).Updates {
		if u.Cooldown.Days < 7 {
			t.Errorf("dependabot.yml's %s entry for %s%v takes a new version after %d days, want cooldown default-days of 7 or more", u.Ecosystem, u.Directory, u.Directories, u.Cooldown.Days)
		}
		for kind, days := range map[string]*int{"major": u.Cooldown.Major, "minor": u.Cooldown.Minor, "patch": u.Cooldown.Patch} {
			if days != nil && *days < 7 {
				t.Errorf("dependabot.yml's %s entry for %s%v takes a new %s version after %d days, want 7 or more", u.Ecosystem, u.Directory, u.Directories, kind, *days)
			}
		}
	}
}

// Dependabot moves every Go module, the ones go.mod marks indirect too.
// Without allow: dependency-type: all it moves only the modules go.mod
// requires by name, and golang.org/x/text kept a known flaw for months in
// FrameFairy.
//
// On the real disk: what is read is the repository's own Dependabot settings.
func TestDependabotMovesEveryGoModule(t *testing.T) {
	t.Parallel()
	found := false
	for _, u := range readDependabot(t).Updates {
		if u.Ecosystem != "gomod" || u.Group != "" {
			continue
		}
		found = true
		all := false
		for _, a := range u.Allow {
			all = all || a.Type == "all"
		}
		if !all {
			t.Error("dependabot.yml's gomod entry does not allow dependency-type all, so the indirect modules never move")
		}
	}
	if !found {
		t.Fatal("dependabot.yml has no gomod entry of its own, so this test reads it wrong")
	}
}

// Dependabot moves Wails, the Go module and @wailsio/runtime together, in
// one pull request, and never one without the other. They must be the
// same version, see TestWailsIsOneVersion.
//
// On the real disk: what is read is the repository's own Dependabot settings.
func TestDependabotMovesWailsInOnePullRequest(t *testing.T) {
	t.Parallel()
	config := readDependabot(t)
	wails := map[string]string{"gomod": "github.com/wailsapp/wails/v3", "npm": "@wailsio/runtime"}
	group := map[string]string{}
	for _, u := range config.Updates {
		name, ok := wails[u.Ecosystem]
		if !ok {
			continue
		}
		if u.Group != "" {
			for _, p := range u.Patterns {
				if p == name {
					group[u.Ecosystem] = u.Group
				}
			}
			continue
		}
		ignored := false
		for _, i := range u.Ignore {
			ignored = ignored || i.Name == name
		}
		if !ignored {
			t.Errorf("dependabot.yml's %s entry for %s does not ignore %s, so it can come without its other half", u.Ecosystem, u.Directory, name)
		}
	}
	if group["gomod"] == "" || group["npm"] == "" || group["gomod"] != group["npm"] {
		t.Errorf("dependabot.yml moves Wails in the groups %q for Go and %q for npm, want one multi-ecosystem group for both", group["gomod"], group["npm"])
	}
	if _, ok := config.Groups[group["gomod"]]; !ok && group["gomod"] != "" {
		t.Errorf("dependabot.yml names the group %q, which multi-ecosystem-groups does not define", group["gomod"])
	}
}

// The Wails Go module and @wailsio/runtime are the same version. Nothing
// else holds them together: Dependabot's first pull request for Wails,
// #170, took a nightly for Go and 3.1.0 for the runtime, and the
// interface, the walks and the build all passed. Only the window on the
// Mac would have shown it. So this test reads web/package.json, which is
// why ci.yml's filter goread names it.
//
// On the real disk: what is read is the repository's own go.mod and the
// interface's package.json.
func TestWailsIsOneVersion(t *testing.T) {
	t.Parallel()
	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*github\.com/wailsapp/wails/v3 v(\S+)`).FindSubmatch(mod)
	if m == nil {
		t.Fatal("go.mod requires no github.com/wailsapp/wails/v3, so this test reads it wrong")
	}
	pkg, err := os.ReadFile(filepath.Join("..", "..", "web", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var web struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(pkg, &web); err != nil {
		t.Fatal(err)
	}
	runtime := web.Dependencies["@wailsio/runtime"]
	if runtime == "" {
		t.Fatal("the interface's package.json has no @wailsio/runtime, so this test reads it wrong")
	}
	if string(m[1]) != runtime {
		t.Errorf("go.mod takes Wails %s and web/package.json takes @wailsio/runtime %s, want the same exact version", m[1], runtime)
	}
	if strings.Contains(runtime, "nightly") {
		t.Errorf("Wails is on %s, a nightly, want a release", runtime)
	}
}

// Dependabot opens no pull request that changes a file under .github/
// for any ecosystem but the actions: GitHub answers "invalid or
// unauthorized changes", and the update fails in its log, where nobody
// reads it. FrameFairy's CI image lay under .github/ and got no update for
// a month that way.
//
// On the real disk: what is read is the repository's own Dependabot settings.
func TestDependabotMovesNothingUnderGitHubButTheActions(t *testing.T) {
	t.Parallel()
	for _, u := range readDependabot(t).Updates {
		if u.Ecosystem == "github-actions" {
			continue
		}
		for _, d := range append([]string{u.Directory}, u.Directories...) {
			// Dependabot reads a directory with or without its leading slash.
			if p := strings.TrimPrefix(d, "/"); p == ".github" || strings.HasPrefix(p, ".github/") {
				t.Errorf("dependabot.yml's %s entry reads %s, under .github/, where GitHub refuses its pull requests: move the files out of .github/", u.Ecosystem, d)
			}
		}
	}
}

// Dependabot moves the actions of our own too, every folder of
// .github/actions, or an action pinned in one would never move.
//
// On the real disk: what is read is the repository's own actions and
// Dependabot settings.
func TestDependabotMovesTheActionsInOurOwn(t *testing.T) {
	t.Parallel()
	dirs := map[string]bool{}
	for _, u := range readDependabot(t).Updates {
		if u.Ecosystem == "github-actions" {
			for _, d := range append([]string{u.Directory}, u.Directories...) {
				dirs[strings.TrimPrefix(d, "/")] = true
			}
		}
	}
	ours, err := filepath.Glob(filepath.Join("..", "..", ".github", "actions", "*"))
	if err != nil || len(ours) == 0 {
		t.Fatalf("found no actions of our own: %v", err)
	}
	for _, a := range ours {
		if d := ".github/actions/" + filepath.Base(a); !dirs[d] {
			t.Errorf("dependabot.yml does not read %s, so the actions it uses never move", d)
		}
	}
}

var (
	uses = regexp.MustCompile(`^\s*-?\s*uses:\s*(\S+)(.*)$`)
	// A commit, and its full version beside it, the way Dependabot moves
	// the two together.
	pinned    = regexp.MustCompile(`^[\w.-]+/[\w./-]+@[0-9a-f]{40}$`)
	versioned = regexp.MustCompile(`^\s+# v\d+\.\d+\.\d+\s*$`)
)

// Every action is pinned to a commit, with its full version in the comment
// beside it: a tag can be moved to other code, a commit cannot. Ours, by
// their path, are the exception.
//
// On the real disk: what is read is the repository's own workflows and
// actions.
func TestEveryActionIsPinned(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", ".github")
	var files []string
	for _, pattern := range []string{"workflows/*.yml", "workflows/*.yaml", "actions/*/action.yml", "actions/*/action.yaml"} {
		found, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	if len(files) == 0 {
		t.Fatal("found no workflows, so this test reads them wrong")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			m := uses.FindStringSubmatch(line)
			if m == nil || strings.HasPrefix(m[1], "./") || strings.HasPrefix(m[1], "docker://") {
				continue
			}
			if !pinned.MatchString(m[1]) || !versioned.MatchString(m[2]) {
				t.Errorf("%s:%d: pin %s to a commit and name its full version, like @<commit> # v7.0.2", filepath.Base(f), i+1, strings.TrimSpace(line))
			}
		}
	}
}

// No package of the interface runs code of its own when it is installed,
// see web/.npmrc.
//
// On the real disk: what is read is the repository's own npm settings.
func TestNoPackageRunsCodeWhenInstalled(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", "web", ".npmrc"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^\s*ignore-scripts\s*=\s*true\s*$`).Match(b) {
		t.Error("the interface's .npmrc does not say ignore-scripts=true, so npm ci runs every package's install script")
	}
}
