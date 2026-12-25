package store

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Files are the app's files that hold what Tim made: the one file, the
// profile texts and the copy of the judgements. A backup holds these and
// nothing else. The Exa key, the models, the builds and the log stay out,
// since each is pasted once or downloaded again, see docs/backup.md.
// A build before one added here restores a backup without that file and
// says nothing, so whoever adds one thinks of raising Version.
var Files = []string{FileName, TextsName, JudgementsName}

// ErrNothingYet says there is nothing to back up, since the app has
// written nothing yet, as on a new Mac.
var ErrNothingYet = errors.New("there is nothing to back up yet")

// AboutName is the file inside a backup that says what it holds.
const AboutName = "about.json"

// RestoreDir is the folder in the app's folder a backup waits in, to be
// put in place the next time the app opens, see Stage and Open.
const RestoreDir = "restore"

// BeforeRestoreDir is the folder in the app's folder that keeps the files
// as they were before the last restore, so a restore can be taken back.
const BeforeRestoreDir = "before-restore"

// listName is the file in RestoreDir that lists which of Files the
// backup holds, so a file it does not hold is removed rather than kept
// from the data before. A judgements.json of other people would
// otherwise bring their verdicts back onto the restored ones.
const listName = "files.json"

// keptMark says the files before the restore are in BeforeRestoreDir, so
// a restore cut short is finished the next time without keeping the half
// restored files as the ones before.
const keptMark = ".kept"

// maxBackup is the most a backup may unpack to. The largest file of Tim's
// is the profile texts, a few megabytes. A file that says it unpacks to
// more is not a backup of this app.
const maxBackup = 1 << 30

// About is what a backup says of itself.
type About struct {
	// App is the version of the app that made it, Made when.
	App  string    `json:"app"`
	Made time.Time `json:"made"`
	// Version is the shape of the one file in it, see Version.
	Version  int `json:"version"`
	People   int `json:"people"`
	Searches int `json:"searches"`
	// Sum is the SHA-256 of the files in it, see Store.Current.
	Sum string `json:"sum,omitempty"`
}

// Backup writes the app's files as they are now to w, as a zip, with
// about.json saying what it holds. The files are read under the lock, so
// they are the same moment of the data, never one from before a change
// and one from after. app is the app's version.
func (s *Store) Backup(w io.Writer, app string) (About, error) {
	about, got, err := s.files(app)
	if err != nil {
		return About{}, err
	}
	z := zip.NewWriter(w)
	add := func(name string, body []byte) error {
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: about.Made})
		if err != nil {
			return err
		}
		_, err = f.Write(body)
		return err
	}
	head, err := json.MarshalIndent(about, "", "\t")
	if err != nil {
		return About{}, err
	}
	if err := add(AboutName, append(head, '\n')); err != nil {
		return About{}, err
	}
	for _, name := range Files {
		if b, ok := got[name]; ok {
			if err := add(name, b); err != nil {
				return About{}, err
			}
		}
	}
	if err := z.Close(); err != nil {
		return About{}, err
	}
	return about, nil
}

// Current is what a backup made now would say of itself, with About.Sum
// the SHA-256 of the app's files. A backup is due only when it changed.
func (s *Store) Current() (About, error) {
	about, _, err := s.files("")
	return about, err
}

// files reads the app's files under the lock, with what a backup of them
// says of itself.
func (s *Store) files(app string) (About, map[string][]byte, error) {
	var about About
	got := map[string][]byte{}
	var err error
	s.Read(func(d *Data) {
		about = About{App: app, Made: s.now().UTC(), Version: d.Version, People: len(d.People), Searches: len(d.Searches)}
		for _, name := range Files {
			b, rerr := os.ReadFile(filepath.Join(filepath.Dir(s.path), name))
			switch {
			case errors.Is(rerr, fs.ErrNotExist):
			case rerr != nil:
				err = rerr
				return
			default:
				got[name] = b
			}
		}
	})
	if err != nil {
		return About{}, nil, err
	}
	if got[FileName] == nil {
		return About{}, nil, ErrNothingYet
	}
	about.Sum = sumOf(got)
	return about, got, nil
}

// sumOf is the SHA-256 of the files, each by its name and length, so two
// files never add up to the same as one.
func sumOf(files map[string][]byte) string {
	h := sha256.New()
	for _, name := range Files {
		if b, ok := files[name]; ok {
			fmt.Fprintf(h, "%s %d\n", name, len(b))
			h.Write(b)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// backup is a backup read and checked: what it says of itself and its
// files by name.
type backup struct {
	about About
	files map[string][]byte
}

// ReadBackup reads the backup in r, size bytes long, and says what it
// holds.
// It fails for a file that is not a backup of this app, one whose one
// file cannot be read, and one of a higher Version. One of a build that
// knows more under the same Version is taken, and what this build does
// not know in its Files is kept as it is, see "Backups of another build" in
// docs/backup.md.
func ReadBackup(r io.ReaderAt, size int64) (About, error) {
	b, err := readBackup(r, size)
	if err != nil {
		return About{}, err
	}
	return b.about, nil
}

func readBackup(r io.ReaderAt, size int64) (backup, error) {
	z, err := zip.NewReader(r, size)
	// A file the Mac could not read just now may be a good backup, as one
	// in a cloud folder that is not on the Mac yet, so it says that.
	if unread := (*fs.PathError)(nil); errors.As(err, &unread) {
		return backup{}, fmt.Errorf("the backup could not be read: %w", err)
	}
	if err != nil {
		return backup{}, errors.New("this is not a backup of Speaker Trail")
	}
	b := backup{files: map[string][]byte{}}
	var total uint64
	var made time.Time
	var head []byte
	for _, f := range z.File {
		if f.Name != AboutName && !slices.Contains(Files, f.Name) {
			continue
		}
		if _, twice := b.files[f.Name]; twice || (f.Name == AboutName && head != nil) {
			return backup{}, fmt.Errorf("this backup holds %s twice", f.Name)
		}
		total += f.UncompressedSize64
		if total > maxBackup {
			return backup{}, errors.New("this file is too large to be a backup of Speaker Trail")
		}
		body, err := unpack(f)
		if err != nil {
			return backup{}, fmt.Errorf("%s in this backup cannot be read: %w", f.Name, err)
		}
		if f.Name == AboutName {
			head = body
			continue
		}
		b.files[f.Name] = body
		if f.Name == FileName {
			made = f.Modified
		}
	}
	one := b.files[FileName]
	if one == nil {
		return backup{}, errors.New("this is not a backup of Speaker Trail")
	}
	var d Data
	if err := json.Unmarshal(one, &d); err != nil {
		return backup{}, fmt.Errorf("the backup's %s cannot be read: %w", FileName, err)
	}
	if d.Version > Version {
		return backup{}, fmt.Errorf("this backup was made by a newer Speaker Trail, version %d. Update the app first", d.Version)
	}
	// Texts Open could not read would keep the app from opening. Of the
	// judgements it sets aside what it cannot read.
	if body, ok := b.files[TextsName]; ok {
		if err := json.Unmarshal(body, &textsFile{}); err != nil {
			return backup{}, fmt.Errorf("the backup's %s cannot be read: %w", TextsName, err)
		}
	}
	if body, ok := b.files[JudgementsName]; ok && !json.Valid(body) {
		return backup{}, fmt.Errorf("the backup's %s cannot be read", JudgementsName)
	}
	// What it says of itself, where it says it, and the people and
	// searches always as its one file has them.
	if head != nil {
		_ = json.Unmarshal(head, &b.about)
	}
	if b.about.Made.IsZero() {
		b.about.Made = made
	}
	b.about.Version, b.about.People, b.about.Searches = d.Version, len(d.People), len(d.Searches)
	b.about.Sum = sumOf(b.files)
	return b, nil
}

// unpack reads one file of a zip, never more than it says it holds.
func unpack(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	var buf bytes.Buffer
	n, err := io.Copy(&buf, io.LimitReader(rc, int64(f.UncompressedSize64)+1))
	if err != nil {
		return nil, err
	}
	if uint64(n) != f.UncompressedSize64 {
		return nil, errors.New("it is not as long as it says")
	}
	return buf.Bytes(), nil
}

// Stage reads the backup in r and puts its files in RestoreDir in dir,
// the app's folder, to be put in place the next time the app opens it.
// The data in memory is never swapped under a run or a judgement: the
// app quits and opens again. RestoreDir appears whole or not at all.
func Stage(dir string, r io.ReaderAt, size int64) (About, error) {
	b, err := readBackup(r, size)
	if err != nil {
		return About{}, err
	}
	tmp, err := os.MkdirTemp(dir, ".restore-*")
	if err != nil {
		return About{}, err
	}
	defer os.RemoveAll(tmp)
	var names []string
	for _, name := range Files {
		body, ok := b.files[name]
		if !ok {
			continue
		}
		if err := os.WriteFile(filepath.Join(tmp, name), body, 0o600); err != nil {
			return About{}, err
		}
		names = append(names, name)
	}
	list, err := json.Marshal(names)
	if err != nil {
		return About{}, err
	}
	if err := os.WriteFile(filepath.Join(tmp, listName), list, 0o600); err != nil {
		return About{}, err
	}
	// A restore staged before and not yet taken gives way to this one.
	if err := os.RemoveAll(filepath.Join(dir, RestoreDir)); err != nil {
		return About{}, err
	}
	if err := os.Rename(tmp, filepath.Join(dir, RestoreDir)); err != nil {
		return About{}, err
	}
	return b.about, nil
}

// takeRestore puts a staged backup in place in dir, before the files are
// read, and says whether it did. The files before go to BeforeRestoreDir
// first. Cut short, by a crash or a full disk, it is finished the next
// time the app opens, and the files before stay the ones from before. A
// staged backup whose list cannot be read is set aside, and its folder
// given back, so the app still opens with the files it has.
func takeRestore(dir string) (taken bool, aside string, err error) {
	staged := filepath.Join(dir, RestoreDir)
	raw, err := os.ReadFile(filepath.Join(staged, listName))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if _, err := os.Stat(staged); err == nil {
			aside, err := setAside(staged)
			return false, aside, err
		}
		return false, "", nil
	case err != nil:
		return false, "", err
	}
	var names []string
	if json.Unmarshal(raw, &names) != nil || !slices.Contains(names, FileName) {
		aside, err := setAside(staged)
		return false, aside, err
	}
	if _, err := os.Stat(filepath.Join(staged, keptMark)); errors.Is(err, fs.ErrNotExist) {
		if err := keepBeforeRestore(dir); err != nil {
			return false, "", err
		}
		if err := os.WriteFile(filepath.Join(staged, keptMark), nil, 0o600); err != nil {
			return false, "", err
		}
	} else if err != nil {
		return false, "", err
	}
	for _, name := range Files {
		at := filepath.Join(dir, name)
		if !slices.Contains(names, name) {
			if err := os.Remove(at); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, "", err
			}
			continue
		}
		// Moved already by a restore cut short, when it is not there.
		if err := os.Rename(filepath.Join(staged, name), at); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, "", err
		}
	}
	return true, "", os.RemoveAll(staged)
}

// setAside moves a staged backup that cannot be read out of the way, as
// readJudgements does with a copy it cannot read, and gives where.
func setAside(staged string) (string, error) {
	aside := staged + ".unreadable"
	if err := os.RemoveAll(aside); err != nil {
		return "", err
	}
	if err := os.Rename(staged, aside); err != nil {
		return "", err
	}
	return aside, nil
}

// keepCalls keeps, of the calls to each provider in each month, the more
// of what the data holds and what the file before the restore held. A
// backup of earlier in the month counts fewer calls than were made, and
// a run would then spend past the monthly budget, which may be billed.
func (d *Data) keepCalls(before string) bool {
	raw, err := os.ReadFile(before)
	if err != nil {
		return false
	}
	var was struct {
		Calls map[string]map[string]int `json:"calls"`
	}
	if json.Unmarshal(raw, &was) != nil {
		return false
	}
	changed := false
	for provider, months := range was.Calls {
		for m, n := range months {
			if n <= d.Calls[provider][m] {
				continue
			}
			if d.Calls[provider] == nil {
				d.Calls[provider] = map[string]int{}
			}
			d.Calls[provider][m] = n
			changed = true
		}
	}
	return changed
}

// keepBeforeRestore copies the files as they are into BeforeRestoreDir,
// made anew, so the restore can be taken back.
func keepBeforeRestore(dir string) error {
	before := filepath.Join(dir, BeforeRestoreDir)
	if err := os.RemoveAll(before); err != nil {
		return err
	}
	if err := os.MkdirAll(before, 0o700); err != nil {
		return err
	}
	for _, name := range Files {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(before, name), body, 0o600); err != nil {
			return err
		}
	}
	return nil
}
