package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// cssColour is a colour the way app.css writes it, #12141f.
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
