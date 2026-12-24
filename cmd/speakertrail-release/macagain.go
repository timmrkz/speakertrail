package main

import (
	"errors"
	"fmt"
	"io"
)

// Main's Mac tests, run again when they got no Mac. GitHub cancels a job
// that waited 15 minutes for one, and a shortage lasts hours, so night.yml
// asks at night: is main's newest run of CI over, and did its job macos
// get no Mac? Then GitHub runs that job again, in the same run, with the
// jobs that come after it. Only the newest run, since what an older one
// would test is in it.

// macHub is what running main's Mac tests again asks of GitHub, so a test
// can stand in for it.
type macHub interface {
	// mainRun is main's newest run of ci.yml by a push, 0 when there is
	// none, and whether it is over.
	mainRun() (run int64, over bool, err error)
	// noMachine are the jobs of a run that ended without ever getting a
	// machine, by their latest try.
	noMachine(run int64) ([]job, error)
	// again runs a job of a run that is over again, and what needs it.
	again(job int64) error
}

// ciWorkflow is ci.yml's name, macJob its job that runs on a Mac, and
// gateJob what its job passed is called, which sums up the others.
const (
	ciWorkflow = "CI"
	macJob     = "macos"
	gateJob    = "CI passed"
)

// macAgain runs main's Mac tests again when they got no Mac.
func macAgain(gh macHub, log io.Writer) error {
	run, over, err := gh.mainRun()
	if err != nil {
		return err
	}
	if run == 0 {
		return errors.New("main has no run of ci.yml, which cannot be right: every push to main starts one")
	}
	if !over {
		fmt.Fprintf(log, "Main's newest run, %d, is not over yet, so nothing is run again.\n", run)
		return nil
	}
	jobs, err := gh.noMachine(run)
	if err != nil {
		return err
	}
	for _, j := range jobs {
		if j.name != macJob {
			continue
		}
		if err := gh.again(j.id); err != nil {
			return err
		}
		fmt.Fprintf(log, "::notice::Main's Mac tests got no Mac, so they run again: %s\n", j.url)
		return nil
	}
	fmt.Fprintf(log, "Main's newest run, %d, got its Mac.\n", run)
	return nil
}
