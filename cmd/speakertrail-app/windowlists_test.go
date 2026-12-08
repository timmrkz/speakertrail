package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	apipkg "github.com/timmrkz/speakertrail/internal/api"
	"github.com/timmrkz/speakertrail/internal/engine"
	"github.com/timmrkz/speakertrail/internal/store"
)

// Every list and map Go hands the window that api.ts reads as always
// there, filledWhereBuilt, is made where its type is built, empty and
// never nil, because encoding/json writes a nil one as null and the
// window that reads .length of null stops drawing. Each builder is asked
// for what it builds from as little as it is given, an app's file with
// nothing in it, and from the walks' invented people, so every field is
// built at least once. Ported from FrameFairy's windowlists_test.go.
//
// On the real disk: the app's file, as the bridge opens it.
func TestEveryListTheWindowReadsIsMadeWhereItsTypeIsBuilt(t *testing.T) {
	var sent []any
	keep := func(v any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		sent = append(sent, v)
	}

	// An app's file with nothing in it.
	st, err := store.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	empty := apipkg.New(st, &engine.Engine{Store: st}, nil, nil)
	keep(empty.People(apipkg.PeopleQuery{}))
	keep(empty.Searches(""), nil)
	keep(empty.Exclusions(), nil)
	keep(empty.Rounds(), nil)
	keep(empty.Template(), nil)
	keep(empty.Linkedin(), nil)
	keep(empty.Judging(), nil)

	// The walks' invented people, searches and runs.
	b := openBridge(t)
	w := b.wired
	var people struct {
		People []struct{ ID int64 } `json:"people"`
	}
	for _, filter := range []string{"new", "connected", "rejected", "snoozed"} {
		list, err := w.People(apipkg.PeopleQuery{Filter: filter})
		keep(list, err)
		into(t, list, &people)
		for _, p := range people.People {
			keep(w.Person(p.ID))
		}
	}
	keep(w.People(apipkg.PeopleQuery{Q: "https://www.linkedin.com/in/someone-new-1a2"}))
	keep(w.Searches(""), nil)
	keep(w.Exclusions(), nil)
	keep(w.AddExclusion("Feng Shui Beratung"))
	keep(w.Rounds(), nil)
	keep(w.ApplyRound("Speaker Trail round 1\nadd search: Töpferin Köln"))
	keep(w.TakeBackRound(1))
	keep(w.Template(), nil)
	keep(w.AddTemplatePart("abschied"))
	keep(w.Linkedin(), nil)
	keep(w.AddPeople("https://www.linkedin.com/in/someone-new-1a2"))
	keep(w.Run(900))
	keep(w.Speech(), nil)
	keep(w.Language(), nil)
	keep(w.AppLog(), nil)
	keep(w.ReportDraft(), nil)
	keep(w.Updates())
	keep(w.RunNow(), nil)
	sent = append(sent, Dictation{Said: copySaid(nil)})

	seen, null := map[string]bool{}, map[string]bool{}
	for _, v := range sent {
		listsIn(reflect.ValueOf(v), seen, null)
	}
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for key := range filledWhereBuilt {
			if !yield(key) {
				return
			}
		}
	}) {
		switch {
		case !seen[key]:
			t.Errorf("%s was never built here, so nothing shows it is made", key)
		case null[key]:
			t.Errorf("%s is sent as null", key)
		}
	}
}

// into reads v, as the window has it, into out.
func into(t *testing.T, v, out any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(b, out)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// listsIn walks v the way encoding/json writes it, and for every field of
// filledWhereBuilt it meets says it was seen, and whether it was nil.
func listsIn(v reflect.Value, seen, null map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			listsIn(v.Elem(), seen, null)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			listsIn(v.Index(i), seen, null)
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			listsIn(it.Value(), seen, null)
		}
	case reflect.Struct:
		fieldsIn(v, v.Type().String(), seen, null)
	}
}

// fieldsIn walks the fields of a struct, those of a struct it embeds as
// its own, the way encoding/json and the channel test name them.
func fieldsIn(v reflect.Value, owner string, seen, null map[string]bool) {
	for i := range v.NumField() {
		f := v.Type().Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		field := v.Field(i)
		// encoding/json writes the fields of a struct embedded as its
		// own, also of one whose type is not exported.
		if f.Anonymous && name == "" {
			inner := field
			for inner.Kind() == reflect.Pointer && !inner.IsNil() {
				inner = inner.Elem()
			}
			if inner.Kind() == reflect.Struct {
				fieldsIn(inner, owner, seen, null)
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		if key := owner + "." + name; filledWhereBuilt[key] {
			seen[key] = true
			if (field.Kind() == reflect.Slice || field.Kind() == reflect.Map || field.Kind() == reflect.Pointer) && field.IsNil() {
				null[key] = true
			}
		}
		listsIn(field, seen, null)
	}
}
