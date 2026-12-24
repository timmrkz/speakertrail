package main

// ciImage finds or builds the CI image, the machines CI's go job and
// walks run in, see docker/ci/Dockerfile and .github/workflows/ci-image.yml.
//
// The image is tagged by a sum of what it is built from, the Dockerfile
// and the Playwright version web/package-lock.json pins, so a change to
// either builds a new one and an unchanged one is pulled as it is. The
// sum is the one FrameFairy's ci-image.yml takes in shell, so the images
// already in the registry keep their tags.
//
// Any branch can push an image under main's tag, since a pull request
// runs the branch's own ci-image.yml with packages write. So on main an
// image found under the tag is taken only when an attestation says
// main's ci-image.yml made it, as the release tool is checked, see
// .github/actions/release-tool. An image without one is built again, and
// ci-image.yml attests what was built. Each image is handed on by its
// digest, which a branch cannot move after the check. A pull request
// takes whatever is there, since only main's results and caches count
// (Tim, 4 December 2026).
//
// The attestation names the image's name without its tag, and gh
// checks only the digest. So main would also take an image main itself
// built earlier under another tag. That is still main's own content, at
// worst older tools, and is left so.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// ciImageTargets are the images of the Dockerfile CI runs in: checkers
// for the go job and security.yml, and walks for the bridge jobs.
var ciImageTargets = []string{"checkers", "walks"}

// imageDigest is the form of a digest a job pulls an image by.
var imageDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// registry is what ciImages asks of the container registry and of the
// attestations, so a test can stand in for both.
type registry interface {
	// digest is the digest of the image under tag, empty when no image
	// is there.
	digest(tag string) (string, error)
	// verify fails unless an attestation says main's ci-image.yml made
	// the image of that digest.
	verify(tag, digest string) error
	// build builds the target of the Dockerfile, pushes it under tag and
	// gives its digest.
	build(target, tag string) (string, error)
}

// ciImageRef is the image's name with the sum of what it is built from,
// the tag each target's name is added to, and the Playwright version
// the walks image is built with.
func ciImageRef(repo string, dockerfile, lock []byte) (ref, playwright string, err error) {
	var l struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lock, &l); err != nil {
		return "", "", fmt.Errorf("the interface's package-lock.json: %w", err)
	}
	playwright = l.Packages["node_modules/playwright"].Version
	if playwright == "" {
		return "", "", errors.New("the interface's package-lock.json pins no Playwright, which the walks image is built with")
	}
	if !regexp.MustCompile(`^[a-z0-9-]+/[a-z0-9._-]+$`).MatchString(repo) {
		return "", "", fmt.Errorf("the repository %q is no owner/name of a registry", repo)
	}
	h := sha256.New()
	fmt.Fprintf(h, "playwright %s\n", playwright)
	h.Write(dockerfile)
	return "ghcr.io/" + repo + "-ci:" + hex.EncodeToString(h.Sum(nil))[:16], playwright, nil
}

// ciImages finds or builds each target under ref and gives the lines
// for the job's outputs: each target as tag@digest, and as target-built
// the digest of each one built, for ci-image.yml to attest. What it
// decides is said on log.
func ciImages(r registry, ref string, onMain bool, log io.Writer) ([]string, error) {
	var out []string
	for _, target := range ciImageTargets {
		tag := ref + "-" + target
		digest, err := r.digest(tag)
		if err != nil {
			return nil, fmt.Errorf("asking the registry for %s: %w", tag, err)
		}
		if digest != "" && onMain {
			if err := r.verify(tag, digest); err != nil {
				fmt.Fprintf(log, "::warning::%s@%s is not attested by main's ci-image.yml, so main builds it again: %v\n", tag, digest, err)
				digest = ""
			}
		}
		if digest != "" {
			fmt.Fprintf(log, "%s is there, %s\n", tag, digest)
		} else {
			if digest, err = r.build(target, tag); err != nil {
				return nil, fmt.Errorf("building %s: %w", tag, err)
			}
			fmt.Fprintf(log, "%s built, %s\n", tag, digest)
			out = append(out, target+"-built="+digest)
		}
		if !imageDigest.MatchString(digest) {
			return nil, fmt.Errorf("%s has no digest but %q", tag, digest)
		}
		out = append(out, target+"="+tag+"@"+digest)
	}
	return out, nil
}

// ciImageCommand is speakertrail-release ci-image: the lines of
// ciImages for $GITHUB_OUTPUT on out, run from the repository's root.
// docker must be logged in to the registry already, and GH_TOKEN set for
// gh.
func ciImageCommand(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("ci-image", flag.ContinueOnError)
	repo := flags.String("repo", "", "the repository, owner/name, $GITHUB_REPOSITORY")
	onMain := flags.Bool("main", false, "true on main, which takes only an image main attested")
	signer := flags.String("signer", "", "the workflow an attestation must name, main's ci-image.yml")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *onMain && *signer == "" {
		return errors.New("ci-image: -main needs -signer, the workflow an attestation must name")
	}
	dockerfile, err := os.ReadFile(filepath.Join("docker", "ci", "Dockerfile"))
	if err != nil {
		return err
	}
	lock, err := os.ReadFile(filepath.Join("web", "package-lock.json"))
	if err != nil {
		return err
	}
	ref, playwright, err := ciImageRef(*repo, dockerfile, lock)
	if err != nil {
		return err
	}
	lines, err := ciImages(dockerRegistry{repo: *repo, signer: *signer, playwright: playwright}, ref, *onMain, os.Stderr)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, strings.Join(lines, "\n"))
	return err
}

// dockerRegistry asks docker buildx and gh, as the image job's runner
// has them.
type dockerRegistry struct {
	repo, signer, playwright string
}

func (d dockerRegistry) digest(tag string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("docker", "buildx", "imagetools", "inspect", tag, "--format", "{{json .Manifest}}")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if notThere(tag, stderr.String()) {
			return "", nil
		}
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var m struct {
		Digest string `json:"digest"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &m); err != nil {
		return "", fmt.Errorf("reading what buildx says of %s: %w", tag, err)
	}
	return m.Digest, nil
}

// notThere says whether buildx's answer for tag means the registry has
// no image under it: "ERROR: <tag>: not found". Anything else is a
// failure to ask, never a reason to build quietly.
func notThere(tag, stderr string) bool {
	return strings.Contains(stderr, tag+": not found")
}

// verifyArgs are gh's arguments to check that main's ci-image.yml, on
// main, on GitHub's own runner, made the image of that digest.
func verifyArgs(repo, signer, tag, digest string) []string {
	return []string{"attestation", "verify", "oci://" + tag + "@" + digest,
		"--repo", repo, "--cert-identity", signer,
		"--source-ref", "refs/heads/main", "--deny-self-hosted-runners"}
}

// buildArgs are docker's arguments to build target, push it under tag
// and write its digest to meta.
func buildArgs(target, tag, playwright, meta string) []string {
	return []string{"buildx", "build", "--push", "--target", target,
		"--build-arg", "PLAYWRIGHT=" + playwright, "-t", tag, "--metadata-file", meta,
		"-f", filepath.Join("docker", "ci", "Dockerfile"), "."}
}

func (d dockerRegistry) verify(tag, digest string) error {
	out, err := exec.Command("gh", verifyArgs(d.repo, d.signer, tag, digest)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (d dockerRegistry) build(target, tag string) (string, error) {
	dir, err := os.MkdirTemp("", "ci-image")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	meta := filepath.Join(dir, "metadata.json")
	cmd := exec.Command("docker", buildArgs(target, tag, d.playwright, meta)...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	b, err := os.ReadFile(meta)
	if err != nil {
		return "", err
	}
	var m struct {
		Digest string `json:"containerimage.digest"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return "", fmt.Errorf("reading what buildx wrote of %s: %w", tag, err)
	}
	return m.Digest, nil
}
