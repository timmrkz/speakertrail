package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// Which files of the release dev the builds an app may run still reach.
// pack patches against those builds, and unreachable names everything
// else, so the publish workflow can remove it. The workflow hands the
// tool the channel list and the release's files, as gh writes them, and
// gh does the uploading and removing. See .github/workflows/publish.yml
// and docs/UPDATES.md.

// leftBases is how many builds that left the channel list a new build is
// patched against. A build leaves the list when its pull request is
// merged or a newer commit replaces it, and the app that runs it is then
// the one most likely to update next, to main after a merge above all.
// Each costs the publish a download and a bsdiff of a few seconds for
// each file that changed. Tim runs one app, which runs one build, so the
// last few merges cover it. Eight cost a third of every publish's
// patches on 27 November 2026, see
// docs/decisions/2026-11-27-updates-reach-the-app-sooner-and-safer.md.
const leftBases = 3

// keptFor is how long a file no build reaches stays on the release: a
// publish that runs beside the clean-up may have uploaded files whose
// entry the list has not seen yet. A publish ends within its
// timeout-minutes, 20, so half an hour is enough. An hour was, on 27
// November 2026, the part of the release a burst of pushes filled up.
const keptFor = 30 * time.Minute

// maxAssets is how many files GitHub lets one release hold. An upload
// past it is refused. On 27 November 2026 every publish failed from 16:12
// to 16:55 UTC, and three pull requests waited for their builds.
const maxAssets = 1000

// keepFree is how many files of the release a build's patches leave
// free: for its own pieces, zips and parts, and for the publishes of
// other channels that run beside it and counted the same files.
const keepFree = 200

// patchesPerBuild is how many patches one build has at most. Every
// build an app may run gets patches to every listed build, so without a
// bound the patches grow with the square of the open pull requests, and
// eight of them were more than the release can hold. Sixty is the
// changed files of a usual build against its newest few bases.
const patchesPerBuild = 60

// asset is a file of the dev, as release-now writes it, the way
// `gh release view dev --json assets` did.
type asset struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// dev is what the release dev holds: the channel list and its files.
type dev struct {
	list   updates.List
	assets []asset
}

// readRelease reads the channel list and the release's files from the
// files release-now wrote.
//
// On the real disk: release-now writes both, see releaseNow.
func readRelease(listPath, assetsPath string) (dev, error) {
	var r dev
	data, err := os.ReadFile(listPath)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r.list); err != nil {
		return r, fmt.Errorf("the channel list is not JSON: %w", err)
	}
	data, err = os.ReadFile(assetsPath)
	if err != nil {
		return r, err
	}
	var files struct {
		Assets []asset `json:"assets"`
	}
	if err := json.Unmarshal(data, &files); err != nil {
		return r, fmt.Errorf("the release's files are not JSON: %w", err)
	}
	r.assets = files.Assets
	return r, nil
}

// zips are the names of the zips the channel list points at.
func (r dev) zips() []string {
	var out []string
	for _, b := range r.list.Channels {
		u, err := url.Parse(b.URL)
		if err != nil {
			continue
		}
		if name := path.Base(u.Path); strings.HasPrefix(name, "app-") && strings.HasSuffix(name, ".zip") {
			out = append(out, name)
		}
	}
	return out
}

func (r dev) holds(name string) bool {
	return slices.ContainsFunc(r.assets, func(a asset) bool { return a.Name == name })
}

// bases names the parts files of the builds a new build is patched
// against: every build the channel list names, and the newest leftBases
// that left it. Only what the release holds, each once. The listed builds
// of the channels first come first, in that order, and the rest the
// newest first. A new build has patches from the first ones when it may
// not have all: an app that runs the channel's build before is the one
// most likely to update, then one that runs main, then one that runs a
// build made lately.
func (r dev) bases(first ...string) []string {
	var out []string
	add := func(name string) {
		if r.holds(name) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, zip := range r.zips() {
		add(updates.PartsName(zip))
	}
	listed := len(out)
	newest := slices.SortedFunc(slices.Values(r.assets), func(a, b asset) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	for _, a := range newest {
		if len(out)-listed == leftBases {
			break
		}
		if strings.HasPrefix(a.Name, "app-") && strings.HasSuffix(a.Name, ".parts.json") {
			add(a.Name)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int {
		return r.created(b).Compare(r.created(a))
	})
	var front []string
	for _, channel := range first {
		for _, b := range r.list.Channels {
			u, err := url.Parse(b.URL)
			if b.Channel != channel || err != nil {
				continue
			}
			if name := updates.PartsName(path.Base(u.Path)); slices.Contains(out, name) && !slices.Contains(front, name) {
				front = append(front, name)
			}
		}
	}
	return append(front, slices.DeleteFunc(out, func(name string) bool { return slices.Contains(front, name) })...)
}

// created is when the release's file of this name was uploaded.
func (r dev) created(name string) time.Time {
	for _, a := range r.assets {
		if a.Name == name {
			return a.CreatedAt
		}
	}
	return time.Time{}
}

// patchRoom is how many patches a new build may have: patchesPerBuild,
// fewer once the release holds more than maxAssets less keepFree less
// patchesPerBuild files, 740, and none from maxAssets less keepFree, 800.
func (r dev) patchRoom() int {
	return max(0, min(patchesPerBuild, maxAssets-keepFree-len(r.assets)))
}

// unreachable names the files of the release that no build an app may
// run reaches, older than keptFor at now: a build's zip and its packed
// zip when the list does not point at it, the parts of every build that
// is not one of bases, every piece that no parts in parts name, and
// every patch that no parts of a listed build name. A build that left the
// list is only patched from, never updated to, so its pieces stay for
// pack and its patches go. parts holds the parts of bases that could be
// read. When one could not, every piece and patch stays, since nothing
// then says which may go.
// When the release's files cannot be the whole of them, because a zip the
// list points at is not among them or a file has no time, nothing goes.
func (r dev) unreachable(parts map[string]updates.Parts, now time.Time) []string {
	for _, zip := range r.zips() {
		if !r.holds(zip) {
			return nil
		}
	}
	for _, a := range r.assets {
		if a.CreatedAt.IsZero() {
			return nil
		}
	}
	kept := map[string]bool{}
	listed := map[string]bool{}
	for _, zip := range r.zips() {
		kept[zip], kept[updates.PackedName(zip)] = true, true
		listed[updates.PartsName(zip)] = true
	}
	known := true
	for _, name := range r.bases() {
		kept[name] = true
		p, ok := parts[name]
		if !ok {
			known = false
			continue
		}
		for _, part := range p.Parts {
			if part.Bytes != nil {
				continue
			}
			kept[updates.PieceName(part.SHA256)] = true
			if !listed[name] {
				continue
			}
			for _, pt := range part.Patches {
				kept[updates.PatchName(pt.From, part.SHA256)] = true
			}
		}
	}
	var out []string
	for _, a := range r.assets {
		if kept[a.Name] || now.Sub(a.CreatedAt) <= keptFor {
			continue
		}
		switch {
		case strings.HasPrefix(a.Name, "app-") && (strings.HasSuffix(a.Name, ".zip") ||
			strings.HasSuffix(a.Name, ".zip.zst") || strings.HasSuffix(a.Name, ".parts.json")):
		// A file that never got into its place, see replace.
		case strings.HasPrefix(a.Name, nextPrefix):
		case known && (strings.HasPrefix(a.Name, "piece-") || strings.HasPrefix(a.Name, "patch-")):
		default:
			continue
		}
		out = append(out, a.Name)
	}
	slices.SortFunc(out, cmp.Compare)
	return out
}

// readParts reads the parts files named from the dev, by the app's
// own rules, against the size and checksum they say they are of, since
// nothing else here says it. One that cannot be read is left out and
// said, as a warning on the workflow's run.
func (b bases) readParts(names []string, log io.Writer) map[string]updates.Parts {
	out := map[string]updates.Parts{}
	for _, name := range names {
		data, err := b.get(name, updates.MaxList)
		var p updates.Parts
		if err == nil {
			err = json.Unmarshal(data, &p)
		}
		if err == nil {
			p, err = updates.ParseParts(data, p.Size, p.SHA256)
		}
		if err != nil {
			fmt.Fprintf(log, "::warning::%s could not be read: %v\n", name, err)
			continue
		}
		out[name] = p
	}
	return out
}

// The files release-now writes, which signed-before, pack and sign read.
// The list is the newer of its two copies in the release.
const (
	assetsNow   = "assets.json"
	channelsNow = "channels.json"
)

// releaseNow writes what the release dev holds now into out, for the
// steps of publish.yml after it: its files, as assetsNow, the newer copy
// of the channel list, as channelsNow, and the channel's entry, under its
// own name.
// What cannot be had is a warning and left out, never an error, since it
// costs only the copies kept, the patches and the order of entries, and
// the steps that read it say so. It was gh in two steps of publish.yml,
// each run with || true, #57. FrameFairy has no such command: there
// signed-before and pack read the release themselves, from its public
// addresses. Here they read the files this writes, as they read gh's
// before, so they stay as they were and every step sees one release. A publish runs one at a time for a
// channel, so the channel's entry read here is still the one there when
// sign reads it.
func releaseNow(gh releaseHub, channel, out string, log io.Writer) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	all, err := gh.assets()
	if err != nil {
		fmt.Fprintf(log, "::warning::The release's files could not be read: %v\n", err)
		return nil
	}
	var files struct {
		Assets []asset `json:"assets"`
	}
	files.Assets = []asset{}
	for _, a := range all {
		files.Assets = append(files.Assets, asset{Name: a.name, CreatedAt: a.created})
	}
	if err := writeJSON(filepath.Join(out, assetsNow), files); err != nil {
		return err
	}
	newer, _ := listCopies(all)
	entry := "channel-" + channel + ".json"
	for name, as := range map[string]string{newer: channelsNow, entry: entry} {
		i := slices.IndexFunc(all, func(a hubAsset) bool { return a.name == name })
		if i < 0 {
			fmt.Fprintf(log, "The release holds no %s.\n", name)
			continue
		}
		data, err := gh.download(all[i])
		if err != nil {
			fmt.Fprintf(log, "::warning::%s could not be downloaded: %v\n", name, err)
			continue
		}
		if err := os.WriteFile(filepath.Join(out, as), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func releaseNowCommand(args []string) error {
	fs := flag.NewFlagSet("release-now", flag.ExitOnError)
	channel := fs.String("channel", "", "the channel the build is of, whose entry is read too")
	out := fs.String("out", "", "the folder the files go in")
	_ = fs.Parse(args)
	if *out == "" || !updates.ValidChannel(*channel) {
		return errors.New("release-now needs -channel and -out")
	}
	return releaseNow(gitHubFromEnv(), *channel, *out, os.Stdout)
}
