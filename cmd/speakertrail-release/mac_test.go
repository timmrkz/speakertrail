package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeModule writes a module of invented packages under a new folder,
// each file by its path and its text.
func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module example.com/m\n\ngo 1.27\n"
	for name, text := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestOnlyWhatDiffersOnAMacIsTestedThere: a pull request's Mac job tests
// the packages whose files differ on a Mac or that read runtime.GOOS or
// runtime.GOARCH,
// and leaves out the rest, and what no Go build reads.
func TestOnlyWhatDiffersOnAMacIsTestedThere(t *testing.T) {
	t.Parallel()
	root := writeModule(t, map[string]string{
		"plain/plain.go":             "package plain\n\nfunc Two() int { return 2 }\n",
		"plain/plain_test.go":        "package plain\n",
		"named/keys_darwin.go":       "package named\n",
		"named/keys_other.go":        "//go:build !darwin\n\npackage named\n",
		"tagged/mac.go":              "//go:build darwin\n\npackage tagged\n",
		"tagged/all.go":              "package tagged\n",
		"onlymac/mac_darwin.go":      "package onlymac\n",
		"asks/asks.go":               "package asks\n\nimport \"runtime\"\n\nfunc Mac() bool { return runtime.GOOS == \"darwin\" }\n",
		"aliased/aliased.go":         "package aliased\n\nimport goruntime \"runtime\"\n\nvar os = goruntime.GOOS\n",
		"arch/arch.go":               "package arch\n\nimport \"runtime\"\n\nvar arch = runtime.GOARCH\n",
		"testasks/a.go":              "package testasks\n",
		"testasks/a_test.go":         "package testasks\n\nimport (\n\t\"runtime\"\n\t\"testing\"\n)\n\nfunc TestA(t *testing.T) {\n\tif runtime.GOOS != \"darwin\" {\n\t\tt.Skip()\n\t}\n}\n",
		"mactest/a.go":               "package mactest\n",
		"mactest/a_darwin_test.go":   "package mactest\n",
		"cgo/cgo.go":                 "//go:build cgo\n\npackage cgo\n",
		"nested/inner/inner.go":      "package inner\n\nimport \"runtime\"\n\nvar s = runtime.GOOS\n",
		"node_modules/x/x_darwin.go": "package x\n",
		"plain/testdata/t_darwin.go": "package t\n",
		".hidden/h_darwin.go":        "package h\n",
		"notes/readme.txt":           "nothing\n",
	})
	got, err := macPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"./aliased", "./arch", "./asks", "./mactest", "./named", "./nested/inner", "./onlymac", "./tagged", "./testasks"}
	if !slices.Equal(got, want) {
		t.Errorf("packages tested on the Mac\n got %v\nwant %v", got, want)
	}
}

// TestAPushToMainTestsEveryPackageOnTheMac: only a pull request is
// narrowed, so every merge still runs every test on a Mac.
func TestAPushToMainTestsEveryPackageOnTheMac(t *testing.T) {
	t.Parallel()
	root := writeModule(t, map[string]string{"named/keys_darwin.go": "package named\n"})
	for _, tc := range []struct{ event, want string }{
		{"push", "./...\n"},
		{"workflow_dispatch", "./...\n"},
		{"", "./...\n"},
		{"pull_request", "./named\n"},
	} {
		var out bytes.Buffer
		if err := macPackagesCommand([]string{"-event", tc.event, "-root", root}, &out); err != nil {
			t.Fatalf("%q: %v", tc.event, err)
		}
		if out.String() != tc.want {
			t.Errorf("%q: got %q, want %q", tc.event, out.String(), tc.want)
		}
	}
}

// TestAModuleWithNothingForTheMacIsRefused: an empty answer would leave
// go test with no package, which tests the folder it runs in.
func TestAModuleWithNothingForTheMacIsRefused(t *testing.T) {
	t.Parallel()
	root := writeModule(t, map[string]string{"plain/plain.go": "package plain\n"})
	var out bytes.Buffer
	err := macPackagesCommand([]string{"-event", "pull_request", "-root", root}, &out)
	if err == nil || !strings.Contains(err.Error(), "no package differs") {
		t.Errorf("got %v and %q, want it refused", err, out.String())
	}
}

// TestThisRepositorysMacPackages: on the real repository, the packages
// with files for darwin and those that read runtime.GOOS are tested on
// the Mac, and one that is the same everywhere is not.
//
// On the real disk: what is read is the repository's own Go files.
func TestThisRepositorysMacPackages(t *testing.T) {
	t.Parallel()
	got, err := macPackages(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"./internal/keys", "./cmd/speakertrail-app", "./cmd/speakertrail-release", "./internal/browser", "./internal/language", "./internal/speech/asr"} {
		if !slices.Contains(got, p) {
			t.Errorf("%s is not tested on the Mac, got %v", p, got)
		}
	}
	for _, p := range []string{"./internal/store", "./internal/rubric", "./web"} {
		if slices.Contains(got, p) {
			t.Errorf("%s is tested on the Mac, though nothing in it differs there", p)
		}
	}
}
