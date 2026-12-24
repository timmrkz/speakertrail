package workflows

import (
	"path/filepath"
	"slices"
	"testing"
)

// One job says for the whole of CI whether a pull request may go in, so
// main's branch rule can require it by one name, whichever jobs the change
// started. It is skipped when nothing failed, which GitHub counts as
// passed, and runs, and fails, when any job before it failed or was
// stopped. So it needs every job of ci.yml, or a failure of one it does
// not know lets the change in: all but tell, which comes after it, and
// macos, since a Mac is scarce and a run that gets none would hold up a
// change that is fine.
//
// On the real disk: what is read is the repository's own CI.
func TestOneJobSaysWhetherCIPassed(t *testing.T) {
	t.Parallel()
	ci := readCalling(t, filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	passed, ok := ci.Jobs["passed"]
	if !ok {
		t.Fatal("ci.yml has no job passed, which main's branch rule requires")
	}
	if passed.Name != "CI passed" {
		t.Errorf("the job passed is called %q, and main's branch rule waits for a check called CI passed", passed.Name)
	}
	needs := words(passed.Needs)
	for job := range ci.Jobs {
		left := job == "passed" || job == "tell" || job == "macos"
		if slices.Contains(needs, job) == left {
			t.Errorf("passed needs %v, and whether it needs %s is wrong", needs, job)
		}
	}
	// always(), since a job that needs one that failed is otherwise
	// skipped, and skipped is passed.
	if want := "always() && (contains(needs.*.result, 'failure') || contains(needs.*.result, 'cancelled'))"; passed.If != want {
		t.Errorf("passed runs if %q, want %q", passed.If, want)
	}
	if n := len(passed.Steps); n != 1 || passed.Steps[0].Run == "" || passed.Forgiven != nil || passed.Steps[0].Forgiven != nil || passed.Steps[0].If != "" {
		t.Errorf("passed has %d steps, and wants one that always fails", n)
	}
}
