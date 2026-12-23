package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/updates"
)

var at = time.Date(2026, 11, 27, 21, 0, 0, 0, time.UTC)

const (
	headSHA = "1111111111111111111111111111111111111111"
	oldSHA  = "2222222222222222222222222222222222222222"
)

// packedBuild is a build as pack and sign leave it: a folder with its
// parts, its packed zip, two pieces and a patch, the zip and the entry.
//
// On the real disk: publish reads what pack and sign wrote as files.
func packedBuild(t *testing.T) (dir string, p updates.Parts) {
	t.Helper()
	dir = t.TempDir()
	p = updates.Parts{Parts: []updates.Part{
		{Name: "Contents/MacOS/speakertrail-app", SHA256: strings.Repeat("a", 64), Packed: 20, Patches: []updates.Patch{{From: strings.Repeat("c", 64), Size: 5}}},
		{Name: "Contents/Frameworks/libonnxruntime.dylib", SHA256: strings.Repeat("b", 64), Packed: 20},
	}}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		partsFile: data, packedWhole: []byte("whole"), "app.zip": []byte("zip"), "entry.json": []byte("{}"),
		updates.PieceName(strings.Repeat("a", 64)):                          make([]byte, 20),
		updates.PieceName(strings.Repeat("b", 64)):                          make([]byte, 20),
		updates.PatchName(strings.Repeat("c", 64), strings.Repeat("a", 64)): []byte("patch"),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, p
}

// The pieces the release lacks go up first, then the zip, its packed zip
// and its parts, then the entry, then the mark on the commit, and the
// patches last. A piece already there is not sent again. A patch that
// cannot go up costs no failure.
func TestABuildGoesUpBeforeItsEntryAndItsPatchesAfter(t *testing.T) {
	t.Parallel()
	dir, _ := packedBuild(t)
	gh := newFakeHub(at)
	gh.put(updates.PieceName(strings.Repeat("b", 64)), []byte("b"), at)
	patch := updates.PatchName(strings.Repeat("c", 64), strings.Repeat("a", 64))
	gh.refuse[patch] = true
	var log strings.Builder
	zip := "app-pr-58-0.3.0-pr58.2222222.zip"
	if err := publish(gh, filepath.Join(dir, "app.zip"), zip, dir, filepath.Join(dir, "entry.json"), "pr-58", oldSHA, &log); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"upload " + updates.PieceName(strings.Repeat("a", 64)),
		"upload " + zip,
		"upload " + updates.PackedName(zip),
		"upload " + updates.PartsName(zip),
		"upload next-channel-pr-58.json",
		"rename next-channel-pr-58.json channel-pr-58.json",
		"ready " + oldSHA + " success On the Updates page as pr-58",
	}
	if got := gh.doneWith(""); !slices.Equal(got, want) {
		t.Errorf("did\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(log.String(), "::warning::"+patch) {
		t.Errorf("the patch that did not go up was not said: %s", log.String())
	}
	// main's build marks no commit: its checks are main's own.
	gh = newFakeHub(at)
	if err := publish(gh, filepath.Join(dir, "app.zip"), "app-main.zip", dir, filepath.Join(dir, "entry.json"), "main", oldSHA, &log); err != nil {
		t.Fatal(err)
	}
	if got := gh.doneWith("ready"); len(got) != 0 {
		t.Errorf("main's commit was marked: %v", got)
	}
	// But one whose publish failed before says it is up now.
	failed := newFakeHub(at)
	failed.marked[oldSHA] = []mark{{"error", at}}
	if err := publish(failed, filepath.Join(dir, "app.zip"), "app-main.zip", dir, filepath.Join(dir, "entry.json"), "main", oldSHA, &log); err != nil {
		t.Fatal(err)
	}
	if got := failed.doneWith("ready"); !slices.Equal(got, []string{"ready " + oldSHA + " success On the Updates page as main"}) {
		t.Errorf("main's commit that failed before says %v", got)
	}
	if got := gh.doneWith("upload patch-"); len(got) != 1 {
		t.Errorf("the patch went up %v", got)
	}
}

// A piece and a patch the release holds, packed by an older zstd package,
// are other sizes than this build's own packing of the same files. The
// parts that go up name the sizes in the release, or the app would refuse
// the pieces and download the whole build. A patch that then weighs no
// less than its piece is left out, and never goes up.
func TestPublishedPartsNameTheSizesTheReleaseHolds(t *testing.T) {
	t.Parallel()
	dir, _ := packedBuild(t)
	a, b, c := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	for _, tt := range []struct {
		name         string
		piece, patch int
		packed       int64
		patches      []updates.Patch
	}{
		{"nothing there", 0, 0, 20, []updates.Patch{{From: c, Size: 5}}},
		{"a piece of another size", 23, 0, 23, []updates.Patch{{From: c, Size: 5}}},
		{"a patch of another size", 23, 7, 23, []updates.Patch{{From: c, Size: 7}}},
		{"a piece no larger than its patch", 5, 0, 5, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gh := newFakeHub(at)
			if tt.piece > 0 {
				gh.put(updates.PieceName(a), make([]byte, tt.piece), at)
			}
			if tt.patch > 0 {
				gh.put(updates.PatchName(c, a), make([]byte, tt.patch), at)
			}
			if err := publish(gh, filepath.Join(dir, "app.zip"), "app-main-1.zip", dir, filepath.Join(dir, "entry.json"), "main", oldSHA, io.Discard); err != nil {
				t.Fatal(err)
			}
			var up updates.Parts
			if err := json.Unmarshal(gh.files[updates.PartsName("app-main-1.zip")], &up); err != nil {
				t.Fatal(err)
			}
			if got := up.Parts[0]; got.Packed != tt.packed || !slices.Equal(got.Patches, tt.patches) {
				t.Errorf("the parts say %d bytes and the patches %v, want %d and %v", got.Packed, got.Patches, tt.packed, tt.patches)
			}
			if up.Parts[1].Packed != 20 || up.Parts[1].SHA256 != b {
				t.Errorf("the piece that went up is said to be %+v", up.Parts[1])
			}
			if _, up := gh.files[updates.PatchName(c, a)]; up != (tt.patches != nil) {
				t.Errorf("the patch is on the release %v, want %v", up, tt.patches != nil)
			}
		})
	}
}

// GitHub keeps the name of an upload it answered with 502, with nothing
// behind it. Every later publish took it for the piece, so the app never
// got it. It is replaced.
func TestAPieceThatNeverCameUpWholeIsUploadedAgain(t *testing.T) {
	t.Parallel()
	dir, _ := packedBuild(t)
	gh := newFakeHub(at)
	piece := updates.PieceName(strings.Repeat("a", 64))
	gh.put(piece, nil, at)
	if err := publish(gh, filepath.Join(dir, "app.zip"), "app-main-1.zip", dir, filepath.Join(dir, "entry.json"), "main", oldSHA, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := len(gh.files[piece]); got != 20 {
		t.Errorf("the piece on the release is %d bytes, want 20", got)
	}
}

// An entry that does not come up leaves the one there where it is, or an
// app of the channel finds no build at all until the next publish.
func TestAnEntryThatDoesNotComeUpLeavesTheOneThere(t *testing.T) {
	t.Parallel()
	const name = "channel-pr-58.json"
	for how, broken := range map[string]func(*fakeHub){
		"GitHub refuses it":                  func(gh *fakeHub) { gh.refuse[nextPrefix+name] = true },
		"GitHub keeps a name and no content": func(gh *fakeHub) { gh.empty[nextPrefix+name] = true },
	} {
		gh := newFakeHub(at)
		gh.put(name, []byte("the one before"), at)
		broken(gh)
		if err := replace(gh, name, []byte("the new one"), io.Discard); err == nil {
			t.Errorf("%s: nothing was said", how)
		}
		if got := string(gh.files[name]); got != "the one before" {
			t.Errorf("%s: the release holds %q", how, got)
		}
	}
	// A rename that fails, once the old one is gone, puts it up in place.
	gh := newFakeHub(at)
	gh.put(name, []byte("the one before"), at)
	gh.noRename = true
	if err := replace(gh, name, []byte("the new one"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := string(gh.files[name]); got != "the new one" || len(gh.files) != 1 {
		t.Errorf("after a failed rename the release holds %q among %d files", got, len(gh.files))
	}
}

// A build that was refused says the first thing the refusal names on its
// commit, and is refused for good. One a step failed for no fault of its
// own says error, which is tried again, until the third.
func TestABuildNotPublishedSaysWhyOnItsCommit(t *testing.T) {
	t.Parallel()
	gh := newFakeHub(at)
	refusal := []byte("speakertrail-release: the build is refused:\n  Contents/MacOS/extra is a program it may not hold\n  and more\n")
	if err := notPublished(gh, nil, "pr-58", oldSHA, refusal, "https://example.com/run/1"); err != nil {
		t.Fatal(err)
	}
	for range publishTries {
		if err := notPublished(gh, nil, "pr-58", headSHA, nil, "https://example.com/run/1"); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"ready " + oldSHA + " failure Not signed: Contents/MacOS/extra is a program it may not hold",
		"ready " + headSHA + " error Not published: a step failed, it is tried again by itself",
		"ready " + headSHA + " error Not published: a step failed, it is tried again by itself",
		"ready " + headSHA + " error Not published: a step failed 3 times, see the run",
	}
	if got := gh.doneWith("ready"); !slices.Equal(got, want) {
		t.Errorf("marked\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A build whose entry is up is on Updates, whatever failed after: the
// mark GitHub answered 502 to, or a job cancelled while the patches went
// up. The commit said it was not published for good, since no run looks
// at a build that is up.
//
// On the real disk: the entry is signed as a file, see signed.
func TestABuildThatIsUpIsNeverSaidNotToBe(t *testing.T) {
	key := release(t)
	gh := newFakeHub(at)
	gh.put("channel-pr-58.json", entryUp(t, key, "pr-58", at), at)
	for _, commit := range []string{upSHA, headSHA} {
		if err := notPublished(gh, key.Public().(ed25519.PublicKey), "pr-58", commit, nil, "https://example.com/run/1"); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"ready " + upSHA + " success On the Updates page as pr-58",
		"ready " + headSHA + " error Not published: a step failed, it is tried again by itself",
	}
	if got := gh.doneWith("ready"); !slices.Equal(got, want) {
		t.Errorf("marked\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Whether a build is up is read before the commit says it is not. When
// GitHub does not answer that either, nothing is said: a wrong word would
// stand, and the next run looks at every channel again.
func TestNothingIsSaidWhileTheReleaseCannotBeRead(t *testing.T) {
	t.Parallel()
	gh := newFakeHub(at)
	gh.noAssets = true
	if err := notPublished(gh, nil, "pr-58", headSHA, nil, "https://example.com/run/1"); err == nil {
		t.Error("a release that cannot be read is no error")
	}
	if got := gh.doneWith("ready"); len(got) != 0 {
		t.Errorf("marked %q", got)
	}
}

// A command that refuses a build keeps why with -refusal, and
// not-published says the first thing it names on the commit. One that
// does not refuse keeps nothing. It was a shell wrapper round each step
// of publish.yml, #57. Not parallel: harden takes the Developer ID out of
// the environment of the whole test program.
func TestARefusalIsKeptForNotPublished(t *testing.T) {
	dir := t.TempDir()
	team := filepath.Join(dir, "team-id.txt")
	if err := os.WriteFile(team, []byte("not a team\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.zip")
	for name, run := range map[string]func(file string) error{
		"check": func(file string) error { return check([]string{"-zip", missing, "-refusal", file}) },
		"harden": func(file string) error {
			return harden([]string{"-zip", missing, "-team-file", team, "-refusal", file})
		},
		"pack": func(file string) error {
			return packCommand([]string{"-zip", missing, "-out", filepath.Join(dir, "packed"), "-refusal", file})
		},
		"sign": func(file string) error {
			return sign([]string{"-zip", missing, "-channel", "main", "-out", filepath.Join(dir, "entry.json"), "-refusal", file})
		},
	} {
		file := filepath.Join(dir, name+".txt")
		err := run(file)
		if err == nil {
			t.Fatalf("%s took a zip that is not there", name)
		}
		kept, rerr := os.ReadFile(file)
		if rerr != nil || string(kept) != err.Error()+"\n" {
			t.Errorf("%s refused with %q and kept %q, %v", name, err, kept, rerr)
		}
	}

	file := filepath.Join(dir, "refused.txt")
	var log bytes.Buffer
	if err := refused(file, nil, &log); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a command that did not refuse kept a refusal: %v", err)
	}
	why := errors.New("the build is refused:\n  Contents/MacOS/extra is a program it may not hold\n  and more")
	if err := refused(file, why, &log); err != why {
		t.Errorf("refused gave back %v, want %v", err, why)
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	gh := newFakeHub(at)
	if err := notPublished(gh, nil, "pr-58", oldSHA, text, "https://example.com/run/1"); err != nil {
		t.Fatal(err)
	}
	if got, want := gh.doneWith("ready"), []string{"ready " + oldSHA + " failure Not signed: Contents/MacOS/extra is a program it may not hold"}; !slices.Equal(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
	if err := refused(filepath.Join(dir, "no", "such", "folder"), why, &log); err != why || !strings.Contains(log.String(), "could not be kept") {
		t.Errorf("a refusal that could not be kept gave %v and said %q", err, log.String())
	}
}
