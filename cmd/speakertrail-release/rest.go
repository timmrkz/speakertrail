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
	"slices"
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
	// buildRun is the newest run of builds.yml for the commit, empty when
	// it has none.
	buildRun(commit string) (buildsRun, error)
	// finished are the newest runs of builds.yml of a branch of this
	// repository that ended well, the newest first, by a push or by the
	// opening of a pull request.
	finished(branch string) ([]buildsRun, error)
	// marks are the commit's Ready to update to, the newest first, every
	// one that was set.
	marks(commit string) ([]mark, error)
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
	// called build, those GitHub still keeps and those it does not.
	builds(run string) (kept, gone int, err error)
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
	// publishing are the jobs of publish.yml that publish a channel and
	// have not ended.
	publishing() ([]publishJob, error)
	// cancel stops a run of a workflow.
	cancel(run int64) error
}

type openPull struct {
	number      int
	title, head string
	branch      string
	// dependabot says Dependabot opened it, so nobody has read what is
	// new in it, and it is built but never published.
	dependabot bool
}

// dependabotLogin is who a pull request Dependabot opened belongs to. No
// person can have it, since a login holds no brackets.
const dependabotLogin = "dependabot[bot]"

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

// buildsRun is a run of builds.yml as GitHub records it.
type buildsRun struct {
	id, commit         string
	status, conclusion string
	// created is when the run was made, which a run made again keeps,
	// started when it was started last, and ended when it last changed,
	// which for a run that completed is when it ended.
	created, started, ended time.Time
}

// publishJob is a job that publishes a channel, and when it began, zero
// while it waits for a runner.
type publishJob struct {
	channel string
	began   time.Time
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
	// asked is how many requests were sent, and left what GitHub last said
	// was left of the limit they count against, see sayAsked.
	asked int
	left  string
}

// sayAsked says what the command asked of GitHub. Every workflow of the
// repository shares one limit of 1000 requests an hour, and a burst used
// The Ether Times' up on 18 December 2026, so each job's log says what it
// took.
func (g *restGitHub) sayAsked(log io.Writer) {
	if g.asked > 0 {
		fmt.Fprintf(log, "Asked GitHub %d times.%s\n", g.asked, g.left)
	}
}

// note counts a request and keeps what its answer said of the limit. An
// answer from where a file is stored says nothing of it.
func (g *restGitHub) note(resp *http.Response) {
	g.asked++
	if resp != nil && resp.Header.Get("X-RateLimit-Remaining") != "" {
		g.left = fmt.Sprintf(" %s of %s are left this hour.", resp.Header.Get("X-RateLimit-Remaining"), resp.Header.Get("X-RateLimit-Limit"))
	}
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
	g.note(resp)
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

// runsOf is a list of runs as GitHub gives it.
type runsOf struct {
	Runs []struct {
		ID         int64     `json:"id"`
		SHA        string    `json:"head_sha"`
		Event      string    `json:"event"`
		Branch     string    `json:"head_branch"`
		Status     string    `json:"status"`
		Conclusion string    `json:"conclusion"`
		Created    time.Time `json:"created_at"`
		Started    time.Time `json:"run_started_at"`
		Updated    time.Time `json:"updated_at"`
		From       struct {
			FullName string `json:"full_name"`
		} `json:"head_repository"`
	} `json:"workflow_runs"`
}

// ours are the runs that built a push or the opening of a pull request
// of this repository. A fork can have a branch of the same name.
//
// main is built by a push and by nothing else. A pull request can be
// opened from main into any branch, and GitHub then says the run is of
// main, at main's newest commit, but runs builds.yml from the merge with
// that other branch. So whoever can push a branch says what the zip
// holds, and it would be signed and offered as main. A pull request's own
// branch needs no such rule: who can push a branch to open one against
// can push to that branch as well.
func (g *restGitHub) ours(runs runsOf) []buildsRun {
	var all []buildsRun
	for _, r := range runs.Runs {
		if r.Event != "push" && r.Event != "pull_request" || r.From.FullName != g.repo {
			continue
		}
		if r.Branch == "main" && r.Event != "push" {
			continue
		}
		all = append(all, buildsRun{id: strconv.FormatInt(r.ID, 10), commit: r.SHA, status: r.Status, conclusion: r.Conclusion,
			created: r.Created, started: r.Started, ended: r.Updated})
	}
	return all
}

func (g *restGitHub) buildRun(commit string) (buildsRun, error) {
	var runs runsOf
	// GitHub lists the newest run first, and a run run again is still one
	// run.
	q := url.Values{"head_sha": {commit}, "per_page": {"10"}}
	if err := g.get("actions/workflows/builds.yml/runs?"+q.Encode(), &runs); err != nil {
		return buildsRun{}, err
	}
	if ours := g.ours(runs); len(ours) > 0 {
		return ours[0], nil
	}
	return buildsRun{}, nil
}

func (g *restGitHub) finished(branch string) ([]buildsRun, error) {
	var runs runsOf
	// The newest few: a commit that needed no build ends well and leaves
	// none, and the build before it is the branch's newest.
	q := url.Values{"branch": {branch}, "status": {"success"}, "per_page": {"20"}}
	err := g.get("actions/workflows/builds.yml/runs?"+q.Encode(), &runs)
	return g.ours(runs), err
}

// readyContext is the name of the status a pull request reads to know
// its build is on the Updates page.
const readyContext = "Ready to update to"

func (g *restGitHub) marks(commit string) ([]mark, error) {
	var got []struct {
		Context, State string
		Created        time.Time `json:"created_at"`
	}
	if err := g.get("commits/"+url.PathEscape(commit)+"/statuses?per_page=100", &got); err != nil {
		return nil, err
	}
	var all []mark
	for _, s := range got {
		if s.Context == readyContext {
			all = append(all, mark{state: s.State, at: s.Created})
		}
	}
	return all, nil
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
			User   struct{ Login string }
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
			all = append(all, openPull{number: p.Number, title: p.Title, head: p.Head.SHA, branch: p.Head.Ref,
				dependabot: p.User.Login == dependabotLogin})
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

func (g *restGitHub) builds(run string) (kept, gone int, err error) {
	var a struct {
		Artifacts []struct {
			Name    string
			Expired bool
		}
	}
	if err := g.get("actions/runs/"+url.PathEscape(run)+"/artifacts?per_page=100", &a); err != nil {
		return 0, 0, err
	}
	for _, x := range a.Artifacts {
		switch {
		case x.Name != "build":
		case x.Expired:
			gone++
		default:
			kept++
		}
	}
	return kept, gone, nil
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
	g.note(resp)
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

// publishJobName is what publish.yml calls the job that publishes a
// channel, before the channel's name.
const publishJobName = "Publish "

func (g *restGitHub) publishing() ([]publishJob, error) {
	var all []publishJob
	seen := map[int64]bool{}
	// A run whose publish job waits for a runner is queued, or in
	// progress once a job of it ran, and one that waits for the channel's
	// queue is pending, so all three are asked. Few runs of publish.yml
	// are unfinished at a time, so one page each holds them.
	for _, status := range []string{"queued", "in_progress", "pending"} {
		var runs runsOf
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
					Name     string    `json:"name"`
					Status   string    `json:"status"`
					RunnerID int64     `json:"runner_id"`
					Started  time.Time `json:"started_at"`
				} `json:"jobs"`
			}
			if err := g.get("actions/runs/"+strconv.FormatInt(r.ID, 10)+"/jobs?per_page=100", &jobs); err != nil {
				return nil, err
			}
			for _, j := range jobs.Jobs {
				channel, ok := strings.CutPrefix(j.Name, publishJobName)
				if !ok || j.Status == "completed" {
					continue
				}
				// GitHub gives a job that waits a start too, so only one
				// with a runner has begun.
				p := publishJob{channel: channel}
				if j.RunnerID != 0 {
					p.began = j.Started
				}
				all = append(all, p)
			}
		}
	}
	return all, nil
}

func (g *restGitHub) cancel(run int64) error {
	return g.call(http.MethodPost, "actions/runs/"+strconv.FormatInt(run, 10)+"/cancel", nil, "", nil)
}

// The rest is what telling of a failed run asks, see failureHub in
// failed.go, and running main's Mac tests again, see macHub in
// macagain.go.

func (g *restGitHub) failedJobs(run int64) ([]job, error) {
	jobs, err := g.jobsThat(run, func(conclusion string, runner int64) bool {
		// Nobody stopped the run, or it would not be told, so a job that
		// was cancelled on a runner ran over its limit.
		return conclusion == "failure" || conclusion == "timed_out" || conclusion == "cancelled" && runner != 0
	})
	return slices.DeleteFunc(jobs, func(j job) bool { return j.name == gateJob }), err
}

// noMachine takes GitHub's word for a job it gave no runner: cancelled,
// with runner 0. One stopped while it ran has a runner.
func (g *restGitHub) noMachine(run int64) ([]job, error) {
	return g.jobsThat(run, func(conclusion string, runner int64) bool {
		return conclusion == "cancelled" && runner == 0
	})
}

// jobsThat are the jobs of a run that ended as is says.
func (g *restGitHub) jobsThat(run int64, is func(conclusion string, runner int64) bool) ([]job, error) {
	var jobs struct {
		Jobs []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
			URL        string `json:"html_url"`
			RunnerID   int64  `json:"runner_id"`
		} `json:"jobs"`
	}
	// latest leaves out the tries before a job was run again.
	if err := g.get("actions/runs/"+strconv.FormatInt(run, 10)+"/jobs?filter=latest&per_page=100", &jobs); err != nil {
		return nil, err
	}
	var all []job
	for _, j := range jobs.Jobs {
		if is(j.Conclusion, j.RunnerID) {
			all = append(all, job{id: j.ID, name: j.Name, url: j.URL})
		}
	}
	return all, nil
}

func (g *restGitHub) mainRun() (int64, bool, error) {
	var runs runsOf
	if err := g.get("actions/workflows/ci.yml/runs?branch=main&event=push&per_page=1", &runs); err != nil || len(runs.Runs) == 0 {
		return 0, false, err
	}
	return runs.Runs[0].ID, runs.Runs[0].Status == "completed", nil
}

func (g *restGitHub) again(job int64) error {
	return g.call(http.MethodPost, "actions/jobs/"+strconv.FormatInt(job, 10)+"/rerun", nil, "", nil)
}

// workflowAuthor is who an issue a workflow opens with its own token
// belongs to. Only its issues are looked through, so an issue a person
// gave the same title is never written into.
const workflowAuthor = "github-actions[bot]"

func (g *restGitHub) openIssue(title string) (int, error) {
	for page := 1; ; page++ {
		var got []struct {
			Number int
			Title  string
			Pull   *struct{} `json:"pull_request"`
		}
		q := url.Values{"state": {"open"}, "creator": {workflowAuthor}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}
		if err := g.get("issues?"+q.Encode(), &got); err != nil {
			return 0, err
		}
		for _, i := range got {
			if i.Pull == nil && i.Title == title {
				return i.Number, nil
			}
		}
		if len(got) < 100 {
			return 0, nil
		}
	}
}

func (g *restGitHub) newIssue(title, body string, labels []string) (int, error) {
	fields, _ := json.Marshal(map[string]any{"title": title, "body": body, "labels": labels})
	var made struct{ Number int }
	err := g.call(http.MethodPost, "issues", bytes.NewReader(fields), "application/json", &made)
	return made.Number, err
}

func (g *restGitHub) comment(number int, body string) error {
	fields, _ := json.Marshal(map[string]string{"body": body})
	return g.call(http.MethodPost, "issues/"+strconv.Itoa(number)+"/comments", bytes.NewReader(fields), "application/json", nil)
}
