package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"

	"github.com/timmrkz/speakertrail/internal/backups"
	"github.com/timmrkz/speakertrail/internal/store"
)

// The backups of the app's files, made once a day into Documents or the
// folder Tim picks, and put back with Restore, in Settings, Backups.
// What a backup holds and how a restore goes is internal/backups and
// store.Backup, see docs/backup.md. This is what the window calls, and
// the hourly look whether one is due.

// backupEvery is how often the app looks whether a backup is due. It
// makes at most one a day.
const backupEvery = time.Hour

// backing is the backups with what the app does around them: the hourly
// look, and the quit and open again after a restore.
type backing struct {
	k *backups.Keeper
	// pick asks for a folder in the system's open box, empty when Tim
	// cancelled.
	pick func() (string, error)
	// show shows a file or folder in Finder.
	show func(path string) error
	// idle closes the engine to new runs when none goes, as Relaunch
	// does, and reopen opens it again, see engine.CloseIfIdle.
	idle func() (reopen func(), ok bool)
	// reopen starts the step that opens the app again once it has quit,
	// see startReopen, and quit quits it.
	reopen func() error
	quit   func()
	// keepUpdate keeps a build that is ready from going in place as the
	// app quits for Restore, or lets it go again when Restore failed, see
	// updating.keepForRestore.
	keepUpdate func(keep bool)
	// restoring is set once a restore is staged and the app is on its
	// way out, so Cmd+Q's question is not asked, see leaving.asked.
	restoring atomic.Bool

	stopOnce sync.Once
	stopped  chan struct{}
	done     sync.WaitGroup
}

// every looks whether a backup is due now, and then every backupEvery,
// until stop. tick is the clock it waits on, so a test never waits.
func (b *backing) every(tick func() <-chan time.Time) {
	b.stopped = make(chan struct{})
	b.done.Go(func() {
		for {
			if _, made, err := b.k.Daily(); err != nil {
				theLog.line(zerolog.WarnLevel, "backups").Err(err).Msg("the daily backup could not be made")
			} else if made {
				theLog.line(zerolog.InfoLevel, "backups").Msg("the daily backup was made")
			}
			select {
			case <-b.stopped:
				return
			case <-tick():
			}
		}
	})
}

// stop ends the hourly look and lets a backup being made finish, and
// none is made after it. closeDown calls it.
func (b *backing) stop() {
	if b == nil {
		return
	}
	b.stopOnce.Do(func() {
		if b.stopped != nil {
			close(b.stopped)
		}
		b.k.Close()
		b.done.Wait()
	})
}

// errRunGoing refuses Restore while a run goes.
var errRunGoing = errors.New("a run is going. Restore when it is done")

// restore puts the backup called name in place and opens the app again.
// Never while a run goes, which the quit would stop half way, as
// Relaunch on Updates. A build that is ready is kept from going in place
// from the start, since Tim may quit while Restore backs up what is here,
// and the app then still opens again.
func (b *backing) restore(name string) error {
	reopen := func() {}
	if b.idle != nil {
		var ok bool
		if reopen, ok = b.idle(); !ok {
			return errRunGoing
		}
	}
	keep := func(keep bool) {
		if b.keepUpdate != nil {
			b.keepUpdate(keep)
		}
	}
	keep(true)
	if _, err := b.k.Restore(name); err != nil {
		keep(false)
		reopen()
		return err
	}
	theLog.line(zerolog.InfoLevel, "backups").Msg("a backup is restored once the app opens again")
	b.restoring.Store(true)
	if err := b.reopen(); err != nil {
		// The backup waits all the same, and is put in place the next
		// time Tim opens the app.
		theLog.line(zerolog.WarnLevel, "backups").Err(err).Msg("the app could not be opened again by itself")
	}
	b.quit()
	return nil
}

// The calls of Settings, Backups. Where the backups stand changes on its
// own too, as the daily backup is made, and is sent as the event backups.

// Backups is where the backups stand.
func (s *SpeakerTrail) Backups() backups.State { return s.backups.k.State() }

// BackUpNow makes a backup now, whether one is due or not.
func (s *SpeakerTrail) BackUpNow() (backups.State, error) {
	if _, err := s.backups.k.BackUp(); err != nil {
		return backups.State{}, backupError(err)
	}
	return s.backups.k.State(), nil
}

// ChooseBackupFolder asks for the folder backups go in, in the open box,
// or with useDefault goes back to the one in Documents. A folder that holds no
// backup of today gets one before the answer: made after it, the event
// that says so could reach the window first, and the answer then put
// back the empty folder.
func (s *SpeakerTrail) ChooseBackupFolder(useDefault bool) (backups.State, error) {
	k := s.backups.k
	folder := ""
	if !useDefault {
		picked, err := s.backups.pick()
		if err != nil {
			return backups.State{}, failure(err)
		}
		if picked == "" {
			return k.State(), nil
		}
		folder = picked
	}
	if err := k.SetFolder(folder); err != nil {
		return backups.State{}, refusal(err)
	}
	if _, _, err := k.Daily(); err != nil {
		theLog.line(zerolog.WarnLevel, "backups").Err(err).Msg("no backup could be made in the folder picked")
	}
	return k.State(), nil
}

// ShowBackups shows the newest backup in Finder, or the folder while it
// holds none.
func (s *SpeakerTrail) ShowBackups() error {
	st := s.backups.k.State()
	target := st.Folder
	if len(st.Backups) > 0 {
		target = filepath.Join(st.Folder, st.Backups[0].Name)
	} else if _, err := os.Stat(target); err != nil {
		return refusal(errors.New("there is no backup yet, and no folder to show"))
	}
	return failure(s.backups.show(target))
}

// LookAtBackup says what the backup called name in the folder holds, for
// Tim to see before he restores it.
func (s *SpeakerTrail) LookAtBackup(name string) (store.About, error) {
	about, err := s.backups.k.Look(name)
	return about, backupError(err)
}

// RestoreBackup backs up what is here, puts the backup called name in
// place for the next start, quits and opens again. Refused while a run
// goes.
func (s *SpeakerTrail) RestoreBackup(name string) error {
	return backupError(s.backups.restore(name))
}

// backupError is the backups' error as the window hears it: refused when
// it asks for what cannot be, like a backup while one is being made or a
// file that is no backup, which Tim can put right himself, and failed
// when the Mac failed, like a folder it cannot write.
func backupError(err error) error {
	if backups.Refused(err) || errors.Is(err, errRunGoing) {
		return refusal(err)
	}
	return failure(err)
}
