package main

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The window's ground is the page's, --bg in app.css, in light and in
// dark, or a drag of its edge shows a strip of another colour.
func TestGroundIsThePagesGround(t *testing.T) {
	css, err := os.ReadFile("../../web/src/app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		theme string
		block string
		dark  bool
	}{
		{"light", `:root \{`, false},
		{"dark", `:root\[data-theme="dark"\] \{`, true},
	} {
		at := regexp.MustCompile(`(?s)` + c.block + `[^}]*?--bg: (#[0-9a-f]{6});`).FindSubmatch(css)
		if at == nil {
			t.Fatalf("app.css has no --bg for %s", c.theme)
		}
		if got := cssColour(ground(c.dark)); got != string(at[1]) {
			t.Errorf("the window's ground in %s is %s, the page's is %s", c.theme, got, at[1])
		}
	}
}

func cssColour(c application.RGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.Red, c.Green, c.Blue)
}
