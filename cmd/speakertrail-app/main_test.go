package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// The window loads the interface, its screens as index.html, and the
// pictures of the report's draft, nothing else.
func TestHandlerServesTheInterface(t *testing.T) {
	ui := fstest.MapFS{
		"index.html":       {Data: []byte("index")},
		"assets/app.js":    {Data: []byte("script")},
		"favicon.svg":      {Data: []byte("icon")},
		"assets/dir/.keep": {Data: nil},
	}
	h := handler(ui, nil)
	for _, c := range []struct {
		path, want string
		code       int
	}{
		{"/", "index", 200},
		{"/app/people", "index", 200},
		{"/assets/app.js", "script", 200},
		{"/favicon.svg", "icon", 200},
		{"/assets/missing.js", "", 404},
		{"/report-picture?id=p1", "", 404},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", c.path, nil))
		if rec.Code != c.code {
			t.Errorf("%s: code %d, want %d", c.path, rec.Code, c.code)
		}
		if c.want != "" && !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: body %q, want %q", c.path, rec.Body.String(), c.want)
		}
	}
}

func TestHandlerWithoutTheInterfaceSaysHowToBuildIt(t *testing.T) {
	rec := httptest.NewRecorder()
	handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("GET", "/app/people", nil))
	if !strings.Contains(rec.Body.String(), "make") {
		t.Errorf("body %q does not say to run make", rec.Body.String())
	}
}
