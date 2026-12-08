package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"

	"github.com/timmrkz/speakertrail/internal/backups"
)

// The backups of the app's files, made once a day into iCloud Drive or
// the folder Tim picks, and put back with Restore, in Settings, Backups.
// What a backup holds and how a restore goes is internal/backups and
// store.Backup, see docs/backup.md. This is what the window asks, and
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
	// app quits for Restore, see updating.keepForRestore.
	keepUpdate func()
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

// restore puts the backup called name in place and opens the app again.
// Never while a run goes, which the quit would stop half way, as
// Relaunch on Updates.
func (b *backing) restore(name string) error {
	reopen := func() {}
	if b.idle != nil {
		var ok bool
		if reopen, ok = b.idle(); !ok {
			return errors.New("a run is going. Restore when it is done")
		}
	}
	if _, err := b.k.Restore(name); err != nil {
		reopen()
		return err
	}
	theLog.line(zerolog.InfoLevel, "backups").Msg("a backup is restored once the app opens again")
	b.restoring.Store(true)
	if b.keepUpdate != nil {
		b.keepUpdate()
	}
	if err := b.reopen(); err != nil {
		// The backup waits all the same, and is put in place the next
		// time Tim opens the app.
		theLog.line(zerolog.WarnLevel, "backups").Err(err).Msg("the app could not be opened again by itself")
	}
	b.quit()
	return nil
}

// backupsAPI answers Settings, Backups, at /api/backups.
//
//	GET  /api/backups                   where the backups stand, backups.State
//	POST /api/backups/now               makes a backup now
//	POST /api/backups/folder            {"default": false} asks for a folder, true goes back to the default
//	POST /api/backups/show              shows the newest backup, or the folder, in Finder
//	GET  /api/backups/look?name=…       what a backup holds, store.About
//	POST /api/backups/restore           {"name": "…"} restores it, and the app opens again
//
// Where the backups stand changes on its own too, as the daily backup is
// made, and is sent as the event backups.
type backupsAPI struct{ b *backing }

func (a backupsAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	k := a.b.k
	failed := func(status int, err error) { refuse(w, status, err.Error()) }
	switch r.Method + " " + r.URL.Path {
	case "GET /api/backups":
		answer(w, http.StatusOK, k.State())
	case "POST /api/backups/now":
		if _, err := k.BackUp(); err != nil {
			failed(http.StatusConflict, err)
			return
		}
		answer(w, http.StatusOK, k.State())
	case "POST /api/backups/folder":
		var body struct {
			Default bool `json:"default"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			refuse(w, http.StatusBadRequest, "The request is not valid JSON")
			return
		}
		folder := ""
		if !body.Default {
			picked, err := a.b.pick()
			if err != nil {
				failed(http.StatusConflict, err)
				return
			}
			if picked == "" {
				answer(w, http.StatusOK, k.State())
				return
			}
			folder = picked
		}
		if err := k.SetFolder(folder); err != nil {
			failed(http.StatusConflict, err)
			return
		}
		// A folder that holds no backup of today gets one, before the
		// answer. Made after it, the event that says so could reach the
		// window first, and the answer then put back the empty folder.
		if _, _, err := k.Daily(); err != nil {
			theLog.line(zerolog.WarnLevel, "backups").Err(err).Msg("no backup could be made in the folder picked")
		}
		answer(w, http.StatusOK, k.State())
	case "POST /api/backups/show":
		st := k.State()
		target := st.Folder
		if len(st.Backups) > 0 {
			target = filepath.Join(st.Folder, st.Backups[0].Name)
		} else if _, err := os.Stat(target); err != nil {
			failed(http.StatusConflict, errors.New("there is no backup yet, and no folder to show"))
			return
		}
		if err := a.b.show(target); err != nil {
			failed(http.StatusConflict, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "GET /api/backups/look":
		about, err := k.Look(r.URL.Query().Get("name"))
		if err != nil {
			failed(http.StatusConflict, err)
			return
		}
		answer(w, http.StatusOK, about)
	case "POST /api/backups/restore":
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			refuse(w, http.StatusBadRequest, "The request is not valid JSON")
			return
		}
		if err := a.b.restore(body.Name); err != nil {
			failed(http.StatusConflict, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		refuse(w, http.StatusNotFound, "No such endpoint")
	}
}
