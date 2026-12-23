package main

import (
	"bufio"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/timmrkz/speakertrail/internal/updates"
)

// What publish.yml asks of the tool besides check, harden, pack and sign,
// once next.go has said what to publish: the upload, and the mark on a
// commit that was not published. Shell in the workflow before, and
// FrameFairy's publish and notPublished here, #57.

// buildVersion is the version of a build of commit, updates.VersionOf,
// with the app's version at the commit. build-plan names a build by it
// and publish-next names it again, so what the app says it is and what
// the list says it is are one.
func buildVersion(gh releaseHub, channel, commit string) (string, error) {
	file, err := gh.fileAt(updates.VersionFile, commit)
	if err != nil {
		return "", fmt.Errorf("the app's version at %s cannot be read: %w", commit, err)
	}
	app, err := updates.AppVersion(file)
	if err != nil {
		return "", fmt.Errorf("the app's version at %s is not a version: %w", commit, err)
	}
	return updates.VersionOf(app, channel, commit), nil
}

// publish uploads a signed build and its entry to the release dev, marks
// a pull request's commit ready to update to, and then uploads the
// patches.
//
// First every piece the release does not hold yet, then the zip, the
// stored zip packed with zstd and the parts, and the entry only once
// they are there, because the app reads the entry of the channel it
// follows and would be offered a build it cannot download yet. The stored
// zip itself is never uploaded: the app puts it together or unpacks it.
// A piece or a patch is named by the SHA-256 of what it makes, so one
// that is there already is the same and stays, and the parts say what it
// weighs there, see sizedAs.
//
// The commit is marked the moment the entry is up: this workflow runs
// from main, so its checks show on main's commit and not on the pull
// request, which learns its build is ready from a status on the commit
// that was built.
//
// The patches go up last, after the entry and the status, so a build is
// on Updates without waiting for them, about a minute and a half on 27
// November 2026. Its parts name them already, and an app that finds one
// missing takes that file's piece instead. A patch that cannot go up, on
// a release that is full, costs the same piece, never the build its
// place on Updates, so it is a warning and no failure.
func publish(gh releaseHub, zipPath, zipName, packed, entryPath, channel, commit string, log io.Writer) error {
	zip, err := os.ReadFile(zipPath)
	if err != nil {
		return err
	}
	entry, err := os.ReadFile(entryPath)
	if err != nil {
		return err
	}
	parts, err := os.ReadFile(filepath.Join(packed, partsFile))
	if err != nil {
		return err
	}
	var p updates.Parts
	if err := json.Unmarshal(parts, &p); err != nil {
		return err
	}
	whole, err := os.ReadFile(filepath.Join(packed, packedWhole))
	if err != nil {
		return err
	}
	there, err := assetSizes(gh)
	if err != nil {
		return err
	}
	for _, part := range p.Parts {
		if part.Bytes != nil {
			continue
		}
		if err := uploadOnce(gh, packed, updates.PieceName(part.SHA256), there); err != nil {
			return err
		}
	}
	if sizedAs(&p, there) {
		if parts, err = json.Marshal(p); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		name string
		data []byte
	}{
		{zipName, zip},
		{updates.PackedName(zipName), whole},
		{updates.PartsName(zipName), parts},
	} {
		if err := gh.upload(f.name, f.data); err != nil {
			return err
		}
	}
	if err := replace(gh, "channel-"+channel+".json", entry, log); err != nil {
		return err
	}
	// main's commits carry no mark, but for one whose publish failed and
	// was tried again: it says it is up.
	marks, _ := gh.marks(commit)
	if channel != "main" || len(marks) > 0 {
		if err := gh.setReady(commit, "success", onThePage(channel), ""); err != nil {
			return err
		}
	}
	for _, part := range p.Parts {
		for _, pt := range part.Patches {
			name := updates.PatchName(pt.From, part.SHA256)
			if err := uploadOnce(gh, packed, name, there); err != nil {
				fmt.Fprintf(log, "::warning::%s did not go up, so an app takes the piece of that file instead: %v\n", name, err)
			}
		}
	}
	return nil
}

// onThePage is what a commit says once its build is up.
func onThePage(channel string) string { return "On the Updates page as " + channel }

// nextPrefix is what a file that replace puts up is called until it
// stands in the old one's place. Not a name anything else reads.
const nextPrefix = "next-"

// replace puts a file into the release in place of the one of its name,
// which stays until the new one is up whole. upload takes the old one
// away first, and GitHub answering 502 to the new one then left a channel
// with no entry, so the app found no build of it until the next publish.
// Here the new one goes up under a name of its own, and the old one is
// missing only between the delete and the rename.
func replace(gh releaseHub, name string, data []byte, log io.Writer) error {
	if err := gh.upload(nextPrefix+name, data); err != nil {
		return err
	}
	all, err := gh.assets()
	if err != nil {
		return err
	}
	var next hubAsset
	for _, a := range all {
		if a.name == nextPrefix+name {
			next = a
		}
	}
	if next.size == 0 {
		return fmt.Errorf("%s did not come up whole, so the one there stays", name)
	}
	for _, a := range all {
		if a.name == name {
			if err := gh.remove(a); err != nil {
				return err
			}
		}
	}
	if err := gh.rename(next, name); err != nil {
		fmt.Fprintf(log, "renaming %s into place failed, uploading it in place instead: %v\n", name, err)
		if err := gh.upload(name, data); err != nil {
			return err
		}
		_ = gh.remove(next)
	}
	return nil
}

// assetSizes are the release's files that are there whole, and what each
// weighs.
func assetSizes(gh releaseHub) (map[string]int64, error) {
	all, err := gh.assets()
	if err != nil {
		return nil, err
	}
	there := map[string]int64{}
	for _, a := range all {
		if a.size > 0 {
			there[a.name] = a.size
		}
	}
	return there, nil
}

// sizedAs gives every piece and patch the release holds already the size
// it has there, and says whether one had another. The same file is not
// always the same size packed: a newer zstd package packs it into other
// bytes, and the app refuses a piece of another size than the parts say.
// A patch that then weighs no less than its piece goes, since the app
// takes no parts with one.
func sizedAs(p *updates.Parts, there map[string]int64) bool {
	changed := false
	sized := func(size *int64, name string) {
		if n := there[name]; n > 0 && n != *size {
			*size, changed = n, true
		}
	}
	for i := range p.Parts {
		part := &p.Parts[i]
		if part.Bytes != nil {
			continue
		}
		sized(&part.Packed, updates.PieceName(part.SHA256))
		for j := range part.Patches {
			sized(&part.Patches[j].Size, updates.PatchName(part.Patches[j].From, part.SHA256))
		}
		part.Patches = slices.DeleteFunc(part.Patches, func(pt updates.Patch) bool { return pt.Size >= part.Packed })
	}
	return changed
}

// uploadOnce uploads a piece or a patch the release does not hold yet.
// Another channel's publish may upload the same file at the same moment.
// It makes the same file, so one that is there once the upload failed
// is uploaded. A name with nothing behind it, left by an upload GitHub
// failed, is replaced.
func uploadOnce(gh releaseHub, packed, name string, there map[string]int64) error {
	if there[name] > 0 {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(packed, name))
	if err != nil {
		return err
	}
	if err := gh.add(name, data); err != nil {
		all, aerr := gh.assets()
		i := slices.IndexFunc(all, func(a hubAsset) bool { return a.name == name })
		if aerr != nil || i < 0 {
			return err
		}
		if all[i].size > 0 {
			there[name] = all[i].size
			return nil
		}
		if err := gh.upload(name, data); err != nil {
			return err
		}
	}
	there[name] = int64(len(data))
	return nil
}

// notPublished marks a commit whose build was not published, whatever
// failed. The pull request shows why on the commit, and the channel list
// reads the mark. refusal is what a command wrote when it refused the
// build, and it is refused for good. With none, a step on the way failed,
// GitHub's or Apple's most likely, and the build is published again by a
// run of publish.yml that comes after, publishTries times in all, see
// verdict. One that is up all the same says so: what failed came after its
// entry, the mark itself or a patch, and no later run looks at a build
// that is up, so the commit would say for good that it is not.
func notPublished(gh releaseHub, public ed25519.PublicKey, channel, commit string, refusal []byte, run string) error {
	if text := strings.TrimSpace(string(refusal)); text != "" {
		why := "Not signed: " + firstFinding(text)
		return gh.setReady(commit, "failure", why[:min(len(why), 140)], run)
	}
	all, err := gh.assets()
	if err != nil {
		return fmt.Errorf("whether the build is up cannot be read, so nothing is said, and the next run looks again: %w", err)
	}
	up, err := entryOf(gh, public, all, channel)
	if err != nil {
		return fmt.Errorf("whether the build is up cannot be read, so nothing is said, and the next run looks again: %w", err)
	}
	if up.Commit != "" && strings.HasPrefix(commit, up.Commit) {
		return gh.setReady(commit, "success", onThePage(channel), "")
	}
	why := "Not published: a step failed, it is tried again by itself"
	if marks, err := gh.marks(commit); err == nil {
		if b, err := gh.buildRun(commit); err == nil && verdictOf(marks, b.started).failed+1 >= publishTries {
			why = fmt.Sprintf("Not published: a step failed %d times, see the run", publishTries)
		}
	}
	return gh.setReady(commit, "error", why, run)
}

// firstFinding is the first thing a refusal names, the first indented
// line of the list check gives, or its first line.
func firstFinding(text string) string {
	s := bufio.NewScanner(strings.NewReader(text))
	first := ""
	for s.Scan() {
		line := s.Text()
		if first == "" {
			first = line
		}
		if strings.HasPrefix(line, "  ") {
			return strings.TrimSpace(line)
		}
	}
	return strings.TrimPrefix(first, "speakertrail-release: ")
}

// refused keeps why a command refused a build in file, for
// not-published, and gives err back. Nothing is kept when err is nil or
// file is empty. It was a shell wrapper round each step of publish.yml,
// and is FrameFairy's refused, #57.
func refused(file string, err error, w io.Writer) error {
	if err == nil || file == "" {
		return err
	}
	if werr := os.WriteFile(file, []byte(fmt.Sprintf("%v\n", err)), 0o644); werr != nil {
		fmt.Fprintf(w, "the refusal could not be kept in %s: %v\n", file, werr)
	}
	return err
}

func publishCommand(args []string) error {
	fs := flag.NewFlagSet("publish", flag.ExitOnError)
	zipPath := fs.String("zip", "", "the signed zip")
	as := fs.String("as", "", "the name it is published under")
	entry := fs.String("entry", "", "its entry for the channel list")
	channel := fs.String("channel", "", "main, or pr- and the pull request's number")
	commit := fs.String("commit", "", "the whole commit it was built from")
	packed := fs.String("packed", "", "the folder pack wrote, whose parts, pieces and patches go up too")
	_ = fs.Parse(args)
	if *zipPath == "" || *as == "" || *entry == "" || *packed == "" || !updates.ValidChannel(*channel) || *commit == "" {
		return errors.New("publish needs -zip, -as, -entry, -packed, -channel and -commit")
	}
	gh := gitHubFromEnv()
	defer gh.sayAsked(os.Stdout)
	return publish(gh, *zipPath, *as, *packed, *entry, *channel, *commit, os.Stdout)
}

func notPublishedCommand(args []string) error {
	fs := flag.NewFlagSet("not-published", flag.ExitOnError)
	channel := fs.String("channel", "", "main, or pr- and the pull request's number")
	commit := fs.String("commit", "", "the whole commit that was built")
	run := fs.String("run", "", "the address of the run, which the mark links to")
	refusal := fs.String("refusal", "", "where a command kept why it refused, if it did")
	_ = fs.Parse(args)
	if *commit == "" || !updates.ValidChannel(*channel) {
		return errors.New("not-published needs -channel and -commit")
	}
	public, err := publicKey()
	if err != nil {
		return err
	}
	text, _ := os.ReadFile(*refusal)
	return notPublished(gitHubFromEnv(), public, *channel, *commit, text, *run)
}
