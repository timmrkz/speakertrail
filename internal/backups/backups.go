// Package backups keeps a copy of the app's files in a folder of Tim's
// choosing, one in Documents unless he picks another, once a day, and puts
// one back on Restore. A backup is the zip store.Backup writes. Tim chose
// daily backups to a folder on 8 December 2026, so nothing the app does
// can lose his people, see docs/backup.md.
package backups

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/timmrkz/speakertrail/internal/store"
)

// SettingsName is the file in the app's folder that says which folder Tim
// picked, and the last backup made into it. It is a file of its own, as
// updates.json is, so a build Tim tries that knows no backups never
// drops it when it writes the app's file.
const SettingsName = "backups.json"

// FolderName is the folder the backups go in, in Documents.
const FolderName = "Speaker Trail Backups"

// prefix and layout make a backup's name, like "Speaker Trail 2026-12-08
// at 22.15.03.zip", the way macOS names a screenshot. Finder shows no
// colon in a name, so the time is written with dots.
const (
	prefix = "Speaker Trail "
	layout = "2006-01-02 at 15.04.05"
	suffix = ".zip"
)

// Every backup of the last keepAll days is kept, every day of the last
// keepDays keeps its newest, and every month before them its newest, for
// good. About 30 files and then one more each month, a few megabytes
// each. The backup a restore makes first and the one it restored, both of
// one day, so stay.
const (
	keepAll  = 7
	keepDays = 30
)

// ErrBusy says a backup or a restore is being made already.
var ErrBusy = errors.New("a backup is being made already")

// ErrClosed says the app is on its way out and makes no more backups.
var ErrClosed = errors.New("the app is quitting")

// ErrFolderGone says the folder Tim picked is not there, renamed say, or
// in a cloud whose app is signed out.
var ErrFolderGone = errors.New("the folder is not there any more, pick it again with Change")

// maxFile is the largest file Look and Restore read as a backup. One of
// Tim's is a few megabytes, packed. A larger file named like a backup is
// refused before it is read, so it is never held in memory.
const maxFile = 256 << 20

// refused is an error that asks for what cannot be: a name or a file
// that is no backup. Tim can put it right himself, or need not. The rest
// are the Mac failing, like a folder it cannot write.
type refused struct{ error }

func (r refused) Unwrap() error { return r.error }

// Refused says err asks for what cannot be, rather than the Mac failing:
// a backup being made already, the app quitting, or a name or a file
// that is no backup.
func Refused(err error) bool {
	var r refused
	return errors.Is(err, ErrBusy) || errors.Is(err, ErrClosed) || errors.Is(err, ErrFolderGone) || errors.As(err, &r)
}

// Keeper makes the backups. It is safe to use from several goroutines.
type Keeper struct {
	Store *store.Store
	// App is the app's version, written into each backup.
	App string
	// Dir is the app's folder, where SettingsName is kept, and Home the
	// home folder the default folder is in.
	Dir, Home string
	// Now is the clock, time.Now when nil.
	Now func() time.Time
	Log *slog.Logger
	// Told hears where the backups stand whenever it changes.
	Told func(State)

	mu     sync.Mutex
	busy   bool
	closed bool
	failed string
	// work is the backup or restore being made, which Close waits for.
	work sync.WaitGroup
}

// State is where the backups stand, as Settings shows it.
type State struct {
	// Folder is where they go, and Chosen whether Tim picked it. Shown
	// is the folder as Finder names it, like "~/Documents/Speaker Trail
	// Backups".
	Folder string `json:"folder"`
	Shown  string `json:"shown"`
	Chosen bool   `json:"chosen"`
	// Busy says a backup or a restore is being made now.
	Busy bool `json:"busy"`
	// Failed is why the last backup failed, empty once one is made.
	Failed string `json:"failed,omitempty"`
	// Backups are those in the folder, newest first, and Unreadable why
	// the folder could not be read.
	Backups    []Entry `json:"backups"`
	Unreadable string  `json:"unreadable,omitempty"`
}

// Entry is one backup in the folder.
type Entry struct {
	Name  string    `json:"name"`
	Made  time.Time `json:"made"`
	Bytes int64     `json:"bytes"`
}

// settings is what SettingsName holds.
type settings struct {
	// Folder is the folder Tim picked, empty for the default.
	Folder string `json:"folder,omitempty"`
	// Sum is store.About.Sum of the last backup made, into LastFolder, so
	// a day without a change makes none.
	Sum        string `json:"sum,omitempty"`
	LastFolder string `json:"last_folder,omitempty"`
}

func (k *Keeper) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}
	return time.Now()
}

func (k *Keeper) log() *slog.Logger {
	if k.Log != nil {
		return k.Log
	}
	return slog.New(slog.DiscardHandler)
}

// Default is the folder backups go in until Tim picks one. It is on the
// Mac and in no cloud: Tim never used iCloud and wants none of it, and
// picks a folder of his Google Drive himself (24 December 2026).
func Default(home string) string { return filepath.Join(home, "Documents", FolderName) }

func (k *Keeper) settings() settings {
	var s settings
	if b, err := os.ReadFile(filepath.Join(k.Dir, SettingsName)); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

func (k *Keeper) save(s settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(k.Dir, ".backups-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(k.Dir, SettingsName))
}

// Folder is where the backups go, and whether Tim picked it.
func (k *Keeper) Folder() (string, bool) {
	if f := k.settings().Folder; f != "" {
		return f, true
	}
	return Default(k.Home), false
}

// SetFolder makes folder the one backups go in, and an empty one the
// default again. It must be a folder that is there.
func (k *Keeper) SetFolder(folder string) error {
	if folder != "" {
		if !filepath.IsAbs(folder) {
			return fmt.Errorf("%q is not a folder", folder)
		}
		info, err := os.Stat(folder)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a folder", folder)
		}
		folder = filepath.Clean(folder)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	s := k.settings()
	s.Folder = folder
	if err := k.save(s); err != nil {
		return err
	}
	k.failed = ""
	return nil
}

// State is where the backups stand now.
func (k *Keeper) State() State {
	folder, chosen := k.Folder()
	k.mu.Lock()
	st := State{Folder: folder, Shown: shown(folder, k.Home), Chosen: chosen, Busy: k.busy, Failed: k.failed}
	k.mu.Unlock()
	list, err := list(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		st.Unreadable = err.Error()
	}
	st.Backups = list
	if st.Backups == nil {
		st.Backups = []Entry{}
	}
	return st
}

// shown is folder as Tim reads it: in the home folder from ~, and
// elsewhere whole.
func shown(folder, home string) string {
	if home == "" {
		return folder
	}
	if rel, err := filepath.Rel(home, folder); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.Join("~", rel)
	}
	return folder
}

func (k *Keeper) tell() {
	if k.Told != nil {
		k.Told(k.State())
	}
}

// start marks a backup or a restore as begun, or says one is already.
func (k *Keeper) start() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closed {
		return ErrClosed
	}
	if k.busy {
		return ErrBusy
	}
	k.busy = true
	k.work.Add(1)
	return nil
}

// Close lets the backup being made finish and makes none after it, so
// nothing writes once the app has stopped everything (#169).
func (k *Keeper) Close() {
	k.mu.Lock()
	k.closed = true
	k.mu.Unlock()
	k.work.Wait()
}

func (k *Keeper) end(err error) {
	defer k.work.Done()
	k.mu.Lock()
	k.busy = false
	if err != nil {
		k.failed = err.Error()
	} else {
		k.failed = ""
	}
	k.mu.Unlock()
	k.tell()
}

// settled takes back what failed, once the folder can be read again and
// holds all there is to back up.
func (k *Keeper) settled() {
	k.mu.Lock()
	was := k.failed
	k.failed = ""
	k.mu.Unlock()
	if was != "" {
		k.tell()
	}
}

// BackUp makes a backup now, whether one is due or not.
func (k *Keeper) BackUp() (Entry, error) {
	if err := k.start(); err != nil {
		return Entry{}, err
	}
	k.tell()
	e, err := k.backUp()
	k.end(err)
	return e, err
}

// Daily makes a backup when the folder holds none from today and the
// files changed since the last one. The app asks at start and every hour.
func (k *Keeper) Daily() (Entry, bool, error) {
	folder, _ := k.Folder()
	list, err := list(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		k.mu.Lock()
		k.failed = fmt.Sprintf("the folder cannot be read: %v", err)
		k.mu.Unlock()
		k.tell()
		return Entry{}, false, err
	}
	now := k.now()
	if len(list) > 0 && sameDay(list[0].Made, now) {
		k.settled()
		return Entry{}, false, nil
	}
	current, err := k.Store.Current()
	switch {
	case errors.Is(err, store.ErrNothingYet):
		return Entry{}, false, nil
	case err != nil:
		return Entry{}, false, err
	}
	if s := k.settings(); len(list) > 0 && s.LastFolder == folder && s.Sum == current.Sum {
		k.settled()
		return Entry{}, false, nil
	}
	// On a new Mac, before Tim restores, the app holds nobody yet. A
	// backup of that would be the newest in a folder of his real ones.
	if current.People == 0 && len(list) > 0 {
		return Entry{}, false, nil
	}
	e, err := k.BackUp()
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrClosed) {
		return Entry{}, false, nil
	}
	return e, err == nil, err
}

// backUp writes the backup into the folder, whole or not at all, and lets
// the old ones go that are no longer kept.
func (k *Keeper) backUp() (Entry, error) {
	folder, chosen := k.Folder()
	if chosen {
		// One Tim picked is never made again: in a cloud's folder that is
		// gone, backups would go nowhere without a word.
		if _, err := os.Stat(folder); errors.Is(err, fs.ErrNotExist) {
			return Entry{}, ErrFolderGone
		}
	} else if err := os.MkdirAll(folder, 0o700); err != nil {
		return Entry{}, err
	}
	var buf bytes.Buffer
	about, err := k.Store.Backup(&buf, k.App)
	if err != nil {
		return Entry{}, err
	}
	made := k.now()
	name := prefix + made.In(time.Local).Format(layout) + suffix
	tmp, err := os.CreateTemp(folder, ".speakertrail-backup-*")
	if err != nil {
		return Entry{}, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return Entry{}, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return Entry{}, err
	}
	if err := tmp.Close(); err != nil {
		return Entry{}, err
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return Entry{}, err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(folder, name)); err != nil {
		return Entry{}, err
	}
	k.mu.Lock()
	s := k.settings()
	s.Sum, s.LastFolder = about.Sum, folder
	err = k.save(s)
	k.mu.Unlock()
	if err != nil {
		k.log().Warn("the last backup could not be written down", "err", err)
	}
	k.log().Info("a backup was made", "people", about.People, "bytes", buf.Len())
	k.prune(folder, made)
	return Entry{Name: name, Made: parse(name), Bytes: int64(buf.Len())}, nil
}

// prune removes the backups no longer kept: of the last keepDays, all but
// the newest of each day, and before them all but the newest of each
// month. Only files named as a backup are ever removed.
func (k *Keeper) prune(folder string, now time.Time) {
	list, err := list(folder)
	if err != nil {
		return
	}
	for _, e := range gone(list, now) {
		if err := os.Remove(filepath.Join(folder, e.Name)); err != nil {
			k.log().Warn("an old backup could not be removed", "err", err)
		}
	}
}

// gone are the backups of list, newest first, that are no longer kept.
func gone(list []Entry, now time.Time) []Entry {
	var out []Entry
	seen := map[string]bool{}
	for i, e := range list {
		local := e.Made.In(time.Local)
		key := local.Format("2006-01")
		switch age := now.Sub(e.Made); {
		case age < keepAll*24*time.Hour:
			continue
		case age < keepDays*24*time.Hour:
			key = local.Format("2006-01-02")
		}
		if i > 0 && seen[key] {
			out = append(out, e)
			continue
		}
		seen[key] = true
	}
	return out
}

// list is the backups in folder, newest first.
func list(folder string) ([]Entry, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, d := range entries {
		made := parse(d.Name())
		if made.IsZero() || !d.Type().IsRegular() {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue
		}
		out = append(out, Entry{Name: d.Name(), Made: made, Bytes: info.Size()})
	}
	slices.SortFunc(out, func(a, b Entry) int { return b.Made.Compare(a.Made) })
	return out, nil
}

// parse is when a backup was made, by its name, or zero for a name that
// is not a backup's.
func parse(name string) time.Time {
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
		return time.Time{}
	}
	at, err := time.ParseInLocation(layout, strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix), time.Local)
	if err != nil {
		return time.Time{}
	}
	return at
}

func sameDay(a, b time.Time) bool {
	a, b = a.In(time.Local), b.In(time.Local)
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// path is the backup called name in the folder, when it is one there.
func (k *Keeper) path(name string) (string, error) {
	folder, _ := k.Folder()
	if name != filepath.Base(name) || parse(name).IsZero() {
		return "", refused{fmt.Errorf("%q is not a backup", name)}
	}
	p := filepath.Join(folder, name)
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", refused{fmt.Errorf("%q is no longer in the folder", name)}
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", refused{fmt.Errorf("%q is not a backup", name)}
	}
	return p, nil
}

// open opens the backup called name in the folder, and reads what it
// holds, refused when it is no backup or too large to be one.
func (k *Keeper) open(name string) (*os.File, int64, store.About, error) {
	p, err := k.path(name)
	if err != nil {
		return nil, 0, store.About{}, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, 0, store.About{}, err
	}
	info, err := f.Stat()
	switch {
	case err != nil:
	case !info.Mode().IsRegular():
		err = refused{fmt.Errorf("%q is not a backup", name)}
	case info.Size() > maxFile:
		err = refused{errors.New("this file is too large to be a backup of Speaker Trail")}
	}
	if err != nil {
		_ = f.Close()
		return nil, 0, store.About{}, err
	}
	about, err := look(f, info.Size())
	if err != nil {
		_ = f.Close()
		return nil, 0, store.About{}, err
	}
	return f, info.Size(), about, nil
}

// look says what the backup in r holds. One that is no backup is refused,
// but one the Mac could not read, as a cloud folder has not brought it yet,
// failed.
func look(r io.ReaderAt, size int64) (store.About, error) {
	about, err := store.ReadBackup(r, size)
	if unread := (*fs.PathError)(nil); err == nil || errors.As(err, &unread) {
		return about, err
	}
	return store.About{}, refused{err}
}

// Look says what the backup called name holds, for Tim to see before he
// restores it.
func (k *Keeper) Look(name string) (store.About, error) {
	f, _, about, err := k.open(name)
	if err != nil {
		return store.About{}, err
	}
	_ = f.Close()
	return about, nil
}

// Restore puts the backup called name in place for the next time the app
// opens, see store.Stage. The files as they are now are backed up first,
// so the restore can be taken back by restoring that one. The app then
// quits and opens again, which is the caller's part.
func (k *Keeper) Restore(name string) (store.About, error) {
	if err := k.start(); err != nil {
		return store.About{}, err
	}
	k.tell()
	about, err := k.restore(name)
	k.end(err)
	return about, err
}

func (k *Keeper) restore(name string) (store.About, error) {
	f, size, _, err := k.open(name)
	if err != nil {
		return store.About{}, err
	}
	defer func() { _ = f.Close() }()
	// What is here now first, unless it holds nobody, as on a new Mac,
	// where the app wrote its file at start: a backup of that would be
	// the newest beside the real ones, as in Daily. A restore that cannot
	// keep what is here does not go on.
	current, err := k.Store.Current()
	switch {
	case errors.Is(err, store.ErrNothingYet):
	case err != nil:
		return store.About{}, err
	case current.People > 0:
		if _, err := k.backUp(); err != nil {
			return store.About{}, fmt.Errorf("what is here now could not be backed up first, so nothing was restored: %w", err)
		}
	}
	about, err := store.Stage(k.Dir, f, size)
	if err != nil {
		return store.About{}, err
	}
	k.log().Info("a backup waits to be restored when the app opens again", "people", about.People)
	return about, nil
}
