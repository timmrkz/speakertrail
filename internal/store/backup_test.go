package store

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// person adds someone invented, with a profile text and, when verdict is
// not empty, a judgement.
func person(t *testing.T, s *Store, slug, text, verdict string) {
	t.Helper()
	if err := s.Update(func(d *Data) error {
		if !d.Started {
			if err := d.Start(t0); err != nil {
				return err
			}
		}
		p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/" + slug, Name: "Erfunden " + slug, City: "Köln"}, d.Searches[0], 0, t0)
		d.SetProfileText(p, text, t0)
		if verdict != "" {
			p.Judgement = &Judgement{Verdict: verdict, Why: "erfunden", Model: "m.gguf", At: t0, Of: "x"}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func backupOf(t *testing.T, s *Store) ([]byte, About) {
	t.Helper()
	var buf bytes.Buffer
	about, err := s.Backup(&buf, "0.1.0-test")
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), about
}

func stage(t *testing.T, dir string, b []byte) About {
	t.Helper()
	about, err := Stage(dir, bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return about
}

// The promise to Tim: on a new Mac, a backup brings back his people,
// their profile texts and the verdicts, as they were.
func TestABackupRestoredOnANewMacBringsBackPeopleTextsAndVerdicts(t *testing.T) {
	old := open(t, t.TempDir())
	person(t, old, "ada-erfunden", "# Ada Erfunden\n\nKeramik in Köln.", "ask")
	person(t, old, "bo-erfunden", "# Bo Erfunden\n\nYoga in Bonn.", "")
	b, about := backupOf(t, old)
	if about.People != 2 || about.App != "0.1.0-test" || !about.Made.Equal(t0) {
		t.Errorf("the backup says %+v, want 2 people, made by 0.1.0-test at %v", about, t0)
	}

	fresh := t.TempDir()
	if got := stage(t, fresh, b); got.People != 2 || got.Searches != about.Searches {
		t.Errorf("staged %+v, want what the backup said, %+v", got, about)
	}
	s := open(t, fresh)
	s.Read(func(d *Data) {
		if len(d.People) != 2 {
			t.Fatalf("%d people, want 2", len(d.People))
		}
		ada := d.PersonByProfile("https://www.linkedin.com/in/ada-erfunden")
		if ada == nil || ada.LinkedIn.Text != "# Ada Erfunden\n\nKeramik in Köln." || ada.Judgement == nil || ada.Judgement.Verdict != "ask" {
			t.Errorf("Ada came back as %+v", ada)
		}
	})
	if _, err := os.Stat(filepath.Join(fresh, RestoreDir)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the restore is still waiting after the app opened: %v", err)
	}
}

// Restoring over data that is there keeps it in before-restore, and the
// verdicts on the people there never come back onto the restored ones.
func TestARestoreKeepsTheDataBeforeAndDropsItsVerdicts(t *testing.T) {
	src := open(t, t.TempDir())
	person(t, src, "ada-erfunden", "Ada", "")
	b, _ := backupOf(t, src)
	// The backup holds no judgements.json, as one made before any
	// judgement.
	b = without(t, b, JudgementsName)

	dir := t.TempDir()
	here := open(t, dir)
	person(t, here, "ada-erfunden", "Ada", "no")
	person(t, here, "cem-erfunden", "Cem", "maybe")
	beforeMain, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}

	stage(t, dir, b)
	s := open(t, dir)
	s.Read(func(d *Data) {
		if len(d.People) != 1 {
			t.Fatalf("%d people, want the backup's 1", len(d.People))
		}
		if j := d.People[0].Judgement; j != nil {
			t.Errorf("Ada has the verdict %q from the data before the restore", j.Verdict)
		}
	})
	kept, err := os.ReadFile(filepath.Join(dir, BeforeRestoreDir, FileName))
	if err != nil || !bytes.Equal(kept, beforeMain) {
		t.Errorf("before-restore holds %d bytes (%v), want the %d of the file before", len(kept), err, len(beforeMain))
	}
	if _, err := os.Stat(filepath.Join(dir, BeforeRestoreDir, JudgementsName)); err != nil {
		t.Errorf("the judgements before were not kept: %v", err)
	}
}

// A restore cut short after it moved one file is finished the next time,
// and what it kept as before is still the data before, not half of each.
func TestARestoreCutShortIsFinishedNextTime(t *testing.T) {
	src := open(t, t.TempDir())
	person(t, src, "ada-erfunden", "Ada", "ask")
	b, _ := backupOf(t, src)

	dir := t.TempDir()
	here := open(t, dir)
	person(t, here, "bo-erfunden", "Bo", "")
	before, _ := os.ReadFile(filepath.Join(dir, FileName))
	stage(t, dir, b)
	// As takeRestore does, up to the first file moved.
	if err := keepBeforeRestore(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, RestoreDir, keptMark), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, RestoreDir, FileName), filepath.Join(dir, FileName)); err != nil {
		t.Fatal(err)
	}

	s := open(t, dir)
	s.Read(func(d *Data) {
		if len(d.People) != 1 || d.People[0].LinkedIn.Text != "Ada" || d.People[0].Judgement == nil {
			t.Errorf("people after the restore was finished: %+v", d.People)
		}
	})
	kept, _ := os.ReadFile(filepath.Join(dir, BeforeRestoreDir, FileName))
	if !bytes.Equal(kept, before) {
		t.Error("before-restore no longer holds the file before the restore")
	}
}

func TestWhatIsNoBackupIsRefused(t *testing.T) {
	src := open(t, t.TempDir())
	person(t, src, "ada-erfunden", "Ada", "")
	good, _ := backupOf(t, src)
	newer := replace(t, good, FileName, func(b []byte) []byte {
		var d map[string]any
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		d["version"] = Version + 1
		out, _ := json.Marshal(d)
		return out
	})
	for name, c := range map[string]struct {
		body []byte
		says string
	}{
		"not a zip":              {[]byte("Ada,Köln\n"), "not a backup"},
		"a zip without the file": {without(t, good, FileName), "not a backup"},
		"a newer version":        {newer, "newer Speaker Trail"},
		"a broken file":          {replace(t, good, FileName, func([]byte) []byte { return []byte("{") }), "cannot be read"},
		"broken texts":           {replace(t, good, TextsName, func([]byte) []byte { return []byte("{") }), "cannot be read"},
		"texts of another shape": {replace(t, good, TextsName, func([]byte) []byte { return []byte(`{"texts": []}`) }), "cannot be read"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			_, err := Stage(dir, bytes.NewReader(c.body), int64(len(c.body)))
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("got %v, want an error saying %q", err, c.says)
			}
			if _, err := os.Stat(filepath.Join(dir, RestoreDir)); !errors.Is(err, fs.ErrNotExist) {
				t.Error("a refused backup was staged")
			}
		})
	}
}

func TestNothingToBackUpBeforeTheFirstSave(t *testing.T) {
	s := open(t, t.TempDir())
	if _, err := s.Backup(&bytes.Buffer{}, "x"); err == nil {
		t.Fatal("a backup of nothing was made")
	}
}

// Backups taken while changes are saved are each one moment of the data:
// every person in the one file has their text in the texts file.
func TestBackupsWhileChangesAreSavedAreEachOneMoment(t *testing.T) {
	s := open(t, t.TempDir())
	person(t, s, "p-0", "text 0", "")
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := 1; i < 40; i++ {
			if err := s.Update(func(d *Data) error {
				p, _ := d.AddFound(Found{URL: fmt.Sprintf("https://www.linkedin.com/in/p-%d", i), Name: "Erfunden"}, d.Searches[0], 0, t0)
				d.SetProfileText(p, fmt.Sprintf("text %d", i), t0)
				return nil
			}); err != nil {
				t.Error(err)
				return
			}
		}
	})
	type taken struct {
		about About
		body  []byte
	}
	var mu sync.Mutex
	var backups []taken
	for range 3 {
		wg.Go(func() {
			for range 15 {
				var buf bytes.Buffer
				about, err := s.Backup(&buf, "x")
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				backups = append(backups, taken{about, buf.Bytes()})
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(backups) != 45 {
		t.Fatalf("%d backups, want 45", len(backups))
	}
	for _, b := range backups {
		files := unzip(t, b.body)
		var d Data
		var texts textsFile
		if err := json.Unmarshal(files[FileName], &d); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(files[TextsName], &texts); err != nil {
			t.Fatal(err)
		}
		if len(d.People) != b.about.People || len(texts.Texts) != b.about.People {
			t.Errorf("a backup says %d people, holds %d and %d texts", b.about.People, len(d.People), len(texts.Texts))
		}
	}
}

func unzip(t *testing.T, b []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		body, err := unpack(f)
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = body
	}
	return out
}

// rezip writes files as a zip again, with change applied to each.
func rezip(t *testing.T, b []byte, change func(name string, body []byte) ([]byte, bool)) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range unzip(t, b) {
		body, keep := change(name, body)
		if !keep {
			continue
		}
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func without(t *testing.T, b []byte, gone string) []byte {
	return rezip(t, b, func(name string, body []byte) ([]byte, bool) { return body, name != gone })
}

func replace(t *testing.T, b []byte, which string, fn func([]byte) []byte) []byte {
	return rezip(t, b, func(name string, body []byte) ([]byte, bool) {
		if name == which {
			return fn(body), true
		}
		return body, true
	})
}

// A backup of earlier in the month counts fewer calls to Exa than were
// made since. The restore keeps the more of each month, so a run never
// spends past the budget.
func TestARestoreNeverCountsFewerCallsThanWereMade(t *testing.T) {
	src := open(t, t.TempDir())
	person(t, src, "ada-erfunden", "Ada", "")
	if err := src.Update(func(d *Data) error {
		d.Calls["exa"] = map[string]int{"2026-10": 4, "2026-11": 5}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b, _ := backupOf(t, src)

	dir := t.TempDir()
	here := open(t, dir)
	person(t, here, "bo-erfunden", "Bo", "")
	if err := here.Update(func(d *Data) error {
		d.Calls["exa"] = map[string]int{"2026-11": 9, "2026-12": 3}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	stage(t, dir, b)
	s := open(t, dir)
	s.Read(func(d *Data) {
		want := map[string]int{"2026-10": 4, "2026-11": 9, "2026-12": 3}
		if fmt.Sprint(d.Calls["exa"]) != fmt.Sprint(want) {
			t.Errorf("calls %v, want %v", d.Calls["exa"], want)
		}
	})
	// And it is written, not only held.
	again := open(t, dir)
	again.Read(func(d *Data) {
		if d.Calls["exa"]["2026-11"] != 9 {
			t.Errorf("calls read back as %v", d.Calls["exa"])
		}
	})
	if taken, _ := s.RestoredBackup(); !taken {
		t.Error("the store does not say a backup was restored")
	}
}

// A waiting restore that cannot be read never keeps the app from
// opening: it is set aside, and the files there stay.
func TestAWaitingRestoreThatCannotBeReadIsSetAside(t *testing.T) {
	for name, list := range map[string]string{"a broken list": "{", "no list": "", "a list without the file": `["profile-texts.json"]`} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			here := open(t, dir)
			person(t, here, "bo-erfunden", "Bo", "")
			if err := os.MkdirAll(filepath.Join(dir, RestoreDir), 0o700); err != nil {
				t.Fatal(err)
			}
			if list != "" {
				if err := os.WriteFile(filepath.Join(dir, RestoreDir, listName), []byte(list), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s, err := Open(dir, func() time.Time { return t0 })
			if err != nil {
				t.Fatalf("the app does not open: %v", err)
			}
			s.Read(func(d *Data) {
				if len(d.People) != 1 || d.People[0].Name != "Erfunden bo-erfunden" {
					t.Errorf("people %+v, want Bo as before", d.People)
				}
			})
			taken, aside := s.RestoredBackup()
			if taken || aside != filepath.Join(dir, RestoreDir+".unreadable") {
				t.Errorf("restored %v, set aside in %q", taken, aside)
			}
			if _, err := os.Stat(aside); err != nil {
				t.Errorf("nothing was set aside: %v", err)
			}
		})
	}
}

// timesOut is a file whose reads fail from byte after on, as one in
// a cloud folder may that is not on the Mac yet.
type timesOut struct {
	r     io.ReaderAt
	after int64
}

func (f timesOut) ReadAt(p []byte, at int64) (int, error) {
	if at >= f.after {
		return 0, &fs.PathError{Op: "read", Path: "backup.zip", Err: errors.New("operation timed out")}
	}
	return f.r.ReadAt(p[:min(int64(len(p)), f.after-at)], at)
}

// A good backup that cannot be read just now says so, and is never called
// no backup, or Tim takes it for broken.
func TestABackupThatCannotBeReadNowIsNotCalledNoBackup(t *testing.T) {
	src := open(t, t.TempDir())
	person(t, src, "ada-erfunden", "Ada", "")
	good, _ := backupOf(t, src)
	_, err := ReadBackup(timesOut{r: bytes.NewReader(good)}, int64(len(good)))
	var read *fs.PathError
	if !errors.As(err, &read) || !strings.Contains(err.Error(), "could not be read") {
		t.Errorf("got %v, want that it could not be read, and why", err)
	}
}
