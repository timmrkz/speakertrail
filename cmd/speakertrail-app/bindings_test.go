package main

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// The window calls Go through the functions Wails' binding generator
// writes from the service, with the types it writes from Go's, into
// web/bindings, see docs/api.md. They are committed, so the window
// builds without Go and a pull request shows what changed for the window
// beside the Go that changed it. What is committed has to be what the
// generator makes of the Go as it is: a method renamed in Go and not in
// the bindings is a call that fails only when Tim makes it.
//
// Outside CI the test writes them anew, so `make test` in a session
// brings them up to date, and fails until they are committed. In CI it
// only fails.
//
// On the real disk: it runs the generator, pinned in go.mod, over the
// app's own source, and reads and writes web/bindings.
func TestTheBindingsAreWhatWailsMakes(t *testing.T) {
	readTheGo(t)
	made := filepath.Join(t.TempDir(), "bindings")
	generate := exec.Command("go", "tool", "wails3", "generate", "bindings",
		"-ts", "-names", "-d", made, "./cmd/speakertrail-app")
	generate.Dir = filepath.Join("..", "..")
	if out, err := generate.CombinedOutput(); err != nil {
		t.Fatalf("the generator failed: %v\n%s", err, out)
	}
	const committed = "../../web/bindings"
	differ := differences(t, made, committed)
	if len(differ) == 0 {
		return
	}
	if os.Getenv("CI") != "" {
		t.Fatalf("the bindings are not what Wails makes of the Go, in %v: run make test and commit what it writes", differ)
	}
	if err := os.RemoveAll(committed); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(committed, os.DirFS(made)); err != nil {
		t.Fatal(err)
	}
	t.Fatalf("the bindings were not what Wails makes of the Go, in %v. They are now: commit them", differ)
}

// readTheGo reads the module's Go files and go.mod, which the generator
// reads in a process of its own, where Go's test cache does not see it.
// Read here, a change to any of them, a doc comment the generator copies
// included, runs the test again rather than answer from the cache.
//
// On the real disk: what is read is the app's own source.
func readTheGo(t *testing.T) {
	t.Helper()
	root := filepath.Join("..", "..")
	for _, file := range []string{"go.mod", "go.sum"} {
		if _, err := os.ReadFile(filepath.Join(root, file)); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".go" {
				return err
			}
			_, err = os.ReadFile(path)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// differences are the files that are in only one of two folders, or in
// both and not the same, by their path in the folder.
func differences(t *testing.T, a, b string) []string {
	t.Helper()
	left, right := filesIn(t, a), filesIn(t, b)
	var out []string
	for _, path := range slices.Sorted(maps.Keys(left)) {
		if theirs, ok := right[path]; !ok || !bytes.Equal(left[path], theirs) {
			out = append(out, path)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(right)) {
		if _, ok := left[path]; !ok {
			out = append(out, path)
		}
	}
	return out
}

// filesIn is every file in a folder, by its path in it, with what it
// holds, none for a folder that is not there.
func filesIn(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := os.ReadFile(filepath.Join(dir, path))
		out[path] = body
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("reading %s: %v", dir, err)
	}
	return out
}
