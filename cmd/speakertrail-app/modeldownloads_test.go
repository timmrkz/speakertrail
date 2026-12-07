package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/timmrkz/speakertrail/internal/fetch"
)

// close, as the app closes, stops the download of a model under way,
// returns once it ended, and none starts after it, so no download writes
// the app's folder once the app has closed (#169). The app closes from
// several goroutines at once when Cmd+Q and the shutdown hook meet.
func TestClosingStopsModelDownloadsForGood(t *testing.T) {
	d := &downloads{kind: "speech"}
	var installs atomic.Int32
	started := make(chan struct{})
	install := func(ctx context.Context, _ func(*fetch.Progress)) error {
		if installs.Add(1) == 1 {
			close(started)
		}
		<-ctx.Done()
		return fetch.ErrCancelled
	}
	if j := d.start("model", "A model", 1, install); j.State != "running" {
		t.Fatalf("started %+v", j)
	}
	<-started
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(d.close)
	}
	wg.Wait()
	if j := d.latest(); j.State != "cancelled" {
		t.Errorf("after close: %+v", j)
	}
	// Should one start after close, it fails at once rather than wait.
	late := func(context.Context, func(*fetch.Progress)) error {
		installs.Add(1)
		return errors.New("installed after close")
	}
	if j := d.start("model", "A model", 1, late); j.State != "failed" || j.Error != "The app is closing" {
		t.Errorf("a start after close: %+v", j)
	}
	d.wait()
	if n := installs.Load(); n != 1 {
		t.Errorf("installed %d times, want once before close", n)
	}
}
