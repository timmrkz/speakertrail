package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// A publish runs on a Mac, and since 30 November 2026 a publish waits 5
// to 15 minutes for one. Each branch publishes one build at a time, its
// queue in publish.yml, so a newer build of it waited until the older
// one had found a Mac and published, and then waited for a Mac again.
// On 2 December PR #151's 98cd3b0, built at 16:21, waited behind
// bf087f8, built at 16:09, whose publish had waited for a Mac since
// 16:19. Tim saw 98cd3b0 "being built" at 16:36, twenty minutes old.
//
// supersede cancels such an older publish once a newer build of the
// same branch has left its zip: one whose publish job has not found a
// runner yet, so nothing of it ran and nothing is stopped half way,
// whether it waits for a Mac or for the branch's queue. The
// newer publish then takes the queue at once and waits for a Mac only
// once. A publish that has found a Mac is left to finish. Which build a
// run publishes is in its title, publishTitle, which publish.yml's
// run-name writes.

// publishTitle is the title publish.yml gives a run, its run-name: the
// branch of the build and the run of builds.yml that made it. A branch
// name holds no space, git refuses one, so the title reads back whole.
func publishTitle(branch string, run int64) string {
	return fmt.Sprintf("Publish %s from run %d", branch, run)
}

// readPublishTitle is the branch and the run of builds.yml a title of
// publishTitle names, false for any other title, like the one runs had
// before run-name.
func readPublishTitle(title string) (branch string, run int64, ok bool) {
	rest, ok := strings.CutPrefix(title, "Publish ")
	if !ok {
		return "", 0, false
	}
	branch, number, ok := strings.Cut(rest, " from run ")
	if !ok || branch == "" || strings.Contains(branch, " ") {
		return "", 0, false
	}
	run, err := strconv.ParseInt(number, 10, 64)
	if err != nil || run <= 0 {
		return "", 0, false
	}
	return branch, run, true
}

// supersede cancels every run of publish.yml for branch whose publish
// still waits for a runner and that publishes a build of an older run
// of builds.yml than run. Run numbers grow with each run made, and a run
// made again keeps its number, so a build run again never cancels the
// publish of one made after it. A run that finds a Mac in the moment
// between the read and the cancel is still cancelled, and stops before
// its first upload, since the checkout and the release tool come first.
// A cancel that fails is said and costs only the wait it would have
// saved.
func supersede(gh releaseHub, branch string, run int64, log io.Writer) error {
	waiting, err := gh.publishesWaiting()
	if err != nil {
		return err
	}
	for _, w := range waiting {
		b, r, ok := readPublishTitle(w.title)
		if !ok || b != branch || r >= run {
			continue
		}
		fmt.Fprintf(log, "::notice::Publish run %d, of build run %d, still waits for a Mac, and build run %d of %s is newer, so it is cancelled.\n",
			w.id, r, run, branch)
		if err := gh.cancel(w.id); err != nil {
			fmt.Fprintf(log, "cancelling %d failed: %v\n", w.id, err)
		}
	}
	return nil
}

// supersedeCommand is speakertrail-release supersede -branch B -run R,
// for the build of branch B that run R of builds.yml made.
func supersedeCommand(args []string) error {
	flags := flag.NewFlagSet("supersede", flag.ContinueOnError)
	branch := flags.String("branch", "", "the branch of the build, github.event.workflow_run.head_branch")
	run := flags.Int64("run", 0, "the run of builds.yml that made it, github.event.workflow_run.id")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *branch == "" || *run <= 0 {
		return errors.New("supersede needs -branch and -run")
	}
	return supersede(gitHubFromEnv(), *branch, *run, os.Stdout)
}
