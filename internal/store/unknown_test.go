package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/timmrkz/speakertrail/internal/unknown"
)

// newerFiles are the three files as a newer build may save them: one of
// each struct, each with a field this build does not know, named newer_N
// with N of its own. All invented.
var newerFiles = map[string]string{
	FileName: `{
	"version": 1, "last_id": 9, "started": true, "regreeted": true, "cut_read": true,
	"newer_1": {"deep": [1, {"er": null}]},
	"people": [{
		"id": 1, "name": "Lea Beispiel", "headline": "Keramikerin", "city": "Köln", "notes": "", "evidence": "",
		"first_seen": "2026-11-01T10:00:00Z", "updated_at": "2026-11-01T10:00:00Z", "first_run_id": 4, "score": 0, "rubric": 0,
		"linkedin": {"url": "https://www.linkedin.com/in/lea-beispiel", "handle": "lea-beispiel", "headline": "Keramikerin", "review": "confirmed", "newer_2": "x"},
		"judgement": {
			"verdict": "ask", "why": "Töpfert.", "model": "m", "at": "2026-11-02T10:00:00Z", "of": "o", "newer_3": true,
			"checks": {"own_business": "yes", "real_thing": "yes", "lives_from_it": "yes", "tells_story": "yes", "shows_it": "yes", "excluded": false, "age": 30, "newer_4": 1},
			"each": [{"own_business": "yes", "real_thing": "yes", "lives_from_it": "yes", "tells_story": "yes", "shows_it": "yes", "excluded": false, "age": 30, "newer_5": 1}]
		},
		"auto_rejected": {"taken_back": true, "newer_6": 1},
		"signals": [],
		"found_by": [{"search_id": 2, "at": "2026-11-01T10:00:00Z", "newer_7": 1}],
		"newer_8": "a word only a newer build understands"
	}],
	"searches": [{"id": 2, "query": "Keramik Köln", "status": "active", "status_changed": "2026-11-01T10:00:00Z", "points": 0, "created_at": "2026-11-01T10:00:00Z", "runs": 1, "empty_in_row": 0,
		"last": {"search_id": 2, "at": "2026-11-01T10:00:00Z", "duration_ms": 1, "people_found": 1, "people_new": 1, "newer_9": 1}, "newer_10": 1}],
	"exclusions": [{"id": 3, "phrase": "Coaching", "newer_11": 1}],
	"runs": [{"id": 4, "kind": "run", "started_at": "2026-11-01T10:00:00Z", "finished_at": "2026-11-01T10:01:00Z", "searches": [2],
		"checks": [{"search_id": 2, "at": "2026-11-01T10:00:00Z", "duration_ms": 1, "people_found": 1, "people_new": 1, "newer_12": 1}],
		"reads": [{"person_id": 1, "at": "2026-11-01T10:00:00Z", "duration_ms": 1, "newer_13": 1}], "newer_14": 1}],
	"settings": {"home_city": {"value": "Köln", "updated_at": "2026-11-01T10:00:00Z", "newer_15": 1}, "newer_16": {"value": 1, "updated_at": "2026-11-01T10:00:00Z"}},
	"linkedin_opens": {"app": "Google Chrome", "folder": "Profile 1", "newer_17": 1},
	"calls": {"newer_18": {"2026-11": 3}},
	"draft_times": [{"write_ms": 900, "newer_19": 1}],
	"rounds": [{"n": 1, "at": "2026-11-01T10:00:00Z", "text": "", "recorded": true, "points": [{"key": "who", "points": 41, "newer_20": 1}],
		"points_before": {"who": 40, "active": 30, "near": 20, "younger": 10, "newer_21": 1},
		"points_after": {"who": 41, "active": 30, "near": 20, "younger": 10, "newer_22": 1}, "newer_23": 1}],
	"points": {"who": 41, "active": 30, "near": 20, "younger": 10, "newer_24": 1}
}`,
	TextsName:      `{"version": 1, "newer_25": 1, "texts": {"https://www.linkedin.com/in/lea-beispiel": {"text": "# Lea Beispiel\n\nKeramik.", "at": "2026-11-01T10:00:00Z", "newer_26": 1}}}`,
	JudgementsName: `{"version": 1, "newer_27": 1, "judgements": {}}`,
}

const newerFields = 27

func openNewer(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range newerFiles {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(dir, func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

// lost are the planted fields none of the three files holds, nor holds
// as they were.
func lost(t *testing.T, dir string) []string {
	t.Helper()
	found := map[string]string{}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				if strings.HasPrefix(k, "newer_") {
					raw, _ := json.Marshal(x)
					found[k] = string(raw)
				}
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	for name := range newerFiles {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		walk(v)
	}
	var out []string
	for n := 1; n <= newerFields; n++ {
		if _, ok := found[fmt.Sprint("newer_", n)]; !ok {
			out = append(out, fmt.Sprint("newer_", n))
		}
	}
	if found["newer_1"] != `{"deep":[1,{"er":null}]}` {
		out = append(out, "newer_1 became "+found["newer_1"])
	}
	return out
}

// Whatever a newer build saved is still there after this one saved, took
// back, did again and opened the files once more. Before, the first save
// of an older build dropped every field it did not know, for everyone.
func TestWhatANewerBuildSavedStays(t *testing.T) {
	s, dir := openNewer(t)
	note := func(d *Data) error { d.Person(1).Notes = "Schön."; return nil }
	do := func(what string, fn func() error) {
		t.Helper()
		if err := fn(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if gone := lost(t, dir); len(gone) > 0 {
			t.Fatalf("after %s these are gone: %v", what, gone)
		}
		// The profile texts live in their own file, never beside it too.
		if raw, _ := os.ReadFile(filepath.Join(dir, FileName)); strings.Contains(string(raw), `"text_at"`) {
			t.Fatalf("after %s a profile text is in %s", what, FileName)
		}
	}
	// A run's undo takes out whom it found, and its redo puts them back
	// as they were.
	do("the end of the run", func() error { return s.EndRun(4, func(*Data) error { return nil }) })
	if out, err := s.Undo(); err != nil || len(out.Gone) != 1 {
		t.Fatalf("the run's undo: %+v, %v", out, err)
	}
	do("the run's redo", func() error { _, err := s.Redo(); return err })
	do("a note", func() error { return s.Edit(note, PersonThing(1)) })
	do("its undo", func() error { _, err := s.Undo(); return err })
	do("its redo", func() error { _, err := s.Redo(); return err })
	// Writes all three files.
	do("a person with a text and a verdict", func() error {
		return s.Update(func(d *Data) error {
			p, _ := d.AddFound(Found{URL: "https://www.linkedin.com/in/ida-muster", Name: "Ida Muster", Headline: "Schreinerin", City: "Bonn", Text: "# Ida Muster\n\nHolz."}, d.Search(2), 4, t0)
			d.Judge(p, Judgement{Verdict: Maybe, Why: "Wenig zu sehen.", At: t0}, t0)
			return nil
		})
	})
	do("a change that failed", func() error {
		_ = s.Update(func(d *Data) error { d.People = nil; return os.ErrInvalid })
		return s.Update(note)
	})
	do("opening the files again", func() error {
		again, err := Open(dir, func() time.Time { return t0 })
		if err != nil {
			return err
		}
		return again.Update(func(d *Data) error { d.Person(1).Notes = "Noch einmal."; return nil })
	})
}

// A backup of a newer build, restored in this one, loses nothing with the
// saves after it.
func TestARestoredBackupKeepsWhatANewerBuildSaved(t *testing.T) {
	newer, _ := openNewer(t)
	b, _ := backupOf(t, newer)
	dir := t.TempDir()
	stage(t, dir, b)
	s := open(t, dir)
	if err := s.Update(func(d *Data) error { d.People[0].Notes = "nach dem Zurückholen"; return nil }); err != nil {
		t.Fatal(err)
	}
	if gone := lost(t, dir); len(gone) > 0 {
		t.Errorf("a restore and a save lost %v", gone)
	}
}

// A report leaves out what this build does not know, since it cannot tell
// whether that names a person.
func TestAReportLeavesOutWhatANewerBuildSaved(t *testing.T) {
	s, _ := openNewer(t)
	searches, rounds := s.ShareTuning()
	people := s.Share()
	if len(people) != 1 || len(searches) != 1 || len(rounds.Rounds) != 1 || people[0].Checks == nil {
		t.Fatalf("the report holds %d people, %d searches, %d rounds", len(people), len(searches), len(rounds.Rounds))
	}
	raw, err := json.Marshal([]any{people, searches, rounds})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "newer_") {
		t.Errorf("the report holds a field this build does not know: %s", raw)
	}
	// And the files still have it.
	s.Read(func(d *Data) {
		if d.Person(1).Judgement.Checks.Unknown == nil || d.Rounds[0].Points[0].Unknown == nil || d.Points.Unknown == nil {
			t.Error("the report took it out of the data")
		}
	})
}

// Two copies of one person become one that keeps what a newer build saved
// on either.
func TestJoinedPeopleKeepWhatANewerBuildSaved(t *testing.T) {
	read := func(text string) *Person {
		p := &Person{}
		if err := json.Unmarshal([]byte(text), p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, better := range []bool{false, true} {
		p := read(`{"id": 1, "a": 1, "both": "p", "linkedin": {"c": 1}}`)
		o := read(`{"id": 2, "b": 1, "both": "o", "linkedin": {"d": 1}}`)
		if better {
			o.LinkedIn.Text, o.LinkedIn.TextAt = "# Lea Beispiel", t0
		}
		p.join(o)
		raw, _ := json.Marshal(p)
		for _, want := range []string{`"a":1`, `"b":1`, `"both":"p"`, `"c":1`, `"d":1`} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("the other text is better: %v, %s is gone: %s", better, want, raw)
			}
		}
	}
}

// Every struct in the three files keeps what it does not know, so a
// struct added later does too.
func TestEverySavedStructKeepsUnknownFields(t *testing.T) {
	// The rubric works the signals out again for everyone, in every run
	// and once it is another version, and the window is sent them.
	exempt := []reflect.Type{reflect.TypeFor[Signal]()}
	marshaler, fields := reflect.TypeFor[json.Marshaler](), reflect.TypeFor[*unknown.Fields]()
	seen := map[reflect.Type]bool{}
	var walk func(typ reflect.Type)
	walk = func(typ reflect.Type) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		// One that writes itself, like a time or the template, has no
		// fields of its own in the file.
		if typ.Implements(marshaler) || typ == fields {
			return
		}
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Map:
			walk(typ.Elem())
		case reflect.Struct:
			f, ok := typ.FieldByName("Unknown")
			if (!ok || f.Type != fields || f.Tag != `json:",embed"`) && !slices.Contains(exempt, typ) {
				t.Errorf("%s has no field Unknown *unknown.Fields `json:\",embed\"`, so an older build drops what a newer one adds to it", typ)
			}
			for f := range typ.Fields() {
				if f.IsExported() && f.Tag.Get("json") != "-" {
					walk(f.Type)
				}
			}
		}
	}
	for _, typ := range []reflect.Type{reflect.TypeFor[Data](), reflect.TypeFor[textsFile](), reflect.TypeFor[judgementsFile]()} {
		walk(typ)
	}
	if len(seen) < 25 {
		t.Errorf("only %d types looked at", len(seen))
	}
}
