package api

import (
	"slices"
	"testing"

	"github.com/timmrkz/speakertrail/internal/store"
)

// Connect and Not this person are taken back by Undo in the Edit menu,
// the last first, and done again by Redo, each answering whom it changed.
func TestUndoAndRedoChangesToAPerson(t *testing.T) {
	a, st, _ := newAPI(t)
	var id int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-beispiel", Name: "Mara Beispiel"}, s, 1, t0)
		id = p.ID
		return nil
	})
	if _, err := a.PatchPerson(id, personPatch{Connected: ptr(true)}); err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := a.PatchProfile(id, "rejected"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	var p personDetail
	step := func(how string) store.Undone {
		t.Helper()
		do := a.Undo
		if how == "redo" {
			do = a.Redo
		}
		u, err := do()
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}
		into(&p)(a.Person(id))
		return u
	}
	if u := step("undo"); !u.Done || u.Shows == nil || *u.Shows != store.PersonThing(id) {
		t.Errorf("undo answered %+v, want the person", u)
	}
	if p.Profiles[0].Review != "confirmed" || !p.Connected {
		t.Errorf("after one undo: review %q, connected %v, want confirmed and connected", p.Profiles[0].Review, p.Connected)
	}
	step("undo")
	if p.Connected {
		t.Error("after two undos they are still connected")
	}
	if u := step("undo"); u.Done {
		t.Errorf("a third undo did %+v, want nothing", u)
	}
	step("redo")
	if !p.Connected || p.Profiles[0].Review != "confirmed" {
		t.Errorf("after redo: connected %v, review %q", p.Connected, p.Profiles[0].Review)
	}
}

// Notes changed since by something else are not written over.
func TestAnUndoOfWhatChangedSinceIsRefused(t *testing.T) {
	a, st, _ := newAPI(t)
	var id int64
	st.Update(func(d *store.Data) error {
		s, _ := d.AddSearch("Keramik Köln", 0, t0)
		p, _ := d.AddFound(store.Found{URL: "https://www.linkedin.com/in/mara-beispiel", Name: "Mara Beispiel"}, s, 1, t0)
		id = p.ID
		return nil
	})
	a.PatchPerson(id, personPatch{Notes: ptr("Töpfert")})
	st.Update(func(d *store.Data) error {
		d.Person(id).Notes = "changed elsewhere"
		return nil
	})
	if _, err := a.Undo(); !Refused(err) || err.Error() == "" {
		t.Errorf("undo: %v, want it refused saying why", err)
	}
}

// Searches, exclusions, the template and a setting are taken back by
// Undo in the Edit menu, the last first, each answering what it changed
// so the page opens it.
func TestUndoSearchesExclusionsTheTemplateAndSettings(t *testing.T) {
	a, _, _ := newAPI(t)
	var s searchJSON
	if err := into(&s)(a.AddSearch("Keramik Köln")); err != nil {
		t.Fatalf("add a search: %v", err)
	}
	if _, err := a.PatchSearch(s.ID, searchPatch{Paused: ptr(true)}); err != nil {
		t.Fatalf("pause: %v", err)
	}
	var added exclusionsJSON
	if err := into(&added)(a.AddExclusion("Hochzeitsplanung")); err != nil {
		t.Fatalf("add an exclusion: %v", err)
	}
	var x exclusionJSON
	for _, e := range added.Exclusions {
		if e.Phrase == "Hochzeitsplanung" {
			x = e
		}
	}
	if _, err := a.DeleteExclusion(x.ID); err != nil {
		t.Fatalf("remove the exclusion: %v", err)
	}
	if _, err := a.PatchSetting("profile_searches_per_run", "12"); err != nil {
		t.Fatalf("change a setting: %v", err)
	}
	if _, err := a.PutTemplatePart("greeting", []string{"Moin"}, nil); err != nil {
		t.Fatalf("change a part: %v", err)
	}

	undo := func(want store.Thing) {
		t.Helper()
		if u, err := a.Undo(); err != nil || !u.Done || u.Shows == nil || *u.Shows != want {
			t.Fatalf("undo: %v %+v, want %+v", err, u, want)
		}
	}
	var tpl templateJSON
	undo(store.TemplateThing())
	into(&tpl)(a.Template(), nil)
	if tpl.Changed {
		t.Error("after undo the template is still changed")
	}
	undo(store.SettingThing("profile_searches_per_run"))
	var set store.Setting
	var all struct {
		Settings []store.Setting `json:"settings"`
	}
	into(&all.Settings)(a.Settings(), nil)
	for _, v := range all.Settings {
		if v.Key == "profile_searches_per_run" {
			set = v
		}
	}
	if string(set.Value) != "10" {
		t.Errorf("after undo the setting is %s, want 10", set.Value)
	}
	undo(store.ExclusionThing(x.ID))
	var xs exclusionsJSON
	into(&xs)(a.Exclusions(), nil)
	if !slices.ContainsFunc(xs.Exclusions, func(e exclusionJSON) bool { return e.ID == x.ID && e.Phrase == "Hochzeitsplanung" }) {
		t.Errorf("after undo the exclusions are %+v, want Hochzeitsplanung back with its id", xs)
	}
	undo(store.ExclusionThing(x.ID))
	undo(store.SearchThing(s.ID))
	undo(store.SearchThing(s.ID))
	var list struct {
		Sources []searchJSON `json:"sources"`
	}
	into(&list)(a.Searches(""), nil)
	if slices.ContainsFunc(list.Sources, func(o searchJSON) bool { return o.ID == s.ID }) {
		t.Error("after undoing the add the search is still there")
	}
	a.Redo()
	into(&list)(a.Searches(""), nil)
	if !slices.ContainsFunc(list.Sources, func(o searchJSON) bool { return o.ID == s.ID && o.Status == "candidate" }) {
		t.Errorf("after redo the searches are %+v, want Keramik Köln back with its id", list.Sources)
	}
}
