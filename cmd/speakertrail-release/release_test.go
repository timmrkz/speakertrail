package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// now is when the tests below run the clean-up.
var now = time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)

// sha is a SHA-256 made of one letter.
func sha(c string) string { return strings.Repeat(c, 64) }

// onDev writes the channel list and the release's files as the workflow
// has gh write them, and reads them back as the release tool does. The
// list points at the zip of each channel named.
//
// On the real disk: gh writes both, and the release tool reads them as files.
func onDev(t *testing.T, channels []string, assets []asset) dev {
	t.Helper()
	var list strings.Builder
	list.WriteString(`{"channels":[`)
	for i, c := range channels {
		if i > 0 {
			list.WriteString(",")
		}
		fmt.Fprintf(&list, `{"channel":%q,"url":"https://github.com/timmrkz/speakertrail/releases/download/dev/app-%s.zip"}`, c, c)
	}
	list.WriteString(`]}`)
	var files strings.Builder
	files.WriteString(`{"assets":[`)
	for i, a := range assets {
		if i > 0 {
			files.WriteString(",")
		}
		fmt.Fprintf(&files, `{"apiUrl":"https://api.github.com/x","contentType":"application/octet-stream","createdAt":%q,"name":%q,"size":1}`,
			a.CreatedAt.Format(time.RFC3339), a.Name)
	}
	files.WriteString(`]}`)
	dir := t.TempDir()
	listPath, assetsPath := filepath.Join(dir, "channels.json"), filepath.Join(dir, "assets.json")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(assetsPath, []byte(files.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := readRelease(listPath, assetsPath)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A new build is patched against every build the channel list names and
// the newest that left it, each once, and only those the release holds
// the parts of, the newest first.
func TestTheBuildsPatchedAgainstAreTheListedAndTheNewestThatLeft(t *testing.T) {
	assets := []asset{
		{"app-main.zip", now.Add(-time.Hour)},
		{"app-main.parts.json", now.Add(-time.Hour)},
		{"app-pr-5.parts.json", now.Add(-48 * time.Hour)},
		{"channels.json", now},
	}
	var left []string
	for i := range leftBases + 3 {
		name := fmt.Sprintf("app-pr-%d.parts.json", 100+i)
		assets = append(assets, asset{name, now.Add(-time.Duration(i+2) * time.Hour)})
		left = append(left, name)
	}
	// pr-6 is listed and its parts are not there: a build from before parts.
	r := onDev(t, []string{"main", "pr-5", "pr-6"}, assets)

	got := r.bases()
	want := append(append([]string{"app-main.parts.json"}, left[:leftBases]...), "app-pr-5.parts.json")
	if !slices.Equal(got, want) {
		t.Errorf("the builds patched against are\n%v\nwant\n%v", got, want)
	}
}

// What no build an app may run reaches goes once it is keptFor old: the
// zips the list no longer points at, the parts of the builds no longer
// patched against, and the pieces and patches no remaining parts name.
// The rest of the release stays.
func TestWhatNoBuildReachesGoesAfterAWhile(t *testing.T) {
	old := now.Add(-2 * time.Hour)
	assets := []asset{
		{"channels.json", old},
		{"channel-main.json", old},
		{"app-main.zip", old},
		{"app-main.zip.zst", old},
		{"app-main.parts.json", old},
		{"piece-" + sha("a") + ".zst", old},
		{"patch-" + sha("b") + "-" + sha("a") + ".bsdiff", old},
		// The build of a pull request just merged, which left the list.
		{"app-pr-7.zip", old},
		{"app-pr-7.zip.zst", old},
		{"app-pr-7.parts.json", now.Add(-90 * time.Minute)},
		{"piece-" + sha("b") + ".zst", old},
		// Named by nothing.
		{"piece-" + sha("c") + ".zst", old},
		{"patch-" + sha("c") + "-" + sha("a") + ".bsdiff", old},
		// Named by nothing, and only just uploaded by a publish beside this,
		// or exactly keptFor ago.
		{"piece-" + sha("d") + ".zst", now.Add(-time.Minute)},
		{"app-pr-9.zip", now.Add(-time.Minute)},
		{"piece-" + sha("e") + ".zst", now.Add(-keptFor)},
		// Not the app's at all.
		{"pictures.zip", old},
		{"pr-notes.txt", old},
	}
	// Builds that left the list later than pr-7, all but one of the
	// newest, so the oldest of them is no longer patched against.
	for i := range leftBases {
		assets = append(assets, asset{fmt.Sprintf("app-pr-%d.parts.json", 20+i), now.Add(-time.Duration(80-i) * time.Minute)})
	}
	assets = append(assets, asset{"app-pr-1.parts.json", now.Add(-72 * time.Hour)})
	r := onDev(t, []string{"main"}, assets)
	parts := map[string]updates.Parts{
		"app-main.parts.json": {Parts: []updates.Part{
			{Bytes: []byte("PK")},
			{Name: "Speaker Trail.app/Contents/MacOS/speakertrail-app", SHA256: sha("a"), Patches: []updates.Patch{{From: sha("b")}}},
		}},
	}
	for i := range leftBases {
		parts[fmt.Sprintf("app-pr-%d.parts.json", 20+i)] = updates.Parts{}
	}
	if slices.Contains(r.bases(), "app-pr-7.parts.json") {
		t.Fatal("pr-7 is patched against, want it to have left the newest")
	}

	got := r.unreachable(parts, now)
	want := []string{
		"app-pr-1.parts.json",
		"app-pr-7.parts.json",
		"app-pr-7.zip",
		"app-pr-7.zip.zst",
		"patch-" + sha("c") + "-" + sha("a") + ".bsdiff",
		"piece-" + sha("b") + ".zst",
		"piece-" + sha("c") + ".zst",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("what goes is\n%v\nwant\n%v", got, want)
	}
}

// A build that left the list is patched from and never updated to, so
// its parts and pieces stay while it is one of the newest, and its own
// patches go. A listed build keeps its patches. Patches of every build
// that left the list filled the release on 27 November 2026.
func TestTheBuildsThatLeftTheListKeepTheirPiecesAndNotTheirPatches(t *testing.T) {
	old := now.Add(-2 * time.Hour)
	toMain := "patch-" + sha("b") + "-" + sha("a") + ".bsdiff"
	toLeft := "patch-" + sha("a") + "-" + sha("b") + ".bsdiff"
	r := onDev(t, []string{"main"}, []asset{
		{"app-main.zip", old},
		{"app-main.zip.zst", old},
		{"app-main.parts.json", old},
		{"app-pr-7.parts.json", old},
		{"piece-" + sha("a") + ".zst", old},
		{"piece-" + sha("b") + ".zst", old},
		{toMain, old},
		{toLeft, old},
	})
	program := "Speaker Trail.app/Contents/MacOS/speakertrail-app"
	parts := map[string]updates.Parts{
		"app-main.parts.json": {Parts: []updates.Part{
			{Name: program, SHA256: sha("a"), Patches: []updates.Patch{{From: sha("b")}}},
		}},
		"app-pr-7.parts.json": {Parts: []updates.Part{
			{Name: program, SHA256: sha("b"), Patches: []updates.Patch{{From: sha("a")}}},
		}},
	}
	if !slices.Contains(r.bases(), "app-pr-7.parts.json") {
		t.Fatal("pr-7 is not patched against, want it among the newest that left")
	}

	if got := r.unreachable(parts, now); !slices.Equal(got, []string{toLeft}) {
		t.Errorf("what goes is %v, want only the patch to the build that left, %v", got, toLeft)
	}
}

// A new build is patched first against the listed builds of the channels
// named, in that order, its own channel's and main's, and then against
// the rest, the newest first.
func TestTheChannelsBuildsArePatchedAgainstFirst(t *testing.T) {
	r := onDev(t, []string{"main", "pr-5", "pr-6"}, []asset{
		{"app-main.parts.json", now.Add(-5 * time.Hour)},
		{"app-pr-5.parts.json", now.Add(-9 * time.Hour)},
		{"app-pr-6.parts.json", now.Add(-time.Hour)},
		{"app-pr-7.parts.json", now.Add(-2 * time.Hour)},
	})
	for _, c := range []struct {
		first []string
		want  []string
	}{
		{nil, []string{"app-pr-6.parts.json", "app-pr-7.parts.json", "app-main.parts.json", "app-pr-5.parts.json"}},
		{[]string{"pr-5", "main"}, []string{"app-pr-5.parts.json", "app-main.parts.json", "app-pr-6.parts.json", "app-pr-7.parts.json"}},
		{[]string{"main", "main"}, []string{"app-main.parts.json", "app-pr-6.parts.json", "app-pr-7.parts.json", "app-pr-5.parts.json"}},
		{[]string{"pr-9", "main"}, []string{"app-main.parts.json", "app-pr-6.parts.json", "app-pr-7.parts.json", "app-pr-5.parts.json"}},
	} {
		if got := r.bases(c.first...); !slices.Equal(got, c.want) {
			t.Errorf("with %v first, the builds patched against are\n%v\nwant\n%v", c.first, got, c.want)
		}
	}
}

// A build has room for patchesPerBuild patches, and for fewer once the
// release comes close to the most files GitHub lets it hold, so a
// publish never fails for a full release.
func TestABuildHasFewerPatchesOnAFullRelease(t *testing.T) {
	for have, want := range map[int]int{
		0:                                      patchesPerBuild,
		maxAssets - keepFree - patchesPerBuild: patchesPerBuild,
		maxAssets - keepFree - 10:              10,
		maxAssets - keepFree:                   0,
		maxAssets + 5:                          0,
	} {
		r := dev{assets: make([]asset, have)}
		if got := r.patchRoom(); got != want {
			t.Errorf("with %d files on the release, a build has room for %d patches, want %d", have, got, want)
		}
	}
}

// When the parts of a build patched against cannot be read, nothing says
// which pieces and patches may go, so all of them stay. Zips nothing
// points at still go.
func TestPartsThatCannotBeReadKeepEveryPieceAndPatch(t *testing.T) {
	old := now.Add(-2 * time.Hour)
	r := onDev(t, []string{"main"}, []asset{
		{"app-main.zip", old},
		{"app-main.parts.json", old},
		{"app-pr-7.zip", old},
		{"piece-" + sha("c") + ".zst", old},
		{"patch-" + sha("c") + "-" + sha("a") + ".bsdiff", old},
	})

	got := r.unreachable(map[string]updates.Parts{}, now)
	if want := []string{"app-pr-7.zip"}; !slices.Equal(got, want) {
		t.Errorf("what goes is %v, want %v", got, want)
	}
}

// A list of the release's files that cannot be the whole of them, one
// without a zip the channel list points at or with a file of no time,
// names nothing, rather than files a build still needs.
func TestAListOfFilesThatCannotBeWholeRemovesNothing(t *testing.T) {
	old := now.Add(-2 * time.Hour)
	for name, assets := range map[string][]asset{
		"the listed zip missing": {{"app-pr-7.zip", old}},
		"a file of no time":      {{"app-main.zip", old}, {"app-pr-7.zip", old}, {"app-pr-8.zip", time.Time{}}},
	} {
		r := onDev(t, []string{"main"}, assets)
		r.assets = assets
		if got := r.unreachable(map[string]updates.Parts{}, now); got != nil {
			t.Errorf("with %s, %v goes, want nothing", name, got)
		}
	}
}

// A channel list or a list of files that cannot be read is an error, not
// a release with nothing on it, which would remove everything.
func TestAReleaseThatCannotBeReadIsAnError(t *testing.T) {
	dir := t.TempDir()
	notJSON := filepath.Join(dir, "not.json")
	if err := os.WriteFile(notJSON, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	fine := filepath.Join(dir, "fine.json")
	if err := os.WriteFile(fine, []byte(`{"channels":[],"assets":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{
		{filepath.Join(dir, "missing.json"), fine},
		{notJSON, fine},
		{fine, filepath.Join(dir, "missing.json")},
		{fine, notJSON},
	} {
		if _, err := readRelease(c[0], c[1]); err == nil {
			t.Errorf("readRelease(%s, %s) read a release", filepath.Base(c[0]), filepath.Base(c[1]))
		}
	}
}

// release-now writes what the release holds for the steps after it: its
// files, the channel list and the channel's entry, which readRelease and
// sign read. One the release lacks is left out and is no error, since a
// publish goes on without it. It was gh in publish.yml, #57.
func TestReleaseNowWritesWhatTheReleaseHolds(t *testing.T) {
	t.Parallel()
	gh := newFakeHub(at)
	made := at.Add(-time.Hour)
	gh.put("channels-a.json", []byte(`{"channels":[{"channel":"main","url":"https://example.com/app-main-1.zip"}]}`), made)
	gh.put("channels-b.json", []byte(`{"channels":[{"channel":"main","url":"https://example.com/app-main-0.zip"}]}`), made.Add(-time.Minute))
	gh.put("channel-pr-93.json", []byte(`{"channel":"pr-93"}`), made)
	gh.put("channel-main.json", []byte(`{"channel":"main"}`), made)
	gh.put("app-main-1.zip", []byte("zip"), made)
	out := filepath.Join(t.TempDir(), "release")
	var log bytes.Buffer
	if err := releaseNow(gh, "pr-93", out, &log); err != nil {
		t.Fatal(err)
	}
	r, err := readRelease(filepath.Join(out, "channels.json"), filepath.Join(out, "assets.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := r.zips(); !slices.Equal(got, []string{"app-main-1.zip"}) {
		t.Errorf("the list points at %v", got)
	}
	if len(r.assets) != 5 || !r.created("app-main-1.zip").Equal(made) {
		t.Errorf("the release's files are %v", r.assets)
	}
	if entry, err := os.ReadFile(filepath.Join(out, "channel-pr-93.json")); err != nil || string(entry) != `{"channel":"pr-93"}` {
		t.Errorf("the channel's entry is %q, %v", entry, err)
	}
	if _, err := os.Stat(filepath.Join(out, "channel-main.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("another channel's entry was written: %v", err)
	}

	// A channel with no entry yet, on a release with no list.
	empty := newFakeHub(at)
	out = filepath.Join(t.TempDir(), "release")
	if err := releaseNow(empty, "pr-94", out, &log); err != nil {
		t.Fatal(err)
	}
	names, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0].Name() != "assets.json" {
		t.Errorf("for an empty release it wrote %v", names)
	}
}
