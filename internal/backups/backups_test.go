package backups

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/store"
)

func TestMain(m *testing.M) {
	// Names and days are in the Mac's own time. The tests hold it still.
	time.Local = time.FixedZone("CET", 3600)
	os.Exit(m.Run())
}

// clock is a time the test moves by hand.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
func (c *clock) move(d time.Duration) {
	c.mu.Lock()
	c.at = c.at.Add(d)
	c.mu.Unlock()
}

// keeper is a Keeper over a new app's folder with a home of its own, and
// the folder its backups go in.
func keeper(t *testing.T) (*Keeper, *clock) {
	t.Helper()
	c := &clock{at: time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC)}
	dir := t.TempDir()
	st, err := store.Open(dir, c.now)
	if err != nil {
		t.Fatal(err)
	}
	k := &Keeper{Store: st, App: "0.1.0-test", Dir: dir, Home: t.TempDir(), Now: c.now}
	return k, c
}

// add adds someone invented, so the files change.
func add(t *testing.T, k *Keeper, slug string) {
	t.Helper()
	if err := k.Store.Update(func(d *store.Data) error {
		if !d.Started {
			if err := d.Start(k.now()); err != nil {
				return err
			}
		}
		d.AddFound(store.Found{URL: "https://www.linkedin.com/in/" + slug, Name: "Erfunden " + slug, City: "Köln"}, d.Searches[0], 0, k.now())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func names(t *testing.T, k *Keeper) []string {
	t.Helper()
	st := k.State()
	if st.Unreadable != "" {
		t.Fatal(st.Unreadable)
	}
	var out []string
	for _, e := range st.Backups {
		out = append(out, e.Name)
	}
	return out
}

// The default stays on the Mac, where it has an iCloud Drive too, which
// Tim does not use.
func TestTheDefaultFolderIsInDocumentsAndNeverInICloud(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, want := Default(home), filepath.Join(home, "Documents", "Speaker Trail Backups"); got != want {
		t.Errorf("the default is %s, want %s", got, want)
	}
}

func TestTheFolderIsShownFromTheHomeFolderOn(t *testing.T) {
	home := "/Users/erfunden"
	for folder, want := range map[string]string{
		"/Users/erfunden/Documents/Speaker Trail Backups":           "~/Documents/Speaker Trail Backups",
		"/Users/erfunden/Library/CloudStorage/GoogleDrive/My Drive": "~/Library/CloudStorage/GoogleDrive/My Drive",
		"/Volumes/Stick/Backups":                                    "/Volumes/Stick/Backups",
		"/Users/erfundene":                                          "/Users/erfundene",
	} {
		if got := shown(folder, home); got != want {
			t.Errorf("%s is shown as %q, want %q", folder, got, want)
		}
	}
}

func TestADailyBackupIsMadeOncePerDayAndOnlyAfterAChange(t *testing.T) {
	k, c := keeper(t)
	if _, made, err := k.Daily(); made || err != nil {
		t.Fatalf("a backup of nothing: made %v, %v", made, err)
	}
	add(t, k, "ada")
	if _, made, err := k.Daily(); !made || err != nil {
		t.Fatalf("the first backup: made %v, %v", made, err)
	}
	add(t, k, "bo")
	// 21:00 UTC is 22:00 here, so an hour on is the same day and three
	// the next.
	c.move(time.Hour)
	if _, made, _ := k.Daily(); made {
		t.Error("a second backup the same day")
	}
	c.move(2 * time.Hour)
	if _, made, err := k.Daily(); !made || err != nil {
		t.Fatalf("the next day, after a change: made %v, %v", made, err)
	}
	c.move(24 * time.Hour)
	if _, made, _ := k.Daily(); made {
		t.Error("a backup the day after, with no change")
	}
	want := []string{"Speaker Trail 2026-12-09 at 01.00.00.zip", "Speaker Trail 2026-12-08 at 22.00.00.zip"}
	if got := names(t, k); !slices.Equal(got, want) {
		t.Errorf("backups %q, want %q", got, want)
	}
}

func TestOldBackupsThinOutToOneADayAndThenOneAMonth(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	at := func(s string) Entry {
		m, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return Entry{Name: s, Made: m}
	}
	list := []Entry{
		at("2026-12-08 10:00"), at("2026-12-08 09:00"), // this week: both stay
		at("2026-11-25 18:00"), at("2026-11-25 08:00"), // this month: the newest of the day
		at("2026-11-24 08:00"),
		at("2026-10-20 08:00"), at("2026-10-02 08:00"), // before: the newest of the month
		at("2026-09-30 08:00"),
	}
	var got []string
	for _, e := range gone(list, now) {
		got = append(got, e.Name)
	}
	if want := []string{"2026-11-25 08:00", "2026-10-02 08:00"}; !slices.Equal(got, want) {
		t.Errorf("removed %q, want %q", got, want)
	}
	if g := gone(list[:1], now.Add(400*24*time.Hour)); len(g) != 0 {
		t.Errorf("the only backup, a year old, was removed: %v", g)
	}
}

func TestPruningNeverTouchesOtherFiles(t *testing.T) {
	k, c := keeper(t)
	add(t, k, "ada")
	folder, _ := k.Folder()
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(folder, "Speaker Trail notes.zip")
	if err := os.WriteFile(other, []byte("Tims"), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := range 40 {
		add(t, k, fmt.Sprintf("p%d", i))
		if _, err := k.BackUp(); err != nil {
			t.Fatal(err)
		}
		c.move(24 * time.Hour)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("a file not named as a backup was removed: %v", err)
	}
	// 40 days, 8 December to 16 January: 30 days of one a day, and the
	// 10 before them, all in December, as one.
	if n := len(names(t, k)); n != 31 {
		t.Errorf("%d backups kept, want 31", n)
	}
}

func TestARestoreBacksUpWhatIsThereFirst(t *testing.T) {
	k, c := keeper(t)
	add(t, k, "ada")
	first, err := k.BackUp()
	if err != nil {
		t.Fatal(err)
	}
	add(t, k, "bo")
	c.move(time.Minute)
	if got, err := k.Look(first.Name); err != nil || got.People != 1 {
		t.Fatalf("Look says %+v, %v, want 1 person", got, err)
	}
	about, err := k.Restore(first.Name)
	if err != nil || about.People != 1 {
		t.Fatalf("Restore: %+v, %v", about, err)
	}
	list := names(t, k)
	if len(list) != 2 || list[0] != "Speaker Trail 2026-12-08 at 22.01.00.zip" {
		t.Fatalf("backups %q, want the one made before the restore first", list)
	}
	if got, _ := k.Look(list[0]); got.People != 2 {
		t.Errorf("the backup made before the restore holds %d people, want 2", got.People)
	}
	if _, err := os.Stat(filepath.Join(k.Dir, store.RestoreDir)); err != nil {
		t.Errorf("nothing waits to be restored: %v", err)
	}
	again, err := store.Open(k.Dir, c.now)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(d *store.Data) {
		if len(d.People) != 1 {
			t.Errorf("%d people after the app opened again, want 1", len(d.People))
		}
	})
}

func TestOnlyABackupInTheFolderCanBeRestored(t *testing.T) {
	k, _ := keeper(t)
	add(t, k, "ada")
	if _, err := k.BackUp(); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "Speaker Trail 2026-12-08 at 22.00.00.zip")
	for _, name := range []string{"../" + filepath.Base(outside), outside, "speakertrail.json", "Speaker Trail 2026-12-07 at 22.00.00.zip"} {
		if _, err := k.Restore(name); err == nil {
			t.Errorf("%q was restored", name)
		}
	}
	if _, err := os.Stat(filepath.Join(k.Dir, store.RestoreDir)); !errors.Is(err, os.ErrNotExist) {
		t.Error("something waits to be restored")
	}
}

func TestAPickedFolderIsUsedAndAFailureIsSaid(t *testing.T) {
	k, _ := keeper(t)
	add(t, k, "ada")
	if err := k.SetFolder(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a folder that is not there was picked")
	}
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := k.SetFolder(file); err == nil {
		t.Error("a file was picked as the folder")
	}
	// A folder that turns out to be a file says so, and the next good
	// backup takes that back.
	k.Home = file
	if _, err := k.BackUp(); err == nil || k.State().Failed == "" {
		t.Fatalf("a backup into a file: %v, failed %q", err, k.State().Failed)
	}
	picked := t.TempDir()
	if err := k.SetFolder(picked); err != nil {
		t.Fatal(err)
	}
	if _, err := k.BackUp(); err != nil {
		t.Fatal(err)
	}
	st := k.State()
	if st.Folder != picked || !st.Chosen || st.Failed != "" || len(st.Backups) != 1 {
		t.Errorf("state %+v, want one backup in %s", st, picked)
	}
}

// A folder of Google Drive that Tim renamed, or that is gone since Drive
// is signed out, is not made again: backups in it would go nowhere, and
// Settings would say all is well.
func TestAPickedFolderThatIsGoneIsSaidAndNeverMadeAgain(t *testing.T) {
	k, _ := keeper(t)
	add(t, k, "ada")
	picked := filepath.Join(t.TempDir(), "My Drive", "Backups")
	if err := os.MkdirAll(picked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := k.SetFolder(picked); err != nil {
		t.Fatal(err)
	}
	if _, made, err := k.Daily(); err != nil || !made {
		t.Fatalf("the first daily backup: made %v, %v", made, err)
	}
	away := picked + " away"
	if err := os.Rename(picked, away); err != nil {
		t.Fatal(err)
	}
	if _, made, err := k.Daily(); made || !errors.Is(err, ErrFolderGone) || !Refused(err) {
		t.Errorf("the daily backup without its folder: made %v, %v", made, err)
	}
	if _, err := k.BackUp(); !errors.Is(err, ErrFolderGone) {
		t.Errorf("Back up now without its folder: %v", err)
	}
	if _, err := os.Stat(picked); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder was made again: %v", err)
	}
	if got := k.State().Failed; got != ErrFolderGone.Error() {
		t.Errorf("Settings says %q", got)
	}
	// Once it is back, with nothing new to back up, nothing failed.
	if err := os.Rename(away, picked); err != nil {
		t.Fatal(err)
	}
	if _, made, err := k.Daily(); err != nil || made {
		t.Errorf("the daily backup with nothing new: made %v, %v", made, err)
	}
	if got := k.State().Failed; got != "" {
		t.Errorf("Settings still says %q", got)
	}
}

// Back up now pressed while the hourly backup runs makes one at a time,
// and no half written file is ever in the folder.
func TestBackupsAskedFromSeveralGoroutinesAreMadeOneAtATime(t *testing.T) {
	k, c := keeper(t)
	add(t, k, "ada")
	var told sync.Mutex
	busyTold := 0
	k.Told = func(s State) {
		told.Lock()
		if s.Busy {
			busyTold++
		}
		told.Unlock()
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var made, busy int
	for i := range 8 {
		wg.Go(func() {
			var err error
			if i%2 == 0 {
				_, err = k.BackUp()
			} else {
				_, _, err = k.Daily()
			}
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				made++
			case errors.Is(err, ErrBusy):
				busy++
			default:
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if made+busy != 8 {
		t.Errorf("%d made and %d busy of 8", made, busy)
	}
	folder, _ := k.Folder()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "Speaker Trail ") {
			t.Errorf("%s is left in the folder", e.Name())
		}
	}
	if k.State().Busy {
		t.Error("still busy after every backup returned")
	}
	if busyTold == 0 {
		t.Error("Settings never heard that a backup was being made")
	}
	_ = c
}

// On a new Mac, before Tim restores, the app has nobody yet, and a
// backup of that never becomes the newest beside his real ones.
func TestANewMacWithNobodyMakesNoBackupBesideRealOnes(t *testing.T) {
	old, _ := keeper(t)
	add(t, old, "ada")
	if _, err := old.BackUp(); err != nil {
		t.Fatal(err)
	}
	folder, _ := old.Folder()

	fresh, c := keeper(t)
	if err := fresh.Store.Update(func(d *store.Data) error { return d.Start(fresh.now()) }); err != nil {
		t.Fatal(err)
	}
	if err := fresh.SetFolder(folder); err != nil {
		t.Fatal(err)
	}
	c.move(48 * time.Hour)
	if _, made, err := fresh.Daily(); made || err != nil {
		t.Errorf("a backup of nobody: made %v, %v", made, err)
	}
	if n := len(names(t, fresh)); n != 1 {
		t.Errorf("%d backups, want the one from the old Mac", n)
	}
}

// On a new Mac the app holds nobody yet, though it wrote its file at
// start. Restore puts the old Mac's backup in place without first
// backing up that nobody beside it.
func TestARestoreOnANewMacBacksUpNobodyFirst(t *testing.T) {
	old, _ := keeper(t)
	add(t, old, "ada")
	first, err := old.BackUp()
	if err != nil {
		t.Fatal(err)
	}
	folder, _ := old.Folder()

	fresh, c := keeper(t)
	if err := fresh.Store.Update(func(d *store.Data) error { return d.Start(fresh.now()) }); err != nil {
		t.Fatal(err)
	}
	if err := fresh.SetFolder(folder); err != nil {
		t.Fatal(err)
	}
	c.move(48 * time.Hour)
	if about, err := fresh.Restore(first.Name); err != nil || about.People != 1 {
		t.Fatalf("Restore: %+v, %v", about, err)
	}
	if list := names(t, fresh); len(list) != 1 || list[0] != first.Name {
		t.Errorf("backups %q, want only the one from the old Mac", list)
	}
}

// What Tim can put right himself, or need not, is refused: a backup
// being made, a name or a file that is no backup. The Mac failing, like
// a folder it cannot write, is not.
func TestWhatCannotBeIsRefusedAndTheMacFailingIsNot(t *testing.T) {
	k, c := keeper(t)
	add(t, k, "ada")
	first, err := k.BackUp()
	if err != nil {
		t.Fatal(err)
	}
	folder, _ := k.Folder()
	notZip := "Speaker Trail 2026-12-01 at 10.00.00.zip"
	if err := os.WriteFile(filepath.Join(folder, notZip), []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../x", "speakertrail.json", "Speaker Trail 2026-12-07 at 22.00.00.zip", notZip} {
		if _, err := k.Look(name); !Refused(err) {
			t.Errorf("Look(%q): %v, want it refused", name, err)
		}
		if _, err := k.Restore(name); !Refused(err) {
			t.Errorf("Restore(%q): %v, want it refused", name, err)
		}
	}
	if !Refused(ErrBusy) || !Refused(ErrClosed) {
		t.Error("a backup being made, or the app quitting, is not refused")
	}

	// The folder turns into a file: the backup of what is here fails,
	// and that is the Mac failing, not Tim asking wrong.
	add(t, k, "bo")
	c.move(time.Minute)
	held := filepath.Join(t.TempDir(), first.Name)
	if err := os.Rename(filepath.Join(folder, first.Name), held); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := k.BackUp(); err == nil || Refused(err) {
		t.Errorf("a backup into a file: %v, want it failed, not refused", err)
	}
}

// A file named like a backup but larger than any backup is refused
// before it is read.
func TestAFileTooLargeToBeABackupIsNotRead(t *testing.T) {
	k, _ := keeper(t)
	add(t, k, "ada")
	if _, err := k.BackUp(); err != nil {
		t.Fatal(err)
	}
	folder, _ := k.Folder()
	name := "Speaker Trail 2026-12-01 at 10.00.00.zip"
	f, err := os.Create(filepath.Join(folder, name))
	if err != nil {
		t.Fatal(err)
	}
	// Sparse, so the test writes nothing of its size.
	if err := f.Truncate(maxFile + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Look(name); !Refused(err) || !strings.Contains(err.Error(), "too large") {
		t.Errorf("Look: %v, want it refused as too large", err)
	}
	if _, err := k.Restore(name); !Refused(err) || !strings.Contains(err.Error(), "too large") {
		t.Errorf("Restore: %v, want it refused as too large", err)
	}
}

// unread is a file whose reads fail, as one a cloud folder has not
// brought to the Mac yet.
type unread struct{}

func (unread) ReadAt([]byte, int64) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: "x.zip", Err: errors.New("operation timed out")}
}

// A backup whose file cannot be read just now failed. It is not refused
// as no backup, which a file that is read and is none is.
func TestAFileThatCannotBeReadIsFailedNotRefused(t *testing.T) {
	if _, err := look(unread{}, 4000); err == nil || Refused(err) {
		t.Errorf("a read that failed: %v, want it failed", err)
	}
	if _, err := look(strings.NewReader("no zip"), 6); !Refused(err) {
		t.Errorf("a file that is no backup: %v, want it refused", err)
	}
}
