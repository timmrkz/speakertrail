package updates

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// made signs b as made at t.
func made(key ed25519.PrivateKey, b Build, t time.Time) Build {
	b.Made = t
	b.Order = SignOrder(key, b)
	return b
}

// The order says when a build was made, with which build it is. Move the
// time, change what the claim says, or leave it out, and it no longer
// holds.
func TestAnOrderSaysWhenWhichBuildWasMade(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	public := key.Public().(ed25519.PublicKey)
	at := time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)
	b := made(key, build(t, key, "pr-5", "0.3.0-pr5.1", "https://example.com/pr-5.zip", appZip(t, "x")), at)
	if err := VerifyOrder(public, b); err != nil {
		t.Fatalf("the order made for it does not hold: %v", err)
	}
	for name, change := range map[string]func(*Build){
		"made later":      func(b *Build) { b.Made = b.Made.Add(time.Hour) },
		"another channel": func(b *Build) { b.Channel = "main" },
		"another version": func(b *Build) { b.Version = "9.9.9" },
		"another zip":     func(b *Build) { b.SHA256 = strings.Repeat("0", 64) },
		"no order":        func(b *Build) { b.Order = "" },
		"a claim instead": func(b *Build) { b.Order = b.Claim },
	} {
		c := b
		change(&c)
		if err := VerifyOrder(public, c); err == nil {
			t.Errorf("%s: the order still held", name)
		}
	}
}

// Once a build of a channel was taken, one made before it is refused,
// whether it was put back on the release or made again, and so is one of
// that channel without a signed time. A newer one is taken, and what was
// taken is still known when the app starts again. Another channel is not
// held to it.
//
// On the real disk: what is kept must outlast the app, in its own file.
func TestABuildMadeBeforeOneTakenIsRefused(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	public := key.Public().(ed25519.PublicKey)
	path := filepath.Join(t.TempDir(), "update-order.json")
	at := time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)
	zip := appZip(t, "x")
	of := func(channel, version string, when time.Time) Build {
		return made(key, build(t, key, channel, version, "https://example.com/"+channel+".zip", zip), when)
	}
	o := &Order{Path: path}
	// Before anything with a time was taken, an entry from before orders
	// is taken, so the builds published before this change still work.
	if err := o.Take(public, build(t, key, "main", "0.1.0-main.1", "https://example.com/main.zip", zip)); err != nil {
		t.Fatalf("an entry from before orders was refused: %v", err)
	}
	if err := o.Take(public, of("main", "0.1.0-main.2", at)); err != nil {
		t.Fatal(err)
	}
	if err := o.Take(public, of("main", "0.1.0-main.1", at.Add(-time.Minute))); err == nil {
		t.Error("an older build of main was taken after a newer one")
	}
	if err := o.Take(public, build(t, key, "main", "0.1.0-main.0", "https://example.com/main.zip", zip)); err == nil {
		t.Error("an entry without a signed time was taken after one with")
	}
	if err := o.Take(public, of("pr-5", "0.1.0-pr5.1", at.Add(-time.Hour))); err != nil {
		t.Errorf("another channel was held to main's time: %v", err)
	}
	if err := o.Take(public, of("main", "0.1.0-main.3", at.Add(time.Minute))); err != nil {
		t.Errorf("a newer build was refused: %v", err)
	}
	again := &Order{Path: path}
	if err := again.Take(public, of("main", "0.1.0-main.2", at)); err == nil {
		t.Error("after a start, a build older than the one taken was taken")
	}
	forged := of("main", "0.1.0-main.9", at.Add(time.Hour))
	forged.Made = forged.Made.Add(time.Hour)
	if err := again.Take(public, forged); err == nil {
		t.Error("a build whose time was moved was taken")
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("nothing was kept on disk: %v", err)
	}
}

// The source asks the order before it offers a build, so an older entry
// put back on the release is never downloaded. Of the running build's own
// channel, it is a list behind a build taken, which offers nothing and is
// told to Behind, not a failed check. Of a channel the running build is
// not from, the check says why it found nothing.
func TestTheSourceOffersNoBuildOlderThanOneTaken(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	at := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	s := &served{zip: appZip(t, "main")}
	srv := serve(t, s)
	newer := made(key, build(t, key, "main", "0.3.0-main.5", srv.URL+"/dev/app.zip", s.zip), at)
	older := made(key, build(t, key, "main", "0.3.0-main.4", srv.URL+"/dev/app.zip", s.zip), at.Add(-time.Hour))
	order := &Order{}
	var behind []string
	src := func(own string) *Source {
		return &Source{URL: srv.URL + "/dev/channels.json", Client: srv.Client(), Own: own,
			Key: key.Public().(ed25519.PublicKey), Order: order, Picked: func() string { return "main" },
			Behind: func(listed Build, newest time.Time) {
				behind = append(behind, listed.Version+" "+newest.Format(time.RFC3339))
			}}
	}
	s.list = listJSON(t, newer)
	if rel, err := newUpdater(t, src("main"), "0.3.0-main.3", key).Check(context.Background()); err != nil || rel == nil {
		t.Fatalf("the newer build was not offered: %v, %v", rel, err)
	}
	s.list = listJSON(t, older)
	rel, err := newUpdater(t, src("main"), "0.3.0-main.5", key).Check(context.Background())
	if err != nil || rel != nil {
		t.Fatalf("of its own channel, an older build was offered or the check failed: %v, %v", rel, err)
	}
	if want := "0.3.0-main.4 " + at.Format(time.RFC3339); len(behind) != 1 || behind[0] != want {
		t.Errorf("Behind was told %q, not %q", behind, want)
	}
	rel, err = newUpdater(t, src("pr-7"), "0.3.0-pr7.1", key).Check(context.Background())
	if err == nil || rel != nil {
		t.Fatalf("following main from a build of pr-7, an older build put back was offered: %v, %v", rel, err)
	}
	if !strings.Contains(err.Error(), "before the one this app already took") {
		t.Errorf("refused for another reason: %v", err)
	}
}

// Checks for updates run on their own goroutines, the one on a timer and
// the one Check now starts, so the order is taken from several at once.
// Whatever order they come in, the newest time of each channel is what
// is kept, and nothing older is taken after it.
//
// On the real disk: each take that moves the mark writes the file, and
// two writes at once must not leave a half file behind.
func TestTheOrderIsTakenFromSeveralGoroutinesAtOnce(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	public := key.Public().(ed25519.PublicKey)
	path := filepath.Join(t.TempDir(), "update-order.json")
	at := time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)
	zip := appZip(t, "x")
	const builds = 16
	var each []Build
	for _, channel := range []string{"main", "pr-5"} {
		for i := range builds {
			b := build(t, key, channel, fmt.Sprintf("0.1.0-%s.%d", channel, i), "https://example.com/"+channel+".zip", zip)
			each = append(each, made(key, b, at.Add(time.Duration(i)*time.Minute)))
		}
	}
	o := &Order{Path: path}
	var wg sync.WaitGroup
	for _, b := range each {
		wg.Go(func() { _ = o.Take(public, b) })
	}
	wg.Wait()
	newest := at.Add((builds - 1) * time.Minute)
	again := &Order{Path: path}
	for _, channel := range []string{"main", "pr-5"} {
		if err := again.Take(public, made(key, build(t, key, channel, "0.1.0-old", "https://example.com/old.zip", zip), newest.Add(-time.Second))); err == nil {
			t.Errorf("%s: a build older than the newest taken was taken after a start", channel)
		}
		if err := again.Take(public, made(key, build(t, key, channel, "0.1.0-same", "https://example.com/same.zip", zip), newest)); err != nil {
			t.Errorf("%s: the newest time was not what was kept: %v", channel, err)
		}
	}
}
