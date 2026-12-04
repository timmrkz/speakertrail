package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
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

// The page says whether it is dark, and the window it is in, the app's
// or the report window, takes that ground. Anything else changes nothing.
func TestGroundAPIGivesTheWindowThePagesGround(t *testing.T) {
	var got []string
	a := groundAPI{set: func(window string, c application.RGBA) { got = append(got, window+" "+cssColour(c)) }}
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPut, "/api/ground", `{"dark": true}`, http.StatusNoContent},
		{http.MethodPut, "/api/ground?window=report", `{"dark": false}`, http.StatusNoContent},
		{http.MethodPut, "/api/ground?window=other", `{"dark": false}`, http.StatusNoContent},
		{http.MethodGet, "/api/ground", "", http.StatusMethodNotAllowed},
		{http.MethodPut, "/api/ground", `{}`, http.StatusBadRequest},
		{http.MethodPut, "/api/ground", `{"dark": "yes"}`, http.StatusBadRequest},
		{http.MethodPut, "/api/ground", `not json`, http.StatusBadRequest},
	} {
		rec := httptest.NewRecorder()
		a.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)))
		if rec.Code != c.status {
			t.Errorf("%s %s %s answered %d, want %d", c.method, c.path, c.body, rec.Code, c.status)
		}
	}
	want := []string{"app #12141f", "report #e9eef2", "app #e9eef2"}
	if !slices.Equal(got, want) {
		t.Errorf("the windows were given %v, want %v", got, want)
	}
}
