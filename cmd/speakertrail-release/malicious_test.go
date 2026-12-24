package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/timmrkz/speakertrail/internal/standin"
)

// fakeScanner is an osv-scanner that writes answer and exits with code,
// with LOCK1 and LOCK2 in the answer standing for the whole paths of the
// lock files, as osv-scanner names them. It gives its path and theirs.
//
// On the real disk: scanMalicious runs a program and hands it paths.
func fakeScanner(t *testing.T, answer string, code int) (scanner string, locks []string) {
	t.Helper()
	dir := t.TempDir()
	locks = []string{filepath.Join(dir, "go.mod"), filepath.Join(dir, "package-lock.json")}
	answer = strings.NewReplacer("LOCK1", locks[0], "LOCK2", locks[1]).Replace(answer)
	if err := os.WriteFile(filepath.Join(dir, "answer"), []byte(answer), 0o644); err != nil {
		t.Fatal(err)
	}
	scanner = filepath.Join(dir, "osv-scanner")
	script := fmt.Sprintf("#!/bin/sh\ncat %q\necho 'what went wrong' >&2\nexit %d\n", filepath.Join(dir, "answer"), code)
	if err := standin.Write(scanner, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return scanner, locks
}

// lockAnswer is osv-scanner's answer over both lock files, with the
// entries named for a package of the second.
func lockAnswer(entries string) string {
	return `{"results": [
		{"source": {"path": "LOCK1", "type": "lockfile"}, "packages": [{"package": {"name": "example.com/m", "version": "1.0.0", "ecosystem": "Go"}}]},
		{"source": {"path": "LOCK2", "type": "lockfile"}, "packages": [
			{"package": {"name": "good", "version": "2.0.0", "ecosystem": "npm"}},
			{"package": {"name": "taken-over", "version": "0.1.1", "ecosystem": "npm"}, "vulnerabilities": [` + entries + `]}]}]}`
}

// A package known to be malicious fails the check and is named, whether
// the database lists it by a MAL entry or by one that is also a MAL
// entry. A flaw alone passes here, since govulncheck and npm audit judge
// it, though osv-scanner exits 1 for it all the same.
func TestOnlyAMaliciousPackageFails(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, entries string
		code          int
		bad           string
	}{
		{"nothing found", ``, 0, ""},
		{"a flaw", `{"id": "GHSA-aaaa-bbbb-cccc", "aliases": ["CVE-2026-1"]}`, 1, ""},
		{"malicious", `{"id": "GHSA-aaaa-bbbb-cccc"}, {"id": "MAL-2026-7"}`, 1, "MAL-2026-7"},
		{"malicious by another name", `{"id": "GHSA-aaaa-bbbb-cccc", "aliases": ["MAL-2026-8"]}`, 1, "MAL-2026-8"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			scanner, locks := fakeScanner(t, lockAnswer(c.entries), c.code)
			var log strings.Builder
			err := maliciousCommand(append([]string{"-scanner", scanner}, locks...), &log)
			if c.bad == "" {
				if err != nil || !strings.Contains(log.String(), "None of the 3 packages") {
					t.Errorf("failed with %v and said %q, want a pass over 3 packages", err, log.String())
				}
				return
			}
			want := "::error::Known to be malicious: taken-over 0.1.1, https://osv.dev/vulnerability/" + c.bad + "\n"
			if err == nil || log.String() != want {
				t.Errorf("failed with %v and said %q, want %q", err, log.String(), want)
			}
		})
	}
}

// A scan that did not happen never passes as clean: osv-scanner failing,
// an answer cut short, a lock file it did not read, and no osv-scanner.
func TestAScanThatDidNotHappenFails(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer string
		code         int
		want         string
	}{
		{"its own error", lockAnswer(``), 127, "what went wrong"},
		{"no packages", ``, 128, "what went wrong"},
		{"cut short", `{"results": [`, 1, "osv-scanner's answer"},
		{"empty", ``, 0, "osv-scanner's answer"},
		{"a lock file unread", `{"results": [{"source": {"path": "LOCK1"}, "packages": [{"package": {"name": "m"}}]}]}`, 0, "read no package from"},
		{"nothing read", `{"results": []}`, 0, "read no package from"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			scanner, locks := fakeScanner(t, c.answer, c.code)
			err := maliciousCommand(append([]string{"-scanner", scanner}, locks...), &strings.Builder{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("ended with %v, want an error that says %q", err, c.want)
			}
		})
	}
	if err := maliciousCommand([]string{"-scanner", filepath.Join(t.TempDir(), "osv-scanner"), "go.mod"}, &strings.Builder{}); err == nil || !strings.Contains(err.Error(), "docker/ci/Dockerfile") {
		t.Errorf("without osv-scanner it ended with %v, want where to raise it", err)
	}
	if err := maliciousCommand([]string{"-scanner", "x"}, &strings.Builder{}); err == nil {
		t.Error("a scan of no lock file passed")
	}
}
