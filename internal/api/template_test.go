package api

import (
	"strings"
	"testing"
)

func names(tj FirstMessageTemplate) string {
	var out []string
	for _, p := range tj.Parts {
		out = append(out, p.Name)
	}
	return strings.Join(out, " ")
}

// Tim edits the template in Settings: a part's variations, a new part, a
// part taken out and put back where it was, and his first template back.
func TestTimEditsTheTemplate(t *testing.T) {
	a, _, _ := newAPI(t)
	var tj FirstMessageTemplate
	if into(&tj)(a.Template(), nil); tj.Changed ||
		names(tj) != "origin condition ending extra greeting hook_frame intensity invitation invite_verb opener podcast question signoff" || len(tj.Fields) != 3 {
		t.Fatalf("at first: %s %+v", names(tj), tj.Fields)
	}
	first := names(tj)
	if err := into(&tj)(a.PutTemplatePart("greeting", []string{"Hallo", "Hi", ""}, nil)); err != nil || !tj.Changed {
		t.Errorf("a part changed: %v %+v", err, tj)
	}
	// Origin comes first and the rest by name, wherever a part is kept.
	if err := into(&tj)(a.PutTemplatePart("wave", []string{"👋"}, ptr(1))); err != nil ||
		!strings.HasPrefix(names(tj), "origin condition") || !strings.HasSuffix(names(tj), "signoff wave") {
		t.Errorf("a part added: %v %s", err, names(tj))
	}
	// The app says which parts cannot go, and why, so the window only
	// shows it.
	var now FirstMessageTemplate
	into(&now)(a.Template(), nil)
	kept := map[string]string{}
	for _, p := range now.Parts {
		kept[p.Name] = p.Kept
	}
	if kept["origin"] != "Origin is where the message starts, so it stays." || kept["opener"] != "Origin still uses #opener#. Take it out there first." || kept["wave"] != "" {
		t.Errorf("kept: %q", kept)
	}
	// What cannot work is refused and says why.
	var refused struct{ Error string }
	for part, variation := range map[string]string{
		"greeting": "#nope#",
		"Bad":      "x",
		"reason":   "x",
	} {
		if err := into(&refused)(a.PutTemplatePart(part, []string{variation}, nil)); !Refused(err) || !strings.HasSuffix(refused.Error, ".") {
			t.Errorf("%s %s: %v %v", part, variation, err, refused)
		}
	}
	if err := into(&refused)(a.DeleteTemplatePart("opener")); !Refused(err) ||
		refused.Error != "Origin still uses #opener#. Take it out there first." {
		t.Errorf("a part in use taken out: %v %v", err, refused)
	}
	if _, err := a.DeleteTemplatePart("nope"); !Missing(err) {
		t.Errorf("a part that is not there: %v", err)
	}
	if err := into(&tj)(a.DeleteTemplatePart("wave")); err != nil || strings.Contains(names(tj), "wave") {
		t.Errorf("a part taken out: %v %s", err, names(tj))
	}
	// Undo in the Edit menu puts it back where it was.
	if _, err := a.Undo(); err != nil {
		t.Errorf("undo of the part taken out: %v", err)
	}
	into(&tj)(a.Template(), nil)
	before := tj
	if !strings.Contains(names(before), "wave") {
		t.Errorf("after undo the parts are %s, want wave back", names(before))
	}
	tj = FirstMessageTemplate{}
	if err := into(&tj)(a.ResetTemplate()); err != nil || tj.Changed || names(tj) != first {
		t.Errorf("reset: %v %s", err, names(tj))
	}
	a.Undo()
	into(&tj)(a.Template(), nil)
	if names(tj) != names(before) || !tj.Changed {
		t.Errorf("reset undone: %s", names(tj))
	}
	if ex, err := a.TemplateExample(0); err != nil ||
		!strings.Contains(ex, "weil [reason]") || !strings.Contains(ex, " [first_name],\n\n") {
		t.Errorf("example: %v %q", err, ex)
	}
	// One seed makes one message, so the example keeps its shape while
	// Tim edits, and other seeds make others.
	seen := map[string]bool{}
	for seed := range 40 {
		one, _ := a.TemplateExample(uint64(seed))
		again, _ := a.TemplateExample(uint64(seed))
		if one != again {
			t.Fatalf("seed %d made two messages:\n%s\n%s", seed, one, again)
		}
		seen[one] = true
	}
	if len(seen) < 5 {
		t.Errorf("40 seeds made only %d messages", len(seen))
	}
}
