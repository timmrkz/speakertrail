package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
)

// A run fails on main where nobody is looking, one on a schedule or the
// one of CI after a merge: no pull request
// waits on it and no session hears of it. So the run tells of itself, in
// one issue for each workflow, which a session finds among the open
// issues the way it finds any failing test on main. The first failure
// opens the issue, and each one after it, while the issue is open, adds a
// line to it as a comment, so the issue reads as the history of the
// nights that failed. Nothing closes it but the fix, because a run that
// passes the next night says nothing about why one failed.
//
// Ported from FrameFairy's cmd/framefairy-release/failed.go, see its
// docs/decisions/2026-11-21-a-failed-night-tells-of-itself.md. The label
// of security.yml's is security, where FrameFairy's is tests for all.

// failureHub is what telling of a failure asks of GitHub, so a test can
// stand in for it.
type failureHub interface {
	// failedJobs are the jobs of a run that failed or ran over their
	// limit, but for the one that only sums up the others.
	failedJobs(run int64) ([]job, error)
	// noMachine are the jobs of a run that ended without ever getting a
	// machine.
	noMachine(run int64) ([]job, error)
	// openIssue is the number of the open issue with exactly this title
	// that a workflow opened, 0 when there is none.
	openIssue(title string) (int, error)
	// newIssue opens an issue and gives its number.
	newIssue(title, body string, labels []string) (int, error)
	// comment adds a comment to an issue.
	comment(number int, body string) error
}

// job is a job of a run, and its page.
type job struct {
	id        int64
	name, url string
}

// failedLabels are the labels the issue of a workflow opens with.
// Important where FrameFairy's is critical: the app runs only on Tim's
// Mac, so a fix may wait its week (Tim, 4 December 2026), and a scan also
// fails when its database does not answer. One pull request is the size a
// fix usually is.
func failedLabels(workflow string) []string {
	kind := "tests"
	if workflow == "Security" {
		kind = "security"
	}
	return []string{kind, "priority/important", "size/medium"}
}

// failedTitle is the issue's title for a workflow, which is how the next
// failure finds it again.
func failedTitle(workflow string) string { return workflow + " failed on main" }

// failedLine is the line a failure adds: when, the run, the commit and
// the jobs that failed, each with its link.
func failedLine(when time.Time, runURL, commit string, jobs []job) string {
	short := commit
	if len(short) > 7 {
		short = short[:7]
	}
	names := make([]string, 0, len(jobs))
	for _, j := range jobs {
		names = append(names, fmt.Sprintf("[`%s`](%s)", j.name, j.url))
	}
	failed := "no job says it failed, so read the run"
	if len(names) > 0 {
		failed = "failed " + strings.Join(names, ", ")
	}
	return fmt.Sprintf("- %s, [run](%s), commit %s: %s", when.UTC().Format("2006-01-02"), runURL, short, failed)
}

// failedBody is the issue a first failure opens, laid out the way
// .github/ISSUE_TEMPLATE/issue.md says.
func failedBody(workflow, line string) string {
	return workflow + " failed on main, in a run nobody was waiting on. The workflow opened this issue itself, and adds a comment with the run each time it fails again while the issue is open.\n\n" +
		"## Seen\n\n" + line + "\n\n" +
		"## Cause\n\n" +
		"Not known yet. The log of a failed job comes first: its last lines say what failed.\n\n" +
		"Opened by `speakertrail-release failed`, see cmd/speakertrail-release/failed.go. Close it with the fix, the workflow never does.\n"
}

// failed tells of a run of workflow that failed: it opens the issue for
// the workflow, or adds the run to the one that is open.
func failed(gh failureHub, workflow, runURL, commit string, now time.Time, log io.Writer) error {
	run, err := strconv.ParseInt(path.Base(runURL), 10, 64)
	if err != nil || run <= 0 {
		return fmt.Errorf("-run %q is no address of a run, which ends in its number", runURL)
	}
	jobs, err := gh.failedJobs(run)
	if err != nil {
		return err
	}
	if len(jobs) == 0 && workflow == ciWorkflow {
		// GitHub calls a run failed when its Mac job got no Mac, and there
		// is nothing to fix in that: night.yml runs it again, see
		// macagain.go. Any other job that got no machine is told, since
		// nothing tries it again and what it checks went unchecked.
		lost, err := gh.noMachine(run)
		if err != nil {
			return err
		}
		if len(lost) == 1 && lost[0].name == macJob {
			fmt.Fprintln(log, "::notice::Nothing failed, only the Mac tests got no Mac.")
			return nil
		}
	}
	line := failedLine(now, runURL, commit, jobs)
	title := failedTitle(workflow)
	number, err := gh.openIssue(title)
	if err != nil {
		return err
	}
	if number != 0 {
		if err := gh.comment(number, "Failed again:\n\n"+line); err != nil {
			return err
		}
		fmt.Fprintf(log, "::error::%s failed again, told in issue #%d.\n", workflow, number)
		return nil
	}
	if number, err = gh.newIssue(title, failedBody(workflow, line), failedLabels(workflow)); err != nil {
		return err
	}
	fmt.Fprintf(log, "::error::%s failed, told in issue #%d.\n", workflow, number)
	return nil
}

func failedCommand(args []string, gh failureHub, now time.Time, log io.Writer) error {
	fs := flag.NewFlagSet("failed", flag.ContinueOnError)
	workflow := fs.String("workflow", "", "the workflow's name, as GitHub shows it")
	run := fs.String("run", "", "the address of the run that failed")
	commit := fs.String("commit", "", "the commit it ran on")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *workflow == "" || *run == "" || *commit == "" {
		return errors.New("failed needs -workflow, -run and -commit")
	}
	return failed(gh, *workflow, *run, *commit, now, log)
}
