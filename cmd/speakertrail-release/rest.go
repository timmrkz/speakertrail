package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

// releaseHub is everything publishing asks of GitHub, as the workflow
// runs it, over GitHub's REST API with the workflow's token. It was gh
// and jq in publish.yml and scripts/channel-list.sh, and is here, tested,
// the way FrameFairy's cmd/framefairy-release/github.go has it, #57. The
// tests hand in a fake, so they need no network and no token. Named apart
// from gitHub in conflicts.go, which asks git and gh for a pull request's
// conflicts.
type releaseHub interface {
	// mainCommit is the commit main is at now, read as refs/heads/main.
	mainCommit() (string, error)
	// commit is the whole commit a shortened one names.
	commit(short string) (string, error)
	// compare is GitHub's word for how head stands to base: identical,
	// ahead when head has base in its history, behind or diverged.
	compare(base, head string) (string, error)
	// mainBase is the newest commit of main that head has in its
	// history, where its pull request leaves main.
	mainBase(head string) (string, error)
	// buildRun is the status and the conclusion of the newest run of
	// builds.yml for the commit, both empty when it has none, and when
	// it last changed, which for a run that completed is when it ended.
	buildRun(commit string) (status, conclusion string, at time.Time, err error)
	// ready is the state of the commit's Ready to update to, empty when
	// it has none.
	ready(commit string) (string, error)
	// setReady sets the commit's Ready to update to.
	setReady(commit, state, description, target string) error
	// openPulls are the open pull requests from this repository's own
	// branches. A fork's are left out: a fork can have a branch of the
	// same name.
	openPulls() ([]openPull, error)
	// conflicts says whether an open pull request no longer merges into
	// main. GitHub works it out after a push, and says nothing until then.
	conflicts(number int) (bool, error)
	// endedPulls are the newest pull requests that are not open any more,
	// and whether each was merged.
	endedPulls() ([]endedPull, error)
	// builds is how many builds a run of builds.yml left, as artifacts
	// called build that have not expired.
	builds(run string) (int, error)
	// fileAt is a file of the repository at a commit.
	fileAt(name, commit string) ([]byte, error)
	// assets are the files of the release dev, none when there is no
	// such release yet.
	assets() ([]hubAsset, error)
	// download is the content of a file of the release.
	download(a hubAsset) ([]byte, error)
	// upload puts a file into the release dev, in place of one of the
	// same name, and makes the release first if there is none.
	upload(name string, data []byte) error
	// add puts a file into the release dev that it does not hold, and
	// fails when it does. It skips the read of the whole release that
	// upload makes first, about a second for every piece and patch.
	add(name string, data []byte) error
	// remove takes a file away from the release.
	remove(a hubAsset) error
	// rename gives a file of the release another name.
	rename(a hubAsset, name string) error
	// waiting are the runs of publish.yml that wait to enter the
	// environment updates, and since when.
	waiting() ([]waitingRun, error)
	// publishesWaiting are the runs of publish.yml whose publish job has
	// not found a runner yet and has not ended, with their titles.
	publishesWaiting() ([]publishWait, error)
	// cancel stops a run of a workflow.
	cancel(run int64) error
}

type openPull struct {
	number      int
	title, head string
	branch      string
}

type endedPull struct {
	number int
	merged bool
}

// hubAsset is a file of the release dev as GitHub's API gives it.
type hubAsset struct {
	id   int64
	name string
	// size is what the file weighs, 0 for one that never came up whole:
	// GitHub keeps the name of an upload it failed, with nothing behind it.
	size    int64
	created time.Time
	updated time.Time
}

type waitingRun struct {
	id      int64
	created time.Time
}

type publishWait struct {
	id    int64
	title string
}

// restGitHub asks GitHub's REST API, as the token and the repository in
// the workflow's environment allow.
type restGitHub struct {
	api, repo, token string
	client           *http.Client
	// release is the release its files are of, dev unless it says
	// another.
	release releaseInfo
	// uploadAt is where the release takes new files, once read.
	uploadAt string
}

// releaseInfo is a release the tool keeps files in, and how it is made
// when there is none yet.
type releaseInfo struct {
	tag, title, body string
}

// devBuilds is the release dev, the builds to update to.
var devBuilds = releaseInfo{
	tag: "dev", title: "Builds to update to",
	body: "The builds of main and of each open pull request, for the app to update itself to while it is being made. See docs/UPDATES.md.",
}

// toolBuilds is the release release-tool, main's signed builds of this
// tool, see .github/workflows/release-tool.yml.
var toolBuilds = releaseInfo{
	tag: "release-tool", title: "Release tool",
	body: "The builds of speakertrail-release the workflows run, see .github/workflows/release-tool.yml.",
}

// gitHubFromEnv is GitHub as the workflow hands it over: GH_TOKEN and
// GH_REPO, which every job that runs the tool sets.
func gitHubFromEnv() *restGitHub {
	api := os.Getenv("GITHUB_API_URL")
	if api == "" {
		api = "https://api.github.com"
	}
	repo := os.Getenv("GH_REPO")
	if repo == "" {
		repo = os.Getenv("GITHUB_REPOSITORY")
	}
	return &restGitHub{api: api, repo: repo, token: os.Getenv("GH_TOKEN"),
		client: &http.Client{Timeout: 5 * time.Minute}, release: devBuilds}
}

// errNotFound is GitHub's 404, which for a release or a file means it is
// not there yet.
var errNotFound = errors.New("not found")

// call sends one request to the repository's part of the API, or to a
// whole address when where starts with https, and reads the answer into
// v when v is not nil.
func (g *restGitHub) call(method, where string, body io.Reader, kind string, v any) error {
	if g.repo == "" {
		return errors.New("GH_REPO is not set")
	}
	if !strings.HasPrefix(where, "https://") && !strings.HasPrefix(where, "http://") {
		where = g.api + "/repos/" + g.repo + "/" + where
	}
	req, err := http.NewRequest(method, where, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%s %s: %w", method, where, errNotFound)
	}
	if resp.StatusCode/100 != 2 {
		said, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("GitHub answered %s to %s %s: %s", resp.Status, method, where, bytes.TrimSpace(said))
	}
	if v == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

func (g *restGitHub) get(where string, v any) error {
	return g.call(http.MethodGet, where, nil, "", v)
}

func (g *restGitHub) mainCommit() (string, error) {
	var ref struct {
		Object struct{ SHA string } `json:"object"`
	}
	// refs/heads/main by its whole name: a tag called main is the very
	// thing the check of a commit's channel is for.
	err := g.get("git/ref/heads/main", &ref)
	return ref.Object.SHA, err
}

func (g *restGitHub) commit(short string) (string, error) {
	var c struct{ SHA string }
	err := g.get("commits/"+url.PathEscape(short), &c)
	return c.SHA, err
}

func (g *restGitHub) compare(base, head string) (string, error) {
	var c struct{ Status string }
	err := g.get("compare/"+url.PathEscape(base)+"..."+url.PathEscape(head), &c)
	return c.Status, err
}

func (g *restGitHub) mainBase(head string) (string, error) {
	var c struct {
		Base struct{ SHA string } `json:"merge_base_commit"`
	}
	// refs/heads/main by its whole name, as mainCommit asks it, and one
	// commit of the list, since only where the two meet is read.
	if err := g.get("compare/refs/heads/main..."+url.PathEscape(head)+"?per_page=1", &c); err != nil {
		return "", err
	}
	if c.Base.SHA == "" {
		return "", fmt.Errorf("GitHub named no commit where %s leaves main", head)
	}
	return c.Base.SHA, nil
}

func (g *restGitHub) buildRun(commit string) (string, string, time.Time, error) {
	var runs struct {
		Runs []struct {
			Status     string    `json:"status"`
			Conclusion *string   `json:"conclusion"`
			Updated    time.Time `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	// GitHub lists the newest run first, and a run run again is still
	// one run. A pull request is built by its push or by its opening, so
	// any event.
	q := url.Values{"head_sha": {commit}, "per_page": {"1"}}
	if err := g.get("actions/workflows/builds.yml/runs?"+q.Encode(), &runs); err != nil {
		return "", "", time.Time{}, err
	}
	if len(runs.Runs) == 0 {
		return "", "", time.Time{}, nil
	}
	r := runs.Runs[0]
	if r.Conclusion == nil {
		return r.Status, "", r.Updated, nil
	}
	return r.Status, *r.Conclusion, r.Updated, nil
}

// readyContext is the name of the status a pull request reads to know
// its build is on the Updates page.
const readyContext = "Ready to update to"

func (g *restGitHub) ready(commit string) (string, error) {
	var s struct {
		Statuses []struct{ Context, State string }
	}
	if err := g.get("commits/"+url.PathEscape(commit)+"/status", &s); err != nil {
		return "", err
	}
	for _, st := range s.Statuses {
		if st.Context == readyContext {
			return st.State, nil
		}
	}
	return "", nil
}

func (g *restGitHub) setReady(commit, state, description, target string) error {
	fields := map[string]string{"state": state, "context": readyContext, "description": description}
	// Only an address: GitHub's statuses take a link or none.
	if target != "" {
		fields["target_url"] = target
	}
	body, _ := json.Marshal(fields)
	return g.call(http.MethodPost, "statuses/"+url.PathEscape(commit), bytes.NewReader(body), "application/json", nil)
}

func (g *restGitHub) openPulls() ([]openPull, error) {
	var all []openPull
	for page := 1; ; page++ {
		var got []struct {
			Number int
			Title  string
			Head   struct {
				Ref, SHA string
				Repo     *struct {
					FullName string `json:"full_name"`
				}
			}
		}
		if err := g.get("pulls?state=open&per_page=100&page="+strconv.Itoa(page), &got); err != nil {
			return nil, err
		}
		for _, p := range got {
			if p.Head.Repo == nil || p.Head.Repo.FullName != g.repo {
				continue
			}
			all = append(all, openPull{number: p.Number, title: p.Title, head: p.Head.SHA, branch: p.Head.Ref})
		}
		if len(got) < 100 {
			return all, nil
		}
	}
}

func (g *restGitHub) conflicts(number int) (bool, error) {
	var p struct {
		State string `json:"mergeable_state"`
	}
	err := g.get("pulls/"+strconv.Itoa(number), &p)
	// dirty is GitHub's word for a pull request with a merge conflict.
	return p.State == "dirty", err
}

// endedPulls reads the two hundred pull requests closed last, as gh pr
// list --state closed --limit 200 did.
func (g *restGitHub) endedPulls() ([]endedPull, error) {
	var all []endedPull
	for page := 1; page <= 2; page++ {
		var got []struct {
			Number int
			Merged *time.Time `json:"merged_at"`
		}
		if err := g.get("pulls?state=closed&sort=updated&direction=desc&per_page=100&page="+strconv.Itoa(page), &got); err != nil {
			return nil, err
		}
		for _, p := range got {
			all = append(all, endedPull{number: p.Number, merged: p.Merged != nil})
		}
		if len(got) < 100 {
			break
		}
	}
	return all, nil
}

func (g *restGitHub) builds(run string) (int, error) {
	var a struct {
		Artifacts []struct {
			Name    string
			Expired bool
		}
	}
	if err := g.get("actions/runs/"+url.PathEscape(run)+"/artifacts?per_page=100", &a); err != nil {
		return 0, err
	}
	n := 0
	for _, x := range a.Artifacts {
		if x.Name == "build" && !x.Expired {
			n++
		}
	}
	return n, nil
}

func (g *restGitHub) fileAt(name, commit string) ([]byte, error) {
	var f struct {
		Content  string
		Encoding string
	}
	if err := g.get("contents/"+name+"?ref="+url.QueryEscape(commit), &f); err != nil {
		return nil, err
	}
	if f.Encoding != "base64" {
		return nil, fmt.Errorf("%s at %s came as %q", name, commit, f.Encoding)
	}
	return base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "").Replace(f.Content))
}

// devRelease is the release dev as GitHub gives it.
type devRelease struct {
	UploadURL string `json:"upload_url"`
	Assets    []struct {
		ID      int64     `json:"id"`
		Name    string    `json:"name"`
		Size    int64     `json:"size"`
		State   string    `json:"state"`
		Created time.Time `json:"created_at"`
		Updated time.Time `json:"updated_at"`
	} `json:"assets"`
}

// current reads the release. GitHub gives its first thousand files, as
// many as a release can hold.
func (g *restGitHub) current() (devRelease, error) {
	var r devRelease
	err := g.get("releases/tags/"+url.PathEscape(g.release.tag), &r)
	return r, err
}

func (g *restGitHub) assets() ([]hubAsset, error) {
	r, err := g.current()
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all := make([]hubAsset, 0, len(r.Assets))
	for _, a := range r.Assets {
		size := a.Size
		// uploaded is GitHub's word for a file that is whole. One it
		// answered 502 for stays as starter.
		if a.State != "uploaded" {
			size = 0
		}
		all = append(all, hubAsset{id: a.ID, name: a.Name, size: size, created: a.Created, updated: a.Updated})
	}
	return all, nil
}

func (g *restGitHub) download(a hubAsset) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, g.api+"/repos/"+g.repo+"/releases/assets/"+strconv.FormatInt(a.id, 10), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	// GitHub answers with a redirect to where the file is stored, and Go
	// leaves the token behind when it follows one to another host.
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s to the download of %s", resp.Status, a.name)
	}
	return io.ReadAll(resp.Body)
}

func (g *restGitHub) upload(name string, data []byte) error {
	r, err := g.current()
	if errors.Is(err, errNotFound) {
		body, _ := json.Marshal(map[string]any{
			"tag_name": g.release.tag, "target_commitish": "main", "name": g.release.title,
			"prerelease": true, "make_latest": "false", "body": g.release.body,
		})
		// One made by a run beside this one is as good.
		_ = g.call(http.MethodPost, "releases", bytes.NewReader(body), "application/json", nil)
		r, err = g.current()
	}
	if err != nil {
		return err
	}
	for _, a := range r.Assets {
		if a.Name == name {
			if err := g.remove(hubAsset{id: a.ID, name: a.Name}); err != nil {
				return err
			}
		}
	}
	at, _, _ := strings.Cut(r.UploadURL, "{")
	g.uploadAt = at
	return g.post(at, name, data)
}

func (g *restGitHub) add(name string, data []byte) error {
	if g.uploadAt == "" {
		r, err := g.current()
		if errors.Is(err, errNotFound) {
			return g.upload(name, data)
		}
		if err != nil {
			return err
		}
		g.uploadAt, _, _ = strings.Cut(r.UploadURL, "{")
	}
	return g.post(g.uploadAt, name, data)
}

// post sends a file to where the release takes new files, as the kind
// its name says.
func (g *restGitHub) post(at, name string, data []byte) error {
	kind := "application/octet-stream"
	switch path.Ext(name) {
	case ".json":
		kind = "application/json"
	case ".zip":
		kind = "application/zip"
	}
	return g.call(http.MethodPost, at+"?name="+url.QueryEscape(name), bytes.NewReader(data), kind, nil)
}

func (g *restGitHub) remove(a hubAsset) error {
	err := g.call(http.MethodDelete, "releases/assets/"+strconv.FormatInt(a.id, 10), nil, "", nil)
	if errors.Is(err, errNotFound) {
		return nil
	}
	return err
}

func (g *restGitHub) rename(a hubAsset, name string) error {
	body, _ := json.Marshal(map[string]string{"name": name})
	return g.call(http.MethodPatch, "releases/assets/"+strconv.FormatInt(a.id, 10), bytes.NewReader(body), "application/json", nil)
}

func (g *restGitHub) waiting() ([]waitingRun, error) {
	var runs struct {
		Runs []struct {
			ID      int64     `json:"id"`
			Created time.Time `json:"created_at"`
		} `json:"workflow_runs"`
	}
	if err := g.get("actions/workflows/publish.yml/runs?status=waiting&per_page=100", &runs); err != nil {
		return nil, err
	}
	all := make([]waitingRun, 0, len(runs.Runs))
	for _, r := range runs.Runs {
		all = append(all, waitingRun{id: r.ID, created: r.Created})
	}
	return all, nil
}

func (g *restGitHub) publishesWaiting() ([]publishWait, error) {
	var all []publishWait
	seen := map[int64]bool{}
	// A run whose publish job waits for a runner is queued, or in
	// progress once a job of it ran, and one that waits for the branch's
	// queue is pending, so all three are asked. Few runs of publish.yml
	// are unfinished at a time, so one page each holds them.
	for _, status := range []string{"queued", "in_progress", "pending"} {
		var runs struct {
			Runs []struct {
				ID    int64  `json:"id"`
				Title string `json:"display_title"`
			} `json:"workflow_runs"`
		}
		if err := g.get("actions/workflows/publish.yml/runs?status="+status+"&per_page=100", &runs); err != nil {
			return nil, err
		}
		for _, r := range runs.Runs {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			var jobs struct {
				Jobs []struct {
					Name     string `json:"name"`
					Status   string `json:"status"`
					RunnerID int64  `json:"runner_id"`
				} `json:"jobs"`
			}
			if err := g.get("actions/runs/"+strconv.FormatInt(r.ID, 10)+"/jobs?per_page=100", &jobs); err != nil {
				return nil, err
			}
			for _, j := range jobs.Jobs {
				// Queued for a runner, or pending in the branch's queue, which
				// GitHub would end anyway once a newer publish joins it.
				if j.Name == "publish" && j.RunnerID == 0 && j.Status != "in_progress" && j.Status != "completed" {
					all = append(all, publishWait{id: r.ID, title: r.Title})
					break
				}
			}
		}
	}
	return all, nil
}

func (g *restGitHub) cancel(run int64) error {
	return g.call(http.MethodPost, "actions/runs/"+strconv.FormatInt(run, 10)+"/cancel", nil, "", nil)
}
