package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/backups"
	"github.com/timmrkz/speakertrail/internal/store"
)

// backingOver is the backups over a new app's folder with one person in
// it and one backup made, and what restore did.
func backingOver(t *testing.T, idle bool) (*backing, string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(d *store.Data) error { return d.Start(st.Now()) }); err != nil {
		t.Fatal(err)
	}
	did := &[]string{}
	b := &backing{
		k:      &backups.Keeper{Store: st, App: "test", Dir: dir, Home: t.TempDir()},
		idle:   func() (func(), bool) { return func() { *did = append(*did, "reopened the engine") }, idle },
		reopen: func() error { *did = append(*did, "reopen"); return nil },
		quit:   func() { *did = append(*did, "quit") },
	}
	// A build that is ready is kept before anything is staged, so a quit
	// while Restore backs up never puts it in place.
	b.keepUpdate = func(keep bool) {
		_, err := os.Stat(filepath.Join(dir, store.RestoreDir))
		switch {
		case keep && err == nil:
			*did = append(*did, "kept the build too late")
		case keep:
			*did = append(*did, "kept the build")
		default:
			*did = append(*did, "let the build go")
		}
	}
	e, err := b.k.BackUp()
	if err != nil {
		t.Fatal(err)
	}
	return b, e.Name, did
}

func TestRestoreQuitsAndOpensAgainWithTheBackupWaiting(t *testing.T) {
	b, name, did := backingOver(t, true)
	if err := b.restore(name); err != nil {
		t.Fatal(err)
	}
	if got := *did; !slices.Equal(got, []string{"kept the build", "reopen", "quit"}) {
		t.Errorf("restore did %q, want the build kept, reopen and quit", got)
	}
	if !b.restoring.Load() {
		t.Error("Cmd+Q's question would be asked on the way out")
	}
	if _, err := os.Stat(filepath.Join(b.k.Dir, store.RestoreDir)); err != nil {
		t.Errorf("nothing waits to be restored: %v", err)
	}
}

func TestNoRestoreWhileARunGoes(t *testing.T) {
	b, name, did := backingOver(t, false)
	if err := backupError(b.restore(name)); !refused(err) {
		t.Fatalf("restored while a run goes: %v, want it refused", err)
	}
	if len(*did) != 0 || b.restoring.Load() {
		t.Errorf("restore did %q", *did)
	}
	if _, err := os.Stat(filepath.Join(b.k.Dir, store.RestoreDir)); !os.IsNotExist(err) {
		t.Error("a backup waits to be restored")
	}
}

func TestAFailedRestoreLetsRunsStartAgain(t *testing.T) {
	b, _, did := backingOver(t, true)
	if err := b.restore("Speaker Trail 2020-01-01 at 00.00.00.zip"); err == nil {
		t.Fatal("a backup that is not there was restored")
	}
	if got := *did; !slices.Equal(got, []string{"kept the build", "let the build go", "reopened the engine"}) {
		t.Errorf("restore did %q, want the build let go and the engine open again", got)
	}
}

// Once the app stops everything, the hourly look ends and no backup is
// made after it, however the clock goes.
func TestNoBackupIsMadeOnceTheAppStopped(t *testing.T) {
	b, _, _ := backingOver(t, true)
	ticks := make(chan time.Time)
	b.every(func() <-chan time.Time { return ticks })
	b.stop()
	b.stop()
	if _, err := b.k.BackUp(); err != backups.ErrClosed {
		t.Errorf("a backup after the app stopped: %v", err)
	}
	select {
	case ticks <- time.Time{}:
		t.Error("the hourly look still runs")
	default:
	}
}

// refused says err is one the window hears as refused, see backupError.
func refused(err error) bool {
	var f *apipkg.Failure
	return errors.As(err, &f) && f.Refused
}
