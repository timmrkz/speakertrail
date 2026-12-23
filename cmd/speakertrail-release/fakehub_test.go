package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// fakeHub is GitHub as far as publishing asks it, in memory: a release
// with its files, the open and the ended pull requests, the commits'
// statuses and runs, and what was done to them, in order.
type fakeHub struct {
	mu      sync.Mutex
	files   map[string][]byte
	created map[string]time.Time
	updated map[string]time.Time
	ids     map[string]int64
	nextID  int64
	now     time.Time

	main     string
	open     []openPull
	gone     []endedPull
	conflict map[int]bool
	// histories holds, for each newest commit, the commits its history
	// holds.
	histories map[string][]string
	// bases holds, for each newest commit, where it leaves main.
	bases map[string]string
	// marked are the commits' Ready to update to, the newest first.
	marked map[string][]mark
	// runs are the runs of builds.yml by branch, the newest first, and
	// kept and expired how many zips each left.
	runs          map[string][]buildsRun
	kept, expired map[string]int
	tree          map[string][]byte
	waits         []waitingRun
	// publishes are the publish jobs under way.
	publishes []publishJob
	// unread are the branches whose runs GitHub does not answer for.
	unread map[string]bool
	// refuse makes an upload of a name fail.
	refuse map[string]bool
	// empty makes an upload of a name leave the name with nothing behind
	// it, and noRename makes every rename fail.
	empty    map[string]bool
	noRename bool
	// noAssets makes every read of the release's files fail.
	noAssets bool

	did []string
}

func newFakeHub(now time.Time) *fakeHub {
	return &fakeHub{files: map[string][]byte{}, created: map[string]time.Time{}, updated: map[string]time.Time{},
		ids: map[string]int64{}, now: now, conflict: map[int]bool{}, histories: map[string][]string{}, bases: map[string]string{},
		marked: map[string][]mark{}, runs: map[string][]buildsRun{}, kept: map[string]int{}, expired: map[string]int{}, tree: map[string][]byte{},
		unread: map[string]bool{},
		refuse: map[string]bool{}, empty: map[string]bool{}}
}

// put is a file the release holds, uploaded at.
func (f *fakeHub) put(name string, data []byte, at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	f.files[name], f.created[name], f.updated[name], f.ids[name] = data, at, at, f.nextID
}

func (f *fakeHub) done(format string, args ...any) {
	f.did = append(f.did, fmt.Sprintf(format, args...))
}

// doneWith are the steps done that start with prefix, in order.
func (f *fakeHub) doneWith(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, d := range f.did {
		if strings.HasPrefix(d, prefix) {
			out = append(out, d)
		}
	}
	return out
}

func (f *fakeHub) mainCommit() (string, error) { return f.main, nil }

func (f *fakeHub) commit(short string) (string, error) { return "", errors.New("no such commit") }

func (f *fakeHub) compare(base, head string) (string, error) {
	if base == head {
		return "identical", nil
	}
	for _, c := range f.histories[head] {
		if c == base {
			return "ahead", nil
		}
	}
	return "diverged", nil
}

func (f *fakeHub) mainBase(head string) (string, error) {
	if b, ok := f.bases[head]; ok {
		return b, nil
	}
	return "", errNotFound
}

func (f *fakeHub) buildRun(commit string) (buildsRun, error) {
	for _, runs := range f.runs {
		for _, r := range runs {
			if r.commit == commit {
				return r, nil
			}
		}
	}
	return buildsRun{}, nil
}

func (f *fakeHub) finished(branch string) ([]buildsRun, error) {
	if f.unread[branch] {
		return nil, errors.New("GitHub answered 502 Bad Gateway")
	}
	var all []buildsRun
	for _, r := range f.runs[branch] {
		if r.conclusion == "success" {
			all = append(all, r)
		}
	}
	return all, nil
}

func (f *fakeHub) marks(commit string) ([]mark, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.marked[commit], nil
}

func (f *fakeHub) setReady(commit, state, description, target string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(time.Second)
	f.marked[commit] = append([]mark{{state, f.now}}, f.marked[commit]...)
	f.done("ready %s %s %s", commit, state, description)
	return nil
}

func (f *fakeHub) openPulls() ([]openPull, error)      { return f.open, nil }
func (f *fakeHub) conflicts(n int) (bool, error)       { return f.conflict[n], nil }
func (f *fakeHub) endedPulls() ([]endedPull, error)    { return f.gone, nil }
func (f *fakeHub) builds(run string) (int, int, error) { return f.kept[run], f.expired[run], nil }

func (f *fakeHub) fileAt(name, commit string) ([]byte, error) {
	data, ok := f.tree[commit+":"+name]
	if !ok {
		return nil, errNotFound
	}
	return data, nil
}

func (f *fakeHub) assets() ([]hubAsset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.noAssets {
		return nil, errors.New("GitHub answered 502 Bad Gateway")
	}
	var all []hubAsset
	for name := range f.files {
		all = append(all, hubAsset{id: f.ids[name], name: name, size: int64(len(f.files[name])), created: f.created[name], updated: f.updated[name]})
	}
	return all, nil
}

func (f *fakeHub) download(a hubAsset) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.files[a.name]
	if !ok {
		return nil, errNotFound
	}
	return data, nil
}

func (f *fakeHub) upload(name string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse[name] {
		return errors.New("the release is full")
	}
	if f.empty[name] {
		data = nil
	}
	f.nextID++
	f.now = f.now.Add(time.Second)
	f.files[name], f.created[name], f.updated[name], f.ids[name] = data, f.now, f.now, f.nextID
	f.done("upload %s", name)
	return nil
}

func (f *fakeHub) add(name string, data []byte) error {
	f.mu.Lock()
	_, there := f.files[name]
	f.mu.Unlock()
	if there {
		return errors.New("already_exists")
	}
	return f.upload(name, data)
}

func (f *fakeHub) remove(a hubAsset) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, a.name)
	f.done("remove %s", a.name)
	return nil
}

func (f *fakeHub) rename(a hubAsset, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.noRename {
		return errors.New("GitHub answered 502 Bad Gateway")
	}
	f.files[name], f.created[name], f.updated[name], f.ids[name] = f.files[a.name], f.created[a.name], f.updated[a.name], f.ids[a.name]
	delete(f.files, a.name)
	f.done("rename %s %s", a.name, name)
	return nil
}

func (f *fakeHub) waiting() ([]waitingRun, error) { return f.waits, nil }

func (f *fakeHub) publishing() ([]publishJob, error) { return f.publishes, nil }

func (f *fakeHub) cancel(run int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done("cancel %d", run)
	return nil
}

// fakeTrees says which files differ between two commits, from a table.
type fakeTrees map[[2]string][]string

func (t fakeTrees) changed(from, to string) ([]string, error) {
	files, ok := t[[2]string{from, to}]
	if !ok {
		return nil, errors.New("unknown commits")
	}
	return files, nil
}
