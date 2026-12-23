package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// GitHub's REST API as far as an upload, a file of the repository, where
// a commit leaves main and the open pull requests go: a release that is not there is made by the
// first upload, a file of the same name is replaced, a new file goes up
// without the release read again, a file comes back as
// it was sent, and a fork's pull request is never one of ours.
func TestTheRESTClientAsksGitHubAsItAnswers(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var asked []string
	made := false
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("%s %s without the token", r.Method, r.URL.Path)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/o/r/releases/tags/dev":
			if !made {
				http.NotFound(w, r)
				return
			}
			_, _ = io.WriteString(w, `{"upload_url": "`+srv.URL+`/upload/assets{?name,label}",
				"assets": [{"id": 9, "name": "channels.json"}, {"id": 10, "name": "other.json", "size": 7, "state": "uploaded"},
				{"id": 11, "name": "piece-0b", "size": 7, "state": "starter"}]}`)
		case "POST /repos/o/r/releases":
			made = true
			_, _ = io.WriteString(w, `{}`)
		case "DELETE /repos/o/r/releases/assets/9":
			w.WriteHeader(http.StatusNoContent)
		case "POST /upload/assets":
			kind := map[string]string{"channels.json": "application/json", "piece-0a": "application/octet-stream"}[r.URL.Query().Get("name")]
			if kind == "" || r.Header.Get("Content-Type") != kind {
				t.Errorf("uploaded %s as %s", r.URL.Query().Get("name"), r.Header.Get("Content-Type"))
			}
			_, _ = io.WriteString(w, `{}`)
		case "GET /repos/o/r/contents/cmd/speakertrail-app/appfiles.go":
			text := base64.StdEncoding.EncodeToString([]byte("const appVersion = \"0.3.0\"\n"))
			body, _ := json.Marshal(map[string]string{"encoding": "base64", "content": text[:10] + "\n" + text[10:]})
			_, _ = w.Write(body)
		case "GET /repos/o/r/compare/refs/heads/main...abc":
			_, _ = io.WriteString(w, `{"status": "ahead", "merge_base_commit": {"sha": "base1"}}`)
		case "GET /repos/o/r/compare/refs/heads/main...def":
			_, _ = io.WriteString(w, `{"status": "ahead"}`)
		case "GET /repos/o/r/actions/workflows/builds.yml/runs":
			_, _ = io.WriteString(w, `{"workflow_runs": [{"status": "completed", "conclusion": "success", "updated_at": "2026-12-02T15:21:00Z"}]}`)
		case "GET /repos/o/r/pulls":
			_, _ = io.WriteString(w, `[{"number": 1, "title": "ours", "head": {"ref": "a", "sha": "s1", "repo": {"full_name": "o/r"}}},
				{"number": 2, "title": "a fork's", "head": {"ref": "a", "sha": "s2", "repo": {"full_name": "f/r"}}},
				{"number": 3, "title": "a fork that is gone", "head": {"ref": "a", "sha": "s3", "repo": null}}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	g := &restGitHub{api: srv.URL, repo: "o/r", token: "token", client: srv.Client(), release: devBuilds}

	if err := g.upload("channels.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	want := "GET /repos/o/r/releases/tags/dev POST /repos/o/r/releases GET /repos/o/r/releases/tags/dev " +
		"DELETE /repos/o/r/releases/assets/9 POST /upload/assets"
	if got := strings.Join(asked, " "); got != want {
		t.Errorf("asked %s", got)
	}
	// A new piece goes straight to where the release takes files, read
	// once, without the release read again.
	asked = nil
	if err := g.add("piece-0a", []byte("piece")); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(asked, " "); got != "POST /upload/assets" {
		t.Errorf("a new piece asked %s", got)
	}
	// An upload GitHub failed keeps its name, and holds nothing.
	all, err := g.assets()
	if err != nil || len(all) != 3 || all[1].size != 7 || all[2].name != "piece-0b" || all[2].size != 0 {
		t.Errorf("the release's files are %+v, %v", all, err)
	}
	file, err := g.fileAt("cmd/speakertrail-app/appfiles.go", "abc")
	if err != nil || string(file) != "const appVersion = \"0.3.0\"\n" {
		t.Errorf("the file came as %q, %v", file, err)
	}
	pulls, err := g.openPulls()
	if err != nil || len(pulls) != 1 || pulls[0].number != 1 || pulls[0].head != "s1" || pulls[0].branch != "a" {
		t.Errorf("the open pull requests are %+v, %v", pulls, err)
	}
	if base, err := g.mainBase("abc"); err != nil || base != "base1" {
		t.Errorf("abc leaves main at %q, %v", base, err)
	}
	if base, err := g.mainBase("def"); err == nil {
		t.Errorf("an answer without where it leaves main was %q", base)
	}
	// When the build ended, which the list says while it waits to be
	// signed (#162).
	if status, conclusion, at, err := g.buildRun("abc"); err != nil || status != "completed" || conclusion != "success" ||
		!at.Equal(time.Date(2026, 12, 2, 15, 21, 0, 0, time.UTC)) {
		t.Errorf("the build of abc is %q %q at %v, %v", status, conclusion, at, err)
	}
	if _, err := g.mainCommit(); err == nil {
		t.Error("a 404 was no error")
	}
}
