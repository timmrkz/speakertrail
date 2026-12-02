package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/keep"
)

// newerFile is a file a newer build wrote, with a field this build does
// not know on every kind of object in it, each named for where it is.
const newerFile = `{
	"version": 1, "last_id": 9, "newer_data": {"a": [1, 2]},
	"people": [{
		"id": 1, "name": "Eva Beispiel", "newer_person": "2027-03-01T00:00:00Z",
		"linkedin": {"url": "https://www.linkedin.com/in/eva-beispiel", "review": "confirmed", "newer_linkedin": true},
		"signals": [{"key": "young", "for": true, "newer_signal": 1}],
		"found_by": [{"search_id": 2, "at": "2026-11-29T10:00:00Z", "newer_sighting": 2}]
	}],
	"searches": [{"id": 2, "query": "Keramik Köln", "status": "active", "newer_search": "s",
		"last": {"search_id": 2, "at": "2026-11-29T10:00:00Z", "newer_last": 3}}],
	"exclusions": [{"id": 3, "phrase": "Online Marketing", "newer_exclusion": null}],
	"runs": [{"id": 4, "kind": "manual", "started_at": "2026-11-29T10:00:00Z", "searches": [2], "newer_run": {},
		"checks": [{"search_id": 2, "at": "2026-11-29T10:00:00Z", "newer_check": 4}],
		"reads": [{"person_id": 1, "at": "2026-11-29T10:00:00Z", "newer_read": 5}]}],
	"settings": {"hook_prompt": {"value": "\"Hallo\"", "updated_at": "2026-11-29T10:00:00Z", "newer_setting": 6}},
	"linkedin_opens": {"app": "Google Chrome", "folder": "Profile 1", "newer_where": 7},
	"calls": {}, "started": true,
	"draft_times": [{"write_ms": 900, "newer_draft_time": 8}],
	"rounds": [{"n": 1, "at": "2026-11-29T10:00:00Z", "text": "Speaker Trail round 1", "newer_round": 9,
		"points": [{"key": "who", "points": 40, "newer_points_line": 10}],
		"points_before": {"who": 35, "active": 25, "near": 20, "younger": 10, "newer_points_before": 11}}],
	"points": {"who": 40, "active": 25, "near": 20, "younger": 10, "newer_points": 12}
}`

// newerFields are the fields of newerFile this build does not know, as
// written.
var newerFields = []string{
	`"newer_data":{"a":[1,2]}`, `"newer_person":"2027-03-01T00:00:00Z"`, `"newer_linkedin":true`,
	`"newer_signal":1`, `"newer_sighting":2`, `"newer_search":"s"`, `"newer_last":3`,
	`"newer_exclusion":null`, `"newer_run":{}`, `"newer_check":4`, `"newer_read":5`,
	`"newer_setting":6`, `"newer_where":7`, `"newer_draft_time":8`, `"newer_round":9`,
	`"newer_points_line":10`, `"newer_points_before":11`, `"newer_points":12`,
}

// What a newer build wrote goes through this one as it came, through
// changes, an undo and a redo, and opening again. A build of #145, made
// before snoozing, dropped three snoozes this way on 30 November 2026.
func TestAnOlderBuildKeepsWhatItDoesNotKnow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(newerFile), 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	if err := s.Edit(func(d *Data) error {
		d.Person(1).Notes = "Töpfert seit 2019"
		return nil
	}, PersonThing(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Redo(); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(d *Data) error {
		d.Searches[0].Notes = "gut"
		d.Drafted(DraftTime{WriteMS: 1000})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wrote := func() string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, FileName))
		if err != nil {
			t.Fatal(err)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			t.Fatal(err)
		}
		return compact.String()
	}
	check := func(when string) {
		t.Helper()
		file := wrote()
		for _, f := range newerFields {
			if n := strings.Count(file, f); n != 1 {
				t.Errorf("%s: %s is in the file %d times, want once", when, f, n)
			}
		}
		if !strings.Contains(file, `"notes":"Töpfert seit 2019"`) || !strings.Contains(file, `"notes":"gut"`) {
			t.Errorf("%s: the changes were not written", when)
		}
	}
	check("after the changes")
	if err := open(t, dir).Update(func(d *Data) error { d.Person(1).City = "Köln"; return nil }); err != nil {
		t.Fatal(err)
	}
	check("opened again")
}

// Every kind of object in the app's file keeps what it does not know, so
// a type added later cannot forget to. The template is an object of its
// parts, by name, so every field of it is known.
func TestEveryTypeKeepsWhatItDoesNotKnow(t *testing.T) {
	marshaler := reflect.TypeFor[json.Marshaler]()
	unmarshaler := reflect.TypeFor[json.Unmarshaler]()
	exempt := map[reflect.Type]bool{reflect.TypeFor[Template](): true, reflect.TypeFor[time.Time](): true}
	seen := map[reflect.Type]bool{}
	var walk func(typ reflect.Type, path string)
	walk = func(typ reflect.Type, path string) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
			walk(typ.Elem(), path)
			return
		case reflect.Struct:
		default:
			return
		}
		if seen[typ] || exempt[typ] {
			return
		}
		seen[typ] = true
		f, ok := typ.FieldByName("Unknown")
		if !ok || f.Type != reflect.TypeFor[keep.Fields]() || f.Tag.Get("json") != "-" {
			t.Errorf("%s (%s) has no Unknown keep.Fields `json:\"-\"`", typ, path)
		}
		if !typ.Implements(marshaler) || !reflect.PointerTo(typ).Implements(unmarshaler) {
			t.Errorf("%s (%s) does not read and write itself through package keep", typ, path)
		}
		for f := range typ.Fields() {
			if f.IsExported() && f.Tag.Get("json") != "-" {
				walk(f.Type, path+"."+f.Name)
			}
		}
	}
	walk(reflect.TypeFor[Data](), "Data")
	if len(seen) < 10 {
		t.Errorf("only %d types walked", len(seen))
	}
}
