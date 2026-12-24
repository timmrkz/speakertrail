package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// After Restore the app quits and opens again, so the backup is put in
// place before the app's file is read, see store.Open. It is done the way
// Relaunch on Updates opens a new build, by a step of our own: the same
// program, started again with the environment below, which waits for the
// app to be gone and then opens it. All it is told is in its environment,
// as for the install step.
const (
	envReopenApp = "SPEAKERTRAIL_REOPEN_APP" // the .app to open, or the program where it runs from none
	envReopenPID = "SPEAKERTRAIL_REOPEN_PID" // the app that quit, waited for
)

// reopenIfAsked does the step and ends the program, when this program was
// started to do it. Otherwise it returns at once. main calls it first.
func reopenIfAsked() {
	target := os.Getenv(envReopenApp)
	if target == "" {
		return
	}
	pid, _ := strconv.Atoi(os.Getenv(envReopenPID))
	for _, k := range []string{envReopenApp, envReopenPID} {
		_ = os.Unsetenv(k)
	}
	exe, _ := os.Executable()
	if err := (reopenStep{target: target, pid: pid, self: exe, gone: goneAtLast, launch: launchApp, run: runProgram}).do(); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// reopenStep is the step, with what it reaches handed in, so a test
// hands in its own.
type reopenStep struct {
	// target is the .app to open, or self, the program, where the app
	// runs from no bundle, as from make run on Linux.
	target, self string
	pid          int
	// gone waits for as long as the app lives, as on Relaunch.
	gone   func(pid int) bool
	launch func(app string) error
	run    func(program string) error
}

// do waits for the app to be gone and opens it. Only the app this program
// is, so the environment cannot have it open anything else.
func (s reopenStep) do() error {
	if s.pid <= 0 {
		return errors.New("the step was not told which app to wait for")
	}
	isApp := strings.HasSuffix(s.target, ".app") && filepath.IsAbs(s.target) && bundleOf(s.self) == s.target
	if !isApp && s.target != s.self {
		return fmt.Errorf("%q is not this app", s.target)
	}
	// The app was told to quit, and this step is what opens it again, so
	// it waits for as long as quitting takes, as on Relaunch, see
	// installStep.run.
	if !s.gone(s.pid) {
		return errors.New("the app did not quit")
	}
	if isApp {
		return s.launch(s.target)
	}
	return s.run(s.target)
}

// runProgram starts the program on its own, for an app that runs from no
// bundle.
func runProgram(program string) error {
	cmd := exec.Command(program)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// startReopen starts the step, on its own, so it outlives the app.
func startReopen() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	target := bundleOf(exe)
	if target == "" {
		target = exe
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), envReopenApp+"="+target, envReopenPID+"="+strconv.Itoa(os.Getpid()))
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
