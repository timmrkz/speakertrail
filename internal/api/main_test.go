package api

import (
	"fmt"
	"os"
	"reflect"
	"sync"
	"testing"

	"github.com/timmrkz/speakertrail/internal/shapes"
)

// Every answer the tests send is a shape the window knows by name, see
// Shapes, so no answer goes out in a shape written beside it by hand
// (#109). The tests reach every endpoint, so every kind of answer is
// sent at least once.
func TestMain(m *testing.M) {
	var mu sync.Mutex
	sent := map[reflect.Type]bool{}
	sending = func(t reflect.Type) {
		mu.Lock()
		sent[t] = true
		mu.Unlock()
	}
	code := m.Run()
	if code == 0 {
		known := Shapes()
		for t := range sent {
			if t != nil && !shapes.Named(known, t) {
				fmt.Fprintf(os.Stderr, "an answer was sent as %s, which Shapes does not name for the window\n", t)
				code = 1
			}
		}
	}
	os.Exit(code)
}
