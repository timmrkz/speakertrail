package main

import (
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
)

// fakeRegistry stands in for the registry and the attestations: the
// digests under each tag, the digests main attested, and what was built.
type fakeRegistry struct {
	mu       sync.Mutex
	tags     map[string]string
	attested map[string]bool
	broken   error
	built    []string
}

func (f *fakeRegistry) digest(tag string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken != nil {
		return "", f.broken
	}
	return f.tags[tag], nil
}

func (f *fakeRegistry) verify(_, digest string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.attested[digest] {
		return errors.New("no attestation")
	}
	return nil
}

func (f *fakeRegistry) build(target, tag string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.built = append(f.built, target)
	d := "sha256:" + strings.Repeat(map[string]string{"checkers": "c", "walks": "a"}[target], 64)
	f.tags[tag] = d
	return d, nil
}

const (
	refSum      = "ghcr.io/owner/app-ci:0123456789abcdef"
	mainImage   = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	branchImage = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

// A branch can push an image under main's tag. Main takes only an image
// main attested, builds the rest again, and hands each on by its
// digest, never by the tag a branch could move after the check.
func TestMainTakesOnlyAnImageMainAttested(t *testing.T) {
	t.Parallel()
	r := &fakeRegistry{
		tags:     map[string]string{refSum + "-checkers": mainImage, refSum + "-walks": branchImage},
		attested: map[string]bool{mainImage: true},
	}
	var log strings.Builder
	got, err := ciImages(r, refSum, true, &log)
	if err != nil {
		t.Fatal(err)
	}
	walks := "sha256:" + strings.Repeat("a", 64)
	want := []string{
		"checkers=" + refSum + "-checkers@" + mainImage,
		"walks-built=" + walks,
		"walks=" + refSum + "-walks@" + walks,
	}
	if !slices.Equal(got, want) {
		t.Errorf("main hands on\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Equal(r.built, []string{"walks"}) {
		t.Errorf("main built %v, want the walks image alone, the one main did not attest", r.built)
	}
	if !strings.Contains(log.String(), "::warning::"+refSum+"-walks@"+branchImage+" is not attested") {
		t.Errorf("main rebuilt an image without saying why:\n%s", log.String())
	}
}

// A pull request takes whatever image is under the tag, since only
// main's results and caches count, and builds only what is missing.
func TestAPullRequestTakesTheImageThereIs(t *testing.T) {
	t.Parallel()
	r := &fakeRegistry{
		tags:     map[string]string{refSum + "-checkers": branchImage},
		attested: map[string]bool{},
	}
	got, err := ciImages(r, refSum, false, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	walks := "sha256:" + strings.Repeat("a", 64)
	want := []string{
		"checkers=" + refSum + "-checkers@" + branchImage,
		"walks-built=" + walks,
		"walks=" + refSum + "-walks@" + walks,
	}
	if !slices.Equal(got, want) {
		t.Errorf("a pull request hands on\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A registry that cannot be asked stops the job. Building then would
// push a new image under a tag that may hold a good one, and hide why.
func TestARegistryThatCannotBeAskedStopsTheJob(t *testing.T) {
	t.Parallel()
	r := &fakeRegistry{tags: map[string]string{}, broken: errors.New("502 Bad Gateway")}
	if _, err := ciImages(r, refSum, true, io.Discard); err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("a registry that answered 502 gave %v, want the job stopped with the reason", err)
	}
	if len(r.built) > 0 {
		t.Errorf("a registry that could not be asked had %v built", r.built)
	}
}

// What a registry says is a digest is checked before a job pulls by it.
func TestADigestThatIsNoneStopsTheJob(t *testing.T) {
	t.Parallel()
	r := &fakeRegistry{tags: map[string]string{refSum + "-checkers": "latest"}}
	if _, err := ciImages(r, refSum, false, io.Discard); err == nil {
		t.Error("a digest of latest was handed on")
	}
}

// Main's runs share one registry, and a run is a job of its own, so two
// runs at once ask it together. Each run must still hand on only main's
// images.
func TestRunsAtOnceTakeOnlyMainsImages(t *testing.T) {
	t.Parallel()
	r := &fakeRegistry{
		tags:     map[string]string{refSum + "-checkers": mainImage, refSum + "-walks": branchImage},
		attested: map[string]bool{mainImage: true},
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			got, err := ciImages(r, refSum, true, io.Discard)
			if err != nil {
				t.Error(err)
				return
			}
			for _, line := range got {
				if strings.Contains(line, branchImage) {
					t.Errorf("a run handed on the branch's image: %s", line)
				}
			}
		})
	}
	wg.Wait()
}

// The tag is the sum of the Dockerfile and the Playwright version, the
// sum FrameFairy's ci-image.yml takes in shell, so a change to either
// makes a new image and the images already in the registry keep theirs.
func TestTheCIImageIsTaggedByWhatItIsBuiltFrom(t *testing.T) {
	t.Parallel()
	lock := []byte(`{"packages":{"node_modules/playwright":{"version":"1.63.0"}}}`)
	ref, playwright, err := ciImageRef("owner/app", []byte("FROM scratch\n"), lock)
	if err != nil {
		t.Fatal(err)
	}
	// printf 'playwright 1.63.0\nFROM scratch\n' | sha256sum | cut -c1-16
	if want := "ghcr.io/owner/app-ci:6d1aa80303d5dbb7"; ref != want || playwright != "1.63.0" {
		t.Errorf("the image is %s with Playwright %s, want %s with 1.63.0", ref, playwright, want)
	}
	other, _, _ := ciImageRef("owner/app", []byte("FROM scratch\nRUN true\n"), lock)
	newer, _, _ := ciImageRef("owner/app", []byte("FROM scratch\n"), []byte(`{"packages":{"node_modules/playwright":{"version":"1.64.0"}}}`))
	if other == ref || newer == ref {
		t.Errorf("a changed Dockerfile gave %s and a newer Playwright %s, both must differ from %s", other, newer, ref)
	}
	if _, _, err := ciImageRef("owner/app", nil, []byte(`{"packages":{}}`)); err == nil {
		t.Error("a lock without Playwright gave an image")
	}
	if _, _, err := ciImageRef("Owner/App:latest", nil, lock); err == nil {
		t.Error("a repository that is no name in the registry gave an image")
	}
}

// gh is asked for an attestation made by main's ci-image.yml, from main,
// on GitHub's own runner. Without --cert-identity any workflow of the
// repository would do, and without --source-ref any branch.
func TestTheAttestationMustBeMains(t *testing.T) {
	t.Parallel()
	got := verifyArgs("owner/app", "https://github.com/owner/app/.github/workflows/ci-image.yml@refs/heads/main", refSum+"-walks", mainImage)
	want := []string{"attestation", "verify", "oci://" + refSum + "-walks@" + mainImage,
		"--repo", "owner/app",
		"--cert-identity", "https://github.com/owner/app/.github/workflows/ci-image.yml@refs/heads/main",
		"--source-ref", "refs/heads/main", "--deny-self-hosted-runners"}
	if !slices.Equal(got, want) {
		t.Errorf("gh is asked\n%q\nwant\n%q", got, want)
	}
}

// The walks image is built with the Playwright the interface pins, and
// its digest written where ciImages reads it.
func TestTheImageIsBuiltWithItsPlaywright(t *testing.T) {
	t.Parallel()
	got := buildArgs("walks", refSum+"-walks", "1.63.0", "/tmp/m.json")
	want := []string{"buildx", "build", "--push", "--target", "walks",
		"--build-arg", "PLAYWRIGHT=1.63.0", "-t", refSum + "-walks", "--metadata-file", "/tmp/m.json",
		"-f", "docker/ci/Dockerfile", "."}
	if !slices.Equal(got, want) {
		t.Errorf("docker is asked\n%q\nwant\n%q", got, want)
	}
}

// Only buildx's answer for a missing tag means build. A registry that
// refused or failed is a failure to ask.
func TestOnlyAMissingTagIsNotThere(t *testing.T) {
	t.Parallel()
	tag := refSum + "-walks"
	for answer, want := range map[string]bool{
		"ERROR: " + tag + ": not found\n": true,
		"ERROR: failed to authorize: failed to fetch anonymous token: unexpected status from GET request to https://ghcr.io/token: 403 Forbidden\n": false,
		"ERROR: " + tag + ": 502 Bad Gateway\n":       false,
		"ERROR: " + refSum + "-checkers: not found\n": false,
		"": false,
	} {
		if got := notThere(tag, answer); got != want {
			t.Errorf("buildx answered %q, and the tag counts as not there: %v, want %v", answer, got, want)
		}
	}
}
