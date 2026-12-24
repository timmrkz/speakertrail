package main

// malicious says whether a package the lock files name is known to be
// malicious: a release somebody hijacked, or one made to be mistaken for
// another. OSV's database lists them as the MAL entries, which
// govulncheck and npm audit do not read, so security.yml has osv-scanner
// read the Go modules and the interface's packages for them.
//
// Only a MAL entry fails. A flaw is govulncheck's and npm audit's to
// judge, with what web/audit-ci.jsonc lets through, so one finding never
// has two judges that disagree.
//
// Ported from FrameFairy's security.yml, where a step looks for MAL in
// osv-scanner's answer with grep. Speaker Trail keeps no logic in shell,
// so it is here, tested, and it also says which package it is and fails
// when a lock file was not read, which would otherwise pass as clean.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// osvAnswer is what osv-scanner writes with --format json
// --all-packages, as far as it is read here: every package of every lock
// file, each with the entries of the database that name it.
type osvAnswer struct {
	Results []struct {
		Source struct {
			Path string `json:"path"`
		} `json:"source"`
		Packages []struct {
			Package struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"package"`
			Vulnerabilities []struct {
				ID      string   `json:"id"`
				Aliases []string `json:"aliases"`
			} `json:"vulnerabilities"`
		} `json:"packages"`
	} `json:"results"`
}

// findMalicious names each package of the answer with a MAL entry, one
// for each entry, and how many packages were read. It fails when a lock
// file that was asked for has no package in the answer.
func findMalicious(answer []byte, locks []string) (found []string, read int, err error) {
	var a osvAnswer
	if err := json.Unmarshal(answer, &a); err != nil {
		return nil, 0, fmt.Errorf("osv-scanner's answer: %w", err)
	}
	packages := map[string]int{}
	for _, r := range a.Results {
		packages[r.Source.Path] += len(r.Packages)
		read += len(r.Packages)
		for _, p := range r.Packages {
			for _, v := range p.Vulnerabilities {
				for _, id := range append([]string{v.ID}, v.Aliases...) {
					if strings.HasPrefix(id, "MAL-") {
						found = append(found, fmt.Sprintf("%s %s, https://osv.dev/vulnerability/%s", p.Package.Name, p.Package.Version, id))
					}
				}
			}
		}
	}
	for _, l := range locks {
		if packages[l] == 0 {
			return nil, 0, fmt.Errorf("osv-scanner read no package from %s", l)
		}
	}
	slices.Sort(found)
	return slices.Compact(found), read, nil
}

// scanMalicious runs osv-scanner over the lock files and fails when one
// names a malicious package. osv-scanner exits 1 when it finds anything,
// a flaw too, and with more on an error of its own.
func scanMalicious(scanner string, locks []string, log io.Writer) error {
	args := []string{"scan", "source", "--format", "json", "--all-packages"}
	whole := make([]string, 0, len(locks))
	for _, l := range locks {
		// osv-scanner names a lock file by its whole path.
		path, err := filepath.Abs(l)
		if err != nil {
			return err
		}
		whole = append(whole, path)
		args = append(args, "--lockfile", path)
	}
	var answer, said bytes.Buffer
	cmd := exec.Command(scanner, args...)
	cmd.Stdout = &answer
	cmd.Stderr = &said
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return fmt.Errorf("%s: %w: %s", scanner, err, strings.TrimSpace(said.String()))
	}
	found, read, err := findMalicious(answer.Bytes(), whole)
	if err != nil {
		return err
	}
	for _, f := range found {
		fmt.Fprintf(log, "::error::Known to be malicious: %s\n", f)
	}
	if len(found) > 0 {
		return fmt.Errorf("%d known to be malicious among the packages of %s", len(found), strings.Join(locks, " and "))
	}
	fmt.Fprintf(log, "None of the %d packages of %s is known to be malicious.\n", read, strings.Join(locks, " and "))
	return nil
}

// maliciousCommand is speakertrail-release malicious.
func maliciousCommand(args []string, log io.Writer) error {
	fs := flag.NewFlagSet("malicious", flag.ContinueOnError)
	scanner := fs.String("scanner", "", "osv-scanner, by its path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *scanner == "" || fs.NArg() == 0 {
		return errors.New("malicious needs -scanner and the lock files to read")
	}
	if _, err := os.Stat(*scanner); err != nil {
		return fmt.Errorf("osv-scanner is not there, and CI takes it from the CI image, see docker/ci/Dockerfile: %w", err)
	}
	return scanMalicious(*scanner, fs.Args(), log)
}
