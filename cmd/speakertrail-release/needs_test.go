package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// Whether a commit needs a build of its own, against the commit its
// channel's build was made from, in a repository of the test's own, so
// nothing is fetched and nothing is asked of GitHub. A mistake in it is
// silent: a commit gets no build and the Updates page goes on offering
// the one before, or it says a build is coming that never will. Every
// case is one a push really arrives as. They were scripts/needs-build-test.sh.
//
// On the real disk: git reads a repository.
func TestWhichCommitsNeedABuild(t *testing.T) {
	t.Parallel()
	dir, _, write, commit := newRepo(t)
	write("internal/engine/run.go", "a")
	app := commit("app")
	// A file of the docs folder of the test's own repository, joined so
	// it reads as none of ours.
	write(filepath.Join("docs", "APP.md"), "b")
	docsOnly := commit("docs")
	write("README.md", "c")
	readme := commit("readme")
	write("internal/engine/run.go", "d")
	code := commit("code")
	empty := commit("nothing")
	// A change taken back: the files are the ones built, whatever
	// happened on the way.
	write("internal/engine/run.go", "a")
	back := commit("back")

	tr := gitTrees{dir: dir}
	for _, c := range []struct{ what, built, newest, want string }{
		{"a channel with no build", "", app, "build"},
		{"the commit that is built", app, app, "built"},
		{"the built commit, shortened", app[:12], app, "built"},
		{"a push of the docs", app, docsOnly, "docs"},
		{"a README is docs too", app, readme, "docs"},
		{"two pushes of docs, one after the other", docsOnly, readme, "docs"},
		{"code after docs", app, code, "build"},
		{"code, measured from what is built", docsOnly, code, "build"},
		{"nothing changed in the commit", code, empty, "built"},
		{"code changed and changed back", app, back, "docs"},
		{"a commit nobody can read", app, "0123456789abcdef0123456789abcdef01234567", "build"},
		{"a build nobody can read", "0123456789ab", code, "build"},
	} {
		if got, why := needsBuild(tr, c.built, c.newest); got != c.want {
			t.Errorf("%s: %s, want %s: %s", c.what, got, c.want, why)
		}
	}
}

// The first commit of a pull request, with no build of its channel yet,
// is compared with main where the pull request leaves it, since every
// push to main is built. One that only changes the docs is main's app
// and starts no Mac, as the opening of #130 did. Every doubt builds.
func TestTheFirstCommitOfAPullRequestIsComparedWithMain(t *testing.T) {
	t.Parallel()
	dir, _, write, commit := newRepo(t)
	write("internal/engine/run.go", "a")
	base := commit("main")
	write(filepath.Join("docs", "APP.md"), "b")
	docsOnly := commit("docs")
	write("internal/engine/run.go", "c")
	code := commit("code")
	tr := gitTrees{dir: dir}
	entry := func(commit string) []byte {
		data, err := json.Marshal(updates.Build{Commit: commit})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, c := range []struct {
		what, newest, base string
		entry              []byte
		want               string
	}{
		{"only docs against main", docsOnly, base, nil, "docs"},
		{"nothing against main", base, base, nil, "built"},
		{"the app against main", code, base, nil, "build"},
		{"where it leaves main cannot be read", docsOnly, "", nil, "build"},
		// The channel's build is what a push is measured from, once there
		// is one: docs after a build of code are not built again, even
		// though the app differs from main's.
		{"docs after a build of the pull request", code, base, entry(code), "built"},
		{"an entry that cannot be read", docsOnly, base, []byte("{"), "build"},
		{"an entry that names no commit", docsOnly, base, entry(""), "build"},
	} {
		gh := newFakeHub(time.Time{})
		if c.base != "" {
			gh.bases[c.newest] = c.base
		}
		if c.entry != nil {
			gh.put("channel-pr-7.json", c.entry, time.Time{})
		}
		if got, why := decideBuild(gh, tr, "pr-7", c.newest); got != c.want {
			t.Errorf("%s: %s, want %s: %s", c.what, got, c.want, why)
		}
	}
}

// newRepo is a git repository of the test's own: its folder, its git, a
// way to write a file into it, and one to commit all of it.
//
// On the real disk: git reads a repository.
func newRepo(t *testing.T) (string, func(args ...string) string, func(name, text string), func(msg string) string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(msg string) string {
		t.Helper()
		git("add", "-A")
		git("-c", "user.email=test@example.com", "-c", "user.name=test", "-c", "commit.gpgsign=false",
			"commit", "-q", "--allow-empty", "-m", msg)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q")
	return dir, git, write, commit
}
